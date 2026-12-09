package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/zenmark-org/zenmd/engine/pagesetup"
)

// ErrPDFUnsupported is what SavePDF returns where macOS printing is not available.
var ErrPDFUnsupported = errors.New("PDF export needs macOS")

// stampFile is the second pass; tests replace it.
var stampFile = nativeStampPDF

// SavePDF is SavePDFSetup with the default setup (the system's paper, half-inch margins, no header or footer).
//
// Deprecated: kept only so that apps/zenmark/headless.go builds until it passes its setup; the lead replaces its call
// with SavePDFSetup and deletes this wrapper.
func SavePDF(w application.Window, path, title string) (pages int, err error) {
	return SavePDFSetup(w, path, title, pagesetup.Setup{}, pagesetup.Vars{})
}

// SavePDFSetup writes w's web view to path as a PDF through macOS printing as a
// save job: no print panel and no progress panel, portrait, fitted to the page
// width, on the paper and with the margins of setup (the zero Setup is the system's
// default paper and half-inch margins, the setup of NativePrint). The file is
// written next to path and moved into place, so an existing file is replaced only
// by a complete one. With a header or a footer in setup, a second pass copies the
// pages into a new file with the text drawn (see finishPDF). It returns the page
// count; vars.Pages is filled in from it.
func SavePDFSetup(w application.Window, path, title string, setup pagesetup.Setup, vars pagesetup.Vars) (pages int, err error) {
	if err := checkPDFTarget(path); err != nil {
		return 0, err
	}
	setup = setup.Normal()
	pages, err = nativeSavePDF(w, path, title, setup)
	if err != nil {
		return 0, err
	}
	if err := finishPDF(path, pages, setup, vars); err != nil {
		return 0, err
	}
	return pages, nil
}

// finishPDF draws the header and the footer on the PDF at path, which has pages pages: the text of each page is
// expanded (vars.Page and vars.Pages are set here; with vars.Cover the first page has none). A setup without a header
// and a footer does nothing and does not touch the file. A failure leaves the first file as it was.
func finishPDF(path string, pages int, setup pagesetup.Setup, vars pagesetup.Vars) error {
	if setup.Header == "" && setup.Footer == "" {
		return nil
	}
	headers, footers := make([]string, pages), make([]string, pages)
	vars.Pages = pages
	for i := range pages {
		if i == 0 && vars.Cover {
			continue
		}
		vars.Page = i + 1
		headers[i] = pagesetup.Expand(setup.Header, vars)
		footers[i] = pagesetup.Expand(setup.Footer, vars)
	}
	if err := stampFile(path, headers, footers, setup.Margins[0], setup.Margins[2]); err != nil {
		return err
	}
	return nil
}

// checkPDFTarget refuses a path SavePDF cannot write: empty, a folder, or in a folder that does not exist.
func checkPDFTarget(path string) error {
	if path == "" {
		return errors.New("no file to write")
	}
	if fi, err := os.Stat(path); err == nil && fi.IsDir() {
		return errors.New(path + " is a folder, not a file")
	}
	dir := filepath.Dir(path)
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return errors.New("the folder " + dir + " does not exist")
	}
	return nil
}

// HasWindowServer reports whether there is a logged-in macOS session that can show windows
// (false over SSH without one, and off macOS). SavePDF and the headless export need it.
func HasWindowServer() bool { return hasWindowServer() }

var pdfPageRE = regexp.MustCompile(`/Type\s*/Page(?:[^A-Za-z]|$)`)

// countPDFPages counts the page objects of a PDF that is not compressed into object streams.
func countPDFPages(data []byte) int { return len(pdfPageRE.FindAll(data, -1)) }

// PickPDFPath shows the save panel (a sheet on w when it is given) with the file name name in
// directory dir, and returns the chosen path, "" on cancel.
func (d *DialogSet) PickPDFPath(w application.Window, name, dir string) (string, error) {
	dlg := d.app.Dialog.SaveFile().
		SetFilename(name).
		SetDirectory(dir).
		AddFilter("PDF", "*.pdf").
		CanCreateDirectories(true)
	if w != nil {
		dlg.AttachToWindow(w)
	}
	return dlg.PromptForSingleSelection()
}
