package updates

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStateFile(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "updates.json")
	if s := LoadState(p); s.Seen != "" || s.Installing != nil {
		t.Errorf("missing file: %+v", s)
	}
	want := Saved{Seen: "0.9.1", Installing: &Pending{Version: "0.9.1", Notes: "Fixes."}}
	if err := SaveState(p, want); err != nil {
		t.Fatal(err)
	}
	got := LoadState(p)
	if got.Seen != "0.9.1" || got.Installing == nil || got.Installing.Notes != "Fixes." {
		t.Errorf("round trip: %+v", got)
	}
	os.WriteFile(p, []byte("{broken"), 0o600)
	if s := LoadState(p); s.Seen != "" {
		t.Errorf("a damaged file must read as empty: %+v", s)
	}
	if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
}

func TestInstallNote(t *testing.T) {
	old := NotePath
	noteFile := filepath.Join(t.TempDir(), "note.txt")
	NotePath = func() string { return noteFile }
	t.Cleanup(func() { NotePath = old })
	if ReadNote() != "" {
		t.Error("a note from nowhere")
	}
	writeNote("The update could not be installed.")
	if ReadNote() != "The update could not be installed." {
		t.Errorf("note: %q", ReadNote())
	}
	ClearNote()
	if ReadNote() != "" {
		t.Error("the note was not cleared")
	}
}
