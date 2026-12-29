package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

func blueprintRig(t *testing.T) (*Zen, string) {
	t.Helper()
	// Resolved: on macOS t.TempDir is under /var, a link to /private/var, and the service gives resolved paths.
	cfg, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", cfg)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(cfg, ".config"))
	z, err := newZen(zenOptions{Registry: plugins.NewRegistry(), GlobalPath: filepath.Join(cfg, "config.yml"), Events: &sink{}, Dialogs: &fakeDialogs{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(z.close)
	return z, cfg
}

func openSite(t *testing.T, z *Zen) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "site")
	if err := os.MkdirAll(filepath.Join(dir, "guides"), 0o755); err != nil {
		t.Fatal(err)
	}
	for p, c := range map[string]string{
		"index.md":        "# Site\n\n- [Guides](guides/index.md)\n",
		"guides/index.md": "# Guides\n",
		"guides/a.md":     "# A\n",
		".zenmd.yml":      "layout: docs\ntemplates:\n  \"guides/**\": how-to\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(p)), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.s.Open(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

// New Blueprint… writes a blueprint into the blueprints folder; an id that is there is refused.
func TestNewBlueprintService(t *testing.T) {
	z, cfg := blueprintRig(t)
	got, err := z.NewBlueprint("mine", "")
	if err != nil || got != filepath.Join(cfg, "templates", "blueprints", "mine") {
		t.Fatalf("NewBlueprint = %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(got, "blueprint.yml")); err != nil {
		t.Error(err)
	}
	if _, err := z.NewBlueprint("mine", ""); err == nil {
		t.Error("an existing id is refused")
	}
	if _, err := z.NewBlueprint("copy", "techdocs"); err != nil {
		t.Errorf("from a built-in: %v", err)
	}
	if _, err := z.NewBlueprint("Bad Id", ""); err == nil {
		t.Error("a bad id is refused")
	}
}

// Save This Folder as Blueprint… needs an open folder, and makes the blueprint from it.
func TestSaveBlueprintService(t *testing.T) {
	z, cfg := blueprintRig(t)
	if _, err := z.SaveBlueprint("mine", "all"); err == nil {
		t.Error("with no folder open there is nothing to save")
	}
	openSite(t, z)
	r, err := z.SaveBlueprint("mine", "all")
	if err != nil {
		t.Fatal(err)
	}
	if r.Path != filepath.Join(cfg, "templates", "blueprints", "mine") || r.Sections != 1 || r.Pages != 1 {
		t.Errorf("result: %+v", r)
	}
	if _, err := z.SaveBlueprint("mine", "all"); err == nil {
		t.Error("an existing id is refused")
	}
	if r, err := z.SaveBlueprint("bare", "none"); err != nil || r.Pages != 0 {
		t.Errorf("none: %+v %v", r, err)
	}
	// it is listed, and checks clean
	list, _ := z.SiteTemplates()
	found := false
	for _, x := range list {
		found = found || x.ID == "mine"
	}
	if !found {
		t.Error("the saved blueprint is not listed")
	}
	c, err := z.CheckBlueprint("mine")
	if err != nil || c.Errors != 0 || c.Pages == 0 {
		t.Errorf("check: %+v %v", c, err)
	}
}

// The check result of a blueprint: pages, problems and notes.
func TestCheckBlueprintService(t *testing.T) {
	z, _ := blueprintRig(t)
	c, err := z.CheckBlueprint("techdocs")
	if err != nil || c.ID != "techdocs" || c.Pages < 10 || c.Errors != 0 || c.Problems == nil || c.Notes == nil {
		t.Errorf("techdocs: %+v %v", c, err)
	}
	if _, err := z.CheckBlueprint("nope"); err == nil {
		t.Error("an unknown blueprint")
	}
}

// Add Section… makes the folder and index, the link and the rule on the open folder.
func TestAddSectionService(t *testing.T) {
	z, _ := blueprintRig(t)
	if _, err := z.AddSection("Tutorials", "tutorial", ""); err == nil {
		t.Error("with no folder open there is nothing to add to")
	}
	dir := openSite(t, z)
	r, err := z.AddSection("Tutorials", "tutorial", "")
	if err != nil || r.Folder != "tutorials" || len(r.Files) != 3 {
		t.Fatalf("AddSection = %+v, %v", r, err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "index.md")); !strings.Contains(string(b), "- [Tutorials](tutorials/index.md)") {
		t.Errorf("home:\n%s", b)
	}
	if _, err := z.AddSection("Tutorials", "tutorial", ""); err == nil {
		t.Error("the same section twice")
	}
}

// A read-only app writes nothing, and a build without the feature refuses.
func TestBlueprintServiceRefusals(t *testing.T) {
	z, cfg := blueprintRig(t)
	openSite(t, z)
	z.ro = true
	if _, err := z.NewBlueprint("x", ""); err == nil {
		t.Error("read-only: NewBlueprint")
	}
	if _, err := z.SaveBlueprint("x", "all"); err == nil {
		t.Error("read-only: SaveBlueprint")
	}
	if _, err := z.AddSection("X", "", ""); err == nil {
		t.Error("read-only: AddSection")
	}
	if _, err := os.Stat(filepath.Join(cfg, "templates", "blueprints", "x")); err == nil {
		t.Error("read-only wrote a blueprint")
	}
}
