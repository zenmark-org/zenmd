package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func runPluginsCmd(dir string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runPlugins(args, dir, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestPluginsText(t *testing.T) {
	home(t)
	dir := glossaryDir(t, map[string]string{
		"README.md":  "# Home\n",
		".zenmd.yml": "version: 1\nplugins:\n  lini: false\n",
	})
	code, out, errOut := runPluginsCmd(dir)
	if code != 0 {
		t.Fatalf("code %d, err %q", code, errOut)
	}
	for _, want := range []string{"Figures and data\n", "Code\n", "Interactive\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing heading %q in:\n%s", want, out)
		}
	}
	if i, j := strings.Index(out, "Text and notes\n"), strings.Index(out, "Figures and data\n"); i < 0 || j < i {
		t.Errorf("categories out of order:\n%s", out)
	}
	var diagram, lini string
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) > 2 && f[0] == "diagram" {
			diagram = l
		}
		if len(f) > 2 && f[0] == "lini" {
			lini = l
		}
	}
	if !strings.Contains(diagram, " on ") || !strings.Contains(diagram, "built-in") {
		t.Errorf("diagram line %q", diagram)
	}
	if !strings.Contains(lini, " off ") {
		t.Errorf("lini is off for this folder: %q", lini)
	}
}

func TestPluginsJSON(t *testing.T) {
	home(t)
	dir := glossaryDir(t, map[string]string{"README.md": "# Home\n"})
	code, out, errOut := runPluginsCmd(dir, "--json")
	if code != 0 {
		t.Fatalf("code %d, err %q", code, errOut)
	}
	var list []map[string]any
	if err := json.Unmarshal([]byte(out), &list); err != nil || len(list) == 0 {
		t.Fatalf("%v: %s", err, out)
	}
	for _, p := range list {
		if c, _ := p["category"].(string); c == "" {
			t.Errorf("no category: %v", p)
		}
	}
}

func TestPluginsErrors(t *testing.T) {
	home(t)
	dir := glossaryDir(t, map[string]string{"README.md": "# Home\n"})
	if code, _, errOut := runPluginsCmd(dir, "--nope"); code != 2 || !strings.Contains(errOut, "--nope") {
		t.Errorf("unknown flag: %d %q", code, errOut)
	}
	if code, _, _ := runPluginsCmd(dir, "no-such-folder"); code != 1 {
		t.Errorf("missing folder: %d", code)
	}
	if code, _, _ := runPluginsCmd(dir, "a", "b"); code != 2 {
		t.Errorf("two folders: %d", code)
	}
}

// Behaviour 80 and 75: zenmd plugins guide prints the syntax guide of a folder, or of a page's own plugins.
func TestPluginsGuide(t *testing.T) {
	home(t)
	dir := glossaryDir(t, map[string]string{
		"README.md":  "# Home\n",
		".zenmd.yml": "version: 1\nplugins:\n  steps: true\n",
		"off.md":     "---\nplugins:\n  steps: false\n  lini: false\n---\n# Off\n",
		"uses.md":    "# Uses\n\n:::steps\n- a: First\n\n```lini\n|box#a| \"A\"\n```\n:::\n",
	})
	code, out, errOut := runPluginsCmd(dir, "guide")
	if code != 0 || errOut != "" {
		t.Fatalf("guide: %d %q", code, errOut)
	}
	for _, want := range []string{"lini", "steps", "use these blocks as shown"} {
		if !strings.Contains(out, want) {
			t.Errorf("the guide lacks %q:\n%s", want, out)
		}
	}
	if n := len([]rune(out)); n > 12100 {
		t.Errorf("the guide has %d characters", n)
	}
	// With --page, the blocks the page uses come first, so they are in full even past the limit.
	_, out, _ = runPluginsCmd(dir, "guide", "--page", "uses.md")
	if !strings.Contains(out, "### steps") || !strings.Contains(out, ":::steps\n- board") {
		t.Errorf("the page uses steps, so its guide has steps in full:\n%s", out[:300])
	}
	// With --page, the page's own frontmatter decides.
	_, out, _ = runPluginsCmd(dir, "guide", "--page", "off.md")
	if strings.Contains(out, ":::steps") || strings.Contains(out, "```lini") {
		t.Errorf("plugins the page turns off are in its guide:\n%s", out)
	}
	// A folder argument.
	if code, out, _ = runPluginsCmd(t.TempDir(), "guide", dir); code != 0 || !strings.Contains(out, "lini") {
		t.Errorf("guide <folder>: %d", code)
	}
	for name, args := range map[string][]string{
		"no page":      {"guide", "--page", "nope.md"},
		"page missing": {"guide", "--page"},
		"two folders":  {"guide", dir, dir},
		"unknown":      {"guide", "--bogus"},
	} {
		if code, _, errOut = runPluginsCmd(dir, args...); code == 0 || errOut == "" {
			t.Errorf("%s: %d %q", name, code, errOut)
		}
	}
	// zenmd plugins (no word) still lists the plugins.
	if code, out, _ = runPluginsCmd(dir); code != 0 || !strings.Contains(out, "Figures and data") {
		t.Errorf("the plain list: %d", code)
	}
}
