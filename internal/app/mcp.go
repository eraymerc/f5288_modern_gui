package app

// MCP server (api_contract.md "MCP server"): the GUI process hosts an MCP
// server on a local socket/pipe; `f5288-control mcp-bridge` relays stdio to
// it.  Every permission rule is enforced here, independent of the UI:
//   - levels off/read/write/write_tx are set ONLY from the GUI (no tool can);
//   - tools not permitted are not listed (tools/list_changed on change) and
//     every call is re-checked (defence in depth on top of the C write path,
//     which runs on a second lib.Dev whose policy never exceeds the level);
//   - grants drop on restart, disconnect, writes-armed off, TX off, and
//     write_tx expires after 10 minutes;
//   - "Confirm every write" blocks MCP writes on a GUI prompt (60 s timeout);
//   - forbidden bits are refused at every level.

import (
	"context"
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"f5288gui/internal/lib"
	"f5288gui/internal/mcpipc"
)

type mcpLevel int

const (
	mcpOff mcpLevel = iota
	mcpRead
	mcpWrite
	mcpWriteTX
)

var mcpLevelNames = [...]string{"off", "read", "write", "write_tx"}

func (l mcpLevel) String() string { return mcpLevelNames[l] }

func parseMcpLevel(s string) (mcpLevel, error) {
	for i, n := range mcpLevelNames {
		if n == s {
			return mcpLevel(i), nil
		}
	}
	return mcpOff, fmt.Errorf("unknown MCP level %q (off, read, write, write_tx)", s)
}

const (
	mcpTxGrant        = 10 * time.Minute
	mcpConfirmTimeout = 60 * time.Second
)

type mcpState struct {
	level      mcpLevel
	txExpires  time.Time
	clients    int
	last       *MCPLastCall
	server     *mcp.Server
	listener   net.Listener
	path       string
	sessions   map[*mcp.ServerSession]bool
	writeTools bool // write tools currently registered
	pending    map[string]chan bool
	seq        int
	stop       chan struct{}

	// injectable for tests
	now            func() time.Time
	confirmTimeout time.Duration
}

func (a *App) mcpNow() time.Time {
	if a.mcp.now != nil {
		return a.mcp.now()
	}
	return time.Now()
}

func (a *App) mcpStatusLocked() MCPStatus {
	s := MCPStatus{Level: a.mcp.level.String(), Clients: a.mcp.clients, LastCall: a.mcp.last}
	if a.mcp.level == mcpWriteTX && !a.mcp.txExpires.IsZero() {
		ms := float64(a.mcp.txExpires.UnixMilli())
		s.TxExpiresAt = &ms
	}
	return s
}

func (a *App) mcpLevelNow() mcpLevel { a.mu.Lock(); defer a.mu.Unlock(); return a.mcp.level }

// ------------------------------------------------------------------ level control (GUI only)

// SetMcpLevel is called by the GUI only (the UI confirms before raising).
// Raising needs: write -> device connected + writes armed; write_tx ->
// additionally TX allowed.  "off" stops listening, anything else starts it.
func (a *App) SetMcpLevel(level string) (Status, error) {
	l, err := parseMcpLevel(level)
	if err != nil {
		return a.GetStatus(), err
	}
	a.mu.Lock()
	connected, armed, tx := a.dev != nil, a.armed, a.tx
	path := a.mcp.path
	a.mu.Unlock()
	switch {
	case l >= mcpWrite && (!connected || !armed):
		return a.GetStatus(), errors.New("MCP write access needs a connected device and \"Writes armed\" on")
	case l == mcpWriteTX && !tx:
		return a.GetStatus(), errors.New("MCP TX access needs \"TX / PA allowed\" on")
	}
	if l == mcpOff {
		stopMCP(a)
		return a.emitStatus(), nil
	}
	if a.mcpListener() == nil {
		if path == "" {
			path = mcpipc.DefaultPath()
		}
		if err := StartMCP(a, path); err != nil {
			return a.GetStatus(), err
		}
	}
	a.mu.Lock()
	a.mcp.level = l
	a.mcp.txExpires = time.Time{}
	if l == mcpWriteTX {
		a.mcp.txExpires = a.mcpNow().Add(mcpTxGrant)
	}
	a.mu.Unlock()
	a.mcpSyncTools()
	a.applyPolicy()
	return a.emitStatus(), nil
}

// StopAI drops any MCP grant to read immediately (no dialog).
func (a *App) StopAI() Status {
	a.mcpDowngrade(mcpRead)
	a.failPendingConfirms()
	return a.emitStatus()
}

// mcpDowngrade lowers the level to at most `to` (never raises, keeps off).
func (a *App) mcpDowngrade(to mcpLevel) {
	a.mu.Lock()
	changed := a.mcp.level > to
	if changed {
		a.mcp.level = to
		if to < mcpWriteTX {
			a.mcp.txExpires = time.Time{}
		}
	}
	a.mu.Unlock()
	if changed {
		a.mcpSyncTools()
		a.applyPolicy()
	}
}

// mcpCheckExpiry: write_tx auto-expires after 10 minutes (rule 3).
func (a *App) mcpCheckExpiry() {
	a.mu.Lock()
	expired := a.mcp.level == mcpWriteTX && !a.mcp.txExpires.IsZero() && !a.mcpNow().Before(a.mcp.txExpires)
	a.mu.Unlock()
	if expired {
		a.mcpDowngrade(mcpWrite)
		a.emitStatus()
	}
}

// McpConfirm is the UI's answer to an "mcp:confirm" event.
func (a *App) McpConfirm(id string, ok bool) {
	a.mu.Lock()
	ch := a.mcp.pending[id]
	delete(a.mcp.pending, id)
	a.mu.Unlock()
	if ch != nil {
		ch <- ok
	}
}

func (a *App) failPendingConfirms() {
	a.mu.Lock()
	p := a.mcp.pending
	a.mcp.pending = nil
	a.mu.Unlock()
	for _, ch := range p {
		ch <- false
	}
}

// mcpConfirm blocks until the GUI confirms (rule 4); false on "no" or timeout.
func (a *App) mcpConfirm(ctx context.Context, tool string, args any) (bool, error) {
	a.mu.Lock()
	if !a.confirmEach {
		a.mu.Unlock()
		return true, nil
	}
	if a.mcp.pending == nil {
		a.mcp.pending = map[string]chan bool{}
	}
	a.mcp.seq++
	id := fmt.Sprintf("mcp-%d", a.mcp.seq)
	ch := make(chan bool, 1)
	a.mcp.pending[id] = ch
	tmo := a.mcp.confirmTimeout
	if tmo == 0 {
		tmo = mcpConfirmTimeout
	}
	a.mu.Unlock()
	a.uiRef().Emit("mcp:confirm", MCPConfirmEvent{ID: id, Tool: tool, Args: args,
		Summary: fmt.Sprintf("AI (MCP) wants to run %s", tool), Ts: nowMs(), Timeout: int(tmo / time.Second)})
	t := time.NewTimer(tmo)
	defer t.Stop()
	select {
	case ok := <-ch:
		if !ok {
			return false, errors.New("rejected in the GUI")
		}
		return true, nil
	case <-t.C:
		a.mu.Lock()
		delete(a.mcp.pending, id)
		a.mu.Unlock()
		return false, fmt.Errorf("no confirmation in the GUI within %s", tmo)
	case <-ctx.Done():
		a.mu.Lock()
		delete(a.mcp.pending, id)
		a.mu.Unlock()
		return false, ctx.Err()
	}
}

// ------------------------------------------------------------------ server lifecycle

func (a *App) mcpListener() net.Listener { a.mu.Lock(); defer a.mu.Unlock(); return a.mcp.listener }

// StartMCP starts the MCP server on path (socket/pipe) at level "read".
// Package function, not a method, so Wails does not bind it.
func StartMCP(a *App, path string) error {
	a.mu.Lock()
	if a.mcp.listener != nil {
		a.mu.Unlock()
		return nil
	}
	if a.mcp.server == nil {
		a.mcp.server = a.newMCPServer()
	}
	a.mu.Unlock()
	l, err := mcpipc.Listen(path)
	if err != nil {
		return err
	}
	stop := make(chan struct{})
	a.mu.Lock()
	a.mcp.listener, a.mcp.path, a.mcp.stop = l, path, stop
	a.mcp.level = mcpRead
	a.mcp.txExpires = time.Time{}
	if a.mcp.sessions == nil {
		a.mcp.sessions = map[*mcp.ServerSession]bool{}
	}
	srv := a.mcp.server
	a.mu.Unlock()
	a.mcpSyncTools()
	a.applyPolicy()
	go a.mcpAccept(l, srv)
	go func() { // write_tx expiry
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				a.mcpCheckExpiry()
			}
		}
	}()
	a.emitStatus()
	return nil
}

// StopMCP closes the listener and every session (level "off").
func StopMCP(a *App) { stopMCP(a); a.emitStatus() }

func stopMCP(a *App) {
	a.mu.Lock()
	l, stop := a.mcp.listener, a.mcp.stop
	sessions := a.mcp.sessions
	a.mcp.listener, a.mcp.stop, a.mcp.sessions = nil, nil, map[*mcp.ServerSession]bool{}
	a.mcp.level, a.mcp.txExpires, a.mcp.clients = mcpOff, time.Time{}, 0
	a.mu.Unlock()
	if stop != nil {
		close(stop)
	}
	if l != nil {
		l.Close()
	}
	for s := range sessions {
		s.Close()
	}
	a.failPendingConfirms()
	a.mcpSyncTools()
	a.applyPolicy()
}

// MCPPath returns the socket/pipe path in use ("" when off).
func MCPPath(a *App) string { a.mu.Lock(); defer a.mu.Unlock(); return a.mcp.path }

func (a *App) mcpAccept(l net.Listener, srv *mcp.Server) {
	for {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		ss, err := srv.Connect(context.Background(), &mcp.IOTransport{Reader: conn, Writer: conn}, nil)
		if err != nil {
			conn.Close()
			continue
		}
		a.mu.Lock()
		if a.mcp.listener != l { // stopped meanwhile
			a.mu.Unlock()
			ss.Close()
			return
		}
		a.mcp.sessions[ss] = true
		a.mcp.clients = len(a.mcp.sessions)
		a.mu.Unlock()
		a.emitStatus()
		go func() {
			_ = ss.Wait()
			a.mu.Lock()
			delete(a.mcp.sessions, ss)
			a.mcp.clients = len(a.mcp.sessions)
			a.mu.Unlock()
			a.emitStatus()
		}()
	}
}

// ------------------------------------------------------------------ tools

var (
	yes = true
	no  = false
)

func readTool(name, desc string) *mcp.Tool {
	return &mcp.Tool{Name: name, Description: desc,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: &no, OpenWorldHint: &no}}
}

func writeTool(name, desc string) *mcp.Tool {
	return &mcp.Tool{Name: name, Description: desc,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: false, DestructiveHint: &yes, OpenWorldHint: &no}}
}

var mcpWriteToolNames = []string{"set_channel", "set_polarization", "steer_beam", "build_and_write_lut",
	"fast_beam_step", "program_defaults", "read_temperature", "read_power_detectors", "write_register"}

// result: one-line summary + JSON (also as structured content).
func toolResult(summary string, v any) *mcp.CallToolResult {
	b, _ := json.MarshalIndent(v, "", " ")
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: summary}, &mcp.TextContent{Text: string(b)}},
		StructuredContent: map[string]any{"result": v},
	}
}

// handle wraps every tool: expiry, per-call level check, confirm, record.
func handle[In any](a *App, name string, write bool, fn func(ctx context.Context, in In) (string, any, error)) mcp.ToolHandlerFor[In, any] {
	return func(ctx context.Context, _ *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		a.mcpCheckExpiry()
		res, err := func() (*mcp.CallToolResult, error) {
			a.mu.Lock()
			lvl, armed := a.mcp.level, a.armed
			a.mu.Unlock()
			if lvl == mcpOff {
				return nil, errors.New("MCP is off")
			}
			if write {
				if lvl < mcpWrite || !armed {
					return nil, fmt.Errorf("%s is not permitted at MCP level %q; the user must grant \"write\" in the F5288 Control GUI", name, lvl)
				}
				if ok, err := a.mcpConfirm(ctx, name, in); !ok {
					return nil, fmt.Errorf("%s: %v", name, err)
				}
			}
			sum, v, err := fn(ctx, in)
			if err != nil {
				return nil, err
			}
			return toolResult(sum, v), nil
		}()
		a.mcpRecord(name, in, err)
		if err != nil {
			return nil, nil, err
		}
		return res, nil, nil
	}
}

func (a *App) mcpRecord(tool string, args any, err error) {
	ev := MCPCallEvent{Tool: tool, Args: args, OK: err == nil, Ts: nowMs()}
	if err != nil {
		ev.Error = err.Error()
	}
	a.mu.Lock()
	a.mcp.last = &MCPLastCall{Tool: tool, Ts: ev.Ts, OK: ev.OK}
	a.mu.Unlock()
	a.uiRef().Emit("mcp:call", ev)
	a.emitStatus()
}

// requireTX: TX-capable operations need level write_tx (and the C policy of
// the MCP device additionally needs the GUI's TX allowed).
func (a *App) requireTX(what string) error {
	if a.mcpLevelNow() < mcpWriteTX {
		return fmt.Errorf("%s needs MCP level \"write_tx\" (TX-capable operation)", what)
	}
	return nil
}

type (
	noArgs    struct{}
	addrsArgs struct {
		Addrs []int `json:"addrs" jsonschema:"register offsets 0x00-0x7F (decimal numbers), max 128"`
	}
	dumpArgs struct {
		CompareToPoweron bool `json:"compare_to_poweron,omitempty" jsonschema:"also compare with the measured EVB power-on dump"`
	}
	steerArgs struct {
		Theta float64 `json:"theta" jsonschema:"steering angle from broadside in degrees (-90..90)"`
		Phi   float64 `json:"phi,omitempty" jsonschema:"azimuth of the cut plane in degrees"`
	}
	lutReadArgs struct {
		Pol   string `json:"pol" jsonschema:"V or H"`
		Ch    int    `json:"ch" jsonschema:"channel 1..4"`
		Index int    `json:"index" jsonschema:"LUT address 0..1023"`
	}
	regInfoArgs struct {
		Addr *int   `json:"addr,omitempty" jsonschema:"register offset"`
		Name string `json:"name,omitempty" jsonschema:"register name, e.g. CTRL_CFG"`
	}
	setChannelArgs struct {
		Pol      string  `json:"pol" jsonschema:"V or H"`
		Ch       int     `json:"ch" jsonschema:"channel 1..4"`
		Mode     string  `json:"mode" jsonschema:"rx or tx: which SET register to write"`
		Enabled  bool    `json:"enabled" jsonschema:"the channel's own enable bit (VLUT/HLUT)"`
		PhaseDeg float64 `json:"phase_deg" jsonschema:"phase in degrees (5.625 deg steps)"`
		GainDb   float64 `json:"gain_db" jsonschema:"0 = max gain, negative = attenuation"`
	}
	polArgs struct {
		Pol     string `json:"pol" jsonschema:"V or H"`
		Enabled bool   `json:"enabled"`
		Mode    string `json:"mode" jsonschema:"rx or tx (tx needs MCP level write_tx)"`
	}
	steerBeamArgs struct {
		Theta float64 `json:"theta" jsonschema:"degrees, -90..90"`
		Phi   float64 `json:"phi,omitempty"`
		Pol   string  `json:"pol" jsonschema:"V or H"`
		Mode  string  `json:"mode" jsonschema:"rx or tx (tx needs MCP level write_tx)"`
	}
	lutWriteArgs struct {
		Angles []Angle `json:"angles" jsonschema:"beam states, index = position (max 1024)"`
		Pol    string  `json:"pol" jsonschema:"V or H"`
		Mode   string  `json:"mode" jsonschema:"rx or tx: which process-correction bits to keep"`
	}
	fbsArgs struct {
		Pol   string `json:"pol" jsonschema:"V or H"`
		Mode  string `json:"mode" jsonschema:"rx or tx (tx enables TX: needs write_tx)"`
		Index int    `json:"index" jsonschema:"LUT address 0..1023"`
	}
	pdArgs struct {
		Pol string `json:"pol" jsonschema:"V or H"`
	}
	writeRegArgs struct {
		Addr  int `json:"addr" jsonschema:"register offset 0x00-0x7F"`
		Value int `json:"value" jsonschema:"16-bit value"`
	}
)

//go:embed data/regdump_poweron_2026-12-01.csv
var poweronCSV string

func poweronValues() map[int]int {
	out := map[int]int{}
	recs, err := csv.NewReader(strings.NewReader(poweronCSV)).ReadAll()
	if err != nil {
		return out
	}
	for _, r := range recs[1:] {
		o, e1 := strconv.ParseInt(r[0], 0, 32)
		v, e2 := strconv.ParseInt(r[2], 0, 32)
		if e1 == nil && e2 == nil {
			out[int(o)] = int(v)
		}
	}
	return out
}

func (a *App) newMCPServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "f5288-control", Title: "F5288 EVB Control (unofficial)", Version: "1.0"},
		&mcp.ServerOptions{Instructions: "Controls an F5288 28 GHz beamformer evaluation board. The human sets the " +
			"permission level in the GUI; write tools appear only when granted. Never ask the user to bypass it."})
	a.addReadTools(s)
	a.addResources(s)
	return s
}

func (a *App) addReadTools(s *mcp.Server) {
	o := a.mcpOps()
	mcp.AddTool(s, readTool("get_status", "Connection, chip ID, safety switches and MCP level."),
		handle(a, "get_status", false, func(context.Context, noArgs) (string, any, error) {
			st := a.GetStatus()
			return fmt.Sprintf("connected=%v writesArmed=%v txAllowed=%v mcp=%s", st.Connected, st.WritesArmed, st.TxAllowed, st.MCP.Level), st, nil
		}))
	mcp.AddTool(s, readTool("read_registers", "Read registers (LCL_REG_RD only)."),
		handle(a, "read_registers", false, func(_ context.Context, in addrsArgs) (string, any, error) {
			if len(in.Addrs) == 0 || len(in.Addrs) > 128 {
				return "", nil, errors.New("addrs: 1..128 offsets")
			}
			var out []RegValue
			for _, ad := range in.Addrs {
				out = append(out, o.ReadRegister(ad))
			}
			return fmt.Sprintf("read %d registers", len(out)), out, nil
		}))
	mcp.AddTool(s, readTool("dump_registers", "Read all readable registers, compared with the recommended defaults (and optionally the measured EVB power-on state)."),
		handle(a, "dump_registers", false, func(_ context.Context, in dumpArgs) (string, any, error) {
			type row struct {
				Addr    int    `json:"addr"`
				Name    string `json:"name"`
				Value   int    `json:"value"`
				Default int    `json:"recommendedDefault"`
				PowerOn *int   `json:"powerOn,omitempty"`
				OK      bool   `json:"ok"`
				Error   string `json:"error,omitempty"`
			}
			po := map[int]int{}
			if in.CompareToPoweron {
				po = poweronValues()
			}
			var rows []row
			diff := 0
			for _, r := range lib.Registers() {
				if !r.Readable {
					continue
				}
				v := o.ReadRegister(r.Offset)
				rw := row{Addr: r.Offset, Name: r.Name, Value: v.Value, Default: int(r.Default), OK: v.OK, Error: v.Error}
				if p, ok := po[r.Offset]; ok {
					p := p
					rw.PowerOn = &p
				}
				if v.OK && v.Value != int(r.Default) {
					diff++
				}
				rows = append(rows, rw)
			}
			return fmt.Sprintf("%d registers, %d differ from the recommended defaults", len(rows), diff), rows, nil
		}))
	mcp.AddTool(s, readTool("get_channels", "Phase/gain/enable of V1..V4 and H1..H4."),
		handle(a, "get_channels", false, func(context.Context, noArgs) (string, any, error) {
			c, err := o.GetChannels()
			return fmt.Sprintf("%d channels", len(c)), c, err
		}))
	mcp.AddTool(s, readTool("preview_steer", "Pure math: phase codes and array-factor cut for a steering angle (no hardware)."),
		handle(a, "preview_steer", false, func(_ context.Context, in steerArgs) (string, any, error) {
			p, err := a.PreviewSteer(in.Theta, in.Phi)
			return fmt.Sprintf("codes %v, peak at %.1f deg", p.PhaseCodes, p.AchievedThetaDeg), p, err
		}))
	mcp.AddTool(s, readTool("read_lut", "Read one LUT word (LCL_LUT_RD)."),
		handle(a, "read_lut", false, func(_ context.Context, in lutReadArgs) (string, any, error) {
			v := o.ReadLut(in.Pol, in.Ch, in.Index)
			if !v.OK {
				return "", nil, errors.New(v.Error)
			}
			return fmt.Sprintf("LUT %s ch%d [%d] = 0x%04X", in.Pol, in.Ch, in.Index, v.Value), v, nil
		}))
	mcp.AddTool(s, readTool("get_live_beam", "Read back the beam the chip is set to now (CTRL_CFG, VLUT/HLUT, SET registers; read-only) with its array-factor cut, peak and estimated angle."),
		handle(a, "get_live_beam", false, func(_ context.Context, in pdArgs) (string, any, error) {
			lb, err := o.GetLiveBeam(in.Pol)
			if err != nil {
				return "", nil, err
			}
			return liveSummary(lb), lb, nil
		}))
	mcp.AddTool(s, readTool("get_register_info", "Register definition: fields, access, recommended default, datasheet section."),
		handle(a, "get_register_info", false, func(_ context.Context, in regInfoArgs) (string, any, error) {
			var r *lib.Register
			if in.Addr != nil {
				r = lib.RegByOffset(*in.Addr)
			} else {
				for _, x := range lib.Registers() {
					if strings.EqualFold(x.Name, in.Name) {
						x := x
						r = &x
						break
					}
				}
			}
			if r == nil {
				return "", nil, errors.New("unknown register")
			}
			return fmt.Sprintf("%s @0x%02X (datasheet %s)", r.Name, r.Offset, r.Section), regInfo(*r), nil
		}))
}

type regInfoOut struct {
	RegDef
	Section string `json:"section"`
	Note    string `json:"note,omitempty"`
}

func regInfo(r lib.Register) regInfoOut {
	d := RegDef{Addr: r.Offset, Name: r.Name, Title: r.Title, Access: regAccess(r), Default: int(r.Default)}
	for _, f := range r.Fields {
		d.Fields = append(d.Fields, FieldDef{f.Name, f.MSB, f.LSB, f.Access, f.Desc})
	}
	return regInfoOut{RegDef: d, Section: r.Section, Note: r.Note}
}

func (a *App) addWriteTools(s *mcp.Server) {
	o := a.mcpOps()
	wr := func(res WriteResult) error {
		if !res.OK {
			return errors.New(res.Error)
		}
		return nil
	}
	mcp.AddTool(s, writeTool("set_channel", "Set one channel's enable bit, phase and gain (SET register of mode)."),
		handle(a, "set_channel", true, func(_ context.Context, in setChannelArgs) (string, any, error) {
			c, err := o.SetChannel(in.Pol, in.Ch, in.Mode, in.Enabled, in.PhaseDeg, in.GainDb)
			return fmt.Sprintf("%s%d %s: phase %.3f deg, gain %.1f dB", c.Pol, c.Ch, c.Mode, c.PhaseDeg, c.GainDb), c, err
		}))
	mcp.AddTool(s, writeTool("set_polarization", "Polarization enable and RX/TX mode (CTRL_CFG). mode tx needs write_tx."),
		handle(a, "set_polarization", true, func(_ context.Context, in polArgs) (string, any, error) {
			if strings.EqualFold(in.Mode, "tx") {
				if err := a.requireTX("set_polarization mode tx"); err != nil {
					return "", nil, err
				}
			}
			c, err := o.SetPolarization(in.Pol, in.Enabled, in.Mode)
			return fmt.Sprintf("%s-pol enabled=%v mode=%s", in.Pol, in.Enabled, in.Mode), c, err
		}))
	mcp.AddTool(s, writeTool("steer_beam", "Write steering phases to the 4 SET registers. mode tx needs write_tx."),
		handle(a, "steer_beam", true, func(_ context.Context, in steerBeamArgs) (string, any, error) {
			if strings.EqualFold(in.Mode, "tx") {
				if err := a.requireTX("steer_beam mode tx"); err != nil {
					return "", nil, err
				}
			}
			c, err := o.Steer(in.Pol, in.Mode, in.Theta, in.Phi)
			return fmt.Sprintf("%s %s steered to %.1f deg", in.Pol, in.Mode, in.Theta), c, err
		}))
	mcp.AddTool(s, writeTool("build_and_write_lut", "Build LUT entries from angles and write them (LCL_LUT_WR)."),
		handle(a, "build_and_write_lut", true, func(_ context.Context, in lutWriteArgs) (string, any, error) {
			e, err := a.BuildLut(in.Angles)
			if err != nil {
				return "", nil, err
			}
			if err := wr(o.WriteLut(in.Pol, in.Mode, e)); err != nil {
				return "", nil, err
			}
			return fmt.Sprintf("wrote %d LUT entries (%s %s)", len(e), in.Pol, in.Mode), e, nil
		}))
	mcp.AddTool(s, writeTool("fast_beam_step", "Load a LUT entry into the channels (LCL_FST_BM_STR). mode tx enables TX: needs write_tx."),
		handle(a, "fast_beam_step", true, func(_ context.Context, in fbsArgs) (string, any, error) {
			if strings.EqualFold(in.Mode, "tx") {
				if err := a.requireTX("fast_beam_step mode tx"); err != nil {
					return "", nil, err
				}
			}
			r := o.FastBeamStep(in.Pol, in.Mode, in.Index)
			return fmt.Sprintf("FBS %s %s index %d", in.Pol, in.Mode, in.Index), r, wr(r)
		}))
	mcp.AddTool(s, writeTool("program_defaults", "Write the datasheet recommended defaults (TX enables masked unless write_tx; never OTP/PCM)."),
		handle(a, "program_defaults", true, func(context.Context, noArgs) (string, any, error) {
			r, err := o.ProgramDefaults()
			if err == nil && len(r) > 0 && !r[0].OK {
				err = errors.New(r[0].Error)
			}
			return fmt.Sprintf("programmed %d registers", len(r)), r, err
		}))
	mcp.AddTool(s, writeTool("read_temperature", "Core temperature (starts the ADC: register writes)."),
		handle(a, "read_temperature", true, func(context.Context, noArgs) (string, any, error) {
			r, err := o.ReadTemperature()
			return fmt.Sprintf("%s = %.1f %s (valid=%v %s)", r.Name, r.Value, r.Unit, r.Valid, r.Note), r, err
		}))
	mcp.AddTool(s, writeTool("read_power_detectors", "TX power detectors of one polarization (TX_OFF info when not transmitting)."),
		handle(a, "read_power_detectors", true, func(_ context.Context, in pdArgs) (string, any, error) {
			r, err := o.ReadPowerDetectors(in.Pol)
			sum := fmt.Sprintf("%d detectors", len(r))
			if len(r) > 0 && r[0].Note != "" {
				sum += ": " + r[0].Note
			}
			return sum, r, err
		}))
	mcp.AddTool(s, writeTool("write_register", "Write one register. Classified first: tx needs write_tx, forbidden is always refused."),
		handle(a, "write_register", true, func(_ context.Context, in writeRegArgs) (string, any, error) {
			wc, err := a.ClassifyWrite(in.Addr, in.Value)
			if err != nil {
				return "", nil, err
			}
			switch wc.Class {
			case "forbidden":
				return "", nil, fmt.Errorf("forbidden write refused: %s", strings.Join(wc.Reasons, "; "))
			case "tx":
				if err := a.requireTX("write_register (TX/PA bits)"); err != nil {
					return "", nil, err
				}
			}
			r := o.WriteRegister(in.Addr, in.Value)
			return fmt.Sprintf("reg 0x%02X <- 0x%04X: ok=%v", in.Addr, in.Value, r.OK), r, wr(r)
		}))
}

// mcpSyncTools lists write tools only at level >= write with writes armed;
// the SDK sends notifications/tools/list_changed on every change.
func (a *App) mcpSyncTools() {
	a.mu.Lock()
	s := a.mcp.server
	want := a.mcp.level >= mcpWrite && a.armed
	have := a.mcp.writeTools
	a.mcp.writeTools = want
	a.mu.Unlock()
	if s == nil || want == have {
		return
	}
	if want {
		a.addWriteTools(s)
	} else {
		s.RemoveTools(mcpWriteToolNames...)
	}
}

// ------------------------------------------------------------------ resources

func (a *App) addResources(s *mcp.Server) {
	jsonRes := func(uri string, v any) *mcp.ReadResourceResult {
		b, _ := json.MarshalIndent(v, "", " ")
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: "application/json", Text: string(b)}}}
	}
	s.AddResource(&mcp.Resource{URI: "f5288://registers", Name: "registers", MIMEType: "application/json",
		Description: "F5288 register map with fields and datasheet sections (Rev 2.00, section 8)."},
		func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			var out []regInfoOut
			for _, r := range lib.Registers() {
				out = append(out, regInfo(r))
			}
			return jsonRes("f5288://registers", out), nil
		})
	s.AddResource(&mcp.Resource{URI: "f5288://spi-log", Name: "spi-log", MIMEType: "application/json",
		Description: "Last 500 SPI frames (origin ui/mcp)."},
		func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			a.mu.Lock()
			l := append([]SpiFrame(nil), a.spiLog...)
			a.mu.Unlock()
			return jsonRes("f5288://spi-log", l), nil
		})
	s.AddResource(&mcp.Resource{URI: "f5288://safety", Name: "safety", MIMEType: "application/json",
		Description: "Current MCP permission level and the safety rules."},
		func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			st := a.GetStatus()
			return jsonRes("f5288://safety", map[string]any{
				"level": st.MCP.Level, "writesArmed": st.WritesArmed, "txAllowed": st.TxAllowed,
				"confirmEveryWrite": st.ConfirmEveryWrite, "txExpiresAt": st.MCP.TxExpiresAt,
				"rules": []string{
					"The permission level is set only by the human in the GUI; no tool can change it.",
					"read: read-only tools. write: + write tools (no TX), needs Writes armed. write_tx: + TX-capable operations, needs TX / PA allowed; expires after 10 minutes.",
					"Grants drop to read on restart, disconnect and Writes armed off; write_tx drops to write when TX is turned off.",
					"With Confirm every write on, every MCP write waits for the human's confirmation (60 s timeout).",
					"OTP_PROG, IO_TEST, SCAN_MODE and SHIFTREG_ADDR_PROG are refused at every level.",
				}}), nil
		})
}

var _ sync.Locker = (*sync.Mutex)(nil)
