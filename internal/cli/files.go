package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/engine/readerfiles"
)

const filesUsage = `Usage: zenmd files [folder] [--step 1|2|3] [--json]

Print the files a reader needs of a folder (the current folder by default), one
per line, in the order Zenmark for iPad copies them:

  1  pages, the data their blocks read and .zenmd.yml
  2  the other files pages refer to
  3  pictures and documents

Code, CAD files and builds are left out unless a page refers to them, and so are
dot folders, node_modules, vendor, exports and what export.exclude matches.

  --step 1|2|3  print one step
  --json        print {"pages": [], "referenced": [], "pictures": [], "skipped": 0}
`

// runFiles is `zenmd files [folder] [--step 1|2|3] [--json]`.
func runFiles(args []string, cwd string, stdout, stderr io.Writer) int {
	var asJSON bool
	var paths []string
	step := 0
	for k := 0; k < len(args); k++ {
		arg := args[k]
		switch {
		case arg == "-h" || arg == "--help":
			fmt.Fprint(stdout, filesUsage)
			return 0
		case arg == "--json":
			asJSON = true
		case arg == "--step" || strings.HasPrefix(arg, "--step="):
			v, has := strings.CutPrefix(arg, "--step=")
			if !has && k+1 < len(args) {
				k++
				v = args[k]
			}
			switch v {
			case "1", "2", "3":
				step = int(v[0] - '0')
			default:
				return fail(stderr, usageError("--step takes 1, 2 or 3"))
			}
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
		return fail(stderr, errors.New(paths0(paths)+": files takes a folder, not a file"))
	}

	cfg := loadConfig(dir)
	printNotices(stderr, cfg)
	var exclude []string
	if b, _, err := cfg.Build(); err != nil {
		fmt.Fprintln(stderr, err)
	} else {
		exclude = b.Exclude
	}
	l, err := readerfiles.Needed(os.DirFS(dir), exclude, readerfiles.WithConfig(cfg),
		readerfiles.WithPlugins(builtins.Plugins()), readerfiles.WithDialects(builtins.Dialects()))
	if err != nil {
		return fail(stderr, err)
	}
	for _, w := range l.Warnings {
		fmt.Fprintln(stderr, w)
	}
	if step != 0 {
		for i, list := range []*[]string{&l.Pages, &l.Referenced, &l.Pictures} {
			if i+1 != step {
				*list = []string{}
			}
		}
	}
	if asJSON {
		return printJSON(stdout, l)
	}
	for _, p := range slices.Concat(l.Pages, l.Referenced, l.Pictures) {
		fmt.Fprintln(stdout, p)
	}
	return 0
}
