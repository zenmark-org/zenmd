//go:build !windows

package desktop

import "github.com/wailsapp/wails/v3/pkg/application"

// platformStart prepares the process before the app is created; nothing to do outside Windows.
func platformStart() {}

// singleInstance is nil outside Windows: macOS sends a second "open" to the running app itself.
func singleInstance(func(application.SecondInstanceData)) *application.SingleInstanceOptions { return nil }

// pdfUnsupportedText is ErrPDFUnsupported's message.
const pdfUnsupportedText = "PDF export needs macOS"
