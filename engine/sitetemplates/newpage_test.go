package sitetemplates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins/pagetemplates"
	"github.com/zenmark-org/zenmd/engine/config"
)

func newPage(t *testing.T, folder string, o NewPageOptions) (string, error) {
	t.Helper()
	o.Folder, o.Builtins = folder, pagetemplates.FS
	return NewPage(o)
}

func TestNewPageFromTemplateID(t *testing.T) {
	fixedDate(t)
	dir := t.TempDir()
	rel, err := newPage(t, dir, NewPageOptions{Path: "notes/api-decision", Template: "adr"})
	if err != nil || rel != "notes/api-decision.md" {
		t.Fatalf("rel %q err %v", rel, err)
	}
	got := read(t, dir, rel)
	for _, w := range []string{"layout: docs\n", "# Api decision\n", "## Context", "## Consequences", "**Date:** 2026-11-17"} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %q in:\n%s", w, got)
		}
	}
	if strings.Contains(got, "title:") || strings.Contains(got, "{{") {
		t.Errorf("no title: key and no placeholders left:\n%s", got)
	}
}

func TestNewPageWritesLayoutRequiredFieldsAndSkeleton(t *testing.T) {
	fixedDate(t)
	dir := t.TempDir()
	rel, err := newPage(t, dir, NewPageOptions{Path: "blog/hello.md", Template: "post", Title: "Hello, world", Sets: map[string]string{"author": "Ada"}})
	if err != nil {
		t.Fatal(err)
	}
	got := read(t, dir, rel)
	if !strings.HasPrefix(got, "---\nlayout: post\ndate: 2026-11-17\nauthor: Ada\n---\n# Hello, world\n") {
		t.Errorf("got:\n%s", got)
	}
}

func TestNewPageSetsCanFillAnyFieldAndRefuseUnknown(t *testing.T) {
	fixedDate(t)
	dir := t.TempDir()
	if _, err := newPage(t, dir, NewPageOptions{Path: "a", Template: "post", Sets: map[string]string{"nope": "x"}}); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Errorf("unknown field: %v", err)
	}
	rel, err := newPage(t, dir, NewPageOptions{Path: "b", Template: "post", Sets: map[string]string{"date": "2026-01-02", "tags": "a: b"}})
	if err != nil {
		t.Fatal(err)
	}
	got := read(t, dir, rel)
	if !strings.Contains(got, "date: 2026-01-02\n") || !strings.Contains(got, "tags: \"a: b\"\n") {
		t.Errorf("got:\n%s", got)
	}
}

func TestNewPageReleaseVersionFromName(t *testing.T) {
	fixedDate(t)
	dir := t.TempDir()
	rel, err := newPage(t, dir, NewPageOptions{Path: "releases/v0.2.0", Template: "release-notes"})
	if err != nil || rel != "releases/v0.2.0.md" {
		t.Fatalf("rel %q err %v", rel, err)
	}
	got := read(t, dir, rel)
	if !strings.HasPrefix(got, "---\nlayout: release\nversion: \"0.2.0\"\ndate: 2026-11-17\n---\n## Added") {
		t.Errorf("got:\n%s", got)
	}
	if strings.Contains(got, "\n# ") {
		t.Errorf("a release page has no H1:\n%s", got)
	}
	// 1.10 stays 1.10.
	rel, _ = newPage(t, dir, NewPageOptions{Path: "releases/v1.10.0", Template: "release-notes"})
	if !strings.Contains(read(t, dir, rel), "version: \"1.10.0\"\n") {
		t.Errorf("version not quoted")
	}
}

func TestNewPageFollowsThePathRuleButNotForIndexOrReadme(t *testing.T) {
	fixedDate(t)
	dir := t.TempDir()
	put(t, dir, map[string]string{".zenmd.yml": "templates:\n  \"guides/**\": how-to\n"})
	rel, err := newPage(t, dir, NewPageOptions{Path: "guides/deploy"})
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir, rel); !strings.Contains(got, "## Steps") || !strings.Contains(got, "# Deploy\n") {
		t.Errorf("the how-to rule did not apply:\n%s", got)
	}
	// Each in its own folder: on a disk that ignores case (macOS), readme.md is README.md.
	for _, name := range []string{"guides/index", "guides/a/README.md", "guides/b/readme"} {
		rel, err := newPage(t, dir, NewPageOptions{Path: name})
		if err != nil {
			t.Fatal(err)
		}
		if got := read(t, dir, rel); strings.Contains(got, "## Steps") {
			t.Errorf("%s: a path rule is for entries, not the home:\n%s", name, got)
		}
	}
	// An explicit template still applies to a home page.
	rel, _ = newPage(t, dir, NewPageOptions{Path: "guides/sub/index", Template: "readme"})
	if !strings.Contains(read(t, dir, rel), "## Getting started") {
		t.Error("an explicit template applies to index.md")
	}
	// No template and no rule: a plain page.
	rel, _ = newPage(t, dir, NewPageOptions{Path: "other/plain"})
	if got := read(t, dir, rel); got != "# Plain\n" {
		t.Errorf("plain page %q", got)
	}
	// RuleTemplate says what the dialog preselects.
	rules := config.Load("", dir).TemplateRules()
	if RuleTemplate(rules, "guides/x.md") != "how-to" || RuleTemplate(rules, "guides/index.md") != "" || RuleTemplate(rules, "other/x.md") != "" {
		t.Error("RuleTemplate")
	}
}

func TestNewPageFolderTemplateWinsAndLessonOptions(t *testing.T) {
	fixedDate(t)
	dir := t.TempDir()
	put(t, dir, map[string]string{".zen/templates/post.yml": "id: post\nname: Mine\nlayout: wide\nskeleton: |\n  # {{title}}\n\n  mine\n"})
	rel, err := newPage(t, dir, NewPageOptions{Path: "p", Template: "post"})
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir, rel); !strings.Contains(got, "layout: wide") || !strings.Contains(got, "mine") {
		t.Errorf("the folder's own template wins:\n%s", got)
	}
	rel, err = newPage(t, dir, NewPageOptions{Path: "steps/first-lesson", Template: "lesson"})
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir, rel); !strings.Contains(got, "layout: course\nlayoutOptions: { id: first-lesson }\n") {
		t.Errorf("lesson options:\n%s", got)
	}
}

func TestNewPageRefusals(t *testing.T) {
	fixedDate(t)
	dir := t.TempDir()
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Skip(err)
	}
	put(t, dir, map[string]string{"exists.md": "mine\n"})
	cases := map[string]struct{ path, tpl, want string }{
		"outside":   {"../x", "", "inside"},
		"absolute":  {"/etc/x", "", ""}, // made relative, so it lands inside
		"exists":    {"exists", "", "already exists"},
		"extension": {"notes.txt", "", ".md"},
		"hidden":    {".zen/x", "", "dot"},
		"empty":     {"  ", "", "name"},
		"folder":    {"sub/", "", "name"},
		"unknown":   {"u", "nope", "nope"},
		"badid":     {"u", "../../x", "template"},
		"link":      {"link/x", "", "link"},
	}
	for name, c := range cases {
		_, err := newPage(t, dir, NewPageOptions{Path: c.path, Template: c.tpl})
		if c.want == "" {
			if err != nil {
				t.Errorf("%s: %v", name, err)
			}
			continue
		}
		if err == nil || !strings.Contains(strings.ToLower(err.Error()), c.want) {
			t.Errorf("%s: err %v, want %q", name, err, c.want)
		}
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Error("something was written outside the folder")
	}
	if read(t, dir, "exists.md") != "mine\n" {
		t.Error("an existing page was replaced")
	}
}

func TestPageNameRule(t *testing.T) {
	for in, want := range map[string]string{"a": "a.md", "a.md": "a.md", "A.MD": "A.MD", "v0.2.0": "v0.2.0.md", "2026.11": "2026.11.md", "x/y.markdown": "x/y.markdown", `a\b`: "a/b.md"} {
		if got, err := PagePath(in); err != nil || got != want {
			t.Errorf("PagePath(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "a.txt", "../a", "a/../../b", "a/", ".hidden", "a\x00b"} {
		if _, err := PagePath(bad); err == nil {
			t.Errorf("PagePath(%q) should fail", bad)
		}
	}
}

func TestSuggestReleaseName(t *testing.T) {
	dir := t.TempDir()
	if got := SuggestReleaseName(dir, "releases"); got != "releases/v0.1.0" {
		t.Errorf("none yet: %q", got)
	}
	put(t, dir, map[string]string{"releases/v0.1.0.md": "x", "releases/v0.2.3.md": "x", "releases/index.md": "x", "releases/old.md": "---\nversion: \"0.4.1\"\n---\n"})
	if got := SuggestReleaseName(dir, "releases"); got != "releases/v0.5.0" {
		t.Errorf("next minor after the newest: %q", got)
	}
	if got := SuggestReleaseName(dir, ""); got != "v0.1.0" {
		t.Errorf("top folder, none: %q", got)
	}
}

func TestNewPageTemplateNoneIsPlainEvenWithARule(t *testing.T) {
	fixedDate(t)
	dir := t.TempDir()
	put(t, dir, map[string]string{".zenmd.yml": "templates:\n  \"guides/**\": how-to\n"})
	rel, err := newPage(t, dir, NewPageOptions{Path: "guides/plain", Template: "none"})
	if err != nil {
		t.Fatal(err)
	}
	if got := read(t, dir, rel); got != "# Plain\n" {
		t.Errorf("none opts out of the rule: %q", got)
	}
}
