package cliset

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/internal/cli"
)

func initSite(t *testing.T, i cli.Init) (string, string, error) {
	t.Helper()
	if i.Values == nil {
		i.Values = map[string]string{}
	}
	var out, errOut bytes.Buffer
	err := InitSite(i, &out, &errOut)
	return out.String(), errOut.String(), err
}

func write(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for p, c := range files {
		full := filepath.Join(root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Every built-in blueprint checks clean: zenmd blueprint check exits 0, with the Resolve notes besides.
func TestBlueprintCheckBuiltins(t *testing.T) {
	fakeHome(t)
	for _, id := range []string{"techdocs", "learning", "planner"} {
		out, errOut, err := initSite(t, cli.Init{Check: true, Template: id})
		if err != nil {
			t.Errorf("%s: %v\n%s\n%s", id, err, out, errOut)
			continue
		}
		if !strings.Contains(errOut, "Checked ") {
			t.Errorf("%s: no summary:\n%s", id, errOut)
		}
	}
	if _, _, err := initSite(t, cli.Init{Check: true, Template: "nope"}); err == nil {
		t.Error("an unknown blueprint fails")
	}
}

// A blueprint with an error in a page fails, and its notes (layout used for an index, requires: lacking) are printed.
func TestBlueprintCheckFindsErrorsAndNotes(t *testing.T) {
	cfg := fakeHome(t)
	dir := filepath.Join(cfg, "templates", "blueprints", "broken")
	write(t, dir, map[string]string{
		"blueprint.yml": "id: broken\nname: Broken\nversion: 1.0.0\nlayout: docs\nrequires: { layouts: [docs], plugins: [] }\nhome: { title: \"{{title}}\" }\nsections:\n  - id: tips\n    title: Tips\n    folder: tips\n    template: how-to\n    index: { layout: glossary }\n    pages:\n      - { file: bare.md, title: Bare, layout: slides }\n      - { file: a.md, title: A }\n",
		// a page that breaks the how-to structure: no steps (the page overrides the starting page)
		"tips/a.md": "",
	})
	out, errOut, err := initSite(t, cli.Init{Check: true, Template: "broken"})
	text := out + errOut
	if !strings.Contains(text, "Checked ") {
		t.Fatalf("check did not run: %v\n%s", err, text)
	}
	// notes from Resolve: the page layout advice and the missing requires
	if !strings.Contains(out, "template: …") {
		t.Errorf("the page layout note is printed:\n%s", out)
	}
	if !strings.Contains(out, "requires: in blueprint.yml lacks") {
		t.Errorf("the requires note is printed:\n%s", out)
	}
	// JSON has the same
	jo, _, _ := initSite(t, cli.Init{Check: true, Template: "broken", JSON: true})
	var res struct {
		ID       string
		Pages    int
		Problems []struct{ Page, Severity, Message string }
		Notes    []string
	}
	if e := json.Unmarshal([]byte(jo), &res); e != nil || res.ID != "broken" || res.Pages == 0 || len(res.Notes) < 2 {
		t.Errorf("json: %v %+v\n%s", e, res, jo)
	}
}

// A blueprint whose page template is missing fails with the section named.
func TestBlueprintCheckMissingTemplate(t *testing.T) {
	cfg := fakeHome(t)
	write(t, filepath.Join(cfg, "templates", "blueprints", "gone"), map[string]string{
		"blueprint.yml": "id: gone\nname: Gone\nversion: 1.0.0\nsections:\n  - { id: a, title: Alpha, folder: alpha, template: no-such-template }\n",
	})
	_, _, err := initSite(t, cli.Init{Check: true, Template: "gone"})
	if err == nil || !strings.Contains(err.Error(), "Alpha") {
		t.Errorf("missing template: %v", err)
	}
}

// save → check → init round trip, from a folder with a home, rules and a template of its own.
func TestBlueprintSaveAndUse(t *testing.T) {
	cfg := fakeHome(t)
	folder := filepath.Join(t.TempDir(), "notes")
	write(t, folder, map[string]string{
		"index.md":         "# Notes\n\nHello.\n\n- [How-tos](how-tos/index.md)\n",
		"how-tos/index.md": "# How-tos\n",
		"how-tos/one.md":   "---\ntemplate: how-to\n---\n# Do one thing\n\nSummary of the task.\n\n## Steps\n\n1. Do it.\n",
		".zenmd.yml":       "layout: docs\ntemplates:\n  \"how-tos/**\": how-to\n",
	})
	out, _, err := initSite(t, cli.Init{Save: true, Template: "mine", Dir: folder})
	if err != nil {
		t.Fatal(err)
	}
	saved := filepath.Join(cfg, "templates", "blueprints", "mine")
	if !strings.Contains(out, saved) {
		t.Errorf("output names the blueprint folder:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(saved, "blueprint.yml")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := initSite(t, cli.Init{Check: true, Template: "mine"}); err != nil {
		t.Errorf("a saved blueprint checks: %v", err)
	}
	list, _, _ := initSite(t, cli.Init{List: true})
	if !strings.Contains(list, "mine") {
		t.Errorf("the list shows it:\n%s", list)
	}
	target := filepath.Join(t.TempDir(), "fresh")
	if _, _, err := initSite(t, cli.Init{Template: "mine", Dir: target}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(target, "how-tos", "one.md")); err != nil {
		t.Error(err)
	}
	// the same id again is refused; a bad id too
	if _, _, err := initSite(t, cli.Init{Save: true, Template: "mine", Dir: folder}); err == nil {
		t.Error("an existing id is refused")
	}
	if _, _, err := initSite(t, cli.Init{Save: true, Template: "Bad_Id", Dir: folder}); err == nil {
		t.Error("a bad id is refused")
	}
	// --pages none
	if _, _, err := initSite(t, cli.Init{Save: true, Template: "bare", Dir: folder, KeepPages: "none"}); err != nil {
		t.Fatal(err)
	}
	if m, _ := os.ReadFile(filepath.Join(cfg, "templates", "blueprints", "bare", "blueprint.yml")); strings.Contains(string(m), "one.md") {
		t.Errorf("--pages none kept a page:\n%s", m)
	}
	if _, _, err := initSite(t, cli.Init{Save: true, Template: "bare2", Dir: folder, KeepPages: "all"}); err != nil {
		t.Fatal(err)
	}
}

// add-section on a folder in use, then the folder still checks clean.
func TestBlueprintAddSection(t *testing.T) {
	fakeHome(t)
	folder := filepath.Join(t.TempDir(), "site")
	write(t, folder, map[string]string{"index.md": "# Site\n\n- [Intro](intro.md)\n", "intro.md": "# Intro\n"})
	out, _, err := initSite(t, cli.Init{AddSection: true, Dir: folder, Title: "Tutorials", SectionTemplate: "tutorial"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"tutorials/index.md", "index.md", ".zenmd.yml"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %s:\n%s", want, out)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(folder, "index.md")); !strings.Contains(string(b), "- [Tutorials](tutorials/index.md)") {
		t.Errorf("home:\n%s", b)
	}
	if _, _, err := initSite(t, cli.Init{AddSection: true, Dir: folder, Title: "Tutorials", SectionTemplate: "tutorial"}); err == nil {
		t.Error("the same section twice is refused")
	}
	if _, _, err := initSite(t, cli.Init{AddSection: true, Dir: folder, Title: "More", SectionTemplate: "no-such"}); err == nil {
		t.Error("an unknown template is refused")
	}
}
