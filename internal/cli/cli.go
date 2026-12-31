// Package cli parses the zenmd command line and decides whether to print
// information or start the GUI. It uses the standard library only.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/kit/addons"
)

// Name is the command and executable: the name of the engine.
const Name = "zenmd"

// Alias is the old command name. It keeps working until 0.4.0 and says so.
const Alias = "zen" // removed in 0.4.0

// ProgramName tells which name the program was started as, from argv[0]:
// "zen" (the alias, matched by base name and ignoring case, as the disk may
// be case-insensitive) or "zenmd" for anything else (including a temporary
// binary from `go run .`). The link name counts, not the link's target.
func ProgramName(argv0 string) string {
	base := filepath.Base(filepath.FromSlash(argv0))
	if argv0 != "" && strings.EqualFold(base, Alias) {
		return Alias
	}
	return Name
}

// Notice prints the alias line for "zen" and nothing for any other name.
func Notice(w io.Writer, invokedAs string) {
	if invokedAs == Alias {
		fmt.Fprintln(w, "zen is now zenmd; the zen name stops working in 0.4.0")
	}
}

// Version is set at build time with
// -ldflags "-X github.com/zenmark-org/zenmd/internal/cli.Version=<v>".
var Version = "dev"

// addonList is the add-ons of this build (kit/addons); tests replace it.
var addonList = addons.List

// VersionLine is "zenmd 0.6.0", followed by the add-ons of the build when it has
// some: "zenmd 0.6.0 (add-ons: vale, voice)". The About panel shows the same.
func VersionLine() string {
	line := "zenmd " + Version + buildSuffix()
	var ids []string
	for _, a := range addonList() {
		ids = append(ids, a.ID)
	}
	if len(ids) > 0 {
		line += " (add-ons: " + strings.Join(ids, ", ") + ")"
	}
	return line
}

// BuildInfo is what an app's build is made of besides its add-ons (the
// assembly, kit/assembly); `zenmd version --verbose` prints it.
type BuildInfo struct {
	App                                   string
	Features, Plugins, Layouts, Templates []string
	Dialects                              []string // markdown dialects (engine/dialects)
	Theme                                 string
}

var buildInfo func() BuildInfo

// SetBuildInfo tells the command what the app is made of. The app calls it
// once, from its init; without it `version --verbose` prints the version line only.
func SetBuildInfo(f func() BuildInfo) { buildInfo = f }

// VerboseVersion is the version line followed by the assembly, one line each:
// app, features, add-ons, plugins, layouts, templates, dialects and theme.
func VerboseVersion() string {
	out := VersionLine() + "\n"
	if buildInfo == nil {
		return out
	}
	b := buildInfo()
	var addonIDs []string
	for _, a := range addonList() {
		addonIDs = append(addonIDs, a.ID)
	}
	list := func(ids []string) string {
		if len(ids) == 0 {
			return "none"
		}
		return strings.Join(ids, ", ")
	}
	return out + "app: " + b.App + "\n" +
		"features: " + list(b.Features) + "\n" +
		"add-ons: " + list(addonIDs) + "\n" + addonStatuses() +
		"plugins: " + list(b.Plugins) + "\n" +
		"layouts: " + list(b.Layouts) + "\n" +
		"templates: " + list(b.Templates) + "\n" +
		"dialects: " + list(b.Dialects) + "\n" +
		"theme: " + b.Theme + "\n"
}

// addonStatuses is one line under the add-ons line for each add-on that has a status, such as which tool it will run.
func addonStatuses() string {
	var sb strings.Builder
	for _, a := range addonList() {
		if a.Status == nil {
			continue
		}
		if s := strings.Join(strings.Fields(a.Status()), " "); s != "" {
			sb.WriteString("  " + a.ID + ": " + s + "\n")
		}
	}
	return sb.String()
}

// Launch describes what the GUI opens.
type Launch struct {
	Dir  string // absolute directory to open
	Page string // workspace-relative page, "" for default
	Mode string // "read" | "edit"
	// File opens the markdown file Dir/Page on its own, without scanning Dir: the file is not in a project
	// folder, or --file asked for it. Dir and Page are still the file's folder and name.
	File bool
}

// Launcher starts the GUI and blocks until it exits.
type Launcher func(Launch) error

// Build describes what `zenmd build` does: no window, no questions.
type Build struct {
	Dir      string // absolute folder
	Out      string // absolute output folder; "" = from config / default
	Portable bool   // --portable: opens from disk (the default)
	Hosted   bool   // --hosted: scripts as files, for a web server
	Drafts   bool
	NoDrafts bool // --no-drafts: leave drafts out even when export.drafts is true
	Clean    bool
	NoPrint  bool // --no-print: no print.html
	// Scheme is --scheme: "auto", "light" or "dark"; "" leaves it to export.theme.scheme (auto without it).
	Scheme string
	// Lini is --lini: "auto", "static" or "browser"; "" leaves it to export.lini (auto without it).
	Lini string
	// Theme is --theme: a site theme's name; "" leaves it to export.theme.name (default without it).
	Theme string
}

// Builder builds a static website. It writes the summary to stdout and one
// line per warning to stderr, and returns an error when nothing usable was
// written.
type Builder func(Build, io.Writer, io.Writer) error

// Init describes `zenmd init` and `zenmd blueprint`: start a folder from a
// blueprint (formerly a site template), list the blueprints, update one, or
// make a new blueprint. It never asks anything, so it works in scripts.
type Init struct {
	Dir, Template string            // absolute target folder; blueprint id (or the id to update or make)
	Values        map[string]string // --title, --author and --set key=value
	List, Update  bool
	ShowDir       bool
	New           bool   // zenmd blueprint new <id>: write a blueprint into the blueprints folder
	From          string // zenmd blueprint new --from <id>: start from this blueprint
	// Pages is zenmd templates: the page templates instead of the blueprints. With it List, Show
	// (print the template Template) and Update (bring Template to its newer version) say what to do,
	// and ShowDir prints the whole templates folder.
	Pages, Show bool
	JSON        bool // --json: zenmd templates list|show and zenmd blueprint show|check print JSON
	// zenmd blueprint check <id>: build the blueprint into a temporary folder and check it (Check, Template).
	// zenmd blueprint save <id> [folder]: make a blueprint of the folder Dir (Save, Template); KeepPages is
	// --pages: "" or "all" keeps every section's pages as starting pages, "none" none, else a comma list of
	// the pages (paths from the folder) to keep.
	// zenmd blueprint add-section <folder> --title T: add a section to the folder Dir (AddSection, Title,
	// SectionTemplate for --template, SectionFolder for --folder).
	Check, Save, AddSection bool
	KeepPages               string
	Title                   string
	SectionTemplate         string
	SectionFolder           string
	// zenmd blueprint show <id>: Show without Pages prints what the blueprint is made of (Made of, Needs).
}

// Initer does what `zenmd init` asks. It writes its result to stdout and notes
// to stderr. Return UsageError for a wrong request (exit 2) and any other
// error for a failure (exit 1).
type Initer func(Init, io.Writer, io.Writer) error

// UsageError is an error that makes zenmd print the usage and exit with 2.
func UsageError(msg string) error { return usageError(msg) }

// usage is the help text; the options of the exports come from their lists (options.go).
var usage = usageText()

func usageText() string {
	return `zenmd - the Zenmark engine: markdown folders as pages, sites and print

Usage:
` + commandText() + "\n" + optionGroups[0].text() + "\n" + optionGroups[1].text() + "\n" + optionGroups[2].text() + "\n" + optionGroups[3].text() + "\n" +
		optionHelp("Export site options", siteOptions) + `  (also for zenmd build)
  A flag wins over the folder's export: settings, then config.yml.

` + optionHelp("Export pdf options", pdfOptions) + `  A flag wins over the folder's export.pdf settings, then config.yml.
`
}

type usageError string

func (e usageError) Error() string { return string(e) }

// commandOptions names the command an option belongs to when only that command has it, so the error for the
// option given without its command can point at it.
var commandOptions = map[string]string{"--files": "tree"}

// Run executes the command line and returns the process exit code.
func Run(args []string, cwd string, stdout, stderr io.Writer, launch Launcher, build Builder, initer Initer, pdf PDFExporter) int {
	// Move the pre-0.8.0 settings folder (zen) to zenmark, once. A failure
	// is only a warning: the command still runs.
	if _, err := config.Migrate(); err != nil {
		fmt.Fprintf(stderr, "zenmd: could not move the settings folder to %s: %v\n", config.FolderName, err)
	}
	mode := "read"
	var paths []string
	forceFile, forceFolder := false, false // --file and --folder
	flags, first := true, true
	for i, arg := range args {
		switch {
		case flags && strings.HasPrefix(arg, "-psn_"):
			continue
		case flags && arg == "--":
			flags = false
		case flags && (arg == "-h" || arg == "--help"):
			fmt.Fprint(stdout, usage)
			return 0
		case flags && (arg == "-v" || arg == "--version"):
			fmt.Fprintln(stdout, VersionLine())
			return 0
		case flags && arg == "--file":
			forceFile = true
		case flags && arg == "--folder":
			forceFolder = true
		case flags && strings.HasPrefix(arg, "-") && arg != "-":
			if cmd, ok := commandOptions[arg]; ok { // an option of a command given without it
				return fail(stderr, usageError("unknown option "+arg+" (did you mean zenmd "+cmd+" "+arg+"?)"))
			}
			return fail(stderr, usageError("unknown option "+arg))
		case flags && first && arg == "help":
			if slices.Contains(args[i+1:], "--markdown") {
				fmt.Fprint(stdout, helpMarkdown())
				return 0
			}
			fmt.Fprint(stdout, usage)
			return 0
		case flags && first && arg == "version":
			if slices.Contains(args[i+1:], "--verbose") {
				fmt.Fprint(stdout, VerboseVersion())
				return 0
			}
			fmt.Fprintln(stdout, VersionLine())
			return 0
		case flags && first && arg == "build":
			if code, ok := needBuilt(stderr, "export"); !ok { // build is export site
				return code
			}
			return runBuild(args[i+1:], cwd, stdout, stderr, build)
		case flags && first && arg == "export":
			return runExport(args[i+1:], cwd, stdout, stderr, build, pdf)
		case flags && first && arg == "init":
			return runInit(args[i+1:], cwd, stdout, stderr, initer)
		case flags && first && arg == "blueprint":
			return runBlueprint(args[i+1:], cwd, stdout, stderr, initer)
		case flags && first && arg == "templates":
			return runTemplates(args[i+1:], cwd, stdout, stderr, initer)
		case flags && first && arg == "catalog":
			return runCatalog(args[i+1:], cwd, os.Stdin, stdout, stderr)
		case flags && first && arg == "new":
			return runNew(args[i+1:], cwd, stdout, stderr)
		case flags && first && arg == "check":
			return runCheck(args[i+1:], cwd, stdout, stderr)
		case flags && first && arg == "recipes":
			return runRecipes(args[i+1:], cwd, stdout, stderr)
		case flags && first && arg == "parts":
			return runParts(args[i+1:], cwd, stdout, stderr)
		case flags && first && arg == "breadboard":
			return runBreadboard(args[i+1:], cwd, stdout, stderr)
		case flags && first && arg == "search":
			return runSearch(args[i+1:], cwd, stdout, stderr)
		case flags && first && arg == "plugins":
			return runPlugins(args[i+1:], cwd, stdout, stderr)
		case flags && first && arg == "layouts":
			return runLayouts(args[i+1:], cwd, stdout, stderr)
		case flags && first && arg == "files":
			return runFiles(args[i+1:], cwd, stdout, stderr)
		case flags && first && arg == "tree":
			return runTree(args[i+1:], cwd, stdout, stderr)
		case flags && first && arg == "release":
			r := loadConfig(root(cwd)).Releases()
			return runRelease(args[i+1:], cwd, stdout, stderr, ReleaseConfig{Changelog: r.Changelog, Folder: r.Folder})
		case flags && first && arg == "glossary":
			return runGlossary(args[i+1:], cwd, stdout, stderr, launch)
		case flags && first && arg == "dictionary":
			return runDictionary(args[i+1:], cwd, stdout, stderr)
		case flags && first && arg == "spelling":
			return runSpelling(args[i+1:], cwd, stdout, stderr)
		case flags && first && arg == "import":
			return runImport(args[i+1:], cwd, stdout, stderr)
		case flags && first && arg == "ask":
			return runAsk(args[i+1:], cwd, os.Stdin, stdout, stderr)
		case flags && first && arg == "mcp":
			return runMCP(args[i+1:], cwd, os.Stdin, stdout, stderr)
		case flags && first && arg == "update":
			return RunUpdate(args[i+1:], os.Stdin, stdout, stderr)
		case flags && first && arg == "edit":
			mode = "edit"
		default:
			paths = append(paths, arg)
		}
		first = false
	}
	if len(paths) > 1 {
		return fail(stderr, usageError("more than one path given"))
	}
	if forceFile && forceFolder {
		return fail(stderr, usageError("--file and --folder cannot be used together"))
	}
	if forceFile && len(paths) == 0 {
		return fail(stderr, usageError("--file needs a markdown file, not the current folder"))
	}

	l := Launch{Dir: cwd, Mode: mode}
	if len(paths) == 0 && finderLaunch(cwd) {
		l.Dir = "" // welcome screen
	}
	if len(paths) == 1 {
		var err error
		if l.Dir, l.Page, l.File, err = resolveOpen(paths[0], cwd, mode == "edit", forceFile, forceFolder); err != nil {
			return fail(stderr, err)
		}
	}
	if l.Dir != "" {
		noticeLegacyConfig(stderr, l.Dir)
	}
	if err := launch(l); err != nil {
		return fail(stderr, err)
	}
	return 0
}

// noticeLegacyConfig says on stderr, once per run, that the folder still has
// the old settings file (or both files).
func noticeLegacyConfig(stderr io.Writer, dir string) {
	_, legacy, both := config.WorkspaceConfigPath(dir)
	if n := config.Notice(legacy, both); n != "" {
		fmt.Fprintln(stderr, n)
	}
}

// runBuild parses the arguments after `zenmd build` (or `export site`) and calls the builder.
func runBuild(args []string, cwd string, stdout, stderr io.Writer, build Builder) int {
	f, err := parseOptions(args, siteOptions)
	if err != nil {
		return fail(stderr, err)
	}
	if f.help {
		fmt.Fprint(stdout, usage)
		return 0
	}
	if f.on[flagDryRun] && !f.on[flagSaveDefaults] {
		return fail(stderr, usageError(flagDryRun+" goes with "+flagSaveDefaults))
	}
	if len(f.paths) > 1 {
		return fail(stderr, usageError("more than one path given"))
	}
	b := Build{
		Portable: f.on["--portable"], Hosted: f.off["--portable"],
		Drafts: f.on["--drafts"], NoDrafts: f.off["--drafts"],
		Clean: f.on["--clean"], NoPrint: f.off["--print"], Scheme: f.val["--scheme"], Lini: f.val["--lini"],
		Theme: f.val["--theme"],
	}
	b.Dir = cwd
	if len(f.paths) == 1 {
		if b.Dir, _, err = resolve(f.paths[0], cwd, false); err != nil {
			return fail(stderr, err)
		}
	}
	if f.on["--out"] {
		b.Out = f.val["--out"]
		if !filepath.IsAbs(b.Out) {
			b.Out = filepath.Join(cwd, b.Out)
		}
		b.Out = filepath.Clean(b.Out)
	}
	if build == nil {
		return fail(stderr, errors.New("this zenmd cannot build sites"))
	}
	loaded := loadConfig(b.Dir)
	printNotices(stderr, loaded)
	if f.on[flagSaveDefaults] {
		keys := []config.ExportKey{}
		if f.on["--out"] {
			keys = append(keys, config.StrKey("out", config.SiteOutValue(b.Dir, b.Out)))
		}
		if f.given("--portable") {
			keys = append(keys, config.BoolKey("portable", f.on["--portable"]))
		}
		if f.given("--drafts") {
			keys = append(keys, config.BoolKey("drafts", f.on["--drafts"]))
		}
		if f.on["--scheme"] {
			keys = append(keys, config.StrKey("theme.scheme", f.val["--scheme"]))
		}
		if f.on["--theme"] {
			if !config.ThemeName(f.val["--theme"]) {
				return fail(stderr, usageError("--theme takes a theme name such as default or paper"))
			}
			keys = append(keys, config.StrKey("theme.name", f.val["--theme"]))
		}
		if f.on["--lini"] {
			keys = append(keys, config.StrKey("lini", f.val["--lini"]))
		}
		if done, err := saveDefaults(stdout, b.Dir, keys, f.on[flagDryRun]); err != nil {
			return fail(stderr, err)
		} else if done {
			return 0
		}
	}
	if err := build(b, stdout, stderr); err != nil {
		return fail(stderr, err)
	}
	return 0
}

// loadConfig reads the global config.yml and the folder's .zenmd.yml.
func loadConfig(dir string) *config.Config {
	gp, _ := config.GlobalPath()
	return config.Load(gp, dir)
}

// printNotices says on stderr what the config still names the old way: the folder's old settings file and a build:
// key, in the folder's file or the global one (the app shows the same under Problems).
func printNotices(stderr io.Writer, c *config.Config) {
	for _, n := range c.Notices() {
		fmt.Fprintln(stderr, n)
	}
}

// saveDefaults is --save-defaults: it writes the keys into the folder's .zenmd.yml (config.SaveExportKeys, the code
// behind the app's Save as folder defaults) and prints what changed. With dryRun it only prints it, and done is true:
// nothing is exported either.
func saveDefaults(stdout io.Writer, dir string, keys []config.ExportKey, dryRun bool) (done bool, err error) {
	if len(keys) == 0 {
		fmt.Fprintln(stdout, "Nothing to change: no option to save was given, such as --drafts.")
		return dryRun, nil
	}
	text, err := config.SaveExportKeys(dir, keys, "Nothing to change: .zenmd.yml already has these export defaults.", !dryRun)
	if err != nil {
		return false, err
	}
	fmt.Fprintln(stdout, text)
	return dryRun, nil
}

var initFlagRE = regexp.MustCompile(`^--[a-z][a-z0-9-]*$`)

// runInit parses the arguments after `zenmd init` and calls the initer.
func runInit(args []string, cwd string, stdout, stderr io.Writer, initer Initer) int {
	in := Init{Values: map[string]string{}}
	var paths []string
	set := map[string]string{}
	var title, author *string
	site, flags, noTemplate := false, true, false
	needs := func(i *int, name string) (string, error) {
		if *i+1 >= len(args) || args[*i+1] == "" {
			return "", usageError(name + " needs a value")
		}
		*i++
		return args[*i], nil
	}
	var perr error
	pickTemplate := func(id string) {
		if in.Template != "" && perr == nil {
			perr = usageError("more than one template given")
		}
		in.Template = id
	}
	for i := 0; i < len(args) && perr == nil; i++ {
		arg := args[i]
		name, val, hasVal := arg, "", false
		if flags && strings.HasPrefix(arg, "--") {
			name, val, hasVal = strings.Cut(arg, "=")
		}
		value := func() string {
			if hasVal {
				if val == "" {
					perr = usageError(name + " needs a value")
				}
				return val
			}
			v, err := needs(&i, name)
			if err != nil {
				perr = err
			}
			return v
		}
		switch {
		case flags && arg == "--":
			flags = false
		case flags && (arg == "-h" || arg == "--help"):
			fmt.Fprint(stdout, usage)
			return 0
		case flags && name == "--list":
			in.List = true
		case flags && name == "--dir":
			in.ShowDir = true
		case flags && name == "--update":
			in.Update = true
			pickTemplate(value())
			noTemplate = true
		case flags && (name == "--template" || name == "--blueprint"):
			pickTemplate(value())
		case flags && name == "--title":
			v := value()
			title = &v
		case flags && name == "--author":
			v := value()
			author = &v
		case flags && name == "--set":
			kv := value()
			k, v, ok := strings.Cut(kv, "=")
			if perr == nil && (!ok || k == "") {
				perr = usageError("--set needs key=value, not " + kv)
			}
			set[k] = v
		case flags && !hasVal && arg == "--no-examples":
			set["examples"] = "false" // --set examples=false: the blueprint's example pages are not made
		case flags && !hasVal && initFlagRE.MatchString(arg):
			pickTemplate(arg[2:]) // --techdocs, --learning, --planner, --<id>
		case flags && strings.HasPrefix(arg, "-") && arg != "-":
			perr = usageError("unknown option " + arg)
		case !site && len(paths) == 0 && arg == "site":
			site = true
		default:
			paths = append(paths, arg)
		}
	}
	modes := 0
	for _, b := range []bool{in.List, in.ShowDir, in.Update} {
		if b {
			modes++
		}
	}
	switch {
	case perr != nil:
		return fail(stderr, perr)
	case modes > 1:
		return fail(stderr, usageError("--list, --dir and --update cannot be used together"))
	case modes == 1 && (site || len(paths) > 0 || len(set) > 0 || title != nil || author != nil || (in.Template != "" && !noTemplate)):
		return fail(stderr, usageError("--list, --dir and --update take nothing else"))
	case modes == 0 && !site && in.Template == "":
		return fail(stderr, usageError("zenmd init what? try: zenmd init --blueprint techdocs"))
	case len(paths) > 1:
		return fail(stderr, usageError("more than one folder given"))
	}
	for k, v := range set {
		in.Values[k] = v
	}
	if title != nil {
		in.Values["title"] = *title
	}
	if author != nil {
		in.Values["author"] = *author
	}
	in.Dir = cwd
	if len(paths) == 1 {
		in.Dir = paths[0]
		if !filepath.IsAbs(in.Dir) {
			in.Dir = filepath.Join(cwd, in.Dir)
		}
		in.Dir = filepath.Clean(in.Dir)
	}
	if initer == nil {
		return fail(stderr, errors.New("zenmd init is not available in this build"))
	}
	missing := modes == 0 && in.Template == ""
	if missing {
		in.List = true // no template: show the choices
	}
	if err := initer(in, stdout, stderr); err != nil {
		return fail(stderr, err)
	}
	if missing {
		fmt.Fprintln(stderr, "zenmd: choose a blueprint, for example: zenmd init --blueprint techdocs")
		return 2
	}
	return 0
}

// runBlueprint parses the arguments after `zenmd blueprint`: list, show <id> [--json], new <id>
// [--from <id>], check <id> [--json], save <id> [folder] [--pages all|none|<list>] and
// add-section <folder> --title <text> [--template <id>] [--folder <name>].
func runBlueprint(args []string, cwd string, stdout, stderr io.Writer, initer Initer) int {
	in := Init{Values: map[string]string{}, Dir: cwd}
	var rest []string
	var perr error
	given := map[string]bool{}
	for i := 0; i < len(args) && perr == nil; i++ {
		arg := args[i]
		name, val, hasVal := strings.Cut(arg, "=")
		value := func(dst *string, what string) {
			switch {
			case given[name]:
				perr = usageError("more than one " + name + " given")
			case hasVal && val != "":
				*dst = val
			case !hasVal && i+1 < len(args) && args[i+1] != "":
				i++
				*dst = args[i]
			default:
				perr = usageError(name + " needs " + what)
			}
			given[name] = true
		}
		switch {
		case arg == "-h" || arg == "--help":
			fmt.Fprint(stdout, usage)
			return 0
		case arg == "--json":
			in.JSON = true
		case name == "--from":
			value(&in.From, "a blueprint id")
		case name == "--pages":
			value(&in.KeepPages, "all, none or a list of pages")
		case name == "--title":
			value(&in.Title, "the section's title")
		case name == "--template":
			value(&in.SectionTemplate, "a page template id")
		case name == "--folder":
			value(&in.SectionFolder, "a folder name")
		case strings.HasPrefix(arg, "-") && arg != "-":
			perr = usageError("unknown option " + arg)
		default:
			rest = append(rest, arg)
		}
	}
	abs := func(p string) string {
		if filepath.IsAbs(p) {
			return filepath.Clean(p)
		}
		return filepath.Join(cwd, p)
	}
	switch {
	case perr != nil:
		return fail(stderr, perr)
	case len(rest) == 0:
		return fail(stderr, usageError("zenmd blueprint what? try: zenmd blueprint list"))
	case rest[0] == "list" && len(rest) == 1 && in.From == "":
		in.List = true
	case rest[0] == "show" && len(rest) == 2 && in.From == "":
		in.Show, in.Template = true, rest[1]
	case rest[0] == "show":
		return fail(stderr, usageError("zenmd blueprint show needs one id, for example: zenmd blueprint show techdocs"))
	case rest[0] == "new" && len(rest) == 2:
		in.New, in.Template = true, rest[1]
	case rest[0] == "new":
		return fail(stderr, usageError("zenmd blueprint new needs one id, for example: zenmd blueprint new mine --from techdocs"))
	case rest[0] == "check" && len(rest) == 2:
		in.Check, in.Template = true, rest[1]
	case rest[0] == "check":
		return fail(stderr, usageError("zenmd blueprint check needs one id, for example: zenmd blueprint check techdocs"))
	case rest[0] == "save" && (len(rest) == 2 || len(rest) == 3):
		in.Save, in.Template = true, rest[1]
		if len(rest) == 3 {
			in.Dir = abs(rest[2])
		}
	case rest[0] == "save":
		return fail(stderr, usageError("zenmd blueprint save needs an id and may take a folder, for example: zenmd blueprint save mine docs"))
	case rest[0] == "add-section" && len(rest) == 2:
		in.AddSection, in.Dir = true, abs(rest[1])
		if in.Title == "" {
			return fail(stderr, usageError("zenmd blueprint add-section needs --title, for example: zenmd blueprint add-section docs --title Tutorials --template tutorial"))
		}
	case rest[0] == "add-section":
		return fail(stderr, usageError("zenmd blueprint add-section needs the folder, for example: zenmd blueprint add-section docs --title Tutorials --template tutorial"))
	case rest[0] == "list":
		return fail(stderr, usageError("zenmd blueprint list takes nothing else"))
	default:
		return fail(stderr, usageError("unknown blueprint command "+rest[0]+" (list, show, new, check, save and add-section)"))
	}
	switch {
	case in.From != "" && !in.New:
		return fail(stderr, usageError("--from goes with zenmd blueprint new"))
	case in.JSON && !in.Show && !in.Check:
		return fail(stderr, usageError("--json goes with zenmd blueprint show and check"))
	case in.KeepPages != "" && !in.Save:
		return fail(stderr, usageError("--pages goes with zenmd blueprint save"))
	case (in.Title != "" || in.SectionTemplate != "" || in.SectionFolder != "") && !in.AddSection:
		return fail(stderr, usageError("--title, --template and --folder go with zenmd blueprint add-section"))
	}
	if initer == nil {
		return fail(stderr, errors.New("zenmd blueprint is not available in this build"))
	}
	if err := initer(in, stdout, stderr); err != nil {
		return fail(stderr, err)
	}
	return 0
}

// runTemplates parses the arguments after `zenmd templates`: list, show <id>, update <id> or --dir.
func runTemplates(args []string, cwd string, stdout, stderr io.Writer, initer Initer) int {
	in := Init{Values: map[string]string{}, Dir: cwd, Pages: true}
	var rest []string
	for _, arg := range args {
		switch {
		case arg == "-h" || arg == "--help":
			fmt.Fprint(stdout, usage)
			return 0
		case arg == "--dir":
			in.ShowDir = true
		case arg == "--json":
			in.JSON = true
		case strings.HasPrefix(arg, "-") && arg != "-":
			return fail(stderr, usageError("unknown option "+arg))
		default:
			rest = append(rest, arg)
		}
	}
	switch {
	case in.JSON && !(len(rest) == 1 && rest[0] == "list") && !(len(rest) == 2 && rest[0] == "show"):
		return fail(stderr, usageError("--json goes with zenmd templates list and zenmd templates show"))
	case in.ShowDir && len(rest) == 0:
	case in.ShowDir:
		return fail(stderr, usageError("zenmd templates --dir takes nothing else"))
	case len(rest) == 0:
		return fail(stderr, usageError("zenmd templates what? try: zenmd templates list"))
	case rest[0] == "list" && len(rest) == 1:
		in.List = true
	case (rest[0] == "show" || rest[0] == "update") && len(rest) == 2:
		in.Show, in.Update, in.Template = rest[0] == "show", rest[0] == "update", rest[1]
	case rest[0] == "show" || rest[0] == "update":
		return fail(stderr, usageError("zenmd templates "+rest[0]+" needs one id, for example: zenmd templates "+rest[0]+" how-to"))
	case rest[0] == "list":
		return fail(stderr, usageError("zenmd templates list takes nothing else"))
	default:
		return fail(stderr, usageError("unknown templates command "+rest[0]+" (list, show, update and --dir are there)"))
	}
	if initer == nil {
		return fail(stderr, errors.New("zenmd templates is not available in this build"))
	}
	if err := initer(in, stdout, stderr); err != nil {
		return fail(stderr, err)
	}
	return 0
}

// finderLaunch reports whether zen should start without a folder: Finder,
// the Dock and launchd start apps with cwd "/". Checking for a terminal does
// not work (they attach /dev/null, which is a character device), and opening
// the whole disk is never what anyone wants, so cwd "/" alone decides.
func finderLaunch(cwd string) bool {
	return cwd == string(filepath.Separator)
}

// helpHint follows a usage error; the whole help is for zenmd help.
const helpHint = "Run zenmd help for the commands and options."

func fail(stderr io.Writer, err error) int {
	var u usageError
	if errors.As(err, &u) {
		fmt.Fprintf(stderr, "zenmd: %v\n\n%s\n", err, helpHint)
		return 2
	}
	fmt.Fprintf(stderr, "zenmd: %v\n", err)
	return 1
}

func isMarkdown(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

// resolve maps a path argument to a workspace directory and page.
func resolve(arg, cwd string, allowNew bool) (dir, page string, err error) {
	p := arg
	if !filepath.IsAbs(p) {
		p = filepath.Join(cwd, p)
	}
	p = filepath.Clean(p)

	info, statErr := os.Stat(p)
	switch {
	case statErr == nil && info.IsDir():
		return p, "", nil
	case statErr != nil && errors.Is(statErr, os.ErrNotExist) && !(allowNew && isMarkdown(p)):
		return "", "", usageError("no such folder or file: " + p)
	case !isMarkdown(p):
		return "", "", usageError(p + " is neither a directory nor a markdown file")
	case statErr == nil:
	case allowNew && errors.Is(statErr, os.ErrNotExist):
		if pi, err := os.Stat(filepath.Dir(p)); err != nil || !pi.IsDir() {
			return "", "", usageError(p + ": parent directory does not exist")
		}
	default:
		return "", "", usageError("no such folder or file: " + p)
	}

	dir = root(filepath.Dir(p))
	rel, err := filepath.Rel(dir, p)
	if err != nil {
		return "", "", err
	}
	return dir, filepath.ToSlash(rel), nil
}

// resolveOpen is resolve for the command that opens a window: it also says
// whether a markdown file opens on its own (single). That is so when no folder
// above it, up to home, has a marker, or when file (--file) asks for it; folder
// (--folder) asks for the folder. A folder argument is never single, and --file
// with one is a usage error. A file that does not exist yet (zenmd edit new.md)
// opens its folder, as the file has to be there to open alone.
func resolveOpen(arg, cwd string, allowNew, file, folder bool) (dir, page string, single bool, err error) {
	dir, page, err = resolve(arg, cwd, allowNew)
	if err != nil {
		return "", "", false, err
	}
	if page == "" { // a folder
		if file {
			return "", "", false, usageError("--file needs a markdown file, but " + arg + " is a folder")
		}
		return dir, page, false, nil
	}
	p := filepath.Clean(arg)
	if !filepath.IsAbs(p) {
		p = filepath.Join(cwd, p)
	}
	if fi, statErr := os.Stat(p); statErr != nil || !fi.Mode().IsRegular() {
		if file {
			return "", "", false, usageError("--file needs an existing markdown file: " + p)
		}
		return dir, page, false, nil
	}
	if file || (!folder && !hasMarker(filepath.Dir(p))) {
		return filepath.Dir(p), filepath.Base(p), true, nil
	}
	return dir, page, false, nil
}

// Resolve is what `zenmd <path>` would open, without running the command: the same rules, with file and folder
// as --file and --folder. path is absolute or relative to the root folder; the settings folder is not touched.
// Mode is "read". A wrong request is a usage error.
func Resolve(path string, file, folder bool) (Launch, error) {
	if file && folder {
		return Launch{}, usageError("--file and --folder cannot be used together")
	}
	dir, page, single, err := resolveOpen(path, string(filepath.Separator), false, file, folder)
	if err != nil {
		return Launch{}, err
	}
	return Launch{Dir: dir, Page: page, Mode: "read", File: single}, nil
}

// markers are the files and folders that make a folder a project.
var markers = []string{config.WorkspaceFile, config.LegacyWorkspaceFile, ".git"}

// findRoot returns the nearest ancestor of start (inclusive) containing a
// marker, searching only strictly below the user's home directory; found is
// false (and the root is start) when none has.
func findRoot(start string) (root string, found bool) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return start, false
	}
	home = filepath.Clean(home)
	homes := []string{home}
	if real, err := filepath.EvalSymlinks(home); err == nil && real != home {
		homes = append(homes, real) // a path with its links resolved (the session's) is below home too
	}
	inHome := func(d string) bool {
		for _, h := range homes {
			if within(d, h) {
				return true
			}
		}
		return false
	}
	for d := start; inHome(d); d = filepath.Dir(d) {
		for _, m := range markers {
			if _, err := os.Stat(filepath.Join(d, m)); err == nil {
				return d, true
			}
		}
	}
	return start, false
}

// hasMarker reports whether start or a folder above it (below home) is a project.
func hasMarker(start string) bool {
	_, found := findRoot(start)
	return found
}

// root returns the nearest ancestor of start (inclusive) containing a folder
// settings file (either name) or .git, searching only strictly below the
// user's home directory. Without a marker, start itself is the root.
func root(start string) string {
	r, _ := findRoot(start)
	return r
}

// within reports whether d is strictly inside home.
func within(d, home string) bool {
	rel, err := filepath.Rel(home, d)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
