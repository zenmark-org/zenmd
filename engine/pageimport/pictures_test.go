package pageimport

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const stepsAnswer = `---
_folder: Soups
_pictures:
%s
---
# Bean soup

A thick soup.

## Ingredients

:::ingredients
- 500 g white beans
:::

## Method

1. Soak the beans.
2. Cook them.
3. Serve.
`

func withPictures(lines ...string) string {
	return strings.Replace(stepsAnswer, "%s", strings.Join(lines, "\n"), 1)
}

// roles is each picture as "role step photo".
func roles(p []Picture) string {
	var out []string
	for _, x := range p {
		role := x.Role
		if role == "" {
			role = "none"
		}
		if x.Role == RoleStep {
			role += string(rune('0' + x.Step))
		}
		out = append(out, role+"@"+string(rune('0'+x.Photo)))
	}
	return strings.Join(out, " ")
}

func TestPicturesFromAnswer(t *testing.T) {
	o := options(t)
	d, err := Parse(o, withPictures(
		`  - {photo: 0, box: [0, 0, 1, 1], role: cover, alt: "A bowl of [soup]"}`,
		`  - {photo: 0, box: [0.5, 0.5, 0.4, 0.4], role: step, step: 2, alt: Beans}`,
		`  - {photo: 0, box: [0.8, 0.1, 0.4, 0.4], role: step, step: 1}`, // outside
		`  - {photo: 0, box: [0.1, 0.1, 0.04, 0.4], role: step, step: 1}`, // too small
		`  - {photo: 0, box: [0.1, 0.1, 0.4, 0.4], role: poster}`,
		`  - {photo: 3, box: [0.1, 0.1, 0.4, 0.4], role: cover}`,
		`  - {photo: 0, box: [0.1, 0.1, 0.4], role: cover}`,
		`  - {photo: 0, box: [0.1, 0.1, 0.4, 0.4], role: step, step: 9}`,
		`  - {photo: 0, box: [0.1, 0.1, 0.4, 0.4], role: cover}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	if got := roles(d.Pictures); got != "cover@0 step2@0 none@0 none@0" {
		t.Errorf("pictures %q", got)
	}
	if d.Pictures[0].Alt != "A bowl of soup" || d.Pictures[2].Alt == "" {
		t.Errorf("alt %q %q", d.Pictures[0].Alt, d.Pictures[2].Alt)
	}
	if d.Steps != 3 || d.StepHeading != "Method" {
		t.Errorf("steps %d %q", d.Steps, d.StepHeading)
	}
	for _, want := range []string{"outside the photo", "too small", "role", "not one of the photos", "no step 9", "one cover"} {
		if !has(d.Check, want) {
			t.Errorf("To check lacks %q: %v", want, d.Check)
		}
	}
	if strings.Contains(d.Text, "_pictures") || strings.Contains(d.Text, "![") || strings.Contains(d.Text, "cover:") {
		t.Errorf("text:\n%s", d.Text)
	}
	var many []string
	for range 15 {
		many = append(many, `  - {photo: 0, box: [0, 0, 0.5, 0.5], role: step, step: 1}`)
	}
	if d, _ = Parse(o, withPictures(many...)); len(d.Pictures) != 12 || !has(d.Check, "12") {
		t.Errorf("%d pictures, %v", len(d.Pictures), d.Check)
	}
	// one line of flow style, as the spec writes it, and without the underscore
	if d, _ = Parse(o, strings.Replace(answer, "_folder: Soups", "_folder: Soups\npictures: [{\"photo\": 0, \"box\": [0, 0, 1, 0.5], \"role\": \"cover\"}]", 1)); roles(d.Pictures) != "cover@0" {
		t.Errorf("flow: %v", d.Pictures)
	}
	if d, _ = Parse(o, answer); len(d.Pictures) != 0 {
		t.Errorf("none: %v", d.Pictures)
	}
	o.NoPictures = true
	if d, _ = Parse(o, withPictures(`  - {photo: 0, box: [0, 0, 1, 1], role: cover}`)); len(d.Pictures) != 0 {
		t.Errorf("--no-images: %v", d.Pictures)
	}
	r, err := Request(o)
	if err != nil || strings.Contains(r.Text, "_pictures") {
		t.Errorf("--no-images asks: %v", err)
	}
	o.NoPictures = false
	if r, _ = Request(o); !strings.Contains(r.Text, "_pictures") || !strings.Contains(r.Text, "box") {
		t.Errorf("not asked:\n%s", r.Text)
	}
}

func TestPicturesFromText(t *testing.T) {
	o := options(t)
	dir := t.TempDir()
	outside := t.TempDir()
	photoFile(t, outside, "secret.jpg")
	photoFile(t, dir, "top.jpg")
	photoFile(t, dir, "my step.png")
	photoFile(t, dir, "sub/two.jpg")
	photoFile(t, dir, "loose.jpg")
	write(t, filepath.Join(dir, "broken.jpg"), "not a picture")
	write(t, filepath.Join(dir, "huge.png"), string(pngHeader(20000, 20000)))
	if err := os.Symlink(filepath.Join(outside, "secret.jpg"), filepath.Join(dir, "link.jpg")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "out")); err != nil {
		t.Fatal(err)
	}
	note := write(t, filepath.Join(dir, "soup.md"), "# Bean soup\n\n![The soup](top.jpg)\n\n## Ingredients\n\n- beans\n\n![Extra](loose.jpg)\n\n"+
		"## Method\n\n1. Soak.\n   ![Soaking](<my step.png>)\n2. Cook.\n\n   ![Cooking](sub/two.jpg)\n3. Serve.\n   ![x](link.jpg) ![x](out/secret.jpg) ![x](../secret.jpg) "+
		"![x]("+filepath.Join(outside, "secret.jpg")+") ![x](https://example.com/a.jpg) ![x](missing.jpg) ![x](broken.jpg) ![x](huge.png)\n\n```\n![code](top.jpg)\n```\n")
	o.Files = []string{note}
	d, err := Parse(o, strings.Replace(answer, "_folder: Soups", "_folder: Soups\n_pictures: [{photo: 0, box: [0,0,1,1], role: cover}]", 1))
	if err != nil {
		t.Fatal(err)
	}
	if got := roles(d.Pictures); got != "cover@0 none@1 step1@2 step2@3" {
		t.Errorf("pictures %q %v", got, d.Check)
	}
	if d.Pictures[0].Alt != "The soup" || d.Pictures[0].Box != [4]float64{0, 0, 1, 1} {
		t.Errorf("%+v", d.Pictures[0])
	}
	if !has(d.Check, "broken.jpg") || !has(d.Check, "huge.png") {
		t.Errorf("check %v", d.Check)
	}
	for i := range d.Pictures {
		b, err := o.PictureSource(d.Pictures[i].Photo)
		if err != nil || !strings.HasPrefix(string(b), "\xff\xd8") {
			t.Errorf("source %d: %v", i, err)
		}
	}
	if _, err := o.PictureSource(99); err == nil {
		t.Error("no such picture")
	}
}

func TestDishPhotoWins(t *testing.T) {
	o := options(t)
	dish := photoFile(t, t.TempDir(), "dish.jpg")
	// the dish photo is not sent, so the agent's photo 0 is the second file
	o.Files = []string{dish, o.Files[0]}
	o.Dish = dish
	d, err := Parse(o, withPictures(
		`  - {photo: 0, box: [0, 0, 1, 1], role: cover}`,
		`  - {photo: 0, box: [0, 0, 0.5, 0.5], role: cover, step: 2}`,
		`  - {photo: 0, box: [0, 0, 0.5, 0.5], role: step, step: 3}`,
	))
	if err != nil {
		t.Fatal(err)
	}
	if got := roles(d.Pictures); got != "step2@1 step3@1" {
		t.Errorf("pictures %q", got)
	}
	if !strings.Contains(d.Text, "cover: images/bean-soup.jpg") {
		t.Errorf("text:\n%s", d.Text)
	}
}

func TestCleanPicture(t *testing.T) {
	red := color.RGBA{200, 0, 0, 255}
	// a red square with a white margin of 20 on a 200×200 photo: 10% of each side is trimmed, no more
	framed := func(margin int) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 200, 200))
		draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
		draw.Draw(img, image.Rect(margin, margin, 200-margin, 200-margin), image.NewUniform(red), image.Point{}, draw.Src)
		return img
	}
	size := func(img image.Image, box [4]float64, long int) string {
		t.Helper()
		out, err := CleanPicture(img, Picture{Box: box, Role: RoleCover}, long)
		if err != nil {
			return err.Error()
		}
		return out.Bounds().Size().String()
	}
	all := [4]float64{0, 0, 1, 1}
	for _, c := range []struct {
		name string
		got  string
		want string
	}{
		{"small margin", size(framed(10), all, 1600), "(180,180)"},
		{"large margin", size(framed(60), all, 1600), "(160,160)"},
		{"crop", size(framed(60), [4]float64{0.25, 0.25, 0.5, 0.25}, 1600), "(80,40)"}, // plain: 10% a side
		{"scaled", size(framed(0), all, 100), "(100,100)"},
		{"never up", size(framed(0), all, 5000), "(200,200)"},
	} {
		if c.got != c.want {
			t.Errorf("%s: %s, want %s", c.name, c.got, c.want)
		}
	}
	noisy := image.NewRGBA(image.Rect(0, 0, 40, 40))
	for y := range 40 {
		for x := range 40 {
			noisy.Set(x, y, color.RGBA{uint8(x * 6), uint8(y * 6), 0, 255})
		}
	}
	if got := size(noisy, all, 1600); got != "(40,40)" {
		t.Errorf("no border: %s", got)
	}
	clear := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	out, err := CleanPicture(clear, Picture{Box: all}, 1600)
	if err != nil {
		t.Fatal(err)
	}
	if r, g, b, a := out.At(5, 5).RGBA(); r != 0xffff || g != 0xffff || b != 0xffff || a != 0xffff {
		t.Error("transparency is not white")
	}
	for name, box := range map[string][4]float64{"outside": {0.5, 0, 0.6, 1}, "one pixel": {0, 0, 0.005, 0.005}, "negative": {-0.2, 0, 0.5, 0.5}} {
		if _, err := CleanPicture(noisy, Picture{Box: box}, 1600); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := CleanPicture(image.NewUniform(red), Picture{Box: all}, 1600); err == nil {
		t.Error("an endless picture")
	}
	if _, err := decodePicture(pngHeader(10000, 5000)); err == nil || !strings.Contains(err.Error(), "40 megapixels") {
		t.Errorf("40 MP: %v", err)
	}
	if _, err := decodePicture([]byte("nope")); err == nil {
		t.Error("malformed")
	}
	// saved as JPEG with nothing else: a location in the source does not come along
	o := options(t)
	p := write(t, filepath.Join(t.TempDir(), "gps.jpg"), string(withExif(jpegBytes(t, picture(400, 200)), 1)))
	o.Files = []string{p}
	b, err := o.cut(Picture{Box: all, Role: RoleCover})
	if err != nil || bytes.Contains(b, []byte("GPSSECRET")) || bytes.Contains(b, []byte("Exif")) {
		t.Fatalf("%v", err)
	}
	if cfg, err := jpeg.DecodeConfig(bytes.NewReader(b)); err != nil || cfg.Width > 1600 {
		t.Errorf("%v %+v", err, cfg)
	}
}
