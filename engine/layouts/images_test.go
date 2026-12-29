package layouts

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func mapImages(names ...string) fstest.MapFS {
	m := fstest.MapFS{}
	for _, n := range names {
		m["assets/images/"+n] = &fstest.MapFile{Data: []byte("x")}
	}
	return m
}

func wantImage(t *testing.T, fsys fs.FS, page, want string) {
	t.Helper()
	got, ok := ImageFor(fsys, page)
	if want != "" {
		want = "assets/images/" + want
	}
	if got != want || ok != (want != "") {
		t.Errorf("ImageFor(%q) = %q, %v; want %q", page, got, ok, want)
	}
}

func TestImageForOrder(t *testing.T) {
	m := mapImages("recipes.jpeg", "recipes/Soups.jpeg", "recipes/soups/lentil.jpeg", "cover.png", "about.png")
	wantImage(t, m, "recipes/soups/lentil.md", "recipes/soups/lentil.jpeg")
	wantImage(t, m, "recipes/soups/bean.md", "recipes/Soups.jpeg")
	wantImage(t, m, "recipes/soups/index.md", "recipes/Soups.jpeg")
	wantImage(t, m, "recipes/salads/green.md", "recipes.jpeg")
	wantImage(t, m, "recipes/salads/index.md", "recipes.jpeg")
	wantImage(t, m, "recipes/index.md", "recipes.jpeg")
	wantImage(t, m, "index.md", "cover.png")
	wantImage(t, m, "about.md", "about.png")
	wantImage(t, m, "contact.md", "") // the root's picture is the home's only
	wantImage(t, m, "other/index.md", "")
	wantImage(t, fstest.MapFS{}, "recipes/soups/lentil.md", "")
}

func TestImageForNames(t *testing.T) {
	m := mapImages("a/Soups.JPG", "b/soups.png", "b/soups.jpg", "c/x.svg", "c/x.avif", "d/x.PNG", "d/X.png",
		"e/Crème brûlée.jpeg", "f/x.gif", "g/x.txt", "h/x.webp", "h/x.avif")
	wantImage(t, m, "a/soups.md", "a/Soups.JPG")
	wantImage(t, m, "b/Soups.md", "b/soups.jpg")
	wantImage(t, m, "c/x.md", "c/x.avif")
	wantImage(t, m, "d/x.md", "d/X.png")
	wantImage(t, m, "E/crème Brûlée.md", "e/Crème brûlée.jpeg")
	wantImage(t, m, "f/x.md", "")
	wantImage(t, m, "g/x.md", "")
	wantImage(t, m, "h/x.md", "h/x.webp")
}

func TestImageForSkips(t *testing.T) {
	root, out := t.TempDir(), t.TempDir()
	write := func(p string, size int64) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := os.Create(p)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := f.Truncate(size); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Join(root, "assets", "images", "r")
	write(filepath.Join(out, "secret.jpeg"), 1)
	write(filepath.Join(out, "more", "deep.jpeg"), 1)
	write(filepath.Join(root, "kept", "real.png"), 1)
	write(filepath.Join(root, ".git", "config"), 1)
	write(filepath.Join(dir, "big.jpeg"), 20<<20+1)
	write(filepath.Join(dir, "edge.jpeg"), 20<<20)
	if err := os.MkdirAll(filepath.Join(dir, "folder.jpeg"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := func(target, name string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Skip("no symlinks:", err)
		}
	}
	link(filepath.Join(out, "secret.jpeg"), "leak.jpeg")
	link(filepath.Join(out, "more"), "away")
	link(filepath.Join(root, "kept", "real.png"), "inside.png")
	link(filepath.Join(root, ".git", "config"), "config.jpeg")
	link(filepath.Join(root, "nowhere.png"), "dangling.png")
	fsys := FolderFS(root)
	for _, p := range []string{"leak", "big", "folder", "away/deep", "config", "dangling"} {
		wantImage(t, fsys, "r/"+p+".md", "")
	}
	wantImage(t, fsys, "r/edge.md", "r/edge.jpeg")
	wantImage(t, fsys, "r/inside.md", "r/inside.png")

	// The images folder itself leads out of the folder.
	other := t.TempDir()
	if err := os.MkdirAll(filepath.Join(other, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(out, filepath.Join(other, "assets", "images")); err != nil {
		t.Skip("no symlinks:", err)
	}
	wantImage(t, FolderFS(other), "secret.md", "")
	if _, err := fs.ReadFile(fsys, "assets/images/r/leak.jpeg"); err == nil {
		t.Error("a file outside the folder is readable")
	}
}

type imgSite struct {
	children []Child
	images   *Images
}

func (imgSite) Breadcrumb(string) []Crumb        { return nil }
func (imgSite) Neighbours(string) (*Link, *Link) { return nil, nil }
func (s imgSite) Children(string) []Child        { return s.children }
func (s imgSite) PageImages() *Images            { return s.images }

func TestDataImage(t *testing.T) {
	m := mapImages("r.jpeg", "r/a b.jpeg")
	m["r/c.md"] = &fstest.MapFile{Data: []byte("---\ncover: pics/c.png\n---\n# C\n")}
	m["r/d.md"] = &fstest.MapFile{Data: []byte("---\ncover: gone.png\n---\n# D\n")}
	s := imgSite{images: NewImages(m), children: []Child{{Path: "r/a b.md"}, {Path: "r/b.md"}, {Path: "r/c.md"}, {Path: "r/d.md"}, {Path: "r/e.md", Image: "kept"}}}
	resolve := func(v string) (string, bool) { return "u:" + v, v != "gone.png" && v != "/r/gone.png" }
	d := &Data{Path: "r/a b.md", site: s, images: s.images, resolve: resolve}
	if got := d.Image(); got != "u:/assets/images/r/a%20b.jpeg" {
		t.Errorf("Image = %q", got)
	}
	var got []string
	for _, c := range d.Children() {
		got = append(got, c.Image)
	}
	want := []string{"u:/assets/images/r/a%20b.jpeg", "u:/assets/images/r.jpeg", "u:/r/pics/c.png", "u:/assets/images/r.jpeg", "kept"}
	for i := range want {
		if i >= len(got) || got[i] != want[i] {
			t.Fatalf("children %q, want %q", got, want)
		}
	}
	if s.children[0].Image != "" {
		t.Error("the site's own slice was changed")
	}
	own := &Data{Path: "r/b.md", images: s.images, resolve: resolve}
	if own.OwnImage() != "" || own.Image() == "" {
		t.Errorf("own %q, any %q", own.OwnImage(), own.Image())
	}
	cover := &Data{Path: "r/b.md", images: s.images, resolve: resolve, frontmatter: map[string]any{"cover": "me.png"}}
	if cover.Image() != "u:me.png" || cover.OwnImage() != "u:me.png" {
		t.Errorf("cover: %q", cover.Image())
	}
	if (&Data{Path: "r/b.md"}).Image() != "" {
		t.Error("a picture with no folder to look in")
	}
}

type countFS struct {
	fstest.MapFS
	lists map[string]int
}

func (c countFS) ReadDir(name string) ([]fs.DirEntry, error) {
	c.lists[name]++
	return c.MapFS.ReadDir(name)
}

func TestImageIndexOnce(t *testing.T) {
	c := countFS{mapImages("r.jpeg", "r/a.jpeg"), map[string]int{}}
	m := NewImages(c)
	for i := 0; i < 200; i++ {
		m.For("r/a.md")
		m.For("r/b.md")
	}
	for name, n := range c.lists {
		if n != 1 {
			t.Errorf("%q listed %d times", name, n)
		}
	}
	c.MapFS["assets/images/r/b.jpeg"] = &fstest.MapFile{Data: []byte("x")}
	if f, _ := m.For("r/b.md"); f != "assets/images/r.jpeg" {
		t.Errorf("before Reset: %q", f)
	}
	m.Reset()
	if f, _ := m.For("r/b.md"); f != "assets/images/r/b.jpeg" {
		t.Errorf("after Reset: %q", f)
	}
}
