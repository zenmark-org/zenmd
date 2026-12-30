package sitetemplates

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins/pagetemplates"
)

const homeFileManifest = basicManifest + `templates: [section-index]
home: { file: README.md, title: "{{title}}" }
sections:
  - { id: notes, title: Notes, folder: notes }
`

func homeFileTemplate(t *testing.T, manifest string, files map[string]string) Template {
	t.Helper()
	tp := tmpl(t, t.TempDir(), "demo", manifest, files)
	tp.PageSource = pagetemplates.FS
	return tp
}

// home.file names the home page: README.md instead of index.md, and only those two.
func TestHomeFile(t *testing.T) {
	tp := homeFileTemplate(t, homeFileManifest, nil)
	if tp.Err != "" {
		t.Fatal(tp.Err)
	}
	target := filepath.Join(t.TempDir(), "New")
	if _, err := Create(tp, target, map[string]string{"title": "Lamp"}); err != nil {
		t.Fatal(err)
	}
	files := walk(t, target)
	if !slices.Contains(files, "README.md") || slices.Contains(files, "index.md") {
		t.Errorf("files %v", files)
	}
	if !strings.Contains(read(t, target, "README.md"), "# Lamp") {
		t.Errorf("home:\n%s", read(t, target, "README.md"))
	}

	for _, m := range []string{"index.md", ""} {
		src := strings.Replace(homeFileManifest, "file: README.md, ", "", 1)
		if m != "" {
			src = strings.Replace(homeFileManifest, "README.md", m, 1)
		}
		tp := homeFileTemplate(t, src, nil)
		target := filepath.Join(t.TempDir(), "New")
		if _, err := Create(tp, target, nil); err != nil {
			t.Fatal(err)
		}
		if got := walk(t, target); !slices.Contains(got, "index.md") || slices.Contains(got, "README.md") {
			t.Errorf("file %q: %v", m, got)
		}
	}

	for _, bad := range []string{"../README.md", "docs/index.md", "home.md", "readme.md", "/index.md", "[README.md]"} {
		src := strings.Replace(homeFileManifest, "file: README.md", "file: "+bad, 1)
		if _, err := ParseManifest([]byte(src)); err == nil {
			t.Errorf("home.file %q should fail", bad)
		}
	}
}

const overlayManifest = basicManifest + `ask:
  examples: { label: Examples, type: boolean, default: true }
overlays: { examples: _examples }
`

// overlays: the files of a folder are copied over the blueprint's root only when its boolean ask is true.
func TestOverlays(t *testing.T) {
	files := map[string]string{
		"a.md":                   "# Plain {{title}}\n",
		"parts.yml":              "parts: []\n",
		"_examples/parts.yml":    "parts: [{{title}}]\n",
		"_examples/deep/only.md": "# Only\n",
	}
	for _, on := range []bool{true, false} {
		tp := homeFileTemplate(t, overlayManifest, files)
		if tp.Err != "" {
			t.Fatal(tp.Err)
		}
		target := filepath.Join(t.TempDir(), "New")
		if _, err := Create(tp, target, map[string]string{"title": "Lamp", "examples": map[bool]string{true: "true", false: "false"}[on]}); err != nil {
			t.Fatal(err)
		}
		want := []string{"a.md", "parts.yml"}
		content := "parts: []\n"
		if on {
			want, content = []string{"a.md", "deep/only.md", "parts.yml"}, "parts: [Lamp]\n"
		}
		if got := walk(t, target); !slices.Equal(got, want) {
			t.Errorf("on %v: %v", on, got)
		}
		if got := read(t, target, "parts.yml"); got != content {
			t.Errorf("on %v: parts.yml %q", on, got)
		}
	}
	for _, bad := range []string{"overlays: { missing: _x }", "overlays: { examples: ../x }", "overlays: { examples: . }", "overlays: [x]"} {
		src := strings.Replace(overlayManifest, "overlays: { examples: _examples }", bad, 1)
		if _, err := ParseManifest([]byte(src)); err == nil {
			t.Errorf("%q should fail", bad)
		}
	}
}
