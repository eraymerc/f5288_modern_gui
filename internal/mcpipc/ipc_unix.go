//go:build !windows

package mcpipc

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"
)

// DefaultPath: $XDG_RUNTIME_DIR/f5288-control/mcp.sock, fallback
// os.UserConfigDir()/f5288-control/mcp.sock.
func DefaultPath() string {
	if d := os.Getenv("XDG_RUNTIME_DIR"); d != "" {
		return filepath.Join(d, "f5288-control", "mcp.sock")
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "f5288-control", "mcp.sock")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("f5288-control-%d", os.Getuid()), "mcp.sock")
}

// Listen creates the socket: directory 0700, socket 0600.  A stale socket
// (nobody answering) is removed; a live one means another instance runs.
func Listen(path string) (net.Listener, error) {
	if len(path) >= 104 { // sun_path is 104 (macOS) / 108 (Linux) bytes incl. NUL
		return nil, fmt.Errorf("MCP socket path too long (%d bytes, max 103): %s", len(path), path)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(path); err == nil {
		if c, err := net.DialTimeout("unix", path, 300*time.Millisecond); err == nil {
			c.Close()
			return nil, fmt.Errorf("MCP socket %s is in use (another F5288 Control running?)", path)
		}
		if err := os.Remove(path); err != nil {
			return nil, fmt.Errorf("remove stale MCP socket: %w", err)
		}
	}
	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		l.Close()
		return nil, err
	}
	return l, nil
}

// Dial connects to the GUI's socket.
func Dial(path string) (net.Conn, error) {
	return net.DialTimeout("unix", path, 2*time.Second)
}
