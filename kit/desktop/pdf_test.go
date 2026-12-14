package desktop

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/zenmark-org/zenmd/engine/pagesetup"
)

const (
	pdfHelperEnv = "ZEN_SAVEPDF_HELPER"
	pdfPaperEnv  = "ZEN_SAVEPDF_PAPER"
)

// TestMain lets TestSavePDF run SavePDF in a child process: a Wails
// application needs the main thread, which a test function does not have.
func TestMain(m *testing.M) {
	if out := os.Getenv(pdfHelperEnv); out != "" {
		os.Exit(savePDFHelper(out))
	}
	os.Exit(m.Run())
}

// savePDFHelper runs a hidden accessory application with one page of text,
// writes it with SavePDF and prints "pages=<n>" or "error=<message>".
func savePDFHelper(out string) int {
	const page = `<!doctype html><html><head><title>t</title></head><body><h1>Hello</h1>%s</body></html>`
	body := strings.Repeat("<p>The quick brown fox jumps over the lazy dog. </p>", 400)
	a := application.New(application.Options{
		Name: "savepdf-test",
		Assets: application.AssetOptions{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprintf(w, page, body)
		})},
		Mac: application.MacOptions{ActivationPolicy: application.ActivationPolicyAccessory},
	})
	time.AfterFunc(20*time.Second, func() { fmt.Println("error=timed out"); os.Exit(3) }) // never leave a runaway job behind
	w := a.Window.NewWithOptions(application.WebviewWindowOptions{Name: "t", URL: "/", Hidden: true, Width: 800, Height: 600})
	a.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go func() {
			time.Sleep(1500 * time.Millisecond) // the page loads
			setup, err := pagesetup.Parse(os.Getenv(pdfPaperEnv), "20mm", "{title}", "Page {page} of {pages}")
			if err != nil {
				fmt.Println("error=" + err.Error())
				a.Quit()
				return
			}
			n, err := SavePDF(w, out, "Test", setup, pagesetup.Vars{Title: "Test", Folder: "f", Date: "1 January 2026"})
			if err != nil {
				fmt.Println("error=" + err.Error())
			} else {
				fmt.Printf("pages=%d\n", n)
			}
			a.Quit()
		}()
	})
	if err := a.Run(); err != nil {
		fmt.Println("error=" + err.Error())
		return 1
	}
	return 0
}

func TestSavePDF(t *testing.T) {
	if runtime.GOOS != "darwin" {
		if _, err := SavePDF(nil, "x.pdf", "x", pagesetup.Setup{}, pagesetup.Vars{}); !errors.Is(err, ErrPDFUnsupported) {
			t.Fatalf("SavePDF off macOS = %v, want ErrPDFUnsupported", err)
		}
		return
	}
	if !HasWindowServer() {
		t.Skip("no window server (not a logged-in macOS session)")
	}
	// Two papers: one of them is not the system's default paper, whichever that is.
	t.Run("a4", func(t *testing.T) { testSavePDF(t, "a4", 595, 842) })
	t.Run("letter", func(t *testing.T) { testSavePDF(t, "letter", 612, 792) })
}

func testSavePDF(t *testing.T, paper string, wantW, wantH int) {
	out := filepath.Join(t.TempDir(), "t.pdf")
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), pdfHelperEnv+"="+out, pdfPaperEnv+"="+paper)
	done := make(chan struct{})
	var got []byte
	var err error
	go func() { got, err = cmd.CombinedOutput(); close(done) }()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("the helper did not finish in 60 s")
	}
	m := regexp.MustCompile(`pages=(\d+)`).FindStringSubmatch(string(got))
	if err != nil || m == nil {
		t.Fatalf("helper: %v\n%s", err, got)
	}
	pages, _ := strconv.Atoi(m[1])
	data, rerr := os.ReadFile(out)
	if rerr != nil {
		t.Fatal(rerr)
	}
	if !strings.HasPrefix(string(data), "%PDF-") {
		t.Fatalf("not a PDF: %q", data[:min(len(data), 16)])
	}
	if pages < 2 {
		t.Errorf("pages = %d, want several for a long page", pages)
	}
	// The paper and margins reach the print job, and the header and footer are on every page (behaviours 8, 9).
	if n := pdfPageCount(out); n != pages {
		t.Errorf("the file has %d pages, SavePDF said %d", n, pages)
	}
	text, w, h, err := pdfPageInfo(out, 0)
	if err != nil {
		t.Fatal(err)
	}
	if int(w+0.5) != wantW || int(h+0.5) != wantH {
		t.Errorf("page size = %.1f x %.1f, want %s %d x %d", w, h, paper, wantW, wantH)
	}
	if !strings.Contains(text, "Test") || !strings.Contains(text, "Page 1 of "+strconv.Itoa(pages)) {
		t.Errorf("page 1 text lacks the header and footer: %q", text)
	}
	if last, _, _, err := pdfPageInfo(out, pages-1); err != nil || !strings.Contains(last, "Page "+strconv.Itoa(pages)+" of "+strconv.Itoa(pages)) {
		t.Errorf("last page: %q %v", last, err)
	}
}

// ---- header and footer (spec kit/pdf-page-setup)

// samplePDF writes a PDF of n pages by hand ("Body of page i"), so the stamping tests need no window.
func samplePDF(t *testing.T, path string, n int) {
	t.Helper()
	var b strings.Builder
	var offs []int
	obj := func(s string) {
		offs = append(offs, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offs), s)
	}
	b.WriteString("%PDF-1.4\n")
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	kids := ""
	for i := 0; i < n; i++ {
		kids += fmt.Sprintf("%d 0 R ", 4+2*i)
	}
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", kids, n))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	for i := 0; i < n; i++ {
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", 5+2*i))
		content := fmt.Sprintf("BT /F1 18 Tf 72 700 Td (Body of page %d) Tj ET", i+1)
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offs)+1)
	for _, o := range offs {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offs)+1, xref)
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

// pageText is the text of page i, with accents composed.
func pageText(t *testing.T, path string, i int) string {
	t.Helper()
	text, _, _, err := pdfPageInfo(path, i)
	if err != nil {
		t.Fatal(err)
	}
	return strings.NewReplacer("e\u0301", "\u00e9").Replace(text)
}

func needNative(t *testing.T) {
	t.Helper()
	if _, _, _, err := pdfPageInfo("", 0); errors.Is(err, ErrPDFUnsupported) {
		t.Skip("no CoreGraphics here")
	}
}

// Text on every page but the cover, with the page numbers, % and @ and an accent kept as text (behaviours 9, 5).
func TestStampPDF(t *testing.T) {
	needNative(t)
	path := filepath.Join(t.TempDir(), "s.pdf")
	samplePDF(t, path, 3)
	setup, err := pagesetup.Parse("", "", "%@ %s %d {title}", "{page}/{pages} {date}")
	if err != nil {
		t.Fatal(err)
	}
	vars := pagesetup.Vars{Title: "Café", Folder: "docs", Date: "2 January 2026", Cover: true}
	if err := finishPDF(path, 3, setup, vars); err != nil {
		t.Fatal(err)
	}
	if n := pdfPageCount(path); n != 3 {
		t.Fatalf("pages = %d", n)
	}
	for i := 0; i < 3; i++ {
		got := pageText(t, path, i)
		if !strings.Contains(got, "Body of page "+strconv.Itoa(i+1)) {
			t.Errorf("page %d lost its content: %q", i+1, got)
		}
		stamped := strings.Contains(got, "%@ %s %d Café") && strings.Contains(got, strconv.Itoa(i+1)+"/3 2 January 2026")
		if i == 0 && (stamped || strings.Contains(got, "Café") || strings.Contains(got, "/3")) {
			t.Errorf("the cover has a header or footer: %q", got)
		}
		if i > 0 && !stamped {
			t.Errorf("page %d lacks its header and footer (want %d/3): %q", i+1, i+1, got)
		}
	}
	if _, w, h, err := pdfPageInfo(path, 1); err != nil || int(w) != 595 || int(h) != 842 {
		t.Errorf("size after stamping: %v x %v %v", w, h, err)
	}
	// Without a cover page 1 is stamped too; {pages} on a one-page PDF.
	one := filepath.Join(t.TempDir(), "o.pdf")
	samplePDF(t, one, 1)
	if err := finishPDF(one, 1, setup, pagesetup.Vars{Title: "T", Date: "d"}); err != nil {
		t.Fatal(err)
	}
	if got := pageText(t, one, 0); !strings.Contains(got, "1/1 d") {
		t.Errorf("one page: %q", got)
	}
	if sample := os.Getenv("ZEN_PDF_SAMPLE"); sample != "" { // a stamped one-page sample to look at: ZEN_PDF_SAMPLE=bin/stamped-sample.pdf
		data, _ := os.ReadFile(one)
		if err := os.MkdirAll(filepath.Dir(sample), 0o755); err != nil || os.WriteFile(sample, data, 0o644) != nil {
			t.Errorf("could not write the sample %s", sample)
		}
	}
}

// A failed second pass reports the error and keeps the first file whole; no temporary file is left (behaviour 9).
func TestStampFailureKeepsPDF(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "k.pdf")
	const first = "%PDF-1.4 not really a PDF, but the first file"
	if err := os.WriteFile(path, []byte(first), 0o644); err != nil {
		t.Fatal(err)
	}
	setup, _ := pagesetup.Parse("", "", "h", "")
	err := finishPDF(path, 2, setup, pagesetup.Vars{})
	if err == nil {
		t.Fatal("stamping a broken PDF should fail")
	}
	if got, rerr := os.ReadFile(path); rerr != nil || string(got) != first {
		t.Errorf("the first file changed: %q %v", got, rerr)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".*")); len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("files in the folder: %v", entries)
	}
}

// The default setup has no header or footer: no second pass, and the file is not touched (behaviour 10).
func TestDefaultNoStamp(t *testing.T) {
	calls := 0
	old := stampFile
	stampFile = func(path string, headers, footers []string, top, bottom float64) error { calls++; return nil }
	t.Cleanup(func() { stampFile = old })
	def, _ := pagesetup.Parse("", "", "", "")
	if err := finishPDF("nonexistent.pdf", 3, def, pagesetup.Vars{}); err != nil || calls != 0 {
		t.Fatalf("default: %d calls, %v", calls, err)
	}
	// A page size and margins alone do not stamp either.
	sized, _ := pagesetup.Parse("a4", "1in", "", "")
	if err := finishPDF("nonexistent.pdf", 3, sized, pagesetup.Vars{}); err != nil || calls != 0 {
		t.Fatalf("sized: %d calls, %v", calls, err)
	}
	// A header does, with the text of each page expanded and none for the cover.
	var gotH, gotF []string
	stampFile = func(path string, headers, footers []string, top, bottom float64) error {
		calls++
		gotH, gotF = headers, footers
		return nil
	}
	hs, _ := pagesetup.Parse("", "", "{title}", "{page} of {pages}")
	if err := finishPDF("x.pdf", 3, hs, pagesetup.Vars{Title: "T", Cover: true}); err != nil || calls != 1 {
		t.Fatalf("header: %d calls, %v", calls, err)
	}
	if strings.Join(gotH, "|") != "|T|T" || strings.Join(gotF, "|") != "|2 of 3|3 of 3" {
		t.Errorf("texts: %q %q", gotH, gotF)
	}
	if err := finishPDF("x.pdf", 2, hs, pagesetup.Vars{Title: "T"}); err != nil || strings.Join(gotF, "|") != "1 of 2|2 of 2" {
		t.Errorf("no cover: %q %v", gotF, err)
	}
	stampFile = func(string, []string, []string, float64, float64) error { return errors.New("boom") }
	if err := finishPDF("x.pdf", 2, hs, pagesetup.Vars{}); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Errorf("the error is the export's: %v", err)
	}
}

func TestCountPDFPages(t *testing.T) {
	pdf := "%PDF-1.4\n1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n2 0 obj\n<< /Type /Pages /Kids [3 0 R 4 0 R] /Count 2 >>\nendobj\n" +
		"3 0 obj\n<< /Type /Page /Parent 2 0 R >>\nendobj\n4 0 obj\n<< /Type/Page /Parent 2 0 R >>\nendobj\n"
	if n := countPDFPages([]byte(pdf)); n != 2 {
		t.Errorf("countPDFPages = %d, want 2 (not the /Pages node, not the catalog)", n)
	}
	if n := countPDFPages([]byte("nothing")); n != 0 {
		t.Errorf("countPDFPages(junk) = %d", n)
	}
}

// SavePDF refuses what it cannot write before any window is touched.
func TestSavePDFChecksTarget(t *testing.T) {
	if _, err := SavePDF(nil, "", "t", pagesetup.Setup{}, pagesetup.Vars{}); err == nil {
		t.Error("an empty path is an error")
	}
	if _, err := SavePDF(nil, filepath.Join(t.TempDir(), "nosuch", "x.pdf"), "t", pagesetup.Setup{}, pagesetup.Vars{}); err == nil {
		t.Error("a missing folder is an error")
	}
	if _, err := SavePDF(nil, t.TempDir(), "t", pagesetup.Setup{}, pagesetup.Vars{}); err == nil {
		t.Error("a folder is not a file")
	}
}
