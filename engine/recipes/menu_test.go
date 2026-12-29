package recipes_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zenmark-org/zenmd/builtins/pagetemplates"
	"github.com/zenmark-org/zenmd/engine/recipes"
	"github.com/zenmark-org/zenmd/engine/render"
	"github.com/zenmark-org/zenmd/engine/structure"
)

var day = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

func write(t *testing.T, root, name, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func meal() recipes.Menu {
	return recipes.Menu{Title: "Sunday lunch", Date: day, Servings: 4, Picks: []recipes.Pick{
		{Path: "recipes/soups/lentil.md", Title: "Lentil soup", Course: "Soup"},
		{Path: "recipes/mains/chili.md", Title: "Chili", Course: "Main"},
	}}
}

func book(t *testing.T) string {
	root := t.TempDir()
	write(t, root, "recipes/soups/lentil.md", "# Lentil soup\n")
	write(t, root, "recipes/mains/chili.md", "# Chili\n")
	return root
}

func TestMenuMarkdown(t *testing.T) {
	got := string(meal().Markdown("menus"))
	for _, want := range []string{"servings: 4\ndate: 2026-12-29\n", "# Sunday lunch\n", "## Courses\n\n- **Soup:** [Lentil soup](../recipes/soups/lentil.md)\n- **Main:** [Chili](../recipes/mains/chili.md)\n", ":::shopping-list{from=page}\n:::\n", "## Ahead of time\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if got := string(meal().Markdown("plans/2027")); !strings.Contains(got, "(../../recipes/soups/lentil.md)") {
		t.Errorf("links are not relative to the folder:\n%s", got)
	}
	if got := string(meal().Markdown(".")); !strings.Contains(got, "(recipes/soups/lentil.md)") {
		t.Errorf("links from the root:\n%s", got)
	}

	week := meal()
	week.Week = true
	week.Picks[0].Course, week.Picks[1].Course = "Friday Dinner", "Monday"
	got = string(week.Markdown("menus"))
	if !strings.Contains(got, "## Courses\n\n### Monday\n\n- **Dinner:** [Chili]") || !strings.Contains(got, "### Friday\n\n- **Dinner:** [Lentil soup]") || strings.Contains(got, "Tuesday") {
		t.Errorf("week:\n%s", got)
	}

	// Titles are text, whatever they hold.
	odd := meal()
	odd.Title = "*A* [b](http://x) <script>x</script> & :badge[y] {{z}} $1 #"
	odd.Picks[0].Title = "c](http://evil) <img src=x>"
	src := odd.Markdown("menus")
	if got, want := render.TitleOf("x.md", src), odd.Title; got != want {
		t.Errorf("title %q, want %q\n%s", got, want, src)
	}
	links := recipes.Links(src)
	if len(links) != 2 || links[0] != "../recipes/soups/lentil.md" {
		t.Errorf("links %q\n%s", links, src)
	}
	if strings.Contains(string(src), "\n<script") || strings.Contains(string(src), " <img") {
		t.Errorf("raw markup:\n%s", src)
	}
}

func TestMenuPassesTemplate(t *testing.T) {
	data, err := fs.ReadFile(pagetemplates.FS, "menu.yml")
	if err != nil {
		t.Fatal(err)
	}
	tpl, err := structure.Parse("menu", data)
	if err != nil {
		t.Fatal(err)
	}
	week := meal()
	week.Week = true
	week.Picks[0].Course, week.Picks[1].Course = "Monday Lunch", "Sunday Dinner"
	for name, m := range map[string]recipes.Menu{"meal": meal(), "week": week} {
		if ps := structure.Check(structure.Analyse(m.Markdown("menus")), tpl, nil); len(ps) != 0 {
			t.Errorf("%s: %+v", name, ps)
		}
	}
}

func TestWriteMenuNoOverwrite(t *testing.T) {
	root := book(t)
	write(t, root, "menus/sunday-lunch.md", "mine\n")
	for _, want := range []string{"menus/sunday-lunch-2.md", "menus/sunday-lunch-3.md"} {
		rel, err := recipes.WriteMenu(root, "menus", meal())
		if err != nil || rel != want {
			t.Fatalf("%q, %v; want %q", rel, err, want)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(root, "menus/sunday-lunch.md")); string(b) != "mine\n" {
		t.Errorf("overwritten: %q", b)
	}
	// A folder that is not there yet is made.
	if rel, err := recipes.WriteMenu(root, "plans/new", meal()); err != nil || rel != "plans/new/sunday-lunch.md" {
		t.Errorf("%q, %v", rel, err)
	}

	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "away")); err != nil {
		t.Skip("no symlinks:", err)
	}
	for _, dir := range []string{"..", "../x", "/tmp", "away", "away/menus", "menus/../..", ".git", `a\b`} {
		if rel, err := recipes.WriteMenu(root, dir, meal()); err == nil {
			t.Errorf("%q: wrote %q", dir, rel)
		}
	}
	// A link where the file would go is not followed.
	if err := os.Symlink(filepath.Join(outside, "target.md"), filepath.Join(root, "menus/x.md")); err != nil {
		t.Fatal(err)
	}
	m := meal()
	m.Title = "x"
	if rel, err := recipes.WriteMenu(root, "menus", m); err != nil || rel != "menus/x-2.md" {
		t.Errorf("%q, %v", rel, err)
	}
	if found, _ := os.ReadDir(outside); len(found) != 0 {
		t.Errorf("wrote outside: %v", found)
	}
	// Only pages of the folder are linked.
	write(t, outside, "secret.md", "# s\n")
	for _, p := range []string{"recipes/gone.md", "../secret.md", "away/secret.md", "recipes/soups", "/etc/hosts"} {
		m := meal()
		m.Picks[0].Path = p
		if rel, err := recipes.WriteMenu(root, "menus", m); err == nil {
			t.Errorf("%q: wrote %q", p, rel)
		}
	}
	m = meal()
	m.Picks = nil
	if _, err := recipes.WriteMenu(root, "menus", m); err == nil {
		t.Error("an empty menu was written")
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"Sunday lunch":            "sunday-lunch",
		"  Menu for 2026-12-29 ":  "menu-for-2026-12-29",
		"Cină de duminică":        "cina-de-duminica",
		"!!! ???":                 "menu",
		"../../etc/passwd":        "etc-passwd",
		"Index":                   "menu-index",
		"CON":                     "menu-con",
		strings.Repeat("ab ", 40): strings.TrimRight(strings.Repeat("ab-", 20), "-"),
	} {
		if got := recipes.Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCourses(t *testing.T) {
	for in, want := range map[string]string{"soups": "Soup", "mains": "Main", "Desserts": "Dessert", "side": "Side", "drinks": "Drink", "starters": "Starter", "snacks": "Snack", "breakfast": "Breakfast", "salads": "Main", "": "Main"} {
		if got := recipes.CourseFor(in); got != want {
			t.Errorf("CourseFor(%q) = %q, want %q", in, got, want)
		}
	}
	for _, c := range []struct {
		in   string
		week bool
		want string
		ok   bool
	}{
		{"soup", false, "Soup", true},
		{"Monday", false, "", false},
		{"monday", true, "Monday Dinner", true},
		{"tuesday-lunch", true, "Tuesday Lunch", true},
		{"Sunday Breakfast", true, "Sunday Breakfast", true},
		{"Soup", true, "", false},
		{"**x**", false, "", false},
	} {
		if got, ok := recipes.Course(c.in, c.week); got != c.want || ok != c.ok {
			t.Errorf("Course(%q, %v) = %q, %v", c.in, c.week, got, ok)
		}
	}
}

func TestCommonServings(t *testing.T) {
	if got := recipes.CommonServings([]int{4, 2, 2, 0, 0, 0}); got != 2 {
		t.Error(got)
	}
	if got := recipes.CommonServings([]int{6, 4}); got != 4 {
		t.Error(got)
	}
	if got := recipes.CommonServings(nil); got != 0 {
		t.Error(got)
	}
}
