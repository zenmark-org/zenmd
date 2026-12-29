package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/recipes"
)

const recipesMenuUsage = `Usage: zenmd recipes menu --title <title> [--servings N] [--week] [--out menus] [--dry-run] <recipe>[=<course>]...

Write a menu page that links the recipes and has their shopping list, and print its path. No page
is overwritten: a taken name gets -2, -3 and so on.

  --title <title>  the title of the page; the file is named after it
  --servings N     the menu's servings, 1 to 999 (default the recipes' most common)
  --week           a menu by day; the course is a day, or a day and a meal such as monday-lunch
  --out <folder>   where the page goes, from the folder's root (default menus)
  --dry-run        print the page instead of writing it
  --               the recipes follow, even if they start with -

A course is Breakfast, Starter, Soup, Main, Side, Dessert, Drink or Snack. Without one it follows
the recipe's folder (soups is Soup), else Main; with --week it is the next free dinner.
`

// runRecipesMenu is `zenmd recipes menu`.
func runRecipesMenu(args []string, cwd string, stdout, stderr io.Writer) int {
	var files []string
	m := recipes.Menu{Date: time.Now()}
	out, dry, onlyFiles := "menus", false, false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if onlyFiles || !strings.HasPrefix(arg, "-") || arg == "-" {
			files = append(files, arg)
			continue
		}
		name, val, hasVal := strings.Cut(arg, "=")
		value := func() (string, error) {
			if !hasVal && i+1 < len(args) {
				i++
				val = args[i]
			}
			if val == "" {
				return "", usageError(name + " needs a value")
			}
			return val, nil
		}
		var err error
		switch name {
		case "--":
			onlyFiles = true
		case "-h", "--help":
			fmt.Fprint(stdout, recipesMenuUsage)
			return 0
		case "--week":
			m.Week = true
		case "--dry-run":
			dry = true
		case "--title":
			m.Title, err = value()
		case "--out":
			out, err = value()
		case "--servings":
			var v string
			if v, err = value(); err == nil {
				n, ok := recipes.ServingsOf(v)
				if !ok {
					err = usageError("--servings takes a whole number from 1 to 999")
				}
				m.Servings = n
			}
		default:
			err = usageError("unknown option " + arg)
		}
		if err != nil {
			return fail(stderr, err)
		}
	}
	switch {
	case strings.TrimSpace(m.Title) == "":
		return fail(stderr, usageError("recipes menu needs --title"))
	case utf8.RuneCountInString(m.Title) > recipes.MaxMenuTitle:
		return fail(stderr, usageError(fmt.Sprintf("--title is at most %d characters", recipes.MaxMenuTitle)))
	case len(files) == 0:
		return fail(stderr, usageError("recipes menu needs a recipe"))
	case len(files) > recipes.MaxPicks:
		return fail(stderr, usageError(fmt.Sprintf("a menu holds at most %d recipes", recipes.MaxPicks)))
	}
	out = path.Clean(filepath.ToSlash(out))
	if !fs.ValidPath(out) {
		return fail(stderr, usageError("--out is a folder inside the folder, such as menus"))
	}

	root, err := filepath.EvalSymlinks(folderRoot(cwd))
	if err != nil {
		return fail(stderr, errors.New("the folder cannot be reached"))
	}
	picks, servings, err := menuPicks(root, cwd, files, m.Week)
	if err != nil {
		return fail(stderr, err)
	}
	m.Picks = picks
	if m.Servings == 0 {
		m.Servings = recipes.CommonServings(servings)
	}
	if dry {
		_, _ = stdout.Write(m.Markdown(out))
		return 0
	}
	rel, err := recipes.WriteMenu(root, out, m)
	if err != nil {
		return fail(stderr, err)
	}
	written := filepath.Join(root, filepath.FromSlash(rel))
	if here, err := filepath.EvalSymlinks(cwd); err == nil {
		if r, err := filepath.Rel(here, written); err == nil {
			written = r
		}
	}
	fmt.Fprintln(stdout, written)
	return 0
}

// menuPicks reads the <recipe>[=<course>] arguments, and the servings of each recipe.
func menuPicks(root, cwd string, files []string, week bool) (picks []recipes.Pick, servings []int, err error) {
	var taken []string // the courses named
	for _, arg := range files {
		name, course := arg, ""
		full := func(n string) string {
			if filepath.IsAbs(n) {
				return n
			}
			return filepath.Join(cwd, n)
		}
		if i := strings.LastIndex(arg, "="); i >= 0 {
			if _, err := os.Stat(full(arg)); err != nil { // else the file's name holds a =
				name = arg[:i]
				var ok bool
				if course, ok = recipes.Course(arg[i+1:], week); !ok {
					list := strings.Join(recipes.Courses, ", ")
					if week {
						list = "a day, or a day and a meal, such as monday-lunch"
					}
					return nil, nil, usageError(arg + ": the course is " + list)
				}
				taken = append(taken, course)
			}
		}
		real, err := filepath.EvalSymlinks(full(name))
		if err != nil {
			return nil, nil, errors.New(name + ": no such file")
		}
		rel, err := filepath.Rel(root, real)
		if err != nil {
			return nil, nil, errors.New(name + ": outside the folder")
		}
		p, err := recipes.ReadPick(root, filepath.ToSlash(rel), course)
		if err != nil {
			return nil, nil, errors.New(name + ": not a markdown page of the folder")
		}
		src, err := readRecipePage(real)
		if err != nil {
			return nil, nil, errors.New(name + ": " + err.Error())
		}
		meta, _, _ := config.SplitFrontmatter(src)
		n, _ := recipes.ServingsOf(meta["servings"])
		picks, servings = append(picks, p), append(servings, n)
	}
	for i, p := range picks {
		if p.Course != "" {
			continue
		}
		course := recipes.CourseFor(path.Base(path.Dir(p.Path)))
		if week {
			meal := "Dinner"
			if course == "Breakfast" {
				meal = course
			}
			course = recipes.Days[0] + " " + meal
			for _, day := range recipes.Days {
				if !slices.Contains(taken, day+" "+meal) {
					course = day + " " + meal
					break
				}
			}
			taken = append(taken, course)
		}
		picks[i].Course = course
	}
	return picks, servings, nil
}
