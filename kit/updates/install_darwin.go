//go:build darwin

package updates

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// WaitTimeout is how long the helper waits for the app to quit.
var WaitTimeout = 30 * time.Second

var (
	rename    = os.Rename
	pollEvery = 50 * time.Millisecond
)

// Install is the helper (`zenmd __install-update <pid> <staged> <target>`): it waits for the app with that
// pid to quit, then swaps the staged app in for the target and starts it. The swap never leaves a half-installed
// app: the new app is copied next to the target as .<name>.new, the target is renamed to .<name>.old, .new is
// renamed to the target's name and .old is removed. If a step fails the old app is put back and started, and a
// note is left for the next launch (ReadNote). It never asks for administrator rights.
func Install(pid int, staged, target string) error { return install(pid, staged, target, true) }

// InstallQuiet is Install without starting the app afterwards (`zenmd update` from a terminal).
func InstallQuiet(pid int, staged, target string) error { return install(pid, staged, target, false) }

func install(pid int, staged, target string, relaunch bool) error {
	if err := checkInstallPaths(staged, target); err != nil {
		return err
	}
	if err := waitForExit(pid); err != nil {
		return err
	}
	dir, base := filepath.Dir(target), filepath.Base(target)
	newP, oldP := filepath.Join(dir, "."+base+".new"), filepath.Join(dir, "."+base+".old")
	os.RemoveAll(newP)
	os.RemoveAll(oldP)

	fail := func(err error) error {
		os.RemoveAll(newP)
		writeNote("The update could not be installed. The version you had is still installed.")
		if relaunch {
			Commands.Run("open", target)
		}
		return err
	}
	if out, err := Commands.Run("ditto", staged, newP); err != nil {
		return fail(fmt.Errorf("copying the new app: %v %s", err, strings.TrimSpace(string(out))))
	}
	if err := rename(target, oldP); err != nil {
		return fail(fmt.Errorf("moving the old app aside: %w", err))
	}
	if err := rename(newP, target); err != nil {
		if rerr := rename(oldP, target); rerr != nil {
			err = fmt.Errorf("%w (and the old app could not be put back: %v)", err, rerr)
		}
		return fail(fmt.Errorf("moving the new app in: %w", err))
	}
	os.RemoveAll(oldP)
	if relaunch {
		if out, err := Commands.Run("open", target); err != nil {
			return fmt.Errorf("the app was updated but could not be started: %v %s", err, strings.TrimSpace(string(out)))
		}
	}
	return nil
}

func checkInstallPaths(staged, target string) error {
	for _, p := range []string{staged, target} {
		if !filepath.IsAbs(p) || !strings.HasSuffix(p, ".app") {
			return fmt.Errorf("not an absolute path to an app: %q", p)
		}
	}
	if filepath.Clean(staged) == filepath.Clean(target) {
		return errors.New("the staged app and the target are the same")
	}
	for _, p := range []string{staged, target} {
		if info, err := os.Lstat(p); err != nil || !info.IsDir() {
			return fmt.Errorf("%s is not an app folder", p)
		}
	}
	return nil
}

func waitForExit(pid int) error {
	if pid <= 0 {
		return nil
	}
	deadline := time.Now().Add(WaitTimeout)
	for {
		if err := syscall.Kill(pid, 0); err == syscall.ESRCH {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("Zenmark did not quit in time; the update was not installed")
		}
		time.Sleep(pollEvery)
	}
}
