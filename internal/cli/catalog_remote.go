package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/engine/catalog"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/sitetemplates"
	"github.com/zenmark-org/zenmd/internal/atomicfile"
)

// The commands of zenmd catalog that look at catalogs (specs/engine/template-catalog, phase 2). They ask the network
// only when you ask: check, install and update fetch the catalogs first; list, search, show and diff read what the last
// check cached (<user cache dir>/zen/catalog/<source>/).

var (
	// catalogClient is what the requests go through; nil is a plain client. Tests put an httptest client here.
	catalogClient *http.Client
	// catalogCacheDir overrides <user cache dir>/zen/catalog; tests set it, so the real cache is never touched.
	catalogCacheDir string
)

// CatalogBuild says which layouts and plugins this build has, which a pack's requires are checked against. The default is
// every built-in one; an assembly with fewer sets its own.
var CatalogBuild = func() (layouts, plugins []string) {
	for _, l := range builtins.Layouts(Version).All() {
		layouts = append(layouts, l.Manifest().ID)
	}
	for _, m := range builtins.Plugins().All() {
		plugins = append(plugins, m.ID)
	}
	return layouts, plugins
}

func catalogCache() string {
	if catalogCacheDir != "" {
		return catalogCacheDir
	}
	if c, err := os.UserCacheDir(); err == nil && c != "" {
		return filepath.Join(c, "zen", "catalog")
	}
	return ""
}

var catalogIDRE = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}(@[^@/\\]*)?$`)

// isCatalogID reports whether an install argument is a template id (techdocs, techdocs@2.4.0) and not a path.
func isCatalogID(arg string) bool { return catalogIDRE.MatchString(arg) }

// catalogState is what the fetching commands work from.
type catalogState struct {
	env     catalog.Env
	sources []catalog.Source
	idx     map[string]*catalog.Index
	errs    []error
	cfg     config.CatalogSettings
}

// loadCatalog reads config.yml's sources and either fetches them (refresh) or reads the cache.
func loadCatalog(ctx context.Context, stderr io.Writer, refresh bool) (*catalogState, error) {
	env, err := catalogEnv(stderr)
	if err != nil {
		return nil, err
	}
	gp, err := config.GlobalPath()
	if err != nil {
		return nil, err
	}
	c := config.Load(gp, "")
	for _, w := range c.Warnings() {
		if strings.Contains(w, "catalog") {
			fmt.Fprintf(stderr, "zenmd: %s\n", w)
		}
	}
	st := &catalogState{env: env, cfg: c.Catalog()}
	var problems []string
	st.sources, problems = catalog.SourcesFromConfig(st.cfg)
	for _, p := range problems {
		fmt.Fprintf(stderr, "zenmd: catalog source %s\n", p)
	}
	if refresh {
		st.idx, st.errs = catalog.Check(ctx, env, st.sources)
	} else {
		st.idx, st.errs = catalog.LoadCached(env, st.sources)
	}
	for _, e := range st.errs {
		fmt.Fprintf(stderr, "zenmd: %v\n", e)
	}
	return st, nil
}

// needCatalog is the error when there is no catalog to work from.
func (st *catalogState) needCatalog(refreshed bool) error {
	if len(st.idx) > 0 {
		return nil
	}
	if refreshed {
		return errors.New("no catalog could be fetched, and none is cached")
	}
	return errors.New("no catalog has been fetched yet: run zenmd catalog check")
}

func (st *catalogState) plan() ([]catalog.Item, error) { return catalog.Plan(st.env, st.idx) }

func stateText(it catalog.Item) string {
	var s string
	switch it.State {
	case catalog.StateUpToDate:
		s = "up to date"
	case catalog.StateNeeds:
		s = "needs " + it.Needs
	case catalog.StateEdited:
		s = "edited"
		if it.Pack != nil && it.Newest != "" && it.Newest != it.Installed {
			s = "edited, update waiting"
		}
	default:
		s = string(it.State)
	}
	if it.Unsigned {
		s += ", unsigned"
	}
	return s
}

func outdated(it catalog.Item) bool {
	return (it.State == catalog.StateUpdate || it.State == catalog.StateEdited) && it.Pack != nil && it.Installed != "" && it.Newest != "" && it.Newest != it.Installed && it.Pack.Version == it.Newest
}

func catalogList(args []string, stdout, stderr io.Writer) error {
	f, err := parseCatalogFlags(args, nil, []string{"--installed", "--json", "--available", "--outdated"})
	if err != nil {
		return err
	}
	n := 0
	for _, s := range []string{"--installed", "--available", "--outdated"} {
		if f.switches[s] {
			n++
		}
	}
	switch {
	case len(f.rest) > 0:
		return usageError("zenmd catalog list takes no names")
	case n > 1:
		return usageError("zenmd catalog list takes one of --installed, --available and --outdated")
	}
	var items []catalog.Item
	if f.switches["--installed"] { // what is on this Mac; no catalog needed
		env, err := catalogEnv(io.Discard)
		if err != nil {
			return err
		}
		if items, err = catalog.Installed(env); err != nil {
			return err
		}
		for i := range items {
			items[i].Source = sourceName(items[i].Source)
		}
	} else {
		st, err := loadCatalog(context.Background(), stderr, false)
		if err != nil {
			return err
		}
		if f.switches["--available"] || f.switches["--outdated"] {
			if err := st.needCatalog(false); err != nil {
				return err
			}
		} else if len(st.idx) == 0 {
			fmt.Fprintln(stderr, "zenmd: no catalog has been fetched yet (zenmd catalog check), so only what is installed is listed")
		}
		all, err := st.plan()
		if err != nil {
			return err
		}
		for _, it := range all {
			switch {
			case f.switches["--available"] && it.State != catalog.StateAvailable && it.State != catalog.StateNeeds && it.State != catalog.StateDeleted:
			case f.switches["--outdated"] && !outdated(it):
			default:
				if it.Source == "" {
					it.Source = sourceName(it.Source)
				}
				items = append(items, it)
			}
		}
	}
	if f.switches["--json"] {
		type row struct {
			ID        string `json:"id"`
			Kind      string `json:"kind"`
			Installed string `json:"installed"`
			Newest    string `json:"newest,omitempty"`
			Source    string `json:"source"`
			State     string `json:"state"`
			Needs     string `json:"needs,omitempty"`
			Unsigned  bool   `json:"unsigned,omitempty"`
		}
		rows := []row{}
		for _, it := range items {
			rows = append(rows, row{it.ID, it.Kind, it.Installed, it.Newest, it.Source, string(it.State), it.Needs, it.Unsigned})
		}
		b, _ := json.MarshalIndent(rows, "", "  ")
		fmt.Fprintln(stdout, string(b))
		return nil
	}
	if len(items) == 0 {
		switch {
		case f.switches["--installed"]:
			fmt.Fprintln(stdout, "No templates installed from a catalog or built in.")
		case f.switches["--outdated"]:
			fmt.Fprintln(stdout, "Nothing is outdated.")
		default:
			fmt.Fprintln(stdout, "No templates.")
		}
		return nil
	}
	tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tKIND\tINSTALLED\tNEWEST\tSOURCE\tSTATE")
	for _, it := range items {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", it.ID, it.Kind, dash(it.Installed), dash(it.Newest), it.Source, stateText(it))
	}
	return tw.Flush()
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func catalogCheck(args []string, stdout, stderr io.Writer) (int, error) {
	f, err := parseCatalogFlags(args, nil, nil)
	if err != nil {
		return 0, err
	}
	if len(f.rest) > 0 {
		return 0, usageError("zenmd catalog check takes nothing else")
	}
	st, err := loadCatalog(context.Background(), stderr, true)
	if err != nil {
		return 0, err
	}
	if err := st.needCatalog(true); err != nil {
		return 0, err
	}
	for _, name := range sortedSources(st.idx) {
		ix := st.idx[name]
		fmt.Fprintf(stdout, "%s: %d packs, catalog from %s\n", name, len(ix.Packs), ix.Generated.Format("2006-01-02"))
	}
	items, err := st.plan()
	if err != nil {
		return 0, err
	}
	n := 0
	for _, it := range items {
		if outdated(it) {
			n++
			note := ""
			if it.State == catalog.StateEdited {
				note = " (you edited it; the new version would go to " + it.ID + ".new)"
			}
			fmt.Fprintf(stdout, "%s %s -> %s%s\n", it.ID, it.Installed, it.Newest, note)
		}
	}
	if n == 0 {
		fmt.Fprintln(stdout, "Nothing is outdated.")
		return 0, nil
	}
	fmt.Fprintf(stdout, "%d update(s) available: zenmd catalog update --all\n", n)
	return ExitUpdateAvailable, nil
}

func sortedSources(idx map[string]*catalog.Index) []string {
	var names []string
	for n := range idx {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func catalogSearch(args []string, stdout, stderr io.Writer) error {
	f, err := parseCatalogFlags(args, nil, nil)
	if err != nil {
		return err
	}
	if len(f.rest) == 0 {
		return usageError("zenmd catalog search needs words, for example: zenmd catalog search docs")
	}
	st, err := loadCatalog(context.Background(), stderr, false)
	if err != nil {
		return err
	}
	if err := st.needCatalog(false); err != nil {
		return err
	}
	items, err := st.plan()
	if err != nil {
		return err
	}
	words := strings.Fields(strings.ToLower(strings.Join(f.rest, " ")))
	tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	found := 0
	for _, it := range items {
		if it.Pack == nil {
			continue
		}
		hay := strings.ToLower(it.ID + " " + it.Pack.Name + " " + it.Pack.Description)
		ok := true
		for _, w := range words {
			ok = ok && strings.Contains(hay, w)
		}
		if !ok {
			continue
		}
		found++
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", it.ID, it.Kind, it.Pack.Version, it.Source, it.Pack.Name)
	}
	if found == 0 {
		fmt.Fprintln(stdout, "Nothing matches.")
		return nil
	}
	return tw.Flush()
}

func catalogShow(args []string, stdout, stderr io.Writer) error {
	f, err := parseCatalogFlags(args, nil, nil)
	if err != nil {
		return err
	}
	if len(f.rest) != 1 {
		return usageError("zenmd catalog show needs one id, for example: zenmd catalog show techdocs")
	}
	id := f.rest[0]
	st, err := loadCatalog(context.Background(), stderr, false)
	if err != nil {
		return err
	}
	items, err := st.plan()
	if err != nil {
		return err
	}
	shown := 0
	for _, it := range items {
		if it.ID != id {
			continue
		}
		if shown > 0 {
			fmt.Fprintln(stdout)
		}
		shown++
		fmt.Fprintf(stdout, "%s (%s)\n", it.ID, it.Kind)
		if p := it.Pack; p != nil {
			if p.Name != "" {
				fmt.Fprintf(stdout, "Name:        %s\n", p.Name)
			}
			if p.Description != "" {
				fmt.Fprintf(stdout, "Description: %s\n", p.Description)
			}
		}
		fmt.Fprintf(stdout, "Source:      %s\n", sourceName(it.Source))
		fmt.Fprintf(stdout, "Installed:   %s\n", dash(it.Installed))
		fmt.Fprintf(stdout, "Newest:      %s\n", dash(it.Newest))
		fmt.Fprintf(stdout, "State:       %s\n", stateText(it))
		if p := it.Pack; p != nil {
			r := p.Requires
			if r.Zen != "" {
				fmt.Fprintf(stdout, "Needs zen:   %s\n", r.Zen)
			}
			for _, l := range []struct {
				name string
				list []string
			}{{"Layouts", r.Layouts}, {"Plugins", r.Plugins}, {"Templates", r.Templates}} {
				if len(l.list) > 0 {
					fmt.Fprintf(stdout, "%-12s %s\n", l.name+":", strings.Join(l.list, ", "))
				}
			}
			if p.Changes != "" {
				fmt.Fprintf(stdout, "Changes:     %s\n", p.Changes)
			}
		}
		if it.Installed != "" {
			files := installedFiles(st.env, it)
			if len(files) > 0 {
				fmt.Fprintf(stdout, "Files:       %s\n", strings.Join(files, ", "))
			}
		}
	}
	if shown == 0 {
		return fmt.Errorf("no template %s, installed or in a cached catalog", id)
	}
	return nil
}

// installedFiles lists the files of the installed copy of an item.
func installedFiles(env catalog.Env, it catalog.Item) []string {
	if it.Kind == sitetemplates.KindPage {
		return []string{it.ID + ".yml"}
	}
	root := filepath.Join(sitetemplates.BlueprintsDir(env.TemplatesDir), it.ID)
	var out []string
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			rel, _ := filepath.Rel(root, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	sort.Strings(out)
	return out
}

func catalogInstallID(arg, source string, force bool, stdout, stderr io.Writer) error {
	id, version, _ := strings.Cut(arg, "@")
	if strings.Contains(arg, "@") && version == "" {
		return usageError("a version after @ is missing, for example: zenmd catalog install techdocs@2.4.0")
	}
	ctx := context.Background()
	st, err := loadCatalog(ctx, stderr, true)
	if err != nil {
		return err
	}
	if err := st.needCatalog(true); err != nil {
		return err
	}
	it, err := catalog.ItemFor(st.env, st.idx, id, version, source)
	if err != nil {
		return err
	}
	if it.Unsigned {
		fmt.Fprintf(stderr, "zenmd: %s comes from the unsigned source %s: its catalog is not checked by a signature\n", it.ID, it.Source)
	}
	res, err := catalog.Install(ctx, st.env, it, force)
	printResults(stdout, res)
	return err
}

func catalogUpdate(args []string, stdout, stderr io.Writer) error {
	f, err := parseCatalogFlags(args, nil, []string{"--all", "--dry-run"})
	if err != nil {
		return err
	}
	all := f.switches["--all"]
	switch {
	case all && len(f.rest) > 0:
		return usageError("zenmd catalog update takes template ids or --all, not both")
	case !all && len(f.rest) == 0:
		return usageError("zenmd catalog update needs template ids or --all, for example: zenmd catalog update --all")
	}
	ctx := context.Background()
	st, err := loadCatalog(ctx, stderr, true)
	if err != nil {
		return err
	}
	if err := st.needCatalog(true); err != nil {
		return err
	}
	items, err := st.plan()
	if err != nil {
		return err
	}
	if !all {
		var pick []catalog.Item
		for _, id := range f.rest {
			n := 0
			for _, it := range items {
				if it.ID == id && it.Installed != "" {
					pick = append(pick, it)
					n++
				}
			}
			if n == 0 {
				return fmt.Errorf("%s is not installed (zenmd catalog install %s brings it)", id, id)
			}
		}
		items = pick
	}
	res, err := catalog.Update(ctx, st.env, items, f.switches["--dry-run"])
	printResults(stdout, res)
	if len(res) == 0 && err == nil {
		fmt.Fprintln(stdout, "Everything is up to date.")
	}
	return err
}

func catalogAnswer(cmd string, args []string, stdout io.Writer) error {
	f, err := parseCatalogFlags(args, nil, nil)
	if err != nil {
		return err
	}
	if len(f.rest) != 1 {
		return usageError("zenmd catalog " + cmd + " needs one id, for example: zenmd catalog " + cmd + " techdocs")
	}
	env, err := catalogEnv(io.Discard)
	if err != nil {
		return err
	}
	id := f.rest[0]
	if cmd == "use-new" {
		if err := catalog.UseNew(env, id); err != nil {
			return err
		}
		fmt.Fprintf(stdout, "%s is now the new version; your copy is in %s.old\n", id, id)
		return nil
	}
	if err := catalog.KeepMine(env, id); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Kept your %s; the new version was deleted and will not be offered again (a newer one will)\n", id)
	return nil
}

func catalogDiff(args []string, stdout io.Writer) error {
	f, err := parseCatalogFlags(args, nil, nil)
	if err != nil {
		return err
	}
	if len(f.rest) != 1 {
		return usageError("zenmd catalog diff needs one id, for example: zenmd catalog diff techdocs")
	}
	env, err := catalogEnv(io.Discard)
	if err != nil {
		return err
	}
	changes, err := catalog.Diff(env, f.rest[0])
	if err != nil {
		return err
	}
	if len(changes) == 0 {
		fmt.Fprintln(stdout, "No differences.")
		return nil
	}
	for _, c := range changes {
		fmt.Fprintf(stdout, "%s %s\n", c.Status, c.Path)
		if c.Diff != "" {
			fmt.Fprint(stdout, c.Diff)
		}
	}
	return nil
}

func configPath() (string, error) { return config.GlobalPath() }

func catalogSources(args []string, stdout, stderr io.Writer) error {
	f, err := parseCatalogFlags(args, []string{"--key"}, []string{"--unsigned"})
	if err != nil {
		return err
	}
	if len(f.rest) == 0 {
		if len(f.vals) > 0 || len(f.switches) > 0 {
			return usageError("--key and --unsigned go with zenmd catalog sources add")
		}
		return listSources(stdout, stderr)
	}
	cmd, rest := f.rest[0], f.rest[1:]
	if cmd != "add" && (len(f.vals) > 0 || len(f.switches) > 0) {
		return usageError("--key and --unsigned go with zenmd catalog sources add")
	}
	var edit func([]byte) ([]byte, error)
	var done string
	switch cmd {
	case "add":
		if len(rest) != 2 {
			return usageError("zenmd catalog sources add needs a name and an address, for example: zenmd catalog sources add acme https://templates.acme.example/ --key ed25519:<key>")
		}
		key, unsigned := f.vals["--key"], f.switches["--unsigned"]
		switch {
		case key != "" && unsigned:
			return usageError("a source has a --key or is --unsigned, not both")
		case key == "" && !unsigned:
			return usageError("a source needs --key ed25519:<key>, or --unsigned to use it without one (then its templates are marked Unsigned)")
		case key != "":
			if _, err := catalog.ParseKey(key); err != nil {
				return usageError(err.Error())
			}
		}
		if !strings.HasPrefix(rest[1], "https://") {
			return usageError("a source's address must start with https://")
		}
		s := config.CatalogSource{Name: rest[0], URL: rest[1], Key: key, Unsigned: unsigned}
		edit = func(b []byte) ([]byte, error) { return config.AddCatalogSource(b, s) }
		done = "Added the source " + rest[0]
		if unsigned {
			fmt.Fprintf(stderr, "zenmd: %s has no key, so its catalog cannot be checked by a signature; its templates are marked Unsigned. Only use a source you trust.\n", rest[0])
		}
	case "remove", "off", "on":
		if len(rest) != 1 {
			return usageError("zenmd catalog sources " + cmd + " needs one source name")
		}
		name := rest[0]
		switch cmd {
		case "remove":
			edit = func(b []byte) ([]byte, error) { return config.RemoveCatalogSource(b, name) }
			done = "Removed the source " + name
		default:
			edit = func(b []byte) ([]byte, error) { return config.SetCatalogSourceOff(b, name, cmd == "off") }
			done = "Turned the source " + name + " " + cmd
		}
	default:
		return usageError("unknown sources command " + cmd + " (add, remove, off and on are there; zenmd catalog sources lists them)")
	}
	gp, err := configPath()
	if err != nil {
		return err
	}
	src, err := os.ReadFile(gp)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	out, err := edit(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(gp), 0o755); err != nil {
		return err
	}
	if err := atomicfile.Write(gp, out); err != nil {
		return err
	}
	fmt.Fprintln(stdout, done)
	return nil
}

func listSources(stdout, stderr io.Writer) error {
	gp, err := configPath()
	if err != nil {
		return err
	}
	c := config.Load(gp, "")
	cs := c.Catalog()
	srcs, problems := catalog.SourcesFromConfig(cs)
	for _, p := range problems {
		fmt.Fprintf(stderr, "zenmd: catalog source %s\n", p)
	}
	env, _ := catalogEnv(io.Discard)
	tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tURL\tKEY\tSTATE\tLAST CHECK")
	for _, s := range srcs {
		key := "signed"
		switch {
		case len(s.Key) == 0 && s.Official:
			key = "no key built in yet"
		case len(s.Key) == 0:
			key = "unsigned"
		}
		state := "on"
		if s.Off {
			state = "off"
		}
		last := "never"
		if t := catalog.LastChecked(env, s.Name); !t.IsZero() {
			last = t.Local().Format(time.DateOnly)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", s.Name, s.URL, key, state, last)
	}
	fmt.Fprintf(tw, "\ncheck: %s\n", cs.Check)
	return tw.Flush()
}
