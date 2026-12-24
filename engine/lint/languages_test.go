package lint

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/spelling"
)

// setupOf runs a fake vale with the languages and returns its arguments and the text of its config.
func setupOf(t *testing.T, root string, langs Languages) (args []string, ini, rule string) {
	t.Helper()
	dir := t.TempDir()
	l := New(fake(t, dir, "{}"))
	if _, err := l.LintLanguages(context.Background(), root, "a.md", []byte("hello"), langs); err != nil {
		t.Fatal(err)
	}
	args = strings.Split(strings.TrimSpace(readRec(t, dir, "args")), "\n")
	cfg, ok := strings.CutPrefix(args[len(args)-1], "--config=")
	if !ok {
		t.Fatalf("args %q", args)
	}
	b, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := os.ReadFile(filepath.Join(filepath.Dir(cfg), "styles", "Zenmark", "Spelling.yml"))
	return args, string(b), string(r)
}

func TestEnglishUnchanged(t *testing.T) {
	root := t.TempDir()
	args, ini, _ := setupOf(t, root, Languages{Dir: "/nowhere", IDs: []string{"en"}})
	def, err := defaultConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"--output=JSON", "--ext=.md", "--no-exit", "--no-global", "--config=" + def}
	if !reflect.DeepEqual(args, want) || ini != defaultConfig {
		t.Errorf("args %q ini %q", args, ini)
	}
}

func TestLanguagesSetup(t *testing.T) {
	root := t.TempDir()
	store := `/a "b" \c: #d`
	args, ini, rule := setupOf(t, root, Languages{Dir: store, IDs: []string{"en", "ro", "medical"}})
	if len(args) != 5 {
		t.Errorf("args %q", args)
	}
	for _, s := range []string{"StylesPath = styles", "MinAlertLevel = suggestion", "[*.{md,markdown}]", "BasedOnStyles = Vale, Zenmark", "Vale.Spelling = NO"} {
		if !strings.Contains(ini, s) {
			t.Errorf("ini lacks %q:\n%s", s, ini)
		}
	}
	for _, s := range []string{"extends: spelling", "level: error", "custom: true", "append: true", `dicpath: "/a \"b\" \\c: #d"`, `- "ro"`, `- "medical"`} {
		if !strings.Contains(rule, s) {
			t.Errorf("rule lacks %q:\n%s", s, rule)
		}
	}
	if strings.Contains(rule, `- "en"`) {
		t.Errorf("English is not a dictionary of the store:\n%s", rule)
	}
	if _, _, rule := setupOf(t, root, Languages{Dir: store, IDs: []string{"ro"}}); strings.Contains(rule, "append") {
		t.Errorf("English is off:\n%s", rule)
	}
	// No languages: spelling is off, the other checks stay.
	_, ini, rule = setupOf(t, root, Languages{Dir: store})
	if !strings.Contains(ini, "Vale.Spelling = NO") || rule != "" {
		t.Errorf("ini %q rule %q", ini, rule)
	}
}

func TestOwnConfig(t *testing.T) {
	root := t.TempDir()
	if HasOwnConfig(root) {
		t.Error("no .vale.ini yet")
	}
	ini := filepath.Join(root, ".vale.ini")
	if err := os.WriteFile(ini, []byte("MinAlertLevel = error\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !HasOwnConfig(root) {
		t.Error(".vale.ini not seen")
	}
	args, _, _ := setupOf(t, root, Languages{Dir: "/s", IDs: []string{"ro"}})
	if args[len(args)-1] != "--config="+ini {
		t.Errorf("args %q", args)
	}
}

// Vale reports the word after ICONV; the position and the word are those of the page.
func TestConvertedPositions(t *testing.T) {
	js := `{"stdin.md":[
	 {"Span":[1,7],"Check":"Zenmark.Spelling","Message":"Did you really mean 'șoricel'?","Severity":"error","Match":"șoricel","Line":1},
	 {"Span":[9,11],"Check":"Zenmark.Spelling","Message":"Did you really mean 'fixz'?","Severity":"error","Match":"fixz","Line":1}]}`
	got, err := parse([]byte(js), []byte("şoricel ﬁxz șoricel fixz"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Col != 1 || got[0].EndCol != 7 || got[0].Match != "şoricel" || got[0].Message != "Did you really mean 'şoricel'?" {
		t.Errorf("cedilla: %+v", got)
	}
	if len(got) == 2 && (got[1].Col != 9 || got[1].EndCol != 11 || got[1].Match != "ﬁxz") {
		t.Errorf("conversion: %+v", got[1])
	}
}

// real is a Linter on the real Vale, or the test is skipped.
func real(t *testing.T) *Linter {
	t.Helper()
	p, err := Find()
	if err != nil {
		t.Skip("no vale")
	}
	return New(p)
}

// install adds a small dictionary to a store in a folder with awkward characters.
func install(t *testing.T, l *Linter, id, aff, dic string) spelling.Store {
	t.Helper()
	src := t.TempDir()
	s := spelling.Store{Dir: filepath.Join(t.TempDir(), "Application Support #1; 'x'", "spelling")}
	for name, text := range map[string]string{id + ".aff": aff, id + ".dic": dic} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Add(context.Background(), filepath.Join(src, id+".dic"), "", "", l.Try); err != nil {
		t.Fatal(err)
	}
	return s
}

func marked(t *testing.T, l *Linter, langs Languages, text string) []string {
	t.Helper()
	alerts, err := l.LintLanguages(context.Background(), t.TempDir(), "a.md", []byte(text), langs)
	if err != nil {
		t.Fatal(err)
	}
	words := []string{}
	for _, a := range alerts {
		if strings.HasSuffix(a.Check, ".Spelling") {
			words = append(words, a.Match)
		}
	}
	return words
}

// The filters check words with diacritics and skip what Vale's own would: file names, versions, capitals.
func TestFilters(t *testing.T) {
	l := real(t)
	s := install(t, l, "ro", "SET UTF-8\n", "2\nși\nfată\n")
	got := marked(t, l, Languages{Dir: s.Dir, IDs: []string{"ro"}}, "și fată țâșnesc README.md v2.1 HTTP GitHub greșșit\n")
	if want := []string{"țâșnesc", "greșșit"}; !reflect.DeepEqual(got, want) {
		t.Errorf("marked %q, want %q", got, want)
	}
}

func TestTry(t *testing.T) {
	l := real(t)
	dir := t.TempDir()
	for name, text := range map[string]string{"xx.aff": "SET UTF-8\nSFX A Y 1\nSFX A 0 x [\n", "xx.dic": "1\nfoo/A\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	err := l.Try(context.Background(), dir, "xx")
	if err == nil {
		t.Fatal("a broken dictionary passed the trial")
	}
	if s := err.Error(); strings.Contains(s, "\n") || len(s) > 250 || !strings.Contains(s, "compile") {
		t.Errorf("error %q", s)
	}
}

// A panic of vale is one line.
func TestTryPanic(t *testing.T) {
	dir := t.TempDir()
	l := New(exe(t, filepath.Join(dir, "vale"), "printf 'panic: boom\\n\\ngoroutine 1 [running]:\\nmain.x()\\n' >&2\nexit 2\n"))
	err := l.Try(context.Background(), dir, "xx")
	if err == nil || strings.Contains(err.Error(), "\n") || strings.Contains(err.Error(), "goroutine") || !strings.Contains(err.Error(), "boom") {
		t.Errorf("err = %v", err)
	}
}
