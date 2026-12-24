package spelling

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

// pair writes name.dic and name.aff and returns the .dic.
func pair(t *testing.T, dir, name, aff, dic string) string {
	t.Helper()
	write(t, filepath.Join(dir, name+".aff"), aff)
	return write(t, filepath.Join(dir, name+".dic"), dic)
}

func store(t *testing.T) Store { return Store{Dir: filepath.Join(t.TempDir(), "spelling")} }

// files is the names in the store's folder.
func files(t *testing.T, s Store) []string {
	t.Helper()
	es, err := os.ReadDir(s.Dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

func find(t *testing.T, s Store, id string) (Language, bool) {
	t.Helper()
	list, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range list {
		if l.ID == id {
			return l, true
		}
	}
	return Language{}, false
}

const aff = "SET UTF-8\n"

func TestPair(t *testing.T) {
	for _, chosen := range []string{"fr_FR.dic", "fr_FR.aff"} {
		s, src := store(t), t.TempDir()
		pair(t, src, "fr_FR", aff, "1\nbonjour\n")
		l, err := s.Add(context.Background(), filepath.Join(src, chosen), "", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		want := Language{ID: "fr", Name: "French", Source: "Your files", Installed: true}
		if l != want {
			t.Errorf("%s: %+v, want %+v", chosen, l, want)
		}
		if got, ok := find(t, s, "fr"); !ok || got != want {
			t.Errorf("list: %+v %v", got, ok)
		}
		if got := files(t, s); strings.Join(got, " ") != "fr.aff fr.dic fr.yml" {
			t.Errorf("files %q", got)
		}
		if got, ok := s.Installed("fr"); !ok || got != want {
			t.Errorf("Installed: %+v %v", got, ok)
		}
	}
	// --name and --id; installing again replaces.
	s, src := store(t), t.TempDir()
	p := pair(t, src, "my words", aff, "1\nfoo\n")
	l, err := s.Add(context.Background(), p, "med", "Medical: \"terms\" é", nil)
	if err != nil || l.ID != "med" || l.Name != "Medical: \"terms\" é" {
		t.Fatalf("%+v %v", l, err)
	}
	if got, _ := find(t, s, "med"); got.Name != l.Name {
		t.Errorf("name read back %q", got.Name)
	}
	write(t, p, "1\nbar\n")
	if _, err := s.Add(context.Background(), p, "med", "", nil); err != nil {
		t.Fatal(err)
	}
	if b := read(t, filepath.Join(s.Dir, "med.dic")); b != "1\nbar\n" {
		t.Errorf("not replaced: %q", b)
	}
}

func TestNoAff(t *testing.T) {
	s, src := store(t), t.TempDir()
	dic := write(t, filepath.Join(src, "fr.dic"), "1\nx\n")
	_, err := s.Add(context.Background(), dic, "", "", nil)
	if err == nil || !strings.Contains(err.Error(), "fr.aff") {
		t.Fatalf("err = %v", err)
	}
	a := write(t, filepath.Join(src, "de.aff"), aff)
	if _, err := s.Add(context.Background(), a, "", "", nil); err == nil || !strings.Contains(err.Error(), "de.dic") {
		t.Fatalf("err = %v", err)
	}
	other := write(t, filepath.Join(src, "x.oxt"), "zip")
	if _, err := s.Add(context.Background(), other, "", "", nil); err == nil {
		t.Fatal("accepted an .oxt")
	}
	if got := files(t, s); len(got) != 0 {
		t.Errorf("files %q", got)
	}
}

func TestMissingFile(t *testing.T) {
	_, err := store(t).Add(context.Background(), filepath.Join(t.TempDir(), "nope.dic"), "", "", nil)
	if err == nil || err.Error() != "nope.dic: no such file" {
		t.Errorf("err = %v", err)
	}
}

func TestWordList(t *testing.T) {
	s, src := store(t), t.TempDir()
	p := write(t, filepath.Join(src, "medical-terms.txt"), "\xEF\xBB\xBFstenoză\r\n\r\n  heart attack \nstenoză\nw/v\n")
	l, err := s.Add(context.Background(), p, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if l.ID != "medical-terms" || !l.WordList || l.Name != "medical-terms" {
		t.Fatalf("%+v", l)
	}
	if got := read(t, filepath.Join(s.Dir, "medical-terms.dic")); got != "3\nstenoză\nheart\nattack\n" {
		t.Errorf("dic %q", got)
	}
	if got := read(t, filepath.Join(s.Dir, "medical-terms.aff")); got != "SET UTF-8\n" {
		t.Errorf("aff %q", got)
	}
	if got, _ := find(t, s, "medical-terms"); !got.WordList {
		t.Errorf("%+v", got)
	}
	empty := write(t, filepath.Join(src, "empty.txt"), "\n \n")
	if _, err := s.Add(context.Background(), empty, "", "", nil); err == nil {
		t.Error("accepted a list with no words")
	}
}

func TestLimits(t *testing.T) {
	s, src := store(t), t.TempDir()
	big := func(name string, n int64) string {
		p := write(t, filepath.Join(src, name), "")
		if err := os.Truncate(p, n); err != nil {
			t.Fatal(err)
		}
		return p
	}
	refuse := func(path string) {
		t.Helper()
		if _, err := s.Add(context.Background(), path, "xx", "", nil); err == nil {
			t.Errorf("accepted %s", filepath.Base(path))
		}
	}
	refuse(big("a.txt", 20<<20+1))
	write(t, filepath.Join(src, "b.aff"), aff)
	refuse(big("b.dic", 20<<20+1))
	write(t, filepath.Join(src, "c.dic"), "1\nx\n")
	big("c.aff", 4<<20+1)
	refuse(filepath.Join(src, "c.dic"))

	// Only regular files: no links, no folders.
	target := write(t, filepath.Join(src, "real.txt"), "word\n")
	link := filepath.Join(src, "link.txt")
	if err := os.Symlink(target, link); err == nil {
		refuse(link)
	}
	if err := os.Mkdir(filepath.Join(src, "dir.txt"), 0o755); err != nil {
		t.Fatal(err)
	}
	refuse(filepath.Join(src, "dir.txt"))
	refuse(filepath.Join(src, "missing.txt"))
	if got := files(t, s); len(got) != 0 {
		t.Errorf("files %q", got)
	}
}

func TestEncoding(t *testing.T) {
	cases := []struct {
		name, aff, dic string
		ok             bool
	}{
		{"UTF-8", "SET UTF-8\n", "1\nșoarece\n", true},
		{"BOM", "\xEF\xBB\xBFSET UTF-8\n", "1\nx\n", true},
		{"legacy named", "SET ISO8859-2\n", "1\nca\xbe\n", true},
		{"no SET", "TRY abc\n", "1\ncaf\xe9\n", true},
		{"UTF-8 named but not", "SET UTF-8\n", "1\ncaf\xe9\n", false},
		{"UTF-8 with byte flags, as Hungarian", "SET UTF-8\nAF 1\nAF \xd6V\nSFX \xd6 Y 1\nSFX \xd6 0 k .\n", "1\nh\u00e1z/1\n", true},
		{"byte flags in the words file", "SET UTF-8\n", "1\nh\u00e1z/\xd6\n", true},
		{"not a dictionary", "SET UTF-8\n", "%PDF-1.7\nx\n", false},
		{"empty", "SET UTF-8\n", "", false},
		{"unknown encoding", "SET EBCDIC\n", "1\nx\n", false},
		{"UTF-16", "SET UTF-8\n", "\xff\xfe1\x00\n\x00x\x00\n\x00", false},
	}
	for _, c := range cases {
		s, src := store(t), t.TempDir()
		_, err := s.Add(context.Background(), pair(t, src, "xx", c.aff, c.dic), "", "", nil)
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v", c.name, err)
		}
	}
	s, src := store(t), t.TempDir()
	if _, err := s.Add(context.Background(), write(t, filepath.Join(src, "l.txt"), "caf\xe9\n"), "", "", nil); err == nil {
		t.Error("a word list must be UTF-8")
	}
}

func TestTrial(t *testing.T) {
	s, src := store(t), t.TempDir()
	p := pair(t, src, "xx", aff, "1\nfirst\n")
	var seen string
	ok := func(_ context.Context, dir, id string) error {
		seen = read(t, filepath.Join(dir, id+".dic")) + read(t, filepath.Join(dir, id+".aff"))
		return nil
	}
	if _, err := s.Add(context.Background(), p, "", "", ok); err != nil {
		t.Fatal(err)
	}
	if seen != "1\nfirst\nSET UTF-8\n" {
		t.Errorf("the trial saw %q", seen)
	}
	// A failed trial leaves what was there before.
	write(t, p, "1\nsecond\n")
	fail := func(context.Context, string, string) error { return errors.New("unable to compile") }
	if _, err := s.Add(context.Background(), p, "", "", fail); err == nil || !strings.Contains(err.Error(), "unable to compile") {
		t.Fatalf("err = %v", err)
	}
	if got := read(t, filepath.Join(s.Dir, "xx.dic")); got != "1\nfirst\n" {
		t.Errorf("dic %q", got)
	}
	// Stopped during the trial: the same.
	ctx, cancel := context.WithCancel(context.Background())
	stop := func(context.Context, string, string) error { cancel(); return nil }
	if _, err := s.Add(ctx, p, "", "", stop); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if got := read(t, filepath.Join(s.Dir, "xx.dic")); got != "1\nfirst\n" {
		t.Errorf("dic %q", got)
	}
	if got := files(t, s); strings.Join(got, " ") != "xx.aff xx.dic xx.yml" {
		t.Errorf("left over: %q", got)
	}
}

func TestID(t *testing.T) {
	s, src := store(t), t.TempDir()
	p := write(t, filepath.Join(src, "w.txt"), "word\n")
	for _, id := range []string{"en", "EN", "../x", "a/b", "a.b", "-a", "a b", strings.Repeat("a", 40)} {
		if _, err := s.Add(context.Background(), p, id, "", nil); err == nil {
			t.Errorf("accepted id %q", id)
		}
	}
	for _, id := range []string{"en", "../x", "nope"} {
		if err := s.Remove(id); err == nil {
			t.Errorf("removed %q", id)
		}
	}
	if _, err := s.Add(context.Background(), pair(t, src, "en_US", aff, "1\nx\n"), "", "", nil); err == nil || !strings.Contains(err.Error(), "--id") {
		t.Errorf("en_US: %v", err)
	}
	for file, id := range map[string]string{"fr_FR": "fr", "de-DE_frami": "de", "ro_RO": "ro", "Medical Terms": "medical-terms", "sr_Latn": "sr_latn"} {
		if got := idFor(file + ".dic"); got != id {
			t.Errorf("idFor(%q) = %q, want %q", file, got, id)
		}
	}
}

func TestRemove(t *testing.T) {
	s, src := store(t), t.TempDir()
	if _, err := s.Add(context.Background(), write(t, filepath.Join(src, "w.txt"), "word\n"), "", "", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("w"); err != nil {
		t.Fatal(err)
	}
	if got := files(t, s); len(got) != 0 {
		t.Errorf("files %q", got)
	}
}

// List: English first, then the installed and the offered; a language without its .yml or files does not count.
func TestList(t *testing.T) {
	s := store(t)
	list, err := s.List()
	if err != nil || len(list) != 2 || list[0].ID != "en" || !list[0].Installed || list[1].ID != "ro" || list[1].Installed {
		t.Fatalf("empty store: %+v %v", list, err)
	}
	if _, err := (Store{}).List(); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(s.Dir, "xx.dic"), "1\nx\n")
	write(t, filepath.Join(s.Dir, "xx.aff"), aff)
	write(t, filepath.Join(s.Dir, "yy.yml"), "name: \"Y\"\n")
	for _, id := range []string{"xx", "yy"} {
		if _, ok := s.Installed(id); ok {
			t.Errorf("%s is not installed", id)
		}
	}
}

// Two installs at once leave a whole language, one of the two.
func TestConcurrent(t *testing.T) {
	s, src := store(t), t.TempDir()
	a := pair(t, filepath.Join(src, "a"), "xx", "SET UTF-8\n# a\n", "1\na\n")
	b := pair(t, filepath.Join(src, "b"), "xx", "SET UTF-8\n# b\n", "1\nb\n")
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		p := a
		if i%2 == 1 {
			p = b
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Add(context.Background(), p, "", "", nil); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	dic, af := read(t, filepath.Join(s.Dir, "xx.dic")), read(t, filepath.Join(s.Dir, "xx.aff"))
	if strings.TrimSpace(dic[2:]) != string(af[len(af)-2]) {
		t.Errorf("mixed pair: %q %q", dic, af)
	}
	if got := files(t, s); strings.Join(got, " ") != "xx.aff xx.dic xx.yml" {
		t.Errorf("files %q", got)
	}
}

// Romanian written with cedillas counts as comma-below: ICONV lines in the installed .aff.
func TestCedillaConversion(t *testing.T) {
	const lines = "ICONV ş ș\nICONV ţ ț\nICONV Ş Ș\nICONV Ţ Ț\n"
	cases := []struct{ id, aff, dic, want string }{
		{"ro", "SET UTF-8\n", "1\nșoarece\n", "SET UTF-8\nICONV 4\n" + lines},
		{"ro", "SET UTF-8\nICONV 2\nICONV ’ '\nICONV ş ș\nSFX A Y 0\n", "1\nțap\n",
			"SET UTF-8\nICONV 5\nICONV ’ '\nICONV ş ș\nICONV ţ ț\nICONV Ş Ș\nICONV Ţ Ț\nSFX A Y 0\n"},
		{"tr", "SET UTF-8\n", "1\nșoarece\n", "SET UTF-8\n"},
		{"ro", "SET UTF-8\n", "1\nşoarece\n", "SET UTF-8\n"}, // its own words use cedillas: left as it is
	}
	for _, c := range cases {
		s, src := store(t), t.TempDir()
		if _, err := s.Add(context.Background(), pair(t, src, c.id, c.aff, c.dic), "", "", nil); err != nil {
			t.Fatal(err)
		}
		if got := read(t, filepath.Join(s.Dir, c.id+".aff")); got != c.want {
			t.Errorf("%s %q:\n got %q\nwant %q", c.id, c.dic, got, c.want)
		}
	}
}
