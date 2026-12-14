//go:build darwin && cgo

package desktop

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

// Shared with SavePDF (pdfnative_darwin.go): the web view of a window and the paper setup.
WKWebView *zenFindWebView(NSView *v);
NSPrintInfo *zenNewPrintInfoSized(double w, double h, double top, double right, double bottom, double left);

// zenPrintWindow shows the print panel as a sheet on the window, for its web
// view: portrait, on paper pw by ph points (0 for the system's default), half-inch margins, fitted to the page width. window.print()
// does nothing in WKWebView, and Wails' own Print() forces landscape.
static int zenPrintWindow(void *window, const char *title, double pw, double ph) {
	NSWindow *w = (__bridge NSWindow *)window;
	WKWebView *wv = zenFindWebView(w.contentView);
	if (wv == nil) return 1;
	NSPrintInfo *info = zenNewPrintInfoSized(pw, ph, 36, 36, 36, 36);
	NSPrintOperation *po = [wv printOperationWithPrintInfo:info];
	po.showsPrintPanel = YES;
	po.showsProgressPanel = YES;
	po.jobTitle = [NSString stringWithUTF8String:title];
	po.printPanel.options |= NSPrintPanelShowsPaperSize | NSPrintPanelShowsOrientation | NSPrintPanelShowsScaling | NSPrintPanelShowsPreview;
	// Without a frame the operation throws; the content is laid out for paper anyway.
	po.view.frame = wv.bounds;
	[po runOperationModalForWindow:w delegate:nil didRunSelector:nil contextInfo:nil];
	return 0;
}
*/
import "C"

import (
	"errors"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// nativePrint opens the macOS print panel for w's web view, on the main thread, with paper width by height points.
func nativePrint(w application.Window, title string, width, height float64) error {
	ptr := w.NativeWindow()
	if ptr == nil {
		return errors.New("the window is not ready")
	}
	ct := C.CString(title)
	defer C.free(unsafe.Pointer(ct))
	var code C.int
	application.InvokeSync(func() { code = C.zenPrintWindow(ptr, ct, C.double(width), C.double(height)) })
	if code != 0 {
		return errors.New("this window has nothing to print")
	}
	return nil
}
