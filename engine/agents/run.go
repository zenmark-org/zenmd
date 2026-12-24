package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	contain "github.com/zenmark-org/zenmd/internal/proc"
)

// Limits are what stops an agent, and how much of its output is kept. Zero fields take the default. Tests set small ones.
type Limits struct {
	Silence time.Duration // stopped after this long without any output
	Answer  int           // bytes of answer; one more is cut and stopped
	Line    int           // bytes of one line of the claude preset's output; a longer line is skipped
	Stderr  int           // bytes of the error output (and of what an agent printed) kept for a failure's message
}

// DefaultLimits: 120 s without output, 256 KB of answer.
var DefaultLimits = Limits{Silence: 120 * time.Second, Answer: 256 * 1024, Line: 4 << 20, Stderr: 2000}

func (l Limits) filled() Limits {
	d := DefaultLimits
	if l.Silence > 0 {
		d.Silence = l.Silence
	}
	if l.Answer > 0 {
		d.Answer = l.Answer
	}
	if l.Line > 0 {
		d.Line = l.Line
	}
	if l.Stderr > 0 {
		d.Stderr = l.Stderr
	}
	return d
}

// Failure is an agent that ran and did not give an answer: it said so, its exit status is not 0, or it printed nothing.
// Message is what it printed, or what Zenmark says about it. A failure is never an answer.
type Failure struct{ Message string }

// Error is the message.
func (f *Failure) Error() string { return f.Message }

type stopError struct {
	kind error
	msg  string
}

func (e *stopError) Error() string        { return e.msg }
func (e *stopError) Is(target error) bool { return target == e.kind }

var (
	// ErrCancelled: the request was cancelled (its context ended), and the agent and its children were stopped.
	ErrCancelled = errors.New("The request was cancelled.")
	// ErrSilent: the agent printed nothing for too long and was stopped.
	ErrSilent = errors.New("The agent was silent for too long.")
	// ErrTooLong: the answer was longer than the limit; what was given before is a cut answer, not an answer.
	ErrTooLong = errors.New("The answer was too long.")
)

func size(n int) string {
	if n >= 1024 && n%1024 == 0 {
		return fmt.Sprintf("%d KB", n/1024)
	}
	return fmt.Sprintf("%d bytes", n)
}

// Ask runs agent a on r with the default limits and writes the answer to out as it comes. It returns nil when the
// agent finished successfully with an answer. Anything else is an error and what out got is not an answer: a *Failure
// (the agent said so, exit status, nothing printed), ErrCancelled, ErrSilent or ErrTooLong, or the refusal of the request.
// Ask does not check permission: the caller does (Store).
func Ask(ctx context.Context, a Agent, r Request, out io.Writer) error {
	return AskWith(ctx, a, r, out, DefaultLimits)
}

// AskWith is Ask with limits of its own.
func AskWith(ctx context.Context, a Agent, r Request, out io.Writer, limits Limits) error {
	l := limits.filled()
	if len(r.Images) > 0 && !a.TakesImages() {
		return ErrTextOnly
	}
	// A line of the answer that repeats a marker of the prompt is removed as it streams (behaviour 84).
	filter := newMarkerFilter(out)
	out = filter
	defer filter.Flush()
	if a.Endpoint != "" {
		return askEndpoint(ctx, a, r, out, l)
	}
	prompt, err := Prompt(r)
	if err != nil {
		return err
	}
	if a.Found == "" || len(a.Run) == 0 {
		name := a.ID
		return &Failure{fmt.Sprintf("The program of the agent %q was not found. Install it, or give its full path in config.yml.", name)}
	}
	if ctx.Err() != nil {
		return ErrCancelled
	}
	dir, err := os.MkdirTemp("", "zenmark-agent-")
	if err != nil {
		return &Failure{"Zenmark could not make a folder to run the agent in."}
	}
	defer os.RemoveAll(dir)

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	st := &state{out: out, l: l, stream: a.Preset == PresetClaude, cancel: cancel}
	st.timer = time.AfterFunc(l.Silence, func() {
		st.stop(&stopError{ErrSilent, fmt.Sprintf("The agent was silent for %s and was stopped.", silence(l.Silence))})
	})
	defer st.timer.Stop()

	args := a.Run[1:]
	var stdin io.Reader = strings.NewReader(prompt)
	if len(r.Images) > 0 {
		line, err := claudeInput(prompt, r.Images)
		if err != nil {
			return &Failure{"Zenmark could not make the request."}
		}
		args = append(slices.Clone(args), "--input-format", "stream-json")
		stdin = bytes.NewReader(line)
	}
	cmd := exec.CommandContext(runCtx, a.Found, args...)
	cmd.Dir = dir
	cmd.Env = Environ(a)
	cmd.Stdin = stdin
	cmd.Stdout = (*outSink)(st)
	cmd.Stderr = (*errSink)(st)
	// cmd.Cancel can run as soon as Start has begun, before the container is known.
	var grp atomic.Pointer[contain.Contained]
	cmd.Cancel = func() error {
		if g := grp.Load(); g != nil {
			_ = (*g).Kill()
		}
		_ = cmd.Process.Kill()
		return nil
	}
	cmd.WaitDelay = time.Second // a child that kept the output open does not hold the answer back
	g, err := contain.Start(cmd)
	if err != nil {
		return &Failure{fmt.Sprintf("The agent %q could not be started.", a.ID)}
	}
	grp.Store(&g)
	defer g.Close()
	st.timer.Reset(l.Silence)
	waitErr := cmd.Wait()
	_ = g.Kill() // whatever the agent left running goes with it
	st.timer.Stop()
	st.finish()

	if cause := st.cause(); cause != nil {
		return cause
	}
	if ctx.Err() != nil {
		return ErrCancelled
	}
	exited := cmd.ProcessState != nil && cmd.ProcessState.Success()
	if waitErr != nil && !(errors.Is(waitErr, exec.ErrWaitDelay) && exited) {
		return st.failure(exitText(waitErr, cmd))
	}
	return st.verdict()
}

func silence(d time.Duration) string {
	if d >= time.Second {
		return fmt.Sprintf("%d seconds", int(d/time.Second))
	}
	return fmt.Sprintf("%d ms", d/time.Millisecond)
}

func exitText(err error, cmd *exec.Cmd) string {
	var ee *exec.ExitError
	if errors.As(err, &ee) && cmd.ProcessState != nil {
		if code := cmd.ProcessState.ExitCode(); code >= 0 {
			return fmt.Sprintf("The agent stopped with exit status %d.", code)
		}
		return "The agent was stopped by a signal."
	}
	return "The agent could not be run to the end."
}

// state is one run: what came out, and why it was stopped.
type state struct {
	out    io.Writer
	l      Limits
	stream bool
	cancel context.CancelFunc
	timer  *time.Timer

	mu        sync.Mutex
	stopped   error  // why Zenmark stopped it (silence, size)
	given     int    // bytes of answer written to out
	visible   bool   // some of it is not white space
	lastEnd   string // the last finish_reason of a model server
	thinking  bool   // a <think> section of a server's reasoning field is open (endpoint.go)
	pending   []byte // the start of a character, for the plain text
	head      []byte // the first bytes of standard output, for a failure's message
	stderr    []byte
	stderrCut bool

	// the claude preset
	line      []byte
	skipping  bool
	sawDelta  bool
	gotResult bool
	resultErr bool
	result    string
}

func (s *state) cause() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopped
}

// stop ends the run for a reason of Zenmark's own; the first reason stays.
func (s *state) stop(err error) {
	s.mu.Lock()
	if s.stopped == nil {
		s.stopped = err
	}
	s.mu.Unlock()
	s.cancel()
}

func (s *state) touch() { s.timer.Reset(s.l.Silence) }

// emit gives text to the answer, up to the limit; a text that goes over is cut at a character and stops the agent.
func (s *state) emit(text string) { s.put(text, true) }

// put gives text to the answer within the size limit; answer says whether it counts as the answer (not thinking).
func (s *state) put(text string, answer bool) {
	if text == "" {
		return
	}
	s.mu.Lock()
	if s.stopped != nil {
		s.mu.Unlock()
		return
	}
	room := s.l.Answer - s.given
	over := len(text) > room
	if over {
		text = text[:room]
		for len(text) > 0 && !utf8.ValidString(text) {
			text = text[:len(text)-1]
		}
	}
	s.given += len(text)
	s.visible = s.visible || (answer && strings.TrimSpace(text) != "")
	s.mu.Unlock()
	if text != "" {
		_, _ = io.WriteString(s.out, text)
	}
	if over {
		s.stop(&stopError{ErrTooLong, fmt.Sprintf("The answer was longer than %s and was cut.", size(s.l.Answer))})
	}
}

type outSink state

func (o *outSink) Write(p []byte) (int, error) {
	s := (*state)(o)
	s.touch()
	s.mu.Lock()
	if room := s.l.Stderr - len(s.head); room > 0 {
		s.head = append(s.head, p[:min(room, len(p))]...)
	}
	s.mu.Unlock()
	if s.stream {
		s.streamWrite(p)
	} else {
		s.plainWrite(p)
	}
	return len(p), nil
}

type errSink state

func (e *errSink) Write(p []byte) (int, error) {
	s := (*state)(e)
	s.touch()
	s.mu.Lock()
	if room := s.l.Stderr - len(s.stderr); room > 0 {
		s.stderr = append(s.stderr, p[:min(room, len(p))]...)
	}
	if len(s.stderr) >= s.l.Stderr {
		s.stderrCut = true
	}
	s.mu.Unlock()
	return len(p), nil
}

// incomplete is how many bytes at the end of b are the start of a character that is not all there yet.
func incomplete(b []byte) int {
	for i := 1; i <= 3 && i <= len(b); i++ {
		if utf8.RuneStart(b[len(b)-i]) {
			if !utf8.FullRune(b[len(b)-i:]) {
				return i
			}
			return 0
		}
	}
	return 0
}

func (s *state) plainWrite(p []byte) {
	s.mu.Lock()
	b := append(s.pending, p...)
	keep := incomplete(b)
	s.pending = append([]byte(nil), b[len(b)-keep:]...)
	b = b[:len(b)-keep]
	s.mu.Unlock()
	s.emit(strings.ToValidUTF8(string(b), "�"))
}

// streamWrite reads the claude preset's output line by line. A line longer than the limit is skipped, not read into memory.
func (s *state) streamWrite(p []byte) {
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		chunk := p
		if i >= 0 {
			chunk = p[:i]
		}
		if !s.skipping {
			if len(s.line)+len(chunk) > s.l.Line {
				s.skipping, s.line = true, nil
			} else {
				s.line = append(s.line, chunk...)
			}
		}
		if i < 0 {
			return
		}
		if !s.skipping {
			s.streamLine(s.line)
		}
		s.skipping, s.line = false, s.line[:0]
		p = p[i+1:]
	}
}

type streamEvent struct {
	Type  string `json:"type"`
	Event struct {
		Type  string `json:"type"`
		Delta struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
	} `json:"event"`
	IsError bool   `json:"is_error"`
	Result  string `json:"result"`
}

func (s *state) streamLine(line []byte) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 || line[0] != '{' {
		return
	}
	var ev streamEvent
	if json.Unmarshal(line, &ev) != nil {
		return
	}
	switch ev.Type {
	case "stream_event":
		if ev.Event.Type == "content_block_delta" && ev.Event.Delta.Type == "text_delta" && ev.Event.Delta.Text != "" {
			s.sawDelta = true
			s.emit(ev.Event.Delta.Text)
		}
	case "result":
		s.gotResult, s.resultErr, s.result = true, ev.IsError, ev.Result
	}
}

// finish is called when the process is over and nothing more is written.
func (s *state) finish() {
	if !s.stream {
		s.mu.Lock()
		rest := s.pending
		s.pending = nil
		s.mu.Unlock()
		s.emit(strings.ToValidUTF8(string(rest), "�"))
	}
}

func (s *state) capped(b []byte, cut bool) string {
	t := strings.TrimSpace(strings.ToValidUTF8(string(b), "�"))
	if len(b) >= s.l.Stderr {
		cut = true
	}
	if len(t) > s.l.Stderr {
		t = t[:s.l.Stderr]
		for len(t) > 0 && !utf8.ValidString(t) {
			t = t[:len(t)-1]
		}
		cut = true
	}
	if cut {
		t += "…"
	}
	return t
}

// failure is a Failure whose message is what the agent printed (error output first), else fallback.
func (s *state) failure(fallback string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stream && s.gotResult && s.resultErr {
		if t := s.capped([]byte(s.result), false); t != "" {
			return &Failure{t}
		}
	}
	if t := s.capped(s.stderr, s.stderrCut); t != "…" && t != "" {
		return &Failure{t}
	}
	if !s.stream {
		if t := s.capped(s.head, false); t != "…" && t != "" {
			return &Failure{t}
		}
	}
	return &Failure{fallback}
}

// verdict decides a run that exited with status 0: an answer, or a failure.
func (s *state) verdict() error {
	s.mu.Lock()
	gotResult, resultErr, result, sawDelta := s.gotResult, s.resultErr, s.result, s.sawDelta
	s.mu.Unlock()
	if s.stream {
		switch {
		case gotResult && resultErr:
			return s.failure("The agent reported an error.")
		case !gotResult:
			return s.failure("The agent ended without an answer.")
		case !sawDelta:
			s.emit(result)
			if err := s.cause(); err != nil {
				return err
			}
		}
	}
	s.mu.Lock()
	visible := s.visible
	s.mu.Unlock()
	if !visible {
		return s.failure("The agent printed nothing.")
	}
	return nil
}
