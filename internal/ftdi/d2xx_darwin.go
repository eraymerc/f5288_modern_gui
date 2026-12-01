//go:build darwin

package ftdi

// macOS loader: libftd2xx.dylib from FTDI's D2XX package, opened at run time
// with purego (no cgo, so this file is compile-checked from Linux with
// GOOS=darwin).  The dylib is never bundled or downloaded by this program.
//
// STATUS: compile-checked only, not tested on hardware.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ebitengine/purego"
)

// d2xxSearchPaths: F5288_D2XX_PATH, /usr/local/lib, /opt/homebrew/lib, next
// to the executable, ../Frameworks inside an .app, then the plain name.
func d2xxSearchPaths() []string {
	var p []string
	if env := os.Getenv("F5288_D2XX_PATH"); env != "" {
		if st, err := os.Stat(env); err == nil && st.IsDir() {
			env = filepath.Join(env, "libftd2xx.dylib")
		}
		p = append(p, env)
	}
	p = append(p, "/usr/local/lib/libftd2xx.dylib", "/opt/homebrew/lib/libftd2xx.dylib")
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		p = append(p, filepath.Join(dir, "libftd2xx.dylib"),
			filepath.Join(dir, "..", "Frameworks", "libftd2xx.dylib"))
	}
	return append(p, "libftd2xx.dylib")
}

func loadD2XX() (f *d2xxFuncs, err error) {
	var lib uintptr
	var tried []string
	for _, path := range d2xxSearchPaths() {
		h, e := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if e == nil {
			lib = h
			break
		}
		tried = append(tried, path)
	}
	if lib == 0 {
		return nil, fmt.Errorf("libftd2xx.dylib not found (tried %s): install FTDI's D2XX driver "+
			"package for macOS and copy libftd2xx.dylib to /usr/local/lib (or set F5288_D2XX_PATH)",
			strings.Join(tried, ", "))
	}
	defer func() {
		if r := recover(); r != nil { // RegisterLibFunc panics on a missing symbol
			f, err = nil, fmt.Errorf("libftd2xx.dylib: %v", r)
		}
	}()
	f = &d2xxFuncs{}
	reg := func(fptr any, name string) { purego.RegisterLibFunc(fptr, lib, name) }
	reg(&f.ListDevices, "FT_ListDevices")
	reg(&f.CreateDeviceInfoList, "FT_CreateDeviceInfoList")
	reg(&f.GetDeviceInfoDetail, "FT_GetDeviceInfoDetail")
	reg(&f.OpenEx, "FT_OpenEx")
	reg(&f.Close, "FT_Close")
	reg(&f.ResetDevice, "FT_ResetDevice")
	reg(&f.SetUSBParameters, "FT_SetUSBParameters")
	reg(&f.SetLatencyTimer, "FT_SetLatencyTimer")
	reg(&f.SetBitMode, "FT_SetBitMode")
	reg(&f.Purge, "FT_Purge")
	reg(&f.SetChars, "FT_SetChars")
	reg(&f.SetTimeouts, "FT_SetTimeouts")
	reg(&f.Write, "FT_Write")
	reg(&f.Read, "FT_Read")
	reg(&f.GetQueueStatus, "FT_GetQueueStatus")
	return f, nil
}
