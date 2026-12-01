// Package app is the Wails-bound backend (docs/api_contract.md).
//
// Every hardware action goes through f5288_lib (cgo, internal/lib): the C
// single write path enforces writes-armed / TX-allowed / forbidden bits, the
// transport (internal/ftdi) independently refuses every non-read frame while
// writes are not armed.  The UI confirms *before* enabling the setters and
// owns the optional "confirm every write" prompt (api_contract.md
// clarification 3); the backend only keeps that flag for Status.
package app

import (
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"f5288gui/internal/ftdi"
	"f5288gui/internal/lib"
)

// UI is what the backend needs from the window system (Wails in the app,
// a fake in tests).
type UI interface {
	Emit(event string, data any)
	SaveFile(title, defaultName, pattern string) (string, error)
	OpenFile(title, pattern string) (string, error)
}

type nopUI struct{}

func (nopUI) Emit(string, any)                                {}
func (nopUI) SaveFile(string, string, string) (string, error) { return "", nil }
func (nopUI) OpenFile(string, string) (string, error)         { return "", nil }

// App is bound to the frontend as window.go.app.App.
type App struct {
	mu          sync.Mutex
	ui          UI
	dev         *lib.Dev
	bus         ftdi.SPI
	device      *DeviceInfo
	chip        *ChipInfo
	armed       bool
	tx          bool
	confirmEach bool
	array       lib.Array
	cal         TempCal    // temperature calibration (datasheet 5.1)
	mdev        *lib.Dev   // second handle on the same chip for MCP calls (origin "mcp")
	spiLog      []SpiFrame // last spiLogMax frames (f5288://spi-log)
	mcp         mcpState   // see mcp.go
	lastPhi     float64    // phi plane of the last PreviewSteer / Steer (live beam cut)
	cfgPath     string     // persisted app config (TempCal), "" = not persisted

	// injectable for tests
	listFTDI func() ([]ftdi.DeviceInfo, error)
	openFTDI func(serial string) (ftdi.SPI, float64, error)
}

// New creates the backend (no device opened: the app never auto-connects).
func New(ui UI) *App {
	if ui == nil {
		ui = nopUI{}
	}
	a := &App{ui: ui, array: lib.DefaultArray(), listFTDI: ftdi.List, cal: defaultTempCal(),
		cfgPath: defaultConfigPath(),
		openFTDI: func(serial string) (ftdi.SPI, float64, error) {
			m, err := ftdi.Open(serial, ftdi.DefaultPinMap(), 1e6)
			if err != nil {
				return nil, 0, err
			}
			return m, m.Frequency(), nil
		}}
	a.loadConfig()
	return a
}

// SetUI replaces the UI (called at Wails start-up).  Not a bound method
// because it is a package function.
func SetUI(a *App, ui UI) { a.mu.Lock(); a.ui = ui; a.mu.Unlock() }

// Shutdown releases the device (re-attaches ftdi_sio on Linux).
func Shutdown(a *App) { StopMCP(a); a.Disconnect() }

func (a *App) uiRef() UI { a.mu.Lock(); defer a.mu.Unlock(); return a.ui }

func (a *App) emitError(err error) {
	if err != nil {
		a.uiRef().Emit("error", ErrorEvent{Message: err.Error()})
	}
}

func (a *App) statusLocked() Status {
	return Status{Connected: a.dev != nil, Device: a.device, Chip: a.chip, WritesArmed: a.armed,
		TxAllowed: a.tx, ConfirmEveryWrite: a.confirmEach, MCP: a.mcpStatusLocked()}
}

func (a *App) emitStatus() Status {
	a.mu.Lock()
	s := a.statusLocked()
	ui := a.ui
	a.mu.Unlock()
	ui.Emit("status", s)
	return s
}

var errNotConnected = errors.New("not connected")

// defaultsSkip: registers ProgramDefaults never writes (OTP_CTRL, PCM_CTRL).
var defaultsSkip = map[int]bool{0x0F: true, 0x10: true}

// errCancelled: a file dialog was cancelled (clarification 5; UI shows nothing).
var errCancelled = errors.New("cancelled")

const patternFloorDB = -40.0

func (a *App) device_() (*lib.Dev, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.dev == nil {
		return nil, errNotConnected
	}
	return a.dev, nil
}

func polIndex(p string) (int, error) {
	switch strings.ToUpper(p) {
	case "V":
		return lib.PolV, nil
	case "H":
		return lib.PolH, nil
	}
	return 0, fmt.Errorf("polarization must be \"V\" or \"H\", got %q", p)
}

func polName(p int) string {
	if p == lib.PolH {
		return "H"
	}
	return "V"
}

func modeTX(m string) (bool, error) {
	switch strings.ToLower(m) {
	case "rx":
		return false, nil
	case "tx":
		return true, nil
	}
	return false, fmt.Errorf("mode must be \"rx\" or \"tx\", got %q", m)
}

// ------------------------------------------------------------------ SPI log

func nowMs() float64 { return float64(time.Now().UnixNano()) / 1e6 }

const (
	originUI  = "ui"
	originMCP = "mcp"
	spiLogMax = 500 // f5288://spi-log keeps the last 500 frames
)

// emitFrame sends a frame to the UI and keeps it for the MCP spi-log resource.
func (a *App) emitFrame(f SpiFrame) {
	a.mu.Lock()
	a.spiLog = append(a.spiLog, f)
	if len(a.spiLog) > spiLogMax {
		a.spiLog = append([]SpiFrame(nil), a.spiLog[len(a.spiLog)-spiLogMax:]...)
	}
	ui := a.ui
	a.mu.Unlock()
	ui.Emit("spi:frame", f)
}

func (a *App) frameLogger(origin string) func(tx, rx []byte, err error) {
	return func(tx, rx []byte, err error) { a.onFrame(origin, tx, rx, err) }
}

func (a *App) onFrame(origin string, tx, rx []byte, err error) {
	as := lib.Assess(tx)
	f := SpiFrame{Ts: nowMs(), Dir: "tx", Hex: hex.EncodeToString(tx), Mode: lib.ModeName(int(tx[0] >> 5)),
		Decoded: lib.Describe(tx), Class: as.ClassName(), Blocked: err != nil, Origin: origin}
	if err != nil {
		f.Decoded += " -- refused: " + err.Error()
	}
	a.emitFrame(f)
	if err == nil && rx != nil {
		r := SpiFrame{Ts: nowMs(), Dir: "rx", Hex: hex.EncodeToString(rx), Mode: f.Mode, Class: f.Class, Origin: origin}
		if ftdi.IsReadMode(tx) && len(rx) == 5 {
			r.Decoded = fmt.Sprintf("data=0x%04X", int(rx[3])<<8|int(rx[4]))
		}
		a.emitFrame(r)
	}
}

// logBlocked emits a blocked frame refused by the C write path.
func (a *App) logBlocked(err error) { a.logBlockedFrom(err, originUI) }

func (a *App) logBlockedFrom(err error, origin string) {
	var e *lib.Error
	if !errors.As(err, &e) || len(e.Frame) == 0 {
		return
	}
	a.emitFrame(SpiFrame{Ts: nowMs(), Dir: "tx", Hex: hex.EncodeToString(e.Frame),
		Mode: lib.ModeName(int(e.Frame[0] >> 5)), Decoded: lib.Describe(e.Frame) + " -- blocked: " + err.Error(),
		Class: lib.Assess(e.Frame).ClassName(), Blocked: true, Origin: origin})
}

// ------------------------------------------------------------------ connection

func backendName() string {
	if runtime.GOOS == "linux" {
		return "usbfs"
	}
	return "d2xx"
}

// ListDevices lists FT2232H devices plus the always-present mock.
func (a *App) ListDevices() []DeviceInfo {
	var out []DeviceInfo
	devs, err := a.listFTDI()
	if err != nil {
		a.emitError(fmt.Errorf("FTDI list: %w", err))
	}
	for _, d := range devs {
		out = append(out, DeviceInfo{ID: "ftdi:" + d.Serial, Kind: "ftdi", Serial: d.Serial,
			Description: strings.TrimSpace(d.Description + " (" + d.Driver + ")")})
	}
	return append(out, DeviceInfo{ID: "mock", Kind: "mock", Serial: "MOCK",
		Description: "Emulated F5288 (no hardware)"})
}

func decodeChip(id uint16, spiHz float64, backend string) *ChipInfo {
	freq := map[int]float64{0: 26, 1: 28, 2: 39}[int(id>>12)&3]
	return &ChipInfo{ChipID: int(id), ChipIDHex: fmt.Sprintf("0x%04X", id), IDClass: int(id>>14) & 3,
		FreqGHz: freq, BaseRev: int(id>>8) & 0xF, MetalRev: int(id>>4) & 0xF, Variant: int(id) & 0xF,
		Address: 0, SpiHz: spiHz, Backend: backend}
}

// Connect opens a device ("mock" or "ftdi:<serial>") read-only and reads CHIP_ID.
func (a *App) Connect(id string) (*ChipInfo, error) {
	a.Disconnect()
	var bus ftdi.SPI
	var info DeviceInfo
	var hz float64
	backend := "mock"
	switch {
	case id == "mock":
		m := ftdi.NewMock(lib.RegTable(), 0)
		m.PowerOnLikeEVB() // MBIAS 0x8090 (bias off) like the real board
		bus = m
		info = DeviceInfo{ID: "mock", Kind: "mock", Serial: "MOCK", Description: "Emulated F5288 (no hardware)"}
	case strings.HasPrefix(id, "ftdi:"):
		serial := strings.TrimPrefix(id, "ftdi:")
		var err error
		bus, hz, err = a.openFTDI(serial)
		if err != nil {
			return nil, err
		}
		backend = backendName()
		info = DeviceInfo{ID: id, Kind: "ftdi", Serial: serial, Description: bus.Info()}
	default:
		return nil, fmt.Errorf("unknown device id %q", id)
	}
	dev, err := lib.Open(bus, 0)
	if err != nil {
		bus.Close()
		return nil, err
	}
	dev.OnFrame = a.frameLogger(originUI)
	mdev, err := lib.OpenShared(dev) // MCP calls: own policy + origin "mcp"
	if err != nil {
		dev.Close()
		bus.Close()
		return nil, err
	}
	mdev.OnFrame = a.frameLogger(originMCP)
	cid, err := dev.ChipID()
	if err == nil && !lib.ChipIDOK(cid) {
		err = fmt.Errorf("no F5288 answered at address 0 (CHIP_ID read 0x%04X)", cid)
	}
	if err != nil {
		mdev.Close()
		dev.Close()
		bus.Close()
		return nil, err
	}
	chip := decodeChip(cid, hz, backend)
	a.mu.Lock()
	a.dev, a.mdev, a.bus, a.device, a.chip = dev, mdev, bus, &info, chip
	a.armed, a.tx = false, false
	a.mu.Unlock()
	a.mcpDowngrade(mcpRead) // a fresh connection never inherits an MCP write grant
	a.emitStatus()
	return chip, nil
}

// Disconnect closes the device (pins released, kernel driver re-attached).
func (a *App) Disconnect() {
	a.mu.Lock()
	dev, mdev, bus := a.dev, a.mdev, a.bus
	a.dev, a.mdev, a.bus, a.device, a.chip = nil, nil, nil, nil, nil
	a.armed, a.tx = false, false
	a.mu.Unlock()
	if dev != nil {
		a.mcpDowngrade(mcpRead) // rule 3: device disconnect
	}
	// bus first: releases the pins and re-attaches ftdi_sio even if a device
	// call is still in progress (it holds the device lock)
	if bus != nil {
		if err := bus.Close(); err != nil {
			a.emitError(err)
		}
	}
	if mdev != nil {
		mdev.Close()
	}
	if dev != nil {
		dev.Close()
	}
	if bus != nil {
		a.emitStatus()
	}
}

func (a *App) GetStatus() Status { a.mu.Lock(); defer a.mu.Unlock(); return a.statusLocked() }

// ------------------------------------------------------------------ safety

func (a *App) applyPolicy() {
	a.mu.Lock()
	dev, mdev, armed, tx, lvl := a.dev, a.mdev, a.armed, a.tx, a.mcp.level
	a.mu.Unlock()
	if mdev != nil {
		// MCP device: at most what the MCP level grants (defence in depth in C);
		// set first, the UI device below sets the shared bus guard
		mdev.SetPolicy(armed && lvl >= mcpWrite, tx && lvl >= mcpWriteTX)
		mdev.SetConfirm(false)
	}
	if dev != nil {
		dev.SetPolicy(armed, tx)
		dev.SetConfirm(false) // the UI prompts (clarification 3)
	}
}

// SetWritesArmed arms / disarms writes (disarming also clears TX allowed).
func (a *App) SetWritesArmed(on bool) (Status, error) {
	a.mu.Lock()
	if on && a.dev == nil {
		a.mu.Unlock()
		return a.GetStatus(), errNotConnected
	}
	a.armed = on
	if !on {
		a.tx = false
	}
	a.mu.Unlock()
	if !on {
		a.mcpDowngrade(mcpRead) // rule 3: writes-armed off -> read
	}
	a.applyPolicy()
	return a.emitStatus(), nil
}

// SetTxAllowed allows TX/PA enabling writes (requires writes armed).
func (a *App) SetTxAllowed(on bool) (Status, error) {
	a.mu.Lock()
	if on && !a.armed {
		a.mu.Unlock()
		return a.GetStatus(), errors.New("arm writes before allowing TX/PA")
	}
	a.tx = on
	a.mu.Unlock()
	if !on {
		a.mcpDowngrade(mcpWrite) // rule 3: TX off -> write_tx becomes write
	}
	a.applyPolicy()
	return a.emitStatus(), nil
}

func (a *App) SetConfirmEveryWrite(on bool) Status {
	a.mu.Lock()
	a.confirmEach = on
	a.mu.Unlock()
	a.applyPolicy()
	return a.emitStatus()
}

func classOf(as lib.Assessment) WriteClass {
	r := as.Reasons()
	if r == nil {
		r = []string{}
	}
	return WriteClass{Class: as.ClassName(), Reasons: r}
}

// ClassifyWrite classifies an LCL_REG_WR of value to addr (pure).
func (a *App) ClassifyWrite(addr, value int) (WriteClass, error) {
	if addr < 0 || addr > 0x7F || value < 0 || value > 0xFFFF {
		return WriteClass{}, fmt.Errorf("address/value out of range")
	}
	f, err := lib.LclRegWr(0, addr, uint16(value), true)
	if err != nil {
		return WriteClass{}, err
	}
	return classOf(lib.Assess(f)), nil
}

func (a *App) result(err error, frame []byte) WriteResult {
	wc := WriteClass{Class: "write", Reasons: []string{}}
	if frame != nil {
		wc = classOf(lib.Assess(frame))
	}
	var e *lib.Error
	if errors.As(err, &e) && e.Assess.Class > 0 {
		wc = classOf(e.Assess)
	}
	if err != nil {
		a.logBlocked(err)
		return WriteResult{OK: false, Class: wc, Error: err.Error()}
	}
	return WriteResult{OK: true, Class: wc}
}

// ------------------------------------------------------------------ registers

func regAccess(r lib.Register) string {
	has := map[string]bool{}
	for _, f := range r.Fields {
		has[f.Access] = true
	}
	switch {
	case has["RW"]:
		return "RW"
	case has["RO"] && !has["WO"]:
		return "RO"
	case has["WO"] && !has["RO"]:
		return "WO"
	}
	return "RW"
}

func (a *App) RegisterMap() []RegDef {
	var out []RegDef
	for _, r := range lib.Registers() {
		d := RegDef{Addr: r.Offset, Name: r.Name, Title: r.Title, Access: regAccess(r), Default: int(r.Default)}
		for _, f := range r.Fields {
			d.Fields = append(d.Fields, FieldDef{f.Name, f.MSB, f.LSB, f.Access, f.Desc})
		}
		out = append(out, d)
	}
	return out
}

func (a *ops) ReadRegister(addr int) RegValue {
	dev, err := a.device_()
	if err != nil {
		return RegValue{Addr: addr, Error: err.Error()}
	}
	v, err := dev.ReadReg(addr)
	if err != nil {
		return RegValue{Addr: addr, Error: err.Error()}
	}
	return RegValue{Addr: addr, Value: int(v), OK: true}
}

func (a *ops) ReadAll() []RegValue {
	var out []RegValue
	for _, r := range lib.Registers() {
		if r.Readable {
			out = append(out, a.ReadRegister(r.Offset))
		}
	}
	return out
}

func (a *ops) WriteRegister(addr, value int) WriteResult {
	f, ferr := lib.LclRegWr(0, addr, uint16(value), true)
	if ferr != nil || value < 0 || value > 0xFFFF {
		return WriteResult{Class: WriteClass{Class: "write", Reasons: []string{}}, Error: "address/value out of range"}
	}
	dev, err := a.device_()
	if err != nil {
		return WriteResult{Class: classOf(lib.Assess(f)), Error: err.Error()}
	}
	return a.result(dev.WriteReg(addr, uint16(value), true), f)
}

// ProgramDefaults writes the datasheet recommended values of every register
// with RW fields below 0x60 (device.py program_defaults); ENV/ENH TX enable
// bits are masked unless TX is allowed.  One batch.
// Unlike device.py, OTP_CTRL (0x0F, 8.14) and PCM_CTRL (0x10, 8.15) are never
// written: the defaults routine must not touch OTP (POR value 0x0014 would
// otherwise be cleared), and PCM is not part of normal operation.
func (a *ops) ProgramDefaults() ([]WriteResult, error) {
	dev, err := a.device_()
	if err != nil {
		return nil, err
	}
	_, tx := dev.Policy()
	var frames [][]byte
	for _, r := range lib.Registers() {
		if !r.HasRW() || r.Offset >= 0x60 || defaultsSkip[r.Offset] {
			continue
		}
		v := r.Default
		if (r.Offset == 0x20 || r.Offset == 0x30) && !tx {
			v &^= 0x1F00
		}
		f, _ := lib.LclRegWr(dev.Chip(), r.Offset, v, true)
		frames = append(frames, f)
	}
	werr := dev.WriteFrames(frames)
	if werr != nil {
		a.logBlocked(werr)
	}
	out := make([]WriteResult, len(frames))
	for i, f := range frames {
		out[i] = WriteResult{OK: werr == nil, Class: classOf(lib.Assess(f))}
		if werr != nil {
			out[i].Error = werr.Error()
		}
	}
	return out, nil
}

func fieldsStr(r lib.Register, v uint16) string {
	var p []string
	for _, f := range r.Fields {
		if f.Name != "RSV" {
			p = append(p, fmt.Sprintf("%s[%s]=0x%X", f.Name, f.Bits(), f.Get(v)))
		}
	}
	return strings.Join(p, "; ")
}

// ExportCSV reads all registers and saves them in the dump_regs.py CSV format.
func (a *App) ExportCSV() (string, error) {
	dev, err := a.device_()
	if err != nil {
		return "", err
	}
	path, err := a.uiRef().SaveFile("Export register dump", "regdump_"+time.Now().Format("20060102_150405")+".csv", "*.csv")
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", errCancelled
	}
	rows := [][]string{{"offset", "name", "value", "recommended_default", "equals_default", "access", "section", "fields", "note"}}
	for _, r := range lib.Registers() {
		if !r.Readable {
			continue
		}
		v, err := dev.ReadReg(r.Offset)
		if err != nil {
			return "", err
		}
		eq := "no"
		if v == r.Default {
			eq = "yes"
		}
		rows = append(rows, []string{fmt.Sprintf("0x%02X", r.Offset), r.Name, fmt.Sprintf("0x%04X", v),
			fmt.Sprintf("0x%04X", r.Default), eq, r.Access(), r.Section, fieldsStr(r, v), r.Note})
	}
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	w := csv.NewWriter(f)
	w.UseCRLF = true
	if err := w.WriteAll(rows); err != nil {
		f.Close()
		return "", err
	}
	return path, f.Close()
}

// ------------------------------------------------------------------ channels

type chipState struct {
	lut [2]uint16 // lut[pol] = VLUT/HLUT
	cfg uint16    // CTRL_CFG
}

func (a *App) readState(dev *lib.Dev) (chipState, error) {
	var s chipState
	var err error
	if s.cfg, err = dev.ReadReg(0x00); err != nil {
		return s, err
	}
	if s.lut[0], err = dev.ReadReg(0x01); err != nil {
		return s, err
	}
	s.lut[1], err = dev.ReadReg(0x02)
	return s, err
}

func (a *App) channelState(dev *lib.Dev, st chipState, pol, ch int) (ChannelState, error) {
	tx := st.cfg&(0x4<<pol) != 0
	c, err := dev.GetChannel(pol, ch, tx)
	if err != nil {
		return ChannelState{}, err
	}
	mode := "rx"
	if tx {
		mode = "tx"
	}
	polEn := st.cfg&(1<<pol) != 0
	chEn := st.lut[pol]&(1<<(ch-1)) != 0
	return ChannelState{Pol: polName(pol), Ch: ch, Mode: mode, Enabled: chEn, PolEnabled: polEn,
		PhaseCode: c.PhaseCode, PhaseDeg: lib.PhaseCodeToDeg(c.PhaseCode), GainCode: c.GainCode,
		GainDb: -lib.GainAttenDB(tx, c.GainCode)}, nil
}

// GetChannels returns V1..V4, H1..H4.  mode = the polarization's TRn
// (CTRL_CFG V_TRn/H_TRn); phase/gain come from that mode's SET register;
// enabled = the channel's own enable bit, polEnabled = CTRL_CFG V_EN/H_EN.
// The channel is active only when both are set.
func (a *ops) GetChannels() ([]ChannelState, error) {
	dev, err := a.device_()
	if err != nil {
		return nil, err
	}
	st, err := a.readState(dev)
	if err != nil {
		return nil, err
	}
	var out []ChannelState
	for pol := 0; pol < 2; pol++ {
		for ch := 1; ch <= 4; ch++ {
			c, err := a.channelState(dev, st, pol, ch)
			if err != nil {
				return nil, err
			}
			out = append(out, c)
		}
	}
	return out, nil
}

func (a *App) blocked(err error) error {
	if err != nil {
		a.logBlocked(err)
	}
	return err
}

// SetChannel sets enable, phase and gain of one channel; mode selects the
// RX or TX SET register (8.51-8.58).  gainDb is the relative gain (<= 0,
// 0 = max) mapped to the closest code of datasheet Table 5 (TX) / 7 (RX).
//
// enabled changes ONLY this channel's own enable bit (clarification 4).
// Datasheet: the per-channel enables are VLUT[3:0] V1_EN..V4_EN (8.2) and
// HLUT[3:0] H1_EN..H4_EN (8.3), "enable channel Vn when V_EN = 1".  ENV/ENH
// (8.29/8.40) hold per-*block* enables (PA, DA, PS, VGA, LNA) shared by all
// four channels of a polarization, so they are not touched here; neither is
// CTRL_CFG V_EN/H_EN (only SetPolarization changes it).
// NOTE (8.2): writing VLUT/HLUT also reloads the SET buffers from the LUT at
// the current pointer, so the enable is written before the SET register.
func (a *ops) SetChannel(pol string, ch int, mode string, enabled bool, phaseDeg, gainDb float64) (ChannelState, error) {
	dev, err := a.device_()
	if err != nil {
		return ChannelState{}, err
	}
	p, err := polIndex(pol)
	if err != nil {
		return ChannelState{}, err
	}
	tx, err := modeTX(mode)
	if err != nil {
		return ChannelState{}, err
	}
	if ch < 1 || ch > 4 {
		return ChannelState{}, fmt.Errorf("channel must be 1..4")
	}
	st, err := a.readState(dev)
	if err != nil {
		return ChannelState{}, err
	}
	if cur := st.lut[p]&(1<<(ch-1)) != 0; cur != enabled {
		if err := a.blocked(dev.SetChannelEnable(p, ch, enabled)); err != nil {
			return ChannelState{}, err
		}
	}
	gain := lib.GainCodeForAtten(tx, -gainDb)
	if err := a.blocked(dev.SetChannel(p, ch, tx, lib.PhaseCodeDeg(phaseDeg), gain, true)); err != nil {
		return ChannelState{}, err
	}
	if st, err = a.readState(dev); err != nil {
		return ChannelState{}, err
	}
	c, err := a.channelState(dev, st, p, ch)
	if err != nil {
		return c, err
	}
	// report the SET register that was written (mode), even if the
	// polarization currently runs in the other mode
	if (c.Mode == "tx") != tx {
		c.Mode = strings.ToLower(mode)
		cc, err := dev.GetChannel(p, ch, tx)
		if err == nil {
			c.PhaseCode, c.PhaseDeg, c.GainCode = cc.PhaseCode, lib.PhaseCodeToDeg(cc.PhaseCode), cc.GainCode
			c.GainDb = -lib.GainAttenDB(tx, cc.GainCode)
		}
	}
	return c, nil
}

// SetPolarization sets CTRL_CFG V_EN/H_EN and V_TRn/H_TRn in one write
// (8.1); mode "tx" is a TX hazard and needs TX allowed.
func (a *ops) SetPolarization(pol string, enabled bool, mode string) ([]ChannelState, error) {
	dev, err := a.device_()
	if err != nil {
		return nil, err
	}
	p, err := polIndex(pol)
	if err != nil {
		return nil, err
	}
	tx, err := modeTX(mode)
	if err != nil {
		return nil, err
	}
	en, trn := uint16(1<<p), uint16(0x4<<p)
	var v uint16
	if enabled {
		v |= en
	}
	if tx {
		v |= trn
	}
	if _, err := dev.ModifyReg(0x00, en|trn, v, true); err != nil {
		return nil, a.blocked(err)
	}
	return a.GetChannels()
}

// ------------------------------------------------------------------ beam

func (a *App) GetArray() ArrayConfig {
	a.mu.Lock()
	defer a.mu.Unlock()
	cfg := ArrayConfig{FreqGHz: a.array.FreqHz / 1e9}
	for i := range a.array.X {
		cfg.Elements = append(cfg.Elements, Element{XMm: a.array.X[i], YMm: a.array.Y[i]})
	}
	return cfg
}

func (a *App) SetArray(cfg ArrayConfig) (ArrayConfig, error) {
	if cfg.FreqGHz <= 0 || cfg.FreqGHz > 100 || len(cfg.Elements) < 1 || len(cfg.Elements) > 4 {
		return a.GetArray(), errors.New("array needs 1..4 elements and a frequency in GHz (0..100]")
	}
	arr := lib.Array{FreqHz: cfg.FreqGHz * 1e9}
	for _, e := range cfg.Elements {
		if math.IsNaN(e.XMm) || math.IsNaN(e.YMm) || math.Abs(e.XMm) > 1e4 || math.Abs(e.YMm) > 1e4 {
			return a.GetArray(), errors.New("element position out of range")
		}
		arr.X = append(arr.X, e.XMm)
		arr.Y = append(arr.Y, e.YMm)
		arr.Offset = append(arr.Offset, 0)
	}
	a.mu.Lock()
	a.array = arr
	a.mu.Unlock()
	return a.GetArray(), nil
}

func (a *App) arr() lib.Array { a.mu.Lock(); defer a.mu.Unlock(); return a.array }

func (a *App) steerCodes(theta, phi float64) ([4]int, error) {
	if math.IsNaN(theta) || math.IsNaN(phi) || theta < -90 || theta > 90 {
		return [4]int{}, errors.New("theta must be within -90..90 deg")
	}
	_, codes, err := lib.SteerPhases(a.arr(), theta, phi)
	return codes, err
}

// PreviewSteer: quantised phases and the array-factor cut in the phi plane.
func (a *App) PreviewSteer(thetaDeg, phiDeg float64) (SteerPreview, error) {
	codes, err := a.steerCodes(thetaDeg, phiDeg)
	if err != nil {
		return SteerPreview{}, err
	}
	a.mu.Lock()
	a.lastPhi = phiDeg
	a.mu.Unlock()
	arr := a.arr()
	n := len(arr.X)
	p := SteerPreview{ThetaDeg: thetaDeg, PhiDeg: phiDeg}
	for i := 0; i < n; i++ {
		p.PhaseCodes = append(p.PhaseCodes, codes[i])
		p.PhaseDeg = append(p.PhaseDeg, lib.PhaseCodeToDeg(codes[i]))
	}
	for t := -90.0; t <= 90.0; t += 1 {
		af := lib.ArrayFactor(arr, codes, nil, t, phiDeg)
		db := patternFloorDB // clarification 7: normalized dB, floor -40 dB
		if af > 1e-4 {
			db = math.Max(patternFloorDB, 20*math.Log10(af))
		}
		p.Pattern = append(p.Pattern, PatternPoint{ThetaDeg: t, DB: math.Round(db*100) / 100})
	}
	p.AchievedThetaDeg = math.Round(lib.EstimateAngle(arr, codes, phiDeg, 0.1)*10) / 10
	return p, nil
}

// Steer applies the steering phases to the 4 SET registers of pol/mode
// (gain and process-correction bits kept), as one confirmed batch.
func (a *ops) Steer(pol, mode string, thetaDeg, phiDeg float64) ([]ChannelState, error) {
	dev, err := a.device_()
	if err != nil {
		return nil, err
	}
	p, err := polIndex(pol)
	if err != nil {
		return nil, err
	}
	tx, err := modeTX(mode)
	if err != nil {
		return nil, err
	}
	codes, err := a.steerCodes(thetaDeg, phiDeg)
	if err != nil {
		return nil, err
	}
	a.App.mu.Lock()
	a.App.lastPhi = phiDeg
	a.App.mu.Unlock()
	var frames [][]byte
	for ch := 1; ch <= len(a.arr().X); ch++ {
		c, err := dev.GetChannel(p, ch, tx)
		if err != nil {
			return nil, err
		}
		pb := lib.RxPhaseByte(codes[ch-1], c.Corr)
		if tx {
			pb = lib.TxPhaseByte(codes[ch-1], c.Corr)
		}
		f, _ := lib.LclRegWr(dev.Chip(), lib.SetRegOffset(p, ch, tx), lib.SetWord(pb, c.GainCode), true)
		frames = append(frames, f)
	}
	if err := a.blocked(dev.WriteFrames(frames)); err != nil {
		return nil, err
	}
	return a.GetChannels()
}

// BuildLut computes LUT entries (index = position in the list, max gain).
func (a *App) BuildLut(angles []Angle) ([]LutEntry, error) {
	if len(angles) > 1024 {
		return nil, errors.New("a LUT holds at most 1024 beam states (datasheet 5.2)")
	}
	out := []LutEntry{}
	n := len(a.arr().X)
	for i, an := range angles {
		codes, err := a.steerCodes(an.ThetaDeg, an.PhiDeg)
		if err != nil {
			return nil, fmt.Errorf("entry %d: %w", i, err)
		}
		e := LutEntry{Index: i, ThetaDeg: an.ThetaDeg, PhiDeg: an.PhiDeg}
		for k := 0; k < 4; k++ {
			if k < n {
				e.PhaseCodes = append(e.PhaseCodes, codes[k])
			} else {
				e.PhaseCodes = append(e.PhaseCodes, 0)
			}
			e.GainCodes = append(e.GainCodes, 255)
		}
		out = append(out, e)
	}
	return out, nil
}

// WriteLut writes the entries with LCL_LUT_WR (4 words each, 5.2 Table 1),
// keeping each channel's current process-correction bits of mode.
func (a *ops) WriteLut(pol, mode string, entries []LutEntry) WriteResult {
	fail := func(err error) WriteResult {
		return WriteResult{Class: WriteClass{Class: "write", Reasons: []string{}}, Error: err.Error()}
	}
	dev, err := a.device_()
	if err != nil {
		return fail(err)
	}
	p, err := polIndex(pol)
	if err != nil {
		return fail(err)
	}
	tx, err := modeTX(mode)
	if err != nil {
		return fail(err)
	}
	var corr [4]int
	for ch := 1; ch <= 4; ch++ {
		c, err := dev.GetChannel(p, ch, tx)
		if err != nil {
			return fail(err)
		}
		corr[ch-1] = c.Corr
	}
	var frames [][]byte
	for _, e := range entries {
		if e.Index < 0 || e.Index > 1023 || len(e.PhaseCodes) < 4 || len(e.GainCodes) < 4 {
			return fail(fmt.Errorf("bad LUT entry %d (index 0..1023, 4 phase and 4 gain codes)", e.Index))
		}
		for ch := 1; ch <= 4; ch++ {
			pc, gc := e.PhaseCodes[ch-1], e.GainCodes[ch-1]
			if pc < 0 || pc > 63 || gc < 0 || gc > 255 {
				return fail(fmt.Errorf("entry %d: phase code 0..63, gain code 0..255", e.Index))
			}
			pb := lib.RxPhaseByte(pc, corr[ch-1])
			if tx {
				pb = lib.TxPhaseByte(pc, corr[ch-1])
			}
			f, err := lib.LclLutWr(dev.Chip(), ch, p, e.Index, lib.SetWord(pb, gc))
			if err != nil {
				return fail(err)
			}
			frames = append(frames, f)
		}
	}
	var first []byte
	if len(frames) > 0 {
		first = frames[0]
	}
	return a.result(dev.WriteFrames(frames), first)
}

func (a *ops) ReadLut(pol string, ch, index int) RegValue {
	dev, err := a.device_()
	if err != nil {
		return RegValue{Addr: index, Error: err.Error()}
	}
	p, err := polIndex(pol)
	if err != nil {
		return RegValue{Addr: index, Error: err.Error()}
	}
	v, err := dev.ReadLUT(ch, p, index)
	if err != nil {
		return RegValue{Addr: index, Error: err.Error()}
	}
	return RegValue{Addr: index, Value: int(v), OK: true}
}

// FastBeamStep sends LCL_FST_BM_STR (7.1.7, latch=1); mode "tx" sets TRn=1
// which also enables TX (TX hazard).
func (a *ops) FastBeamStep(pol, mode string, index int) WriteResult {
	fail := func(err error) WriteResult {
		return WriteResult{Class: WriteClass{Class: "write", Reasons: []string{}}, Error: err.Error()}
	}
	dev, err := a.device_()
	if err != nil {
		return fail(err)
	}
	p, err := polIndex(pol)
	if err != nil {
		return fail(err)
	}
	tx, err := modeTX(mode)
	if err != nil {
		return fail(err)
	}
	f, err := lib.LclFstBmStr(dev.Chip(), p, index, tx, true)
	if err != nil {
		return fail(err)
	}
	return a.result(dev.BeamSteer(p, index, tx, true), f)
}

// ------------------------------------------------------------------ profiles

type profileReg struct {
	Addr  int    `json:"addr"`
	Name  string `json:"name"`
	Value int    `json:"value"`
}

type profile struct {
	Format    string       `json:"format"`
	Version   int          `json:"version"`
	Created   string       `json:"created"`
	ChipID    string       `json:"chipId"`
	Array     ArrayConfig  `json:"array"`
	TempCal   *TempCal     `json:"tempCal,omitempty"`
	Registers []profileReg `json:"registers"`
}

// profileRegs: registers with RW fields below the ADC data block.
func profileRegs() []lib.Register {
	var out []lib.Register
	for _, r := range lib.Registers() {
		if r.HasRW() && r.Offset < 0x60 {
			out = append(out, r)
		}
	}
	return out
}

func rwMask(r lib.Register) uint16 {
	var m uint16
	for _, f := range r.Fields {
		if f.Access == "RW" {
			m |= f.Mask()
		}
	}
	return m
}

func (a *App) SaveProfile() (string, error) {
	dev, err := a.device_()
	if err != nil {
		return "", err
	}
	path, err := a.uiRef().SaveFile("Save profile", "f5288_profile_"+time.Now().Format("20060102_150405")+".json", "*.json")
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", errCancelled
	}
	cal := a.GetTempCalibration()
	pr := profile{Format: "f5288-profile", Version: 1, Created: time.Now().Format(time.RFC3339), Array: a.GetArray(),
		TempCal: &cal}
	if c := a.GetStatus().Chip; c != nil {
		pr.ChipID = c.ChipIDHex
	}
	for _, r := range profileRegs() {
		v, err := dev.ReadReg(r.Offset)
		if err != nil {
			return "", err
		}
		pr.Registers = append(pr.Registers, profileReg{r.Offset, r.Name, int(v & rwMask(r))})
	}
	b, _ := json.MarshalIndent(pr, "", "  ")
	return path, os.WriteFile(path, b, 0o644)
}

func (a *App) openProfile() (*profile, error) {
	path, err := a.uiRef().OpenFile("Open profile", "*.json")
	if err != nil {
		return nil, err
	}
	if path == "" {
		return nil, errCancelled
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var pr profile
	if err := json.Unmarshal(b, &pr); err != nil {
		return nil, fmt.Errorf("profile: %w", err)
	}
	if pr.Format != "f5288-profile" {
		return nil, errors.New("not an f5288 profile")
	}
	return &pr, nil
}

func (a *App) diff(dev *lib.Dev, pr *profile) ([]ProfileDiffEntry, error) {
	out := []ProfileDiffEntry{}
	want := map[int]int{}
	for _, r := range pr.Registers {
		want[r.Addr] = r.Value
	}
	for _, r := range profileRegs() {
		w, ok := want[r.Offset]
		if !ok {
			continue
		}
		v, err := dev.ReadReg(r.Offset)
		if err != nil {
			return nil, err
		}
		m := rwMask(r)
		if int(v&m) != w&int(m) {
			out = append(out, ProfileDiffEntry{Addr: r.Offset, Name: r.Name, Current: int(v & m), Other: w & int(m)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Addr < out[j].Addr })
	return out, nil
}

// DiffProfile compares a profile file with the current read-back (RW bits).
func (a *App) DiffProfile() ([]ProfileDiffEntry, error) {
	dev, err := a.device_()
	if err != nil {
		return nil, err
	}
	pr, err := a.openProfile()
	if err != nil {
		return nil, err
	}
	return a.diff(dev, pr)
}

// LoadProfile writes the registers that differ (in offset order: VLUT/HLUT
// before the SET registers, see 8.2) through the normal write path, as one
// confirmed batch; the array geometry is restored too.
func (a *App) LoadProfile() (Status, error) {
	dev, err := a.device_()
	if err != nil {
		return a.GetStatus(), err
	}
	pr, err := a.openProfile()
	if err != nil {
		return a.GetStatus(), err
	}
	d, err := a.diff(dev, pr)
	if err != nil {
		return a.GetStatus(), err
	}
	var frames [][]byte
	for _, e := range d {
		cur, err := dev.ReadReg(e.Addr)
		if err != nil {
			return a.GetStatus(), err
		}
		r := lib.RegByOffset(e.Addr)
		m := rwMask(*r)
		v := (cur &^ m &^ r.WOMask) | (uint16(e.Other) & m)
		f, _ := lib.LclRegWr(dev.Chip(), e.Addr, v, true)
		frames = append(frames, f)
	}
	if err := a.blocked(dev.WriteFrames(frames)); err != nil {
		return a.GetStatus(), err
	}
	if len(pr.Array.Elements) > 0 {
		if _, err := a.SetArray(pr.Array); err != nil {
			return a.GetStatus(), err
		}
	}
	if pr.TempCal != nil {
		if err := a.setTempCal(*pr.TempCal); err != nil {
			return a.GetStatus(), err
		}
	}
	return a.emitStatus(), nil
}
