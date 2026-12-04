package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

var downloadable = []string{
	"report.pdf", "a.zip", "a.tgz", "a.tar.gz", "a.gz", "a.tar", "d.csv", "d.tsv", "d.json", "c.yaml", "c.yml", "n.txt",
	"s.xlsx", "d.docx", "s.pptx", "b.epub", "a.mp3", "v.mp4", "a.wav", "m.stl", "m.step", "m.stp", "b.kicad_pcb", "UP.PDF", "my files/ü report.pdf",
}

var refused = []string{
	"a.exe", "a.dmg", "a.pkg", "a.msi", "a.sh", "a.command", "a.bat", "a.app", "a.html", "a.htm", "a.xhtml", "a.js", "a.mjs", "a.xml", "a.wasm",
	"a.docm", "a.xlsm", "a.jar", "a.py", "a.pdf.exe", "noext",
}

func downloadFixture(t *testing.T) (*Workspace, string) {
	t.Helper()
	files := map[string]string{
		".git/config.zip": "g", ".secret.pdf": "s", "sub/.hidden.csv": "h", "node_modules/x/a.zip": "n", "vendor/a.zip": "v",
		"exports/html/site.zip": "e", "run.sh": "#!/bin/sh", "page.html": "<script>", "docs/note.md": "x", "logo.png": "png",
	}
	for _, n := range append(append([]string{}, downloadable...), refused...) {
		files[n] = "data:" + n
	}
	return fixture(t, files)
}

func TestIsDownload(t *testing.T) {
	for _, n := range downloadable {
		if !IsDownload(n) {
			t.Errorf("IsDownload(%q) = false", n)
		}
	}
	for _, n := range append(refused, "a.png", "a.md", "a.svg") {
		if IsDownload(n) {
			t.Errorf("IsDownload(%q) = true", n)
		}
	}
}

func TestAssetOpensDownloads(t *testing.T) {
	w, _ := downloadFixture(t)
	for _, rel := range downloadable {
		f, err := w.Asset(rel)
		if err != nil {
			t.Errorf("Asset(%q): %v", rel, err)
			continue
		}
		f.Close()
	}
	for _, rel := range refused {
		f, err := w.Asset(rel)
		if !errors.Is(err, ErrNotAsset) {
			t.Errorf("Asset(%q) = %v, want ErrNotAsset", rel, err)
		}
		if f != nil {
			f.Close()
		}
	}
}

func TestDownloadsAreInsideAndVisible(t *testing.T) {
	w, root := downloadFixture(t)
	for _, rel := range []string{".git/config.zip", ".secret.pdf", "sub/.hidden.csv", "node_modules/x/a.zip", "vendor/a.zip", "exports/html/site.zip", "../x.pdf", "sub/../../x.pdf", "/etc/hosts.txt"} {
		f, err := w.Asset(rel)
		if err == nil {
			f.Close()
			t.Errorf("Asset(%q) opened", rel)
		}
		if l := w.ResolveLink("docs/note.md", "/"+rel); l.Kind != "broken" {
			t.Errorf("ResolveLink(%q) = %+v, want broken", rel, l)
		}
	}
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "secret.pdf"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(outside, "hidden.pdf"), []byte("x"), 0o644)
	if err := os.Symlink(filepath.Join(outside, "secret.pdf"), filepath.Join(root, "leak.pdf")); err != nil {
		t.Fatal(err)
	}
	// symlinks to a script, to a hidden file and into a hidden folder
	for name, target := range map[string]string{"s.pdf": "run.sh", "h.pdf": ".secret.pdf", "g.zip": ".git/config.zip", "w.zip": "page.html"} {
		if err := os.Symlink(filepath.Join(root, target), filepath.Join(root, name)); err != nil {
			t.Fatal(err)
		}
	}
	for _, rel := range []string{"leak.pdf", "s.pdf", "h.pdf", "g.zip", "w.zip"} {
		f, err := w.Asset(rel)
		if err == nil {
			f.Close()
			t.Errorf("Asset(%q) through a symlink opened", rel)
		}
		if l := w.ResolveLink("docs/note.md", "/"+rel); l.Kind != "broken" {
			t.Errorf("ResolveLink(%q) = %+v, want broken", rel, l)
		}
	}
}

func TestResolveLinkDownload(t *testing.T) {
	w, _ := downloadFixture(t)
	l := w.ResolveLink("docs/note.md", "../report.pdf?x=1#p2")
	if l.Kind != "download" || l.Path != "report.pdf" || l.Anchor != "p2" || l.Version == "" {
		t.Errorf("link = %+v", l)
	}
	if l := w.ResolveLink("docs/note.md", "../my%20files/%C3%BC%20report.pdf"); l.Kind != "download" || l.Path != "my files/ü report.pdf" {
		t.Errorf("link = %+v", l)
	}
	if l := w.ResolveLink("docs/note.md", "../logo.png"); l.Kind != "asset" {
		t.Errorf("an image stays an asset: %+v", l)
	}
	for _, n := range refused {
		if l := w.ResolveLink("docs/note.md", "/"+n); l.Kind != "broken" {
			t.Errorf("ResolveLink(%q) = %+v, want broken", n, l)
		}
	}
}
