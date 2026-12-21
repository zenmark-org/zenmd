package catalog

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackArchiveShape(t *testing.T) {
	env := testEnv(t)
	data := tarGz(t, blueprintPack("techdocs", "2.4.0", "")...)
	want := entryOf(data, "techdocs", "blueprint", "2.4.0")
	p, err := PrepareArchive(env, data, &want)
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != "techdocs" || p.Kind != "blueprint" || p.Version != "2.4.0" || strings.Join(p.Files, ",") != "README.md,blueprint.yml" {
		t.Errorf("%+v", p)
	}
	p.Close()
	if !empty(env.TempDir) {
		t.Error("Close left the scratch folder behind")
	}

	// A page template: one template.yml.
	pd := tarGz(t, pagePack("how-to", "1.2.0")...)
	pw := entryOf(pd, "how-to", "page", "1.2.0")
	pp, err := PrepareArchive(env, pd, &pw)
	if err != nil || pp.Kind != "page" {
		t.Fatalf("page: %+v %v", pp, err)
	}
	pp.Close()

	// Without an entry (a local archive) the folder name stands for the id.
	if p, err = PrepareArchive(env, data, nil); err != nil {
		t.Fatal(err)
	} else {
		p.Close()
	}

	bad := map[string]struct {
		data []byte
		want Pack
	}{
		"entry id differs":      {data, withID(want, "other")},
		"entry version differs": {data, withVersion(want, "2.4.1")},
		"entry kind differs":    {data, withKind(want, "page")},
		"manifest id differs from the folder": {tarGz(t,
			file("techdocs/blueprint.yml", blueprintYML("other", "2.4.0", ""))), Pack{}},
		"manifest version differs": {tarGz(t,
			file("techdocs/blueprint.yml", blueprintYML("techdocs", "9.9.9", ""))), want},
		"blueprint.yml and template.yml": {tarGz(t,
			file("techdocs/blueprint.yml", blueprintYML("techdocs", "2.4.0", "")),
			file("techdocs/template.yml", pageYML("techdocs", "2.4.0"))), Pack{}},
		"no manifest":          {tarGz(t, file("techdocs/README.md", "x")), Pack{}},
		"unknown manifest key": {tarGz(t, file("techdocs/blueprint.yml", blueprintYML("techdocs", "2.4.0", "bogus: 1\n"))), Pack{}},
		"page with other files": {tarGz(t,
			file("how-to/template.yml", pageYML("how-to", "1.2.0")), file("how-to/extra.md", "x")), Pack{}},
		"page without a name": {tarGz(t, file("how-to/template.yml", "id: how-to\nversion: 1.0.0\n")), Pack{}},
	}
	for name, c := range bad {
		var w *Pack
		if c.want.ID != "" {
			w = &c.want
		}
		if c.want.ID != "" && w != nil && (name == "manifest version differs") {
			cc := c.want
			cc.SHA256, cc.Size = "", 0 // only the manifest is under test
			w = &cc
		}
		if _, err := PrepareArchive(env, c.data, w); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if !empty(env.TempDir) {
		t.Error("a refused archive left the scratch folder behind")
	}
}

func withID(p Pack, v string) Pack      { p.ID = v; return p }
func withVersion(p Pack, v string) Pack { p.Version = v; return p }
func withKind(p Pack, v string) Pack    { p.Kind = v; return p }

func TestArchiveRules(t *testing.T) {
	base := blueprintPack("techdocs", "2.4.0", "")
	with := func(more ...tf) []tf { return append(append([]tf(nil), base...), more...) }
	many := with()
	for i := 0; i < MaxEntries; i++ { // base has 2, so this is over the limit
		many = append(many, file(fmt.Sprintf("techdocs/p%03d.md", i), "x"))
	}
	exactly := with()
	for i := 0; i < MaxEntries-len(base); i++ {
		exactly = append(exactly, file(fmt.Sprintf("techdocs/p%03d.md", i), "x"))
	}
	zeros := func(n int) string { return strings.Repeat("\x00", n) }
	bomb := with()
	for i := 0; i < 6; i++ { // 6 x 1 MB: each file is allowed, the sum is not; it packs to a few KB
		bomb = append(bomb, file(fmt.Sprintf("techdocs/b%d.txt", i), zeros(MaxFile)))
	}

	cases := []struct {
		name    string
		entries []tf
		want    string // part of the error
	}{
		{"parent folder", with(file("techdocs/../../evil.md", "x")), "unsafe"},
		{"parent folder at the top", with(file("../evil.md", "x")), "unsafe"},
		{"absolute path", with(file("/tmp/evil.md", "x")), "unsafe"},
		{"backslash", with(file(`techdocs\evil.md`, "x")), "unsafe"},
		{"symlink", with(tf{name: "techdocs/l.md", typ: tar.TypeSymlink, link: "/etc/passwd"}), "link"},
		{"hard link", with(tf{name: "techdocs/h.md", typ: tar.TypeLink, link: "techdocs/README.md"}), "link"},
		{"character device", with(tf{name: "techdocs/dev.md", typ: tar.TypeChar}), "special"},
		{"block device", with(tf{name: "techdocs/blk.md", typ: tar.TypeBlock}), "special"},
		{"fifo", with(tf{name: "techdocs/fifo.md", typ: tar.TypeFifo}), "special"},
		{"shell script", with(file("techdocs/run.sh", "#!/bin/sh")), "not allowed"},
		{"javascript", with(file("techdocs/x.js", "x")), "not allowed"},
		{"tengo", with(file("techdocs/x.tengo", "x")), "not allowed"},
		{"no extension", with(file("techdocs/tool", "x")), "not allowed"},
		{"upper case extension that is not allowed", with(file("techdocs/x.JS", "x")), "not allowed"},
		{"too many entries", many, "entries"},
		{"file over 1 MB", with(file("techdocs/big.md", zeros(MaxFile+1))), "1 MB"},
		{"gzip bomb", bomb, "5 MB"},
		{"duplicate path", with(file("techdocs/README.md", "again")), "twice"},
		{"names that differ only in case", with(file("techdocs/readme.md", "x")), "case"},
		{"file where a folder is", with(file("techdocs/a", "x"), file("techdocs/a/b.md", "x")), ""},
		{"empty archive", nil, "empty"},
		{"only folders", []tf{{name: "techdocs/", typ: tar.TypeDir}}, "empty"},
		{"only .DS_Store", []tf{file("techdocs/.DS_Store", "x")}, "empty"},
		{"two top-level folders", with(file("other/x.md", "x")), "one folder"},
		{"top-level folders that differ in case", with(file("TechDocs/x.md", "x")), "one folder"},
		{"a file at the top", with(file("README.md", "x")), "one folder"},
		{"folder name is not an id", []tf{file("Tech Docs/blueprint.yml", blueprintYML("techdocs", "1.0.0", ""))}, "id"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			env := testEnv(t)
			outside := filepath.Join(filepath.Dir(env.TempDir), "evil.md")
			p, err := PrepareArchive(env, tarGz(t, c.entries...), nil)
			if err == nil {
				p.Close()
				t.Fatal("accepted")
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %q does not mention %q", err, c.want)
			}
			if !empty(env.TempDir) {
				t.Error("scratch folder left behind")
			}
			if exists(outside) || exists(filepath.Join(env.TempDir, "evil.md")) || !empty(env.TemplatesDir) {
				t.Error("something was written")
			}
		})
	}

	t.Run("exactly 500 entries", func(t *testing.T) {
		env := testEnv(t)
		p, err := PrepareArchive(env, tarGz(t, exactly...), nil)
		if err != nil {
			t.Fatal(err)
		}
		p.Close()
	})

	t.Run("5 MB packed", func(t *testing.T) {
		env := testEnv(t)
		junk := make([]byte, MaxPacked+1)
		_, _ = rand.Read(junk)
		if _, err := PrepareArchive(env, junk, nil); err == nil || !strings.Contains(err.Error(), "5 MB") {
			t.Errorf("%v", err)
		}
	})

	t.Run("not a gzip file", func(t *testing.T) {
		if _, err := PrepareArchive(testEnv(t), []byte("plain text"), nil); err == nil {
			t.Error("accepted")
		}
	})

	t.Run("gzip bomb after the end of the tar", func(t *testing.T) {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		for _, e := range base {
			_ = tw.WriteHeader(&tar.Header{Name: e.name, Mode: 0o644, Size: int64(len(e.body)), Typeflag: tar.TypeReg})
			_, _ = tw.Write([]byte(e.body))
		}
		_ = tw.Close()
		_, _ = gz.Write(make([]byte, 20<<20)) // 20 MB of zeros that no tar entry accounts for
		_ = gz.Close()
		if _, err := PrepareArchive(testEnv(t), buf.Bytes(), nil); err == nil || !strings.Contains(err.Error(), "5 MB") {
			t.Errorf("%v", err)
		}
	})

	t.Run(".DS_Store is skipped", func(t *testing.T) {
		env := testEnv(t)
		p, err := PrepareArchive(env, tarGz(t, with(file("techdocs/.DS_Store", "junk"), file("techdocs/sub/.DS_Store", "junk"))...), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		for _, f := range p.Files {
			if strings.Contains(f, "DS_Store") {
				t.Errorf("%s was kept", f)
			}
		}
	})

	t.Run("allowed extensions", func(t *testing.T) {
		env := testEnv(t)
		var es []tf
		for i, ext := range []string{"yml", "yaml", "md", "txt", "png", "jpg", "jpeg", "gif", "webp", "svg", "PNG"} {
			es = append(es, file(fmt.Sprintf("techdocs/f%d.%s", i, ext), "x"))
		}
		p, err := PrepareArchive(env, tarGz(t, with(es...)...), nil)
		if err != nil {
			t.Fatal(err)
		}
		p.Close()
	})

	t.Run("a dotfile such as .zenmd.yml", func(t *testing.T) {
		env := testEnv(t)
		p, err := PrepareArchive(env, tarGz(t, with(file("techdocs/.zenmd.yml", "title: x\n"))...), nil)
		if err != nil {
			t.Fatal(err)
		}
		p.Close()
	})
}
