// Package timer makes cooking timers. :timer[20 min] is one anywhere; on a recipe the durations in the
// Method steps become timers too. Go reads the duration and writes it as data beside the text, so a page
// without scripts keeps its text; assets/timer.js draws the buttons and the tray, and keeps running
// timers in ctx.storage, one entry per page.
package timer

import (
	"embed"
	"fmt"
	"html"
	"io/fs"
	"strconv"
	"strings"

	"github.com/zenmark-org/zenmd/engine/plugins"
	xhtml "golang.org/x/net/html"
)

//go:embed assets/timer.js assets/timer.css
var assets embed.FS

type plugin struct{}

// New returns the timer plugin.
func New() plugins.Plugin { return plugin{} }

func (plugin) Manifest() plugins.Manifest {
	return plugins.Manifest{
		ID:          "timer",
		Version:     "0.1.0",
		APIVersion:  plugins.APIVersion,
		Category:    "interactive",
		Description: "Cooking timers that keep running while you read",
		Default:     true,
		Inlines:     []string{"timer"},
		Allow:       []plugins.AllowRule{{Element: "span", Attrs: []string{"data-seconds", "data-label", "data-sound"}}},
		Config: map[string]plugins.Option{
			"auto":  {Type: "bool", Default: true, Description: "Make the durations in a recipe's Method steps timers"},
			"sound": {Type: "bool", Default: true, Description: "Play a chime when a timer is done"},
		},
		Help: plugins.Help{
			Summary: "A timer is a duration the reader clicks to start a countdown: 45s, 10 min, 1 h 30 min, 1½ hours, up to 24 hours. On a recipe page the durations in the Method steps are timers without any markup. Running timers are listed in a tray and ring when they are done; they are kept on this Mac for each page.",
			Snippets: []plugins.Snippet{
				{Title: "A timer", Markdown: "Simmer for :timer[20 min].\n"},
				{Title: "With a label", Markdown: "Leave the dough for :timer[1h30m]{label=\"Bread, first rise\"}.\n"},
			},
		},
	}
}

var knownAttrs = map[string]bool{"label": true}

// option is a bool option of the page: plugins.timer.<name> in the config or the frontmatter, or
// timer: { <name>: false } on the page. Either one off is off.
func option(ctx plugins.Context, name string) bool {
	if v, ok := ctx.Config[name].(bool); ok && !v {
		return false
	}
	m, _ := ctx.Frontmatter["timer"].(map[string]any)
	v, ok := m[name].(bool)
	return !ok || v
}

func soundAttr(ctx plugins.Context) string {
	if option(ctx, "sound") {
		return ""
	}
	return ` data-sound="off"`
}

// RenderInline writes the text as it is, with the seconds beside it.
func (plugin) RenderInline(ctx plugins.Context, i plugins.Inline) (string, error) {
	plugins.WarnUnknownOptions(ctx, i.Attrs, knownAttrs)
	text := html.EscapeString(i.Text)
	d, err := ParseDuration(i.Text)
	if err != nil {
		if ctx.Warn != nil {
			ctx.Warn(fmt.Sprintf("timer %q %v", i.Text, err))
		}
		return text, nil
	}
	label := ""
	if l := strings.TrimSpace(i.Attrs["label"]); l != "" {
		label = ` data-label="` + html.EscapeString(l) + `"`
	}
	return `<span class="zt-timer" data-seconds="` + strconv.Itoa(int(d.Seconds())) + `"` + label + soundAttr(ctx) + `>` + text + `</span>`, nil
}

// listText is the text of the list items, without links and code: where the script looks for durations.
func listText(s string) string {
	z := xhtml.NewTokenizer(strings.NewReader(s))
	var out strings.Builder
	items, skip := 0, 0
	for {
		switch tt := z.Next(); tt {
		case xhtml.ErrorToken:
			return out.String()
		case xhtml.StartTagToken, xhtml.EndTagToken:
			step := 1
			if tt == xhtml.EndTagToken {
				step = -1
			}
			switch name, _ := z.TagName(); string(name) {
			case "li":
				items += step
				out.WriteByte('\n')
			case "a", "code", "pre":
				skip += step
			}
		case xhtml.TextToken:
			if items > 0 && skip <= 0 {
				out.Write(z.Text())
			}
		}
	}
}

// HTML marks a page with a duration in a list item, so that it loads the script: a page's scripts are only
// those of the plugins it uses, and a recipe needs no :timer. Which layout the page has is not known
// here, so the script looks for the recipe's Method itself and does nothing elsewhere.
func (plugin) HTML(ctx plugins.Context, s string) (string, error) {
	if !option(ctx, "auto") || !strings.Contains(s, "<li") || len(FindDurations(listText(s))) == 0 {
		return s, nil
	}
	return s + `<div data-zen-plugin="timer" data-zen-name="auto"><span class="zt-config"` + soundAttr(ctx) + `></span></div>` + "\n", nil
}

func (plugin) Assets() fs.FS {
	sub, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err)
	}
	return sub
}

func (plugin) Entry() plugins.Assets {
	return plugins.Assets{CSS: []string{"timer.css"}, JS: []string{"timer.js"}}
}
