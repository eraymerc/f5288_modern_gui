package lib

import (
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"f5288gui/internal/ftdi"
)

type vec struct {
	Frames []struct {
		Fn    string         `json:"fn"`
		Args  []any          `json:"args"`
		Kw    map[string]any `json:"kw"`
		Hex   string         `json:"hex"`
		Error bool           `json:"error"`
	} `json:"frames"`
	Decode []struct {
		Hex string `json:"hex"`
		Str string `json:"str"`
	} `json:"decode"`
	Assess []struct {
		Hex       string   `json:"hex"`
		Tx        int      `json:"tx"`
		Forbidden []string `json:"forbidden"`
		Notes     []string `json:"notes"`
		Cls       string   `json:"cls"`
	} `json:"assess"`
	Phase []struct {
		Deg    float64 `json:"deg"`
		Code   int     `json:"code"`
		TxByte int     `json:"tx_byte"`
		RxByte int     `json:"rx_byte"`
	} `json:"phase"`
	Registers []struct {
		Offset       int    `json:"offset"`
		Name         string `json:"name"`
		Default      uint16 `json:"default"`
		Section      string `json:"section"`
		Readable     int    `json:"readable"`
		WritableMask uint16 `json:"writable_mask"`
		Fields       []struct {
			Name   string `json:"name"`
			Msb    int    `json:"msb"`
			Lsb    int    `json:"lsb"`
			Access string `json:"access"`
		} `json:"fields"`
	} `json:"registers"`
}

func load(t *testing.T) *vec {
	b, err := os.ReadFile("../../testdata/test_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vec
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return &v
}

func num(x any) int {
	switch v := x.(type) {
	case float64:
		return int(v)
	case bool:
		if v {
			return 1
		}
		return 0
	case string:
		if v == "H" {
			return 1
		}
		return 0
	}
	return 0
}

func kw(m map[string]any, k string, def int) int {
	if v, ok := m[k]; ok {
		return num(v)
	}
	return def
}

func TestFramesMatchPython(t *testing.T) {
	v := load(t)
	n := 0
	for i, f := range v.Frames {
		a := make([]int, len(f.Args))
		for k := range f.Args {
			a[k] = num(f.Args[k])
		}
		var b []byte
		var err error
		switch f.Fn {
		case "lcl_reg_rd":
			b, err = LclRegRd(a[0], a[1])
		case "lcl_reg_wr":
			b, err = LclRegWr(a[0], a[1], uint16(a[2]), kw(f.Kw, "latch", 1) == 1)
		case "gbl_reg_wr":
			b, err = GblRegWr(a[0], uint16(a[1]), kw(f.Kw, "latch", 1) == 1, kw(f.Kw, "subarray_en", 0) == 1, kw(f.Kw, "subarray", 0))
		case "lcl_lut_rd":
			b, err = LclLutRd(a[0], a[1], a[2], a[3])
		case "lcl_lut_wr":
			b, err = LclLutWr(a[0], a[1], a[2], a[3], uint16(a[4]))
		case "gbl_lut_wr":
			b, err = GblLutWr(a[0], a[1], a[2], uint16(a[3]))
		case "lcl_fst_bm_str":
			b, err = LclFstBmStr(a[0], a[1], a[2], a[3] == 1, kw(f.Kw, "latch", 1) == 1)
		case "gbl_fst_bm_str":
			b, err = GblFstBmStr(a[0], a[1], a[2] == 1, kw(f.Kw, "latch", 1) == 1, kw(f.Kw, "toggle_en", 0) == 1,
				kw(f.Kw, "subarray_en", 0) == 1, kw(f.Kw, "subarray", 0))
		}
		if f.Error {
			if err == nil {
				t.Fatalf("vector %d %s%v: expected range error, got %x", i, f.Fn, f.Args, b)
			}
			continue
		}
		if err != nil || hex.EncodeToString(b) != f.Hex {
			t.Fatalf("vector %d %s%v: %x (%v) != %s", i, f.Fn, f.Args, b, err, f.Hex)
		}
		n++
	}
	t.Logf("%d frames byte-identical to protocol.py", n)
}

func TestDescribeAndAssessMatchPython(t *testing.T) {
	v := load(t)
	for _, d := range v.Decode {
		b, _ := hex.DecodeString(d.Hex)
		if got := Describe(b); got != d.Str {
			t.Fatalf("describe %s: %q != %q", d.Hex, got, d.Str)
		}
	}
	for _, a := range v.Assess {
		b, _ := hex.DecodeString(a.Hex)
		got := Assess(b)
		if got.ClassName() != a.Cls || got.TxCount != a.Tx ||
			strings.Join(got.Forbidden, ",") != strings.Join(a.Forbidden, ",") ||
			strings.Join(got.Notes, ",") != strings.Join(a.Notes, ",") {
			t.Fatalf("assess %s: %+v vs %+v", a.Hex, got, a)
		}
	}
	if Assess([]byte{0, 0, 8, 0}).ClassName() != "forbidden" {
		t.Fatal("malformed frame not forbidden")
	}
}

func TestRegistersMatchPython(t *testing.T) {
	v := load(t)
	rs := Registers()
	if len(rs) != len(v.Registers) || len(rs) != 114 {
		t.Fatalf("count %d / %d", len(rs), len(v.Registers))
	}
	for i, pr := range v.Registers {
		r := rs[i]
		if r.Offset != pr.Offset || r.Name != pr.Name || r.Default != pr.Default || r.Section != pr.Section ||
			r.Readable != (pr.Readable == 1) || r.Writable != pr.WritableMask || len(r.Fields) != len(pr.Fields) {
			t.Fatalf("reg %s differs", pr.Name)
		}
		for k, f := range pr.Fields {
			g := r.Fields[k]
			if g.Name != f.Name || g.MSB != f.Msb || g.LSB != f.Lsb || g.Access != f.Access {
				t.Fatalf("%s.%s differs", r.Name, f.Name)
			}
		}
	}
	if RegByOffset(0x08).Name != "CHIP_ID" || RegByOffset(0x03) != nil {
		t.Fatal("lookup")
	}
	for _, p := range v.Phase {
		c := PhaseCodeDeg(p.Deg)
		if c != p.Code || int(TxPhaseByte(c, 0)) != p.TxByte || int(RxPhaseByte(c, 1)) != p.RxByte {
			t.Fatalf("phase %v: %d", p.Deg, c)
		}
	}
}

func TestGainAndBeam(t *testing.T) {
	if GainAttenDB(true, 255) != 0 || GainAttenDB(true, 12) != 29.2 || GainAttenDB(false, 3) != 15.5 {
		t.Fatal("gain ends")
	}
	if GainCodeForAtten(true, 16) != 123 {
		t.Fatal("gain inverse")
	}
	a := DefaultArray()
	if len(a.X) != 4 || math.Abs(a.X[1]-5.3534) > 1e-3 || a.FreqHz != 28e9 {
		t.Fatalf("default array %+v", a)
	}
	_, codes, _ := SteerPhases(a, 30, 0)
	if codes != [4]int{0, 48, 32, 16} {
		t.Fatalf("codes %v", codes)
	}
	if af := ArrayFactor(a, codes, nil, 30, 0); af < 0.999 {
		t.Fatalf("AF %v", af)
	}
	if est := EstimateAngle(a, codes, 0, 0.1); math.Abs(est-30) > 0.5 {
		t.Fatalf("estimate %v", est)
	}
}

// ---------------------------------------------------------------- Dev over the Go mock

func newMockDev(t *testing.T) (*Dev, *ftdi.Mock, *[]string) {
	m := ftdi.NewMock(RegTable())
	d, err := Open(m, 0)
	if err != nil {
		t.Fatal(err)
	}
	var log []string
	d.OnFrame = func(tx, rx []byte, err error) { log = append(log, hex.EncodeToString(tx)) }
	return d, m, &log
}

func TestDevReadOnlyByDefault(t *testing.T) {
	d, m, log := newMockDev(t)
	defer d.Close()
	id, err := d.ChipID()
	if err != nil || id != 0x1300 {
		t.Fatalf("chip id %#x %v", id, err)
	}
	err = d.WriteReg(0x06, 0x1100, true)
	if Code(err) != ErrLocked {
		t.Fatalf("expected locked, got %v", err)
	}
	if e := err.(*Error); hex.EncodeToString(e.Frame) != "2800061100" {
		t.Fatalf("blocked frame %x", e.Frame)
	}
	if len(m.Log) != 1 || len(*log) != 1 {
		t.Fatalf("only the CHIP_ID read may reach the bus: %v", *log)
	}
	// even with the C policy armed, the bus guard alone refuses
	d.mu.Lock()
	d.g.dev.policy.writes_armed = 1
	d.mu.Unlock()
	if err := d.WriteReg(0x06, 0x1100, true); Code(err) != ErrIO || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("bus guard: %v", err)
	}
}

func TestDevWritePathAndConfirm(t *testing.T) {
	d, _, _ := newMockDev(t)
	defer d.Close()
	d.SetPolicy(true, false)
	asked := 0
	answer := true
	d.Confirm = func(fr [][]byte, a Assessment) bool { asked++; return answer }
	d.SetConfirm(true)
	if err := d.WriteReg(0x20, 0x1F0F, true); Code(err) != ErrTX {
		t.Fatalf("ENV default must need TX: %v", err)
	}
	if err := d.WriteReg(0x0F, 0x0020, true); Code(err) != ErrForbidden {
		t.Fatalf("OTP_PROG: %v", err)
	}
	if asked != 0 {
		t.Fatal("confirm asked for a refused write")
	}
	if err := d.WriteReg(0x20, 0x000F, true); err != nil {
		t.Fatal(err)
	}
	if v, _ := d.ReadReg(0x20); v != 0x000F || asked != 1 {
		t.Fatalf("ENV %#x asked %d", v, asked)
	}
	answer = false
	if err := d.WriteReg(0x21, 0x1234, true); Code(err) != ErrCancelled {
		t.Fatalf("cancel: %v", err)
	}
	answer = true
	if err := d.WriteLUTEntry(PolH, 5, [4]uint16{1, 2, 3, 4}); err != nil {
		t.Fatal(err)
	}
	if v, _ := d.ReadLUT(3, PolH, 5); v != 3 {
		t.Fatalf("lut %d", v)
	}
	if err := d.BeamSteer(PolH, 5, false, true); err != nil {
		t.Fatal(err)
	}
	if v, _ := d.ReadReg(0x58); v != 3 {
		t.Fatalf("FBS loaded %d", v)
	}
	if err := d.BeamSteer(PolH, 5, true, true); Code(err) != ErrTX {
		t.Fatal("FBS TX not gated")
	}
	d.SetPolicy(true, true)
	if err := d.SetTRX(PolV, true); err != nil {
		t.Fatal(err)
	}
	if err := d.WriteReg(0x0F, 0x0020, true); Code(err) != ErrForbidden {
		t.Fatal("OTP must stay forbidden with TX allowed")
	}
	if err := d.Strobe(); err != nil { // STROBE_PROG = 0 (latch): fine
		t.Fatal(err)
	}
}

func TestDevSensorsOnMock(t *testing.T) {
	d, _, _ := newMockDev(t)
	defer d.Close()
	if _, err := d.ReadTempCode(); Code(err) != ErrLocked {
		t.Fatal("sensor must need writes armed")
	}
	d.SetPolicy(true, false)
	code, err := d.ReadTempCode()
	if err != nil {
		t.Fatal(err)
	}
	if temp := 0.7715*float64(code) - 263; temp < 25 || temp > 37 {
		t.Fatalf("temp %v", temp)
	}
	if v, _ := d.ReadReg(0x0D); v != 0 {
		t.Fatalf("ADC_CTRL not restored: %#x", v)
	}
	pd, err := d.ReadPdetCodes(3)
	if err != nil || pd[0] == 0 || pd[7] == 0 {
		t.Fatalf("pdet %v %v", pd, err)
	}
	if v, _ := d.ReadReg(0x07); v != 0x0630 {
		t.Fatalf("SENS_CTRL not restored: %#x", v)
	}
}

func TestDevClosedIsSafe(t *testing.T) {
	d, _, _ := newMockDev(t)
	d.Close()
	d.SetPolicy(true, true)
	d.SetConfirm(true)
	if a, tx := d.Policy(); a || tx || d.Chip() != 0 || d.WritesSent() != 0 {
		t.Fatal("closed device state")
	}
	if _, err := d.ReadReg(8); err == nil {
		t.Fatal("read on closed device")
	}
	d.Close()
}
