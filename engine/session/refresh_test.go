package session

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/zenmark-org/zenmd/engine/watch"
)

var imgSrc = regexp.MustCompile(`<img src="(/_ws/img/a\.png[^"]*)"`)

func srcOf(t *testing.T, html string) string {
	t.Helper()
	m := imgSrc.FindStringSubmatch(html)
	if m == nil {
		t.Fatalf("no image in %s", html)
	}
	return m[1]
}

// A changed image gets a new URL on the re-rendered page, an unchanged one keeps it.
func TestImageURLChangesWithFile(t *testing.T) {
	dir := tree(t, docs)
	z, _, _, _ := newTestZen(t, dir, "", "read")
	p1, _ := z.Page("docs/guide.md")
	u1 := srcOf(t, p1.HTML)
	if !strings.Contains(u1, "?v=") {
		t.Fatalf("image URL has no version: %s", u1)
	}
	p2, _ := z.Page("docs/guide.md")
	if u2 := srcOf(t, p2.HTML); u2 != u1 {
		t.Fatalf("unchanged file changed URL: %s -> %s", u1, u2)
	}
	f := filepath.Join(dir, "img", "a.png")
	os.WriteFile(f, []byte("\x89PNG\r\n\x1a\nnew picture"), 0o644)
	later := time.Now().Add(time.Hour)
	os.Chtimes(f, later, later)
	p3, _ := z.Page("docs/guide.md")
	if u3 := srcOf(t, p3.HTML); u3 == u1 {
		t.Fatalf("changed file kept its URL: %s", u3)
	}
}

// The versioned URL is served: the query is ignored.
func TestServeWorkspaceIgnoresQuery(t *testing.T) {
	dir := tree(t, docs)
	z, _, _, _ := newTestZen(t, dir, "", "read")
	rec := httptest.NewRecorder()
	z.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/_ws/img/a.png?v=abc", nil))
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("%d %v", rec.Code, rec.Header())
	}
}

// A changed logo file changes the logo URL.
func TestLogoURLChangesWithFile(t *testing.T) {
	dir := tree(t, map[string]string{"README.md": "# Home\n", "img/logo.png": "\x89PNG\r\n\x1a\n"})
	os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("logo: img/logo.png\n"), 0o644)
	z, _, _, _ := newTestZen(t, dir, "", "")
	l1 := z.Workspace().Logo
	if !strings.HasPrefix(l1, "/_ws/img/logo.png?v=") {
		t.Fatalf("logo %q", l1)
	}
	f := filepath.Join(dir, "img", "logo.png")
	os.WriteFile(f, []byte("\x89PNG\r\n\x1a\nmore"), 0o644)
	later := time.Now().Add(time.Hour)
	os.Chtimes(f, later, later)
	z.mu.Lock()
	changed := z.logoChangedLocked()
	z.mu.Unlock()
	if !changed || z.Workspace().Logo == l1 {
		t.Fatalf("logo not updated: %q", z.Workspace().Logo)
	}
}

// A file a page reads (not markdown, not an image) re-renders the open page
// as an asset change: no reindex, so no workspace:changed.
func TestReadFileChangeRefreshesOpenPage(t *testing.T) {
	files := map[string]string{"README.md": "# Home\n", "media/x.lini": "a", "data/t.csv": "a,b\n"}
	dir := tree(t, files)
	z, ev, _, _ := newTestZen(t, dir, "", "read")
	z.stopWatch()
	if _, err := z.Page("README.md"); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"media/x.lini", "data/t.csv"} {
		ev.reset()
		z.handle([]watch.Event{{Path: p, Kind: watch.Changed}})
		got := false
		for _, e := range ev.all() {
			if e.Name == "workspace:changed" {
				t.Errorf("%s reindexed", p)
			}
			if e.Name == "page:changed" && e.Data == (PageChanged{Path: "README.md"}) {
				got = true
			}
		}
		if !got {
			t.Errorf("%s: no page:changed for the open page: %v", p, ev.all())
		}
	}
}
