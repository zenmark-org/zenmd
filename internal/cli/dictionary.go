package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/zenmark-org/zenmd/engine/config"
)

// runDictionary is `zenmd dictionary add <word>… [--global]`, `remove <word>… [--global]` and
// `list [--global] [--json]` (ui/selection-menu). The words are the dictionary: key of the folder's .zenmd.yml, or with
// --global of config.yml; spelling alerts on them are dropped. Only that key is written: comments, the other keys and
// their order stay, and a file that is not valid YAML is left as it is. It does the same as the app's menu.
func runDictionary(args []string, cwd string, stdout, stderr io.Writer) int {
	var rest []string
	global, asJSON := false, false
	for _, arg := range args {
		switch {
		case arg == "-h" || arg == "--help":
			fmt.Fprint(stdout, usage)
			return 0
		case arg == "--global":
			global = true
		case arg == "--json":
			asJSON = true
		case strings.HasPrefix(arg, "-") && arg != "-":
			return fail(stderr, usageError("unknown option "+arg))
		default:
			rest = append(rest, arg)
		}
	}
	if len(rest) == 0 {
		return fail(stderr, usageError("zenmd dictionary what? try: zenmd dictionary add <word>, remove <word> or list"))
	}
	cmd, words := rest[0], rest[1:]
	switch cmd {
	case "add", "remove":
		if len(words) == 0 {
			return fail(stderr, usageError("zenmd dictionary "+cmd+" needs at least one word"))
		}
		if asJSON {
			return fail(stderr, usageError("--json goes with zenmd dictionary list"))
		}
		for _, w := range words {
			if strings.TrimSpace(w) == "" || strings.ContainsAny(w, " \t\r\n") {
				return fail(stderr, usageError("a word of the dictionary is one piece of text with no spaces"))
			}
		}
	case "list":
		if len(words) > 0 {
			return fail(stderr, usageError("zenmd dictionary list takes no words"))
		}
	default:
		return fail(stderr, usageError("unknown dictionary command "+cmd+" (add, remove and list)"))
	}

	rootDir := root(cwd)
	if cmd == "list" {
		var list []string
		if global {
			gp, err := config.GlobalPath()
			if err != nil {
				return fail(stderr, err)
			}
			src, err := readSettings(gp)
			if err != nil {
				return fail(stderr, err)
			}
			if list, err = config.DictionaryWords(src); err != nil {
				return fail(stderr, fmt.Errorf("%s: %w", gp, err))
			}
			list = config.SortedWords(list)
		} else {
			gp, _ := config.GlobalPath()
			c := config.Load(gp, rootDir)
			for _, w := range c.Warnings() {
				fmt.Fprintln(stderr, "zenmd: "+w)
			}
			list = c.Dictionary()
		}
		if asJSON {
			if list == nil {
				list = []string{}
			}
			b, _ := json.Marshal(list)
			fmt.Fprintln(stdout, string(b))
			return 0
		}
		for _, w := range list {
			fmt.Fprintln(stdout, w)
		}
		return 0
	}

	path, err := dictionaryFile(rootDir, global)
	if err != nil {
		return fail(stderr, err)
	}
	src, err := readSettings(path)
	if err != nil {
		return fail(stderr, err)
	}
	var out []byte
	if cmd == "add" {
		out, err = config.AddWords(src, words)
	} else {
		have, derr := config.DictionaryWords(src)
		if derr != nil {
			return fail(stderr, fmt.Errorf("%s: %w", filepath.Base(path), derr))
		}
		if missing := missingWords(have, words); len(missing) > 0 {
			return fail(stderr, fmt.Errorf("not in the dictionary: %s", strings.Join(missing, ", ")))
		}
		out, err = config.RemoveWords(src, words)
	}
	if err != nil {
		return fail(stderr, fmt.Errorf("%s: %w", filepath.Base(path), err))
	}
	if string(out) == string(src) {
		return 0 // the words were there already
	}
	if err := config.WriteAtomic(path, out, 0o644); err != nil {
		return fail(stderr, fmt.Errorf("could not save %s: %v", filepath.Base(path), errors.Unwrap(err)))
	}
	return 0
}

// dictionaryFile is the settings file the words go to: config.yml, or the folder's .zenmd.yml (the old name is moved first).
func dictionaryFile(rootDir string, global bool) (string, error) {
	if global {
		return config.GlobalPath()
	}
	if err := config.MoveLegacy(rootDir); err != nil {
		return "", err
	}
	return filepath.Join(rootDir, config.WorkspaceFile), nil
}

// readSettings is a settings file's text; a missing file is empty.
func readSettings(path string) ([]byte, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

func missingWords(have, want []string) []string {
	var out []string
	for _, w := range want {
		found := false
		for _, h := range have {
			if config.SameWord(h, w) {
				found = true
			}
		}
		if !found {
			out = append(out, w)
		}
	}
	return out
}
