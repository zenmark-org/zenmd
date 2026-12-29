package recipes

// The tests are inside the package for the hook between reading a menu and writing it.

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, root, name, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func got(t *testing.T, root, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// menuBook is a folder with a menus/ rule and a few recipes.
func menuBook(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	put(t, root, ".zenmd.yml", "version: 1\ntemplates:\n  \"menus/**\": menu\n")
	put(t, root, "recipes/soups/lentil.md", "# Lentil soup\n")
	put(t, root, "recipes/mains/chili.md", "# Chili\n")
	put(t, root, "recipes/mains/it/risotto.md", "# Risotto [al] \\*funghi\\*\n")
	return root
}

func add(t *testing.T, root, menu, day string, picks ...Pick) (Added, string) {
	t.Helper()
	a, text, err := AddToMenu(root, menu, picks, day, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Added) > 0 && got(t, root, menu) != string(text) {
		t.Errorf("the file is not the text answered")
	}
	return a, got(t, root, menu)
}

var lentil = Pick{Path: "recipes/soups/lentil.md", Course: "Soup"}

func TestAddMeal(t *testing.T) {
	root := menuBook(t)
	put(t, root, "menus/a b.md", "# A\n\n## Courses\n\n- **Main:** [Chili](../recipes/mains/chili.md)\n\n## Shopping list\n\n:::shopping-list{from=page}\n:::\n")
	a, text := add(t, root, "menus/a b.md", "", Pick{Path: "recipes/mains/it/risotto.md", Course: "side"})
	want := "# A\n\n## Courses\n\n- **Main:** [Chili](../recipes/mains/chili.md)\n- **Side:** [Risotto \\[al\\] \\*funghi\\*](../recipes/mains/it/risotto.md)\n\n## Shopping list\n\n:::shopping-list{from=page}\n:::\n"
	if text != want {
		t.Errorf("%q\nwant\n%q", text, want)
	}
	if a.Path != "menus/a b.md" || !slices.Equal(a.Added, []string{"recipes/mains/it/risotto.md"}) || a.Already != nil {
		t.Errorf("%+v", a)
	}

	// No course: the category's. Courses last, with no list and no newline at the end.
	put(t, root, "menus/b.md", "# B\n\n## Courses")
	_, text = add(t, root, "menus/b.md", "", Pick{Path: "recipes/soups/lentil.md"})
	if want := "# B\n\n## Courses\n\n- **Soup:** [Lentil soup](../recipes/soups/lentil.md)\n"; text != want {
		t.Errorf("%q", text)
	}
	// An empty section in the middle.
	put(t, root, "menus/c.md", "# C\n\n## Courses\n## After\n")
	_, text = add(t, root, "menus/c.md", "", lentil)
	if want := "# C\n\n## Courses\n\n- **Soup:** [Lentil soup](../recipes/soups/lentil.md)\n\n## After\n"; text != want {
		t.Errorf("%q", text)
	}
	// CRLF stays CRLF.
	put(t, root, "menus/d.md", "---\r\ntemplate: menu\r\n---\r\n# D\r\n\r\n## Courses\r\n\r\n- one\r\n\r\n## After\r\n")
	_, text = add(t, root, "menus/d.md", "", lentil)
	if want := "---\r\ntemplate: menu\r\n---\r\n# D\r\n\r\n## Courses\r\n\r\n- one\r\n- **Soup:** [Lentil soup](../recipes/soups/lentil.md)\r\n\r\n## After\r\n"; text != want {
		t.Errorf("%q", text)
	}
	// A menu in a subfolder links from there; a course that is not one writes nothing.
	put(t, root, "menus/2027/e.md", "## Courses\n")
	_, text = add(t, root, "menus/2027/e.md", "", lentil)
	if !strings.Contains(text, "(../../recipes/soups/lentil.md)") {
		t.Errorf("%q", text)
	}
	for _, p := range []Pick{{Path: "recipes/mains/chili.md", Course: "<b>"}, {Path: "recipes/gone.md"}, {Path: "../x.md"}} {
		if _, _, err := AddToMenu(root, "menus/2027/e.md", []Pick{p}, "", false); err == nil {
			t.Errorf("%+v was added", p)
		}
	}
	if _, _, err := AddToMenu(root, "menus/2027/e.md", []Pick{{Path: "recipes/mains/chili.md"}}, "Monday", false); err == nil {
		t.Error("a day on a meal menu")
	}
	if got(t, root, "menus/2027/e.md") != text {
		t.Error("a refused add wrote")
	}
}

func TestAddWeekNewDay(t *testing.T) {
	root := menuBook(t)
	const head = "# W\n\n## Courses\n\n"
	put(t, root, "menus/w.md", head+"### Friday\n\n- **Dinner:** [Chili](../recipes/mains/chili.md)\n\n### Monday\n\n- **Lunch:** a sandwich\n\n## Shopping list\n")
	// An existing day, though the days are out of order.
	_, text := add(t, root, "menus/w.md", "monday", Pick{Path: "recipes/soups/lentil.md", Course: "Dinner"})
	if !strings.Contains(text, "- **Lunch:** a sandwich\n- **Dinner:** [Lentil soup](../recipes/soups/lentil.md)\n\n## Shopping list") {
		t.Errorf("%q", text)
	}
	// A new day goes before the first later one.
	put(t, root, "menus/w.md", head+"### Monday\n\n- a\n\n### Friday\n\n- b\n\n## Shopping list\n")
	_, text = add(t, root, "menus/w.md", "Wednesday", Pick{Path: "recipes/soups/lentil.md", Course: "Lunch"})
	if want := head + "### Monday\n\n- a\n\n### Wednesday\n\n- **Lunch:** [Lentil soup](../recipes/soups/lentil.md)\n\n### Friday\n\n- b\n\n## Shopping list\n"; text != want {
		t.Errorf("%q", text)
	}
	// After the last day; the day may be in the course.
	_, text = add(t, root, "menus/w.md", "", Pick{Path: "recipes/mains/chili.md", Course: "Sunday Dinner"})
	if !strings.Contains(text, "- b\n\n### Sunday\n\n- **Dinner:** [Chili](../recipes/mains/chili.md)\n\n## Shopping list\n") {
		t.Errorf("%q", text)
	}
	if _, _, err := AddToMenu(root, "menus/w.md", []Pick{{Path: "recipes/mains/it/risotto.md"}}, "", false); err == nil {
		t.Error("a week menu needs a day")
	}
	if _, _, err := AddToMenu(root, "menus/w.md", []Pick{{Path: "recipes/mains/it/risotto.md"}}, "Someday", false); err == nil {
		t.Error("a day that is not one")
	}
}

func TestAddKeepsTheRest(t *testing.T) {
	root := menuBook(t)
	before, err := os.ReadFile("testdata/menuadd/before.md")
	if err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile("testdata/menuadd/after.md")
	if err != nil {
		t.Fatal(err)
	}
	put(t, root, "menus/s.md", string(before))
	_, dry, err := AddToMenu(root, "menus/s.md", []Pick{lentil}, "", true)
	if err != nil || string(dry) != string(after) || got(t, root, "menus/s.md") != string(before) {
		t.Fatalf("dry run: %v\n%q", err, dry)
	}
	if _, text := add(t, root, "menus/s.md", "", lentil); text != string(after) {
		t.Errorf("%q\nwant\n%q", text, after)
	}
}

func TestAddAlreadyThere(t *testing.T) {
	root := menuBook(t)
	body := "# M\n\n## Courses\n\n- **Main:** [hot](/recipes/mains/chili.md#top)\n- [ref][r]\n\n## Notes\n\n[risotto](../recipes/mains/it/risotto.md)\n\n[r]: ../recipes/soups/lentil.md\n"
	put(t, root, "menus/m.md", body)
	a, text := add(t, root, "menus/m.md", "", lentil, Pick{Path: "recipes/mains/chili.md"})
	if text != body || a.Added != nil || !slices.Equal(a.Already, []string{"recipes/soups/lentil.md", "recipes/mains/chili.md"}) {
		t.Errorf("%+v %q", a, text)
	}
	// A link outside ## Courses does not count, and a recipe given twice goes in once.
	p := Pick{Path: "recipes/mains/it/risotto.md"}
	a, text = add(t, root, "menus/m.md", "", p, p)
	if len(a.Added) != 1 || len(a.Already) != 1 || strings.Count(text, "- **Main:** [Risotto") != 1 {
		t.Errorf("%+v %q", a, text)
	}
}

func TestAddAfterChange(t *testing.T) {
	root := menuBook(t)
	put(t, root, "menus/m.md", "## Courses\n\n- one\n")
	t.Cleanup(func() { beforeReplace = nil })
	calls := 0
	beforeReplace = func() {
		if calls++; calls == 1 {
			put(t, root, "menus/m.md", "## Courses\n\n- one\n- two, added meanwhile\n")
		}
	}
	_, text := add(t, root, "menus/m.md", "", lentil)
	if want := "## Courses\n\n- one\n- two, added meanwhile\n- **Soup:** [Lentil soup](../recipes/soups/lentil.md)\n"; text != want || calls != 2 {
		t.Errorf("%d %q", calls, text)
	}
}

func TestAddCoursesGone(t *testing.T) {
	root := menuBook(t)
	put(t, root, "menus/m.md", "## Courses\n\n- one\n")
	t.Cleanup(func() { beforeReplace = nil })
	beforeReplace = func() { put(t, root, "menus/m.md", "# Rewritten, with no such section\n") }
	_, _, err := AddToMenu(root, "menus/m.md", []Pick{lentil}, "", false)
	if !errors.Is(err, ErrNoCourses) || got(t, root, "menus/m.md") != "# Rewritten, with no such section\n" {
		t.Error(err)
	}
}

func TestListMenus(t *testing.T) {
	root := menuBook(t)
	put(t, root, "menus/index.md", "# Menus\n")
	put(t, root, "menus/old.md", "# Old\n\n## Courses\n")
	put(t, root, "menus/week.md", "# A week\n\n## Courses\n\n### Monday\n\n- x\n")
	put(t, root, "menus/bare.md", "# Bare\n")
	put(t, root, "menus/note.md", "---\ntemplate: how-to\n---\n# Note\n\n## Courses\n")
	put(t, root, "menus/off.md", "---\ntemplate: false\n---\n# Off\n")
	put(t, root, "menus/.hidden.md", "## Courses\n")
	put(t, root, "elsewhere.md", "---\ntemplate: menu\n---\n## Courses\n")
	for i, n := range []string{"old", "week", "bare"} {
		at := time.Date(2026, 1, 1+i, 0, 0, 0, 0, time.UTC)
		if err := os.Chtimes(filepath.Join(root, "menus", n+".md"), at, at); err != nil {
			t.Fatal(err)
		}
	}
	list, err := ListMenus(root, "menus")
	if err != nil {
		t.Fatal(err)
	}
	var seen []string
	for _, m := range list {
		seen = append(seen, m.Path+"|"+m.Title+"|"+map[bool]string{true: "week"}[m.Week]+"|"+map[bool]string{false: "no courses"}[m.HasCourses])
	}
	want := []string{"menus/bare.md|Bare||no courses", "menus/week.md|A week|week|", "menus/old.md|Old||"}
	if !slices.Equal(seen, want) {
		t.Errorf("%q", seen)
	}
	// Without the folder's rule only the frontmatter says, and no menus folder is no menus.
	put(t, root, ".zenmd.yml", "version: 1\n")
	put(t, root, "menus/said.md", "---\ntemplate: menu\n---\n# Said\n")
	if list, err := ListMenus(root, "menus"); err != nil || len(list) != 1 || list[0].Path != "menus/said.md" {
		t.Error(list, err)
	}
	if list, err := ListMenus(t.TempDir(), "menus"); err != nil || len(list) != 0 {
		t.Error(list, err)
	}
}

func TestAddRefuses(t *testing.T) {
	root := menuBook(t)
	out := t.TempDir()
	const body = "## Courses\n"
	put(t, out, "x.md", body)
	put(t, root, "menus/real.md", body)
	put(t, root, "menus/note.md", "---\ntemplate: how-to\n---\n## Courses\n")
	put(t, root, "menus/index.md", body)
	put(t, root, "menus/real.txt", body)
	put(t, root, "other.md", "---\ntemplate: menu\n---\n## Courses\n")
	put(t, root, "menus/big.md", body+strings.Repeat("x", 1<<20))
	if err := os.MkdirAll(filepath.Join(root, "menus/dir.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	bad := []string{"other.md", "menus/../other.md", "menus/note.md", "menus/index.md", "menus/real.txt", "menus/dir.md",
		"menus/gone.md", "menus/big.md", "/menus/real.md", `menus\real.md`, "../x.md"}
	if err := os.Symlink(filepath.Join(out, "x.md"), filepath.Join(root, "menus/link.md")); err == nil {
		if err := os.Symlink(out, filepath.Join(root, "menus/away")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("real.md", filepath.Join(root, "menus/alias.md")); err != nil {
			t.Fatal(err)
		}
		bad = append(bad, "menus/link.md", "menus/away/x.md", "menus/alias.md")
	}
	for _, m := range bad {
		if _, _, err := AddToMenu(root, m, []Pick{lentil}, "", false); err == nil {
			t.Errorf("%s was written", m)
		} else if strings.Contains(err.Error(), root) {
			t.Errorf("%s: the message names the disk: %v", m, err)
		}
	}
	for _, f := range [][2]string{{out, "x.md"}, {root, "menus/real.md"}, {root, "menus/index.md"}} {
		if got(t, f[0], f[1]) != body {
			t.Errorf("%s changed", f[1])
		}
	}
	// menus/ itself may not lead out of the folder.
	other := menuBook(t)
	if err := os.Symlink(out, filepath.Join(other, "menus")); err == nil {
		if _, _, err := AddToMenu(other, "menus/x.md", []Pick{lentil}, "", false); err == nil || got(t, out, "x.md") != body {
			t.Error("written through menus/")
		}
		if list, _ := ListMenus(other, "menus"); len(list) != 0 {
			t.Error(list)
		}
	}
}

func TestAddAtomic(t *testing.T) {
	root := menuBook(t)
	put(t, root, "menus/m.md", "## Courses\n")
	full := filepath.Join(root, "menus/m.md")
	if err := os.Chmod(full, 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(full)
	if err != nil {
		t.Fatal(err)
	}
	add(t, root, "menus/m.md", "", lentil)
	after, err := os.Stat(full)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && after.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", after.Mode())
	}
	if os.SameFile(before, after) {
		t.Error("written in place, not renamed over")
	}
	if found, _ := os.ReadDir(filepath.Join(root, "menus")); len(found) != 1 {
		t.Errorf("a temp file is left: %v", found)
	}
}
