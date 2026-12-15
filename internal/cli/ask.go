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
	"strings"
	"unicode/utf8"

	"github.com/zenmark-org/zenmd/engine/agents"
	"github.com/zenmark-org/zenmd/engine/config"
)

const askUsage = `Usage: zenmd ask explain|fix [--agent <id>] [--title <text>] [--yes]
       zenmd ask edit "<instruction>" [--page <file.md>] [--agent <id>] [--title <text>] [--yes]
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
  question    anything else is a question about the text; "explain", "fix" and "edit" are the actions
  --page      ask the question with this page as context (a markdown file; its first 48,000 characters are sent, its
              path is not); the text on standard input is not read. The question is at most 4,000 characters.
              With edit, this file's whole text is the text to change: a page of more than 48,000 characters is refused,
              never cut, and the file is never written.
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
	var agentID, title, page string
	var havePage, yes, list bool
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
	if list && (len(words) > 0 || agentID != "" || title != "" || yes || havePage) {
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
	if havePage && explainOrFix {
		return fail(stderr, usageError("--page goes with a question or edit, not with explain or fix"))
	}
	if editing && len(words) == 1 {
		return fail(stderr, usageError(`zenmd ask edit needs the instruction (zenmd ask edit "tidy the headings")`))
	}
	switch {
	case explainOrFix:
		r.Action = words[0]
	case editing:
		r.Action, r.Instruction = agents.ActionEdit, strings.Join(words[1:], " ")
	default:
		r.Action, r.Question = "ask", strings.Join(words, " ")
	}
	if havePage && editing {
		// The page's own text is what is changed: whole, never cut. Prompt refuses one over the limit.
		src, err := readPage(page, cwd)
		if err != nil {
			return fail(stderr, err)
		}
		r.Text, r.Whole = src, true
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
	if editing {
		out = agents.CleanReplacement(out)
		if strings.TrimSpace(out) == "" {
			return fail(stderr, errors.New("The agent printed no new text."))
		}
	}
	if !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	fmt.Fprint(stdout, out)
	return 0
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
