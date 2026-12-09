package plugins

import (
	"strings"
	"testing"
)

func TestMatchGlob(t *testing.T) {
	cases := []struct {
		glob, path string
		want       bool
	}{
		{"", "a.md", true},
		{"", "x/y/z.md", true},
		{"*.md", "a.md", true},
		{"*.md", "x/a.md", false}, // * stays in one folder
		{"specs/*.md", "specs/a.md", true},
		{"specs/*.md", "specs/x/a.md", false},
		{"specs/**", "specs/a.md", true},
		{"specs/**", "specs/x/y/a.md", true},
		{"specs/**", "other/a.md", false},
		{"**/spec.md", "spec.md", true}, // ** also matches no folder at all
		{"**/spec.md", "a/b/spec.md", true},
		{"**/spec.md", "a/b/other.md", false},
		{"specs/**/spec.md", "specs/engine/page-query/spec.md", true},
		{"specs/**/spec.md", "specs/spec.md", true},
		{"a?.md", "ab.md", true},
		{"a?.md", "abc.md", false},
		{"a?.md", "a/.md", false}, // ? never matches a slash
		{"a*c.md", "abbbc.md", true},
		{"a*c.md", "a/c.md", false},
		{"/specs/*.md", "specs/a.md", true}, // a leading / is stripped
		{"/", "a.md", true},
		{"../*.md", "a.md", false}, // .. matches nothing
		{"specs/../*.md", "specs/a.md", false},
		{"**/..", "a.md", false},
		{"Specs/*.md", "specs/a.md", false}, // paths are case-sensitive
		{"specs/*.md", "specs/A.MD", false},
		{"*", "", false},
		{"é*.md", "éa.md", true},
		{"**/**/a.md", "a.md", true},
		{"a/**/**", "a/b/c.md", true},
	}
	for _, c := range cases {
		if got := MatchGlob(c.glob, c.path); got != c.want {
			t.Errorf("MatchGlob(%q, %q) = %v, want %v", c.glob, c.path, got, c.want)
		}
	}
}

func TestMatchGlobIsLinear(t *testing.T) {
	// a pattern built to blow up a backtracking matcher
	glob := strings.Repeat("*a", 50) + "*b"
	if MatchGlob(glob, strings.Repeat("a", 190)+".md") {
		t.Error("should not match")
	}
	deep := strings.Repeat("**/", 60) + "x.md"
	if MatchGlob(deep, strings.Repeat("d/", 150)+"y.md") {
		t.Error("should not match")
	}
}

func TestValidGlob(t *testing.T) {
	for _, g := range []string{"", "*.md", "specs/**", strings.Repeat("a", 200)} {
		if !ValidGlob(g) {
			t.Errorf("%q should be valid", g)
		}
	}
	for _, g := range []string{strings.Repeat("a", 201), "a\x00b", "a\nb", "\xff\xfe"} {
		if ValidGlob(g) {
			t.Errorf("%q should be invalid", g)
		}
	}
}
