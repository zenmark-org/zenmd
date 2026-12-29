package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecipesMenu(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		".zenmd.yml":              "version: 1\n",
		"recipes/soups/lentil.md": "---\nservings: 2\n---\n# Lentil soup\n",
		"recipes/mains/chili.md":  "---\nservings: 2\n---\n# Chili\n",
		"recipes/mains/cod.md":    "---\nservings: 4\n---\n# Cod\n",
	} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(cwd string, args ...string) (string, string, int) {
		var out, errOut bytes.Buffer
		code := runRecipesMenu(args, cwd, &out, &errOut)
		return out.String(), errOut.String(), code
	}

	out, errOut, code := run(root, "--title", "Sunday lunch", "--dry-run", "recipes/soups/lentil.md", "recipes/mains/chili.md=side", "recipes/mains/cod.md")
	if code != 0 {
		t.Fatal(code, errOut)
	}
	for _, want := range []string{"servings: 2\n", "# Sunday lunch\n", "- **Soup:** [Lentil soup](../recipes/soups/lentil.md)", "- **Side:** [Chili]", "- **Main:** [Cod]"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "menus")); err == nil {
		t.Error("--dry-run wrote something")
	}

	out, errOut, code = run(root, "--title=Sunday lunch", "--servings", "6", "recipes/soups/lentil.md")
	if code != 0 || strings.TrimSpace(out) != filepath.FromSlash("menus/sunday-lunch.md") {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	b, err := os.ReadFile(filepath.Join(root, "menus/sunday-lunch.md"))
	if err != nil || !strings.Contains(string(b), "servings: 6\n") {
		t.Fatalf("%v\n%s", err, b)
	}

	// From a folder inside, for a week, to another folder.
	out, errOut, code = run(filepath.Join(root, "recipes"), "--title", "Week", "--week", "--out", "plans", "mains/chili.md", "mains/cod.md=friday-lunch", "soups/lentil.md")
	if code != 0 || strings.TrimSpace(out) != filepath.FromSlash("../plans/week.md") {
		t.Fatalf("%d %q %q", code, out, errOut)
	}
	b, _ = os.ReadFile(filepath.Join(root, "plans/week.md"))
	for _, want := range []string{"### Monday\n\n- **Dinner:** [Chili]", "### Tuesday\n\n- **Dinner:** [Lentil soup]", "### Friday\n\n- **Lunch:** [Cod]"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("missing %q in\n%s", want, b)
		}
	}

	for _, args := range [][]string{
		{"recipes/soups/lentil.md"},
		{"--title", "x"},
		{"--title", "x", "recipes/gone.md"},
		{"--title", "x", "recipes/soups/lentil.md=brunch"},
		{"--title", "x", "--servings", "0", "recipes/soups/lentil.md"},
		{"--title", "x", "--out", "../away", "recipes/soups/lentil.md"},
		{"--title", "x", "--nope", "recipes/soups/lentil.md"},
		{"--title", strings.Repeat("x", 201), "recipes/soups/lentil.md"},
	} {
		if out, errOut, code := run(root, args...); code == 0 || errOut == "" || out != "" {
			t.Errorf("%q: %d %q %q", args, code, out, errOut)
		}
	}
	if out, _, code := run(root, "--help"); code != 0 || !strings.Contains(out, "zenmd recipes menu") {
		t.Errorf("help: %d %q", code, out)
	}
}
