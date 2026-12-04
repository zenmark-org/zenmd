package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// cliFake answers the questions of the install flow from a script.
type cliFake struct {
	answers []string // for Ask, in order
	picked  string   // for PickFolder
	asked   []string // the messages of Ask
	infos   []string
	warns   []string
}

func (f *cliFake) Ask(title, msg string, buttons ...string) string {
	f.asked = append(f.asked, title+"|"+msg+"|"+strings.Join(buttons, ","))
	if len(f.answers) == 0 {
		return ""
	}
	a := f.answers[0]
	f.answers = f.answers[1:]
	return a
}
func (f *cliFake) Info(title, msg string) { f.infos = append(f.infos, msg) }
func (f *cliFake) Warn(title, msg string) { f.warns = append(f.warns, msg) }
func (f *cliFake) PickFolder(title string) (string, error) {
	return f.picked, nil
}

// cliSetup makes a fake app bundle, a home folder and a tool wired to both.
func cliSetup(t *testing.T, d *cliFake, pathEnv string) (c cliTool, home, target string) {
	t.Helper()
	root := t.TempDir()
	macos := filepath.Join(root, "Zenmark.app", "Contents", "MacOS")
	if err := os.MkdirAll(macos, 0o755); err != nil {
		t.Fatal(err)
	}
	target = filepath.Join(macos, "zenmd")
	if err := os.WriteFile(target, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	home = filepath.Join(root, "home")
	return cliTool{d: d, exe: target, home: home, shell: "/bin/zsh", path: func() string { return pathEnv }}, home, target
}

func TestInstallCLIDefaultFolder(t *testing.T) {
	d := &cliFake{answers: []string{"Install"}}
	c, home, target := cliSetup(t, d, "/usr/bin")
	if c.label() != labelInstallCLI {
		t.Fatalf("label %q", c.label())
	}
	c.Run()
	link := filepath.Join(home, ".local", "bin", "zenmd")
	if got, err := os.Readlink(link); err != nil || got != target {
		t.Fatalf("link %q, %v", got, err)
	}
	if len(d.infos) != 1 || !strings.Contains(d.infos[0], `export PATH="$HOME/.local/bin:$PATH"`) || !strings.Contains(d.infos[0], ".zshrc") {
		t.Errorf("not on the PATH, but the message is %v", d.infos)
	}
	if c.label() != labelUninstallCLI {
		t.Errorf("label after install %q", c.label())
	}
}

func TestInstallCLIOnPath(t *testing.T) {
	d := &cliFake{answers: []string{"Install"}}
	var home string
	c, home, _ := cliSetup(t, d, "")
	c.path = func() string { return "/usr/bin" + string(os.PathListSeparator) + filepath.Join(home, ".local", "bin") }
	c.Run()
	if len(d.infos) != 1 || strings.Contains(d.infos[0], "export PATH") || !strings.Contains(d.infos[0], "on your PATH") {
		t.Errorf("message %v", d.infos)
	}
}

func TestInstallCLIChosenFolder(t *testing.T) {
	d := &cliFake{answers: []string{"Choose Folder…"}}
	c, home, target := cliSetup(t, d, "/usr/bin")
	d.picked = filepath.Join(filepath.Dir(home), "tools")
	c.Run()
	if got, _ := os.Readlink(filepath.Join(d.picked, "zenmd")); got != target {
		t.Fatalf("link %q", got)
	}
	if _, err := os.Lstat(filepath.Join(home, ".local", "bin", "zenmd")); err == nil {
		t.Error("also linked into the default folder")
	}
	if !strings.Contains(d.infos[0], `export PATH="`+d.picked+`:$PATH"`) {
		t.Errorf("message %v", d.infos)
	}
}

func TestInstallCLICancel(t *testing.T) {
	for _, answer := range []string{"Cancel", ""} {
		d := &cliFake{answers: []string{answer}}
		c, home, _ := cliSetup(t, d, "")
		c.Run()
		if _, err := os.Lstat(filepath.Join(home, ".local")); err == nil {
			t.Errorf("answer %q created the folder", answer)
		}
		if len(d.infos)+len(d.warns) != 0 {
			t.Errorf("answer %q showed %v %v", answer, d.infos, d.warns)
		}
	}
	d := &cliFake{answers: []string{"Choose Folder…"}} // the folder panel cancelled
	c, home, _ := cliSetup(t, d, "")
	c.Run()
	if _, err := os.Lstat(filepath.Join(home, ".local")); err == nil {
		t.Error("a cancelled panel installed")
	}
}

func TestUninstallCLI(t *testing.T) {
	d := &cliFake{answers: []string{"Install"}}
	c, home, _ := cliSetup(t, d, "/usr/bin")
	c.Run()
	d.answers = []string{"Uninstall"}
	c.Run()
	if _, err := os.Lstat(filepath.Join(home, ".local", "bin", "zenmd")); err == nil {
		t.Fatal("link still there")
	}
	if c.label() != labelInstallCLI {
		t.Errorf("label %q", c.label())
	}
	// Cancelled: the link stays.
	d.answers = []string{"Install"}
	c.Run()
	d.answers = []string{"Cancel"}
	c.Run()
	if _, err := os.Lstat(filepath.Join(home, ".local", "bin", "zenmd")); err != nil {
		t.Error("cancel removed the link")
	}
}

func TestInstallCLINeverOverwritesForeign(t *testing.T) {
	d := &cliFake{answers: []string{"Install"}}
	c, home, _ := cliSetup(t, d, "")
	dir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "zenmd"), []byte("mine"), 0o755); err != nil {
		t.Fatal(err)
	}
	if c.label() != labelInstallCLI {
		t.Errorf("label %q", c.label())
	}
	c.Run()
	if b, _ := os.ReadFile(filepath.Join(dir, "zenmd")); string(b) != "mine" {
		t.Fatalf("overwritten: %q", b)
	}
	if len(d.warns) != 1 || !strings.Contains(d.warns[0], "not a link into Zenmark.app") {
		t.Errorf("warnings %v", d.warns)
	}
}

func TestInstallCLINotInBundle(t *testing.T) {
	d := &cliFake{answers: []string{"Install"}}
	c, home, _ := cliSetup(t, d, "")
	c.exe = filepath.Join(filepath.Dir(home), "bin", "zenmd")
	c.Run()
	if len(d.warns) != 1 || !strings.Contains(d.warns[0], "Zenmark.app") {
		t.Errorf("warnings %v", d.warns)
	}
	if _, err := os.Lstat(filepath.Join(home, ".local")); err == nil {
		t.Error("linked a binary outside the app")
	}
}

func TestProfileFile(t *testing.T) {
	for shell, want := range map[string]string{"/bin/zsh": "~/.zshrc", "/bin/bash": "~/.bash_profile", "/opt/homebrew/bin/fish": "your shell profile", "": "~/.zshrc"} {
		if got := profileFile(shell); got != want {
			t.Errorf("profileFile(%q) = %q, want %q", shell, got, want)
		}
	}
}

func TestProfileMentions(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".local", "bin")
	if profileMentions(home, dir) {
		t.Fatal("no profile files")
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(home, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".zshrc", "# export PATH=\"$HOME/.local/bin:$PATH\"\nalias x=y\n")
	if profileMentions(home, dir) {
		t.Error("a comment counts")
	}
	write(".zshrc", "export PATH=\"$HOME/.local/bin:$PATH\"\n")
	if !profileMentions(home, dir) {
		t.Error("$HOME form missed")
	}
	write(".zshrc", "")
	write(".profile", "PATH=~/.local/bin:$PATH\n")
	if !profileMentions(home, dir) {
		t.Error("~ form missed")
	}
	if profileMentions(home, filepath.Join(home, "other")) {
		t.Error("another folder matched")
	}
}

func TestInstallCLIOnPathByProfile(t *testing.T) {
	d := &cliFake{answers: []string{"Install"}}
	c, home, _ := cliSetup(t, d, "/usr/bin")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".zshrc"), []byte("export PATH=\"$HOME/.local/bin:$PATH\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c.Run()
	if len(d.infos) != 1 || strings.Contains(d.infos[0], "export PATH") {
		t.Errorf("message %v", d.infos)
	}
}

func TestMenuHasInstallCLI(t *testing.T) {
	has := func(items []menuItem) bool {
		for _, top := range items {
			if top.Label != Name {
				continue
			}
			for _, it := range top.Children {
				if it.Label == labelInstallCLI {
					return true
				}
			}
		}
		return false
	}
	if got := has(menuSpecFor(false, allFeatures)); got != cliToolAvailable() {
		t.Errorf("menu has the item: %v, available: %v", got, cliToolAvailable())
	}
	if cliToolAvailable() {
		rs := rows(menuSpec(false))
		i := slices.Index(rs, "Settings… [CmdOrCtrl+,]")
		if i < 0 || rs[i+1] != labelInstallCLI {
			t.Errorf("the item follows Settings: %v", rs[:i+2])
		}
	}
}
