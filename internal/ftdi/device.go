// Package ftdi moves F5288 SPI frames to a chip: an FT2232H in MPSSE mode
// (Linux usbfs, Windows/macOS FTDI D2XX loaded at run time) or an emulated
// chip (Mock).
//
// Safety: every SPI implementation here owns a *read-only guard* (like
// eval_board/f5288/transport.py Transport): any frame whose SPI mode is not
// LCL_REG_RD / LCL_LUT_RD, and any control-pin drive, is refused unless
// SetAllowWrites(true) was called.  The C library's policy is a second,
// independent check.
package ftdi

import (
	"errors"
	"fmt"
	"time"
)

// ftdiVID is FTDI's USB vendor ID; the FT2232H is 0403:6010.
const ftdiVID = 0x0403

// Pin identifies an F5288 control pin (same numbering as f5288_pin_t).
type Pin int

const (
	PinSTRB   Pin = 0 // datasheet 6.1
	PinRESETB Pin = 1 // datasheet 6.5
	PinLNASW  Pin = 2 // datasheet 6.2
)

func (p Pin) String() string {
	switch p {
	case PinSTRB:
		return "STRB"
	case PinRESETB:
		return "RESETB"
	case PinLNASW:
		return "LNASW"
	}
	return fmt.Sprintf("pin%d", int(p))
}

// ErrWriteBlocked is returned for state-changing actions while writes are locked.
var ErrWriteBlocked = errors.New("write refused: transport is read-only (writes not armed)")

// ErrUnsupported is returned by backends that do not exist on this platform.
var ErrUnsupported = errors.New("FTDI access not supported on this platform")

// SPI is an F5288 SPI bus with optional control pins.
type SPI interface {
	// Transfer clocks tx out with CSB low and returns the bytes seen on SDO.
	Transfer(tx []byte) ([]byte, error)
	// SetPin drives a control pin (guarded by the write lock).
	SetPin(pin Pin, level int) error
	SetAllowWrites(bool)
	AllowWrites() bool
	Info() string
	Close() error
}

// DeviceInfo describes an attached FTDI device.
type DeviceInfo struct {
	Serial      string `json:"serial"`
	Description string `json:"description"`
	Path        string `json:"path"` // usbfs node or D2XX serial used to open
	Driver      string `json:"driver"`
}

// Raw is the byte pipe + FTDI vendor requests of one FT2232H channel.
// Implemented by the usbfs (Linux) and D2XX (Windows/macOS) backends and by
// test fakes.
type Raw interface {
	ResetSIO() error
	PurgeRX() error
	PurgeTX() error
	SetLatency(ms uint8) error
	SetBitMode(mask, mode uint8) error
	DisableSpecialChars() error // event + error characters off
	Write(b []byte) error
	// Read returns up to n payload bytes (status bytes stripped), waiting at
	// most timeout; it may return fewer.
	Read(n int, timeout time.Duration) ([]byte, error)
	Close() error
}

// IsReadMode reports whether an SPI frame is LCL_REG_RD (000) or LCL_LUT_RD (111)
// (datasheet Table 12).
func IsReadMode(frame []byte) bool {
	if len(frame) == 0 {
		return false
	}
	m := frame[0] >> 5
	return m == 0 || m == 7
}

// guardFrame implements the transport read-only lock (transport.py Transport.transfer).
func guardFrame(frame []byte, allow bool) error {
	if len(frame) == 0 {
		return errors.New("empty frame")
	}
	if IsReadMode(frame) {
		if len(frame) != 5 {
			return fmt.Errorf("read frame must be 5 bytes, got %d", len(frame))
		}
		return nil
	}
	if !allow {
		return fmt.Errorf("%w (SPI mode %03b)", ErrWriteBlocked, frame[0]>>5)
	}
	return nil
}
