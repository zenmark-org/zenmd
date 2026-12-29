package pageimport

import (
	"bytes"
	"image/jpeg"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/agents"
)

const soupDir = "assets/images/recipes/soups/"

// textOptions are the options of a text file import into a cookbook, and the folder of the chosen files.
func textOptions(t *testing.T, text string) (Options, string) {
	t.Helper()
	o := options(t)
	dir := filepath.Join(t.TempDir(), "secretfolder")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	o.Files = []string{write(t, filepath.Join(dir, "note.txt"), text)}
	return o, dir
}

// attach reads the answer and attaches the photos with their default roles.
func attach(t *testing.T, o *Options, ans string, photos ...string) Draft {
	t.Helper()
	d, err := Parse(*o, ans)
	if err != nil {
		t.Fatal(err)
	}
	roles, _ := DefaultRoles(photos, "", d.Steps)
	o.Attached = roles
	if err := Attach(*o, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func paths(files []File) string {
	var out []string
	for _, f := range files {
		out = append(out, f.Path)
	}
	return strings.Join(out, "\n")
}

func TestAttachedNotSent(t *testing.T) {
	o, dir := textOptions(t, "bean soup, white beans")
	alone, err := Request(o)
	if err != nil {
		t.Fatal(err)
	}
	o.Attached = []Attached{{File: photoFile(t, dir, "secretname.jpg"), Role: RoleCover}, {File: photoFile(t, dir, "b.png"), Role: RoleStep, Step: 1}}
	with, err := Request(o)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(alone, with) || len(with.Images) != 0 {
		t.Errorf("the request changed: %d images\n%s", len(with.Images), with.Text)
	}
	a, _ := agents.Prompt(alone)
	b, _ := agents.Prompt(with)
	if a != b || strings.Contains(b, "secretname") {
		t.Errorf("prompt:\n%s", b)
	}
}

func TestDefaultRoles(t *testing.T) {
	describe := func(a []Attached) string {
		var out []string
		for _, x := range a {
			role := x.Role
			if role == "" {
				role = "out"
			}
			if x.Role == RoleStep {
				role += string(rune('0' + x.Step))
			}
			out = append(out, filepath.Base(x.File)+"="+role)
		}
		return strings.Join(out, " ")
	}
	for _, c := range []struct {
		photos []string
		dish   string
		steps  int
		want   string
		notes  string
	}{
		{[]string{"a.jpg", "b.jpg", "c.jpg"}, "", 2, "a.jpg=cover b.jpg=step1 c.jpg=step2", ""},
		{[]string{"x/a.jpg", "x/b.jpg", "x/c.jpg"}, "", 1, "a.jpg=cover b.jpg=step1 c.jpg=out", "c.jpg is left out: the page has no step 2."},
		{[]string{"a.jpg", "b.jpg"}, "", 0, "a.jpg=cover b.jpg=out", "b.jpg is left out: the page has no numbered steps."},
		{[]string{"a.jpg", "b.jpg", "c.jpg"}, "b.jpg", 3, "a.jpg=step1 b.jpg=cover c.jpg=step2", ""},
		{[]string{"a.jpg"}, "d.jpg", 3, "d.jpg=cover a.jpg=step1", ""},
	} {
		got, notes := DefaultRoles(c.photos, c.dish, c.steps)
		if describe(got) != c.want || strings.Join(notes, "|") != c.notes {
			t.Errorf("%v %q %d: %q %q", c.photos, c.dish, c.steps, describe(got), notes)
		}
	}
}

func TestCheckRoles(t *testing.T) {
	step := func(f string, n int) Attached { return Attached{File: "/hidden/" + f, Role: RoleStep, Step: n} }
	cover := func(f string) Attached { return Attached{File: "/hidden/" + f, Role: RoleCover} }
	if err := CheckRoles([]Attached{cover("a.jpg"), step("b.jpg", 2), step("c.jpg", 2), {File: "d.jpg"}}, 2); err != nil {
		t.Error(err)
	}
	for _, c := range []struct {
		a    []Attached
		want string
	}{
		{[]Attached{cover("a.jpg"), cover("b.jpg")}, "Choose one cover"},
		{[]Attached{step("b.jpg", 3)}, "b.jpg: there is no step 3"},
		{[]Attached{step("b.jpg", 0)}, "b.jpg: there is no step 0"},
		{[]Attached{{File: "/hidden/e.jpg", Role: "../x"}}, "e.jpg"},
	} {
		err := CheckRoles(c.a, 2)
		if err == nil || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "hidden") {
			t.Errorf("%v: %v", c.a, err)
		}
	}
	// two for one step are both kept, in the order given
	o, dir := textOptions(t, "soup")
	d, err := Parse(o, withPictures())
	if err != nil {
		t.Fatal(err)
	}
	o.Attached = []Attached{
		{File: photoFile(t, dir, "one.jpg"), Role: RoleStep, Step: 2},
		{File: photoFile(t, dir, "two.jpg"), Role: RoleStep, Step: 2},
	}
	if err := Attach(o, &d); err != nil {
		t.Fatal(err)
	}
	page, err := SaveWithAttached(o, d)
	if err != nil {
		t.Fatal(err)
	}
	up := "../../" + soupDir
	want := "2. Cook them.\n   ![Step 2](" + up + "bean-soup-2.jpeg)\n   ![Step 2](" + up + "bean-soup-3.jpeg)\n3. Serve."
	if text := read(t, filepath.Join(o.Root, page)); !strings.Contains(text, want) {
		t.Errorf("lacks %q:\n%s", want, text)
	}
}

func TestAttachedSaved(t *testing.T) {
	o, dir := textOptions(t, "soup")
	// turned by its EXIF: 40x20 stored, upright it is 20x40
	turned := write(t, filepath.Join(dir, "My Photo.JPG"), string(withExif(jpegBytes(t, picture(40, 20)), 6)))
	step := photoFile(t, dir, "s.png")
	d := attach(t, &o, withPictures(), turned, step)
	page, files, err := FilesWithAttached(o, d)
	if err != nil {
		t.Fatal(err)
	}
	want := soupDir + "bean-soup.jpeg\n" + soupDir + "bean-soup-1.jpeg\nrecipes/soups/bean-soup.md"
	if page != "recipes/soups/bean-soup.md" || paths(files) != want {
		t.Fatalf("%s\n%s", page, paths(files))
	}
	if _, err := SaveWithAttached(o, d); err != nil {
		t.Fatal(err)
	}
	data := read(t, filepath.Join(o.Root, soupDir, "bean-soup.jpeg"))
	cfg, err := jpeg.DecodeConfig(strings.NewReader(data))
	if err != nil || cfg.Width >= cfg.Height {
		t.Errorf("not upright: %dx%d %v", cfg.Width, cfg.Height, err)
	}
	if bytes.Contains([]byte(data), []byte("Exif")) {
		t.Error("metadata was kept")
	}
	text := read(t, filepath.Join(o.Root, page))
	if !strings.Contains(text, "1. Soak the beans.\n   ![Step 1](../../"+soupDir+"bean-soup-1.jpeg)\n") || strings.Contains(text, "cover:") {
		t.Errorf("page:\n%s", text)
	}

	// over 40 megapixels: refused by name, before it is decoded
	o, dir = textOptions(t, "soup")
	big := write(t, filepath.Join(dir, "huge.png"), string(pngHeader(10000, 5000)))
	d, err = Parse(o, withPictures())
	if err != nil {
		t.Fatal(err)
	}
	o.Attached = []Attached{{File: big, Role: RoleCover}}
	for _, err := range []error{o.CheckPhoto(big), Attach(o, &d)} {
		if err == nil || !strings.Contains(err.Error(), "huge.png") || !strings.Contains(err.Error(), "40 megapixels") || strings.Contains(err.Error(), "secretfolder") {
			t.Errorf("oversized: %v", err)
		}
	}
}

func TestAttachedReplacesLinked(t *testing.T) {
	o, dir := textOptions(t, "")
	photoFile(t, dir, "soup.jpg")
	photoFile(t, dir, "cook.jpg")
	o.Files = []string{write(t, filepath.Join(dir, "note.md"), "# Soup\n\n![s](soup.jpg)\n\n## Method\n\n1. Soak.\n2. Cook.\n   ![c](cook.jpg)\n")}
	d := attach(t, &o, withPictures(), photoFile(t, dir, "new.jpg"), photoFile(t, dir, "one.jpg"), photoFile(t, dir, "two.jpg"))
	notes := strings.Join(d.Check, "\n")
	for _, want := range []string{"The attached photo replaces soup.jpg for the cover", "The attached photo replaces cook.jpg for step 2"} {
		if !strings.Contains(notes, want) {
			t.Errorf("lacks %q:\n%s", want, notes)
		}
	}
	_, files, err := FilesWithAttached(o, d)
	if err != nil {
		t.Fatal(err)
	}
	want := soupDir + "bean-soup.jpeg\n" + soupDir + "bean-soup-1.jpeg\n" + soupDir + "bean-soup-2.jpeg\nrecipes/soups/bean-soup.md"
	if paths(files) != want {
		t.Errorf("%s", paths(files))
	}
	// a linked picture that nothing replaces stays, and shares its step
	o.Attached = []Attached{{File: photoFile(t, dir, "x.jpg"), Role: RoleStep, Step: 2}}
	d, err = Parse(o, withPictures())
	if err != nil {
		t.Fatal(err)
	}
	d.Pictures[1].Role, d.Pictures[1].Step = RoleStep, 2
	o.Attached[0].Step = 3
	if err := Attach(o, &d); err != nil {
		t.Fatal(err)
	}
	d.Pictures[2].Step = 2 // chosen in the dialog
	_, files, err = FilesWithAttached(o, d)
	if err != nil {
		t.Fatal(err)
	}
	want = soupDir + "bean-soup.jpeg\n" + soupDir + "bean-soup-2.jpeg\n" + soupDir + "bean-soup-3.jpeg\nrecipes/soups/bean-soup.md"
	if paths(files) != want {
		t.Errorf("shared step: %s", paths(files))
	}
	// two covers chosen in the dialog
	d.Pictures[2].Role = RoleCover
	if _, _, err := FilesWithAttached(o, d); err == nil || !strings.Contains(err.Error(), "one cover") {
		t.Errorf("two covers: %v", err)
	}
	// an attached picture that was not chosen
	d.Pictures = []Picture{{Photo: -9, Box: [4]float64{0, 0, 1, 1}, Role: RoleCover}}
	if _, _, err := FilesWithAttached(o, d); err == nil {
		t.Error("an unknown photo was saved")
	}
}

func TestAttachedNeverReplaces(t *testing.T) {
	o, dir := textOptions(t, "soup")
	write(t, filepath.Join(o.Root, soupDir, "bean-soup.png"), "theirs")
	write(t, filepath.Join(o.Root, soupDir, "bean-soup-2-1.jpg"), "theirs too")
	d := attach(t, &o, withPictures(), photoFile(t, dir, "a.jpg"), photoFile(t, dir, "b.jpg"))
	if d.Name != "bean-soup-2" {
		t.Errorf("name %q", d.Name)
	}
	d.Name = "bean-soup" // as typed in the dialog
	page, err := SaveWithAttached(o, d)
	if err != nil || page != "recipes/soups/bean-soup-2.md" {
		t.Fatalf("%q %v", page, err)
	}
	for f, want := range map[string]string{"bean-soup.png": "theirs", "bean-soup-2-1.jpg": "theirs too"} {
		if read(t, filepath.Join(o.Root, soupDir, f)) != want {
			t.Error("replaced", f)
		}
	}
	for _, f := range []string{"bean-soup-2.jpeg", "bean-soup-2-1-2.jpeg"} {
		if _, err := os.Stat(filepath.Join(o.Root, soupDir, f)); err != nil {
			t.Error(err)
		}
	}
	// nothing is left when a write fails
	before := tree(t, o.Root)
	old := writeData
	t.Cleanup(func() { writeData = old })
	n := 0
	writeData = func(f *os.File, b []byte) error {
		if n++; n == 2 {
			return os.ErrInvalid
		}
		return old(f, b)
	}
	if _, err := SaveWithAttached(o, d); err == nil {
		t.Fatal("no error")
	}
	if got := tree(t, o.Root); got != before {
		t.Errorf("left something:\n%s", got)
	}
}

func TestAttachedNoImages(t *testing.T) {
	o, dir := textOptions(t, "soup")
	o.NoPictures = true
	d := attach(t, &o, withPictures(), photoFile(t, dir, "a.jpg"))
	if _, files, err := FilesWithAttached(o, d); err != nil || len(files) != 1 {
		t.Errorf("%v %v", paths(files), err)
	}
}

func TestOnlyRecipeSent(t *testing.T) {
	o := options(t)
	dir := t.TempDir()
	colour := func(name string, side int) string {
		return write(t, filepath.Join(dir, name), string(jpegBytes(t, picture(side, side))))
	}
	sources := []Source{
		{File: colour("zzdish.jpg", 32), Role: RoleDish},
		{File: colour("page1.jpg", 40), Role: RoleRecipe},
		{File: colour("zzstep.jpg", 48), Role: RoleStep, Step: 1},
		{File: colour("unused.jpg", 56)},
		{File: colour("page2.jpg", 64), Role: RoleRecipe},
	}
	files := Read(sources)
	if len(files) != 2 || filepath.Base(files[0]) != "page1.jpg" || filepath.Base(files[1]) != "page2.jpg" {
		t.Fatalf("read: %v", files)
	}
	dish, attached := SourcePictures(sources, KindPhotos, true)
	if filepath.Base(dish) != "zzdish.jpg" || len(attached) != 2 || attached[0].Role != RoleStep || attached[1].Role != "" {
		t.Fatalf("%s %+v", dish, attached)
	}
	// without a picture field, or with a text file, the dish photo is an attached cover
	for _, c := range []struct {
		kind  Kind
		image bool
	}{{KindPhotos, false}, {KindText, true}} {
		if d, a := SourcePictures(sources, c.kind, c.image); d != "" || len(a) != 3 || a[0].Role != RoleCover {
			t.Errorf("%v: %q %+v", c, d, a)
		}
	}
	o.Files, o.Attached = files, attached
	r, err := Request(o)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Images) != 2 {
		t.Fatalf("%d images", len(r.Images))
	}
	for i, side := range []int{40, 64} {
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(r.Images[i].Data))
		if err != nil || cfg.Width != side {
			t.Errorf("image %d is %d wide", i, cfg.Width)
		}
	}
	for _, not := range []string{"zzdish.jpg", "zzstep.jpg", "unused.jpg", "page1.jpg"} {
		if strings.Contains(r.Text, not) {
			t.Errorf("a file name is sent: %s", not)
		}
	}
}

// A photo import takes pictures too: a chosen one replaces the one the agent found for the same role.
func TestAttachedToPhotos(t *testing.T) {
	o := options(t)
	dir := t.TempDir()
	d, err := Parse(o, withPictures(
		`  - {photo: 0, box: [0, 0, 1, 1], role: cover}`,
		`  - {photo: 0, box: [0, 0, 0.5, 0.5], role: step, step: 2}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	o.Attached = []Attached{{File: photoFile(t, dir, "cook.jpg"), Role: RoleStep, Step: 2}}
	if err := Attach(o, &d); err != nil {
		t.Fatal(err)
	}
	if d.Pictures[0].Role != RoleCover || d.Pictures[1].Role != "" || d.Pictures[2].Photo != -1 {
		t.Errorf("%+v", d.Pictures)
	}
	if !strings.Contains(strings.Join(d.Check, "\n"), "replaces the picture found for step 2") {
		t.Errorf("%q", d.Check)
	}
	if _, err := SaveWithAttached(o, d); err != nil {
		t.Fatal(err)
	}
}
