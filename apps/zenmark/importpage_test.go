package app

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/agents"
	"github.com/zenmark-org/zenmd/engine/pageimport"
)

type importDialogs struct {
	fakeDialogs
	files []string
}

func (d *importDialogs) PickFiles(string, []string) ([]string, error) { return d.files, nil }

func importZen(t *testing.T, answer string) (*Zen, *sink, *agentEnv, *importDialogs) {
	t.Helper()
	e := &agentEnv{dir: t.TempDir(), bin: t.TempDir()}
	e.marker = filepath.Join(e.bin, "ran")
	if err := os.WriteFile(filepath.Join(e.bin, "answer"), []byte(answer), 0o644); err != nil {
		t.Fatal(err)
	}
	script(t, filepath.Join(e.bin, "agent"), "cat >/dev/null\ntouch '"+e.marker+"'\ncat '"+filepath.Join(e.bin, "answer")+"'\n")
	e.config(t, "agents:\n  default: t\n  commands:\n    t: { run: ["+filepath.Join(e.bin, "agent")+"] }\n")
	folder := tree(t, map[string]string{
		".zenmd.yml":             "templates:\n  \"recipes/**\": recipe\n",
		"index.md":               "# Cookbook\n",
		"recipes/index.md":       "# Recipes\n",
		"recipes/soups/index.md": "# Soups\n",
	})
	ev, d := &sink{}, &importDialogs{}
	z, err := newZen(zenOptions{Dir: folder, Mode: "read", Events: ev, Dialogs: d, GlobalPath: filepath.Join(e.dir, "config.yml")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(z.close)
	return z, ev, e, d
}

const appAnswer = "---\n_folder: Soups\n---\n# Secret stew\n\n## Ingredients\n\n:::ingredients\n- 1 onion\n:::\n\n## Method\n\n1. Cook the onion.\n"

func note(t *testing.T, text string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "secretfile.txt")
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestImportService(t *testing.T) {
	z, ev, e, d := importZen(t, appAnswer)
	if got, err := z.PickImport(); err != nil || got.ID != "" {
		t.Fatalf("cancel: %+v %v", got, err)
	}
	d.files = []string{note(t, "secretwords")}
	got, err := z.PickImport()
	if err != nil || got.ID == "" || got.Kind != "text" || len(got.Files) != 1 || len(got.Templates) == 0 {
		t.Fatalf("%+v %v", got, err)
	}
	if got := z.ImportTemplateFor("recipes/soups"); got != "recipe" {
		t.Errorf("template %q", got)
	}
	o := ImportOptions{Template: "recipe", Dish: -1}
	prompt, err := z.ImportPrompt(got.ID, o)
	if err != nil || !strings.Contains(prompt, "secretwords") || strings.Contains(prompt, "secretfile") {
		t.Fatalf("%v %s", err, prompt)
	}
	if _, err := z.StartImport(got.ID, o); err == nil || !strings.Contains(err.Error(), agents.NotAllowed) || e.ran() {
		t.Fatalf("not allowed: %v", err)
	}
	if err := z.ImportAllow(got.ID, o); err != nil {
		t.Fatal(err)
	}
	run, err := z.StartImport(got.ID, o)
	if err != nil {
		t.Fatal(err)
	}
	if _, errText := finished(t, ev, run); errText != "" {
		t.Fatal(errText)
	}
	dr, err := z.ImportDraft(got.ID)
	if err != nil || dr.Folder != "recipes/soups" || dr.Name != "secret-stew" {
		t.Fatalf("%+v %v", dr, err)
	}
	page := filepath.Join(z.s.Workspace().Root, "recipes/soups/secret-stew.md")
	if _, err := os.Stat(page); err == nil {
		t.Fatal("written before Save")
	}
	if n, err := z.ImportName(got.ID, "recipes/soups", "index"); err != nil || n == "index" {
		t.Errorf("name %q %v", n, err)
	}
	path, err := z.SaveImport(got.ID, ImportSave{Folder: dr.Folder, Name: dr.Name, Text: dr.Text})
	if err != nil || path != "recipes/soups/secret-stew.md" {
		t.Fatalf("%q %v", path, err)
	}
	if _, err := z.ImportDraft(got.ID); err == nil {
		t.Error("the draft is dropped after Save")
	}
}

func TestImportDropped(t *testing.T) {
	z, _, _, d := importZen(t, appAnswer)
	d.files = []string{note(t, "x")}
	got, _ := z.PickImport()
	if err := z.CancelImport(got.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := z.ImportPrompt(got.ID, ImportOptions{Template: "recipe", Dish: -1}); err == nil {
		t.Error("cancelled")
	}
	got, _ = z.PickImport()
	if _, err := z.CloseFolder(); err != nil {
		t.Fatal(err)
	}
	if err := z.s.Open(tree(t, map[string]string{"index.md": "# Other\n"})); err != nil {
		t.Fatal(err)
	}
	if _, err := z.ImportPrompt(got.ID, ImportOptions{Template: "recipe", Dish: -1}); err == nil {
		t.Error("another folder")
	}
}

func TestImportPhotos(t *testing.T) {
	z, _, _, d := importZen(t, appAnswer)
	var b bytes.Buffer
	jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 20, 10)), nil)
	p := filepath.Join(t.TempDir(), "a.jpg")
	os.WriteFile(p, b.Bytes(), 0o644)
	d.files = []string{p}
	got, err := z.PickImport()
	if err != nil || got.Kind != "photos" || !strings.HasPrefix(got.Files[0].Photo, "data:image/jpeg;base64,") {
		t.Fatalf("%+v %v", got, err)
	}
	// a command-line agent takes no photos
	if _, err := z.StartImport(got.ID, ImportOptions{Template: "recipe", Dish: -1}); err == nil || !strings.Contains(err.Error(), "text only") {
		t.Errorf("%v", err)
	}
	d.files = []string{p, "b.pdf"}
	if _, err := z.PickImport(); err == nil {
		t.Error("a type that does not work")
	}
}

type captureLog struct{ b *bytes.Buffer }

func (c captureLog) Enabled(context.Context, slog.Level) bool { return true }
func (c captureLog) Handle(_ context.Context, r slog.Record) error {
	c.b.WriteString(r.Message)
	r.Attrs(func(a slog.Attr) bool { c.b.WriteString(" " + a.Key + "=" + a.Value.String()); return true })
	c.b.WriteByte('\n')
	return nil
}
func (c captureLog) WithAttrs([]slog.Attr) slog.Handler { return c }
func (c captureLog) WithGroup(string) slog.Handler      { return c }

func TestNotLogged(t *testing.T) {
	var log bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(captureLog{&log}))
	t.Cleanup(func() { slog.SetDefault(old) })
	z, ev, _, d := importZen(t, appAnswer)
	d.files = []string{note(t, "secretwords")}
	got, _ := z.PickImport()
	o := ImportOptions{Template: "recipe", Dish: -1}
	if err := z.ImportAllow(got.ID, o); err != nil {
		t.Fatal(err)
	}
	run, err := z.StartImport(got.ID, o)
	if err != nil {
		t.Fatal(err)
	}
	finished(t, ev, run)
	dr, _ := z.ImportDraft(got.ID)
	z.SaveImport(got.ID, ImportSave{Folder: "nowhere-secretfolder", Name: dr.Name, Text: dr.Text})
	d.files = []string{filepath.Join(t.TempDir(), "secretmissing.jpg")}
	_, err = z.PickImport()
	if err == nil || errors.Is(err, context.Canceled) {
		t.Error("a missing file")
	}
	s := log.String()
	for _, not := range []string{"secretwords", "secretfile", "secretmissing", "Secret stew", "secret-stew", "secretfolder"} {
		if strings.Contains(s, not) {
			t.Errorf("logged %q:\n%s", not, s)
		}
	}
	if !strings.Contains(s, "import") {
		t.Errorf("no outcome logged:\n%s", s)
	}
}

func TestImportTextPictures(t *testing.T) {
	z, ev, _, d := importZen(t, appAnswer)
	dir := t.TempDir()
	var b bytes.Buffer
	jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 40, 20)), nil)
	os.WriteFile(filepath.Join(dir, "a.jpg"), b.Bytes(), 0o644)
	p := filepath.Join(dir, "stew.md")
	os.WriteFile(p, []byte("![A stew](a.jpg)\n\n## Method\n\n1. Cook.\n"), 0o644)
	d.files = []string{p}
	got, err := z.PickImport()
	if err != nil {
		t.Fatal(err)
	}
	o := ImportOptions{Template: "recipe", Dish: -1}
	if err := z.ImportAllow(got.ID, o); err != nil {
		t.Fatal(err)
	}
	run, err := z.StartImport(got.ID, o)
	if err != nil {
		t.Fatal(err)
	}
	if _, errText := finished(t, ev, run); errText != "" {
		t.Fatal(errText)
	}
	dr, err := z.ImportDraft(got.ID)
	if err != nil || len(dr.Pictures) != 1 || dr.Pictures[0].Role != "cover" || dr.Steps != 1 || dr.StepHeading != "Method" ||
		!strings.HasPrefix(dr.Pictures[0].Src, "data:image/jpeg;base64,") {
		t.Fatalf("%+v %v", dr, err)
	}
	pic := dr.Pictures[0]
	_, err = z.SaveImport(got.ID, ImportSave{Folder: dr.Folder, Name: dr.Name, Text: dr.Text,
		Pictures: []pageimport.Picture{{Photo: pic.Photo, Box: pic.Box, Role: "step", Step: 1, Alt: pic.Alt}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(z.s.Workspace().Root, "assets/images/recipes/soups/secret-stew-1.jpeg")); err != nil {
		t.Error(err)
	}
}
