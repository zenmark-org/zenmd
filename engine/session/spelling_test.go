package session

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/lint"
	"github.com/zenmark-org/zenmd/engine/spelling"
)

// langLinter is a fakeLinter that takes languages.
type langLinter struct {
	fakeLinter
	langs []lint.Languages
}

func (f *langLinter) LintLanguages(ctx context.Context, root, path string, content []byte, langs lint.Languages) ([]lint.Alert, error) {
	f.mu.Lock()
	f.langs = append(f.langs, langs)
	f.mu.Unlock()
	return f.Lint(ctx, root, path, content)
}

// spellingSession opens a folder with config.yml = global, and installs the word lists and the languages named.
func spellingSession(t *testing.T, global string, docs map[string]string, pairs, lists []string) (*Session, *langLinter, string) {
	t.Helper()
	f := &langLinter{}
	withLinter(t, f)
	cfg, src := t.TempDir(), t.TempDir()
	gp := filepath.Join(cfg, "config.yml")
	if err := os.WriteFile(gp, []byte(global), 0o644); err != nil {
		t.Fatal(err)
	}
	s := spelling.StoreFor(gp)
	add := func(name, text string) {
		p := filepath.Join(src, name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, ".aff") {
			return
		}
		if _, err := s.Add(context.Background(), p, "", "", nil); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range pairs {
		add(id+".aff", "SET UTF-8\n")
		add(id+".dic", "1\nx\n")
	}
	for _, id := range lists {
		add(id+".txt", "word\n")
	}
	z, err := newZen(zenOptions{GlobalPath: gp, Dir: tree(t, docs), Events: &sink{}, Dialogs: &fakeDialogs{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(z.close)
	return z, f, s.Dir
}

func TestLanguagesOfAPage(t *testing.T) {
	docs := map[string]string{"a.md": "# A\n", "ro.md": "---\nlang: ro-RO\n---\nx\n", "en.md": "---\nlang: en\n---\nx\n"}
	z, f, dir := spellingSession(t, "spelling: {languages: [en, ro, med]}\n", docs, []string{"ro"}, []string{"med"})
	for page, want := range map[string][]string{"a.md": {"en", "ro", "med"}, "ro.md": {"ro", "med"}, "en.md": {"en", "med"}} {
		f.langs = nil
		r, err := z.Lint(page, "")
		if err != nil || !r.Available || r.Missing != "" {
			t.Fatalf("%s: %+v %v", page, r, err)
		}
		if len(f.langs) != 1 || !reflect.DeepEqual(f.langs[0], lint.Languages{Dir: dir, IDs: want}) {
			t.Errorf("%s: %+v, want %q", page, f.langs, want)
		}
	}
}

func TestMissing(t *testing.T) {
	docs := map[string]string{"a.md": "# A\n", "fr.md": "---\nlang: fr\n---\nx\n", "ro.md": "---\nlang: ro\n---\nx\n"}
	z, f, _ := spellingSession(t, "", docs, []string{"ro"}, nil)
	r, err := z.Lint("fr.md", "")
	if err != nil || r.Available || r.Missing != "fr" || r.Alerts == nil || len(r.Alerts) != 0 {
		t.Fatalf("lang: fr: %+v %v", r, err)
	}
	if b, _ := json.Marshal(r); !strings.Contains(string(b), `"missing":"fr"`) {
		t.Errorf("json %s", b)
	}
	if len(f.all()) != 0 {
		t.Error("vale ran")
	}
	if r, _ := z.Lint("a.md", ""); !r.Available || r.Missing != "" {
		t.Errorf("english: %+v", r)
	}
	if b, _ := json.Marshal(LintResult{Alerts: []LintAlert{}}); strings.Contains(string(b), "missing") {
		t.Errorf("json %s", b)
	}

	// A list that names installed and missing languages checks nothing.
	z, f, dir := spellingSession(t, "spelling: {languages: [en, ro, de, fr]}\n", docs, []string{"ro"}, nil)
	if r, _ := z.Lint("a.md", ""); r.Available || r.Missing != "de" || len(f.all()) != 0 {
		t.Errorf("list: %+v", r)
	}
	if r, _ := z.Lint("ro.md", ""); !r.Available {
		t.Errorf("the page's lang: %+v", r)
	}
	// The store deleted while the app runs.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if r, err := z.Lint("ro.md", ""); err != nil || r.Missing != "ro" {
		t.Errorf("store gone: %+v %v", r, err)
	}
}

// An empty list is spelling off; a folder's own .vale.ini takes no languages.
func TestOffAndOwnConfig(t *testing.T) {
	docs := map[string]string{"a.md": "# A\n", "fr.md": "---\nlang: fr\n---\nş\n"}
	z, f, _ := spellingSession(t, "spelling: {languages: []}\n", docs, nil, nil)
	if r, _ := z.Lint("fr.md", ""); !r.Available || r.Missing != "" || len(f.langs) != 1 || len(f.langs[0].IDs) != 0 {
		t.Errorf("off: %+v %+v", r, f.langs)
	}
	docs[".vale.ini"] = "MinAlertLevel = error\n"
	z, f, _ = spellingSession(t, "spelling: {languages: [ro, de]}\n", docs, []string{"ro"}, nil)
	for _, page := range []string{"a.md", "fr.md"} {
		if r, _ := z.Lint(page, ""); !r.Available || r.Missing != "" || len(r.Alerts) != 0 {
			t.Errorf("own config %s: %+v", page, r)
		}
	}
	if len(f.langs) != 0 || len(f.all()) != 2 {
		t.Errorf("languages %+v", f.langs)
	}
}

// A linter without languages works as before.
func TestOldLinter(t *testing.T) {
	docs := map[string]string{"fr.md": "---\nlang: fr\n---\nx\n"}
	z, _, _ := spellingSession(t, "", docs, nil, nil)
	old := &fakeLinter{}
	withLinter(t, old)
	if r, err := z.Lint("fr.md", ""); err != nil || !r.Available || r.Missing != "" || len(old.all()) != 1 {
		t.Errorf("%+v %v", r, err)
	}
}

func TestCedillaRow(t *testing.T) {
	docs := map[string]string{
		"a.md":  "---\ntitle: ş\n---\n```\nş\n```\n`ţ` and ``a ` ş``\n~~~~\n```\nş\n~~~~\nUn şir şi o ţară.\n",
		"tr.md": "---\nlang: en\n---\nBaşka\n",
		"ok.md": "și țară\n",
	}
	z, f, _ := spellingSession(t, "spelling: {languages: [en, ro]}\n", docs, []string{"ro"}, nil)
	f.alerts = []lint.Alert{{Line: 20, Col: 1, EndCol: 1, Severity: "error", Check: "Zenmark.Spelling", Match: "x"}}
	r, err := z.Lint("a.md", "")
	if err != nil || len(r.Alerts) != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	a := r.Alerts[0]
	if a.Check != "Zenmark.Letters" || a.Severity != "suggestion" || a.Line != 12 || a.Col != 4 || a.EndCol != 4 || a.Match != "ş" ||
		!strings.Contains(a.Message, "comma below") {
		t.Errorf("row %+v", a)
	}
	for _, page := range []string{"tr.md", "ok.md"} {
		if r, _ := z.Lint(page, ""); len(r.Alerts) != 1 {
			t.Errorf("%s: %+v", page, r.Alerts)
		}
	}
}

// A folder can only name languages; nothing is installed or downloaded for it.
func TestFolderNeverInstalls(t *testing.T) {
	docs := map[string]string{".zenmd.yml": "spelling: {languages: [ro]}\n", "a.md": "x\n"}
	z, _, dir := spellingSession(t, "", docs, nil, nil)
	if r, err := z.Lint("a.md", ""); err != nil || r.Missing != "ro" {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Error("something was written to the store")
	}
}
