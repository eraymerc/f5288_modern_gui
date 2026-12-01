package ftdi

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"unsafe"
)

// ---------------------------------------------------------------- vectors

type vectors struct {
	MPSSE []struct {
		CS     string  `json:"cs"`
		Ops    [][]any `json:"ops"`
		SDO    string  `json:"sdo"`
		Values []int   `json:"values"`
		Stream string  `json:"stream"`
		Freeze bool    `json:"freeze"`
	} `json:"mpsse"`
	Mock []struct {
		Op string `json:"op"`
		TX string `json:"tx"`
		RX string `json:"rx"`
	} `json:"mock"`
	Registers []struct {
		Offset       int    `json:"offset"`
		Default      uint16 `json:"default"`
		WritableMask uint16 `json:"writable_mask"`
	} `json:"registers"`
}

func loadVectors(t *testing.T) *vectors {
	b, err := os.ReadFile("../../testdata/test_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return &v
}

func regTable(v *vectors) RegTable {
	var t RegTable
	for _, r := range v.Registers {
		t.Defined[r.Offset] = true
		t.Default[r.Offset] = r.Default
		t.Writable[r.Offset] = r.WritableMask
	}
	return t
}

// ---------------------------------------------------------------- fake Raw

// fakeRaw records the FTDI calls and the MPSSE byte stream and answers like
// the FakeFtdi of eval_board/tests/test_transport.py.
type fakeRaw struct {
	calls   []string
	stream  []byte
	pending []byte
	sdo     []byte
	closed  bool
}

func (f *fakeRaw) ResetSIO() error { f.calls = append(f.calls, "reset"); return nil }
func (f *fakeRaw) PurgeRX() error  { f.calls = append(f.calls, "purge_rx"); f.pending = nil; return nil }
func (f *fakeRaw) PurgeTX() error  { f.calls = append(f.calls, "purge_tx"); return nil }
func (f *fakeRaw) SetLatency(ms uint8) error {
	f.calls = append(f.calls, fmt.Sprintf("latency %d", ms))
	return nil
}
func (f *fakeRaw) DisableSpecialChars() error { f.calls = append(f.calls, "chars off"); return nil }
func (f *fakeRaw) SetBitMode(mask, mode uint8) error {
	f.calls = append(f.calls, fmt.Sprintf("bitmode %02x %02x", mask, mode))
	return nil
}
func (f *fakeRaw) Close() error { f.calls = append(f.calls, "close"); f.closed = true; return nil }
func (f *fakeRaw) Read(n int, _ time.Duration) ([]byte, error) {
	if n > len(f.pending) {
		n = len(f.pending)
	}
	out := append([]byte(nil), f.pending[:n]...)
	f.pending = f.pending[n:]
	return out, nil
}
func (f *fakeRaw) Write(d []byte) error {
	f.calls = append(f.calls, "write "+hex.EncodeToString(d))
	f.stream = append(f.stream, d...)
	for i := 0; i < len(d); {
		switch op := d[i]; op {
		case 0x80, 0x82:
			i += 3
		case 0x81, 0x83:
			f.pending = append(f.pending, 0xA5)
			i++
		case 0x87, 0x85:
			i++
		case 0x8A, 0x8B:
			i++
		case 0x86:
			i += 3
		case 0x31:
			n := int(d[i+1]) + int(d[i+2])<<8 + 1
			ans := make([]byte, n)
			copy(ans, f.sdo)
			f.pending = append(f.pending, ans...)
			i += 3 + n
		default:
			return fmt.Errorf("unexpected MPSSE opcode %#x", op)
		}
	}
	return nil
}

type mop struct {
	op      byte
	payload []byte
}

func parseStream(s []byte) []mop {
	var out []mop
	for i := 0; i < len(s); {
		switch op := s[i]; op {
		case 0x80, 0x82, 0x86:
			out = append(out, mop{op, s[i+1 : i+3]})
			i += 3
		case 0x31:
			n := int(s[i+1]) + int(s[i+2])<<8 + 1
			out = append(out, mop{op, s[i+3 : i+3+n]})
			i += 3 + n
		default:
			out = append(out, mop{op, nil})
			i++
		}
	}
	return out
}

// ---------------------------------------------------------------- MPSSE

func lclRegRd(chip, reg int) []byte { return []byte{0, byte(chip), byte(reg), 0, 0} }
func lclLutRd(chip, ch int, pol string, addr int) []byte {
	hv := 0
	if pol == "H" {
		hv = 1
	}
	return []byte{byte(7<<5 | (ch-1)<<3 | hv<<2 | (addr>>8)&3), byte(chip), byte(addr), 0, 0}
}

// The Go MPSSE stream after the pyftdi open sequence must equal, byte for
// byte, what transport.py FtdiTransport produced for the same reads.
func TestMPSSEStreamMatchesPython(t *testing.T) {
	v := loadVectors(t)
	for _, vec := range v.MPSSE {
		sdo, _ := hex.DecodeString(vec.SDO)
		raw := &fakeRaw{sdo: sdo}
		m, err := OpenMPSSE(raw, PinMap{CS: vec.CS}, 1e6, "fake")
		if err != nil {
			t.Fatal(err)
		}
		// everything up to and including the loopback-off + validate is pyftdi's open
		initLen := bytes.Index(raw.stream, []byte{0x85}) + 1
		pyInit := raw.stream[:initLen]
		raw.stream = raw.stream[initLen:]
		for k, op := range vec.Ops {
			var fr []byte
			if op[0] == "reg" {
				fr = lclRegRd(int(op[1].(float64)), int(op[2].(float64)))
			} else {
				fr = lclLutRd(int(op[1].(float64)), int(op[2].(float64)), op[3].(string), int(op[4].(float64)))
			}
			rx, err := m.Transfer(fr)
			if err != nil {
				t.Fatal(err)
			}
			if got := int(rx[3])<<8 | int(rx[4]); got != vec.Values[k] {
				t.Fatalf("value %d: %#x != %#x", k, got, vec.Values[k])
			}
		}
		if err := m.Close(); err != nil {
			t.Fatal(err)
		}
		want, _ := hex.DecodeString(vec.Stream)
		if !bytes.Equal(raw.stream, want) {
			t.Fatalf("CS %s stream mismatch\n go: %x\n py: %x", vec.CS, raw.stream, want)
		}
		// pyftdi init: clock 1 MHz = 8B 86 05 00, all pins inputs, loopback off
		wantInit, _ := hex.DecodeString("8b860500" + "800000820000" + "85")
		if !bytes.Equal(pyInit, wantInit) {
			t.Fatalf("init stream %x != %x", pyInit, wantInit)
		}
		if !raw.closed {
			t.Fatal("raw not closed")
		}
	}
}

func TestMPSSEInitCallSequence(t *testing.T) {
	raw := &fakeRaw{}
	m, err := OpenMPSSE(raw, DefaultPinMap(), 1e6, "fake")
	if err != nil {
		t.Fatal(err)
	}
	m.Close()
	want := []string{"purge_rx", "purge_tx", "reset", "bitmode 00 00", "latency 1",
		"latency 16", "bitmode 00 00", "purge_rx", "purge_tx", "chars off", "bitmode 00 02",
		"write 8b860500", "purge_rx", "write 800000820000", "write 85", "write 80080b",
		"write 800000820000", "close"}
	if strings.Join(raw.calls, "|") != strings.Join(want, "|") {
		t.Fatalf("calls:\n%s\nwant:\n%s", strings.Join(raw.calls, "\n"), strings.Join(want, "\n"))
	}
	for _, c := range raw.calls {
		if strings.HasPrefix(c, "bitmode") && c != "bitmode 00 00" && c != "bitmode 00 02" {
			t.Fatal("unexpected bit mode", c)
		}
	}
}

// Read-only safety on the real-hardware code path (fake device).
func TestMPSSEReadOnlyGuard(t *testing.T) {
	raw := &fakeRaw{sdo: []byte{0, 0, 0, 0x14, 0x21}}
	m, err := OpenMPSSE(raw, PinMap{CS: "D3", STRB: "C0", RESETB: "C2", LNASW: "C4"}, 1e6, "fake")
	if err != nil {
		t.Fatal(err)
	}
	before := len(raw.stream)
	writes := [][]byte{
		{0x28, 0, 0x06, 0, 0}, // LCL_REG_WR
		{0x70, 0x06, 0, 0},    // GBL_REG_WR
		{0xC0, 0, 0, 0, 0},    // LCL_LUT_WR
		{0x40, 0, 0, 0},       // GBL_LUT_WR
		{0xA1, 0, 0},          // LCL_FST_BM_STR
		{0x80, 0x20, 0},       // GBL_FST_BM_STR
	}
	for _, w := range writes {
		if _, err := m.Transfer(w); !errors.Is(err, ErrWriteBlocked) {
			t.Fatalf("frame %x not blocked: %v", w, err)
		}
	}
	for _, p := range []Pin{PinSTRB, PinRESETB, PinLNASW} {
		if err := m.SetPin(p, 0); !errors.Is(err, ErrWriteBlocked) {
			t.Fatalf("pin %s not blocked", p)
		}
	}
	if _, err := m.Transfer(append(lclRegRd(0, 8), 0)); err == nil {
		t.Fatal("6-byte read frame accepted")
	}
	if len(raw.stream) != before {
		t.Fatal("blocked actions reached the FTDI")
	}
	for i := 0; i < 16; i++ {
		if _, err := m.Transfer(lclRegRd(i, 8)); err != nil {
			t.Fatal(err)
		}
	}
	m.Close()
	for _, o := range parseStream(raw.stream) {
		switch o.op {
		case 0x80:
			if o.payload[1] != 0x0B && o.payload[1] != 0x00 {
				t.Fatalf("low direction %#x", o.payload[1])
			}
		case 0x82:
			if o.payload[1] != 0 {
				t.Fatalf("ACBUS driven: %#x", o.payload[1])
			}
		case 0x31:
			if !IsReadMode(o.payload) {
				t.Fatalf("non-read frame shifted: %x", o.payload)
			}
		}
	}
}

func TestMPSSEArmedStrobeDrivesOnlySTRB(t *testing.T) {
	raw := &fakeRaw{}
	m, _ := OpenMPSSE(raw, PinMap{CS: "D3", STRB: "C0", RESETB: "C2", LNASW: "C4"}, 1e6, "fake")
	m.SetAllowWrites(true)
	raw.stream = nil
	m.SetPin(PinSTRB, 1)
	m.SetPin(PinSTRB, 0)
	var high [][]byte
	for _, o := range parseStream(raw.stream) {
		if o.op == 0x82 {
			high = append(high, o.payload)
		}
	}
	if len(high) != 2 || !bytes.Equal(high[0], []byte{1, 1}) || !bytes.Equal(high[1], []byte{0, 1}) {
		t.Fatalf("STRB stream %x", raw.stream)
	}
	if err := (&MPSSE{raw: raw, allow: true, cs: PinRef{0, 3}}).SetPin(PinRESETB, 0); err == nil {
		t.Fatal("unmapped RESETB driven")
	}
}

func TestClockAndPins(t *testing.T) {
	c, f, _ := ClockCommand(1e6)
	if !bytes.Equal(c, []byte{0x8B, 0x86, 5, 0}) || f != 1e6 {
		t.Fatalf("1 MHz: %x %v", c, f)
	}
	c, f, _ = ClockCommand(10e6)
	if !bytes.Equal(c, []byte{0x8A, 0x86, 2, 0}) || f != 10e6 {
		t.Fatalf("10 MHz: %x %v", c, f)
	}
	for in, want := range map[string]PinRef{"ADBUS3": {0, 3}, "BDBUS7": {0, 7}, "ACBUS2": {1, 2}, "C0": {1, 0}} {
		if p, err := ParsePin(in); err != nil || p != want {
			t.Fatalf("%s -> %v %v", in, p, err)
		}
	}
	if _, err := ParsePin("D8"); err == nil {
		t.Fatal("D8 accepted")
	}
	if _, err := OpenMPSSE(&fakeRaw{}, PinMap{CS: "D2"}, 1e6, ""); err == nil {
		t.Fatal("CS on DI accepted")
	}
}

// ---------------------------------------------------------------- mock

func TestMockMatchesPython(t *testing.T) {
	v := loadVectors(t)
	m := NewMock(regTable(v), 0, 1)
	m.SetAllowWrites(true)
	for i, s := range v.Mock {
		if s.Op == "strobe" {
			m.StrobePulse()
			continue
		}
		tx, _ := hex.DecodeString(s.TX)
		rx, err := m.Transfer(tx)
		if err != nil {
			t.Fatalf("step %d: %v", i, err)
		}
		if hex.EncodeToString(rx) != s.RX {
			t.Fatalf("step %d tx %s: rx %x, python %s", i, s.TX, rx, s.RX)
		}
	}
	if len(v.Mock) < 40 {
		t.Fatal("too few mock vectors")
	}
}

func TestMockGuardAndADC(t *testing.T) {
	v := loadVectors(t)
	m := NewMock(regTable(v))
	if _, err := m.Transfer([]byte{0x28, 0, 0x06, 0x11, 0}); !errors.Is(err, ErrWriteBlocked) {
		t.Fatal("mock write not blocked")
	}
	if err := m.SetPin(PinRESETB, 0); !errors.Is(err, ErrWriteBlocked) {
		t.Fatal("mock pin not blocked")
	}
	m.SetAllowWrites(true)
	m.Transfer([]byte{0x28, 0, 0x0B, 0x00, 0x01}) // ADC_SEL1 = TSENSE_CORE
	m.Transfer([]byte{0x28, 0, 0x0D, 0x00, 0x81}) // OSC_EN | ADC_START
	// conversion in progress: DONE 0 on the selected register only
	if rx, _ := m.Transfer(lclRegRd(0, 0x70)); rx[3]&0x04 != 0 {
		t.Fatalf("early read %x", rx)
	}
	time.Sleep(ADCConvTime(0x6B30, 1) + time.Millisecond)
	rx, _ := m.Transfer(lclRegRd(0, 0x70))
	v70 := int(rx[3])<<8 | int(rx[4])
	temp := 0.7715*float64(v70&0x3FF) - 263
	if v70&0x400 == 0 || temp < 25 || temp > 37 {
		t.Fatalf("ADC model: %#x -> %.1f C", v70, temp)
	}
	// RESETB falling edge restores defaults
	m.Transfer([]byte{0x28, 0, 0x05, 0x12, 0x34})
	m.SetPin(PinRESETB, 0)
	rx, _ = m.Transfer(lclRegRd(0, 0x05))
	if rx[3] != 0x80 || rx[4] != 0x93 {
		t.Fatalf("reset: %x", rx)
	}
}

// ---------------------------------------------------------------- D2XX (fake table)

type fakeD2XX struct {
	opened  string
	calls   []string
	written []byte
	queue   []byte
}

func (fd *fakeD2XX) table() *d2xxFuncs {
	devs := []struct {
		ser, desc string
		id        uint32
	}{{"FT9EXKR7A", "Dual RS232-HS A", 0x04036010}, {"FT9EXKR7B", "Dual RS232-HS B", 0x04036010},
		{"AB12", "FT232R", 0x04036001}}
	put := func(dst *byte, s string, n int) {
		b := unsafe.Slice(dst, n)
		copy(b, s)
		b[len(s)] = 0
	}
	ok := func(name string) func(h uintptr) uintptr {
		return func(uintptr) uintptr { fd.calls = append(fd.calls, name); return 0 }
	}
	return &d2xxFuncs{
		CreateDeviceInfoList: func(n *uint32) uintptr { *n = uint32(len(devs)); return 0 },
		GetDeviceInfoDetail: func(i uint32, fl, ty, id, loc *uint32, ser, desc *byte, h *uintptr) uintptr {
			*fl, *ty, *id = 0, ftDevice2232H, devs[i].id
			put(ser, devs[i].ser, d2xxSerialLen)
			put(desc, devs[i].desc, d2xxDescLen)
			return 0
		},
		OpenEx: func(arg *byte, flags uint32, h *uintptr) uintptr {
			s := unsafe.Slice(arg, 32)
			fd.opened = cstr(s)
			if flags != ftOpenBySerialNumber || fd.opened != "FT9EXKR7A" {
				return 2 // FT_DEVICE_NOT_FOUND
			}
			*h = 0x1234
			return 0
		},
		Close:            ok("close"),
		ResetDevice:      ok("reset"),
		SetUSBParameters: func(uintptr, uint32, uint32) uintptr { fd.calls = append(fd.calls, "usbparams"); return 0 },
		SetLatencyTimer:  func(_ uintptr, ms uint8) uintptr { fd.calls = append(fd.calls, fmt.Sprint("latency ", ms)); return 0 },
		SetBitMode: func(_ uintptr, mask, mode uint8) uintptr {
			fd.calls = append(fd.calls, fmt.Sprintf("bitmode %02x %02x", mask, mode))
			return 0
		},
		Purge:       func(_ uintptr, m uint32) uintptr { fd.calls = append(fd.calls, fmt.Sprint("purge ", m)); return 0 },
		SetChars:    func(uintptr, uint8, uint8, uint8, uint8) uintptr { fd.calls = append(fd.calls, "chars"); return 0 },
		SetTimeouts: func(uintptr, uint32, uint32) uintptr { return 0 },
		Write: func(_ uintptr, b *byte, n uint32, w *uint32) uintptr {
			d := unsafe.Slice(b, n)
			fd.written = append(fd.written, d...)
			if len(d) > 3 && d[0] == 0x80 && d[3] == 0x31 { // a transfer: answer 0x1421
				fd.queue = append(fd.queue, 0, 0, 0, 0x14, 0x21)
			}
			*w = n
			return 0
		},
		Read: func(_ uintptr, b *byte, n uint32, g *uint32) uintptr {
			k := copy(unsafe.Slice(b, n), fd.queue)
			fd.queue = fd.queue[k:]
			*g = uint32(k)
			return 0
		},
		GetQueueStatus: func(_ uintptr, n *uint32) uintptr { *n = uint32(len(fd.queue)); return 0 },
	}
}

func TestD2XXSharedLogic(t *testing.T) {
	fd := &fakeD2XX{}
	tbl := fd.table()
	devs, err := d2xxList(tbl)
	if err != nil || len(devs) != 1 || devs[0].Serial != "FT9EXKR7" || devs[0].Description != "Dual RS232-HS" {
		t.Fatalf("list: %+v %v", devs, err)
	}
	r, err := d2xxOpen(tbl, "FT9EXKR7")
	if err != nil || fd.opened != "FT9EXKR7A" {
		t.Fatalf("open %q: %v", fd.opened, err)
	}
	m, err := OpenMPSSE(r, DefaultPinMap(), 1e6, "d2xx")
	if err != nil {
		t.Fatal(err)
	}
	rx, err := m.Transfer(lclRegRd(0, 8))
	if err != nil || rx[3] != 0x14 || rx[4] != 0x21 {
		t.Fatalf("transfer %x %v", rx, err)
	}
	if _, err := m.Transfer([]byte{0x28, 0, 6, 0, 0}); !errors.Is(err, ErrWriteBlocked) {
		t.Fatal("d2xx path not guarded")
	}
	m.Close()
	got := strings.Join(fd.calls, "|")
	if !strings.Contains(got, "bitmode 00 02") || !strings.HasSuffix(got, "close") ||
		strings.Count(got, "bitmode 00 00") != 2 {
		t.Fatalf("calls %s", got)
	}
	if !bytes.HasSuffix(fd.written, ReleaseCommand()) {
		t.Fatal("pins not released before close")
	}
	if _, err := d2xxOpen(tbl, "NOPE"); err == nil || !strings.Contains(err.Error(), "FT_DEVICE_NOT_FOUND") {
		t.Fatalf("expected not found, got %v", err)
	}
}

func TestMockBiasOffSaturates(t *testing.T) {
	v := loadVectors(t)
	m := NewMock(regTable(v))
	m.PowerOnLikeEVB()
	m.SetAllowWrites(true)
	if rx, _ := m.Transfer(lclRegRd(0, 0x05)); rx[3] != 0x80 || rx[4] != 0x90 {
		t.Fatalf("MBIAS %x", rx)
	}
	m.Transfer([]byte{0x28, 0, 0x0B, 0x00, 0x01})
	m.Transfer([]byte{0x28, 0, 0x0D, 0x00, 0x81})
	time.Sleep(3 * time.Millisecond)
	rx, _ := m.Transfer(lclRegRd(0, 0x70))
	if code := (int(rx[3])<<8 | int(rx[4])) & 0x3FF; code < 990 {
		t.Fatalf("bias off must saturate, code %d", code)
	}
	m.Transfer([]byte{0x28, 0, 0x05, 0x80, 0x93}) // MBIAS_EN = 1
	m.Transfer([]byte{0x28, 0, 0x0D, 0x00, 0x00}) // START edge needs 0 first
	m.Transfer([]byte{0x28, 0, 0x0D, 0x00, 0x81})
	time.Sleep(3 * time.Millisecond)
	rx, _ = m.Transfer(lclRegRd(0, 0x70))
	if c := 0.7715*float64((int(rx[3])<<8|int(rx[4]))&0x3FF) - 263; c < 25 || c > 37 {
		t.Fatalf("bias on: %.1f C", c)
	}
	m.SetPin(PinRESETB, 0) // reset keeps the EVB power-on MBIAS
	if rx, _ := m.Transfer(lclRegRd(0, 0x05)); rx[4] != 0x90 {
		t.Fatalf("after reset MBIAS %x", rx)
	}
}

func TestMockADCTimingAndAbort(t *testing.T) {
	if d := ADCConvTime(0x6B30, 1); d != 1024*time.Microsecond {
		t.Fatalf("AVG=6: %v", d)
	}
	if d := ADCConvTime(0x0B30, 8); d != 128*time.Microsecond {
		t.Fatalf("AVG=0, 8 ch: %v", d)
	}
	v := loadVectors(t)
	m := NewMock(regTable(v))
	m.SetAllowWrites(true)
	m.Transfer([]byte{0x28, 0, 0x05, 0x80, 0x93}) // bias on
	m.Transfer([]byte{0x28, 0, 0x0B, 0x00, 0x01})
	// a first complete conversion leaves DONE=1 + a value in 0x70
	m.Transfer([]byte{0x28, 0, 0x0D, 0x00, 0x81})
	time.Sleep(3 * time.Millisecond)
	rx, _ := m.Transfer(lclRegRd(0, 0x70))
	first := int(rx[3])<<8 | int(rx[4])
	if first&0x400 == 0 || first&0x3FF == 0 {
		t.Fatalf("first conversion %#x", first)
	}
	if rx, _ := m.Transfer(lclRegRd(0, 0x0D)); rx[4] != 0x81 {
		t.Fatalf("START self-cleared: %x", rx)
	}
	// next START: DONE 0 on 0x70 only, previous VALUE still visible
	m.Transfer([]byte{0x28, 0, 0x0D, 0x00, 0x00})
	m.Transfer([]byte{0x28, 0, 0x0D, 0x00, 0x81})
	if rx, _ := m.Transfer(lclRegRd(0, 0x70)); int(rx[3])<<8|int(rx[4]) != first&0x3FF {
		t.Fatalf("in progress: want DONE=0 + old value %#x, got %x", first&0x3FF, rx)
	}
	if rx, _ := m.Transfer(lclRegRd(0, 0x60)); rx[3]&0x04 != 0 || rx[4] != 0 {
		t.Fatalf("unselected register touched: %x", rx)
	}
	m.Transfer([]byte{0x28, 0, 0x0D, 0x00, 0x00}) // restore before the end -> abort
	time.Sleep(3 * time.Millisecond)
	if rx, _ := m.Transfer(lclRegRd(0, 0x70)); rx[3]&0x04 != 0 {
		t.Fatalf("aborted conversion set DONE: %x", rx)
	}
	// OSC_FREQ scaling: 40 MHz takes 2x (checked on the model's deadline,
	// not with sleeps, so a loaded test machine cannot make it flaky)
	m.Transfer([]byte{0x28, 0, 0x0D, 0x01, 0x81}) // OSC_FREQ=1, OSC_EN, START
	m.mu.Lock()
	left := time.Until(m.chips[0].convEnd)
	m.mu.Unlock()
	if left < 2*ADCConvTime(0x6B30, 1)-200*time.Microsecond || left > 2*ADCConvTime(0x6B30, 1) {
		t.Fatalf("40 MHz conversion time %v", left)
	}
	time.Sleep(2*ADCConvTime(0x6B30, 1) + time.Millisecond)
	if rx, _ := m.Transfer(lclRegRd(0, 0x70)); rx[3]&0x04 == 0 {
		t.Fatalf("40 MHz never finished: %x", rx)
	}
}
