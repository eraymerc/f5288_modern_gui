//go:build windows

package ftdi

// Windows loader: ftd2xx.dll from FTDI's CDM driver package, loaded at run
// time (no cgo, nothing bundled).

import (
	"fmt"
	"syscall"
	"unsafe"
)

func loadD2XX() (*d2xxFuncs, error) {
	dll := syscall.NewLazyDLL("ftd2xx.dll")
	if err := dll.Load(); err != nil {
		return nil, fmt.Errorf("ftd2xx.dll not found (%v): install FTDI's CDM/D2XX driver package from ftdichip.com", err)
	}
	p := func(name string) *syscall.LazyProc { return dll.NewProc(name) }
	listDevices, create, detail := p("FT_ListDevices"), p("FT_CreateDeviceInfoList"), p("FT_GetDeviceInfoDetail")
	openEx, closeH, reset := p("FT_OpenEx"), p("FT_Close"), p("FT_ResetDevice")
	usbParams, latency, bitmode := p("FT_SetUSBParameters"), p("FT_SetLatencyTimer"), p("FT_SetBitMode")
	purge, chars, tmo := p("FT_Purge"), p("FT_SetChars"), p("FT_SetTimeouts")
	write, read, queue := p("FT_Write"), p("FT_Read"), p("FT_GetQueueStatus")
	for _, x := range []*syscall.LazyProc{listDevices, create, detail, openEx, closeH, reset, usbParams,
		latency, bitmode, purge, chars, tmo, write, read, queue} {
		if err := x.Find(); err != nil {
			return nil, fmt.Errorf("ftd2xx.dll: %v", err)
		}
	}
	u := func(x unsafe.Pointer) uintptr { return uintptr(x) }
	return &d2xxFuncs{
		ListDevices: func(a1, a2 unsafe.Pointer, fl uint32) uintptr {
			r, _, _ := listDevices.Call(u(a1), u(a2), uintptr(fl))
			return r
		},
		CreateDeviceInfoList: func(n *uint32) uintptr {
			r, _, _ := create.Call(u(unsafe.Pointer(n)))
			return r
		},
		GetDeviceInfoDetail: func(i uint32, fl, ty, id, loc *uint32, ser, desc *byte, h *uintptr) uintptr {
			r, _, _ := detail.Call(uintptr(i), u(unsafe.Pointer(fl)), u(unsafe.Pointer(ty)), u(unsafe.Pointer(id)),
				u(unsafe.Pointer(loc)), u(unsafe.Pointer(ser)), u(unsafe.Pointer(desc)), u(unsafe.Pointer(h)))
			return r
		},
		OpenEx: func(arg *byte, fl uint32, h *uintptr) uintptr {
			r, _, _ := openEx.Call(u(unsafe.Pointer(arg)), uintptr(fl), u(unsafe.Pointer(h)))
			return r
		},
		Close:       func(h uintptr) uintptr { r, _, _ := closeH.Call(h); return r },
		ResetDevice: func(h uintptr) uintptr { r, _, _ := reset.Call(h); return r },
		SetUSBParameters: func(h uintptr, in, out uint32) uintptr {
			r, _, _ := usbParams.Call(h, uintptr(in), uintptr(out))
			return r
		},
		SetLatencyTimer: func(h uintptr, ms uint8) uintptr { r, _, _ := latency.Call(h, uintptr(ms)); return r },
		SetBitMode: func(h uintptr, mask, mode uint8) uintptr {
			r, _, _ := bitmode.Call(h, uintptr(mask), uintptr(mode))
			return r
		},
		Purge: func(h uintptr, mask uint32) uintptr { r, _, _ := purge.Call(h, uintptr(mask)); return r },
		SetChars: func(h uintptr, ev, evEn, er, erEn uint8) uintptr {
			r, _, _ := chars.Call(h, uintptr(ev), uintptr(evEn), uintptr(er), uintptr(erEn))
			return r
		},
		SetTimeouts: func(h uintptr, rd, wr uint32) uintptr {
			r, _, _ := tmo.Call(h, uintptr(rd), uintptr(wr))
			return r
		},
		Write: func(h uintptr, b *byte, n uint32, w *uint32) uintptr {
			r, _, _ := write.Call(h, u(unsafe.Pointer(b)), uintptr(n), u(unsafe.Pointer(w)))
			return r
		},
		Read: func(h uintptr, b *byte, n uint32, g *uint32) uintptr {
			r, _, _ := read.Call(h, u(unsafe.Pointer(b)), uintptr(n), u(unsafe.Pointer(g)))
			return r
		},
		GetQueueStatus: func(h uintptr, n *uint32) uintptr {
			r, _, _ := queue.Call(h, u(unsafe.Pointer(n)))
			return r
		},
	}, nil
}
