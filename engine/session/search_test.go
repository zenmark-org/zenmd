package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/session/sessiontest"
)

func searchPaths(r SearchResult) []string {
	var out []string
	for _, p := range r.Pages {
		out = append(out, p.Path)
	}
	return out
}

func TestSearchPagesOnly(t *testing.T) {
	dir := tree(t, map[string]string{
		"README.md":                "# Home\n\n[A](a.md)\n\nneedle home\n",
		"a.md":                     "# A\n\nneedle a\n",
		"b.markdown":               "# B\n\nneedle b\n",
		"notes.txt":                "needle in text\n",
		"data.lini":                "needle\n",
		"img/x.svg":                "<svg>needle</svg>",
		".hidden/h.md":             "# H\n\nneedle dot folder\n",
		"node_modules/p/readme.md": "needle node_modules\n",
		"vendor/v.md":              "needle vendor\n",
		"exports/html/e.md":        "needle exports\n",
		"docs/exports/ok.md":       "# Ok\n\nneedle nested exports\n",
	})
	z, _, _, _ := newTestZen(t, dir, "", "")
	r, err := z.Search(context.Background(), "needle", SearchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(searchPaths(r), ",")
	want := map[string]bool{"README.md": true, "a.md": true, "b.markdown": true, "docs/exports/ok.md": true}
	if len(r.Pages) != len(want) {
		t.Fatalf("pages %s", got)
	}
	for _, p := range r.Pages {
		if !want[p.Path] {
			t.Errorf("unexpected page %s", p.Path)
		}
	}
	if r.Total != 4 || r.Truncated || r.Skipped != 0 {
		t.Errorf("result %+v", r)
	}
}

func TestSearchSkipsFrontmatter(t *testing.T) {
	dir := tree(t, map[string]string{
		"README.md": "---\ndescription: needle in front\n---\n# Home\n\nbody needle\n",
		"crlf.md":   "---\r\ntags: needle\r\n---\r\n# C\r\n\r\nneedle here\r\n",
	})
	z, _, _, _ := newTestZen(t, dir, "", "")
	r, err := z.Search(context.Background(), "needle", SearchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Total != 2 {
		t.Fatalf("frontmatter is not searched: %+v", r)
	}
	for _, p := range r.Pages {
		m := p.Matches[0]
		switch p.Path {
		case "README.md":
			if m.Line != 6 || m.Col != 6 { // the line numbers are the file's, frontmatter included
				t.Errorf("README match %+v", m)
			}
		case "crlf.md":
			if m.Line != 6 || m.Col != 1 || m.Text != "needle here" {
				t.Errorf("crlf match %+v", m)
			}
		}
	}
}

func TestSearchOrderAndTitles(t *testing.T) {
	dir := tree(t, filesDocs)
	z, _, _, _ := newTestZen(t, dir, "", "")
	r, err := z.Search(context.Background(), "page", SearchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	// Pages tree order (README, then its links in order), then Other pages.
	got := strings.Join(searchPaths(r), ",")
	if !strings.HasPrefix(got, "a.md,sub/s.md") && !strings.HasPrefix(got, "README.md") {
		t.Errorf("order %s", got)
	}
	idx := func(p string) int {
		for i, x := range searchPaths(r) {
			if x == p {
				return i
			}
		}
		return -1
	}
	if !(idx("a.md") >= 0 && idx("a.md") < idx("sub/s.md")) {
		t.Errorf("a.md before sub/s.md: %s", got)
	}
	r, err = z.Search(context.Background(), "A", SearchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if i := idx("a.md"); i < 0 {
		t.Fatalf("a.md missing: %v", searchPaths(r))
	}
	for _, p := range r.Pages {
		if p.Path == "a.md" && p.Title != "Alpha" {
			t.Errorf("title %q, want the sidebar's Alpha", p.Title)
		}
	}
	// Pages tree before Other pages.
	r, _ = z.Search(context.Background(), "#", SearchOptions{})
	paths := searchPaths(r)
	pos := func(p string) int {
		for i, x := range paths {
			if x == p {
				return i
			}
		}
		return -1
	}
	if !(pos("sub/s.md") < pos("loose.md")) || pos("loose.md") < 0 {
		t.Errorf("Pages tree, then Other pages: %v", paths)
	}
}

func TestSearchMatchFields(t *testing.T) {
	dir := tree(t, map[string]string{
		"README.md": "# Home\n\nfoo bar FOO\nline é foo\tfoo\nthe end\n",
	})
	z, _, _, _ := newTestZen(t, dir, "", "")
	r, err := z.Search(context.Background(), "foo", SearchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Pages) != 1 || len(r.Pages[0].Matches) != 4 {
		t.Fatalf("%+v", r)
	}
	ms := r.Pages[0].Matches
	want := []SearchMatch{
		{Line: 3, Col: 1, Text: "foo bar FOO", From: 0, To: 3, Nth: 0},
		{Line: 3, Col: 9, Text: "foo bar FOO", From: 8, To: 11, Nth: 1},
		{Line: 4, Col: 8, Text: "line é foo\tfoo", From: 7, To: 10, Nth: 2},
		{Line: 4, Col: 12, Text: "line é foo\tfoo", From: 11, To: 14, Nth: 3}, // the same match twice on one line
	}
	for i, w := range want {
		if ms[i] != w {
			t.Errorf("match %d: %+v, want %+v", i, ms[i], w)
		}
	}
}

func TestSearchScriptQuery(t *testing.T) {
	dir := tree(t, map[string]string{"README.md": "# H\n\nuse <script>alert(1)</script> here\n"})
	z, _, _, _ := newTestZen(t, dir, "", "")
	r, err := z.Search(context.Background(), "<script>", SearchOptions{})
	if err != nil || r.Total != 1 || r.Pages[0].Matches[0].Text != "use <script>alert(1)</script> here" {
		t.Errorf("%+v %v", r, err)
	}
}

func TestSearchNoMatchOrBlank(t *testing.T) {
	dir := tree(t, map[string]string{"README.md": "# H\n\ntext\n"})
	z, _, _, _ := newTestZen(t, dir, "", "")
	for _, q := range []string{"", "  ", "zzz"} {
		r, err := z.Search(context.Background(), q, SearchOptions{})
		if err != nil || r.Total != 0 || len(r.Pages) != 0 || r.Pages == nil {
			t.Errorf("%q: %+v %v (want an empty, non-nil Pages)", q, r, err)
		}
	}
	if _, err := z.Search(context.Background(), strings.Repeat("a", 201), SearchOptions{}); err == nil {
		t.Error("a query over 200 characters is an error")
	}
}

func TestSearchLimits(t *testing.T) {
	files := map[string]string{"one.md": "# One\n" + strings.Repeat("hit\n", 60)}
	dir := tree(t, files)
	z, _, _, _ := newTestZen(t, dir, "", "")
	r, err := z.Search(context.Background(), "hit", SearchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Pages) != 1 || len(r.Pages[0].Matches) != MaxSearchPerPage || !r.Truncated || r.Total != 50 {
		t.Errorf("50 per page: %d matches, truncated %v, total %d", len(r.Pages[0].Matches), r.Truncated, r.Total)
	}
	if r.Pages[0].Matches[49].Nth != 49 {
		t.Errorf("nth %d", r.Pages[0].Matches[49].Nth)
	}

	files = map[string]string{}
	for i := 0; i < 20; i++ {
		files[fmt.Sprintf("p%02d.md", i)] = "# P\n" + strings.Repeat("hit\n", 30)
	}
	dir = tree(t, files)
	z, _, _, _ = newTestZen(t, dir, "", "")
	r, err = z.Search(context.Background(), "hit", SearchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Total != MaxSearchResults || !r.Truncated {
		t.Errorf("500 in total: %d truncated %v", r.Total, r.Truncated)
	}
	n := 0
	for _, p := range r.Pages {
		n += len(p.Matches)
	}
	if n != MaxSearchResults {
		t.Errorf("counted %d", n)
	}

	// Exactly 500 and no more is not truncated.
	files = map[string]string{}
	for i := 0; i < 10; i++ {
		files[fmt.Sprintf("q%02d.md", i)] = "# Q\n" + strings.Repeat("hit\n", 50)
	}
	dir = tree(t, files)
	z, _, _, _ = newTestZen(t, dir, "", "")
	r, _ = z.Search(context.Background(), "hit", SearchOptions{})
	if r.Total != 500 || r.Truncated {
		t.Errorf("exactly 500: %d truncated %v", r.Total, r.Truncated)
	}
}

func TestSearchSkipsLarge(t *testing.T) {
	dir := tree(t, map[string]string{
		"README.md": "# H\n\nneedle\n",
		"big.md":    "needle\n" + strings.Repeat("x", 1<<20),
	})
	z, _, _, _ := newTestZen(t, dir, "", "")
	r, err := z.Search(context.Background(), "needle", SearchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Skipped != 1 || len(r.Pages) != 1 || r.Pages[0].Path != "README.md" {
		t.Errorf("%+v", r)
	}
}

func TestSearchCancel(t *testing.T) {
	files := map[string]string{}
	for i := 0; i < 50; i++ {
		files[fmt.Sprintf("p%02d.md", i)] = "# P\nhit\n"
	}
	dir := tree(t, files)
	z, _, _, _ := newTestZen(t, dir, "", "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := z.Search(ctx, "hit", SearchOptions{}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled context: %v", err)
	}
}

func TestSearchHidden(t *testing.T) {
	dir := tree(t, filesDocs)
	z, _, _, _ := newTestZen(t, dir, "", "")
	r, err := z.Search(context.Background(), "Secret", SearchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range r.Pages {
		if p.Path == "secret.md" || p.Path == "under.md" {
			t.Errorf("hidden page %s found without hidden", p.Path)
		}
	}
	r, err = z.Search(context.Background(), "Secret", SearchOptions{Hidden: true})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, p := range r.Pages {
		if p.Path == "secret.md" {
			found = true
			if !p.Hidden {
				t.Error("a hidden page is marked")
			}
		} else if p.Hidden {
			t.Errorf("%s is not hidden", p.Path)
		}
	}
	if !found {
		t.Errorf("hidden page missing: %v", searchPaths(r))
	}
	// Hidden pages come after the visible ones.
	r, _ = z.Search(context.Background(), "#", SearchOptions{Hidden: true})
	seenHidden := false
	for _, p := range r.Pages {
		if p.Hidden {
			seenHidden = true
		} else if seenHidden {
			t.Errorf("visible page %s after a hidden one", p.Path)
		}
	}
}

func TestSearchNoFolder(t *testing.T) {
	z, err := newZen(zenOptions{DeferOpen: true})
	if err != nil {
		t.Fatal(err)
	}
	defer z.close()
	if _, err := z.Search(context.Background(), "x", SearchOptions{}); err == nil {
		t.Error("no folder is open: want an error")
	}
}

func TestSearchPageRenamed(t *testing.T) {
	// A page that is gone when it is read is left out, not an error.
	dir := tree(t, map[string]string{"README.md": "# H\n\n[G](gone.md)\n\nneedle\n", "gone.md": "# G\n\nneedle\n"})
	z, _, _, _ := newTestZen(t, dir, "", "")
	if err := removeFile(dir, "gone.md"); err != nil {
		t.Fatal(err)
	}
	r, err := z.Search(context.Background(), "needle", SearchOptions{})
	if err != nil || r.Total != 1 {
		t.Errorf("%+v %v", r, err)
	}
}

func removeFile(dir, rel string) error { return os.Remove(filepath.Join(dir, filepath.FromSlash(rel))) }

func BenchmarkSearch2000(b *testing.B) {
	files := map[string]string{}
	for i := 0; i < 2000; i++ {
		files[fmt.Sprintf("d%02d/p%04d.md", i%50, i)] = "# Page\n\nsome text with the word needle in it\nand more text\n"
	}
	dir := sessiontest.Tree(b, files)
	z, err := newZen(zenOptions{Dir: dir})
	if err != nil {
		b.Skip(err)
	}
	defer z.close()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := z.Search(context.Background(), "needle", SearchOptions{}); err != nil {
			b.Fatal(err)
		}
	}
}
