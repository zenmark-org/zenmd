package catalog

import (
	"crypto/ed25519"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPackIndexRoundTrip(t *testing.T) {
	env := testEnv(t)
	src := filepath.Join(t.TempDir(), "techdocs")
	writeFile(t, filepath.Join(src, "blueprint.yml"), []byte(blueprintYML("techdocs", "2.4.0", "requires:\n  layouts: [docs]\n  plugins: [codeblock]\ntemplates: [how-to]\n")))
	writeFile(t, filepath.Join(src, "README.md"), []byte("# hi\n"))
	writeFile(t, filepath.Join(src, ".DS_Store"), []byte("junk"))
	writeFile(t, filepath.Join(src, "img/a.png"), []byte("png"))
	out := t.TempDir()

	p, err := PackFolder(src, out)
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "techdocs" || p.Kind != "blueprint" || p.Version != "2.4.0" || p.Name == "" || p.SHA256 == "" || p.Size == 0 {
		t.Fatalf("%+v", p)
	}
	if strings.Join(p.Requires.Layouts, ",") != "docs" || strings.Join(p.Requires.Plugins, ",") != "codeblock" || strings.Join(p.Requires.Templates, ",") != "how-to" {
		t.Errorf("requires: %+v", p.Requires)
	}
	archive := filepath.Join(out, "techdocs-2.4.0.tar.gz")
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	// Deterministic: packing again gives the same bytes.
	out2 := t.TempDir()
	p2, err := PackFolder(src, out2)
	if err != nil || p2.SHA256 != p.SHA256 {
		t.Errorf("not reproducible: %v %v", p2.SHA256, err)
	}

	// The publisher sets the url (and the zen range); the index is built and signed.
	p.URL, p.Requires.Zen = "https://example.test/techdocs-2.4.0.tar.gz", ">=0.7.0"
	pub, priv := keyPair(t)
	index, sig, err := BuildIndex([]Pack{p}, "acme", priv)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyIndex(index, sig, []ed25519.PublicKey{pub}); err != nil {
		t.Fatal(err)
	}
	idx, err := ParseIndex(index)
	if err != nil || idx.Source != "acme" || len(idx.Packs) != 1 || time.Since(idx.Generated) > time.Minute {
		t.Fatalf("%+v %v", idx, err)
	}
	if string(sig) == string(index) || strings.Contains(string(index), string(priv)) {
		t.Error("key or signature leaked into the index")
	}
	if c := Choose(env, idx.Packs, "techdocs"); c.Best == nil {
		t.Fatalf("does not fit: %q", c.Needs)
	}

	// The entry of the index installs the archive.
	if _, err := InstallArchive(env, data, &idx.Packs[0], "acme"); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(bp(env, "techdocs"), "img/a.png")) || exists(filepath.Join(bp(env, "techdocs"), ".DS_Store")) {
		t.Error("installed files")
	}

	// Unsigned: no signature.
	if _, sig, err := BuildIndex([]Pack{p}, "acme", nil); err != nil || sig != nil {
		t.Errorf("unsigned: %v %v", sig, err)
	}
	// Refused entries.
	noURL := p
	noURL.URL = "http://example.test/x.tar.gz"
	if _, _, err := BuildIndex([]Pack{noURL}, "acme", priv); err == nil {
		t.Error("an http url was accepted")
	}
	if _, _, err := BuildIndex([]Pack{p, p}, "acme", priv); err == nil {
		t.Error("a duplicate was accepted")
	}
}

func TestPackFolderRefuses(t *testing.T) {
	for name, mk := range map[string]func(dir string){
		"script":   func(dir string) { writeFile(t, filepath.Join(dir, "x.js"), []byte("x")) },
		"symlink":  func(dir string) { _ = os.Symlink("blueprint.yml", filepath.Join(dir, "l.md")) },
		"big file": func(dir string) { writeFile(t, filepath.Join(dir, "big.md"), make([]byte, MaxFile+1)) },
		"manifest": func(dir string) { writeFile(t, filepath.Join(dir, "blueprint.yml"), []byte("id: x\n")) },
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "x")
			writeFile(t, filepath.Join(dir, "blueprint.yml"), []byte(blueprintYML("x", "1.0.0", "")))
			mk(dir)
			out := t.TempDir()
			if _, err := PackFolder(dir, out); err == nil {
				t.Fatal("packed")
			}
			if !empty(out) {
				t.Error("an archive was written")
			}
		})
	}
	// A page template pack.
	dir := filepath.Join(t.TempDir(), "how-to")
	writeFile(t, filepath.Join(dir, "template.yml"), []byte(pageYML("how-to", "1.2.0")))
	p, err := PackFolder(dir, t.TempDir())
	if err != nil || p.Kind != "page" || p.Version != "1.2.0" {
		t.Errorf("%+v %v", p, err)
	}
}
