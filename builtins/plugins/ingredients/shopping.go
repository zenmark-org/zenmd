package ingredients

import (
	"encoding/json"
	"html"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/recipes"
)

var (
	itemStartRE = regexp.MustCompile(`<li(?:\s[^>]*)?>`)
	itemEndRE   = regexp.MustCompile(`</li>|<li[\s>]|<[uo]l[\s>]`)
	tagRE       = regexp.MustCompile(`<[^>]*>`)
)

// lineData describes each list item of body (HTML), in order, for the shopping list in the browser.
func lineData(body string) (out []recipes.Data) {
	for _, m := range itemStartRE.FindAllStringIndex(body, -1) {
		item := body[m[1]:]
		if end := itemEndRE.FindStringIndex(item); end != nil {
			item = item[:end[0]]
		}
		out = append(out, recipes.ParseLine(html.UnescapeString(tagRE.ReplaceAllString(item, ""))).Data())
	}
	return out
}

// dataDiv carries the lines of an ingredients block, and the page with the folder's list.
func dataDiv(ctx plugins.Context, body string) string {
	lines := lineData(body)
	if len(lines) == 0 {
		return ""
	}
	raw, err := json.Marshal(lines)
	if err != nil {
		return ""
	}
	list := ""
	if p := listPage(ctx); p != "" {
		list = ` data-list="` + html.EscapeString(p) + `"`
	}
	return `<div class="zi-data" data-lines="` + html.EscapeString(string(raw)) + `"` + list + `></div>`
}

// listPage is the page named shopping-list.md or shopping.md that shows the folder's list, if any.
func listPage(ctx plugins.Context) string {
	if ctx.Pages == nil || ctx.ReadFile == nil {
		return ""
	}
	for _, p := range ctx.Pages("") {
		if base := strings.ToLower(path.Base(p.Path)); base != "shopping-list.md" && base != "shopping.md" {
			continue
		}
		src, err := ctx.ReadFile("/" + p.Path)
		if err != nil {
			continue
		}
		for _, sp := range plugins.ScanContainers(src) {
			if sp.Name == "shopping-list" && sp.Attrs["from"] != "page" {
				return p.Path
			}
		}
	}
	return ""
}

const nothing = `<p class="zi-shop-empty">Nothing on the list.</p>`

// shoppingList renders :::shopping-list. The folder's list lives in the browser's storage, so the
// script draws it; the list of a page's recipes (from=page) is made here.
func shoppingList(ctx plugins.Context, b plugins.Block) (string, error) {
	switch from := b.Attrs["from"]; from {
	case "":
		return `<div class="zi-shop"><p class="zi-shop-empty">The shopping list is kept in the app or the browser.</p></div>`, nil
	case "page":
	default:
		return "", errFrom(from)
	}
	var out strings.Builder
	out.WriteString(`<div class="zen-block zi-shopping"><div class="zen-block-head">Shopping list</div><div class="zen-block-body">`)
	lines := recipes.Merge(pageLines(ctx))
	if len(lines) == 0 {
		out.WriteString(nothing)
	} else {
		out.WriteString(`<ul class="zi-shop-items">`)
		for _, l := range lines {
			out.WriteString(`<li><span class="zi-shop-text">` + html.EscapeString(l.Text) + `</span> <span class="zi-shop-from">` + html.EscapeString(strings.Join(l.From, ", ")) + `</span></li>`)
		}
		out.WriteString(`</ul>`)
	}
	out.WriteString(`</div></div>`)
	return out.String(), nil
}

// pageLines are the ingredients of every recipe the page links to, each recipe once, at the
// servings of the page (else their own).
func pageLines(ctx plugins.Context) (lines []recipes.Line) {
	if ctx.ReadFile == nil {
		return nil
	}
	warn := func(err error) {
		if ctx.Warn != nil {
			ctx.Warn(err.Error())
		}
	}
	src, err := ctx.ReadFile("/" + ctx.Path)
	if err != nil {
		warn(err)
		return nil
	}
	servings, ok := recipes.ServingsOf(ctx.Frontmatter["servings"])
	if !ok {
		servings = 0
	}
	var seen []string
	for _, link := range recipes.Links(src) {
		key, err := plugins.ResolvePath(ctx.Path, link)
		if err != nil {
			key = link
		}
		if key == ctx.Path || slices.Contains(seen, key) {
			continue
		}
		seen = append(seen, key)
		data, err := ctx.ReadFile(link)
		if err != nil {
			// A link that leads nowhere in the folder already has its warning (broken link).
			if ctx.PageTitle != nil {
				if _, ok := ctx.PageTitle(link); ok {
					warn(err)
				}
			}
			continue
		}
		own, found := recipes.FromMarkdown(data)
		if len(found) == 0 {
			continue
		}
		title := strings.TrimSuffix(path.Base(key), path.Ext(key))
		if ctx.PageTitle != nil {
			if t, ok := ctx.PageTitle(link); ok {
				title = t
			}
		}
		for _, l := range found {
			l = recipes.Scale(l, own, servings)
			l.From = []string{title}
			lines = append(lines, l)
		}
	}
	return lines
}
