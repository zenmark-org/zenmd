//go:build unix

package extplugins

import (
	"errors"
	"syscall"
)

func alive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func killPid(pid int) { syscall.Kill(pid, syscall.SIGKILL) }
