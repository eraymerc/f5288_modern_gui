//go:build tools

// Package tools pins the Wails v2.13.0 CLI with a newer golang.org/x/tools.
// The stock CLI's x/tools v0.44 fails on Go 1.27 export data
// ("internal error: package "errors" without types") during `wails build`'s
// embed-directory analysis; `make` builds this CLI into build/tools/wails.
package tools

import _ "github.com/wailsapp/wails/v2/cmd/wails"
