package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/zenmark-org/zenmd/engine/agents"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/session"
)

// runPlugins is `zenmd plugins [folder] [--json]`: the plugins a folder renders with (built-ins, then the folder's
// and the user's), grouped by category, the CLI twin of Settings › Plugins. Text is a heading per category and one
// line per plugin (id, on or off for this folder, source, description); --json prints the same list with `category`
// on each plugin. There is no config key: a category is the plugin's own fact. A folder that cannot be opened exits
// 1, an unknown option 2.
//
// `zenmd plugins guide [folder] [--page f.md]` prints the syntax guide the agent features send with an edit or an insert
// (ui/selection-menu, behaviour 75): for each plugin switched on for the folder, or for that page with its own frontmatter,
// its blocks, its summary and its first example, the page's own blocks first.
func runPlugins(args []string, cwd string, stdout, stderr io.Writer) int {
	asJSON := false
	var paths []string
	page, havePage := "", false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--page" || strings.HasPrefix(arg, "--page="):
			v, ok := strings.CutPrefix(arg, "--page=")
			if !ok {
				if i+1 >= len(args) {
					return fail(stderr, usageError("--page needs the path of a markdown file"))
				}
				i++
				v = args[i]
			}
			if v == "" {
				return fail(stderr, usageError("--page needs the path of a markdown file"))
			}
			page, havePage = v, true
		case arg == "-h" || arg == "--help":
			fmt.Fprint(stdout, usage)
			return 0
		case arg == "--json":
			asJSON = true
		case strings.HasPrefix(arg, "-") && arg != "-":
			return fail(stderr, usageError("unknown option "+arg))
		default:
			paths = append(paths, arg)
		}
	}
	guide := len(paths) > 0 && paths[0] == "guide"
	if guide {
		paths = paths[1:]
	}
	if havePage && !guide {
		return fail(stderr, usageError("--page goes with zenmd plugins guide"))
	}
	if guide && asJSON {
		return fail(stderr, usageError("zenmd plugins guide has no --json"))
	}
	if len(paths) > 1 {
		return fail(stderr, usageError("more than one folder given"))
	}
	dir := cwd
	pageAbs, src := "", ""
	if havePage {
		pageAbs = page
		if !filepath.IsAbs(pageAbs) {
			pageAbs = filepath.Join(cwd, pageAbs)
		}
		pageAbs = filepath.Clean(pageAbs)
		b, err := os.ReadFile(pageAbs)
		if err != nil || !isMarkdown(pageAbs) {
			return fail(stderr, fmt.Errorf("could not read the page %s", filepath.Base(pageAbs)))
		}
		src = string(b)
		if len(paths) == 0 { // the page's own folder
			dir, _ = findRoot(filepath.Dir(pageAbs))
		}
	}
	if len(paths) == 1 {
		dir = paths[0]
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(cwd, dir)
		}
	}
	dir = filepath.Clean(dir)
	switch fi, err := os.Stat(dir); {
	case err != nil:
		return fail(stderr, errors.New(paths0(paths)+": no such folder"))
	case !fi.IsDir():
		return fail(stderr, errors.New(paths0(paths)+": plugins takes a folder, not a file"))
	}

	printNotices(stderr, loadConfig(dir))
	globalPath, _ := config.GlobalPath()
	s := session.New(session.Options{GlobalPath: globalPath, Version: Version})
	defer s.Close()
	if err := s.Open(dir); err != nil {
		return fail(stderr, err)
	}
	if guide {
		rel := ""
		if havePage {
			r, err := filepath.Rel(dir, pageAbs)
			if err != nil || strings.HasPrefix(r, "..") {
				return fail(stderr, fmt.Errorf("the page %s is not in the folder", filepath.Base(pageAbs)))
			}
			rel = filepath.ToSlash(r)
		}
		g := agents.Guide(s.AssistPlugins(rel, src), "", src)
		if g == "" {
			fmt.Fprintln(stderr, "zenmd: no plugin is switched on that adds a block")
			return 0
		}
		fmt.Fprint(stdout, g)
		return 0
	}
	list := s.Plugins() // already by category, then id
	if asJSON {
		return printJSON(stdout, list)
	}
	label := ""
	for _, p := range list {
		if p.CategoryLabel != label {
			if label != "" {
				fmt.Fprintln(stdout)
			}
			label = p.CategoryLabel
			fmt.Fprintln(stdout, label)
		}
		source := map[string]string{"builtin": "built-in"}[p.Source]
		if source == "" {
			source = p.Source
		}
		fmt.Fprintf(stdout, "  %-12s %-9s %-9s %s\n", p.ID, p.Status, source, p.Description)
	}
	return 0
}
