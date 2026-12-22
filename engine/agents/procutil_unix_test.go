//go:build unix

package agents

import (
	"errors"
	"syscall"
)

func gone(pid int) bool { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }

func killPid(pid int) { syscall.Kill(pid, syscall.SIGKILL) }
