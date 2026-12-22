package blueprints_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins/blueprints"
	"github.com/zenmark-org/zenmd/builtins/pagetemplates"
	"github.com/zenmark-org/zenmd/engine/session"
	enginetemplates "github.com/zenmark-org/zenmd/engine/sitetemplates"
	"gopkg.in/yaml.v3"
)

// freshWith makes a techdocs folder with extra values (--set key=value).
func freshWith(t *testing.T, vals map[string]string) string {
	t.Helper()
	list, _ := enginetemplates.Builtins(blueprints.FS)
	for _, tp := range list {
		if tp.ID != "techdocs" {
			continue
		}
		if tp.Err != "" {
			t.Fatal(tp.Err)
		}
		tp.PageSource = pagetemplates.FS
		target := filepath.Join(t.TempDir(), "My Docs")
		v := map[string]string{"title": "My Docs", "author": "Ana", "product": "Zed"}
		for k, x := range vals {
			v[k] = x
		}
		if _, err := enginetemplates.Create(tp, target, v); err != nil {
			t.Fatal(err)
		}
		return target
	}
	t.Fatal("no techdocs")
	return ""
}

func exists(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

// zenmd init --blueprint techdocs --set api=true adds the API reference to Reference; without it there is none.
func TestTechdocsAPI(t *testing.T) {
	without := freshWith(t, nil)
	for _, f := range []string{"api", "api/index.md", "reference/api.md", "reference/openapi.yaml"} {
		if exists(without, f) {
			t.Errorf("%s written without api=true", f)
		}
	}
	if strings.Contains(readFile(t, without, "index.md"), "api/index.md") || strings.Contains(readFile(t, without, ".zenmd.yml"), "api") ||
		strings.Contains(readFile(t, without, "reference/index.md"), "api.md") {
		t.Error("a link or rule mentions the API reference without api=true")
	}

	root := freshWith(t, map[string]string{"api": "true"})
	for _, f := range []string{"reference/index.md", "reference/api.md", "reference/openapi.yaml", ".zen/templates/api-reference.yml"} {
		if !exists(root, f) {
			t.Errorf("missing %s", f)
		}
	}
	if exists(root, "api") {
		t.Error("an api/ folder was made")
	}
	if strings.Contains(readFile(t, root, "index.md"), "api/") {
		t.Error("the home links an API section")
	}
	if rules := readFile(t, root, ".zenmd.yml"); strings.Contains(rules, `"api/**"`) {
		t.Errorf("a path rule for api/:\n%s", rules)
	}
	if idx := readFile(t, root, "reference/index.md"); !strings.Contains(idx, "(api.md)") || !strings.Contains(idx, "API reference") {
		t.Errorf("reference/index.md:\n%s", idx)
	}
	ref := readFile(t, root, "reference/api.md")
	if !strings.Contains(ref, ":::openapi{file=/reference/openapi.yaml}") || !strings.Contains(ref, "template: api-reference") || !strings.Contains(ref, "# ") {
		t.Errorf("reference/api.md:\n%s", ref)
	}

	// the example file: two tags, four operations, two schemas
	var doc struct {
		OpenAPI    string
		Tags       []map[string]any
		Paths      map[string]map[string]any
		Components struct{ Schemas map[string]any }
	}
	if err := yaml.Unmarshal([]byte(readFile(t, root, "reference/openapi.yaml")), &doc); err != nil {
		t.Fatal(err)
	}
	ops := 0
	for _, p := range doc.Paths {
		ops += len(p)
	}
	if !strings.HasPrefix(doc.OpenAPI, "3.") || len(doc.Tags) != 2 || ops != 4 || len(doc.Components.Schemas) != 2 {
		t.Errorf("example file: %+v (%d operations)", doc, ops)
	}
	// the title of the API is the site's product, as the other starting pages say
	if !strings.Contains(readFile(t, root, "reference/openapi.yaml"), "Zed") {
		t.Error("the example API does not use the product name")
	}
}

func TestTechdocsVersionBump(t *testing.T) {
	b, err := fs.ReadFile(blueprints.FS, "techdocs/blueprint.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "type: boolean") || !strings.Contains(string(b), "when: api") {
		t.Error("blueprint.yml lacks the api ask or section")
	}
}

// A fresh techdocs folder with api=true checks clean: no errors and no warnings.
func TestTechdocsAPIStartsClean(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows reads this one
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, ".config")) // Windows reads this one
	root := freshWith(t, map[string]string{"api": "true"})
	rep, err := session.CheckFolder(session.SiteEnv{GlobalPath: filepath.Join(home, "config.yml")}, session.CheckOptions{Dir: root})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rep.Results {
		for _, p := range r.Problems {
			if p.Severity == "error" || p.Severity == "warning" {
				t.Errorf("%s:%d: %s %s: %s", r.Path, p.Line, p.Severity, p.Rule, p.Message)
			}
		}
	}
}
