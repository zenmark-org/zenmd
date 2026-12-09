package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `export site` is `build`: the same Build value for the same arguments, and
// `build` keeps working (app/export behaviour 9).
func TestExportSiteIsBuild(t *testing.T) {
	h := home(t)
	ws := filepath.Join(h, "ws")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{},
		{"ws"},
		{"ws", "-o", "out", "--hosted", "--drafts", "--clean", "--no-print"},
		{"--portable", "--out=site", "ws"},
	} {
		old := run(t, h, nil, append([]string{"build"}, args...)...)
		now := run(t, h, nil, append([]string{"export", "site"}, args...)...)
		if !old.built || !now.built || old.code != 0 || now.code != 0 || old.b != now.b {
			t.Errorf("%v: build %+v, export site %+v", args, old, now)
		}
		if old.stdout != now.stdout || old.stderr != now.stderr {
			t.Errorf("%v: output differs: %q/%q vs %q/%q", args, old.stdout, old.stderr, now.stdout, now.stderr)
		}
		if old.stderr != "a.md: a warning\n" { // no notice for the alias
			t.Errorf("%v: stderr %q", args, old.stderr)
		}
	}
	// The same usage errors.
	for _, a := range [][]string{{"export", "site", "-o"}, {"export", "site", "--nope"}, {"export", "site", "a", "b"}, {"export", "site", "--portable", "--hosted"}} {
		r := run(t, h, nil, a...)
		if r.code != 2 || r.built {
			t.Errorf("%v: %+v", a, r)
		}
	}
}

func TestHelpListsExport(t *testing.T) {
	for _, args := range [][]string{{"help"}, {"--help"}} {
		r := run(t, "/", nil, args...)
		for _, want := range []string{"zenmd export site", "zenmd export pdf", "zenmd build", "same as export site"} {
			if !strings.Contains(r.stdout, want) {
				t.Errorf("%v: help lacks %q:\n%s", args, want, r.stdout)
			}
		}
	}
	// `export --help` shows it too.
	if r := run(t, "/", nil, "export", "--help"); r.code != 0 || !strings.Contains(r.stdout, "export pdf") {
		t.Errorf("export --help: %+v", r)
	}
}

// pdfSetup makes a folder "My Docs" with a page in a fake home.
func pdfSetup(t *testing.T) (h, dir string) {
	t.Helper()
	h = home(t)
	dir = filepath.Join(h, "My Docs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# Hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return h, dir
}

// The output path rules of `export pdf` (behaviour 10).
func TestExportPDFOut(t *testing.T) {
	h, dir := pdfSetup(t)
	want := func(r result, out string) {
		t.Helper()
		if r.code != 0 || !r.pdfd || r.built || r.launched || r.p.Dir != dir || r.p.Out != out {
			t.Fatalf("got %+v (code %d, stderr %q), want Dir %q Out %q", r.p, r.code, r.stderr, dir, out)
		}
		if !strings.Contains(r.stdout, "Wrote "+out+" (2 pages)") {
			t.Errorf("stdout %q", r.stdout)
		}
	}
	// Default: <folder>/exports/pdf/<folder name>.pdf, for a relative folder and from inside it.
	want(run(t, h, nil, "export", "pdf", "My Docs"), filepath.Join(dir, "exports", "pdf", "My Docs.pdf"))
	want(run(t, dir, nil, "export", "pdf"), filepath.Join(dir, "exports", "pdf", "My Docs.pdf"))
	want(run(t, h, nil, "export", "pdf", dir), filepath.Join(dir, "exports", "pdf", "My Docs.pdf"))
	// A relative -o is relative to the current folder, not the exported one.
	want(run(t, h, nil, "export", "pdf", "My Docs", "-o", "out.pdf"), filepath.Join(h, "out.pdf"))
	want(run(t, h, nil, "export", "pdf", "My Docs", "--out", "out.pdf"), filepath.Join(h, "out.pdf"))
	want(run(t, h, nil, "export", "pdf", "My Docs", "--out=out.pdf"), filepath.Join(h, "out.pdf"))
	// An absolute -o as it is; a missing .pdf is added (any case is kept).
	want(run(t, h, nil, "export", "pdf", "My Docs", "-o", filepath.Join(h, "x", "..", "abs.pdf")), filepath.Join(h, "abs.pdf"))
	want(run(t, h, nil, "export", "pdf", "My Docs", "-o", "guide"), filepath.Join(h, "guide.pdf"))
	want(run(t, h, nil, "export", "pdf", "My Docs", "-o", "Guide.PDF"), filepath.Join(h, "Guide.PDF"))
	want(run(t, h, nil, "export", "pdf", "My Docs", "-o", "v1.2"), filepath.Join(h, "v1.2.pdf"))
}

func TestExportErrors(t *testing.T) {
	h, dir := pdfSetup(t)
	oneLine := func(r result, code int, contains string) {
		t.Helper()
		if r.code != code || r.pdfd || r.built || r.launched || r.stdout != "" {
			t.Fatalf("%+v", r)
		}
		if code == 1 {
			if strings.Count(r.stderr, "\n") != 1 || !strings.HasPrefix(r.stderr, "zenmd: ") || !strings.Contains(r.stderr, contains) {
				t.Errorf("stderr %q, want one line with %q", r.stderr, contains)
			}
		} else if !strings.Contains(r.stderr, usageHint) || !strings.Contains(r.stderr, contains) {
			t.Errorf("stderr %q, want the hint and %q", r.stderr, contains)
		}
	}
	// Usage errors: exit 2 with the usage.
	oneLine(run(t, h, nil, "export"), 2, "export")
	oneLine(run(t, h, nil, "export", "epub"), 2, "epub")
	oneLine(run(t, h, nil, "export", "pdf", "-o"), 2, "-o")
	oneLine(run(t, h, nil, "export", "pdf", "--nope"), 2, "--nope")
	oneLine(run(t, h, nil, "export", "pdf", "a", "b"), 2, "more than one")
	oneLine(run(t, h, nil, "export", "pdf", "-o", ""), 2, "-o")
	// Failures: exit 1, one line.
	oneLine(run(t, h, nil, "export", "pdf", "missing"), 1, "missing")
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("# a"), 0o644); err != nil {
		t.Fatal(err)
	}
	oneLine(run(t, h, nil, "export", "pdf", filepath.Join(dir, "a.md")), 1, "takes a folder")
	oneLine(run(t, h, nil, "export", "pdf", "My Docs", "-o", filepath.Join(h, "nosuch", "x.pdf")), 1, "nosuch")
	oneLine(run(t, h, nil, "export", "pdf", "My Docs", "-o", dir), 1, "folder") // -o is a folder: no file inside it
	oneLine(run(t, h, nil, "export", "pdf", "My Docs", "-o", "My Docs"), 1, "folder")
	// The exporter's own errors come out as one line each and exit 1.
	for _, msg := range []string{"export pdf needs macOS", "export pdf needs a logged-in macOS session", "the page layout did not finish in 30 s", "no pages in " + dir} {
		pdfErr = errors.New(msg)
		r := run(t, h, nil, "export", "pdf", "My Docs")
		pdfErr = nil
		if r.code != 1 || !r.pdfd || !strings.HasSuffix(r.stderr, "zenmd: "+msg+"\n") || strings.Count(r.stderr, "\n") != 1 {
			t.Errorf("%q: %+v", msg, r)
		}
	}
	// No exporter wired: a plain error, not a crash.
	var out, errOut strings.Builder
	if code := Run([]string{"export", "pdf", "My Docs"}, h, &out, &errOut, func(Launch) error { return nil }, nil, nil, nil); code != 1 || !strings.Contains(errOut.String(), "export") {
		t.Errorf("nil exporter: %d %q", code, errOut.String())
	}
}

// The default file name comes from the folder name without path separators (security table).
func TestPDFNameSanitised(t *testing.T) {
	for in, want := range map[string]string{
		"My Docs":   "My Docs.pdf",
		"a/b":       "a-b.pdf",
		`a\b`:       "a-b.pdf",
		"a/../b":    "a-..-b.pdf",
		"..":        "export.pdf",
		".":         "export.pdf",
		"":          "export.pdf",
		"/":         "export.pdf",
		"tab\there": "tab-here.pdf",
		"nl\nx":     "nl-x.pdf",
		".hidden":   "hidden.pdf",
		"v1.2":      "v1.2.pdf",
		"Notes ✓":   "Notes ✓.pdf",
	} {
		got := PDFName(in)
		if got != want {
			t.Errorf("PDFName(%q) = %q, want %q", in, got, want)
		}
		if strings.ContainsAny(got, "/\\") || got == ".pdf" || got == "...pdf" {
			t.Errorf("PDFName(%q) = %q is unsafe", in, got)
		}
	}
	// The default output of a folder is exports/pdf inside it, named after it.
	if got := DefaultPDFOut(filepath.Join("/x", "My Docs")); got != filepath.Join("/x", "My Docs", "exports", "pdf", "My Docs.pdf") {
		t.Errorf("DefaultPDFOut = %q", got)
	}
	if got := DefaultPDFOut("/"); got != "/exports/pdf/export.pdf" {
		t.Errorf("DefaultPDFOut(/) = %q", got)
	}
}

// The CLI follows the build: export site needs the export feature, export pdf
// needs export and print; without them it says so and exits 2 (kit/shell-features 9).
func TestExportNeedsFeature(t *testing.T) {
	h, _ := pdfSetup(t)
	t.Cleanup(func() { buildInfo = nil })
	with := func(features ...string) {
		SetBuildInfo(func() BuildInfo { return BuildInfo{App: "demo", Features: features, Theme: "default"} })
	}
	for _, c := range []struct {
		features []string
		args     []string
		missing  string // "" = allowed
	}{
		{nil, []string{"export", "site"}, "export"},
		{nil, []string{"build"}, "export"}, // build is export site
		{nil, []string{"export", "pdf", "My Docs"}, "export"},
		{[]string{"reader", "print"}, []string{"export", "site"}, "export"},
		{[]string{"reader", "export"}, []string{"export", "pdf", "My Docs"}, "print"},
		{[]string{"reader", "print"}, []string{"export", "pdf", "My Docs"}, "export"},
		{[]string{"reader", "export"}, []string{"export", "site"}, ""},
		{[]string{"reader", "export"}, []string{"build"}, ""},
		{[]string{"reader", "print", "export"}, []string{"export", "pdf", "My Docs"}, ""},
	} {
		with(c.features...)
		r := run(t, h, nil, c.args...)
		if c.missing == "" {
			if r.code != 0 || !(r.built || r.pdfd) {
				t.Errorf("%v with %v: %+v", c.args, c.features, r)
			}
			continue
		}
		if r.code != 2 || r.built || r.pdfd || r.launched || r.stdout != "" || !strings.Contains(r.stderr, "this app is built without "+c.missing) {
			t.Errorf("%v with %v: %+v", c.args, c.features, r)
		}
	}
	// A build that does not say what it is made of allows everything, and other commands are untouched.
	buildInfo = nil
	if r := run(t, h, nil, "export", "site"); r.code != 0 || !r.built {
		t.Errorf("no build info: %+v", r)
	}
	with()
	if r := run(t, h, nil, "version"); r.code != 0 {
		t.Errorf("version in a bare build: %+v", r)
	}
	if r := run(t, h, nil, "My Docs"); r.code != 0 || !r.launched {
		t.Errorf("opening a folder in a bare build: %+v", r)
	}
}

// The help names the new default outputs.
func TestExportHelpDefaults(t *testing.T) {
	r := run(t, t.TempDir(), nil, "--help")
	for _, want := range []string{"default: exports/html in the folder", "exports/pdf/<folder name>.pdf"} {
		// A help line wraps at 80 columns, so a phrase may break across two lines.
		if !strings.Contains(squash(r.stdout), want) {
			t.Errorf("help lacks %q", want)
		}
	}
	if strings.Contains(r.stdout, "_site") {
		t.Error("help still names _site")
	}
}

// export.pdf in .zenmd.yml gives the defaults; the flags win (ui/export-pdf-settings, behaviour 4).
func TestExportPDFConfigAndFlags(t *testing.T) {
	h, dir := pdfSetup(t)
	cfg := "version: 1\nexport:\n  pdf:\n    out: pdf/guide.pdf\n    drafts: true\n    cover: false\n"
	if err := os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	r := run(t, h, nil, "export", "pdf", "My Docs")
	if r.code != 0 || r.p.Out != filepath.Join(dir, "pdf", "guide.pdf") || !r.p.Drafts || !r.p.NoCover || !r.p.MakeDir {
		t.Fatalf("config defaults: %+v %q", r.p, r.stderr)
	}
	// -o wins over export.pdf.out, and is not made for the user.
	r = run(t, h, nil, "export", "pdf", "My Docs", "-o", "mine.pdf")
	if r.code != 0 || r.p.Out != filepath.Join(h, "mine.pdf") || r.p.MakeDir {
		t.Fatalf("-o: %+v %q", r.p, r.stderr)
	}
	r = run(t, h, nil, "export", "pdf", "My Docs", "--section", "docs/a.md")
	if r.code != 0 || r.p.Section != "docs/a.md" {
		t.Fatalf("--section: %+v %q", r.p, r.stderr)
	}
	r = run(t, h, nil, "export", "pdf", "My Docs", "--section=docs/b.md")
	if r.code != 0 || r.p.Section != "docs/b.md" {
		t.Fatalf("--section=: %+v %q", r.p, r.stderr)
	}
	// Without a config: cover on, drafts off, the flags set them.
	other := filepath.Join(h, "Plain")
	write(t, filepath.Join(other, "README.md"))
	r = run(t, h, nil, "export", "pdf", "Plain")
	if r.code != 0 || r.p.Drafts || r.p.NoCover || r.p.Section != "" {
		t.Fatalf("plain: %+v", r.p)
	}
	r = run(t, h, nil, "export", "pdf", "Plain", "--drafts", "--no-cover")
	if r.code != 0 || !r.p.Drafts || !r.p.NoCover {
		t.Fatalf("flags: %+v %q", r.p, r.stderr)
	}
	// --section needs a page; a config out that leaves the folder is refused.
	if r := run(t, h, nil, "export", "pdf", "Plain", "--section"); r.code != 2 || !strings.Contains(r.stderr, "--section") {
		t.Errorf("--section alone: %+v", r)
	}
	if err := os.WriteFile(filepath.Join(other, ".zenmd.yml"), []byte("export:\n  pdf:\n    out: ../x.pdf\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := run(t, h, nil, "export", "pdf", "Plain"); r.code != 1 || r.pdfd || !strings.Contains(r.stderr, "export.pdf.out") {
		t.Errorf("escaping out: %+v", r)
	}
	if !strings.Contains(run(t, h, nil, "help").stdout, "--no-cover") {
		t.Error("the help lists --no-cover")
	}
}

// --lini auto|static|browser reaches the build, and a value other than those three is a usage error that names them.
func TestLiniFlag(t *testing.T) {
	h, dir := pdfSetup(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--lini", "static"}, "static"},
		{[]string{"--lini=browser"}, "browser"},
		{[]string{"--lini", "auto"}, "auto"},
		{nil, ""}, // left to export.lini (auto without it)
	} {
		for _, cmd := range [][]string{{"export", "site"}, {"build"}} {
			r := run(t, h, nil, append(append(append([]string{}, cmd...), "My Docs"), c.args...)...)
			if r.code != 0 || !r.built || r.b.Lini != c.want {
				t.Errorf("%v %v: Lini %q, want %q (%+v)", cmd, c.args, r.b.Lini, c.want, r)
			}
		}
	}
	// --save-defaults writes it as export.lini, like the other options, and only when given.
	yml := filepath.Join(dir, ".zenmd.yml")
	r := run(t, h, nil, "export", "site", "My Docs", "--lini", "static", "--save-defaults", "--dry-run")
	if r.code != 0 || r.built || !strings.Contains(r.stdout, "export.lini: static") {
		t.Fatalf("dry run: %+v", r)
	}
	if _, err := os.Stat(yml); err == nil {
		t.Error("the dry run wrote .zenmd.yml")
	}
	r = run(t, h, nil, "export", "site", "My Docs", "--lini", "browser", "--save-defaults")
	if r.code != 0 || !r.built || r.b.Lini != "browser" || !strings.Contains(readFile(t, yml), "lini: browser") {
		t.Errorf("save: %+v\n%s", r, readFile(t, yml))
	}
	r = run(t, h, nil, "export", "site", "My Docs", "--drafts", "--save-defaults")
	if r.code != 0 || !strings.Contains(readFile(t, yml), "lini: browser") {
		t.Errorf("another option leaves lini alone: %+v", r)
	}
	// The help lists the choices.
	if r := run(t, h, nil, "export", "site", "--help"); !strings.Contains(r.stdout, "--lini auto|static|browser") {
		t.Errorf("help:\n%s", r.stdout)
	}
}

func TestLiniBadValue(t *testing.T) {
	h, _ := pdfSetup(t)
	for _, args := range [][]string{{"--lini", "svg"}, {"--lini=Static"}, {"--lini", ""}, {"--lini"}} {
		r := run(t, h, nil, append([]string{"export", "site", "My Docs"}, args...)...)
		if r.code != 2 || r.built {
			t.Errorf("%v: %+v", args, r)
		}
		if !strings.Contains(r.stderr, "--lini") {
			t.Errorf("%v: the message does not name the option: %q", args, r.stderr)
		}
	}
	r := run(t, h, nil, "export", "site", "My Docs", "--lini", "svg")
	if !strings.Contains(r.stderr, "auto, static or browser") {
		t.Errorf("the message does not name the three: %q", r.stderr)
	}
	// The PDF export has no such option.
	if r := run(t, h, nil, "export", "pdf", "My Docs", "--lini", "static"); r.code != 2 {
		t.Errorf("export pdf --lini: %+v", r)
	}
}

// The page setup flags reach the exporter, parsed: a flag wins over the folder's .zenmd.yml, which wins over config.yml.
func TestPDFSetupPrecedence(t *testing.T) {
	h, dir := pdfSetup(t)
	do := func(args ...string) ExportPDF {
		t.Helper()
		r := run(t, h, nil, append([]string{"export", "pdf", "My Docs"}, args...)...)
		if r.code != 0 || !r.pdfd {
			t.Fatalf("%v: %+v", args, r)
		}
		return r.p
	}
	if p := do(); !p.Setup.Default() || p.Setup.Paper != "auto" || p.Setup.Margins != [4]float64{36, 36, 36, 36} {
		t.Fatalf("defaults: %+v", p.Setup)
	}
	p := do("--page-size", "a4", "--margins", "20mm 10mm", "--header", "{title}", "--footer=Page {page} of {pages}")
	if p.Setup.Paper != "a4" || p.Setup.Width != 595 || !near(p.Setup.Margins[0], 56.69) || !near(p.Setup.Margins[1], 28.35) ||
		p.Setup.Header != "{title}" || p.Setup.Footer != "Page {page} of {pages}" {
		t.Fatalf("flags: %+v", p.Setup)
	}
	// An option set only in config.yml, then overridden in .zenmd.yml, then by a flag.
	writeGlobal(t, "export:\n  pdf:\n    page-size: legal\n    margins: 15mm\n    footer: Global {page}\n")
	if p := do(); p.Setup.Paper != "legal" || !near(p.Setup.Margins[3], 42.52) || p.Setup.Footer != "Global {page}" {
		t.Fatalf("config.yml: %+v", p.Setup)
	}
	writeFile(t, filepath.Join(dir, ".zenmd.yml"), "version: 1\nexport:\n  pdf:\n    page-size: a5\n    header: Folder\n")
	if p := do(); p.Setup.Paper != "a5" || p.Setup.Header != "Folder" || p.Setup.Footer != "Global {page}" || !near(p.Setup.Margins[0], 42.52) {
		t.Fatalf(".zenmd.yml over config.yml: %+v", p.Setup)
	}
	if p := do("--page-size", "letter", "--header", ""); p.Setup.Paper != "letter" || p.Setup.Header != "" {
		t.Fatalf("flags over both (an empty --header turns the header off): %+v", p.Setup)
	}
}

func near(a, b float64) bool { return a-b < 0.01 && b-a < 0.01 }

// A wrong page setup is a usage error before any work: exit 2, naming the flag, or the key when it came from a config.
func TestPDFSetupErrors(t *testing.T) {
	h, dir := pdfSetup(t)
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"--page-size", "tabloid"}, "--page-size"},
		{[]string{"--margins", "20"}, "--margins"},
		{[]string{"--margins", "1in 2in 3in 4in 5in"}, "--margins"},
		{[]string{"--margins", "5in"}, "--margins"},
		{[]string{"--header", "{nope}"}, "--header"},
		{[]string{"--footer", "{title"}, "--footer"},
		{[]string{"--header", strings.Repeat("x", 201)}, "--header"},
		{[]string{"--margins", "5mm", "--header", "h"}, "--header"},
		{[]string{"--margins", "20mm 20mm 5mm", "--footer", "f"}, "--footer"},
	} {
		r := run(t, h, nil, append([]string{"export", "pdf", "My Docs"}, c.args...)...)
		if r.code != 2 || r.pdfd || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%v: %+v", c.args, r)
		}
	}
	// Without a value.
	for _, f := range []string{"--page-size", "--margins"} {
		if r := run(t, h, nil, "export", "pdf", "My Docs", f); r.code != 2 || r.pdfd {
			t.Errorf("%s alone: %+v", f, r)
		}
	}
	// From a config file the error names the key.
	// A value that is not text is a config error (exit 1, like the other keys of the wrong type); a wrong text is a usage error.
	for _, c := range []struct {
		yml, want string
		code      int
	}{
		{"export:\n  pdf:\n    page-size: tabloid\n", "export.pdf.page-size", 2},
		{"export:\n  pdf:\n    margins: 12\n", "export.pdf.margins", 1},
		{"export:\n  pdf:\n    margins: 1in\n    header: \"{x}\"\n", "export.pdf.header", 2},
		{"export:\n  pdf:\n    footer: [a]\n", "export.pdf.footer", 1},
	} {
		writeFile(t, filepath.Join(dir, ".zenmd.yml"), "version: 1\n"+c.yml)
		if r := run(t, h, nil, "export", "pdf", "My Docs"); r.code != c.code || r.pdfd || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%q: %+v", c.yml, r)
		}
		// A flag that replaces the bad key makes the run valid, but --save-defaults would not hide it: not tested here.
	}
}

// --save-defaults writes the new options like the others; --dry-run shows them.
func TestPDFSaveDefaultsPageSetup(t *testing.T) {
	h, dir := pdfSetup(t)
	yml := filepath.Join(dir, ".zenmd.yml")
	writeFile(t, yml, original)
	args := []string{"export", "pdf", "My Docs", "--page-size", "a4", "--margins", "2cm", "--header", "{title}", "--footer", "{page} / {pages}"}
	r := run(t, h, nil, append(args, "--save-defaults", "--dry-run")...)
	if r.code != 0 || r.pdfd || readFile(t, yml) != original {
		t.Fatalf("dry run: %+v", r)
	}
	for _, want := range []string{"export.pdf.page-size: a4", "export.pdf.margins: 2cm", "export.pdf.header: {title}", "export.pdf.footer: {page} / {pages}"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("dry run lacks %q:\n%s", want, r.stdout)
		}
	}
	r = run(t, h, nil, append(args, "--save-defaults")...)
	if r.code != 0 || !r.pdfd || r.p.Setup.Paper != "a4" {
		t.Fatalf("save: %+v", r)
	}
	got := readFile(t, yml)
	for _, keep := range []string{"# mine", "# site", "page-size: a4", "margins: 2cm", "header:", "footer:"} {
		if !strings.Contains(got, keep) {
			t.Errorf("lacks %q:\n%s", keep, got)
		}
	}
	// What was written is read back.
	again := run(t, h, nil, "export", "pdf", "My Docs")
	if again.code != 0 || again.p.Setup.Paper != "a4" || again.p.Setup.Header != "{title}" || again.p.Setup.Footer != "{page} / {pages}" || !near(again.p.Setup.Margins[0], 56.69) {
		t.Errorf("round trip: %+v", again)
	}
	// Only the flags given are saved; an invalid one saves nothing and exports nothing.
	writeFile(t, yml, original)
	r = run(t, h, nil, "export", "pdf", "My Docs", "--page-size", "letter", "--save-defaults")
	if after := readFile(t, yml); r.code != 0 || !strings.Contains(after, "page-size: letter") || strings.Contains(after, "margins") || strings.Contains(after, "header") {
		t.Errorf("only the flags given:\n%s", after)
	}
	writeFile(t, yml, original)
	if r = run(t, h, nil, "export", "pdf", "My Docs", "--margins", "9", "--save-defaults"); r.code != 2 || r.pdfd || readFile(t, yml) != original {
		t.Errorf("invalid: %+v", r)
	}
}
