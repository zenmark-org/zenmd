package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setup(t *testing.T, notes string) (dir, dmg, notesFile string) {
	t.Helper()
	dir = t.TempDir()
	dmg = filepath.Join(dir, "Zenmark-0.9.1.dmg")
	os.WriteFile(dmg, []byte("not really a disk image"), 0o644)
	notesFile = filepath.Join(dir, "notes.md")
	os.WriteFile(notesFile, []byte(notes), 0o644)
	return
}

func TestManifestFromRelease(t *testing.T) {
	dir, dmg, notes := setup(t, "Fixes the sidebar.\nAnd more.\n\n### Added\n- a thing\n")
	out := filepath.Join(dir, "update.json")
	var so, se bytes.Buffer
	code := run([]string{"-version", "0.9.1", "-dmg", dmg, "-notes", notes, "-min-system", "13.0", "-date", "2026-12-20", "-o", out}, &so, &se)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, se.String())
	}
	var m struct {
		Version, Date, Notes, URL, SHA256, MinimumSystem string
		Size                                              int64
	}
	b, _ := os.ReadFile(out)
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("not really a disk image"))
	if m.Version != "0.9.1" || m.Date != "2026-12-20" || m.SHA256 != hex.EncodeToString(sum[:]) || m.Size != 23 || m.MinimumSystem != "13.0" ||
		m.URL != "https://github.com/zenmark-org/zenmd/releases/download/v0.9.1/Zenmark-0.9.1.dmg" {
		t.Errorf("%+v", m)
	}
	if m.Notes != "Fixes the sidebar.\nAnd more." {
		t.Errorf("notes (the first paragraph): %q", m.Notes)
	}
}

func TestManifestNotes(t *testing.T) {
	// Only a heading in the first paragraph: the first 4 KB of the section.
	long := "### Added\n\n" + strings.Repeat("é", 3000)
	if got := notesFrom(long); len(got) > 4096 || !strings.HasPrefix(got, "### Added") || strings.ContainsRune(got, '�') {
		t.Errorf("heading only: %d bytes, valid=%v", len(got), !strings.ContainsRune(got, '�'))
	}
	if got := notesFrom("A very long first paragraph " + strings.Repeat("x", 6000)); len(got) != 4096 {
		t.Errorf("long paragraph: %d", len(got))
	}
	if got := notesFrom("\n\n"); got != "" {
		t.Errorf("empty: %q", got)
	}
}

func TestManifestRefuses(t *testing.T) {
	dir, dmg, notes := setup(t, "n")
	var so, se bytes.Buffer
	for _, args := range [][]string{
		{"-version", "latest", "-dmg", dmg, "-notes", notes},
		{"-version", "0.9.1", "-dmg", filepath.Join(dir, "missing.dmg"), "-notes", notes},
		{"-version", "0.9.1", "-dmg", dmg, "-notes", notes, "-min-system", "new"},
		{"-version", "0.9.1", "-notes", notes},
	} {
		if code := run(args, &so, &se); code == 0 {
			t.Errorf("%v accepted", args)
		}
	}
	// Without -o it writes to stdout.
	so.Reset()
	if code := run([]string{"-version", "0.9.1", "-dmg", dmg, "-notes", notes, "-date", "2026-12-20"}, &so, &se); code != 0 || !strings.Contains(so.String(), `"version":"0.9.1"`) {
		t.Errorf("stdout: %d %q", code, so.String())
	}
}
