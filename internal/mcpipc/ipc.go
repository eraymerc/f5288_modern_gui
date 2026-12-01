// Package mcpipc is the local-only IPC between the GUI process (MCP server)
// and `f5288-control mcp-bridge` (stdio MCP for Claude Code / Desktop):
// a Unix socket on Linux/macOS, a per-user named pipe on Windows.  No TCP.
//
// The MCP SDK's stdio and IO transports both speak newline-delimited
// JSON-RPC, so the bridge is a plain byte relay.
package mcpipc

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
)

// NotRunningMsg is the MCP error the bridge returns when the GUI is not running.
const NotRunningMsg = "F5288 Control is not running"

// RunBridge relays in -> conn and conn -> out until either side ends.  If
// the GUI's socket/pipe cannot be reached it answers every JSON-RPC request
// on in with NotRunningMsg instead.  It never touches USB.
func RunBridge(in io.Reader, out io.Writer, path string) error {
	conn, err := Dial(path)
	if err != nil {
		return notRunning(in, out)
	}
	defer conn.Close()
	done := make(chan struct{}, 2)
	go func() { // client -> GUI
		_, _ = io.Copy(conn, in)
		if cw, ok := conn.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		} else {
			_ = conn.Close()
		}
		done <- struct{}{}
	}()
	go func() { // GUI -> client
		_, _ = io.Copy(out, conn)
		done <- struct{}{}
	}()
	<-done
	return nil
}

// notRunning answers each request (a message with an "id") with a JSON-RPC
// error; notifications are ignored.  Returns at EOF.
func notRunning(in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	var mu sync.Mutex
	for sc.Scan() {
		var msg struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if json.Unmarshal(sc.Bytes(), &msg) != nil || len(msg.ID) == 0 || msg.Method == "" {
			continue
		}
		resp, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      msg.ID,
			"error":   map[string]any{"code": -32000, "message": NotRunningMsg},
		})
		mu.Lock()
		_, err := out.Write(append(resp, '\n'))
		mu.Unlock()
		if err != nil {
			return err
		}
	}
	if err := sc.Err(); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

// ensure net is referenced on every platform (Listen/Dial return net types)
var _ net.Listener = (*net.UnixListener)(nil)
