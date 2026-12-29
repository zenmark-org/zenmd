package pageimport

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAccepts(t *testing.T) {
	seven := strings.Split("a.jpg b.jpg c.jpg d.jpg e.jpg f.jpg g.jpg", " ")
	for _, c := range []struct {
		files []string
		dish  string
		kind  Kind
		err   string
	}{
		{files: []string{"a.jpg"}, kind: KindPhotos},
		{files: []string{"a.JPEG", "b.png", "c.heic", "d.webp"}, kind: KindPhotos},
		{files: seven[:6], kind: KindPhotos},
		{files: seven, err: "1 to 6 photos"},
		{files: seven[:6], dish: "z.jpg", kind: KindPhotos},
		{files: []string{"a.jpg"}, dish: "soup.jpg", kind: KindPhotos},
		{files: []string{"a.jpg", "soup.jpg"}, dish: "soup.jpg", kind: KindPhotos},
		{files: []string{"soup.jpg"}, dish: "soup.jpg", err: "Recipe text"},
		{files: []string{"a.md"}, kind: KindText},
		{files: []string{"a.TXT"}, kind: KindText},
		{files: []string{"a.md", "b.md"}, err: "one text file"},
		{files: []string{"a.pdf"}, err: "JPEG, PNG"},
		{files: []string{"a"}, err: "JPEG, PNG"},
		{files: []string{"a.jpg"}, dish: "b.txt", err: "dish photo"},
		{files: nil, err: "Choose"},
	} {
		kind, err := Accepts(c.files, c.dish)
		switch {
		case c.err == "" && (err != nil || kind != c.kind):
			t.Errorf("%v %q: %v, %v", c.files, c.dish, kind, err)
		case c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)):
			t.Errorf("%v %q: err = %v, want %q", c.files, c.dish, err, c.err)
		}
	}
}

func TestAcceptsTextWithPhotos(t *testing.T) {
	photos := []string{"My Soup.JPG", "b.jpeg", "c.png", "d.heic", "e.heif", "f.webp"}
	for n := 1; n <= 6; n++ {
		for _, text := range []string{"a.md", "a.TXT"} {
			files := append([]string{text}, photos[:n]...)
			if kind, err := Accepts(files, ""); err != nil || kind != KindText {
				t.Errorf("%v: %v %v", files, kind, err)
			}
		}
	}
	// the order does not matter, and the dish may be the only photo
	for _, c := range []struct {
		files []string
		dish  string
	}{{[]string{"a.jpg", "n.md"}, ""}, {[]string{"n.md"}, "a.jpg"}, {[]string{"n.md", "a.jpg"}, "a.jpg"}} {
		if kind, err := Accepts(c.files, c.dish); err != nil || kind != KindText {
			t.Errorf("%v %q: %v %v", c.files, c.dish, kind, err)
		}
	}
	for _, c := range []struct {
		files []string
		dish  string
		err   string
	}{
		{[]string{"a.md", "b.md", "c.jpg"}, "", "one text file"},
		{append([]string{"a.md", "g.jpg"}, photos...), "", "1 to 6 photos"},
		{append([]string{"a.md"}, photos...), "z.jpg", "1 to 6 photos"},
		{[]string{"a.md", "b.pdf"}, "", "JPEG, PNG"},
		{[]string{"a.md"}, "b.txt", "dish photo"},
	} {
		if _, err := Accepts(c.files, c.dish); err == nil || !strings.Contains(err.Error(), c.err) {
			t.Errorf("%v %q: %v, want %q", c.files, c.dish, err, c.err)
		}
	}
	text, attached := Split([]string{"x/b.jpg", "x/n.md", "x/a.PNG"})
	if strings.Join(text, " ") != "x/n.md" || strings.Join(attached, " ") != "x/b.jpg x/a.PNG" {
		t.Errorf("split: %v %v", text, attached)
	}
	if files, attached := Split([]string{"b.jpg", "a.jpg"}); len(files) != 2 || attached != nil {
		t.Errorf("split photos: %v %v", files, attached)
	}
}

func TestPicturePaths(t *testing.T) {
	o := options(t)
	d, err := Parse(o, withPictures(
		`  - {photo: 0, box: [0, 0, 1, 1], role: cover, alt: "../../etc"}`,
		`  - {photo: 0, box: [0, 0, 0.5, 0.5], role: step, step: 3, alt: First}`,
		`  - {photo: 0, box: [0.5, 0.5, 0.5, 0.5], role: step, step: 3, alt: Second}`,
		`  - {photo: 0, box: [0, 0.5, 0.5, 0.5], role: step, step: 1, alt: Soaking}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	const dir = "assets/images/recipes/soups/"
	write(t, filepath.Join(o.Root, dir, "bean-soup-1.PNG"), "theirs")
	page, files, err := Files(o, d)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range files {
		if f.Size <= 0 {
			t.Errorf("%s: size %d", f.Path, f.Size)
		}
		got = append(got, f.Path)
	}
	want := []string{dir + "bean-soup.jpeg", dir + "bean-soup-3.jpeg", dir + "bean-soup-4.jpeg", dir + "bean-soup-1-2.jpeg", "recipes/soups/bean-soup.md"}
	if page != want[4] || strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("%s\n%s", page, strings.Join(got, "\n"))
	}
	if _, err := os.Stat(filepath.Join(o.Root, page)); err == nil {
		t.Fatal("Files wrote")
	}
	if page, err = Save(o, d); err != nil {
		t.Fatal(err)
	}
	text := read(t, filepath.Join(o.Root, page))
	up := "../../" + dir
	for _, w := range []string{
		"1. Soak the beans.\n   ![Soaking](" + up + "bean-soup-1-2.jpeg)\n2. Cook them.\n3. Serve.\n",
		"3. Serve.\n   ![First](" + up + "bean-soup-3.jpeg)\n   ![Second](" + up + "bean-soup-4.jpeg)\n",
	} {
		if !strings.Contains(text, w) {
			t.Errorf("lacks %q:\n%s", w, text)
		}
	}
	if strings.Contains(text, "cover:") {
		t.Error("a cover line")
	}
	if read(t, filepath.Join(o.Root, dir, "bean-soup-1.PNG")) != "theirs" {
		t.Error("replaced")
	}
	// the next import: the page and its cover get -2
	d2, err := Parse(o, withPictures(`  - {photo: 0, box: [0, 0, 1, 1], role: cover}`))
	if err != nil || d2.Name != "bean-soup-2" {
		t.Fatalf("%q %v", d2.Name, err)
	}
	// a picture that waits for a page: an import with a cover takes another name, one without takes it
	write(t, filepath.Join(o.Root, dir, "Stew.jpg"), "theirs")
	o.Name = "stew"
	if d3, _ := Parse(o, withPictures(`  - {photo: 0, box: [0, 0, 1, 1], role: cover}`)); d3.Name != "stew-2" {
		t.Errorf("cover: %q", d3.Name)
	}
	if d4, _ := Parse(o, answer); d4.Name != "stew" {
		t.Errorf("no cover: %q", d4.Name)
	}
	// what the caller changed is checked again
	for _, p := range []Picture{
		{Photo: 5, Box: [4]float64{0, 0, 1, 1}, Role: RoleCover},
		{Box: [4]float64{0, 0, 2, 1}, Role: RoleCover},
		{Box: [4]float64{0, 0, 1, 1}, Role: "../x"},
		{Box: [4]float64{0, 0, 1, 1}, Role: RoleStep, Step: 8},
	} {
		bad := d
		bad.Pictures = []Picture{p}
		if _, err := Save(o, bad); err == nil {
			t.Errorf("%+v saved", p)
		}
	}
}

func TestSaveAllOrNothing(t *testing.T) {
	o := options(t)
	o.KeepOriginal = true
	d, err := Parse(o, withPictures(
		`  - {photo: 0, box: [0, 0, 1, 1], role: cover}`,
		`  - {photo: 0, box: [0, 0, 0.5, 0.5], role: step, step: 1}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	before := tree(t, o.Root)
	old := writeData
	t.Cleanup(func() { writeData = old })
	for fail := 1; fail <= 4; fail++ {
		n := 0
		writeData = func(f *os.File, b []byte) error {
			if n++; n == fail {
				return errors.New("no space left on device")
			}
			return old(f, b)
		}
		if _, err := Save(o, d); err == nil {
			t.Fatalf("file %d: no error", fail)
		}
		if got := tree(t, o.Root); got != before {
			t.Fatalf("file %d left something:\n%s", fail, got)
		}
	}
}

func TestAcceptsSources(t *testing.T) {
	recipe := func(f string) Source { return Source{File: f, Role: RoleRecipe} }
	dish := func(f string) Source { return Source{File: f, Role: RoleDish} }
	step := func(f string, n int) Source { return Source{File: f, Role: RoleStep, Step: n} }
	many := func(role string, n int) []Source {
		var out []Source
		for i := range n {
			out = append(out, Source{File: fmt.Sprintf("%s%d.jpg", role, i), Role: role, Step: 1})
		}
		return out
	}
	both := append(many(RoleRecipe, 6), many(RoleStep, 6)...)
	for name, c := range map[string]struct {
		s    []Source
		kind Kind
		err  string
	}{
		"one photo":       {s: []Source{recipe("a.jpg")}, kind: KindPhotos},
		"six and six":     {s: both, kind: KindPhotos},
		"seven recipes":   {s: many(RoleRecipe, 7), err: "1 to 6 photos"},
		"seven pictures":  {s: append(many(RoleStep, 7), recipe("r.jpg")), err: "6 pictures"},
		"text and photos": {s: []Source{dish("a.jpg"), recipe("n.md"), step("b.jpg", 1), {File: "c.jpg"}}, kind: KindText},
		"two texts":       {s: []Source{recipe("a.md"), recipe("b.txt")}, err: "one text file"},
		"text as picture": {s: []Source{recipe("a.jpg"), dish("b.md")}, err: "text file is read"},
		"photo with text": {s: []Source{recipe("a.md"), recipe("b.jpg")}, err: "not read with a text file"},
		"two dishes":      {s: []Source{recipe("r.jpg"), dish("a.jpg"), dish("b.jpg")}, err: "one dish photo"},
		"step zero":       {s: []Source{recipe("r.jpg"), step("a.jpg", 0)}, err: "step"},
		"unknown role":    {s: []Source{{File: "a.jpg", Role: "x"}}, err: "role"},
		"type":            {s: []Source{recipe("a.pdf")}, err: "JPEG, PNG"},
		"nothing to read": {s: []Source{dish("a.jpg")}, err: "Choose a source to read"},
		"nothing":         {err: "Choose a source to read"},
	} {
		kind, err := AcceptsSources(c.s)
		switch {
		case c.err == "" && (err != nil || kind != c.kind):
			t.Errorf("%s: %v, %v", name, kind, err)
		case c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)):
			t.Errorf("%s: err = %v, want %q", name, err, c.err)
		}
	}
	// a dish photo is not one of the six that are read
	if _, err := Accepts(strings.Split("a.jpg b.jpg c.jpg d.jpg e.jpg f.jpg", " "), "z.jpg"); err != nil {
		t.Error(err)
	}
}
