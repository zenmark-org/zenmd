//go:build windows

package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

// The upward search for .zenmd.yml and .git stops at the user's profile
// folder: a marker in the profile itself, or above it, is not a project.
func TestWindowsMarkerSearchStopsAtTheProfile(t *testing.T) {
	h := home(t)
	write(t, filepath.Join(h, ".zenmd.yml")) // in the profile: not a project
	write(t, filepath.Join(h, "Docs", "deep", "a.md"))
	start := filepath.Join(h, "Docs", "deep")
	if r, found := findRoot(start); found || r != start {
		t.Errorf("findRoot = %q, %v; want %q, false", r, found, start)
	}
	// Below the profile a marker is found.
	write(t, filepath.Join(h, "Docs", ".git", "HEAD"))
	if r, found := findRoot(start); !found || r != filepath.Join(h, "Docs") {
		t.Errorf("findRoot = %q, %v; want the Docs folder", r, found)
	}
}

// The profile in another case, or by its 8.3 name, is still the profile.
func TestWindowsMarkerSearchProfileCase(t *testing.T) {
	h := home(t)
	write(t, filepath.Join(h, "p", "a.md"))
	write(t, filepath.Join(strings.ToLower(filepath.Dir(h)), ".git", "HEAD")) // above the profile
	start := filepath.Join(strings.ToUpper(h), "p")
	if r, found := findRoot(start); found {
		t.Errorf("findRoot(%q) = %q, found; a marker above the profile counted", start, r)
	}
}

// A folder on another drive than the profile has no search at all.
func TestWindowsMarkerSearchOtherDrive(t *testing.T) {
	home(t)
	other := `Z:\nowhere`
	if r, found := findRoot(other); found || r != other {
		t.Errorf("findRoot(%q) = %q, %v", other, r, found)
	}
}

// Paths come out with "/" as pages, whatever the OS prints.
func TestWindowsResolvePageUsesSlashes(t *testing.T) {
	h := home(t)
	write(t, filepath.Join(h, "proj", ".zenmd.yml"))
	write(t, filepath.Join(h, "proj", "docs", "a.md"))
	dir, page, err := resolve(filepath.Join(h, "proj", "docs", "a.md"), h, false)
	if err != nil || dir != filepath.Join(h, "proj") || page != "docs/a.md" {
		t.Errorf("resolve = %q %q %v", dir, page, err)
	}
}
