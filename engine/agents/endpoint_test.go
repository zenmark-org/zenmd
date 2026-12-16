package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The servers of these tests are httptest servers on 127.0.0.1: never a real model, never another host.

func endpointAgent(url string) Agent {
	return Agent{ID: "srv", Endpoint: url, Model: "test-model"}
}

type fakeMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type seen struct {
	mu     sync.Mutex
	method string
	path   string
	header http.Header
	body   []byte
	n      int
}

func (s *seen) record(r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.n++
	s.method, s.path, s.header, s.body = r.Method, r.URL.Path, r.Header.Clone(), b
}

func (s *seen) hits() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.n
}

func sse(w http.ResponseWriter, lines ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	fl, _ := w.(http.Flusher)
	for _, l := range lines {
		io.WriteString(w, l+"\n\n")
		if fl != nil {
			fl.Flush()
		}
	}
}

func chunk(text string) string {
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": text}, "finish_reason": nil}}})
	return "data: " + string(b)
}

func finish(reason string) string {
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{}, "finish_reason": reason}}})
	return "data: " + string(b)
}

var endpointReq = Request{Action: "explain", Title: "Home", Text: "some selected text"}

// writes counts the pieces an answer arrives in.
type writes struct {
	mu     sync.Mutex
	pieces []string
}

func (w *writes) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pieces = append(w.pieces, string(p))
	return len(p), nil
}

func (w *writes) text() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.Join(w.pieces, "")
}

// Behaviour 48: a POST to <endpoint>/v1/chat/completions with the model (when set), one user message that holds the same
// prompt a program gets on stdin, stream: true, and no Authorization header. Behaviour 49: the answer is read as it comes.
func TestEndpointRequest(t *testing.T) {
	var s seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.record(r)
		sse(w, chunk("Hello"), finish("stop"), "data: [DONE]")
	}))
	defer srv.Close()

	for _, base := range []string{srv.URL, srv.URL + "/", srv.URL + "/v1"} {
		a := endpointAgent(base)
		var out bytes.Buffer
		if err := Ask(context.Background(), a, endpointReq, &out); err != nil {
			t.Fatalf("%s: %v", base, err)
		}
		if out.String() != "Hello" {
			t.Errorf("%s: answer %q", base, out.String())
		}
		s.mu.Lock()
		if s.method != "POST" || s.path != "/v1/chat/completions" {
			t.Errorf("%s: %s %s", base, s.method, s.path)
		}
		if got := s.header.Get("Authorization"); got != "" {
			t.Errorf("an Authorization header was sent: %q", got)
		}
		if got := s.header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
			t.Errorf("Content-Type = %q", got)
		}
		var body struct {
			Model    *string       `json:"model"`
			Messages []fakeMessage `json:"messages"`
			Stream   bool          `json:"stream"`
		}
		if err := json.Unmarshal(s.body, &body); err != nil {
			t.Fatalf("body: %v", err)
		}
		want, _ := Prompt(endpointReq)
		if body.Model == nil || *body.Model != "test-model" || !body.Stream || len(body.Messages) != 1 || body.Messages[0].Role != "user" || body.Messages[0].Content != want {
			t.Errorf("body = %s", s.body)
		}
		s.mu.Unlock()
	}

	// Without model: the key is left out, so the server uses the model it was started with.
	a := endpointAgent(srv.URL)
	a.Model = ""
	if err := Ask(context.Background(), a, endpointReq, io.Discard); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(s.body, &raw)
	s.mu.Unlock()
	if _, has := raw["model"]; has {
		t.Errorf("model was sent without being set: %s", s.body)
	}
	// A request that is refused is not sent at all.
	n := s.hits()
	if err := Ask(context.Background(), a, Request{Action: "explain"}, io.Discard); err == nil {
		t.Error("an empty selection was sent")
	}
	if s.hits() != n {
		t.Error("a refused request reached the server")
	}
}

func TestEndpointStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		role, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"role": "assistant"}}}})
		for _, l := range []string{
			": keep-alive",
			"event: message",
			"data: " + string(role),
			chunk("One "),
			"data:" + strings.TrimPrefix(chunk("two "), "data:"), // no space after the colon
			"not a data line",
			"data: {not json",
			chunk("three é"),
			finish("stop"),
			"data: [DONE]",
		} {
			io.WriteString(w, l+"\r\n\r\n")
			fl.Flush()
			time.Sleep(5 * time.Millisecond)
		}
	}))
	defer srv.Close()
	var w writes
	if err := Ask(context.Background(), endpointAgent(srv.URL), endpointReq, &w); err != nil {
		t.Fatal(err)
	}
	if got := w.text(); got != "One two three é" {
		t.Errorf("answer = %q", got)
	}
	if len(w.pieces) < 3 {
		t.Errorf("the answer came in %d pieces, not as it comes: %q", len(w.pieces), w.pieces)
	}

	// A finish_reason ends the answer even without [DONE].
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { sse(w, chunk("ok"), finish("stop")) }))
	defer srv2.Close()
	var out bytes.Buffer
	if err := Ask(context.Background(), endpointAgent(srv2.URL), endpointReq, &out); err != nil || out.String() != "ok" {
		t.Errorf("finish_reason: %q, %v", out.String(), err)
	}
	// The name localhost works as well as the number.
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv2.URL, "http://"))
	out.Reset()
	if err := Ask(context.Background(), endpointAgent("http://localhost:"+port), endpointReq, &out); err != nil || out.String() != "ok" {
		t.Errorf("localhost: %q, %v", out.String(), err)
	}
}

func TestEndpointJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"x","choices":[{"index":0,"message":{"role":"assistant","content":"A whole answer."},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()
	var out bytes.Buffer
	if err := Ask(context.Background(), endpointAgent(srv.URL), endpointReq, &out); err != nil || out.String() != "A whole answer." {
		t.Errorf("answer %q, %v", out.String(), err)
	}

	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"content":"   "}}]}`)
	}))
	defer empty.Close()
	var f *Failure
	if err := Ask(context.Background(), endpointAgent(empty.URL), endpointReq, io.Discard); !errors.As(err, &f) {
		t.Errorf("an empty answer was not a failure: %v", err)
	}
}

// Behaviour 50: a failure is never an answer.
func TestEndpointFailures(t *testing.T) {
	closed := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := closed.URL
	closed.Close()
	var out bytes.Buffer
	err := Ask(context.Background(), endpointAgent(url), endpointReq, &out)
	var f *Failure
	want := "No server answers at " + url + ". Start it, for example with mlx_lm.server, and try again."
	if !errors.As(err, &f) || f.Message != want {
		t.Errorf("nothing listening: %v, want %q", err, want)
	}

	long := strings.Repeat("x", 5000)
	cases := []struct {
		name    string
		handler http.HandlerFunc
		want    []string // what the message holds
		exact   string   // when set, the whole message
		max     int
	}{
		{"error object", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(404)
			io.WriteString(w, `{"error":{"message":"model not found","type":"x"}}`)
		}, []string{"model not found", "404"}, "", 0},
		{"error string", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(500)
			io.WriteString(w, `{"error":"boom"}`)
		}, []string{"boom", "500"}, "", 0},
		{"plain body cut at 2000", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(503)
			io.WriteString(w, long)
		}, []string{strings.Repeat("x", 2000), "503"}, "", 2000 + 40},
		{"no body", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }, []string{"401"}, "", 0},
		{"a cut stream", func(w http.ResponseWriter, r *http.Request) { sse(w, chunk("half an ans")) },
			nil, "The server stopped before the answer was complete.", 0},
		{"a stream with nothing", func(w http.ResponseWriter, r *http.Request) { sse(w, "data: [DONE]") },
			nil, "", 0},
		{"an empty 200", func(w http.ResponseWriter, r *http.Request) {}, nil, "", 0},
		{"an error in the stream", func(w http.ResponseWriter, r *http.Request) {
			sse(w, chunk("par"), `data: {"error":{"message":"out of memory"}}`)
		}, []string{"out of memory"}, "", 0},
		{"the connection dropped", func(w http.ResponseWriter, r *http.Request) {
			sse(w, chunk("par"))
			hj, _ := w.(http.Hijacker)
			c, _, _ := hj.Hijack()
			c.Close()
		}, nil, "The server stopped before the answer was complete.", 0},
	}
	for _, c := range cases {
		srv := httptest.NewServer(c.handler)
		var out bytes.Buffer
		err := Ask(context.Background(), endpointAgent(srv.URL), endpointReq, &out)
		srv.Close()
		var f *Failure
		if !errors.As(err, &f) {
			t.Errorf("%s: not a failure: %v (answer %q)", c.name, err, out.String())
			continue
		}
		if c.exact != "" && f.Message != c.exact {
			t.Errorf("%s: message %q, want %q", c.name, f.Message, c.exact)
		}
		for _, w := range c.want {
			if !strings.Contains(f.Message, w) {
				t.Errorf("%s: message %q lacks %q", c.name, f.Message, w)
			}
		}
		if c.max > 0 && len(f.Message) > c.max {
			t.Errorf("%s: message has %d bytes", c.name, len(f.Message))
		}
		if f.Message == "" {
			t.Errorf("%s: empty message", c.name)
		}
	}
}

// Behaviour 50: 120 s without output, 256 KB of answer and 4 MB per line (tests use small ones).
func TestEndpointLimits(t *testing.T) {
	if DefaultLimits.Silence != 120*time.Second || DefaultLimits.Answer != 256*1024 || DefaultLimits.Line != 4<<20 {
		t.Fatalf("DefaultLimits = %+v", DefaultLimits)
	}
	// Silence: the server answers the headers and then says nothing.
	quiet := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		sse(w, chunk("start"))
		select {
		case <-r.Context().Done():
		case <-time.After(10 * time.Second):
		}
	}))
	defer quiet.Close()
	start := time.Now()
	err := AskWith(context.Background(), endpointAgent(quiet.URL), endpointReq, io.Discard, Limits{Silence: 150 * time.Millisecond})
	if !errors.Is(err, ErrSilent) || time.Since(start) > 5*time.Second {
		t.Errorf("silence: %v after %v", err, time.Since(start))
	}
	// Silence before the first byte as well.
	mute := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
		case <-time.After(10 * time.Second):
		}
	}))
	defer mute.Close()
	if err := AskWith(context.Background(), endpointAgent(mute.URL), endpointReq, io.Discard, Limits{Silence: 150 * time.Millisecond}); !errors.Is(err, ErrSilent) {
		t.Errorf("silence before the headers: %v", err)
	}

	// Answer: one byte over is cut, and it is not an answer.
	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sse(w, chunk("0123456789"), chunk("abcdef"), chunk("more"), finish("stop"), "data: [DONE]")
	}))
	defer big.Close()
	var out bytes.Buffer
	err = AskWith(context.Background(), endpointAgent(big.URL), endpointReq, &out, Limits{Answer: 12})
	if !errors.Is(err, ErrTooLong) || out.Len() > 12 {
		t.Errorf("answer limit: %v, %d bytes", err, out.Len())
	}
	// The same for one JSON object.
	one := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, strings.Repeat("a", 100))
	}))
	defer one.Close()
	out.Reset()
	if err := AskWith(context.Background(), endpointAgent(one.URL), endpointReq, &out, Limits{Answer: 20}); !errors.Is(err, ErrTooLong) || out.Len() > 20 {
		t.Errorf("answer limit (json): %v, %d bytes", err, out.Len())
	}

	// Line: a line over the limit is skipped, not read into memory; the lines after it still count.
	lines := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sse(w, chunk(strings.Repeat("z", 5000)), chunk("fine"), finish("stop"), "data: [DONE]")
	}))
	defer lines.Close()
	out.Reset()
	if err := AskWith(context.Background(), endpointAgent(lines.URL), endpointReq, &out, Limits{Line: 300}); err != nil || out.String() != "fine" {
		t.Errorf("line limit: %q, %v", out.String(), err)
	}
}

// Behaviour 50: Cancel closes the connection.
func TestEndpointCancel(t *testing.T) {
	closed := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		sse(w, chunk("first"))
		<-r.Context().Done()
		close(closed)
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	got := make(chan struct{}, 1)
	out := writerFunc(func(p []byte) (int, error) {
		select {
		case got <- struct{}{}:
		default:
		}
		return len(p), nil
	})
	done := make(chan error, 1)
	go func() { done <- Ask(ctx, endpointAgent(srv.URL), endpointReq, out) }()
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("no output")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, ErrCancelled) {
			t.Errorf("err = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Ask did not return after cancel")
	}
	select {
	case <-closed:
	case <-time.After(5 * time.Second):
		t.Error("the server's connection stayed open")
	}
	// Cancelled before it starts: nothing is sent.
	var s seen
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { s.record(r) }))
	defer srv2.Close()
	if err := Ask(ctx, endpointAgent(srv2.URL), endpointReq, io.Discard); !errors.Is(err, ErrCancelled) || s.hits() != 0 {
		t.Errorf("already cancelled: %v, %d hits", err, s.hits())
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

// Behaviour 47 / Security: only a loopback address is ever connected to.
func TestEndpointLoopbackOnly(t *testing.T) {
	var s seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.record(r)
		sse(w, chunk("ok"), finish("stop"))
	}))
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))

	// An address that is not this Mac's is refused before any connection (a bad agent made by hand as well as by config).
	for _, addr := range []string{"http://192.0.2.1:80", "http://example.com:80", "https://127.0.0.1:" + port, "http://127.0.0.1:" + port + "/x",
		"http://u@127.0.0.1:" + port, "http://0.0.0.0:" + port, "http://127.0.0.1"} {
		err := Ask(context.Background(), endpointAgent(addr), endpointReq, io.Discard)
		var f *Failure
		if !errors.As(err, &f) {
			t.Errorf("%s: %v", addr, err)
		}
	}
	if s.hits() != 0 {
		t.Fatal("a refused address reached the server")
	}

	// A name that resolves elsewhere fails, whatever the name is: the dialed address is what counts.
	for name, ips := range map[string][]net.IPAddr{
		"elsewhere": {{IP: net.ParseIP("192.0.2.1")}},
		"mixed":     {{IP: net.ParseIP("127.0.0.1")}, {IP: net.ParseIP("192.0.2.1")}},
		"v6 other":  {{IP: net.ParseIP("2001:db8::1")}},
	} {
		old := lookupIP
		lookupIP = func(ctx context.Context, host string) ([]net.IPAddr, error) { return ips, nil }
		err := Ask(context.Background(), endpointAgent("http://localhost:"+port), endpointReq, io.Discard)
		lookupIP = old
		var f *Failure
		if !errors.As(err, &f) {
			t.Errorf("%s: %v", name, err)
		}
		if s.hits() != 0 {
			t.Fatalf("%s: the server was reached", name)
		}
	}

	// The dialer's own check, for an address that got past everything else.
	for addr, ok := range map[string]bool{"127.0.0.1:80": true, "[::1]:80": true, "127.9.9.9:80": true, "192.0.2.1:80": false, "[2001:db8::1]:80": false, "0.0.0.0:80": false, "8.8.8.8:53": false} {
		err := loopbackControl("tcp", addr, nil)
		if (err == nil) != ok {
			t.Errorf("loopbackControl(%s) = %v", addr, err)
		}
	}
}

func TestEndpointNoProxy(t *testing.T) {
	var proxied atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { proxied.Add(1) }))
	defer proxy.Close()
	for _, k := range []string{"HTTP_PROXY", "http_proxy", "ALL_PROXY", "HTTPS_PROXY"} {
		t.Setenv(k, proxy.URL)
	}
	t.Setenv("NO_PROXY", "")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { sse(w, chunk("direct"), finish("stop")) }))
	defer srv.Close()
	var out bytes.Buffer
	if err := Ask(context.Background(), endpointAgent(srv.URL), endpointReq, &out); err != nil || out.String() != "direct" {
		t.Fatalf("%q, %v", out.String(), err)
	}
	if proxied.Load() != 0 {
		t.Error("the request went through the environment's proxy")
	}
	// Go leaves localhost out of proxies by itself, so the setting is checked as it is.
	tr, ok := endpointClient().Transport.(*http.Transport)
	if !ok || tr.Proxy != nil {
		t.Errorf("the transport can use a proxy: %+v", tr)
	}
}

func TestEndpointNoRedirect(t *testing.T) {
	var target seen
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target.record(r)
		sse(w, chunk("elsewhere"), finish("stop"))
	}))
	defer other.Close()
	for _, code := range []int{301, 302, 307, 308} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.Copy(io.Discard, r.Body)
			http.Redirect(w, r, other.URL+"/v1/chat/completions", code)
		}))
		var out bytes.Buffer
		err := Ask(context.Background(), endpointAgent(srv.URL), endpointReq, &out)
		srv.Close()
		var f *Failure
		if !errors.As(err, &f) || out.Len() != 0 {
			t.Errorf("%d: %v, answer %q", code, err, out.String())
		}
	}
	if target.hits() != 0 {
		t.Error("a redirect was followed")
	}
	if c := endpointClient(); c.CheckRedirect == nil || c.CheckRedirect(&http.Request{}, nil) == nil {
		t.Error("CheckRedirect does not refuse")
	}
}

// Behaviour 52: Settings and --list ask whether the server answers: GET <endpoint>/v1/models, 2 s, no Authorization.
func TestCheckServer(t *testing.T) {
	var s seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.record(r)
		io.WriteString(w, `{"object":"list","data":[]}`)
	}))
	defer srv.Close()
	if !CheckServer(context.Background(), endpointAgent(srv.URL)) {
		t.Error("a server that answers was not found")
	}
	s.mu.Lock()
	if s.method != "GET" || s.path != "/v1/models" || s.header.Get("Authorization") != "" {
		t.Errorf("%s %s %v", s.method, s.path, s.header)
	}
	s.mu.Unlock()

	gone := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := gone.URL
	gone.Close()
	if CheckServer(context.Background(), endpointAgent(url)) {
		t.Error("a server that is not there answered")
	}
	if CheckServer(context.Background(), endpointAgent("http://192.0.2.1:80")) {
		t.Error("a server that is not on this Mac answered")
	}
	// An answer that never comes is "no server" after the timeout.
	hang := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(10 * time.Second):
		}
	}))
	defer hang.Close()
	old := checkTimeout
	checkTimeout = 200 * time.Millisecond
	defer func() { checkTimeout = old }()
	start := time.Now()
	if CheckServer(context.Background(), endpointAgent(hang.URL)) || time.Since(start) > 3*time.Second {
		t.Errorf("a server that hangs: %v", time.Since(start))
	}
	if old != 2*time.Second {
		t.Errorf("the timeout is %v, want 2 s", old)
	}
}

// Behaviour 60: a model server gets the earlier turns as messages with user and assistant roles; the page and the
// markers are in the newest user message only; the page's path is not sent.
func TestEndpointConversation(t *testing.T) {
	var s seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.record(r)
		sse(w, chunk("fine"), finish("stop"))
	}))
	defer srv.Close()
	r := Request{Action: "chat", Title: "Guide", Question: "and the third?", Page: "# Guide\nPAGE BODY",
		History: []Turn{{Question: "first?", Answer: "one."}, {Question: "second?", Answer: "two."}}}
	var out bytes.Buffer
	if err := Ask(context.Background(), endpointAgent(srv.URL), r, &out); err != nil || out.String() != "fine" {
		t.Fatalf("%q, %v", out.String(), err)
	}
	var body struct {
		Model    string        `json:"model"`
		Messages []fakeMessage `json:"messages"`
		Stream   bool          `json:"stream"`
	}
	s.mu.Lock()
	raw := s.body
	s.mu.Unlock()
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatal(err)
	}
	if !body.Stream || body.Model != "test-model" || len(body.Messages) != 8 {
		t.Fatalf("body = %s", raw)
	}
	if body.Messages[0].Role != "system" || strings.Contains(body.Messages[0].Content, "PAGE BODY") ||
		body.Messages[1].Role != "user" || !strings.Contains(body.Messages[1].Content, "PAGE BODY") || !strings.Contains(body.Messages[1].Content, "ZENMARK-DATA-") ||
		body.Messages[2] != (fakeMessage{"assistant", "Understood."}) {
		t.Errorf("the rule and the base page: %+v", body.Messages[:3])
	}
	for i, want := range []fakeMessage{{"user", "first?"}, {"assistant", "one."}, {"user", "second?"}, {"assistant", "two."}, {"user", "and the third?"}} {
		if body.Messages[3+i] != want {
			t.Errorf("message %d = %+v, want %+v", 3+i, body.Messages[3+i], want)
		}
	}
	if strings.Contains(string(raw), "Conversation so far") {
		t.Error("the heading for programs was sent to a server")
	}
	if strings.Contains(string(raw), "\"page\"") || strings.Contains(string(raw), "history") {
		t.Errorf("the request's own fields were sent: %s", raw)
	}
	// A question that is refused is not sent.
	n := s.hits()
	if err := Ask(context.Background(), endpointAgent(srv.URL), Request{Action: "chat"}, io.Discard); err == nil || s.hits() != n {
		t.Errorf("an empty question: %v", err)
	}
}

func reasoningChunk(field, text string) string {
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{field: text}, "finish_reason": nil}}})
	return "data: " + string(b)
}

// Reasoning models (Qwen3 on mlx_lm.server, DeepSeek-style servers, LM Studio) send their thinking in a field of its own,
// delta.reasoning or delta.reasoning_content, not in content. It reaches the answer as one leading <think>…</think>
// section, which the panel folds as Thinking (behaviour 71) and Replace leaves out (behaviour 68).
func TestEndpointReasoning(t *testing.T) {
	for _, field := range []string{"reasoning", "reasoning_content"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.Copy(io.Discard, r.Body)
			sse(w, reasoningChunk(field, "\n"), reasoningChunk(field, "Okay, "), reasoningChunk(field, "2+2 is 4."), chunk("\n\nFour"), chunk("."), finish("stop"))
		}))
		var out bytes.Buffer
		err := Ask(context.Background(), endpointAgent(srv.URL), endpointReq, &out)
		srv.Close()
		if err != nil {
			t.Fatalf("%s: %v", field, err)
		}
		if want := "<think>\nOkay, 2+2 is 4.</think>\n\nFour."; out.String() != want {
			t.Errorf("%s: answer = %q, want %q", field, out.String(), want)
		}
	}

	// Thinking that never reaches an answer is closed, and is not an answer: the server printed nothing.
	only := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		sse(w, reasoningChunk("reasoning", "Hmm."), finish("length"))
	}))
	defer only.Close()
	var out bytes.Buffer
	err := Ask(context.Background(), endpointAgent(only.URL), endpointReq, &out)
	var f *Failure
	if !errors.As(err, &f) {
		t.Errorf("thinking only: err = %v, want a failure", err)
	}

	// One JSON object with message.reasoning_content.
	obj := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant","reasoning_content":"Let me see.","content":"Four."},"finish_reason":"stop"}]}`)
	}))
	defer obj.Close()
	var out2 bytes.Buffer
	if err := Ask(context.Background(), endpointAgent(obj.URL), endpointReq, &out2); err != nil {
		t.Fatal(err)
	}
	if want := "<think>Let me see.</think>Four."; out2.String() != want {
		t.Errorf("one object: answer = %q, want %q", out2.String(), want)
	}
}

// Behaviour 82: a model server gets the rule as the system message, the base page as the first user message, "Understood.",
// then each turn; only the newest message is new from one turn to the next. Behaviour 84: a marker it repeats is removed.
func TestEndpointStablePrefix(t *testing.T) {
	const seed = "0123456789abcdef0123456789abcdef"
	p1 := pageOf(30, nil)
	p2 := pageOf(30, map[int]string{4: "FOURTH CHANGED"})
	r1 := Request{Action: "chat", Title: "Guide", Question: "first?", Page: p1, Marker: seed}
	r2 := Request{Action: "chat", Title: "Guide", Question: "second?", Page: p2, Marker: seed,
		History: []Turn{{Question: "first?", Answer: "one.", Page: p1}}}
	r3 := Request{Action: "chat", Title: "Guide", Question: "third?", Page: p2, Marker: seed,
		History: []Turn{{Question: "first?", Answer: "one.", Page: p1}, {Question: "second?", Answer: "two.", Page: p2}}}
	m1, err := Messages(r1)
	if err != nil {
		t.Fatal(err)
	}
	m2, _ := Messages(r2)
	m3, _ := Messages(r3)
	roles := func(ms []Message) string {
		var b strings.Builder
		for _, m := range ms {
			b.WriteString(m.Role[:1])
		}
		return b.String()
	}
	if roles(m1) != "suau" || roles(m2) != "suauau" || roles(m3) != "suauauau" {
		t.Fatalf("roles: %s %s %s", roles(m1), roles(m2), roles(m3))
	}
	if !strings.Contains(m1[0].Content, "Never repeat the marker lines in your answer.") || strings.Contains(m1[0].Content, "line number 3 of the page") {
		t.Errorf("the system message:\n%s", m1[0].Content)
	}
	if !strings.Contains(m1[1].Content, "line number 3 of the page") || m1[2].Content != "Understood." {
		t.Errorf("the base: %+v %+v", m1[1], m1[2])
	}
	// Only the newest message is new: every earlier message is the same bytes in the next request.
	for i := 0; i < len(m1)-1; i++ {
		if m1[i] != m2[i] {
			t.Errorf("message %d changed between turn 1 and 2:\n%+v\n%+v", i, m1[i], m2[i])
		}
	}
	// Turn 2's user message is replaced by itself (the diff is part of it) and its answer follows in turn 3.
	for i := 0; i < len(m2); i++ {
		if m2[i] != m3[i] {
			t.Errorf("message %d changed between turn 2 and 3:\n%+v\n%+v", i, m2[i], m3[i])
		}
	}
	if !strings.Contains(m2[len(m2)-1].Content, "FOURTH CHANGED") || !strings.Contains(m2[len(m2)-1].Content, "second?") || strings.Contains(m2[len(m2)-1].Content, "line number 20 of the page") {
		t.Errorf("the newest message:\n%s", m2[len(m2)-1].Content)
	}
	if strings.Contains(m3[len(m3)-1].Content, "The page changed") {
		t.Error("an unchanged page has a diff")
	}

	// A server that repeats the marker has it removed.
	var s seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.record(r)
		mark := markersIn(m1[1].Content)[0]
		sse(w, chunk("Answer start\n"+mark[:15]), chunk(mark[15:]+"\nAnswer end"), finish("stop"))
	}))
	defer srv.Close()
	var out bytes.Buffer
	if err := Ask(context.Background(), endpointAgent(srv.URL), r1, &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "Answer start\nAnswer end" {
		t.Errorf("the answer = %q", out.String())
	}
}

func reasoningChunk(text string) string {
	b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"reasoning": text}, "finish_reason": nil}}})
	return "data: " + string(b)
}

func sentMaxTokens(t *testing.T, s *seen) int {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	var body struct {
		MaxTokens *int `json:"max_tokens"`
	}
	if err := json.Unmarshal(s.body, &body); err != nil || body.MaxTokens == nil {
		t.Fatalf("no max_tokens in %s (%v)", s.body, err)
	}
	return *body.MaxTokens
}

// Behaviour 91: the request carries max_tokens, the agent's or 8192.
func TestEndpointMaxTokensSent(t *testing.T) {
	var s seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.record(r)
		sse(w, chunk("ok"), finish("stop"), "data: [DONE]")
	}))
	defer srv.Close()
	a := endpointAgent(srv.URL)
	if err := Ask(context.Background(), a, endpointReq, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := sentMaxTokens(t, &s); got != 8192 {
		t.Errorf("default max_tokens = %d", got)
	}
	a.MaxTokens = 2000
	if err := Ask(context.Background(), a, endpointReq, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := sentMaxTokens(t, &s); got != 2000 {
		t.Errorf("max_tokens = %d", got)
	}
}

// Behaviour 91: thinking only, ended by the limit, is its own failure; other empty answers keep the old message; an
// answer with text at the limit is kept.
func TestEndpointLengthLimit(t *testing.T) {
	failure := func(h http.HandlerFunc, a func(*Agent)) (string, error) {
		srv := httptest.NewServer(h)
		defer srv.Close()
		ag := endpointAgent(srv.URL)
		if a != nil {
			a(&ag)
		}
		var out bytes.Buffer
		err := Ask(context.Background(), ag, endpointReq, &out)
		return out.String(), err
	}
	thinkingOnly := func(w http.ResponseWriter, r *http.Request) {
		sse(w, reasoningChunk("Let me think"), finish("length"), "data: [DONE]")
	}
	want := "The model used its 8192 tokens thinking and stopped before it answered. Raise max_tokens for this agent in config.yml, or ask for less."
	_, err := failure(thinkingOnly, nil)
	var f *Failure
	if !errors.As(err, &f) || f.Error() != want {
		t.Errorf("thinking only: %v", err)
	}
	_, err = failure(thinkingOnly, func(a *Agent) { a.MaxTokens = 300 })
	if !errors.As(err, &f) || !strings.Contains(f.Error(), "used its 300 tokens") {
		t.Errorf("thinking only, 300: %v", err)
	}
	// A single JSON object.
	_, err = failure(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"","reasoning":"hmm"},"finish_reason":"length"}]}`)
	}, nil)
	if !errors.As(err, &f) || !strings.Contains(f.Error(), "used its 8192 tokens thinking") {
		t.Errorf("object: %v", err)
	}
	// Empty for another reason.
	_, err = failure(func(w http.ResponseWriter, r *http.Request) { sse(w, finish("stop"), "data: [DONE]") }, nil)
	if !errors.As(err, &f) || f.Error() != "The server answered with nothing." {
		t.Errorf("stop: %v", err)
	}
	// Text at the limit is kept.
	out, err := failure(func(w http.ResponseWriter, r *http.Request) {
		sse(w, reasoningChunk("hm"), chunk("Half an ans"), finish("length"), "data: [DONE]")
	}, nil)
	if err != nil || !strings.Contains(out, "Half an ans") {
		t.Errorf("partial: %q %v", out, err)
	}
}
