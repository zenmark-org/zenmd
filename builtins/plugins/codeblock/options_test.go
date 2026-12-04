package codeblock

import (
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
)

// codeblock owns no block, so its only options are the ones its manifest
// declares (style, lineNumbers, wrap); a code fence has none of its own, and a
// MyST {code-block} is a plain fence. The registry warns about an option the
// manifest does not declare, under the plugin's id, and not about the declared
// ones.
func TestUnknownOptionWarns(t *testing.T) {
	cases := []struct {
		name, front string
		want        string
	}{
		{"unknown", "plugins:\n  codeblock: { bogus: 1, wrap: true }\n", "bogus"},
		{"known", "plugins:\n  codeblock: { style: zen, lineNumbers: true, wrap: true }\n", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reg := plugins.NewRegistry()
			if err := reg.Register(New()); err != nil {
				t.Fatal(err)
			}
			p, err := render.New(reg, nil, nil).Render("a.md", []byte("---\n"+c.front+"---\n# T\n\n```go\nx := 1\n```\n"))
			if err != nil {
				t.Fatal(err)
			}
			w := strings.Join(p.Warnings, " | ")
			if c.want == "" {
				if w != "" {
					t.Errorf("unexpected warnings %q", w)
				}
				return
			}
			if !strings.Contains(w, `plugin "codeblock":`) || !strings.Contains(w, `unknown option "bogus"`) {
				t.Errorf("warnings %q", w)
			}
		})
	}
}
