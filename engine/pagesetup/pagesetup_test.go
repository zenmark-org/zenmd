package pagesetup

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func near(a, b float64) bool { return math.Abs(a-b) < 0.01 }

// Paper names and their sizes in points; auto is 0 by 0; portrait always.
func TestPaper(t *testing.T) {
	for _, c := range []struct {
		name string
		w, h float64
	}{{"auto", 0, 0}, {"", 0, 0}, {"a4", 595, 842}, {"A5", 420, 595}, {"letter", 612, 792}, {"Legal", 612, 1008}} {
		s, err := Parse(c.name, "", "", "")
		if err != nil || s.Width != c.w || s.Height != c.h {
			t.Errorf("%q: %+v %v", c.name, s, err)
		}
		if s.Width > s.Height {
			t.Errorf("%q is landscape", c.name)
		}
	}
	if s, _ := Parse("", "", "", ""); s.Paper != "auto" || !s.Default() {
		t.Errorf("default: %+v", s)
	}
	_, err := Parse("tabloid", "", "", "")
	if err == nil || !strings.Contains(err.Error(), "page-size") || !strings.Contains(err.Error(), "a4") {
		t.Errorf("unknown paper: %v", err)
	}
}

// One to four lengths as in CSS, units mm cm in pt, a bare number is an error, margins are bounded.
func TestMargins(t *testing.T) {
	if p, err := ParseLength("20mm"); err != nil || !near(p, 56.69) {
		t.Errorf("20mm = %v %v", p, err)
	}
	for in, want := range map[string]float64{"1in": 72, "2.54cm": 72, "36pt": 36, "0mm": 0, "0.5in": 36, " 10pt ": 10} {
		if p, err := ParseLength(in); err != nil || !near(p, want) {
			t.Errorf("%q = %v %v", in, p, err)
		}
	}
	for _, bad := range []string{"", "20", "0", "mm", "-5mm", "1em", "1..5in", "NaNmm", "Infpt", "1e400pt", "10 mm", "1mm2"} {
		if _, err := ParseLength(bad); err == nil {
			t.Errorf("%q should be an error", bad)
		}
	}
	for _, c := range []struct {
		in   string
		want [4]float64 // top right bottom left
	}{
		{"", [4]float64{36, 36, 36, 36}},
		{"10pt", [4]float64{10, 10, 10, 10}},
		{"10pt 20pt", [4]float64{10, 20, 10, 20}},
		{"10pt 20pt 30pt", [4]float64{10, 20, 30, 20}},
		{"10pt 20pt 30pt 40pt", [4]float64{10, 20, 30, 40}},
		{"0mm", [4]float64{0, 0, 0, 0}},
	} {
		s, err := Parse("a4", c.in, "", "")
		if err != nil || s.Margins != c.want {
			t.Errorf("%q: %v %v", c.in, s.Margins, err)
		}
	}
	if s, _ := Parse("", "0.5in", "", ""); !s.Default() {
		t.Error("0.5in is today's margin: the default")
	}
	if s, _ := Parse("", "1in", "", ""); s.Default() {
		t.Error("1in is not the default")
	}
	if s, _ := Parse("a4", "", "", ""); s.Default() {
		t.Error("a4 is not the default")
	}
	for _, bad := range []string{"1pt 2pt 3pt 4pt 5pt", "5", "10pt 20", "-1mm"} {
		if _, err := Parse("", bad, "", ""); err == nil || !strings.Contains(err.Error(), "margins") {
			t.Errorf("%q: %v", bad, err)
		}
	}
	// Left plus right may take at most half the width, top plus bottom half the height; the error names them.
	_, err := Parse("a4", "10pt 148pt", "", "")
	if err != nil {
		t.Errorf("296 of 595 is allowed: %v", err)
	}
	if _, err = Parse("a4", "210pt 10pt", "", ""); err != nil {
		t.Errorf("420 of 842: %v", err)
	}
	if _, err = Parse("a4", "10pt 149pt", "", ""); err == nil || !strings.Contains(err.Error(), "left") || !strings.Contains(err.Error(), "right") {
		t.Errorf("left+right too wide: %v", err)
	}
	if _, err = Parse("a4", "211pt 10pt", "", ""); err == nil || !strings.Contains(err.Error(), "top") || !strings.Contains(err.Error(), "bottom") {
		t.Errorf("top+bottom too tall: %v", err)
	}
	// Auto paper is checked against a paper at least as small as the usual ones.
	if _, err = Parse("auto", "10pt 300pt", "", ""); err == nil {
		t.Error("auto: left+right too wide")
	}
}

func TestExpand(t *testing.T) {
	v := Vars{Title: "Café", Folder: "docs", Date: "2 January 2006", Page: 2, Pages: 7}
	for in, want := range map[string]string{
		"":                                     "",
		"plain":                                "plain",
		"{title} — {page}/{pages}":             "Café — 2/7",
		"{folder} {date}":                      "docs 2 January 2006",
		"{{title}":                             "{title}",
		"a {{ b":                               "a { b",
		"100% %@ %s %d {page}":                 "100% %@ %s %d 2",
		"tab\there\nnewline\x00nul\x1b[0m end": "tabherenewlinenul[0m end",
	} {
		if got := Expand(in, v); got != want {
			t.Errorf("Expand(%q) = %q, want %q", in, got, want)
		}
	}
	// One page of one.
	if got := Expand("{page}/{pages}", Vars{Page: 1, Pages: 1}); got != "1/1" {
		t.Errorf("one page: %q", got)
	}
	// Control characters of a title are removed too; the result is capped.
	if got := Expand("{title}", Vars{Title: "a\x07b c"}); got != "abc" {
		t.Errorf("title controls: %q", got)
	}
	if got := Expand(strings.Repeat("é", 500), v); len([]rune(got)) > MaxText {
		t.Errorf("not capped: %d", len([]rune(got)))
	}
	// Parse checks the text: names, braces, length; controls are removed.
	for _, bad := range []string{"{nope}", "{Title}", "{title", "x {page", "{}", "}"} {
		_, err := Parse("", "", bad, "")
		if bad == "}" {
			continue // a lone } is plain text
		}
		if err == nil || !strings.Contains(err.Error(), "header") {
			t.Errorf("header %q: %v", bad, err)
		}
	}
	_, err := Parse("", "", "", "{nope}")
	if err == nil || !strings.Contains(err.Error(), "footer") || !strings.Contains(err.Error(), "{title}") || !strings.Contains(err.Error(), "{pages}") {
		t.Errorf("unknown name lists the known ones: %v", err)
	}
	if _, err := Parse("", "", strings.Repeat("x", MaxText), ""); err != nil {
		t.Errorf("200 characters: %v", err)
	}
	if _, err := Parse("", "", strings.Repeat("é", MaxText+1), ""); err == nil {
		t.Error("201 characters")
	}
	s, err := Parse("", "", "a\tb\n{{c}}", "")
	if err != nil || s.Header != "ab{{c}}" {
		t.Errorf("controls removed, braces kept as given: %q %v", s.Header, err)
	}
	if s.Default() {
		t.Error("a header is not the default")
	}
}

// A header or footer needs 10 mm of its margin.
func TestRoomForText(t *testing.T) {
	if _, err := Parse("", "", "h", ""); err != nil {
		t.Errorf("0.5in is 12.7 mm: %v", err)
	}
	if _, err := Parse("", "9mm 20mm 20mm", "h", ""); err == nil || !strings.Contains(err.Error(), "header") || !strings.Contains(err.Error(), "top") {
		t.Errorf("top 9mm: %v", err)
	}
	if _, err := Parse("", "10mm 20mm 20mm", "h", ""); err != nil {
		t.Errorf("top 10mm: %v", err)
	}
	if _, err := Parse("", "20mm 20mm 9mm", "", "f"); err == nil || !strings.Contains(err.Error(), "footer") || !strings.Contains(err.Error(), "bottom") {
		t.Errorf("bottom 9mm: %v", err)
	}
	if _, err := Parse("", "0mm", "", ""); err != nil {
		t.Errorf("no text, no room needed: %v", err)
	}
	if _, err := Parse("", "20mm 20mm 0mm", "h", ""); err != nil {
		t.Errorf("footer is empty, so a 0 bottom is fine: %v", err)
	}
}

// Load reads export.pdf.* of config.yml and over it the folder's .zenmd.yml, key by key.
func TestLoad(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "config.yml")
	root := filepath.Join(dir, "folder")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := Load(global, root)
	if err != nil || r != (Raw{}) {
		t.Fatalf("nothing: %+v %v", r, err)
	}
	os.WriteFile(global, []byte("export:\n  pdf:\n    page-size: letter\n    margins: 1in\n    header: Global\n"), 0o644)
	os.WriteFile(filepath.Join(root, ".zenmd.yml"), []byte("version: 1\nexport:\n  pdf:\n    page-size: a5\n    footer: \"{page}\"\n"), 0o644)
	r, err = Load(global, root)
	if err != nil || r.PageSize != "a5" || r.Margins != "1in" || r.Header != "Global" || r.Footer != "{page}" {
		t.Errorf("layers: %+v %v", r, err)
	}
	if !r.Has("page-size") || !r.Has("margins") {
		t.Error("Has")
	}
	os.WriteFile(filepath.Join(root, ".zenmd.yml"), []byte("export:\n  pdf:\n    margins: 12\n"), 0o644)
	if _, err = Load(global, root); err == nil || !strings.Contains(err.Error(), "export.pdf.margins") {
		t.Errorf("wrong type names the key: %v", err)
	}
	os.WriteFile(filepath.Join(root, ".zenmd.yml"), []byte("export:\n  pdf:\n    header: [a]\n"), 0o644)
	if _, err = Load(global, root); err == nil || !strings.Contains(err.Error(), "export.pdf.header") {
		t.Errorf("list: %v", err)
	}
	// The empty header of the folder wins over the global one.
	os.WriteFile(filepath.Join(root, ".zenmd.yml"), []byte("export:\n  pdf:\n    header: \"\"\n"), 0o644)
	if r, err = Load(global, root); err != nil || r.Header != "" || !r.Has("header") {
		t.Errorf("empty header: %+v %v", r, err)
	}
}

func TestErrorField(t *testing.T) {
	_, err := Parse("tabloid", "", "", "")
	if f := Field(err); f != "page-size" {
		t.Errorf("Field = %q", f)
	}
	if Field(os.ErrNotExist) != "" {
		t.Error("Field of another error")
	}
}
