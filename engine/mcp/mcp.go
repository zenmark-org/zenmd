// Package mcp is the Model Context Protocol server of `zenmd mcp`: JSON-RPC 2.0, one message per line on a
// reader and a writer (an agent's standard output and input). It opens no port and, unless adding pages is turned on
// (add.go), only reads: the pages of one
// folder, a search, the problems `zenmd check` finds, the glossary and the selection the user shared. It uses the
// standard library and the session's readers, and every path goes through the folder's workspace.
//
// It speaks two eras of the protocol: the current one (2026-07-28), where each request carries its version and
// capabilities in _meta and nothing is negotiated, and the older ones (2025-11-25, 2025-06-18, 2025-03-26), which
// start with initialize. Nothing but protocol messages is written to the writer; Logger gets sizes and outcomes,
// never a page, a query, a selection or an answer.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zenmark-org/zenmd/engine/session"
)

const (
	// MaxAnswer is the most bytes of one answer; a longer one is cut and says so.
	MaxAnswer = 256 << 10
	// MaxLine is the longest request line; a longer one is refused and the server reads on.
	MaxLine = 1 << 20
	// ShareTTL is how long a share stays available to agents.
	ShareTTL = time.Hour
)

// Version is the zenmd version that serverInfo reports; the command sets it.
var Version = "dev"

// Logger gets one line for each request: the method or tool, the outcome and sizes. Never content.
var Logger = slog.New(slog.NewTextHandler(os.Stderr, nil))

// now is the clock, for the age of a share (tests replace it).
var now = time.Now

const (
	metaVersion = "io.modelcontextprotocol/protocolVersion"
	metaCaps    = "io.modelcontextprotocol/clientCapabilities"
	metaServer  = "io.modelcontextprotocol/serverInfo"

	currentVersion = "2026-07-28"
	defaultLegacy  = "2025-11-25"
)

// supportedVersions are the revisions served, newest first.
var supportedVersions = []string{currentVersion, "2025-11-25", "2025-06-18", "2025-03-26"}

const instructions = "zenmd serves the pages of one markdown folder, read-only. list_pages lists the pages, read_page returns " +
	"one page's markdown, search finds text, check lists structure and link problems, glossary lists terms, and " +
	"selection returns the text the user chose to share from Zenmark (it says so when nothing is shared). " +
	"Paths are relative to the folder."

func (sv *server) instructions() string {
	if sv.add == nil {
		return instructions
	}
	return strings.Replace(instructions, ", read-only.", ".", 1) + addInstructions
}

// JSON-RPC error codes.
const (
	codeParse       = -32700
	codeInvalid     = -32600
	codeNoMethod    = -32601
	codeBadParams   = -32602
	codeUnsupported = -32022
)

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type server struct {
	ctx    context.Context
	s      *session.Session
	shared func() (Shared, bool)
	root   string      // the folder, absolute and symlink-resolved
	add    *AddOptions // nil: read only
	mu     sync.Mutex
	out    io.Writer
}

// Serve answers MCP requests, one JSON message per line of in, on out, for the folder open in s, until in ends
// (it returns nil) or ctx is done. shared gives the selection the user shared, if any. It never writes anything
// but protocol messages to out.
func Serve(ctx context.Context, s *session.Session, shared func() (Shared, bool), in io.Reader, out io.Writer, opts ...Option) error {
	ws := s.Workspace()
	if ws == nil {
		return errNoFolder
	}
	if shared == nil {
		shared = func() (Shared, bool) { return Shared{}, false }
	}
	sv := &server{ctx: ctx, s: s, shared: shared, root: ws.Root, out: out}
	for _, o := range opts {
		o(sv)
	}
	limit := MaxLine
	if sv.add != nil {
		limit = maxAddLine
	}

	type line struct {
		b       []byte
		tooLong bool
	}
	lines := make(chan line)
	readErr := make(chan error, 1)
	go func() {
		r := bufio.NewReaderSize(in, 64<<10)
		for {
			b, tooLong, err := readLine(r, limit)
			if err != nil {
				readErr <- err
				return
			}
			select {
			case lines <- line{b, tooLong}:
			case <-ctx.Done():
				return
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-readErr:
			if err == io.EOF {
				return nil
			}
			return err
		case l := <-lines:
			if l.tooLong {
				Logger.Warn("mcp: a request line was too long", "limit", limit)
				sv.write(response{ID: nil, Error: &rpcError{Code: codeInvalid, Message: "The request is too long."}})
				continue
			}
			if len(bytes.TrimSpace(l.b)) == 0 {
				continue
			}
			sv.handleLine(l.b)
		}
	}
}

// readLine reads one line of at most limit bytes; a longer one is read to its end and dropped (tooLong).
func readLine(r *bufio.Reader, limit int) (b []byte, tooLong bool, err error) {
	for {
		chunk, e := r.ReadSlice('\n')
		if !tooLong {
			if len(b)+len(chunk) > limit {
				tooLong, b = true, nil
			} else {
				b = append(b, chunk...)
			}
		}
		switch e {
		case bufio.ErrBufferFull:
			continue
		case nil:
			return bytes.TrimRight(b, "\r\n"), tooLong, nil
		default:
			if e == io.EOF && (len(b) > 0 || tooLong) { // a last line with no newline
				return bytes.TrimRight(b, "\r\n"), tooLong, nil
			}
			return nil, false, e
		}
	}
}

func (sv *server) write(r response) {
	r.JSONRPC = "2.0"
	if len(r.ID) == 0 {
		r.ID = json.RawMessage("null")
	}
	b, err := json.Marshal(r)
	if err != nil {
		b, _ = json.Marshal(response{JSONRPC: "2.0", ID: r.ID, Error: &rpcError{Code: -32603, Message: "Internal error"}})
	}
	b = append(b, '\n')
	sv.mu.Lock()
	defer sv.mu.Unlock()
	sv.out.Write(b)
}

func (sv *server) handleLine(b []byte) {
	if !json.Valid(b) {
		sv.write(response{Error: &rpcError{Code: codeParse, Message: "Parse error"}})
		return
	}
	var req request
	if t := bytes.TrimSpace(b); t[0] != '{' || json.Unmarshal(t, &req) != nil {
		sv.write(response{Error: &rpcError{Code: codeInvalid, Message: "Invalid request"}})
		return
	}
	isNote := len(req.ID) == 0
	if req.JSONRPC != "2.0" || req.Method == "" {
		if !isNote {
			sv.write(response{ID: req.ID, Error: &rpcError{Code: codeInvalid, Message: "Invalid request"}})
		} else {
			sv.write(response{Error: &rpcError{Code: codeInvalid, Message: "Invalid request"}})
		}
		return
	}
	if isNote { // notifications get no answer
		Logger.Debug("mcp notification", "method", known(req.Method))
		return
	}
	start := time.Now()
	result, rerr, tool := sv.dispatch(req)
	outcome := "ok"
	switch {
	case rerr != nil:
		outcome = "error"
		sv.write(response{ID: req.ID, Error: rerr})
	default:
		if m, ok := result.(map[string]any); ok {
			if e, _ := m["isError"].(bool); e {
				outcome = "tool error"
			}
		}
		sv.write(response{ID: req.ID, Result: result})
	}
	size := 0
	if m, ok := result.(map[string]any); ok {
		if c, ok := m["content"].([]any); ok && len(c) > 0 {
			if cm, ok := c[0].(map[string]any); ok {
				if s, ok := cm["text"].(string); ok {
					size = len(s)
				}
			}
		}
	}
	Logger.Info("mcp request", "method", known(req.Method), "tool", tool, "outcome", outcome, "bytes", size, "ms", time.Since(start).Milliseconds())
}

var knownMethods = []string{"initialize", "ping", "server/discover", "tools/list", "tools/call"}

// known is the method for the log: only the ones this server has, so the log never holds what a client made up.
func known(m string) string {
	if slices.Contains(knownMethods, m) {
		return m
	}
	return "other"
}

type callParams struct {
	Meta      map[string]json.RawMessage `json:"_meta"`
	Name      *string                    `json:"name"`
	Arguments json.RawMessage            `json:"arguments"`
	Version   string                     `json:"protocolVersion"`
}

func (sv *server) serverInfo() map[string]any {
	return map[string]any{"name": "zenmd", "version": Version}
}

// complete adds what every result carries: the result type and the server's identity.
func (sv *server) complete(m map[string]any) map[string]any {
	m["resultType"] = "complete"
	meta, _ := m["_meta"].(map[string]any)
	if meta == nil {
		meta = map[string]any{}
	}
	meta[metaServer] = sv.serverInfo()
	m["_meta"] = meta
	return m
}

func (sv *server) dispatch(req request) (result any, rerr *rpcError, tool string) {
	var p callParams
	if len(bytes.TrimSpace(req.Params)) > 0 && !bytes.Equal(bytes.TrimSpace(req.Params), []byte("null")) {
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{Code: codeBadParams, Message: "Invalid params"}, ""
		}
	}
	if req.Method == "server/discover" {
		return sv.complete(map[string]any{
			"supportedVersions": supportedVersions,
			"capabilities":      map[string]any{"tools": map[string]any{}},
			"instructions":      sv.instructions(),
			"ttlMs":             3600000,
			"cacheScope":        "private",
		}), nil, ""
	}
	// the current era: the request says its version and what the client can do, and nothing is remembered
	if raw, ok := p.Meta[metaVersion]; ok {
		var v string
		_ = json.Unmarshal(raw, &v)
		if !slices.Contains(supportedVersions, v) {
			return nil, &rpcError{Code: codeUnsupported, Message: "Unsupported protocol version",
				Data: map[string]any{"supported": supportedVersions, "requested": v}}, ""
		}
		if _, ok := p.Meta[metaCaps]; !ok {
			return nil, &rpcError{Code: codeBadParams, Message: "Invalid params: _meta needs " + metaCaps}, ""
		}
	}
	switch req.Method {
	case "initialize":
		v := defaultLegacy
		if p.Version != "" && p.Version != currentVersion && slices.Contains(supportedVersions, p.Version) {
			v = p.Version
		}
		return sv.complete(map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      sv.serverInfo(),
			"instructions":    sv.instructions(),
		}), nil, ""
	case "ping":
		return sv.complete(map[string]any{}), nil, ""
	case "tools/list":
		list := make([]any, 0, len(tools)+len(addTools))
		for _, t := range sv.tools() {
			list = append(list, map[string]any{
				"name": t.Name, "title": t.Title, "description": t.Description, "inputSchema": t.Schema,
				"annotations": map[string]any{"readOnlyHint": !t.writes, "destructiveHint": false, "idempotentHint": !t.writes, "openWorldHint": false},
			})
		}
		return sv.complete(map[string]any{"tools": list, "ttlMs": 3600000, "cacheScope": "private"}), nil, ""
	case "tools/call":
		if p.Name == nil {
			return nil, &rpcError{Code: codeBadParams, Message: "Invalid params: name is required"}, ""
		}
		t := sv.findTool(*p.Name)
		if t == nil {
			return nil, &rpcError{Code: codeBadParams, Message: "Unknown tool"}, "unknown"
		}
		res, bad := sv.callTool(t, p.Arguments)
		if bad != nil {
			return nil, bad, t.Name
		}
		return sv.complete(res), nil, t.Name
	}
	return nil, &rpcError{Code: codeNoMethod, Message: "Method not found"}, ""
}
