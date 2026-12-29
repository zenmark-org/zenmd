// Package ingredients renders :::ingredients, a recipe's ingredient list that scales with the number of
// servings, and :::shopping-list, the list of what a cook still has to buy. Go reads the lines
// (engine/recipes); assets/ingredients.js draws the servings control, the "I have it" boxes and the
// folder's list, and keeps them in ctx.storage.
package ingredients

import (
	"embed"
	"fmt"
	"html"
	"io/fs"
	"strconv"

	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/recipes"
)

//go:embed assets/ingredients.js assets/ingredients.css
var assets embed.FS

const maxServings = recipes.MaxServings

type plugin struct{}

// New returns the ingredients plugin.
func New() plugins.Plugin { return plugin{} }

func (plugin) Manifest() plugins.Manifest {
	return plugins.Manifest{
		ID:          "ingredients",
		Version:     "0.2.0",
		APIVersion:  plugins.APIVersion,
		Category:    "interactive",
		Description: "A recipe's ingredients, scaled to the servings you pick",
		Default:     true,
		Blocks:      []string{"ingredients", "shopping-list"},
		Allow: []plugins.AllowRule{
			{Element: "span", Attrs: []string{"data-amount", "data-to", "data-kind", "data-sep"}},
			{Element: "div", Attrs: []string{"data-lines", "data-list"}},
		},
		Help: plugins.Help{
			Summary: "An ingredients block goes around a list of ingredients. The reader picks the servings and the amount each line starts with follows: 200 g, 1.5 l, 1/2, 1½, 2-3. The recipe's own servings come from the page's servings: or the block's servings option. The choice is kept on this Mac for each page. Tick what you have and add the rest to the folder's shopping list, which adds up the same item from several recipes.",
			Snippets: []plugins.Snippet{
				{Title: "Ingredients that scale", Markdown: ":::ingredients{servings=4}\n- 200 g flour\n- 1 1/2 cups milk\n- 2-3 eggs\n- a pinch of salt\n:::\n"},
				{Title: "In groups", Markdown: "On a page with servings: 4 in its frontmatter, the block needs no option.\n\n:::ingredients{servings=4}\n### Dough\n\n- 500 g flour\n- 300 ml water\n\n### Topping\n\n- 2 tomatoes\n:::\n"},
				{Title: "The shopping list", Markdown: ":::shopping-list\n:::\n"},
				{Title: "A menu's shopping list", Markdown: "The ingredients of every recipe the page links to, at the page's servings:.\n\n:::shopping-list{from=page}\n:::\n"},
			},
		},
	}
}

var (
	options     = map[string]bool{"servings": true, "arg": true, "title": true}
	listOptions = map[string]bool{"from": true, "arg": true, "title": true}
)

func errFrom(from string) error { return fmt.Errorf("from %q must be page, or left out", from) }

func (plugin) RenderBlock(ctx plugins.Context, b plugins.Block) (string, error) {
	if b.Name == "shopping-list" {
		plugins.WarnUnknownOptions(ctx, b.Attrs, listOptions)
		return shoppingList(ctx, b)
	}
	plugins.WarnUnknownOptions(ctx, b.Attrs, options)
	warn := func(msg string) {
		if ctx.Warn != nil {
			ctx.Warn(msg)
		}
	}
	servings := 0
	if v, given := b.Attrs["servings"]; given {
		n, ok := recipes.ServingsOf(v)
		if !ok {
			return "", fmt.Errorf("servings %q must be a whole number from 1 to %d", v, maxServings)
		}
		servings = n
	} else if n, ok := recipes.ServingsOf(ctx.Frontmatter["servings"]); ok {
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
		return `<div class="zi-list">` + body + `</div>` + dataDiv(ctx, body), nil
	}
	data := ""
	if ctx.Markdown != nil {
		data = dataDiv(ctx, body)
	}
	body, n, unclear := recipes.MarkAmounts(body)
	for _, s := range unclear {
		warn(recipes.UnclearMessage(s))
	}
	bar := ""
	if n > 0 {
		bar = `<div class="zi-bar zen-block"><span class="zi-label">Servings</span><span class="zi-count">` + strconv.Itoa(servings) + `</span></div>`
	}
	return bar + `<div class="zi-list">` + body + `</div>` + data, nil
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
