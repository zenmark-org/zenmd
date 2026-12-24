package pageimport

import (
	"bytes"
	"encoding/binary"
	"github.com/zenmark-org/zenmd/builtins"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// cookbook is a small cookbook folder with two categories.
func cookbook(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, ".zenmd.yml"), "version: 1\nlayouts:\n  \"**/index.md\": landing\n  \"recipes/**\": recipe\ntemplates:\n  \"recipes/**\": recipe\n  \"techniques/**\": technique\n")
	write(t, filepath.Join(root, "index.md"), "# Cookbook\n")
	write(t, filepath.Join(root, "recipes/index.md"), "# Recipes\n")
	write(t, filepath.Join(root, "recipes/soups/index.md"), "# Soups\n")
	write(t, filepath.Join(root, "recipes/mains/index.md"), "---\ntitle: Main dishes\n---\n")
	write(t, filepath.Join(root, "recipes/drafts/x.md"), "# No index\n")
	return root
}

// picture is a w×h image: white, with a red square in the top left corner.
func picture(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	for y := 0; y < h/4; y++ {
		for x := 0; x < w/4; x++ {
			img.Set(x, y, color.RGBA{255, 0, 0, 255})
		}
	}
	return img
}

func jpegBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func pngBytes(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// withExif adds an APP1 segment with the orientation and a text that stands for the GPS position.
func withExif(jpg []byte, orientation int) []byte {
	tiff := []byte("II*\x00\x08\x00\x00\x00")
	tiff = binary.LittleEndian.AppendUint16(tiff, 1)
	tiff = binary.LittleEndian.AppendUint16(tiff, 0x0112)
	tiff = binary.LittleEndian.AppendUint16(tiff, 3)
	tiff = binary.LittleEndian.AppendUint32(tiff, 1)
	tiff = binary.LittleEndian.AppendUint32(tiff, uint32(orientation))
	tiff = binary.LittleEndian.AppendUint32(tiff, 0)
	tiff = append(tiff, []byte("GPSSECRET 44.4N 26.1E")...)
	body := append([]byte("Exif\x00\x00"), tiff...)
	seg := []byte{0xff, 0xe1}
	seg = binary.BigEndian.AppendUint16(seg, uint16(len(body)+2))
	seg = append(seg, body...)
	return append(append(append([]byte{}, jpg[:2]...), seg...), jpg[2:]...)
}

func photoFile(t *testing.T, dir, name string) string {
	t.Helper()
	data := jpegBytes(t, picture(40, 20))
	if strings.HasSuffix(name, ".png") {
		data = pngBytes(t, picture(40, 20))
	}
	return write(t, filepath.Join(dir, name), string(data))
}

// options are the options for a cookbook with one photo of a recipe.
func options(t *testing.T) Options {
	t.Helper()
	root := cookbook(t)
	return Options{PageTemplates: builtins.PageTemplates(), Plugins: builtins.Plugins(), Root: root, Template: "recipe", Files: []string{photoFile(t, t.TempDir(), "IMG_secretname.jpg")}}
}

const answer = `---
_folder: Soups
_unsure: ["the amount of salt"]
servings: 6
prep: 15m
cook: 1h
difficulty: easy
cuisine: Romanian
---
# Bean soup

A thick soup.

## Ingredients

:::ingredients
- 500 g white beans
- 1 onion
:::

## Method

1. Soak the beans.
2. Cook them.
`
