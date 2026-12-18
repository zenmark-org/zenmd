package config

import (
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// agents: is the command-line agents the user has installed (ui/selection-menu, phase 2): the selection menu's Explain,
// Fix and Ask run one of them. Only config.yml sets them, so that opening a folder never decides what is run: the key in
// a folder's .zenmd.yml is ignored with a warning.
//
//	agents:
//	  default: claude
//	  commands:
//	    claude: { preset: claude }
//	    local:  { run: [/opt/homebrew/bin/my-agent, --stdin], env: [MY_AGENT_HOME] }
//	    mlx:    { endpoint: http://127.0.0.1:8080, model: mlx-community/Qwen3-4B-4bit }

// AgentCommand is one agent as config.yml sets it: a known preset, or the program and its arguments (Run) and the names
// of the extra environment variables it may see (Env), or (phase 2c) the address of a model server on this Mac (Endpoint,
// without a trailing slash or /v1) and the model to ask it for (Model, optional). Which presets exist, and what they run,
// is engine/agents'.
type AgentCommand struct {
	ID       string
	Preset   string
	Run      []string
	Env      []string
	Endpoint string
	Model    string
	// MaxTokens is the most tokens a model server is asked for (max_tokens:, 256 to 131072); 0 is not set (agents use 8192).
	MaxTokens int
}

// AgentSettings are the agents of config.yml, by id; Default is the id the menu uses ("" when none is named).
type AgentSettings struct {
	Default  string
	Commands []AgentCommand
}

// agentPresets are the presets a command may name.
var agentPresets = map[string]bool{"claude": true}

var (
	agentID  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$`)
	envName  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
	maxArgs  = 64
	maxAgent = 32
)

// Agents returns the agents of config.yml, sorted by id.
func (c *Config) Agents() AgentSettings {
	if c == nil {
		return AgentSettings{}
	}
	out := AgentSettings{Default: c.agents.Default}
	for _, a := range c.agents.Commands {
		a.Run = append([]string(nil), a.Run...)
		a.Env = append([]string(nil), a.Env...)
		out.Commands = append(out.Commands, a)
	}
	return out
}

func parseAgents(v any, warn func(string, ...any)) AgentSettings {
	if v == nil {
		return AgentSettings{}
	}
	m, ok := v.(map[string]any)
	if !ok {
		warn("agents must be a mapping with default and commands; the key is ignored")
		return AgentSettings{}
	}
	var out AgentSettings
	for k := range m {
		if k != "default" && k != "commands" {
			warn("agents: unknown key %q", k)
		}
	}
	cmds, _ := m["commands"].(map[string]any)
	if c, present := m["commands"]; present && c != nil && cmds == nil {
		warn("agents.commands must be a mapping of an id to a command")
	}
	ids := make([]string, 0, len(cmds))
	for id := range cmds {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if len(out.Commands) >= maxAgent {
			warn("agents: only %d agents are read", maxAgent)
			break
		}
		if !agentID.MatchString(id) {
			warn("agents.commands: %q is not an id (letters, digits, . _ -)", id)
			continue
		}
		if a, ok := parseAgent(id, cmds[id], warn); ok {
			out.Commands = append(out.Commands, a)
		}
	}
	if d, present := m["default"]; present && d != nil {
		name, _ := d.(string)
		found := false
		for _, a := range out.Commands {
			found = found || a.ID == name
		}
		if found {
			out.Default = name
		} else {
			warn("agents.default must name one of the commands; it is ignored")
		}
	}
	return out
}

// The range max_tokens: may have.
const (
	MinMaxTokens = 256
	MaxMaxTokens = 131072
)

// tokenLimit reads a max_tokens: value: a whole number in range.
func tokenLimit(v any) (int, bool) {
	var n int
	switch x := v.(type) {
	case int:
		n = x
	case int64:
		n = int(x)
	case uint64:
		if x > MaxMaxTokens {
			return 0, false
		}
		n = int(x)
	case float64:
		if x != float64(int(x)) {
			return 0, false
		}
		n = int(x)
	default:
		return 0, false
	}
	return n, n >= MinMaxTokens && n <= MaxMaxTokens
}

// maxModel is the longest model name that is read.
const maxModel = 200

// ValidEndpoint checks the address of a model server and returns it as it is used: this Mac only (behaviour 47). It is
// http:// with the host localhost, 127.0.0.1 or [::1], a port, no path other than an optional /v1, and no user, query or
// fragment. The base has no trailing slash and no /v1. A wrong address gives the name of the rule it breaks.
func ValidEndpoint(addr string) (base, rule string) {
	if addr == "" || strings.TrimSpace(addr) != addr || strings.ContainsFunc(addr, func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return "", "the address must be text such as http://127.0.0.1:8080"
	}
	if strings.Contains(addr, "#") {
		return "", "the address has no fragment"
	}
	if strings.Contains(addr, "?") {
		return "", "the address has no query"
	}
	u, err := url.Parse(addr)
	if err != nil {
		return "", "the address must be text such as http://127.0.0.1:8080"
	}
	if u.Scheme != "http" {
		return "", "the address must start with http:// (a server on this Mac, not https://)"
	}
	if u.User != nil || strings.Contains(u.Host, "@") {
		return "", "the address has no user"
	}
	host := strings.ToLower(u.Hostname())
	if host != "localhost" && host != "127.0.0.1" && host != "::1" {
		return "", "the address must be on this Mac: the host is localhost, 127.0.0.1 or [::1]"
	}
	port := u.Port()
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != port {
		return "", "the address needs a port, such as :8080"
	}
	switch u.Path {
	case "", "/", "/v1", "/v1/":
	default:
		return "", "the address has no path other than /v1"
	}
	h := host
	if host == "::1" {
		h = "[::1]"
	}
	return "http://" + h + ":" + port, ""
}

func parseAgent(id string, v any, warn func(string, ...any)) (AgentCommand, bool) {
	bad := func(why string) (AgentCommand, bool) {
		warn("agents.commands.%s %s; it is ignored", id, why)
		return AgentCommand{}, false
	}
	m, ok := v.(map[string]any)
	if !ok {
		return bad("must be a mapping with preset:, run: or endpoint:")
	}
	for k := range m {
		if k != "preset" && k != "run" && k != "env" && k != "endpoint" && k != "model" && k != "max_tokens" {
			return bad(fmt.Sprintf("has the unknown key %q", k))
		}
	}
	a := AgentCommand{ID: id}
	preset, hasPreset := m["preset"]
	run, hasRun := m["run"]
	endpoint, hasEndpoint := m["endpoint"]
	_, hasModel := m["model"]
	mt, hasMax := m["max_tokens"]
	_, hasEnv := m["env"]
	kinds := 0
	for _, has := range []bool{hasPreset, hasRun, hasEndpoint} {
		if has {
			kinds++
		}
	}
	if kinds > 1 {
		return bad("has more than one of preset:, run: and endpoint: (an agent has exactly one of them)")
	}
	if hasModel && !hasEndpoint {
		return bad("has model:, which only goes with endpoint:")
	}
	if hasMax && !hasEndpoint {
		return bad("has max_tokens:, which only goes with endpoint:")
	}
	if hasEndpoint && hasEnv {
		return bad("has env:, which does not go with endpoint: (nothing is started, so there is no environment)")
	}
	switch {
	case hasEndpoint:
		addr, _ := endpoint.(string)
		base, rule := ValidEndpoint(addr)
		if rule != "" {
			return bad("has an endpoint: that is not allowed: " + rule)
		}
		a.Endpoint = base
		if mv, ok := m["model"]; ok && mv != nil {
			name, isText := mv.(string)
			if !isText || strings.TrimSpace(name) == "" || len(name) > maxModel || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || r == 0x7f }) {
				return bad("needs model: to be a name on one line")
			}
			a.Model = name
		}
		if hasMax && mt != nil {
			if n, ok := tokenLimit(mt); ok {
				a.MaxTokens = n
			} else {
				warn("agents.commands.%s has max_tokens: that is not a whole number from %d to %d; it is ignored", id, MinMaxTokens, MaxMaxTokens)
			}
		}
	case hasPreset:
		name, _ := preset.(string)
		if !agentPresets[name] {
			return bad(fmt.Sprintf("names the preset %q, which does not exist (claude)", fmt.Sprint(preset)))
		}
		a.Preset = name
	case hasRun:
		list, ok := run.([]any)
		if !ok || len(list) == 0 || len(list) > maxArgs {
			return bad("needs run: as a list with the program first")
		}
		for _, x := range list {
			s, ok := x.(string)
			if !ok || strings.ContainsRune(s, 0) {
				return bad("needs run: to be a list of text")
			}
			a.Run = append(a.Run, s)
		}
		if strings.TrimSpace(a.Run[0]) == "" {
			return bad("has no program in run:")
		}
	default:
		return bad("needs preset:, run: or endpoint:")
	}
	if e, present := m["env"]; present && e != nil {
		list, ok := e.([]any)
		if !ok || len(list) > maxArgs {
			return bad("needs env: to be a list of variable names")
		}
		for _, x := range list {
			s, ok := x.(string)
			if !ok || !envName.MatchString(s) {
				return bad("has a name in env: that is not a variable name")
			}
			a.Env = append(a.Env, s)
		}
	}
	return a, true
}

// SetAgentDefault sets agents.default in the text of config.yml and returns the new file. Only that line changes:
// comments, other keys and their order, line endings and a BOM stay. A file this cannot edit safely (invalid YAML, agents
// written in flow style or as an alias) is an error, and the caller writes nothing.
func SetAgentDefault(src []byte, id string) ([]byte, error) {
	if !agentID.MatchString(id) {
		return nil, fmt.Errorf("%q is not an agent id", id)
	}
	bom, text := "", string(src)
	if strings.HasPrefix(text, "\xEF\xBB\xBF") {
		bom, text = text[:3], text[3:]
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return nil, errors.New("the settings file is not valid YAML; edit it by hand")
	}
	lines := splitLines(text)
	eol := "\n"
	for _, l := range lines {
		if l.end != "" {
			eol = l.end
			break
		}
	}
	nl := func(l fmLine) string {
		if l.end == "" {
			return eol
		}
		return l.end
	}
	appendLines := func(add ...fmLine) []fmLine {
		out := append([]fmLine(nil), lines...)
		if n := len(out); n > 0 && out[n-1].end == "" {
			out[n-1].end = eol
		}
		return append(out, add...)
	}
	newBlock := []fmLine{{"agents:", eol}, {"  default: " + id, eol}}

	var out []fmLine
	switch {
	case len(doc.Content) == 0:
		out = appendLines(newBlock...)
	case doc.Content[0].Kind != yaml.MappingNode:
		return nil, errors.New("the settings file must be a mapping of settings; edit it by hand")
	default:
		top := doc.Content[0]
		var key, val *yaml.Node
		for i := 0; i+1 < len(top.Content); i += 2 {
			if top.Content[i].Value == "agents" {
				key, val = top.Content[i], top.Content[i+1]
			}
		}
		if key == nil {
			out = appendLines(newBlock...)
			break
		}
		if val.Kind == yaml.AliasNode || val.Anchor != "" || key.Anchor != "" {
			return nil, errors.New("agents in the settings file uses an alias; edit it by hand")
		}
		at := key.Line - 1
		if at < 0 || at >= len(lines) {
			return nil, errors.New("could not place agents in the settings file; edit it by hand")
		}
		switch {
		case val.Kind == yaml.ScalarNode && val.Tag == "!!null":
			out = append([]fmLine(nil), lines...)
			out[at] = fmLine{"agents:", nl(lines[at])}
			out = splice(out, at+1, at+1, []fmLine{{"  default: " + id, eol}})
		case val.Kind == yaml.MappingNode && val.Style&yaml.FlowStyle == 0:
			indent := "  "
			if len(val.Content) > 0 {
				indent = strings.Repeat(" ", val.Content[0].Column-1)
			}
			for i := 0; i+1 < len(val.Content); i += 2 {
				k, v := val.Content[i], val.Content[i+1]
				if k.Value != "default" {
					continue
				}
				if v.Kind != yaml.ScalarNode || v.Anchor != "" || v.Line != k.Line {
					return nil, errors.New("agents.default in the settings file is not a simple value; edit it by hand")
				}
				if v.Value == id {
					return src, nil
				}
				d := k.Line - 1
				if d < 0 || d >= len(lines) {
					return nil, errors.New("could not place agents.default in the settings file; edit it by hand")
				}
				_, rest, _ := strings.Cut(lines[d].text, ":")
				_, comment := splitComment(rest)
				out = append([]fmLine(nil), lines...)
				out[d] = fmLine{indent + "default: " + id + comment, lines[d].end}
				break
			}
			if out == nil {
				out = splice(append([]fmLine(nil), lines...), at+1, at+1, []fmLine{{indent + "default: " + id, eol}})
			}
		default:
			return nil, errors.New("agents in the settings file must be a mapping written over several lines; edit it by hand")
		}
	}
	result := bom + joinLines(out)
	if err := checkAgentEdit(text, result[len(bom):], id); err != nil {
		return nil, err
	}
	return []byte(result), nil
}

// checkAgentEdit decodes both texts and requires the only difference to be agents.default.
func checkAgentEdit(before, after, id string) error {
	b, err := decodeMap([]byte(before))
	if err != nil {
		return errors.New("the settings file is not valid YAML; edit it by hand")
	}
	a, err := decodeMap([]byte(after))
	if err != nil {
		return errors.New("the change would make the settings file invalid; edit it by hand")
	}
	if b == nil {
		b = map[string]any{}
	}
	if a == nil {
		a = map[string]any{}
	}
	m, _ := b["agents"].(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	m["default"] = id
	b["agents"] = m
	if !reflect.DeepEqual(a, b) {
		return errors.New("the change to the settings file could not be made safely; edit it by hand")
	}
	return nil
}
