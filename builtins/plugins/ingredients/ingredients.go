// Package ingredients renders :::ingredients, a recipe's ingredient list that scales with the number of
// servings. Go finds the amounts (engine/recipes); assets/ingredients.js draws the servings control and
// scales them, and keeps the choice in ctx.storage, one entry per page.
package ingredients

import (
	"embed"
	"fmt"
	"html"
	"io/fs"
	"strconv"
	"strings"

	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/recipes"
)

//go:embed assets/ingredients.js assets/ingredients.css
var assets embed.FS

const maxServings = 999

type plugin struct{}

// New returns the ingredients plugin.
func New() plugins.Plugin { return plugin{} }

func (plugin) Manifest() plugins.Manifest {
	return plugins.Manifest{
		ID:          "ingredients",
		Version:     "0.1.0",
		APIVersion:  plugins.APIVersion,
		Category:    "interactive",
		Description: "A recipe's ingredients, scaled to the servings you pick",
		Default:     true,
		Blocks:      []string{"ingredients"},
		Allow:       []plugins.AllowRule{{Element: "span", Attrs: []string{"data-amount", "data-to", "data-kind", "data-sep"}}},
		Help: plugins.Help{
			Summary: "An ingredients block goes around a list of ingredients. The reader picks the servings and the amount each line starts with follows: 200 g, 1.5 l, 1/2, 1½, 2-3. The recipe's own servings come from the page's servings: or the block's servings option. The choice is kept on this Mac for each page.",
			Snippets: []plugins.Snippet{
				{Title: "Ingredients that scale", Markdown: ":::ingredients{servings=4}\n- 200 g flour\n- 1 1/2 cups milk\n- 2-3 eggs\n- a pinch of salt\n:::\n"},
				{Title: "In groups", Markdown: "On a page with servings: 4 in its frontmatter, the block needs no option.\n\n:::ingredients{servings=4}\n### Dough\n\n- 500 g flour\n- 300 ml water\n\n### Topping\n\n- 2 tomatoes\n:::\n"},
			},
		},
	}
}

var options = map[string]bool{"servings": true, "arg": true, "title": true}

func (plugin) RenderBlock(ctx plugins.Context, b plugins.Block) (string, error) {
	plugins.WarnUnknownOptions(ctx, b.Attrs, options)
	warn := func(msg string) {
		if ctx.Warn != nil {
			ctx.Warn(msg)
		}
	}
	servings := 0
	if v, given := b.Attrs["servings"]; given {
		n, ok := servingsOf(v)
		if !ok {
			return "", fmt.Errorf("servings %q must be a whole number from 1 to %d", v, maxServings)
		}
		servings = n
	} else if n, ok := servingsOf(ctx.Frontmatter["servings"]); ok {
		servings = n
	}

	body := html.EscapeString(b.Body)
	if ctx.Markdown != nil {
		out, err := ctx.Markdown(b.Body)
		if err != nil {
			return "", err
		}
		body = out
	}
	if servings == 0 {
		warn("the ingredients can't scale: add servings: 4 to the page's frontmatter, or servings=4 to the block")
		return `<div class="zi-list">` + body + `</div>`, nil
	}
	body, n, unclear := recipes.MarkAmounts(body)
	for _, s := range unclear {
		warn(recipes.UnclearMessage(s))
	}
	bar := ""
	if n > 0 {
		bar = `<div class="zi-bar zen-block"><span class="zi-label">Servings</span><span class="zi-count">` + strconv.Itoa(servings) + `</span></div>`
	}
	return bar + `<div class="zi-list">` + body + `</div>`, nil
}

// servingsOf reads a whole number from 1 to 999, or a text of one.
func servingsOf(v any) (int, bool) {
	n := 0
	switch t := v.(type) {
	case int:
		n = t
	case string:
		n, _ = strconv.Atoi(strings.TrimSpace(t))
	}
	return n, n >= 1 && n <= maxServings
}

func (plugin) Assets() fs.FS {
	sub, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err)
	}
	return sub
}

func (plugin) Entry() plugins.Assets {
	return plugins.Assets{CSS: []string{"ingredients.css"}, JS: []string{"ingredients.js"}}
}
