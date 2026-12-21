//go:build windows

package config

import (
	"path/filepath"
	"testing"
)

// The global config is %AppData%\zenmark\config.yml, and the templates folder
// is next to it.
func TestWindowsGlobalPathIsInAppData(t *testing.T) {
	appdata := filepath.Join(t.TempDir(), "AppData", "Roaming")
	t.Setenv("APPDATA", appdata)
	got, err := GlobalPath()
	if want := filepath.Join(appdata, "zenmark", "config.yml"); err != nil || got != want {
		t.Errorf("GlobalPath = %q, %v; want %q", got, err, want)
	}
}

func TestWindowsTemplatesFolderIsNextToTheConfig(t *testing.T) {
	appdata := filepath.Join(t.TempDir(), "AppData", "Roaming")
	t.Setenv("APPDATA", appdata)
	g, err := GlobalPath()
	if err != nil {
		t.Fatal(err)
	}
	dir, warns := Load("", "").TemplatesDir(filepath.Dir(g))
	if len(warns) > 0 {
		t.Fatal(warns)
	}
	if want := filepath.Join(filepath.Dir(g), "templates"); dir != want {
		t.Errorf("TemplatesDir = %q, want %q", dir, want)
	}
}

// templates: dir accepts ~\ and ~/ for the profile folder, a drive path, and
// a path relative to the config folder.
func TestWindowsTemplatesDirForms(t *testing.T) {
	profile := t.TempDir()
	t.Setenv("USERPROFILE", profile)
	cfg := t.TempDir()
	for yml, want := range map[string]string{
		`"~\\notes\\tpl"`:           filepath.Join(profile, "notes", "tpl"),
		`~/notes/tpl`:               filepath.Join(profile, "notes", "tpl"),
		`'` + profile + `\abs\tpl'`: filepath.Join(profile, "abs", "tpl"),
		`sub\tpl`:                   filepath.Join(cfg, "sub", "tpl"),
	} {
		g := write(t, filepath.Join(cfg, "config.yml"), "templates:\n  dir: "+yml+"\n")
		got, warns := Load(g, "").TemplatesDir(cfg)
		if len(warns) != 0 || got != want {
			t.Errorf("%s -> %q %v, want %q", yml, got, warns, want)
		}
	}
}
