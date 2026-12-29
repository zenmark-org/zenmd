package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecipesShopping(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("recipes/soup.md", "---\nservings: 2\n---\n# Soup\n\n:::ingredients\n- 120 g lentils\n- 1 onion\n- salt\n:::\n")
	write("recipes/stew.md", "---\nservings: 4\n---\n# Stew\n\n:::ingredients\n- 80 g lentils\n- 2 onions\n:::\n")
	write("menus/week.md", "---\nservings: 4\n---\n# Week\n\n[a](../recipes/soup.md) [b](../recipes/stew.md) [c](../recipes/soup.md) [d](../recipes/gone.md) [e](../about.md)\n")
	write("about.md", "# About\n")
	run := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := runRecipes(args, dir, &out, &errb)
		return code, out.String(), errb.String()
	}
	is := func(want string, args ...string) {
		t.Helper()
		if code, out, errs := run(args...); code != 0 || out != want {
			t.Errorf("%v: %d %q %q, want %q", args, code, out, errs, want)
		}
	}
	is("- 200 g lentils\n- 3 onions\n- salt\n", "shopping", "recipes/soup.md", "recipes/stew.md")
	is("- 320 g lentils\n- 4 onions\n- salt\n", "shopping", "menus/week.md")
	is("- 160 g lentils\n- 2 onions\n- salt\n", "shopping", "menus/week.md", "--servings", "2")
	is("- 4 onions\n", "shopping", "menus/week.md", "--have", "Lentils", "--have=salt")
	is("## Soup\n\n- 120 g lentils\n- 1 onion\n- salt\n\n## Stew\n\n- 80 g lentils\n- 2 onions\n", "shopping", "--by", "recipe", "recipes/soup.md", "recipes/stew.md")
	is("", "shopping", "about.md")
	if _, _, errs := run("shopping", "menus/week.md"); !strings.Contains(errs, "gone.md") {
		t.Errorf("no warning for a missing recipe: %q", errs)
	}

	code, out, _ := run("shopping", "menus/week.md", "--json")
	var got []struct {
		Text   string
		Item   string
		Amount *struct {
			Lo   float64
			Unit string
		}
		From []string
	}
	if err := json.Unmarshal([]byte(out), &got); code != 0 || err != nil || len(got) != 3 || got[0].Item != "lentil" || got[0].Amount.Lo != 320 || got[0].Amount.Unit != "g" || got[2].Amount != nil || strings.Join(got[0].From, ",") != "Soup,Stew" {
		t.Errorf("json: %d %v %s", code, err, out)
	}
	code, out, _ = run("shopping", "recipes/soup.md", "--json", "--by=recipe")
	if code != 0 || !strings.Contains(out, `"recipe": "Soup"`) {
		t.Errorf("%d %s", code, out)
	}

	for _, bad := range [][]string{{}, {"nope"}, {"shopping"}, {"shopping", "recipes/soup.md", "--servings", "0"}, {"shopping", "recipes/soup.md", "--by", "x"}, {"shopping", "recipes/soup.md", "--bogus"}, {"shopping", "recipes/soup.md", "--have"}} {
		if code, _, _ := run(bad...); code != 2 {
			t.Errorf("%v: exit %d, want 2", bad, code)
		}
	}
	if code, _, _ := run("shopping", "recipes/missing.md"); code != 1 {
		t.Errorf("a missing file: exit %d", code)
	}
	if code, out, _ := run("--help"); code != 0 || !strings.Contains(out, "zenmd recipes shopping") {
		t.Errorf("help: %d %q", code, out)
	}
}
