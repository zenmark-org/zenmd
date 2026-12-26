package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/spelling"
)

// spellingEnv gives a throwaway settings folder, no Vale and an install that needs no network. It returns the path of
// config.yml, an empty folder to run in, and a folder of dictionary files.
func spellingEnv(t *testing.T) (config, work, src string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("AppData", filepath.Join(home, "AppData"))
	base, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	oldVale, oldInstall := valeTrial, installLanguage
	t.Cleanup(func() { valeTrial, installLanguage = oldVale, oldInstall })
	valeTrial = func() spelling.Try { return nil }
	src = t.TempDir()
	put(t, filepath.Join(src, "ro.aff"), "SET UTF-8\n")
	put(t, filepath.Join(src, "ro.dic"), "1\nx\n")
	put(t, filepath.Join(src, "words.txt"), "word\n")
	installLanguage = func(ctx context.Context, s spelling.Store, id string, try spelling.Try) (spelling.Language, error) {
		if id != "ro" {
			return spelling.Language{}, errors.New("not offered")
		}
		return s.Add(ctx, filepath.Join(src, "ro.dic"), id, "Romanian", try)
	}
	return filepath.Join(base, "zenmark", "config.yml"), t.TempDir(), src
}

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func text(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

func TestInstallTurnsOn(t *testing.T) {
	cfg, work, src := spellingEnv(t)
	put(t, cfg, "# mine\nversion: 1\n")
	r := run(t, work, nil, "spelling", "install", "ro")
	if r.code != 0 || r.launched || r.stderr != "" {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Installed Romanian", "all folders", "Vale was not found"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("missing %q in %q", want, r.stdout)
		}
	}
	if got := text(cfg); got != "# mine\nversion: 1\nspelling:\n  languages: [en, ro]\n" {
		t.Errorf("config %q", got)
	}
	// Again: nothing is doubled. A second language goes next to it.
	run(t, work, nil, "spelling", "install", "ro")
	r = run(t, work, nil, "spelling", "add", filepath.Join(src, "words.txt"), "--name", "My words", "--id=mine")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := text(cfg); got != "# mine\nversion: 1\nspelling:\n  languages: [en, ro, mine]\n" {
		t.Errorf("config %q", got)
	}
}

func TestRemove(t *testing.T) {
	cfg, work, _ := spellingEnv(t)
	run(t, work, nil, "spelling", "install", "ro")
	r := run(t, work, nil, "spelling", "remove", "ro")
	if r.code != 0 || !strings.Contains(r.stdout, "Removed Romanian") {
		t.Fatalf("%+v", r)
	}
	if got := text(cfg); got != "spelling:\n  languages: [en]\n" {
		t.Errorf("config %q", got)
	}
	for _, id := range []string{"en", "ro", "../x"} {
		if r := run(t, work, nil, "spelling", "remove", id); r.code != 1 || r.stderr == "" {
			t.Errorf("remove %s: %+v", id, r)
		}
	}
	// Removing the only language goes back to the default, not to spelling off.
	run(t, work, nil, "spelling", "install", "ro")
	run(t, work, nil, "spelling", "use", "ro")
	run(t, work, nil, "spelling", "remove", "ro")
	if got := text(cfg); strings.Contains(got, "languages") {
		t.Errorf("config %q", got)
	}
}

func TestUse(t *testing.T) {
	cfg, work, _ := spellingEnv(t)
	if r := run(t, work, nil, "spelling", "use", "ro"); r.code != 1 || !strings.Contains(r.stderr, "zenmd spelling install ro") {
		t.Fatalf("%+v", r)
	}
	run(t, work, nil, "spelling", "install", "ro")
	if r := run(t, work, nil, "spelling", "use", "ro", "--folder"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := text(filepath.Join(work, ".zenmd.yml")); got != "spelling:\n  languages: [ro]\n" {
		t.Errorf("folder %q", got)
	}
	if r := run(t, work, nil, "spelling", "use", "en"); r.code != 0 || text(cfg) != "spelling:\n  languages: [en]\n" {
		t.Errorf("%+v %q", r, text(cfg))
	}
}

func TestSpellingList(t *testing.T) {
	cfg, work, _ := spellingEnv(t)
	r := run(t, work, nil, "spelling", "list")
	if r.code != 0 || !strings.Contains(r.stdout, "English") || !strings.Contains(r.stdout, "Romanian") || !strings.Contains(r.stdout, "not installed") {
		t.Fatalf("%+v", r)
	}
	put(t, cfg, "spelling: {languages: [en, fr]}\n")
	r = run(t, work, nil, "spelling", "list", "--json")
	var list []struct {
		ID            string
		Installed, On bool
	}
	if err := json.Unmarshal([]byte(r.stdout), &list); err != nil {
		t.Fatalf("%v: %q", err, r.stdout)
	}
	got := ""
	for _, l := range list {
		got += l.ID
		if l.Installed {
			got += "+installed"
		}
		if l.On {
			got += "+on"
		}
		got += " "
	}
	if got != "en+installed+on ro fr+on " {
		t.Errorf("list %q", got)
	}
	put(t, filepath.Join(work, ".vale.ini"), "MinAlertLevel = error\n")
	if r := run(t, work, nil, "spelling", "list"); !strings.Contains(r.stdout, ".vale.ini") {
		t.Errorf("no word about .vale.ini: %+v", r)
	}
}

func TestSpellingUsage(t *testing.T) {
	_, work, src := spellingEnv(t)
	for _, args := range [][]string{
		{}, {"nope"}, {"install"}, {"install", "ro", "fr"}, {"add"}, {"remove"}, {"use"}, {"list", "x"},
		{"list", "--folder"}, {"install", "ro", "--name", "x"}, {"add", "a.dic", "--name"}, {"--nope"},
	} {
		if r := run(t, work, nil, append([]string{"spelling"}, args...)...); r.code != 2 {
			t.Errorf("%q: %+v", args, r)
		}
	}
	// A refused file: one line, exit 1.
	r := run(t, work, nil, "spelling", "add", filepath.Join(src, "nope.dic"))
	if r.code != 1 || strings.Count(r.stderr, "\n") != 1 {
		t.Errorf("%+v", r)
	}
	if r := run(t, work, nil, "help"); !strings.Contains(r.stdout, "zenmd spelling install") {
		t.Error("help lacks spelling")
	}
}
