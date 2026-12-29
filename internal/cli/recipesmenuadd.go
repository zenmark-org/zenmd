package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zenmark-org/zenmd/engine/recipes"
)

const recipesMenuAddUsage = `Usage: zenmd recipes menu add <menu.md> <recipe>[=<course>]... [--day <Day>] [--dry-run]

Add recipes to a menu page under menus/, at the end of its ## Courses list, and print its path.
Nothing else on the page changes. A recipe the menu already links is reported and left out.

  --day <Day>  the day, for a week menu; the course is then breakfast, lunch or dinner
  --dry-run    print the new page instead of writing it
  --           the recipes follow, even if they start with -

A course is Breakfast, Starter, Soup, Main, Side, Dessert, Drink or Snack. Without one it follows
the recipe's folder (soups is Soup), else Main; in a week menu it is dinner, or a day and a meal
such as monday-lunch in place of --day.
`

// runRecipesMenuAdd is `zenmd recipes menu add`.
func runRecipesMenuAdd(args []string, cwd string, stdout, stderr io.Writer) int {
	var files []string
	day, dry, onlyFiles := "", false, false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if onlyFiles || !strings.HasPrefix(arg, "-") || arg == "-" {
			files = append(files, arg)
			continue
		}
		name, val, hasVal := strings.Cut(arg, "=")
		switch name {
		case "--":
			onlyFiles = true
		case "-h", "--help":
			fmt.Fprint(stdout, recipesMenuAddUsage)
			return 0
		case "--dry-run":
			dry = true
		case "--day":
			if !hasVal && i+1 < len(args) {
				i++
				val = args[i]
			}
			n := slices.IndexFunc(recipes.Days, func(d string) bool { return strings.EqualFold(d, val) })
			if n < 0 {
				return fail(stderr, usageError("--day takes a day, such as monday"))
			}
			day = recipes.Days[n]
		default:
			return fail(stderr, usageError("unknown option "+arg))
		}
	}
	if len(files) < 2 {
		return fail(stderr, usageError("recipes menu add needs a menu and a recipe"))
	}

	root, err := filepath.EvalSymlinks(folderRoot(cwd))
	if err != nil {
		return fail(stderr, errors.New("the folder cannot be reached"))
	}
	full := func(n string) string {
		if filepath.IsAbs(n) {
			return n
		}
		return filepath.Join(cwd, n)
	}
	// rel is the path from the root of the file at p, whose folder is resolved; the file itself is
	// not, so that a link is refused as one.
	rel := func(p string) (string, error) {
		dir, err := filepath.EvalSymlinks(filepath.Dir(p))
		if err != nil {
			return "", err
		}
		r, err := filepath.Rel(root, filepath.Join(dir, filepath.Base(p)))
		return filepath.ToSlash(r), err
	}
	menu, err := rel(full(files[0]))
	if err != nil {
		return fail(stderr, errors.New(files[0]+": no such file"))
	}

	var picks []recipes.Pick
	for _, arg := range files[1:] {
		name, course := arg, ""
		if i := strings.LastIndex(arg, "="); i >= 0 {
			if _, err := os.Stat(full(arg)); err != nil { // else the file's name holds a =
				name, course = arg[:i], arg[i+1:]
			}
		}
		p, err := rel(full(name))
		if err == nil {
			_, err = recipes.ReadPick(root, p, "")
		}
		if err != nil {
			fmt.Fprintf(stderr, "zenmd: %s: not a markdown page of the folder\n", name)
			continue
		}
		picks = append(picks, recipes.Pick{Path: p, Course: course})
	}
	if len(picks) == 0 {
		return fail(stderr, errors.New("nothing to add"))
	}

	res, text, err := recipes.AddToMenu(root, menu, picks, day, dry)
	if err != nil {
		return fail(stderr, err)
	}
	for _, p := range res.Already {
		fmt.Fprintf(stderr, "zenmd: %s is already in %s\n", p, res.Path)
	}
	switch {
	case dry:
		_, _ = stdout.Write(text)
	case len(res.Added) > 0:
		written := filepath.Join(root, filepath.FromSlash(res.Path))
		if here, err := filepath.EvalSymlinks(cwd); err == nil {
			if r, err := filepath.Rel(here, written); err == nil {
				written = r
			}
		}
		fmt.Fprintln(stdout, written)
	}
	return 0
}
