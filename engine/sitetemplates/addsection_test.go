package sitetemplates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// snapshot is every file under dir with its contents, and the folders.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err != nil || p == dir {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		if fi.IsDir() {
			out[filepath.ToSlash(rel)+"/"] = ""
			return nil
		}
		b, _ := os.ReadFile(p)
		out[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	return out
}

// diff names what differs between two snapshots: added, removed and changed paths.
func diff(a, b map[string]string) (added, removed, changed []string) {
	for k, v := range b {
		if old, ok := a[k]; !ok {
			added = append(added, k)
		} else if old != v {
			changed = append(changed, k)
		}
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			removed = append(removed, k)
		}
	}
	return
}

func inUse(t *testing.T) string {
	t.Helper()
	folder := filepath.Join(t.TempDir(), "site")
	put(t, folder, map[string]string{
		"index.md":        "---\ntitle: Home\n---\n# Site\n\nIntro.\n\n- [Guides](guides/index.md)\n- [About](about.md)\n\nA closing paragraph.\n",
		"guides/index.md": "# Guides\n",
		"guides/a.md":     "# A\n",
		"about.md":        "# About\n",
		".zenmd.yml":      "# my settings\nversion: 1\nlayout: docs\n\ntemplates:\n  \"guides/**\": how-to   # guides\n\ntheme: dark\n",
	})
	return folder
}

func sortedHas(list []string, want ...string) bool {
	for _, w := range want {
		found := false
		for _, x := range list {
			if x == w {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// add-section makes the folder and its index, adds the home link and the path rule, and changes nothing else.
func TestAddSectionChangesOnlyWhatItSays(t *testing.T) {
	fixedDate(t)
	folder := inUse(t)
	before := snapshot(t, folder)
	res, err := AddSection(folder, AddSectionOptions{Title: "Tutorials", Template: "tutorial"}, "", pageTemplates())
	if err != nil {
		t.Fatal(err)
	}
	added, removed, changed := diff(before, snapshot(t, folder))
	if len(removed) > 0 {
		t.Errorf("removed %v", removed)
	}
	if !sortedHas(added, "tutorials/", "tutorials/index.md") || len(added) != 2 {
		t.Errorf("added = %v", added)
	}
	if !sortedHas(changed, "index.md", ".zenmd.yml") || len(changed) != 2 {
		t.Errorf("changed = %v", changed)
	}
	if !sortedHas(res.Files, "tutorials/index.md", "index.md", ".zenmd.yml") {
		t.Errorf("result files = %v", res.Files)
	}
	idx := read(t, folder, "tutorials/index.md")
	if !strings.Contains(idx, "# Tutorials") || !strings.Contains(idx, "layout: landing") {
		t.Errorf("the index comes from section-index:\n%s", idx)
	}
	// the link goes after the last link of the list, and the rest of the home is as it was
	if got, want := read(t, folder, "index.md"), "---\ntitle: Home\n---\n# Site\n\nIntro.\n\n- [Guides](guides/index.md)\n- [About](about.md)\n- [Tutorials](tutorials/index.md)\n\nA closing paragraph.\n"; got != want {
		t.Errorf("home:\n%s\nwant:\n%s", got, want)
	}
	// the rule goes into the existing templates: block, and every other line is as it was
	if got, want := read(t, folder, ".zenmd.yml"), "# my settings\nversion: 1\nlayout: docs\n\ntemplates:\n  \"guides/**\": how-to   # guides\n  \"tutorials/**\": tutorial\n\ntheme: dark\n"; got != want {
		t.Errorf(".zenmd.yml:\n%s\nwant:\n%s", got, want)
	}
}

// --folder names the folder; with no template there is no rule; no .zenmd.yml is made for that.
func TestAddSectionFolderAndNoTemplate(t *testing.T) {
	folder := inUse(t)
	before := snapshot(t, folder)
	if _, err := AddSection(folder, AddSectionOptions{Title: "Hello World & More", Folder: "hello"}, "", pageTemplates()); err != nil {
		t.Fatal(err)
	}
	added, _, changed := diff(before, snapshot(t, folder))
	if !sortedHas(added, "hello/index.md") || !sortedHas(changed, "index.md") || len(changed) != 1 {
		t.Errorf("added %v changed %v", added, changed)
	}
	if got := read(t, folder, "index.md"); !strings.Contains(got, "- [Hello World & More](hello/index.md)\n") {
		t.Errorf("home:\n%s", got)
	}
	// the default folder name comes from the title
	if _, err := AddSection(folder, AddSectionOptions{Title: "Release Notes!"}, "", pageTemplates()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(folder, "release-notes", "index.md")); err != nil {
		t.Error(err)
	}
}

// With no .zenmd.yml one is made for the rule, and a README.md home is the one that gets the link.
func TestAddSectionNoConfigReadmeHome(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "r")
	put(t, folder, map[string]string{"README.md": "# R\n"})
	if _, err := AddSection(folder, AddSectionOptions{Title: "Guides", Template: "how-to"}, "", pageTemplates()); err != nil {
		t.Fatal(err)
	}
	if got := read(t, folder, "README.md"); got != "# R\n\n- [Guides](guides/index.md)\n" {
		t.Errorf("README:\n%q", got)
	}
	cfg := read(t, folder, ".zenmd.yml")
	if !strings.Contains(cfg, "templates:") || !strings.Contains(cfg, `"guides/**": how-to`) {
		t.Errorf(".zenmd.yml:\n%s", cfg)
	}
}

// A flow-style or missing templates: key is handled.
func TestAddSectionConfigShapes(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"no key":     {"layout: docs\n", "layout: docs\n\ntemplates:\n  \"guides/**\": how-to\n"},
		"empty flow": {"templates: {}\nlayout: docs\n", "templates:\n  \"guides/**\": how-to\nlayout: docs\n"},
		"no newline": {"layout: docs", "layout: docs\n\ntemplates:\n  \"guides/**\": how-to\n"},
		"block last": {"templates:\n  \"a/**\": tutorial\n", "templates:\n  \"a/**\": tutorial\n  \"guides/**\": how-to\n"},
		"with blank": {"templates:\n  \"a/**\": tutorial\n\n# end\n", "templates:\n  \"a/**\": tutorial\n  \"guides/**\": how-to\n\n# end\n"},
		"crlf":       {"templates:\r\n  \"a/**\": tutorial\r\n", "templates:\r\n  \"a/**\": tutorial\r\n  \"guides/**\": how-to\r\n"},
	} {
		folder := filepath.Join(t.TempDir(), "s")
		put(t, folder, map[string]string{"index.md": "# S\n", ".zenmd.yml": tc.in})
		if _, err := AddSection(folder, AddSectionOptions{Title: "Guides", Template: "how-to"}, "", pageTemplates()); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got := read(t, folder, ".zenmd.yml"); got != tc.want {
			t.Errorf("%s:\n%q\nwant\n%q", name, got, tc.want)
		}
	}
	// a config that cannot be edited safely stops the whole thing, with nothing changed
	folder := filepath.Join(t.TempDir(), "s")
	put(t, folder, map[string]string{"index.md": "# S\n", ".zenmd.yml": "templates: { a/**: tutorial, b/**: how-to }\n"})
	before := snapshot(t, folder)
	if _, err := AddSection(folder, AddSectionOptions{Title: "Guides", Template: "how-to"}, "", pageTemplates()); err == nil {
		t.Error("a multi-value flow templates: is refused")
	}
	if added, removed, changed := diff(before, snapshot(t, folder)); len(added)+len(removed)+len(changed) > 0 {
		t.Errorf("a refused add-section changed %v %v %v", added, removed, changed)
	}
}

// Anything wrong is found before anything is written.
func TestAddSectionRefusesBeforeWriting(t *testing.T) {
	folder := inUse(t)
	before := snapshot(t, folder)
	for name, o := range map[string]AddSectionOptions{
		"no title":         {Template: "tutorial"},
		"existing folder":  {Title: "Guides", Template: "tutorial"},
		"existing file":    {Title: "About", Folder: "about.md", Template: "tutorial"},
		"unknown template": {Title: "New", Template: "nope"},
		"bad template id":  {Title: "New", Template: "../x"},
		"slash folder":     {Title: "New", Folder: "a/b"},
		"dotdot folder":    {Title: "New", Folder: ".."},
		"dot folder":       {Title: "New", Folder: ".hidden"},
		"absolute folder":  {Title: "New", Folder: "/tmp/x"},
		"no slug":          {Title: "!!!"},
		"newline title":    {Title: "A\nB"},
		"folder named zen": {Title: "Zen", Folder: ".zen"},
	} {
		if _, err := AddSection(folder, o, "", pageTemplates()); err == nil {
			t.Errorf("%s should be refused", name)
		}
	}
	if added, removed, changed := diff(before, snapshot(t, folder)); len(added)+len(removed)+len(changed) > 0 {
		t.Errorf("refusals changed %v %v %v", added, removed, changed)
	}
	// no home page
	empty := t.TempDir()
	put(t, empty, map[string]string{"a.md": "# A\n"})
	if _, err := AddSection(empty, AddSectionOptions{Title: "New"}, "", pageTemplates()); err == nil || !strings.Contains(err.Error(), "home") {
		t.Errorf("no home page: %v", err)
	}
	if _, err := os.Stat(filepath.Join(empty, "new")); err == nil {
		t.Error("a folder was made with no home to link it")
	}
}

// The folder's own page template wins, and the home is not followed when it is a link.
func TestAddSectionFolderTemplateAndLinks(t *testing.T) {
	folder := inUse(t)
	put(t, folder, map[string]string{".zen/templates/mine.yml": "id: mine\nname: Mine\nlayout: docs\nfields:\n  title: { required: true }\nskeleton: |\n  # {{title}}\n"})
	if _, err := AddSection(folder, AddSectionOptions{Title: "Mine", Template: "mine"}, "", pageTemplates()); err != nil {
		t.Fatal(err)
	}
	if got := read(t, folder, ".zenmd.yml"); !strings.Contains(got, `"mine/**": mine`) {
		t.Errorf(".zenmd.yml:\n%s", got)
	}
	outside := filepath.Join(t.TempDir(), "real.md")
	if err := os.WriteFile(outside, []byte("# real\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f2 := filepath.Join(t.TempDir(), "f")
	put(t, f2, map[string]string{"x.md": "# x\n"})
	if err := os.Symlink(outside, filepath.Join(f2, "index.md")); err != nil {
		t.Skip("no symlinks:", err)
	}
	if _, err := AddSection(f2, AddSectionOptions{Title: "New"}, "", pageTemplates()); err == nil {
		t.Error("a symlinked home is refused")
	}
	if b, _ := os.ReadFile(outside); string(b) != "# real\n" {
		t.Errorf("wrote through a link: %q", b)
	}
}
