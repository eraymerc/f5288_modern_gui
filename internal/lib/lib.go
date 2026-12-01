// Package lib is the cgo binding of f5288_lib (the same C99 library that runs
// on the STM32).  All protocol, register, safety and write-path logic lives
// in C; this package only marshals data and connects the C port callbacks
// (spi_xfer / gpio_set / delay_us / confirm) to an ftdi.SPI bus.
package lib

/*
#cgo CFLAGS: -I${SRCDIR}/../../f5288_lib -std=c99 -O2
#cgo LDFLAGS: -lm
#include "glue.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime/cgo"
	"strings"
	"sync"
	"unsafe"

	"f5288gui/internal/ftdi"
)

// Error codes (f5288_types.h)
const (
	OK           = 0
	ErrArg       = -1
	ErrLen       = -2
	ErrLocked    = -3
	ErrTX        = -4
	ErrForbidden = -5
	ErrCancelled = -6
	ErrIO        = -7
	ErrNoPin     = -8
	ErrTimeout   = -9
	ErrBiasOff   = -10
	ErrADCNoData = -11 // DONE=1 but VALUE=0: no valid conversion
)

// Classes (f5288_class_t)
const (
	ClassRead      = 0
	ClassWrite     = 1
	ClassTX        = 2
	ClassForbidden = 3
)

// Pol: 0 = V, 1 = H
const (
	PolV = 0
	PolH = 1
)

func pinOf(p int) ftdi.Pin { return ftdi.Pin(p) }

// ---------------------------------------------------------------- errors

// Error is a failed library call.
type Error struct {
	Code   int
	Op     string
	Assess Assessment
	Frame  []byte // frame that was refused (for blocked-write logs)
	Cause  error  // bus error behind ErrIO
}

func (e *Error) Error() string {
	msg := C.GoString(C.f5288_strerror(C.int(e.Code)))
	if r := e.Assess.Reasons(); len(r) > 0 && (e.Code == ErrTX || e.Code == ErrForbidden) {
		msg += ": " + strings.Join(r, "; ")
	}
	if e.Cause != nil {
		msg += ": " + e.Cause.Error()
	}
	return e.Op + ": " + msg
}

func (e *Error) Unwrap() error { return e.Cause }

// Code returns the f5288 error code of err (0 if none / not a library error).
func Code(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	if err != nil {
		return ErrIO
	}
	return OK
}

// ---------------------------------------------------------------- assessment

// Assessment mirrors f5288_assessment_t.
type Assessment struct {
	Class      int
	Mode       int
	Forbidden  []string
	Notes      []string
	TxCount    int
	TxReg      int
	TxBits     uint16
	TxFBS      bool
	Action     int // 0 frame, 1 strobe, 2 pin
	StrobeProg int
	Pin        int
	Level      int
}

func (a Assessment) ClassName() string {
	return [...]string{"read", "write", "tx", "forbidden"}[a.Class&3]
}

// Reasons gives human readable reasons (UI / logs).
func (a Assessment) Reasons() []string {
	var r []string
	for _, f := range a.Forbidden {
		r = append(r, "forbidden bit "+f)
	}
	if a.TxReg >= 0 && a.TxBits != 0 {
		r = append(r, fmt.Sprintf("TX/PA bits 0x%04X in reg 0x%02X", a.TxBits, a.TxReg))
	}
	if a.TxFBS {
		r = append(r, "fast beam steering with TRn=1 enables TX")
	}
	if a.Action == 1 && a.TxCount > 0 {
		r = append(r, "STRB in TRX-toggle mode (or unknown) can switch to TX")
	}
	for _, n := range a.Notes {
		switch n {
		case "RESET":
			r = append(r, "CTRL_CFG.RESET: registers return to power-on values")
		case "BROADCAST":
			r = append(r, "broadcast to every chip on the bus")
		}
	}
	return r
}

func assessFromC(a *C.f5288_assessment_t) Assessment {
	out := Assessment{Class: int(a.cls), Mode: int(a.mode), TxCount: int(a.tx_count),
		TxReg: int(a.tx_reg), TxBits: uint16(a.tx_bits), TxFBS: a.tx_fbs != 0,
		Action: int(a.action), StrobeProg: int(a.strobe_prog), Pin: int(a.pin), Level: int(a.level)}
	names := []struct {
		bit  uint8
		name string
	}{{0x01, "IO_TEST"}, {0x02, "SCAN_MODE"}, {0x04, "SHIFTREG_ADDR_PROG"}, {0x08, "OTP_PROG"},
		{0x80, "MALFORMED"}}
	for _, n := range names {
		if uint8(a.forbidden)&n.bit != 0 {
			out.Forbidden = append(out.Forbidden, n.name)
		}
	}
	if a.notes&1 != 0 {
		out.Notes = append(out.Notes, "RESET")
	}
	if a.notes&2 != 0 {
		out.Notes = append(out.Notes, "BROADCAST")
	}
	return out
}

// Assess classifies one frame (f5288_assess).
func Assess(frame []byte) Assessment {
	var a C.f5288_assessment_t
	if len(frame) == 0 {
		C.f5288_assess(nil, 0, &a)
	} else {
		C.f5288_assess((*C.uint8_t)(unsafe.Pointer(&frame[0])), C.size_t(len(frame)), &a)
	}
	return assessFromC(&a)
}

// AssessStrobe classifies an STRB pulse for a STROBE_PROG value (-1 unknown).
func AssessStrobe(prog int) Assessment {
	var a C.f5288_assessment_t
	C.f5288_assess_strobe(C.int(prog), &a)
	return assessFromC(&a)
}

// ---------------------------------------------------------------- frames

func frame(n C.int, b []byte) ([]byte, error) {
	if n < 0 {
		return nil, &Error{Code: int(n), Op: "build frame"}
	}
	return b[:n], nil
}

func bi(v bool) C.int {
	if v {
		return 1
	}
	return 0
}

func bufp(b []byte) *C.uint8_t { return (*C.uint8_t)(unsafe.Pointer(&b[0])) }

// range-check helper: C takes uint8/uint16, so reject values that would wrap
func fits(v, max int) bool { return v >= 0 && v <= max }

func LclRegRd(chip, reg int) ([]byte, error) {
	b := make([]byte, 5)
	if !fits(chip, 255) || !fits(reg, 255) {
		return nil, &Error{Code: ErrArg, Op: "lcl_reg_rd"}
	}
	return frame(C.f5288_lcl_reg_rd(bufp(b), C.uint8_t(chip), C.uint8_t(reg)), b)
}

func LclRegWr(chip, reg int, data uint16, latch bool) ([]byte, error) {
	b := make([]byte, 5)
	if !fits(chip, 255) || !fits(reg, 255) {
		return nil, &Error{Code: ErrArg, Op: "lcl_reg_wr"}
	}
	return frame(C.f5288_lcl_reg_wr(bufp(b), C.uint8_t(chip), C.uint8_t(reg), C.uint16_t(data), bi(latch)), b)
}

func GblRegWr(reg int, data uint16, latch, subEn bool, sub int) ([]byte, error) {
	b := make([]byte, 5)
	if !fits(reg, 255) || !fits(sub, 255) {
		return nil, &Error{Code: ErrArg, Op: "gbl_reg_wr"}
	}
	return frame(C.f5288_gbl_reg_wr(bufp(b), C.uint8_t(reg), C.uint16_t(data), bi(latch), bi(subEn), C.uint8_t(sub)), b)
}

func LclLutRd(chip, ch, pol, addr int) ([]byte, error) {
	b := make([]byte, 5)
	if !fits(chip, 255) || !fits(ch, 255) || !fits(pol, 255) || !fits(addr, 0xFFFF) {
		return nil, &Error{Code: ErrArg, Op: "lcl_lut_rd"}
	}
	return frame(C.f5288_lcl_lut_rd(bufp(b), C.uint8_t(chip), C.uint8_t(ch), C.uint8_t(pol), C.uint16_t(addr)), b)
}

func LclLutWr(chip, ch, pol, addr int, data uint16) ([]byte, error) {
	b := make([]byte, 5)
	if !fits(chip, 255) || !fits(ch, 255) || !fits(pol, 255) || !fits(addr, 0xFFFF) {
		return nil, &Error{Code: ErrArg, Op: "lcl_lut_wr"}
	}
	return frame(C.f5288_lcl_lut_wr(bufp(b), C.uint8_t(chip), C.uint8_t(ch), C.uint8_t(pol), C.uint16_t(addr), C.uint16_t(data)), b)
}

func GblLutWr(ch, pol, addr int, data uint16) ([]byte, error) {
	b := make([]byte, 5)
	if !fits(ch, 255) || !fits(pol, 255) || !fits(addr, 0xFFFF) {
		return nil, &Error{Code: ErrArg, Op: "gbl_lut_wr"}
	}
	return frame(C.f5288_gbl_lut_wr(bufp(b), C.uint8_t(ch), C.uint8_t(pol), C.uint16_t(addr), C.uint16_t(data)), b)
}

func LclFstBmStr(chip, pol, addr int, tx, latch bool) ([]byte, error) {
	b := make([]byte, 5)
	if !fits(chip, 255) || !fits(pol, 255) || !fits(addr, 0xFFFF) {
		return nil, &Error{Code: ErrArg, Op: "lcl_fst_bm_str"}
	}
	return frame(C.f5288_lcl_fst_bm_str(bufp(b), C.uint8_t(chip), C.uint8_t(pol), C.uint16_t(addr), bi(tx), bi(latch)), b)
}

func GblFstBmStr(pol, addr int, tx, latch, toggle, subEn bool, sub int) ([]byte, error) {
	b := make([]byte, 5)
	if !fits(pol, 255) || !fits(addr, 0xFFFF) || !fits(sub, 255) {
		return nil, &Error{Code: ErrArg, Op: "gbl_fst_bm_str"}
	}
	return frame(C.f5288_gbl_fst_bm_str(bufp(b), C.uint8_t(pol), C.uint16_t(addr), bi(tx), bi(latch), bi(toggle), bi(subEn), C.uint8_t(sub)), b)
}

// ParseRead extracts Data[15:0] of a 5-byte read response.
func ParseRead(rx []byte) (uint16, error) {
	if len(rx) == 0 {
		return 0, &Error{Code: ErrLen, Op: "parse_read"}
	}
	var v C.uint16_t
	if rc := C.f5288_parse_read(bufp(rx), C.size_t(len(rx)), &v); rc != 0 {
		return 0, &Error{Code: int(rc), Op: "parse_read"}
	}
	return uint16(v), nil
}

// Decoded mirrors f5288_decoded_t (-1 = field not present).
type Decoded struct {
	Mode                                      int
	Chip, Reg, Channel, Pol, LutAddr, Data    int
	Latch, TX, ToggleEn, SubarrayEn, Subarray int
}

func Decode(f []byte) (Decoded, error) {
	if len(f) == 0 {
		return Decoded{}, &Error{Code: ErrLen, Op: "decode"}
	}
	var d C.f5288_decoded_t
	if rc := C.f5288_decode(bufp(f), C.size_t(len(f)), &d); rc != 0 {
		return Decoded{}, &Error{Code: int(rc), Op: "decode"}
	}
	return Decoded{int(d.mode), int(d.chip), int(d.reg), int(d.channel), int(d.pol), int(d.lut_addr),
		int(d.data), int(d.latch), int(d.tx), int(d.toggle_en), int(d.subarray_en), int(d.subarray)}, nil
}

func ModeName(m int) string { return C.GoString(C.f5288_mode_name(C.int(m))) }

// Describe formats a frame like protocol.Decoded.__str__ of the Python
// reference, e.g. "LCL_REG_WR(chip=0x0, reg=0x6, latch=True, data=0x1100)".
func Describe(f []byte) string {
	d, err := Decode(f)
	if err != nil {
		return fmt.Sprintf("<malformed %x>", f)
	}
	h := func(k string, v int) string { return fmt.Sprintf("%s=%#x", k, v) }
	bo := func(k string, v int) string {
		if v != 0 {
			return k + "=True"
		}
		return k + "=False"
	}
	p := func(v int) string {
		if v == 1 {
			return "pol=H"
		}
		return "pol=V"
	}
	var parts []string
	switch d.Mode {
	case 0:
		parts = []string{h("chip", d.Chip), h("reg", d.Reg)}
	case 1:
		parts = []string{h("chip", d.Chip), h("reg", d.Reg), bo("latch", d.Latch), h("data", d.Data)}
	case 3:
		parts = []string{h("reg", d.Reg), h("data", d.Data), bo("latch", d.Latch), bo("subarray_en", d.SubarrayEn), h("subarray", d.Subarray)}
	case 2:
		parts = []string{h("channel", d.Channel), p(d.Pol), h("lut_addr", d.LutAddr), h("data", d.Data)}
	case 6, 7:
		parts = []string{h("channel", d.Channel), p(d.Pol), h("chip", d.Chip), h("lut_addr", d.LutAddr)}
		if d.Mode == 6 {
			parts = append(parts, h("data", d.Data))
		}
	case 5:
		parts = []string{p(d.Pol), h("lut_addr", d.LutAddr), bo("latch", d.Latch), bo("tx", d.TX), h("chip", d.Chip)}
	case 4:
		parts = []string{bo("toggle_en", d.ToggleEn), bo("subarray_en", d.SubarrayEn), h("subarray", d.Subarray), p(d.Pol), bo("tx", d.TX), bo("latch", d.Latch), h("lut_addr", d.LutAddr)}
	}
	return ModeName(d.Mode) + "(" + strings.Join(parts, ", ") + ")"
}

// ---------------------------------------------------------------- registers

type Field struct {
	Name     string
	MSB, LSB int
	Access   string
	Desc     string
}

func (f Field) Mask() uint16        { return uint16(((1 << (f.MSB - f.LSB + 1)) - 1) << f.LSB) }
func (f Field) Get(v uint16) uint16 { return (v & f.Mask()) >> f.LSB }
func (f Field) Bits() string {
	if f.MSB == f.LSB {
		return fmt.Sprint(f.MSB)
	}
	return fmt.Sprintf("%d:%d", f.MSB, f.LSB)
}

type Register struct {
	Name     string
	Offset   int
	Default  uint16
	Section  string
	Title    string
	Note     string
	Fields   []Field
	Readable bool
	Writable uint16 // RW|WO mask
	WOMask   uint16
}

// Access string like registers.py Register.access ("RO/RW/WO" sorted).
func (r Register) Access() string {
	set := map[string]bool{}
	for _, f := range r.Fields {
		set[f.Access] = true
	}
	var out []string
	for _, k := range []string{"RO", "RW", "WO"} {
		if set[k] {
			out = append(out, k)
		}
	}
	return strings.Join(out, "/")
}

func (r Register) HasRW() bool {
	for _, f := range r.Fields {
		if f.Access == "RW" {
			return true
		}
	}
	return false
}

var (
	regsOnce sync.Once
	regs     []Register
	regIdx   map[int]int
)

// Registers returns the C register table (datasheet section 8).
func Registers() []Register {
	regsOnce.Do(func() {
		regIdx = map[int]int{}
		acc := []string{"RW", "RO", "WO"}
		for i := 0; i < int(C.F5288_REG_COUNT); i++ {
			cr := &C.f5288_regs[i]
			r := Register{Name: C.GoString(cr.name), Offset: int(cr.offset), Default: uint16(cr.default_val),
				Section: C.GoString(cr.section), Title: C.GoString(cr.title), Note: C.GoString(cr.note),
				Readable: C.f5288_reg_readable(cr) != 0, Writable: uint16(C.f5288_reg_writable_mask(cr)),
				WOMask: uint16(C.f5288_reg_wo_mask(cr))}
			for _, f := range unsafe.Slice(cr.fields, int(cr.nfields)) {
				r.Fields = append(r.Fields, Field{C.GoString(f.name), int(f.msb), int(f.lsb), acc[f.access], C.GoString(f.desc)})
			}
			regIdx[r.Offset] = len(regs)
			regs = append(regs, r)
		}
	})
	return regs
}

// RegByOffset returns the register at offset, or nil.
func RegByOffset(off int) *Register {
	Registers()
	if i, ok := regIdx[off]; ok {
		return &regs[i]
	}
	return nil
}

// RegTable converts the C table for ftdi.NewMock.
func RegTable() ftdi.RegTable {
	var t ftdi.RegTable
	for _, r := range Registers() {
		t.Defined[r.Offset] = true
		t.Default[r.Offset] = r.Default
		t.Writable[r.Offset] = r.Writable
	}
	return t
}

// ---------------------------------------------------------------- phase / gain / beam

func PhaseCodeDeg(deg float64) int { return int(C.f5288_phase_code_deg(C.double(deg))) }
func PhaseCodeToDeg(code int) float64 {
	return float64(C.f5288_phase_code_to_deg(C.uint8_t(code)))
}
func TxPhaseByte(code, corr int) uint8 {
	return uint8(C.f5288_tx_phase_byte(C.uint8_t(code), C.uint8_t(corr)))
}
func RxPhaseByte(code, corr int) uint8 {
	return uint8(C.f5288_rx_phase_byte(C.uint8_t(code), C.uint8_t(corr)))
}
func SetWord(phaseByte uint8, gain int) uint16 {
	return uint16(C.f5288_set_word(C.uint8_t(phaseByte), C.uint8_t(gain)))
}
func SetRegOffset(pol, ch int, tx bool) int {
	return int(C.f5288_set_reg_offset(C.uint8_t(pol), C.uint8_t(ch), bi(tx)))
}

// GainAttenDB: typical attenuation in dB for a VGA code (datasheet Tables 5/7).
func GainAttenDB(tx bool, code int) float64 {
	return float64(C.f5288_gain_atten_cdb(bi(tx), C.uint8_t(code))) / 100
}

// GainCodeForAtten: datasheet table code closest to the attenuation (dB).
func GainCodeForAtten(tx bool, db float64) int {
	if db < 0 {
		db = 0
	}
	if db > 600 {
		db = 600
	}
	return int(C.f5288_gain_code_for_atten(bi(tx), C.uint16_t(db*100+0.5)))
}

// Array is the beam-steering geometry (f5288_array_t).
type Array struct {
	FreqHz float64
	X, Y   []float64 // mm, index i = channel i+1 (max 4)
	Offset []float64 // per-channel calibration (deg), optional
}

func DefaultArray() Array {
	var a C.f5288_array_t
	C.f5288_array_default(&a)
	return arrayFromC(&a)
}

func arrayFromC(a *C.f5288_array_t) Array {
	out := Array{FreqHz: float64(a.freq_hz)}
	for i := 0; i < int(a.n); i++ {
		out.X = append(out.X, float64(a.x_mm[i]))
		out.Y = append(out.Y, float64(a.y_mm[i]))
		out.Offset = append(out.Offset, float64(a.offset_deg[i]))
	}
	return out
}

func (a Array) toC() (C.f5288_array_t, error) {
	var c C.f5288_array_t
	n := len(a.X)
	if n < 1 || n > 4 || len(a.Y) != n || a.FreqHz <= 0 {
		return c, &Error{Code: ErrArg, Op: "array geometry"}
	}
	c.n = C.uint8_t(n)
	c.freq_hz = C.double(a.FreqHz)
	for i := 0; i < n; i++ {
		c.x_mm[i] = C.float(a.X[i])
		c.y_mm[i] = C.float(a.Y[i])
		if i < len(a.Offset) {
			c.offset_deg[i] = C.float(a.Offset[i])
		}
	}
	return c, nil
}

// SteerPhases returns ideal phases (deg) and 6-bit codes for (theta, phi).
func SteerPhases(a Array, theta, phi float64) ([4]float64, [4]int, error) {
	var ph [4]float64
	var codes [4]int
	c, err := a.toC()
	if err != nil {
		return ph, codes, err
	}
	var p [4]C.float
	var k [4]C.uint8_t
	C.f5288_steer_phases(&c, C.float(theta), C.float(phi), &p[0])
	C.f5288_steer_codes(&c, C.float(theta), C.float(phi), &k[0])
	for i := 0; i < 4; i++ {
		ph[i], codes[i] = float64(p[i]), int(k[i])
	}
	return ph, codes, nil
}

// ArrayFactor: normalised |AF| (0..1) for phase codes (amp nil = uniform).
func ArrayFactor(a Array, codes [4]int, amp []float64, theta, phi float64) float64 {
	c, err := a.toC()
	if err != nil {
		return 0
	}
	var k [4]C.uint8_t
	for i := range codes {
		k[i] = C.uint8_t(codes[i] & 63)
	}
	if amp != nil {
		var am [4]C.float
		for i := 0; i < 4 && i < len(amp); i++ {
			am[i] = C.float(amp[i])
		}
		return float64(C.f5288_array_factor_codes(&c, &k[0], &am[0], C.float(theta), C.float(phi)))
	}
	return float64(C.f5288_array_factor_codes(&c, &k[0], nil, C.float(theta), C.float(phi)))
}

// ArrayGainRel: |sum w e^(j psi)| / n for phase codes and linear amplitudes,
// relative to the ideal uniform full-gain array (1.0 = 0 dB).
func ArrayGainRel(a Array, codes [4]int, amp [4]float64, theta, phi float64) float64 {
	c, err := a.toC()
	if err != nil {
		return 0
	}
	var ph, am [4]C.float
	for i := range codes {
		ph[i] = C.float(PhaseCodeToDeg(codes[i] & 63))
		am[i] = C.float(amp[i])
	}
	return float64(C.f5288_array_gain_rel(&c, &ph[0], &am[0], C.float(theta), C.float(phi)))
}

// EstimateAngle: steering angle that maximises |AF| for the codes.
func EstimateAngle(a Array, codes [4]int, phi, step float64) float64 {
	c, err := a.toC()
	if err != nil {
		return 0
	}
	var k [4]C.uint8_t
	for i := range codes {
		k[i] = C.uint8_t(codes[i] & 63)
	}
	return float64(C.f5288_estimate_angle(&c, &k[0], C.float(phi), C.float(step)))
}

// ---------------------------------------------------------------- device

// Dev is one F5288 behind an ftdi.SPI bus.  Methods are serialised.
type Dev struct {
	mu      *sync.Mutex // shared by devices opened with OpenShared
	g       *C.gb_dev_t
	h       cgo.Handle
	bus     ftdi.SPI
	cbErr   error
	OnFrame func(tx, rx []byte, err error)           // every bus transfer
	Confirm func(frames [][]byte, a Assessment) bool // used when confirm is enabled
}

// Open creates a device for chip address chip (read-only, TX off).
func Open(bus ftdi.SPI, chip int) (*Dev, error) {
	if !fits(chip, 0x7F) {
		return nil, &Error{Code: ErrArg, Op: "open"}
	}
	return open(bus, chip, &sync.Mutex{})
}

// OpenShared creates a second device on the same bus and chip that shares
// peer's lock, so calls of both are serialised exactly like one device.
// Each device has its own C policy and OnFrame callback (used for UI vs MCP
// origin tagging).
func OpenShared(peer *Dev) (*Dev, error) {
	return open(peer.bus, peer.Chip(), peer.mu)
}

func open(bus ftdi.SPI, chip int, mu *sync.Mutex) (*Dev, error) {
	d := &Dev{bus: bus, mu: mu}
	d.h = cgo.NewHandle(d)
	var rc C.int
	d.g = C.gb_new(C.uintptr_t(d.h), C.uint8_t(chip), &rc)
	if d.g == nil {
		d.h.Delete()
		return nil, &Error{Code: int(rc), Op: "open"}
	}
	return d, nil
}

// Close frees the C device (the bus is closed by its owner).
func (d *Dev) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.g != nil {
		C.gb_free(d.g)
		d.g = nil
		d.h.Delete()
	}
}

func (d *Dev) Bus() ftdi.SPI { return d.bus }
func (d *Dev) Chip() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.g == nil {
		return 0
	}
	return int(d.g.dev.chip)
}

// SetPolicy sets writes_armed / tx_allowed in the C policy AND the bus guard.
func (d *Dev) SetPolicy(armed, tx bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.g == nil {
		return
	}
	d.g.dev.policy.writes_armed = C.uint8_t(bi(armed))
	d.g.dev.policy.tx_allowed = C.uint8_t(bi(tx))
	d.bus.SetAllowWrites(armed)
}

func (d *Dev) Policy() (armed, tx bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.g == nil {
		return false, false
	}
	return d.g.dev.policy.writes_armed != 0, d.g.dev.policy.tx_allowed != 0
}

// SetConfirm enables / disables the confirm callback in the C write path.
func (d *Dev) SetConfirm(on bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.g == nil {
		return
	}
	C.gb_set_confirm(d.g, bi(on))
}

// WritesSent is the number of write frames / pin actions sent.
func (d *Dev) WritesSent() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.g == nil {
		return 0
	}
	return int(d.g.dev.writes_sent)
}

// call runs fn under the lock and converts the C return code.
func (d *Dev) call(op string, fn func() C.int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.g == nil {
		return &Error{Code: ErrIO, Op: op, Cause: errors.New("device closed")}
	}
	d.cbErr = nil
	rc := int(fn())
	if rc >= 0 {
		return nil
	}
	e := &Error{Code: rc, Op: op, Cause: d.cbErr}
	if rc == ErrLocked || rc == ErrTX || rc == ErrForbidden || rc == ErrCancelled {
		e.Assess = assessFromC(&d.g.dev.last)
		lf := d.g.dev.last_frame
		if lf.len > 0 && lf.len <= 5 {
			e.Frame = C.GoBytes(unsafe.Pointer(&lf.b[0]), C.int(lf.len))
		}
	}
	return e
}

func (d *Dev) ReadReg(reg int) (uint16, error) {
	var v C.uint16_t
	if !fits(reg, 0x7F) {
		return 0, &Error{Code: ErrArg, Op: "read_reg"}
	}
	err := d.call(fmt.Sprintf("read reg 0x%02X", reg), func() C.int { return C.f5288_read_reg(&d.g.dev, C.uint8_t(reg), &v) })
	return uint16(v), err
}

func (d *Dev) ReadLUT(ch, pol, addr int) (uint16, error) {
	var v C.uint16_t
	if !fits(ch, 4) || !fits(pol, 1) || !fits(addr, 0x3FF) {
		return 0, &Error{Code: ErrArg, Op: "read_lut"}
	}
	err := d.call("read lut", func() C.int {
		return C.f5288_read_lut(&d.g.dev, C.uint8_t(ch), C.uint8_t(pol), C.uint16_t(addr), &v)
	})
	return uint16(v), err
}

func (d *Dev) ChipID() (uint16, error) { return d.ReadReg(0x08) }

func ChipIDOK(id uint16) bool { return C.f5288_chip_id_ok(C.uint16_t(id)) != 0 }

// WriteFrames is the Go entry into the C single write path.
func (d *Dev) WriteFrames(frames [][]byte) error {
	if len(frames) == 0 {
		return nil
	}
	cf := make([]C.f5288_frame_t, len(frames))
	for i, f := range frames {
		if len(f) == 0 || len(f) > 5 {
			return &Error{Code: ErrLen, Op: "write frames"}
		}
		for k, b := range f {
			cf[i].b[k] = C.uint8_t(b)
		}
		cf[i].len = C.uint8_t(len(f))
	}
	// cf is Go memory without Go pointers inside: allowed to pass to C
	return d.call("write", func() C.int { return C.f5288_write_frames(&d.g.dev, &cf[0], C.size_t(len(cf))) })
}

func (d *Dev) WriteReg(reg int, v uint16, latch bool) error {
	if !fits(reg, 0x7F) {
		return &Error{Code: ErrArg, Op: "write_reg"}
	}
	return d.call(fmt.Sprintf("write reg 0x%02X", reg), func() C.int {
		return C.f5288_write_reg(&d.g.dev, C.uint8_t(reg), C.uint16_t(v), bi(latch))
	})
}

func (d *Dev) WriteRegGlobal(reg int, v uint16, latch bool, subarray int) error {
	if !fits(reg, 0x7F) {
		return &Error{Code: ErrArg, Op: "write_reg_global"}
	}
	return d.call("write reg global", func() C.int {
		return C.f5288_write_reg_global(&d.g.dev, C.uint8_t(reg), C.uint16_t(v), bi(latch), C.int(subarray))
	})
}

func (d *Dev) WriteLUT(ch, pol, addr int, v uint16) error {
	if !fits(ch, 255) || !fits(pol, 255) || !fits(addr, 0xFFFF) {
		return &Error{Code: ErrArg, Op: "write_lut"}
	}
	return d.call("write lut", func() C.int {
		return C.f5288_write_lut(&d.g.dev, C.uint8_t(ch), C.uint8_t(pol), C.uint16_t(addr), C.uint16_t(v))
	})
}

func (d *Dev) WriteLUTEntry(pol, addr int, words [4]uint16) error {
	if !fits(pol, 255) || !fits(addr, 0xFFFF) {
		return &Error{Code: ErrArg, Op: "write_lut_entry"}
	}
	w := [4]C.uint16_t{C.uint16_t(words[0]), C.uint16_t(words[1]), C.uint16_t(words[2]), C.uint16_t(words[3])}
	return d.call("write lut entry", func() C.int {
		return C.f5288_write_lut_entry(&d.g.dev, C.uint8_t(pol), C.uint16_t(addr), &w[0])
	})
}

func (d *Dev) BeamSteer(pol, addr int, tx, latch bool) error {
	if !fits(pol, 255) || !fits(addr, 0xFFFF) {
		return &Error{Code: ErrArg, Op: "beam_steer"}
	}
	return d.call("fast beam steer", func() C.int {
		return C.f5288_beam_steer(&d.g.dev, C.uint8_t(pol), C.uint16_t(addr), bi(tx), bi(latch))
	})
}

func (d *Dev) ModifyReg(reg int, mask, value uint16, latch bool) (uint16, error) {
	var nv C.uint16_t
	if !fits(reg, 0x7F) {
		return 0, &Error{Code: ErrArg, Op: "modify_reg"}
	}
	err := d.call(fmt.Sprintf("modify reg 0x%02X", reg), func() C.int {
		return C.f5288_modify_reg(&d.g.dev, C.uint8_t(reg), C.uint16_t(mask), C.uint16_t(value), bi(latch), &nv)
	})
	return uint16(nv), err
}

func (d *Dev) Strobe() error {
	return d.call("strobe", func() C.int { return C.f5288_strobe(&d.g.dev) })
}

func (d *Dev) PinWrite(pin ftdi.Pin, level int) error {
	return d.call("pin "+pin.String(), func() C.int {
		return C.f5288_pin_write(&d.g.dev, C.f5288_pin_t(pin), C.int(level))
	})
}

// Chan mirrors f5288_chan_t.
type Chan struct {
	Raw       uint16
	PhaseCode int
	Corr      int
	GainCode  int
}

func (d *Dev) GetChannel(pol, ch int, tx bool) (Chan, error) {
	var c C.f5288_chan_t
	if !fits(pol, 255) || !fits(ch, 255) {
		return Chan{}, &Error{Code: ErrArg, Op: "get_channel"}
	}
	err := d.call("get channel", func() C.int {
		return C.f5288_get_channel(&d.g.dev, C.uint8_t(pol), C.uint8_t(ch), bi(tx), &c)
	})
	return Chan{uint16(c.raw), int(c.phase_code), int(c.corr), int(c.gain_code)}, err
}

func (d *Dev) SetChannel(pol, ch int, tx bool, phaseCode, gainCode int, latch bool) error {
	if !fits(pol, 255) || !fits(ch, 255) || !fits(phaseCode, 255) || !fits(gainCode, 255) {
		return &Error{Code: ErrArg, Op: "set_channel"}
	}
	return d.call("set channel", func() C.int {
		return C.f5288_set_channel(&d.g.dev, C.uint8_t(pol), C.uint8_t(ch), bi(tx), C.uint8_t(phaseCode), C.uint8_t(gainCode), bi(latch))
	})
}

func (d *Dev) SetPolEnable(pol int, on bool) error {
	return d.call("pol enable", func() C.int { return C.f5288_set_pol_enable(&d.g.dev, C.uint8_t(pol), bi(on)) })
}

func (d *Dev) SetChannelEnable(pol, ch int, on bool) error {
	return d.call("channel enable", func() C.int {
		return C.f5288_set_channel_enable(&d.g.dev, C.uint8_t(pol), C.uint8_t(ch), bi(on))
	})
}

func (d *Dev) SetTRX(pol int, tx bool) error {
	return d.call("trx", func() C.int { return C.f5288_set_trx(&d.g.dev, C.uint8_t(pol), bi(tx)) })
}

// BiasEnabled reads MBIAS.MBIAS_EN (reg 0x05 bit 0, datasheet 8.4).
func (d *Dev) BiasEnabled() (bool, error) {
	var on C.int
	err := d.call("bias", func() C.int { return C.f5288_bias_enabled(&d.g.dev, &on) })
	return on != 0, err
}

// Standby: bias on and no RF channel enabled (datasheet 5.1; f5288_standby).
func (d *Dev) Standby() (bool, error) {
	var sb C.int
	err := d.call("standby", func() C.int { return C.f5288_standby(&d.g.dev, &sb) })
	return sb != 0, err
}

// PolTransmitting: pol EN + TRn = TX + any ENV/ENH TX block (f5288_pol_transmitting).
func (d *Dev) PolTransmitting(pol int) (bool, error) {
	var on C.int
	if !fits(pol, 1) {
		return false, &Error{Code: ErrArg, Op: "pol transmitting"}
	}
	err := d.call("pol transmitting", func() C.int { return C.f5288_pol_transmitting(&d.g.dev, C.uint8_t(pol), &on) })
	return on != 0, err
}

func (d *Dev) ReadTempCode() (int, error) {
	var v C.uint16_t
	err := d.call("temperature", func() C.int { return C.f5288_read_temp_code(&d.g.dev, &v) })
	return int(v), err
}

func (d *Dev) ReadPdetCodes(polMask int) ([8]int, error) {
	var c [8]C.uint16_t
	var out [8]int
	err := d.call("power detectors", func() C.int {
		return C.f5288_read_pdet_codes(&d.g.dev, C.uint8_t(polMask), &c[0])
	})
	for i := range c {
		out[i] = int(c[i])
	}
	return out, err
}
