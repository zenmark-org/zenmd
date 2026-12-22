package updates

import (
	"errors"
	"os/exec"
	"strings"
)

// ErrNotAvailable is what the parts that need macOS say on another system.
var ErrNotAvailable = errors.New("updates are not available on this system")

// Runner runs a program with a fixed argument list, never through a shell. It returns the
// combined output. Tests replace Commands.
type Runner interface {
	Run(name string, args ...string) ([]byte, error)
}

type execRunner struct{}

func (execRunner) Run(name string, args ...string) ([]byte, error) {
	return exec.Command(name, args...).CombinedOutput()
}

// Commands runs hdiutil, ditto, codesign, spctl, plutil and open.
var Commands Runner = execRunner{}

// Open opens a file or an address with the system's open command (Finder for a disk image, the browser
// for the release page).
func Open(target string) error {
	if openTarget != nil {
		return openTarget(target)
	}
	return exec.Command("open", target).Run()
}

// openTarget replaces open(1) where the system has its own way (Windows: ShellExecute).
var openTarget func(string) error

// Spawn starts a program in its own session (on Windows a detached process group) and does not wait for it: the install helper must outlive the app.
func Spawn(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

// SystemVersion is the running macOS version ("14.2"), or "" when it cannot be read.
func SystemVersion() string {
	out, err := exec.Command("sw_vers", "-productVersion").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
