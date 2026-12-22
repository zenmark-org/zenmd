package session

// File › Build Website… (⇧⌘B) and Settings › Website: the services behind the
// dialog (ui/static-build). They run the same code as `zenmd build` (WriteSite)
// on the open folder; this file adds the options, progress, cancel and the
// "save as folder defaults" edit of .zenmd.yml.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/pagesetup"
	"github.com/zenmark-org/zenmd/engine/site"
)

// EventBuildProgress is emitted after each page the build renders; the payload
// is a BuildProgress.
const EventBuildProgress = "build:progress"

// BuildOptions are what the dialog shows and Build uses.
type BuildOptions struct {
	Out      string `json:"out"` // absolute; the dialog shows it relative when inside the folder
	Portable bool   `json:"portable"`
	Drafts   bool   `json:"drafts"`
	Clean    bool   `json:"clean"`
	Print    bool   `json:"print"` // also write print.html (when ui/print is merged)
	// Scheme is the website's colours: "auto" (the reader's system), "light" or "dark" (export.theme.scheme).
	Scheme string `json:"scheme"`
	// Lini is how Lini figures are drawn: "auto", "static" or "browser" (export.lini). Empty where the form has no
	// such choice (a build without the lini add-on) and the folder says nothing; the build then uses export.lini.
	Lini string `json:"lini,omitempty"`
	// Theme is the Theme part of the form (engine/export-theme); nil leaves export.theme as the folder has it.
	// BuildOptions always reads it from the folder's config, not from what was used last time.
	Theme *ThemeForm `json:"theme,omitempty"`
}

// BuildResult is what a build did. Cancelled means the build stopped after a
// page: Pages counts the pages written, and the output is usable.
type BuildResult struct {
	Out       string         `json:"out"`
	Pages     int            `json:"pages"`
	Files     int            `json:"files"`
	Warnings  []BuildWarning `json:"warnings"`
	Millis    int64          `json:"millis"`
	Cancelled bool           `json:"cancelled"`
}

// BuildWarning is one warning; Path is "" for a site-wide one.
type BuildWarning struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// BuildProgress is the payload of build:progress.
type BuildProgress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

var (
	errBuildRunning   = errors.New("a build is already running")
	errBuildCancelled = errors.New("build cancelled")
)

// runningBuild is the build in progress of one Session. At most one runs at a
// time.
type runningBuild struct {
	cancelled atomic.Bool
	ctx       context.Context
}

// stopped reports whether the build was cancelled, by CancelBuild, by its
// context or by a switch to another folder.
func (r *runningBuild) stopped() bool { return r.cancelled.Load() || r.ctx.Err() != nil }

// buildFile is <config dir>/data/<folderKey>/build.json: the options used
// last time for a folder, and the output of its last build.
type buildFile struct {
	BuildOptions
	Last string `json:"last,omitempty"`
}

// buildFolder is the open folder.
func (s *Session) buildFolder() (root string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ws == nil {
		return "", errNoWorkspace
	}
	if s.ws.Single() {
		return "", ErrFolderOnly // Export › Website and the folder's defaults need a folder
	}
	return s.ws.Root(), nil
}

// pdfFolder is the open folder for the PDF export, which also works for one file on its own: root is where the
// export goes by default, cfgRoot the folder whose .zenmd.yml applies ("" for one file: only config.yml does).
func (s *Session) pdfFolder() (root, cfgRoot string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ws == nil {
		return "", "", errNoWorkspace
	}
	return s.ws.Root(), s.configRootLocked(), nil
}

func (s *Session) buildFilePath(root string) string {
	if s.configDir == "" {
		return ""
	}
	return filepath.Join(s.configDir, "data", folderKey(root), "build.json")
}

func (s *Session) readBuildFile(root string) (f buildFile, ok bool) {
	p := s.buildFilePath(root)
	if p == "" {
		return f, false
	}
	b, err := os.ReadFile(p)
	if err != nil || json.Unmarshal(b, &f) != nil {
		return buildFile{}, false
	}
	return f, true
}

func (s *Session) writeBuildFile(root string, f buildFile) {
	p := s.buildFilePath(root)
	if p == "" {
		return
	}
	if b, err := json.MarshalIndent(f, "", "  "); err == nil {
		_ = config.WriteAtomic(p, append(b, '\n'), 0o644) // remembering is a convenience: a failure is not an error
	}
}

// BuildOptions returns the form's starting values for the open folder: the
// export: section of the config, then what was used last time.
func (s *Session) BuildOptions() (r0 BuildOptions, err error) {
	defer s.logFail("BuildOptions", &err)
	root, err := s.buildFolder()
	if err != nil {
		return BuildOptions{}, err
	}
	bc, _, err := config.Load(s.globalPath, root).Build()
	if err != nil {
		return BuildOptions{}, err
	}
	o := BuildOptions{Out: absOut(root, bc.Out), Portable: true, Drafts: bc.Drafts, Print: true, Scheme: "auto"}
	if bc.Scheme != "" {
		o.Scheme = bc.Scheme
	}
	o.Lini = bc.Lini
	if bc.Portable != nil {
		o.Portable = *bc.Portable
	}
	theme, _ := config.Load(s.globalPath, root).Theme()
	defer func() { r0.Theme = themeFormOf(theme) }()
	if f, ok := s.readBuildFile(root); ok {
		o = f.BuildOptions
		o.Out = absOut(root, o.Out)
		if o.Scheme == "" { // a file written before the theme existed
			o.Scheme = "auto"
			if bc.Scheme != "" {
				o.Scheme = bc.Scheme
			}
		}
	}
	return o, nil
}

// absOut makes the output folder absolute: "" is exports/html, relative is inside root.
func absOut(root, out string) string {
	if out == "" {
		out = config.DefaultExportOut
	}
	if !filepath.IsAbs(out) {
		out = filepath.Join(root, out)
	}
	return filepath.Clean(out)
}

// progressInput decorates the build's input: each Render reports progress,
// and after CancelBuild (or a switch to another folder) it fails, so the
// build goes on without rendering more pages and writes what it has.
type progressInput struct {
	site.Input
	s        *Session
	root     string
	run      *runningBuild
	progress func(done, total int)
	mu       sync.Mutex
	pages    []string
	done     int
}

func (p *progressInput) Pages() ([]string, error) {
	names, err := p.Input.Pages()
	p.mu.Lock()
	p.pages = append([]string(nil), names...)
	p.mu.Unlock()
	return names, err
}

func (p *progressInput) Render(path string) (site.Page, error) {
	if cur, err := p.s.buildFolder(); err != nil || cur != p.root {
		p.run.cancelled.Store(true) // the folder was switched
	}
	if p.run.cancelled.Load() {
		return site.Page{}, errBuildCancelled
	}
	pg, err := p.Input.Render(path)
	p.mu.Lock()
	p.done++
	prog := BuildProgress{Done: p.done, Total: len(p.pages)}
	p.mu.Unlock()
	p.s.emit(EventBuildProgress, prog)
	return pg, err
}

// Root and AssetFiles keep the optional parts of the input the build looks for.
func (p *progressInput) Root() string {
	if r, ok := p.Input.(interface{ Root() string }); ok {
		return r.Root()
	}
	return ""
}

func (p *progressInput) ThemeFile(path string) (fs.File, error) {
	if t, ok := p.Input.(interface {
		ThemeFile(string) (fs.File, error)
	}); ok {
		return t.ThemeFile(path)
	}
	return p.Input.WorkspaceFile(path)
}

func (p *progressInput) AssetFiles(kind, id string) []string {
	if a, ok := p.Input.(interface {
		AssetFiles(kind, id string) []string
	}); ok {
		return a.AssetFiles(kind, id)
	}
	return nil
}

var summaryRE = regexp.MustCompile(`^Built (\d+) pages and (\d+) files into `)

// BuildWebsite is Build for the app: cancelled by CancelBuild, and it reports
// progress as build:progress events.
func (s *Session) BuildWebsite(o BuildOptions) (r0 BuildResult, err error) {
	defer s.logFail("BuildWebsite", &err)
	root, _ := s.buildFolder()
	logApp(slog.LevelInfo, "export started", "out", relPath(root, absOut(root, o.Out)), "portable", o.Portable)
	res, err := s.Build(context.Background(), o, func(done, total int) {
		s.emit(EventBuildProgress, BuildProgress{Done: done, Total: total})
	})
	switch {
	case err != nil:
		// The service logs the error the UI gets.
	case res.Cancelled:
		logApp(slog.LevelInfo, "export cancelled", "pages", res.Pages)
	default:
		logApp(slog.LevelInfo, "export finished", "pages", res.Pages, "files", res.Files, "ms", res.Millis,
			"out", relPath(root, res.Out), "warnings", len(res.Warnings))
	}
	return res, err
}

// Build builds the open folder like `zenmd build` and returns the result.
// Errors are the CLI's. After CancelBuild, when ctx ends (or a switch to
// another folder) the pages not yet rendered are left out, the rest of the
// site is written as for any build (so the marker is there and the folder can
// be built again), and the result has Cancelled set; the "cancelled" warnings
// of the left-out pages are not listed. progress, when set, is called after
// each page. One build runs at a time.
func (s *Session) Build(ctx context.Context, o BuildOptions, progress func(done, total int)) (BuildResult, error) {
	return s.build(ctx, o, progress, true)
}

// build is Build; a preview (remember false) leaves the folder's remembered options and last output alone.
func (s *Session) build(ctx context.Context, o BuildOptions, progress func(done, total int), remember bool) (BuildResult, error) {
	root, err := s.buildFolder()
	if err != nil {
		return BuildResult{}, err
	}
	run := &runningBuild{ctx: ctx}
	s.buildMu.Lock()
	if s.building != nil {
		s.buildMu.Unlock()
		return BuildResult{}, errBuildRunning
	}
	s.building = run
	s.buildMu.Unlock()
	defer func() {
		s.buildMu.Lock()
		s.building = nil
		s.buildMu.Unlock()
	}()

	prev, _ := s.readBuildFile(root)
	if o.Out != "" {
		o.Out = absOut(root, o.Out)
	}
	if remember {
		s.writeBuildFile(root, buildFile{BuildOptions: o, Last: prev.Last})
	}

	var pi *progressInput
	env := SiteEnv{GlobalPath: s.globalPath, Runtime: s.runtime, Registry: s.base, Layouts: s.lbase, Dialects: s.dbase, Version: s.version, Wrap: func(in site.Input) site.Input {
		pi = &progressInput{Input: in, s: s, root: root, run: run, progress: progress}
		return pi
	}}
	var stdout, stderr bytes.Buffer
	start := time.Now()
	err = WriteSite(env, SiteOptions{Dir: root, Out: o.Out, Portable: o.Portable, Hosted: !o.Portable, Drafts: o.Drafts, NoDrafts: !o.Drafts, Clean: o.Clean, NoPrint: !o.Print, Scheme: o.Scheme, Lini: o.Lini, ThemeForm: o.Theme}, &stdout, &stderr)
	if err != nil {
		return BuildResult{}, err
	}

	res := BuildResult{Out: o.Out, Millis: time.Since(start).Milliseconds(), Cancelled: run.stopped(), Warnings: []BuildWarning{}}
	if res.Out == "" {
		bc, _, _ := config.Load(s.globalPath, root).Build()
		res.Out = absOut(root, bc.Out)
	}
	if m := summaryRE.FindStringSubmatch(stdout.String()); m != nil {
		res.Pages, _ = strconv.Atoi(m[1])
		res.Files, _ = strconv.Atoi(m[2])
	}
	var pages []string
	if pi != nil {
		pages = pi.pages
	}
	for _, line := range strings.Split(stderr.String(), "\n") {
		if line == "" {
			continue
		}
		w := splitWarning(line, pages)
		if w.Message == errBuildCancelled.Error() {
			continue
		}
		res.Warnings = append(res.Warnings, w)
	}
	if remember {
		s.writeBuildFile(root, buildFile{BuildOptions: o, Last: res.Out})
	}
	return res, nil
}

// splitWarning turns a CLI warning line ("page.md: message" or "site: message")
// into a BuildWarning, matching the page against the folder's pages.
func splitWarning(line string, pages []string) BuildWarning {
	if m, ok := strings.CutPrefix(line, "site: "); ok {
		return BuildWarning{Message: m}
	}
	best := ""
	for _, p := range pages {
		if len(p) > len(best) && strings.HasPrefix(line, p+": ") {
			best = p
		}
	}
	if best == "" {
		return BuildWarning{Message: line}
	}
	return BuildWarning{Path: best, Message: strings.TrimPrefix(line, best+": ")}
}

// CancelBuild stops the running build after the current page; idle, it does nothing.
func (s *Session) CancelBuild() {
	s.buildMu.Lock()
	run := s.building
	s.buildMu.Unlock()
	if run != nil {
		run.cancelled.Store(true)
	}
}

// SaveBuildDefaults writes out, portable and drafts (and the scheme, when it is not auto or the folder already has
// one) into the export: section of the folder's .zenmd.yml (clean and print are per run). Without confirm it only
// returns the preview text; with it, it edits the YAML tree, so comments and other keys stay, and writes the file
// atomically. It returns the same text either way. The editing is config.SaveExportKeys, which `zenmd export
// --save-defaults` calls too.
func (s *Session) SaveBuildDefaults(o BuildOptions, confirm bool) (r0 string, err error) {
	defer s.logFail("SaveBuildDefaults", &err)
	if err := s.writable(); err != nil {
		return "", err
	}
	root, err := s.buildFolder()
	if err != nil {
		return "", err
	}
	if o.Scheme != "" && !config.ValidScheme(o.Scheme) {
		return "", errors.New("the theme must be auto, light or dark")
	}
	if o.Lini != "" && !config.ValidLini(o.Lini) {
		return "", errors.New("lini must be auto, static or browser")
	}
	keys := []config.ExportKey{
		config.StrKey("out", config.SiteOutValue(root, o.Out)),
		config.BoolKey("portable", o.Portable),
		config.BoolKey("drafts", o.Drafts),
	}
	// A scheme of auto is the default: it is only written over a scheme the folder already has.
	if bc, _, err := config.Load("", root).Build(); o.Scheme != "" && (o.Scheme != "auto" || err == nil && bc.Scheme != "") {
		keys = append(keys, config.StrKey("theme.scheme", o.Scheme))
	}
	// Likewise the Lini choice: written when the form has one and it is not the default, or the folder has a value.
	if bc, _, err := config.Load("", root).Build(); o.Lini != "" && (o.Lini != "auto" || err == nil && bc.Lini != "") {
		keys = append(keys, config.StrKey("lini", o.Lini))
	}
	// The Theme part: a key is written when the form has a value or the folder had one.
	if o.Theme != nil {
		if err := o.Theme.check(); err != nil {
			return "", err
		}
		had, _ := config.Load("", root).Theme()
		keys = append(keys, o.Theme.keys(had)...)
	}
	return config.SaveExportKeys(root, keys, "Nothing to change: .zenmd.yml already has these export defaults.", confirm)
}

// PDFOptions are what the PDF form shows and the export uses.
type PDFOptions struct {
	Out    string `json:"out"` // absolute from PDFDefaults; the form may send a path relative to the folder
	Drafts bool   `json:"drafts"`
	Cover  bool   `json:"cover"` // the cover sheet and the table of contents
	Open   bool   `json:"open"`  // open the file when done
	// The page setup (engine/pagesetup): the paper, the margins, and the header and footer text.
	PageSize string `json:"pageSize"` // auto, a4, a5, letter or legal
	Margins  string `json:"margins"`  // one to four lengths, such as 0.5in
	Header   string `json:"header"`
	Footer   string `json:"footer"`
}

// PDFRun is a PDF export or preview of the form: the options, and whether it
// is only the page that was open and the pages under it.
type PDFRun struct {
	PDFOptions
	Section bool `json:"section"`
}

// PDFDefaults returns the form's starting values for the open folder: the
// export.pdf section of the config files, over the defaults.
func (s *Session) PDFDefaults() (r0 PDFOptions, err error) {
	defer s.logFail("PDFDefaults", &err)
	root, cfgRoot, err := s.pdfFolder()
	if err != nil {
		return PDFOptions{}, err
	}
	p, err := config.Load(s.globalPath, cfgRoot).PDF()
	if err != nil {
		return PDFOptions{}, err
	}
	out, err := config.ResolvePDFOut(root, p.Out)
	if err != nil {
		return PDFOptions{}, err
	}
	o := PDFOptions{Out: out, Drafts: p.Drafts, Cover: p.CoverOn(), Open: p.OpenOn(), PageSize: p.PageSize, Margins: p.Margins, Header: p.Header, Footer: p.Footer}
	if o.PageSize == "" {
		o.PageSize = "auto"
	}
	if o.Margins == "" {
		o.Margins = pagesetup.DefaultMargins
	}
	return o, nil
}

// SavePDFDefaults writes the options into export.pdf of the folder's
// .zenmd.yml, as SaveBuildDefaults does for the website: the rest of export:
// and the file's comments stay. Without confirm it only returns the preview.
func (s *Session) SavePDFDefaults(o PDFOptions, confirm bool) (r0 string, err error) {
	defer s.logFail("SavePDFDefaults", &err)
	if err := s.writable(); err != nil {
		return "", err
	}
	root, err := s.buildFolder()
	if err != nil {
		return "", err
	}
	out, err := config.PDFOutValue(root, o.Out)
	if err != nil {
		return "", err
	}
	// A page setup that cannot be used is not saved.
	if _, err := pagesetup.Parse(o.PageSize, o.Margins, o.Header, o.Footer); err != nil {
		return "", err
	}
	keys := []config.ExportKey{
		config.StrKey("pdf.out", out),
		config.BoolKey("pdf.drafts", o.Drafts),
		config.BoolKey("pdf.cover", o.Cover),
		config.BoolKey("pdf.open", o.Open),
	}
	// Like the Lini choice: a page setup key is written when it is not the default, or the folder has a value.
	had, _ := config.Load("", root).PDF()
	for _, k := range []struct{ key, val, def, was string }{
		{"pdf.page-size", o.PageSize, "auto", had.PageSize}, {"pdf.margins", o.Margins, pagesetup.DefaultMargins, had.Margins},
		{"pdf.header", o.Header, "", had.Header}, {"pdf.footer", o.Footer, "", had.Footer},
	} {
		if k.val != "" && k.val != k.def || k.was != "" {
			keys = append(keys, config.StrKey(k.key, k.val))
		}
	}
	return config.SaveExportKeys(root, keys, "Nothing to change: .zenmd.yml already has these PDF defaults.", confirm)
}

// BuiltSite checks that out is the output of the last build of the open
// folder, has its marker and an index.html (a regular file), and returns the
// index.html path.
func (s *Session) BuiltSite(out string) (string, error) {
	root, err := s.buildFolder()
	if err != nil {
		return "", err
	}
	f, ok := s.readBuildFile(root)
	if !ok || f.Last == "" || out == "" || filepath.Clean(out) != filepath.Clean(f.Last) {
		return "", errors.New("that is not the output of the last build of this folder")
	}
	for _, name := range []string{".zen-build", "index.html"} {
		fi, err := os.Lstat(filepath.Join(out, name))
		if err != nil || !fi.Mode().IsRegular() {
			return "", fmt.Errorf("%s is not a built website (no %s)", out, name)
		}
	}
	return filepath.Join(out, "index.html"), nil
}
