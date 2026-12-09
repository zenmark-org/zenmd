package releases

import (
	"regexp"
	"strings"
	"testing"
)

func TestRelativeLinks(t *testing.T) {
	// The changelog is at the workspace root; the pages are in releases/.
	fix := RelativeFix("", "releases")
	for in, want := range map[string]string{
		"docs/a.md":           "../docs/a.md",
		"./docs/a.md#top":     "../docs/a.md#top",
		"https://example.com": "https://example.com",
		"mailto:a@b.c":        "mailto:a@b.c",
		"#anchor":             "#anchor",
		"/abs/path":           "/abs/path",
		"releases/v1.md":      "v1.md",
	} {
		if got := fix(in); got != want {
			t.Errorf("fix(%q) = %q, want %q", in, got, want)
		}
	}
	// The changelog is in docs/, the pages in docs/releases/.
	if got := RelativeFix("docs", "docs/releases")("guide.md"); got != "../guide.md" {
		t.Errorf("got %q", got)
	}
	// Links in the page body are rewritten, links in code are not.
	r := Release{Version: "1.0.0", Date: "2026-01-01", Body: "## Added\n\n- [a](docs/a.md) and ![i](img/p.png \"t\")\n\n```\n[x](docs/b.md)\n```\n"}
	page := string(Page(r, fix))
	for _, want := range []string{"[a](../docs/a.md)", "![i](../img/p.png \"t\")", "[x](docs/b.md)"} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q:\n%s", want, page)
		}
	}
	// Relink does the same over a whole changelog.
	cl := Changelog{Releases: []Release{r}}.Relink(fix)
	if !strings.Contains(cl.Releases[0].Body, "(../docs/a.md)") {
		t.Errorf("relink: %s", cl.Releases[0].Body)
	}
}

func TestPageShape(t *testing.T) {
	r := Release{Version: "1.2.3", Date: "2026-11-25", Intro: "A note.", Body: "## Added\n\n- x\n"}
	page := string(Page(r, nil))
	if !strings.HasPrefix(page, "---\nlayout: release\nversion: \"1.2.3\"\ndate: 2026-11-25\ngenerated: zenmd release import\nsource-hash: ") {
		t.Errorf("frontmatter:\n%s", page)
	}
	i := strings.Index(page, "\n---\n")
	body := page[i+5:]
	if body != "A note.\n\n## Added\n\n- x\n" {
		t.Errorf("body %q", body)
	}
	if regexp.MustCompile(`(?m)^# `).MatchString(page) || strings.Contains(page, "title:") {
		t.Errorf("page has an H1 or a title:\n%s", page)
	}
	if !strings.Contains(page, "source-hash: "+hash([]byte(body))+"\n") {
		t.Errorf("source-hash is not the hash of the body:\n%s", page)
	}
	// Unreleased.
	u := string(Page(Release{Version: "Unreleased", Body: "## Added\n\n- y\n"}, nil))
	if !strings.Contains(u, "version: Unreleased\n") || !strings.Contains(u, "draft: true\n") || strings.Contains(u, "date:") {
		t.Errorf("unreleased page:\n%s", u)
	}
}
