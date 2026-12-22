package themes

import (
	"io/fs"
	"path"
	"testing"

	"github.com/zenmark-org/zenmd/engine/config"
)

// Every built-in theme loads with no warnings, and its stylesheets are there.
func TestBuiltinThemesLoad(t *testing.T) {
	for _, n := range Names {
		data, err := fs.ReadFile(FS(), n+"/theme.yml")
		if err != nil {
			t.Fatalf("%s: %v", n, err)
		}
		f, warns, err := config.ParseThemeFile(data)
		if err != nil || len(warns) != 0 {
			t.Errorf("%s: %v %v", n, err, warns)
		}
		if f.Description == "" {
			t.Errorf("%s: no description", n)
		}
		if len(f.CSS) > 1 {
			t.Errorf("%s: more than one stylesheet", n)
		}
		for _, c := range f.CSS {
			if _, err := fs.Stat(FS(), path.Join(n, c)); err != nil {
				t.Errorf("%s: %v", n, err)
			}
		}
		if !Has(n) {
			t.Errorf("Has(%s)", n)
		}
	}
	if Has("nope") || Names[0] != "default" {
		t.Error("Has or order")
	}
	// The default theme is today's look: no tokens, no stylesheet.
	data, _ := fs.ReadFile(FS(), "default/theme.yml")
	if f, _, _ := config.ParseThemeFile(data); len(f.Tokens)+len(f.Dark)+len(f.CSS) != 0 {
		t.Errorf("default changes the look: %+v", f)
	}
}
