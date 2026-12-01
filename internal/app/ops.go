package app

// ops runs device operations for one origin.  The GUI (Wails-bound App
// methods) uses the UI device; MCP tools use the MCP device - a second
// lib.Dev on the same chip with its own C policy (never more than the MCP
// level grants) and SPI frames tagged origin "mcp".  Both share one lock,
// so calls are serialised exactly like a single device.

import (
	"errors"

	"f5288gui/internal/lib"
)

type ops struct {
	*App
	origin string
}

func (a *App) uiOps() *ops  { return &ops{App: a, origin: originUI} }
func (a *App) mcpOps() *ops { return &ops{App: a, origin: originMCP} }

func (a *ops) device_() (*lib.Dev, error) {
	a.App.mu.Lock()
	defer a.App.mu.Unlock()
	d := a.App.dev
	if a.origin == originMCP {
		d = a.App.mdev
	}
	if d == nil {
		return nil, errNotConnected
	}
	return d, nil
}

func (a *ops) logBlocked(err error) { a.App.logBlockedFrom(err, a.origin) }

func (a *ops) blocked(err error) error {
	if err != nil {
		a.logBlocked(err)
	}
	return err
}

func (a *ops) result(err error, frame []byte) WriteResult {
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

func (a *ops) sensorErr(err error) error {
	if lib.Code(err) == lib.ErrBiasOff {
		return errors.New(biasOffMsg)
	}
	return a.blocked(err)
}

// ------------------------------------------------------------------ Wails-bound wrappers (UI origin)

func (a *App) ReadRegister(addr int) RegValue { return a.uiOps().ReadRegister(addr) }
func (a *App) ReadAll() []RegValue            { return a.uiOps().ReadAll() }
func (a *App) WriteRegister(addr, value int) WriteResult {
	return a.uiOps().WriteRegister(addr, value)
}
func (a *App) ProgramDefaults() ([]WriteResult, error) { return a.uiOps().ProgramDefaults() }
func (a *App) GetChannels() ([]ChannelState, error)    { return a.uiOps().GetChannels() }
func (a *App) SetChannel(pol string, ch int, mode string, enabled bool, phaseDeg, gainDb float64) (ChannelState, error) {
	return a.uiOps().SetChannel(pol, ch, mode, enabled, phaseDeg, gainDb)
}
func (a *App) SetPolarization(pol string, enabled bool, mode string) ([]ChannelState, error) {
	return a.uiOps().SetPolarization(pol, enabled, mode)
}
func (a *App) Steer(pol, mode string, thetaDeg, phiDeg float64) ([]ChannelState, error) {
	return a.uiOps().Steer(pol, mode, thetaDeg, phiDeg)
}
func (a *App) WriteLut(pol, mode string, entries []LutEntry) WriteResult {
	return a.uiOps().WriteLut(pol, mode, entries)
}
func (a *App) ReadLut(pol string, ch, index int) RegValue { return a.uiOps().ReadLut(pol, ch, index) }
func (a *App) FastBeamStep(pol, mode string, index int) WriteResult {
	return a.uiOps().FastBeamStep(pol, mode, index)
}
func (a *App) ReadTemperature() (SensorRead, error) { return a.uiOps().ReadTemperature() }
func (a *App) ReadPowerDetectors(pol string) ([]SensorRead, error) {
	return a.uiOps().ReadPowerDetectors(pol)
}
