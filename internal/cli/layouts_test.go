package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func runLayoutsCmd(dir string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runLayouts(args, dir, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestLayoutsText(t *testing.T) {
	home(t)
	dir := glossaryDir(t, map[string]string{
		"README.md":                     "# Home\n",
		".zen/layouts/memo/layout.yml":  "id: memo\nversion: 1.0.0\ndescription: A memo\ncss: [a.css]\n",
		".zen/layouts/memo/a.css":       "p {}",
		".zen/layouts/zdeck/layout.yml": "id: zdeck\nversion: 1.0.0\ncategory: present\ncss: [a.css]\n",
		".zen/layouts/zdeck/a.css":      "p {}",
	})
	code, out, errOut := runLayoutsCmd(dir)
	if code != 0 {
		t.Fatalf("code %d, err %q", code, errOut)
	}
	heads := []string{"General pages\n", "Technical documentation\n", "Reference and glossary\n", "Specs and releases\n", "Presentations and courses\n", "Other\n"}
	last := -1
	for _, h := range heads {
		i := strings.Index(out, "\n"+h)
		if strings.HasPrefix(out, h) {
			i = 0
		}
		if i < 0 || i <= last {
			t.Errorf("heading %q missing or out of order in:\n%s", h, out)
		}
		last = i
	}
	var article, memo, zdeck string
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		switch {
		case len(f) > 2 && f[0] == "article":
			article = l
		case len(f) > 2 && f[0] == "memo":
			memo = l
		case len(f) > 2 && f[0] == "zdeck":
			zdeck = l
		}
	}
	if !strings.Contains(article, " on ") || !strings.Contains(article, "built-in") {
		t.Errorf("article line %q", article)
	}
	if !strings.Contains(memo, "A memo") || !strings.Contains(memo, "folder") {
		t.Errorf("memo line %q", memo)
	}
	if !strings.Contains(zdeck, "folder") {
		t.Errorf("zdeck line %q", zdeck)
	}
	// memo names no category: it is under Other, after the Presentations group's zdeck
	if strings.Index(out, "zdeck") > strings.Index(out, "memo") || strings.Index(out, "memo") < strings.Index(out, "\nOther\n") {
		t.Errorf("order:\n%s", out)
	}
}

func TestLayoutsJSON(t *testing.T) {
	home(t)
	dir := glossaryDir(t, map[string]string{"README.md": "# Home\n"})
	code, out, errOut := runLayoutsCmd(dir, "--json")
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
		if c, _ := p["categoryLabel"].(string); c == "" {
			t.Errorf("no categoryLabel: %v", p)
		}
	}
	// a folder argument works from anywhere
	if code, out, _ := runLayoutsCmd(t.TempDir(), "--json", dir); code != 0 || !strings.Contains(out, `"category"`) {
		t.Errorf("folder argument: %d", code)
	}
}

func TestLayoutsErrors(t *testing.T) {
	home(t)
	dir := glossaryDir(t, map[string]string{"README.md": "# Home\n"})
	if code, _, errOut := runLayoutsCmd(dir, "--nope"); code != 2 || !strings.Contains(errOut, "--nope") {
		t.Errorf("unknown flag: %d %q", code, errOut)
	}
	if code, _, _ := runLayoutsCmd(dir, "no-such-folder"); code != 1 {
		t.Errorf("missing folder: %d", code)
	}
	if code, _, _ := runLayoutsCmd(dir, "a", "b"); code != 2 {
		t.Errorf("two folders: %d", code)
	}
	if code, _, _ := runLayoutsCmd(dir, "README.md"); code != 1 {
		t.Errorf("a file: %d", code)
	}
}
