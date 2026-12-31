package cli

import (
	"fmt"
	"strings"
)

// The commands and the options that are not an export's are listed once, here. The usage text (zenmd help) and the
// markdown reference (zenmd help --markdown, pasted into docs/public/zenmd/reference/cli.md) are both made from
// these lists, and the export options from options.go.

// command is one line of the commands: how it is typed and what it does.
type command struct {
	Usage string
	Help  string
}

// optionRow is one flag of a group of options that no export owns.
type optionRow struct {
	Flags string
	Help  string
}

type optionGroup struct {
	Heading string // "Check options"
	Rows    []optionRow
}

var commands = []command{
	{"zenmd [path]", "open a folder or markdown file in Zenmark (default: the current folder); a file outside a project folder (no .zenmd.yml or .git above it) opens alone; macOS app only"},
	{"zenmd edit [path]", "open a page in the editor; a new .md file is created on save; macOS app only"},
	{"zenmd export site [folder]", "write a static website (zenmd export options lists its options)"},
	{"zenmd export pdf [folder] [-o file.pdf]", "write the whole folder as one PDF file; macOS app only"},
	{"zenmd export options [--markdown]", "list the export options with their config keys and defaults; --markdown prints them as markdown tables"},
	{"zenmd build [folder]", "same as export site"},
	{"zenmd init --blueprint <id> [folder]", "start a folder from a blueprint (zenmd init site --techdocs works too)"},
	{"zenmd init --list", "list the blueprints; --update <id> updates one; --dir prints their folder"},
	{"zenmd blueprint list", "list the blueprints"},
	{"zenmd blueprint show <id> [--json]", "print what a blueprint is made of: its pages, page templates, layouts and plugins"},
	{"zenmd blueprint new <id> [--from <id>]", "write a new blueprint into the blueprints folder"},
	{"zenmd blueprint check <id> [--json]", "build a blueprint into a temporary folder and check it as zenmd check does, then print the notes on how it is made (page layouts instead of page templates, requires: that lacks what is used); exits 1 on errors"},
	{"zenmd blueprint save <id> [folder] [--pages all|none|<list>]", "make a blueprint of a folder in use: sections from the links of its home page (index.md, else README.md), their page templates from its .zenmd.yml path rules, its .zen/templates copied; --pages says which pages are kept as starting pages (all, the default; none; or a comma list of paths from the folder); never overwrites a blueprint"},
	{"zenmd blueprint add-section <folder> --title <text> [--template <id>]", "add a section to a folder in use (--folder <name> names its folder, else it comes from the title): its folder and index page, a link in the home page and the path rule in .zenmd.yml, and nothing else"},
	{"zenmd templates list [--json]", "list the page templates, grouped by category, where each comes from, and its version"},
	{"zenmd templates show <id>", "print a page template's layout, plugins, the blueprints that use it, fields, structure and skeleton [--json]"},
	{"zenmd templates update <id>", "bring a built-in page template to its newer version (zenmd init --update <id> does it for a blueprint)"},
	{"zenmd templates --dir", "print the templates folder (blueprints/, pages/)"},
	{"zenmd catalog list [--available|--installed|--outdated] [--json]", "list the templates with their installed and newest fitting version, source and state (up to date, update, edited, available, needs Zenmark x, deleted; unsigned for a source with no key); --installed lists only what is on this Mac, with no catalog; the others read the catalogs the last check cached"},
	{"zenmd catalog search <words>", "find templates in the cached catalogs whose id, name or description has all the words"},
	{"zenmd catalog show <id>", "print a template's entry: version, source, what it needs, what changed, and the files of the installed copy"},
	{"zenmd catalog check", "fetch the catalogs of the sources that are on (only index.json and its signature, and only now: nothing else asks); a failed check uses the cache; exits 0 when nothing is outdated and 10 when updates exist"},
	{"zenmd catalog install <id>[@<version>] [--source <name>] [--force]", "download a template from a catalog, check its size, SHA-256, archive and manifest against the signed index, and install it with the page templates it names from the same source; a version that needs a later Zenmark is never installed; a lower version or a reinstall needs --force; a template you deleted comes back"},
	{"zenmd catalog install <path> [--yes] [--force] [--entry <file.json>]", "install a blueprint or page template from a local folder or .tar.gz, and the page templates it names beside it; everything is checked before anything is written (archive rules, size, SHA-256 with --entry, manifest); it is not from a signed catalog, so it asks first, or takes --yes; an edited copy is kept and the new version goes to <id>.new"},
	{"zenmd catalog update <id>…|--all [--dry-run]", "install the newer version of the templates you name or of all: a copy you have not edited is replaced in place, an edited copy is kept and the new version goes to <id>.new, a deleted one stays deleted; --dry-run only says what it would do"},
	{"zenmd catalog use-new <id>", "make <id>.new the template; your copy moves to <id>.old"},
	{"zenmd catalog keep-mine <id>", "delete <id>.new and do not offer that version again (a newer one is offered)"},
	{"zenmd catalog diff <id>", "list the files that differ between your copy and <id>.new (added, removed, changed), with a line diff for text files"},
	{"zenmd catalog sources", "list the catalog sources: name, address, whether signed, on or off, and the last check; official is always there"},
	{"zenmd catalog sources add <name> <url> --key <key>|--unsigned", "add a source to catalog.sources in config.yml (https only); the key is ed25519:<base64>; a source with no key is used only when added with --unsigned, and its templates are marked Unsigned"},
	{"zenmd catalog sources remove|off|on <name>", "remove a source, or turn it off or on; the official source cannot be removed, only turned off"},
	{"zenmd catalog pack <folder> -o <dir> [--zen <range>] [--url-prefix <url>]", "for publishers: check a folder (--changes <text> adds the changes line) and write <id>-<version>.tar.gz and its index entry <id>-<version>.json into <dir>"},
	{"zenmd catalog index <dir> -o <index.json> [--sign-key-file <file>]", "for publishers (--source <name> names the catalog): build the catalog from the entries in <dir> and sign it (index.json.sig); the private key comes only from the file or the ZEN_CATALOG_KEY variable, never from a flag value"},
	{"zenmd new page <path> [--template <id>] [--title <text>] [--set <key=value>]", "write a new page from a page template: the one named, else the one the folder's path rules give the path (not for index.md or README.md); .md is added, a dot between digits as in v0.2.0 is part of the name; the page's layout, required fields and skeleton come from the template; prints the new page's path and never replaces a file"},
	{"zenmd check [folder] [--no-structure] [--no-links] [--no-spelling] [--no-lini]", "check every page against its page template and its layout's structure, and that its links and images lead to files of the folder; one line per problem, <page>:<line>: <severity>: <message>; exits 1 on errors"},
	{"zenmd recipes shopping <file>...", "print the shopping list of recipes and menus, the same item added up: --servings N, --have <item>, --by item|recipe, --json"},
	{"zenmd recipes menu --title <t> <recipe>[=<course>]...", "write a menu page that links the recipes, with its shopping list: --servings N, --week, --out, --dry-run"},
	{"zenmd recipes menu add <menu.md> <recipe>[=<course>]...", "add recipes to a menu page under menus/, at the end of its Courses list, changing nothing else; a recipe already there is reported and skipped: --day <Day> for a week menu, --dry-run"},
	{"zenmd parts [file] [--folder dir] [--group G] [--status S] [--json|--csv]", "print a hardware project's parts list (hardware/parts.yml, or the bom plugin's src) with totals; exits 1 when the file has errors"},
	{"zenmd breadboard draw <file>... [-o <dir>] [--pages]", "draw each breadboard layout as <name>.svg; --pages also rewrites the wiring tables between <!-- breadboard:<path> --> and <!-- /breadboard --> in the folder's pages"},
	{"zenmd breadboard check <file>...", "list the problems of breadboard layouts; exits 1 on errors"},
	{"zenmd search <text> [folder] [--case] [--word] [--hidden] [--json]", "find text in every page of the folder, one line per match, <page>:<line>:<col>: <line>; exits 1 when nothing is found"},
	{"zenmd tree [folder] [--files] [--json] [--nav-folders auto|off]", "print the Pages tree (titles, paths in parentheses), or with --files the folder as it is on disk, with (other) or (hidden) after pages; --json for either"},
	{"zenmd files [folder] [--step 1|2|3] [--json]", "list the files a reader needs, in the order the iPad copies them: pages and their data, the files pages refer to, then pictures and documents; --step for one of the three; --json for all with the number skipped"},
	{"zenmd plugins [folder] [--json]", "list the plugins a folder renders with, grouped by category, with whether each is on and where it comes from"},
	{"zenmd layouts [folder] [--json]", "list the layouts a folder can use, grouped by category, with whether each is on and where it comes from"},
	{"zenmd plugins guide [folder] [--page <file.md>]", "print the syntax guide an agent gets for a folder (or for the page): each enabled plugin's blocks, inlines and examples, at most 12,000 characters"},
	{`zenmd glossary add "<Term>" [--folder <folder>] [--definition <text>] [--open]`, "add a term: <folder>/<slug>.md from the term template (the folder is found when there is one glossary)"},
	{"zenmd glossary list [folder]", "list the terms A to Z with their definitions"},
	{"zenmd dictionary add <word>… [--global]", "add words to the dictionary of this folder (dictionary: in .zenmd.yml), or with --global of every folder (config.yml); spelling alerts on them are dropped"},
	{"zenmd dictionary remove <word>… [--global]", "take words out of the dictionary"},
	{"zenmd dictionary list [--global] [--json]", "list the words, one per line (both files, or only config.yml with --global); --json prints a JSON list"},
	{"zenmd spelling list [--json]", "list the spelling languages: English, the installed ones and the offered ones, and which are on in this folder; --json prints a JSON list"},
	{"zenmd spelling install ro", "download Romanian (0.6 MB), check it, try it with Vale and turn it on for all folders"},
	{"zenmd spelling add <file> [--name <name>] [--id <id>]", "add your own dictionary and turn it on: a .dic with its .aff beside it, or a .txt word list; the id is the file's name (fr_FR.dic is fr)"},
	{"zenmd spelling remove <id>", "delete a language and take it out of config.yml; English stays"},
	{"zenmd spelling use <id>… [--folder]", "choose the languages that are on (spelling.languages), for all folders (config.yml) or with --folder for this one (.zenmd.yml)"},
	{"zenmd ask explain|fix|\"<question>\" [--agent <id>] [--title <text>] [--yes]", "ask a command-line agent you have installed, or a model server on this Mac (agents: in config.yml), about the text on standard input and print its answer; explain and fix alone are the actions, anything else is a question; the first use asks for permission, which is remembered; --yes sends without asking, once"},
	{"zenmd ask \"<question>\" --page <file.md> [--agent <id>] [--yes]", "ask the question with that page as context (its first 48,000 characters, never its path) instead of text on standard input; each call stands alone, with no conversation"},
	{"zenmd ask edit \"<instruction>\" [--page <file.md>] [--agent <id>] [--yes]", "ask an agent to change the text on standard input as the instruction says, as Edit… does in the editor, and print the new text (a leading <think> section and a lone code fence are removed); with --page it changes that file's whole text (at most 48,000 characters, never cut); it never writes the file: redirect the output"},
	{"zenmd ask edit \"<text>\" --page <f.md> --section <h>|--lines <a-b>", "change one section of the page (from its heading to the next of the same or a higher level) or its lines a to b, with the syntax of the plugins the page uses and the folder's problems with that part (at most 48,000 characters); prints the new text of that part and never writes the file"},
	{"zenmd ask insert \"<text>\" --page <f.md> --line <n> [--agent <id>] [--yes]", "ask an agent for new text to go after line n of the page, with the section it is in as context and the same guide and facts; prints the text, shows the problems it would add on standard error, and never writes the file"},
	{"zenmd ask edit|insert … --page <f.md> --diff", "print the change as a unified diff of the page (--- a/f.md, +++ b/f.md) instead of the whole new page, so that zenmd ask edit … --diff | git apply works; nothing is printed when nothing changes"},
	{"zenmd ask --list", "list the agents and whether their program was found, or whether their server answers"},
	{"zenmd import <file>... [--template <id>] [--folder <path>] [--name <file>]", "turn 1 to 6 photos of a page, or one text file, into a page with your agent and print it; nothing is written; the suggested path and what to check go to standard error; --dish <photo> makes a photo the page's picture (it is not sent), --step <n>=<photo> gives step n a photo chosen with a text file (up to 6 photos, never sent), --agent picks the agent, --yes sends without asking, once"},
	{"zenmd import <file>... --save [--keep-original]", "write the page and its pictures into the folder and print its path; no file is replaced; with no category that fits it exits 1, writes nothing and lists the folders to give to --folder; --keep-original (or import.keep-original) keeps the photo in assets/originals/ and links to it"},
	{"zenmd mcp [folder] [--allow-add]", "serve the folder (the current one by default) to an AI agent through MCP on standard input and output: list_pages, read_page, search, check, glossary and selection; read-only unless --allow-add adds page_templates and add_page, which add new pages and never replace one; opens no port and no window; add it with claude mcp add zenmark -- zenmd mcp '<folder>'"},
	{"zenmd release import [changelog] [--folder <dir>] [--force] [--dry-run]", "write a release page for each version of a Keep a Changelog file (releases.changelog, default CHANGELOG.md) into releases.folder (default releases), and a draft for the unreleased changes; pages edited by hand are kept"},
	{"zenmd update [--check] [--yes]", "check for a new version of Zenmark; --check only reports (exit 0 up to date, 10 an update is available, 1 an error); without it, download, check and install it, or tell the running app to install it when it quits; --yes skips the question; macOS app only"},
	{"zenmd help [--markdown]", "show this help; --markdown prints the commands and options as a markdown reference"},
	{"zenmd version [--verbose]", "show the version; --verbose adds what the build includes"},
}

var optionGroups = []optionGroup{
	{"Options for every command", []optionRow{
		{"-h, --help", "show this help"},
		{"-v, --version", "show the version"},
		{"--", "treat the following arguments as paths"},
	}},
	{"Opening", []optionRow{
		{"--file", "open one markdown file on its own, without its folder (the default for a file with no .zenmd.yml or .git in a folder above it); with a folder it is an error"},
		{"--folder", "open the file's project folder at that page, even when no folder above it has a marker"},
	}},
	{"Check options", []optionRow{
		{"--format <f>", "text (the default) is one line per problem on stdout; json is one JSON document"},
		{"--severity <s>", "the lowest to show: error, warning (the default) or suggestion; errors are always shown"},
		{"--template <id>", "check every page against this page template, whatever the pages and path rules say"},
		{"--no-structure", "do not compare pages with their template or layout (check.structure: false)"},
		{"--no-links", "do not report links and images whose target is missing from the folder (check.links: false)"},
		{"--no-spelling", "do not check spelling and style (check.spelling: false); accepted, and does nothing yet"},
		{"--no-lini", "do not report the lini tool's errors for Lini figures (check.lini: false)"},
	}},
	{"Init options", []optionRow{
		{"--blueprint <id>", "the blueprint (--template <id> and --<id> work too)"},
		{"--title <text>", "the site title"},
		{"--author <text>", "the author"},
		{"--set <key=value>", "answer a question of the blueprint"},
		{"--no-examples", "do not make the blueprint's example pages (the same as --set examples=false); only a blueprint with an examples question has any"},
		{"--list", "list the blueprints"},
		{"--update <id>", "update a blueprint"},
		{"--dir", "print the blueprints folder"},
	}},
}

// sentence makes help text a sentence: a capital first and a full stop at the end.
func sentence(s string) string {
	if s == "" {
		return s
	}
	s = strings.ToUpper(s[:1]) + s[1:]
	if !strings.HasSuffix(s, ".") {
		s += "."
	}
	return s
}

// commandText is the commands as the usage text shows them: the usage, and the help wrapped beside it (under it when
// the usage is too long for the column).
func commandText() string {
	const col, indent = 20, 24
	var sb strings.Builder
	for _, c := range commands {
		lines := wrap(c.Help, 80-indent)
		if len(c.Usage) <= col {
			fmt.Fprintf(&sb, "  %-*s  %s\n", col, c.Usage, lines[0])
			lines = lines[1:]
		} else {
			sb.WriteString("  " + c.Usage + "\n")
		}
		for _, l := range lines {
			sb.WriteString(strings.Repeat(" ", indent) + l + "\n")
		}
	}
	return sb.String()
}

// groupText is one group of options as the usage text shows them.
func (g optionGroup) text() string {
	const col = 18
	var sb strings.Builder
	sb.WriteString(g.Heading + ":\n")
	for _, r := range g.Rows {
		lines := wrap(r.Help, 80-2-col-2)
		if len(r.Flags) > col {
			sb.WriteString("  " + r.Flags + "\n")
			lines = append([]string{""}, lines...)
		}
		for i, l := range lines {
			left := ""
			if i == 0 && len(r.Flags) <= col {
				left = r.Flags
			}
			if l == "" && left == "" {
				continue
			}
			sb.WriteString(strings.TrimRight(fmt.Sprintf("  %-*s  %s", col, left, l), " ") + "\n")
		}
	}
	return sb.String()
}

func cell(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

// helpMarkdown is the commands and options as markdown tables.
func helpMarkdown() string {
	var sb strings.Builder
	sb.WriteString("## Commands\n\n| Command | What it does |\n|---|---|\n")
	for _, c := range commands {
		fmt.Fprintf(&sb, "| `%s` | %s |\n", cell(c.Usage), cell(sentence(c.Help)))
	}
	for _, g := range optionGroups {
		fmt.Fprintf(&sb, "\n## %s\n\n| Option | What it does |\n|---|---|\n", g.Heading)
		for _, r := range g.Rows {
			flags := "`" + strings.Join(strings.Split(r.Flags, ", "), "`, `") + "`"
			fmt.Fprintf(&sb, "| %s | %s |\n", cell(flags), cell(sentence(r.Help)))
		}
	}
	sb.WriteString("\nThe export options are in the export options reference, and `zenmd export options` lists them.\n")
	return sb.String()
}

// flagsMarkdown is the flags of an export option as the reference shows them: `-o`, `--out <dir>`, and the negative
// after a slash.
func (o option) flagsMarkdown() string {
	main := o.Flag
	switch {
	case o.Arg != "":
		main += " " + o.Arg
	case len(o.Values) > 0:
		main += " <" + strings.Join(o.Values[:len(o.Values)-1], ", ") + " or " + o.Values[len(o.Values)-1] + ">"
	}
	s := "`" + main + "`"
	if o.Short != "" {
		s = "`" + o.Short + "`, " + s
	}
	if o.Negative != "" {
		s += " / `" + o.Negative + "`"
	}
	return s
}

// exportOptionsMarkdown is the export options as the two tables of the reference page.
func exportOptionsMarkdown() string {
	var sb strings.Builder
	for i, t := range []struct {
		heading string
		opts    []option
	}{{"## Website (`zenmd export site`)", siteOptions}, {"## PDF (`zenmd export pdf`)", pdfOptions}} {
		if i > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(t.heading + "\n\n| Flag | Config key | Default | What it does |\n|---|---|---|---|\n")
		for _, o := range t.opts {
			key := "none"
			if o.Key != "" {
				key = "`" + o.Key + "`"
			}
			def := o.Default
			if strings.ContainsAny(def, "/<") {
				def = "`" + def + "`"
			}
			fmt.Fprintf(&sb, "| %s | %s | %s | %s |\n", cell(o.flagsMarkdown()), key, cell(def), cell(sentence(o.Help)))
		}
	}
	return sb.String()
}

// exportOptionsText is the export options as the usage text lists them.
func exportOptionsText() string {
	return optionHelp("Export site options", siteOptions) + "\n" + optionHelp("Export pdf options", pdfOptions)
}
