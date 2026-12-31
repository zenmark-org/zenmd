package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFilesCommand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	dir := t.TempDir()
	for name, text := range map[string]string{
		".zenmd.yml": "version: 1\nexport:\n  exclude: [\"private/**\"]\n",
		"README.md":  "# Home\n\n![p](img/p.png) [code](src/main.py)\n",
		"img/p.png":  "x", "src/main.py": "x", "src/other.c": "x", "private/x.md": "# X\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(want int, args ...string) (string, string) {
		t.Helper()
		var out, errs bytes.Buffer
		if code := runFiles(args, dir, &out, &errs); code != want {
			t.Fatalf("%v: exit %d, want %d: %s", args, code, want, errs.String())
		}
		return out.String(), errs.String()
	}
	all := ".zenmd.yml\nREADME.md\nsrc/main.py\nimg/p.png\n"
	if out, _ := run(0); out != all {
		t.Errorf("files: %q", out)
	}
	if out, _ := run(0, dir); out != all {
		t.Errorf("files folder: %q", out)
	}
	for step, want := range map[string]string{"1": ".zenmd.yml\nREADME.md\n", "2": "src/main.py\n", "3": "img/p.png\n"} {
		if out, _ := run(0, "--step", step); out != want {
			t.Errorf("--step %s: %q", step, out)
		}
		if out, _ := run(0, "--step="+step); out != want {
			t.Errorf("--step=%s: %q", step, out)
		}
	}
	out, _ := run(0, "--json")
	var v struct {
		Pages, Referenced, Pictures []string
		Skipped                     int
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Pages) != 2 || len(v.Referenced) != 1 || len(v.Pictures) != 1 || v.Skipped != 2 || !strings.Contains(out, `"pages"`) {
		t.Errorf("--json: %s", out)
	}
	if out, _ := run(0, "--json", "--step", "2"); !strings.Contains(out, `"pages": []`) || !strings.Contains(out, "src/main.py") {
		t.Errorf("--json --step 2: %s", out)
	}
	if out, _ := run(0, "--help"); !strings.Contains(out, "Usage: zenmd files") {
		t.Errorf("help: %q", out)
	}
	for _, args := range [][]string{{"--step", "4"}, {"--step"}, {"--nope"}, {"a", "b"}} {
		run(2, args...)
	}
	run(1, "no-such-folder")
}
