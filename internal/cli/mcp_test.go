package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/mcp"
)

func runMCPCmd(dir, stdin string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runMCP(args, dir, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

func mcpFolder(t *testing.T) string {
	t.Helper()
	home(t)
	return glossaryDir(t, map[string]string{
		"README.md":     "# Home\n\nWelcome home.\n",
		"guides/one.md": "# One\n\nFirst.\n",
	})
}

func mcpLines(t *testing.T, out string) []map[string]any {
	t.Helper()
	var ms []map[string]any
	for _, l := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
		if l == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("stdout has a line that is not a protocol message: %q", l)
		}
		ms = append(ms, m)
	}
	return ms
}

func TestMCPUsage(t *testing.T) {
	code, out, errOut := runMCPCmd(t.TempDir(), "", "--help")
	if code != 0 || !strings.Contains(out, "Usage: zenmd mcp [folder]") || errOut != "" {
		t.Fatalf("help: %d %q %q", code, out, errOut)
	}
	if code, out, _ := runMCPCmd(t.TempDir(), "", "-h"); code != 0 || !strings.Contains(out, "claude mcp add") {
		t.Errorf("-h: %d %q", code, out)
	}
	for _, args := range [][]string{{"--nope"}, {"a", "b"}} {
		code, out, errOut := runMCPCmd(t.TempDir(), "", args...)
		if code != 2 || out != "" || !strings.Contains(errOut, "zenmd:") {
			t.Errorf("%v: %d %q %q", args, code, out, errOut)
		}
	}
	// a folder that is not there, or a file: a wrong request too
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "a.md"), []byte("# A\n"), 0o644)
	for _, arg := range []string{"nope", "a.md"} {
		if code, out, errOut := runMCPCmd(dir, "", arg); code == 0 || out != "" || errOut == "" {
			t.Errorf("%s: %d %q %q", arg, code, out, errOut)
		}
	}
}

func TestMCPServes(t *testing.T) {
	dir := mcpFolder(t)
	in := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}` + "\n" +
		`{"jsonrpc":"2.0","method":"notifications/initialized"}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"read_page","arguments":{"path":"guides/one.md"}}}` + "\n" +
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"selection","arguments":{}}}` + "\n"
	code, out, errOut := runMCPCmd(dir, in)
	if code != 0 {
		t.Fatalf("code %d: %s", code, errOut)
	}
	ms := mcpLines(t, out)
	if len(ms) != 3 {
		t.Fatalf("%d answers: %s", len(ms), out)
	}
	if ms[0]["result"].(map[string]any)["serverInfo"].(map[string]any)["name"] != "zenmd" {
		t.Errorf("initialize %v", ms[0])
	}
	if !strings.Contains(out, "First.") || !strings.Contains(out, "Nothing is shared.") {
		t.Errorf("answers: %s", out)
	}
	// the log is on stderr and holds no page text
	if strings.Contains(errOut, "First.") {
		t.Errorf("stderr has page text: %s", errOut)
	}
	// a folder given as an argument, relative to the current folder
	_, out, _ = runMCPCmd(filepath.Dir(dir), in, filepath.Base(dir))
	if !strings.Contains(out, "First.") {
		t.Errorf("relative folder: %s", out)
	}
}

func TestMCPSelection(t *testing.T) {
	dir := mcpFolder(t)
	gp, _ := config.GlobalPath()
	call := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"selection","arguments":{}}}` + "\n"
	root, _ := filepath.EvalSymlinks(dir)
	if err := mcp.WriteShare(gp, mcp.Shared{Root: root, Path: "README.md", Title: "Home", Text: "SHARED WORDS", At: time.Now()}); err != nil {
		t.Fatal(err)
	}
	_, out, _ := runMCPCmd(dir, call)
	if !strings.Contains(out, "SHARED WORDS") {
		t.Errorf("shared selection not answered: %s", out)
	}
	// another folder gets nothing
	other := glossaryDir(t, map[string]string{"a.md": "# A\n"})
	if _, out, _ := runMCPCmd(other, call); strings.Contains(out, "SHARED WORDS") || !strings.Contains(out, "Nothing is shared.") {
		t.Errorf("other folder: %s", out)
	}
	// stopped
	mcp.RemoveShare(gp)
	if _, out, _ := runMCPCmd(dir, call); strings.Contains(out, "SHARED WORDS") {
		t.Errorf("after stop: %s", out)
	}
}

func TestMCPInRun(t *testing.T) {
	dir := mcpFolder(t)
	r := run(t, dir, nil, "mcp", "--help")
	if r.code != 0 || !strings.Contains(r.stdout, "Usage: zenmd mcp") || r.launched {
		t.Errorf("%+v", r)
	}
	if !strings.Contains(usage, "zenmd mcp [folder]") {
		t.Error("zenmd help does not list mcp")
	}
}

func TestMCPAllowAdd(t *testing.T) {
	dir := mcpFolder(t)
	os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("version: 1\ntemplates:\n  \"recipes/**\": recipe\n"), 0o644)
	os.MkdirAll(filepath.Join(dir, "recipes"), 0o755)
	os.WriteFile(filepath.Join(dir, "recipes", "index.md"), []byte("# Recipes\n"), 0o644)
	in := `{"jsonrpc":"2.0","id":1,"method":"tools/list"}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"page_templates","arguments":{}}}` + "\n"
	_, out, errOut := runMCPCmd(dir, in)
	if strings.Contains(out, `"add_page"`) {
		t.Fatalf("add_page without the flag: %s %s", out, errOut)
	}
	code, out, errOut := runMCPCmd(dir, in, "--allow-add")
	if code != 0 || !strings.Contains(out, `"add_page"`) || !strings.Contains(out, "recipes") || !strings.Contains(out, "servings") {
		t.Fatalf("%d %s %s", code, out, errOut)
	}
	if _, out, _ := runMCPCmd(dir, "", "--help"); !strings.Contains(out, "--allow-add") {
		t.Errorf("help: %s", out)
	}
}
