package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/session"
	"github.com/zenmark-org/zenmd/engine/sitetemplates"
)

// runNew is `zenmd new page <path> [--template id] [--title text] [--set key=value]`: it writes a
// new page into the folder (the project folder above the working folder), from a page template: the
// one named, else the one the folder's path rules give the path (not for an index.md or README.md).
// The path is relative to the working folder; .md is added, a dot followed only by digits is part
// of the name (v0.2.0). It prints the page's path in the folder and never replaces a file.
// Exit codes: 0 done, 1 refused (outside the folder, the file exists, a bad field), 2 a wrong request
// (including a page template that does not exist).
func runNew(args []string, cwd string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "page" {
		if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
			fmt.Fprint(stdout, usage)
			return 0
		}
		return fail(stderr, usageError("zenmd new what? try: zenmd new page <path>"))
	}
	var paths []string
	o := sitetemplates.NewPageOptions{Sets: map[string]string{}}
	var perr error
	for i := 1; i < len(args) && perr == nil; i++ {
		arg := args[i]
		name, val, hasVal := arg, "", false
		if strings.HasPrefix(arg, "--") {
			name, val, hasVal = strings.Cut(arg, "=")
		}
		value := func() string {
			switch {
			case hasVal && val != "":
				return val
			case !hasVal && i+1 < len(args) && args[i+1] != "":
				i++
				return args[i]
			}
			perr = usageError(name + " needs a value")
			return ""
		}
		switch {
		case arg == "-h" || arg == "--help":
			fmt.Fprint(stdout, usage)
			return 0
		case name == "--template":
			o.Template = value()
		case name == "--title":
			o.Title = value()
		case name == "--set":
			kv := value()
			k, v, ok := strings.Cut(kv, "=")
			if perr == nil && (!ok || k == "") {
				perr = usageError("--set needs key=value, not " + kv)
			}
			o.Sets[k] = v
		case strings.HasPrefix(arg, "-") && arg != "-":
			perr = usageError("unknown option " + arg)
		default:
			paths = append(paths, arg)
		}
	}
	switch {
	case perr != nil:
		return fail(stderr, perr)
	case len(paths) == 0:
		return fail(stderr, usageError("zenmd new page needs the page's path, for example: zenmd new page guides/deploy"))
	case len(paths) > 1:
		return fail(stderr, usageError("zenmd new page takes one path, not "+fmt.Sprint(len(paths))))
	}

	folder := root(cwd)
	if rel, err := filepath.Rel(folder, cwd); err == nil && rel != "." {
		paths[0] = path.Join(filepath.ToSlash(rel), strings.ReplaceAll(paths[0], `\`, "/"))
	}
	if fi, err := os.Stat(folder); err != nil || !fi.IsDir() {
		return fail(stderr, errors.New("there is no folder to write the page in"))
	}
	o.Folder, o.Path = folder, paths[0]
	globalPath, _ := config.GlobalPath()
	rel, err := session.NewPageIn(globalPath, o)
	switch {
	case errors.Is(err, sitetemplates.ErrNoTemplate):
		return fail(stderr, usageError(err.Error()+"; zenmd templates list shows them"))
	case err != nil:
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, rel)
	return 0
}
