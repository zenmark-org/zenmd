//go:build windows

package extplugins

// The Windows versions of H2/L2: a plugin is a program in a Job Object, and a
// grandchild that tries to leave still ends at the deadline or the cancel.
// The programs are this test binary itself (copied into the plugin folder as
// run.exe), started with -test.run=^TestWindowsPluginHelper$ and a mode.

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

const helperTest = "-test.run=^TestWindowsPluginHelper$"

// TestWindowsPluginHelper is the plugin program. Modes (the last argument):
//
//	escape  starts a child that asks to break away from the job and prints for
//	        a while, then waits: the parent never exits by itself
//	tick    like escape, for a stream
func TestWindowsPluginHelper(t *testing.T) {
	if len(os.Args) < 2 || os.Args[len(os.Args)-2] != "--" {
		t.Skip("only runs as a plugin program")
	}
	mode := os.Args[len(os.Args)-1]
	switch mode {
	case "child":
		for i := 0; i < 200; i++ {
			fmt.Println("tick", strings.Repeat("x", 100))
			time.Sleep(50 * time.Millisecond)
		}
		os.Exit(0)
	case "escape", "tick":
		c := exec.Command(os.Args[0], helperTest, "--", "child")
		c.Stdout = os.Stdout
		c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_BREAKAWAY_FROM_JOB | windows.CREATE_NEW_PROCESS_GROUP}
		if err := c.Start(); err != nil {
			// The job refuses a breakaway: start it inside, like any program.
			c = exec.Command(os.Args[0], helperTest, "--", "child")
			c.Stdout = os.Stdout
			c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
			_ = c.Start()
		}
		time.Sleep(time.Minute)
	}
	os.Exit(0)
}

func pluginWithHelper(t *testing.T, hook, mode, timeout string) *Plugin {
	t.Helper()
	root := t.TempDir()
	yml := "id: x\nversion: 1.0.0\napiVersion: 1\n"
	if hook == "block" {
		yml += "blocks: [x]\n"
	}
	yml += fmt.Sprintf("backend: {command: [./run.exe, %q, --, %s], hooks: [%s], timeout: %s}\n", helperTest, mode, hook, timeout)
	pdir := writePlugin(t, root, "x", yml, nil)
	exe, err := os.Open(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	defer exe.Close()
	dst, err := os.Create(filepath.Join(pdir, "run.exe"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(dst, exe); err != nil {
		t.Fatal(err)
	}
	dst.Close()
	p, err := Load(pdir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// H2/L2: a grandchild that keeps stdout open ends at the deadline with a
// timeout error, never a truncated success, and the job ends with it.
func TestWindowsH2L2EscapedGrandchildTimesOut(t *testing.T) {
	p := pluginWithHelper(t, "block", "escape", "1s")
	start := time.Now()
	out, err := p.RenderBlock(plugins.Context{}, plugins.Block{Name: "x"})
	took := time.Since(start)
	if err == nil || !strings.Contains(err.Error(), "timed out") || out != "" {
		t.Fatalf("want a timeout error, got %q %v", out, err)
	}
	if took > 3*time.Second {
		t.Fatalf("returned after %v, the timeout is 1s", took)
	}
}

// H2: cancelling a stream returns at once, nothing is emitted afterwards and
// the grandchild is gone.
func TestWindowsH2StreamCancelWithEscapedChild(t *testing.T) {
	p := pluginWithHelper(t, "stream", "tick", "5s")
	c, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(500 * time.Millisecond); cancel() }()
	var mu sync.Mutex
	var last time.Time
	start := time.Now()
	err := p.Stream(c, plugins.Context{}, nil, func([]byte) { mu.Lock(); last = time.Now(); mu.Unlock() })
	returned := time.Now()
	if err != context.Canceled || returned.Sub(start) > 2*time.Second {
		t.Fatalf("returned after %v with %v", returned.Sub(start), err)
	}
	time.Sleep(500 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if last.After(returned) {
		t.Fatal("emit was called after Stream returned")
	}
}

// A plugin that is a .exe in its folder runs at all (no exec bit on Windows).
func TestWindowsExeInPluginFolderIsExecutable(t *testing.T) {
	p := pluginWithHelper(t, "block", "exit", "5s")
	if _, err := p.RenderBlock(plugins.Context{}, plugins.Block{Name: "x"}); err != nil {
		t.Fatal(err)
	}
}
