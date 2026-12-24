package pageimport

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/config"
)

// tree is every file and folder under root.
func tree(t *testing.T, root string) string {
	t.Helper()
	var out []string
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(root, p)
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	return strings.Join(out, "\n")
}

func draft(t *testing.T, o Options) Draft {
	t.Helper()
	d, err := Parse(o, answer)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestName(t *testing.T) {
	o := options(t)
	d := draft(t, o)
	page, err := Save(o, d)
	if err != nil || page != "recipes/soups/bean-soup.md" {
		t.Fatalf("%q %v", page, err)
	}
	if got := read(t, filepath.Join(o.Root, page)); got != d.Text {
		t.Errorf("page = %q", got)
	}
	// the draft of a second import says the name is taken
	d2 := draft(t, o)
	if d2.Name != "bean-soup-2" || !has(d2.Check, "bean-soup-2") {
		t.Errorf("name %q, check %v", d2.Name, d2.Check)
	}
	o.Name = "Mum's Soup.md"
	if d3 := draft(t, o); d3.Name != "mum-s-soup" {
		t.Errorf("name %q", d3.Name)
	}
}

func TestNeverReplaces(t *testing.T) {
	o := options(t)
	d := draft(t, o)
	write(t, filepath.Join(o.Root, "recipes/soups/bean-soup.md"), "mine")
	page, err := Save(o, d) // the file appeared after the draft was made
	if err != nil || page != "recipes/soups/bean-soup-2.md" {
		t.Fatalf("%q %v", page, err)
	}
	if read(t, filepath.Join(o.Root, "recipes/soups/bean-soup.md")) != "mine" {
		t.Error("replaced")
	}
	// a dish picture of another page is not replaced either
	o.Dish = photoFile(t, t.TempDir(), "dish.jpg")
	write(t, filepath.Join(o.Root, "recipes/soups/images/bean-soup-3.jpg"), "theirs")
	d = draft(t, o)
	page, err = Save(o, d)
	if err != nil || page != "recipes/soups/bean-soup-4.md" {
		t.Fatalf("%q %v", page, err)
	}
	if read(t, filepath.Join(o.Root, "recipes/soups/images/bean-soup-3.jpg")) != "theirs" {
		t.Error("replaced a picture")
	}
	fm, _, _ := config.SplitFrontmatter([]byte(read(t, filepath.Join(o.Root, page))))
	if fm["cover"] != "images/bean-soup-4.jpg" {
		t.Errorf("cover %v", fm["cover"])
	}
	if b := read(t, filepath.Join(o.Root, "recipes/soups/images/bean-soup-4.jpg")); !strings.HasPrefix(b, "\xff\xd8") {
		t.Error("no dish photo")
	}
}

func TestAllOrNothing(t *testing.T) {
	o := options(t)
	o.Dish = photoFile(t, t.TempDir(), "dish.jpg")
	o.KeepOriginal = true
	d := draft(t, o)
	before := tree(t, o.Root)
	old := writeData
	t.Cleanup(func() { writeData = old })
	for fail := 1; fail <= 3; fail++ {
		n := 0
		writeData = func(f *os.File, b []byte) error {
			if n++; n == fail {
				return errors.New("no space left on device")
			}
			return old(f, b)
		}
		if _, err := Save(o, d); err == nil || strings.Contains(err.Error(), o.Root) {
			t.Fatalf("file %d: err = %v", fail, err)
		}
		if got := tree(t, o.Root); got != before {
			t.Fatalf("file %d left something:\n%s", fail, got)
		}
	}
	writeData = old
	if _, err := Save(o, d); err != nil {
		t.Fatal(err)
	}
}

func TestNoEscape(t *testing.T) {
	o := options(t)
	d := draft(t, o)
	outside := t.TempDir()
	write(t, filepath.Join(outside, "index.md"), "# O\n")
	before := tree(t, o.Root)
	for _, c := range []struct{ folder, name string }{
		{"..", "x"}, {"/tmp", "x"}, {"recipes/drafts", "x"}, {"", "x"}, {"recipes/soups", "../x"}, {"recipes/soups", "a/b"},
		{"recipes/soups", ".hidden"}, {"recipes/soups", ""},
	} {
		bad := d
		bad.Folder, bad.Name = c.folder, c.name
		if page, err := Save(o, bad); err == nil {
			t.Errorf("%q %q: saved %s", c.folder, c.name, page)
		}
	}
	if tree(t, o.Root) != before {
		t.Error("something was written")
	}
	// links on the way are refused
	o.KeepOriginal = true
	if err := os.Symlink(outside, filepath.Join(o.Root, "assets")); err != nil {
		t.Fatal(err)
	}
	if _, err := Save(o, d); err == nil || !strings.Contains(err.Error(), "link") {
		t.Errorf("linked assets: %v", err)
	}
	if got := tree(t, outside); got != ".\nindex.md" {
		t.Errorf("written outside:\n%s", got)
	}
	o.KeepOriginal = false
	o.Dish = photoFile(t, t.TempDir(), "d.jpg")
	if err := os.Symlink(outside, filepath.Join(o.Root, "recipes/soups/images")); err != nil {
		t.Fatal(err)
	}
	if _, err := Save(o, d); err == nil {
		t.Error("linked images")
	}
	if _, err := os.Stat(filepath.Join(o.Root, "recipes/soups/bean-soup.md")); err == nil {
		t.Error("the page was left")
	}
}

func TestKeepOriginal(t *testing.T) {
	o := options(t)
	o.KeepOriginal = true
	o.Files = append(o.Files, photoFile(t, t.TempDir(), "two.png"))
	page, err := Save(o, draft(t, o))
	if err != nil {
		t.Fatal(err)
	}
	fm, _, _ := config.SplitFrontmatter([]byte(read(t, filepath.Join(o.Root, page))))
	src, _ := fm["source"].(string)
	want := "[Original photo 1](../../assets/originals/bean-soup.jpg) [Original photo 2](../../assets/originals/bean-soup-2.jpg)"
	if src != want {
		t.Errorf("source %q", src)
	}
	for _, f := range []string{"bean-soup.jpg", "bean-soup-2.jpg"} {
		if !strings.HasPrefix(read(t, filepath.Join(o.Root, "assets/originals", f)), "\xff\xd8") {
			t.Error(f)
		}
	}
	// with a source of its own, the text stays and the link follows it
	o.Files = o.Files[:1]
	d, err := Parse(o, "---\n_folder: Soups\nsource: Bunica's notebook\n---\n# Stew\n\nText.\n")
	if err != nil {
		t.Fatal(err)
	}
	page, err = Save(o, d)
	if err != nil {
		t.Fatal(err)
	}
	fm, _, _ = config.SplitFrontmatter([]byte(read(t, filepath.Join(o.Root, page))))
	if fm["source"] != "Bunica's notebook — [Original photo](../../assets/originals/stew.jpg)" {
		t.Errorf("source %q", fm["source"])
	}
	// off: nothing is kept
	o.KeepOriginal = false
	d.Name = "other"
	if _, err := Save(o, d); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(o.Root, "assets/originals/other.jpg")); err == nil {
		t.Error("kept")
	}
}

// A file where a folder should be is an error, not a search for a free name that never ends.
func TestFileInTheWay(t *testing.T) {
	o := options(t)
	o.Dish = photoFile(t, t.TempDir(), "dish.jpg")
	write(t, filepath.Join(o.Root, "recipes/soups/images"), "a file")
	if page, err := Save(o, draft(t, o)); err == nil {
		t.Errorf("saved %s", page)
	}
	if _, err := os.Stat(filepath.Join(o.Root, "recipes/soups/bean-soup.md")); err == nil {
		t.Error("the page was written without its picture")
	}
}
