package proc_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zenmark-org/zenmd/internal/proc"
)

// The test binary is its own helper process: with ZENMD_PROC_HELPER set it
// does what the variable says and never runs the tests.
//
//	hold    waits (a program that does not exit)
//	spawn   starts a "hold" grandchild, writes its pid to ZENMD_PROC_PIDFILE, then holds
//	escape  like spawn, but the grandchild is started the way a program that
//	        tries to leave its container would (escapeAttr, per OS)
//	exit    exits at once, leaving a "hold" grandchild behind
func TestMain(m *testing.M) {
	switch os.Getenv("ZENMD_PROC_HELPER") {
	case "":
		os.Exit(m.Run())
	case "hold":
		time.Sleep(time.Minute)
	case "spawn", "escape", "exit":
		mode := os.Getenv("ZENMD_PROC_HELPER")
		gc := exec.Command(os.Args[0])
		gc.Env = append(os.Environ(), "ZENMD_PROC_HELPER=hold")
		if mode == "escape" {
			gc.SysProcAttr = escapeAttr()
		}
		if err := gc.Start(); err != nil {
			fmt.Fprintln(os.Stderr, "grandchild:", err)
			// An escape the system refuses is fine: the grandchild never ran.
			if mode != "escape" {
				os.Exit(3)
			}
			gc = nil
		}
		pid := 0
		if gc != nil {
			pid = gc.Process.Pid
		}
		_ = os.WriteFile(os.Getenv("ZENMD_PROC_PIDFILE"), []byte(strconv.Itoa(pid)), 0o644)
		if mode == "exit" {
			os.Exit(0)
		}
		time.Sleep(time.Minute)
	}
	os.Exit(0)
}

func helper(t *testing.T, mode string) (*exec.Cmd, string) {
	t.Helper()
	pidfile := filepath.Join(t.TempDir(), "grandchild.pid")
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "ZENMD_PROC_HELPER="+mode, "ZENMD_PROC_PIDFILE="+pidfile)
	return cmd, pidfile
}

// grandchild waits for the helper to write its grandchild's pid.
func grandchild(t *testing.T, pidfile string) int {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(pidfile); err == nil && len(b) > 0 {
			pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
			if err != nil {
				t.Fatal(err)
			}
			return pid
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the helper did not report its grandchild")
	return 0
}

func waitDead(t *testing.T, pid int, what string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !alive(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("%s (pid %d) is still running", what, pid)
}

// Kill ends the process and the program it started.
func TestKillEndsTheWholeTree(t *testing.T) {
	cmd, pidfile := helper(t, "spawn")
	c, err := proc.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	gc := grandchild(t, pidfile)
	if !alive(gc) {
		t.Fatalf("the grandchild (pid %d) is not running before Kill", gc)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	if err := c.Kill(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the process is still running after Kill")
	}
	waitDead(t, gc, "the grandchild")
}

// Kill after the process exited still ends what it left behind.
func TestKillAfterExitEndsLeftovers(t *testing.T) {
	cmd, pidfile := helper(t, "exit")
	c, err := proc.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	gc := grandchild(t, pidfile)
	_ = cmd.Wait()
	_ = c.Kill()
	waitDead(t, gc, "the leftover")
}

// Close ends the tree too on Windows (kill on close) and is harmless on Unix;
// Kill and Close can be called again.
func TestCloseIsSafeToRepeat(t *testing.T) {
	cmd, _ := helper(t, "hold")
	c, err := proc.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	_ = c.Kill()
	<-done
	if err := c.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
	_ = c.Kill()
	_ = c.Close()
}

// A program that cannot start is an error and holds nothing.
func TestStartError(t *testing.T) {
	cmd := exec.Command(filepath.Join(t.TempDir(), "no-such-program"))
	if c, err := proc.Start(cmd); err == nil {
		c.Close()
		t.Fatal("started a program that is not there")
	}
}

func TestStartedProcessRuns(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), "ZENMD_PROC_HELPER=exit", "ZENMD_PROC_PIDFILE="+filepath.Join(t.TempDir(), "p"))
	c, err := proc.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("the process did not run to the end: %v", err)
	}
}
