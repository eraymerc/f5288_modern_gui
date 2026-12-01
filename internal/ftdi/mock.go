package ftdi

// Mock: behavioural F5288 model, ported from eval_board/f5288/transport.py
// MockTransport (buffered/latched register writes, local/global register and
// LUT writes, LUT reads, fast beam steering, STRB latch / TRX toggle, RESETB).
// Not cycle accurate.  Additions over the Python model (mock only, for the
// GUI sensor screen): starting the ADC (ADC_CTRL bit 0, datasheet 8.12)
// fills the selected DATA_ADC registers (8.59) with DONE=1 and a plausible
// code.

import (
	"fmt"
	"math"
	"math/rand"
	"sync"
	"time"
)

// RegTable gives the mock the register map it needs: recommended defaults
// and RW|WO masks for every defined offset (from the C tables or vectors).
type RegTable struct {
	Defined  [128]bool
	Default  [128]uint16
	Writable [128]uint16
}

type mockChip struct {
	reg, buf [128]uint16
	lut      [2][4][1024]uint16 // [pol][ch-1][addr]
	subarray int
	// ADC model (see adcStart)
	converting bool
	convEnd    time.Time
	convSel    uint32
}

// Mock is an emulated F5288 bus (implements SPI).
type Mock struct {
	mu     sync.Mutex
	tbl    RegTable
	chips  map[int]*mockChip
	allow  bool
	pins   [3]int
	Log    [][]byte
	rnd    *rand.Rand
	TempC  float64 // simulated die temperature for the ADC model
	evbPOR bool    // RESETB restores the EVB power-on MBIAS too
}

// NewMock creates chips with the given addresses (power-on = recommended
// defaults, as in MockTransport).  Writes are locked until SetAllowWrites.
func NewMock(tbl RegTable, chips ...int) *Mock {
	if len(chips) == 0 {
		chips = []int{0}
	}
	m := &Mock{tbl: tbl, chips: map[int]*mockChip{}, rnd: rand.New(rand.NewSource(5288)), TempC: 31}
	for _, c := range chips {
		ch := &mockChip{}
		ch.reg = tbl.Default
		ch.buf = tbl.Default
		m.chips[c] = ch
	}
	m.pins = [3]int{0, 1, 0}
	return m
}

func (m *Mock) SetAllowWrites(a bool) { m.mu.Lock(); m.allow = a; m.mu.Unlock() }
func (m *Mock) AllowWrites() bool     { m.mu.Lock(); defer m.mu.Unlock(); return m.allow }
func (m *Mock) Info() string          { return "Mock F5288 (emulated, no hardware)" }
func (m *Mock) Close() error          { return nil }

func (m *Mock) write(c *mockChip, reg int, data uint16, latch bool) {
	w := m.tbl.Writable[reg]
	if w == 0 {
		return
	}
	c.buf[reg] = (c.buf[reg] &^ w) | (data & w)
	if latch {
		m.latch(c)
	}
	if reg == 0x00 {
		c.subarray = int(c.reg[0]>>7) & 0x7
	}
}

func (m *Mock) latch(c *mockChip) {
	old0 := c.reg[0]
	oldADC := c.reg[0x0D]
	c.reg = c.buf
	r := &c.reg
	// keep mirrored TRn bits consistent (8.1-8.3)
	if (r[0]^old0)&0x4 != 0 {
		r[1] = (r[1] &^ 0x4000) | b2u(r[0]&0x4 != 0, 0x4000)
	} else if r[1]&0x4000 != b2u(r[0]&0x4 != 0, 0x4000) {
		r[0] = (r[0] &^ 0x4) | b2u(r[1]&0x4000 != 0, 0x4)
	}
	if (r[0]^old0)&0x8 != 0 {
		r[2] = (r[2] &^ 0x4000) | b2u(r[0]&0x8 != 0, 0x4000)
	} else if r[2]&0x4000 != b2u(r[0]&0x8 != 0, 0x4000) {
		r[0] = (r[0] &^ 0x8) | b2u(r[2]&0x4000 != 0, 0x8)
	}
	r[0] &^= 0x1000 // RESET self-clears
	switch {
	case r[0x0D]&1 != 0 && oldADC&1 == 0:
		m.adcStart(c)
	case r[0x0D]&1 == 0 && c.converting:
		c.converting = false // START 1->0 before the end aborts (DONE stays 0)
	}
	c.buf = c.reg
}

// ADCConvTime mirrors f5288_adc_conv_us (datasheet 8.13 + 5.1.1):
// 2^AVG x 16 x (HIGH+1 + LOW+1) x (BASE_CLK_CTRL+1) / 60 MHz per channel.
func ADCConvTime(clk uint16, nch int) time.Duration {
	avg := (clk >> 12) & 7
	if avg == 7 {
		avg = 6
	}
	n, hi, lo := int(clk>>8)&15, int(clk>>4)&15, int(clk)&15
	if nch < 1 {
		nch = 1
	}
	cyc := (1 << avg) * 16 * (hi + lo + 2) * (n + 1) * nch
	return time.Duration(cyc) * time.Second / 60e6
}

// adcStart models the real die (controlled ADC test 2026-12-01,
// docs/hw/adc_test_2026-12-01_log.txt): DONE (bit 10) is per channel.  A
// START edge clears DONE only on the selected result registers, which keep
// showing their previous VALUE while DONE=0; adcTick sets DONE=1 and the
// new VALUE once the conversion time has elapsed.  START does not
// self-clear.  The time scales with ADC_CTRL.OSC_FREQ (8.12): ~1 ms at
// 80 MHz for ADC_CLK 0x6B30, ~2x at 40 MHz, ~4x at 20 MHz, never when off.
func (m *Mock) adcStart(c *mockChip) {
	r := &c.reg
	c.convSel = uint32(r[0x0B])<<16 | uint32(r[0x0C])
	nch := 0
	for k := 0; k < 16; k++ {
		if c.convSel&(1<<k) != 0 {
			r[0x60+k] &^= 0x0400
			nch++
		}
		if c.convSel&(1<<(16+k)) != 0 {
			r[0x70+k] &^= 0x0400
			nch++
		}
	}
	osc := (r[0x0D] >> 8) & 3 // 0 = 80, 1 = 40, 2 = 20 MHz, 3 = off
	if osc == 3 {
		c.converting = false // no clock: DONE stays 0
		return
	}
	c.converting = true
	c.convEnd = time.Now().Add(ADCConvTime(r[0x0E], nch) << osc)
}

func (m *Mock) adcTick() {
	now := time.Now()
	for _, c := range m.chips {
		if c.converting && !now.Before(c.convEnd) {
			m.adc(c)
			c.converting = false
			c.buf = c.reg
		}
	}
}

// adc: mock-only ADC model (not in the Python reference).
func (m *Mock) adc(c *mockChip) {
	r := &c.reg
	// Without the master bias (MBIAS_EN = 0, 8.4) the sensors are unbiased
	// and the ADC saturates - what the real EVB shows at power-on.
	biasOn := r[0x05]&0x1 != 0
	sel := c.convSel // bit k of ADC_SEL2 -> 0x60+k, ADC_SEL1 bit k -> 0x70+k
	for k := 0; k < 16; k++ {
		if sel&(1<<k) != 0 {
			v := uint16(1023)
			if biasOn {
				v = m.pdCode(c, k)
			}
			r[0x60+k] = 0x0400 | v
		}
		if sel&(1<<(16+k)) != 0 && 0x70+k <= 0x7F {
			v := uint16(990 + m.rnd.Intn(34))
			if biasOn {
				v = m.tempCode()
			}
			r[0x70+k] = 0x0400 | v
		}
	}
}

// EVBMBIASPowerOn is MBIAS (0x05) as read on the real EVB after power-up:
// MBIAS_EN = 0, master bias off (regdump_poweron_2026-12-01.csv).
const EVBMBIASPowerOn = 0x8090

// PowerOnLikeEVB sets MBIAS to the EVB power-on value (bias off) on every
// chip, so the GUI shows the BIAS_OFF path like the real board.  The Python
// MockTransport (and NewMock) use the recommended defaults instead.
func (m *Mock) PowerOnLikeEVB() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.evbPOR = true
	for _, c := range m.chips {
		c.reg[0x05] = EVBMBIASPowerOn
		c.buf[0x05] = EVBMBIASPowerOn
	}
}

func (m *Mock) tempCode() uint16 {
	// datasheet 5.1: T = 0.7715*D - 263 (typical intercept)
	d := (m.TempC + 263 + m.rnd.NormFloat64()*0.4) / 0.7715
	return uint16(math.Round(d)) & 0x3FF
}

func (m *Mock) pdCode(c *mockChip, k int) uint16 {
	// PD_V1..4 = 0..3, PD_H1..4 = 4..7, PDREF = 8..15: TX on -> ~+10 dBm, else noise floor
	pol := (k / 4) % 2
	txOn := c.reg[0]&(0x4<<pol) != 0 && c.reg[0]&(1<<pol) != 0
	base := 20.0
	if k < 8 && txOn {
		base = 1023 * math.Pow(10, (10-16.87)/10.25)
	}
	v := base * (1 + m.rnd.NormFloat64()*0.02)
	if v < 0 {
		v = 0
	}
	if v > 1023 {
		v = 1023
	}
	return uint16(v)
}

func b2u(b bool, v uint16) uint16 {
	if b {
		return v
	}
	return 0
}

func (m *Mock) fbs(c *mockChip, pol int, addr int, tx, latch bool) {
	base := 0x40
	if pol == 1 {
		base = 0x50
	}
	for ch := 0; ch < 4; ch++ {
		reg := base + 4*ch
		if tx {
			reg++
		}
		c.buf[reg] = c.lut[pol][ch][addr]
	}
	ptr, bit := 1, uint16(0x4)
	if pol == 1 {
		ptr, bit = 2, 0x8
	}
	c.buf[ptr] = (c.buf[ptr] &^ 0x7FF0) | uint16(addr)<<4 | b2u(tx, 0x4000)
	c.buf[0] = (c.buf[0] &^ bit) | b2u(tx, bit)
	if latch {
		m.latch(c)
	}
}

func (m *Mock) targets(se bool, sa int) []*mockChip {
	var out []*mockChip
	for _, c := range m.chips {
		if !se || c.subarray == sa {
			out = append(out, c)
		}
	}
	return out
}

var frameLen = [8]int{5, 5, 4, 4, 3, 3, 5, 5}

// Transfer implements SPI.
func (m *Mock) Transfer(f []byte) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := guardFrame(f, m.allow); err != nil {
		return nil, err
	}
	m.adcTick()
	mode := int(f[0] >> 5)
	if len(f) != frameLen[mode] {
		return nil, fmt.Errorf("mode %03b frame must be %d bytes", mode, frameLen[mode])
	}
	m.Log = append(m.Log, append([]byte(nil), f...))
	zeros := make([]byte, len(f))
	d16 := func(i int) uint16 { return uint16(f[i])<<8 | uint16(f[i+1]) }
	pol := func(bit byte) int {
		if bit != 0 {
			return 1
		}
		return 0
	}
	switch mode {
	case 0: // LCL_REG_RD
		c := m.chips[int(f[1]&0x7F)]
		if c == nil {
			return []byte{0, 0, 0, 0xFF, 0xFF}, nil
		}
		v := c.reg[f[2]&0x7F]
		return []byte{0, 0, 0, byte(v >> 8), byte(v)}, nil
	case 7: // LCL_LUT_RD
		c := m.chips[int(f[1]&0x7F)]
		if c == nil {
			return []byte{0, 0, 0, 0xFF, 0xFF}, nil
		}
		v := c.lut[pol(f[0]&0x4)][(f[0]>>3)&3][int(f[0]&3)<<8|int(f[2])]
		return []byte{0, 0, 0, byte(v >> 8), byte(v)}, nil
	case 1: // LCL_REG_WR
		if c := m.chips[int(f[1]&0x7F)]; c != nil {
			m.write(c, int(f[2]&0x7F), d16(3), f[0]&0x08 != 0)
		}
	case 3: // GBL_REG_WR
		for _, c := range m.targets(f[0]&0x08 != 0, int(f[0]&7)) {
			m.write(c, int(f[1]&0x7F), d16(2), f[0]&0x10 != 0)
		}
	case 6: // LCL_LUT_WR
		if c := m.chips[int(f[1]&0x7F)]; c != nil {
			c.lut[pol(f[0]&0x4)][(f[0]>>3)&3][int(f[0]&3)<<8|int(f[2])] = d16(3)
		}
	case 2: // GBL_LUT_WR
		for _, c := range m.chips {
			c.lut[pol(f[0]&0x4)][(f[0]>>3)&3][int(f[0]&3)<<8|int(f[1])] = d16(2)
		}
	case 5: // LCL_FST_BM_STR
		if c := m.chips[int(f[1]&0x7F)]; c != nil {
			addr := int((f[0]>>1)&7)<<7 | int(f[2]>>1)
			m.fbs(c, pol(f[0]&0x10), addr, f[1]&0x80 != 0, f[0]&1 != 0)
		}
	case 4: // GBL_FST_BM_STR
		addr := int(f[1]&7)<<7 | int(f[2]>>1)
		for _, c := range m.targets(f[0]&0x08 != 0, int(f[0]&7)) {
			m.fbs(c, pol(f[1]&0x80), addr, f[1]&0x40 != 0, f[1]&0x20 != 0)
		}
	}
	return zeros, nil
}

// SetPin implements SPI (STRB pulse = rising edge then low, like FtdiTransport).
func (m *Mock) SetPin(p Pin, level int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.allow {
		return fmt.Errorf("%s: %w", p, ErrWriteBlocked)
	}
	lv := 0
	if level != 0 {
		lv = 1
	}
	switch p {
	case PinSTRB:
		if m.pins[0] == 0 && lv == 1 {
			m.strobe()
		}
	case PinRESETB:
		if m.pins[1] == 1 && lv == 0 {
			for _, c := range m.chips {
				c.reg, c.buf = m.tbl.Default, m.tbl.Default
				c.subarray = 0
				if m.evbPOR {
					c.reg[0x05], c.buf[0x05] = EVBMBIASPowerOn, EVBMBIASPowerOn
				}
			}
		}
	}
	m.pins[p] = lv
	return nil
}

// StrobePulse = MockTransport._strobe_pulse (exported for tests).
func (m *Mock) StrobePulse() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.strobe()
}

func (m *Mock) strobe() {
	for _, c := range m.chips {
		prog := (c.reg[0] >> 4) & 7
		if c.buf != c.reg || prog == 0 {
			m.latch(c)
			continue
		}
		r := &c.reg
		if prog == 1 || prog == 3 {
			r[0] ^= 0x4
			r[1] ^= 0x4000
		}
		if prog == 2 || prog == 3 {
			r[0] ^= 0x8
			r[2] ^= 0x4000
		}
		c.buf = c.reg
	}
}

// Pins returns the emulated STRB/RESETB/LNASW levels.
func (m *Mock) Pins() [3]int { m.mu.Lock(); defer m.mu.Unlock(); return m.pins }
