package spelling

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Limits of the files.
const (
	maxWords = 20 << 20 // a .dic or a .txt
	maxAff   = 4 << 20
)

// Add installs your own files: path is a Hunspell .dic or .aff (the other is found beside it) or a .txt word list, one
// word a line. An empty id comes from the file's name, an empty name from the id. The files you give are not changed.
func (s Store) Add(ctx context.Context, path, id, name string, try Try) (Language, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".dic" && ext != ".aff" && ext != ".txt" {
		return Language{}, errors.New("give a .dic file with its .aff, or a .txt word list")
	}
	if id == "" {
		id = idFor(path)
	}
	id = strings.ToLower(id)
	switch {
	case id == English:
		return Language{}, errors.New("en is English, which is built in; give another id with --id")
	case !ValidID(id):
		return Language{}, fmt.Errorf("%q cannot be an id (letters, digits, - and _); give one with --id", id)
	}
	l := Language{ID: id, Name: cleanName(name), Source: "Your files", Installed: true}
	if l.Name == "" {
		if l.Name = names[id]; l.Name == "" {
			l.Name = id
		}
	}
	var dic, aff []byte
	var checksum string
	if ext == ".txt" {
		b, err := readRegular(path, maxWords)
		if err != nil {
			return Language{}, err
		}
		if dic, err = wordList(b); err != nil {
			return Language{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
		}
		aff, l.WordList, checksum = []byte("SET UTF-8\n"), true, sum(b)
	} else {
		dicPath, affPath, err := pairOf(path)
		if err != nil {
			return Language{}, err
		}
		if dic, err = readRegular(dicPath, maxWords); err != nil {
			return Language{}, err
		}
		if aff, err = readRegular(affPath, maxAff); err != nil {
			return Language{}, err
		}
		checksum = sum(dic)
		if aff, dic, err = prepare(id, aff, dic); err != nil {
			return Language{}, fmt.Errorf("%s: %w", filepath.Base(dicPath), err)
		}
	}
	files := map[string][]byte{id + ".dic": dic, id + ".aff": aff, id + ".yml": meta(l, checksum)}
	if err := s.keep(ctx, l, files, try); err != nil {
		return Language{}, err
	}
	return l, nil
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// pairOf is the .dic and the .aff of a Hunspell pair, given either one.
func pairOf(path string) (dic, aff string, err error) {
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return "", "", fmt.Errorf("%s: no such file", filepath.Base(path))
	}
	ext := filepath.Ext(path)
	other := ".aff"
	if strings.EqualFold(ext, ".aff") {
		other = ".dic"
	}
	stem := strings.TrimSuffix(path, ext)
	for _, o := range []string{other, strings.ToUpper(other)} {
		if _, err := os.Lstat(stem + o); err == nil {
			if other == ".aff" {
				return path, stem + o, nil
			}
			return stem + o, path, nil
		}
	}
	return "", "", fmt.Errorf("%s is missing: put it beside %s", filepath.Base(stem+other), filepath.Base(path))
}

// readRegular reads a regular file (not a link) of at most max bytes.
func readRegular(path string, max int64) ([]byte, error) {
	name := filepath.Base(path)
	before, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: no such file", name)
	}
	if err != nil {
		return nil, fmt.Errorf("could not read %s: %w", name, err)
	}
	if !before.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", name)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("could not read %s: %w", name, err)
	}
	defer f.Close()
	if after, err := f.Stat(); err != nil || !os.SameFile(before, after) {
		return nil, fmt.Errorf("%s changed while it was read", name)
	}
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, fmt.Errorf("could not read %s: %w", name, err)
	}
	if int64(len(b)) > max {
		return nil, fmt.Errorf("%s is larger than %d MB", name, max>>20)
	}
	return b, nil
}

var bom = []byte("\xEF\xBB\xBF")

// wordList makes a .dic of a word list. Words with a slash are left out (they are never checked, and a slash starts
// the flags of a .dic).
func wordList(b []byte) ([]byte, error) {
	b = bytes.TrimPrefix(b, bom)
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return nil, errors.New("a word list must be UTF-8 text")
	}
	var words []string
	seen := map[string]bool{}
	for _, w := range strings.Fields(string(b)) {
		if !seen[w] && !strings.ContainsAny(w, `/\`) {
			seen[w] = true
			words = append(words, w)
		}
	}
	if len(words) == 0 {
		return nil, errors.New("the word list has no words")
	}
	return fmt.Appendf(nil, "%d\n%s\n", len(words), strings.Join(words, "\n")), nil
}

// prepare checks a Hunspell pair and makes the copy Vale reads.
func prepare(id string, aff, dic []byte) ([]byte, []byte, error) {
	if first, _, _ := bytes.Cut(bytes.TrimPrefix(dic, bom), []byte("\n")); len(first) == 0 || first[0] < '0' || first[0] > '9' {
		return nil, nil, errors.New("it is not a Hunspell dictionary: its first line must be the number of words")
	}
	enc := setOf(aff)
	if err := checkEncoding(enc, aff, dic); err != nil {
		return nil, nil, err
	}
	aff, dic, err := separateFlags(aff, dic)
	if err != nil {
		return nil, nil, err
	}
	if primary, _, _ := strings.Cut(strings.ReplaceAll(id, "_", "-"), "-"); primary == "ro" && enc == "UTF8" &&
		bytes.ContainsAny(dic, "șțȘȚ") {
		aff = cedillaConversion(aff)
	}
	return aff, dic, nil
}

// setOf is the encoding the .aff names, as UTF8 or ISO88592; "" when it names none.
func setOf(aff []byte) string {
	for _, line := range bytes.Split(bytes.TrimPrefix(aff, bom), []byte("\n")) {
		if f := bytes.Fields(line); len(f) >= 2 && string(f[0]) == "SET" {
			return strings.NewReplacer("-", "", "_", "").Replace(strings.ToUpper(string(f[1])))
		}
	}
	return ""
}

func checkEncoding(enc string, aff, dic []byte) error {
	known := enc == "" // Hunspell's default, ISO8859-1
	for _, p := range []string{"UTF8", "ISO8859", "KOI8", "CP125", "MICROSOFTCP125", "TIS620"} {
		known = known || strings.HasPrefix(enc, p)
	}
	if !known {
		return fmt.Errorf("its encoding %q is not supported", enc[:min(len(enc), 32)])
	}
	for _, b := range [][]byte{aff, dic} {
		if bytes.IndexByte(b, 0) >= 0 {
			return errors.New("it is not a text file")
		}
	}
	// Only the words: flags are bytes, and the Hungarian .aff names some that are not UTF-8.
	if enc == "UTF8" {
		for _, line := range bytes.Split(dic, []byte("\n")) {
			if s, ok := dicFlags(line); ok {
				line = line[:s.from]
			}
			if !utf8.Valid(line) {
				return errors.New("its words are not in UTF-8, the encoding its .aff names")
			}
		}
	}
	return nil
}

// cedillaConversion adds ICONV lines to an .aff, so that ş and ţ (cedilla) are read as ș and ț (comma below).
func cedillaConversion(aff []byte) []byte {
	lines := bytes.SplitAfter(aff, []byte("\n"))
	header, last := -1, -1
	have := map[string]bool{}
	for i, line := range lines {
		f := strings.Fields(string(bytes.TrimPrefix(line, bom)))
		switch {
		case len(f) == 2 && f[0] == "ICONV" && header < 0:
			header, last = i, i
		case len(f) >= 3 && f[0] == "ICONV":
			have[f[1]], last = true, i
		}
	}
	var add [][]byte
	count := len(have)
	for _, p := range [][2]string{{"ş", "ș"}, {"ţ", "ț"}, {"Ş", "Ș"}, {"Ţ", "Ț"}} {
		if !have[p[0]] {
			add = append(add, []byte("ICONV "+p[0]+" "+p[1]+"\n"))
		}
	}
	if len(add) == 0 {
		return aff
	}
	head := []byte(fmt.Sprintf("ICONV %d\n", count+len(add)))
	var out []byte
	for i, line := range lines {
		if i == header {
			line = head
		}
		out = append(out, line...)
		if i == last {
			out = append(ensureNewline(out), bytes.Join(add, nil)...)
		}
	}
	if header < 0 {
		out = append(append(ensureNewline(out), head...), bytes.Join(add, nil)...)
	}
	return out
}

func ensureNewline(b []byte) []byte {
	if len(b) > 0 && b[len(b)-1] != '\n' {
		return append(b, '\n')
	}
	return b
}
