//go:build darwin && cgo

package desktop

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework WebKit -framework ApplicationServices -framework CoreGraphics -framework CoreText -framework PDFKit
#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#import <PDFKit/PDFKit.h>
#import <ApplicationServices/ApplicationServices.h>
#import <CoreGraphics/CoreGraphics.h>
#import <CoreText/CoreText.h>

// zenFindWebView finds the first web view below v.
WKWebView *zenFindWebView(NSView *v) {
	if ([v isKindOfClass:[WKWebView class]]) return (WKWebView *)v;
	for (NSView *s in v.subviews) {
		WKWebView *w = zenFindWebView(s);
		if (w) return w;
	}
	return nil;
}

static BOOL zenIsPaper(NSPrintInfo *info, double w, double h) {
	return fabs(info.paperSize.width - w) < 1 && fabs(info.paperSize.height - h) < 1;
}

// zenSetPaper gives info a paper of w by h points. Setting paperSize alone can leave the default paper as it was
// (seen on macOS 27), so the result is checked, and the paper is then taken from the printer's own list, or
// made when it has none of that size. A borderless paper is the last choice of the list.
static void zenSetPaper(NSPrintInfo *info, double w, double h) {
	info.paperSize = NSMakeSize(w, h);
	if (zenIsPaper(info, w, h)) return;
	PMPrinter printer = NULL;
	if (PMSessionGetCurrentPrinter(info.PMPrintSession, &printer) != noErr || printer == NULL) return;
	PMPaper paper = NULL, made = NULL;
	CFArrayRef list = NULL;
	if (PMPrinterGetPaperList(printer, &list) == noErr && list != NULL) {
		for (CFIndex i = 0; i < CFArrayGetCount(list); i++) {
			PMPaper p = (PMPaper)CFArrayGetValueAtIndex(list, i);
			double pw = 0, ph = 0;
			PMPaperMargins m = {0, 0, 0, 0};
			if (PMPaperGetWidth(p, &pw) != noErr || PMPaperGetHeight(p, &ph) != noErr) continue;
			if (fabs(pw - w) >= 1 || fabs(ph - h) >= 1) continue;
			PMPaperGetMargins(p, &m);
			BOOL bordered = m.top > 0 || m.bottom > 0 || m.left > 0 || m.right > 0;
			if (paper == NULL || bordered) paper = p;
			if (bordered) break;
		}
	}
	if (paper == NULL) {
		PMPaperMargins m = {18, 18, 18, 18};
		NSString *name = [NSString stringWithFormat:@"%.0f x %.0f pt", w, h];
		if (PMPaperCreateCustom(printer, (__bridge CFStringRef)name, (__bridge CFStringRef)name, w, h, &m, &made) != noErr) return;
		paper = made;
	}
	PMPageFormat format = NULL;
	if (PMCreatePageFormatWithPMPaper(&format, paper) == noErr) {
		if (PMCopyPageFormat(format, info.PMPageFormat) == noErr) [info updateFromPMPageFormat];
		PMRelease(format);
	}
	if (made != NULL) PMRelease(made);
}

// zenNewPrintInfoSized is the paper setup of Print and Export PDF: portrait, fitted to the page width, with the paper
// w by h points (0 for the system's default paper) and the margins in points.
// window.print() does nothing in WKWebView, and Wails' own Print() forces landscape.
NSPrintInfo *zenNewPrintInfoSized(double w, double h, double top, double right, double bottom, double left) {
	NSPrintInfo *info = [[NSPrintInfo sharedPrintInfo] copy];
	info.orientation = NSPaperOrientationPortrait;
	if (w > 0 && h > 0) zenSetPaper(info, w, h);
	info.horizontalPagination = NSPrintingPaginationModeFit;
	info.verticalPagination = NSPrintingPaginationModeAutomatic;
	info.horizontallyCentered = NO;
	info.verticallyCentered = NO;
	info.leftMargin = left;
	info.rightMargin = right;
	info.topMargin = top;
	info.bottomMargin = bottom;
	return info;
}

@interface ZenPDFJob : NSObject
@property (atomic) int state; // 0 running, 1 written, 2 failed
@property (strong) NSWindow *window;
@property BOOL wasHidden;
@property CGFloat alpha;
@property BOOL ignores;
@end
@implementation ZenPDFJob
- (void)printOperationDidRun:(NSPrintOperation *)op success:(BOOL)ok contextInfo:(void *)ci {
	self.state = ok ? 1 : 2;
}
- (void)restore {
	if (self.wasHidden) {
		[self.window orderOut:nil];
		self.window.alphaValue = self.alpha;
		self.window.ignoresMouseEvents = self.ignores;
	}
}
@end
static ZenPDFJob *zenJob;

// zenSavePDF runs a save job (no panels) for the window's web view into path.
// 0: written; 1: no web view; 2: the operation failed.
static int zenSavePDF(void *window, const char *path, const char *title, double pw, double ph, double top, double right, double bottom, double left) {
	NSWindow *w = (__bridge NSWindow *)window;
	WKWebView *wv = zenFindWebView(w.contentView);
	if (wv == nil) return 1;
	NSPrintInfo *info = zenNewPrintInfoSized(pw, ph, top, right, bottom, left);
	info.jobDisposition = NSPrintSaveJob;
	NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
	[info.dictionary setObject:url forKey:NSPrintJobSavingURL];
	NSPrintOperation *po = [wv printOperationWithPrintInfo:info];
	po.showsPrintPanel = NO;
	po.showsProgressPanel = NO;
	po.jobTitle = [NSString stringWithUTF8String:title];
	// Without a frame the operation throws; the content is laid out for paper anyway.
	po.view.frame = wv.bounds;
	// A web view in a window that is not on screen is not laid out for printing (the job never
	// ends, with blank pages). A hidden window is shown fully transparent for the job.
	zenJob = [ZenPDFJob new];
	zenJob.window = w;
	zenJob.wasHidden = !w.visible;
	zenJob.alpha = w.alphaValue;
	zenJob.ignores = w.ignoresMouseEvents;
	if (zenJob.wasHidden) {
		w.alphaValue = 0;
		w.ignoresMouseEvents = YES;
		[w orderFrontRegardless];
	}
	[po runOperationModalForWindow:w delegate:zenJob didRunSelector:@selector(printOperationDidRun:success:contextInfo:) contextInfo:nil];
	return 0;
}

static void zenPDFRestore(void) { [zenJob restore]; }

static int zenPDFState(void) { return zenJob ? zenJob.state : 2; }

static int zenPDFPages(const char *path) {
	NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
	CGPDFDocumentRef doc = CGPDFDocumentCreateWithURL((__bridge CFURLRef)url);
	if (doc == NULL) return 0;
	int n = (int)CGPDFDocumentGetNumberOfPages(doc);
	CGPDFDocumentRelease(doc);
	return n;
}

// zenDrawCentred draws one line of text in black at 60%, 9 pt in the system font, centred on the page, with its
// middle at centreY. A line wider than the page is cut with an ellipsis.
static void zenDrawCentred(CGContextRef ctx, NSString *s, CTFontRef font, CGColorRef color, CGFloat pageW, CGFloat centreY) {
	if (s.length == 0) return;
	NSDictionary *attrs = @{ (__bridge id)kCTFontAttributeName: (__bridge id)font, (__bridge id)kCTForegroundColorAttributeName: (__bridge id)color };
	NSAttributedString *as = [[NSAttributedString alloc] initWithString:s attributes:attrs]; // plain text, never a format
	CTLineRef line = CTLineCreateWithAttributedString((__bridge CFAttributedStringRef)as);
	if (line == NULL) return;
	CGFloat maxW = pageW - 36;
	if (maxW > 0 && CTLineGetTypographicBounds(line, NULL, NULL, NULL) > maxW) {
		NSAttributedString *dots = [[NSAttributedString alloc] initWithString:@"\u2026" attributes:attrs];
		CTLineRef token = CTLineCreateWithAttributedString((__bridge CFAttributedStringRef)dots);
		CTLineRef cut = CTLineCreateTruncatedLine(line, maxW, kCTLineTruncationEnd, token);
		CFRelease(token);
		if (cut != NULL) { CFRelease(line); line = cut; }
	}
	CGFloat asc = 0, desc = 0;
	double w = CTLineGetTypographicBounds(line, &asc, &desc, NULL);
	CGContextSetTextPosition(ctx, (pageW - w) / 2, centreY - (asc - desc) / 2);
	CTLineDraw(line, ctx);
	CFRelease(line);
}

// zenStampPDF copies every page of the PDF at in into a new PDF at out and draws the header and the footer of the
// page (headers and footers are the texts of the pages joined by 0x1f, "" for none) centred in the top and bottom
// margin. 0: written; 1: in is not a PDF this can read; 2: out could not be made.
static int zenStampPDF(const char *in, const char *out, const char *headers, const char *footers, double top, double bottom) {
	@autoreleasepool {
		NSURL *inURL = [NSURL fileURLWithPath:[NSString stringWithUTF8String:in]];
		CGPDFDocumentRef doc = CGPDFDocumentCreateWithURL((__bridge CFURLRef)inURL);
		if (doc == NULL) return 1;
		if (CGPDFDocumentIsEncrypted(doc) && !CGPDFDocumentIsUnlocked(doc)) { CGPDFDocumentRelease(doc); return 1; }
		size_t n = CGPDFDocumentGetNumberOfPages(doc);
		if (n == 0) { CGPDFDocumentRelease(doc); return 1; }
		NSArray *hs = [[NSString stringWithUTF8String:headers] componentsSeparatedByString:@"\x1f"];
		NSArray *fs = [[NSString stringWithUTF8String:footers] componentsSeparatedByString:@"\x1f"];
		NSURL *outURL = [NSURL fileURLWithPath:[NSString stringWithUTF8String:out]];
		CGContextRef ctx = CGPDFContextCreateWithURL((__bridge CFURLRef)outURL, NULL, NULL);
		if (ctx == NULL) { CGPDFDocumentRelease(doc); return 2; }
		CTFontRef font = CTFontCreateUIFontForLanguage(kCTFontUIFontSystem, 9.0, NULL);
		CGColorRef color = CGColorCreateGenericGray(0, 0.6);
		for (size_t i = 1; i <= n; i++) {
			CGPDFPageRef page = CGPDFDocumentGetPage(doc, i);
			if (page == NULL) continue;
			CGRect box = CGPDFPageGetBoxRect(page, kCGPDFMediaBox);
			CGRect media = CGRectMake(0, 0, box.size.width, box.size.height);
			NSDictionary *info = @{ (__bridge id)kCGPDFContextMediaBox: [NSData dataWithBytes:&media length:sizeof media] };
			CGPDFContextBeginPage(ctx, (__bridge CFDictionaryRef)info);
			CGContextSaveGState(ctx);
			CGContextTranslateCTM(ctx, -box.origin.x, -box.origin.y);
			CGContextDrawPDFPage(ctx, page);
			CGContextRestoreGState(ctx);
			if (font != NULL) {
				if (i - 1 < hs.count) zenDrawCentred(ctx, hs[i - 1], font, color, media.size.width, media.size.height - top / 2);
				if (i - 1 < fs.count) zenDrawCentred(ctx, fs[i - 1], font, color, media.size.width, bottom / 2);
			}
			CGPDFContextEndPage(ctx);
		}
		CGPDFContextClose(ctx);
		CGContextRelease(ctx);
		if (font != NULL) CFRelease(font);
		CGColorRelease(color);
		CGPDFDocumentRelease(doc);
		return 0;
	}
}

// zenPDFInfo reads page idx (from 0) of the PDF at path with PDFKit: its text (malloc'ed, the caller frees it) and
// its size. 0: read; 1: no such PDF or page. It is for the tests, which check what was drawn.
static int zenPDFInfo(const char *path, int idx, char **text, double *w, double *h) {
	@autoreleasepool {
		PDFDocument *d = [[PDFDocument alloc] initWithURL:[NSURL fileURLWithPath:[NSString stringWithUTF8String:path]]];
		if (d == nil || idx < 0 || idx >= (int)d.pageCount) return 1;
		PDFPage *p = [d pageAtIndex:idx];
		CGRect r = [p boundsForBox:kPDFDisplayBoxMediaBox];
		*w = r.size.width;
		*h = r.size.height;
		*text = strdup([(p.string ?: @"") UTF8String]);
		return 0;
	}
}

static int zenHasWindowServer(void) {
	CFDictionaryRef d = CGSessionCopyCurrentDictionary();
	if (d == NULL) return 0;
	CFRelease(d);
	return 1;
}
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/zenmark-org/zenmd/engine/pagesetup"
)

// pdfJobTimeout bounds one save job.
const pdfJobTimeout = 60 * time.Second

func hasWindowServer() bool { return C.zenHasWindowServer() != 0 }

// nativeSavePDF runs the save job on the main thread, into a temporary file next to path.
// The paper and the margins are the setup's.
func nativeSavePDF(w application.Window, path, title string, setup pagesetup.Setup) (int, error) {
	if w == nil {
		return 0, errors.New("no window to export")
	}
	ptr := w.NativeWindow()
	if ptr == nil {
		return 0, errors.New("the window is not ready")
	}
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".zenmd-export.pdf")
	_ = os.Remove(tmp)
	defer os.Remove(tmp)
	cp, ct := C.CString(tmp), C.CString(title)
	defer C.free(unsafe.Pointer(cp))
	defer C.free(unsafe.Pointer(ct))
	var code C.int
	m := setup.Margins
	application.InvokeSync(func() {
		code = C.zenSavePDF(ptr, cp, ct, C.double(setup.Width), C.double(setup.Height), C.double(m[0]), C.double(m[1]), C.double(m[2]), C.double(m[3]))
	})
	if code == 1 {
		return 0, errors.New("this window has nothing to export")
	}
	// The job runs on the main thread's run loop; wait for its delegate to say it ended.
	deadline := time.Now().Add(pdfJobTimeout)
	for {
		st := C.zenPDFState()
		if st == 1 {
			application.InvokeSync(func() { C.zenPDFRestore() })
			break
		}
		if st != 0 {
			return 0, errors.New("macOS could not write the PDF")
		}
		if time.Now().After(deadline) {
			return 0, errors.New("macOS did not finish writing the PDF")
		}
		time.Sleep(20 * time.Millisecond)
	}
	data, err := os.ReadFile(tmp)
	if err != nil || len(data) == 0 {
		return 0, errors.New("macOS wrote no PDF")
	}
	pages := int(C.zenPDFPages(cp))
	if pages == 0 {
		pages = countPDFPages(data)
	}
	if pages == 0 {
		return 0, errors.New("macOS wrote an empty PDF")
	}
	if err := os.Rename(tmp, path); err != nil {
		return 0, fmt.Errorf("cannot write %s: %v", filepath.Base(path), err)
	}
	return pages, nil
}

// nativeStampPDF is the second pass: it copies every page of the PDF at path into a new file next to it, draws the
// header and the footer of each page (headers[i], footers[i], "" for none) centred in the top and bottom margin
// (top, bottom in points), and moves the new file over path. On any failure path is left as it was.
func nativeStampPDF(path string, headers, footers []string, top, bottom float64) error {
	tmp := filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+".zenmd-stamp.pdf")
	_ = os.Remove(tmp)
	defer os.Remove(tmp)
	cin, cout := C.CString(path), C.CString(tmp)
	ch, cf := C.CString(strings.Join(headers, "\x1f")), C.CString(strings.Join(footers, "\x1f"))
	defer C.free(unsafe.Pointer(cin))
	defer C.free(unsafe.Pointer(cout))
	defer C.free(unsafe.Pointer(ch))
	defer C.free(unsafe.Pointer(cf))
	switch C.zenStampPDF(cin, cout, ch, cf, C.double(top), C.double(bottom)) {
	case 0:
	case 1:
		return errors.New("could not read the PDF to add the header and footer")
	default:
		return errors.New("could not write the PDF with the header and footer")
	}
	if fi, err := os.Stat(tmp); err != nil || fi.Size() == 0 {
		return errors.New("macOS wrote no PDF with the header and footer")
	}
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("cannot write %s: %v", filepath.Base(path), err)
	}
	return nil
}

// pdfPageCount is the number of pages of the PDF at path, 0 when it cannot be read.
func pdfPageCount(path string) int {
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	return int(C.zenPDFPages(cp))
}

// pdfPageInfo is the text and the size in points of page i (from 0) of the PDF at path, read with PDFKit. The tests
// use it to check what the second pass drew.
func pdfPageInfo(path string, i int) (text string, w, h float64, err error) {
	cp := C.CString(path)
	defer C.free(unsafe.Pointer(cp))
	var ct *C.char
	var cw, ch C.double
	if C.zenPDFInfo(cp, C.int(i), &ct, &cw, &ch) != 0 {
		return "", 0, 0, fmt.Errorf("cannot read page %d of %s", i+1, filepath.Base(path))
	}
	defer C.free(unsafe.Pointer(ct))
	return C.GoString(ct), float64(cw), float64(ch), nil
}
