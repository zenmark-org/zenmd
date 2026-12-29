package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecipesMenuAdd(t *testing.T) {
	root := t.TempDir()
	const menu = "# Sunday\n\n## Courses\n\n- **Main:** [Chili](../recipes/mains/chili.md)\n"
	for name, body := range map[string]string{
		".zenmd.yml":              "version: 1\ntemplates:\n  \"menus/**\": menu\n",
		"menus/sunday.md":         menu,
		"menus/week.md":           "## Courses\n\n### Monday\n\n- x\n",
		"recipes/soups/lentil.md": "# Lentil soup\n",
		"recipes/mains/chili.md":  "# Chili\n",
		"recipes/mains/cod.md":    "# Cod\n",
		"recipes/mains/stew.md":   "# Stew\n",
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(n string) string {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(n)))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	run := func(cwd string, args ...string) (string, string, int) {
		var out, errOut bytes.Buffer
		code := runRecipesMenuAdd(args, cwd, &out, &errOut)
		return out.String(), errOut.String(), code
	}

	out, errOut, code := run(root, "menus/sunday.md", "--dry-run", "recipes/soups/lentil.md", "recipes/mains/cod.md=side")
	if code != 0 || out != menu+"- **Soup:** [Lentil soup](../recipes/soups/lentil.md)\n- **Side:** [Cod](../recipes/mains/cod.md)\n" || read("menus/sunday.md") != menu {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	// From a subfolder; a recipe already there is reported, and the rest added.
	out, errOut, code = run(filepath.Join(root, "recipes"), "../menus/sunday.md", "mains/chili.md", "soups/lentil.md")
	if code != 0 || !strings.Contains(errOut, "already") || !strings.Contains(out, "sunday.md") || !strings.Contains(read("menus/sunday.md"), "[Lentil soup]") {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	// All there already: not a failure.
	if _, errOut, code := run(root, "menus/sunday.md", "recipes/mains/chili.md"); code != 0 || !strings.Contains(errOut, "already") {
		t.Fatal(code, errOut)
	}
	// A missing recipe is reported; the others still go in.
	if _, errOut, code := run(root, "menus/sunday.md", "recipes/gone.md", "recipes/mains/cod.md"); code != 0 || !strings.Contains(errOut, "recipes/gone.md") || !strings.Contains(read("menus/sunday.md"), "[Cod]") {
		t.Fatal(code, errOut)
	}
	if _, errOut, code := run(root, "menus/week.md", "--day", "tuesday", "recipes/mains/cod.md=lunch"); code != 0 || !strings.Contains(read("menus/week.md"), "### Tuesday\n\n- **Lunch:** [Cod]") {
		t.Fatal(code, errOut)
	}
	for name, c := range map[string]struct {
		code int
		args []string
	}{
		"no args":       {2, nil},
		"no recipe":     {2, []string{"menus/sunday.md"}},
		"bad option":    {2, []string{"menus/sunday.md", "--nope", "recipes/mains/cod.md"}},
		"bad day":       {2, []string{"menus/week.md", "--day", "noday", "recipes/mains/cod.md"}},
		"week, no day":  {1, []string{"menus/week.md", "recipes/soups/lentil.md"}},
		"bad course":    {1, []string{"menus/sunday.md", "recipes/mains/stew.md=feast"}},
		"not a menu":    {1, []string{"recipes/mains/cod.md", "recipes/soups/lentil.md"}},
		"no menu":       {1, []string{"menus/none.md", "recipes/soups/lentil.md"}},
		"nothing to do": {1, []string{"menus/sunday.md", "recipes/gone.md"}},
	} {
		if _, errOut, code := run(root, c.args...); code != c.code {
			t.Errorf("%s: %d %q", name, code, errOut)
		}
	}
	if out, _, code := run(root, "--help"); code != 0 || !strings.Contains(out, "menu add") {
		t.Error(code, out)
	}
}
