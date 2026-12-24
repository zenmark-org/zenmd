package pageimport

import (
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
		{files: seven[:6], dish: "z.jpg", err: "1 to 6 photos"},
		{files: []string{"a.jpg"}, dish: "soup.jpg", kind: KindPhotos},
		{files: []string{"a.jpg", "soup.jpg"}, dish: "soup.jpg", kind: KindPhotos},
		{files: []string{"soup.jpg"}, dish: "soup.jpg", err: "Recipe text"},
		{files: []string{"a.md"}, kind: KindText},
		{files: []string{"a.TXT"}, kind: KindText},
		{files: []string{"a.md", "b.md"}, err: "one text file"},
		{files: []string{"a.md", "b.jpg"}, err: "not both"},
		{files: []string{"a.md"}, dish: "b.jpg", err: "not both"},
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
