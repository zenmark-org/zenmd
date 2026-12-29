package recipes

import (
	stdhtml "html"
	"net/url"
	"path"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

var markdown = goldmark.New(goldmark.WithExtensions(extension.GFM))

// FromMarkdown reads the :::ingredients blocks of a page: the servings they are written for (the
// first block's option, else the page's servings:, else 0) and their lines. A block written for
// other servings is scaled to the first's. A page with no such block has no lines.
func FromMarkdown(src []byte) (servings int, lines []Line) {
	meta, body, _ := config.SplitFrontmatter(src)
	page, ok := ServingsOf(meta["servings"])
	if !ok {
		page = 0
	}
	first := true
	for _, sp := range plugins.ScanContainers(body) {
		if sp.Name != "ingredients" {
			continue
		}
		n := page
		if v, given := sp.Attrs["servings"]; given {
			if n, ok = ServingsOf(v); !ok {
				n = 0
			}
		}
		if first {
			servings, first = n, false
		}
		for _, item := range listItems([]byte(sp.Body)) {
			lines = append(lines, Scale(ParseLine(item), n, servings))
		}
	}
	return servings, lines
}

var directiveRE = regexp.MustCompile(`:[a-z][a-z0-9-]*\[([^\]]*)\](?:\{[^}]*\})?`)

// listItems is the plain text of every list item of the markdown, nested ones after their parent.
func listItems(src []byte) (out []string) {
	doc := markdown.Parser().Parse(text.NewReader(src))
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if _, ok := n.(*ast.ListItem); !ok || !entering {
			return ast.WalkContinue, nil
		}
		c := n.FirstChild()
		if c == nil || (c.Kind() != ast.KindTextBlock && c.Kind() != ast.KindParagraph) {
			return ast.WalkContinue, nil
		}
		var b strings.Builder
		inlineText(&b, c, src)
		if s := plain(directiveRE.ReplaceAllString(b.String(), "$1")); s != "" {
			out = append(out, s)
		}
		return ast.WalkContinue, nil
	})
	return out
}

// inlineText writes the text a reader sees of n: no tags, no link addresses, no images.
func inlineText(b *strings.Builder, n ast.Node, src []byte) {
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch t := c.(type) {
		case *ast.Text:
			v := t.Segment.Value(src)
			if n.Kind() != ast.KindCodeSpan {
				v = []byte(stdhtml.UnescapeString(string(util.UnescapePunctuations(v))))
			}
			b.Write(v)
			if t.SoftLineBreak() || t.HardLineBreak() {
				b.WriteByte(' ')
			}
		case *ast.String:
			b.Write(t.Value)
		case *ast.AutoLink:
			b.Write(t.Label(src))
		case *extast.TaskCheckBox, *ast.RawHTML, *ast.Image:
		default:
			inlineText(b, c, src)
		}
	}
}

// Links is the markdown pages src links to, in order, as written but without the anchor.
func Links(src []byte) (out []string) {
	_, body, _ := config.SplitFrontmatter(src)
	doc := markdown.Parser().Parse(text.NewReader(body))
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		l, ok := n.(*ast.Link)
		if !ok || !entering {
			return ast.WalkContinue, nil
		}
		u, err := url.Parse(string(l.Destination))
		if err == nil && u.Scheme == "" && u.Host == "" && strings.EqualFold(path.Ext(u.Path), ".md") {
			out = append(out, u.Path)
		}
		return ast.WalkContinue, nil
	})
	return out
}
