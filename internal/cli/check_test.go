package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins/plugins/lini"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

// checkFolder has a template of its own and a path rule: guides/a.md lacks the section (an error),
// blog/x.md lacks the post layout's date (an error), guides/w.md only has a warning, and ok.md is clean.
func checkFolder(t *testing.T) string {
	t.Helper()
	home(t)
	return glossaryDir(t, map[string]string{
		".zen/templates/guide.yml": "structure:\n  - heading: { level: 1, count: 1 }\n  - section: { heading: Steps, severity: error }\n  - section: { heading: Next, severity: suggestion }\n",
		".zenmd.yml":               "templates:\n  \"guides/**\": guide\n",
		"guides/a.md":              "# A\n\ntext\n",
		"guides/w.md":              "# W\n\n## Steps\n\n## Later\n",
		"blog/x.md":                "---\nlayout: post\nauthor: Ada\n---\n# X\n\nSummary.\n",
		"ok.md":                    "# Ok\n\ntext\n",
	})
}

// A CI action parses these lines (#31): <page>:<line>: <severity>: <message>.
var checkLine = regexp.MustCompile(`^[^:\s][^:]*:[0-9]+: (error|warning|suggestion): .+$`)

func TestCheckTextFormatAndExitCode(t *testing.T) {
	dir := checkFolder(t)
	r := run(t, dir, nil, "check")
	if r.code != 1 {
		t.Fatalf("errors give exit code 1, got %d\nout %q err %q", r.code, r.stdout, r.stderr)
	}
	lines := strings.Split(strings.TrimRight(r.stdout, "\n"), "\n")
	var problems []string
	for _, l := range lines {
		if checkLine.MatchString(l) {
			problems = append(problems, l)
		}
	}
	if len(problems) == 0 {
		t.Fatalf("no problem lines in %q", r.stdout)
	}
	want := []string{
		"guides/a.md:1: error: Missing section 'Steps'",
		"blog/x.md:1: error: date is required by the post layout",
	}
	for _, w := range want {
		found := false
		for _, l := range problems {
			found = found || strings.HasPrefix(l, strings.SplitN(w, ":", 3)[0]+":") && strings.Contains(l, w[strings.LastIndex(w, ": ")+2:])
		}
		if !found {
			t.Errorf("want a line like %q in:\n%s", w, r.stdout)
		}
	}
	// One problem per line, by page: the lines of a page stay together, in page order, and a clean page has none.
	if strings.Contains(r.stdout, "ok.md") {
		t.Errorf("a clean page is not listed:\n%s", r.stdout)
	}
	for _, l := range problems {
		if strings.Contains(l, "\t") {
			t.Errorf("one plain line per problem: %q", l)
		}
	}
	// stdout is the problem lines and nothing else; the summary goes to stderr.
	for _, l := range lines {
		if !checkLine.MatchString(l) {
			t.Errorf("stdout holds only problem lines, got %q", l)
		}
	}
	if !strings.Contains(r.stderr, "Checked 4 pages") {
		t.Errorf("summary on stderr: %q", r.stderr)
	}
}

func TestCheckExactLineFormat(t *testing.T) {
	dir := glossaryDir(t, map[string]string{"a.md": "# A\n\n![](x.png)\n"})
	home(t)
	r := run(t, dir, nil, "check", "--format", "text")
	// The article layout asks for alt text: a warning at line 3. Warnings do not fail the build.
	if r.code != 0 {
		t.Fatalf("code %d %q %q", r.code, r.stdout, r.stderr)
	}
	if !strings.Contains(r.stdout, "\na.md:3: warning: Image has no alt text\n") && !strings.HasPrefix(r.stdout, "a.md:3: warning: Image has no alt text\n") {
		t.Errorf("format: %q", r.stdout)
	}
}

func TestCheckSeverityFilter(t *testing.T) {
	dir := checkFolder(t)
	only := func(args ...string) string {
		r := run(t, dir, nil, append([]string{"check"}, args...)...)
		return r.stdout
	}
	if out := only(); strings.Contains(out, ": suggestion: ") {
		t.Errorf("suggestions are hidden by default:\n%s", out)
	}
	if out := only("--severity", "suggestion"); !strings.Contains(out, ": suggestion: ") {
		t.Errorf("--severity suggestion shows them:\n%s", out)
	}
	out := only("--severity", "error")
	if strings.Contains(out, ": warning: ") || strings.Contains(out, ": suggestion: ") || !strings.Contains(out, ": error: ") {
		t.Errorf("--severity error:\n%s", out)
	}
}

func TestCheckCleanFolderExitsZero(t *testing.T) {
	home(t)
	dir := glossaryDir(t, map[string]string{"README.md": "# Home\n\nText.\n"})
	r := run(t, dir, nil, "check")
	if r.code != 0 || strings.TrimSpace(r.stdout) != "" || !strings.Contains(r.stderr, "Checked 1 page") {
		t.Errorf("code %d out %q err %q", r.code, r.stdout, r.stderr)
	}
}

func TestCheckFolderArgumentAndTemplate(t *testing.T) {
	dir := checkFolder(t)
	r := run(t, t.TempDir(), nil, "check", dir, "--template", "guide")
	if r.code != 1 || !strings.Contains(r.stdout, "ok.md:1: error: Missing section 'Steps'") {
		t.Errorf("--template applies to every page: code %d\n%s", r.code, r.stdout)
	}
	r = run(t, dir, nil, "check", "--template", "nope")
	if r.code != 2 || !strings.Contains(r.stderr, "nope") {
		t.Errorf("an unknown template is a usage error: code %d %q", r.code, r.stderr)
	}
}

func TestCheckJSON(t *testing.T) {
	dir := checkFolder(t)
	r := run(t, dir, nil, "check", "--format", "json")
	if r.code != 1 {
		t.Fatalf("code %d", r.code)
	}
	var got struct {
		Pages    int `json:"pages"`
		Problems []struct {
			Page, Rule, Message, Fix, Severity, Source string
			Line                                       int
		} `json:"problems"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &got); err != nil {
		t.Fatalf("%v\n%s", err, r.stdout)
	}
	if got.Pages != 4 || len(got.Problems) == 0 {
		t.Fatalf("%+v", got)
	}
	for _, p := range got.Problems {
		if p.Page == "" || p.Line < 1 || p.Message == "" || p.Severity == "" {
			t.Errorf("%+v", p)
		}
	}
}

func TestCheckUsageErrors(t *testing.T) {
	dir := checkFolder(t)
	for _, args := range [][]string{
		{"check", "--format", "yaml"},
		{"check", "--severity", "loud"},
		{"check", "--format"},
		{"check", "--nope"},
		{"check", dir, dir},
	} {
		if r := run(t, dir, nil, args...); r.code != 2 {
			t.Errorf("%v: code %d %q", args, r.code, r.stderr)
		}
	}
	if r := run(t, dir, nil, "check", dir+"/nothing"); r.code != 1 {
		t.Errorf("a missing folder: code %d", r.code)
	}
	if r := run(t, dir, nil, "check", "--help"); r.code != 0 || !strings.Contains(r.stdout, "zenmd check") {
		t.Errorf("help: %d %q", r.code, r.stdout)
	}
}

// Every command is in the usage text.
func TestCheckInUsage(t *testing.T) {
	if !strings.Contains(usage, "zenmd check [folder]") || !strings.Contains(usage, "--severity") {
		t.Error("the help text does not describe zenmd check")
	}
}

func TestCheckBrokenLinks(t *testing.T) {
	home(t)
	dir := glossaryDir(t, map[string]string{"index.md": "# Home\n\n[gone](missing.md) and ![x](nope.png)\n"})
	r := run(t, dir, nil, "check")
	if r.code != 0 {
		t.Fatalf("a broken link is a warning, exit 0, got %d: %q %q", r.code, r.stdout, r.stderr)
	}
	for _, w := range []string{"index.md:3: warning: broken link: missing.md", "index.md:3: warning: broken image: nope.png"} {
		if !strings.Contains(r.stdout, w) {
			t.Errorf("want %q in:\n%s", w, r.stdout)
		}
	}
	if strings.Contains(r.stderr, "0 warnings") {
		t.Errorf("summary = %q", r.stderr)
	}
	off := run(t, dir, nil, "check", "--no-links")
	if strings.Contains(off.stdout, "broken") || !strings.Contains(off.stderr, "0 warnings") {
		t.Errorf("--no-links: %q %q", off.stdout, off.stderr)
	}
	j := run(t, dir, nil, "check", "--format", "json")
	if !strings.Contains(j.stdout, `"rule": "broken-link"`) {
		t.Errorf("json: %s", j.stdout)
	}
}

func TestCheckLinksConfigKeyOff(t *testing.T) {
	home(t)
	dir := glossaryDir(t, map[string]string{"index.md": "# Home\n\n[gone](missing.md)\n", ".zenmd.yml": "check:\n  links: false\n"})
	r := run(t, dir, nil, "check")
	if strings.Contains(r.stdout, "broken") {
		t.Errorf("check.links: false: %q", r.stdout)
	}
}

// With the lini add-on's check hook installed (a fake one here), zenmd check lists Lini's errors with their line and
// column in the figure, as page warnings.
func TestCheckLiniErrors(t *testing.T) {
	lini.SetCheck(func(_ context.Context, src string) ([]lini.Diagnostic, error) {
		if !strings.Contains(src, "|box|") {
			return nil, nil
		}
		return []lini.Diagnostic{{Code: "P001", Severity: "error", Message: "expected '{'", Line: 3, Col: 7}}, nil
	})
	t.Cleanup(func() { lini.SetCheck(nil) })
	home(t)
	dir := glossaryDir(t, map[string]string{
		"page.md": "# Page\n\ntext\n\n```lini\n|box| \"A\"\n```\n",
		"ok.md":   "# Ok\n\n```lini\nfine\n```\n",
	})
	r := run(t, dir, nil, "check")
	var lines []string
	for _, l := range strings.Split(strings.TrimRight(r.stdout, "\n"), "\n") {
		if strings.Contains(l, "lini") {
			lines = append(lines, l)
		}
	}
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "page.md:") || !strings.Contains(lines[0], ": warning: ") || !strings.Contains(lines[0], "3:7: expected '{' (P001)") || !checkLine.MatchString(lines[0]) {
		t.Fatalf("lini lines: %q\nin\n%s", lines, r.stdout)
	}
	if strings.Contains(r.stdout, "ok.md") {
		t.Errorf("a figure without errors is not listed:\n%s", r.stdout)
	}
	// A warning does not make the check fail.
	if r.code != 0 {
		t.Errorf("exit code %d, want 0 (a warning)\n%s%s", r.code, r.stdout, r.stderr)
	}
	// Without the hook (no add-on) nothing is listed.
	lini.SetCheck(nil)
	if r := run(t, dir, nil, "check"); strings.Contains(r.stdout, "lini") {
		t.Errorf("without the add-on:\n%s", r.stdout)
	}
	// JSON has it too.
	lini.SetCheck(func(context.Context, string) ([]lini.Diagnostic, error) {
		return []lini.Diagnostic{{Code: "P001", Message: "expected '{'", Line: 3, Col: 7}}, nil
	})
	if r := run(t, dir, nil, "check", "--format", "json"); !strings.Contains(r.stdout, "3:7: expected") {
		t.Errorf("json:\n%s", r.stdout)
	}
}

func TestCheckNoStructure(t *testing.T) {
	dir := checkFolder(t)
	if r := run(t, dir, nil, "check"); !strings.Contains(r.stdout, "guides/a.md") {
		t.Fatalf("on:\n%s", r.stdout)
	}
	r := run(t, dir, nil, "check", "--no-structure")
	if strings.Contains(r.stdout, "guides/a.md") || strings.Contains(r.stdout, "blog/x.md") || r.code != 0 {
		t.Errorf("--no-structure: code %d\n%s", r.code, r.stdout)
	}
	if off := run(t, dir, nil, "check", "--no-structure", "--no-links", "--no-lini"); off.code != 0 || off.stdout != "" {
		t.Errorf("all flags: %d %q", off.code, off.stdout)
	}
}

// A flag wins over the config: check.structure: true in the folder, --no-structure on the line.
func TestCheckFlagsWin(t *testing.T) {
	home(t)
	dir := glossaryDir(t, map[string]string{
		".zen/templates/guide.yml": "structure:\n  - section: { heading: Steps, severity: error }\n",
		".zenmd.yml":               "templates:\n  \"guides/**\": guide\ncheck:\n  structure: true\n",
		"guides/a.md":              "# A\n",
	})
	if r := run(t, dir, nil, "check", "--no-structure"); strings.Contains(r.stdout, "guides/a.md") {
		t.Errorf("the flag lost:\n%s", r.stdout)
	}
	// and the config alone turns it off
	if err := os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("templates:\n  \"guides/**\": guide\ncheck:\n  structure: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := run(t, dir, nil, "check"); strings.Contains(r.stdout, "guides/a.md") {
		t.Errorf("check.structure: false:\n%s", r.stdout)
	}
}

func TestCheckNoSpellingAccepted(t *testing.T) {
	dir := checkFolder(t)
	on, off := run(t, dir, nil, "check"), run(t, dir, nil, "check", "--no-spelling")
	if off.code != on.code || off.stdout != on.stdout {
		t.Errorf("--no-spelling changed the result:\n%s\n%s", on.stdout, off.stdout)
	}
	if !strings.Contains(usage, "--no-structure") || !strings.Contains(usage, "--no-spelling") || !strings.Contains(usage, "--no-lini") {
		t.Error("the usage does not list the flags")
	}
}

// fkPlugin is a built-in plugin whose CheckPage reports a problem for a page of the folder.
type fkPlugin struct{ problems map[string][]plugins.Problem }

func (p *fkPlugin) Manifest() plugins.Manifest {
	return plugins.Manifest{ID: "fk", Version: "1.0.0", APIVersion: plugins.APIVersion, Default: true}
}

func (p *fkPlugin) CheckPage(c plugins.Context, fm map[string]any, src []byte) []plugins.Problem {
	return p.problems[c.Path]
}

func withCheckPlugin(t *testing.T, p *fkPlugin) {
	t.Helper()
	reg := plugins.NewRegistry()
	if err := reg.Register(p); err != nil {
		t.Fatal(err)
	}
	checkRegistry = reg
	t.Cleanup(func() { checkRegistry = nil })
}

func TestCheckPluginProblems(t *testing.T) {
	home(t)
	dir := glossaryDir(t, map[string]string{"a.md": "# A\n\ntext\n", "b.md": "# B\n", "c.md": "# C\n"})
	withCheckPlugin(t, &fkPlugin{problems: map[string][]plugins.Problem{
		"a.md": {{Line: 2, Severity: "error", Message: "paths clash with b.md"}},
		"b.md": {{Line: 0, Severity: "warning", Message: "no owner"}},
	}})

	r := run(t, dir, nil, "check")
	if r.code != 1 {
		t.Fatalf("a CheckPage error exits with 1, got %d\nout %q err %q", r.code, r.stdout, r.stderr)
	}
	for _, want := range []string{`a.md:2: error: plugin "fk": paths clash with b.md`, `b.md:0: warning: plugin "fk": no owner`} {
		if !strings.Contains(r.stdout, want+"\n") {
			t.Errorf("want the line %q in:\n%s", want, r.stdout)
		}
	}
	if !strings.Contains(r.stderr, "1 error") || !strings.Contains(r.stderr, "1 warning") {
		t.Errorf("the summary counts them: %q", r.stderr)
	}

	j := run(t, dir, nil, "check", "--format", "json")
	var out struct {
		Problems []struct {
			Page, Severity, Message, Check, Plugin string
			Line                                   int
		}
	}
	if err := json.Unmarshal([]byte(j.stdout), &out); err != nil {
		t.Fatalf("%v\n%s", err, j.stdout)
	}
	found := 0
	for _, p := range out.Problems {
		if strings.HasPrefix(p.Message, `plugin "fk": `) {
			found++
			if p.Check != "structure" || p.Plugin != "fk" {
				t.Errorf("JSON carries check and plugin: %+v", p)
			}
		}
	}
	if found != 2 {
		t.Errorf("JSON has %d plugin problems: %s", found, j.stdout)
	}

	// a warning alone does not fail the run, and the check being off keeps the hook quiet
	withCheckPlugin(t, &fkPlugin{problems: map[string][]plugins.Problem{"b.md": {{Severity: "warning", Message: "no owner"}}}})
	if r := run(t, dir, nil, "check"); r.code != 0 || !strings.Contains(r.stdout, `b.md:0: warning: plugin "fk"`) {
		t.Errorf("warning only: code %d\n%s", r.code, r.stdout)
	}
	if r := run(t, dir, nil, "check", "--no-structure"); r.code != 0 || strings.Contains(r.stdout, "plugin") {
		t.Errorf("--no-structure: code %d\n%s", r.code, r.stdout)
	}
}
