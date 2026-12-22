//go:build windows

package desktop

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"golang.org/x/sys/windows"
)

// dllSearch is where Windows may look for a DLL that is loaded by name: System32 only, so a DLL planted next to
// the app or in the working folder is never loaded (packaging/windows, Security). A DLL loaded by its full path
// (WebView2's) is not affected.
const dllSearch = windows.LOAD_LIBRARY_SEARCH_SYSTEM32

// setDefaultDllDirectories is the call platformStart makes; tests swap it.
var setDefaultDllDirectories = windows.SetDefaultDllDirectories

// platformStart prepares the process before the app is created.
func platformStart() { _ = setDefaultDllDirectories(dllSearch) }

// singleInstanceID names the lock: one Zenmark per user session.
const singleInstanceID = "org.zenmark.app"

// singleInstance keeps one running app: a second launch (Open with, the Jump List, the command line) hands its
// arguments to the first, which opens the path and comes to the front, and exits.
func singleInstance(open func(application.SecondInstanceData)) *application.SingleInstanceOptions {
	return &application.SingleInstanceOptions{UniqueID: singleInstanceID, OnSecondInstanceLaunch: open}
}

// pdfUnsupportedText is ErrPDFUnsupported's message. WebView2's PrintToPdf is not reachable through Wails yet
// (packaging/windows, phase 2 notes); the system's print dialog has "Microsoft Print to PDF".
const pdfUnsupportedText = "PDF export is not available on Windows yet. Use File › Print Page… and choose Microsoft Print to PDF."
