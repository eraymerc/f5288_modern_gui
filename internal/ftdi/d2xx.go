package ftdi

// Shared FTDI D2XX logic (Windows + macOS).  The D2XX library itself is
// NOT shipped with this program (FTDI licence; ethics rule 4.1): the user
// installs FTDI's driver package and the platform loader
// (d2xx_windows.go: ftd2xx.dll via syscall.NewLazyDLL,
//  d2xx_darwin.go: libftd2xx.dylib via purego) fills a d2xxFuncs table at
// run time.  This file is platform independent so it can be unit-tested
// on Linux with a fake table.

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unsafe"
)

// FT_STATUS values / constants from FTDI's public D2XX Programmer's Guide.
const (
	ftOK                 = 0
	ftOpenBySerialNumber = 1
	ftListNumberOnly     = 0x80000000
	ftPurgeRX            = 1
	ftPurgeTX            = 2
	ftDevice2232H        = 6
	ftFlagsOpened        = 1
	d2xxSerialLen        = 16
	d2xxDescLen          = 64
)

// d2xxFuncs is the subset of D2XX used here.  Every function returns
// FT_STATUS (0 = FT_OK).  Handles are opaque pointers (FT_HANDLE).
type d2xxFuncs struct {
	ListDevices          func(arg1, arg2 unsafe.Pointer, flags uint32) uintptr
	CreateDeviceInfoList func(num *uint32) uintptr
	// FT_GetDeviceInfoDetail is used instead of FT_GetDeviceInfoList: it only
	// takes DWORD pointers, so it does not depend on the FT_DEVICE_LIST_INFO_NODE
	// struct layout (ULONG width differs between Windows and the macOS build).
	GetDeviceInfoDetail func(idx uint32, flags, typ, id, locid *uint32, serial, desc *byte, h *uintptr) uintptr
	OpenEx              func(arg *byte, flags uint32, h *uintptr) uintptr
	Close               func(h uintptr) uintptr
	ResetDevice         func(h uintptr) uintptr
	SetUSBParameters    func(h uintptr, in, out uint32) uintptr
	SetLatencyTimer     func(h uintptr, ms uint8) uintptr
	SetBitMode          func(h uintptr, mask, mode uint8) uintptr
	Purge               func(h uintptr, mask uint32) uintptr
	SetChars            func(h uintptr, ev, evEn, er, erEn uint8) uintptr
	SetTimeouts         func(h uintptr, rd, wr uint32) uintptr
	Write               func(h uintptr, buf *byte, n uint32, written *uint32) uintptr
	Read                func(h uintptr, buf *byte, n uint32, got *uint32) uintptr
	GetQueueStatus      func(h uintptr, n *uint32) uintptr
}

var ftStatusNames = []string{"FT_OK", "FT_INVALID_HANDLE", "FT_DEVICE_NOT_FOUND",
	"FT_DEVICE_NOT_OPENED", "FT_IO_ERROR", "FT_INSUFFICIENT_RESOURCES", "FT_INVALID_PARAMETER",
	"FT_INVALID_BAUD_RATE", "FT_DEVICE_NOT_OPENED_FOR_ERASE", "FT_DEVICE_NOT_OPENED_FOR_WRITE",
	"FT_FAILED_TO_WRITE_DEVICE", "FT_EEPROM_READ_FAILED", "FT_EEPROM_WRITE_FAILED",
	"FT_EEPROM_ERASE_FAILED", "FT_EEPROM_NOT_PRESENT", "FT_EEPROM_NOT_PROGRAMMED",
	"FT_INVALID_ARGS", "FT_NOT_SUPPORTED", "FT_OTHER_ERROR", "FT_DEVICE_LIST_NOT_READY"}

func ftErr(fn string, st uintptr) error {
	st &= 0xFFFFFFFF
	if st == ftOK {
		return nil
	}
	name := fmt.Sprintf("status %d", st)
	if int(st) < len(ftStatusNames) {
		name = ftStatusNames[st]
	}
	return fmt.Errorf("%s: %s", fn, name)
}

func cstr(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

// d2xxList groups D2XX entries ("FT9EXKR7A", "FT9EXKR7B") by device serial.
func d2xxList(f *d2xxFuncs) ([]DeviceInfo, error) {
	var n uint32
	if err := ftErr("FT_CreateDeviceInfoList", f.CreateDeviceInfoList(&n)); err != nil {
		if f.ListDevices == nil {
			return nil, err
		}
		if err2 := ftErr("FT_ListDevices", f.ListDevices(unsafe.Pointer(&n), nil, ftListNumberOnly)); err2 != nil {
			return nil, err
		}
	}
	seen := map[string]bool{}
	var out []DeviceInfo
	for i := uint32(0); i < n; i++ {
		var flags, typ, id, loc uint32
		var h uintptr
		ser := make([]byte, d2xxSerialLen)
		desc := make([]byte, d2xxDescLen)
		if err := ftErr("FT_GetDeviceInfoDetail", f.GetDeviceInfoDetail(i, &flags, &typ, &id, &loc,
			&ser[0], &desc[0], &h)); err != nil {
			return nil, err
		}
		if id>>16 != ftdiVID || id&0xFFFF != 0x6010 {
			continue
		}
		s := cstr(ser)
		base := s
		if len(s) > 1 && (strings.HasSuffix(s, "A") || strings.HasSuffix(s, "B")) {
			base = s[:len(s)-1]
		}
		if seen[base] {
			continue
		}
		seen[base] = true
		d := strings.TrimSuffix(strings.TrimSuffix(cstr(desc), " A"), " B")
		drv := "d2xx"
		if flags&ftFlagsOpened != 0 {
			drv = "d2xx (in use)"
		}
		out = append(out, DeviceInfo{Serial: base, Description: d, Path: base + "A", Driver: drv})
	}
	return out, nil
}

// d2xxRaw implements Raw on a D2XX handle (D2XX strips the status bytes).
type d2xxRaw struct {
	f      *d2xxFuncs
	h      uintptr
	closed bool
}

func d2xxOpen(f *d2xxFuncs, serial string) (*d2xxRaw, error) {
	if serial == "" {
		devs, err := d2xxList(f)
		if err != nil {
			return nil, err
		}
		if len(devs) != 1 {
			return nil, fmt.Errorf("%d FT2232H found: give a serial number", len(devs))
		}
		serial = devs[0].Serial
	}
	if !strings.HasSuffix(serial, "A") || len(serial) <= 8 {
		serial += "A" // channel A of the dual-channel FT2232H
	}
	arg := append([]byte(serial), 0)
	var h uintptr
	if err := ftErr("FT_OpenEx("+serial+")", f.OpenEx(&arg[0], ftOpenBySerialNumber, &h)); err != nil {
		return nil, err
	}
	r := &d2xxRaw{f: f, h: h}
	init := []error{
		ftErr("FT_ResetDevice", f.ResetDevice(h)),
		ftErr("FT_SetUSBParameters", f.SetUSBParameters(h, 65536, 65536)),
		ftErr("FT_SetTimeouts", f.SetTimeouts(h, 1000, 1000)),
	}
	if err := errors.Join(init...); err != nil {
		r.Close()
		return nil, err
	}
	return r, nil
}

func (r *d2xxRaw) ResetSIO() error { return ftErr("FT_ResetDevice", r.f.ResetDevice(r.h)) }
func (r *d2xxRaw) PurgeRX() error  { return ftErr("FT_Purge", r.f.Purge(r.h, ftPurgeRX)) }
func (r *d2xxRaw) PurgeTX() error  { return ftErr("FT_Purge", r.f.Purge(r.h, ftPurgeTX)) }
func (r *d2xxRaw) SetLatency(ms uint8) error {
	return ftErr("FT_SetLatencyTimer", r.f.SetLatencyTimer(r.h, ms))
}
func (r *d2xxRaw) SetBitMode(mask, mode uint8) error {
	return ftErr("FT_SetBitMode", r.f.SetBitMode(r.h, mask, mode))
}
func (r *d2xxRaw) DisableSpecialChars() error {
	return ftErr("FT_SetChars", r.f.SetChars(r.h, 0, 0, 0, 0))
}

func (r *d2xxRaw) Write(p []byte) error {
	for len(p) > 0 {
		var w uint32
		if err := ftErr("FT_Write", r.f.Write(r.h, &p[0], uint32(len(p)), &w)); err != nil {
			return err
		}
		if w == 0 {
			return errors.New("FT_Write: wrote 0 bytes")
		}
		p = p[w:]
	}
	return nil
}

func (r *d2xxRaw) Read(n int, timeout time.Duration) ([]byte, error) {
	deadline := time.Now().Add(timeout)
	out := make([]byte, 0, n)
	for len(out) < n {
		var q uint32
		if err := ftErr("FT_GetQueueStatus", r.f.GetQueueStatus(r.h, &q)); err != nil {
			return out, err
		}
		if q == 0 {
			if time.Now().After(deadline) {
				break
			}
			time.Sleep(time.Millisecond)
			continue
		}
		want := uint32(n - len(out))
		if q < want {
			want = q
		}
		buf := make([]byte, want)
		var got uint32
		if err := ftErr("FT_Read", r.f.Read(r.h, &buf[0], want, &got)); err != nil {
			return out, err
		}
		out = append(out, buf[:got]...)
	}
	return out, nil
}

// Close does not reset the bit mode (pyftdi close(freeze=True) behaviour).
func (r *d2xxRaw) Close() error {
	if r.closed {
		return nil
	}
	r.closed = true
	return ftErr("FT_Close", r.f.Close(r.h))
}
