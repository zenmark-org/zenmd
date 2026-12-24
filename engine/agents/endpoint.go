package agents

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"time"

	"github.com/zenmark-org/zenmd/engine/config"
)

// An agent that is a model server on this Mac (ui/selection-menu, phase 2c): mlx_lm.server, Ollama, LM Studio or
// llama-server, all of which speak the OpenAI chat API. Standard library only. The text goes to a server on this Mac and
// nowhere else: the address must be loopback in the config (config.ValidEndpoint), the connection is made only to a
// loopback address whatever name the host resolves to, no proxy is used and a redirect is not followed.

// Message is one message of a chat: role is "user" or "assistant".
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatBody struct {
	Model    string `json:"model,omitempty"`
	Messages []any  `json:"messages"` // a Message, or with photos one whose content is parts
	Stream   bool   `json:"stream"`
	// MaxTokens is always sent: a server that is not told caps the answer itself (mlx_lm.server: 512), and a reasoning
	// model can spend all of it thinking.
	MaxTokens int `json:"max_tokens"`
}

// DefaultMaxTokens is the limit a request names when the agent has no max_tokens:.
const DefaultMaxTokens = 8192

// Limit is the max_tokens the agent's requests carry.
func (a Agent) Limit() int {
	if a.MaxTokens > 0 {
		return a.MaxTokens
	}
	return DefaultMaxTokens
}

// lookupIP resolves a host name for the dialer. The tests replace it, to make a name that resolves elsewhere.
var lookupIP = func(ctx context.Context, host string) ([]net.IPAddr, error) {
	return net.DefaultResolver.LookupIPAddr(ctx, host)
}

// checkTimeout is how long Settings and --list wait for a server to answer.
var checkTimeout = 2 * time.Second

var errRedirect = errors.New("a redirect was refused")

// notLocal is the refusal to connect to an address that is not this Mac's.
type notLocal struct{ addr string }

func (e *notLocal) Error() string { return "the address " + e.addr + " is not on this Mac" }

// loopbackControl is the dialer's Control: whatever the connection is about to be made to must be a loopback address.
func loopbackControl(network, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return &notLocal{address}
	}
	if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
		return &notLocal{host}
	}
	return nil
}

// dialLoopback connects to addr (host:port). A name is resolved here, and every address it has must be loopback: a name
// that resolves elsewhere, even in part, fails. The dialer's Control checks the address again at the connection.
func dialLoopback(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	var ips []net.IP
	if ip := net.ParseIP(host); ip != nil {
		ips = []net.IP{ip}
	} else {
		found, err := lookupIP(ctx, host)
		if err != nil {
			return nil, err
		}
		for _, f := range found {
			if !f.IP.IsLoopback() {
				return nil, &notLocal{host}
			}
			ips = append(ips, f.IP)
		}
	}
	if len(ips) == 0 {
		return nil, &notLocal{host}
	}
	d := &net.Dialer{Control: loopbackControl}
	var last error
	for _, ip := range ips {
		c, err := d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return c, nil
		}
		last = err
	}
	return nil, last
}

// endpointClient is the only HTTP client of the agents: no proxy (the environment's included), a redirect is refused,
// and a connection only to a loopback address.
func endpointClient() *http.Client {
	return &http.Client{
		Transport: &http.Transport{
			Proxy:                  nil,
			DialContext:            dialLoopback,
			DisableKeepAlives:      true,
			MaxResponseHeaderBytes: 1 << 20,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return errRedirect },
	}
}

// CheckServer reports whether the model server of a answers: GET <address>/v1/models, 2 s, no Authorization.
func CheckServer(ctx context.Context, a Agent) bool {
	base, rule := config.ValidEndpoint(a.Endpoint)
	if rule != "" {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/v1/models", nil)
	if err != nil {
		return false
	}
	resp, err := endpointClient().Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

func noServer(base string) *Failure {
	return &Failure{"No server answers at " + base + ". Start it, for example with mlx_lm.server, and try again."}
}

var errIncomplete = &Failure{"The server stopped before the answer was complete."}

func askEndpoint(ctx context.Context, a Agent, r Request, out io.Writer, l Limits) error {
	msgs, err := Messages(r)
	if err != nil {
		return err
	}
	base, rule := config.ValidEndpoint(a.Endpoint)
	if rule != "" {
		return &Failure{fmt.Sprintf("The address of the agent %q is not allowed: %s. Zenmark only asks a server on this Mac.", a.ID, rule)}
	}
	if ctx.Err() != nil {
		return ErrCancelled
	}
	body, err := json.Marshal(chatBody{Model: a.Model, Messages: chatMessagesWith(msgs, r.Images), Stream: true, MaxTokens: a.Limit()})
	if err != nil {
		return &Failure{"Zenmark could not make the request."}
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	st := &state{out: out, l: l, cancel: cancel}
	st.timer = time.AfterFunc(l.Silence, func() {
		st.stop(&stopError{ErrSilent, fmt.Sprintf("The server was silent for %s and was stopped.", silence(l.Silence))})
	})
	defer st.timer.Stop()

	req, err := http.NewRequestWithContext(runCtx, http.MethodPost, base+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return &Failure{"Zenmark could not make the request."}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream, application/json")
	resp, err := endpointClient().Do(req)
	if err != nil {
		if cause := st.cause(); cause != nil {
			return cause
		}
		if ctx.Err() != nil {
			return ErrCancelled
		}
		var nl *notLocal
		switch {
		case errors.As(err, &nl):
			return &Failure{"Zenmark only talks to a server on this Mac, and " + nl.addr + " is not on it."}
		case errors.Is(err, errRedirect):
			return &Failure{"The server at " + base + " tried to send the request somewhere else, which Zenmark does not follow."}
		}
		return noServer(base)
	}
	defer resp.Body.Close()
	st.touch()

	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		return &Failure{statusMessage(st, resp.StatusCode, raw)}
	}

	br := bufio.NewReaderSize(resp.Body, 64<<10)
	stream := strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "event-stream")
	if !stream {
		first, perr := peekByte(br)
		if perr != nil {
			return st.ended(ctx, errIncomplete)
		}
		stream = first != '{'
	}
	var done bool
	var readErr error
	if stream {
		done, readErr = st.readEvents(br)
	} else {
		done, readErr = st.readObject(br)
	}
	if cause := st.cause(); cause != nil {
		return cause
	}
	if ctx.Err() != nil {
		return ErrCancelled
	}
	var f *Failure
	if errors.As(readErr, &f) {
		return f
	}
	if !done {
		return errIncomplete
	}
	st.mu.Lock()
	visible := st.visible
	st.mu.Unlock()
	if !visible {
		if st.lastEnd == "length" {
			return &Failure{fmt.Sprintf("The model used its %d tokens thinking and stopped before it answered. Raise max_tokens for this agent in config.yml, or ask for less.", a.Limit())}
		}
		return &Failure{"The server answered with nothing."}
	}
	return nil
}

// ended is the end of a run that could not go on: the reason Zenmark stopped it, a cancel, or fallback.
func (s *state) ended(ctx context.Context, fallback error) error {
	if cause := s.cause(); cause != nil {
		return cause
	}
	if ctx.Err() != nil {
		return ErrCancelled
	}
	return fallback
}

// peekByte is the first byte that is not white space, without taking it.
func peekByte(br *bufio.Reader) (byte, error) {
	for {
		b, err := br.Peek(1)
		if err != nil {
			return 0, err
		}
		if c := b[0]; c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			_, _ = br.ReadByte()
			continue
		}
		return b[0], nil
	}
}

// statusMessage is what a server that did not answer 200 said: its error message, else the start of its body, with the status.
func statusMessage(s *state, code int, raw []byte) string {
	msg := errorText(raw)
	if msg == "" {
		msg = strings.TrimSpace(strings.ToValidUTF8(string(raw), "�"))
		if len(msg) > s.l.Stderr {
			msg = msg[:s.l.Stderr]
			for len(msg) > 0 && !utf8Valid(msg) {
				msg = msg[:len(msg)-1]
			}
			msg += "…"
		}
	} else {
		msg = s.capped([]byte(msg), false)
	}
	if msg == "" {
		return fmt.Sprintf("The server answered with status %d.", code)
	}
	return fmt.Sprintf("%s (status %d)", msg, code)
}

// errorText is the message of {"error":{"message":…}}, {"error":"…"} or {"message":…}; "" for anything else.
func errorText(raw []byte) string {
	var e struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
	}
	if json.Unmarshal(bytes.TrimSpace(raw), &e) != nil {
		return ""
	}
	if len(e.Error) > 0 && string(e.Error) != "null" {
		var s string
		if json.Unmarshal(e.Error, &s) == nil {
			return strings.TrimSpace(s)
		}
		var o struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(e.Error, &o) == nil && strings.TrimSpace(o.Message) != "" {
			return strings.TrimSpace(o.Message)
		}
		return "The server reported an error."
	}
	return strings.TrimSpace(e.Message)
}

// chatPart is a delta or a message: the answer's text, and the thinking of a reasoning model, which servers send in a
// field of its own (mlx_lm.server and Ollama: reasoning; LM Studio, vLLM and DeepSeek-style servers: reasoning_content).
type chatPart struct {
	Content          *string `json:"content"`
	Reasoning        *string `json:"reasoning"`
	ReasoningContent *string `json:"reasoning_content"`
}

func (p chatPart) reasoning() string {
	if p.Reasoning != nil && *p.Reasoning != "" {
		return *p.Reasoning
	}
	if p.ReasoningContent != nil {
		return *p.ReasoningContent
	}
	return ""
}

// think gives a piece of a reasoning model's thinking to the answer, inside one leading <think>…</think> section, which
// the panel folds as Thinking and Replace leaves out. It does not count as the answer.
func (s *state) think(text string) {
	if text == "" {
		return
	}
	if !s.thinking {
		s.thinking = true
		s.put("<think>", false)
	}
	s.put(text, false)
}

// endThinking closes an open <think> section.
func (s *state) endThinking() {
	if s.thinking {
		s.thinking = false
		s.put("</think>", false)
	}
}

type chatChunk struct {
	Error   json.RawMessage `json:"error"`
	Choices []struct {
		Delta        chatPart `json:"delta"`
		Message      chatPart `json:"message"`
		Text         *string  `json:"text"`
		FinishReason *string  `json:"finish_reason"`
	} `json:"choices"`
}

// apply gives the text of a chunk to the answer; it reports whether the chunk ends the answer, and a *Failure when the
// server put an error there.
func (s *state) apply(c *chatChunk) (end bool, err error) {
	if len(c.Error) > 0 && string(c.Error) != "null" {
		msg := errorText([]byte(`{"error":` + string(c.Error) + `}`))
		if msg == "" {
			msg = "The server reported an error."
		}
		return true, &Failure{s.capped([]byte(msg), false)}
	}
	if len(c.Choices) == 0 {
		return false, nil
	}
	ch := c.Choices[0]
	s.think(ch.Delta.reasoning())
	s.think(ch.Message.reasoning())
	var text *string
	switch {
	case ch.Delta.Content != nil:
		text = ch.Delta.Content
	case ch.Message.Content != nil:
		text = ch.Message.Content
	case ch.Text != nil:
		text = ch.Text
	}
	if text != nil && *text != "" {
		s.endThinking()
		s.emit(*text)
	}
	end = ch.FinishReason != nil && *ch.FinishReason != ""
	if end {
		s.lastEnd = *ch.FinishReason
	}
	if end {
		s.endThinking()
	}
	return end, nil
}

// readEvents reads server-sent events: each data: line's choices[0].delta.content is a piece of the answer, and
// [DONE] or a finish_reason ends it. Other lines are skipped. done is false when the stream ended before either.
func (s *state) readEvents(br *bufio.Reader) (done bool, err error) {
	for {
		line, skipped, rerr := readLine(br, s.l.Line)
		s.touch()
		if !skipped {
			l := strings.TrimSpace(string(line))
			if payload, ok := strings.CutPrefix(l, "data:"); ok {
				payload = strings.TrimSpace(payload)
				if payload == "[DONE]" {
					s.endThinking()
					return true, nil
				}
				var c chatChunk
				if json.Unmarshal([]byte(payload), &c) == nil {
					end, aerr := s.apply(&c)
					if aerr != nil {
						return true, aerr
					}
					if end {
						return true, nil
					}
				}
				if s.cause() != nil {
					return false, nil
				}
			}
		}
		if rerr != nil {
			return false, rerr
		}
	}
}

// readObject reads an answer that is one JSON object: choices[0].message.content.
func (s *state) readObject(br *bufio.Reader) (done bool, err error) {
	raw, rerr := io.ReadAll(io.LimitReader(br, int64(s.l.Line)+1))
	s.touch()
	if len(raw) > s.l.Line {
		s.stop(&stopError{ErrTooLong, "The answer was longer than the limit and was cut."})
		return false, nil
	}
	if rerr != nil {
		return false, rerr
	}
	var c chatChunk
	if json.Unmarshal(raw, &c) != nil {
		return false, &Failure{"The server's answer could not be read."}
	}
	if _, aerr := s.apply(&c); aerr != nil {
		return true, aerr
	}
	return true, nil
}

// readLine reads one line of at most max bytes. A longer line is read to its end and not kept: skipped is true.
func readLine(br *bufio.Reader, max int) (line []byte, skipped bool, err error) {
	for {
		part, perr := br.ReadSlice('\n')
		if !skipped {
			if len(line)+len(part) > max {
				skipped, line = true, nil
			} else {
				line = append(line, part...)
			}
		}
		if perr == bufio.ErrBufferFull {
			continue
		}
		return line, skipped, perr
	}
}

func utf8Valid(s string) bool { return strings.ToValidUTF8(s, "") == s }
