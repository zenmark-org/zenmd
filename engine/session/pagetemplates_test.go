package session

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestListPagesSortedByCategory(t *testing.T) {
	cfg := t.TempDir()
	pre := fstest.MapFS{
		"zed.yml":  {Data: []byte("id: zed\nname: Zed\nversion: 1.0.0\ncategory: docs\nskeleton: x\n")},
		"ref.yml":  {Data: []byte("id: ref\nname: Ref\nversion: 1.0.0\ncategory: reference\nskeleton: x\n")},
		"none.yml": {Data: []byte("id: none\nname: Aaa\nversion: 1.0.0\nskeleton: x\n")},
	}
	s := New(Options{GlobalPath: filepath.Join(cfg, "config.yml"), PagePresets: pre})
	defer s.Close()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".zen", "templates"), 0o755); err != nil {
		t.Fatal(err)
	}
	// the folder's own template shadows ref and names no category: Other
	if err := os.WriteFile(filepath.Join(root, ".zen", "templates", "ref.yml"), []byte("id: ref\nname: Ours\nskeleton: x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := s.Templates().PagesIn(root).Templates
	var ids []string
	by := map[string]PageTemplateInfo{}
	for _, p := range got {
		ids = append(ids, p.ID)
		by[p.ID] = p
	}
	if want := []string{"zed", "none", "ref"}; len(ids) != 3 || ids[0] != want[0] || ids[1] != want[1] || ids[2] != want[2] {
		t.Errorf("order %v, want %v (docs, then Other by name)", ids, want)
	}
	if p := by["zed"]; p.Category != "docs" || p.CategoryLabel != "Technical documentation" {
		t.Errorf("zed: %+v", p)
	}
	if p := by["ref"]; p.Source != "folder" || p.Category != "other" || p.CategoryLabel != "Other" {
		t.Errorf("ref: %+v", p)
	}
	// with no folder: the installed copy of ref takes its own category
	plain := s.Templates().PagesIn("").Templates
	for _, p := range plain {
		if p.ID == "ref" && p.Category != "reference" {
			t.Errorf("ref without a folder: %+v", p)
		}
	}
}
