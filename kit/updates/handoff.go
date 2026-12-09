package updates

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// How `zenmd update` and the running app find each other: two small files in the app's state folder.
// The app writes running.pid while it runs. The command line, when it finds the app running, checks and
// stages the update and writes ready.json; the app picks it up and installs it when it quits.

// Ready is a checked update, staged and waiting for the app to quit.
type Ready struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
	Date    string `json:"date"`
	DMG     string `json:"dmg"`
	App     string `json:"app"`
}

// MarkRunning records that the app with this pid is running.
func MarkRunning(dir string, pid int) error {
	return writeAtomic(filepath.Join(dir, "running.pid"), []byte(strconv.Itoa(pid)))
}

// ClearRunning removes the marker.
func ClearRunning(dir string) { os.Remove(filepath.Join(dir, "running.pid")) }

// AppRunning reports whether the marker names a process that is alive.
func AppRunning(dir string) bool {
	b, err := os.ReadFile(filepath.Join(dir, "running.pid"))
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return false
	}
	err = syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// WriteReady hands a staged update to the running app.
func WriteReady(dir string, r Ready) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(dir, "ready.json"), b)
}

// ReadReady reads what the command line handed over.
func ReadReady(dir string) (Ready, bool) {
	b, err := os.ReadFile(filepath.Join(dir, "ready.json"))
	if err != nil {
		return Ready{}, false
	}
	var r Ready
	if json.Unmarshal(b, &r) != nil || !IsSemver(r.Version) || r.App == "" {
		return Ready{}, false
	}
	return r, true
}

// ClearReady removes the hand-over.
func ClearReady(dir string) { os.Remove(filepath.Join(dir, "ready.json")) }
