package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/search"
	"github.com/zenmark-org/zenmd/engine/session"
)

const searchUsage = `Usage: zenmd search <text> [folder] [--case] [--word] [--hidden] [--json]

Find text in the pages of a folder (the current folder by default), the same search as the app's
Search in Folder. The text is plain, never a pattern; it ignores case and accents.

  --case      match letter case
  --word      match whole words only
  --hidden    also search pages hidden from the sidebar (nav.hidden)
  --json      print the result as JSON
  --          the text follows, even if it starts with -

Prints one line per match, <page>:<line>:<column>: <text>, then a count. Exit code 0 with matches, 1 with
none and 2 for a wrong request, like grep.
`

// runSearch is `zenmd search <text> [folder] [--case] [--word] [--hidden] [--json]`. Search options belong to
// one search, not to a folder, so there are no config keys. Matches go to stdout, one per line, so another
// program can read them; they are cut to 200 characters around the match.
func runSearch(args []string, cwd string, stdout, stderr io.Writer) int {
	var o session.SearchOptions
	var asJSON, onlyArgs bool
	var pos []string
	for _, arg := range args {
		switch {
		case onlyArgs:
			pos = append(pos, arg)
		case arg == "--":
			onlyArgs = true
		case arg == "-h" || arg == "--help":
			fmt.Fprint(stdout, searchUsage)
			return 0
		case arg == "--case":
			o.Case = true
		case arg == "--word":
			o.Word = true
		case arg == "--hidden":
			o.Hidden = true
		case arg == "--json":
			asJSON = true
		case strings.HasPrefix(arg, "-") && arg != "-":
			return fail(stderr, usageError("unknown option "+arg))
		default:
			pos = append(pos, arg)
		}
	}
	switch {
	case len(pos) == 0:
		return fail(stderr, usageError("search needs the text to find"))
	case len(pos) > 2:
		return fail(stderr, usageError("more than one folder given"))
	case strings.TrimSpace(pos[0]) == "":
		return fail(stderr, usageError("the text to find is empty"))
	case utf8.RuneCountInString(pos[0]) > search.MaxQuery:
		return fail(stderr, usageError("the text to find is longer than 200 characters"))
	}
	query := pos[0]
	var paths []string
	if len(pos) == 2 {
		paths = pos[1:]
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
		return fail(stderr, errors.New(paths0(paths)+": search takes a folder, not a file"))
	}

	printNotices(stderr, loadConfig(dir))
	globalPath, _ := config.GlobalPath()
	s := session.New(session.Options{GlobalPath: globalPath, Version: Version})
	defer s.Close()
	if err := s.Open(dir); err != nil {
		return fail(stderr, err)
	}
	res, err := s.Search(context.Background(), query, o)
	if err != nil {
		return fail(stderr, err)
	}
	if asJSON {
		printJSON(stdout, res)
	} else {
		for _, p := range res.Pages {
			for _, m := range p.Matches {
				fmt.Fprintf(stdout, "%s:%d:%d: %s\n", p.Path, m.Line, m.Col, strings.TrimSpace(m.Text))
			}
		}
		line := fmt.Sprintf("%s in %s", count(res.Total, "match", "matches"), count(len(res.Pages), "page", "pages"))
		if res.Truncated {
			line += " (more not shown: refine the search)"
		}
		fmt.Fprintln(stdout, line)
		if res.Skipped > 0 {
			fmt.Fprintf(stderr, "%s over 1 MB not searched\n", count(res.Skipped, "page", "pages"))
		}
	}
	if res.Total == 0 {
		return 1
	}
	return 0
}
