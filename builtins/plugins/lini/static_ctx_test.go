package lini

import (
	"testing"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

// The three accessors read the render context: Output, Export["scheme"] and Export["lini"].
func TestAccessorsReadContext(t *testing.T) {
	cases := []struct {
		ctx                  plugins.Context
		output, scheme, mode string
	}{
		{plugins.Context{}, "", "", "auto"},
		{plugins.Context{Output: "site", Export: map[string]string{"lini": "static", "scheme": "dark"}}, "site", "dark", "static"},
		{plugins.Context{Output: "print", Export: map[string]string{"lini": "browser"}}, "print", "", "browser"},
		{plugins.Context{Output: "site", Export: map[string]string{"lini": ""}}, "site", "", "auto"},
		{plugins.Context{Output: "site", Export: map[string]string{}}, "site", "", "auto"},
		{plugins.Context{Output: "site"}, "site", "", "auto"},
	}
	for i, c := range cases {
		if got := outputOf(c.ctx); got != c.output {
			t.Errorf("case %d: outputOf = %q, want %q", i, got, c.output)
		}
		if got := schemeOf(c.ctx); got != c.scheme {
			t.Errorf("case %d: schemeOf = %q, want %q", i, got, c.scheme)
		}
		if got := modeOf(c.ctx); got != c.mode {
			t.Errorf("case %d: modeOf = %q, want %q", i, got, c.mode)
		}
	}
}
