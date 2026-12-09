package releases

import (
	"strings"
	"testing"
)

func TestParseSections(t *testing.T) {
	src := "# Changelog\n\nIntro text.\n\n## [Unreleased]\n\n### Added\n- New.\n\n## [1.2.0] - 2026-11-25\n\n### Fixed\n- Bug.\n\n## 1.1.0 - 2026-10-01\n\n### Added\n- Old.\n\n## Notes\n\nIgnored.\n\n## [1.0.0-alpha.1] - 2026-09-01\n\n### Added\n- First.\n"
	cl, warns := Parse([]byte(src))
	if len(warns) != 0 {
		t.Fatalf("warnings: %v", warns)
	}
	if cl.Unreleased == nil || cl.Unreleased.Version != "Unreleased" || cl.Unreleased.Date != "" || cl.Unreleased.Line != 5 {
		t.Fatalf("unreleased: %+v", cl.Unreleased)
	}
	var got []string
	for _, r := range cl.Releases {
		got = append(got, r.Version+"@"+r.Date)
	}
	want := "1.2.0@2026-11-25 1.1.0@2026-10-01 1.0.0-alpha.1@2026-09-01"
	if strings.Join(got, " ") != want {
		t.Errorf("releases %v, want %s", got, want)
	}
	if strings.Contains(cl.Releases[2].Body, "Ignored") {
		t.Error("a heading that is not a section leaked into the previous one")
	}
	// Any case for Unreleased.
	cl, _ = Parse([]byte("## [UNRELEASED]\n\n### Added\n- x\n"))
	if cl.Unreleased == nil {
		t.Error("[UNRELEASED] not found")
	}
}

func TestParseWarnings(t *testing.T) {
	src := "## [1.0.0] - 2026-01-01\n\n### Added\n- a\n\n## [1.0.0] - 2026-02-01\n\n### Added\n- dup\n\n## [../evil] - 2026-01-01\n\n## [v2.0] - 2026-01-01\n\n## [3.0.0]\n\n## [4.0.0] - 2026-13-45\n"
	cl, warns := Parse([]byte(src))
	if len(cl.Releases) != 1 || cl.Releases[0].Version != "1.0.0" || cl.Releases[0].Date != "2026-01-01" {
		t.Fatalf("releases %+v", cl.Releases)
	}
	lines := map[int]bool{}
	for _, w := range warns {
		lines[w.Line] = true
		if w.Message == "" {
			t.Error("empty warning message")
		}
	}
	for _, l := range []int{6, 11, 13, 15, 17} {
		if !lines[l] {
			t.Errorf("no warning for line %d; warnings %v", l, warns)
		}
	}
	if len(warns) != 5 {
		t.Errorf("want 5 warnings, got %v", warns)
	}
}

func TestParseBody(t *testing.T) {
	src := "## [1.0.0] - 2026-01-01\n\nA short note.\n\n### Added\n- One ([docs](docs/a.md)).\n\n#### Detail\n\nText.\n\n### Custom\n- Two.\n\n```md\n## not a section\n### not a heading\n```\n\n[1.0.0]: https://example.com/1.0.0\n[Unreleased]: https://example.com/compare\n"
	cl, warns := Parse([]byte(src))
	if len(warns) != 0 || len(cl.Releases) != 1 {
		t.Fatalf("%v %+v", warns, cl)
	}
	r := cl.Releases[0]
	if strings.TrimSpace(r.Intro) != "A short note." {
		t.Errorf("intro %q", r.Intro)
	}
	for _, want := range []string{"## Added\n", "#### Detail\n", "## Custom\n", "- One ([docs](docs/a.md)).", "## not a section\n### not a heading\n"} {
		if !strings.Contains(r.Body, want) {
			t.Errorf("body lacks %q:\n%s", want, r.Body)
		}
	}
	if strings.Contains(r.Body, "### Added") || strings.Contains(r.Body, "### Custom") {
		t.Errorf("### not lifted:\n%s", r.Body)
	}
	if strings.Contains(r.Body+r.Intro, "https://example.com/1.0.0") {
		t.Errorf("link definition copied:\n%s", r.Body)
	}
}

func TestParseEdgeCases(t *testing.T) {
	// CRLF.
	cl, warns := Parse([]byte("## [1.0.0] - 2026-01-01\r\n\r\n### Added\r\n- a\r\n"))
	if len(warns) != 0 || len(cl.Releases) != 1 || strings.Contains(cl.Releases[0].Body, "\r") {
		t.Errorf("crlf: %v %+v", warns, cl.Releases)
	}
	// A ## heading in a fenced block is not a section.
	cl, _ = Parse([]byte("## [1.0.0] - 2026-01-01\n\n### Added\n\n~~~\n## [9.9.9] - 2026-01-01\n~~~\n"))
	if len(cl.Releases) != 1 {
		t.Errorf("fenced heading made a section: %+v", cl.Releases)
	}
	// Empty.
	cl, warns = Parse(nil)
	if cl.Unreleased != nil || len(cl.Releases) != 0 || len(warns) != 0 {
		t.Errorf("empty: %+v %v", cl, warns)
	}
}
