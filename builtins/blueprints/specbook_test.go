package blueprints_test

// Tests for the specbook blueprint (builtins/blueprints/specbook). It is loaded from its
// folder, not through IDs: registering it (embed line and IDs) is the lead's integration step.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/builtins/pagetemplates"
	"github.com/zenmark-org/zenmd/engine/session"
	enginetemplates "github.com/zenmark-org/zenmd/engine/sitetemplates"
)

// specbookTemplate loads specbook/ as a built-in blueprint.
func specbookTemplate(t *testing.T) enginetemplates.Template {
	t.Helper()
	parent := t.TempDir()
	if err := os.CopyFS(filepath.Join(parent, "specbook"), os.DirFS("specbook")); err != nil {
		t.Fatalf("no specbook folder: %v", err)
	}
	list, _ := enginetemplates.Builtins(os.DirFS(parent))
	if len(list) != 1 {
		t.Fatalf("%d blueprints", len(list))
	}
	tp := list[0]
	if tp.Err != "" {
		t.Fatalf("specbook is invalid: %s", tp.Err)
	}
	tp.PageSource = pagetemplates.FS
	return tp
}

func freshSpecbook(t *testing.T, title, owner string) string {
	t.Helper()
	target := filepath.Join(t.TempDir(), "Plans")
	vals := map[string]string{"title": title, "author": owner}
	if _, err := enginetemplates.Create(specbookTemplate(t), target, vals); err != nil {
		t.Fatal(err)
	}
	return target
}

// frontmatter returns the parsed frontmatter of a page.
func frontmatter(t *testing.T, src string) map[string]any {
	t.Helper()
	m := frontRE.FindStringSubmatch(src)
	if m == nil {
		t.Fatalf("no frontmatter:\n%s", src)
	}
	var fm map[string]any
	if err := yaml.Unmarshal([]byte(m[1]), &fm); err != nil {
		t.Fatalf("frontmatter: %v\n%s", err, m[1])
	}
	return fm
}

func TestSpecbookManifest(t *testing.T) {
	tp := specbookTemplate(t)
	if tp.ID != "specbook" || tp.Name != "Spec book" || tp.Order != 40 {
		t.Errorf("id %q name %q order %d", tp.ID, tp.Name, tp.Order)
	}
	if want := "Specs for planned work: a status board, waves, rules for agents and a spec template"; tp.Description != want {
		t.Errorf("description %q", tp.Description)
	}
	if got := strings.Join(tp.Requires.Layouts, ","); got != "landing,spec,docs" {
		t.Errorf("layouts %s", got)
	}
	if got := strings.Join(tp.Requires.Plugins, ","); got != "specs" {
		t.Errorf("plugins %s", got)
	}
	var keys []string
	for _, a := range tp.Ask {
		keys = append(keys, a.Key)
	}
	if strings.Join(keys, ",") != "title,author" {
		t.Errorf("asks %v", keys)
	}
	if tp.Ask[0].Default != "{{folder}}" || tp.Ask[1].Default != "{{user}}" {
		t.Errorf("defaults %q %q", tp.Ask[0].Default, tp.Ask[1].Default)
	}
}

func TestSpecbookFiles(t *testing.T) {
	root := freshSpecbook(t, "Acme plans", "Ana")
	for _, f := range []string{"index.md", "rules.md", "specs/example/hello/spec.md", ".zenmd.yml"} {
		if !exists(root, f) {
			t.Errorf("%s is missing", f)
		}
	}
	index := readFile(t, root, "index.md")
	if !strings.Contains(index, "# Acme plans") || !strings.Contains(index, "Ana") {
		t.Errorf("placeholders not filled in:\n%s", index)
	}
	if strings.Contains(index, "{{") {
		t.Errorf("a placeholder is left:\n%s", index)
	}
	if fm := frontmatter(t, index); fm["layout"] != "landing" {
		t.Errorf("index layout %v", fm["layout"])
	}
	if !strings.Contains(index, ":::spec-board\n") || !strings.Contains(index, ":::spec-board{by=wave}") {
		t.Errorf("the home has no two boards:\n%s", index)
	}
	if !strings.Contains(index, "(rules.md)") {
		t.Error("the home does not link the rules")
	}
	if strings.Contains(index, "plan-work-with-specs") == false {
		t.Error("the home does not link the how-to on writing a spec")
	}
	rules := readFile(t, root, "rules.md")
	if fm := frontmatter(t, rules); fm["layout"] != "docs" {
		t.Errorf("rules layout %v", fm["layout"])
	}
	for _, want := range []string{"worktree", "tests first", "dependenc", "push", "merge", "wave"} {
		if !strings.Contains(strings.ToLower(rules), want) {
			t.Errorf("rules do not mention %q", want)
		}
	}
	if strings.Contains(rules, "zenmd") || strings.Contains(rules, "{{") {
		t.Error("the rules are for any project: no zenmd, no placeholders")
	}
	spec := readFile(t, root, "specs/example/hello/spec.md")
	fm := frontmatter(t, spec)
	if fm["layout"] != "spec" || fm["status"] != "specified" || fm["wave"] != 1 {
		t.Errorf("example frontmatter %v", fm)
	}
	for _, k := range []string{"depends-on", "owns"} {
		if _, ok := fm[k].([]any); !ok {
			t.Errorf("example %s is not a list: %v", k, fm[k])
		}
	}
	cfg := readFile(t, root, ".zenmd.yml")
	var c struct {
		Layouts   map[string]string
		Templates map[string]string
		Plugins   map[string]map[string]any
	}
	if err := yaml.Unmarshal([]byte(cfg), &c); err != nil {
		t.Fatal(err)
	}
	if c.Layouts["index.md"] != "landing" || c.Layouts["specs/**/spec.md"] != "spec" || c.Templates["specs/**"] != "spec" || c.Plugins["specs"]["root"] != "specs" {
		t.Errorf(".zenmd.yml: %+v", c)
	}
	// The H1 is the title: no page has both an H1 and a title: key.
	for _, f := range []string{"index.md", "rules.md", "specs/example/hello/spec.md"} {
		if _, ok := frontmatter(t, readFile(t, root, f))["title"]; ok {
			t.Errorf("%s has a title: key and an H1", f)
		}
	}
}

// A title with quotes and angle brackets must not break the YAML or add markup: it is written
// only as markdown text, never into frontmatter or .zenmd.yml.
func TestSpecbookEscapes(t *testing.T) {
	title := `Q "A" <script>x</script>`
	root := freshSpecbook(t, title, `Bo "B" <i>`)
	for _, f := range []string{"index.md", "rules.md", "specs/example/hello/spec.md"} {
		frontmatter(t, readFile(t, root, f))
	}
	var cfg map[string]any
	if err := yaml.Unmarshal([]byte(readFile(t, root, ".zenmd.yml")), &cfg); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"rules.md", "specs/example/hello/spec.md", ".zenmd.yml"} {
		if strings.Contains(readFile(t, root, f), "script") {
			t.Errorf("%s carries the title", f)
		}
	}
	m := frontRE.FindStringSubmatch(readFile(t, root, "index.md"))
	if strings.Contains(m[1], "script") || strings.Contains(m[1], "Bo") {
		t.Error("the home's frontmatter carries a placeholder value")
	}
}

func specbookSession(t *testing.T, root string) *session.Session {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows reads this one
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, ".config")) // Windows reads this one
	s := session.New(session.Options{GlobalPath: filepath.Join(home, "config.yml"), Registry: builtins.Plugins(), Layouts: builtins.Layouts("test")})
	t.Cleanup(s.Close)
	if err := s.Open(root); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSpecbookClean(t *testing.T) {
	root := freshSpecbook(t, "Plans", "the team")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows reads this one
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, ".config")) // Windows reads this one
	rep, err := session.CheckFolder(session.SiteEnv{GlobalPath: filepath.Join(home, "config.yml")}, session.CheckOptions{Dir: root})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Pages < 3 {
		t.Fatalf("%d pages checked", rep.Pages)
	}
	for _, r := range rep.Results {
		for _, p := range r.Problems {
			if p.Severity == "error" || p.Severity == "warning" {
				t.Errorf("%s:%d: %s %s: %s", r.Path, p.Line, p.Severity, p.Rule, p.Message)
			}
		}
	}
	// The pages render with no warnings either, as Problems would show.
	s := specbookSession(t, root)
	for _, f := range []string{"index.md", "rules.md", "specs/example/hello/spec.md"} {
		p, err := s.Page(f)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Warnings) != 0 || strings.Contains(p.HTML, "zen-plugin-error") {
			t.Errorf("%s: %v", f, p.Warnings)
		}
	}
}

func TestSpecbookBoard(t *testing.T) {
	s := specbookSession(t, freshSpecbook(t, "Plans", "the team"))
	p, err := s.Page("index.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.HTML, "zen-spec-board-status") || !strings.Contains(p.HTML, "zen-spec-board-wave") {
		t.Fatalf("both boards expected:\n%s", p.HTML)
	}
	col := regexp.MustCompile(`(?s)<section class="zen-spec-col zen-spec-col-specified">.*?</section>`).FindString(p.HTML)
	if !strings.Contains(col, "example/hello") {
		t.Errorf("the example is not under Specified:\n%s", col)
	}
	wave := regexp.MustCompile(`(?s)<section class="zen-spec-wave">.*?</section>`).FindString(p.HTML)
	if !strings.Contains(wave, "Wave 1") || !strings.Contains(wave, "example/hello") {
		t.Errorf("the example is not under Wave 1:\n%s", wave)
	}
}

// The how-to's links resolve.
func TestHowToLinks(t *testing.T) {
	dir := filepath.Join("..", "..", "docs", "public", "zenmd")
	if _, err := os.Stat(filepath.Join(dir, "how-tos", "plan-work-with-specs.md")); err != nil {
		t.Fatalf("the how-to is missing: %v", err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows reads this one
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, ".config")) // Windows reads this one
	rep, err := session.CheckFolder(session.SiteEnv{GlobalPath: filepath.Join(home, "config.yml")}, session.CheckOptions{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rep.Results {
		if !strings.HasSuffix(r.Path, "plan-work-with-specs.md") {
			continue
		}
		for _, p := range r.Problems {
			if p.Severity == "error" || p.Severity == "warning" {
				t.Errorf("%s:%d: %s: %s", r.Path, p.Line, p.Rule, p.Message)
			}
		}
	}
	if rep.Pages == 0 {
		t.Error("no pages were checked")
	}
}
