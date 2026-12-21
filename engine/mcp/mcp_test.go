package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zenmark-org/zenmd/engine/session"
	"github.com/zenmark-org/zenmd/engine/session/sessiontest"
)

type obj = map[string]any

// client talks to Serve over in-memory pipes, one JSON message per line.
type client struct {
	t    *testing.T
	in   *io.PipeWriter
	out  *bufio.Reader
	done chan error
	stop context.CancelFunc
}

var theShare func() (Shared, bool)

// serve starts a server for a folder with the files; shared answers the selection tool.
func serve(t *testing.T, files map[string]string, shared func() (Shared, bool)) (*client, string) {
	t.Helper()
	dir := sessiontest.Tree(t, files)
	return serveDir(t, dir, shared), dir
}

func serveDir(t *testing.T, dir string, shared func() (Shared, bool)) *client {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "cfg"))
	s := session.New(session.Options{GlobalPath: filepath.Join(t.TempDir(), "config.yml"), Version: "test"})
	if err := s.Open(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if shared == nil {
		shared = func() (Shared, bool) { return Shared{}, false }
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	c := &client{t: t, in: inW, out: bufio.NewReaderSize(outR, 1<<20), done: make(chan error, 1), stop: cancel}
	go func() {
		err := Serve(ctx, s, shared, inR, outW)
		outW.Close()
		c.done <- err
	}()
	t.Cleanup(func() {
		cancel()
		inW.Close()
		select {
		case <-c.done:
		case <-time.After(5 * time.Second):
			t.Error("Serve did not stop")
		}
	})
	return c
}

func (c *client) send(line string) {
	c.t.Helper()
	if _, err := io.WriteString(c.in, line+"\n"); err != nil {
		c.t.Fatal(err)
	}
}

func (c *client) recvRaw() string {
	c.t.Helper()
	ch := make(chan string, 1)
	go func() {
		l, err := c.out.ReadString('\n')
		if err != nil {
			l = "ERR " + err.Error()
		}
		ch <- l
	}()
	select {
	case l := <-ch:
		return strings.TrimRight(l, "\n")
	case <-time.After(10 * time.Second):
		c.t.Fatal("no answer")
		return ""
	}
}

func (c *client) recv() obj {
	c.t.Helper()
	l := c.recvRaw()
	var m obj
	if err := json.Unmarshal([]byte(l), &m); err != nil {
		c.t.Fatalf("not JSON: %q", l)
	}
	return m
}

func (c *client) request(id int, method string, params any) obj {
	c.t.Helper()
	b, _ := json.Marshal(obj{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	c.send(string(b))
	m := c.recv()
	if got, _ := m["id"].(float64); int(got) != id {
		c.t.Fatalf("id %v, want %d: %v", m["id"], id, m)
	}
	return m
}

// call runs a tool and returns its result.
func (c *client) call(tool string, args obj) obj {
	c.t.Helper()
	m := c.request(1, "tools/call", obj{"name": tool, "arguments": args})
	if m["error"] != nil {
		c.t.Fatalf("%s: error %v", tool, m["error"])
	}
	return m["result"].(obj)
}

func text(r obj) string {
	c := r["content"].([]any)
	return c[0].(obj)["text"].(string)
}

func isErr(r obj) bool { b, _ := r["isError"].(bool); return b }

func errCode(m obj) int {
	e, _ := m["error"].(obj)
	c, _ := e["code"].(float64)
	return int(c)
}

var site = map[string]string{
	"README.md":         "# Home\n\nWelcome home.\n\n[Guide](guides/install.md)\n",
	"guides/install.md": "# Install\n\nRun the Installer, then install again.\n",
	"guides/broken.md":  "# Broken\n\n[gone](missing.md)\n",
	"café.md":           "# Café\n\nUn CAFÉ.\n",
	"g/index.md":        "---\ntitle: Glossary\nlayout: glossary\n---\nWords.\n",
	"g/zen.md":          "---\ntitle: Zen\nlayout: term\n---\nA calm state.\n",
	"notes.txt":         "secret text\n",
	".hidden/h.md":      "# H\n\nhidden page\n",
	".env.md":           "# Env\n\nTOKEN=1\n",
}

func TestHandshake(t *testing.T) {
	c, _ := serve(t, site, nil)
	m := c.request(1, "initialize", obj{"protocolVersion": "2025-06-18", "capabilities": obj{}, "clientInfo": obj{"name": "x", "version": "1"}})
	r := m["result"].(obj)
	if r["protocolVersion"] != "2025-06-18" {
		t.Errorf("echo: %v", r["protocolVersion"])
	}
	if si := r["serverInfo"].(obj); si["name"] != "zenmd" || si["version"] == "" {
		t.Errorf("serverInfo %v", si)
	}
	if _, ok := r["capabilities"].(obj)["tools"]; !ok {
		t.Errorf("capabilities %v", r["capabilities"])
	}
	if r["instructions"] == "" || r["resultType"] != "complete" {
		t.Errorf("result %v", r)
	}
	// a notification gets no answer: the next line is the ping's
	c.send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	c.send(`{"jsonrpc":"2.0","method":"notifications/whatever","params":{}}`)
	if p := c.request(2, "ping", nil); p["error"] != nil || p["result"] == nil {
		t.Errorf("ping %v", p)
	}
	// an unknown or a newer version is answered with the newest legacy one
	for _, v := range []string{"1999-01-01", "2026-07-28"} {
		m := c.request(3, "initialize", obj{"protocolVersion": v})
		if got := m["result"].(obj)["protocolVersion"]; got != "2025-11-25" {
			t.Errorf("%s: %v", v, got)
		}
	}
	// string ids come back as they are
	c.send(`{"jsonrpc":"2.0","id":"abc","method":"ping"}`)
	if m := c.recv(); m["id"] != "abc" {
		t.Errorf("string id: %v", m)
	}
	// unknown methods
	if m := c.request(4, "resources/list", obj{}); errCode(m) != -32601 {
		t.Errorf("unknown method: %v", m)
	}
	// tools are answered without a handshake (lenient), in a fixed order
	m = c.request(5, "tools/list", nil)
	r = m["result"].(obj)
	var names []string
	for _, tl := range r["tools"].([]any) {
		tool := tl.(obj)
		names = append(names, tool["name"].(string))
		sc := tool["inputSchema"].(obj)
		if sc["type"] != "object" || sc["additionalProperties"] != false {
			t.Errorf("%v schema %v", tool["name"], sc)
		}
		if tool["description"] == "" {
			t.Errorf("%v has no description", tool["name"])
		}
	}
	if got := strings.Join(names, ","); got != "list_pages,read_page,search,check,glossary,selection" {
		t.Errorf("tools %s", got)
	}
	if r["cacheScope"] != "private" || r["ttlMs"] == nil || r["resultType"] != "complete" {
		t.Errorf("list result %v", r)
	}
}

func TestMalformed(t *testing.T) {
	c, _ := serve(t, site, nil)
	c.send(`{not json`)
	m := c.recv()
	if errCode(m) != -32700 || m["id"] != nil {
		t.Errorf("malformed: %v", m)
	}
	// a line over the limit is refused, and the server reads on
	c.send(`{"jsonrpc":"2.0","id":9,"method":"ping","params":{"x":"` + strings.Repeat("a", 2<<20) + `"}}`)
	m = c.recv()
	if m["error"] == nil || m["id"] != nil {
		t.Errorf("long line: %.200v", m)
	}
	if p := c.request(2, "ping", nil); p["result"] == nil {
		t.Errorf("after: %v", p)
	}
	// not a JSON-RPC 2.0 request
	c.send(`{"id":3,"method":"ping"}`)
	if m := c.recv(); errCode(m) != -32600 {
		t.Errorf("no jsonrpc: %v", m)
	}
	c.send(`[]`)
	if m := c.recv(); errCode(m) != -32600 {
		t.Errorf("batch: %v", m)
	}
	// bad params
	for _, p := range []obj{{}, {"name": 1}, {"name": "nope"}, {"name": "read_page", "arguments": obj{}}, {"name": "read_page", "arguments": obj{"path": 1}}, {"name": "read_page", "arguments": obj{"path": "a.md", "x": 1}}, {"name": "search", "arguments": obj{"query": "a", "case": "yes"}}} {
		if m := c.request(4, "tools/call", p); errCode(m) != -32602 {
			t.Errorf("%v: %v", p, m)
		}
	}
}

func TestDiscover(t *testing.T) {
	c, _ := serve(t, site, nil)
	m := c.request(1, "server/discover", obj{})
	r := m["result"].(obj)
	var got []string
	for _, v := range r["supportedVersions"].([]any) {
		got = append(got, v.(string))
	}
	if strings.Join(got, ",") != "2026-07-28,2025-11-25,2025-06-18,2025-03-26" {
		t.Errorf("versions %v", got)
	}
	if r["resultType"] != "complete" || r["cacheScope"] != "private" || r["ttlMs"] != float64(3600000) || r["instructions"] == "" {
		t.Errorf("discover %v", r)
	}
	if _, ok := r["capabilities"].(obj)["tools"]; !ok {
		t.Errorf("capabilities %v", r["capabilities"])
	}
	si := r["_meta"].(obj)["io.modelcontextprotocol/serverInfo"].(obj)
	if si["name"] != "zenmd" || si["version"] == "" {
		t.Errorf("serverInfo %v", si)
	}
	// a modern request is served with no handshake
	meta := obj{"io.modelcontextprotocol/protocolVersion": "2026-07-28", "io.modelcontextprotocol/clientCapabilities": obj{}}
	m = c.request(2, "tools/call", obj{"name": "list_pages", "arguments": obj{}, "_meta": meta})
	if m["error"] != nil || m["result"].(obj)["resultType"] != "complete" {
		t.Errorf("modern call: %v", m)
	}
	m = c.request(3, "tools/list", obj{"_meta": meta})
	if m["error"] != nil {
		t.Errorf("modern list: %v", m)
	}
}

func TestUnsupportedVersion(t *testing.T) {
	c, _ := serve(t, site, nil)
	m := c.request(1, "tools/list", obj{"_meta": obj{"io.modelcontextprotocol/protocolVersion": "2030-01-01", "io.modelcontextprotocol/clientCapabilities": obj{}}})
	e := m["error"].(obj)
	if e["code"] != float64(-32022) || e["message"] != "Unsupported protocol version" {
		t.Fatalf("error %v", e)
	}
	d := e["data"].(obj)
	if d["requested"] != "2030-01-01" || len(d["supported"].([]any)) != 4 || d["supported"].([]any)[0] != "2026-07-28" {
		t.Errorf("data %v", d)
	}
	// no client capabilities
	m = c.request(2, "tools/list", obj{"_meta": obj{"io.modelcontextprotocol/protocolVersion": "2026-07-28"}})
	if errCode(m) != -32602 {
		t.Errorf("capabilities: %v", m)
	}
	// a legacy version in _meta is served
	m = c.request(3, "tools/list", obj{"_meta": obj{"io.modelcontextprotocol/protocolVersion": "2025-11-25", "io.modelcontextprotocol/clientCapabilities": obj{}}})
	if m["error"] != nil {
		t.Errorf("legacy in meta: %v", m)
	}
}

func TestTools(t *testing.T) {
	c, _ := serve(t, site, nil)

	// list_pages
	r := c.call("list_pages", obj{})
	sc := r["structuredContent"].(obj)
	var paths []string
	for _, p := range sc["pages"].([]any) {
		paths = append(paths, p.(obj)["path"].(string))
	}
	want := "README.md,café.md,g/index.md,g/zen.md,guides/broken.md,guides/install.md"
	if got := strings.Join(paths, ","); got != want {
		t.Errorf("pages %s", got)
	}
	var back obj
	if err := json.Unmarshal([]byte(text(r)), &back); err != nil || back["total"] != float64(6) {
		t.Errorf("text is not the structured content: %q", text(r))
	}
	if sc["pages"].([]any)[0].(obj)["title"] != "Home" {
		t.Errorf("title %v", sc["pages"].([]any)[0])
	}
	r = c.call("list_pages", obj{"glob": "guides/*.md"})
	if n := len(r["structuredContent"].(obj)["pages"].([]any)); n != 2 {
		t.Errorf("glob: %d", n)
	}
	r = c.call("list_pages", obj{"glob": "**/zen.md"})
	if n := len(r["structuredContent"].(obj)["pages"].([]any)); n != 1 {
		t.Errorf("** glob: %d", n)
	}
	if r := c.call("list_pages", obj{"glob": "["}); !isErr(r) {
		t.Errorf("bad glob: %v", r)
	}

	// read_page
	r = c.call("read_page", obj{"path": "guides/install.md"})
	if isErr(r) || text(r) != site["guides/install.md"] {
		t.Errorf("read_page %v", r)
	}
	if r := c.call("read_page", obj{"path": "café.md"}); isErr(r) || !strings.Contains(text(r), "Un CAFÉ") {
		t.Errorf("read_page café %v", r)
	}
	if r := c.call("read_page", obj{"path": "nope.md"}); !isErr(r) {
		t.Errorf("missing page: %v", r)
	}

	// search
	r = c.call("search", obj{"query": "Installer"})
	pages := r["structuredContent"].(obj)["pages"].([]any)
	if len(pages) != 1 || pages[0].(obj)["path"] != "guides/install.md" {
		t.Fatalf("search %v", r["structuredContent"])
	}
	if ms := pages[0].(obj)["matches"].([]any); len(ms) != 1 || ms[0].(obj)["line"] != float64(3) {
		t.Errorf("matches %v", ms)
	}
	if r := c.call("search", obj{"query": "installer", "case": true}); r["structuredContent"].(obj)["total"] != float64(0) {
		t.Errorf("case: %v", r["structuredContent"])
	}
	if r := c.call("search", obj{"query": "install", "word": true}); r["structuredContent"].(obj)["total"] != float64(3) {
		t.Errorf("word: %v", r["structuredContent"])
	}
	if r := c.call("search", obj{"query": "install"}); r["structuredContent"].(obj)["total"] != float64(4) {
		t.Errorf("plain: %v", r["structuredContent"])
	}
	if r := c.call("search", obj{"query": "zzzz"}); isErr(r) || r["structuredContent"].(obj)["total"] != float64(0) {
		t.Errorf("no match: %v", r)
	}
	if r := c.call("search", obj{"query": strings.Repeat("a", 300)}); !isErr(r) {
		t.Errorf("long query: %v", r)
	}
	if r := c.call("search", obj{"query": ""}); !isErr(r) {
		t.Errorf("empty query: %v", r)
	}
	// search never finds a hidden page or a file that is not markdown
	if r := c.call("search", obj{"query": "secret"}); r["structuredContent"].(obj)["total"] != float64(0) {
		t.Errorf("txt: %v", r)
	}
	if r := c.call("search", obj{"query": "hidden page"}); r["structuredContent"].(obj)["total"] != float64(0) {
		t.Errorf("hidden: %v", r)
	}

	// check
	r = c.call("check", obj{})
	probs := r["structuredContent"].(obj)["problems"].([]any)
	found := false
	for _, p := range probs {
		pr := p.(obj)
		if pr["page"] == "guides/broken.md" && strings.Contains(pr["message"].(string), "missing.md") {
			found = true
		}
	}
	if !found {
		t.Errorf("check %v", r["structuredContent"])
	}
	r = c.call("check", obj{"path": "README.md"})
	for _, p := range r["structuredContent"].(obj)["problems"].([]any) {
		if p.(obj)["page"] != "README.md" {
			t.Errorf("check path: %v", p)
		}
	}
	if r := c.call("check", obj{"path": "../x.md"}); !isErr(r) {
		t.Errorf("check outside: %v", r)
	}

	// glossary
	r = c.call("glossary", obj{})
	terms := r["structuredContent"].(obj)["terms"].([]any)
	if len(terms) != 1 || terms[0].(obj)["title"] != "Zen" || !strings.Contains(terms[0].(obj)["definition"].(string), "calm") {
		t.Errorf("glossary %v", r["structuredContent"])
	}
	if r := c.call("glossary", obj{"folder": "g"}); len(r["structuredContent"].(obj)["terms"].([]any)) != 1 {
		t.Errorf("glossary folder: %v", r)
	}
	if r := c.call("glossary", obj{"folder": "../.."}); !isErr(r) {
		t.Errorf("glossary outside: %v", r)
	}
}

func TestRefusesPaths(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "out.md"), []byte("# Out\n\nOUTSIDE\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := sessiontest.Tree(t, site)
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Skip("no symlinks")
	}
	if err := os.Symlink(filepath.Join(outside, "out.md"), filepath.Join(dir, "out.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, ".hidden", "h.md"), filepath.Join(dir, "viahidden.md")); err != nil {
		t.Fatal(err)
	}
	c := serveDir(t, dir, nil)
	for _, p := range []string{
		"../out.md", "../../etc/passwd", "guides/../../out.md", filepath.Join(outside, "out.md"), "/etc/passwd", `\etc\passwd`,
		"link/out.md", "out.md", // symlinks out of the folder
		".hidden/h.md", ".env.md", "guides/../.hidden/h.md", "viahidden.md", // hidden files
		"notes.txt", "guides", "README.md\x00.txt", "", // not markdown
	} {
		r := c.call("read_page", obj{"path": p})
		if !isErr(r) {
			t.Errorf("read_page %q was answered: %.80s", p, text(r))
			continue
		}
		if strings.Contains(text(r), "OUTSIDE") || strings.Contains(text(r), dir) || strings.Contains(text(r), outside) {
			t.Errorf("read_page %q leaks: %s", p, text(r))
		}
	}
	// the listing has none of them either
	r := c.call("list_pages", obj{})
	for _, p := range r["structuredContent"].(obj)["pages"].([]any) {
		path := p.(obj)["path"].(string)
		if strings.HasPrefix(path, ".") || strings.Contains(path, "/.") || path == "out.md" || strings.HasPrefix(path, "link/") || path == "viahidden.md" {
			t.Errorf("list_pages has %s", path)
		}
	}
	// a link to a page outside the folder is not followed: the page is returned as text
	if r := c.call("read_page", obj{"path": "README.md"}); isErr(r) {
		t.Errorf("README: %v", r)
	}
}

func TestCapped(t *testing.T) {
	big := "# Big\n\n" + strings.Repeat("0123456789abcdef\n", 40000) // 640 KB
	c, _ := serve(t, map[string]string{"big.md": big, "small.md": "# Small\n"}, nil)
	r := c.call("read_page", obj{"path": "big.md"})
	tx := text(r)
	if len(tx) > MaxAnswer {
		t.Errorf("answer is %d bytes", len(tx))
	}
	if !strings.Contains(tx, "cut") || !strings.HasPrefix(tx, "# Big") {
		t.Errorf("not marked as cut: ...%q", tx[len(tx)-120:])
	}
	if r := c.call("read_page", obj{"path": "small.md"}); strings.Contains(text(r), "cut") {
		t.Errorf("small page cut: %q", text(r))
	}
	// a UTF-8 cut never splits a character
	multi := strings.Repeat("é", 200000)
	if got := capText(multi); len(got) > MaxAnswer || !strings.HasSuffix(got, cutNote) {
		t.Errorf("capText %d", len(got))
	}

	// a list is cut by items, and stays valid JSON that says so
	items := make([]int, 400000)
	body, cut := fit(len(items), func(n int) any { return obj{"items": items[:n], "truncated": n < len(items)} })
	if !cut || len(body) > MaxAnswer || !json.Valid(body) || !bytes.Contains(body, []byte(`"truncated":true`)) {
		t.Errorf("fit: cut=%v len=%d", cut, len(body))
	}
	body, cut = fit(3, func(n int) any { return obj{"items": items[:n]} })
	if cut || !json.Valid(body) {
		t.Errorf("fit small: %v", cut)
	}
}

func TestSelectionTool(t *testing.T) {
	var share Shared
	var ok bool
	c, dir := serve(t, site, func() (Shared, bool) { return share, ok })
	nothing := func(why string) {
		t.Helper()
		r := c.call("selection", obj{})
		if isErr(r) || text(r) != "Nothing is shared." {
			t.Errorf("%s: %v", why, r)
		}
		if strings.Contains(text(r), "SECRET") {
			t.Errorf("%s: leaks", why)
		}
	}
	nothing("no share")

	root, _ := filepath.EvalSymlinks(dir)
	share = Shared{Root: root, Path: "README.md", Title: "Home", Text: "SECRET words", At: time.Now().Add(-5 * time.Minute)}
	ok = false
	nothing("share not read")
	ok = true
	r := c.call("selection", obj{})
	if isErr(r) {
		t.Fatalf("selection: %v", r)
	}
	sc := r["structuredContent"].(obj)
	if sc["text"] != "SECRET words" || sc["path"] != "README.md" || sc["title"] != "Home" || sc["at"] == "" {
		t.Errorf("selection %v", sc)
	}
	if !strings.Contains(text(r), "SECRET words") {
		t.Errorf("text %q", text(r))
	}

	// another folder
	other := share
	other.Root = filepath.Join(t.TempDir(), "elsewhere")
	share = other
	nothing("other folder")

	// the same folder spelled another way (a symlink, a trailing slash, a dot segment)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err == nil {
		share.Root = link + "/"
		if r := c.call("selection", obj{}); text(r) == "Nothing is shared." {
			t.Errorf("symlinked root is the same folder")
		}
		share.Root = filepath.Join(dir, "guides", "..")
		if r := c.call("selection", obj{}); text(r) == "Nothing is shared." {
			t.Errorf("dot segments are the same folder")
		}
	}

	// an hour old
	share = Shared{Root: root, Path: "README.md", Text: "SECRET words", At: time.Now().Add(-61 * time.Minute)}
	nothing("expired")
	share.At = time.Now().Add(-59 * time.Minute)
	if r := c.call("selection", obj{}); text(r) == "Nothing is shared." {
		t.Errorf("59 minutes is fresh")
	}
	// an empty text is nothing
	share.Text = ""
	nothing("empty")
	// a share from the future is not believed
	share = Shared{Root: root, Path: "README.md", Text: "SECRET", At: time.Now().Add(3 * time.Hour)}
	nothing("future")
}

func TestFolderWithQuotes(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, `my folder's "docs"`)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a b.md"), []byte("# A B\n\nneedle\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := serveDir(t, dir, nil)
	if r := c.call("read_page", obj{"path": "a b.md"}); isErr(r) || !strings.Contains(text(r), "needle") {
		t.Errorf("read_page: %v", r)
	}
	if r := c.call("search", obj{"query": "needle"}); r["structuredContent"].(obj)["total"] != float64(1) {
		t.Errorf("search: %v", r)
	}
}

func TestNothingLogged(t *testing.T) {
	var buf bytes.Buffer
	old := Logger
	Logger = slog.New(slog.NewTextHandler(&buf, nil))
	t.Cleanup(func() { Logger = old })
	share := Shared{Text: "SELECTED-SECRET", Path: "README.md", At: time.Now()}
	c, dir := serve(t, map[string]string{"README.md": "# Home\n\nPAGE-SECRET\n"}, func() (Shared, bool) { return share, true })
	share.Root, _ = filepath.EvalSymlinks(dir)
	c.call("read_page", obj{"path": "README.md"})
	c.call("search", obj{"query": "QUERY-SECRET"})
	c.call("search", obj{"query": "PAGE-SECRET"})
	c.call("selection", obj{})
	c.call("read_page", obj{"path": "gone-SECRET.md"})
	c.send(`{broken SECRET`)
	c.recv()
	if buf.Len() == 0 {
		t.Log("nothing was logged")
	}
	if strings.Contains(buf.String(), "SECRET") {
		t.Errorf("the log has text of the folder or the client:\n%s", buf.String())
	}
}

func TestStopsOnEOFAndContext(t *testing.T) {
	c, _ := serve(t, site, nil)
	c.in.Close()
	select {
	case err := <-c.done:
		c.done <- err // the cleanup waits for it too
		if err != nil {
			t.Errorf("EOF: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not stop at the end of input")
	}
	c2, _ := serve(t, site, nil)
	c2.stop()
	select {
	case err := <-c2.done:
		c2.done <- err
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not stop with its context")
	}
}
