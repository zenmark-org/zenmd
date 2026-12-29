package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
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
	o := ImportOptions{Template: "recipe"}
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
	if _, err := z.ImportPrompt(got.ID, ImportOptions{Template: "recipe"}); err == nil {
		t.Error("cancelled")
	}
	got, _ = z.PickImport()
	if _, err := z.CloseFolder(); err != nil {
		t.Fatal(err)
	}
	if err := z.s.Open(tree(t, map[string]string{"index.md": "# Other\n"})); err != nil {
		t.Fatal(err)
	}
	if _, err := z.ImportPrompt(got.ID, ImportOptions{Template: "recipe"}); err == nil {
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
	if _, err := z.StartImport(got.ID, ImportOptions{Template: "recipe"}); err == nil || !strings.Contains(err.Error(), "text only") {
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
	o := ImportOptions{Template: "recipe"}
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
	o := ImportOptions{Template: "recipe"}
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

func photoAt(t *testing.T, dir, name string, side int) string {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, side, side)), nil); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func roleList(f ImportFiles) string {
	var out []string
	for _, x := range f.Files {
		s := x.Name + "=" + x.Role
		if x.Role == "step" {
			s += strconv.Itoa(x.Step)
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func rolesOf(f ImportFiles) []ImportRole {
	out := []ImportRole{}
	for _, x := range f.Files {
		out = append(out, ImportRole{ID: x.ID, Role: x.Role, Step: x.Step})
	}
	return out
}

func TestAddImportFiles(t *testing.T) {
	z, _, _, d := importZen(t, appAnswer)
	dir := t.TempDir()
	d.files = []string{photoAt(t, dir, "p1.jpg", 20), photoAt(t, dir, "p2.jpg", 20)}
	got, err := z.PickImport()
	if err != nil || roleList(got) != "p1.jpg=recipe p2.jpg=recipe" || got.Kind != "photos" {
		t.Fatalf("%q %v", roleList(got), err)
	}
	// the chooser again: what is added starts as a picture, and the same file is not added twice
	d.files = []string{d.files[0], photoAt(t, dir, "a.jpg", 20), photoAt(t, dir, "b.jpg", 20)}
	got, err = z.AddImportFiles(got.ID)
	if err != nil || roleList(got) != "p1.jpg=recipe p2.jpg=recipe a.jpg=dish b.jpg=step1" {
		t.Fatalf("%q %v", roleList(got), err)
	}
	// cancelled: nothing changes
	d.files = nil
	if c, err := z.AddImportFiles(got.ID); err != nil || c.ID != "" {
		t.Fatalf("%+v %v", c, err)
	}
	// past the limit: nothing is added
	d.files = nil
	for i := range 5 {
		d.files = append(d.files, photoAt(t, dir, fmt.Sprintf("x%d.jpg", i), 20))
	}
	if _, err := z.AddImportFiles(got.ID); err == nil || !strings.Contains(err.Error(), "6 pictures") || strings.Contains(err.Error(), dir) {
		t.Fatalf("%v", err)
	}
	// a text file is what is read: the photos become pictures
	text := note(t, "one\ntwo\nthree\n")
	d.files = []string{text}
	got, err = z.AddImportFiles(got.ID)
	if err != nil || got.Kind != "text" || roleList(got) != "p1.jpg=step2 p2.jpg=step3 a.jpg=dish b.jpg=step1 secretfile.txt=recipe" {
		t.Fatalf("%q %v", roleList(got), err)
	}
	if last := got.Files[4]; last.Preview != "one\ntwo\nthree\n" || last.Photo != "" {
		t.Errorf("preview %+v", last)
	}
	// roles and removal go by id
	set := rolesOf(got)[2:]
	set[0].Role = ""
	if err := z.SetImportRoles(got.ID, set); err != nil {
		t.Fatal(err)
	}
	if err := z.SetImportRoles(got.ID, []ImportRole{{ID: 999, Role: "dish"}}); err == nil {
		t.Error("a file that was not chosen")
	}
	set[1] = ImportRole{ID: set[1].ID, Role: "recipe"}
	if err := z.SetImportRoles(got.ID, set); err == nil {
		t.Error("a photo read with a text file")
	}
	// nothing left to read is allowed until Read
	if err := z.SetImportRoles(got.ID, []ImportRole{}); err != nil {
		t.Fatal(err)
	}
	if _, err := z.ImportPrompt(got.ID, ImportOptions{Template: "recipe"}); err == nil || !strings.Contains(err.Error(), "Choose a source to read") {
		t.Errorf("%v", err)
	}
	if _, err := z.AddImportFiles("import-99"); err == nil {
		t.Error("no such import")
	}
}

func TestDropImport(t *testing.T) {
	z, ev, _, d := importZen(t, appAnswer)
	dir := t.TempDir()
	a := photoAt(t, dir, "a.jpg", 20)
	if z.dropImport([]string{a}) {
		t.Fatal("no import is open")
	}
	d.files = []string{photoAt(t, dir, "p.jpg", 20)}
	got, err := z.PickImport()
	if err != nil {
		t.Fatal(err)
	}
	if z.dropImport([]string{dir}) || !z.dropImport([]string{a}) {
		t.Fatal("drop")
	}
	_ = ev
	if j, err := z.importJob(got.ID); err != nil || len(j.sources) != 2 {
		t.Errorf("%+v %v", j.sources, err)
	}
}

// Only what is read is asked about; the pictures are saved by their roles, and the fixes are the engine's.
func TestImportRolesSave(t *testing.T) {
	z, ev, e, d := importZen(t, appAnswer)
	answer := strings.Replace(appAnswer, "_folder: Soups", "_folder: Soups\n_pictures:\n  - {photo: 0, box: [0, 0, 1, 1], role: cover}", 1)
	line := `{"type":"result","is_error":false,"result":"` + strings.NewReplacer(`"`, `\"`, "\n", `\n`).Replace(answer) + `"}`
	if err := os.WriteFile(filepath.Join(e.bin, "answer"), []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	script(t, filepath.Join(e.bin, "claude"), "cat >/dev/null\ncat '"+filepath.Join(e.bin, "answer")+"'\n")
	e.config(t, "agents:\n  default: c\n  commands:\n    c: { preset: claude }\n")
	t.Setenv("PATH", e.bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dir := t.TempDir()
	d.files = []string{photoAt(t, dir, "page.jpg", 30), photoAt(t, dir, "dish.jpg", 40), photoAt(t, dir, "cook.jpg", 50)}
	got, err := z.PickImport()
	if err != nil {
		t.Fatal(err)
	}
	roles := rolesOf(got)
	roles[1].Role, roles[2] = "dish", ImportRole{ID: roles[2].ID, Role: "step", Step: 1}
	if err := z.SetImportRoles(got.ID, roles); err != nil {
		t.Fatal(err)
	}
	o := ImportOptions{Template: "recipe"}
	_, _, r, err := z.importRequest(got.ID, o)
	if err != nil || len(r.Images) != 1 {
		t.Fatalf("%d images, %v", len(r.Images), err)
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
	if err != nil || len(dr.Pictures) != 1 || dr.Pictures[0].Source != got.Files[0].ID || len(dr.Checks) != len(dr.Check) || len(dr.Checks) == 0 {
		t.Fatalf("%+v %v", dr, err)
	}
	if strings.Contains(dr.Text, "cover:") {
		t.Errorf("a cover line before Save:\n%s", dr.Text)
	}
	// a fix returns the text and the checks worked out again; nothing is written
	fixed, err := z.FixImport(got.ID, ImportFix{Text: dr.Text, Folder: dr.Folder, Name: dr.Name, Field: "servings", Value: "8"})
	if err != nil || !strings.Contains(fixed.Text, "servings: 8") || len(fixed.Checks) == 0 {
		t.Fatalf("%+v %v", fixed, err)
	}
	cut := strings.Split(fixed.Text, "## Method")[0]
	miss, err := z.FixImport(got.ID, ImportFix{Text: cut, Folder: dr.Folder, Name: dr.Name})
	if err != nil || !slices.ContainsFunc(miss.Checks, func(c pageimport.Check) bool { return c.Kind == "section" && c.Section == "Method" }) {
		t.Fatalf("%+v %v", miss, err)
	}
	added, err := z.FixImport(got.ID, ImportFix{Text: cut, Folder: dr.Folder, Name: dr.Name, Section: "Method"})
	if err != nil || !strings.Contains(added.Text, "## Method") || added.Line == 0 {
		t.Fatalf("%+v %v", added, err)
	}
	p := dr.Pictures[0]
	_, err = z.SaveImport(got.ID, ImportSave{Folder: dr.Folder, Name: dr.Name, Text: fixed.Text, KeepOriginal: true,
		Pictures: []pageimport.Picture{{Photo: p.Photo, Box: p.Box, Role: "cover"}, {Photo: -5, Role: "cover"}}})
	if err != nil {
		t.Fatal(err)
	}
	root := z.s.Workspace().Root
	page, err := os.ReadFile(filepath.Join(root, "recipes/soups/secret-stew.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"cover: images/secret-stew.jpg", "secret-stew-1.jpeg)", "servings: 8"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("lacks %q:\n%s", want, page)
		}
	}
	originals, _ := filepath.Glob(filepath.Join(root, "assets/originals/*"))
	if len(originals) != 1 {
		t.Errorf("kept %v: only what was read is an original", originals)
	}
}
