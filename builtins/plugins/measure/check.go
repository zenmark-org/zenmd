package measure

import (
	"bytes"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	east "github.com/yuin/goldmark/extension/ast"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	gmtext "github.com/yuin/goldmark/text"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

// block is one measure block of the source. line is the line its body starts on.
type block struct {
	line  int
	body  string
	attrs map[string]string
}

// CheckPage reports, with the line of the row, each fail, contradicted result,
// unit mismatch and unreadable expectation of the page's measure blocks.
func (plugin) CheckPage(_ plugins.Context, _ map[string]any, src []byte) []plugins.Problem {
	if !bytes.Contains(src, []byte("measure")) {
		return nil
	}
	src = bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n"))
	md := goldmark.New(goldmark.WithExtensions(extension.GFM, extension.Footnote), goldmark.WithRendererOptions(gmhtml.WithUnsafe()))
	found := map[int]plugins.Problem{} // by line: a block inside a block reads its rows again
	budget := 8 * len(src)             // blocks nested in blocks are read again, as deep as a page renders
	for _, b := range blocksOf(src) {
		if budget -= len(b.body); budget < 0 {
			break
		}
		checkBlock(md, b, found)
	}
	lines := make([]int, 0, len(found))
	for l := range found {
		lines = append(lines, l)
	}
	slices.Sort(lines)
	var out []plugins.Problem
	for _, l := range lines {
		out = append(out, found[l])
	}
	return out
}

// checkBlock parses the block's tables with the page's markdown parser, so a
// cell is read as the block reads it.
func checkBlock(md goldmark.Markdown, b block, found map[int]plugins.Problem) {
	// Fences of containers inside the block are not rows of the table above them.
	lines := strings.Split(b.body, "\n")
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), ":::") {
			lines[i] = ""
		}
	}
	body := []byte(strings.Join(lines, "\n"))
	doc := md.Parser().Parse(gmtext.NewReader(body))
	judged := 0
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || n.Kind() != east.KindTable {
			return ast.WalkContinue, nil
		}
		at := textStart(n.FirstChild())
		if at < 0 {
			return ast.WalkSkipChildren, nil
		}
		header := b.line + bytes.Count(body[:at], []byte("\n"))
		var buf bytes.Buffer
		if md.Renderer().Render(&buf, body, n) != nil {
			return ast.WalkSkipChildren, nil
		}
		nodes, err := html.ParseFragment(&buf, &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
		if err != nil || len(nodes) == 0 {
			return ast.WalkSkipChildren, nil
		}
		tr := rowsOf(nodes[0])
		if len(tr) == 0 {
			return ast.WalkSkipChildren, nil
		}
		cols, ok := columnsOf(tr[0], columnNames(b.attrs))
		if !ok {
			return ast.WalkSkipChildren, nil
		}
		for i, row := range tr[1:] {
			r, ok := cols.judge(cellsOf(row), i)
			if !ok {
				continue
			}
			if judged++; judged > maxRows {
				break
			}
			if r.severity != "" {
				line := header + 2 + i // the delimiter row is between
				found[line] = plugins.Problem{Line: line, Severity: r.severity, Message: r.message}
			}
		}
		return ast.WalkSkipChildren, nil
	})
}

// textStart is where the first text under n begins in the source, or -1.
func textStart(n ast.Node) int {
	at := -1
	if n == nil {
		return at
	}
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if t, ok := c.(*ast.Text); ok && entering {
			at = t.Segment.Start
			return ast.WalkStop, nil
		}
		return ast.WalkContinue, nil
	})
	return at
}

// blocksOf finds the measure blocks: containers (:::measure) and fences.
func blocksOf(src []byte) []block {
	var out []block
	for _, s := range plugins.ScanContainers(src) {
		if s.Name == "measure" {
			out = append(out, block{line: bytes.Count(src[:s.Start], []byte("\n")) + 2, body: s.Body, attrs: s.Attrs})
		}
	}
	lines := strings.Split(string(src), "\n")
	for i := 0; i < len(lines); i++ {
		fence, info := fenceOf(lines[i])
		if fence == "" {
			continue
		}
		start := i + 1
		for i++; i < len(lines); i++ {
			if t := strings.TrimSpace(lines[i]); strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]) == "" {
				break
			}
		}
		name, rest := info, ""
		if j := strings.IndexAny(info, " \t{"); j >= 0 {
			name, rest = info[:j], strings.TrimSpace(info[j:])
		}
		if name != "measure" {
			continue
		}
		attrs, _ := plugins.ParseAttrs(rest)
		out = append(out, block{line: start + 1, body: strings.Join(lines[start:min(i, len(lines))], "\n"), attrs: attrs})
	}
	return out
}

// fenceOf reads the opening line of a code fence: its run of ` or ~ and its
// info string.
func fenceOf(line string) (fence, info string) {
	s := strings.TrimLeft(line, " ")
	if len(line)-len(s) > 3 || s == "" || (s[0] != '`' && s[0] != '~') {
		return "", ""
	}
	n := len(s) - len(strings.TrimLeft(s, s[:1]))
	if n < 3 || (s[0] == '`' && strings.Contains(s[n:], "`")) {
		return "", ""
	}
	return s[:n], strings.TrimSpace(s[n:])
}
