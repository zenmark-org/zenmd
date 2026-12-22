//go:build unix

package scriptplugins

import (
	"os"
	"syscall"
)

// dupFile returns a copy of f with its own descriptor (the protocol's private
// copy of stdout).
func dupFile(f *os.File) (*os.File, error) {
	fd, err := syscall.Dup(int(f.Fd()))
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), "protocol"), nil
}
