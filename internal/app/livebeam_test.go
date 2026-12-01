package app

import (
	"fmt"
	"math"
	"testing"
)

func liveSetup(t *testing.T) (*App, *fakeUI) {
	a, ui := connectMock(t)
	t.Cleanup(a.Disconnect)
	a.SetWritesArmed(true)
	if _, err := a.SetPolarization("V", true, "rx"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Steer("V", "rx", 49.2, 0); err != nil {
		t.Fatal(err)
	}
	return a, ui
}

func TestLiveBeamAfterSteer(t *testing.T) {
	a, _ := liveSetup(t)
	lb, err := a.GetLiveBeam("V")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(lb.PhaseCodes) != "[0 40 16 55]" {
		t.Fatalf("codes %v", lb.PhaseCodes)
	}
	if math.Abs(lb.PeakThetaDeg-49.4) > 0.3 || math.Abs(lb.EstimatedThetaDeg-49.4) > 0.3 {
		t.Fatalf("peak %v est %v", lb.PeakThetaDeg, lb.EstimatedThetaDeg)
	}
	if math.Abs(lb.PeakDb) > 0.05 || len(lb.Pattern) != 181 || !lb.PolEnabled || lb.Mode != "rx" ||
		fmt.Sprint(lb.Enabled) != "[true true true true]" {
		t.Fatalf("%+v", lb)
	}
}

func TestLiveBeamDisabledChannelLowersPeak(t *testing.T) {
	a, _ := liveSetup(t)
	if _, err := a.SetChannel("V", 2, "rx", false, PhaseFromCode(40), 0); err != nil {
		t.Fatal(err)
	}
	lb, err := a.GetLiveBeam("V")
	if err != nil {
		t.Fatal(err)
	}
	// 3 of 4 elements: 20*log10(3/4) = -2.5 dB
	if lb.Enabled[1] || math.Abs(lb.PeakDb-(-2.5)) > 0.1 {
		t.Fatalf("enabled %v peakDb %v", lb.Enabled, lb.PeakDb)
	}
}

func TestLiveBeamPolarizationOff(t *testing.T) {
	a, _ := liveSetup(t)
	if _, err := a.SetPolarization("V", false, "rx"); err != nil {
		t.Fatal(err)
	}
	lb, err := a.GetLiveBeam("V")
	if err != nil {
		t.Fatal(err)
	}
	if lb.PolEnabled || len(lb.Pattern) != 0 || lb.PeakDb != patternFloorDB || fmt.Sprint(lb.PhaseCodes) != "[0 40 16 55]" {
		t.Fatalf("%+v", lb)
	}
}

func TestLiveBeamReadOnly(t *testing.T) {
	a, ui := liveSetup(t)
	n0 := len(ui.frames())
	if _, err := a.GetLiveBeam("V"); err != nil {
		t.Fatal(err)
	}
	fr := ui.frames()[n0:]
	tx := 0
	for _, f := range fr {
		if f.Dir == "tx" {
			tx++
			if f.Mode != "LCL_REG_RD" || f.Blocked {
				t.Fatalf("non-read frame: %+v", f)
			}
		}
	}
	if tx != 6 { // CTRL_CFG, VLUT, 4 SET registers
		t.Fatalf("%d read frames", tx)
	}
}

// PhaseFromCode: degrees of a 6-bit phase code (test helper).
func PhaseFromCode(c int) float64 { return float64(c) * 5.625 }
