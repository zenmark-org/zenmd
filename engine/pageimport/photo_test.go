package pageimport

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func decoded(t *testing.T, b []byte) image.Image {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func red(img image.Image, x, y int) bool {
	r, g, _, _ := img.At(x, y).RGBA()
	return r > 0xc000 && g < 0x4000
}

func TestPrepare(t *testing.T) {
	// The red square of the stored picture's top left ends where each orientation puts it.
	for o, want := range map[int][2]bool{ // [right half, bottom half]
		1: {false, false}, 2: {true, false}, 3: {true, true}, 4: {false, true},
		5: {false, false}, 6: {true, false}, 7: {true, true}, 8: {false, true},
	} {
		out, err := prepare(withExif(jpegBytes(t, picture(80, 40)), o), ".jpg")
		if err != nil {
			t.Fatal(err)
		}
		img := decoded(t, out)
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		wantW, wantH := 80, 40
		if o >= 5 {
			wantW, wantH = 40, 80
		}
		if w != wantW || h != wantH {
			t.Errorf("orientation %d: %d×%d", o, w, h)
			continue
		}
		x, y := 2, 2
		if want[0] {
			x = w - 3
		}
		if want[1] {
			y = h - 3
		}
		if !red(img, x, y) {
			t.Errorf("orientation %d: the square is not at %d,%d", o, x, y)
		}
	}
	// scaled to 2,000 on the long side, never up
	big, err := prepare(jpegBytes(t, picture(5000, 2500)), ".jpg")
	if err != nil {
		t.Fatal(err)
	}
	if b := decoded(t, big).Bounds(); b.Dx() != 2000 || b.Dy() != 1000 {
		t.Errorf("scaled to %v", b)
	}
	// a transparent PNG goes onto white
	clear := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	clear.Set(0, 0, color.NRGBA{0, 0, 0, 0})
	out, err := prepare(pngBytes(t, clear), ".png")
	if err != nil {
		t.Fatal(err)
	}
	if r, _, _, _ := decoded(t, out).At(5, 5).RGBA(); r < 0xf000 {
		t.Errorf("not white: %x", r)
	}
}

func TestDropsLocation(t *testing.T) {
	src := withExif(jpegBytes(t, picture(40, 20)), 6)
	out, err := prepare(src, ".jpg")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out, []byte("Exif")) || bytes.Contains(out, []byte("GPSSECRET")) {
		t.Error("camera details are still there")
	}
	// the chosen file is not changed
	o := options(t)
	p := write(t, filepath.Join(t.TempDir(), "a.jpg"), string(src))
	o.Files = []string{p}
	if _, err := Request(o); err != nil {
		t.Fatal(err)
	}
	if read(t, p) != string(src) {
		t.Error("the original was changed")
	}
}

func TestOrientationMalformed(t *testing.T) {
	good := withExif(jpegBytes(t, picture(8, 8)), 6)
	if got := orientation(good); got != 6 {
		t.Fatalf("orientation = %d", got)
	}
	for n := 0; n < 80; n++ { // cut anywhere: no panic
		orientation(good[:n])
	}
	for i := 2; i < 60; i++ {
		b := append([]byte{}, good...)
		b[i], b[i+1] = 0xff, 0xff
		orientation(b)
	}
	if orientation(withExif(jpegBytes(t, picture(8, 8)), 99)) != 1 {
		t.Error("an unknown value is upright")
	}
}

// pngHeader is a PNG that only says how big it is.
func pngHeader(w, h int) []byte {
	b := []byte("\x89PNG\r\n\x1a\n")
	ihdr := []byte("IHDR")
	ihdr = binary.BigEndian.AppendUint32(ihdr, uint32(w))
	ihdr = binary.BigEndian.AppendUint32(ihdr, uint32(h))
	ihdr = append(ihdr, 8, 2, 0, 0, 0)
	b = binary.BigEndian.AppendUint32(b, 13)
	b = append(b, ihdr...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(ihdr))
}

func TestLimits(t *testing.T) {
	if _, err := prepare(pngHeader(20000, 20000), ".png"); err == nil || !strings.Contains(err.Error(), "100 megapixels") {
		t.Errorf("400 MP: %v", err)
	}
	o := options(t)
	p := filepath.Join(t.TempDir(), "huge.jpg")
	write(t, p, "")
	if err := os.Truncate(p, 40<<20+1); err != nil {
		t.Fatal(err)
	}
	o.Files = []string{p}
	if _, err := Request(o); err == nil || !strings.Contains(err.Error(), "40 MB") {
		t.Errorf("40 MB: %v", err)
	}
	if _, err := prepare([]byte("not a picture"), ".jpg"); err == nil {
		t.Error("not a picture")
	}
}

func TestConvert(t *testing.T) {
	oldOS, oldSips := goos, runSips
	t.Cleanup(func() { goos, runSips = oldOS, oldSips })
	goos = "linux"
	for _, ext := range []string{".heic", ".webp"} {
		if _, err := prepare([]byte("x"), ext); err == nil || !strings.Contains(err.Error(), "Save it as JPEG first.") {
			t.Errorf("%s: %v", ext, err)
		}
	}
	goos = "darwin"
	var given []byte
	converted := withExif(jpegBytes(t, picture(80, 40)), 6)
	runSips = func(_ context.Context, in, out string) error {
		given, _ = os.ReadFile(in)
		if filepath.Ext(in) != ".heic" || strings.HasPrefix(filepath.Base(in), "-") {
			t.Errorf("in = %s", in)
		}
		return os.WriteFile(out, converted, 0o600)
	}
	out, err := prepare([]byte("heic bytes"), ".heic")
	if err != nil {
		t.Fatal(err)
	}
	if string(given) != "heic bytes" {
		t.Errorf("sips got %q", given)
	}
	if b := decoded(t, out).Bounds(); b.Dx() != 40 || b.Dy() != 80 {
		t.Errorf("not upright: %v", b)
	}
	runSips = func(context.Context, string, string) error { return errors.New("boom") }
	if _, err := prepare([]byte("x"), ".heic"); err == nil {
		t.Error("a failed conversion")
	}
}
