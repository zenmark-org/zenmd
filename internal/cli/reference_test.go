package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	genStart = "<!-- generated: %s -->"
	genEnd   = "<!-- end generated -->"
)

// generatedPart is the text between the markers of a reference page.
func generatedPart(t *testing.T, page, command string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "public", "zenmd", "reference", page))
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Replace(genStart, "%s", command, 1)
	text := string(b)
	i := strings.Index(text, start)
	j := strings.Index(text, genEnd)
	if i < 0 || j < i {
		t.Fatalf("%s has no %q ... %q markers", page, start, genEnd)
	}
	return strings.Trim(text[i+len(start):j], "\n")
}

// checkTables fails when a table row has another number of cells than its header.
func checkTables(t *testing.T, md string) {
	t.Helper()
	cells := func(l string) int { return strings.Count(strings.ReplaceAll(l, `\|`, ""), "|") }
	n := 0
	for _, l := range strings.Split(md, "\n") {
		if !strings.HasPrefix(l, "|") {
			n = 0
			continue
		}
		if n == 0 {
			n = cells(l)
		} else if cells(l) != n {
			t.Errorf("table row with %d cells, want %d: %s", cells(l), n, l)
		}
	}
}

// The commands and flags as a markdown reference.
func TestHelpMarkdown(t *testing.T) {
	r := run(t, t.TempDir(), nil, "help", "--markdown")
	if r.code != 0 || r.launched || r.stderr != "" {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{
		"| Command | What it does |", "| `zenmd export site [folder]` |", "| `zenmd check [folder]",
		"| `zenmd help [--markdown]` |", "| `zenmd export options [--markdown]` |",
		"| Option | What it does |", "| `--severity <s>` |", "| `--blueprint <id>` |", "| `--file` |", "| `-h`, `--help` |",
	} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("missing %q in:\n%s", want, r.stdout)
		}
	}
	checkTables(t, r.stdout)
	if strings.Contains(r.stdout, "Usage:") {
		t.Error("this is the markdown, not the usage text")
	}
}

// The usage text lists the new flags, and every command of the usage text is in the markdown.
func TestUsageListsTheReferenceFlags(t *testing.T) {
	for _, want := range []string{"zenmd help [--markdown]", "zenmd export options [--markdown]"} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q", want)
		}
	}
	md := run(t, t.TempDir(), nil, "help", "--markdown").stdout
	for _, l := range strings.Split(usage, "\n") {
		if strings.HasPrefix(l, "  zenmd ") {
			cmd := strings.TrimSpace(strings.SplitN(l[2:], "  ", 2)[0])
			if !strings.Contains(md, "`"+strings.ReplaceAll(cmd, "|", `\|`)) {
				t.Errorf("the markdown lacks the command %q", cmd)
			}
		}
	}
}

// Every option of export-options.json is in the markdown table, with its key and default.
func TestExportOptionsMarkdown(t *testing.T) {
	r := run(t, t.TempDir(), nil, "export", "options", "--markdown")
	if r.code != 0 || r.launched || r.built || r.pdfd || r.stderr != "" {
		t.Fatalf("%+v", r)
	}
	checkTables(t, r.stdout)
	b, err := os.ReadFile(filepath.Join("..", "..", "apps", "zenmark", "export-options.json"))
	if err != nil {
		t.Fatal(err)
	}
	var table map[string][]struct {
		tableOption
		Default json.RawMessage `json:"default"`
	}
	if err := json.Unmarshal(b, &table); err != nil {
		t.Fatal(err)
	}
	sections := map[string]string{"site": "## Website (`zenmd export site`)", "pdf": "## PDF (`zenmd export pdf`)"}
	for target, heading := range sections {
		i := strings.Index(r.stdout, heading)
		if i < 0 {
			t.Fatalf("no %q heading", heading)
		}
		part := r.stdout[i+len(heading):]
		if k := strings.Index(part, "\n## "); k >= 0 {
			part = part[:k]
		}
		rows := map[string]string{}
		for _, l := range strings.Split(part, "\n") {
			if c := strings.Split(l, "|"); len(c) == 6 {
				rows[strings.TrimSpace(c[1])] = l
			}
		}
		for _, o := range table[target] {
			var row string
			for flags, l := range rows {
				if strings.Contains(flags, "`"+o.Flag) {
					row = l
				}
			}
			if row == "" {
				t.Errorf("%s: no row for %s", target, o.Flag)
				continue
			}
			key := "none"
			if o.Key != nil {
				key = "`" + *o.Key + "`"
			}
			if !strings.Contains(row, "| "+key+" |") {
				t.Errorf("%s %s: key %s not in %s", target, o.Flag, key, row)
			}
			if o.Negative != "" && !strings.Contains(row, o.Negative) {
				t.Errorf("%s %s: negative missing in %s", target, o.Flag, row)
			}
			if !strings.Contains(row, strings.ToUpper(o.Help[:1])+squash(o.Help)[1:]) && !strings.Contains(row, o.Help[1:]) {
				t.Errorf("%s %s: help missing in %s", target, o.Flag, row)
			}
			var def any
			_ = json.Unmarshal(o.Default, &def)
			switch d := def.(type) {
			case string:
				if !strings.Contains(row, "| "+d+" |") && !strings.Contains(row, "| `"+d+"` |") && !strings.Contains(row, "| `"+strings.ReplaceAll(d, "<folder name>", "<folder>")+"` |") {
					t.Errorf("%s %s: default %q not in %s", target, o.Flag, d, row)
				}
			case bool:
				on := strings.Contains(row, "| on |") || strings.Contains(row, "| portable |")
				off := strings.Contains(row, "| off |")
				if d && !on || !d && !off {
					t.Errorf("%s %s: default %v not in %s", target, o.Flag, d, row)
				}
			case map[string]any:
				if !strings.Contains(row, "| off in the CLI, on in the app |") {
					t.Errorf("%s %s: default %v not in %s", target, o.Flag, d, row)
				}
			}
		}
	}
}

// Without --markdown, `zenmd export options` lists the same options as plain text.
func TestExportOptionsPlain(t *testing.T) {
	r := run(t, t.TempDir(), nil, "export", "options")
	if r.code != 0 || r.built || r.pdfd {
		t.Fatalf("%+v", r)
	}
	for _, want := range []string{"Export site options", "Export pdf options", "--scheme", "--section"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("missing %q", want)
		}
	}
	if r := run(t, t.TempDir(), nil, "export", "options", "--nope"); r.code != 2 {
		t.Errorf("--nope: %+v", r)
	}
}

// The generated part of a reference page is the output of its command. To fix a failure, run the command and paste
// its output between the markers.
func TestReferencePagesInStep(t *testing.T) {
	for _, c := range []struct{ page, command string }{
		{"cli.md", "zenmd help --markdown"},
		{"export-options.md", "zenmd export options --markdown"},
	} {
		got := generatedPart(t, c.page, c.command)
		want := strings.Trim(run(t, t.TempDir(), nil, strings.Fields(c.command)[1:]...).stdout, "\n")
		if got != want {
			t.Errorf("docs/public/zenmd/reference/%s is out of step with `%s`.\nRun it and paste the output between the %q and %q markers.\n--- page ---\n%s\n--- command ---\n%s",
				c.page, c.command, strings.Replace(genStart, "%s", c.command, 1), genEnd, got, want)
		}
	}
}

// The markers are HTML comments, so they do not show on the page.
func TestReferenceMarkersAreComments(t *testing.T) {
	re := regexp.MustCompile(`^<!-- (generated: .+|end generated) -->$`)
	for _, page := range []string{"cli.md", "export-options.md"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "docs", "public", "zenmd", "reference", page))
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "<!--") {
				n++
				if !re.MatchString(l) {
					t.Errorf("%s: %q is not a marker comment", page, l)
				}
			}
		}
		if n != 2 {
			t.Errorf("%s: %d markers, want 2", page, n)
		}
	}
}

func TestHelpListsNoExamples(t *testing.T) {
	for _, text := range []string{usage, helpMarkdown()} {
		if !strings.Contains(text, "--no-examples") {
			t.Error("--no-examples is not in the help")
		}
	}
}
