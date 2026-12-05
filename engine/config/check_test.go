package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var checkIDs = []string{"spelling", "structure", "links", "lini"}

// load writes a global and a folder file and loads them.
func loadChecks(t *testing.T, global, folder string) *Config {
	t.Helper()
	g, w := filepath.Join(t.TempDir(), "config.yml"), t.TempDir()
	if global != "" {
		if err := os.WriteFile(g, []byte(global), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if folder != "" {
		if err := os.WriteFile(filepath.Join(w, WorkspaceFile), []byte(folder), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return Load(g, w)
}

func TestCheckKeys(t *testing.T) {
	var nilCfg *Config
	for _, id := range checkIDs {
		if !Default().Check(id) || !nilCfg.Check(id) {
			t.Errorf("%s is on by default", id)
		}
	}
	if !Default().Check("nope") {
		t.Error("an unknown id counts as on")
	}
	c := loadChecks(t, "", "check:\n  spelling: false\n  structure: false\n  links: false\n  lini: false\n")
	for _, id := range checkIDs {
		if c.Check(id) {
			t.Errorf("%s: false is off", id)
		}
	}
	if len(c.Warnings()) != 0 || c.CheckLinks() {
		t.Errorf("warnings %v, CheckLinks %v", c.Warnings(), c.CheckLinks())
	}
	c = loadChecks(t, "", "check:\n  structure: false\n")
	if c.Check("structure") || !c.Check("spelling") || !c.Check("links") || !c.Check("lini") {
		t.Error("only structure is off")
	}
	if c := loadChecks(t, "", "check:\n  links: maybe\n  spelling: \"no\"\n"); !c.Check("links") || !c.Check("spelling") || len(c.Warnings()) != 2 {
		t.Errorf("a bad value warns and keeps the check on: %v", c.Warnings())
	}
}

func TestCheckFolderWins(t *testing.T) {
	c := loadChecks(t, "check:\n  structure: false\n  links: false\n", "check:\n  structure: true\n")
	if !c.Check("structure") {
		t.Error("the folder's true wins over the global false")
	}
	if c.Check("links") {
		t.Error("the global false stays when the folder is silent")
	}
	c = loadChecks(t, "check:\n  links: true\n", "check:\n  links: false\n")
	if c.Check("links") {
		t.Error("the folder's false wins")
	}
}

func TestCheckUnknownKey(t *testing.T) {
	c := loadChecks(t, "", "check:\n  nope: 1\n")
	if len(c.Warnings()) != 1 || !strings.Contains(c.Warnings()[0], "unknown key check.nope") {
		t.Errorf("warnings: %v", c.Warnings())
	}
	// not a mapping: a warning, everything stays on
	c = loadChecks(t, "", "check: false\n")
	if len(c.Warnings()) != 1 {
		t.Errorf("warnings: %v", c.Warnings())
	}
	for _, id := range checkIDs {
		if !c.Check(id) {
			t.Errorf("%s turned off by check: false", id)
		}
	}
}

// One .zenmd.yml works in every build: lini and spelling are known keys whether or not the build has the add-on.
func TestCheckAddonKeyAccepted(t *testing.T) {
	c := loadChecks(t, "", "check:\n  lini: false\n  spelling: false\n")
	if len(c.Warnings()) != 0 {
		t.Errorf("warnings: %v", c.Warnings())
	}
}

func TestCheckOldLintKey(t *testing.T) {
	if c := loadChecks(t, "", "plugins:\n  lint: false\n"); c.Check("spelling") {
		t.Error("plugins.lint: false is spelling off")
	}
	if c := loadChecks(t, "plugins:\n  lint: false\n", ""); c.Check("spelling") {
		t.Error("plugins.lint: false in the global config is spelling off")
	}
	if c := loadChecks(t, "", "plugins:\n  lint: false\ncheck:\n  spelling: true\n"); !c.Check("spelling") {
		t.Error("check.spelling wins over plugins.lint")
	}
	if c := loadChecks(t, "", "plugins:\n  lint: true\ncheck:\n  spelling: false\n"); c.Check("spelling") {
		t.Error("check.spelling: false wins")
	}
	// a page's frontmatter still switches spelling off, for that page
	c := loadChecks(t, "", "")
	if !c.PageSpelling(map[string]any{}) || c.PageSpelling(map[string]any{"plugins": map[string]any{"lint": false}}) {
		t.Error("frontmatter plugins.lint: false is honoured per page")
	}
	off := loadChecks(t, "", "check:\n  spelling: false\n")
	if off.PageSpelling(map[string]any{"plugins": map[string]any{"lint": true}}) {
		t.Error("frontmatter cannot turn a check that is off back on")
	}
}

func TestCheckSetOverride(t *testing.T) {
	c := Default()
	c.SetCheck("lini", false)
	if c.Check("lini") || !c.Check("links") {
		t.Error("SetCheck")
	}
}

func TestCheckValues(t *testing.T) {
	v := CheckValues([]byte("check:\n  links: false\n  structure: true\n  spelling: maybe\n  x: false\n"))
	if got, ok := v["links"]; !ok || got {
		t.Errorf("links: %v %v", got, ok)
	}
	if got, ok := v["structure"]; !ok || !got {
		t.Errorf("structure: %v %v", got, ok)
	}
	if _, ok := v["spelling"]; ok {
		t.Error("a bad value is unset")
	}
	if _, ok := v["x"]; ok {
		t.Error("an unknown key is not a check")
	}
	if len(CheckValues([]byte("check: false\n"))) != 0 || len(CheckValues([]byte("{{"))) != 0 || len(CheckValues(nil)) != 0 {
		t.Error("nothing from a file without a check mapping")
	}
}

func TestSetCheckEdit(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"empty", "", "check:\n  links: false\n"},
		{"comments only", "# mine\n", "# mine\ncheck:\n  links: false\n"},
		{"other keys", "# mine\ntheme: dark # why\n", "# mine\ntheme: dark # why\ncheck:\n  links: false\n"},
		{"no final newline", "theme: dark", "theme: dark\ncheck:\n  links: false\n"},
		{"block, new key", "check:\n  spelling: true # keep\ntheme: dark\n", "check:\n  links: false\n  spelling: true # keep\ntheme: dark\n"},
		{"block, same key", "check:\n  # c\n  links: true # why\n  lini: false\n", "check:\n  # c\n  links: false # why\n  lini: false\n"},
		{"null", "check:\ntheme: dark\n", "check:\n  links: false\ntheme: dark\n"},
		{"flow", "check: { spelling: true }\n", "check: {links: false, spelling: true}\n"},
		{"crlf", "theme: dark\r\n", "theme: dark\r\ncheck:\r\n  links: false\r\n"},
		{"bom", "\xEF\xBB\xBFtheme: dark\n", "\xEF\xBB\xBFtheme: dark\ncheck:\n  links: false\n"},
	}
	for _, c := range cases {
		got, err := SetCheck([]byte(c.in), "links", false)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %v\n got %q\nwant %q", c.name, err, got, c.want)
		}
	}
	// turning one on is writing true: the file says what it means
	got, err := SetCheck([]byte("check:\n  links: false\n"), "links", true)
	if err != nil || string(got) != "check:\n  links: true\n" {
		t.Errorf("on: %v %q", err, got)
	}
	// no change: the same bytes
	same := "check:\n  links: false\n"
	if got, _ := SetCheck([]byte(same), "links", false); string(got) != same {
		t.Errorf("unchanged: %q", got)
	}
	// errors write nothing
	for _, bad := range []string{"{{", "- a\n- b\n", "check: &a\n  links: true\n", "check: [1]\n"} {
		if got, err := SetCheck([]byte(bad), "links", false); err == nil || got != nil {
			t.Errorf("%q: %q %v", bad, got, err)
		}
	}
	if _, err := SetCheck(nil, "nope", false); err == nil {
		t.Error("an unknown check")
	}
}
