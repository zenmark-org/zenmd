package agents

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"math/big"
	"strconv"
	"strings"
)

// A model that cannot see must not guess (engine/page-import, behaviour 9): before an endpoint model gets its first
// photo it is sent a small picture of a random number, and its answer must hold that number.

// ErrCannotSee is what a model that did not read the number comes to.
var ErrCannotSee = errors.New("This model can't read photos. Choose one that can, or import a text file.")

const seeQuestion = "There is a number in this picture. Reply with that number in digits, and nothing else."

// CanSee asks a model server to read a number off a picture. The claude preset reads photos and is not asked. An error
// is a server that did not answer, or refused the picture.
func CanSee(ctx context.Context, a Agent) (bool, error) {
	if a.Endpoint == "" {
		return a.TakesImages(), nil
	}
	k, err := rand.Int(rand.Reader, big.NewInt(9000))
	if err != nil {
		return false, errors.New("Zenmark could not make the check picture.")
	}
	n := 1000 + int(k.Int64())
	var b bytes.Buffer
	if err := png.Encode(&b, numberImage(n)); err != nil {
		return false, errors.New("Zenmark could not make the check picture.")
	}
	var out bytes.Buffer
	if err := Ask(ctx, a, Request{Action: ActionImport, Text: seeQuestion, Images: []Image{{Mime: "image/png", Data: b.Bytes()}}}, &out); err != nil {
		return false, err
	}
	answer := strings.Map(func(r rune) rune {
		if r == ' ' || r == ',' || r == '.' {
			return -1
		}
		return r
	}, CleanReplacement(out.String()))
	return strings.Contains(answer, strconv.Itoa(n)), nil
}

// Sees is CanSee with the pass remembered, for the address and the model, in the permission file.
func (s *Store) Sees(ctx context.Context, a Agent) (bool, error) {
	if a.Endpoint == "" {
		return a.TakesImages(), nil
	}
	h := sha256.Sum256([]byte(a.Endpoint + "\x00" + a.Model))
	key := hex.EncodeToString(h[:])
	s.mu.Lock()
	seen := s.read().Sees[key]
	s.mu.Unlock()
	if seen {
		return true, nil
	}
	ok, err := CanSee(ctx, a)
	if !ok || err != nil {
		return false, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.read()
	if f.Sees == nil {
		f.Sees = map[string]bool{}
	}
	f.Sees[key] = true
	// A pass that cannot be written is asked again next time.
	_ = s.write(f)
	return true, nil
}

// Which of the seven segments each digit lights: top, upper right, lower right, bottom, lower left, upper left, middle.
var segments = [10]byte{0x3f, 0x06, 0x5b, 0x4f, 0x66, 0x6d, 0x7d, 0x07, 0x7f, 0x6f}

// numberImage is n as thick seven-segment digits, black on white.
func numberImage(n int) image.Image {
	const w, h, stroke, gap, margin = 70, 130, 16, 28, 30
	digits := strconv.Itoa(n)
	img := image.NewGray(image.Rect(0, 0, 2*margin+len(digits)*w+(len(digits)-1)*gap, 2*margin+h))
	draw.Draw(img, img.Bounds(), image.White, image.Point{}, draw.Src)
	bar := func(x0, y0, x1, y1 int) {
		draw.Draw(img, image.Rect(x0, y0, x1, y1), image.NewUniform(color.Black), image.Point{}, draw.Src)
	}
	for i, d := range digits {
		x, y, mid := margin+i*(w+gap), margin, margin+h/2
		on := segments[d-'0']
		for bit, r := range [7][4]int{
			{x, y, x + w, y + stroke},
			{x + w - stroke, y, x + w, mid + stroke/2},
			{x + w - stroke, mid - stroke/2, x + w, y + h},
			{x, y + h - stroke, x + w, y + h},
			{x, mid - stroke/2, x + stroke, y + h},
			{x, y, x + stroke, mid + stroke/2},
			{x, mid - stroke/2, x + w, mid + stroke/2},
		} {
			if on&(1<<bit) != 0 {
				bar(r[0], r[1], r[2], r[3])
			}
		}
	}
	return img
}
