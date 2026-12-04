package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/zenmark-org/zenmd/kit/desktop"
	"github.com/zenmark-org/zenmd/kit/desktop/installcli"
)

// Zenmark > Install Command Line Tool… (issue #43) links the zenmd inside the
// running app bundle into ~/.local/bin (or a folder the user picks), the same
// code as build/darwin/installcli (task install). When the link is there it
// offers Uninstall instead.
const (
	labelInstallCLI   = "Install Command Line Tool…"
	labelUninstallCLI = "Uninstall Command Line Tool…"
)

// cliToolAvailable: macOS only, and not in the App Store build, which cannot
// write outside its container.
func cliToolAvailable() bool {
	return runtime.GOOS == "darwin" && desktop.Channel() != "appstore"
}

// cliDialogs are the dialogs the install flow shows.
type cliDialogs interface {
	// Ask shows a question with these buttons (the first is the default);
	// it returns the one pressed, "" when closed.
	Ask(title, msg string, buttons ...string) string
	Info(title, msg string)
	Warn(title, msg string)
	// PickFolder shows the folder panel; "" on cancel.
	PickFolder(title string) (string, error)
}

// cliTool is the install flow. The fields are set for tests.
type cliTool struct {
	d     cliDialogs
	exe   string        // the running executable
	home  string        // the user's home folder
	shell string        // $SHELL, to name the profile file
	path  func() string // this process's PATH
}

func newCLITool(d cliDialogs) cliTool {
	exe, _ := os.Executable()
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	home, _ := os.UserHomeDir()
	return cliTool{d: d, exe: exe, home: home, shell: os.Getenv("SHELL"), path: func() string { return os.Getenv("PATH") }}
}

func (c cliTool) defaultDir() string { return filepath.Join(c.home, ".local", "bin") }

// label is the menu item's text: Uninstall when the default folder has our link.
func (c cliTool) label() string {
	if (installcli.Linker{Dir: c.defaultDir()}).State() == installcli.Ours {
		return labelUninstallCLI
	}
	return labelInstallCLI
}

const (
	btnInstall   = "Install"
	btnChoose    = "Choose Folder…"
	btnUninstall = "Uninstall"
	btnCancel    = "Cancel"
	cliTitle     = "Command Line Tool"
)

// Run asks, links or unlinks, and says what happened. It blocks on dialogs:
// call it off the main thread.
func (c cliTool) Run() {
	target, ok := installcli.BundleTarget(c.exe)
	if !ok {
		c.d.Warn(cliTitle, "The command line tool can only be installed from Zenmark.app. Open the app from your Applications folder and try again.")
		return
	}
	dir := c.defaultDir()
	l := installcli.Linker{Dir: dir, Target: target}
	if l.State() == installcli.Ours {
		if c.d.Ask("Uninstall Command Line Tool", "Remove zenmd from "+c.show(dir)+"?", btnUninstall, btnCancel) != btnUninstall {
			return
		}
		r := l.Uninstall()
		c.report(r, "Removed zenmd from "+c.show(dir)+".")
		return
	}
	switch c.d.Ask("Install Command Line Tool", "Link zenmd into "+c.show(dir)+"?\n\nThe link points into this app, so it keeps working after updates.", btnInstall, btnChoose, btnCancel) {
	case btnInstall:
	case btnChoose:
		picked, err := c.d.PickFolder("Choose a folder for zenmd")
		if err != nil {
			c.d.Warn(cliTitle, err.Error())
			return
		}
		if picked == "" {
			return
		}
		dir = picked
		l.Dir = dir
	default:
		return
	}
	if l.State() == installcli.Foreign {
		c.d.Warn(cliTitle, c.show(filepath.Join(dir, "zenmd"))+" is not a link into Zenmark.app (another tool?), so it was left alone. Choose another folder, or remove that file yourself first.")
		return
	}
	r := l.Install()
	if r.Err != nil {
		c.d.Warn(cliTitle, r.Err.Error())
		return
	}
	msg := "Linked zenmd into " + c.show(dir) + ".\n\n"
	if c.onPath(dir) {
		msg += c.show(dir) + " is on your PATH. Open a new terminal and run zenmd version."
	} else {
		msg += c.show(dir) + " is not on your PATH. Add this line to " + profileFile(c.shell) + ", then open a new terminal:\n\n" + installcli.ProfileLine(dir, c.home)
	}
	c.d.Info(cliTitle, msg)
}

// report shows an Uninstall result.
func (c cliTool) report(r installcli.Report, ok string) {
	switch {
	case r.Err != nil:
		c.d.Warn(cliTitle, r.Err.Error())
	case len(r.Warnings) > 0:
		c.d.Warn(cliTitle, strings.Join(r.Warnings, "\n"))
	default:
		c.d.Info(cliTitle, ok)
	}
}

// show writes a path inside the home folder with ~.
func (c cliTool) show(p string) string {
	if c.home != "" {
		if rel, err := filepath.Rel(c.home, p); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return p
}

// profileFile names the file that sets the PATH for shell.
func profileFile(shell string) string {
	switch filepath.Base(shell) {
	case "zsh", ".":
		return "~/.zshrc"
	case "bash":
		return "~/.bash_profile"
	}
	return "your shell profile"
}

// profileFiles are the shell startup files looked at for a PATH line.
var profileFiles = []string{".zshenv", ".zprofile", ".zshrc", ".bash_profile", ".bashrc", ".profile"}

// profileMentions reports whether a shell startup file in home names dir, as a
// path or with $HOME or ~. An app opened from the Finder does not have the PATH
// of a terminal, and the App Store rules (and ours) do not let it start the
// user's shell to ask, so this reads the files instead.
func profileMentions(home, dir string) bool {
	forms := []string{dir}
	if rel, err := filepath.Rel(home, dir); home != "" && err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
		rel = filepath.ToSlash(rel)
		forms = append(forms, "$HOME/"+rel, "${HOME}/"+rel, "~/"+rel)
	}
	for _, f := range profileFiles {
		b, err := os.ReadFile(filepath.Join(home, f))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(b), "\n") {
			if t := strings.TrimSpace(line); strings.HasPrefix(t, "#") || !strings.Contains(t, "PATH") {
				continue
			}
			for _, form := range forms {
				if strings.Contains(line, form) {
					return true
				}
			}
		}
	}
	return false
}

// onPath: dir is on this process's PATH, or a shell startup file puts it there.
func (c cliTool) onPath(dir string) bool {
	return installcli.OnPath(dir, c.path()) || profileMentions(c.home, dir)
}

// wailsCLIDialogs shows the flow's dialogs natively, attached to the main window.
type wailsCLIDialogs struct {
	app *application.App
	win *application.WebviewWindow
}

func (w wailsCLIDialogs) Ask(title, msg string, buttons ...string) string {
	answer := make(chan string, len(buttons)+1)
	dlg := w.app.Dialog.Question().SetTitle(title).SetMessage(msg)
	for i, b := range buttons {
		btn := dlg.AddButton(b).OnClick(func() { answer <- b })
		if i == 0 {
			dlg.SetDefaultButton(btn)
		}
		if b == btnCancel {
			dlg.SetCancelButton(btn)
		}
	}
	dlg.AttachToWindow(w.win).Show()
	return <-answer
}

func (w wailsCLIDialogs) Info(title, msg string) {
	w.app.Dialog.Info().SetTitle(title).SetMessage(msg).AttachToWindow(w.win).Show()
}

func (w wailsCLIDialogs) Warn(title, msg string) {
	w.app.Dialog.Warning().SetTitle(title).SetMessage(msg).AttachToWindow(w.win).Show()
}

func (w wailsCLIDialogs) PickFolder(title string) (string, error) {
	return w.app.Dialog.OpenFile().SetTitle(title).CanChooseDirectories(true).CanChooseFiles(false).
		CanCreateDirectories(true).AttachToWindow(w.win).PromptForSingleSelection()
}
