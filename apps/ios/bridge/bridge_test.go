package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zenmark-org/zenmd/engine/extplugins"
	"github.com/zenmark-org/zenmd/engine/scriptplugins"
	"github.com/zenmark-org/zenmd/engine/session"
)

var examples = []string{"demo", "showcase"}

func example(name string) string { return filepath.Join("..", "..", "..", "examples", name) }

// opened is a bridge with dir open; its data folder is a temporary one.
func opened(t *testing.T, dir string) *bridge {
	t.Helper()
	b := &bridge{}
	t.Cleanup(b.Close)
	out := b.Open(dir, t.TempDir())
	if msg := errorOf(out); msg != "" {
		t.Fatalf("open %s: %s", dir, msg)
	}
	return b
}

func errorOf(out []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(out, &e)
	return e.Error
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func pagesOf(ns []session.NavNode) []string {
	var out []string
	for _, n := range ns {
		if n.Kind == "page" {
			out = append(out, n.Path)
		}
		out = append(out, pagesOf(n.Children)...)
	}
	return out
}

func call[T any](t *testing.T, b *bridge, method, params string) T {
	t.Helper()
	out := b.Call(method, params)
	if msg := errorOf(out); msg != "" {
		t.Fatalf("%s %s: %s", method, params, msg)
	}
	var v T
	if err := json.Unmarshal(out, &v); err != nil {
		t.Fatalf("%s: %v in %s", method, err, out)
	}
	return v
}

func pathParams(p string) string {
	j, _ := json.Marshal(map[string]string{"path": p})
	return string(j)
}

func pageURL(p string) string { return "/page/" + (&url.URL{Path: p}).EscapedPath() }

func equalJSON(t *testing.T, what string, got []byte, want any) {
	t.Helper()
	w, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, w) {
		t.Errorf("%s differs:\n got  %.600s\n want %.600s", what, got, w)
	}
}

func TestSameAsSession(t *testing.T) {
	for _, name := range examples {
		t.Run(name, func(t *testing.T) {
			b := opened(t, example(name))
			s := session.New(session.Options{ConfigDir: t.TempDir(), Registry: newRegistry(), Watch: true})
			defer s.Close()
			if err := s.Open(example(name)); err != nil {
				t.Fatal(err)
			}
			tree := s.Workspace().Tree
			equalJSON(t, "tree", b.Call("tree", "{}"), tree)
			paths := pagesOf(tree)
			if len(paths) < 5 {
				t.Fatalf("only %d pages", len(paths))
			}
			for _, p := range paths {
				want, err := s.Page(p)
				if err != nil {
					t.Fatal(err)
				}
				equalJSON(t, "page "+p, b.Call("page", pathParams(p)), want)
			}
			for _, q := range []string{"the", "Zenmark", "layout", "no such words anywhere"} {
				want, err := s.Search(t.Context(), q, session.SearchOptions{})
				if err != nil {
					t.Fatal(err)
				}
				equalJSON(t, "search "+q, b.Call("search", `{"query":"`+q+`"}`), want)
			}
		})
	}
}

func TestExcludedPlugins(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "a.md", "# T\n\n~~~sandbox {image=python cmd=\"python main.py\" file=main.py editable}\nprint(\"a <b>\")\n~~~\n")
	b := opened(t, dir)
	pg := call[session.Page](t, b, "page", pathParams("a.md"))
	if !strings.Contains(pg.HTML, "zen-sandbox") || !strings.Contains(pg.HTML, "print") {
		t.Fatalf("the source is not shown: %s", pg.HTML)
	}
	scripts := strings.Join(pg.Assets.JS, " ")
	if extplugins.Available("sandbox") == nil {
		if !strings.Contains(scripts, "/_plugins/sandbox/") {
			t.Errorf("without the appstore tag the plugin is the built-in one: %v", pg.Assets.JS)
		}
	} else {
		if strings.Count(pg.HTML, sandboxNote) != 1 {
			t.Errorf("no line saying why: %s", pg.HTML)
		}
		if strings.Contains(scripts, "sandbox") || strings.Contains(pg.HTML, "config.yml") {
			t.Errorf("the sandbox can still be used: %v %s", pg.Assets.JS, pg.HTML)
		}
	}
	// A folder's own plugins are never trusted, and no program is started for them.
	b = opened(t, example("showcase"))
	for _, p := range b.current().Plugins() {
		if p.Source == "folder" && p.Status == "on" {
			t.Errorf("folder plugin %s is on", p.ID)
		}
	}
	if n := scriptplugins.HelperCount(); n != 0 {
		t.Errorf("%d script helpers", n)
	}
}

func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		out = append(out, p+"="+string(data))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func TestHostMethodsOnly(t *testing.T) {
	empty := &bridge{}
	for _, m := range []string{"tree", "page", "search", "storageGet"} {
		if errorOf(empty.Call(m, `{}`)) == "" {
			t.Errorf("%s with no folder gave no error", m)
		}
	}
	dir := t.TempDir()
	write(t, dir, "a.md", "# A\n")
	before := snapshot(t, dir)
	b := opened(t, dir)
	for _, m := range []string{"", "save", "Save", "source", "preview", "build", "pluginInvoke", "pluginStream", "pluginTrust", "open", "Page"} {
		if got := errorOf(b.Call(m, `{"path":"a.md","content":"x"}`)); got != "unknown method" {
			t.Errorf("%q: %q", m, got)
		}
	}
	for _, c := range [][2]string{{"page", "not json"}, {"page", `{"path":"../x.md"}`}, {"page", `{"path":"none.md"}`},
		{"storageGet", `{"kind":"session","id":"quiz","key":"k"}`}, {"storageGet", `{"kind":"plugin","id":"../x","key":"k"}`},
		{"storageSet", `{"kind":"plugin","id":"quiz","key":"../k","value":"1"}`}, {"storageSet", `{"kind":"plugin","id":"quiz","key":"k","value":"{"}`}} {
		if msg := errorOf(b.Call(c[0], c[1])); msg == "" || strings.Contains(msg, dir) {
			t.Errorf("%v: %q", c, msg)
		}
	}
	for _, c := range [][2]string{{"plugin", "quiz"}, {"layout", "article"}} {
		base := `"kind":"` + c[0] + `","id":"` + c[1] + `"`
		if got := call[string](t, b, "storageGet", `{`+base+`,"key":"k"}`); got != "null" {
			t.Errorf("empty get %q", got)
		}
		if got := string(b.Call("storageSet", `{`+base+`,"key":"k","value":"{\"a\":1}"}`)); got != "null" {
			t.Errorf("set %q", got)
		}
		if got := call[string](t, b, "storageGet", `{`+base+`,"key":"k"}`); got != `{"a":1}` {
			t.Errorf("get %q", got)
		}
		if got := call[[]string](t, b, "storageKeys", `{`+base+`,"prefix":""}`); !slices.Equal(got, []string{"k"}) {
			t.Errorf("keys %v", got)
		}
	}
	if snapshot(t, dir) != before {
		t.Error("the folder was written to")
	}
}

var nulBytes = "\x89PNG\r\n\x1a\n\x00\x00\x00\x01binary\x00\xff\x00"

func fixture(t *testing.T) string {
	t.Helper()
	outside := t.TempDir()
	write(t, outside, "secret.png", "SECRET")
	write(t, outside, "secret.md", "# SECRET\n")
	dir := filepath.Join(outside, "folder")
	write(t, dir, "a.md", "---\nlang: sv\nlayout: wide\n---\n# A\n\n![x](img/my%20pic.png)\n\n[next](sub/b%20c.md#part) [out](https://example.com)\n")
	write(t, dir, "sub/b c.md", "# B\n\n## Part\n")
	write(t, dir, "img/my pic.png", nulBytes)
	write(t, dir, "x <b>.md", "# </script><b>bold\n\ntext\n")
	write(t, dir, "bad.md", "---\nlang: \"\\\"><script>\"\n---\n# Bad\n")
	write(t, dir, "evil.js", "alert(1)")
	_ = os.Symlink(filepath.Join(outside, "secret.png"), filepath.Join(dir, "link.png"))
	return dir
}

func TestServe(t *testing.T) {
	b := opened(t, fixture(t))
	get := func(p string, status int) (string, string) {
		t.Helper()
		st, mime, body := b.Serve(p)
		if st != status {
			t.Errorf("%s: status %d, want %d: %.200s", p, st, status, body)
		}
		return mime, string(body)
	}

	mime, doc := get("/page/a.md", 200)
	if mime != "text/html; charset=utf-8" {
		t.Errorf("mime %q", mime)
	}
	for _, want := range []string{
		"<!doctype html>\n<html lang=\"sv\">",
		`<meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">`,
		`<meta http-equiv="Content-Security-Policy" content="default-src &#39;self&#39;; script-src &#39;self&#39; &#39;wasm-unsafe-eval&#39;;`,
		`<link rel="stylesheet" href="/_zen/zen.css">`,
		`<article class="zen-page zen-layout-wide" data-layout="wide">`,
		`src="/_ws/img/my%20pic.png?v=`,
		`<a href="/page/sub/b%20c.md#part" data-zen-link="internal" data-path="sub/b c.md" data-anchor="part">`,
		`href="https://example.com" data-zen-link="external"`,
		`<script type="application/json" id="zen-page">{"path":"a.md","siteId":"folder","root":"/","assets":{"css":[`,
		`"portable":false}</script>`,
		`<script src="/_zen/zen.js" defer></script>`,
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("document lacks %s:\n%s", want, doc)
		}
	}
	_, doc = get("/page/x%20%3Cb%3E.md?v=1", 200)
	if strings.Contains(doc, "</script><b>") || !strings.Contains(doc, "<title>&lt;/script&gt;&lt;b&gt;bold</title>") || !strings.Contains(doc, `"path":"x \u003cb\u003e.md"`) {
		t.Errorf("not escaped:\n%s", doc)
	}
	if _, doc = get("/page/bad.md", 200); !strings.Contains(doc, `<html lang="en">`) {
		t.Errorf("lang: %.100s", doc)
	}

	if mime, js := get("/_zen/zen.js", 200); !strings.HasPrefix(mime, "text/javascript") || len(js) < 1000 {
		t.Errorf("zen.js %q %d", mime, len(js))
	}
	if mime, _ := get("/_zen/zen.css?v=2", 200); !strings.HasPrefix(mime, "text/css") {
		t.Errorf("zen.css %q", mime)
	}
	for _, p := range []string{"/_plugins/lini/lini.js?v=abc", "/_zen/plugins/lini/lini.worker.js"} {
		if mime, _ := get(p, 200); !strings.HasPrefix(mime, "text/javascript") {
			t.Errorf("%s: %q", p, mime)
		}
	}
	if mime, wasm := get("/_zen/plugins/lini/lini_wasm_bg.wasm", 200); mime != "application/wasm" || !strings.HasPrefix(wasm, "\x00asm") {
		t.Errorf("wasm %q", mime)
	}
	if mime, img := get("/_ws/img/my%20pic.png?v=1", 200); mime != "image/png" || img != nulBytes {
		t.Errorf("image %q %q", mime, img)
	}
	if _, m, _ := b.Serve("/_ws/evil.js"); strings.Contains(m, "javascript") {
		t.Errorf("a folder's script is served as a script: %s", m)
	}
	for _, p := range []string{"", "/", "/a.md", "/page/", "/page/none.md", "/page/img/my%20pic.png", "/_print/site", "/_ws/none.png",
		"/_ws/../secret.png", "/_ws/%2e%2e/secret.png", "/_ws/..%2fsecret.png", "/_ws/img/../../secret.png", "/_ws/link.png",
		"/page/../secret.md", "/page/%2e%2e/secret.md", "/_plugins/../../secret.png", "/_plugins/lini/../x", "/_zen/plugins/none/x.js",
		"/_zen/other", "/_ws/a%00.png", "/_ws/a%zz", "page/a.md"} {
		if _, body := get(p, 404); strings.Contains(body, "SECRET") {
			t.Errorf("%s leaks", p)
		}
	}
	if st, _, _ := (&bridge{}).Serve("/page/a.md"); st != 404 {
		t.Errorf("no folder: %d", st)
	}
}

// Every stylesheet and script of every page, and every workspace image, is served. Scripts are asked for as
// runtime/src/static/static.ts asks: <root>_zen/plugins/<id>/<file>.
func TestPageAssetsServed(t *testing.T) {
	script := regexp.MustCompile(`^/_(plugins|layouts)/([^?]+)`)
	image := regexp.MustCompile(`src="(/_ws/[^"]+)"`)
	for _, name := range examples {
		b := opened(t, example(name))
		for _, p := range pagesOf(call[[]session.NavNode](t, b, "tree", "{}")) {
			pg := call[session.Page](t, b, "page", pathParams(p))
			urls := slices.Clone(pg.Assets.CSS)
			for _, u := range pg.Assets.JS {
				m := script.FindStringSubmatch(u)
				if m == nil {
					t.Fatalf("script %s", u)
				}
				urls = append(urls, "/_zen/"+m[1]+"/"+m[2])
			}
			for _, m := range image.FindAllStringSubmatch(pg.HTML, -1) {
				urls = append(urls, m[1])
			}
			for _, u := range urls {
				if st, _, _ := b.Serve(u); st != 200 {
					t.Errorf("%s %s: %s is %d", name, p, u, st)
				}
			}
			if st, _, _ := b.Serve(pageURL(p)); st != 200 {
				t.Errorf("%s %s: %d", name, p, st)
			}
		}
	}
}

// The policy is the one a hosted site has, and may only be stricter.
func TestCSPMatchesHostedSite(t *testing.T) {
	dir := fixture(t)
	out := filepath.Join(t.TempDir(), "site")
	if err := session.WriteSite(session.SiteEnv{}, session.SiteOptions{Dir: dir, Out: out, Hosted: true}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	html, err := os.ReadFile(filepath.Join(out, "a.html"))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`http-equiv="Content-Security-Policy" content="([^"]*)"`)
	_, _, doc := opened(t, dir).Serve("/page/a.md")
	site, got := re.FindSubmatch(html), re.FindSubmatch(doc)
	if site == nil || got == nil || !bytes.HasPrefix(got[1], site[1]) {
		t.Errorf("policy:\n site %s\n got  %s", site, got)
	}
}

func TestGuards(t *testing.T) {
	out := guardText(func() []byte { panic("boom /secret/path") })
	if msg := errorOf(out); msg == "" || strings.Contains(msg, "secret") {
		t.Errorf("%s", out)
	}
	st, mime, _ := guardServe(func() (int, string, []byte) { panic("boom") })
	if st != 500 || mime == "" {
		t.Errorf("%d %q", st, mime)
	}
}

func TestConcurrent(t *testing.T) {
	b := opened(t, example("demo"))
	data := t.TempDir()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range 6 {
				if i == 0 && j%2 == 0 {
					if msg := errorOf(b.Open(example("demo"), data)); msg != "" {
						t.Error(msg)
					}
				}
				if st, _, _ := b.Serve("/page/README.md"); st != 200 {
					t.Errorf("status %d", st)
				}
				for _, c := range [][2]string{{"tree", "{}"}, {"search", `{"query":"the"}`}, {"page", pathParams("README.md")},
					{"storageSet", fmt.Sprintf(`{"kind":"plugin","id":"quiz","key":"k%d","value":"%d"}`, i, j)}} {
					if msg := errorOf(b.Call(c[0], c[1])); msg != "" {
						t.Errorf("%s: %s", c[0], msg)
					}
				}
			}
		}()
	}
	wg.Wait()
}

func TestReopen(t *testing.T) {
	root, data := t.TempDir(), t.TempDir()
	write(t, root, "one/README.md", "# A\n")
	write(t, root, "one/only.md", "# Only\n")
	write(t, root, "two/README.md", "# B\n")
	b := &bridge{}
	t.Cleanup(b.Close)
	if got := string(b.Open(filepath.Join(root, "one"), data)); got != `{"name":"one","home":"README.md"}` {
		t.Fatalf("open: %s", got)
	}
	if got := string(b.Open(filepath.Join(root, "two"), data)); got != `{"name":"two","home":"README.md"}` {
		t.Fatalf("reopen: %s", got)
	}
	if st, _, _ := b.Serve("/page/only.md"); st != 404 {
		t.Errorf("the first folder is still served: %d", st)
	}
	// A folder that does not open leaves the open one, and names no full path.
	for _, bad := range []string{filepath.Join(root, "none"), "", filepath.Join(root, "one", "README.md")} {
		if msg := errorOf(b.Open(bad, data)); msg == "" || strings.Contains(msg, root) {
			t.Errorf("open %q: %q", bad, msg)
		}
	}
	if errorOf(b.Open(filepath.Join(root, "one"), "")) == "" {
		t.Error("opened with no data folder")
	}
	if st, _, _ := b.Serve("/page/README.md"); st != 200 {
		t.Errorf("the open folder is gone: %d", st)
	}
}

// largePage is about 50 KB of the things a real page has.
func largePage() string {
	var s strings.Builder
	s.WriteString("# A large page\n")
	for i := 0; s.Len() < 50<<10; i++ {
		fmt.Fprintf(&s, "\n## Section %d\n\nSome *text* with **bold**, `code`, a [link](other.md) and a footnote[^%d]. It goes on for a while so that the paragraph wraps on a phone.\n\n[^%d]: The note.\n", i, i, i)
		s.WriteString("\n- one\n- two\n  - three\n- [x] done\n\n| Name | Value | Note |\n|---|---|---|\n| a | 1 | first |\n| b | 2 | second |\n")
		s.WriteString("\n```go\nfunc add(a, b int) int {\n\treturn a + b // sum\n}\n```\n\n> [!NOTE]\n> A callout with $x^2$ maths.\n")
		if i%5 == 0 {
			s.WriteString("\n```mermaid\nflowchart LR\n  A --> B\n```\n")
		}
	}
	return s.String()
}

func median(t *testing.T, b *bridge, url string) time.Duration {
	t.Helper()
	var times []time.Duration
	for range 9 {
		start := time.Now()
		if st, _, _ := b.Serve(url); st != 200 {
			t.Fatalf("%s: %d", url, st)
		}
		times = append(times, time.Since(start))
	}
	slices.Sort(times)
	return times[len(times)/2]
}

func TestLargePage(t *testing.T) {
	dir := t.TempDir()
	src := largePage()
	write(t, dir, "large.md", src)
	write(t, dir, "other.md", "# Other\n")
	b := opened(t, dir)
	t.Logf("large page, %d bytes: median %v", len(src), median(t, b, "/page/large.md"))

	start := time.Now()
	demo := opened(t, example("demo"))
	t.Logf("open examples/demo: %v", time.Since(start))
	var all []time.Duration
	for _, p := range pagesOf(call[[]session.NavNode](t, demo, "tree", "{}")) {
		all = append(all, median(t, demo, pageURL(p)))
	}
	slices.Sort(all)
	t.Logf("examples/demo, %d pages: median %v, slowest %v", len(all), all[len(all)/2], all[len(all)-1])
}
