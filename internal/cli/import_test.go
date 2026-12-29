package cli

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins/blueprints"
	"github.com/zenmark-org/zenmd/builtins/pagetemplates"
	"github.com/zenmark-org/zenmd/engine/sitetemplates"
)

const importAnswer = `---
_folder: Soups
_unsure: ["the salt"]
prep: 15m
cook: 1h
---
# Bean soup

A thick soup for a cold day.

## Ingredients

:::ingredients
- 500 g white beans
- 1 onion
:::

## Method

1. Soak the beans overnight.
2. Cook them with the onion.
`

// importEnv is a throwaway home with a command-line agent that answers with the file answer, and a fresh cookbook.
type importEnv struct {
	*askEnv
	root, answer, note string
}

func newImportEnv(t *testing.T) *importEnv {
	t.Helper()
	e := &importEnv{askEnv: newAskEnv(t)}
	e.answer = filepath.Join(e.bin, "answer")
	e.say(importAnswer)
	e.script("agent", "cat > '"+e.input+"'\ntouch '"+e.marker+"'\ncat '"+e.answer+"'\n")
	list, _ := sitetemplates.Builtins(blueprints.FS)
	i := slices.IndexFunc(list, func(x sitetemplates.Template) bool { return x.ID == "cookbook" })
	if i < 0 {
		t.Fatal("no cookbook")
	}
	list[i].PageSource = pagetemplates.FS
	e.root = filepath.Join(t.TempDir(), "book")
	if _, err := sitetemplates.Create(list[i], e.root, map[string]string{"title": "Our kitchen", "examples": "false"}); err != nil {
		t.Fatal(err)
	}
	e.note = filepath.Join(t.TempDir(), "voice-note.md")
	e.put(e.note, "bean soup, 500 g white beans, one onion")
	return e
}

func (e *importEnv) put(path, text string) {
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *importEnv) say(answer string) { e.put(e.answer, answer) }

func (e *importEnv) photo(name string) string {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, 30, 20)), nil); err != nil {
		e.t.Fatal(err)
	}
	p := filepath.Join(e.t.TempDir(), name)
	e.put(p, b.String())
	return p
}

func (e *importEnv) run(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := Run(append([]string{"import"}, args...), e.root, &out, &errOut, nil, nil, nil, nil)
	return code, out.String(), errOut.String()
}

func TestImportPrint(t *testing.T) {
	e := newImportEnv(t)
	// not allowed and no terminal: nothing is sent
	code, out, errText := e.run(e.note)
	if code != 1 || out != "" || e.ran() || !strings.Contains(errText, "--yes") {
		t.Fatalf("%d %q %q", code, out, errText)
	}
	code, out, errText = e.run(e.note, "--yes")
	if code != 0 || !strings.HasPrefix(out, "---\nlayout: recipe\n") || !strings.Contains(out, "# Bean soup\n") {
		t.Fatalf("%d %q %q", code, out, errText)
	}
	for _, want := range []string{"recipes/soups/bean-soup.md", "To check", "Servings: not in the file, set to 4", "the salt"} {
		if !strings.Contains(errText, want) {
			t.Errorf("stderr lacks %q: %s", want, errText)
		}
	}
	if _, err := os.Stat(filepath.Join(e.root, "recipes/soups/bean-soup.md")); err == nil {
		t.Error("print wrote the page")
	}
	if !strings.Contains(e.sent(), "500 g white beans, one onion") {
		t.Errorf("sent %q", e.sent())
	}
}

func TestImportSave(t *testing.T) {
	e := newImportEnv(t)
	code, out, errText := e.run(e.note, "--save", "--yes")
	if code != 0 || out != "recipes/soups/bean-soup.md\n" {
		t.Fatalf("%d %q %q", code, out, errText)
	}
	code, out, _ = e.run(e.note, "--save", "--yes", "--folder", "recipes/mains", "--name", "stew")
	if code != 0 || out != "recipes/mains/stew.md\n" {
		t.Fatalf("%d %q", code, out)
	}
	// no category fits: exit 1, nothing written, the folders listed
	e.say(strings.Replace(importAnswer, "_folder: Soups", "_folder: Puddings", 1))
	code, out, errText = e.run(e.note, "--save", "--yes", "--name", "lost")
	if code != 1 || out != "" || !strings.Contains(errText, "--folder") || !strings.Contains(errText, "recipes/soups") || !strings.Contains(errText, "recipes/desserts") {
		t.Fatalf("%d %q %q", code, out, errText)
	}
	if m, _ := filepath.Glob(filepath.Join(e.root, "*", "*", "lost.md")); len(m) > 0 {
		t.Error("written")
	}
	code, _, errText = e.run(e.note, "--folder", "recipes/nowhere", "--yes")
	if code != 1 || !strings.Contains(errText, "recipes/soups") {
		t.Errorf("%d %q", code, errText)
	}
}

func TestImportRefusals(t *testing.T) {
	e := newImportEnv(t)
	for _, c := range []struct {
		args []string
		code int
		msg  string
	}{
		{nil, 2, "zenmd import"},
		{[]string{"--bogus", e.note}, 2, "unknown option"},
		{[]string{e.note, "--template"}, 2, "--template"},
		{[]string{"a.pdf", "--yes"}, 1, "JPEG, PNG"},
		{[]string{e.note, e.note, "--yes"}, 1, "one text file"},
		{[]string{e.note, "--template", "nope", "--yes"}, 2, "nope"},
		{[]string{e.photo("a.jpg"), "--yes"}, 1, "This agent gets text only. Choose another agent for photos."},
	} {
		code, out, errText := e.run(c.args...)
		if code != c.code || out != "" || !strings.Contains(errText, c.msg) || e.ran() {
			t.Errorf("%v: %d %q %q", c.args, code, out, errText)
		}
	}
	if code, out, _ := e.run("--help"); code != 0 || !strings.Contains(out, "--keep-original") {
		t.Errorf("help: %d %s", code, out)
	}
}

// A fake agent's recipe saved in a fresh cookbook has no problems in zenmd check: with a dish photo, the original kept
// and a source.
func TestCookbook(t *testing.T) {
	e := newImportEnv(t)
	// the claude preset takes photos: a script that answers as it does
	line := `{"type":"result","is_error":false,"result":"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(
		strings.Replace(importAnswer, "prep: 15m", "prep: 15m\nsource: Bunica's notebook", 1)) + `"}`
	e.put(e.answer, line+"\n")
	e.script("claude", "cat > '"+e.input+"'\ncat '"+e.answer+"'\n")
	e.config("agents:\n  default: c\n  commands:\n    c: { preset: claude }\n")
	t.Setenv("PATH", e.bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	code, out, errText := e.run(e.photo("page.jpg"), "--dish", e.photo("dish.jpg"), "--keep-original", "--save", "--yes")
	if code != 0 || out != "recipes/soups/bean-soup.md\n" {
		t.Fatalf("%d %q %q", code, out, errText)
	}
	page, err := os.ReadFile(filepath.Join(e.root, "recipes/soups/bean-soup.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"cover: images/bean-soup.jpg", "../../assets/originals/bean-soup.jpg", "Bunica's notebook"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("lacks %q:\n%s", want, page)
		}
	}
	var checkOut, checkErr bytes.Buffer
	code = Run([]string{"check", "--severity", "suggestion"}, e.root, &checkOut, &checkErr, nil, nil, nil, nil)
	if code != 0 || strings.Contains(checkOut.String(), "recipes/soups/bean-soup.md") {
		t.Errorf("check: %d\n%s%s", code, checkOut.String(), checkErr.String())
	}
	// the config key keeps the original without the flag
	e.put(filepath.Join(e.root, ".zenmd.yml"), string(must(os.ReadFile(filepath.Join(e.root, ".zenmd.yml"))))+"\nimport:\n  keep-original: true\n")
	code, out, errText = e.run(e.photo("page.jpg"), "--save", "--yes", "--name", "again")
	if code != 0 {
		t.Fatalf("%d %q %q", code, out, errText)
	}
	if _, err := os.Stat(filepath.Join(e.root, "assets/originals/again.jpg")); err != nil {
		t.Error("import.keep-original was not read")
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestImportPictures(t *testing.T) {
	e := newImportEnv(t)
	answer := strings.Replace(importAnswer, "_folder: Soups", "_folder: Soups\n_pictures:\n  - {photo: 0, box: [0, 0, 1, 1], role: cover, alt: Soup}\n  - {photo: 0, box: [0, 0, 0.5, 0.5], role: step, step: 2, alt: Cooking}", 1)
	line := `{"type":"result","is_error":false,"result":"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(answer) + `"}`
	e.put(e.answer, line+"\n")
	e.script("claude", "cat > '"+e.input+"'\ncat '"+e.answer+"'\n")
	e.config("agents:\n  default: c\n  commands:\n    c: { preset: claude }\n")
	t.Setenv("PATH", e.bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const dir = "assets/images/recipes/soups/"

	code, out, errText := e.run(e.photo("page.jpg"), "--dry-run", "--yes")
	if code != 0 {
		t.Fatalf("%d %q %q", code, out, errText)
	}
	for _, want := range []string{dir + "bean-soup.jpeg (", dir + "bean-soup-2.jpeg (", "recipes/soups/bean-soup.md (", " bytes)"} {
		if !strings.Contains(out, want) {
			t.Errorf("dry run lacks %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(e.root, "recipes/soups/bean-soup.md")); err == nil {
		t.Fatal("--dry-run wrote")
	}
	if _, err := os.Stat(filepath.Join(e.root, dir, "bean-soup.jpeg")); err == nil {
		t.Fatal("--dry-run wrote a picture")
	}

	code, out, errText = e.run(e.photo("page.jpg"), "--save", "--no-images", "--yes", "--name", "plain")
	if code != 0 || out != "recipes/soups/plain.md\n" {
		t.Fatalf("%d %q %q", code, out, errText)
	}
	if strings.Contains(e.sent(), "_pictures") {
		t.Error("--no-images asked for pictures")
	}
	if m, _ := filepath.Glob(filepath.Join(e.root, dir, "plain*")); len(m) > 0 {
		t.Errorf("--no-images wrote %v", m)
	}

	code, out, errText = e.run(e.photo("page.jpg"), "--save", "--yes")
	if code != 0 || out != "recipes/soups/bean-soup.md\n" {
		t.Fatalf("%d %q %q", code, out, errText)
	}
	for _, f := range []string{"bean-soup.jpeg", "bean-soup-2.jpeg"} {
		if _, err := os.Stat(filepath.Join(e.root, dir, f)); err != nil {
			t.Error(err)
		}
	}
	var checkOut, checkErr bytes.Buffer
	code = Run([]string{"check", "--severity", "suggestion"}, e.root, &checkOut, &checkErr, nil, nil, nil, nil)
	if code != 0 || strings.Contains(checkOut.String(), "recipes/soups/bean-soup.md") {
		t.Errorf("check: %d\n%s%s", code, checkOut.String(), checkErr.String())
	}
	if _, out, _ := e.run("--help"); !strings.Contains(out, "--no-images") || !strings.Contains(out, "--dry-run") {
		t.Errorf("help: %s", out)
	}
}

const textSoupDir = "assets/images/recipes/soups/"

func TestImportTextWithPhotos(t *testing.T) {
	e := newImportEnv(t)
	code, _, errText := e.run(e.note, "--yes")
	if code != 0 {
		t.Fatalf("%d %q", code, errText)
	}
	alone := e.sent()
	a, b, c, d := e.photo("My Soup.JPG"), e.photo("b.jpg"), e.photo("c.jpg"), e.photo("d.jpg")
	// a text-only agent takes it: the photos are not sent, and the request is byte for byte the same
	code, out, errText := e.run(a, e.note, b, c, d, "--save", "--yes")
	if code != 0 || out != "recipes/soups/bean-soup.md\n" {
		t.Fatalf("%d %q %q", code, out, errText)
	}
	strip := func(s string) string {
		return regexp.MustCompile(`DATA-[0-9A-Za-z]+|[0-9a-f]{8,}`).ReplaceAllString(s, "#")
	}
	if strip(e.sent()) != strip(alone) {
		t.Errorf("sent:\n%s\nalone:\n%s", e.sent(), alone)
	}
	if !strings.Contains(errText, "d.jpg is left out: the page has no step 3.") {
		t.Errorf("stderr: %s", errText)
	}
	for _, f := range []string{"bean-soup.jpeg", "bean-soup-1.jpeg", "bean-soup-2.jpeg"} {
		if _, err := os.Stat(filepath.Join(e.root, textSoupDir, f)); err != nil {
			t.Error(err)
		}
	}
	// --dish is the cover and every other photo starts at step 1; --step sets a step; a photo may be named by a flag only
	code, out, errText = e.run(e.note, a, b, "--dish", b, "--step", "2="+c, "--step=2="+a, "--save", "--yes", "--name", "stew")
	if code != 0 || out != "recipes/soups/stew.md\n" {
		t.Fatalf("%d %q %q", code, out, errText)
	}
	page := string(must(os.ReadFile(filepath.Join(e.root, "recipes/soups/stew.md"))))
	up := "../../" + textSoupDir
	want := "2. Cook them with the onion.\n   ![Step 2](" + up + "stew-2.jpeg)\n   ![Step 2](" + up + "stew-3.jpeg)\n"
	if !strings.Contains(page, want) || strings.Contains(page, "stew-1.jpeg") || strings.Contains(page, "cover:") {
		t.Errorf("page:\n%s", page)
	}
	if _, err := os.Stat(filepath.Join(e.root, textSoupDir, "stew.jpeg")); err != nil {
		t.Error("no cover:", err)
	}
	if _, help, _ := e.run("--help"); !strings.Contains(help, "--step <n>=<photo>") {
		t.Errorf("help: %s", help)
	}
}

func TestImportStepErrors(t *testing.T) {
	e := newImportEnv(t)
	a, b := e.photo("a.jpg"), e.photo("b.jpg")
	for _, c := range []struct {
		args  []string
		code  int
		msg   string
		asked bool
	}{
		{[]string{e.note, "--step", a}, 2, "--step takes <n>=<photo>", false},
		{[]string{e.note, "--step", "x=" + a}, 2, "a.jpg", false},
		{[]string{e.note, "--step", "0=" + a}, 2, "there is no step 0", false},
		{[]string{e.note, "--step", "1=" + a, "--step", "2=" + a}, 2, "a.jpg is named twice", false},
		{[]string{e.note, "--step", "1=" + a, "--dish", a}, 2, "a.jpg is named twice", false},
		{[]string{e.note, a, a}, 2, "a.jpg is named twice", false},
		{[]string{"--step", "1=" + b}, 1, "Choose a source to read", false},
		{[]string{e.note, a, "--step", "9=" + b}, 2, "b.jpg: there is no step 9", true},
		{[]string{e.note, filepath.Join(filepath.Dir(a), "gone.jpg")}, 1, "gone.jpg", false},
	} {
		os.Remove(e.marker)
		code, out, errText := e.run(append(c.args, "--yes", "--save")...)
		if code != c.code || out != "" || !strings.Contains(errText, c.msg) || e.ran() != c.asked {
			t.Errorf("%v: %d %q %q ran=%v", c.args, code, out, errText, e.ran())
		}
		if strings.Contains(errText, filepath.Dir(a)) || strings.Contains(errText, filepath.Dir(b)) {
			t.Errorf("a folder name: %q", errText)
		}
	}
	if m, _ := filepath.Glob(filepath.Join(e.root, "recipes/soups/bean*")); len(m) > 0 {
		t.Errorf("written %v", m)
	}
}

func TestImportTextWithPhotosDryRun(t *testing.T) {
	e := newImportEnv(t)
	a, b, c := e.photo("a.jpg"), e.photo("b.jpg"), e.photo("c.jpg")
	code, out, errText := e.run(e.note, a, b, c, "--step", "2="+c, "--dry-run", "--yes")
	if code != 0 {
		t.Fatalf("%d %q %q", code, out, errText)
	}
	for _, want := range []string{
		textSoupDir + "bean-soup.jpeg (", " bytes): cover, a.jpg\n",
		textSoupDir + "bean-soup-1.jpeg (", " bytes): step 1, b.jpg\n",
		textSoupDir + "bean-soup-2.jpeg (", " bytes): step 2, c.jpg\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("dry run lacks %q:\n%s", want, out)
		}
	}
	if m, _ := filepath.Glob(filepath.Join(e.root, textSoupDir, "bean*")); len(m) > 0 {
		t.Errorf("--dry-run wrote %v", m)
	}
	code, out, errText = e.run(e.note, a, b, "--save", "--yes", "--no-images")
	if code != 0 {
		t.Fatalf("%d %q %q", code, out, errText)
	}
	if m, _ := filepath.Glob(filepath.Join(e.root, textSoupDir, "bean*")); len(m) > 0 {
		t.Errorf("--no-images wrote %v", m)
	}
}

// claude makes the agent one that takes photos, answering with answer.
func (e *importEnv) claude(answer string) {
	line := `{"type":"result","is_error":false,"result":"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(answer) + `"}`
	e.put(e.answer, line+"\n")
	e.script("claude", "cat > '"+e.input+"'\ntouch '"+e.marker+"'\ncat '"+e.answer+"'\n")
	e.config("agents:\n  default: c\n  commands:\n    c: { preset: claude }\n")
	e.t.Setenv("PATH", e.bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestImportSources(t *testing.T) {
	e := newImportEnv(t)
	e.claude(importAnswer)
	page, two, a, b := e.photo("page.jpg"), e.photo("two.jpg"), e.photo("a.jpg"), e.photo("b.jpg")
	images := func() int { return strings.Count(e.sent(), `"type":"image"`) }
	// no marks: photos alone are all read
	if code, _, errText := e.run(page, two, "--yes"); code != 0 || images() != 2 {
		t.Fatalf("%d %d %q", code, images(), errText)
	}
	// --recipe marks what is read; the others are the cover and the steps, and are not sent
	code, out, errText := e.run("--recipe", page, a, b, "--save", "--yes")
	if code != 0 || out != "recipes/soups/bean-soup.md\n" || images() != 1 {
		t.Fatalf("%d %q %d %q", code, out, images(), errText)
	}
	for _, f := range []string{"bean-soup.jpeg", "bean-soup-1.jpeg"} {
		if _, err := os.Stat(filepath.Join(e.root, textSoupDir, f)); err != nil {
			t.Error(err)
		}
	}
	// --step beside photos that are read
	code, out, errText = e.run(page, "--step", "2="+a, "--dish", b, "--save", "--yes", "--name", "stew")
	if code != 0 || out != "recipes/soups/stew.md\n" || images() != 1 {
		t.Fatalf("%d %q %d %q", code, out, images(), errText)
	}
	saved := string(must(os.ReadFile(filepath.Join(e.root, "recipes/soups/stew.md"))))
	if !strings.Contains(saved, "stew-2.jpeg)") || !strings.Contains(saved, "cover: images/stew.jpg") {
		t.Errorf("%s", saved)
	}
	for _, c := range []struct {
		args []string
		code int
		msg  string
	}{
		{[]string{e.note, "--recipe", page}, 1, "not read with a text file"},
		{[]string{"--recipe", page, "--dish", page}, 2, "page.jpg is named twice"},
		{[]string{"--step", "1=" + a}, 1, "Choose a source to read"},
		{[]string{page, "--json", "--save"}, 2, "--json"},
	} {
		os.Remove(e.marker)
		code, _, errText := e.run(append(c.args, "--yes")...)
		if code != c.code || !strings.Contains(errText, c.msg) || e.ran() {
			t.Errorf("%v: %d %q", c.args, code, errText)
		}
	}
	if _, help, _ := e.run("--help"); !strings.Contains(help, "--recipe <file>") || !strings.Contains(help, "--json") {
		t.Errorf("help: %s", help)
	}
}

func TestImportJSON(t *testing.T) {
	e := newImportEnv(t)
	code, out, errText := e.run(e.note, e.photo("a.jpg"), "--json", "--yes")
	if code != 0 {
		t.Fatalf("%d %q %q", code, out, errText)
	}
	var got struct {
		Text, Folder, Name string
		Pictures           []struct {
			Photo      int
			Role, File string
		}
		Checks []struct{ Kind, Text, Field, Section, Quote, Value string }
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got.Folder != "recipes/soups" || got.Name != "bean-soup" || !strings.Contains(got.Text, "# Bean soup") {
		t.Errorf("%+v", got)
	}
	if len(got.Pictures) != 1 || got.Pictures[0].Role != "cover" || got.Pictures[0].File != "a.jpg" {
		t.Errorf("%+v", got.Pictures)
	}
	found := false
	for _, c := range got.Checks {
		found = found || c.Kind == "field" && c.Field == "servings" && c.Value == "4"
	}
	if !found {
		t.Errorf("%+v", got.Checks)
	}
	if _, err := os.Stat(filepath.Join(e.root, "recipes/soups/bean-soup.md")); err == nil {
		t.Error("--json wrote the page")
	}
}
