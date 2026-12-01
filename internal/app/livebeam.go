package app

// Live beam (api_contract.md "Live beam from hardware"): read back what the
// chip is set to and draw its array factor.  Read-only: LCL_REG_RD of
// CTRL_CFG, VLUT/HLUT and the 4 SET registers of the current mode only.

import (
	"fmt"
	"math"

	"f5288gui/internal/lib"
)

// GetLiveBeam is the Wails-bound (UI origin) wrapper.
func (a *App) GetLiveBeam(pol string) (LiveBeam, error) { return a.uiOps().GetLiveBeam(pol) }

func (a *ops) GetLiveBeam(pol string) (LiveBeam, error) {
	dev, err := a.device_()
	if err != nil {
		return LiveBeam{}, err
	}
	p, err := polIndex(pol)
	if err != nil {
		return LiveBeam{}, err
	}
	cfg, err := dev.ReadReg(0x00) // CTRL_CFG (8.1)
	if err != nil {
		return LiveBeam{}, err
	}
	lut, err := dev.ReadReg(1 + p) // VLUT / HLUT (8.2 / 8.3): channel enables
	if err != nil {
		return LiveBeam{}, err
	}
	tx := cfg&(0x4<<p) != 0
	lb := LiveBeam{Pol: polName(p), Mode: "rx", PolEnabled: cfg&(1<<p) != 0, Ts: nowMs(),
		Enabled: make([]bool, 4), PhaseCodes: make([]int, 4), GainCodes: make([]int, 4),
		GainDb: make([]float64, 4), Pattern: []PatternPoint{}}
	if tx {
		lb.Mode = "tx"
	}
	var codes [4]int
	var amp [4]float64
	for ch := 1; ch <= 4; ch++ {
		c, err := dev.GetChannel(p, ch, tx) // SET register of the current mode (8.51-8.58)
		if err != nil {
			return LiveBeam{}, err
		}
		i := ch - 1
		lb.Enabled[i] = lut&(1<<i) != 0
		lb.PhaseCodes[i], lb.GainCodes[i] = c.PhaseCode, c.GainCode
		lb.GainDb[i] = -lib.GainAttenDB(tx, c.GainCode)
		codes[i] = c.PhaseCode
		if lb.Enabled[i] && lb.PolEnabled {
			amp[i] = math.Pow(10, lb.GainDb[i]/20)
		}
	}
	arr := a.arr()
	a.App.mu.Lock()
	phi := a.App.lastPhi
	a.App.mu.Unlock()
	lb.EstimatedThetaDeg = math.Round(lib.EstimateAngle(arr, codes, phi, 0.1)*10) / 10
	lb.PeakDb = patternFloorDB
	if !lb.PolEnabled {
		return lb, nil // polarization off: no pattern (UI shows a note)
	}
	db := func(v float64) float64 {
		if v <= 1e-4 {
			return patternFloorDB
		}
		return math.Max(patternFloorDB, 20*math.Log10(v))
	}
	for t := -90.0; t <= 90.0; t++ {
		lb.Pattern = append(lb.Pattern, PatternPoint{ThetaDeg: t,
			DB: math.Round(db(lib.ArrayGainRel(arr, codes, amp, t, phi))*100) / 100})
	}
	best, bestT := -1.0, 0.0
	for t := -90.0; t <= 90.0+1e-9; t += 0.1 {
		if v := lib.ArrayGainRel(arr, codes, amp, t, phi); v > best+1e-9 {
			best, bestT = v, t
		}
	}
	lb.PeakThetaDeg = math.Round(bestT*10) / 10
	lb.PeakDb = math.Round(db(best)*100) / 100
	return lb, nil
}

func liveSummary(lb LiveBeam) string {
	if !lb.PolEnabled {
		return fmt.Sprintf("%s-pol is disabled (CTRL_CFG): no beam; codes %v", lb.Pol, lb.PhaseCodes)
	}
	return fmt.Sprintf("%s %s: codes %v, enabled %v, peak %.1f deg at %.1f dB (estimated %.1f deg)",
		lb.Pol, lb.Mode, lb.PhaseCodes, lb.Enabled, lb.PeakThetaDeg, lb.PeakDb, lb.EstimatedThetaDeg)
}
