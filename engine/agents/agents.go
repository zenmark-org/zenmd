package agents

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zenmark-org/zenmd/engine/config"
)

// MaxText is the longest selection that is sent, in characters.
const MaxText = 8000

// PresetClaude is the preset that runs Claude Code in print mode, with no tools.
const PresetClaude = "claude"

// Agent is one command-line agent of config.yml.
type Agent struct {
	ID     string
	Run    []string // the program and its arguments, as written (the preset's for a preset)
	Env    []string // names of the extra variables to pass
	Found  string   // the program's full path, "" when it is missing
	Preset string   // "claude" for the preset, which prints JSON lines; "" for a program that prints plain text

	// An agent that is a model server on this Mac (phase 2c): its address, as config.ValidEndpoint gives it, and the model
	// to ask for ("" is the one the server was started with). It has no Run, Env or Found: nothing is started.
	Endpoint string
	Model    string
	// MaxTokens is max_tokens: of the agent (0 = not set; the request then asks for DefaultMaxTokens).
	MaxTokens int
}

// Agent kinds, as AgentInfo gives them.
const (
	KindPreset   = "preset"
	KindRun      = "run"
	KindEndpoint = "endpoint"
)

// Kind is "preset", "run" or "endpoint".
func (a Agent) Kind() string {
	switch {
	case a.Endpoint != "":
		return KindEndpoint
	case a.Preset != "":
		return KindPreset
	}
	return KindRun
}

// Usable reports whether there is something to run or ask: a program that was found, or a server's address.
func (a Agent) Usable() bool { return a.Endpoint != "" || a.Found != "" }

// PresetRun is the command of a preset, nil for a name that is not one. The claude preset runs Claude Code with no
// tools, no MCP servers, no slash commands and no saved session, and with output it can be read from as it comes.
func PresetRun(name string) []string {
	if name != PresetClaude {
		return nil
	}
	return []string{"claude", "-p", "--restricted", "--tools", "", "--strict-mcp-config", "--disable-slash-commands",
		"--no-session-persistence", "--output-format", "stream-json", "--include-partial-messages", "--verbose"}
}

func homeDir() string {
	h, _ := os.UserHomeDir()
	return h
}

// List is the agents of config.yml, sorted by id, each with its program looked up. Agents set in a folder's .zenmd.yml
// are not there: the config ignores them.
func List(c *config.Config) ([]Agent, error) {
	home := homeDir()
	path := os.Getenv("PATH")
	var out []Agent
	for _, cmd := range c.Agents().Commands {
		a := Agent{ID: cmd.ID, Env: slices.Clone(cmd.Env), Preset: cmd.Preset}
		if cmd.Endpoint != "" {
			a.Endpoint, a.Model, a.MaxTokens = cmd.Endpoint, cmd.Model, cmd.MaxTokens
			out = append(out, a)
			continue
		}
		if cmd.Preset != "" {
			a.Run = PresetRun(cmd.Preset)
		} else {
			a.Run = slices.Clone(cmd.Run)
		}
		if len(a.Run) == 0 {
			return nil, fmt.Errorf("agent %s has no command", cmd.ID)
		}
		a.Found = Find(a.Run[0], path, home)
		out = append(out, a)
	}
	return out, nil
}

// Pick is the agent with the id; "" is the default one: agents.default, else the first by id.
func Pick(c *config.Config, id string) (Agent, error) {
	list, err := List(c)
	if err != nil {
		return Agent{}, err
	}
	if len(list) == 0 {
		return Agent{}, errors.New("No agents are set up. Add one under agents: in config.yml.")
	}
	if id == "" {
		id = c.Agents().Default
	}
	if id == "" {
		return list[0], nil
	}
	for _, a := range list {
		if a.ID == id {
			return a, nil
		}
	}
	names := make([]string, len(list))
	for i, a := range list {
		names[i] = a.ID
	}
	return Agent{}, fmt.Errorf("There is no agent %q (the agents are %s).", id, strings.Join(names, ", "))
}

// LookupDirs are the folders a program is looked up in: PATH, then ~/.local/bin, /opt/homebrew/bin and /usr/local/bin,
// because an app started from Finder has a short PATH. A relative PATH entry is not used.
func LookupDirs(path, home string) []string {
	var dirs []string
	add := func(d string) {
		if filepath.IsAbs(d) && !slices.Contains(dirs, d) {
			dirs = append(dirs, filepath.Clean(d))
		}
	}
	for _, d := range filepath.SplitList(path) {
		add(d)
	}
	if home != "" {
		add(filepath.Join(home, ".local", "bin"))
	}
	add("/opt/homebrew/bin")
	add("/usr/local/bin")
	return dirs
}

// Find is the full path of the program name: a name is looked up in LookupDirs, a full path is checked as it is. A path
// that is not complete (it has a slash and does not start with one) is not looked for. "" when it is not there or cannot run.
func Find(name, path, home string) string {
	if name == "" || strings.ContainsRune(name, 0) {
		return ""
	}
	if strings.ContainsRune(name, filepath.Separator) {
		if filepath.IsAbs(name) && runnable(name) {
			return name
		}
		return ""
	}
	if name == "." || name == ".." {
		return ""
	}
	for _, d := range LookupDirs(path, home) {
		if p := filepath.Join(d, name); runnable(p) {
			return p
		}
	}
	return ""
}

func runnable(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular() && fi.Mode().Perm()&0o111 != 0
}

// Command is the agent's command as it is shown to the user: the program's full path (the name when it was not found), its
// arguments and the names of its extra variables.
func (a Agent) Command() string {
	if a.Endpoint != "" {
		if a.Model != "" {
			return a.Endpoint + " (model " + a.Model + ")"
		}
		return a.Endpoint
	}
	prog := a.Found
	if prog == "" && len(a.Run) > 0 {
		prog = a.Run[0]
	}
	parts := []string{quoteArg(prog)}
	if len(a.Run) > 1 {
		for _, arg := range a.Run[1:] {
			parts = append(parts, quoteArg(arg))
		}
	}
	s := strings.Join(parts, " ")
	if len(a.Env) > 0 {
		s += " (env: " + strings.Join(a.Env, ", ") + ")"
	}
	return s
}

func quoteArg(s string) string {
	if s != "" && !strings.ContainsAny(s, " \t\n'\"\\$`") {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Environ is what the agent sees: HOME, USER, TMPDIR and LANG as they are, PATH with the lookup folders added (so an
// agent that is a script finds its interpreter), and the variables named in env:. Nothing else of the parent's.
func Environ(a Agent) []string {
	var env []string
	for _, k := range []string{"HOME", "USER", "TMPDIR", "LANG"} {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	env = append(env, "PATH="+strings.Join(LookupDirs(os.Getenv("PATH"), homeDir()), string(os.PathListSeparator)))
	for _, k := range a.Env {
		if slices.Contains([]string{"HOME", "USER", "TMPDIR", "LANG", "PATH"}, k) {
			continue
		}
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	return env
}
