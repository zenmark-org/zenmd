package catalog

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// tf is one entry of a test archive. typ 0 is a regular file.
type tf struct {
	name, body, link string
	typ              byte
}

func file(name, body string) tf { return tf{name: name, body: body} }

// tarGz makes a .tar.gz of the entries, as written, with no checks.
func tarGz(t testing.TB, entries ...tf) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: 0o644, Typeflag: e.typ, Linkname: e.link}
		if h.Typeflag == 0 {
			h.Typeflag = tar.TypeReg
		}
		if h.Typeflag == tar.TypeReg {
			h.Size = int64(len(e.body))
		}
		if h.Typeflag == tar.TypeDir {
			h.Mode = 0o755
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func blueprintYML(id, version string, extra string) string {
	return fmt.Sprintf("id: %s\nname: Name of %s\nversion: %s\n%s", id, id, version, extra)
}

func pageYML(id, version string) string {
	return fmt.Sprintf("id: %s\nname: Name of %s\nversion: %s\nskeleton: |\n  # {{title}}\n", id, id, version)
}

// blueprintPack is the entries of a good blueprint archive.
func blueprintPack(id, version, extra string) []tf {
	return []tf{
		file(id+"/blueprint.yml", blueprintYML(id, version, extra)),
		file(id+"/README.md", "# "+id+" "+version+"\n"),
	}
}

func pagePack(id, version string) []tf { return []tf{file(id+"/template.yml", pageYML(id, version))} }

func entryOf(data []byte, id, kind, version string) Pack {
	sum := sha256.Sum256(data)
	return Pack{ID: id, Kind: kind, Version: version, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data))}
}

// testEnv is an Env whose templates folder and scratch folder are temporary.
func testEnv(t testing.TB) Env {
	t.Helper()
	root := t.TempDir()
	scratch := filepath.Join(root, "scratch")
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	return Env{
		TemplatesDir: filepath.Join(root, "templates"),
		TempDir:      scratch,
		AppVersion:   "0.8.0",
		Layouts:      []string{"docs", "landing"},
		Plugins:      []string{"codeblock", "diagram"},
	}
}

func writeFile(t testing.TB, p string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFile(t testing.TB, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

// empty reports whether dir has nothing in it (or does not exist).
func empty(dir string) bool {
	es, err := os.ReadDir(dir)
	return err != nil || len(es) == 0
}
