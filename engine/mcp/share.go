package mcp

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/zenmark-org/zenmd/internal/atomicfile"
)

// Shared is the selection a user shared with agents (Share with Agents): the folder it is from, the page, the
// page's title, the text and the time. The app writes it, `zenmd mcp` reads it; it lives in one file.
type Shared struct {
	Root  string    `json:"root"`
	Path  string    `json:"path"`
	Title string    `json:"title"`
	Text  string    `json:"text"`
	At    time.Time `json:"at"`
}

// shareFile is the name of the share, in Zenmark's own state folder: the folder of config.yml.
const shareFile = "shared-selection.json"

// SharePath is where the share is kept, beside the global config.yml (globalPath).
func SharePath(globalPath string) string {
	return filepath.Join(filepath.Dir(globalPath), shareFile)
}

// WriteShare replaces the share: one file, written atomically, readable by the user only.
func WriteShare(globalPath string, s Shared) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return atomicfile.Write(SharePath(globalPath), b)
}

// ReadShare reads the share; false when there is none or the file is damaged.
func ReadShare(globalPath string) (Shared, bool) {
	b, err := os.ReadFile(SharePath(globalPath))
	if err != nil {
		return Shared{}, false
	}
	var s Shared
	if json.Unmarshal(b, &s) != nil {
		return Shared{}, false
	}
	return s, true
}

// RemoveShare stops sharing: it removes the file; there being none is not an error.
func RemoveShare(globalPath string) error {
	if err := os.Remove(SharePath(globalPath)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
