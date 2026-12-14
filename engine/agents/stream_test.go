package agents

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// pieces is an io.Writer that remembers each write: the answer as it comes.
type pieces struct{ parts []string }

func (p *pieces) Write(b []byte) (int, error) {
	p.parts = append(p.parts, string(b))
	return len(b), nil
}
func (p *pieces) text() string { return strings.Join(p.parts, "") }

var testLimits = Limits{Silence: 5 * time.Second, Answer: 1 << 20, Line: 1 << 20, Stderr: 4096}

func ask(t *testing.T, a Agent, l Limits) (*pieces, error) {
	t.Helper()
	out := &pieces{}
	err := AskWith(context.Background(), a, Request{Action: "explain", Title: "T", Text: "some text"}, out, l)
	return out, err
}

func failure(t *testing.T, err error) string {
	t.Helper()
	var f *Failure
	if !errors.As(err, &f) {
		t.Fatalf("error = %v (%T), want a *Failure", err, err)
	}
	return f.Message
}

// Behaviour 21: the claude preset's output is read line by line. Text deltas are the answer as it comes, the result
// line decides, lines of another type and lines that are not JSON are skipped.
func TestClaudeStream(t *testing.T) {
	t.Run("deltas are the answer as it comes", func(t *testing.T) {
		out, err := ask(t, streamAgent(t, "stream-ok"), testLimits)
		if err != nil {
			t.Fatal(err)
		}
		if out.text() != "Hello wörld" {
			t.Errorf("answer = %q", out.text())
		}
		if len(out.parts) < 3 {
			t.Errorf("the answer came in %d pieces, want one per delta: %q", len(out.parts), out.parts)
		}
	})
	t.Run("is_error is the failure's message, never an answer", func(t *testing.T) {
		out, err := ask(t, streamAgent(t, "stream-error"), testLimits)
		if got := failure(t, err); got != "Invalid API key · Please run /login" {
			t.Errorf("message = %q", got)
		}
		if out.text() != "" {
			t.Errorf("the error text was given as the answer: %q", out.text())
		}
	})
	t.Run("is_error with exit status 0 is still a failure", func(t *testing.T) {
		_, err := ask(t, streamAgent(t, "stream-error-exit0"), testLimits)
		if got := failure(t, err); got != "Overloaded, try again" {
			t.Errorf("message = %q", got)
		}
	})
	t.Run("a run without deltas gives the result text", func(t *testing.T) {
		out, err := ask(t, streamAgent(t, "stream-nodelta"), testLimits)
		if err != nil || out.text() != "Whole answer" {
			t.Errorf("answer = %q, %v", out.text(), err)
		}
	})
	t.Run("no result line is not an answer", func(t *testing.T) {
		_, err := ask(t, streamAgent(t, "stream-noresult"), testLimits)
		if got := failure(t, err); !strings.Contains(got, "without") {
			t.Errorf("message = %q", got)
		}
	})
	t.Run("an empty result is not an answer", func(t *testing.T) {
		_, err := ask(t, streamAgent(t, "stream-nothing"), testLimits)
		failure(t, err)
	})
	t.Run("a very long line does not break the reader", func(t *testing.T) {
		l := testLimits
		l.Line = 1024
		out, err := ask(t, streamAgent(t, "stream-longline"), l)
		if err != nil || out.text() != "fine" {
			t.Errorf("answer = %q, %v", out.text(), err)
		}
	})
	t.Run("a long line is skipped even without a limit that small", func(t *testing.T) {
		out, err := ask(t, streamAgent(t, "stream-longline"), testLimits)
		if err != nil || out.text() != "fine" {
			t.Errorf("answer = %q, %v", out.text(), err)
		}
	})
	t.Run("the answer is cut at its limit", func(t *testing.T) {
		l := testLimits
		l.Answer = 1000
		out, err := ask(t, streamAgent(t, "stream-huge"), l)
		if !errors.Is(err, ErrTooLong) {
			t.Fatalf("error = %v, want ErrTooLong", err)
		}
		if len(out.text()) > 1000 {
			t.Errorf("%d bytes were given as the answer", len(out.text()))
		}
	})
	t.Run("silence stops the agent", func(t *testing.T) {
		l := testLimits
		l.Silence = 300 * time.Millisecond
		start := time.Now()
		out, err := ask(t, streamAgent(t, "stream-hang"), l)
		if !errors.Is(err, ErrSilent) {
			t.Fatalf("error = %v, want ErrSilent", err)
		}
		if time.Since(start) > 10*time.Second {
			t.Error("the agent was not stopped")
		}
		if out.text() != "begin" {
			t.Errorf("answer so far = %q", out.text())
		}
	})
}
