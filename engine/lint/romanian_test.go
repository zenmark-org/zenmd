package lint

import (
	"context"
	"reflect"
	"testing"
)

// A few words written for this test, with the shape of the real list: one flag (e) is a prefix class and a suffix
// class at once.
const (
	roAff = `SET UTF-8

PFX e Y 1
PFX e 0 re .

SFX e Y 3
SFX e tor torii tor
SFX e n ni n
SFX e 0 lor i
`
	roDic = `7
învățător/e
cetățean/
cetățeni
face/e
și
fierbinți
fată
`
)

func TestRomanian(t *testing.T) {
	l := real(t)
	s := install(t, l, "ro", roAff, roDic)
	ro := Languages{Dir: s.Dir, IDs: []string{"ro"}}
	got := marked(t, l, ro, "învățătorii învățător cetățenii cetățeni reface și fată fata fierbinți fierbinti învațător house\n")
	// cetățenii is not in the fixture's forms.
	if want := []string{"cetățenii", "fata", "fierbinti", "învațător", "house"}; !reflect.DeepEqual(got, want) {
		t.Errorf("marked %q, want %q", got, want)
	}
	// With English on too, a word that either language knows is right.
	got = marked(t, l, Languages{Dir: s.Dir, IDs: []string{"en", "ro"}}, "învățătorii house și fata blorf\n")
	if want := []string{"fata", "blorf"}; !reflect.DeepEqual(got, want) {
		t.Errorf("mixed: marked %q, want %q", got, want)
	}
}

func TestCedilla(t *testing.T) {
	l := real(t)
	s := install(t, l, "ro", roAff, "3\nșoarece\nrață\nși\n")
	ro := Languages{Dir: s.Dir, IDs: []string{"ro"}}
	if got := marked(t, l, ro, "şoarece raţă şi șoarece\n"); len(got) != 0 {
		t.Errorf("marked %q", got)
	}
	// A wrong word with a cedilla is marked where it is, not at its comma-below twin.
	alerts, err := l.LintLanguages(context.Background(), t.TempDir(), "a.md", []byte("Și şoricel și șoricel şoricel\n"), ro)
	if err != nil {
		t.Fatal(err)
	}
	var cols []int
	var words []string
	for _, a := range alerts {
		if a.Check == "Zenmark.Spelling" && a.Col > 1 {
			cols, words = append(cols, a.Col), append(words, a.Match)
		}
	}
	if !reflect.DeepEqual(cols, []int{4, 15, 23}) || !reflect.DeepEqual(words, []string{"şoricel", "șoricel", "şoricel"}) {
		t.Errorf("cols %v words %q", cols, words)
	}
}
