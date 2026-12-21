package mcp

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestShareFile(t *testing.T) {
	gp := filepath.Join(t.TempDir(), "zenmark", "config.yml")
	if _, ok := ReadShare(gp); ok {
		t.Fatal("a share from nothing")
	}
	at := time.Now().Truncate(time.Second)
	if err := WriteShare(gp, Shared{Root: "/r", Path: "a.md", Title: "A", Text: "one", At: at}); err != nil {
		t.Fatal(err)
	}
	p := SharePath(gp)
	if filepath.Dir(p) != filepath.Dir(gp) {
		t.Errorf("path %s", p)
	}
	fi, err := os.Stat(p)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v %v", fi, err)
	}
	got, ok := ReadShare(gp)
	if !ok || got.Text != "one" || got.Root != "/r" || got.Title != "A" || !got.At.Equal(at) {
		t.Errorf("read %+v", got)
	}
	if err := WriteShare(gp, Shared{Root: "/r", Path: "b.md", Text: "two", At: at}); err != nil {
		t.Fatal(err)
	}
	if got, _ := ReadShare(gp); got.Text != "two" || got.Path != "b.md" {
		t.Errorf("replace %+v", got)
	}
	if err := RemoveShare(gp); err != nil {
		t.Fatal(err)
	}
	if _, ok := ReadShare(gp); ok {
		t.Error("still there")
	}
	if err := RemoveShare(gp); err != nil {
		t.Errorf("removing nothing: %v", err)
	}
	// a damaged file is no share
	os.WriteFile(p, []byte("{nope"), 0o600)
	if _, ok := ReadShare(gp); ok {
		t.Error("damaged file read")
	}
}
