package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/recipes"
	"github.com/zenmark-org/zenmd/engine/render"
)

const recipesUsage = `Usage: zenmd recipes shopping <file>... [--servings N] [--have <item>]... [--by item|recipe] [--json]
       zenmd recipes menu --title <t> [--servings N] [--week] [--out menus] [--dry-run] <recipe>[=<course>]...
       zenmd recipes menu add <menu.md> <recipe>[=<course>]... [--day <Day>] [--dry-run]

Print the shopping list of recipes and menus as a markdown list. A recipe is a page with an
:::ingredients block; a menu is a page without one and stands for the recipes it links to, each once,
at the menu's servings: when it has them. The same item is added up.

  --servings N    scale every recipe to N servings (1 to 999)
  --have <item>   leave an item out; repeat it for more
  --by item       one list, like items added up (the default)
  --by recipe     the lines of each recipe under its title
  --json          print the lines as JSON
  --              the files follow, even if they start with -
`

// shoppingRecipe is the ingredients of one recipe, at the servings asked for.
type shoppingRecipe struct {
	Recipe string         `json:"recipe"`
	Lines  []recipes.Line `json:"lines"`
}

// runRecipes is `zenmd recipes <subcommand>`. plugins/menu-planner adds menu to shopping.
func runRecipes(args []string, cwd string, stdout, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprint(stdout, recipesUsage)
		return 0
	}
	if len(args) == 0 {
		return fail(stderr, usageError("zenmd recipes what? try: zenmd recipes shopping <file>..."))
	}
	if args[0] == "menu" {
		if len(args) > 1 && args[1] == "add" {
			return runRecipesMenuAdd(args[2:], cwd, stdout, stderr)
		}
		return runRecipesMenu(args[1:], cwd, stdout, stderr)
	}
	if args[0] != "shopping" {
		return fail(stderr, usageError("unknown recipes command "+args[0]+" (there are: shopping, menu)"))
	}
	return runShopping(args[1:], cwd, stdout, stderr)
}

func runShopping(args []string, cwd string, stdout, stderr io.Writer) int {
	var files []string
	var have []string
	servings, by, asJSON, onlyFiles := 0, "item", false, false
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
		switch name {
		case "--":
			onlyFiles = true
		case "-h", "--help":
			fmt.Fprint(stdout, recipesUsage)
			return 0
		case "--json":
			asJSON = true
		case "--servings":
			v, err := value()
			if err != nil {
				return fail(stderr, err)
			}
			n, ok := recipes.ServingsOf(v)
			if !ok {
				return fail(stderr, usageError("--servings takes a whole number from 1 to 999"))
			}
			servings = n
		case "--have":
			v, err := value()
			if err != nil {
				return fail(stderr, err)
			}
			have = append(have, recipes.ParseLine(v).Item)
		case "--by":
			v, err := value()
			if err != nil {
				return fail(stderr, err)
			}
			if v != "item" && v != "recipe" {
				return fail(stderr, usageError("--by takes item or recipe"))
			}
			by = v
		default:
			return fail(stderr, usageError("unknown option "+arg))
		}
	}
	if len(files) == 0 {
		return fail(stderr, usageError("recipes shopping needs a recipe or a menu"))
	}

	found := []shoppingRecipe{}
	for _, file := range files {
		full := file
		if !filepath.IsAbs(full) {
			full = filepath.Join(cwd, full)
		}
		got, err := shoppingFile(full, file, servings, stderr)
		if err != nil {
			return fail(stderr, err)
		}
		found = append(found, got...)
	}
	var lines []recipes.Line
	for i := range found {
		found[i].Lines = slices.DeleteFunc(found[i].Lines, func(l recipes.Line) bool { return slices.Contains(have, l.Item) })
		lines = append(lines, found[i].Lines...)
	}
	found = slices.DeleteFunc(found, func(r shoppingRecipe) bool { return len(r.Lines) == 0 })
	merged := recipes.Merge(lines)
	if len(merged) == 0 && !asJSON {
		fmt.Fprintln(stderr, "Nothing on the list.")
		return 0
	}

	switch {
	case asJSON && by == "recipe":
		return printJSON(stdout, found)
	case asJSON:
		return printJSON(stdout, merged)
	case by == "recipe":
		for i, r := range found {
			if i > 0 {
				fmt.Fprintln(stdout)
			}
			fmt.Fprintf(stdout, "## %s\n\n", r.Recipe)
			printLines(stdout, r.Lines)
		}
	default:
		printLines(stdout, merged)
	}
	return 0
}

func printLines(w io.Writer, lines []recipes.Line) {
	for _, l := range lines {
		fmt.Fprintln(w, "- "+l.Text)
	}
}

// shoppingFile reads the recipe at full (named name in messages), or the recipes the menu there
// links to. servings, when not 0, is what every recipe is scaled to.
func shoppingFile(full, name string, servings int, stderr io.Writer) ([]shoppingRecipe, error) {
	src, err := readRecipePage(full)
	if err != nil {
		return nil, errors.New(name + ": " + err.Error())
	}
	if r, ok := shoppingOf(full, src, servings); ok {
		return []shoppingRecipe{r}, nil
	}
	if servings == 0 {
		meta, _, _ := config.SplitFrontmatter(src)
		if n, ok := recipes.ServingsOf(meta["servings"]); ok {
			servings = n
		}
	}
	var out []shoppingRecipe
	seen := []string{full}
	for _, link := range recipes.Links(src) {
		base := filepath.Dir(full)
		if strings.HasPrefix(link, "/") { // from the folder's root
			base = folderRoot(base)
		}
		p := filepath.Join(base, filepath.FromSlash(link))
		if slices.Contains(seen, p) {
			continue
		}
		seen = append(seen, p)
		data, err := readRecipePage(p)
		if err != nil {
			fmt.Fprintf(stderr, "zenmd: %s: %s: %v\n", name, link, err)
			continue
		}
		if r, ok := shoppingOf(p, data, servings); ok {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		fmt.Fprintf(stderr, "zenmd: %s: no ingredients and no linked recipes\n", name)
	}
	return out, nil
}

// shoppingOf is the recipe of a page's source, false when it has no ingredients.
func shoppingOf(path string, src []byte, servings int) (shoppingRecipe, bool) {
	own, lines := recipes.FromMarkdown(src)
	if len(lines) == 0 {
		return shoppingRecipe{}, false
	}
	title := render.TitleOf(filepath.Base(path), src)
	for i := range lines {
		lines[i] = recipes.Scale(lines[i], own, servings)
		lines[i].From = []string{title}
	}
	return shoppingRecipe{title, lines}, true
}

// readRecipePage reads a markdown file of at most 1 MB.
func readRecipePage(path string) ([]byte, error) {
	fi, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, errors.New("no such file")
	case err != nil:
		return nil, errors.New("cannot be read")
	case !fi.Mode().IsRegular():
		return nil, errors.New("not a file")
	case fi.Size() > plugins.MaxReadFile:
		return nil, errors.New("larger than 1 MB")
	}
	return os.ReadFile(path)
}

// folderRoot is the folder dir belongs to: the nearest above with a .zenmd.yml or .git, else dir.
func folderRoot(dir string) string {
	for d := dir; ; d = filepath.Dir(d) {
		for _, mark := range []string{".zenmd.yml", ".git"} {
			if _, err := os.Stat(filepath.Join(d, mark)); err == nil {
				return d
			}
		}
		if filepath.Dir(d) == d {
			return dir
		}
	}
}
