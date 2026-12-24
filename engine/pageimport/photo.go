package pageimport

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png" // PNG photos
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	maxPixels = 100_000_000
	maxSide   = 2000
)

var (
	goos    = runtime.GOOS
	runSips = sips // the tests replace it
)

// sips converts a HEIC or WebP photo to JPEG with the Mac's own tool.
func sips(ctx context.Context, in, out string) error {
	cmd := exec.CommandContext(ctx, "/usr/bin/sips", "-s", "format", "jpeg", in, "--out", out)
	cmd.Env = []string{}
	cmd.WaitDelay = time.Second
	return cmd.Run()
}

// convert is data (a file with the extension ext) as JPEG.
func convert(data []byte, ext string) ([]byte, error) {
	if goos != "darwin" {
		return nil, errors.New("HEIC and WebP photos are read on a Mac only. Save it as JPEG first.")
	}
	dir, err := os.MkdirTemp("", "zenmark-import-")
	if err != nil {
		return nil, errors.New("The photo could not be converted.")
	}
	defer os.RemoveAll(dir)
	in, out := filepath.Join(dir, "photo"+ext), filepath.Join(dir, "photo.jpg")
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return nil, errors.New("The photo could not be converted.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := runSips(ctx, in, out); err != nil {
		return nil, errors.New("The photo could not be converted. Save it as JPEG first.")
	}
	return readFile(out)
}

// prepare turns a photo upright, scales it to at most 2,000 px on its long side and saves it again as JPEG, which drops
// the camera's details. The size is read from the header before the picture is decoded.
func prepare(data []byte, ext string) ([]byte, error) {
	switch ext = strings.ToLower(ext); ext {
	case ".heic", ".heif", ".webp":
		converted, err := convert(data, ext)
		if err != nil {
			return nil, err
		}
		data = converted
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("The photo could not be read: it is not a JPEG or PNG picture.")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return nil, errors.New("The photo is larger than 100 megapixels.")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, errors.New("The photo could not be read.")
	}
	// Onto white, so that a transparent picture does not turn black.
	flat := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	draw.Draw(flat, flat.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), img, img.Bounds().Min, draw.Over)
	out := turn(shrink(flat, maxSide), orientation(data))
	var b bytes.Buffer
	if err := jpeg.Encode(&b, out, &jpeg.Options{Quality: 85}); err != nil {
		return nil, fmt.Errorf("The photo could not be saved: %v", err)
	}
	return b.Bytes(), nil
}

// shrink scales src down, by averaging, so that its long side is at most long.
func shrink(src *image.RGBA, long int) *image.RGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if max(w, h) <= long {
		return src
	}
	nw, nh := max(1, w*long/max(w, h)), max(1, h*long/max(w, h))
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := range nh {
		y0, y1 := y*h/nh, max(y*h/nh+1, (y+1)*h/nh)
		for x := range nw {
			x0, x1 := x*w/nw, max(x*w/nw+1, (x+1)*w/nw)
			var sum [4]int
			for sy := y0; sy < y1; sy++ {
				row := src.Pix[src.PixOffset(x0, sy) : src.PixOffset(x1-1, sy)+4]
				for i, v := range row {
					sum[i&3] += int(v)
				}
			}
			n := (x1 - x0) * (y1 - y0)
			at := dst.PixOffset(x, y)
			for c := range sum {
				dst.Pix[at+c] = uint8(sum[c] / n)
			}
		}
	}
	return dst
}

// turn applies an EXIF orientation (1 to 8), so that the picture is upright.
func turn(src *image.RGBA, o int) *image.RGBA {
	if o <= 1 || o > 8 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := range dh {
		for x := range dw {
			var sx, sy int
			switch o {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			case 8:
				sx, sy = w-1-y, x
			}
			copy(dst.Pix[dst.PixOffset(x, y):][:4], src.Pix[src.PixOffset(sx, sy):][:4])
		}
	}
	return dst
}

// photo is the prepared photo of a chosen file, once per Cache.
func (o Options) photo(path string) ([]byte, error) {
	c := o.Cache
	if c != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		if b, ok := c.m[path]; ok {
			return b, nil
		}
	}
	data, err := readFile(path)
	if err != nil {
		return nil, err
	}
	out, err := prepare(data, filepath.Ext(path))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	if c != nil {
		if c.m == nil {
			c.m = map[string][]byte{}
		}
		c.m[path] = out
	}
	return out, nil
}

// Photo is the prepared photo of one of the chosen files, for the app to show.
func (o Options) Photo(path string) ([]byte, error) { return o.photo(path) }
