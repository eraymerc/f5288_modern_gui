//go:build windows

package mcpipc

import (
	"fmt"
	"net"
	"os/user"
	"strings"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// DefaultPath: \\.\pipe\f5288-control-mcp-<username>.
func DefaultPath() string {
	name := "user"
	if u, err := user.Current(); err == nil {
		name = u.Username
		if i := strings.LastIndexAny(name, `\/`); i >= 0 {
			name = name[i+1:]
		}
	}
	return `\\.\pipe\f5288-control-mcp-` + name
}

// Listen creates the named pipe with an ACL granting access to the current
// user only (SDDL "D:P(A;;GA;;;<user SID>)").
func Listen(path string) (net.Listener, error) {
	tu, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, fmt.Errorf("current user SID: %w", err)
	}
	sddl := "D:P(A;;GA;;;" + tu.User.Sid.String() + ")"
	return winio.ListenPipe(path, &winio.PipeConfig{SecurityDescriptor: sddl})
}

// Dial connects to the GUI's pipe.
func Dial(path string) (net.Conn, error) {
	t := 2 * time.Second
	return winio.DialPipe(path, &t)
}
