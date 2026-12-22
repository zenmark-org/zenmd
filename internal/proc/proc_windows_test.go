//go:build windows

package proc_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/zenmark-org/zenmd/internal/proc"
)

const stillActive = 259

func alive(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == stillActive
}

// What a program does to leave a job: ask to break away. The job does not
// allow it, so either the start fails or the child is in the job anyway.
func escapeAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: windows.CREATE_BREAKAWAY_FROM_JOB | windows.CREATE_NEW_PROCESS_GROUP}
}

// A grandchild that tries to break away from the job ends with the job.
func TestEscapingGrandchildEndsWithTheJob(t *testing.T) {
	cmd, pidfile := helper(t, "escape")
	c, err := proc.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	gc := grandchild(t, pidfile)
	if err := c.Kill(); err != nil {
		t.Fatal(err)
	}
	if gc != 0 {
		waitDead(t, gc, "the grandchild that tried to break away")
	}
}

// Closing the job ends everything in it, with no Kill.
func TestCloseKillsTheJob(t *testing.T) {
	cmd, pidfile := helper(t, "spawn")
	c, err := proc.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	gc := grandchild(t, pidfile)
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	waitDead(t, gc, "the grandchild")
	waitDead(t, cmd.Process.Pid, "the process")
}

// The process starts suspended and is resumed only once it is in the job: the
// first thing it does is write a file, and a Kill straight after Start (with
// the process maybe not yet scheduled) must still reach it.
func TestNoChildIsBornOutsideTheJob(t *testing.T) {
	for i := 0; i < 5; i++ {
		cmd := exec.Command(os.Args[0])
		pidfile := filepath.Join(t.TempDir(), "pid")
		cmd.Env = append(os.Environ(), "ZENMD_PROC_HELPER=spawn", "ZENMD_PROC_PIDFILE="+pidfile)
		c, err := proc.Start(cmd)
		if err != nil {
			t.Fatal(err)
		}
		_ = c.Close() // immediately
		waitDead(t, cmd.Process.Pid, "the process")
		if b, err := os.ReadFile(pidfile); err == nil && len(b) > 0 {
			gc := grandchild(t, pidfile)
			waitDead(t, gc, "the grandchild")
		}
	}
}
