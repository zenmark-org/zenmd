package measure

import (
	"fmt"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/zenmark-org/zenmd/engine/measure"
)

// What the block and the page check share: reading a rendered table and
// judging its rows.

type verdict = measure.Verdict

const (
	pass = measure.Pass
	fail = measure.Fail
	open = measure.Open

	maxRows = 2000 // rows judged in one block
)

type names struct{ expected, measured, result string }

// columnNames are the headings looked for: the defaults, or the block's
// expected=, measured= and result=.
func columnNames(attrs map[string]string) names {
	get := func(key, def string) string {
		if v := strings.Join(strings.Fields(attrs[key]), " "); v != "" {
			return v
		}
		return def
	}
	return names{get("expected", "Expected"), get("measured", "Measured"), get("result", "Result")}
}

// columns are the places of a table's columns; result and test are -1 when
// the table has none.
type columns struct{ expected, measured, result, test, width int }

// columnsOf reads the heading row. A table counts when it has both the
// Expected and the Measured column.
func columnsOf(head *html.Node, n names) (columns, bool) {
	cells := cellsOf(head)
	c := columns{-1, -1, -1, -1, len(cells)}
	for i, cell := range cells {
		t := textOf(cell)
		for _, f := range []struct {
			at   *int
			name string
		}{{&c.expected, n.expected}, {&c.measured, n.measured}, {&c.result, n.result}, {&c.test, "test"}} {
			if *f.at < 0 && strings.EqualFold(t, f.name) {
				*f.at = i
				break
			}
		}
	}
	return c, c.expected >= 0 && c.measured >= 0
}

type rowResult struct {
	shown     verdict // what the badge and the summary say
	worked    bool    // shown was worked out from the values
	keep      bool    // the Result cell holds text of the author's that stays
	disagrees verdict // what the values say when the author says otherwise
	severity  string  // of the problem to report; "" for none
	message   string
}

// judge judges row i (from 0) of the table. ok is false for an empty row.
func (c columns) judge(cells []*html.Node, i int) (r rowResult, ok bool) {
	texts := make([]string, len(cells))
	empty := true
	for j, cell := range cells {
		texts[j] = textOf(cell)
		empty = empty && texts[j] == ""
	}
	if empty {
		return r, false
	}
	at := func(j int) string {
		if j < 0 || j >= len(texts) {
			return ""
		}
		return texts[j]
	}

	e := measure.ParseExpect(at(c.expected))
	values, reason := measure.Judge(e, at(c.measured))
	written := at(c.result)
	if written == "-" || written == "–" || written == "—" {
		written = ""
	}
	said, known := measure.ParseResult(written)
	switch {
	case known:
		r.shown = said
		if values != open && values != said {
			r.disagrees = values
		}
	case written == "":
		r.shown, r.worked = values, values != open
	default:
		r.shown, r.keep = open, true
		if values == fail {
			r.disagrees = fail
		}
	}

	var what string
	switch {
	case values == open && reason != "":
		what, r.severity = reason, "warning"
	case known && r.disagrees != "":
		what, r.severity = fmt.Sprintf("written %s, but the values say %s", said, values), "warning"
	case values == fail:
		what, r.severity = reason, "warning"
	case r.shown == fail:
		what, r.severity = "written fail", "warning"
	case e.Kind == "text" && measure.LooksLikeValue(e.Text):
		what, r.severity = fmt.Sprintf("cannot read the expected value %q", e.Text), "suggestion"
	default:
		return r, true
	}
	r.message = c.name(texts, i) + ": " + what
	return r, true
}

// name is what a problem calls the row: its Test cell, else the first other
// cell with words in it, else its number.
func (c columns) name(texts []string, i int) string {
	if c.test >= 0 && c.test < len(texts) && texts[c.test] != "" {
		return texts[c.test]
	}
	for j, t := range texts {
		if j != c.expected && j != c.measured && j != c.result && t != "" && !measure.LooksLikeValue(t) {
			return t
		}
	}
	return fmt.Sprintf("row %d", i+1)
}

// findTables lists the tables under n in order, leaving out those of a
// measure block inside this one, which it has judged already.
func findTables(n *html.Node) []*html.Node {
	var out []*html.Node
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		switch {
		case c.Type != html.ElementNode || attr(c, "data-zen-plugin") == "measure":
		case c.DataAtom == atom.Table:
			out = append(out, c)
		default:
			out = append(out, findTables(c)...)
		}
	}
	return out
}

// rowsOf are the table's own rows, the heading row first.
func rowsOf(t *html.Node) []*html.Node {
	var out []*html.Node
	for c := t.FirstChild; c != nil; c = c.NextSibling {
		switch c.DataAtom {
		case atom.Tr:
			out = append(out, c)
		case atom.Thead, atom.Tbody, atom.Tfoot:
			out = append(out, rowsOf(c)...)
		}
	}
	return out
}

func cellsOf(row *html.Node) []*html.Node {
	var out []*html.Node
	for c := row.FirstChild; c != nil; c = c.NextSibling {
		if c.DataAtom == atom.Td || c.DataAtom == atom.Th {
			out = append(out, c)
		}
	}
	return out
}

// textOf is the words of a cell, without footnote marks and struck-out text.
func textOf(n *html.Node) string {
	var b strings.Builder
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		switch {
		case n.Type == html.TextNode:
			b.WriteString(n.Data)
		case n.DataAtom == atom.Del || n.DataAtom == atom.Script || n.DataAtom == atom.Style:
		case n.DataAtom == atom.Sup && n.FirstChild != nil && attr(n.FirstChild, "class") == "footnote-ref":
		default:
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c)
			}
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func element(tag, class string) *html.Node {
	n := &html.Node{Type: html.ElementNode, Data: tag, DataAtom: atom.Lookup([]byte(tag))}
	if class != "" {
		n.Attr = []html.Attribute{{Key: "class", Val: class}}
	}
	return n
}

func text(s string) *html.Node { return &html.Node{Type: html.TextNode, Data: s} }
