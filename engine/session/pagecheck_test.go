package session

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/session/sessiontest"
)

// pqPlugin is a built-in plugin that asks the folder for its pages (the block's body is the glob) and checks pages.
type pqPlugin struct {
	m  plugins.Manifest
	mu sync.Mutex
	// the last Pages the block was given, to call again outside the render
	pagesFn func(string) []plugins.PageInfo
	nilSeen bool
	last    []plugins.PageInfo
	checked map[string]int
	ctxs    map[string]plugins.Context
	fms     map[string]map[string]any
	srcs    map[string]string
	check   func(path string) []plugins.Problem
}

func newPQ(id string) *pqPlugin {
	m := plugins.Manifest{ID: id, Version: "1.0.0", APIVersion: plugins.APIVersion, Default: true, Blocks: []string{id}}
	m.Config = map[string]plugins.Option{"tag": {Type: "string", Default: "none"}}
	return &pqPlugin{m: m, checked: map[string]int{}, ctxs: map[string]plugins.Context{}, fms: map[string]map[string]any{}, srcs: map[string]string{}}
}

func (p *pqPlugin) Manifest() plugins.Manifest { return p.m }

func (p *pqPlugin) RenderBlock(c plugins.Context, b plugins.Block) (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if c.Pages == nil {
		p.nilSeen = true
		return "<p>no pages</p>", nil
	}
	p.pagesFn = c.Pages
	p.last = c.Pages(strings.TrimSpace(b.Body))
	var sb strings.Builder
	sb.WriteString("<ul>")
	for _, pg := range p.last {
		fmt.Fprintf(&sb, "<li>%s</li>", pg.Title)
	}
	sb.WriteString("</ul>")
	return sb.String(), nil
}

func (p *pqPlugin) CheckPage(c plugins.Context, fm map[string]any, src []byte) []plugins.Problem {
	p.mu.Lock()
	p.checked[c.Path]++
	p.ctxs[c.Path] = c
	p.fms[c.Path] = fm
	p.srcs[c.Path] = string(src)
	f := p.check
	p.mu.Unlock()
	if f != nil {
		return f(c.Path)
	}
	return nil
}

func (p *pqPlugin) calls(path string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.checked[path]
}

func (p *pqPlugin) total() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, c := range p.checked {
		n += c
	}
	return n
}

func pqReg(t *testing.T, ps ...plugins.Plugin) *plugins.Registry {
	t.Helper()
	reg := plugins.NewRegistry()
	for _, p := range ps {
		if err := reg.Register(p); err != nil {
			t.Fatal(err)
		}
	}
	return reg
}

// pqOpen opens files with the plugins; global is config.yml's text.
func pqOpen(t *testing.T, files map[string]string, global string, watch bool, ps ...plugins.Plugin) (*Session, *sessiontest.Sink, string) {
	t.Helper()
	dir := sessiontest.Tree(t, files)
	cfg := t.TempDir()
	if global != "" {
		if err := os.WriteFile(filepath.Join(cfg, "config.yml"), []byte(global), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ev := &sessiontest.Sink{}
	s := New(Options{GlobalPath: filepath.Join(cfg, "config.yml"), Registry: pqReg(t, ps...), Events: ev, Watch: watch, Runtime: stubAssets()})
	t.Cleanup(s.Close)
	if err := s.Open(dir); err != nil {
		t.Fatal(err)
	}
	return s, ev, dir
}

func paths(l []plugins.PageInfo) []string {
	out := []string{}
	for _, p := range l {
		out = append(out, p.Path)
	}
	return out
}

func specFolder() map[string]string {
	return map[string]string{
		"README.md":       "# Home\n",
		"board.md":        "# Board\n\n:::pq\nspecs/*.md\n:::\n",
		"specs/a.md":      "---\nstatus: done\ntitle: Alpha\nowners: [x, y]\n---\nno heading here\n",
		"specs/b.md":      "# Bravo\n\ntext\n",
		"specs/deep/c.md": "# Charlie\n",
		"hidden.md":       "---\nnav:\n  hidden: true\n---\n# Hidden\n",
		"bad.md":          "---\n: : [\n---\n# Bad\n",
	}
}

func TestPagesList(t *testing.T) {
	p := newPQ("pq")
	s, _, _ := pqOpen(t, specFolder(), "", false, p)
	if _, err := s.Page("board.md"); err != nil {
		t.Fatal(err)
	}
	if got := paths(p.last); !reflect.DeepEqual(got, []string{"specs/a.md", "specs/b.md"}) {
		t.Fatalf("specs/*.md gave %v", got)
	}
	if p.last[0].Title != "Alpha" || p.last[1].Title != "Bravo" {
		t.Errorf("titles %q %q: first H1, else title:, else file name", p.last[0].Title, p.last[1].Title)
	}
	if p.last[0].Frontmatter["status"] != "done" {
		t.Errorf("frontmatter %v", p.last[0].Frontmatter)
	}

	all := p.pagesFn("")
	want := []string{"README.md", "bad.md", "board.md", "hidden.md", "specs/a.md", "specs/b.md", "specs/deep/c.md"}
	if got := paths(all); !reflect.DeepEqual(got, want) {
		t.Errorf("every page, in path order, hidden included: %v", got)
	}
	if got := paths(p.pagesFn("**")); !reflect.DeepEqual(got, want) {
		t.Errorf("**: %v", got)
	}
	if got := paths(p.pagesFn("specs/**")); !reflect.DeepEqual(got, []string{"specs/a.md", "specs/b.md", "specs/deep/c.md"}) {
		t.Errorf("specs/**: %v", got)
	}
	if got := paths(p.pagesFn("/specs/*.md")); !reflect.DeepEqual(got, []string{"specs/a.md", "specs/b.md"}) {
		t.Errorf("a leading / is stripped: %v", got)
	}
	if got := p.pagesFn("../*.md"); len(got) != 0 {
		t.Errorf(".. matches nothing: %v", got)
	}
	if got := p.pagesFn("SPECS/*.md"); len(got) != 0 {
		t.Errorf("paths are case-sensitive: %v", got)
	}
	var bad, hidden plugins.PageInfo
	for _, pg := range all {
		switch pg.Path {
		case "bad.md":
			bad = pg
		case "hidden.md":
			hidden = pg
		}
	}
	if bad.Frontmatter == nil || len(bad.Frontmatter) != 0 {
		t.Errorf("frontmatter that does not parse gives an empty map, got %#v", bad.Frontmatter)
	}
	if hidden.Title != "Hidden" {
		t.Errorf("hidden page: %+v", hidden)
	}

	// every call gets fresh copies: changing one changes nothing
	first := p.pagesFn("specs/a.md")
	first[0].Frontmatter["status"] = "mutated"
	first[0].Frontmatter["owners"].([]any)[0] = "mutated"
	first[0].Frontmatter["new"] = true
	again := p.pagesFn("specs/a.md")
	if again[0].Frontmatter["status"] != "done" || again[0].Frontmatter["owners"].([]any)[0] != "x" || again[0].Frontmatter["new"] != nil {
		t.Errorf("a plugin changed another call's data: %v", again[0].Frontmatter)
	}
}

func TestPagesLimits(t *testing.T) {
	files := map[string]string{"board.md": "# Board\n\n:::pq\n**\n:::\n", "bad.md": "# Bad\n\n:::pq\n" + strings.Repeat("a", 201) + "\n:::\n"}
	for i := 0; i < plugins.MaxPages+100; i++ {
		files[fmt.Sprintf("p/%05d.md", i)] = "# P\n"
	}
	p := newPQ("pq")
	s, _, _ := pqOpen(t, files, "limits:\n  files: 6000\n", false, p)
	if _, err := s.Page("board.md"); err != nil {
		t.Fatal(err)
	}
	if len(p.last) != plugins.MaxPages {
		t.Fatalf("the list stops at %d pages, got %d", plugins.MaxPages, len(p.last))
	}
	if p.last[0].Path != "bad.md" || p.last[1].Path != "board.md" || p.last[2].Path != "p/00000.md" {
		t.Errorf("the first pages in path order: %v", paths(p.last[:3]))
	}
	// an over-long glob gives nil and a warning on the page
	page, err := s.Page("bad.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.last) != 0 {
		t.Errorf("an over-long glob gives nil, got %d pages", len(p.last))
	}
	found := false
	for _, w := range page.Warnings {
		found = found || strings.HasPrefix(w, `plugin "pq": `)
	}
	if !found {
		t.Errorf("no plugin warning for the bad glob: %q", page.Warnings)
	}
	if got := p.pagesFn("a\x00b"); got != nil {
		t.Errorf("a glob with a NUL gives nil, got %v", got)
	}
}

func TestPagesReadsNothing(t *testing.T) {
	p := newPQ("pq")
	s, _, dir := pqOpen(t, specFolder(), "", false, p)
	if _, err := s.Page("board.md"); err != nil {
		t.Fatal(err)
	}
	// Change the folder behind the session's back (no watcher runs): what Pages answers comes from the index
	// and the frontmatter it already holds, so it shows none of it and reads no page.
	for _, rel := range []string{"specs/b.md", "specs/deep/c.md"} {
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(rel))); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "specs", "a.md"), []byte("# Changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "specs", "a.md"), 0); err == nil {
		defer os.Chmod(filepath.Join(dir, "specs", "a.md"), 0o644)
	}
	got := p.pagesFn("specs/**")
	if !reflect.DeepEqual(paths(got), []string{"specs/a.md", "specs/b.md", "specs/deep/c.md"}) {
		t.Fatalf("Pages read the disk: %v", paths(got))
	}
	if got[0].Title != "Alpha" || got[0].Frontmatter["status"] != "done" {
		t.Errorf("Pages read the page again: %+v", got[0])
	}
}

func TestCheckPageRuns(t *testing.T) {
	p := newPQ("pq")
	files := map[string]string{
		"a.md":       "---\nk: 1\n---\n# A\n\ntext\n",
		"b.md":       "# B\n",
		"off.md":     "---\nplugins:\n  pq: false\n---\n# Off\n",
		"data/x.txt": "hello",
		".zenmd.yml": "plugins:\n  pq: { tag: custom }\n",
	}
	dir := sessiontest.Tree(t, files)
	rep, err := CheckFolder(SiteEnv{GlobalPath: filepath.Join(t.TempDir(), "config.yml"), Registry: pqReg(t, p), Runtime: stubAssets()}, CheckOptions{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Pages != 3 {
		t.Fatalf("pages %d", rep.Pages)
	}
	if p.calls("a.md") != 1 || p.calls("b.md") != 1 {
		t.Errorf("CheckPage runs once per page: a %d b %d", p.calls("a.md"), p.calls("b.md"))
	}
	if p.calls("off.md") != 0 {
		t.Errorf("a page that turned the plugin off is not checked")
	}
	c := p.ctxs["a.md"]
	if c.Path != "a.md" || c.Config["tag"] != "custom" {
		t.Errorf("Path and Config: %q %v", c.Path, c.Config)
	}
	if c.Pages == nil || c.PageTitle == nil || c.ReadFile == nil {
		t.Fatalf("Pages, PageTitle and ReadFile are set: %v %v %v", c.Pages != nil, c.PageTitle != nil, c.ReadFile != nil)
	}
	if got := paths(c.Pages("")); !reflect.DeepEqual(got, []string{"a.md", "b.md", "off.md"}) {
		t.Errorf("Pages in CheckPage: %v", got)
	}
	if title, ok := c.PageTitle("b.md"); !ok || title != "B" {
		t.Errorf("PageTitle: %q %v", title, ok)
	}
	if b, err := c.ReadFile("data/x.txt"); err != nil || string(b) != "hello" {
		t.Errorf("ReadFile: %q %v", b, err)
	}
	if p.fms["a.md"]["k"] != 1 || !strings.Contains(p.srcs["a.md"], "# A") {
		t.Errorf("frontmatter %v src %q", p.fms["a.md"], p.srcs["a.md"])
	}
}

func TestCheckPageProblems(t *testing.T) {
	p := newPQ("pq")
	p.check = func(path string) []plugins.Problem {
		switch path {
		case "a.md":
			return []plugins.Problem{
				{Line: 3, Severity: "error", Message: "boom\x07 and\nmore"},
				{Line: 0, Severity: "weird", Message: "whole page"},
				{Line: 2, Severity: "suggestion", Message: strings.Repeat("é", 300)},
			}
		case "many.md":
			var out []plugins.Problem
			for i := 0; i < 80; i++ {
				out = append(out, plugins.Problem{Line: i + 1, Severity: "warning", Message: fmt.Sprint("n", i)})
			}
			return out
		}
		return nil
	}
	files := map[string]string{"a.md": "# A\n\nx\n", "many.md": "# M\n", "ok.md": "# Ok\n"}
	s, _, _ := pqOpen(t, files, "", false, p)

	pg, err := s.Page("a.md")
	if err != nil {
		t.Fatal(err)
	}
	var got []StructureProblem
	for _, sp := range pg.Structure {
		if strings.HasPrefix(sp.Message, `plugin "pq": `) {
			got = append(got, sp)
		}
	}
	if len(got) != 3 {
		t.Fatalf("Problems › Structure has %d plugin problems: %+v", len(got), pg.Structure)
	}
	if got[0].Line != 3 || got[0].Severity != "error" || got[0].Message != `plugin "pq": boom andmore` {
		t.Errorf("first: %+v", got[0])
	}
	if strings.ContainsAny(got[0].Message, "\x07") {
		t.Errorf("control characters stay out: %q", got[0].Message)
	}
	if got[1].Line != 0 || got[1].Severity != "warning" {
		t.Errorf("line 0 is the whole page and an unknown severity counts as warning: %+v", got[1])
	}
	if n := len([]rune(strings.TrimPrefix(got[2].Message, `plugin "pq": `))); n != 200 {
		t.Errorf("a message is cut to 200 characters, got %d", n)
	}
	if got[2].Severity != "suggestion" || got[2].Plugin != "pq" {
		t.Errorf("third: %+v", got[2])
	}

	pg, _ = s.Page("many.md")
	n := 0
	for _, sp := range pg.Structure {
		if strings.HasPrefix(sp.Message, `plugin "pq": `) {
			n++
		}
	}
	if n != 50 {
		t.Errorf("at most 50 problems per plugin per page, got %d", n)
	}
	pg, _ = s.Page("ok.md")
	for _, sp := range pg.Structure {
		t.Errorf("clean page has %+v", sp)
	}

	// check.structure: false, in the config and as the command-line flag, never calls the hook
	off := newPQ("pq")
	off.check = p.check
	s2, _, _ := pqOpen(t, map[string]string{"a.md": "# A\n", ".zenmd.yml": "check:\n  structure: false\n"}, "", false, off)
	pg, _ = s2.Page("a.md")
	if len(pg.Structure) != 0 || off.total() != 0 {
		t.Errorf("check.structure: false: %v, %d calls", pg.Structure, off.total())
	}
	flag := newPQ("pq")
	flag.check = p.check
	dir := sessiontest.Tree(t, files)
	rep, err := CheckFolder(SiteEnv{GlobalPath: filepath.Join(t.TempDir(), "config.yml"), Registry: pqReg(t, flag), Runtime: stubAssets()}, CheckOptions{Dir: dir, NoStructure: true})
	if err != nil || len(rep.Results) != 0 || flag.total() != 0 {
		t.Errorf("--no-structure: %+v %v, %d calls", rep.Results, err, flag.total())
	}
	on := newPQ("pq")
	on.check = p.check
	rep, err = CheckFolder(SiteEnv{GlobalPath: filepath.Join(t.TempDir(), "config.yml"), Registry: pqReg(t, on), Runtime: stubAssets()}, CheckOptions{Dir: dir})
	if err != nil || len(rep.Results) != 2 {
		t.Fatalf("CheckFolder: %+v %v", rep.Results, err)
	}
}

func TestCheckPagePanic(t *testing.T) {
	bad, good := newPQ("pq"), newPQ("qq")
	bad.check = func(path string) []plugins.Problem {
		if path == "a.md" {
			panic("kaboom")
		}
		return []plugins.Problem{{Severity: "warning", Message: "fine"}}
	}
	good.check = func(path string) []plugins.Problem {
		return []plugins.Problem{{Line: 1, Severity: "suggestion", Message: "from qq"}}
	}
	dir := sessiontest.Tree(t, map[string]string{"a.md": "# A\n", "b.md": "# B\n"})
	rep, err := CheckFolder(SiteEnv{GlobalPath: filepath.Join(t.TempDir(), "config.yml"), Registry: pqReg(t, bad, good), Runtime: stubAssets()}, CheckOptions{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	msgs := map[string][]string{}
	sev := map[string]string{}
	for _, r := range rep.Results {
		for _, sp := range r.Problems {
			msgs[r.Path] = append(msgs[r.Path], sp.Message)
			sev[sp.Message] = sp.Severity
		}
	}
	if n := strings.Count(strings.Join(msgs["a.md"], "|"), `plugin "pq": check failed`); n != 1 {
		t.Errorf("one error for the panic, got %d: %v", n, msgs["a.md"])
	}
	if sev[`plugin "pq": check failed`] != "error" {
		t.Errorf("the panic is an error: %v", sev)
	}
	if !strings.Contains(strings.Join(msgs["a.md"], "|"), `plugin "qq": from qq`) || !strings.Contains(strings.Join(msgs["b.md"], "|"), `plugin "pq": fine`) {
		t.Errorf("the other plugin and page still run: %v", msgs)
	}
}

// waitChanged waits for page:changed events and returns the paths that came, by whether they were Dependent.
func waitChanged(t *testing.T, ev *sessiontest.Sink, want ...string) map[string]bool {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		got := map[string]bool{}
		for _, e := range ev.All() {
			if pc, ok := e.Data.(PageChanged); ok && e.Name == EventPageChanged {
				got[pc.Path] = pc.Dependent
			}
		}
		ok := true
		for _, w := range want {
			_, has := got[w]
			ok = ok && has
		}
		if ok || time.Now().After(deadline) {
			if !ok {
				t.Fatalf("want page:changed for %v, got %v", want, got)
			}
			return got
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestPagesRerender(t *testing.T) {
	p := newPQ("pq")
	files := map[string]string{
		"board.md":   ":::pq\n**\n:::\n",
		"board2.md":  ":::pq\nspecs/*.md\n:::\n",
		"plain.md":   "# Plain\n",
		"specs/a.md": "---\nstatus: draft\n---\n# A\n",
	}
	s, ev, dir := pqOpen(t, files, "", true, p)
	for _, pg := range []string{"board.md", "board2.md", "plain.md"} { // plain.md is the open page, and does not use Pages
		if _, err := s.Page(pg); err != nil {
			t.Fatal(err)
		}
	}
	write := func(rel, body string) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	notPlain := func(got map[string]bool) {
		t.Helper()
		if _, ok := got["plain.md"]; ok {
			t.Errorf("a page that did not use Pages is untouched: %v", got)
		}
	}

	// another page's frontmatter changes: the pages that used Pages are shown again
	ev.Reset()
	write("specs/a.md", "---\nstatus: done\n---\n# A\n")
	got := waitChanged(t, ev, "specs/a.md", "board.md", "board2.md")
	notPlain(got)
	if !got["board.md"] || !got["board2.md"] {
		t.Errorf("the others are dependent: the file did not change, what the page shows did: %v", got)
	}
	if got["specs/a.md"] {
		t.Errorf("the changed page is not dependent: %v", got)
	}

	// a body-only change touches nobody else
	ev.Reset()
	write("specs/a.md", "---\nstatus: done\n---\n# A\n\nmore text\n")
	waitChanged(t, ev, "specs/a.md")
	time.Sleep(300 * time.Millisecond)
	for _, e := range ev.All() {
		if pc, ok := e.Data.(PageChanged); ok && (pc.Path == "board.md" || pc.Path == "board2.md") {
			t.Errorf("a change that leaves every frontmatter alone re-rendered %s", pc.Path)
		}
	}

	// a page is added, then removed
	ev.Reset()
	write("specs/new.md", "# New\n")
	notPlain(waitChanged(t, ev, "specs/new.md", "board.md", "board2.md"))
	ev.Reset()
	if err := os.Remove(filepath.Join(dir, "specs", "new.md")); err != nil {
		t.Fatal(err)
	}
	notPlain(waitChanged(t, ev, "board.md", "board2.md"))
}

func TestPagesInExport(t *testing.T) {
	p := newPQ("pq")
	dir := sessiontest.Tree(t, map[string]string{
		"README.md":  "# Home\n",
		"board.md":   "# Board\n\n:::pq\n**\n:::\n",
		"specs/a.md": "# Alpha spec\n",
		"specs/b.md": "---\ntitle: Bravo spec\n---\ntext\n",
	})
	cfg := t.TempDir()
	r := runBuild(t, dir, cfg, SiteOptions{}, func(e *SiteEnv) { e.Registry = pqReg(t, p) })
	if r.err != nil {
		t.Fatal(r.err, r.stderr)
	}
	html := r.read(t, "board.html")
	for _, want := range []string{"<li>Home</li>", "<li>Board</li>", "<li>Alpha spec</li>", "<li>Bravo spec</li>"} {
		if !strings.Contains(html, want) {
			t.Errorf("the exported board lacks %s\n%s", want, html)
		}
	}
}
