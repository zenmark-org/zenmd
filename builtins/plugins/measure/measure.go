// Package measure is the :::measure block: a test log that checks itself. The
// block wraps markdown tables; one with an Expected and a Measured column has
// each row judged (engine/measure), marked in its Result column with a
// .zen-status badge and summed up above the first table. Its page check reports
// the failures in Problems and zenmd check. Nothing is written back to the page,
// and there is no script. See specs/plugins/measure/spec.md.
package measure

import (
	"embed"
	"fmt"
	stdhtml "html"
	"io/fs"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

//go:embed assets/measure.css
var assets embed.FS

type plugin struct{}

// New returns the measure plugin. It implements BlockHook, PageCheckHook and
// AssetProvider.
func New() plugins.Plugin { return plugin{} }

func (plugin) Manifest() plugins.Manifest {
	return plugins.Manifest{
		ID:          "measure",
		Version:     "0.1.0",
		APIVersion:  plugins.APIVersion,
		Category:    "figures",
		Description: "A test log that checks itself: pass or fail from the Expected and Measured columns",
		Default:     false,
		Blocks:      []string{"measure"},
		Help: plugins.Help{
			Summary: "measure wraps tables with an Expected and a Measured column. Where Result is empty it works out pass or fail, and sums the rows up. Expected takes 3.2 to 3.4 V, 330 Ω ±5%, ≥ 3 V, max 10 mA, a value, OL or text. Failures show in Problems and zenmd check. The options expected=, measured= and result= rename the columns. The page is never changed.",
			Snippets: []plugins.Snippet{
				{Title: "Test log", Markdown: ":::measure\n| Test | Expected | Measured | Result |\n|---|---|---|---|\n| 3.3 V rail | 3.2 to 3.4 V | 3.31 V | |\n| LED resistor | 330 Ω ±5% | 329 Ω | |\n| LED | Blinks every second | | open |\n:::\n"},
				{Title: "Columns in another language", Markdown: ":::measure{expected=Soll measured=Ist result=Ergebnis}\n| Test | Soll | Ist | Ergebnis |\n|---|---|---|---|\n| Stromaufnahme | max 10 mA | 4 mA | |\n:::\n"},
			},
		},
	}
}

func (plugin) Assets() fs.FS {
	sub, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err)
	}
	return sub
}

func (plugin) Entry() plugins.Assets { return plugins.Assets{CSS: []string{"measure.css"}} }

const workedTitle = "worked out from the values"

// RenderBlock renders the body as the page would and marks its tables.
func (plugin) RenderBlock(ctx plugins.Context, b plugins.Block) (string, error) {
	if b.Name != "measure" {
		return "", fmt.Errorf("measure does not own %q", b.Name)
	}
	if ctx.Markdown == nil {
		return "<pre>" + stdhtml.EscapeString(b.Body) + "</pre>", nil
	}
	body, err := ctx.Markdown(b.Body)
	if err != nil {
		return "", err
	}
	root := element("div", "zen-measure")
	nodes, err := html.ParseFragment(strings.NewReader(body), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return "", err
	}
	for _, n := range nodes {
		root.AppendChild(n)
	}

	names := columnNames(b.Attrs)
	var first *html.Node
	var count summary
	tables := findTables(root)
	for _, t := range tables {
		tr := rowsOf(t)
		if len(tr) == 0 {
			continue
		}
		cols, ok := columnsOf(tr[0], names)
		if !ok {
			continue
		}
		if first == nil {
			first = t
		}
		add := cols.result < 0
		if add {
			th := element("th", "")
			th.AppendChild(text(names.result))
			tr[0].AppendChild(th)
		}
		for i, row := range tr[1:] {
			cells := cellsOf(row)
			r, ok := cols.judge(cells, i)
			if ok && count.rows >= maxRows {
				count.over = true
				continue
			}
			var cell *html.Node
			if add {
				cell = element("td", "")
				for n := len(cells); n < cols.width; n++ {
					row.AppendChild(element("td", ""))
				}
				row.AppendChild(cell)
			}
			if !ok {
				continue
			}
			count.add(r.shown)
			if !add {
				for n := len(cells); n <= cols.result; n++ {
					c := element("td", "")
					row.AppendChild(c)
					cells = append(cells, c)
				}
				cell = cells[cols.result]
			}
			mark(cell, r)
		}
	}
	switch {
	case first != nil:
		// above the first table, and outside the frame another plugin drew around it
		at := first
		for p := first; p != root; p = p.Parent {
			if attr(p, "data-zen-plugin") != "" {
				at = p
			}
		}
		at.Parent.InsertBefore(count.node(), at)
	case len(tables) > 0 && ctx.Warn != nil:
		ctx.Warn(fmt.Sprintf("no table has both an %s and a %s column", names.expected, names.measured))
	}
	if count.over && ctx.Warn != nil {
		ctx.Warn(fmt.Sprintf("only the first %d rows are judged", maxRows))
	}

	var out strings.Builder
	if err := html.Render(&out, root); err != nil {
		return "", err
	}
	return out.String(), nil
}

// mark puts the badge of r into the Result cell. A result the plugin does not
// read stays as the author wrote it.
func mark(cell *html.Node, r rowResult) {
	if !r.keep {
		for c := cell.FirstChild; c != nil; c = cell.FirstChild {
			cell.RemoveChild(c)
		}
		badge := element("span", "zen-status zen-status-"+string(r.shown))
		badge.AppendChild(text(string(r.shown)))
		if r.worked {
			wrap := element("span", "zm-worked")
			wrap.Attr = append(wrap.Attr, html.Attribute{Key: "title", Val: workedTitle})
			wrap.AppendChild(badge)
			badge = wrap
		}
		cell.AppendChild(badge)
	}
	if r.disagrees != "" {
		note := element("span", "zm-disagree")
		note.AppendChild(text("the values say " + string(r.disagrees)))
		cell.AppendChild(text(" "))
		cell.AppendChild(note)
	}
}

type summary struct {
	rows, pass, fail, open int
	over                   bool
}

func (s *summary) add(v verdict) {
	s.rows++
	switch v {
	case pass:
		s.pass++
	case fail:
		s.fail++
	default:
		s.open++
	}
}

func (s summary) node() *html.Node {
	p := element("div", "zm-summary")
	part := func(tag string, n int, word verdict) {
		e := element(tag, "")
		e.AppendChild(text(fmt.Sprintf("%d %s", n, word)))
		p.AppendChild(e)
	}
	part("span", s.pass, pass)
	p.AppendChild(text(" · "))
	tag := "span"
	if s.fail > 0 {
		tag = "strong"
	}
	part(tag, s.fail, fail)
	p.AppendChild(text(" · "))
	part("span", s.open, open)
	return p
}
