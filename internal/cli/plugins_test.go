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
		"README.md": "# Home\n",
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
