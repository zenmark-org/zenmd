package quiz

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins/dialects/myst"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/dialects"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
)

const unknownWarning = "option :bogus: is not supported and was ignored"

func optionsRenderer(t *testing.T, withMyst bool) *render.Renderer {
	t.Helper()
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	if !withMyst {
		return render.New(reg, nil, nil)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("markdown:\n  dialects: [myst]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dr, err := dialects.NewRegistry(myst.New())
	if err != nil {
		t.Fatal(err)
	}
	return render.New(reg, config.Load("", dir), nil).WithDialects(dr)
}

func optionWarnings(t *testing.T, withMyst bool, src string) string {
	t.Helper()
	p, err := optionsRenderer(t, withMyst).Render("a.md", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(p.Warnings, " | ")
}

func TestUnknownOptionWarns(t *testing.T) {
	body := "1. Is Go compiled? = yes\n"
	cases := []struct {
		name    string
		myst    bool
		src     string
		unknown bool
	}{
		{"zen unknown", false, ":::quiz{id=a bogus=1}\n" + body + ":::\n", true},
		{"myst unknown", true, "```{quiz}\n:id: a\n:bogus: 1\n" + body + "```\n", true},
		{"zen known", false, ":::quiz{id=a title=T pass=60 attempts=2 shuffle reveal=each}\n" + body + ":::\n", false},
		{"myst known", true, "```{quiz} T\n:id: a\n:pass: 60\n:attempts: 2\n:shuffle:\n:reveal: each\n" + body + "```\n", false},
		{"results unknown", false, ":::quiz-results{bogus=1}\n:::\n", true},
		{"results known", false, ":::quiz-results\n:::\n", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := optionWarnings(t, c.myst, c.src)
			if c.unknown != strings.Contains(w, unknownWarning) {
				t.Errorf("warnings %q, want unknown=%v", w, c.unknown)
			}
			if !c.unknown && w != "" {
				t.Errorf("unexpected warnings %q", w)
			}
			if c.unknown && !strings.Contains(w, "plugin \"quiz\": ") {
				t.Errorf("warning is not under the plugin id: %q", w)
			}
		})
	}
}
