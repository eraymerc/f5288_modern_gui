// F5288 EVB control - an UNOFFICIAL, modern alternative GUI for the F5288
// 28 GHz beamformer evaluation board.  Not affiliated with Renesas / Axiro.
// See README.md.
package main

import (
	"context"
	"embed"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"f5288gui/internal/app"
	"f5288gui/internal/mcpipc"
)

//go:embed all:frontend/dist
var assets embed.FS

// Linux window icon (Windows: .exe resource from build/windows/icon.ico,
// macOS: icon.icns in the .app - see Makefile target "icons").
//
//go:embed assets/icon/png/icon-256.png
var appIcon []byte

// wailsUI implements app.UI with the Wails runtime.
type wailsUI struct{ ctx context.Context }

func (u *wailsUI) Emit(event string, data any) { runtime.EventsEmit(u.ctx, event, data) }

func (u *wailsUI) SaveFile(title, name, pattern string) (string, error) {
	return runtime.SaveFileDialog(u.ctx, runtime.SaveDialogOptions{Title: title, DefaultFilename: name,
		Filters: []runtime.FileFilter{{DisplayName: pattern, Pattern: pattern}}})
}

func (u *wailsUI) OpenFile(title, pattern string) (string, error) {
	return runtime.OpenFileDialog(u.ctx, runtime.OpenDialogOptions{Title: title,
		Filters: []runtime.FileFilter{{DisplayName: pattern, Pattern: pattern}}})
}

// mcpSocketPath: $F5288_MCP_SOCKET overrides the default socket / pipe.
func mcpSocketPath() string {
	if p := os.Getenv("F5288_MCP_SOCKET"); p != "" {
		return p
	}
	return mcpipc.DefaultPath()
}

func main() {
	// `f5288-control mcp-bridge`: stdio MCP <-> the running GUI's socket/pipe.
	// No GUI, no USB access.
	if len(os.Args) > 1 && os.Args[1] == "mcp-bridge" {
		if err := mcpipc.RunBridge(os.Stdin, os.Stdout, mcpSocketPath()); err != nil {
			log.Println("mcp-bridge:", err)
			os.Exit(1)
		}
		return
	}
	a := app.New(nil)
	// Release the device (pins to inputs, ftdi_sio re-attached) also when the
	// process is terminated by a signal instead of closing the window.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		s := <-sig
		log.Println("signal", s, "- releasing device")
		done := make(chan struct{})
		go func() { app.Shutdown(a); close(done) }()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			log.Println("device release timed out")
		}
		os.Exit(130)
	}()
	err := wails.Run(&options.App{
		Title:            "F5288 EVB Control (unofficial)",
		Width:            1360,
		Height:           880,
		MinWidth:         900,
		MinHeight:        600,
		AssetServer:      &assetserver.Options{Assets: assets},
		BackgroundColour: &options.RGBA{R: 17, G: 20, B: 26, A: 255},
		OnStartup: func(ctx context.Context) {
			app.SetUI(a, &wailsUI{ctx: ctx})
			// MCP server: always starts at level "read" (grants are never persisted)
			if err := app.StartMCP(a, mcpSocketPath()); err != nil {
				log.Println("MCP server:", err)
			}
			// demo / smoke tests only: the app never opens hardware by itself
			if os.Getenv("F5288_AUTOCONNECT") == "mock" {
				if _, err := a.Connect("mock"); err != nil {
					log.Println("autoconnect mock:", err)
				}
			}
		},
		OnShutdown: func(ctx context.Context) { app.Shutdown(a) },
		Bind:       []interface{}{a},
		Linux:      &linux.Options{Icon: appIcon, ProgramName: "f5288-control"},
	})
	if err != nil {
		log.Fatal(err)
	}
}
