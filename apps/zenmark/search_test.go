package app

import (
	"testing"

	"github.com/zenmark-org/zenmd/engine/session"
)

func TestSearchBinding(t *testing.T) {
	dir := tree(t, map[string]string{"README.md": "# Home\n\n[G](docs/g.md)\n\nfind me\n", "docs/g.md": "# G\n\nFIND ME too\n"})
	z, _, _, _ := newTestZen(t, dir, "README.md", "read")
	r, err := z.Search("find me", session.SearchOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r.Total != 2 || len(r.Pages) != 2 || r.Pages[0].Path != "README.md" {
		t.Errorf("got %+v", r)
	}
	if r, _ = z.Search("find me", session.SearchOptions{Case: true}); r.Total != 1 {
		t.Errorf("case: %+v", r)
	}
	if r, _ = z.Search("", session.SearchOptions{}); r.Total != 0 {
		t.Errorf("empty: %+v", r)
	}
	if _, err := z.CloseFolder(); err != nil {
		t.Fatal(err)
	}
	if _, err := z.Search("x", session.SearchOptions{}); err == nil {
		t.Error("no folder is open: want an error")
	}
}

func TestSearchBindingNewerCancelsOlder(t *testing.T) {
	dir := tree(t, map[string]string{"README.md": "# Home\n\nx\n"})
	z, _, _, _ := newTestZen(t, dir, "README.md", "read")
	ctx, cancel := z.beginSearch()
	z.beginSearch() // the next search cancels the one before
	if ctx.Err() == nil {
		t.Error("the older search is cancelled")
	}
	cancel()
}
