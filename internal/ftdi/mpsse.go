package ftdi

// Platform-independent MPSSE command building, ported from the working
// sequence of eval_board/f5288/transport.py (FtdiTransport) and the pyftdi
// open/close calls it relies on (open_mpsse_from_url(direction=0, initial=0),
// close(freeze=True)).  Opcodes: FTDI AN_108.

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// MPSSE opcodes (FTDI AN_108)
const (
	opSetBitsLow     = 0x80
	opGetBitsLow     = 0x81
	opSetBitsHigh    = 0x82
	opGetBitsHigh    = 0x83
	opLoopbackEnd    = 0x85
	opSetTCKDivisor  = 0x86
	opSendImmediate  = 0x87
	opDisableClkDiv5 = 0x8A
	opEnableClkDiv5  = 0x8B
	opRWBytesPveNve  = 0x31 // write on SK falling, read on SK rising: SPI mode 0, MSB first

	bitModeReset = 0x00
	bitModeMPSSE = 0x02

	pinSK = 0x01 // D0
	pinDO = 0x02 // D1
	pinDI = 0x04 // D2
)

// PinRef is an FTDI pin: Byte 0 = xDBUS (low), 1 = xCBUS (high), Bit 0..7.
type PinRef struct {
	Byte int
	Bit  int
}

// ParsePin: "D3" / "ADBUS3" / "BDBUS3" -> {0,3};  "C2" / "ACBUS2" -> {1,2}
// (transport.py parse_pin).
func ParsePin(name string) (PinRef, error) {
	n := strings.ReplaceAll(strings.ToUpper(name), "BUS", "")
	if len(n) == 3 && (n[0] == 'A' || n[0] == 'B') {
		n = n[1:]
	}
	if len(n) != 2 || (n[0] != 'D' && n[0] != 'C') || n[1] < '0' || n[1] > '7' {
		return PinRef{}, fmt.Errorf("bad FTDI pin name %q", name)
	}
	b := 0
	if n[0] == 'C' {
		b = 1
	}
	return PinRef{b, int(n[1] - '0')}, nil
}

// PinMap is the FTDI pin assignment.  Empty = not connected / never driven.
type PinMap struct {
	CS     string
	STRB   string
	RESETB string
	LNASW  string
}

// DefaultPinMap is the hardware-verified CS pin of the EVB interface board
// (ADBUS3).  STRB/RESETB/LNASW are deliberately left unmapped: their
// ACBUS0/2/4 positions come only from the silkscreen (unverified).
func DefaultPinMap() PinMap { return PinMap{CS: "D3"} }

// ClockCommand returns the MPSSE clock commands for freq and the actual
// frequency, choosing the divider exactly like pyftdi _set_frequency
// (6 MHz base with div-by-5, or 30 MHz base on H-series if strictly closer).
func ClockCommand(freq float64) ([]byte, float64, error) {
	if freq <= 0 || freq > 30e6 {
		return nil, 0, fmt.Errorf("unsupported SPI frequency %.0f Hz", freq)
	}
	const base, high = 6.0e6, 30.0e6
	clamp := func(v int) int {
		if v < 0 {
			return 0
		}
		if v > 0xFFFF {
			return 0xFFFF
		}
		return v
	}
	abs := func(x float64) float64 {
		if x < 0 {
			return -x
		}
		return x
	}
	div := clamp(int((base+freq/2)/freq) - 1)
	actual := base / float64(div+1)
	errv := actual/freq - 1
	code := byte(opEnableClkDiv5)
	divHS := clamp(int((high+freq/2)/freq) - 1)
	actualHS := high / float64(divHS+1)
	if errHS := actualHS/freq - 1; abs(errHS) < abs(errv) {
		code, div, actual = opDisableClkDiv5, divHS, actualHS
	}
	return []byte{code, opSetTCKDivisor, byte(div), byte(div >> 8)}, actual, nil
}

// MPSSE is an SPI master on one FT2232H channel (implements SPI).
type MPSSE struct {
	mu       sync.Mutex
	raw      Raw
	pins     PinMap
	cs       PinRef
	val, dir [2]byte
	allow    bool
	freq     float64
	info     string
	closed   bool
	readTmo  time.Duration
}

// OpenMPSSE runs the pyftdi open sequence on raw, then makes only SK, DO and
// CS outputs (CS high, SK low) - exactly the bring-up of FtdiTransport.
// Nothing else is ever driven.  On error the raw device is closed.
func OpenMPSSE(raw Raw, pins PinMap, freq float64, info string) (*MPSSE, error) {
	if pins.CS == "" {
		pins.CS = "D3"
	}
	cs, err := ParsePin(pins.CS)
	if err != nil {
		raw.Close()
		return nil, err
	}
	if cs.Byte == 0 && cs.Bit < 3 {
		raw.Close()
		return nil, errors.New("CS cannot be on D0..D2 (MPSSE SK/DO/DI)")
	}
	m := &MPSSE{raw: raw, pins: pins, cs: cs, info: info, readTmo: time.Second}
	if err := m.init(freq); err != nil {
		raw.Close()
		return nil, err
	}
	return m, nil
}

// InitSteps lists the pyftdi open sequence for documentation / tests.
func (m *MPSSE) init(freq float64) error {
	r := m.raw
	steps := []func() error{
		// Ftdi.open_from_device
		r.PurgeRX, r.PurgeTX, r.ResetSIO,
		func() error { return r.SetBitMode(0, bitModeReset) },
		func() error { return r.SetLatency(1) },
		// Ftdi.open_mpsse_from_device (latency=16, direction=0, initial=0)
		func() error { return r.SetLatency(16) },
		func() error { return r.SetBitMode(0, bitModeReset) },
		r.PurgeRX, r.PurgeTX,
		r.DisableSpecialChars,
		func() error { return r.SetBitMode(0x00, bitModeMPSSE) },
	}
	for _, s := range steps {
		if err := s(); err != nil {
			return fmt.Errorf("FTDI init: %w", err)
		}
	}
	clk, actual, err := ClockCommand(freq)
	if err != nil {
		return err
	}
	m.freq = actual
	if err := r.Write(clk); err != nil {
		return err
	}
	_, _ = r.Read(2, 20*time.Millisecond) // validate_mpsse (drain any bad-command echo)
	if err := r.PurgeRX(); err != nil {
		return err
	}
	// all pins inputs, as opened by FtdiTransport (direction=0, initial=0)
	if err := r.Write([]byte{opSetBitsLow, 0, 0, opSetBitsHigh, 0, 0}); err != nil {
		return err
	}
	if err := r.Write([]byte{opLoopbackEnd}); err != nil {
		return err
	}
	_, _ = r.Read(2, 20*time.Millisecond)
	// FtdiTransport.__init__: SK=0, DO=0, CS=1, then make them outputs together
	m.dir[0] |= pinSK | pinDO
	m.val[m.cs.Byte] |= 1 << m.cs.Bit
	m.dir[m.cs.Byte] |= 1 << m.cs.Bit
	return r.Write(m.setBitsCmd(m.val))
}

func (m *MPSSE) setBitsCmd(val [2]byte) []byte {
	cmd := []byte{opSetBitsLow, val[0], m.dir[0]}
	if m.dir[1] != 0 || m.cs.Byte == 1 {
		cmd = append(cmd, opSetBitsHigh, val[1], m.dir[1])
	}
	return cmd
}

// TransferCommand builds the single USB write used per frame:
// CS low, shift n bytes (0x31), CS high, send immediate.
func (m *MPSSE) TransferCommand(frame []byte) []byte {
	n := len(frame)
	low := m.val
	low[m.cs.Byte] &^= 1 << m.cs.Bit
	cmd := m.setBitsCmd(low)
	cmd = append(cmd, opRWBytesPveNve, byte(n-1), byte((n-1)>>8))
	cmd = append(cmd, frame...)
	cmd = append(cmd, m.setBitsCmd(m.val)...)
	return append(cmd, opSendImmediate)
}

// Transfer implements SPI (guarded).
func (m *MPSSE) Transfer(frame []byte) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, errors.New("device closed")
	}
	if err := guardFrame(frame, m.allow); err != nil {
		return nil, err
	}
	if err := m.raw.Write(m.TransferCommand(frame)); err != nil {
		return nil, err
	}
	return m.readExact(len(frame))
}

func (m *MPSSE) readExact(n int) ([]byte, error) {
	buf := make([]byte, 0, n)
	deadline := time.Now().Add(m.readTmo)
	for len(buf) < n {
		left := time.Until(deadline)
		if left <= 0 {
			return nil, fmt.Errorf("FTDI returned %d/%d bytes", len(buf), n)
		}
		b, err := m.raw.Read(n-len(buf), left)
		if err != nil {
			return nil, err
		}
		buf = append(buf, b...)
	}
	return buf, nil
}

// ReadGPIO reads the pin levels (xDBUS, xCBUS); no direction change.
func (m *MPSSE) ReadGPIO() (byte, byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.raw.Write([]byte{opGetBitsLow, opGetBitsHigh, opSendImmediate}); err != nil {
		return 0, 0, err
	}
	b, err := m.readExact(2)
	if err != nil {
		return 0, 0, err
	}
	return b[0], b[1], nil
}

func (m *MPSSE) pinName(p Pin) string {
	switch p {
	case PinSTRB:
		return m.pins.STRB
	case PinRESETB:
		return m.pins.RESETB
	case PinLNASW:
		return m.pins.LNASW
	}
	return ""
}

// SetPin drives a control pin (guarded; unmapped pins are refused).
func (m *MPSSE) SetPin(p Pin, level int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.allow {
		return fmt.Errorf("%s: %w", p, ErrWriteBlocked)
	}
	name := m.pinName(p)
	if name == "" {
		return fmt.Errorf("%s pin not mapped", p)
	}
	ref, err := ParsePin(name)
	if err != nil {
		return err
	}
	if ref.Byte == 0 && ref.Bit < 3 {
		return fmt.Errorf("%s cannot be on D0..D2", p)
	}
	if ref == m.cs {
		return fmt.Errorf("%s collides with CS", p)
	}
	if level != 0 {
		m.val[ref.Byte] |= 1 << ref.Bit
	} else {
		m.val[ref.Byte] &^= 1 << ref.Bit
	}
	m.dir[ref.Byte] |= 1 << ref.Bit
	return m.raw.Write(m.setBitsCmd(m.val))
}

func (m *MPSSE) SetAllowWrites(a bool) { m.mu.Lock(); m.allow = a; m.mu.Unlock() }
func (m *MPSSE) AllowWrites() bool     { m.mu.Lock(); defer m.mu.Unlock(); return m.allow }
func (m *MPSSE) Frequency() float64    { return m.freq }
func (m *MPSSE) Info() string {
	return fmt.Sprintf("%s, SPI %.0f kHz", m.info, m.freq/1e3)
}

// ReleaseCommand returns every pin to input (FtdiTransport._release).
func ReleaseCommand() []byte {
	return []byte{opSetBitsLow, 0, 0, opSetBitsHigh, 0, 0}
}

// Close releases all pins (inputs) and closes the raw device without
// resetting the bit mode (pyftdi close(freeze=True)), so no UART output
// is driven.  Safe to call twice.
func (m *MPSSE) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil
	}
	m.closed = true
	m.dir = [2]byte{}
	m.val = [2]byte{}
	werr := m.raw.Write(ReleaseCommand())
	cerr := m.raw.Close()
	if cerr != nil {
		return cerr
	}
	return werr
}
