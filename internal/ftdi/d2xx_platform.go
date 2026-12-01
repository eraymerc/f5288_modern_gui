//go:build windows || darwin

package ftdi

import (
	"fmt"
	"sync"
)

var (
	d2xxOnce sync.Once
	d2xxTbl  *d2xxFuncs
	d2xxErr  error
)

func d2xx() (*d2xxFuncs, error) {
	d2xxOnce.Do(func() { d2xxTbl, d2xxErr = loadD2XX() })
	return d2xxTbl, d2xxErr
}

// List returns attached FT2232H devices through the user-installed D2XX library.
func List() ([]DeviceInfo, error) {
	f, err := d2xx()
	if err != nil {
		return nil, err
	}
	return d2xxList(f)
}

// Open opens channel A of the FT2232H as an SPI master via D2XX.
func Open(serial string, pins PinMap, freq float64) (*MPSSE, error) {
	f, err := d2xx()
	if err != nil {
		return nil, err
	}
	r, err := d2xxOpen(f, serial)
	if err != nil {
		return nil, err
	}
	return OpenMPSSE(r, pins, freq, fmt.Sprintf("FT2232H %s (D2XX, ch A)", serial))
}

// Interface0Driver is not observable through D2XX.
func Interface0Driver(string) string { return "d2xx" }

// Reattach is a no-op with D2XX (no kernel driver is detached).
func Reattach(string) error { return nil }
