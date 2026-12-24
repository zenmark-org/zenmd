package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/lint"
	"github.com/zenmark-org/zenmd/engine/spelling"
)

// valeTrial is the trial run of an install, nil on a machine without Vale; installLanguage downloads an offered
// language. Tests replace both.
var (
	valeTrial = func() spelling.Try {
		p, err := lint.Find()
		if err != nil {
			return nil
		}
		return lint.New(p).Try
	}
	installLanguage = func(ctx context.Context, s spelling.Store, id string, try spelling.Try) (spelling.Language, error) {
		return s.Install(ctx, id, try)
	}
)

type spellingCmd struct {
	store          spelling.Store
	global, rootin string // config.yml and the folder we run in
	stdout, stderr io.Writer
}

// runSpelling is `zenmd spelling list [--json]`, `install <id>`, `add <file> [--name N] [--id x]`, `remove <id>` and
// `use <id>… [--folder]` (engine/spelling-languages). The languages are files in spelling/ beside config.yml; which
// are on is spelling.languages in config.yml or the folder's .zenmd.yml.
func runSpelling(args []string, cwd string, stdout, stderr io.Writer) int {
	var rest []string
	values := map[string]string{}
	given := map[string]bool{}
	for i := 0; i < len(args); i++ {
		name, val, hasVal := strings.Cut(args[i], "=")
		switch {
		case args[i] == "-h" || args[i] == "--help":
			fmt.Fprint(stdout, usage)
			return 0
		case args[i] == "--json" || args[i] == "--folder":
			given[args[i]] = true
		case name == "--name" || name == "--id":
			if !hasVal && i+1 < len(args) {
				i++
				val = args[i]
			}
			if val == "" {
				return fail(stderr, usageError(name+" needs a value"))
			}
			values[name], given[name] = val, true
		case strings.HasPrefix(args[i], "-") && args[i] != "-":
			return fail(stderr, usageError("unknown option "+args[i]))
		default:
			rest = append(rest, args[i])
		}
	}
	if len(rest) == 0 {
		return fail(stderr, usageError("zenmd spelling what? try: zenmd spelling list, install ro, add <file>, remove <id> or use <id>…"))
	}
	cmd, rest := rest[0], rest[1:]
	takes := map[string]struct {
		options  []string
		min, max int
		needs    string
	}{
		"list":    {[]string{"--json"}, 0, 0, "takes nothing else"},
		"install": {nil, 1, 1, "needs one language, for example: zenmd spelling install ro"},
		"add":     {[]string{"--name", "--id"}, 1, 1, "needs one file: a .dic with its .aff, or a .txt word list"},
		"remove":  {nil, 1, 1, "needs one language id"},
		"use":     {[]string{"--folder"}, 1, len(args), "needs the language ids, for example: zenmd spelling use en ro"},
	}
	want, ok := takes[cmd]
	if !ok {
		return fail(stderr, usageError("unknown spelling command "+cmd+" (list, install, add, remove and use)"))
	}
	for o := range given {
		if !slices.Contains(want.options, o) {
			return fail(stderr, usageError(o+" does not go with zenmd spelling "+cmd))
		}
	}
	if len(rest) < want.min || len(rest) > want.max {
		return fail(stderr, usageError("zenmd spelling "+cmd+" "+want.needs))
	}

	gp, err := config.GlobalPath()
	if err != nil {
		return fail(stderr, err)
	}
	spelling.Version = Version
	c := spellingCmd{store: spelling.StoreFor(gp), global: gp, rootin: root(cwd), stdout: stdout, stderr: stderr}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt) // Ctrl-C leaves nothing half installed
	defer stop()

	switch cmd {
	case "list":
		err = c.list(given["--json"])
	case "install":
		err = c.added(func(try spelling.Try) (spelling.Language, error) {
			return installLanguage(ctx, c.store, strings.ToLower(rest[0]), try)
		})
	case "add":
		path := rest[0]
		if !filepath.IsAbs(path) {
			path = filepath.Join(cwd, path)
		}
		err = c.added(func(try spelling.Try) (spelling.Language, error) {
			return c.store.Add(ctx, path, values["--id"], values["--name"], try)
		})
	case "remove":
		err = c.remove(strings.ToLower(rest[0]))
	case "use":
		err = c.use(rest, given["--folder"])
	}
	if errors.Is(err, context.Canceled) {
		err = errors.New("stopped; nothing was changed")
	}
	if err != nil {
		return fail(stderr, err)
	}
	return 0
}

// on is the languages that are on in the folder.
func (c spellingCmd) on() []string {
	cfg := config.Load(c.global, c.rootin)
	for _, w := range cfg.Warnings() {
		fmt.Fprintln(c.stderr, "zenmd: "+w)
	}
	return cfg.SpellingLanguages(nil)
}

func (c spellingCmd) list(asJSON bool) error {
	list, err := c.store.List()
	if err != nil {
		return err
	}
	on := c.on()
	for _, id := range on { // named, but not installed and not offered
		if !slices.ContainsFunc(list, func(l spelling.Language) bool { return l.ID == id }) {
			list = append(list, spelling.Language{ID: id, Name: id})
		}
	}
	note := ""
	if lint.HasOwnConfig(c.rootin) {
		note = "This folder has its own .vale.ini, so these languages do not apply here."
	}
	if asJSON {
		type row struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			Version   string `json:"version"`
			Source    string `json:"source"`
			License   string `json:"license"`
			Installed bool   `json:"installed"`
			WordList  bool   `json:"wordList"`
			On        bool   `json:"on"`
		}
		rows := make([]row, len(list))
		for i, l := range list {
			rows[i] = row{l.ID, l.Name, l.Version, l.Source, l.License, l.Installed, l.WordList, slices.Contains(on, l.ID)}
		}
		b, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		fmt.Fprintln(c.stdout, string(b))
		if note != "" {
			fmt.Fprintln(c.stderr, "zenmd: "+note)
		}
		return nil
	}
	for _, l := range list {
		state := "off"
		switch named := slices.Contains(on, l.ID); {
		case named && !l.Installed:
			state = "on, not installed"
		case named:
			state = "on"
		case !l.Installed:
			state = "not installed"
		}
		fmt.Fprintf(c.stdout, "%-12s  %-20s  %-26s  %s\n", l.ID, l.Name, about(l), state)
	}
	if note != "" {
		fmt.Fprintln(c.stdout, note)
	}
	return nil
}

// about is the source and licence of a language.
func about(l spelling.Language) string {
	s := strings.TrimSpace(l.Source + " " + l.Version)
	if l.License != "" {
		s += ", " + l.License
	}
	return s
}

// added installs or adds a language and turns it on for all folders.
func (c spellingCmd) added(add func(spelling.Try) (spelling.Language, error)) error {
	try := valeTrial()
	l, err := add(try)
	if err != nil {
		return err
	}
	fmt.Fprintf(c.stdout, "Installed %s (%s).\n", l.Name, about(l))
	if try == nil {
		fmt.Fprintln(c.stdout, "Vale was not found, so the files were not tried.")
	}
	err = c.edit(c.global, func(ids []string, set bool) ([]string, bool) {
		if !set {
			ids = []string{spelling.English}
		}
		if slices.Contains(ids, l.ID) {
			return nil, false
		}
		return append(ids, l.ID), true
	})
	if err != nil {
		return fmt.Errorf("%s is installed, but could not be turned on: %w", l.Name, err)
	}
	fmt.Fprintf(c.stdout, "%s is on for all folders.\n", l.Name)
	c.folderNote(l.ID)
	return nil
}

// folderNote says when the folder we are in chooses its own languages, without id.
func (c spellingCmd) folderNote(id string) {
	path, _, _ := config.WorkspaceConfigPath(c.rootin)
	src, err := readSettings(path)
	if err != nil {
		return
	}
	if ids, ok := config.SpellingLanguagesIn(src); ok && !slices.Contains(ids, id) {
		fmt.Fprintf(c.stdout, "This folder chooses its own languages in %s, and %s is not one of them.\n", filepath.Base(path), id)
	}
}

// edit changes spelling.languages of one settings file. change gets the file's list and whether it has one, and says
// the new one (nil takes the key out) and whether to write.
func (c spellingCmd) edit(path string, change func(ids []string, set bool) ([]string, bool)) error {
	unlock, err := c.store.Lock() // two installs at once must both be turned on
	if err != nil {
		return err
	}
	defer unlock()
	src, err := readSettings(path)
	if err != nil {
		return err
	}
	ids, changed := change(config.SpellingLanguagesIn(src))
	if !changed {
		return nil
	}
	out, err := config.SetSpellingLanguages(src, ids)
	if err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	if string(out) == string(src) {
		return nil
	}
	if err := config.WriteAtomic(path, out, 0o644); err != nil {
		return fmt.Errorf("could not save %s: %v", filepath.Base(path), errors.Unwrap(err))
	}
	return nil
}

// remove deletes a language and takes it out of config.yml.
func (c spellingCmd) remove(id string) error {
	l, installed := c.store.Installed(id)
	src, err := readSettings(c.global)
	if err != nil {
		return err
	}
	ids, _ := config.SpellingLanguagesIn(src)
	named := id != spelling.English && slices.Contains(ids, id)
	if installed || !named { // a name left in config.yml with no files can be taken out too
		if err := c.store.Remove(id); err != nil {
			return err
		}
	}
	err = c.edit(c.global, func(ids []string, set bool) ([]string, bool) {
		if !set || !slices.Contains(ids, id) {
			return nil, false
		}
		ids = slices.DeleteFunc(ids, func(x string) bool { return x == id })
		if len(ids) == 0 {
			return nil, true // back to the default, English
		}
		return ids, true
	})
	if err != nil {
		return fmt.Errorf("%s is removed, but config.yml still names it: %w", id, err)
	}
	if installed {
		fmt.Fprintf(c.stdout, "Removed %s.\n", l.Name)
	} else {
		fmt.Fprintf(c.stdout, "Took %s out of config.yml; it was not installed.\n", id)
	}
	return nil
}

// use sets the languages that are on, for all folders or for this one.
func (c spellingCmd) use(args []string, folder bool) error {
	var ids []string
	for _, a := range args {
		id := spelling.NormalizeID(a)
		if _, ok := c.store.Installed(id); !ok {
			how := "add its files with zenmd spelling add"
			if slices.ContainsFunc(spelling.Offered(), func(l spelling.Language) bool { return l.ID == id }) {
				how = "install it with zenmd spelling install " + id
			}
			return fmt.Errorf("%s is not installed; %s", a, how)
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	path, err := dictionaryFile(c.rootin, !folder)
	if err != nil {
		return err
	}
	if err := c.edit(path, func([]string, bool) ([]string, bool) { return ids, true }); err != nil {
		return err
	}
	where := "all folders"
	if folder {
		where = "this folder"
	}
	fmt.Fprintf(c.stdout, "Spelling in %s is checked in %s.\n", where, strings.Join(ids, ", "))
	if lint.HasOwnConfig(c.rootin) && folder {
		fmt.Fprintln(c.stdout, "This folder has its own .vale.ini, so these languages do not apply here.")
	}
	return nil
}
