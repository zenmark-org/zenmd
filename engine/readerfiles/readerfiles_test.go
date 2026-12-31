package readerfiles_test

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/builtins/pagetemplates"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/readerfiles"
	"github.com/zenmark-org/zenmd/engine/sitetemplates"
	"github.com/zenmark-org/zenmd/engine/workspace"
)

func mapFS(files map[string]string) fstest.MapFS {
	m := fstest.MapFS{}
	for p, text := range files {
		m[p] = &fstest.MapFile{Data: []byte(text), Mode: 0o644}
	}
	return m
}

// all are the options the apps and the command use.
func all(cfg *config.Config) []readerfiles.Option {
	return []readerfiles.Option{readerfiles.WithPlugins(builtins.Plugins()), readerfiles.WithDialects(builtins.Dialects()), readerfiles.WithConfig(cfg)}
}

func needed(t *testing.T, fsys fs.FS, exclude []string) readerfiles.List {
	t.Helper()
	l, err := readerfiles.Needed(fsys, exclude, all(nil)...)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func same(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if want == nil {
		want = []string{}
	}
	if got == nil {
		got = []string{}
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n got  %q\n want %q", what, got, want)
	}
}

// guard fails the test when a folder that is left out is read.
type guard struct {
	fstest.MapFS
	t *testing.T
}

func (g guard) ReadDir(name string) ([]fs.DirEntry, error) {
	for i, seg := range strings.Split(name, "/") {
		if name != "." && readerfiles.SkipDir(seg, i == 0) {
			g.t.Errorf("read the left-out folder %s", name)
		}
	}
	return g.MapFS.ReadDir(name)
}

func TestSkipsFolders(t *testing.T) {
	files := map[string]string{
		".zenmd.yml": "version: 1\n", "README.md": "# Home\n", "docs/exports/kept.md": "# K\n",
		".git/config.yml": "x: 1\n", "vendor/a.md": "# V\n", "exports/html/a.md": "# E\n", "sub/.cache/a.md": "# C\n",
		"sub/node_modules/a.md": "# N\n",
	}
	for i := range 5000 {
		files[fmt.Sprintf("node_modules/p%d/README.md", i)] = "# n\n"
	}
	l := needed(t, guard{mapFS(files), t}, nil)
	same(t, "pages", l.Pages, ".zenmd.yml", "README.md", "docs/exports/kept.md")
	same(t, "referenced", l.Referenced)
	if l.Skipped != 0 {
		t.Errorf("skipped %d: what is not visited is not counted", l.Skipped)
	}
}

// The copy of the folder rule must not drift from the engine's page scan.
func TestSkipDirAgreesWithWorkspace(t *testing.T) {
	names := []string{".git", ".x", "node_modules", "vendor", "exports", "docs", "Exports", "vendors"}
	dir := t.TempDir()
	for _, n := range names {
		for _, p := range []string{n + "/a.md", "sub/" + n + "/a.md"} {
			f := filepath.Join(dir, filepath.FromSlash(p))
			if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(f, []byte("# A\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	w, err := workspace.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	pages, err := w.Files()
	if err != nil {
		t.Fatal(err)
	}
	l := needed(t, os.DirFS(dir), nil)
	slices.Sort(pages)
	same(t, "pages as the engine lists them", l.Pages, pages...)
}

func TestWantedByExtension(t *testing.T) {
	for p, want := range map[string]readerfiles.Step{
		"a.md": 1, "a.MARKDOWN": 1, "d/a.yml": 1, "a.yaml": 1, "a.csv": 1, "a.tsv": 1, "a.json": 1, "a.lini": 1, "a.mmd": 1,
		".zenmd.yml": 1, "d/.zen.yml": 1, ".zen-templates.yml": 1,
		"a.png": 3, "a.JPG": 3, "a.jpeg": 3, "a.gif": 3, "a.webp": 3, "a.svg": 3, "a.avif": 3, "a.heic": 3, "a.pdf": 3,
		"firmware/main.c": 0, "enclosure/box.FCStd": 0, "a.zip": 0, "a.py": 0, "a.txt": 0, "Makefile": 0, "md": 0,
		".secret.yml": 0, ".DS_Store": 0, "node_modules/a.md": 0, "sub/vendor/a.png": 0, "exports/a.pdf": 0, ".git/a.md": 0,
	} {
		got, ok := readerfiles.Wanted(p)
		if got != want || ok != (want != 0) {
			t.Errorf("%s: step %d %v, want %d", p, got, ok, want)
		}
	}
	l := needed(t, mapFS(map[string]string{"a.md": "# A\n", "firmware/main.c": "x", "enclosure/box.FCStd": "x", "a.zip": "x", "p.png": "x"}), nil)
	same(t, "pages", l.Pages, "a.md")
	same(t, "pictures", l.Pictures, "p.png")
	if l.Skipped != 3 {
		t.Errorf("skipped %d, want 3", l.Skipped)
	}
}

func TestReferences(t *testing.T) {
	refs := []string{
		"link.txt", "image.bin", "root.txt", "my file.txt", "dir/sub.txt", "up.txt", "auto/html.txt", "auto/link.txt",
		"code/inc.py", "code/lit.py", "code/block.py", "fig.tif", "d/x.lini.bak", "board.layout", "parts.ods", "api.raw",
		"table.dat", "dl.bin", "dl2.bin", "nested/note.py", "inbody.bin", "front.tif", "myst/inc.py", "myst/pic.tif", "myst/note.bin",
		"snip/part.md", "snip/deep.py",
	}
	files := map[string]string{
		"d/page.md": "---\ncover: ../front.tif\n---\n# P\n\n[a](/link.txt) ![b](../image.bin#frag) [r](/root.txt?x=1) " +
			"[s](../my%20file.txt) [t](../dir/sub.txt) [u](x/../../up.txt)\n\n<img src=\"../auto/html.txt\"> <a href='../auto/link.txt'>x</a>\n\n" +
			":::include{file=/code/inc.py}\n:::\n\n:::literalinclude{file=../code/lit.py}\n:::\n\n```literalinclude\n:file: /code/block.py\n```\n\n" +
			":::figure{src=../fig.tif}\nCaption [n](../nested/note.py)\n:::\n\n```lini x.lini.bak\n```\n\n" +
			":::breadboard{src=/board.layout}\n:::\n\n:::bom{src=/parts.ods}\n:::\n\n:::openapi{file=/api.raw}\n:::\n\n" +
			"```csv-table T\n:file: ../table.dat\n```\n\nGet :download[/dl.bin] and :download[two <../dl2.bin>].\n\n" +
			":::note\n![x](../inbody.bin)\n:::\n\n:::include{file=../snip/part.md}\n:::\n\n" +
			"A sample:\n\n```md\n![no](../not/this.py)\n```\n\n`[no](../not/that.py)`\n",
		"snip/part.md":  "![d](deep.py)\n",
		"myst.md":       "# M\n\n```{literalinclude} myst/inc.py\n```\n\n```{figure} myst/pic.tif\n```\n\n```{note}\n[x](myst/note.bin)\n```\n",
		".zenmd.yml":    "version: 1\nmarkdown:\n  dialects: [myst]\n",
		"not/this.py":   "x",
		"not/that.py":   "x",
		"unused/one.py": "x",
	}
	for _, r := range refs {
		if _, ok := files[r]; !ok {
			files[r] = "x"
		}
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte(files[".zenmd.yml"]), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readerfiles.References(mapFS(files), []string{"d/page.md", "myst.md"}, all(config.Load("", dir))...)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range refs {
		if !slices.Contains(got, r) && !slices.Contains(got, "d/"+r) {
			t.Errorf("missing %s", r)
		}
	}
	for _, r := range []string{"not/this.py", "not/that.py", "unused/one.py"} {
		if slices.Contains(got, r) {
			t.Errorf("%s is in a code sample or not named", r)
		}
	}
	if !slices.IsSorted(got) || len(slices.Compact(slices.Clone(got))) != len(got) {
		t.Errorf("not sorted and without doubles: %q", got)
	}
}

func TestReferencesStayInFolder(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("s"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(outside, "folder")
	write := func(name, text string) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("sub/a.md", "# A\n\n[o](../../secret.txt) [p](/../secret.txt) [q](%2e%2e/%2e%2e/secret.txt) "+
		"[h](https://example.com/x.txt) [s](//host/x.txt) [m](mailto:a@example.com) [k](link.txt) [d](linked/secret.txt) "+
		"[dir](../sub) [dir2](../data/) [g](../.git/config) [n](../node_modules/x.txt) [in](../sub/../data/ok.txt)\n\n"+
		":::include{file=../../secret.txt}\n:::\n")
	write("data/ok.txt", "ok")
	write(".git/config", "x")
	write("node_modules/x.txt", "x")
	linked := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(dir, "sub", "link.txt")) == nil &&
		os.Symlink(outside, filepath.Join(dir, "sub", "linked")) == nil
	l := needed(t, os.DirFS(dir), nil)
	same(t, "referenced", l.Referenced, "data/ok.txt")
	if !linked {
		t.Log("no symlinks here")
	}
	refs, err := readerfiles.References(os.DirFS(dir), []string{"sub/a.md"})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range refs {
		if strings.HasPrefix(r, "..") || strings.HasPrefix(r, "/") || strings.Contains(r, "example.com") {
			t.Errorf("leaves the folder: %s", r)
		}
	}
}

func TestExcludeUnlessReferenced(t *testing.T) {
	l := needed(t, mapFS(map[string]string{
		".zenmd.yml":         "version: 1\n",
		"a.md":               "# A\n\n![x](private/used.png) [n](private/note.md) ![y](seen.png)\n",
		"private/note.md":    "# N\n\n[c](code.py)\n",
		"private/code.py":    "x",
		"private/used.png":   "x",
		"private/unused.png": "x",
		"private/unused.md":  "# U\n\n[s](../stray.py)\n",
		"private/unused.yml": "a: 1\n",
		"seen.png":           "x",
		"stray.py":           "x",
	}), []string{"private/**", "**/*.yml"})
	same(t, "pages", l.Pages, ".zenmd.yml", "a.md")
	same(t, "referenced", l.Referenced, "private/code.py", "private/note.md")
	same(t, "pictures", l.Pictures, "private/used.png", "seen.png")
	if l.Skipped != 4 {
		t.Errorf("skipped %d, want 4", l.Skipped)
	}
}

func TestReferenceCap(t *testing.T) {
	var b strings.Builder
	for i := range 12000 {
		fmt.Fprintf(&b, "[x](f%d.txt)\n\n", i)
	}
	fsys := mapFS(map[string]string{"a.md": b.String()})
	refs, err := readerfiles.References(fsys, []string{"a.md"})
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 10000 {
		t.Errorf("%d references, want 10000", len(refs))
	}
	if l := needed(t, fsys, nil); len(l.Warnings) != 1 {
		t.Errorf("warnings %q", l.Warnings)
	}
}

func TestElectronicsExample(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	list, _ := sitetemplates.Builtins(builtins.SiteTemplates())
	i := slices.IndexFunc(list, func(tp sitetemplates.Template) bool { return tp.ID == "electronics" })
	if i < 0 {
		t.Fatal("no electronics blueprint")
	}
	tp := list[i]
	tp.PageSource = pagetemplates.FS
	dir := filepath.Join(t.TempDir(), "Lamp")
	if _, err := sitetemplates.Create(tp, dir, map[string]string{"title": "My lamp", "author": "Ana", "examples": "true"}); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"firmware/src/main.c": "int main(void) { return 0; }\n", "hardware/kicad/lamp.kicad_pcb": "(pcb)\n",
		"hardware/kicad/lamp.kicad_sch": "(sch)\n", "firmware/tools/flash.py": "print(1)\n",
		"docs/wiki/flash.md": "# Flashing\n\n:::literalinclude{file=/firmware/tools/flash.py}\n:::\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cfg := config.Load("", dir)
	l, err := readerfiles.Needed(os.DirFS(dir), nil, all(cfg)...)
	if err != nil {
		t.Fatal(err)
	}
	copied := slices.Concat(l.Pages, l.Referenced, l.Pictures)
	for _, want := range []string{".zenmd.yml", "hardware/parts.yml", "hardware/breadboard/led.breadboard.yml", "firmware/tools/flash.py"} {
		if !slices.Contains(copied, want) {
			t.Errorf("%s is not copied", want)
		}
	}
	for _, not := range []string{"firmware/src/main.c", "hardware/kicad/lamp.kicad_pcb", "hardware/kicad/lamp.kicad_sch", "renders/lib/studio.py", "Makefile"} {
		if slices.Contains(copied, not) {
			t.Errorf("%s is copied", not)
		}
	}
	if !slices.Contains(l.Referenced, "firmware/tools/flash.py") {
		t.Errorf("referenced %q", l.Referenced)
	}
	t.Logf("pages %d, referenced %d %q, pictures %d, skipped %d", len(l.Pages), len(l.Referenced), l.Referenced, len(l.Pictures), l.Skipped)
}
