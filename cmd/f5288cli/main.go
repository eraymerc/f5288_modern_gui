// f5288cli - READ-ONLY command line tool for the F5288 EVB.
//
// It can only send LCL_REG_RD and LCL_LUT_RD frames: the transport is opened
// with writes locked, the C policy is never armed, and there is no write
// command.  Control pins (STRB/RESETB/LNASW) are not mapped.  The kernel
// driver (ftdi_sio) is re-attached on exit, also on errors and signals.
//
//	f5288cli list
//	f5288cli read 0x08
//	f5288cli dump [-out file.csv] [-compare regdump.csv]
//	f5288cli lutread <ch 1..4> <V|H> <addr>
//	f5288cli reattach            (recovery: re-bind ftdi_sio to interface 0)
//	f5288cli -mock mcp-serve [-socket p]  (headless MCP server, emulated chip only)
//
// Flags: -serial FT9EXKR7  -chip 0  -hz 1000000  -mock
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"f5288gui/internal/app"
	"f5288gui/internal/ftdi"
	"f5288gui/internal/lib"
	"f5288gui/internal/mcpipc"
)

var (
	serial  = flag.String("serial", "", "FTDI serial (default: the only FT2232H)")
	chip    = flag.Int("chip", 0, "F5288 chip address")
	hz      = flag.Float64("hz", 1e6, "SPI clock in Hz")
	useMock = flag.Bool("mock", false, "use the emulated chip instead of hardware")
	outPath = flag.String("out", "", "dump: CSV output path")
	cmpPath = flag.String("compare", "", "dump: compare with a CSV dump (dump_regs.py format)")
	sockArg = flag.String("socket", "", "mcp-serve: socket / pipe path (default: the GUI's)")
)

var (
	closeOnce sync.Once
	bus       ftdi.SPI
)

func cleanup() {
	closeOnce.Do(func() {
		if bus != nil {
			if err := bus.Close(); err != nil {
				fmt.Fprintln(os.Stderr, "close:", err)
			}
		}
	})
}

func die(format string, a ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", a...)
	cleanup()
	os.Exit(1)
}

func parseInt(s string) int {
	v, err := strconv.ParseInt(s, 0, 32)
	if err != nil {
		die("bad number %q", s)
	}
	return int(v)
}

func main() {
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: f5288cli [flags] list | read <reg> | dump | lutread <ch> <V|H> <addr> | reattach")
		flag.PrintDefaults()
	}
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		flag.Usage()
		os.Exit(2)
	}
	// allow flags after the sub-command too (f5288cli dump -compare x.csv)
	cmd := args[0]
	if err := flag.CommandLine.Parse(args[1:]); err != nil {
		os.Exit(2)
	}
	args = append([]string{cmd}, flag.Args()...)
	switch args[0] {
	case "list":
		devs, err := ftdi.List()
		if err != nil {
			die("list: %v", err)
		}
		for _, d := range devs {
			fmt.Printf("%s  %s  %s  driver=%s\n", d.Serial, d.Description, d.Path, d.Driver)
		}
		return
	case "mcp-serve":
		// Headless MCP server on the emulated chip only (tests / demos).  It
		// refuses to run without -mock: hardware stays with the GUI.
		if !*useMock {
			die("mcp-serve runs on the mock only: add -mock")
		}
		mcpServe()
		return
	case "reattach":
		s := *serial
		if len(args) > 1 {
			s = args[1]
		}
		if err := ftdi.Reattach(s); err != nil {
			die("reattach: %v", err)
		}
		fmt.Println("kernel driver re-attached to interface 0:", ftdi.Interface0Driver(s))
		return
	}

	// signals: always release the device and re-attach the kernel driver
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		s := <-sig
		fmt.Fprintln(os.Stderr, "signal", s, "- releasing device")
		cleanup()
		os.Exit(130)
	}()
	defer cleanup()
	defer func() {
		if r := recover(); r != nil {
			cleanup()
			panic(r)
		}
	}()

	if *useMock {
		bus = ftdi.NewMock(lib.RegTable(), *chip)
	} else {
		m, err := ftdi.Open(*serial, ftdi.DefaultPinMap(), *hz)
		if err != nil {
			die("open: %v", err)
		}
		bus = m
	}
	// read-only: never call SetAllowWrites(true) / SetPolicy(true, ...)
	dev, err := lib.Open(bus, *chip)
	if err != nil {
		die("lib: %v", err)
	}
	defer dev.Close()
	fmt.Fprintln(os.Stderr, "device:", bus.Info(), "(read-only)")

	switch args[0] {
	case "read":
		if len(args) != 2 {
			die("read <reg>")
		}
		reg := parseInt(args[1])
		v, err := dev.ReadReg(reg)
		if err != nil {
			die("read: %v", err)
		}
		fmt.Printf("reg 0x%02X = 0x%04X", reg, v)
		if r := lib.RegByOffset(reg); r != nil {
			fmt.Printf("  %s", describe(*r, v))
		}
		fmt.Println()
	case "lutread":
		if len(args) != 4 {
			die("lutread <ch 1..4> <V|H> <addr>")
		}
		pol := 0
		if strings.EqualFold(args[2], "H") {
			pol = 1
		}
		v, err := dev.ReadLUT(parseInt(args[1]), pol, parseInt(args[3]))
		if err != nil {
			die("lutread: %v", err)
		}
		fmt.Printf("LUT %s ch%s addr %s = 0x%04X\n", strings.ToUpper(args[2]), args[1], args[3], v)
	case "dump":
		dump(dev)
	default:
		die("unknown command %q", args[0])
	}
}

func fieldsStr(r lib.Register, v uint16) string {
	var p []string
	for _, f := range r.Fields {
		if f.Name != "RSV" {
			p = append(p, fmt.Sprintf("%s[%s]=0x%X", f.Name, f.Bits(), f.Get(v)))
		}
	}
	return strings.Join(p, "; ")
}

func describe(r lib.Register, v uint16) string {
	return fmt.Sprintf("%s (%s): %s", r.Name, r.Section, fieldsStr(r, v))
}

// volatile registers excluded from the "stable" comparison: ADC results
// (8.59) and PCM counters (8.18-8.20) change with every measurement.
func volatile(off int) bool { return off >= 0x60 || (off >= 0x15 && off <= 0x17) }

func dump(dev *lib.Dev) {
	id, err := dev.ChipID()
	if err != nil {
		die("CHIP_ID: %v", err)
	}
	fmt.Printf("CHIP_ID = 0x%04X  (%s)\n", id, describe(*lib.RegByOffset(0x08), id))
	if !lib.ChipIDOK(id) {
		die("CHIP_ID does not look like an F5288 (0x1xxx) - aborting dump")
	}
	header := []string{"offset", "name", "value", "recommended_default", "equals_default", "access",
		"section", "fields", "note"}
	rows := [][]string{header}
	values := map[int]uint16{}
	for _, r := range lib.Registers() {
		if !r.Readable {
			continue
		}
		v, err := dev.ReadReg(r.Offset)
		if err != nil {
			die("read 0x%02X: %v", r.Offset, err)
		}
		values[r.Offset] = v
		eq := "no"
		if v == r.Default {
			eq = "yes"
		}
		rows = append(rows, []string{fmt.Sprintf("0x%02X", r.Offset), r.Name, fmt.Sprintf("0x%04X", v),
			fmt.Sprintf("0x%04X", r.Default), eq, r.Access(), r.Section, fieldsStr(r, v), r.Note})
	}
	out := *outPath
	if out == "" {
		out = "regdump_go_" + time.Now().Format("20060102_150405") + ".csv"
	}
	f, err := os.Create(out)
	if err != nil {
		die("%v", err)
	}
	w := csv.NewWriter(f)
	w.UseCRLF = true // same line ending as Python's csv module
	w.WriteAll(rows)
	f.Close()
	fmt.Printf("wrote %d registers to %s\n", len(rows)-1, out)
	if *cmpPath != "" {
		compare(values, *cmpPath)
	}
}

func compare(values map[int]uint16, path string) {
	f, err := os.Open(path)
	if err != nil {
		die("%v", err)
	}
	defer f.Close()
	recs, err := csv.NewReader(f).ReadAll()
	if err != nil || len(recs) < 2 {
		die("compare: %v", err)
	}
	same, diffStable, diffVolatile, n := 0, 0, 0, 0
	for _, rec := range recs[1:] {
		off, err1 := strconv.ParseInt(rec[0], 0, 32)
		ref, err2 := strconv.ParseUint(rec[2], 0, 16)
		if err1 != nil || err2 != nil {
			continue
		}
		v, ok := values[int(off)]
		if !ok {
			fmt.Printf("  0x%02X %-14s missing in this dump\n", off, rec[1])
			continue
		}
		n++
		if uint16(ref) == v {
			same++
			continue
		}
		kind := "STABLE"
		if volatile(int(off)) {
			kind = "volatile"
			diffVolatile++
		} else {
			diffStable++
		}
		fmt.Printf("  DIFF %-8s 0x%02X %-14s now 0x%04X  reference 0x%04X\n", kind, off, rec[1], v, ref)
	}
	fmt.Printf("compare with %s: %d registers, %d identical, %d differ in stable registers, %d differ in volatile (ADC/PCM data) registers\n",
		path, n, same, diffStable, diffVolatile)
}

func mcpServe() {
	a := app.New(nil)
	if _, err := a.Connect("mock"); err != nil {
		die("mock: %v", err)
	}
	path := *sockArg
	if path == "" {
		path = mcpipc.DefaultPath()
	}
	if err := app.StartMCP(a, path); err != nil {
		die("MCP: %v", err)
	}
	fmt.Fprintln(os.Stderr, "MCP server (mock chip, level read) on", path, "- Ctrl+C to stop")
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	app.StopMCP(a)
	a.Disconnect()
}
