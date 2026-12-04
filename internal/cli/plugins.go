package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/session"
)

// runPlugins is `zenmd plugins [folder] [--json]`: the plugins a folder renders with (built-ins, then the folder's
// and the user's), grouped by category, the CLI twin of Settings › Plugins. Text is a heading per category and one
// line per plugin (id, on or off for this folder, source, description); --json prints the same list with `category`
// on each plugin. There is no config key: a category is the plugin's own fact. A folder that cannot be opened exits
// 1, an unknown option 2.
func runPlugins(args []string, cwd string, stdout, stderr io.Writer) int {
	asJSON := false
	var paths []string
	for _, arg := range args {
		switch {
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
	if len(paths) > 1 {
		return fail(stderr, usageError("more than one folder given"))
	}
	dir := cwd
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
