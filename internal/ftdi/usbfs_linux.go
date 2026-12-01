//go:build linux

package ftdi

// Linux backend: raw usbfs (/dev/bus/usb/BBB/DDD), no libusb, no FTDI files.
// Only interface 0 (channel A) is detached from ftdi_sio with
// USBDEVFS_DISCONNECT; on Close it is released and USBDEVFS_CONNECT
// re-binds the kernel driver (channel B is never touched).

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

const (
	// <linux/usbdevice_fs.h>, amd64/arm64 layouts
	usbdevfsControl          = 0xC0185500 // _IOWR('U', 0, struct usbdevfs_ctrltransfer) (24 bytes)
	usbdevfsBulk             = 0xC0185502 // _IOWR('U', 2, struct usbdevfs_bulktransfer)  (24 bytes)
	usbdevfsClaimInterface   = 0x8004550F // _IOR('U', 15, unsigned int)
	usbdevfsReleaseInterface = 0x80045510 // _IOR('U', 16, unsigned int)
	usbdevfsIoctl            = 0xC0105512 // _IOWR('U', 18, struct usbdevfs_ioctl)    (16 bytes)
	usbdevfsDisconnect       = 0x00005516 // _IO('U', 22)
	usbdevfsConnect          = 0x00005517 // _IO('U', 23)

	// FTDI vendor requests (pyftdi Ftdi.SIO_REQ_*)
	sioReset        = 0x00
	sioSetEventChar = 0x06
	sioSetErrorChar = 0x07
	sioSetLatency   = 0x09
	sioSetBitMode   = 0x0B
	sioResetSIO     = 0
	sioResetPurgeRX = 1
	sioResetPurgeTX = 2
	reqOutVendorDev = 0x40
	usbTimeoutMS    = 1000
	ftdiStatusBytes = 2
)

type usbCtrl struct {
	bRequestType uint8
	bRequest     uint8
	wValue       uint16
	wIndex       uint16
	wLength      uint16
	timeout      uint32
	_            uint32
	data         unsafe.Pointer
}

type usbBulk struct {
	ep      uint32
	len     uint32
	timeout uint32
	_       uint32
	data    unsafe.Pointer
}

type usbIoctl struct {
	ifno      int32
	ioctlCode int32
	data      unsafe.Pointer
}

func ioctl(fd uintptr, req uintptr, arg unsafe.Pointer) (int, error) {
	r, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, req, uintptr(arg))
	if e != 0 {
		return int(r), e
	}
	return int(r), nil
}

// sysfsDev is one FTDI USB device found in /sys/bus/usb/devices.
type sysfsDev struct {
	dir, serial, product string
	pid                  uint16
	bus, dev             int
	maxPacket            int
}

func readSys(dir, name string) string {
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func scanSysfs() []sysfsDev {
	var out []sysfsDev
	ents, _ := filepath.Glob("/sys/bus/usb/devices/*")
	for _, d := range ents {
		if strings.Contains(filepath.Base(d), ":") {
			continue
		}
		vid, err := strconv.ParseUint(readSys(d, "idVendor"), 16, 16)
		if err != nil || vid != ftdiVID {
			continue
		}
		pid, _ := strconv.ParseUint(readSys(d, "idProduct"), 16, 16)
		bus, _ := strconv.Atoi(readSys(d, "busnum"))
		dev, _ := strconv.Atoi(readSys(d, "devnum"))
		mp := 64
		if v, err := strconv.ParseUint(readSys(d, filepath.Base(d)+":1.0/ep_81/wMaxPacketSize"), 16, 16); err == nil && v > 0 {
			mp = int(v)
		}
		out = append(out, sysfsDev{dir: d, serial: readSys(d, "serial"), product: readSys(d, "product"),
			pid: uint16(pid), bus: bus, dev: dev, maxPacket: mp})
	}
	return out
}

func (s sysfsDev) node() string { return fmt.Sprintf("/dev/bus/usb/%03d/%03d", s.bus, s.dev) }

func (s sysfsDev) driver0() string {
	l, err := os.Readlink(filepath.Join(s.dir, filepath.Base(s.dir)+":1.0", "driver"))
	if err != nil {
		return ""
	}
	return filepath.Base(l)
}

// List returns the attached FT2232H (0403:6010) devices.
func List() ([]DeviceInfo, error) {
	var out []DeviceInfo
	for _, s := range scanSysfs() {
		if s.pid != 0x6010 {
			continue
		}
		out = append(out, DeviceInfo{Serial: s.serial, Description: s.product, Path: s.node(),
			Driver: s.driver0()})
	}
	return out, nil
}

// Interface0Driver reports the kernel driver bound to interface 0 ("" = none).
func Interface0Driver(serial string) string {
	for _, s := range scanSysfs() {
		if s.serial == serial {
			return s.driver0()
		}
	}
	return ""
}

func findDev(serial string) (sysfsDev, error) {
	var cands []sysfsDev
	for _, s := range scanSysfs() {
		if s.pid == 0x6010 && (serial == "" || s.serial == serial) {
			cands = append(cands, s)
		}
	}
	if len(cands) == 0 {
		return sysfsDev{}, fmt.Errorf("FT2232H with serial %q not found", serial)
	}
	if len(cands) > 1 {
		return sysfsDev{}, errors.New("several FT2232H attached: give a serial number")
	}
	return cands[0], nil
}

// usbfsRaw implements Raw on interface 0 (channel A) via usbfs.
type usbfsRaw struct {
	f         *os.File
	ifno      uint32
	index     uint16 // FTDI wIndex: interface + 1
	epIn      uint32
	epOut     uint32
	maxPacket int
	claimed   bool
	closed    bool
	pending   []byte
}

func openUsbfs(serial string) (*usbfsRaw, sysfsDev, error) {
	s, err := findDev(serial)
	if err != nil {
		return nil, s, err
	}
	f, err := os.OpenFile(s.node(), os.O_RDWR, 0)
	if err != nil {
		return nil, s, fmt.Errorf("open %s: %w (need rw access: udev rule / ACL)", s.node(), err)
	}
	r := &usbfsRaw{f: f, ifno: 0, index: 1, epIn: 0x81, epOut: 0x02, maxPacket: s.maxPacket}
	// detach ftdi_sio from interface 0 ONLY (ENODATA = no driver bound)
	dc := usbIoctl{ifno: 0, ioctlCode: usbdevfsDisconnect}
	if _, err := ioctl(f.Fd(), usbdevfsIoctl, unsafe.Pointer(&dc)); err != nil && !errors.Is(err, syscall.ENODATA) {
		f.Close()
		return nil, s, fmt.Errorf("detach kernel driver: %w", err)
	}
	ifno := r.ifno
	if _, err := ioctl(f.Fd(), usbdevfsClaimInterface, unsafe.Pointer(&ifno)); err != nil {
		r.reattach()
		f.Close()
		return nil, s, fmt.Errorf("claim interface 0: %w", err)
	}
	r.claimed = true
	return r, s, nil
}

func (r *usbfsRaw) ctrl(req uint8, value uint16) error {
	c := usbCtrl{bRequestType: reqOutVendorDev, bRequest: req, wValue: value, wIndex: r.index,
		timeout: usbTimeoutMS}
	_, err := ioctl(r.f.Fd(), usbdevfsControl, unsafe.Pointer(&c))
	if err != nil {
		return fmt.Errorf("FTDI control 0x%02X: %w", req, err)
	}
	return nil
}

func (r *usbfsRaw) ResetSIO() error           { return r.ctrl(sioReset, sioResetSIO) }
func (r *usbfsRaw) PurgeRX() error            { r.pending = nil; return r.ctrl(sioReset, sioResetPurgeRX) }
func (r *usbfsRaw) PurgeTX() error            { return r.ctrl(sioReset, sioResetPurgeTX) }
func (r *usbfsRaw) SetLatency(ms uint8) error { return r.ctrl(sioSetLatency, uint16(ms)) }
func (r *usbfsRaw) SetBitMode(mask, mode uint8) error {
	return r.ctrl(sioSetBitMode, uint16(mask)|uint16(mode)<<8)
}
func (r *usbfsRaw) DisableSpecialChars() error {
	if err := r.ctrl(sioSetEventChar, 0); err != nil {
		return err
	}
	return r.ctrl(sioSetErrorChar, 0)
}

func (r *usbfsRaw) bulk(ep uint32, buf []byte, tmo time.Duration) (int, error) {
	ms := uint32(tmo / time.Millisecond)
	if ms == 0 {
		ms = 1
	}
	b := usbBulk{ep: ep, len: uint32(len(buf)), timeout: ms, data: unsafe.Pointer(&buf[0])}
	n, err := ioctl(r.f.Fd(), usbdevfsBulk, unsafe.Pointer(&b))
	runtime.KeepAlive(buf)
	return n, err
}

func (r *usbfsRaw) Write(p []byte) error {
	for len(p) > 0 {
		n, err := r.bulk(r.epOut, p, usbTimeoutMS*time.Millisecond)
		if err != nil {
			return fmt.Errorf("bulk out: %w", err)
		}
		p = p[n:]
	}
	return nil
}

// Read strips the 2 modem-status bytes at the start of every max-packet
// chunk (pyftdi read_data_bytes).
func (r *usbfsRaw) Read(n int, timeout time.Duration) ([]byte, error) {
	deadline := time.Now().Add(timeout)
	buf := make([]byte, 8*r.maxPacket)
	for len(r.pending) < n {
		left := time.Until(deadline)
		if left <= 0 {
			break
		}
		if left > 50*time.Millisecond {
			left = 50 * time.Millisecond
		}
		got, err := r.bulk(r.epIn, buf, left)
		if err != nil {
			if errors.Is(err, syscall.ETIMEDOUT) {
				continue
			}
			return nil, fmt.Errorf("bulk in: %w", err)
		}
		for off := 0; off < got; off += r.maxPacket {
			end := off + r.maxPacket
			if end > got {
				end = got
			}
			if end-off > ftdiStatusBytes {
				r.pending = append(r.pending, buf[off+ftdiStatusBytes:end]...)
			}
		}
	}
	k := n
	if k > len(r.pending) {
		k = len(r.pending)
	}
	out := append([]byte(nil), r.pending[:k]...)
	r.pending = r.pending[k:]
	return out, nil
}

func (r *usbfsRaw) reattach() error {
	c := usbIoctl{ifno: int32(r.ifno), ioctlCode: usbdevfsConnect}
	_, err := ioctl(r.f.Fd(), usbdevfsIoctl, unsafe.Pointer(&c))
	return err
}

// Close releases interface 0 and re-binds the kernel driver (ftdi_sio).
// The bit mode is NOT reset (pyftdi close(freeze=True)).
func (r *usbfsRaw) Close() error {
	if r.closed {
		return nil
	}
	r.closed = true
	var first error
	if r.claimed {
		ifno := r.ifno
		if _, err := ioctl(r.f.Fd(), usbdevfsReleaseInterface, unsafe.Pointer(&ifno)); err != nil {
			first = fmt.Errorf("release interface: %w", err)
		}
	}
	if err := r.reattach(); err != nil && first == nil {
		first = fmt.Errorf("reattach kernel driver: %w", err)
	}
	if err := r.f.Close(); err != nil && first == nil {
		first = err
	}
	return first
}

// Open opens channel A of the FT2232H with the given serial as an SPI master.
func Open(serial string, pins PinMap, freq float64) (*MPSSE, error) {
	r, s, err := openUsbfs(serial)
	if err != nil {
		return nil, err
	}
	return OpenMPSSE(r, pins, freq, fmt.Sprintf("FT2232H %s (usbfs %s, ch A)", s.serial, s.node()))
}

// Reattach re-binds the kernel driver to interface 0 of the device with the
// given serial (recovery after a crash).  Sends no USB traffic to the FTDI
// other than the usbfs CONNECT request.
func Reattach(serial string) error {
	s, err := findDev(serial)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(s.node(), os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	c := usbIoctl{ifno: 0, ioctlCode: usbdevfsConnect}
	_, err = ioctl(f.Fd(), usbdevfsIoctl, unsafe.Pointer(&c))
	return err
}
