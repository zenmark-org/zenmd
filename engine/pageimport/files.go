package pageimport

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Kind is what is imported.
type Kind string

// The kinds: photos of one page, or one text file, which may have photos attached.
const (
	KindPhotos Kind = "photos"
	KindText   Kind = "text"
)

// MaxPhotos is how many photos one page is read from, the dish photo included.
const MaxPhotos = 6

// MaxTextFile is the longest text file that is sent, in characters; it is never cut.
const MaxTextFile = 48000

const maxFile = 40 << 20

// PhotoExts and TextExts are the types that work.
var (
	PhotoExts = []string{".jpg", ".jpeg", ".png", ".heic", ".heif", ".webp"}
	TextExts  = []string{".md", ".txt"}
)

const types = "Choose photos (JPEG, PNG; on a Mac also HEIC, WebP) or one text file (.md, .txt)."

func isExt(path string, exts []string) bool {
	e := strings.ToLower(filepath.Ext(path))
	for _, x := range exts {
		if e == x {
			return true
		}
	}
	return false
}

// Accepts is the kind of the files (and the dish photo), or why they cannot be imported together. A text file takes up
// to MaxPhotos photos with it: they are Options.Attached, not Options.Files (see Split). Of photos, up to MaxPhotos
// are read; the dish photo is not one of them.
func Accepts(files []string, dish string) (Kind, error) {
	if len(files) == 0 {
		return "", errors.New("Choose a photo or a text file.")
	}
	texts, photos, others := 0, 0, 0
	for _, f := range files {
		switch {
		case isExt(f, TextExts):
			texts++
		case isExt(f, PhotoExts):
			if dish == "" || filepath.Clean(f) != filepath.Clean(dish) {
				photos++
			}
		default:
			others++
		}
	}
	switch {
	case others > 0:
		return "", errors.New("That type cannot be imported. " + types)
	case dish != "" && !isExt(dish, PhotoExts):
		return "", errors.New("The dish photo must be a photo. " + types)
	case texts > 1:
		return "", errors.New("Choose one text file.")
	}
	all := photos
	if dish != "" {
		all++
	}
	switch {
	case texts == 1 && all > MaxPhotos:
		return "", errors.New("A text file takes 1 to 6 photos.")
	case texts == 1:
		return KindText, nil
	case photos == 0:
		return "", errors.New("Mark at least one photo as Recipe text.")
	}
	if photos > MaxPhotos {
		return "", errors.New("One page is read from 1 to 6 photos.")
	}
	return KindPhotos, nil
}

// ErrNoSource is why sources cannot be read yet: none of them is for the agent.
var ErrNoSource = errors.New("Choose a source to read.")

// AcceptsSources is the kind of the sources, or why they cannot be imported together: at most one text file, which is
// always read; up to MaxPhotos photos that are read, and none beside a text file; and up to MaxPhotos more that are
// pictures of the page, one of them the dish photo. With nothing to read the error is ErrNoSource, and the rest is
// in order.
func AcceptsSources(sources []Source) (Kind, error) {
	texts, read, pictures, dishes := 0, 0, 0, 0
	for _, s := range sources {
		name := filepath.Base(s.File)
		text := isExt(s.File, TextExts)
		switch {
		case text && s.Role != RoleRecipe:
			return "", fmt.Errorf("%s: a text file is read, it is not a picture.", name)
		case text:
			texts++
			continue
		case !isExt(s.File, PhotoExts):
			return "", errors.New("That type cannot be imported. " + types)
		}
		switch s.Role {
		case RoleRecipe:
			read++
			continue
		case RoleDish:
			dishes++
		case RoleStep:
			if s.Step < 1 {
				return "", fmt.Errorf("%s: choose its step.", name)
			}
		case "":
		default:
			return "", fmt.Errorf("%s: a photo has no such role.", name)
		}
		pictures++
	}
	switch {
	case texts > 1:
		return "", errors.New("Choose one text file.")
	case texts == 1 && read > 0:
		return "", errors.New("A photo is not read with a text file: make it the dish photo or a step.")
	case read > MaxPhotos:
		return "", errors.New("One page is read from 1 to 6 photos.")
	case pictures > MaxPhotos:
		return "", errors.New("A page takes at most 6 pictures beside what is read.")
	case dishes > 1:
		return "", errors.New("Choose one dish photo.")
	case texts == 1:
		return KindText, nil
	case read == 0:
		return "", ErrNoSource
	}
	return KindPhotos, nil
}

// readFile reads a chosen file, at most 40 MB. The messages name the file, never its folder.
func readFile(path string) ([]byte, error) {
	name := filepath.Base(path)
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("%s could not be read.", name)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a file.", name)
	}
	if fi.Size() > maxFile {
		return nil, fmt.Errorf("%s is larger than 40 MB.", name)
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFile+1))
	if err != nil || len(b) > maxFile {
		return nil, fmt.Errorf("%s could not be read.", name)
	}
	return b, nil
}

// readText is the text file as it is sent.
func readText(path string) (string, error) {
	b, err := readFile(path)
	if err != nil {
		return "", err
	}
	b = bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF"))
	name := filepath.Base(path)
	switch {
	case !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0:
		return "", fmt.Errorf("%s is not a text file (UTF-8).", name)
	case len(bytes.TrimSpace(b)) == 0:
		return "", fmt.Errorf("%s is empty.", name)
	case utf8.RuneCount(b) > MaxTextFile:
		return "", fmt.Errorf("%s has more than 48,000 characters, which is the most Zenmark sends.", name)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n"), nil
}
