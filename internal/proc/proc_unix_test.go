//go:build unix

package proc_test

import (
	"os"
	"strconv"
	"strings"
	"syscall"
)

// alive is false for a zombie too (a process nobody has waited for yet).
func alive(pid int) bool {
	if err := syscall.Kill(pid, 0); err != nil && err != syscall.EPERM {
		return false
	}
	if b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err == nil {
		if i := strings.LastIndexByte(string(b), ')'); i >= 0 && i+2 < len(b) && b[i+2] == 'Z' {
			return false
		}
	}
	return true
}

// A grandchild that leaves the process group is out of reach on Unix; the
// callers cut its pipes at the deadline instead (the H2/L2 tests).
func escapeAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }
