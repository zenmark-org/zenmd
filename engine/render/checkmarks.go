package render

import (
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	east "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

// checkmarks is the goldmark extension that makes every [x], [X] and [ ] a check: the task-list box with the
// class zen-tick, and a standalone one in a table cell or in text. Register it after extension.GFM.
type checkmarks struct{}

// kindCheck is the kind of the inline node of a [x] or [ ] standing in text.
var kindCheck = ast.NewNodeKind("Check")

// checkNode is a [x], [X] or [ ] in text.
type checkNode struct {
	ast.BaseInline
	checked bool
	source  string // as written: [x], [X] or [ ]
}

func (n *checkNode) Kind() ast.NodeKind { return kindCheck }

func (n *checkNode) Dump(src []byte, level int) {
	ast.DumpHelper(n, src, level, map[string]string{"Checked": map[bool]string{true: "true", false: "false"}[n.checked]}, nil)
}

func (checkmarks) Extend(m goldmark.Markdown) {
	m.Parser().AddOptions(parser.WithASTTransformers(util.Prioritized(checkTransformer{}, 900)))
	// GFM's task box renderer has priority 500; the lower number wins.
	m.Renderer().AddOptions(renderer.WithNodeRenderers(util.Prioritized(checkRenderer{}, 400)))
}

type checkRenderer struct{}

func (checkRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(east.KindTaskCheckBox, func(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			writeTick(w, n.(*east.TaskCheckBox).IsChecked)
			_ = w.WriteByte(' ') // as GFM's own renderer: the box, a space, the item's text
		}
		return ast.WalkContinue, nil
	})
	reg.Register(kindCheck, func(w util.BufWriter, _ []byte, n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			writeTick(w, n.(*checkNode).checked)
		}
		return ast.WalkContinue, nil
	})
}

func writeTick(w util.BufWriter, checked bool) {
	_, _ = w.WriteString(`<input type="checkbox" class="zen-tick" disabled`)
	if checked {
		_, _ = w.WriteString(` checked`)
	}
	_ = w.WriteByte('>')
}

type checkTransformer struct{}

func (checkTransformer) Transform(doc *ast.Document, reader text.Reader, _ parser.Context) {
	checkWalk(doc, reader.Source())
}

// checkWalk looks for checks in the inline text under n, except in code, links, images and raw HTML.
func checkWalk(n ast.Node, src []byte) {
	switch n.(type) {
	case *ast.CodeSpan, *ast.Link, *ast.Image, *ast.AutoLink, *ast.RawHTML, *ast.CodeBlock, *ast.FencedCodeBlock, *ast.HTMLBlock:
		return
	}
	checkText(n, src)
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		checkWalk(c, src)
	}
}

// checkText replaces the standalone checks in the Text children of parent. goldmark splits "a [x] b" into
// several Text nodes ("a [", "x]", " b"), so a run of neighbouring Text nodes is read as one string.
func checkText(parent ast.Node, src []byte) {
	for c := parent.FirstChild(); c != nil; {
		t, ok := c.(*ast.Text)
		if !ok || t.IsRaw() {
			c = c.NextSibling()
			continue
		}
		var run []*ast.Text
		var s []byte
		var from []int // the index in s where each node of the run starts
		for n := ast.Node(t); n != nil; n = n.NextSibling() {
			tn, ok := n.(*ast.Text)
			if !ok || tn.IsRaw() {
				break
			}
			run = append(run, tn)
			from = append(from, len(s))
			s = append(s, tn.Segment.Value(src)...)
			if tn.SoftLineBreak() || tn.HardLineBreak() {
				s = append(s, ' ') // a line break reads as a space
			}
		}
		last := run[len(run)-1]
		at := findCheck(s, run[0].PreviousSibling() == nil, last.NextSibling() == nil)
		if at < 0 {
			c = last.NextSibling()
			continue
		}
		c = spliceCheck(parent, run, from, at, at+3, s[at:at+3])
	}
}

// findCheck is the index of the first standalone [x], [X] or [ ] in s: at the start of the text or after a
// space, and at its end or before a space or one of . , ; : ! ? ). atStart and atEnd say s begins and ends
// the text of its parent. It returns -1 when there is none.
func findCheck(s []byte, atStart, atEnd bool) int {
	for i := 0; i+2 < len(s); i++ {
		if s[i] != '[' || s[i+2] != ']' || (s[i+1] != 'x' && s[i+1] != 'X' && s[i+1] != ' ') {
			continue
		}
		if i == 0 && !atStart || i > 0 && s[i-1] != ' ' && s[i-1] != '\t' {
			continue
		}
		if i+3 == len(s) && !atEnd {
			continue
		}
		if i+3 < len(s) && !isCheckEnd(s[i+3]) {
			continue
		}
		return i
	}
	return -1
}

func isCheckEnd(b byte) bool {
	switch b {
	case ' ', '\t', '.', ',', ';', ':', '!', '?', ')':
		return true
	}
	return false
}

// spliceCheck cuts s[a:b] out of the run of Text nodes and puts a check node in its place. It returns the
// node after the check, where the search goes on.
func spliceCheck(parent ast.Node, run []*ast.Text, from []int, a, b int, token []byte) ast.Node {
	chk := &checkNode{checked: token[1] != ' ', source: string(token)}
	inserted := false
	for i, t := range run {
		ns := from[i]
		ne := ns + t.Segment.Len()
		if ne <= a || ns >= b {
			continue // outside the check
		}
		seg := t.Segment
		hasLeft, hasRight := ns < a, ne > b
		if hasLeft {
			t.Segment.Stop = seg.Start + (a - ns)
			soft, hard := t.SoftLineBreak(), t.HardLineBreak()
			t.SetSoftLineBreak(false)
			t.SetHardLineBreak(false)
			parent.InsertAfter(parent, t, chk)
			inserted = true
			if hasRight { // the check is inside this one node: the rest becomes a node of its own
				r := ast.NewTextSegment(text.NewSegment(seg.Start+(b-ns), seg.Stop))
				r.SetSoftLineBreak(soft)
				r.SetHardLineBreak(hard)
				parent.InsertAfter(parent, chk, r)
			} else if soft || hard { // the line break stays, on an empty node after the check
				r := ast.NewTextSegment(text.NewSegment(seg.Stop, seg.Stop))
				r.SetSoftLineBreak(soft)
				r.SetHardLineBreak(hard)
				parent.InsertAfter(parent, chk, r)
			}
			continue
		}
		if !inserted {
			parent.InsertBefore(parent, t, chk)
			inserted = true
		}
		switch {
		case hasRight:
			t.Segment.Start = seg.Start + (b - ns)
		case t.SoftLineBreak() || t.HardLineBreak(): // keep the line break on an empty node
			t.Segment = text.NewSegment(seg.Stop, seg.Stop)
		default:
			parent.RemoveChild(parent, t)
		}
	}
	return chk.NextSibling()
}
