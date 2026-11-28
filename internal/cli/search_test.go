package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func searchFolder(t *testing.T) string {
	t.Helper()
	home(t)
	return glossaryDir(t, map[string]string{
		"README.md":         "# Home\n\n[Install](guides/install.md)\n\nWelcome home.\n",
		"guides/install.md": "# Install\n\nRun the Installer, then install again.\n",
		"secret.md":         "---\nnav:\n  hidden: true\n---\n# Secret\n\nhome of secrets\n",
		"café.md":           "# Café\n\nUn CAFÉ.\n",
	})
}

func runSearchCmd(dir string, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runSearch(args, dir, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestSearchText(t *testing.T) {
	dir := searchFolder(t)
	code, out, errOut := runSearchCmd(dir, "install")
	if code != 0 {
		t.Fatalf("code %d err %q", code, errOut)
	}
	for _, want := range []string{
		"guides/install.md:3:9: Run the Installer, then install again.\n",
		"guides/install.md:3:30: Run the Installer, then install again.\n",
		"README.md:3:2: [Install](guides/install.md)\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if last := lines[len(lines)-1]; last != "5 matches in 2 pages" {
		t.Errorf("count line %q", last)
	}
	// the options
	_, out, _ = runSearchCmd(dir, "Install", "--case")
	if !strings.Contains(out, "2 matches in 2 pages") {
		t.Errorf("--case:\n%s", out)
	}
	_, out, _ = runSearchCmd(dir, "install", "--word")
	if !strings.Contains(out, "install.md:3:30") || strings.Contains(out, "Installer, then install again.\n") && strings.Contains(out, "3:9:") {
		t.Errorf("--word:\n%s", out)
	}
	_, out, _ = runSearchCmd(dir, "home")
	if strings.Contains(out, "secret.md") {
		t.Errorf("hidden pages are left out:\n%s", out)
	}
	_, out, _ = runSearchCmd(dir, "home", "--hidden")
	if !strings.Contains(out, "secret.md:7:1:") {
		t.Errorf("--hidden:\n%s", out)
	}
	_, out, _ = runSearchCmd(dir, "cafe")
	if !strings.Contains(out, "café.md") {
		t.Errorf("accents fold:\n%s", out)
	}
	// the folder as a second argument, a relative one too
	code, out, _ = runSearchCmd(t.TempDir(), "install", dir)
	if code != 0 || !strings.Contains(out, "guides/install.md:3:9:") {
		t.Errorf("folder argument: %d %s", code, out)
	}
}

func TestSearchNone(t *testing.T) {
	dir := searchFolder(t)
	code, out, errOut := runSearchCmd(dir, "zzzz")
	if code != 1 {
		t.Errorf("no match is exit 1, got %d (err %q)", code, errOut)
	}
	if strings.TrimSpace(out) != "0 matches in 0 pages" {
		t.Errorf("out %q", out)
	}
}

func TestSearchUsage(t *testing.T) {
	dir := searchFolder(t)
	for _, args := range [][]string{
		{},
		{"--case"},
		{"x", "--bogus"},
		{"x", dir, "extra"},
		{strings.Repeat("a", 201)},
		{""},
		{"  "},
	} {
		code, _, errOut := runSearchCmd(dir, args...)
		if code != 2 || errOut == "" {
			t.Errorf("%q: code %d err %q, want 2", args, code, errOut)
		}
	}
	if code, _, errOut := runSearchCmd(dir, "x", "/no/such/folder"); code == 0 || code == 1 && errOut == "" {
		t.Errorf("a missing folder is an error: %d %q", code, errOut)
	}
	if code, out, _ := runSearchCmd(dir, "--help"); code != 0 || !strings.Contains(out, "zenmd search") {
		t.Errorf("--help: %d %q", code, out)
	}
	// -- ends the options, so a text may start with -
	if code, _, _ := runSearchCmd(dir, "--", "-nothing-"); code != 1 {
		t.Errorf("-- : code %d", code)
	}
}

func TestSearchJSON(t *testing.T) {
	dir := searchFolder(t)
	code, out, _ := runSearchCmd(dir, "install", "--json")
	if code != 0 {
		t.Fatalf("code %d", code)
	}
	var r struct {
		Pages []struct {
			Path, Title string
			Matches     []struct {
				Line, Col, From, To, Nth int
				Text                     string
			}
		}
		Total     int
		Truncated bool
	}
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if r.Total != 5 || len(r.Pages) != 2 || r.Pages[0].Title == "" || r.Pages[1].Matches[1].Nth != 1 {
		t.Errorf("%+v", r)
	}
	// none: JSON is still printed, and the code is still 1
	code, out, _ = runSearchCmd(dir, "zzzz", "--json")
	if code != 1 || !strings.Contains(out, `"pages": []`) {
		t.Errorf("none: %d %s", code, out)
	}
}
