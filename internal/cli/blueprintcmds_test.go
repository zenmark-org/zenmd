package cli

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// zenmd blueprint check|save|add-section reach the Initer with their arguments.
func TestBlueprintCheckSaveAddSectionParse(t *testing.T) {
	h := t.TempDir()
	vals := func() map[string]string { return map[string]string{} }
	cases := []struct {
		args []string
		want Init
	}{
		{[]string{"blueprint", "check", "techdocs"}, Init{Dir: h, Check: true, Template: "techdocs", Values: vals()}},
		{[]string{"blueprint", "check", "techdocs", "--json"}, Init{Dir: h, Check: true, Template: "techdocs", JSON: true, Values: vals()}},
		{[]string{"blueprint", "save", "mine"}, Init{Dir: h, Save: true, Template: "mine", Values: vals()}},
		{[]string{"blueprint", "save", "mine", "docs"}, Init{Dir: filepath.Join(h, "docs"), Save: true, Template: "mine", Values: vals()}},
		{[]string{"blueprint", "save", "mine", "--pages", "none"}, Init{Dir: h, Save: true, Template: "mine", KeepPages: "none", Values: vals()}},
		{[]string{"blueprint", "save", "--pages=a/b.md,c/d.md", "mine", "/x/y"}, Init{Dir: "/x/y", Save: true, Template: "mine", KeepPages: "a/b.md,c/d.md", Values: vals()}},
		{[]string{"blueprint", "add-section", "site", "--title", "Tutorials", "--template", "tutorial"}, Init{Dir: filepath.Join(h, "site"), AddSection: true, Title: "Tutorials", SectionTemplate: "tutorial", Values: vals()}},
		{[]string{"blueprint", "add-section", ".", "--title=Release notes", "--folder", "releases"}, Init{Dir: h, AddSection: true, Title: "Release notes", SectionFolder: "releases", Values: vals()}},
	}
	for _, c := range cases {
		r := run(t, h, nil, c.args...)
		if r.code != 0 || !r.inited || !reflect.DeepEqual(r.i, c.want) {
			t.Errorf("%v: code %d %q\n got %+v\nwant %+v", c.args, r.code, r.stderr, r.i, c.want)
		}
	}
	for _, bad := range [][]string{
		{"blueprint", "check"}, {"blueprint", "check", "a", "b"}, {"blueprint", "check", "a", "--pages", "none"},
		{"blueprint", "save"}, {"blueprint", "save", "a", "b", "c"}, {"blueprint", "save", "a", "--pages"}, {"blueprint", "save", "a", "--json"},
		{"blueprint", "add-section"}, {"blueprint", "add-section", "site"}, {"blueprint", "add-section", "site", "--template", "x"},
		{"blueprint", "add-section", "a", "b", "--title", "T"}, {"blueprint", "add-section", "site", "--title"},
		{"blueprint", "show", "a", "--title", "T"}, {"blueprint", "new", "a", "--template", "x"}, {"blueprint", "list", "--pages", "all"},
	} {
		if r := run(t, h, nil, bad...); r.code != 2 || r.inited {
			t.Errorf("%v should be a usage error: %d %q", bad, r.code, r.stderr)
		}
	}
	r := run(t, h, nil, "--help")
	for _, want := range []string{"zenmd blueprint check <id>", "zenmd blueprint save <id> [folder]", "zenmd blueprint add-section <folder>", "--pages"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("help lacks %q", want)
		}
	}
}
