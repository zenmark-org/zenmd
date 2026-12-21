package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

type dump struct {
	Args    []string `json:"args"`
	Stdin   string   `json:"stdin"`
	Cwd     string   `json:"cwd"`
	Env     []string `json:"env"`
	Entries []string `json:"entries"`
}

func runDump(t *testing.T, a Agent, r Request) dump {
	t.Helper()
	out := &pieces{}
	if err := AskWith(context.Background(), a, r, out, testLimits); err != nil {
		t.Fatal(err)
	}
	var d dump
	if err := json.Unmarshal([]byte(out.text()), &d); err != nil {
		t.Fatalf("the helper printed %q: %v", out.text(), err)
	}
	d.Stdin = unmark(d.Stdin)
	return d
}

// Security row 2: the program is started with an argument list and the text goes on standard input only.
func TestPromptNotInArguments(t *testing.T) {
	const secret = "rm -rf ~; $(whoami) `id` 'quote' \"dq\" xyzzy-text"
	r := Request{Action: "fix", Title: "A title", Text: secret}
	d := runDump(t, helperAgent(t, "dump"), r)
	for _, arg := range d.Args {
		if strings.Contains(arg, "xyzzy") || strings.Contains(arg, "A title") {
			t.Errorf("the text or the title is in an argument: %q", arg)
		}
	}
	if len(d.Args) != 1 || d.Args[0] != "-test.run=^TestHelperAgent$" {
		t.Errorf("arguments = %q, want only those of the command", d.Args)
	}
	want, _ := Prompt(r)
	if d.Stdin != want {
		t.Errorf("standard input is not the prompt:\n got %q\nwant %q", d.Stdin, want)
	}
}

// Security row 7: only HOME, USER, PATH, TMPDIR, LANG and the names listed in env: are passed; PATH has the lookup folders.
func TestEnvironment(t *testing.T) {
	t.Setenv("ZEN_SECRET_TOKEN", "hunter2")
	t.Setenv("ANTHROPIC_API_KEY", "sk-secret")
	t.Setenv("GITHUB_TOKEN", "ghp_secret")
	t.Setenv("ZEN_LISTED", "yes please")
	t.Setenv("HOME", "/tmp/some-home")
	t.Setenv("USERPROFILE", "/tmp/some-home") // Windows reads this one
	t.Setenv("USER", "tester")
	t.Setenv("LANG", "en_GB.UTF-8")
	t.Setenv("PATH", "/usr/bin:/bin")
	t.Setenv("LC_ALL", "C")
	a := helperAgent(t, "dump", "ZEN_LISTED", "ZEN_NOT_SET")
	d := runDump(t, a, Request{Action: "explain", Title: "T", Text: "x"})
	allowed := map[string]bool{"HOME": true, "USER": true, "PATH": true, "TMPDIR": true, "LANG": true, "ZEN_HELPER": true, "ZEN_LISTED": true}
	got := map[string]string{}
	for _, kv := range d.Env {
		k, v, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "__CF") {
			continue // added by macOS for every program
		}
		got[k] = v
		if !allowed[k] {
			t.Errorf("the variable %s was passed", k)
		}
	}
	if got["HOME"] != "/tmp/some-home" || got["USER"] != "tester" || got["LANG"] != "en_GB.UTF-8" || got["ZEN_LISTED"] != "yes please" {
		t.Errorf("env = %v", got)
	}
	if _, ok := got["ZEN_NOT_SET"]; ok {
		t.Error("a listed name that is not set was passed")
	}
	for _, dir := range []string{"/usr/bin", "/opt/homebrew/bin", "/usr/local/bin"} {
		if !strings.Contains(":"+got["PATH"]+":", ":"+dir+":") {
			t.Errorf("PATH %q lacks %s", got["PATH"], dir)
		}
	}
	if !strings.HasPrefix(got["PATH"], "/usr/bin:/bin") {
		t.Errorf("PATH %q does not start with the parent's", got["PATH"])
	}
}

// Security row 4: a fresh, empty working directory, removed afterwards.
func TestEmptyWorkingDir(t *testing.T) {
	here, _ := os.Getwd()
	d := runDump(t, helperAgent(t, "dump"), Request{Action: "explain", Title: "T", Text: "x"})
	if d.Cwd == "" || d.Cwd == here || strings.HasPrefix(here, d.Cwd) {
		t.Errorf("working directory = %q (the program's own is %q)", d.Cwd, here)
	}
	if len(d.Entries) != 0 {
		t.Errorf("the working directory was not empty: %v", d.Entries)
	}
	if _, err := os.Stat(d.Cwd); !os.IsNotExist(err) {
		t.Errorf("the working directory is still there: %v", err)
	}
	// Two runs do not share one.
	d2 := runDump(t, helperAgent(t, "dump"), Request{Action: "explain", Title: "T", Text: "x"})
	if d2.Cwd == d.Cwd {
		t.Error("two runs used the same directory")
	}
}

// Behaviour 26: a request that failed (the agent said so, or its exit status is not 0), printed nothing or only to the
// error output is never an answer; what it printed is the message.
func TestFailureIsNotAnAnswer(t *testing.T) {
	for _, c := range []struct {
		mode string
		want string
	}{
		{"silent", "nothing"},
		{"spaces", "nothing"},
		{"stderr", "it broke here"},
		{"exit3", "bad thing"},
		{"exit3-quiet", "3"},
		{"errstdout", "Error: not signed in"},
	} {
		t.Run(c.mode, func(t *testing.T) {
			_, err := ask(t, helperAgent(t, c.mode), testLimits)
			if msg := failure(t, err); !strings.Contains(msg, c.want) {
				t.Errorf("message = %q, want it to hold %q", msg, c.want)
			}
		})
	}
	t.Run("success", func(t *testing.T) {
		out, err := ask(t, helperAgent(t, "answer"), testLimits)
		if err != nil || out.text() != "The answer." {
			t.Errorf("answer = %q, %v", out.text(), err)
		}
	})
	t.Run("the message is capped", func(t *testing.T) {
		l := testLimits
		l.Stderr = 4
		_, err := ask(t, helperAgent(t, "exit3"), l)
		if msg := failure(t, err); len(msg) > 4+len("…") || !strings.HasPrefix(msg, "bad") {
			t.Errorf("message = %q", msg)
		}
	})
	t.Run("a program that is not found", func(t *testing.T) {
		a := helperAgent(t, "answer")
		a.Found = ""
		_, err := ask(t, a, testLimits)
		if msg := failure(t, err); !strings.Contains(msg, "not found") {
			t.Errorf("message = %q", msg)
		}
	})
}

// Behaviour 26: silence and size limits.
func TestLimits(t *testing.T) {
	t.Run("silence", func(t *testing.T) {
		l := testLimits
		l.Silence = 300 * time.Millisecond
		start := time.Now()
		_, err := ask(t, helperAgent(t, "hang-silent"), l)
		if !errors.Is(err, ErrSilent) {
			t.Fatalf("error = %v, want ErrSilent", err)
		}
		if d := time.Since(start); d > 10*time.Second {
			t.Errorf("took %v", d)
		}
	})
	t.Run("output keeps the agent alive", func(t *testing.T) {
		l := testLimits
		l.Silence = 1500 * time.Millisecond // the run takes longer than this, with 600 ms between pieces
		out, err := ask(t, helperAgent(t, "answer-slow"), l)
		if err != nil || out.text() != "one two three four" {
			t.Errorf("answer = %q, %v", out.text(), err)
		}
	})
	t.Run("a huge answer is cut", func(t *testing.T) {
		l := testLimits
		l.Answer = 1000
		out, err := ask(t, helperAgent(t, "huge"), l)
		if !errors.Is(err, ErrTooLong) {
			t.Fatalf("error = %v, want ErrTooLong", err)
		}
		if n := len(out.text()); n == 0 || n > 1000 {
			t.Errorf("%d bytes were given as the answer, want 1..1000", n)
		}
		if msg := err.Error(); !strings.Contains(msg, "1000") && !strings.Contains(msg, "1 000") && !strings.Contains(msg, "KB") {
			t.Errorf("the message does not name the limit: %q", msg)
		}
	})
	t.Run("a cut is not cut in the middle of a character", func(t *testing.T) {
		l := testLimits
		l.Answer = 501
		out, err := ask(t, helperAgent(t, "wide"), l)
		if !errors.Is(err, ErrTooLong) {
			t.Fatalf("error = %v", err)
		}
		if s := out.text(); strings.ContainsRune(s, '�') || len(s) > 501 {
			t.Errorf("answer has %d bytes and a broken character: %v", len(s), strings.ContainsRune(s, '�'))
		}
	})
	t.Run("the default limits are 120 s and 256 KB", func(t *testing.T) {
		if DefaultLimits.Silence != 120*time.Second || DefaultLimits.Answer != 256*1024 {
			t.Errorf("DefaultLimits = %+v", DefaultLimits)
		}
	})
}

func readPid(t *testing.T, file string) int {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(file); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				return n
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the agent never started its child")
	return 0
}

func gone(pid int) bool {
	return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}

func waitGone(t *testing.T, pid int, what string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if gone(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	syscall.Kill(pid, syscall.SIGKILL)
	t.Errorf("%s: process %d is still running", what, pid)
}

// Security row 8: an agent runs on after Cancel. It must not: Cancel stops the agent and the programs it started.
func TestCancelKillsGroup(t *testing.T) {
	file := filepath.Join(t.TempDir(), "child.pid")
	a := helperAgent(t, "child", "ZEN_HELPER_FILE")
	t.Setenv("ZEN_HELPER_FILE", file)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	out := &pieces{}
	go func() { done <- AskWith(ctx, a, Request{Action: "explain", Title: "T", Text: "x"}, out, testLimits) }()
	child := readPid(t, file)
	if gone(child) {
		t.Fatal("the child is not running")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, ErrCancelled) {
			t.Errorf("error = %v, want ErrCancelled", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Ask did not return after the cancel")
	}
	waitGone(t, child, "the agent's child after Cancel")
}

// An agent that leaves a child holding its output and exits: Ask still returns, and the child does not stay.
func TestChildLeftBehindIsStopped(t *testing.T) {
	file := filepath.Join(t.TempDir(), "child.pid")
	a := helperAgent(t, "child-exit", "ZEN_HELPER_FILE")
	t.Setenv("ZEN_HELPER_FILE", file)
	start := time.Now()
	out, err := ask(t, a, testLimits)
	if err != nil || strings.TrimSpace(out.text()) != "done" {
		t.Errorf("answer = %q, %v", out.text(), err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("Ask took %v", d)
	}
	waitGone(t, readPid(t, file), "the child left behind")
}

// A context that is already cancelled starts nothing.
func TestCancelledBeforeStart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "started")
	a := helperAgent(t, "pidfile-answer", "ZEN_HELPER_FILE")
	t.Setenv("ZEN_HELPER_FILE", file)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := AskWith(ctx, a, Request{Action: "explain", Title: "T", Text: "x"}, &pieces{}, testLimits)
	if !errors.Is(err, ErrCancelled) {
		t.Errorf("error = %v", err)
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("the agent was started")
	}
}

// A request that is refused (too long, no such action) never starts the agent.
func TestRefusedRequestStartsNothing(t *testing.T) {
	file := filepath.Join(t.TempDir(), "started")
	a := helperAgent(t, "pidfile-answer", "ZEN_HELPER_FILE")
	t.Setenv("ZEN_HELPER_FILE", file)
	err := AskWith(context.Background(), a, Request{Action: "explain", Title: "T", Text: strings.Repeat("a", MaxText+1)}, &pieces{}, testLimits)
	if err == nil {
		t.Fatal("a text over the limit was sent")
	}
	if _, err := os.Stat(file); err == nil {
		t.Error("the agent was started")
	}
}

// Two requests in a row do not mix: each has its own process, directory and answer.
func TestTwoRequestsInARow(t *testing.T) {
	a := helperAgent(t, "answer-id", "ZEN_HELPER_ID")
	t.Setenv("ZEN_HELPER_ID", "first")
	one, err1 := ask(t, a, testLimits)
	t.Setenv("ZEN_HELPER_ID", "second")
	two, err2 := ask(t, a, testLimits)
	if err1 != nil || err2 != nil || one.text() != "answer first" || two.text() != "answer second" {
		t.Errorf("answers = %q (%v), %q (%v)", one.text(), err1, two.text(), err2)
	}
}

// Behaviour 84: an agent that repeats a marker line has it removed from the stream, whole, as the answer comes.
func TestEchoedMarkerRemoved(t *testing.T) {
	r := Request{Action: "chat", Title: "T", Question: "Q?", Page: "PAGE BODY"}
	var out bytes.Buffer
	if err := Ask(context.Background(), helperAgent(t, "echo-marker"), r, &out); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "Before\nAfter the marker\n" {
		t.Errorf("the answer = %q", got)
	}
	if strings.Contains(out.String(), "ZENMARK") {
		t.Error("a marker is in the answer")
	}
}
