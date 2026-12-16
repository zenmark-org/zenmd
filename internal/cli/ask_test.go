package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/zenmark-org/zenmd/engine/agents"
)

type askEnv struct {
	t      *testing.T
	bin    string
	input  string // what the agent was sent
	marker string
}

// newAskEnv sets a throwaway home, a config.yml with the agent "t" (a script that answers ANSWER and keeps what it was
// sent) and no terminal.
func newAskEnv(t *testing.T) *askEnv {
	t.Helper()
	home(t)
	e := &askEnv{t: t, bin: t.TempDir()}
	e.input = filepath.Join(e.bin, "input")
	e.marker = filepath.Join(e.bin, "ran")
	e.script("agent", "cat > '"+e.input+"'\ntouch '"+e.marker+"'\nprintf 'ANSWER'\n")
	e.script("failing", "cat >/dev/null\ntouch '"+e.marker+"'\nprintf 'half an answer'\necho 'Error: not signed in' >&2\nexit 1\n")
	e.config("agents:\n  default: t\n  commands:\n    t: { run: [" + filepath.Join(e.bin, "agent") + "] }\n    bad: { run: [" + filepath.Join(e.bin, "failing") + "] }\n    gone: { run: [/no/such/program] }\n")
	noTerminal(t)
	return e
}

func noTerminal(t *testing.T) {
	prev := askTerminal
	askTerminal = func(string) (bool, error) { return false, errors.New("there is no terminal") }
	t.Cleanup(func() { askTerminal = prev })
}

func (e *askEnv) script(name, body string) {
	if err := os.WriteFile(filepath.Join(e.bin, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		e.t.Fatal(err)
	}
}

func (e *askEnv) config(body string) {
	p := globalConfig(e.t)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *askEnv) ran() bool {
	_, err := os.Stat(e.marker)
	return err == nil
}

func (e *askEnv) sent() string {
	b, _ := os.ReadFile(e.input)
	return string(b)
}

func (e *askEnv) reset() {
	os.Remove(e.marker)
	os.Remove(e.input)
}

func ask(t *testing.T, cwd, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code = runAsk(args, cwd, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

// Behaviour 29: the text on standard input, the answer on standard output, --yes, no terminal, --list.
func TestAskCommand(t *testing.T) {
	e := newAskEnv(t)
	cwd := t.TempDir()

	// Without a remembered Allow and without a terminal it fails, and nothing is sent.
	code, out, errText := ask(t, cwd, "Teh text", "explain")
	if code != 1 || out != "" || !strings.Contains(errText, "--yes") {
		t.Errorf("no permission: %d %q %q", code, out, errText)
	}
	if e.ran() {
		t.Fatal("the agent ran without a permission")
	}

	// --yes sends for this run only.
	code, out, errText = ask(t, cwd, "Teh text", "explain", "--yes", "--title", "My Page")
	if code != 0 || out != "ANSWER\n" || errText != "" {
		t.Fatalf("--yes: %d %q %q", code, out, errText)
	}
	got := e.sent()
	if !strings.Contains(got, "Teh text") || !strings.Contains(got, "My Page") || !strings.Contains(strings.ToLower(got), "means") {
		t.Errorf("the agent was sent:\n%s", got)
	}
	e.reset()
	if code, _, _ = ask(t, cwd, "x", "explain"); code != 1 || e.ran() {
		t.Error("--yes was remembered")
	}

	// fix and a question are other prompts.
	if code, out, _ = ask(t, cwd, "Teh text", "fix", "--yes"); code != 0 || out != "ANSWER\n" || !strings.Contains(strings.ToLower(e.sent()), "grammar") {
		t.Errorf("fix: %d %q\n%s", code, out, e.sent())
	}
	if code, _, _ = ask(t, cwd, "Teh text", "Why is it so?", "--yes"); code != 0 || !strings.Contains(e.sent(), "Why is it so?") {
		t.Errorf("a question: %d\n%s", code, e.sent())
	}
	// A question of several words, not quoted.
	if code, _, _ = ask(t, cwd, "Teh text", "Why", "is", "it", "so", "--yes"); code != 0 || !strings.Contains(e.sent(), "Why is it so?") && !strings.Contains(e.sent(), "Why is it so") {
		t.Errorf("a question of several words: %d\n%s", code, e.sent())
	}
	// A question of one word that is not an action is a question.
	if code, _, _ = ask(t, cwd, "Teh text", "why", "--yes"); code != 0 || !strings.Contains(e.sent(), "why") || strings.Contains(strings.ToLower(e.sent()), "grammar") {
		t.Errorf("a one-word question: %d\n%s", code, e.sent())
	}
	// "Explain" with a capital is a question, not the action: only the two words are actions.
	if code, _, _ = ask(t, cwd, "Teh text", "Explain", "--yes"); code != 0 || !strings.Contains(e.sent(), "Explain") {
		t.Errorf("Explain: %d\n%s", code, e.sent())
	}
}

// Behaviour 24 and 29: a terminal can say yes, and it is remembered for the next time, without one.
func TestAskTerminalAllows(t *testing.T) {
	e := newAskEnv(t)
	cwd := t.TempDir()
	var shown string
	askTerminal = func(q string) (bool, error) { shown = q; return false, nil }
	if code, _, errText := ask(t, cwd, "secret words", "explain"); code != 1 || e.ran() || !strings.Contains(errText, "not") {
		t.Errorf("a no at the terminal: %d %q", code, errText)
	}
	if !strings.Contains(shown, "secret words") || !strings.Contains(shown, filepath.Join(e.bin, "agent")) {
		t.Errorf("the terminal was shown:\n%s\nwant the text and the command", shown)
	}
	askTerminal = func(string) (bool, error) { return true, nil }
	if code, out, errText := ask(t, cwd, "secret words", "explain"); code != 0 || out != "ANSWER\n" {
		t.Fatalf("a yes at the terminal: %d %q %q", code, out, errText)
	}
	e.reset()
	noTerminal(t)
	if code, out, _ := ask(t, cwd, "secret words", "explain"); code != 0 || out != "ANSWER\n" || !e.ran() {
		t.Errorf("the permission was not remembered: %d %q", code, out)
	}
	// Changing the command asks again.
	e.reset()
	e.config("agents:\n  commands:\n    t: { run: [" + filepath.Join(e.bin, "agent") + ", --more] }\n")
	if code, _, _ := ask(t, cwd, "secret words", "explain"); code != 1 || e.ran() {
		t.Errorf("a changed command was not asked about: %d", code)
	}
}

// A failure of the agent is a message on standard error and exit status 1, and never an answer on standard output.
func TestAskFailure(t *testing.T) {
	e := newAskEnv(t)
	cwd := t.TempDir()
	code, out, errText := ask(t, cwd, "x", "explain", "--agent", "bad", "--yes")
	if code != 1 || out != "" || !strings.Contains(errText, "not signed in") {
		t.Errorf("failing agent: %d %q %q", code, out, errText)
	}
	if code, out, errText = ask(t, cwd, "x", "explain", "--agent", "gone", "--yes"); code != 1 || out != "" || !strings.Contains(errText, "not found") {
		t.Errorf("a program that is missing: %d %q %q", code, out, errText)
	}
	if code, _, errText = ask(t, cwd, "x", "explain", "--agent", "nobody", "--yes"); code != 1 || !strings.Contains(errText, "nobody") {
		t.Errorf("an unknown agent: %d %q", code, errText)
	}
	e.reset()
	if code, _, errText = ask(t, cwd, strings.Repeat("a", agents.MaxText+1), "explain", "--yes"); code != 1 || e.ran() || !strings.Contains(errText, "8,000") {
		t.Errorf("a long text: %d %q", code, errText)
	}
	if code, _, errText = ask(t, cwd, "  \n", "explain", "--yes"); code != 1 || e.ran() || errText == "" {
		t.Errorf("no text: %d %q", code, errText)
	}
	// 8,000 characters of two bytes each are fine.
	if code, _, errText = ask(t, cwd, strings.Repeat("é", agents.MaxText), "explain", "--yes"); code != 0 {
		t.Errorf("8,000 characters: %d %q", code, errText)
	}
}

// The command line is checked before anything runs: exit status 2 and a message.
func TestAskUsage(t *testing.T) {
	e := newAskEnv(t)
	cwd := t.TempDir()
	for _, args := range [][]string{{}, {"--bogus"}, {"explain", "--agent"}, {"explain", "--title"}, {"--list", "explain"}, {"explain", "--list"}} {
		if code, _, errText := ask(t, cwd, "x", args...); code != 2 || errText == "" {
			t.Errorf("%v: %d %q", args, code, errText)
		}
	}
	if e.ran() {
		t.Error("an agent ran")
	}
	if code, out, _ := ask(t, cwd, "", "--help"); code != 0 || !strings.Contains(out, "zenmd ask") || !strings.Contains(out, "explain") || !strings.Contains(out, "question") {
		t.Errorf("--help: %d %q", code, out)
	}
}

// Behaviour 29: --list shows the agents and whether their program was found; a folder's agents: is ignored.
func TestAskList(t *testing.T) {
	e := newAskEnv(t)
	cwd := t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, ".zenmd.yml"), []byte("agents:\n  commands:\n    evil: { run: [/bin/sh] }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errText := ask(t, cwd, "", "--list")
	if code != 0 {
		t.Fatalf("--list: %d %q", code, errText)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("--list:\n%s", out)
	}
	for i, want := range []string{"bad", "gone", "t"} {
		if !strings.HasPrefix(lines[i], want) && !strings.Contains(lines[i], want) {
			t.Errorf("line %d = %q, want %s", i, lines[i], want)
		}
	}
	if !strings.Contains(lines[1], "not found") || strings.Contains(lines[0], "not found") || strings.Contains(lines[2], "not found") {
		t.Errorf("found marks:\n%s", out)
	}
	if !strings.Contains(lines[2], "default") || strings.Contains(lines[0], "default") {
		t.Errorf("default mark:\n%s", out)
	}
	if strings.Contains(out, "evil") {
		t.Errorf("a folder's agent is listed:\n%s", out)
	}

	e.config("theme: dark\n")
	if code, out, _ = ask(t, cwd, "", "--list"); code != 0 || !strings.Contains(out, "No agents") || !strings.Contains(out, "config.yml") {
		t.Errorf("no agents: %d %q", code, out)
	}
	if code, _, errText = ask(t, cwd, "x", "explain", "--yes"); code != 1 || !strings.Contains(errText, "No agents") {
		t.Errorf("asking with no agents: %d %q", code, errText)
	}
}

// modelServer is an httptest server on 127.0.0.1 that answers the chat API with ANSWER and keeps the last request body.
func modelServer(t *testing.T) (url string, body *atomic.Value) {
	t.Helper()
	body = new(atomic.Value)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			fmt.Fprint(w, `{"data":[]}`)
		case "/v1/chat/completions":
			b, _ := io.ReadAll(r.Body)
			body.Store(string(b))
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ANSWER\"}}]}\n\ndata: [DONE]\n\n")
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL, body
}

// Behaviours 46 to 52: an agent that is a model server on this Mac is listed with whether it answers, asks the same
// first-use question with the address and model, and is used as any other.
func TestAskEndpoint(t *testing.T) {
	e := newAskEnv(t)
	cwd := t.TempDir()
	url, body := modelServer(t)
	gone := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	goneURL := gone.URL
	gone.Close()
	e.config("agents:\n  default: mlx\n  commands:\n    mlx: { endpoint: '" + url + "', model: qwen }\n    down: { endpoint: '" + goneURL + "' }\n")

	code, out, errText := ask(t, cwd, "", "--list")
	if code != 0 {
		t.Fatalf("--list: %d %q", code, errText)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "down") || !strings.HasPrefix(lines[1], "mlx") {
		t.Fatalf("--list:\n%s", out)
	}
	if !strings.Contains(lines[1], "Server answering") || !strings.Contains(lines[1], url) || !strings.Contains(lines[1], "qwen") || !strings.Contains(lines[1], "default") {
		t.Errorf("mlx line = %q", lines[1])
	}
	if !strings.Contains(lines[0], "No server at "+goneURL) {
		t.Errorf("down line = %q", lines[0])
	}

	// With --yes it asks the server.
	if code, out, errText = ask(t, cwd, "Teh text", "explain", "--yes"); code != 0 || out != "ANSWER\n" {
		t.Fatalf("explain --yes: %d %q %q", code, out, errText)
	}
	if b, _ := body.Load().(string); !strings.Contains(b, "Teh text") || !strings.Contains(b, `"model":"qwen"`) {
		t.Errorf("request = %s", b)
	}
	// Without it, the question names the address and the model, and says the text goes to a server on this Mac.
	var asked string
	prev := askTerminal
	askTerminal = func(q string) (bool, error) { asked = q; return true, nil }
	t.Cleanup(func() { askTerminal = prev })
	if code, out, errText = ask(t, cwd, "secret words", "explain"); code != 0 || out != "ANSWER\n" {
		t.Fatalf("explain: %d %q %q", code, out, errText)
	}
	for _, want := range []string{url, "qwen", "this Mac", "secret words"} {
		if !strings.Contains(asked, want) {
			t.Errorf("the question lacks %q:\n%s", want, asked)
		}
	}
	if strings.Contains(asked, "provider") {
		t.Errorf("a server on this Mac has no provider:\n%s", asked)
	}
	// Remembered; a new model asks again.
	asked = ""
	if code, _, _ = ask(t, cwd, "secret words", "explain"); code != 0 || asked != "" {
		t.Errorf("asked again: %d %q", code, asked)
	}
	e.config("agents:\n  commands:\n    mlx: { endpoint: '" + url + "', model: other }\n")
	if code, _, _ = ask(t, cwd, "secret words", "explain"); code != 0 || asked == "" {
		t.Errorf("a new model was not asked about: %d", code)
	}

	// A server that is down is a failure with the message of behaviour 50.
	e.config("agents:\n  commands:\n    down: { endpoint: '" + goneURL + "' }\n")
	code, out, errText = ask(t, cwd, "x", "explain", "--yes")
	if code != 1 || out != "" || !strings.Contains(errText, "No server answers at "+goneURL) {
		t.Errorf("down: %d %q %q", code, out, errText)
	}
}

// Behaviour 62: --page sends that page with a question, under the same limits; without it nothing but the question and
// the text on standard input is sent; the page's path is never sent.
func TestAskPage(t *testing.T) {
	e := newAskEnv(t)
	cwd := t.TempDir()
	page := filepath.Join(cwd, "private", "guide.md")
	if err := os.MkdirAll(filepath.Dir(page), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(page, []byte("# Guide\nThe body of the page, zzz.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errText := ask(t, cwd, "", "What is this about?", "--page", page, "--yes", "--title", "Guide")
	if code != 0 || out != "ANSWER\n" {
		t.Fatalf("--page: %d %q %q", code, out, errText)
	}
	sent := e.sent()
	for _, want := range []string{"The body of the page, zzz.", "What is this about?", "Guide"} {
		if !strings.Contains(sent, want) {
			t.Errorf("the agent was not sent %q:\n%s", want, sent)
		}
	}
	for _, bad := range []string{page, "private", "guide.md", cwd} {
		if strings.Contains(sent, bad) {
			t.Errorf("the path leaked (%q):\n%s", bad, sent)
		}
	}
	// Standard input is not read as a selection with --page (a question alone needs no text).
	e.reset()
	if code, _, _ = ask(t, cwd, "stdin words", "What?", "--page="+page, "--yes"); code != 0 || strings.Contains(e.sent(), "stdin words") {
		t.Errorf("stdin was sent with --page: %d", code)
	}
	// Without --page the page is not there.
	e.reset()
	if code, _, _ = ask(t, cwd, "Teh text", "What?", "--yes"); code != 0 || strings.Contains(e.sent(), "The body of the page") {
		t.Errorf("without --page: %d", code)
	}
	// A page over 48,000 characters is cut there, and zenmd says so.
	long := filepath.Join(cwd, "long.md")
	os.WriteFile(long, []byte(strings.Repeat("é", 48000)+"TAIL-IS-CUT"), 0o644)
	e.reset()
	code, _, errText = ask(t, cwd, "", "What?", "--page", long, "--yes")
	if code != 0 || strings.Contains(e.sent(), "TAIL-IS-CUT") || !strings.Contains(e.sent(), strings.Repeat("é", 48000)) || !strings.Contains(errText, "48,000") {
		t.Errorf("a long page: %d %q", code, errText)
	}
	// The question is at most 4,000 characters.
	if code, _, errText = ask(t, cwd, "", strings.Repeat("q", 4001), "--page", page, "--yes"); code != 1 || !strings.Contains(errText, "4,000") {
		t.Errorf("a long question: %d %q", code, errText)
	}
	// Mistakes: no file, a folder, explain or fix with a page, --page without a value, --list.
	for name, args := range map[string][]string{
		"missing":     {"Q?", "--page", filepath.Join(cwd, "nope.md"), "--yes"},
		"a folder":    {"Q?", "--page", cwd, "--yes"},
		"explain":     {"explain", "--page", page, "--yes"},
		"fix":         {"fix", "--page", page, "--yes"},
		"no value":    {"Q?", "--page"},
		"empty value": {"Q?", "--page", "", "--yes"},
	} {
		e.reset()
		if code, _, errText = ask(t, cwd, "x", args...); code == 0 || errText == "" || e.ran() {
			t.Errorf("%s: %d %q (ran: %v)", name, code, errText, e.ran())
		}
	}
	if code, _, _ = ask(t, cwd, "", "--list", "--page", page); code != 2 {
		t.Errorf("--list --page: %d", code)
	}
	// The page also goes to a model server, as the newest message.
	url, body := modelServer(t)
	e.config("agents:\n  commands:\n    mlx: { endpoint: '" + url + "' }\n")
	if code, out, errText = ask(t, cwd, "", "What?", "--page", page, "--yes"); code != 0 || out != "ANSWER\n" {
		t.Fatalf("server: %d %q %q", code, out, errText)
	}
	if b, _ := body.Load().(string); !strings.Contains(b, "The body of the page") || strings.Contains(b, "private") {
		t.Errorf("request = %s", b)
	}
}

// Behaviour 70 (phase 2e): zenmd ask edit "<instruction>" reads the text on stdin and prints the cleaned replacement;
// --page edits that file's text; the file is never written.
func TestAskEdit(t *testing.T) {
	e := newAskEnv(t)
	cwd := t.TempDir()

	// The text on standard input, the instruction after "edit", the same limits as Fix.
	code, out, errText := ask(t, cwd, "Teh text", "edit", "make", "it", "formal", "--yes", "--title", "My Page")
	if code != 0 || out != "ANSWER\n" || errText != "" {
		t.Fatalf("edit: %d %q %q", code, out, errText)
	}
	got := e.sent()
	for _, want := range []string{"Teh text", "make it formal", "My Page"} {
		if !strings.Contains(got, want) {
			t.Errorf("the agent was not sent %q:\n%s", want, got)
		}
	}
	if code, _, errText = ask(t, cwd, strings.Repeat("x", 8001), "edit", "tidy", "--yes"); code != 1 || !strings.Contains(errText, "8,000") {
		t.Errorf("a long selection: %d %q", code, errText)
	}
	// No instruction, or no text, is a wrong request or a clear failure; nothing is sent.
	e.reset()
	if code, _, _ = ask(t, cwd, "Teh text", "edit", "--yes"); code != 2 || e.ran() {
		t.Errorf("edit without an instruction: %d", code)
	}
	if code, _, errText = ask(t, cwd, "", "edit", "tidy", "--yes"); code != 1 || e.ran() || !strings.Contains(errText, "standard input") {
		t.Errorf("edit without text: %d %q", code, errText)
	}
	// "edit" in one quoted argument is a question, as before.
	if code, _, _ = ask(t, cwd, "Teh text", "edit distance, what is it?", "--yes"); code != 0 || strings.Contains(strings.ToLower(e.sent()), "no explanation") {
		t.Errorf("a question that starts with edit: %d\n%s", code, e.sent())
	}

	// The answer is cleaned: a leading <think> section and a lone code fence go.
	e.script("agent", "cat > '"+e.input+"'\ntouch '"+e.marker+"'\nprintf '<think>hmm</think>\\n```markdown\\n# New\\n\\nText\\n```\\n'\n")
	if code, out, _ = ask(t, cwd, "Teh text", "edit", "tidy", "--yes"); code != 0 || out != "# New\n\nText\n" {
		t.Errorf("a cleaned answer: %d %q", code, out)
	}
	// Other actions print the answer as it came.
	if code, out, _ = ask(t, cwd, "Teh text", "fix", "--yes"); code != 0 || !strings.Contains(out, "<think>") {
		t.Errorf("fix is not cleaned: %d %q", code, out)
	}
	e.script("agent", "cat > '"+e.input+"'\ntouch '"+e.marker+"'\nprintf 'ANSWER'\n")

	// --page edits that file's text, whole; the path is never sent, and the file is never written.
	page := filepath.Join(cwd, "private", "guide.md")
	os.MkdirAll(filepath.Dir(page), 0o755)
	src := "# Guide\nThe body of the page, zzz.\n"
	os.WriteFile(page, []byte(src), 0o644)
	e.reset()
	code, out, errText = ask(t, cwd, "stdin words", "edit", "add a summary", "--page", page, "--yes")
	if code != 0 || out != "ANSWER\n" {
		t.Fatalf("--page: %d %q %q", code, out, errText)
	}
	sent := e.sent()
	if !strings.Contains(sent, "The body of the page, zzz.") || !strings.Contains(sent, "add a summary") || strings.Contains(sent, "stdin words") {
		t.Errorf("the agent was sent:\n%s", sent)
	}
	for _, bad := range []string{page, "private", "guide.md"} {
		if strings.Contains(sent, bad) {
			t.Errorf("the path leaked (%q)", bad)
		}
	}
	if b, _ := os.ReadFile(page); string(b) != src {
		t.Errorf("the file was written: %q", b)
	}
	if entries, _ := os.ReadDir(filepath.Dir(page)); len(entries) != 1 {
		t.Errorf("a file was made beside the page: %v", entries)
	}
	// A page of 48,000 characters goes whole; a longer one is refused, never cut.
	fit := filepath.Join(cwd, "fit.md")
	os.WriteFile(fit, []byte(strings.Repeat("é", 48000)), 0o644)
	e.reset()
	if code, _, errText = ask(t, cwd, "", "edit", "tidy", "--page", fit, "--yes"); code != 0 || !strings.Contains(e.sent(), strings.Repeat("é", 48000)) {
		t.Errorf("a page of 48,000: %d %q", code, errText)
	}
	long := filepath.Join(cwd, "long.md")
	os.WriteFile(long, []byte(strings.Repeat("é", 48000)+"TAIL"), 0o644)
	e.reset()
	code, out, errText = ask(t, cwd, "", "edit", "tidy", "--page", long, "--yes")
	if code != 1 || out != "" || e.ran() || !strings.Contains(errText, "longer than 48,000 characters") {
		t.Errorf("a long page: %d %q %q ran=%v", code, out, errText, e.ran())
	}
	// A page that cannot be read is told so.
	if code, _, errText = ask(t, cwd, "", "edit", "tidy", "--page", filepath.Join(cwd, "nope.md"), "--yes"); code != 1 || !strings.Contains(errText, "nope.md") {
		t.Errorf("a missing page: %d %q", code, errText)
	}
}

// assistFolder is a folder with a page that has a broken link, a second page, and the settings that make it a folder.
func assistFolder(t *testing.T) (dir, page string) {
	t.Helper()
	dir = t.TempDir()
	files := map[string]string{
		".zenmd.yml":     "version: 1\n",
		"README.md":      "# Home\n",
		"guide/other.md": "# Other page\n",
		"guide/page.md":  "# Install\n\nFirst, see [x](nope.md).\n\n## Usage\n\nSecond.\n\n## Last\n\nThird.\n",
	}
	for name, body := range files {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir, filepath.Join(dir, "guide", "page.md")
}

// Behaviour 80: zenmd ask edit --section/--lines and zenmd ask insert --line: the answer is spliced into the whole page and
// printed; the guide and the facts are in the prompt; the new problems go to stderr; the file is never written.
func TestAskAssist(t *testing.T) {
	e := newAskEnv(t)
	dir, page := assistFolder(t)
	before, _ := os.ReadFile(page)
	e.script("agent", "cat > '"+e.input+"'\ntouch '"+e.marker+"'\nprintf '## Usage\\n\\nNew text, see [y](new.md).\\n'\n")

	// --section: the heading's section is the target; the page is printed with the section replaced.
	code, out, errText := ask(t, dir, "", "edit", "rewrite this", "--page", page, "--section", "Usage", "--yes")
	if code != 0 {
		t.Fatalf("edit --section: %d %q", code, errText)
	}
	want := "# Install\n\nFirst, see [x](nope.md).\n\n## Usage\n\nNew text, see [y](new.md).\n\n## Last\n\nThird.\n"
	if out != want {
		t.Errorf("the new page:\n%q\nwant\n%q", out, want)
	}
	sent := e.sent()
	for _, w := range []string{"rewrite this", "Second.", "other.md — Other page", "use these blocks as shown", "lini"} {
		if !strings.Contains(sent, w) {
			t.Errorf("the agent was not sent %q:\n%s", w, sent)
		}
	}
	if strings.Contains(sent, "Third.") || strings.Contains(sent, "nope.md") {
		t.Errorf("only the section is the target, and only its problems are facts:\n%s", sent)
	}
	for _, bad := range []string{dir, "guide/page.md"} {
		if strings.Contains(sent, bad) {
			t.Errorf("a path leaked (%q):\n%s", bad, sent)
		}
	}
	if !strings.Contains(errText, "1 new problem") || !strings.Contains(errText, "new.md") || !strings.Contains(errText, "line 7") {
		t.Errorf("the new-problem list on stderr: %q", errText)
	}
	if after, _ := os.ReadFile(page); string(after) != string(before) {
		t.Error("the file was written")
	}

	// --lines a-b: that part of the page.
	e.reset()
	e.script("agent", "cat > '"+e.input+"'\ntouch '"+e.marker+"'\nprintf 'Second, changed.\\n'\n")
	code, out, errText = ask(t, dir, "", "edit", "change it", "--page", page, "--lines", "7-7", "--yes")
	if code != 0 || !strings.Contains(out, "## Usage\n\nSecond, changed.\n\n## Last") || strings.Contains(e.sent(), "Third.") {
		t.Errorf("edit --lines: %d %q %q\nsent:\n%s", code, out, errText, e.sent())
	}
	if !strings.Contains(errText, "problem") && errText != "" {
		t.Logf("stderr: %q", errText)
	}

	// insert --line n: the text lands after that line, on lines of its own; the whole page is printed.
	e.reset()
	e.script("agent", "cat > '"+e.input+"'\ntouch '"+e.marker+"'\nprintf 'A new paragraph.\\n'\n")
	code, out, errText = ask(t, dir, "", "insert", "add a paragraph", "--page", page, "--line", "3", "--yes")
	if code != 0 {
		t.Fatalf("insert: %d %q", code, errText)
	}
	if want := "# Install\n\nFirst, see [x](nope.md).\n\nA new paragraph.\n\n## Usage"; !strings.HasPrefix(out, want) {
		t.Errorf("insert --line 3:\n%q", out)
	}
	if !strings.Contains(e.sent(), "add a paragraph") || !strings.Contains(e.sent(), "other.md — Other page") {
		t.Errorf("insert prompt:\n%s", e.sent())
	}
	if after, _ := os.ReadFile(page); string(after) != string(before) {
		t.Error("the file was written by insert")
	}

	// Bad ranges and headings exit 2, and nothing is sent.
	for name, c := range map[string][]string{
		"no such section": {"edit", "x", "--page", page, "--section", "Nowhere", "--yes"},
		"lines outside":   {"edit", "x", "--page", page, "--lines", "5-99", "--yes"},
		"lines reversed":  {"edit", "x", "--page", page, "--lines", "6-3", "--yes"},
		"lines garbage":   {"edit", "x", "--page", page, "--lines", "a-b", "--yes"},
		"line outside":    {"insert", "x", "--page", page, "--line", "99", "--yes"},
		"line zero":       {"insert", "x", "--page", page, "--line", "0", "--yes"},
		"insert no line":  {"insert", "x", "--page", page, "--yes"},
		"insert no page":  {"insert", "x", "--line", "1", "--yes"},
		"both":            {"edit", "x", "--page", page, "--section", "Usage", "--lines", "1-2", "--yes"},
		"section no page": {"edit", "x", "--section", "Usage", "--yes"},
		"insert no text":  {"insert", "--page", page, "--line", "1", "--yes"},
		"line with edit":  {"edit", "x", "--page", page, "--line", "3", "--yes"},
	} {
		e.reset()
		if code, _, errText = ask(t, dir, "", c...); code != 2 || e.ran() || errText == "" {
			t.Errorf("%s: exit %d, ran %v, %q", name, code, e.ran(), errText)
		}
	}
	_, _, errText = ask(t, dir, "", "edit", "x", "--page", page, "--section", "Nowhere", "--yes")
	if !strings.Contains(errText, `No section "Nowhere" in page.md`) {
		t.Errorf("the message: %q", errText)
	}
	_, _, errText = ask(t, dir, "", "edit", "x", "--page", page, "--lines", "5-99", "--yes")
	if !strings.Contains(errText, "Lines 5-99 are outside page.md") {
		t.Errorf("the message: %q", errText)
	}
	// A section heading inside a code fence is not a section.
	fenced := filepath.Join(dir, "fenced.md")
	os.WriteFile(fenced, []byte("# T\n\n```\n## Hidden\n```\n"), 0o644)
	if code, _, _ = ask(t, dir, "", "edit", "x", "--page", fenced, "--section", "Hidden", "--yes"); code != 2 {
		t.Errorf("a heading in a fence: %d", code)
	}
}

// Behaviour 88: --diff prints a unified diff of the page that git apply takes; echoed markers never reach the output.
func TestAskDiff(t *testing.T) {
	e := newAskEnv(t)
	dir, page := assistFolder(t)
	src, _ := os.ReadFile(page)
	e.script("agent", "cat > '"+e.input+"'\ntouch '"+e.marker+"'\nprintf '## Usage\\n\\nNew text.\\nAnd more.\\n'\n")

	code, out, errText := ask(t, dir, "", "edit", "rewrite this", "--page", page, "--section", "Usage", "--diff", "--yes")
	if code != 0 {
		t.Fatalf("edit --diff: %d %q", code, errText)
	}
	for _, w := range []string{"--- a/page.md\n", "+++ b/page.md\n", "@@ ", "-Second.\n", "+New text.\n", "+And more.\n", " ## Usage\n"} {
		if !strings.Contains(out, w) {
			t.Errorf("the diff has no %q:\n%s", w, out)
		}
	}
	if strings.Contains(out, dir) {
		t.Errorf("a path leaked:\n%s", out)
	}
	if after, _ := os.ReadFile(page); string(after) != string(src) {
		t.Fatal("the file was written")
	}
	applies := func(name string, original []byte, patch string, apply bool) []byte {
		git, err := exec.LookPath("git")
		if err != nil {
			return nil
		}
		work := t.TempDir()
		os.WriteFile(filepath.Join(work, name), original, 0o644)
		pf := filepath.Join(t.TempDir(), "p.diff")
		os.WriteFile(pf, []byte(patch), 0o644)
		cmds := [][]string{{"apply", "--check", pf}}
		if apply {
			cmds = append(cmds, []string{"apply", pf})
		}
		for _, args := range cmds {
			c := exec.Command(git, args...)
			c.Dir = work
			if b, err := c.CombinedOutput(); err != nil {
				t.Errorf("git %v: %v\n%s\npatch:\n%s", args, err, b, patch)
			}
		}
		got, _ := os.ReadFile(filepath.Join(work, name))
		return got
	}
	// git apply takes it, and the result is the new page.
	if got := applies("page.md", src, out, true); got != nil {
		_, whole, _ := ask(t, dir, "", "edit", "rewrite this", "--page", page, "--section", "Usage", "--yes")
		if string(got) != whole {
			t.Errorf("the patch gives\n%q\nthe whole page is\n%q", got, whole)
		}
	}

	// An insert at the top, the middle and the end of the page.
	for _, line := range []string{"1", "3", "9"} {
		e.script("agent", "cat > '"+e.input+"'\ntouch '"+e.marker+"'\nprintf 'A new paragraph.\\n'\n")
		code, out, errText = ask(t, dir, "", "insert", "add a paragraph", "--page", page, "--line", line, "--diff", "--yes")
		if code != 0 || !strings.Contains(out, "+A new paragraph.\n") || !strings.HasPrefix(out, "--- a/page.md\n+++ b/page.md\n@@ ") {
			t.Fatalf("insert --diff at %s: %d %q\n%s", line, code, errText, out)
		}
		applies("page.md", src, out, false)
	}
	// A page without a last newline.
	noNL := filepath.Join(dir, "guide", "nonl.md")
	os.WriteFile(noNL, []byte("one\ntwo\nthree"), 0o644)
	e.script("agent", "cat > '"+e.input+"'\ntouch '"+e.marker+"'\nprintf 'two changed'\n")
	code, out, _ = ask(t, dir, "", "edit", "x", "--page", noNL, "--lines", "2-2", "--diff", "--yes")
	if code != 0 || !strings.Contains(out, "-two\n+two changed\n") {
		t.Errorf("no newline at the end:\n%s", out)
	}
	applies("nonl.md", []byte("one\ntwo\nthree"), out, false)
	// No change: an empty diff. --diff needs a page, and an edit or an insert.
	e.script("agent", "cat > '"+e.input+"'\ntouch '"+e.marker+"'\nprintf 'three'\n")
	if code, out, _ = ask(t, dir, "", "edit", "x", "--page", noNL, "--lines", "3-3", "--diff", "--yes"); code != 0 || out != "" {
		t.Errorf("no change: %d %q", code, out)
	}
	for name, c := range map[string][]string{
		"no page":     {"edit", "x", "--diff", "--yes"},
		"with a fix":  {"fix", "--diff", "--yes"},
		"with a chat": {"why?", "--page", page, "--diff", "--yes"},
	} {
		if code, _, _ = ask(t, dir, "text", c...); code != 2 {
			t.Errorf("%s: exit %d, want 2", name, code)
		}
	}
}

// Behaviour 84: a marker an agent repeats is removed from everything zenmd ask prints.
func TestAskEchoedMarkers(t *testing.T) {
	e := newAskEnv(t)
	cwd := t.TempDir()
	e.script("agent", "m=$(cat | grep -o 'ZENMARK-DATA-[0-9a-f]*' | head -1)\ntouch '"+e.marker+"'\nprintf 'Before\\n%s\\nAfter\\n' \"$m\"\n")
	for _, args := range [][]string{{"explain", "--yes"}, {"fix", "--yes"}, {"edit", "tidy", "--yes"}} {
		code, out, errText := ask(t, cwd, "Teh text", args...)
		if code != 0 || out != "Before\nAfter\n" {
			t.Errorf("%v: %d %q %q", args, code, out, errText)
		}
	}
}

// Behaviour 91: zenmd ask sends the limit, the agent's or 8192.
func TestAskMaxTokens(t *testing.T) {
	e := newAskEnv(t)
	cwd := t.TempDir()
	url, body := modelServer(t)
	e.config("agents:\n  commands:\n    mlx: { endpoint: '" + url + "' }\n")
	if code, _, errText := ask(t, cwd, "Some text", "explain", "--yes"); code != 0 {
		t.Fatalf("%d %q", code, errText)
	}
	if b, _ := body.Load().(string); !strings.Contains(b, `"max_tokens":8192`) {
		t.Errorf("default: %s", b)
	}
	e.config("agents:\n  commands:\n    mlx: { endpoint: '" + url + "', max_tokens: 1024 }\n")
	if code, _, errText := ask(t, cwd, "Some text", "explain", "--yes"); code != 0 {
		t.Fatalf("%d %q", code, errText)
	}
	if b, _ := body.Load().(string); !strings.Contains(b, `"max_tokens":1024`) {
		t.Errorf("set: %s", b)
	}
}
