package sitetemplates

import (
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

// pageTemplates is a fake set of page templates.
func pageTemplates() fstest.MapFS {
	return fstest.MapFS{
		"tutorial.yml":       {Data: []byte("id: tutorial\nname: Tutorial\ndescription: Learn by doing\nlayout: docs\nfields:\n  title: { required: true }\nskeleton: |\n  # {{title}}\n\n  By {{author}} for {{product}} on {{today}}.\n\n  ## Steps\n\n  1. First\n")},
		"how-to.yml":         {Data: []byte("id: how-to\nname: How-to\nlayout: docs\nfields:\n  title: { required: true }\nskeleton: |\n  # {{title}}\n\n  Steps.\n")},
		"overview.yml":       {Data: []byte("id: overview\nname: Overview\nlayout: docs\nfields:\n  title: { required: true }\nskeleton: |\n  # {{title}}\n\n  {{product}} is a thing.\n\n  ## Where to go next\n\n  {{sections}}\n")},
		"section-index.yml":  {Data: []byte("id: section-index\nname: Section index\nlayout: landing\nplugins: []\nfields:\n  title: { required: true }\n  tagline: { default: \"{{tagline}}\" }\nskeleton: |\n  # {{title}}\n")},
		"glossary-index.yml": {Data: []byte("id: glossary-index\nname: Glossary index\nlayout: glossary\nfields:\n  title: { required: true }\n  nav: { default: \"{ children: folder, sort: title }\" }\nskeleton: |\n  # {{title}}\n\n  The terms of {{site}}, from the pages in this folder.\n")},
		"releases-index.yml": {Data: []byte("id: releases-index\nname: Releases index\nlayout: landing\nfields:\n  title: { required: true }\n  tagline: { default: \"{{tagline}}\" }\n  nav: { default: \"{ children: folder, sort: newest-first }\" }\nskeleton: |\n  # {{title}}\n")},
		"home.yml":           {Data: []byte("id: home\nname: Home\nfields:\n  title: { required: true }\nskeleton: |\n  # {{title}}\n\n  Start here. Each section below has its own folder.\n\n  {{sections}}\n")},
		"release-notes.yml":  {Data: []byte("id: release-notes\nname: Release notes\nlayout: release\nfields:\n  version: { required: true }\n  date: { type: date, required: true, default: \"{{today}}\" }\n  name: {}\nskeleton: |\n  ## Added\n\n  - Everything\n")},
	}
}

const sectionsManifest = `id: docs
name: Docs
version: 1.0.0
ask:
  title:   { label: Site title, default: "{{folder}}" }
  author:  { label: Author, default: "the team" }
  product: { label: Product, default: "{{title}}" }
layout: docs
home:
  title: "{{title}}"
  template: overview
  pages:
    - { file: pitch.md, title: "{{product}} in five slides", layout: slides }
sections:
  - id: getting-started
    title: Getting started
    folder: getting-started
    template: tutorial
    index: { layout: landing, tagline: "From nothing to a result" }
    pages:
      - { file: installation.md, title: Installation }
  - id: how-tos
    title: How-tos
    folder: how-tos
    template: how-to
  - id: about
    title: About us
    file: about.md
  - id: releases
    title: Releases
    folder: releases
    template: release-notes
    order: newest-first
    pages: [ { file: "0.1.0.md", title: "First release", set: { version: 0.1.0, name: First release } } ]
files: [CONTRIBUTING.md]
templates: [overview, tutorial, how-to, release-notes]
`

func buildSections(t *testing.T, manifest string, files map[string]string) (string, Result) {
	t.Helper()
	fixedDate(t)
	if files == nil {
		files = map[string]string{}
	}
	if _, ok := files["CONTRIBUTING.md"]; !ok {
		files["CONTRIBUTING.md"] = "Contribute to {{title}}.\n"
	}
	tp := tmpl(t, t.TempDir(), "docs", manifest, files)
	tp.PageSource = hierarchyPages()
	target := filepath.Join(t.TempDir(), "My Docs")
	res, err := Create(tp, target, map[string]string{"title": "My Docs", "author": "Ana", "product": "Zed"})
	if err != nil {
		t.Fatal(err)
	}
	return target, res
}

func TestSectionsBuildFolders(t *testing.T) {
	target, _ := buildSections(t, sectionsManifest, nil)
	got := strings.Join(walk(t, target), "\n")
	for _, want := range []string{
		"index.md", "CONTRIBUTING.md", ".zenmd.yml", "pitch.md",
		"getting-started/index.md", "getting-started/installation.md",
		"how-tos/index.md", "about.md",
		"releases/index.md", "releases/0.1.0.md",
		".zen/templates/overview.yml", ".zen/templates/tutorial.yml", ".zen/templates/how-to.yml", ".zen/templates/release-notes.yml",
	} {
		if !strings.Contains("\n"+got+"\n", "\n"+want+"\n") {
			t.Errorf("missing %s in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "README.md") || strings.Contains(got, "overview/") {
		t.Errorf("README.md or overview/ written:\n%s", got)
	}
	if strings.Contains(got, "blueprint.yml") || strings.Contains(got, "template.yml") {
		t.Error("the manifest was copied")
	}
}

func TestSectionsHomeLinksInOrder(t *testing.T) {
	target, _ := buildSections(t, sectionsManifest, nil)
	home := read(t, target, "index.md")
	if strings.Contains(home, "title:") || !strings.Contains(home, "# My Docs") || !strings.Contains(home, "Zed is a thing.") {
		t.Errorf("home title and overview:\n%s", home)
	}
	order := []string{"[Getting started](getting-started/index.md)", "[How-tos](how-tos/index.md)", "[About us](about.md)", "[Releases](releases/index.md)", "[Zed in five slides](pitch.md)"}
	last := -1
	for _, l := range order {
		i := strings.Index(home, l)
		if i < 0 || i < last {
			t.Fatalf("link %q missing or out of order (%d after %d):\n%s", l, i, last, home)
		}
		last = i
	}
}

func TestSectionsIndexPages(t *testing.T) {
	target, _ := buildSections(t, sectionsManifest, nil)
	// A landing index with a tagline.
	gs := read(t, target, "getting-started/index.md")
	if !strings.Contains(gs, "layout: landing") || !strings.Contains(gs, "tagline: From nothing to a result") || !strings.Contains(gs, "# Getting started") {
		t.Errorf("landing index:\n%s", gs)
	}
	// No index: setting means a landing page with cards.
	if h := read(t, target, "how-tos/index.md"); !strings.Contains(h, "layout: landing") || !strings.Contains(h, "# How-tos") {
		t.Errorf("default index:\n%s", h)
	}
	// The home is the overview: the skeleton, with a link to every section filled in.
	ov := read(t, target, "index.md")
	for _, w := range []string{"# My Docs", "Zed is a thing.", "[Getting started](getting-started/index.md)", "[Releases](releases/index.md)"} {
		if !strings.Contains(ov, w) {
			t.Errorf("home lacks %q:\n%s", w, ov)
		}
	}
	// The file section is one page.
	if a := read(t, target, "about.md"); strings.Contains(a, "title:") || !strings.Contains(a, "# About us") {
		t.Errorf("file section:\n%s", a)
	}
}

func TestSectionsPathRulesAndConfig(t *testing.T) {
	target, _ := buildSections(t, sectionsManifest, nil)
	cfg := read(t, target, ".zenmd.yml")
	for _, w := range []string{"layout: docs", "templates:", `"getting-started/**": tutorial`, `"how-tos/**": how-to`, `"releases/**": release-notes`} {
		if !strings.Contains(cfg, w) {
			t.Errorf(".zenmd.yml lacks %q:\n%s", w, cfg)
		}
	}
	// The generated file must load without warnings (templates: is a known key in a folder file).
	// (checked in engine/config; here the order of rules follows the sections)
	if strings.Index(cfg, "getting-started/**") > strings.Index(cfg, "releases/**") {
		t.Error("rules out of section order")
	}
}

func TestSectionsMergeWithOwnZenmd(t *testing.T) {
	target, _ := buildSections(t, sectionsManifest, map[string]string{".zenmd.yml": "version: 1\nplugins:\n  codeblock: true\n"})
	cfg := read(t, target, ".zenmd.yml")
	if !strings.Contains(cfg, "plugins:") || !strings.Contains(cfg, "layout: docs") || !strings.Contains(cfg, `"how-tos/**": how-to`) {
		t.Errorf("merge:\n%s", cfg)
	}
	if strings.Count(cfg, "version: 1") != 1 {
		t.Errorf("version repeated:\n%s", cfg)
	}
}

func TestSectionsStartingPages(t *testing.T) {
	target, _ := buildSections(t, sectionsManifest, nil)
	// Written from the section template's skeleton, placeholders filled.
	in := read(t, target, "getting-started/installation.md")
	for _, w := range []string{"# Installation", "By Ana for Zed on 2026-11-17.", "## Steps"} {
		if !strings.Contains(in, w) {
			t.Errorf("installation lacks %q:\n%s", w, in)
		}
	}
	if strings.Contains(in, "{{") {
		t.Errorf("placeholder left:\n%s", in)
	}
	// A page with its own layout keeps it and skips the section's template.
	pitch := read(t, target, "pitch.md")
	if !strings.Contains(pitch, "# Zed in five slides") || strings.Contains(pitch, "title:") || !strings.Contains(pitch, "layout: slides") || !strings.Contains(pitch, "template: false") {
		t.Errorf("slides page:\n%s", pitch)
	}
	if strings.Contains(pitch, "Zed is a thing") || !strings.Contains(pitch, "\n---\n") {
		t.Errorf("slides page body:\n%s", pitch)
	}
}

func TestSectionsNewestFirstAndSet(t *testing.T) {
	target, _ := buildSections(t, sectionsManifest, nil)
	idx := read(t, target, "releases/index.md")
	if !strings.Contains(idx, "nav:") || !strings.Contains(idx, "sort: newest-first") {
		t.Errorf("releases index:\n%s", idx)
	}
	rel := read(t, target, "releases/0.1.0.md")
	if strings.Contains(rel, "title:") || strings.Contains(rel, "\n# ") {
		t.Errorf("a release page has no title: and no H1:\n%s", rel)
	}
	for _, w := range []string{"layout: release", `version: "0.1.0"`, "date: 2026-11-17", "name: First release", "## Added"} {
		if !strings.Contains(rel, w) {
			t.Errorf("release lacks %q:\n%s", w, rel)
		}
	}
	// Other indexes have no nav.
	if strings.Contains(read(t, target, "how-tos/index.md"), "nav:") {
		t.Error("nav on a section without order")
	}
}

// An index links only what the sidebar would not find by itself: nothing in a section with an order, whose
// index takes its folder's pages, and not a page that the index of its own subfolder lists.
func TestIndexLinksOnlyWhatItMust(t *testing.T) {
	m := strings.Replace(sectionsManifest, "      - { file: installation.md, title: Installation }\n", `      - { file: installation.md, title: Installation }
      - { file: mac/index.md, title: On a Mac }
      - { file: mac/brew.md, title: With Homebrew }
      - { file: linux/apt.md, title: With apt }
`, 1)
	target, _ := buildSections(t, m, nil)
	if idx := read(t, target, "releases/index.md"); strings.Contains(idx, "](") {
		t.Errorf("links in an index with an order:\n%s", idx)
	}
	idx := read(t, target, "getting-started/index.md")
	for _, w := range []string{"(installation.md)", "(mac/index.md)", "(linux/apt.md)"} {
		if !strings.Contains(idx, w) {
			t.Errorf("no link %s:\n%s", w, idx)
		}
	}
	if strings.Contains(idx, "brew.md") {
		t.Errorf("mac/index.md lists brew.md, and so does the section's index:\n%s", idx)
	}
}

func TestSectionsCopyPageTemplates(t *testing.T) {
	target, _ := buildSections(t, sectionsManifest, nil)
	if got := read(t, target, ".zen/templates/tutorial.yml"); !strings.Contains(got, "id: tutorial") || !strings.Contains(got, "{{title}}") {
		t.Errorf("template copied wrong (it keeps its own placeholders):\n%s", got)
	}
	// The blueprint's own copy wins over the built-in one.
	target, _ = buildSections(t, sectionsManifest, map[string]string{".zen/templates/how-to.yml": "id: how-to\nname: Mine\nlayout: docs\nskeleton: |\n  # {{title}}\n\n  MINE\n"})
	if got := read(t, target, ".zen/templates/how-to.yml"); !strings.Contains(got, "name: Mine") {
		t.Errorf("own template replaced:\n%s", got)
	}
}

func TestSectionsErrors(t *testing.T) {
	fixedDate(t)
	cases := map[string]string{
		"unknown page template": strings.Replace(sectionsManifest, "template: how-to", "template: nosuch", 1),
		"both folder and file":  "id: d\nname: D\nsections:\n  - { id: a, title: A, folder: a, file: a.md }\n",
		"neither":               "id: d\nname: D\nsections:\n  - { id: a, title: A }\n",
		"path escape":           "id: d\nname: D\nsections:\n  - { id: a, title: A, folder: ../a }\n",
		"duplicate id":          "id: d\nname: D\nsections:\n  - { id: a, title: A, folder: a }\n  - { id: a, title: B, folder: b }\n",
		"bad order":             "id: d\nname: D\nsections:\n  - { id: a, title: A, folder: a, order: sideways }\n",
		"unknown key":           "id: d\nname: D\nsections:\n  - { id: a, title: A, folder: a, colour: red }\n",
		"page escapes":          "id: d\nname: D\nsections:\n  - { id: a, title: A, folder: a, pages: [ { file: ../x.md, title: X } ] }\n",
	}
	for name, m := range cases {
		files := map[string]string{"CONTRIBUTING.md": "x"}
		dir := t.TempDir()
		root := filepath.Join(dir, "blueprints", "docs")
		put(t, root, map[string]string{"blueprint.yml": m, "CONTRIBUTING.md": files["CONTRIBUTING.md"]})
		list, _ := List(dir)
		if len(list) != 1 {
			t.Fatalf("%s: %v", name, list)
		}
		tp := list[0]
		tp.PageSource = pageTemplates()
		if tp.Err == "" { // the error may come at create time
			if _, err := Create(tp, filepath.Join(t.TempDir(), "x"), nil); err == nil {
				t.Errorf("%s: accepted", name)
			}
		}
	}
}

func TestLegacyTemplateYml(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "blueprints", "old")
	put(t, root, map[string]string{"template.yml": "id: old\nname: Old\n", "README.md": "# {{title}}\n"})
	list, _ := List(dir)
	if len(list) != 1 || list[0].Err != "" || list[0].ID != "old" {
		t.Fatalf("legacy template.yml is read: %+v", list)
	}
	target := filepath.Join(t.TempDir(), "x")
	if _, err := Create(list[0], target, nil); err != nil {
		t.Fatal(err)
	}
	if got := walk(t, target); len(got) != 1 || got[0] != "README.md" {
		t.Errorf("files %v", got)
	}
	// blueprint.yml wins when both exist.
	put(t, root, map[string]string{"blueprint.yml": "id: old\nname: New name\n"})
	if list, _ = List(dir); list[0].Name != "New name" {
		t.Errorf("blueprint.yml should win: %+v", list[0])
	}
}

func TestNewBlueprint(t *testing.T) {
	dir := t.TempDir()
	out, err := New(dir, nil, "mine", "")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(out) != "mine" {
		t.Errorf("folder %s", out)
	}
	text := read(t, out, "blueprint.yml")
	for _, w := range []string{"id: mine", "name:", "sections:", "# "} {
		if !strings.Contains(text, w) {
			t.Errorf("blueprint.yml lacks %q:\n%s", w, text)
		}
	}
	if !strings.Contains(text, `default: "{{user}}"`) {
		t.Errorf("the starter's author should start with the account's name:\n%s", text)
	}
	// The file is valid and listed, and builds.
	list, _ := List(dir)
	if len(list) != 1 || list[0].Err != "" || list[0].ID != "mine" {
		t.Fatalf("listed: %+v", list)
	}
	list[0].PageSource = pageTemplates()
	if _, err := Create(list[0], filepath.Join(t.TempDir(), "site"), nil); err != nil {
		t.Errorf("the starter blueprint builds: %v", err)
	}
	// Never overwrites; bad ids are refused.
	if _, err := New(dir, nil, "mine", ""); err == nil {
		t.Error("overwrote")
	}
	if _, err := New(dir, nil, "../x", ""); err == nil {
		t.Error("bad id accepted")
	}
	// --from copies another blueprint under a new id.
	b := builtinsFS("1.0.0")
	out, err = New(dir, b, "tech2", "techdocs")
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, out, "blueprint.yml"); !strings.Contains(got, "id: tech2") || strings.Contains(got, "id: techdocs") {
		t.Errorf("from: %s", got)
	}
	if read(t, out, "README.md") != "# {{title}}\n" {
		t.Error("from: files not copied")
	}
	if _, err := New(dir, b, "x2", "nosuch"); err == nil || !strings.Contains(err.Error(), "nosuch") {
		t.Errorf("unknown --from: %v", err)
	}
}

// A section with `when: <ask key>` is made only when that boolean ask is true.
const whenManifest = `id: docs
name: Docs
version: 1.0.0
ask:
  title: { label: Site title, default: "{{folder}}" }
  api:   { label: "Add an API reference", type: boolean, default: false }
layout: docs
home:
  title: "{{title}}"
  template: overview
sections:
  - id: how-tos
    title: How-tos
    folder: how-tos
    template: how-to
  - id: api
    title: API
    folder: api
    template: tutorial
    when: api
    index: { layout: landing, tagline: "Every endpoint" }
    pages:
      - { file: reference.md, title: Reference }
  - id: about
    title: About us
    file: about.md
    when: api
templates: [overview, tutorial, how-to]
`

func buildWhen(t *testing.T, vals map[string]string) (string, error) {
	t.Helper()
	fixedDate(t)
	tp := tmpl(t, t.TempDir(), "docs", whenManifest, map[string]string{"api/openapi.yaml": "openapi: 3.0.0\n", "api/extra/notes.txt": "n", "README-keep.txt": "k"})
	tp.PageSource = pageTemplates()
	target := filepath.Join(t.TempDir(), "My Docs")
	v := map[string]string{"title": "My Docs"}
	for k, x := range vals {
		v[k] = x
	}
	_, err := Create(tp, target, v)
	return target, err
}

func TestSectionWhen(t *testing.T) {
	for name, vals := range map[string]map[string]string{"absent": nil, "false": {"api": "false"}, "no": {"api": "no"}, "empty": {"api": ""}} {
		target, err := buildWhen(t, vals)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := strings.Join(walk(t, target), "\n")
		for _, bad := range []string{"api/", "about.md"} {
			if strings.Contains(got, bad) {
				t.Errorf("%s: %s written:\n%s", name, bad, got)
			}
		}
		for _, want := range []string{"how-tos/index.md", "README-keep.txt"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: %s missing:\n%s", name, want, got)
			}
		}
		home := read(t, target, "index.md")
		if strings.Contains(home, "API") || strings.Contains(home, "about.md") {
			t.Errorf("%s: home links the section:\n%s", name, home)
		}
		if strings.Contains(read(t, target, ".zenmd.yml"), "api/") {
			t.Errorf("%s: a path rule for the section", name)
		}
	}
	for name, v := range map[string]string{"true": "true", "yes": "yes", "True": "True", "on": "on", "1": "1"} {
		target, err := buildWhen(t, map[string]string{"api": v})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := strings.Join(walk(t, target), "\n")
		for _, want := range []string{"api/index.md", "api/reference.md", "api/openapi.yaml", "api/extra/notes.txt", "about.md", "how-tos/index.md"} {
			if !strings.Contains("\n"+got+"\n", "\n"+want+"\n") {
				t.Errorf("%s: %s missing:\n%s", name, want, got)
			}
		}
		if home := read(t, target, "index.md"); !strings.Contains(home, "[API](api/index.md)") {
			t.Errorf("%s: home lacks the link:\n%s", name, home)
		}
		if !strings.Contains(read(t, target, ".zenmd.yml"), `"api/**": tutorial`) {
			t.Errorf("%s: no path rule", name)
		}
	}
	// a boolean ask takes true or false only
	if _, err := buildWhen(t, map[string]string{"api": "maybe"}); err == nil || !strings.Contains(err.Error(), "api") {
		t.Errorf("api=maybe: %v", err)
	}
}

func TestBooleanAsk(t *testing.T) {
	m, err := ParseManifest([]byte(whenManifest))
	if err != nil {
		t.Fatal(err)
	}
	var api *Ask
	for i := range m.Ask {
		if m.Ask[i].Key == "api" {
			api = &m.Ask[i]
		}
	}
	if api == nil || api.Type != "boolean" || api.Default != "false" || api.Label != "Add an API reference" {
		t.Errorf("api ask: %+v", api)
	}
	if m.Sections[1].When != "api" || m.Sections[0].When != "" {
		t.Errorf("when: %+v", m.Sections)
	}
	for name, src := range map[string]string{
		"unknown type":     "id: a\nname: A\nask:\n  x: { type: banana }\n",
		"when unknown":     "id: a\nname: A\nsections:\n  - { id: s, title: S, folder: s, when: nope }\n",
		"when not boolean": "id: a\nname: A\nask:\n  x: { label: X }\nsections:\n  - { id: s, title: S, folder: s, when: x }\n",
		"bad default":      "id: a\nname: A\nask:\n  x: { type: boolean, default: maybe }\n",
	} {
		if _, err := ParseManifest([]byte(src)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// A page with `when: <ask key>` is made only when that boolean ask is true, and the index does not link it.
// A page with `example: true` says so in frontmatter and in a comment on the first line of its frontmatter.
const pageWhenManifest = `id: docs
name: Docs
version: 1.0.0
ask:
  title:    { label: Site title, default: "{{folder}}" }
  examples: { label: "Include example pages", type: boolean, default: true }
layout: docs
home:
  title: "{{title}}"
  template: overview
sections:
  - id: how-tos
    title: How-tos
    folder: how-tos
    template: how-to
    index: { layout: landing }
    pages:
      - { file: real.md, title: A real page }
      - { file: example-task.md, title: Do one task, when: examples, example: true }
  - id: releases
    title: Releases
    folder: releases
    template: release-notes
    pages:
      - { file: v0.1.0.md, title: v0.1.0, when: examples, example: true, set: { version: 0.1.0 } }
templates: [overview, how-to, release-notes]
`

func buildPageWhen(t *testing.T, vals map[string]string) string {
	t.Helper()
	fixedDate(t)
	tp := tmpl(t, t.TempDir(), "docs", pageWhenManifest, map[string]string{})
	tp.PageSource = pageTemplates()
	target := filepath.Join(t.TempDir(), "My Docs")
	v := map[string]string{"title": "My Docs"}
	for k, x := range vals {
		v[k] = x
	}
	if _, err := Create(tp, target, v); err != nil {
		t.Fatal(err)
	}
	return target
}

func TestPageWhenExamplesOff(t *testing.T) {
	target := buildPageWhen(t, map[string]string{"examples": "false"})
	got := "\n" + strings.Join(walk(t, target), "\n") + "\n"
	for _, gone := range []string{"how-tos/example-task.md", "releases/v0.1.0.md"} {
		if strings.Contains(got, "\n"+gone+"\n") {
			t.Errorf("%s was made:%s", gone, got)
		}
	}
	for _, want := range []string{"how-tos/real.md", "how-tos/index.md", "releases/index.md"} {
		if !strings.Contains(got, "\n"+want+"\n") {
			t.Errorf("%s missing:%s", want, got)
		}
	}
	if idx := read(t, target, "how-tos/index.md"); strings.Contains(idx, "example-task") || !strings.Contains(idx, "(real.md)") {
		t.Errorf("how-tos index:\n%s", idx)
	}
	if idx := read(t, target, "releases/index.md"); strings.Contains(idx, "v0.1.0") {
		t.Errorf("releases index links a page that is not made:\n%s", idx)
	}
}

func TestPageWhenExamplesOn(t *testing.T) {
	for _, vals := range []map[string]string{nil, {"examples": "true"}} {
		target := buildPageWhen(t, vals)
		ex := read(t, target, "how-tos/example-task.md")
		if !strings.HasPrefix(ex, "---\n"+ExampleNote+"\nexample: true\n---\n# Do one task\n") {
			t.Errorf("example page:\n%s", ex)
		}
		rel := read(t, target, "releases/v0.1.0.md")
		if !strings.Contains(rel, "---\n"+ExampleNote+"\nlayout: release\n") {
			t.Errorf("release example:\n%s", rel)
		}
		if real := read(t, target, "how-tos/real.md"); strings.Contains(real, "example") {
			t.Errorf("a real page is marked:\n%s", real)
		}
		if idx := read(t, target, "how-tos/index.md"); !strings.Contains(idx, "(example-task.md)") {
			t.Errorf("index:\n%s", idx)
		}
	}
}

func TestPageWhenParse(t *testing.T) {
	m, err := ParseManifest([]byte(pageWhenManifest))
	if err != nil {
		t.Fatal(err)
	}
	p := m.Sections[0].Pages
	if p[0].When != "" || p[0].Example || p[1].When != "examples" || !p[1].Example {
		t.Errorf("pages: %+v", p)
	}
	for name, src := range map[string]string{
		"page when unknown":     "id: a\nname: A\nsections:\n  - { id: s, title: S, folder: s, pages: [ { file: a.md, when: nope } ] }\n",
		"page when not boolean": "id: a\nname: A\nask:\n  x: { label: X }\nsections:\n  - { id: s, title: S, folder: s, pages: [ { file: a.md, when: x } ] }\n",
		"page when bad key":     "id: a\nname: A\nask:\n  x: { type: boolean }\nsections:\n  - { id: s, title: S, folder: s, pages: [ { file: a.md, when: \"../x\" } ] }\n",
		"example not boolean":   "id: a\nname: A\nsections:\n  - { id: s, title: S, folder: s, pages: [ { file: a.md, example: maybe } ] }\n",
	} {
		if _, err := ParseManifest([]byte(src)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

const pageTemplateManifest = `id: docs
name: Docs
version: 1.0.0
ask:
  title: { label: Site title, default: "{{folder}}" }
  api:   { label: API, type: boolean, default: false }
layout: docs
sections:
  - id: reference
    title: Reference
    folder: reference
    template: how-to
    pages:
      - { file: config.md, title: Configuration }
      - { file: api.md, title: API reference, template: tutorial, when: api, files: [openapi.yaml] }
templates: [how-to, tutorial]
`

func buildPageTemplate(t *testing.T, manifest string, vals map[string]string) (string, error) {
	t.Helper()
	fixedDate(t)
	dir := t.TempDir()
	root := filepath.Join(dir, "blueprints", "docs")
	put(t, root, map[string]string{"blueprint.yml": manifest, "reference/openapi.yaml": "openapi: 3.0.0\n"})
	list, _ := List(dir)
	if len(list) != 1 {
		t.Fatalf("%v", list)
	}
	tp := list[0]
	tp.PageSource = pageTemplates()
	if tp.Err != "" {
		return "", errString(tp.Err)
	}
	target := filepath.Join(t.TempDir(), "My Docs")
	v := map[string]string{"title": "My Docs", "author": "Ana", "product": "Zed"}
	for k, x := range vals {
		v[k] = x
	}
	_, err := Create(tp, target, v)
	return target, err
}

type errString string

func (e errString) Error() string { return string(e) }

func TestPageTemplate(t *testing.T) {
	target, err := buildPageTemplate(t, pageTemplateManifest, map[string]string{"api": "true"})
	if err != nil {
		t.Fatal(err)
	}
	api := read(t, target, "reference/api.md")
	if !strings.Contains(api, "template: tutorial") || !strings.Contains(api, "## Steps") || !strings.Contains(api, "By Ana for") {
		t.Errorf("api.md:\n%s", api)
	}
	if cfg := read(t, target, "reference/config.md"); strings.Contains(cfg, "template:") || strings.Contains(cfg, "## Steps") {
		t.Errorf("config.md follows the section's template, not the page's:\n%s", cfg)
	}
	if idx := read(t, target, "reference/index.md"); !strings.Contains(idx, "(api.md)") {
		t.Errorf("index:\n%s", idx)
	}
}

func TestPageTemplateAndLayout(t *testing.T) {
	m := strings.Replace(pageTemplateManifest, "template: tutorial, when", "template: tutorial, layout: slides, when", 1)
	if _, err := buildPageTemplate(t, m, nil); err == nil {
		t.Error("layout and template together were accepted")
	}
}

func TestPageTemplateUnknown(t *testing.T) {
	m := strings.Replace(pageTemplateManifest, "template: tutorial, when", "template: nosuch, when", 1)
	m = strings.Replace(m, "templates: [how-to, tutorial]", "templates: [how-to, tutorial, nosuch]", 1)
	_, err := buildPageTemplate(t, m, map[string]string{"api": "true"})
	if err == nil || !strings.Contains(err.Error(), "nosuch") {
		t.Errorf("err = %v", err)
	}
}

func TestPageTemplateNotCopied(t *testing.T) {
	m := strings.Replace(pageTemplateManifest, "templates: [how-to, tutorial]", "templates: [how-to]", 1)
	_, err := buildPageTemplate(t, m, nil)
	if err == nil || !strings.Contains(err.Error(), "api.md") || !strings.Contains(err.Error(), "tutorial") {
		t.Errorf("err = %v", err)
	}
}

func TestPageFiles(t *testing.T) {
	on, err := buildPageTemplate(t, pageTemplateManifest, map[string]string{"api": "true"})
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, on, "reference/openapi.yaml"); !strings.Contains(got, "openapi: 3.0.0") {
		t.Errorf("openapi.yaml:\n%s", got)
	}
	off, err := buildPageTemplate(t, pageTemplateManifest, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := "\n" + strings.Join(walk(t, off), "\n") + "\n"
	for _, gone := range []string{"reference/api.md", "reference/openapi.yaml"} {
		if strings.Contains(got, "\n"+gone+"\n") {
			t.Errorf("%s made without the page:%s", gone, got)
		}
	}
	if !strings.Contains(got, "\nreference/config.md\n") {
		t.Errorf("config.md missing:%s", got)
	}
}

func TestPageFilesMissing(t *testing.T) {
	for _, f := range []string{"nosuch.yaml", "../x", "/etc/passwd"} {
		m := strings.Replace(pageTemplateManifest, "files: [openapi.yaml]", "files: ["+f+"]", 1)
		if _, err := buildPageTemplate(t, m, map[string]string{"api": "true"}); err == nil {
			t.Errorf("files: [%s] accepted", f)
		}
	}
}

// files: on a home page is refused rather than ignored; a template: must be listed in templates:.
func TestHomePageTemplateRefused(t *testing.T) {
	for m, want := range map[string]string{
		"id: x\nname: X\nhome:\n  title: T\n  pages:\n    - { file: a.md, template: how-to }\n": "must be listed in templates:",
		"id: x\nname: X\nhome:\n  title: T\n  pages:\n    - { file: a.md, files: [b.txt] }\n":   "section pages only",
	} {
		if _, err := ParseManifest([]byte(m)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: err = %v", m, err)
		}
	}
	if _, err := ParseManifest([]byte("id: x\nname: X\nhome:\n  title: T\n  pages:\n    - { file: a.md, template: how-to }\ntemplates: [how-to]\n")); err != nil {
		t.Errorf("a listed template on a home page: %v", err)
	}
}

// body: is a starting page's text in place of the skeleton; the template still gives the frontmatter.
func TestPageBody(t *testing.T) {
	m := strings.Replace(sectionsManifest, "{ file: \"0.1.0.md\", title: \"First release\", set: { version: 0.1.0, name: First release } }",
		"{ file: \"0.1.0.md\", title: \"First release\", example: true, set: { version: 0.1.0 }, body: \"# {{title}} {{version}}\\n\\nOf {{product}}.\\n\" }", 1)
	target, _ := buildSections(t, m, nil)
	got := read(t, target, "releases/0.1.0.md")
	for _, w := range []string{"layout: release", "date: 2026-11-17", ExampleNote, "\n---\n# First release 0.1.0\n\nOf Zed.\n"} {
		if !strings.Contains(got, w) {
			t.Errorf("no %q in:\n%s", w, got)
		}
	}
	if strings.Contains(got, "## Added") {
		t.Errorf("the skeleton is still there:\n%s", got)
	}
}
