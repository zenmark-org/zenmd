package layouts

import (
	"strings"
	"testing"
)

func durationLayout(t *testing.T) *Layout {
	return mustLoad(t, "r", map[string]string{
		"layout.yml": "id: r\nversion: 1.0.0\ntemplate: t.html\nfields:\n  prep: { type: duration }\n  cook: { type: duration }\n",
		"t.html":     `[{{with .Field "prep"}}{{duration .}}{{end}}|{{duration (.Field "prep") (.Field "cook")}}]`,
	})
}

func TestDurationFunc(t *testing.T) {
	for _, c := range []struct {
		prep, cook any
		want       string
	}{
		{"20m", "1h10m", "[20 min|1 h 30 min]"},
		{30, "30 min", "[30 min|1 h]"},
		{nil, "2h", "[|2 h]"},
		{nil, nil, "[|]"},
	} {
		res, err := durationLayout(t).Apply(Input{Title: "T", Path: "a.md", Frontmatter: map[string]any{"prep": c.prep, "cook": c.cook}})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(res.HTML, c.want) || len(res.Warnings) != 0 {
			t.Errorf("%v + %v: %s %v, want %s", c.prep, c.cook, res.HTML, res.Warnings, c.want)
		}
	}
}

func TestDurationFieldWarns(t *testing.T) {
	res, err := durationLayout(t).Apply(Input{Title: "T", Path: "a.md", Frontmatter: map[string]any{"prep": "a while"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], `field "prep" must be a duration such as 20m or 1h30m`) {
		t.Errorf("warnings %v", res.Warnings)
	}
	if !strings.Contains(res.HTML, "[|]") {
		t.Errorf("%s", res.HTML)
	}
}
