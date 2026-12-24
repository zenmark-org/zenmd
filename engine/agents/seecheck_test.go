package agents

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// sightServer is a model server that reads the number off the picture by comparing it with the pictures Zenmark draws.
func sightServer(t *testing.T, answer func(n int) string) (*httptest.Server, *int, *[]string) {
	hits := 0
	var questions []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		hits++
		b, _ := io.ReadAll(req.Body)
		var body struct {
			Messages []struct {
				Content []struct {
					Type     string `json:"type"`
					Text     string `json:"text"`
					ImageURL struct {
						URL string `json:"url"`
					} `json:"image_url"`
				} `json:"content"`
			} `json:"messages"`
		}
		if err := json.Unmarshal(b, &body); err != nil {
			t.Error(err)
			return
		}
		c := body.Messages[0].Content
		questions = append(questions, c[0].Text)
		raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(c[1].ImageURL.URL, "data:image/png;base64,"))
		if err != nil {
			t.Error(err)
			return
		}
		sse(w, chunk(answer(readNumber(t, raw))), finish("stop"))
	}))
	t.Cleanup(srv.Close)
	return srv, &hits, &questions
}

func readNumber(t *testing.T, raw []byte) int {
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Error(err)
		return 0
	}
	for n := 1000; n <= 9999; n++ {
		if same(img, numberImage(n)) {
			return n
		}
	}
	t.Error("no number matches the picture")
	return 0
}

func same(a, b image.Image) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	r := a.Bounds()
	for y := r.Min.Y; y < r.Max.Y; y += 5 {
		for x := r.Min.X; x < r.Max.X; x += 5 {
			r1, _, _, _ := a.At(x, y).RGBA()
			r2, _, _, _ := b.At(x, y).RGBA()
			if r1 != r2 {
				return false
			}
		}
	}
	return true
}

func TestBlindModel(t *testing.T) {
	srv, _, qs := sightServer(t, func(n int) string { return "I cannot see images, but it may be 12." })
	ok, err := CanSee(context.Background(), endpointAgent(srv.URL))
	if err != nil || ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if regexp.MustCompile(`\d{4}`).MatchString((*qs)[0]) {
		t.Errorf("the question holds a number: %q", (*qs)[0])
	}
	s := NewStore(t.TempDir())
	if ok, _ := s.Sees(context.Background(), endpointAgent(srv.URL)); ok {
		t.Error("a blind model passed")
	}
	// a thought is not an answer
	srv2, _, _ := sightServer(t, func(n int) string { return "<think>" + strconv.Itoa(n) + "</think>No idea" })
	if ok, _ := CanSee(context.Background(), endpointAgent(srv2.URL)); ok {
		t.Error("a number in the thinking passed")
	}
}

func TestRemembered(t *testing.T) {
	srv, hits, _ := sightServer(t, func(n int) string { return "The number is " + strconv.Itoa(n) + "." })
	dir := t.TempDir()
	a := endpointAgent(srv.URL)
	a.Model = "m1"
	if err := NewStore(dir).AllowImages(a); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		ok, err := NewStore(dir).Sees(context.Background(), a)
		if err != nil || !ok {
			t.Fatalf("ok=%v err=%v", ok, err)
		}
	}
	if *hits != 1 {
		t.Errorf("asked %d times", *hits)
	}
	if !NewStore(dir).AllowedImages(a) {
		t.Error("remembering a pass lost the permission")
	}
	a.Model = "m2"
	if _, err := NewStore(dir).Sees(context.Background(), a); err != nil || *hits != 2 {
		t.Errorf("another model is checked again (%d, %v)", *hits, err)
	}
	if ok, err := CanSee(context.Background(), Agent{Preset: PresetClaude}); !ok || err != nil {
		t.Error("the claude preset is not checked")
	}
}

func TestNumberImage(t *testing.T) {
	img := numberImage(8888)
	r, _, _, _ := img.At(0, 0).RGBA()
	if r != 0xffff {
		t.Error("the ground is white")
	}
	run, best := 0, 1<<30
	b := img.Bounds()
	for x := 0; x < b.Dx(); x++ { // the narrowest dark run along a horizontal line through the upright strokes
		if r, _, _, _ := img.At(x, b.Dy()/3).RGBA(); r == 0 {
			run++
		} else if run > 0 {
			best, run = min(best, run), 0
		}
	}
	if best < 10 || best == 1<<30 {
		t.Errorf("strokes of %d px", best)
	}
}
