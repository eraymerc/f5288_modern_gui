package app

// Sensors (datasheet 5.1): temperature sensor and TX power detectors, with
// the plausibility rules and single-point temperature calibration of
// docs/api_contract.md.

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"

	"f5288gui/internal/lib"
)

const (
	tempSlope    = 0.7715 // datasheet 5.1: T = 0.7715*D + T0
	tempT0Typ    = -263.0 // typical intercept (uncalibrated: +-25 C)
	tempMinC     = -40.0  // plausibility window (contract)
	tempMaxC     = 125.0
	tempSatCode  = 1000 // ADC code >= 1000: saturated (e.g. master bias off)
	pdSatCode    = 1023
	biasOffMsg   = "BIAS_OFF: master bias is off (MBIAS 0x05 bit 0 = 0) - program defaults or set MBIAS 0x05 = 0x8093 first"
	notStandbyPf = "NOT_STANDBY: "
	txOffNote    = "TX_OFF: TX is off — power detectors measure TX output power; nothing to measure"
)

func defaultTempCal() TempCal { return TempCal{T0: tempT0Typ} }

// ------------------------------------------------------------------ config

type appConfig struct {
	TempCal *TempCal `json:"tempCal,omitempty"`
}

// defaultConfigPath: os.UserConfigDir()/f5288-control/config.json ("" if unknown).
func defaultConfigPath() string {
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "f5288-control", "config.json")
}

func (a *App) loadConfig() {
	a.mu.Lock()
	path := a.cfgPath
	a.mu.Unlock()
	if path == "" {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return // first start: no config yet
	}
	var c appConfig
	if json.Unmarshal(b, &c) == nil && c.TempCal != nil && validT0(c.TempCal.T0) {
		a.mu.Lock()
		a.cal = *c.TempCal
		a.mu.Unlock()
	}
}

func (a *App) saveConfig() error {
	a.mu.Lock()
	path, cal := a.cfgPath, a.cal
	a.mu.Unlock()
	if path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(appConfig{TempCal: &cal}, "", "  ")
	return os.WriteFile(path, b, 0o644)
}

// validT0: an intercept that maps the 10-bit range to a sane temperature span.
func validT0(t0 float64) bool { return !math.IsNaN(t0) && t0 > -600 && t0 < 100 }

func (a *App) setTempCal(c TempCal) error {
	if !validT0(c.T0) {
		return fmt.Errorf("temperature calibration T0 %.2f out of range", c.T0)
	}
	a.mu.Lock()
	a.cal = c
	a.mu.Unlock()
	return a.saveConfig()
}

// ------------------------------------------------------------------ helpers

func (a *App) sensorErr(err error) error {
	if lib.Code(err) == lib.ErrBiasOff {
		return errors.New(biasOffMsg)
	}
	return a.blocked(err)
}

// tempRead converts a TSENSE code with the current T0 and applies the
// plausibility rules (code >= 1000 or outside -40..125 C -> invalid).
func tempRead(code int, cal TempCal) SensorRead {
	t := tempSlope*float64(code) + cal.T0
	r := SensorRead{Name: "TSENSE_CORE", Raw: code, Value: math.Round(t*10) / 10, Unit: "°C", Valid: true}
	switch {
	case code <= 0:
		r.Valid = false
		r.Note = "ADC code 0: no valid conversion"
	case code >= tempSatCode:
		r.Valid = false
		r.Note = fmt.Sprintf("ADC saturated (code %d >= %d): sensor not biased or out of range", code, tempSatCode)
	case t < tempMinC || t > tempMaxC:
		r.Valid = false
		r.Note = fmt.Sprintf("%.1f °C is outside %.0f…%.0f °C (code %d)", t, tempMinC, tempMaxC, code)
	case !cal.Calibrated:
		r.Note = "uncalibrated (typical T0 = -263): ±25 °C"
	}
	return r
}

// pdRead converts a PD code (CW formula, datasheet 5.1); 0 or >= 1023 -> invalid.
func pdRead(name string, code int) SensorRead {
	r := SensorRead{Name: name, Raw: code, Unit: "dBm", Valid: true}
	if code <= 0 {
		r.Valid = false
		r.Note = "ADC code 0: no reading"
		r.Value = 0
		return r
	}
	if code >= pdSatCode {
		r.Valid = false
		r.Note = "ADC saturated (code 1023)"
	}
	pw := 1.025*10*math.Log10(float64(code)/1023) + 16.87
	r.Value = math.Round(pw*100) / 100
	return r
}

// ------------------------------------------------------------------ bound methods

// ReadTemperature runs datasheet 5.1.4 (needs writes armed and the master
// bias on) and converts with T = 0.7715*D + T0.
func (a *ops) ReadTemperature() (SensorRead, error) {
	dev, err := a.device_()
	if err != nil {
		return SensorRead{}, err
	}
	code, err := dev.ReadTempCode()
	if lib.Code(err) == lib.ErrADCNoData {
		r := tempRead(0, a.GetTempCalibration()) // DONE=1, VALUE=0 -> valid:false
		r.Note = "no valid ADC conversion (DONE=1, VALUE=0)"
		return r, nil
	}
	if err != nil {
		return SensorRead{}, a.sensorErr(err)
	}
	return tempRead(code, a.GetTempCalibration()), nil
}

// ReadPowerDetectors runs datasheet 5.1.1/5.1.2 for one polarization; CW
// formula P = 1.025*10log10(D/1023) + 16.87 dBm.
// Clarification 9: if the polarization is not transmitting (read-only
// check) no ADC is started and nothing is written; the 4 reads come back
// valid:false with a TX_OFF: note (information, not an error).
func (a *ops) ReadPowerDetectors(pol string) ([]SensorRead, error) {
	dev, err := a.device_()
	if err != nil {
		return nil, err
	}
	p, err := polIndex(pol)
	if err != nil {
		return nil, err
	}
	tx, err := dev.PolTransmitting(p)
	if err != nil {
		return nil, err
	}
	if !tx {
		out := make([]SensorRead, 4)
		for ch := 1; ch <= 4; ch++ {
			out[ch-1] = SensorRead{Name: fmt.Sprintf("PD_%s%d", polName(p), ch), Unit: "dBm", Note: txOffNote}
		}
		return out, nil
	}
	codes, err := dev.ReadPdetCodes(1 << p)
	if err != nil && lib.Code(err) != lib.ErrADCNoData { // NODATA: all codes 0 -> valid:false below
		return nil, a.sensorErr(err)
	}
	var out []SensorRead
	for ch := 1; ch <= 4; ch++ {
		out = append(out, pdRead(fmt.Sprintf("PD_%s%d", polName(p), ch), codes[(p*4)+ch-1]))
	}
	return out, nil
}

func (a *App) GetTempCalibration() TempCal { a.mu.Lock(); defer a.mu.Unlock(); return a.cal }

// CalibrateTemperature: datasheet 5.1 single-point calibration.  In standby
// (master bias on, all RF channels disabled) at a known ambient
// temperature, read code D and set T0 = knownC - 0.7715*D.
func (a *App) CalibrateTemperature(knownC float64) (TempCal, error) {
	cur := a.GetTempCalibration()
	if math.IsNaN(knownC) || knownC < tempMinC || knownC > tempMaxC {
		return cur, fmt.Errorf("known temperature must be within %.0f…%.0f °C", tempMinC, tempMaxC)
	}
	dev, err := a.device_()
	if err != nil {
		return cur, err
	}
	if armed, _ := dev.Policy(); !armed {
		return cur, errors.New(notStandbyPf + "writes must be armed (the ADC is started by register writes)")
	}
	bias, err := dev.BiasEnabled()
	if err != nil {
		return cur, err
	}
	if !bias {
		return cur, errors.New(notStandbyPf + "master bias is off (MBIAS 0x05 bit 0 = 0); set MBIAS = 0x8093 first")
	}
	sb, err := dev.Standby()
	if err != nil {
		return cur, err
	}
	if !sb {
		return cur, errors.New(notStandbyPf + "RF channels are enabled; disable V_EN/H_EN (CTRL_CFG) so the chip is in standby")
	}
	code, err := dev.ReadTempCode()
	if err != nil {
		return cur, a.sensorErr(err)
	}
	if code >= tempSatCode || code <= 0 {
		return cur, fmt.Errorf("calibration rejected: implausible ADC code %d", code)
	}
	c := TempCal{T0: math.Round((knownC-tempSlope*float64(code))*1000) / 1000, Calibrated: true,
		KnownC: knownC, Code: code}
	if err := a.setTempCal(c); err != nil {
		return c, err
	}
	return c, nil
}

// ResetTempCalibration returns to the typical intercept T0 = -263.
func (a *App) ResetTempCalibration() (TempCal, error) {
	c := defaultTempCal()
	return c, a.setTempCal(c)
}
