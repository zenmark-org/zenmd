package agents

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The agents of these tests are this test binary, started again with ZEN_HELPER saying what to do: never a real agent,
// never the network. TestHelperAgent is that other life of the binary; in a normal run it does nothing.

const helperEnv = "ZEN_HELPER"

func helperAgent(t *testing.T, mode string, extra ...string) Agent {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(helperEnv, mode)
	env := append([]string{helperEnv}, extra...)
	return Agent{ID: "helper", Run: []string{exe, "-test.run=^TestHelperAgent$"}, Env: env, Found: exe}
}

// streamAgent is a helper that talks like the claude preset.
func streamAgent(t *testing.T, mode string, extra ...string) Agent {
	a := helperAgent(t, mode, extra...)
	a.Preset = PresetClaude
	return a
}

func line(v any) string {
	b, _ := json.Marshal(v)
	return string(b) + "\n"
}

func delta(s string) string {
	return line(map[string]any{"type": "stream_event", "event": map[string]any{"type": "content_block_delta", "delta": map[string]any{"type": "text_delta", "text": s}}})
}

func result(isErr bool, s string) string {
	return line(map[string]any{"type": "result", "is_error": isErr, "result": s})
}

func TestHelperAgent(t *testing.T) {
	mode := os.Getenv(helperEnv)
	if mode == "" {
		t.Skip("only the agents of the tests run this")
	}
	out := func(s string) { os.Stdout.WriteString(s) }
	switch mode {
	case "dump":
		in := new(strings.Builder)
		sc := bufio.NewReader(os.Stdin)
		buf := make([]byte, 4096)
		for {
			n, err := sc.Read(buf)
			in.Write(buf[:n])
			if err != nil {
				break
			}
		}
		cwd, _ := os.Getwd()
		entries, _ := os.ReadDir(".")
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		env := os.Environ()
		sort.Strings(env)
		// the prompt's markers would make zenmark remove the line: the test puts the hyphens back (unmark)
		b, _ := json.Marshal(map[string]any{"args": os.Args[1:], "stdin": strings.ReplaceAll(in.String(), "ZENMARK-DATA-", "ZENMARK_DATA_"), "cwd": cwd, "env": env, "entries": names})
		out(string(b))
	case "record":
		// keeps what it was sent, and answers as the claude preset
		raw, _ := io.ReadAll(os.Stdin)
		b, _ := json.Marshal(map[string]any{"args": os.Args[1:], "stdin": string(raw)})
		os.WriteFile(os.Getenv("ZEN_HELPER_FILE"), b, 0o600)
		out(delta("ok"))
		out(result(false, "ok"))
	case "answer":
		out("The answer.")
	case "echo-marker":
		// reads the prompt and repeats its first marker, in two pieces, on a line of its own
		raw, _ := io.ReadAll(os.Stdin)
		i := strings.Index(string(raw), "ZENMARK-DATA-")
		mark := string(raw[i : i+len("ZENMARK-DATA-")+24])
		out("Before\n" + mark[:20])
		time.Sleep(50 * time.Millisecond)
		out(mark[20:] + "\nAfter the marker\n")
	case "answer-slow":
		for _, w := range []string{"one ", "two ", "three "} {
			out(w)
			time.Sleep(600 * time.Millisecond)
		}
		out("four")
	case "answer-id":
		out("answer " + os.Getenv("ZEN_HELPER_ID"))
	case "silent":
	case "spaces":
		out("  \n\n")
	case "stderr":
		os.Stderr.WriteString("it broke here")
	case "exit3":
		out("partial text")
		os.Stderr.WriteString("bad thing")
		os.Exit(3)
	case "exit3-quiet":
		os.Exit(3)
	case "errstdout":
		out("Error: not signed in")
		os.Exit(1)
	case "huge":
		chunk := strings.Repeat("x", 512)
		for i := 0; i < 4096; i++ {
			out(chunk)
		}
	case "wide":
		out(strings.Repeat("é", 400)) // 800 bytes, 400 characters
	case "hang":
		out("start\n")
		time.Sleep(time.Minute)
	case "hang-silent":
		time.Sleep(time.Minute)
	case "child":
		c := exec.Command(os.Args[0], "-test.run=^TestHelperAgent$")
		c.Env = append(os.Environ(), helperEnv+"=sleeper")
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		if err := c.Start(); err != nil {
			os.Exit(9)
		}
		os.WriteFile(os.Getenv("ZEN_HELPER_FILE"), []byte(strconv.Itoa(c.Process.Pid)), 0o600)
		out("started\n")
		time.Sleep(time.Minute)
	case "child-exit":
		// leaves a child that holds the output open, and exits at once
		c := exec.Command(os.Args[0], "-test.run=^TestHelperAgent$")
		c.Env = append(os.Environ(), helperEnv+"=sleeper")
		c.Stdout, c.Stderr = os.Stdout, os.Stderr
		if err := c.Start(); err != nil {
			os.Exit(9)
		}
		os.WriteFile(os.Getenv("ZEN_HELPER_FILE"), []byte(strconv.Itoa(c.Process.Pid)), 0o600)
		out("done\n")
	case "sleeper":
		time.Sleep(time.Minute)
	case "pidfile-answer":
		os.WriteFile(os.Getenv("ZEN_HELPER_FILE"), []byte(strconv.Itoa(os.Getpid())), 0o600)
		out("ok")
	case "stream-ok":
		out(line(map[string]any{"type": "system", "subtype": "init", "tools": []string{}}))
		out("this is not json at all\n")
		out(delta("Hel"))
		out(line(map[string]any{"type": "stream_event", "event": map[string]any{"type": "message_start"}}))
		out(delta("lo "))
		out(delta("wörld"))
		out(line(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{}}}))
		out(result(false, "Hello wörld"))
	case "stream-error":
		out(line(map[string]any{"type": "system", "subtype": "init"}))
		out(result(true, "Invalid API key · Please run /login"))
		os.Exit(1)
	case "stream-error-exit0":
		out(delta("some"))
		out(result(true, "Overloaded, try again"))
	case "stream-nodelta":
		out(result(false, "Whole answer"))
	case "stream-noresult":
		out(delta("cut off"))
	case "stream-nothing":
		out(result(false, ""))
	case "stream-longline":
		out(line(map[string]any{"type": "system", "blob": strings.Repeat("z", 20000)}))
		out(delta("fine"))
		out(result(false, "fine"))
	case "stream-huge":
		chunk := strings.Repeat("y", 400)
		for i := 0; i < 100; i++ {
			out(delta(chunk))
		}
		out(result(false, "never"))
	case "stream-hang":
		out(delta("begin"))
		time.Sleep(time.Minute)
	default:
		fmt.Fprintln(os.Stderr, "unknown helper mode", mode)
		os.Exit(8)
	}
	os.Exit(0)
}

// unmark gives back the markers that the dump helper wrote with underscores.
func unmark(s string) string { return strings.ReplaceAll(s, "ZENMARK_DATA_", "ZENMARK-DATA-") }
