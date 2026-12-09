package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/builtins/plugins/lini"
	"github.com/zenmark-org/zenmd/engine/lint"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

// checkSession opens dir with the built-in plugins and a settings folder of its own (global is config.yml's text).
func checkSession(t *testing.T, dir, global string, readOnly bool) (*Session, *sink, string) {
	t.Helper()
	cfg := t.TempDir()
	if global != "" {
		if err := os.WriteFile(filepath.Join(cfg, "config.yml"), []byte(global), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ev := &sink{}
	s := New(Options{
		GlobalPath: filepath.Join(cfg, "config.yml"), Registry: builtins.Plugins(), Dialects: builtins.Dialects(),
		Events: ev, Runtime: stubAssets(), ReadOnly: readOnly,
	})
	t.Cleanup(s.Close)
	if err := s.Open(dir); err != nil {
		t.Fatal(err)
	}
	return s, ev, filepath.Join(cfg, "config.yml")
}

func TestSpellingOffRunsNoLinter(t *testing.T) {
	f := &fakeLinter{alerts: []lint.Alert{{Line: 1, Col: 1, EndCol: 2, Severity: "warning", Match: "x"}}}
	withLinter(t, f)
	off := tree(t, map[string]string{"README.md": "# Home\n\nTeh text.\n", ".zenmd.yml": "check:\n  spelling: false\n"})
	s, _, _ := checkSession(t, off, "", false)
	if r, err := s.Lint("README.md", ""); err != nil || r.Available || len(r.Alerts) != 0 {
		t.Fatalf("spelling off: %+v %v", r, err)
	}
	if r, _ := s.Lint("README.md", "# Home\n\nunsaved\n"); r.Available {
		t.Fatalf("spelling off, unsaved: %+v", r)
	}
	if n := len(f.all()); n != 0 {
		t.Fatalf("the linter ran %d times while spelling is off", n)
	}
	// the global file turns it off too, and the folder can turn it back on
	on := tree(t, map[string]string{"README.md": "# Home\n", ".zenmd.yml": "check:\n  spelling: true\n"})
	s2, _, _ := checkSession(t, on, "check:\n  spelling: false\n", false)
	if r, err := s2.Lint("README.md", ""); err != nil || !r.Available || len(r.Alerts) != 1 {
		t.Fatalf("folder on over global off: %+v %v", r, err)
	}
	// plugins.lint: false is still spelling off, and check.spelling wins
	old := tree(t, map[string]string{"README.md": "# Home\n", ".zenmd.yml": "plugins:\n  lint: false\n"})
	s3, _, _ := checkSession(t, old, "", false)
	if r, _ := s3.Lint("README.md", ""); r.Available {
		t.Fatalf("plugins.lint: false: %+v", r)
	}
	both := tree(t, map[string]string{"README.md": "# Home\n", ".zenmd.yml": "plugins:\n  lint: false\ncheck:\n  spelling: true\n"})
	s4, _, _ := checkSession(t, both, "", false)
	if r, _ := s4.Lint("README.md", ""); !r.Available {
		t.Fatalf("check.spelling wins: %+v", r)
	}
	// a page's frontmatter still switches it off, with the check on
	page := tree(t, map[string]string{"off.md": "---\nplugins:\n  lint: false\n---\n# Off\n", "on.md": "# On\n"})
	s5, _, _ := checkSession(t, page, "", false)
	if r, _ := s5.Lint("off.md", ""); r.Available {
		t.Fatalf("frontmatter off: %+v", r)
	}
	if r, _ := s5.Lint("on.md", ""); !r.Available {
		t.Fatalf("on: %+v", r)
	}
}

func TestStructureOff(t *testing.T) {
	files := map[string]string{
		".zen/templates/guide.yml": guideTpl,
		"guides/a.md":              "# A\n\ntext\n",
	}
	withTpl := func(cfg string) string {
		m := map[string]string{".zenmd.yml": "templates:\n  \"guides/**\": guide\n" + cfg}
		for k, v := range files {
			m[k] = v
		}
		return tree(t, m)
	}
	s, _, _ := checkSession(t, withTpl(""), "", false)
	if p, err := s.Page("guides/a.md"); err != nil || len(p.Structure) == 0 {
		t.Fatalf("on: %+v %v", p.Structure, err)
	}
	dir := withTpl("check:\n  structure: false\n")
	s2, _, _ := checkSession(t, dir, "", false)
	if p, err := s2.Page("guides/a.md"); err != nil || len(p.Structure) != 0 {
		t.Fatalf("off: %+v %v", p.Structure, err)
	}
	// zenmd check lists nothing for it
	env := SiteEnv{GlobalPath: t.TempDir() + "/config.yml", Registry: plugins.NewRegistry()}
	rep, err := CheckFolder(env, CheckOptions{Dir: dir})
	if err != nil || len(rep.Results) != 0 {
		t.Fatalf("check.structure: false: %+v %v", rep.Results, err)
	}
	// the flag does the same for a folder that leaves it on
	rep, err = CheckFolder(env, CheckOptions{Dir: withTpl(""), NoStructure: true})
	if err != nil || len(rep.Results) != 0 {
		t.Fatalf("NoStructure: %+v %v", rep.Results, err)
	}
	if rep, _ = CheckFolder(env, CheckOptions{Dir: withTpl("")}); len(rep.Results) == 0 {
		t.Fatal("on: no problems")
	}
}

func TestLiniCheckOff(t *testing.T) {
	var calls atomic.Int32
	lini.SetCheck(func(_ context.Context, src string) ([]lini.Diagnostic, error) {
		calls.Add(1)
		return []lini.Diagnostic{{Code: "P001", Severity: "error", Message: "expected '{'", Line: 3, Col: 7}}, nil
	})
	t.Cleanup(func() { lini.SetCheck(nil) })
	page := "# Page\n\n```lini\n|box| \"A\"\n```\n"
	hasLini := func(p Page) bool {
		for _, w := range p.Warnings {
			if strings.Contains(w, "expected '{'") {
				return true
			}
		}
		return false
	}
	s, _, _ := checkSession(t, tree(t, map[string]string{"page.md": page}), "", false)
	if p, err := s.Page("page.md"); err != nil || !hasLini(p) {
		t.Fatalf("on: %v %v", p.Warnings, err)
	}
	calls.Store(0)
	s2, _, _ := checkSession(t, tree(t, map[string]string{"page.md": page, ".zenmd.yml": "check:\n  lini: false\n"}), "", false)
	if p, err := s2.Page("page.md"); err != nil || hasLini(p) {
		t.Fatalf("off: %v %v", p.Warnings, err)
	}
	if n := calls.Load(); n != 0 {
		t.Errorf("the lini tool ran %d times while the check is off", n)
	}
	// the flag
	env := SiteEnv{GlobalPath: t.TempDir() + "/config.yml", Registry: builtins.Plugins()}
	dir := tree(t, map[string]string{"page.md": page})
	rep, err := CheckFolder(env, CheckOptions{Dir: dir})
	if err != nil || len(rep.Results) == 0 {
		t.Fatalf("on: %+v %v", rep, err)
	}
	calls.Store(0)
	rep, err = CheckFolder(env, CheckOptions{Dir: dir, NoLini: true})
	if err != nil || len(rep.Results) != 0 || calls.Load() != 0 {
		t.Fatalf("NoLini: %+v %v, %d calls", rep.Results, err, calls.Load())
	}
}

func TestBuildWarningsFollowChecks(t *testing.T) {
	files := map[string]string{"index.md": "# Home\n\n[gone](missing.md)\n"}
	r := runBuild(t, tree(t, files), t.TempDir(), SiteOptions{Portable: true})
	if r.err != nil || !strings.Contains(r.stderr, "missing.md") {
		t.Fatalf("on: %v\n%s", r.err, r.stderr)
	}
	files[".zenmd.yml"] = "check:\n  links: false\n"
	r = runBuild(t, tree(t, files), t.TempDir(), SiteOptions{Portable: true})
	if r.err != nil || strings.Contains(r.stderr, "missing.md") {
		t.Fatalf("off: %v\n%s", r.err, r.stderr)
	}
}

func TestChecksList(t *testing.T) {
	restore := SetLinter(nil)
	defer restore()
	dir := tree(t, map[string]string{"README.md": "# Home\n", ".zenmd.yml": "check:\n  links: false\n  structure: true\n"})
	s, _, _ := checkSession(t, dir, "check:\n  structure: false\n  lini: false\n", false)
	got := map[string]CheckInfo{}
	var order []string
	for _, c := range s.Checks() {
		got[c.ID] = c
		order = append(order, c.ID)
		if c.Name == "" || c.Summary == "" {
			t.Errorf("%s has no name or summary", c.ID)
		}
	}
	if _, ok := got["spelling"]; ok {
		t.Error("no spelling without the vale add-on's linter")
	}
	if strings.Join(order, ",") != "structure,links" && strings.Join(order, ",") != "structure,links,lini" {
		t.Errorf("order: %v", order)
	}
	st := got["structure"]
	if st.Global == nil || *st.Global || st.Folder == nil || !*st.Folder || !st.On {
		t.Errorf("structure: %+v", st)
	}
	ln := got["links"]
	if ln.Global != nil || ln.Folder == nil || *ln.Folder || ln.On {
		t.Errorf("links: %+v", ln)
	}
	// with a linter the build has spelling, first
	SetLinter(func() TextLinter { return &fakeLinter{} })
	if c := s.Checks(); len(c) == 0 || c[0].ID != "spelling" || !c[0].On || c[0].Global != nil || c[0].Folder != nil {
		t.Errorf("with vale: %+v", c)
	}
}

func TestSetCheckKeepsComments(t *testing.T) {
	dir := tree(t, map[string]string{"README.md": "# Home\n", ".zenmd.yml": "# mine\nversion: 1\ncheck:\n  # links\n  links: true # why\n"})
	s, _, global := checkSession(t, dir, "# global\ntheme: dark\n", false)
	if err := s.SetCheck("links", "workspace", false); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, ".zenmd.yml"))
	if string(b) != "# mine\nversion: 1\ncheck:\n  # links\n  links: false # why\n" {
		t.Errorf(".zenmd.yml:\n%s", b)
	}
	if err := s.SetCheck("structure", "global", false); err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(global)
	if string(b) != "# global\ntheme: dark\ncheck:\n  structure: false\n" {
		t.Errorf("config.yml:\n%s", b)
	}
	for _, c := range s.Checks() {
		switch c.ID {
		case "links":
			if c.On || c.Folder == nil || *c.Folder {
				t.Errorf("links: %+v", c)
			}
		case "structure":
			if c.On || c.Global == nil || *c.Global {
				t.Errorf("structure: %+v", c)
			}
		}
	}
	// the same value again changes nothing
	before, _ := os.ReadFile(global)
	if err := s.SetCheck("structure", "global", false); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(global); string(after) != string(before) {
		t.Errorf("a second SetCheck changed the file:\n%s", after)
	}
	// errors
	if err := s.SetCheck("nope", "global", false); err == nil {
		t.Error("an unknown check")
	}
	if err := s.SetCheck("links", "both", false); err == nil {
		t.Error("an unknown file")
	}
	if err := s.SetCheck("spelling", "global", false); err == nil {
		t.Error("spelling is not in a build without the add-on")
	}
	// a folder without .zenmd.yml gets one
	dir2 := tree(t, map[string]string{"README.md": "# Home\n"})
	s2, _, _ := checkSession(t, dir2, "", false)
	if err := s2.SetCheck("links", "workspace", false); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir2, ".zenmd.yml")); string(b) != "check:\n  links: false\n" {
		t.Errorf("created:\n%s", b)
	}
	// a file the writer cannot edit is refused and left alone
	dir3 := tree(t, map[string]string{"README.md": "# Home\n", ".zenmd.yml": "check: &a\n  links: true\n"})
	s3, _, _ := checkSession(t, dir3, "", false)
	if err := s3.SetCheck("links", "workspace", false); err == nil {
		t.Error("an alias was edited")
	}
	if b, _ := os.ReadFile(filepath.Join(dir3, ".zenmd.yml")); string(b) != "check: &a\n  links: true\n" {
		t.Errorf("changed:\n%s", b)
	}
}

func TestSetCheckReadOnly(t *testing.T) {
	dir := tree(t, map[string]string{"README.md": "# Home\n"})
	s, _, _ := checkSession(t, dir, "", true)
	before := snapshot(t, dir)
	if err := s.SetCheck("links", "workspace", false); !errors.Is(err, ErrReadOnly) {
		t.Errorf("SetCheck: %v", err)
	}
	if err := s.SetCheck("links", "global", false); !errors.Is(err, ErrReadOnly) {
		t.Errorf("SetCheck global: %v", err)
	}
	if after := snapshot(t, dir); len(after) != len(before) {
		t.Errorf("the folder changed: %v", after)
	}
	if _, err := os.Stat(filepath.Join(dir, ".zenmd.yml")); err == nil {
		t.Error(".zenmd.yml was written")
	}
}

func TestSetCheckSingleFileAndNoFolder(t *testing.T) {
	dir := tree(t, map[string]string{"one.md": "# One\n"})
	s := New(Options{Registry: builtins.Plugins(), Events: &sink{}, Runtime: stubAssets(), GlobalPath: filepath.Join(t.TempDir(), "config.yml")})
	t.Cleanup(s.Close)
	if err := s.SetCheck("links", "workspace", false); err == nil {
		t.Error("no folder is open")
	}
	if err := s.OpenFile(filepath.Join(dir, "one.md")); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCheck("links", "workspace", false); !errors.Is(err, ErrFolderOnly) {
		t.Errorf("a single file: %v", err)
	}
	if err := s.SetCheck("links", "global", false); err != nil {
		t.Errorf("global in a single-file window: %v", err)
	}
	for _, c := range s.Checks() {
		if c.Folder != nil {
			t.Errorf("%s has a folder value in a single-file window", c.ID)
		}
	}
}

func TestSetCheckRerenders(t *testing.T) {
	dir := tree(t, map[string]string{"index.md": "# Home\n\n[gone](missing.md)\n"})
	s, ev, _ := checkSession(t, dir, "", false)
	p, err := s.Page("index.md")
	if err != nil || len(p.Warnings) == 0 {
		t.Fatalf("on: %v %v", p.Warnings, err)
	}
	ev.reset()
	if err := s.SetCheck("links", "workspace", false); err != nil {
		t.Fatal(err)
	}
	changed := false
	for _, e := range ev.all() {
		changed = changed || e.Name == EventPageChanged
	}
	if !changed {
		t.Errorf("no page-changed event: %+v", ev.all())
	}
	if p, _ = s.Page("index.md"); len(p.Warnings) != 0 {
		t.Errorf("still warns: %v", p.Warnings)
	}
}

// A page with example: true is a suggestion in Problems and in zenmd check, whatever check.structure says.
func TestExamplePageProblem(t *testing.T) {
	files := map[string]string{
		"a.md": "---\nexample: true\n---\n# A\n\ntext\n",
		"b.md": "---\nexample: false\n---\n# B\n",
		"c.md": "# C\n",
	}
	s, _, _ := checkSession(t, tree(t, files), "", false)
	p, err := s.Page("a.md")
	if err != nil {
		t.Fatal(err)
	}
	var found []StructureProblem
	for _, sp := range p.Structure {
		if sp.Rule == "example" {
			found = append(found, sp)
		}
	}
	if len(found) != 1 || found[0].Severity != "suggestion" || found[0].Line != 1 || !strings.Contains(found[0].Message, "an example page: replace it or delete it") {
		t.Fatalf("a.md: %+v", p.Structure)
	}
	for _, name := range []string{"b.md", "c.md"} {
		if p, _ := s.Page(name); len(p.Structure) != 0 {
			t.Errorf("%s: %+v", name, p.Structure)
		}
	}
	env := SiteEnv{GlobalPath: t.TempDir() + "/config.yml", Registry: plugins.NewRegistry()}
	rep, err := CheckFolder(env, CheckOptions{Dir: tree(t, files)})
	if err != nil || len(rep.Results) != 1 || rep.Results[0].Path != "a.md" {
		t.Fatalf("check: %+v %v", rep.Results, err)
	}
}

// The example suggestion follows the structure switch: check.structure: false and --no-structure silence it.
func TestExamplePageProblemStructureOff(t *testing.T) {
	files := map[string]string{"a.md": "---\nexample: true\n---\n# A\n"}
	off := map[string]string{"a.md": files["a.md"], ".zenmd.yml": "check:\n  structure: false\n"}
	s, _, _ := checkSession(t, tree(t, off), "", false)
	if p, _ := s.Page("a.md"); len(p.Structure) != 0 {
		t.Errorf("check.structure: false: %+v", p.Structure)
	}
	env := SiteEnv{GlobalPath: t.TempDir() + "/config.yml", Registry: plugins.NewRegistry()}
	if rep, err := CheckFolder(env, CheckOptions{Dir: tree(t, off)}); err != nil || len(rep.Results) != 0 {
		t.Errorf("config off: %+v %v", rep.Results, err)
	}
	if rep, err := CheckFolder(env, CheckOptions{Dir: tree(t, files), NoStructure: true}); err != nil || len(rep.Results) != 0 {
		t.Errorf("NoStructure: %+v %v", rep.Results, err)
	}
	if rep, err := CheckFolder(env, CheckOptions{Dir: tree(t, files)}); err != nil || len(rep.Results) != 1 {
		t.Errorf("on: %+v %v", rep.Results, err)
	}
}
