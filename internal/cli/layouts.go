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

// runLayouts is `zenmd layouts [folder] [--json]`: the layouts a folder can use (built-ins, then the folder's and
// the user's), grouped by category, the CLI twin of Settings › Layouts. Text is a heading per category and one line
// per layout (id, status, source, description); --json prints the same list with `category` and `categoryLabel` on
// each layout. There is no config key: a category is the layout's own fact. A folder that cannot be opened exits 1,
// an unknown option 2.
func runLayouts(args []string, cwd string, stdout, stderr io.Writer) int {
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
		return fail(stderr, errors.New(paths0(paths)+": layouts takes a folder, not a file"))
	}

	printNotices(stderr, loadConfig(dir))
	globalPath, _ := config.GlobalPath()
	s := session.New(session.Options{GlobalPath: globalPath, Version: Version})
	defer s.Close()
	if err := s.Open(dir); err != nil {
		return fail(stderr, err)
	}
	list := s.Layouts() // already by category, then id
	if asJSON {
		return printJSON(stdout, list)
	}
	label := ""
	for _, l := range list {
		if l.CategoryLabel != label {
			if label != "" {
				fmt.Fprintln(stdout)
			}
			label = l.CategoryLabel
			fmt.Fprintln(stdout, label)
		}
		source := map[string]string{"builtin": "built-in"}[l.Source]
		if source == "" {
			source = l.Source
		}
		text := l.Description
		if l.Problem != "" {
			if text != "" {
				text += " "
			}
			text += "(" + l.Problem + ")"
		}
		fmt.Fprintf(stdout, "  %-15s %-9s %-9s %s\n", l.ID, l.Status, source, text)
	}
	return 0
}
