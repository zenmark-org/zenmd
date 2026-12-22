package pagetemplates_test

import (
	"io/fs"
	"regexp"
	"slices"
	"testing"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/builtins/pagetemplates"
	"github.com/zenmark-org/zenmd/builtins/plugins/check"
	"github.com/zenmark-org/zenmd/builtins/plugins/codeblock"
	"github.com/zenmark-org/zenmd/builtins/plugins/diagram"
	"github.com/zenmark-org/zenmd/builtins/plugins/openapi"
	"github.com/zenmark-org/zenmd/builtins/plugins/quiz"
	"github.com/zenmark-org/zenmd/builtins/plugins/sandbox"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/structure"
	"gopkg.in/yaml.v3"
)

var (
	fenceRE = regexp.MustCompile("(?m)^[ \t]*```+[ \t]*([A-Za-z0-9_-]+)")
	colonRE = regexp.MustCompile(`(?m)^[ \t]*:::([a-z][a-z0-9-]*)`)
)

// Every directive or fence a built-in template's skeleton uses is in what the template needs:
// its plugins:, or the plugins of its layout. A language fence needs the codeblock plugin.
func TestSkeletonPluginsDeclared(t *testing.T) {
	owner := map[string]string{}
	for _, p := range []plugins.Plugin{codeblock.New(), diagram.New(), check.New(), quiz.New(), sandbox.New(), openapi.New()} {
		m := p.Manifest()
		for _, b := range m.Blocks {
			owner[b] = m.ID
		}
	}
	layoutNeeds := map[string][]string{}
	for _, l := range builtins.Layouts("test").All() {
		layoutNeeds[l.Manifest().ID] = l.Manifest().Requires
	}
	for _, id := range pagetemplates.IDs {
		data, _ := fs.ReadFile(pagetemplates.FS, id+".yml")
		var p struct {
			Layout, Skeleton string
			Plugins          []string
		}
		if err := yaml.Unmarshal(data, &p); err != nil {
			t.Fatal(err)
		}
		have := map[string]bool{}
		for _, x := range append(append([]string(nil), p.Plugins...), layoutNeeds[p.Layout]...) {
			have[x] = true
		}
		for _, m := range colonRE.FindAllStringSubmatch(p.Skeleton, -1) {
			if o := owner[m[1]]; o != "" && !have[o] {
				t.Errorf("%s: the skeleton uses :::%s, so plugins: must list %s", id, m[1], o)
			}
		}
		for _, m := range fenceRE.FindAllStringSubmatch(p.Skeleton, -1) {
			o := owner[m[1]]
			if o == "" {
				o = "codeblock"
			}
			if !have[o] {
				t.Errorf("%s: the skeleton uses a %s fence, so plugins: must list %s", id, m[1], o)
			}
		}
		for _, x := range p.Plugins {
			if !slices.Contains(builtins.PluginIDs, x) {
				t.Errorf("%s: plugin %q is not a built-in plugin", id, x)
			}
		}
	}
}

// The four index and home templates exist and parse: a layout (not for home, which takes the folder's),
// a title field and a skeleton with the placeholders the generator fills.
func TestNewIndexTemplates(t *testing.T) {
	want := map[string]struct{ layout, skeleton, nav string }{
		"section-index":  {"landing", "# {{title}}\n", ""},
		"glossary-index": {"glossary", "# {{title}}\n\nThe terms of {{site}}, from the pages in this folder.\n", "{ children: folder, sort: title }"},
		"releases-index": {"landing", "# {{title}}\n", "{ children: folder, sort: newest-first }"},
		"home":           {"", "# {{title}}\n\nStart here. Each section below has its own folder.\n\n{{sections}}\n", ""},
	}
	for id, w := range want {
		if !slices.Contains(pagetemplates.IDs, id) {
			t.Errorf("%s is not in IDs", id)
		}
		data, err := fs.ReadFile(pagetemplates.FS, id+".yml")
		if err != nil {
			t.Errorf("%s: %v", id, err)
			continue
		}
		var p struct {
			ID, Name, Description, Layout, Skeleton, Version string
			Fields                                           map[string]struct{ Default string }
		}
		if err := yaml.Unmarshal(data, &p); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if p.ID != id || p.Name == "" || p.Description == "" || p.Layout != w.layout || p.Skeleton != w.skeleton || p.Version != wantVersion(id) {
			t.Errorf("%s: %+v", id, p)
		}
		if _, ok := p.Fields["title"]; !ok {
			t.Errorf("%s: no title field", id)
		}
		if tag := p.Fields["tagline"].Default; (id == "section-index" || id == "releases-index" || id == "home") != (tag == "{{tagline}}") {
			t.Errorf("%s: tagline default %q (an index with a tagline gets it in its frontmatter, which the landing layout reads)", id, tag)
		}
		if p.Fields["nav"].Default != w.nav {
			t.Errorf("%s: nav default %q, want %q", id, p.Fields["nav"].Default, w.nav)
		}
		if _, err := structure.Parse(id, data); err != nil {
			t.Errorf("%s: structure: %v", id, err)
		}
	}
}

// home gained a tagline field in 1.1.0 (home: { tagline: … } of a blueprint); the other three are as they were.
func wantVersion(id string) string {
	if id == "home" {
		return "1.1.0"
	}
	return "1.0.0"
}
