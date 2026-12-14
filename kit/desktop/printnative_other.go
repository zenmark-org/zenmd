//go:build !(darwin && cgo)

package desktop

import "github.com/wailsapp/wails/v3/pkg/application"

// nativePrint asks the window to print (Wails' own print panel).
func nativePrint(w application.Window, _ string, _, _ float64) error { return w.Print() }
