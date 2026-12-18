package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zenmark-org/zenmd/engine/sitetemplates"
)

func userEnv(t *testing.T) (TemplatesAPI, string) {
	t.Helper()
	old := sitetemplates.LookupName
	sitetemplates.LookupName = func() (string, error) { return "Ada Lovelace", nil }
	t.Cleanup(func() { sitetemplates.LookupName = old })
	cfg := t.TempDir()
	presets := fstest.MapFS{"who/blueprint.yml": {Data: []byte("id: who\nname: Who\nversion: 1.0.0\nask:\n  title: { label: Title, default: \"{{folder}}\" }\n  author: { label: Author, default: \"{{user}}\" }\n  both: { label: Both, default: \"{{folder}} by {{user}}\" }\n")}}
	s := New(Options{GlobalPath: filepath.Join(cfg, "config.yml"), Presets: presets})
	return s.Templates(), cfg
}

// The listing the app gets has {{user}} filled in; {{folder}} is left for the form.
func TestListFillsUserDefault(t *testing.T) {
	api, cfg := userEnv(t)
	var got []string
	for _, tp := range api.List() {
		if tp.ID == "who" {
			for _, a := range tp.Ask {
				got = append(got, a.Key+"="+a.Default)
			}
		}
	}
	want := "title={{folder}} author=Ada Lovelace both={{folder}} by Ada Lovelace"
	if strings.Join(got, " ") != want {
		t.Errorf("ask defaults: %q, want %q", strings.Join(got, " "), want)
	}
	// The installed manifest, which is source, still says {{user}}.
	raw, err := os.ReadFile(filepath.Join(cfg, "templates", "blueprints", "who", "blueprint.yml"))
	if err != nil {
		t.Fatal(err)
	}
	b := string(raw)
	if !strings.Contains(b, `default: "{{user}}"`) {
		t.Errorf("the manifest on disk was changed:\n%s", b)
	}
}
