package timer

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
)

type cases struct {
	Found []struct {
		Text  string  `json:"text"`
		Spans [][]any `json:"spans"`
	} `json:"found"`
	Parse [][]any  `json:"parse"`
	Bad   []string `json:"bad"`
}

func load(t *testing.T) cases {
	t.Helper()
	b, err := os.ReadFile("testdata/durations.json")
	if err != nil {
		t.Fatal(err)
	}
	var c cases
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func page(t *testing.T, src string) render.Page {
	t.Helper()
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	p, err := render.New(reg, nil, nil).Render("recipes/a.md", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func has(t *testing.T, html string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(html, w) {
			t.Errorf("missing %q in\n%s", w, html)
		}
	}
}

func TestParseDuration(t *testing.T) {
	c := load(t)
	for _, p := range c.Parse {
		in, want := p[0].(string), time.Duration(p[1].(float64))*time.Second
		if got, err := ParseDuration(in); err != nil || got != want {
			t.Errorf("%q: %v %v, want %v", in, got, err, want)
		}
	}
	for _, in := range c.Bad {
		if got, err := ParseDuration(in); err == nil {
			t.Errorf("%q: %v, want an error", in, got)
		}
	}
}

func TestFindDurations(t *testing.T) {
	for _, f := range load(t).Found {
		got := FindDurations(f.Text)
		if len(got) != len(f.Spans) {
			t.Errorf("%q: %+v, want %v", f.Text, got, f.Spans)
			continue
		}
		for i, s := range got {
			w := f.Spans[i]
			if f.Text[s.Start:s.End] != w[0].(string) || s.Duration != time.Duration(w[1].(float64))*time.Second || s.Range != w[2].(bool) {
				t.Errorf("%q: %q %v %v, want %v", f.Text, f.Text[s.Start:s.End], s.Duration, s.Range, w)
			}
		}
	}
}

func TestTimerRole(t *testing.T) {
	p := page(t, "Simmer :timer[20 min] and :timer[1h30m]{label=\"Bread, <b>first</b> rise\"}.\n")
	has(t, p.HTML, `data-zen-plugin="timer"`, `class="zt-timer"`, `data-seconds="1200"`, `>20 min</span>`, `data-seconds="5400"`, `>1h30m</span>`, `data-label="Bread, `)
	if strings.Contains(p.HTML, "<b>") || len(p.Warnings) != 0 {
		t.Errorf("markup or warnings %v\n%s", p.Warnings, p.HTML)
	}
	if len(p.Assets.JS) != 1 || len(p.Assets.CSS) != 1 {
		t.Errorf("assets %+v", p.Assets)
	}
	for in, want := range map[string]string{"soon": "not a duration", "25 hours": "24 hours", "0 min": "not a duration", "<i>x</i>": "not a duration"} {
		p := page(t, "Wait :timer["+in+"].\n")
		if strings.Contains(p.HTML, "zt-timer") || strings.Contains(p.HTML, "<i>") || !strings.Contains(strings.Join(p.Warnings, " "), want) {
			t.Errorf("%q: %v\n%s", in, p.Warnings, p.HTML)
		}
	}
	if w := strings.Join(page(t, ":timer[5 min]{bogus=1}\n").Warnings, " "); !strings.Contains(w, "bogus") {
		t.Errorf("unknown option: %q", w)
	}
}

const method = "## Method\n\n1. Simmer for 20 minutes.\n"

func TestTimerAuto(t *testing.T) {
	p := page(t, method)
	has(t, p.HTML, `data-zen-plugin="timer" data-zen-name="auto"`)
	if len(p.Assets.JS) != 1 || len(p.Assets.CSS) != 1 {
		t.Errorf("assets %+v", p.Assets)
	}
	for _, src := range []string{"Simmer for 20 minutes.\n", "1. Chop the onion.\n", "Wait 5 minutes.\n\n- salt\n", "- `5 minutes` or [2 hours](https://example.com)\n"} {
		if p := page(t, src); strings.Contains(p.HTML, "data-zen-plugin") || len(p.Assets.JS) != 0 {
			t.Errorf("%q needs no script:\n%s", src, p.HTML)
		}
	}
}

func TestTimerAutoOff(t *testing.T) {
	for _, fm := range []string{"plugins:\n  timer:\n    auto: false", "timer: { auto: false }"} {
		if p := page(t, "---\n"+fm+"\n---\n"+method); strings.Contains(p.HTML, "data-zen-plugin") || len(p.Assets.JS) != 0 {
			t.Errorf("%s:\n%s", fm, p.HTML)
		}
		// Written timers stay.
		has(t, page(t, "---\n"+fm+"\n---\n:timer[5 min]\n").HTML, "zt-timer")
	}
}

func TestTimerSoundOff(t *testing.T) {
	for _, fm := range []string{"plugins:\n  timer:\n    sound: false", "timer: { sound: false }"} {
		p := page(t, "---\n"+fm+"\n---\n:timer[5 min]\n\n"+method)
		if n := strings.Count(p.HTML, `data-sound="off"`); n != 2 {
			t.Errorf("%s: %d\n%s", fm, n, p.HTML)
		}
	}
	if p := page(t, ":timer[5 min]\n"); strings.Contains(p.HTML, "data-sound") {
		t.Errorf("sound is on by default:\n%s", p.HTML)
	}
}

func TestTimerStatic(t *testing.T) {
	// Without a script a timer is its text, with no button.
	p := page(t, "Rest :timer[20 min].\n\n"+method)
	has(t, p.HTML, ">20 min</span>", "Simmer for 20 minutes.")
	if strings.Contains(p.HTML, "<button") {
		t.Errorf("a button without a script:\n%s", p.HTML)
	}
	css, err := assets.ReadFile("assets/timer.css")
	if err != nil {
		t.Fatal(err)
	}
	has(t, string(css), "@media print", ".zt-tray")
}
