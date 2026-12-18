package builtins

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/layouts"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"gopkg.in/yaml.v3"
)

// pendingDocs lists built-ins whose reference and demo pages another branch of
// the same wave writes. Remove an id when its pages merge: the test fails for
// an id that is listed here and has its pages, so the entry cannot be left.
var pendingDocs = map[string]string{}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("no caller")
	}
	return filepath.Join(filepath.Dir(file), "..")
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Errorf("%v", err)
		return ""
	}
	return string(b)
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

// TestEveryBuiltinIsDocumented: a built-in ships with a Help summary and
// snippets, a public reference page that names everything it owns, a row in
// builtins.md and, when Zenmark's assembly has it, a demo page with a row in the
// demo's plugin index (the demo shows only what the app's build has).
func TestEveryBuiltinIsDocumented(t *testing.T) {
	root := repoRoot(t)
	manifests := map[string]plugins.Manifest{}
	for _, m := range Plugins().All() {
		manifests[m.ID] = m
	}
	refDir := filepath.Join(root, "docs", "public", "zenmd", "reference")
	builtinsMd := readFile(t, filepath.Join(refDir, "builtins.md"))
	demoDir := filepath.Join(root, "examples", "demo", "plugins")
	demoIndex := readFile(t, filepath.Join(demoDir, "index.md"))

	var asm struct {
		Plugins yaml.Node `yaml:"plugins"`
	}
	if err := yaml.Unmarshal([]byte(readFile(t, filepath.Join(root, "apps", "zenmark", "app-assembly.yml"))), &asm); err != nil {
		t.Fatal(err)
	}
	inApp := map[string]bool{}
	if asm.Plugins.Kind == yaml.ScalarNode && asm.Plugins.Value == "all" {
		for _, id := range PluginIDs {
			inApp[id] = true
		}
	} else {
		var ids []string
		if err := asm.Plugins.Decode(&ids); err != nil {
			t.Fatal(err)
		}
		for _, id := range ids {
			inApp[id] = true
		}
	}

	for _, id := range PluginIDs {
		m, ok := manifests[id]
		if !ok {
			t.Errorf("%s: not in Plugins()", id)
			continue
		}
		if strings.TrimSpace(m.Help.Summary) == "" {
			t.Errorf("%s: Help.Summary is empty", id)
		}
		if len(m.Help.Snippets) == 0 {
			t.Errorf("%s: no Help snippets", id)
		}

		page := filepath.Join(refDir, "plugins", id+".md")
		demo := filepath.Join(demoDir, id+".md")
		if why, pending := pendingDocs[id]; pending {
			if exists(page) || exists(demo) {
				t.Errorf("%s: has its pages; remove it from pendingDocs (%s)", id, why)
			}
		} else {
			if text := readFile(t, page); text != "" {
				for _, n := range append(append([]string{}, m.Blocks...), m.Inlines...) {
					if !strings.Contains(text, n) {
						t.Errorf("%s: reference page does not name %q", id, n)
					}
				}
			}
			if inApp[id] {
				if !exists(demo) {
					t.Errorf("%s: examples/demo/plugins/%s.md is missing", id, id)
				}
				if !strings.Contains(demoIndex, "("+id+".md)") {
					t.Errorf("%s: examples/demo/plugins/index.md does not link %s.md", id, id)
				}
			}
		}

		if !strings.Contains(builtinsMd, "(plugins/"+id+".md)") {
			t.Errorf("%s: builtins.md has no row linking plugins/%s.md", id, id)
		}
	}
}

// The reference list and the demo index group the built-ins under one heading
// per category, with the engine's label, so the docs follow the categories.
func TestDocsGroupedByCategory(t *testing.T) {
	root := repoRoot(t)
	category := map[string]string{}
	for _, m := range Plugins().All() {
		category[m.ID] = plugins.CategoryLabel(plugins.CategoryOf(m))
	}
	for _, c := range []struct{ path, heading, link string }{
		{filepath.Join(root, "docs", "public", "zenmd", "reference", "builtins.md"), "### ", "](plugins/"},
		{filepath.Join(root, "examples", "demo", "plugins", "index.md"), "## ", "]("},
	} {
		under, seen := "", map[string]bool{}
		for _, line := range strings.Split(readFile(t, c.path), "\n") {
			if strings.HasPrefix(line, "## ") || strings.HasPrefix(line, c.heading) {
				under = strings.TrimSpace(strings.TrimLeft(line, "#"))
				continue
			}
			if !strings.HasPrefix(line, "| [") {
				continue
			}
			rest := line[strings.Index(line, c.link)+len(c.link):]
			id := rest[:strings.Index(rest, ".md)")]
			want, ok := category[id]
			if !ok {
				continue
			}
			seen[id] = true
			if under != want {
				t.Errorf("%s: %s is under %q, want %q", filepath.Base(c.path), id, under, want)
			}
		}
		for id := range category {
			if !seen[id] {
				t.Errorf("%s: %s is not listed", filepath.Base(c.path), id)
			}
		}
	}
}

// The layout tables of the reference and the demo follow the layouts' categories.
func TestLayoutDocsGroupedByCategory(t *testing.T) {
	root := repoRoot(t)
	ref := filepath.Join(root, "docs", "public", "zenmd", "reference")
	for _, c := range []struct{ path, heading string }{
		{filepath.Join(ref, "builtins.md"), "### "},
		{filepath.Join(ref, "layouts", "index.md"), "## "},
		{filepath.Join(root, "examples", "demo", "layouts", "index.md"), "## "},
	} {
		under, in, got := "", false, map[string]string{}
		for _, line := range strings.Split(readFile(t, c.path), "\n") {
			switch {
			case strings.HasPrefix(line, c.heading):
				under, in = strings.TrimPrefix(line, c.heading), false
			case strings.HasPrefix(line, "| Layout |"):
				in = true
			case !strings.HasPrefix(line, "|"):
				in = false
			case in && !strings.HasPrefix(line, "|---"):
				id := strings.Trim(strings.Split(line, "|")[1], " ")
				id, _, _ = strings.Cut(strings.TrimPrefix(id, "["), "]")
				got[strings.Trim(id, "`")] = under
			}
		}
		for _, l := range Layouts("test").All() {
			m := l.Manifest()
			if want := layouts.CategoryLabel(m.Category); got[m.ID] != want {
				t.Errorf("%s: layout %s is under %q, want %q", c.path, m.ID, got[m.ID], want)
			}
		}
	}
}
