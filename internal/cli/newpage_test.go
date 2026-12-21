package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newPageDir(t *testing.T) string {
	t.Helper()
	h := home(t)
	dir := filepath.Join(h, "project") // below the home folder, so the .zenmd.yml marks the folder
	files := map[string]string{
		".zenmd.yml":         "templates:\n  \"guides/**\": how-to\n  \"releases/**\": release-notes\n",
		"README.md":          "# Home\n",
		"releases/v0.1.0.md": "---\nlayout: release\nversion: \"0.1.0\"\n---\n",
	}
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func pageText(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestNewPageWithATemplate(t *testing.T) {
	dir := newPageDir(t)
	r := run(t, dir, nil, "new", "page", "notes/decision-1", "--template", "adr", "--title", "Use Postgres")
	if r.code != 0 || strings.TrimSpace(r.stdout) != "notes/decision-1.md" {
		t.Fatalf("code %d out %q err %q", r.code, r.stdout, r.stderr)
	}
	got := pageText(t, dir, "notes/decision-1.md")
	if !strings.Contains(got, "# Use Postgres\n") || !strings.Contains(got, "## Consequences") || strings.Contains(got, "title:") {
		t.Errorf("page:\n%s", got)
	}
}

func TestNewPageFollowsThePathRule(t *testing.T) {
	dir := newPageDir(t)
	if r := run(t, dir, nil, "new", "page", "guides/deploy"); r.code != 0 {
		t.Fatalf("%+v", r)
	}
	if got := pageText(t, dir, "guides/deploy.md"); !strings.Contains(got, "## Steps") {
		t.Errorf("how-to by rule:\n%s", got)
	}
	r := run(t, dir, nil, "new", "page", "releases/v0.2.0")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	got := pageText(t, dir, "releases/v0.2.0.md")
	if !strings.Contains(got, "version: \"0.2.0\"\n") || !strings.Contains(got, "layout: release") || !strings.Contains(got, "date: ") {
		t.Errorf("release by rule:\n%s", got)
	}
	// --template none-like: an explicit template beats the rule; with the rule's folder index there is none.
	if r := run(t, dir, nil, "new", "page", "guides/index"); r.code != 0 || strings.Contains(pageText(t, dir, "guides/index.md"), "## Steps") {
		t.Errorf("a rule is for entries, not the home: %+v", r)
	}
}

func TestNewPageSetsAndRelativePath(t *testing.T) {
	dir := newPageDir(t)
	if err := os.MkdirAll(filepath.Join(dir, "blog"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := run(t, filepath.Join(dir, "blog"), nil, "new", "page", "hello", "--template", "post", "--set", "author=Ada")
	if r.code != 0 || strings.TrimSpace(r.stdout) != "blog/hello.md" {
		t.Fatalf("code %d out %q err %q", r.code, r.stdout, r.stderr)
	}
	if got := pageText(t, dir, "blog/hello.md"); !strings.Contains(got, "author: Ada\n") || !strings.Contains(got, "layout: post") {
		t.Errorf("page:\n%s", got)
	}
}

func TestNewPageErrors(t *testing.T) {
	dir := newPageDir(t)
	for name, c := range map[string]struct {
		args []string
		code int
		want string
	}{
		"no path":          {[]string{"new", "page"}, 2, "path"},
		"no subcommand":    {[]string{"new"}, 2, "page"},
		"other subcommand": {[]string{"new", "site"}, 2, "page"},
		"two paths":        {[]string{"new", "page", "a", "b"}, 2, "one"},
		"bad set":          {[]string{"new", "page", "a", "--set", "nokey"}, 2, "key=value"},
		"no value":         {[]string{"new", "page", "a", "--template"}, 2, "--template"},
		"unknown option":   {[]string{"new", "page", "a", "--nope"}, 2, "--nope"},
		"unknown template": {[]string{"new", "page", "a", "--template", "nope"}, 2, "nope"},
		"outside":          {[]string{"new", "page", "../x"}, 1, "inside"},
		"exists":           {[]string{"new", "page", "README"}, 1, "already exists"},
		"extension":        {[]string{"new", "page", "a.txt"}, 1, ".md"},
		"unknown field":    {[]string{"new", "page", "a", "--template", "post", "--set", "zzz=1"}, 1, "zzz"},
	} {
		r := run(t, dir, nil, c.args...)
		if r.code != c.code || !strings.Contains(r.stderr, c.want) {
			t.Errorf("%s: code %d (want %d), stderr %q (want %q)", name, r.code, c.code, r.stderr, c.want)
		}
	}
	if pageText(t, dir, "README.md") != "# Home\n" {
		t.Error("an existing page was replaced")
	}
}

func TestNewPageIsInTheHelp(t *testing.T) {
	r := run(t, t.TempDir(), nil, "help")
	for _, w := range []string{"zenmd new page <path>", "--template <id>"} {
		if !strings.Contains(r.stdout, w) {
			t.Errorf("help lacks %q", w)
		}
	}
}
