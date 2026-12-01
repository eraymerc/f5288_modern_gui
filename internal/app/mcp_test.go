package app

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"f5288gui/internal/mcpipc"
)

// ---------------------------------------------------------------- helpers

func mcpSetup(t *testing.T) (*App, *fakeUI, string) {
	t.Helper()
	a, ui := connectMock(t)
	dir, err := os.MkdirTemp("", "f5288mcp")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "run", "mcp.sock")
	if err := StartMCP(a, path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { StopMCP(a); a.Disconnect() })
	return a, ui, path
}

type testClient struct {
	cs      *mcp.ClientSession
	changed chan struct{}
}

// dial connects an SDK client; viaBridge routes it through mcpipc.RunBridge
// (the code behind `f5288-control mcp-bridge`) over in-memory stdio pipes.
func dial(t *testing.T, path string, viaBridge bool) *testClient {
	t.Helper()
	tc := &testClient{changed: make(chan struct{}, 16)}
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, &mcp.ClientOptions{
		ToolListChangedHandler: func(context.Context, *mcp.ToolListChangedRequest) { tc.changed <- struct{}{} },
	})
	var tr mcp.Transport
	if viaBridge {
		cIn, bOut := io.Pipe()
		bIn, cOut := io.Pipe()
		go func() { _ = mcpipc.RunBridge(bIn, bOut, path); bOut.Close() }()
		tr = &mcp.IOTransport{Reader: cIn, Writer: cOut}
	} else {
		conn, err := mcpipc.Dial(path)
		if err != nil {
			t.Fatal(err)
		}
		tr = &mcp.IOTransport{Reader: conn, Writer: conn}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cs, err := c.Connect(ctx, tr, nil)
	if err != nil {
		t.Fatal(err)
	}
	tc.cs = cs
	t.Cleanup(func() { cs.Close() })
	return tc
}

func (tc *testClient) tools(t *testing.T) []string {
	t.Helper()
	r, err := tc.cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var n []string
	for _, x := range r.Tools {
		n = append(n, x.Name)
	}
	sort.Strings(n)
	return n
}

// call returns (text, isError); protocol errors count as refused too.
func (tc *testClient) call(t *testing.T, name string, args map[string]any) (string, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, err := tc.cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		return err.Error(), true
	}
	var b strings.Builder
	for _, c := range r.Content {
		if tx, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tx.Text + "\n")
		}
	}
	return b.String(), r.IsError
}

func (tc *testClient) waitChanged(t *testing.T) {
	t.Helper()
	select {
	case <-tc.changed:
	case <-time.After(3 * time.Second):
		t.Fatal("no notifications/tools/list_changed")
	}
}

var readToolSet = []string{"dump_registers", "get_channels", "get_live_beam", "get_register_info", "get_status",
	"preview_steer", "read_lut", "read_registers"}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------- tests

func TestMCPReadLevelListsOnlyReadTools(t *testing.T) {
	a, _, path := mcpSetup(t)
	if a.GetStatus().MCP.Level != "read" {
		t.Fatalf("default level %q", a.GetStatus().MCP.Level)
	}
	tc := dial(t, path, false)
	if got := tc.tools(t); strings.Join(got, ",") != strings.Join(readToolSet, ",") {
		t.Fatalf("tools at read: %v", got)
	}
	if txt, isErr := tc.call(t, "read_registers", map[string]any{"addrs": []int{8}}); isErr || !strings.Contains(txt, "4864") {
		t.Fatalf("read_registers: %s", txt)
	}
	if _, isErr := tc.call(t, "write_register", map[string]any{"addr": 6, "value": 0x1100}); !isErr {
		t.Fatal("write tool callable at read")
	}
	// defence in depth: the handler itself refuses at read even if invoked
	h := handle(a, "write_register", true, func(context.Context, writeRegArgs) (string, any, error) {
		t.Fatal("handler body ran at read level")
		return "", nil, nil
	})
	if _, _, err := h(context.Background(), nil, writeRegArgs{Addr: 6, Value: 1}); err == nil || !strings.Contains(err.Error(), "not permitted") {
		t.Fatalf("per-call check: %v", err)
	}
	if v := a.ReadRegister(0x06); v.Value != 0 {
		t.Fatal("write reached the chip")
	}
	if c := a.GetStatus().MCP.Clients; c != 1 {
		t.Fatalf("clients %d", c)
	}
}

func TestMCPCannotRaiseLevel(t *testing.T) {
	a, _, path := mcpSetup(t)
	tc := dial(t, path, false)
	a.SetWritesArmed(true)
	for _, n := range tc.tools(t) {
		for _, bad := range []string{"level", "arm", "allow", "confirm", "stop"} {
			if strings.Contains(n, bad) {
				t.Fatalf("tool %q could change permissions", n)
			}
		}
	}
	for _, n := range []string{"set_mcp_level", "SetMcpLevel", "set_writes_armed", "SetTxAllowed"} {
		if _, isErr := tc.call(t, n, map[string]any{"level": "write_tx", "on": true}); !isErr {
			t.Fatalf("%s accepted", n)
		}
	}
	st := a.GetStatus()
	if st.MCP.Level != "read" || st.TxAllowed {
		t.Fatalf("level changed via MCP: %+v", st.MCP)
	}
	// raising from the GUI needs the GUI switches
	if _, err := a.SetMcpLevel("write_tx"); err == nil {
		t.Fatal("write_tx without TX allowed")
	}
}

func TestMCPWriteNeedsWritesArmed(t *testing.T) {
	a, _, path := mcpSetup(t)
	tc := dial(t, path, false)
	if _, err := a.SetMcpLevel("write"); err == nil {
		t.Fatal("write level without writes armed")
	}
	// even if the level were write, no write tools are listed without arming
	a.mu.Lock()
	a.mcp.level = mcpWrite
	a.mu.Unlock()
	a.mcpSyncTools()
	for _, n := range tc.tools(t) {
		if contains(mcpWriteToolNames, n) {
			t.Fatalf("write tool %s listed without writes armed", n)
		}
	}
}

func TestMCPWriteTxExpires(t *testing.T) {
	a, _, path := mcpSetup(t)
	tc := dial(t, path, false)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	a.mcp.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	a.SetWritesArmed(true)
	a.SetTxAllowed(true)
	st, err := a.SetMcpLevel("write_tx")
	if err != nil || st.MCP.Level != "write_tx" || st.MCP.TxExpiresAt == nil ||
		int64(*st.MCP.TxExpiresAt) != now.Add(10*time.Minute).UnixMilli() {
		t.Fatalf("%+v %v", st.MCP, err)
	}
	tc.waitChanged(t)
	mu.Lock()
	now = now.Add(9*time.Minute + 59*time.Second)
	mu.Unlock()
	a.mcpCheckExpiry()
	if a.GetStatus().MCP.Level != "write_tx" {
		t.Fatal("expired early")
	}
	mu.Lock()
	now = now.Add(2 * time.Second)
	mu.Unlock()
	a.mcpCheckExpiry()
	if st := a.GetStatus(); st.MCP.Level != "write" || st.MCP.TxExpiresAt != nil {
		t.Fatalf("after 10 min: %+v", st.MCP)
	}
	// TX off drops write_tx -> write too
	a.SetMcpLevel("write_tx")
	a.SetTxAllowed(false)
	if a.GetStatus().MCP.Level != "write" {
		t.Fatal("TX off did not drop write_tx")
	}
}

func TestMCPWritesArmedOffDropsToRead(t *testing.T) {
	a, _, path := mcpSetup(t)
	tc := dial(t, path, false)
	a.SetWritesArmed(true)
	if _, err := a.SetMcpLevel("write"); err != nil {
		t.Fatal(err)
	}
	tc.waitChanged(t)
	if got := tc.tools(t); !contains(got, "write_register") || len(got) != len(readToolSet)+len(mcpWriteToolNames) {
		t.Fatalf("tools at write: %v", got)
	}
	if txt, isErr := tc.call(t, "write_register", map[string]any{"addr": 6, "value": 0x1100}); isErr {
		t.Fatalf("write at write level: %s", txt)
	}
	a.SetWritesArmed(false)
	if a.GetStatus().MCP.Level != "read" {
		t.Fatal("level not dropped")
	}
	tc.waitChanged(t)
	if got := tc.tools(t); contains(got, "write_register") {
		t.Fatalf("write tools still listed: %v", got)
	}
	// disconnect and StopAI also drop to read
	a.SetWritesArmed(true)
	a.SetMcpLevel("write")
	a.StopAI()
	if a.GetStatus().MCP.Level != "read" {
		t.Fatal("StopAI")
	}
}

func TestMCPSteerTxRefusedAtWrite(t *testing.T) {
	a, ui, path := mcpSetup(t)
	tc := dial(t, path, false)
	a.SetWritesArmed(true)
	a.SetTxAllowed(true) // even with the GUI's TX switch on, level write is not enough
	a.SetMcpLevel("write")
	tc.waitChanged(t)
	n0 := len(ui.frames())
	txt, isErr := tc.call(t, "steer_beam", map[string]any{"theta": 20, "pol": "V", "mode": "tx"})
	if !isErr || !strings.Contains(txt, "write_tx") {
		t.Fatalf("steer tx at write: %s", txt)
	}
	for _, f := range ui.frames()[n0:] {
		if f.Dir == "tx" && f.Mode != "LCL_REG_RD" {
			t.Fatalf("frame written: %+v", f)
		}
	}
	if txt, isErr := tc.call(t, "steer_beam", map[string]any{"theta": 20, "pol": "V", "mode": "rx"}); isErr {
		t.Fatalf("steer rx: %s", txt)
	}
	// MCP frames carry origin "mcp"
	mcpFrames := 0
	for _, f := range ui.frames()[n0:] {
		if f.Origin == "mcp" {
			mcpFrames++
		} else if f.Origin != "ui" {
			t.Fatalf("frame without origin: %+v", f)
		}
	}
	if mcpFrames == 0 {
		t.Fatal("no frames tagged origin mcp")
	}
	if ui.lastEvent("mcp:call") == nil || a.GetStatus().MCP.LastCall.Tool != "steer_beam" {
		t.Fatal("mcp:call / lastCall missing")
	}
}

func TestMCPForbiddenAlwaysRefused(t *testing.T) {
	a, ui, path := mcpSetup(t)
	tc := dial(t, path, false)
	a.SetWritesArmed(true)
	a.SetTxAllowed(true)
	a.SetMcpLevel("write_tx")
	tc.waitChanged(t)
	n0 := len(ui.frames())
	for _, w := range []map[string]any{{"addr": 0x0F, "value": 0x0020}, {"addr": 0x00, "value": 0x8000}} {
		if txt, isErr := tc.call(t, "write_register", w); !isErr || !strings.Contains(txt, "forbidden") {
			t.Fatalf("forbidden write: %s", txt)
		}
	}
	for _, f := range ui.frames()[n0:] {
		if f.Dir == "tx" && f.Mode == "LCL_REG_WR" && !f.Blocked {
			t.Fatalf("frame written: %+v", f)
		}
	}
	// a TX-class write is accepted only at write_tx
	if txt, isErr := tc.call(t, "write_register", map[string]any{"addr": 0x20, "value": 0x1F0F}); isErr {
		t.Fatalf("tx write at write_tx: %s", txt)
	}
	a.SetMcpLevel("write")
	if txt, isErr := tc.call(t, "write_register", map[string]any{"addr": 0x20, "value": 0x1F0F}); !isErr || !strings.Contains(txt, "write_tx") {
		t.Fatalf("tx write at write: %s", txt)
	}
}

func TestMCPConfirmEveryWriteBlocksAndTimesOut(t *testing.T) {
	a, ui, path := mcpSetup(t)
	tc := dial(t, path, false)
	a.SetWritesArmed(true)
	a.SetMcpLevel("write")
	a.SetConfirmEveryWrite(true)
	a.mcp.confirmTimeout = 300 * time.Millisecond
	tc.waitChanged(t)
	t0 := time.Now()
	txt, isErr := tc.call(t, "write_register", map[string]any{"addr": 6, "value": 0x1100})
	if !isErr || !strings.Contains(txt, "no confirmation") || time.Since(t0) < 250*time.Millisecond {
		t.Fatalf("timeout path: %s after %v", txt, time.Since(t0))
	}
	if a.ReadRegister(0x06).Value != 0 {
		t.Fatal("unconfirmed write reached the chip")
	}
	// approve from the "GUI"
	a.mcp.confirmTimeout = 5 * time.Second
	go func() {
		for i := 0; i < 100; i++ {
			if ev, ok := ui.lastEvent("mcp:confirm").(MCPConfirmEvent); ok && ev.ID != "mcp-1" {
				a.McpConfirm(ev.ID, true)
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	if txt, isErr := tc.call(t, "write_register", map[string]any{"addr": 6, "value": 0x1100}); isErr {
		t.Fatalf("confirmed write: %s", txt)
	}
	if a.ReadRegister(0x06).Value != 0x1100 {
		t.Fatal("confirmed write missing")
	}
	// reject
	go func() {
		for i := 0; i < 100; i++ {
			if ev, ok := ui.lastEvent("mcp:confirm").(MCPConfirmEvent); ok && ev.ID == "mcp-3" {
				a.McpConfirm(ev.ID, false)
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	if txt, isErr := tc.call(t, "write_register", map[string]any{"addr": 6, "value": 0}); !isErr || !strings.Contains(txt, "rejected") {
		t.Fatalf("rejected write: %s", txt)
	}
}

func TestMCPBridgeEndToEnd(t *testing.T) {
	a, _, path := mcpSetup(t)
	tc := dial(t, path, true)
	if got := tc.tools(t); len(got) != len(readToolSet) {
		t.Fatalf("tools via bridge: %v", got)
	}
	txt, isErr := tc.call(t, "get_status", nil)
	if isErr || !strings.Contains(txt, "connected=true") || !strings.Contains(txt, "mcp=read") {
		t.Fatalf("get_status via bridge: %s", txt)
	}
	r, err := tc.cs.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: "f5288://safety"})
	if err != nil || !strings.Contains(r.Contents[0].Text, `"level": "read"`) {
		t.Fatalf("safety resource: %v %v", r, err)
	}
	if txt, isErr := tc.call(t, "dump_registers", map[string]any{"compare_to_poweron": true}); isErr || !strings.Contains(txt, "powerOn") {
		t.Fatalf("dump: %.200s", txt)
	}
	if r, err := tc.cs.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: "f5288://spi-log"}); err != nil ||
		!strings.Contains(r.Contents[0].Text, `"origin": "mcp"`) {
		t.Fatalf("spi-log resource: %v", err)
	}
	_ = a
}

func TestMCPSocketPermissionsAndStale(t *testing.T) {
	a, _, path := mcpSetup(t)
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("socket mode %v %v", st.Mode(), err)
	}
	if d, _ := os.Stat(filepath.Dir(path)); d.Mode().Perm() != 0o700 {
		t.Fatalf("dir mode %v", d.Mode())
	}
	// a second server on a live socket is refused; a stale one is replaced
	b := New(nil)
	if err := StartMCP(b, path); err == nil {
		t.Fatal("second server on a live socket")
	}
	StopMCP(a)
	if a.GetStatus().MCP.Level != "off" {
		t.Fatal("not off")
	}
	if err := os.WriteFile(path, nil, 0o600); err != nil { // stale leftover
		t.Fatal(err)
	}
	if err := StartMCP(b, path); err != nil {
		t.Fatalf("stale socket not replaced: %v", err)
	}
	StopMCP(b)
}

func TestMCPBridgeNotRunning(t *testing.T) {
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}` + "\n" +
		`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n")
	var out strings.Builder
	if err := mcpipc.RunBridge(in, &out, filepath.Join(t.TempDir(), "nobody.sock")); err != nil {
		t.Fatal(err)
	}
	if s := out.String(); strings.Count(s, "\n") != 1 || !strings.Contains(s, `"id":1`) ||
		!strings.Contains(s, "F5288 Control is not running") {
		t.Fatalf("bridge reply: %q", s)
	}
}
