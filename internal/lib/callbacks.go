package lib

// Go callbacks called from C (f5288_port_t of the device).  The preamble of
// this file may only contain declarations (cgo //export rule).

/*
#include <stdint.h>
#include <stddef.h>
#include "f5288_proto.h"
#include "f5288_safety.h"
*/
import "C"

import (
	"runtime/cgo"
	"time"
	"unsafe"
)

func devFromHandle(h C.uintptr_t) *Dev {
	return cgo.Handle(uintptr(h)).Value().(*Dev)
}

//export goSpiXfer
func goSpiXfer(h C.uintptr_t, tx *C.uint8_t, rx *C.uint8_t, n C.size_t) C.int {
	d := devFromHandle(h)
	out := C.GoBytes(unsafe.Pointer(tx), C.int(n))
	in, err := d.bus.Transfer(out)
	if d.OnFrame != nil {
		d.OnFrame(out, in, err)
	}
	if err != nil {
		d.cbErr = err
		return -1
	}
	if rx != nil {
		dst := unsafe.Slice((*byte)(unsafe.Pointer(rx)), int(n))
		copy(dst, in)
	}
	return 0
}

//export goGpioSet
func goGpioSet(h C.uintptr_t, pin C.int, level C.int) C.int {
	d := devFromHandle(h)
	if err := d.bus.SetPin(pinOf(int(pin)), int(level)); err != nil {
		d.cbErr = err
		return -1
	}
	return 0
}

//export goDelayUs
func goDelayUs(h C.uintptr_t, us C.uint32_t) {
	_ = h
	time.Sleep(time.Duration(us) * time.Microsecond)
}

//export goConfirm
func goConfirm(h C.uintptr_t, frames *C.f5288_frame_t, n C.size_t, agg *C.f5288_assessment_t) C.int {
	d := devFromHandle(h)
	if d.Confirm == nil {
		return 1
	}
	var fs [][]byte
	if frames != nil && n > 0 {
		for _, f := range unsafe.Slice(frames, int(n)) {
			fs = append(fs, C.GoBytes(unsafe.Pointer(&f.b[0]), C.int(f.len)))
		}
	}
	if d.Confirm(fs, assessFromC(agg)) {
		return 1
	}
	return 0
}
