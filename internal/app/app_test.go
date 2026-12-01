package app

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"f5288gui/internal/ftdi"
	"f5288gui/internal/lib"
)

// fakeUI records events and answers dialogs.
type fakeUI struct {
	mu       sync.Mutex
	events   map[string][]any
	savePath string
	openPath string
	confirm  bool
	asked    int
}

func newUI() *fakeUI { return &fakeUI{events: map[string][]any{}, confirm: true} }

func (u *fakeUI) Emit(e string, d any) {
	u.mu.Lock()
	u.events[e] = append(u.events[e], d)
	u.mu.Unlock()
}
func (u *fakeUI) SaveFile(_, _, _ string) (string, error) { return u.savePath, nil }
func (u *fakeUI) OpenFile(_, _ string) (string, error)    { return u.openPath, nil }
func (u *fakeUI) Confirm(_, _ string) bool                { u.asked++; return u.confirm }

func (u *fakeUI) lastEvent(name string) any {
	u.mu.Lock()
	defer u.mu.Unlock()
	if l := u.events[name]; len(l) > 0 {
		return l[len(l)-1]
	}
	return nil
}

func (u *fakeUI) frames() []SpiFrame {
	u.mu.Lock()
	defer u.mu.Unlock()
	var out []SpiFrame
	for _, e := range u.events["spi:frame"] {
		out = append(out, e.(SpiFrame))
	}
	return out
}

func connectMock(t *testing.T) (*App, *fakeUI) {
	ui := newUI()
	a := New(ui)
	// never touch the user's real config in tests
	a.cfgPath = filepath.Join(t.TempDir(), "f5288-control", "config.json")
	a.cal = defaultTempCal()
	a.listFTDI = func() ([]ftdi.DeviceInfo, error) { return nil, errors.New("no usb in tests") }
	chip, err := a.Connect("mock")
	if err != nil {
		t.Fatal(err)
	}
	if chip.ChipID != 0x1300 || chip.FreqGHz != 28 || chip.BaseRev != 3 || chip.Backend != "mock" {
		t.Fatalf("chip %+v", chip)
	}
	return a, ui
}

func TestListAndConnect(t *testing.T) {
	a := New(newUI())
	a.listFTDI = func() ([]ftdi.DeviceInfo, error) {
		return []ftdi.DeviceInfo{{Serial: "FT9EXKR7", Description: "DUAL RS232-HS", Driver: "ftdi_sio"}}, nil
	}
	d := a.ListDevices()
	if len(d) != 2 || d[0].ID != "ftdi:FT9EXKR7" || d[1].ID != "mock" || d[1].Kind != "mock" {
		t.Fatalf("%+v", d)
	}
	// a bus where nobody answers at address 0 must not connect
	a.openFTDI = func(string) (ftdi.SPI, float64, error) { return ftdi.NewMock(lib.RegTable(), 5), 1e6, nil }
	if _, err := a.Connect("ftdi:FT9EXKR7"); err == nil || !strings.Contains(err.Error(), "0xFFFF") {
		t.Fatalf("expected no-chip error, got %v", err)
	}
	if a.GetStatus().Connected {
		t.Fatal("connected without chip")
	}
	a.openFTDI = func(string) (ftdi.SPI, float64, error) { return ftdi.NewMock(lib.RegTable(), 0), 1e6, nil }
	c, err := a.Connect("ftdi:FT9EXKR7")
	if err != nil || c.SpiHz != 1e6 || !a.GetStatus().Connected || a.GetStatus().Device.Kind != "ftdi" {
		t.Fatalf("%+v %v", c, err)
	}
	a.Disconnect()
	if a.GetStatus().Connected {
		t.Fatal("still connected")
	}
}

func TestReadOnlyDefaultAndBlockedLog(t *testing.T) {
	a, ui := connectMock(t)
	defer a.Disconnect()
	st := a.GetStatus()
	if st.WritesArmed || st.TxAllowed {
		t.Fatal("must start read-only")
	}
	if n := len(a.ReadAll()); n != 114 {
		t.Fatalf("ReadAll %d", n)
	}
	r := a.WriteRegister(0x06, 0x1100)
	if r.OK || !strings.Contains(r.Error, "not armed") {
		t.Fatalf("%+v", r)
	}
	fr := ui.frames()
	last := fr[len(fr)-1]
	if !last.Blocked || last.Hex != "2800061100" || last.Mode != "LCL_REG_WR" {
		t.Fatalf("blocked frame not logged: %+v", last)
	}
	for _, f := range fr {
		if f.Dir == "tx" && !f.Blocked && f.Mode != "LCL_REG_RD" && f.Mode != "LCL_LUT_RD" {
			t.Fatalf("write reached the bus while read-only: %+v", f)
		}
	}
	if _, err := a.SetTxAllowed(true); err == nil {
		t.Fatal("TX allowed without arming")
	}
	if _, err := a.ReadTemperature(); err == nil {
		t.Fatal("sensor without arming")
	}
}

func TestArmedWritesAndSafety(t *testing.T) {
	a, ui := connectMock(t)
	defer a.Disconnect()
	if _, err := a.SetWritesArmed(true); err != nil {
		t.Fatal(err)
	}
	wc, _ := a.ClassifyWrite(0x20, 0x1F0F)
	if wc.Class != "tx" || len(wc.Reasons) == 0 {
		t.Fatalf("%+v", wc)
	}
	if wc, _ := a.ClassifyWrite(0x0F, 0x0020); wc.Class != "forbidden" {
		t.Fatalf("%+v", wc)
	}
	if r := a.WriteRegister(0x20, 0x1F0F); r.OK || r.Class.Class != "tx" {
		t.Fatalf("TX write passed: %+v", r)
	}
	if r := a.WriteRegister(0x06, 0x1100); !r.OK {
		t.Fatalf("%+v", r)
	}
	if v := a.ReadRegister(0x06); v.Value != 0x1100 {
		t.Fatalf("%+v", v)
	}
	res, err := a.ProgramDefaults()
	if err != nil || len(res) == 0 || !res[0].OK {
		t.Fatalf("%v %v", res, err)
	}
	if v := a.ReadRegister(0x20); v.Value != 0x000F {
		t.Fatalf("ENV TX bits must be masked: %#x", v.Value)
	}
	a.SetTxAllowed(true)
	if r := a.WriteRegister(0x0F, 0x0020); r.OK || r.Class.Class != "forbidden" {
		t.Fatalf("OTP_PROG must stay forbidden: %+v", r)
	}
	// confirm every write: flag only, the UI prompts; the backend never asks
	if st := a.SetConfirmEveryWrite(true); !st.ConfirmEveryWrite {
		t.Fatal("flag not in status")
	}
	ui.confirm = false
	if r := a.WriteRegister(0x06, 0x0000); !r.OK || ui.asked != 0 {
		t.Fatalf("%+v asked %d", r, ui.asked)
	}
	// disarm clears TX
	st, _ := a.SetWritesArmed(false)
	if st.WritesArmed || st.TxAllowed {
		t.Fatalf("%+v", st)
	}
	if len(ui.events["status"]) < 4 {
		t.Fatal("status events missing")
	}
}

func TestChannelsAndBeam(t *testing.T) {
	a, _ := connectMock(t)
	defer a.Disconnect()
	ch, err := a.GetChannels()
	if err != nil || len(ch) != 8 || ch[0].Pol != "V" || ch[4].Pol != "H" || ch[7].Ch != 4 {
		t.Fatalf("%+v %v", ch, err)
	}
	// recommended defaults: VLUT = 0x000F (all channel bits on), V_EN = 0
	if !ch[0].Enabled || ch[0].PolEnabled {
		t.Fatalf("defaults: %+v", ch[0])
	}
	a.SetWritesArmed(true)
	c, err := a.SetChannel("V", 2, "rx", true, 90, -3)
	if err != nil || !c.Enabled || c.PolEnabled || c.PhaseCode != 16 || c.PhaseDeg != 90 || c.GainDb > -2.9 || c.GainDb < -3.1 {
		t.Fatalf("%+v %v", c, err)
	}
	if _, err := a.SetPolarization("H", true, "tx"); err == nil {
		t.Fatal("TX polarization without TX allowed")
	}
	cs, err := a.SetPolarization("H", true, "rx")
	if err != nil || cs[4].Mode != "rx" || !cs[4].Enabled {
		t.Fatalf("%+v %v", cs, err)
	}
	p, err := a.PreviewSteer(30, 0)
	if err != nil || len(p.Pattern) != 181 || p.PhaseCodes[1] != 48 || p.AchievedThetaDeg < 29 || p.AchievedThetaDeg > 31 {
		t.Fatalf("%+v %v", p, err)
	}
	cs, err = a.Steer("V", "rx", 30, 0)
	if err != nil || cs[1].PhaseCode != 48 || cs[1].GainCode != c.GainCode {
		t.Fatalf("%+v %v", cs, err)
	}
	entries, err := a.BuildLut([]Angle{{-30, 0}, {0, 0}, {30, 0}})
	if err != nil || len(entries) != 3 || entries[2].PhaseCodes[3] != 16 {
		t.Fatalf("%+v %v", entries, err)
	}
	if r := a.WriteLut("V", "rx", entries); !r.OK {
		t.Fatalf("%+v", r)
	}
	if v := a.ReadLut("V", 2, 2); !v.OK || v.Value != int(lib.SetWord(lib.RxPhaseByte(48, 1), 255)) {
		t.Fatalf("%+v", v)
	}
	if r := a.FastBeamStep("V", "rx", 2); !r.OK {
		t.Fatalf("%+v", r)
	}
	if r := a.FastBeamStep("V", "tx", 2); r.OK || r.Class.Class != "tx" {
		t.Fatalf("FBS TX not gated: %+v", r)
	}
	ch, _ = a.GetChannels()
	if ch[3].PhaseCode != 16 {
		t.Fatalf("FBS did not load LUT: %+v", ch[3])
	}
	if _, err := a.SetArray(ArrayConfig{FreqGHz: 28, Elements: []Element{{0, 0}, {5, 0}}}); err != nil {
		t.Fatal(err)
	}
	if p, _ := a.PreviewSteer(0, 0); len(p.PhaseCodes) != 2 {
		t.Fatal("array size not applied")
	}
}

func TestSensorsOnMock(t *testing.T) {
	a, _ := connectMock(t)
	defer a.Disconnect()
	a.SetWritesArmed(true)
	// mock powers up like the EVB: MBIAS 0x8090, bias off -> BIAS_OFF, nothing written
	if v := a.ReadRegister(0x05); v.Value != 0x8090 {
		t.Fatalf("mock MBIAS %#x", v.Value)
	}
	if _, err := a.ReadTemperature(); err == nil || !strings.HasPrefix(err.Error(), "BIAS_OFF:") {
		t.Fatalf("expected BIAS_OFF, got %v", err)
	}
	// PD with TX off: TX_OFF info, not an error (clarification 9)
	if pd, err := a.ReadPowerDetectors("V"); err != nil || len(pd) != 4 || pd[0].Valid ||
		!strings.HasPrefix(pd[0].Note, "TX_OFF:") {
		t.Fatalf("expected TX_OFF, got %+v %v", pd, err)
	}
	if v := a.ReadRegister(0x0D); v.Value != 0 {
		t.Fatal("ADC started with bias off")
	}
	if r := a.WriteRegister(0x05, 0x8093); !r.OK {
		t.Fatal(r.Error)
	}
	s, err := a.ReadTemperature()
	if err != nil || s.Unit != "°C" || s.Value < 25 || s.Value > 37 || !s.Valid {
		t.Fatalf("%+v %v", s, err)
	}
	pd, err := a.ReadPowerDetectors("H")
	if err != nil || len(pd) != 4 || pd[0].Name != "PD_H1" || pd[0].Unit != "dBm" || !strings.HasPrefix(pd[0].Note, "TX_OFF:") {
		t.Fatalf("%+v %v", pd, err)
	}
	b, err := json.Marshal(pd)
	if err != nil || strings.Contains(string(b), "Inf") {
		t.Fatal("non-JSON value")
	}
}

func TestProfilesAndCSV(t *testing.T) {
	a, ui := connectMock(t)
	defer a.Disconnect()
	dir := t.TempDir()
	ui.savePath = filepath.Join(dir, "p.json")
	if p, err := a.SaveProfile(); err != nil || p != ui.savePath {
		t.Fatal(err)
	}
	a.SetWritesArmed(true)
	a.WriteRegister(0x05, 0x8093)
	ui.openPath = ui.savePath
	d, err := a.DiffProfile()
	if err != nil || len(d) != 1 || d[0].Addr != 5 || d[0].Current != 0x8093 || d[0].Other != 0x8090 {
		t.Fatalf("%+v %v", d, err)
	}
	if _, err := a.LoadProfile(); err != nil {
		t.Fatal(err)
	}
	if v := a.ReadRegister(0x05); v.Value != 0x8090 {
		t.Fatalf("profile not applied: %#x", v.Value)
	}
	if d, _ := a.DiffProfile(); len(d) != 0 {
		t.Fatalf("diff after load: %+v", d)
	}
	ui.savePath = filepath.Join(dir, "dump.csv")
	if _, err := a.ExportCSV(); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(ui.savePath)
	lines := strings.Split(strings.TrimSpace(string(b)), "\r\n")
	if len(lines) != 115 || !strings.HasPrefix(lines[0], "offset,name,value,recommended_default") {
		t.Fatalf("csv %d lines", len(lines))
	}
	ui.savePath, ui.openPath = "", ""
	if p, err := a.ExportCSV(); p != "" || err == nil || err.Error() != "cancelled" {
		t.Fatalf("ExportCSV cancel: %q %v", p, err)
	}
	if _, err := a.SaveProfile(); err == nil || err.Error() != "cancelled" {
		t.Fatalf("SaveProfile cancel: %v", err)
	}
	if _, err := a.LoadProfile(); err == nil || err.Error() != "cancelled" {
		t.Fatalf("LoadProfile cancel: %v", err)
	}
	if _, err := a.DiffProfile(); err == nil || err.Error() != "cancelled" {
		t.Fatalf("DiffProfile cancel: %v", err)
	}
}

func TestRegisterMapContract(t *testing.T) {
	a := New(nil)
	m := a.RegisterMap()
	if len(m) != 114 || m[0].Name != "CTRL_CFG" || m[0].Access != "RW" {
		t.Fatalf("%+v", m[0])
	}
	b, _ := json.Marshal(m[6]) // CHIP_ID (offsets 0x03/0x04 undefined)
	for _, k := range []string{`"addr":8`, `"name":"CHIP_ID"`, `"access":"RO"`, `"default":4864`, `"fields":[`, `"msb":15`} {
		if !strings.Contains(string(b), k) {
			t.Fatalf("json %s lacks %s", b, k)
		}
	}
	if r := a.ReadRegister(8); r.OK || r.Error == "" {
		t.Fatal("read without device")
	}
}

func TestPlausibilityRules(t *testing.T) {
	cal := defaultTempCal()
	if r := tempRead(376, cal); !r.Valid || r.Value < 26 || r.Value > 28 || !strings.Contains(r.Note, "uncalibrated") {
		t.Fatalf("%+v", r)
	}
	if r := tempRead(1000, cal); r.Valid || !strings.Contains(r.Note, "saturated") {
		t.Fatalf("code 1000 must be invalid: %+v", r)
	}
	if r := tempRead(990, cal); r.Valid || !strings.Contains(r.Note, "outside") { // 500.8 C, the reported bug
		t.Fatalf("500 C must be invalid: %+v", r)
	}
	if r := tempRead(288, cal); r.Valid { // -40.8 C
		t.Fatalf("below -40 C must be invalid: %+v", r)
	}
	if r := tempRead(500, TempCal{T0: -300, Calibrated: true}); !r.Valid || r.Value != 85.8 || r.Note != "" {
		t.Fatalf("calibrated T0 not used: %+v", r)
	}
	if r := pdRead("PD_V1", 0); r.Valid || r.Value != 0 {
		t.Fatalf("%+v", r)
	}
	if r := pdRead("PD_V1", 1023); r.Valid {
		t.Fatalf("%+v", r)
	}
	if r := pdRead("PD_V1", 512); !r.Valid || r.Unit != "dBm" {
		t.Fatalf("%+v", r)
	}
}

func TestTemperatureCalibration(t *testing.T) {
	a, ui := connectMock(t)
	defer a.Disconnect()
	if c := a.GetTempCalibration(); c.T0 != -263 || c.Calibrated {
		t.Fatalf("%+v", c)
	}
	// not armed -> NOT_STANDBY
	if _, err := a.CalibrateTemperature(25); err == nil || !strings.HasPrefix(err.Error(), "NOT_STANDBY:") {
		t.Fatalf("%v", err)
	}
	a.SetWritesArmed(true)
	// bias off (mock power-on) -> NOT_STANDBY
	if _, err := a.CalibrateTemperature(25); err == nil || !strings.HasPrefix(err.Error(), "NOT_STANDBY:") ||
		!strings.Contains(err.Error(), "bias") {
		t.Fatalf("%v", err)
	}
	a.WriteRegister(0x05, 0x8093)
	// an enabled RF channel (V_EN with ENV blocks on) -> NOT_STANDBY
	a.WriteRegister(0x20, 0x000F)
	a.WriteRegister(0x00, 0x0001)
	if _, err := a.CalibrateTemperature(25); err == nil || !strings.HasPrefix(err.Error(), "NOT_STANDBY:") ||
		!strings.Contains(err.Error(), "RF channels") {
		t.Fatalf("%v", err)
	}
	if _, err := a.CalibrateTemperature(400); err == nil {
		t.Fatal("known temperature out of range accepted")
	}
	a.WriteRegister(0x00, 0x0000)
	c, err := a.CalibrateTemperature(25)
	if err != nil || !c.Calibrated || c.KnownC != 25 || c.Code == 0 {
		t.Fatalf("%+v %v", c, err)
	}
	if want := 25 - 0.7715*float64(c.Code); math.Abs(c.T0-want) > 1e-3 {
		t.Fatalf("T0 %v want %v", c.T0, want)
	}
	// subsequent reads use the stored T0 (mock die is ~31 C, calibrated to 25 C)
	s, err := a.ReadTemperature()
	if err != nil || s.Value < 22 || s.Value > 28 || !s.Valid {
		t.Fatalf("%+v %v", s, err)
	}
	// persisted in the config file and reloaded by a new App
	b, err := os.ReadFile(a.cfgPath)
	if err != nil || !strings.Contains(string(b), `"calibrated": true`) {
		t.Fatalf("config %s %v", b, err)
	}
	a2 := New(nil)
	a2.cfgPath = a.cfgPath
	a2.loadConfig()
	if a2.GetTempCalibration() != c {
		t.Fatalf("reload %+v != %+v", a2.GetTempCalibration(), c)
	}
	// included in profiles: save, reset, load -> restored
	ui.savePath = filepath.Join(t.TempDir(), "p.json")
	if _, err := a.SaveProfile(); err != nil {
		t.Fatal(err)
	}
	pb, _ := os.ReadFile(ui.savePath)
	if !strings.Contains(string(pb), `"tempCal"`) {
		t.Fatal("profile lacks tempCal")
	}
	if r, err := a.ResetTempCalibration(); err != nil || r.T0 != -263 || r.Calibrated {
		t.Fatalf("%+v %v", r, err)
	}
	ui.openPath = ui.savePath
	if _, err := a.LoadProfile(); err != nil {
		t.Fatal(err)
	}
	if a.GetTempCalibration() != c {
		t.Fatalf("profile did not restore calibration: %+v", a.GetTempCalibration())
	}
}

// Clarification 4: SetChannel(enabled) touches only that channel's own
// enable bit (VLUT[1] for V2, datasheet 8.2) - never V1/V3/V4, CTRL_CFG or ENV.
func TestSetChannelEnableOnlyOwnBit(t *testing.T) {
	a, ui := connectMock(t)
	defer a.Disconnect()
	a.SetWritesArmed(true)
	a.WriteRegister(0x01, 0x000D) // V1, V3, V4 on; V2 off
	a.WriteRegister(0x20, 0x000F) // ENV: RX blocks only
	snap := func() (ctrl, vlut, hlut, env, enh int) {
		return a.ReadRegister(0x00).Value, a.ReadRegister(0x01).Value, a.ReadRegister(0x02).Value,
			a.ReadRegister(0x20).Value, a.ReadRegister(0x30).Value
	}
	c0, v0, h0, e0, n0 := snap()
	before := len(ui.frames())
	cs, err := a.SetChannel("V", 2, "rx", true, 0, 0)
	if err != nil || !cs.Enabled || cs.PolEnabled {
		t.Fatalf("%+v %v", cs, err)
	}
	c1, v1, h1, e1, n1 := snap()
	if v1 != v0|0x2 || c1 != c0 || h1 != h0 || e1 != e0 || n1 != n0 {
		t.Fatalf("enable V2: CTRL %#x->%#x VLUT %#x->%#x HLUT %#x->%#x ENV %#x->%#x ENH %#x->%#x",
			c0, c1, v0, v1, h0, h1, e0, e1, n0, n1)
	}
	// only LCL_REG_WR to VLUT (0x01) and to V2's RX SET register (0x44) were sent
	for _, f := range ui.frames()[before:] {
		if f.Dir == "tx" && f.Mode == "LCL_REG_WR" && !strings.HasPrefix(f.Hex, "280001") && !strings.HasPrefix(f.Hex, "280044") {
			t.Fatalf("unexpected write %s %s", f.Hex, f.Decoded)
		}
	}
	ch, _ := a.GetChannels()
	for i, want := range []bool{true, true, true, true} {
		if ch[i].Enabled != want || ch[i].PolEnabled {
			t.Fatalf("V%d %+v", i+1, ch[i])
		}
	}
	// disabling V3 leaves V1, V2, V4
	if _, err := a.SetChannel("V", 3, "rx", false, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, v, _, _, _ := snap(); v != 0x000B {
		t.Fatalf("disable V3: VLUT %#x", v)
	}
	// only SetPolarization changes V_EN
	if cs, _ := a.SetPolarization("V", true, "rx"); !cs[0].PolEnabled || a.ReadRegister(0x00).Value&1 != 1 {
		t.Fatal("SetPolarization did not set V_EN")
	}
}

func TestPatternFloorAndTimestamps(t *testing.T) {
	a, ui := connectMock(t)
	defer a.Disconnect()
	p, _ := a.PreviewSteer(0, 0)
	minDB := 0.0
	for _, pt := range p.Pattern {
		if pt.DB < minDB {
			minDB = pt.DB
		}
	}
	if len(p.Pattern) != 181 || p.Pattern[0].ThetaDeg != -90 || p.Pattern[180].ThetaDeg != 90 || minDB != -40 {
		t.Fatalf("pattern %d points, min %v", len(p.Pattern), minDB)
	}
	f := ui.frames()[0]
	if now := float64(time.Now().UnixMilli()); f.Ts < now-60000 || f.Ts > now+1000 {
		t.Fatalf("ts %v not unix ms", f.Ts)
	}
}

// F6: Program defaults never writes OTP_CTRL (0x0F) or PCM_CTRL (0x10).
func TestProgramDefaultsSkipsOTPAndPCM(t *testing.T) {
	a, ui := connectMock(t)
	defer a.Disconnect()
	a.SetWritesArmed(true)
	before := len(ui.frames())
	res, err := a.ProgramDefaults()
	if err != nil || len(res) == 0 || !res[0].OK {
		t.Fatalf("%v %v", res, err)
	}
	n := 0
	for _, f := range ui.frames()[before:] {
		if f.Dir == "tx" && f.Mode == "LCL_REG_WR" {
			n++
			if strings.HasPrefix(f.Hex, "28000f") || strings.HasPrefix(f.Hex, "280010") {
				t.Fatalf("defaults wrote %s %s", f.Hex, f.Decoded)
			}
		}
	}
	if n != len(res) || n == 0 {
		t.Fatalf("%d writes for %d results", n, len(res))
	}
}

// F1/F2 end to end: after Program defaults (ADC_CLK 0x6B30, ~1 ms per
// conversion) the temperature is a real value, not code 0 (-263 C).
func TestTemperatureAfterDefaultsTimedADC(t *testing.T) {
	a, _ := connectMock(t)
	defer a.Disconnect()
	a.SetWritesArmed(true)
	if _, err := a.ProgramDefaults(); err != nil {
		t.Fatal(err)
	}
	if v := a.ReadRegister(0x0E); v.Value != 0x6B30 {
		t.Fatalf("ADC_CLK %#x", v.Value)
	}
	for i := 0; i < 3; i++ {
		s, err := a.ReadTemperature()
		if err != nil || !s.Valid || s.Raw == 0 || s.Value < 25 || s.Value > 37 {
			t.Fatalf("read %d: %+v %v", i, s, err)
		}
	}
	// make V transmit: TX allowed, ENV TX blocks, V_EN + V_TRn
	a.SetTxAllowed(true)
	if r := a.WriteRegister(0x20, 0x1F0F); !r.OK {
		t.Fatal(r.Error)
	}
	if _, err := a.SetPolarization("V", true, "tx"); err != nil {
		t.Fatal(err)
	}
	pd, err := a.ReadPowerDetectors("V")
	if err != nil || len(pd) != 4 || pd[0].Raw == 0 || !pd[0].Valid || pd[0].Note != "" {
		t.Fatalf("%+v %v", pd, err)
	}
	if v := a.ReadRegister(0x0D); v.Value&1 != 0 {
		t.Fatalf("ADC_CTRL restored with START set: %#x", v.Value)
	}
	if r := tempRead(0, defaultTempCal()); r.Valid {
		t.Fatal("code 0 must be invalid")
	}
}

// Clarification 9: with TX off no ADC is started and nothing is written.
func TestPowerDetectorsTxOffNoWrites(t *testing.T) {
	a, ui := connectMock(t)
	defer a.Disconnect()
	a.SetWritesArmed(true)
	a.WriteRegister(0x05, 0x8093)
	for _, st := range []struct {
		ctrl, env int
		name      string
	}{{0x0000, 0x1F0F, "pol disabled"}, {0x0001, 0x1F0F, "V enabled but RX"}} {
		a.WriteRegister(0x20, st.env)
		a.WriteRegister(0x00, st.ctrl)
		before := len(ui.frames())
		pd, err := a.ReadPowerDetectors("V")
		if err != nil || len(pd) != 4 {
			t.Fatalf("%s: %+v %v", st.name, pd, err)
		}
		for _, r := range pd {
			if r.Valid || r.Raw != 0 || !strings.HasPrefix(r.Note, "TX_OFF:") {
				t.Fatalf("%s: %+v", st.name, r)
			}
		}
		for _, f := range ui.frames()[before:] {
			if f.Dir == "tx" && f.Mode != "LCL_REG_RD" {
				t.Fatalf("%s: write emitted %s %s", st.name, f.Hex, f.Decoded)
			}
		}
	}
	// TX on but no ENV TX blocks: still TX_OFF
	a.SetTxAllowed(true)
	a.WriteRegister(0x20, 0x000F)
	a.WriteRegister(0x00, 0x0005)
	if pd, _ := a.ReadPowerDetectors("V"); !strings.HasPrefix(pd[0].Note, "TX_OFF:") {
		t.Fatalf("no TX blocks: %+v", pd[0])
	}
}
