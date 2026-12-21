package app

import (
	"slices"
	"strings"
	"testing"
)

// The menu on Windows (packaging/windows, phase 2). The spec is built for goos "windows", so this runs on every
// system; not only on Windows.

func topLabels(bar []menuItem) []string {
	var out []string
	for _, m := range bar {
		out = append(out, m.Label)
	}
	return out
}

func find(items []menuItem, label string) *menuItem {
	for i := range items {
		if items[i].Label == label {
			return &items[i]
		}
		if f := find(items[i].Children, label); f != nil {
			return f
		}
	}
	return nil
}

func TestWindowsMenuBar(t *testing.T) {
	bar := menuSpecForOS(false, allFeatures, "windows")
	if got, want := topLabels(bar), []string{"File", "Edit", "View", "Window", "Help"}; !slices.Equal(got, want) {
		t.Fatalf("menus = %v, want %v", got, want)
	}
	file := bar[0].Children
	if s := find(file, labelSettings); s == nil || s.Accel != "CmdOrCtrl+," {
		t.Errorf("File has no Settings… with Ctrl+, (%+v)", s)
	}
	if last := file[len(file)-1]; last.Label != "Exit" || last.Role != "Quit" {
		t.Errorf("File ends with %+v, want Exit (Quit)", last)
	}
	help := bar[4].Children
	if a := find(help, labelAbout); a == nil || a.Role != "About" {
		t.Errorf("Help has no About: %+v", help)
	}
	if find(help, labelCheckUpdates) == nil {
		t.Errorf("Help has no Check for Updates…: %+v", help)
	}
	// No App menu and none of its macOS items.
	for _, label := range []string{Name, "Hide " + Name, "Hide Others", "Show All", "Quit " + Name, "Zoom", labelInstallCLI} {
		if find(bar, label) != nil {
			t.Errorf("the Windows menu has %q", label)
		}
	}
}

// The items other than the App menu's are the macOS ones, with the same accelerators.
func TestWindowsMenuKeepsTheItems(t *testing.T) {
	mac := menuSpecForOS(false, allFeatures, "darwin")
	win := menuSpecForOS(false, allFeatures, "windows")
	for _, top := range []string{"File", "Edit", "View"} {
		m := find(mac, top)
		for _, it := range m.Children {
			if it.Separator {
				continue
			}
			w := find(win, it.Label)
			if w == nil || w.Accel != it.Accel {
				t.Errorf("%s › %s: Windows has %+v", top, it.Label, w)
			}
		}
	}
	for _, it := range flatten(win) {
		if strings.ContainsAny(it.Accel, "⌘⌥⇧") || strings.Contains(it.Accel, "Cmd+") {
			t.Errorf("%s has a Mac-only accelerator %q", it.Label, it.Accel)
		}
	}
}

// A build without updates has no Check for Updates…, and no separator is left in Help.
func TestWindowsMenuWithoutUpdates(t *testing.T) {
	feats := slices.DeleteFunc(slices.Clone(allFeatures), func(f string) bool { return f == "updates" })
	help := find(menuSpecForOS(false, feats, "windows"), "Help").Children
	if len(help) != 1 || help[0].Label != labelAbout {
		t.Errorf("Help = %+v, want only About", help)
	}
}

// Every other system keeps the macOS bar.
func TestOtherSystemsKeepTheMacBar(t *testing.T) {
	for _, goos := range []string{"darwin", "linux"} {
		if got := topLabels(menuSpecForOS(false, allFeatures, goos)); got[0] != Name {
			t.Errorf("%s: menus = %v", goos, got)
		}
	}
}

func flatten(items []menuItem) []menuItem {
	var out []menuItem
	for _, it := range items {
		out = append(out, it)
		out = append(out, flatten(it.Children)...)
	}
	return out
}
