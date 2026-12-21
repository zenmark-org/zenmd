package sitetemplates

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// handbook is a folder in use: a home with links, path rules and a page template of its own.
func handbook(t *testing.T) string {
	t.Helper()
	folder := filepath.Join(t.TempDir(), "handbook")
	put(t, folder, map[string]string{
		"index.md":                    "---\ntemplate: overview\n---\n# Handbook\n\nWelcome.\n\n## Where to go next\n\n- [Tutorials](tutorials/index.md)\n- [How-tos](how-tos/)\n  - [Nested](nested.md)\n- [Glossary](glossary/index.md)\n- [Releases](releases/index.md)\n- [About us](about.md)\n- [The web](https://example.com)\n- [Gone](../outside.md)\n",
		"tutorials/index.md":          "---\nlayout: landing\n---\n# Tutorials\n\n- [First steps](first-steps.md)\n",
		"tutorials/first-steps.md":    "---\ntemplate: tutorial\n---\n# First steps\n\nSecret text of the page.\n",
		"tutorials/second.md":         "# Second\n",
		"how-tos/index.md":            "---\ntemplate: section-index\n---\n# How-tos\n",
		"how-tos/do-it.md":            "# Do it\n",
		"glossary/index.md":           "---\nlayout: glossary\n---\n# Glossary\n",
		"glossary/api.md":             "---\ntemplate: term\n---\n# API\n",
		"releases/index.md":           "---\nnav: { children: folder, sort: newest-first }\n---\n# Releases\n",
		"about.md":                    "# About us\n",
		".zenmd.yml":                  "layout: docs\n\ntemplates:\n  \"tutorials/**\": tutorial\n  \"how-tos/**\": how-to\n  \"glossary/**\": term\n  \"releases/**\": release-notes\n  \"about.md\": explanation\n",
		".zen/templates/tutorial.yml": "id: tutorial\nname: My tutorial\nlayout: docs\nfields:\n  title: { required: true }\nskeleton: |\n  # {{title}}\n\n  My own steps.\n",
	})
	return folder
}

func saveTo(t *testing.T, folder, id string, o SaveOptions) (string, SaveResult, error) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "templates")
	res, err := Save(dir, nil, id, folder, o)
	return dir, res, err
}

func listed(t *testing.T, dir, id string) Template {
	t.Helper()
	ts, _ := List(dir)
	for _, x := range ts {
		if x.ID == id {
			if x.Err != "" {
				t.Fatalf("%s is invalid: %s", id, x.Err)
			}
			return x
		}
	}
	t.Fatalf("%s is not listed: %+v", id, ts)
	return Template{}
}

// Sections come from the home's top-level links and the folder's path rules; the folder's templates are copied.
func TestSaveBuildsSections(t *testing.T) {
	folder := handbook(t)
	dir, res, err := saveTo(t, folder, "handbook", SaveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if res.Dir != filepath.Join(dir, "blueprints", "handbook") {
		t.Errorf("Dir = %q", res.Dir)
	}
	b := listed(t, dir, "handbook")
	if b.Layout != "docs" {
		t.Errorf("layout = %q", b.Layout)
	}
	if b.Home == nil || b.Home.Template != "overview" {
		t.Errorf("home = %+v", b.Home)
	}
	var ids []string
	for _, s := range b.Sections {
		ids = append(ids, s.ID)
	}
	if want := []string{"tutorials", "how-tos", "glossary", "releases", "about"}; !slices.Equal(ids, want) {
		t.Fatalf("sections (links in order, no external or outside or nested links) = %v, want %v", ids, want)
	}
	by := func(id string) Section {
		for _, s := range b.Sections {
			if s.ID == id {
				return s
			}
		}
		return Section{}
	}
	if s := by("tutorials"); s.Folder != "tutorials" || s.Title != "Tutorials" || s.Template != "tutorial" {
		t.Errorf("tutorials = %+v", s)
	}
	if s := by("how-tos"); s.Folder != "how-tos" || s.Template != "how-to" || s.Index.Template != "section-index" {
		t.Errorf("how-tos = %+v", s)
	}
	if s := by("glossary"); s.Index.Template != GlossaryIndexTemplate || s.Index.Layout != "" {
		t.Errorf("a glossary index is a template, not a layout: %+v", s.Index)
	}
	if s := by("releases"); s.Order != "newest-first" {
		t.Errorf("releases order = %q", s.Order)
	}
	if s := by("about"); s.File != "about.md" || s.Template != "explanation" {
		t.Errorf("about = %+v", s)
	}
	for _, id := range []string{"tutorial", "how-to", "term", "release-notes", "explanation", "overview", "section-index"} {
		if id == "section-index" || id == "overview" {
			continue
		}
		if !slices.Contains(b.PageTemplates, id) {
			t.Errorf("templates: lacks %s: %v", id, b.PageTemplates)
		}
	}
	// the folder's own template is copied, not the built-in one
	if got := read(t, res.Dir, ".zen/templates/tutorial.yml"); !strings.Contains(got, "My own steps.") {
		t.Errorf("the folder's template was not copied:\n%s", got)
	}
	if !slices.Contains(res.Templates, "tutorial") {
		t.Errorf("result templates = %v", res.Templates)
	}
	// the manifest never uses an index layout
	if m := read(t, res.Dir, "blueprint.yml"); strings.Contains(m, "layout: landing") || strings.Contains(m, "layout: glossary") {
		t.Errorf("indexes use templates:\n%s", m)
	}
}

// By default each section's pages are kept as starting pages; --pages none and a list say otherwise.
func TestSavePages(t *testing.T) {
	folder := handbook(t)
	pagesOf := func(o SaveOptions, id string) []string {
		dir, _, err := saveTo(t, folder, "h", o)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range listed(t, dir, "h").Sections {
			if s.ID == id {
				var out []string
				for _, p := range s.Pages {
					out = append(out, p.File+"|"+p.Title+"|"+p.Template)
				}
				return out
			}
		}
		return nil
	}
	// the linked page first, then the others, the index and README never
	if got, want := pagesOf(SaveOptions{}, "tutorials"), []string{"first-steps.md|First steps|", "second.md|Second|"}; !slices.Equal(got, want) {
		t.Errorf("all pages = %v, want %v", got, want)
	}
	if got := pagesOf(SaveOptions{KeepSet: true}, "tutorials"); len(got) != 0 {
		t.Errorf("none = %v", got)
	}
	if got, want := pagesOf(SaveOptions{KeepSet: true, Keep: []string{"tutorials/second.md", "nope/x.md"}}, "tutorials"), []string{"second.md|Second|"}; !slices.Equal(got, want) {
		t.Errorf("list = %v, want %v", got, want)
	}
	if got := pagesOf(SaveOptions{KeepSet: true, Keep: []string{"tutorials/second.md"}}, "how-tos"); len(got) != 0 {
		t.Errorf("a page not in the list is not kept: %v", got)
	}
}

// The saved blueprint makes a folder again, with the sections, links and path rules.
func TestSaveRoundTrip(t *testing.T) {
	folder := handbook(t)
	dir, _, err := saveTo(t, folder, "handbook", SaveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	b := listed(t, dir, "handbook")
	ps := pageTemplates()
	ps["term.yml"] = &fstest.MapFile{Data: []byte("id: term\nname: Term\nlayout: docs\nfields:\n  title: { required: true }\nskeleton: |\n  # {{title}}\n")}
	ps["explanation.yml"] = &fstest.MapFile{Data: []byte("id: explanation\nname: Explanation\nlayout: docs\nfields:\n  title: { required: true }\nskeleton: |\n  # {{title}}\n")}
	b.PageSource = ps
	target := filepath.Join(t.TempDir(), "again")
	if _, err := Create(b, target, nil); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"index.md", "tutorials/index.md", "tutorials/first-steps.md", "how-tos/index.md", "about.md", ".zenmd.yml", ".zen/templates/tutorial.yml"} {
		if _, err := os.Stat(filepath.Join(target, filepath.FromSlash(f))); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	cfg := read(t, target, ".zenmd.yml")
	for _, want := range []string{"layout: docs", `"tutorials/**": tutorial`, `"about.md": explanation`} {
		if !strings.Contains(cfg, want) {
			t.Errorf(".zenmd.yml lacks %q:\n%s", want, cfg)
		}
	}
	if idx := read(t, target, "index.md"); !strings.Contains(idx, "(tutorials/index.md)") || !strings.Contains(idx, "(about.md)") {
		t.Errorf("home lacks the section links:\n%s", idx)
	}
}

// A saved blueprint's id must be a valid id, and an existing one is never overwritten.
func TestSaveRefuses(t *testing.T) {
	folder := handbook(t)
	dir := filepath.Join(t.TempDir(), "templates")
	for _, bad := range []string{"", "Mine", "1abc", "a_b", "a b", "../x", "a/b", ".hidden", "-a"} {
		if _, err := Save(dir, nil, bad, folder, SaveOptions{}); err == nil {
			t.Errorf("id %q should be refused", bad)
		}
	}
	if _, err := os.Stat(dir); err == nil {
		t.Errorf("a refused id wrote %v", walk(t, dir))
	}
	if _, err := Save(dir, nil, "mine", folder, SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	before := read(t, filepath.Join(dir, "blueprints", "mine"), "blueprint.yml")
	if err := os.WriteFile(filepath.Join(dir, "blueprints", "mine", "extra.txt"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Save(dir, nil, "mine", folder, SaveOptions{}); err == nil || !strings.Contains(err.Error(), "already") {
		t.Errorf("an existing id is refused: %v", err)
	}
	if read(t, filepath.Join(dir, "blueprints", "mine"), "blueprint.yml") != before || read(t, filepath.Join(dir, "blueprints", "mine"), "extra.txt") != "mine" {
		t.Error("the existing blueprint changed")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "blueprints", ".tmp-*")); len(left) > 0 {
		t.Errorf("temporary folders left: %v", left)
	}
	// no home page, no folder
	empty := t.TempDir()
	if _, err := Save(dir, nil, "other", empty, SaveOptions{}); err == nil || !strings.Contains(err.Error(), "home") {
		t.Errorf("a folder without a home page: %v", err)
	}
	if _, err := Save(dir, nil, "other", filepath.Join(empty, "nope"), SaveOptions{}); err == nil {
		t.Error("a missing folder is refused")
	}
	// a folder inside the blueprints folder is not saved
	if _, err := Save(dir, nil, "again", filepath.Join(dir, "blueprints", "mine"), SaveOptions{}); err == nil {
		t.Error("the blueprints folder is not a source")
	}
}

// README.md is the home when there is no index.md.
func TestSaveReadmeHome(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "r")
	put(t, folder, map[string]string{"README.md": "# R\n\n- [Guide](guide/README.md)\n", "guide/README.md": "# Guide\n", "guide/a.md": "# A\n"})
	dir, _, err := saveTo(t, folder, "r", SaveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	b := listed(t, dir, "r")
	if len(b.Sections) != 1 || b.Sections[0].Folder != "guide" || len(b.Sections[0].Pages) != 1 {
		t.Errorf("sections = %+v", b.Sections)
	}
}

// Links are not followed: a link to a file outside, symlinked templates and a symlinked home are skipped or refused,
// and nothing is written outside the blueprints folder.
func TestSaveNoSymlinks(t *testing.T) {
	root := t.TempDir()
	secret := filepath.Join(root, "secret")
	put(t, secret, map[string]string{"stolen.yml": "id: stolen\nskeleton: |\n  # secret\n", "index.md": "# secret\n"})
	folder := handbook(t)
	if err := os.Symlink(filepath.Join(secret, "stolen.yml"), filepath.Join(folder, ".zen", "templates", "stolen.yml")); err != nil {
		t.Skip("no symlinks:", err)
	}
	if err := os.Symlink(secret, filepath.Join(folder, "linked")); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "templates")
	res, err := Save(dir, nil, "handbook", folder, SaveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range walk(t, res.Dir) {
		if strings.Contains(f, "stolen") {
			t.Errorf("a symlinked template was copied: %s", f)
		}
	}
	if m := read(t, res.Dir, "blueprint.yml"); strings.Contains(m, "stolen") || strings.Contains(m, "secret") {
		t.Errorf("manifest mentions a linked file:\n%s", m)
	}
	// a symlinked home is refused
	home := filepath.Join(t.TempDir(), "h")
	put(t, home, map[string]string{"x.md": "# x\n"})
	if err := os.Symlink(filepath.Join(secret, "index.md"), filepath.Join(home, "index.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := Save(dir, nil, "linkedhome", home, SaveOptions{}); err == nil {
		t.Error("a symlinked home page is refused")
	}
	if got := walk(t, filepath.Join(dir, "blueprints")); slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "linkedhome/") }) {
		t.Errorf("wrote a refused blueprint: %v", got)
	}
	if got := walk(t, secret); len(got) != 2 {
		t.Errorf("the linked folder changed: %v", got)
	}
}

// Titles with {{ }} are not read as placeholders.
func TestSavePlaceholderTitles(t *testing.T) {
	folder := filepath.Join(t.TempDir(), "p")
	put(t, folder, map[string]string{"index.md": "# P\n\n- [Tips {{title}}](tips/index.md)\n", "tips/index.md": "# Tips\n", "tips/a.md": "# A {{author}}\n"})
	dir, _, err := saveTo(t, folder, "p", SaveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	b := listed(t, dir, "p")
	if strings.Contains(b.Sections[0].Title, "{{") || strings.Contains(b.Sections[0].Pages[0].Title, "{{") {
		t.Errorf("placeholders survived: %+v", b.Sections[0])
	}
}
