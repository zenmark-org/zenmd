package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/zenmark-org/zenmd/engine/agents"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/session"
)

const askUsage = `Usage: zenmd ask explain|fix [--agent <id>] [--title <text>] [--yes]
       zenmd ask edit "<instruction>" [--page <file.md>] [--agent <id>] [--title <text>] [--yes]
       zenmd ask edit "<instruction>" --page <file.md> [--section "<heading>" | --lines a-b] [--agent <id>] [--yes]
       zenmd ask insert "<instruction>" --page <file.md> --line <n> [--agent <id>] [--yes]
       zenmd ask edit|insert … --page <file.md> --diff
       zenmd ask "<question>" [--agent <id>] [--title <text>] [--yes]
       zenmd ask "<question>" --page <file.md> [--agent <id>] [--title <text>] [--yes]
       zenmd ask --list

Ask an agent about some text: a command-line agent you have installed (Claude Code, say), or a model server running on
this Mac (mlx_lm.server, Ollama, LM Studio, llama-server). The text is read from standard input and the answer is
printed on standard output. Zenmark keeps no key and talks to no provider itself: it runs the program, or asks the
server, that config.yml names under agents: (see the configuration reference), the same one the app's Explain, Fix and
Ask use.

  explain     what the text means
  fix         the text with its spelling, grammar and clarity corrected
  edit        the text changed as the instruction says, as Fix… does with your own words; the new text is printed
              (a leading <think> section and a lone code fence are removed) and nothing is written: redirect it. The
              instruction is at most 4,000 characters.
  insert      new text for a page, from the instruction: --page and --line n are needed. The text is put after line n,
              on lines of its own, and the whole new page is printed (the file is never written). The section that
              line is in is sent as context.
  question    anything else is a question about the text; "explain", "fix" and "edit" are the actions
  --page      ask the question with this page as context (a markdown file; its first 48,000 characters are sent, its
              path is not); the text on standard input is not read. The question is at most 4,000 characters.
              With edit, this file's whole text is the text to change: a page of more than 48,000 characters is refused,
              never cut, and the file is never written.
  --section   with edit and --page: change only the section under this heading (to the next heading of the same or a
              higher level) and print the whole new page. Headings in code fences do not count.
  --lines     with edit and --page: change only lines a-b (1-based, inclusive, "7-9") and print the whole new page.
  --line      with insert: the line the new text goes after.
              edit and insert on a page also send a short guide to the blocks the page's plugins add (zenmd plugins
              guide shows it) and facts: the problems in the part to change and the folder's pages as path and title
              (never contents), and print on standard error the problems the new page has that the old one had not.
  --diff      with edit or insert and --page: print a unified diff of the page (--- a/file.md, +++ b/file.md) instead of the
              whole new page, so that "zenmd ask edit … --diff | git apply" works; nothing is printed when nothing changes.
  --agent     the agent to use (default: agents.default, else the first)
  --title     the title of the page the text is from, so the agent knows its context
  --yes       send without asking, for this run only
  --list      list the agents and whether their program was found, or whether their server answers

The first time an agent is used, zenmd shows the command (or the server's address and model) and the text that will be
sent, and asks in the terminal; a yes is remembered for that command, in the same file the app uses. Without a terminal
it fails unless --yes is given. At most 8,000 characters of text are sent. A command-line agent may pass the text to its
provider; a server on this Mac gets it over a local connection only. Each call stands alone: there is no conversation.
Exit code 0 with an answer, 1 when the agent failed or was not allowed, 2 for a wrong request.
`

// askTerminal asks a yes or no question of the person at the terminal (not on standard input, which holds the text). The
// tests replace it.
var askTerminal = func(question string) (bool, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false, errors.New("there is no terminal to ask in")
	}
	defer tty.Close()
	fmt.Fprint(tty, question)
	line, err := bufio.NewReader(tty).ReadString('\n')
	if err != nil && line == "" {
		return false, err
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true, nil
	}
	return false, nil
}

// runAsk is `zenmd ask explain|fix|"<question>" [--agent <id>] [--title <text>] [--yes]` and `zenmd ask --list`
// (ui/selection-menu). The agents are those of config.yml: a folder's .zenmd.yml cannot set them. The text and the
// answer are never logged or kept.
func runAsk(args []string, cwd string, stdin io.Reader, stdout, stderr io.Writer) int {
	var agentID, title, page, section, lines, lineArg string
	var havePage, yes, list, diff bool
	var words []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		value := func(name string) (string, bool) {
			if v, ok := strings.CutPrefix(arg, name+"="); ok {
				return v, true
			}
			if arg == name {
				if i+1 >= len(args) {
					return "", false
				}
				i++
				return args[i], true
			}
			return "", false
		}
		switch {
		case arg == "-h" || arg == "--help":
			fmt.Fprint(stdout, askUsage)
			return 0
		case arg == "--yes":
			yes = true
		case arg == "--list":
			list = true
		case arg == "--diff":
			diff = true
		case arg == "--agent" || strings.HasPrefix(arg, "--agent="):
			v, ok := value("--agent")
			if !ok || v == "" {
				return fail(stderr, usageError("--agent needs an agent id"))
			}
			agentID = v
		case arg == "--page" || strings.HasPrefix(arg, "--page="):
			v, ok := value("--page")
			if !ok || v == "" {
				return fail(stderr, usageError("--page needs the path of a markdown file"))
			}
			page, havePage = v, true
		case arg == "--section" || strings.HasPrefix(arg, "--section="):
			v, ok := value("--section")
			if !ok || strings.TrimSpace(v) == "" {
				return fail(stderr, usageError("--section needs the text of a heading"))
			}
			section = v
		case arg == "--lines" || strings.HasPrefix(arg, "--lines="):
			v, ok := value("--lines")
			if !ok || v == "" {
				return fail(stderr, usageError("--lines needs a range such as 7-9"))
			}
			lines = v
		case arg == "--line" || strings.HasPrefix(arg, "--line="):
			v, ok := value("--line")
			if !ok || v == "" {
				return fail(stderr, usageError("--line needs a line number"))
			}
			lineArg = v
		case arg == "--title" || strings.HasPrefix(arg, "--title="):
			v, ok := value("--title")
			if !ok {
				return fail(stderr, usageError("--title needs the title of the page"))
			}
			title = v
		case strings.HasPrefix(arg, "-") && arg != "-":
			return fail(stderr, usageError("unknown option "+arg))
		default:
			words = append(words, arg)
		}
	}
	if list && (diff || len(words) > 0 || agentID != "" || title != "" || yes || havePage || section != "" || lines != "" || lineArg != "") {
		return fail(stderr, usageError("zenmd ask --list takes nothing else"))
	}
	if !list && len(words) == 0 {
		return fail(stderr, usageError("zenmd ask what? give explain, fix or a question (zenmd ask --help)"))
	}

	gp, err := config.GlobalPath()
	if err != nil {
		return fail(stderr, err)
	}
	// Only config.yml: a folder's agents: is never read, so a folder cannot decide what is run.
	cfg := config.Load(gp, "")
	for _, w := range cfg.Warnings() {
		if strings.Contains(w, "agents") {
			fmt.Fprintln(stderr, "zenmd: "+w)
		}
	}
	if w := folderAgentsWarning(cwd); w != "" {
		fmt.Fprintln(stderr, "zenmd: "+w)
	}
	found, err := agents.List(cfg)
	if err != nil {
		return fail(stderr, err)
	}
	store := agents.NewStore(filepath.Dir(gp))

	if list {
		if len(found) == 0 {
			fmt.Fprintln(stdout, "No agents are set up. Add one under agents: in "+gp+" (zenmd ask --help).")
			return 0
		}
		def, _ := agents.Pick(cfg, "")
		for _, a := range found {
			note := "found"
			if a.Endpoint != "" { // a server on this Mac: whether it answers, not whether a program is there
				note = "No server at " + a.Endpoint
				if agents.CheckServer(context.Background(), a) {
					note = "Server answering"
				}
			} else if a.Found == "" {
				note = "not found"
			}
			if a.ID == def.ID {
				note += ", default"
			}
			fmt.Fprintf(stdout, "%-12s %s  (%s)\n", a.ID, a.Command(), note)
		}
		return 0
	}

	if len(found) == 0 {
		return fail(stderr, errors.New("No agents are set up. Add one under agents: in "+gp+" (zenmd ask --help)"))
	}
	agent, err := agents.Pick(cfg, agentID)
	if err != nil {
		return fail(stderr, err)
	}

	r := agents.Request{Title: title}
	explainOrFix := len(words) == 1 && (words[0] == "explain" || words[0] == "fix")
	editing := len(words) > 0 && words[0] == "edit"
	inserting := len(words) > 0 && words[0] == "insert"
	if havePage && explainOrFix {
		return fail(stderr, usageError("--page goes with a question or edit, not with explain or fix"))
	}
	if (editing || inserting) && len(words) == 1 {
		return fail(stderr, usageError(`zenmd ask `+words[0]+` needs the instruction (zenmd ask `+words[0]+` "tidy the headings")`))
	}
	if (section != "" || lines != "") && !(editing && havePage) {
		return fail(stderr, usageError("--section and --lines go with edit and --page"))
	}
	if section != "" && lines != "" {
		return fail(stderr, usageError("give --section or --lines, not both"))
	}
	if lineArg != "" && !inserting {
		return fail(stderr, usageError("--line goes with insert"))
	}
	if inserting && (!havePage || lineArg == "") {
		return fail(stderr, usageError("zenmd ask insert needs --page <file.md> and --line <n>"))
	}
	if diff && !((editing || inserting) && havePage) {
		return fail(stderr, usageError("--diff goes with edit or insert and --page"))
	}
	var assist *assistPage // the folder's session and the page's text, for edit and insert on a page
	var from, to, at int   // the lines of a partial edit; the line of an insert
	switch {
	case explainOrFix:
		r.Action = words[0]
	case editing:
		r.Action, r.Instruction = agents.ActionEdit, strings.Join(words[1:], " ")
	case inserting:
		r.Action, r.Instruction = agents.ActionInsert, strings.Join(words[1:], " ")
	default:
		r.Action, r.Question = "ask", strings.Join(words, " ")
	}
	if havePage && (editing || inserting) {
		// The page's own text: whole, never cut (a page over the limit is refused by edit, spliced by section or lines).
		var err error
		if assist, err = openAssistPage(page, cwd, stderr); err != nil {
			return fail(stderr, err)
		}
		defer assist.close()
		name := filepath.Base(assist.abs)
		src := assist.src
		switch {
		case inserting:
			n, err := strconv.Atoi(strings.TrimSpace(lineArg))
			if err != nil || n < 1 || n > agents.LineCount(src) {
				return fail(stderr, usageError(fmt.Sprintf("Line %s is outside %s", lineArg, name)))
			}
			at = n
			sf, st, _ := agents.SectionAt(src, n)
			ctx, _ := agents.Lines(src, sf, st)
			r.Text, r.Line = ctx, n
		case section != "":
			var err error
			if from, to, err = agents.FindSection(src, section); err != nil {
				return fail(stderr, usageError(fmt.Sprintf("No section %q in %s", strings.TrimLeft(strings.TrimSpace(section), "# "), name)))
			}
			r.Text, _ = agents.Lines(src, from, to)
			r.Target = "section"
		case lines != "":
			a, b, ok := strings.Cut(lines, "-")
			var err1, err2, err3 error
			var text string
			from, err1 = strconv.Atoi(strings.TrimSpace(a))
			to, err2 = strconv.Atoi(strings.TrimSpace(b))
			if text, err3 = agents.Lines(src, from, to); !ok || err1 != nil || err2 != nil || err3 != nil {
				return fail(stderr, usageError(fmt.Sprintf("Lines %s are outside %s", lines, name)))
			}
			r.Text, r.Target = text, "section"
		default:
			r.Text, r.Whole = src, true
		}
		assist.from, assist.to = from, to
		assist.fill(&r)
	} else if havePage {
		// A question about a page: no selected text. The page is cut at the limit, and the path is never sent.
		src, err := readPage(page, cwd)
		if err != nil {
			return fail(stderr, err)
		}
		r.Action, r.Page = agents.ActionChat, src
		if utf8.RuneCountInString(src) > agents.MaxPage {
			fmt.Fprintf(stderr, "zenmd: the page has more than 48,000 characters; only the first 48,000 are sent.\n")
		}
	} else {
		// Read a little more than the limit, so that a text that is too long is told so rather than cut.
		text, err := io.ReadAll(io.LimitReader(stdin, int64(agents.MaxText)*4+8))
		if err != nil {
			return fail(stderr, fmt.Errorf("could not read the text: %v", err))
		}
		r.Text = strings.ToValidUTF8(string(bytes.TrimPrefix(text, []byte("\xEF\xBB\xBF"))), "\uFFFD")
		if utf8.RuneCountInString(r.Text) > agents.MaxText {
			// Prompt says it with the count; the text may have been cut by the read, so give the limit only.
			r.Text = strings.Repeat("x", agents.MaxText+1)
		}
	}
	prompt, err := agents.Prompt(r)
	if err != nil {
		if !havePage && strings.TrimSpace(r.Text) == "" {
			return fail(stderr, errors.New("There is no text to send: give it on standard input (echo text | zenmd ask explain)"))
		}
		return fail(stderr, err)
	}
	if !agent.Usable() {
		return fail(stderr, fmt.Errorf("The program of the agent %s was not found (%s). Install it, or give its full path in config.yml.", agent.ID, agent.Command()))
	}

	if !yes && !store.Allowed(agent) {
		question := fmt.Sprintf("zenmd will run the agent %s:\n  %s\n\nand send it this text, which it may pass to its provider:\n\n%s\n"+
			"Allow it, and remember the permission? [y/N] ", agent.ID, agent.Command(), indent(prompt))
		if agent.Endpoint != "" {
			model := "the model the server was started with"
			if agent.Model != "" {
				model = "the model " + agent.Model
			}
			question = fmt.Sprintf("zenmd will ask the agent %s, a model server on this Mac:\n  %s\n\nand send it this text, using %s. The text goes to that server on this Mac and nowhere else:\n\n%s\n"+
				"Allow it, and remember the permission? [y/N] ", agent.ID, agent.Endpoint, model, indent(prompt))
		}
		ok, err := askTerminal(question)
		if err != nil {
			return fail(stderr, fmt.Errorf("The agent %s has not been allowed, and zenmd cannot ask (%v). Allow it in Zenmark's Settings › Agents, or give --yes to send this once.", agent.ID, err))
		}
		if !ok {
			return fail(stderr, fmt.Errorf("The agent %s was not allowed, so nothing was sent.", agent.ID))
		}
		if err := store.Allow(agent); err != nil {
			return fail(stderr, err)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	var answer bytes.Buffer
	if err := agents.Ask(ctx, agent, r, &answer); err != nil {
		return fail(stderr, err)
	}
	out := answer.String()
	if editing || inserting {
		out = agents.CleanReplacement(out)
		if strings.TrimSpace(out) == "" {
			return fail(stderr, errors.New("The agent printed no new text."))
		}
	}
	if assist != nil {
		// The whole new page; the problems it adds go to standard error. The file is never written.
		switch {
		case inserting:
			out, _ = agents.InsertAfterLine(assist.src, at, out)
		case section != "" || lines != "":
			out, _ = agents.ReplaceLines(assist.src, from, to, out)
		}
		if note := assist.check(out); note != "" {
			fmt.Fprintln(stderr, "zenmd: "+note)
		}
	}
	if diff && assist != nil {
		// The change as a patch: the file name only, never the path.
		fmt.Fprint(stdout, unifiedDiff(filepath.Base(assist.abs), assist.src, out))
		return 0
	}
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	fmt.Fprint(stdout, out)
	return 0
}

// unifiedDiff is the change from before to after as a unified diff of the file `name` (--- a/name, +++ b/name, three lines of
// context) that `git apply` and `patch -p1` take; "" when the texts are the same. A last line without a line end is marked
// as git does, and counts as another line when only its line end differs.
func unifiedDiff(name, before, after string) string {
	if before == after {
		return ""
	}
	type file struct {
		keys, lines []string
		noEOL       bool
	}
	read := func(s string) file {
		var f file
		if s == "" {
			return f
		}
		f.noEOL = !strings.HasSuffix(s, "\n")
		f.lines = strings.Split(strings.TrimSuffix(s, "\n"), "\n")
		f.keys = append([]string(nil), f.lines...)
		if f.noEOL {
			f.keys[len(f.keys)-1] += "\x00no newline"
		}
		return f
	}
	a, b := read(before), read(after)
	// The edit script: shared start and end, then the longest common run of the middle.
	lo := 0
	for lo < len(a.keys) && lo < len(b.keys) && a.keys[lo] == b.keys[lo] {
		lo++
	}
	ea, eb := len(a.keys), len(b.keys)
	for ea > lo && eb > lo && a.keys[ea-1] == b.keys[eb-1] {
		ea--
		eb--
	}
	type op struct {
		kind byte // ' ', '-', '+'
		i, j int  // lines of a and b it is at
	}
	var ops []op
	for k := 0; k < lo; k++ {
		ops = append(ops, op{' ', k, k})
	}
	x, y := a.keys[lo:ea], b.keys[lo:eb]
	if len(x)*len(y) > 4_000_000 || len(x) == 0 || len(y) == 0 {
		for k := range x {
			ops = append(ops, op{'-', lo + k, 0})
		}
		for k := range y {
			ops = append(ops, op{'+', 0, lo + k})
		}
	} else {
		w := len(y) + 1
		t := make([]int32, (len(x)+1)*w)
		for i := len(x) - 1; i >= 0; i-- {
			for j := len(y) - 1; j >= 0; j-- {
				if x[i] == y[j] {
					t[i*w+j] = t[(i+1)*w+j+1] + 1
				} else {
					t[i*w+j] = max(t[(i+1)*w+j], t[i*w+j+1])
				}
			}
		}
		i, j := 0, 0
		for i < len(x) || j < len(y) {
			switch {
			case i < len(x) && j < len(y) && x[i] == y[j]:
				ops = append(ops, op{' ', lo + i, lo + j})
				i++
				j++
			case j < len(y) && (i == len(x) || t[i*w+j+1] > t[(i+1)*w+j]):
				ops = append(ops, op{'+', 0, lo + j})
				j++
			default:
				ops = append(ops, op{'-', lo + i, 0})
				i++
			}
		}
	}
	for k := 0; ea+k < len(a.keys); k++ {
		ops = append(ops, op{' ', ea + k, eb + k})
	}
	// Hunks: each change with three lines around it; changes closer than that share one.
	const ctx = 3
	var out strings.Builder
	fmt.Fprintf(&out, "--- a/%s\n+++ b/%s\n", name, name)
	for n := 0; n < len(ops); {
		for n < len(ops) && ops[n].kind == ' ' {
			n++
		}
		if n >= len(ops) {
			break
		}
		start := max(0, n-ctx)
		end := n
		for end < len(ops) {
			if ops[end].kind != ' ' {
				end++
				continue
			}
			gap := 0
			for end+gap < len(ops) && ops[end+gap].kind == ' ' {
				gap++
			}
			if end+gap >= len(ops) || gap > 2*ctx {
				end += min(gap, ctx)
				break
			}
			end += gap
		}
		var oldN, newN int
		var body strings.Builder
		for _, o := range ops[start:end] {
			switch o.kind {
			case ' ':
				oldN++
				newN++
				body.WriteString(" " + a.lines[o.i] + "\n")
				if o.i == len(a.lines)-1 && a.noEOL && b.noEOL {
					body.WriteString("\\ No newline at end of file\n")
				}
			case '-':
				oldN++
				body.WriteString("-" + a.lines[o.i] + "\n")
				if o.i == len(a.lines)-1 && a.noEOL {
					body.WriteString("\\ No newline at end of file\n")
				}
			case '+':
				newN++
				body.WriteString("+" + b.lines[o.j] + "\n")
				if o.j == len(b.lines)-1 && b.noEOL {
					body.WriteString("\\ No newline at end of file\n")
				}
			}
		}
		// The first line of each side: after the lines of that side before the hunk; where a side has no line in it, the line before.
		oldAt, newAt := 0, 0
		for _, o := range ops[:start] {
			if o.kind != '+' {
				oldAt++
			}
			if o.kind != '-' {
				newAt++
			}
		}
		if oldN > 0 {
			oldAt++
		}
		if newN > 0 {
			newAt++
		}
		fmt.Fprintf(&out, "@@ -%s +%s @@\n%s", span(oldAt, oldN), span(newAt, newN), body.String())
		n = end
	}
	return out.String()
}

// span is the "start,count" of a hunk header; a count of 1 is just the start.
func span(start, n int) string {
	if n == 1 {
		return strconv.Itoa(start)
	}
	return fmt.Sprintf("%d,%d", start, n)
}

// assistPage is the page of an edit or an insert with the session of its folder: the source of the guide and the facts, and of
// the check of the new page.
type assistPage struct {
	s        *session.Session
	abs, rel string
	src      string
	from, to int
}

// maxAssistPage is the largest page edit and insert read; the page is spliced whole, so it is never cut.
const maxAssistPage = 8 << 20

// openAssistPage reads the page at path (relative to cwd) and opens the folder it is in, as the app does. A folder that
// cannot be opened is said on stderr and the page is then edited without a guide and facts.
func openAssistPage(path, cwd string, stderr io.Writer) (*assistPage, error) {
	abs := path
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(cwd, abs)
	}
	abs = filepath.Clean(abs)
	f, err := os.Open(abs)
	if err != nil {
		return nil, fmt.Errorf("could not read the page %s: %v", filepath.Base(abs), errors.Unwrap(err))
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("the page %s is not a file", filepath.Base(abs))
	}
	b, err := io.ReadAll(io.LimitReader(f, maxAssistPage+1))
	if err != nil || len(b) > maxAssistPage {
		return nil, fmt.Errorf("the page %s is too large to edit here", filepath.Base(abs))
	}
	a := &assistPage{abs: abs, src: strings.ToValidUTF8(string(bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF"))), "\uFFFD")}
	dir, _ := findRoot(filepath.Dir(abs))
	rel, err := filepath.Rel(dir, abs)
	if err != nil || !isMarkdown(abs) {
		return a, nil // not a page of a folder: no guide, no facts
	}
	gp, _ := config.GlobalPath()
	s := session.New(session.Options{GlobalPath: gp, Version: Version})
	if err := s.Open(dir); err != nil {
		s.Close()
		fmt.Fprintf(stderr, "zenmd: the folder could not be read, so the guide and the facts are left out: %v\n", err)
		return a, nil
	}
	a.s, a.rel = s, filepath.ToSlash(rel)
	return a, nil
}

func (a *assistPage) close() {
	if a.s != nil {
		a.s.Close()
	}
}

// fill puts the guide and the facts of the page into the request.
func (a *assistPage) fill(r *agents.Request) {
	if a.s == nil {
		return
	}
	r.Guide = a.s.AssistPlugins(a.rel, a.src)
	if f, err := a.s.AssistFacts(a.rel, a.src, a.from, a.to); err == nil {
		r.Facts = &f
	}
}

// check says which problems the new page has that the old one had not, and how many it fixed ("" when none, or when the
// check cannot be made).
func (a *assistPage) check(page string) string {
	if a.s == nil {
		return ""
	}
	res, err := a.s.AssistCheck(a.rel, a.src, page)
	if err != nil {
		return ""
	}
	return agents.CheckText(res.New, res.Fixed)
}

// readPage is the source of the page at path (relative to cwd): a regular file, read up to a little more than the limit so
// that a page that is too long is cut by Prompt, and never the whole of a huge file.
func readPage(path, cwd string) (string, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("could not read the page %s: %v", filepath.Base(path), errors.Unwrap(err))
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return "", fmt.Errorf("the page %s is not a file", filepath.Base(path))
	}
	b, err := io.ReadAll(io.LimitReader(f, int64(agents.MaxPage)*4+8))
	if err != nil {
		return "", fmt.Errorf("could not read the page %s: %v", filepath.Base(path), err)
	}
	return strings.ToValidUTF8(string(bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF"))), "\uFFFD"), nil
}

// folderAgentsWarning says that the folder's .zenmd.yml has an agents: key, which is ignored.
func folderAgentsWarning(cwd string) string {
	rootDir := root(cwd)
	if rootDir == "" {
		return ""
	}
	c := config.Load("", rootDir)
	for _, w := range c.Warnings() {
		if strings.Contains(w, "agents") {
			return w
		}
	}
	return ""
}

func indent(s string) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	for i, l := range lines {
		lines[i] = "    " + l
	}
	return strings.Join(lines, "\n") + "\n"
}
