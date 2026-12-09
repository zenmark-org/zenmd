package cli

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/kit/updates"
)

// zenmd update (specs/app/updates, 15-17): the command-line side of Zenmark's updates, and the hidden
// __install-update helper the app starts when it quits. The root main.go sends both here; the
// command-line-only build refuses the first and never has the second.

// InstallUpdateArg is the hidden mode that swaps a checked app in once the running one has quit:
// zenmd __install-update <pid> <staged app> <target app>. It is dispatched before the arguments are parsed,
// like scriptplugins.HostArg, and prints nothing but errors.
const InstallUpdateArg = "__install-update"

const releasesURL = "https://github.com/zenmark-org/zenmd/releases"

// ExitUpdateAvailable is the exit status of `zenmd update --check` when a newer version is available.
const ExitUpdateAvailable = 10

// installHelper is the swap; tests replace it.
var installHelper = updates.Install

// updateDeps is everything `zenmd update` touches outside itself; tests fake it.
type updateDeps struct {
	Version  string
	Exe      string
	System   string
	Keys     []ed25519.PublicKey
	CacheDir string // downloaded DMGs and checked copies, <version>/
	StateDir string // updates.json, running.pid, ready.json (shared with the app)

	Fetch    updates.FetchFunc
	Download func(ctx context.Context, m updates.Manifest, cacheDir string, progress func(done, total int64)) (string, error)
	Verify   func(dmg, stageDir string, want updates.Identity) (string, error)
	Identity func(exe string) (updates.Identity, error)
	Install  func(staged, target string) error
	Writable func(target string) bool
}

// defaultUpdateDeps are the real ones: the built-in keys, the release feed, the app's own folders.
func defaultUpdateDeps() updateDeps {
	exe, _ := os.Executable()
	d := updateDeps{
		Version: Version, Exe: exe, Keys: updates.BuiltInKeys(),
		Verify: updates.VerifyApp, Identity: updates.RunningIdentity, Install: func(staged, target string) error { return updates.InstallQuiet(0, staged, target) }, Writable: updates.FolderWritable,
	}
	d.System = updates.SystemVersion()
	if gp, err := config.GlobalPath(); err == nil {
		d.StateDir = filepath.Join(filepath.Dir(gp), "updates")
	}
	if c, err := os.UserCacheDir(); err == nil {
		d.CacheDir = filepath.Join(c, "zenmark", "updates")
	}
	updates.UserAgent = "Zenmark/" + Version
	d.Fetch = func(ctx context.Context) ([]byte, []byte, error) {
		return updates.Fetch(ctx, http.DefaultClient, updates.FeedBase)
	}
	d.Download = func(ctx context.Context, m updates.Manifest, cache string, progress func(int64, int64)) (string, error) {
		return updates.Download(ctx, http.DefaultClient, m, cache, progress)
	}
	return d
}

// runUpdate is `zenmd update [--check] [--yes]`. Exit status: 0 up to date or done, 10 an update is
// available (--check), 1 an error, 2 a wrong command line or the command-line-only build.
func runUpdate(args []string, stdin io.Reader, stdout, stderr io.Writer, d updateDeps) int {
	if BuildKind == "command line" {
		fmt.Fprintf(stderr, "zenmd update is part of the Zenmark app; on this system, download a new release from %s\n", releasesURL)
		return 2
	}
	var check, yes bool
	for _, a := range args {
		switch a {
		case "--check":
			check = true
		case "--yes", "-y":
			yes = true
		default:
			if strings.HasPrefix(a, "-") {
				return fail(stderr, usageError("unknown option "+a+" for update"))
			}
			return fail(stderr, usageError("unexpected argument "+a+" for update"))
		}
	}
	ctx := context.Background()
	statePath := filepath.Join(d.StateDir, "updates.json")
	saved := updates.LoadState(statePath)

	res, err := updates.Check(ctx, d.Fetch, d.Keys, d.System, d.Version, saved.Seen)
	if err != nil {
		var ce *updates.CheckError
		switch {
		case errors.Is(err, updates.ErrNoKeys):
			fmt.Fprintf(stderr, "zenmd: %s\n", updates.ErrNoKeys)
		case errors.As(err, &ce):
			fmt.Fprintf(stderr, "zenmd: %s\n", ce.Message)
		default:
			fmt.Fprintf(stderr, "zenmd: %s\n", updates.MsgNotChecked)
		}
		return 1
	}
	m := res.Manifest
	if v := updates.Max(saved.Seen, m.Version); v != saved.Seen && d.StateDir != "" {
		saved.Seen = v
		_ = updates.SaveState(statePath, saved)
	}
	if !res.Newer {
		fmt.Fprintf(stdout, "Zenmark %s — up to date\n", d.Version)
		return 0
	}
	line := fmt.Sprintf("Zenmark %s — %s is available", d.Version, m.Version)
	if m.Date != "" {
		line += " (" + m.Date + ")"
	}
	fmt.Fprintln(stdout, line)
	if m.Notes != "" {
		fmt.Fprintf(stdout, "\n%s\n", strings.TrimSpace(m.Notes))
	}
	if check {
		return ExitUpdateAvailable
	}

	target := updates.AppBundle(d.Exe)
	id, _ := d.Identity(d.Exe)
	why := updates.CannotInstall(d.Version, d.Exe, id)
	if why == "" && (target == "" || !d.Writable(target)) {
		why = "folder not writable"
	}
	if why != "" {
		fmt.Fprintf(stderr, "zenmd: Zenmark %s is available, but this copy cannot update itself (%s). Download it from %s/latest\n", m.Version, why, releasesURL)
		return 1
	}
	if !yes {
		fmt.Fprintf(stdout, "\nDownload and install Zenmark %s? [y/N] ", m.Version)
		answer, _ := bufio.NewReader(stdin).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
			fmt.Fprintln(stdout, "\nNot installed.")
			return 0
		}
		fmt.Fprintln(stdout)
	}

	dmg, err := d.Download(ctx, m, d.CacheDir, nil)
	if err != nil {
		fmt.Fprintf(stderr, "zenmd: the update could not be downloaded: %v\n", err)
		return 1
	}
	want := id
	want.Version = m.Version
	staged, err := d.Verify(dmg, filepath.Join(d.CacheDir, m.Version), want)
	if err != nil {
		fmt.Fprintf(stderr, "zenmd: the downloaded update was rejected: %v\n", err)
		return 1
	}
	if updates.AppRunning(d.StateDir) {
		if err := updates.WriteReady(d.StateDir, updates.Ready{Version: m.Version, Notes: m.Notes, Date: m.Date, DMG: dmg, App: staged}); err != nil {
			fmt.Fprintf(stderr, "zenmd: could not tell Zenmark about the update: %v\n", err)
			return 1
		}
		fmt.Fprintln(stdout, "Zenmark will update when you quit it")
		return 0
	}
	if err := d.Install(staged, target); err != nil {
		fmt.Fprintf(stderr, "zenmd: the update could not be installed: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Updated Zenmark to %s\n", m.Version)
	return 0
}

// runInstallUpdate is the hidden helper: __install-update <pid> <staged app> <target app>.
func runInstallUpdate(args []string, stderr io.Writer) int {
	if len(args) != 3 {
		fmt.Fprintf(stderr, "zenmd: %s <pid> <staged app> <target app>\n", InstallUpdateArg)
		return 2
	}
	pid, err := strconv.Atoi(args[0])
	if err != nil || pid <= 0 {
		fmt.Fprintf(stderr, "zenmd: %s: not a process id: %q\n", InstallUpdateArg, args[0])
		return 2
	}
	if err := installHelper(pid, args[1], args[2]); err != nil {
		fmt.Fprintf(stderr, "zenmd: %v\n", err)
		return 1
	}
	return 0
}

// RunUpdate is `zenmd update` with the real dependencies; internal/cli.Run sends the command here.
func RunUpdate(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return runUpdate(args, stdin, stdout, stderr, defaultUpdateDeps())
}

// RunInstallUpdate is the hidden helper with the real installer; the entry points call it first thing when
// os.Args[1] is InstallUpdateArg.
func RunInstallUpdate(args []string, stderr io.Writer) int { return runInstallUpdate(args, stderr) }
