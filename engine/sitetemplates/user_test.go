package sitetemplates

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"gopkg.in/yaml.v3"
)

// fakeAccount makes the account of "this computer" a stub: the test never sees the real one.
func fakeAccount(t *testing.T, name string, err error, os string) {
	t.Helper()
	oldLookup, oldOS := LookupName, goos
	LookupName = func() (string, error) { return name, err }
	goos = os
	t.Cleanup(func() { LookupName, goos = oldLookup, oldOS })
}

func TestUserName(t *testing.T) {
	long := strings.Repeat("Ab ", 100)
	cases := []struct {
		what, raw, os, want string
		err                 error
	}{
		{"plain", "Ada Lovelace", "darwin", "Ada Lovelace", nil},
		{"trimmed", "  Ada Lovelace \t", "darwin", "Ada Lovelace", nil},
		{"control characters and line breaks", "Ada\x00 Love\x07lace\r\n", "darwin", "Ada Lovelace", nil},
		{"line break inside", "Ada\nLovelace", "darwin", "AdaLovelace", nil},
		{"linux keeps the part before the first comma", "Ada Lovelace,Room 4,555-0100,,", "linux", "Ada Lovelace", nil},
		{"darwin keeps commas", "Lovelace, Ada", "darwin", "Lovelace, Ada", nil},
		{"linux empty before the comma", ",Room 4", "linux", "the team", nil},
		{"empty", "", "darwin", "the team", nil},
		{"blank", " \t\n", "linux", "the team", nil},
		{"lookup fails", "Ada Lovelace", "darwin", "the team", errors.New("no such user")},
		{"braces cannot make a placeholder", "Ada {{title}} Lovelace", "darwin", "Ada title Lovelace", nil},
	}
	for _, c := range cases {
		fakeAccount(t, c.raw, c.err, c.os)
		if got := UserName(); got != c.want {
			t.Errorf("%s: %q, want %q", c.what, got, c.want)
		}
	}
	fakeAccount(t, long, nil, "darwin")
	if got := UserName(); len([]rune(got)) > 100 || got == "the team" || !strings.HasPrefix(got, "Ab Ab") || got != strings.TrimSpace(got) {
		t.Errorf("a long name is cut to 100 characters and trimmed: %d %q", len([]rune(got)), got)
	}
}

func TestFillUser(t *testing.T) {
	fakeAccount(t, "Ada Lovelace", nil, "darwin")
	if got := FillUser("{{user}}"); got != "Ada Lovelace" {
		t.Errorf("FillUser: %q", got)
	}
	if got := FillUser("by {{user}} in {{folder}}"); got != "by Ada Lovelace in {{folder}}" {
		t.Errorf("other placeholders are left to their own: %q", got)
	}
	if got := FillUser("the team"); got != "the team" {
		t.Errorf("no placeholder: %q", got)
	}
}

func TestCreateUserDefault(t *testing.T) {
	fixedDate(t)
	fakeAccount(t, "Ada Lovelace", nil, "darwin")
	dir := t.TempDir()
	tp := tmpl(t, dir, "demo", "id: demo\nname: Demo\nversion: 1.0.0\nask:\n  title: { label: Title, default: \"{{folder}}\" }\n  author: { label: Author, default: \"{{user}}\" }\n",
		map[string]string{"a.md": "By {{author}}. Raw: {{user}}\n"})
	out := t.TempDir() + "/site"
	if _, err := Create(tp, out, nil); err != nil {
		t.Fatal(err)
	}
	// {{user}} is for an ask's default only: in a file it stays as any unknown name does.
	if got := read(t, out, "a.md"); got != "By Ada Lovelace. Raw: {{user}}\n" {
		t.Errorf("a.md: %q", got)
	}
	// A typed value wins.
	out2 := t.TempDir() + "/site"
	if _, err := Create(tp, out2, map[string]string{"author": "Grace"}); err != nil {
		t.Fatal(err)
	}
	if got := read(t, out2, "a.md"); !strings.HasPrefix(got, "By Grace.") {
		t.Errorf("typed: %q", got)
	}
}

func TestCreateUserFallbackAndCombined(t *testing.T) {
	fakeAccount(t, "", nil, "darwin")
	dir := t.TempDir()
	tp := tmpl(t, dir, "demo", "id: demo\nname: Demo\nversion: 1.0.0\nask:\n  author: { label: Author, default: \"{{user}}\" }\n  owner: { label: Owner, default: \"{{author}} ({{user}})\" }\n",
		map[string]string{"a.md": "{{author}}|{{owner}}\n"})
	out := t.TempDir() + "/site"
	if _, err := Create(tp, out, nil); err != nil {
		t.Fatal(err)
	}
	if got := read(t, out, "a.md"); got != "the team|the team (the team)\n" {
		t.Errorf("fallback: %q", got)
	}
}

func TestUserIsReserved(t *testing.T) {
	_, err := ParseManifest([]byte("id: x\nname: X\nversion: 1.0.0\nask:\n  user: { label: User }\n"))
	if err == nil || !strings.Contains(err.Error(), "user") {
		t.Errorf("an ask named user must be refused: %v", err)
	}
}

// A name with quotes, a colon, # or a placeholder is inserted safely and never expanded twice.
func TestUserNameIsSafeWhereInserted(t *testing.T) {
	names := []string{`Ada "The Countess" Lovelace`, `Lovelace: Ada # first`, `O'Neil - note: {x}`, `- Ada`, `yes`, `Ada {{title}}`}
	manifest := "id: docs\nname: Docs\nversion: 1.0.0\nask:\n  title: { label: Title, default: Secret }\n  author: { label: Author, default: \"{{user}}\" }\nlayout: docs\nsections:\n  - id: s\n    title: S\n    folder: s\n    template: note\n    pages: [ { file: a.md, title: A, set: { owner: \"{{author}}\" } } ]\ntemplates: [note]\n"
	for _, name := range names {
		fakeAccount(t, name, nil, "darwin")
		fixedDate(t)
		tp := tmpl(t, t.TempDir(), "docs", manifest, nil)
		tp.PageSource = pageTemplates()
		tp.PageSource.(fstest.MapFS)["note.yml"] = &fstest.MapFile{Data: []byte("id: note\nname: Note\nlayout: docs\nfields:\n  title: { required: true }\n  owner: {}\nskeleton: |\n  # {{title}}\n\n  By {{author}}.\n")}
		out := filepath.Join(t.TempDir(), "site")
		if _, err := Create(tp, out, nil); err != nil {
			t.Fatalf("%q: %v", name, err)
		}
		page := read(t, out, "s/a.md")
		parts := strings.SplitN(page, "---\n", 3)
		if len(parts) < 3 {
			t.Fatalf("%q: no frontmatter:\n%s", name, page)
		}
		var meta map[string]any
		if err := yaml.Unmarshal([]byte(parts[1]), &meta); err != nil {
			t.Fatalf("%q: frontmatter is not YAML: %v\n%s", name, err, parts[1])
		}
		want := UserName()
		if owner, _ := meta["owner"].(string); owner != want {
			t.Errorf("%q: owner %q, want %q\n%s", name, owner, want, parts[1])
		}
		if !strings.Contains(parts[2], "By "+want+".") || strings.Contains(page, "Secret") {
			t.Errorf("%q: body, or the name was expanded a second time:\n%s", name, page)
		}
	}
}
