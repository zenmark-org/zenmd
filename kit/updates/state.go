package updates

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Pending is an update the app has started to install, so the next start can say it was updated.
type Pending struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
}

// Saved is the app's own record of updates: the newest version it has ever seen (for the rollback check)
// and the update it is installing. It is app state, not configuration.
type Saved struct {
	Seen       string   `json:"seen,omitempty"`
	Installing *Pending `json:"installing,omitempty"`
}

// LoadState reads the state file; a missing or damaged file is empty state.
func LoadState(path string) Saved {
	var s Saved
	if b, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(b, &s) != nil {
			return Saved{}
		}
	}
	return s
}

// SaveState writes the state file atomically, private to the user.
func SaveState(path string, s Saved) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return writeAtomic(path, b)
}

func writeAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	_, werr := tmp.Write(b)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp.Name())
		if werr != nil {
			return werr
		}
		return cerr
	}
	if err := os.Chmod(tmp.Name(), 0o600); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// NotePath is where the install helper leaves a note when an install failed; the next launch shows it.
var NotePath = func() string {
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "zenmark", "updates", "install-note.txt")
}

func writeNote(s string) { _ = writeAtomic(NotePath(), []byte(s)) }

// ReadNote is the note of a failed install, or "".
func ReadNote() string {
	b, err := os.ReadFile(NotePath())
	if err != nil {
		return ""
	}
	return string(b)
}

// ClearNote removes the note.
func ClearNote() { os.Remove(NotePath()) }
