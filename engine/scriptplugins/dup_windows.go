//go:build windows

package scriptplugins

import (
	"os"

	"golang.org/x/sys/windows"
)

// dupFile returns a copy of f with its own handle (the protocol's private
// copy of stdout).
func dupFile(f *os.File) (*os.File, error) {
	self := windows.CurrentProcess()
	var h windows.Handle
	if err := windows.DuplicateHandle(self, windows.Handle(f.Fd()), self, &h, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), "protocol"), nil
}

// redirectStderr makes standard output point at stderr, so anything a script
// prints can't reach the protocol pipe. It is the Dup2 of Unix as far as
// Windows has one: a handle can't be copied over another, so the process's
// standard output handle is replaced (what a program started from here
// inherits) and so is Go's os.Stdout when stdout is it.
func redirectStderr(stderr, stdout *os.File) error {
	if err := windows.SetStdHandle(windows.STD_OUTPUT_HANDLE, windows.Handle(stderr.Fd())); err != nil {
		return err
	}
	if stdout == os.Stdout {
		os.Stdout = stderr
	}
	return nil
}
