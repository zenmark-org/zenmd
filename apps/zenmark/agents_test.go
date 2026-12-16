package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/zenmark-org/zenmd/engine/agents"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

// An agent of these tests is a small shell script: it reads the prompt on standard input, leaves a mark that it ran,
// and prints. Never a real agent, never the network.
type agentEnv struct {
	dir    string // the settings folder: config.yml, the permission file
	bin    string
	marker string
}

func script(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
}

// agentZen makes the service with a config.yml that has the agent "t" (a script that answers ANSWER) and the folder.
func agentZen(t *testing.T, body string) (*Zen, *sink, *agentEnv) {
	t.Helper()
	e := &agentEnv{dir: t.TempDir(), bin: t.TempDir()}
	e.marker = filepath.Join(e.bin, "ran")
	script(t, filepath.Join(e.bin, "agent"), "cat >/dev/null\ntouch '"+e.marker+"'\n"+body)
	e.config(t, "agents:\n  default: t\n  commands:\n    t: { run: ["+filepath.Join(e.bin, "agent")+"] }\n")
	ev := &sink{}
	folder := tree(t, map[string]string{"README.md": "# Home\n"})
	z, err := newZen(zenOptions{Registry: plugins.NewRegistry(), Dir: folder, Mode: "read", Events: ev, Dialogs: &fakeDialogs{}, GlobalPath: filepath.Join(e.dir, "config.yml")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(z.close)
	z.agentLimits = agents.Limits{Silence: 5 * time.Second, Answer: 1 << 16, Line: 1 << 16, Stderr: 1024}
	return z, ev, e
}

func (e *agentEnv) config(t *testing.T, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(e.dir, "config.yml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (e *agentEnv) ran() bool {
	_, err := os.Stat(e.marker)
	return err == nil
}

// finished waits for the last agent:output of id and returns the whole text and the error it ended with.
func finished(t *testing.T, ev *sink, id string) (text, errText string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		text = ""
		for _, e := range ev.all() {
			o, ok := e.Data.(AgentOutput)
			if e.Name != "agent:output" || !ok || o.ID != id {
				continue
			}
			text += o.Text
			if o.Done {
				return text, o.Error
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("agent %s never finished: %v", id, ev.all())
	return "", ""
}

var req = agents.Request{Action: "explain", Title: "Home", Text: "some selected text"}

// Behaviour 24, security row 3: nothing is sent before Allow, the refusal is an error the frontend knows, and a changed
// command asks again. The Go side is the guard, not the dialog.
func TestAllowAgent(t *testing.T) {
	z, ev, e := agentZen(t, "printf 'ANSWER'\n")

	list, err := z.Agents()
	if err != nil || len(list) != 1 {
		t.Fatalf("Agents = %+v, %v", list, err)
	}
	a := list[0]
	if a.ID != "t" || !a.Default || a.Allowed || !a.Found || !strings.Contains(a.Command, filepath.Join(e.bin, "agent")) {
		t.Errorf("agent = %+v", a)
	}

	if _, err := z.AskAgent("t", req); !errors.Is(err, agents.ErrNotAllowed) || !strings.Contains(err.Error(), agents.NotAllowed) {
		t.Fatalf("AskAgent before Allow: %v", err)
	}
	if e.ran() {
		t.Fatal("the agent ran without a permission")
	}
	if _, err := z.AskAgent("nobody", req); err == nil {
		t.Error("an unknown agent was asked")
	}

	// The exact text that is sent, from Go.
	p, err := z.AgentPrompt(req)
	if err != nil || !strings.Contains(p, "some selected text") {
		t.Fatalf("AgentPrompt = %q, %v", p, err)
	}
	want, _ := agents.Prompt(req)
	if p != want {
		t.Error("AgentPrompt is not what Prompt gives")
	}

	if err := z.AllowAgent("t"); err != nil {
		t.Fatal(err)
	}
	if list, _ = z.Agents(); !list[0].Allowed {
		t.Error("Allow was not remembered")
	}
	id, err := z.AskAgent("", req) // "" is the default agent
	if err != nil || id == "" {
		t.Fatalf("AskAgent after Allow: %q, %v", id, err)
	}
	if text, errText := finished(t, ev, id); text != "ANSWER" || errText != "" {
		t.Errorf("answer = %q, error = %q", text, errText)
	}
	if !e.ran() {
		t.Error("the agent did not run")
	}
	if fi, err := os.Stat(filepath.Join(e.dir, "agents-allowed.json")); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("permission file: %v, %v", fi, err)
	}

	// The command is changed in config.yml: it asks again.
	os.Remove(e.marker)
	e.config(t, "agents:\n  commands:\n    t: { run: ["+filepath.Join(e.bin, "agent")+", --other] }\n")
	if list, _ = z.Agents(); list[0].Allowed {
		t.Error("a changed command is still allowed")
	}
	if _, err := z.AskAgent("t", req); !errors.Is(err, agents.ErrNotAllowed) {
		t.Errorf("AskAgent after the command changed: %v", err)
	}
	if e.ran() {
		t.Error("the changed command ran without a permission")
	}

	// Forget takes the permission back.
	e.config(t, "agents:\n  commands:\n    t: { run: ["+filepath.Join(e.bin, "agent")+"] }\n")
	if err := z.AllowAgent("t"); err != nil {
		t.Fatal(err)
	}
	if err := z.ForgetAgent("t"); err != nil {
		t.Fatal(err)
	}
	if _, err := z.AskAgent("t", req); !errors.Is(err, agents.ErrNotAllowed) {
		t.Errorf("AskAgent after Forget: %v", err)
	}
	if err := z.AllowAgent("nobody"); err == nil {
		t.Error("an unknown agent was allowed")
	}
}

// A request over the limit is refused before anything runs, whatever was allowed.
func TestAskAgentRefusesBadRequests(t *testing.T) {
	z, _, e := agentZen(t, "printf 'ANSWER'\n")
	if err := z.AllowAgent("t"); err != nil {
		t.Fatal(err)
	}
	long := agents.Request{Action: "explain", Title: "T", Text: strings.Repeat("a", agents.MaxText+1)}
	if _, err := z.AskAgent("t", long); err == nil || !strings.Contains(err.Error(), "8,000") {
		t.Errorf("a text over the limit: %v", err)
	}
	if _, err := z.AskAgent("t", agents.Request{Action: "nope", Text: "x"}); err == nil {
		t.Error("an unknown action was accepted")
	}
	if e.ran() {
		t.Error("the agent ran for a refused request")
	}
}

// A failure is an event with its message, never an answer; the agent's text is not the error.
func TestAskAgentFailure(t *testing.T) {
	z, ev, _ := agentZen(t, "echo 'Error: not signed in'; exit 1\n")
	if err := z.AllowAgent("t"); err != nil {
		t.Fatal(err)
	}
	id, err := z.AskAgent("t", req)
	if err != nil {
		t.Fatal(err)
	}
	if _, errText := finished(t, ev, id); !strings.Contains(errText, "not signed in") {
		t.Errorf("error = %q", errText)
	}
}

// Security row 8: Cancel, a closed service and quitting stop the agent and the programs it started.
func TestCancelAgentStopsProcesses(t *testing.T) {
	for _, how := range []string{"cancel", "close"} {
		t.Run(how, func(t *testing.T) {
			pidfile := filepath.Join(t.TempDir(), "pid")
			z, ev, _ := agentZen(t, "sleep 300 &\necho $! > '"+pidfile+"'\nsleep 300\n")
			if err := z.AllowAgent("t"); err != nil {
				t.Fatal(err)
			}
			id, err := z.AskAgent("t", req)
			if err != nil {
				t.Fatal(err)
			}
			var pid int
			for i := 0; i < 500 && pid == 0; i++ {
				if b, err := os.ReadFile(pidfile); err == nil {
					pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
				}
				time.Sleep(10 * time.Millisecond)
			}
			if pid == 0 {
				t.Fatal("the agent did not start its child")
			}
			if how == "cancel" {
				if err := z.CancelAgent(id); err != nil {
					t.Fatal(err)
				}
				if _, errText := finished(t, ev, id); errText == "" {
					t.Error("a cancelled agent ended without an error")
				}
			} else {
				z.close() // the window or the app is closing
			}
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) && syscall.Kill(pid, 0) == nil {
				time.Sleep(20 * time.Millisecond)
			}
			if syscall.Kill(pid, 0) == nil {
				syscall.Kill(pid, syscall.SIGKILL)
				t.Error("the agent's child is still running")
			}
		})
	}
	if err := (&Zen{}).CancelAgent("no-such-request"); err != nil {
		t.Errorf("cancelling a request that is over: %v", err)
	}
}

// The frontend's pieces: one agent:output per piece, in order, and one last with done set.
func TestAgentOutputEvents(t *testing.T) {
	z, ev, _ := agentZen(t, "printf 'one '; sleep 0.1; printf 'two'\n")
	if err := z.AllowAgent("t"); err != nil {
		t.Fatal(err)
	}
	id, err := z.AskAgent("t", req)
	if err != nil {
		t.Fatal(err)
	}
	finished(t, ev, id)
	var last AgentOutput
	n := 0
	for _, e := range ev.all() {
		if o, ok := e.Data.(AgentOutput); ok && e.Name == "agent:output" && o.ID == id {
			if last.Done {
				t.Error("an event after the last one")
			}
			last = o
			n++
		}
	}
	if !last.Done || n < 2 {
		t.Errorf("%d events, last = %+v", n, last)
	}
}

// Behaviour 30: Use as Default writes agents.default in config.yml, and nothing else.
func TestSetDefaultAgent(t *testing.T) {
	z, _, e := agentZen(t, "printf 'x'\n")
	e.config(t, "# mine\nagents:\n  commands:\n    t: { run: [/bin/true] }\n    u: { run: [/bin/true] }\n")
	if err := z.SetDefaultAgent("u"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(e.dir, "config.yml"))
	if !strings.Contains(string(b), "# mine\n") || !strings.Contains(string(b), "default: u") {
		t.Errorf("config.yml:\n%s", b)
	}
	list, _ := z.Agents()
	for _, a := range list {
		if a.Default != (a.ID == "u") {
			t.Errorf("default flags: %+v", list)
		}
	}
	if err := z.SetDefaultAgent("nobody"); err == nil {
		t.Error("an unknown agent became the default")
	}
}

// Security row 12 (agents): nothing selected, asked or answered is logged, only sizes and outcomes.
func TestAgentNotLogged(t *testing.T) {
	const selected, question, answer, failing = "xyzzy-selected", "plugh-question", "grue-answer", "frobozz-error"
	logs := captureLogs(t)
	z, ev, e := agentZen(t, "printf 'grue-answer'\n")
	// A second agent that fails and prints its error.
	script(t, filepath.Join(e.bin, "bad"), "cat >/dev/null\necho frobozz-error >&2\nexit 2\n")
	e.config(t, "agents:\n  commands:\n    t: { run: ["+filepath.Join(e.bin, "agent")+"] }\n    bad: { run: ["+filepath.Join(e.bin, "bad")+"] }\n")
	for _, id := range []string{"t", "bad"} {
		if err := z.AllowAgent(id); err != nil {
			t.Fatal(err)
		}
	}
	r := agents.Request{Action: "ask", Title: "Home", Text: selected, Question: question}
	for _, id := range []string{"t", "bad"} {
		rid, err := z.AskAgent(id, r)
		if err != nil {
			t.Fatal(err)
		}
		finished(t, ev, rid)
	}
	// Refusals: not allowed, too long, unknown.
	_ = z.ForgetAgent("t")
	_, _ = z.AskAgent("t", r)
	_, _ = z.AskAgent("t", agents.Request{Action: "ask", Text: strings.Repeat(selected, 3000), Question: question})
	_, _ = z.AskAgent("nobody-"+selected, r)
	_, _ = z.AgentPrompt(r)
	time.Sleep(50 * time.Millisecond)

	got := logs.all()
	for _, secret := range []string{selected, question, answer, failing} {
		if strings.Contains(got, secret) {
			t.Errorf("%q is in the log:\n%s", secret, got)
		}
	}
	if !strings.Contains(got, "agent") {
		t.Errorf("the outcome of a request is not logged at all:\n%s", got)
	}
	for _, e := range ev.all() {
		if e.Name != "agent:output" {
			continue
		}
		if o, ok := e.Data.(AgentOutput); ok && strings.Contains(o.Error, selected+question) {
			t.Errorf("an event repeats the request: %+v", o)
		}
	}
}

// ---- phase 2c: an agent that is a model server on this Mac (behaviours 46 to 53)

// modelServer is an httptest server on 127.0.0.1 that answers the OpenAI chat API with ANSWER, and counts what reaches it.
func modelServer(t *testing.T, answer string) (url string, chats *atomic.Int32, models *atomic.Int32) {
	t.Helper()
	chats, models = new(atomic.Int32), new(atomic.Int32)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			models.Add(1)
			fmt.Fprint(w, `{"data":[]}`)
		case "/v1/chat/completions":
			io.Copy(io.Discard, r.Body)
			chats.Add(1)
			w.Header().Set("Content-Type", "text/event-stream")
			b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": answer}}}})
			fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", b)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL, chats, models
}

// Behaviours 51, 52, 53: AgentInfo has the kind, address and model, and "found" is whether the server answers; asking is
// refused until the address and model are allowed, and changing either asks again.
func TestAgentEndpointService(t *testing.T) {
	z, ev, e := agentZen(t, "printf 'ANSWER'\n")
	url, chats, models := modelServer(t, "from the server")
	e.config(t, "agents:\n  default: mlx\n  commands:\n    mlx: { endpoint: '"+url+"', model: m1, max_tokens: 1500 }\n    t: { run: ["+filepath.Join(e.bin, "agent")+"] }\n")

	list, err := z.Agents()
	if err != nil || len(list) != 2 {
		t.Fatalf("Agents = %+v, %v", list, err)
	}
	mlx, prog := list[0], list[1]
	if mlx.ID != "mlx" || mlx.Kind != "endpoint" || mlx.Endpoint != url || mlx.Model != "m1" || mlx.MaxTokens != 1500 || !mlx.Found || !mlx.Default || mlx.Allowed || mlx.Preset {
		t.Errorf("mlx = %+v", mlx)
	}
	if !strings.Contains(mlx.Command, url) {
		t.Errorf("command = %q", mlx.Command)
	}
	if prog.Kind != "run" || prog.Endpoint != "" || prog.Model != "" {
		t.Errorf("a program = %+v", prog)
	}
	if models.Load() == 0 {
		t.Error("the server was not asked whether it answers")
	}

	if _, err := z.AskAgent("mlx", req); !errors.Is(err, agents.ErrNotAllowed) {
		t.Fatalf("AskAgent before Allow: %v", err)
	}
	if chats.Load() != 0 {
		t.Fatal("text reached the server before a permission")
	}
	if err := z.AllowAgent("mlx"); err != nil {
		t.Fatal(err)
	}
	id, err := z.AskAgent("", req)
	if err != nil {
		t.Fatal(err)
	}
	if text, errText := finished(t, ev, id); text != "from the server" || errText != "" {
		t.Errorf("answer = %q, error = %q", text, errText)
	}
	// The model changes: asked again.
	e.config(t, "agents:\n  default: mlx\n  commands:\n    mlx: { endpoint: '"+url+"', model: m2 }\n")
	if _, err := z.AskAgent("mlx", req); !errors.Is(err, agents.ErrNotAllowed) {
		t.Errorf("a changed model was still allowed: %v", err)
	}
	// So does the address.
	e.config(t, "agents:\n  commands:\n    mlx: { endpoint: 'http://127.0.0.1:1', model: m1 }\n")
	if _, err := z.AskAgent("mlx", req); !errors.Is(err, agents.ErrNotAllowed) {
		t.Errorf("a changed address was still allowed: %v", err)
	}
	// An address that is not this Mac's never becomes an agent.
	e.config(t, "agents:\n  commands:\n    mlx: { endpoint: 'http://example.com:80' }\n")
	if _, err := z.AskAgent("mlx", req); err == nil {
		t.Error("an agent at another host was asked")
	}
	if list, _ := z.Agents(); len(list) != 0 {
		t.Errorf("agents = %+v", list)
	}
}

// Behaviour 52: no server at the address is "not found", and Ask says so as a failure.
func TestAgentEndpointNoServer(t *testing.T) {
	z, ev, e := agentZen(t, "printf 'ANSWER'\n")
	gone := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := gone.URL
	gone.Close()
	e.config(t, "agents:\n  commands:\n    mlx: { endpoint: '"+url+"' }\n")
	list, err := z.Agents()
	if err != nil || len(list) != 1 || list[0].Found || list[0].Kind != "endpoint" {
		t.Fatalf("Agents = %+v, %v", list, err)
	}
	if err := z.AllowAgent("mlx"); err != nil {
		t.Fatal(err)
	}
	id, err := z.AskAgent("mlx", req)
	if err != nil {
		t.Fatalf("a server that is down is the failure of the request, not a refusal: %v", err)
	}
	if text, errText := finished(t, ev, id); !strings.Contains(errText, "No server answers at "+url) {
		t.Errorf("answer %q, error %q", text, errText)
	}
}

// Security: nothing selected or answered goes to the log for a server either.
func TestAgentEndpointNotLogged(t *testing.T) {
	logs := captureLogs(t)
	z, ev, e := agentZen(t, "printf 'ANSWER'\n")
	url, _, _ := modelServer(t, "grue-answer")
	e.config(t, "agents:\n  commands:\n    mlx: { endpoint: '"+url+"' }\n")
	if err := z.AllowAgent("mlx"); err != nil {
		t.Fatal(err)
	}
	id, err := z.AskAgent("mlx", agents.Request{Action: "ask", Title: "Home", Text: "xyzzy-selected", Question: "plugh-question"})
	if err != nil {
		t.Fatal(err)
	}
	finished(t, ev, id)
	time.Sleep(50 * time.Millisecond)
	got := logs.all()
	for _, secret := range []string{"xyzzy-selected", "plugh-question", "grue-answer"} {
		if strings.Contains(got, secret) {
			t.Errorf("%q is in the log:\n%s", secret, got)
		}
	}
}

// Phase 2d: a chat question is asked as any request; what is in it (the page, the earlier turns, the question, the answer) is
// never logged, only sizes; the first-use prompt shows the page.
func TestAgentChat(t *testing.T) {
	logs := captureLogs(t)
	z, ev, e := agentZen(t, "printf 'grue-answer'\n")
	e.config(t, "agents:\n  commands:\n    t: { run: ["+filepath.Join(e.bin, "agent")+"] }\n")
	r := agents.Request{Action: "chat", Title: "Guide", Question: "plugh-question", Page: "xyzzy-page-body",
		History: []agents.Turn{{Question: "frobozz-old-question", Answer: "frobozz-old-answer"}}}
	p, err := z.AgentPrompt(r)
	if err != nil || !strings.Contains(p, "xyzzy-page-body") || !strings.Contains(p, "plugh-question") || !strings.Contains(p, "frobozz-old-answer") {
		t.Fatalf("AgentPrompt = %q, %v", p, err)
	}
	if _, err := z.AskAgent("t", r); !errors.Is(err, agents.ErrNotAllowed) {
		t.Fatalf("a chat question before Allow: %v", err)
	}
	if e.ran() {
		t.Fatal("the agent ran without a permission")
	}
	if err := z.AllowAgent("t"); err != nil {
		t.Fatal(err)
	}
	id, err := z.AskAgent("t", r)
	if err != nil {
		t.Fatal(err)
	}
	if text, errText := finished(t, ev, id); text != "grue-answer" || errText != "" {
		t.Errorf("answer = %q, error = %q", text, errText)
	}
	if _, err := z.AskAgent("t", agents.Request{Action: "chat", Title: "Guide", Page: "x"}); err == nil {
		t.Error("a chat with no question was asked")
	}
	time.Sleep(50 * time.Millisecond)
	got := logs.all()
	for _, secret := range []string{"xyzzy-page-body", "plugh-question", "frobozz-old-question", "frobozz-old-answer", "grue-answer"} {
		if strings.Contains(got, secret) {
			t.Errorf("%q is in the log:\n%s", secret, got)
		}
	}
	if !strings.Contains(got, "chat") {
		t.Errorf("the outcome of the request is not logged:\n%s", got)
	}
}

// agentZenFolder is agentZen on a folder with these files and the built-in plugins, the agent printing what it was sent.
func agentZenFolder(t *testing.T, files map[string]string) (*Zen, *sink, *agentEnv) {
	t.Helper()
	e := &agentEnv{dir: t.TempDir(), bin: t.TempDir()}
	e.marker = filepath.Join(e.bin, "ran")
	script(t, filepath.Join(e.bin, "agent"), "cat >'"+filepath.Join(e.bin, "input")+"'\ntouch '"+e.marker+"'\nprintf 'ANSWER'\n")
	e.config(t, "agents:\n  default: t\n  commands:\n    t: { run: ["+filepath.Join(e.bin, "agent")+"] }\n")
	ev := &sink{}
	z, err := newZen(zenOptions{Dir: tree(t, files), Mode: "read", Events: ev, Dialogs: &fakeDialogs{}, GlobalPath: filepath.Join(e.dir, "config.yml")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(z.close)
	z.agentLimits = agents.Limits{Silence: 5 * time.Second, Answer: 1 << 16, Line: 1 << 16, Stderr: 1024}
	return z, ev, e
}

// Behaviours 75, 76, 78: an edit or an insert with the page's path gets the guide and the facts from the folder, in the dialog's
// prompt and in what is sent; the path itself is never sent; a request without a path, or an Ask, gets neither.
func TestAssistService(t *testing.T) {
	logs := captureLogs(t)
	z, ev, e := agentZenFolder(t, map[string]string{
		"README.md":      "# Home\n\n- [guide](guide/page.md)\n- [other](guide/other.md)\n",
		"guide/page.md":  "# Install\n\nSee [x](nope-zz.md).\n\nSecond.\n",
		"guide/other.md": "# The other page\n",
	})
	page := "# Install\n\nSee [x](nope-zz.md).\n\nSecond.\n"
	r := agents.Request{Action: "edit", Title: "Install", Text: "See [x](nope-zz.md).", Instruction: "fix the link", Path: "guide/page.md", Page: page, From: 3, To: 3, Target: "selection"}
	p, err := z.AgentPrompt(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"fix the link", "Blocks this page can use", "use these blocks as shown", "line 3: broken link", "nope-zz.md", "README.md — Home", "other.md — The other page"} {
		if !strings.Contains(p, want) {
			t.Errorf("the dialog's prompt lacks %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "guide/page.md") || strings.Contains(p, "Second.") {
		t.Errorf("the page's own path or text outside the target was sent:\n%s", p)
	}
	// The same through AskAgent, after Allow.
	if err := z.AllowAgent("t"); err != nil {
		t.Fatal(err)
	}
	id, err := z.AskAgent("t", r)
	if err != nil {
		t.Fatal(err)
	}
	finished(t, ev, id)
	sent, _ := os.ReadFile(filepath.Join(e.bin, "input"))
	if string(sent) != p {
		t.Errorf("what was sent is not what the dialog showed:\n%s\n---\n%s", sent, p)
	}
	// Insert: the page list but no problems.
	ins := agents.Request{Action: "insert", Title: "Install", Text: "# Install\n\nSee [x](nope-zz.md).", Instruction: "add a note", Path: "guide/page.md", Page: page, Line: 3}
	ip, err := z.AgentPrompt(ins)
	if err != nil || !strings.Contains(ip, "other.md — The other page") || strings.Contains(ip, "broken link") || !strings.Contains(ip, "after line 3") {
		t.Errorf("insert prompt: %v\n%s", err, ip)
	}
	// Without a path, no guide and no facts; an Ask never has them.
	r.Path = ""
	if np, _ := z.AgentPrompt(r); strings.Contains(np, "Blocks this page can use") || strings.Contains(np, "README.md — Home") {
		t.Errorf("a request without a path has the guide:\n%s", np)
	}
	chat := agents.Request{Action: "chat", Title: "Install", Question: "what?", Path: "guide/page.md", Page: page}
	if cp, _ := z.AgentPrompt(chat); strings.Contains(cp, "Blocks this page can use") || strings.Contains(cp, "README.md — Home") {
		t.Errorf("an ask has the guide:\n%s", cp)
	}
	// A path that is not a page: the prompt is made without facts.
	r.Path = "../outside.md"
	if _, err := z.AgentPrompt(r); err != nil {
		t.Errorf("a bad path: %v", err)
	}
	// Nothing of it is logged: not the instruction, the page, the problems or the list.
	time.Sleep(50 * time.Millisecond)
	got := logs.all()
	for _, secret := range []string{"fix the link", "nope-zz.md", "The other page", "ANSWER"} {
		if strings.Contains(got, secret) {
			t.Errorf("%q is in the log:\n%s", secret, got)
		}
	}
}

// Behaviour 77: the check of an answer, over the service.
func TestAssistCheckService(t *testing.T) {
	logs := captureLogs(t)
	z, _, _ := agentZenFolder(t, map[string]string{"README.md": "# Home\n\n[a](gone-qq.md)\n", "x.md": "# X\n"})
	r, err := z.AssistCheck("README.md", "# Home\n\n[a](gone-qq.md)\n", "# Home\n\n[b](other-qq.md)\n\n[c](third-qq.md)\n")
	if err != nil || len(r.New) != 2 || r.Fixed != 1 {
		t.Errorf("check = %+v, %v", r, err)
	}
	if _, err := z.AssistCheck("notes.txt", "a", "b"); err == nil {
		t.Error("a check of a file that is not a page")
	}
	time.Sleep(50 * time.Millisecond)
	if got := logs.all(); strings.Contains(got, "other-qq.md") || strings.Contains(got, "gone-qq.md") {
		t.Errorf("the page's text is in the log:\n%s", got)
	}
}

// The app tells every window when the agents' settings change, so the panel follows a new default at once (#65).
func TestAgentsChangedEvent(t *testing.T) {
	z, ev, _ := agentZen(t, "echo ANSWER\n")
	count := func() (n int) {
		for _, e := range ev.all() {
			if e.Name == "agents:changed" {
				n++
			}
		}
		return n
	}
	if err := z.SetDefaultAgent("t"); err != nil {
		t.Fatal(err)
	}
	if count() != 1 {
		t.Errorf("SetDefaultAgent sent %d agents:changed", count())
	}
	if err := z.AllowAgent("t"); err != nil {
		t.Fatal(err)
	}
	if count() != 2 {
		t.Errorf("AllowAgent: %d events in all", count())
	}
	if err := z.ForgetAgent("t"); err != nil {
		t.Fatal(err)
	}
	if count() != 3 {
		t.Errorf("ForgetAgent: %d events in all", count())
	}
	// A failure sends nothing.
	if err := z.AllowAgent("nope"); err == nil {
		t.Fatal("an unknown agent was allowed")
	}
	if err := z.SetDefaultAgent(""); err == nil {
		t.Fatal("an empty default was set")
	}
	if count() != 3 {
		t.Errorf("a failed call sent an event: %d", count())
	}
}
