package steps

// The Go side of what steps does for an SVG file (renderFile, then assets/steps.js), for an SVG a
// plugin already holds. The SVG stays in the page, so it follows the page's colours, and its step
// groups become the block's list: the script then finds the parts as it does in any inline figure.

import (
	"encoding/xml"
	"errors"
	"html"
	"io"
	"strconv"
	"strings"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

const (
	maxInlineElements = 50000
	stepsWrapper      = `data-zen-plugin="steps"`
)

type svgNode struct {
	name  string
	attrs []xml.Attr
	kids  []*svgNode
	text  string // of a text node (name "")
}

func (n *svgNode) attr(name string) string {
	for _, a := range n.attrs {
		if a.Name.Space == "" && a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func parseSVG(src string) (*svgNode, error) {
	bad := errors.New("not an SVG")
	d := xml.NewDecoder(strings.NewReader(src))
	var root *svgNode
	var stack []*svgNode
	count := 0
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, bad
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if count++; count > maxInlineElements {
				return nil, errors.New("the SVG has too many elements")
			}
			n := &svgNode{name: t.Name.Local, attrs: t.Copy().Attr}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.kids = append(p.kids, n)
			} else if root == nil && n.name == "svg" {
				root = n
			} else {
				return nil, bad
			}
			stack = append(stack, n)
		case xml.EndElement:
			stack = stack[:len(stack)-1]
		case xml.CharData:
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.kids = append(p.kids, &svgNode{text: string(t)})
			}
		}
	}
	if root == nil {
		return nil, bad
	}
	return root, nil
}

func isStepGroup(n *svgNode) bool {
	if n.name != "g" {
		return false
	}
	for _, c := range strings.Fields(n.attr("class")) {
		if c == "step" {
			return true
		}
	}
	for _, a := range n.attrs {
		if a.Name.Local == "data-step" {
			return true
		}
	}
	return false
}

func partName(n *svgNode) string {
	v := n.attr("data-id")
	if v == "" {
		v = n.attr("id")
	}
	if !nameRE.MatchString(v) || strings.Contains(v, "*") {
		return ""
	}
	return v
}

// takeSteps reads the step groups of the drawing in document order (one inside another is part of it) and
// makes each ready for the list: its <title> and class go, and it gets the names the list calls its parts by.
func takeSteps(root *svgNode) []Step {
	var out []Step
	var walk func(n *svgNode)
	walk = func(n *svgNode) {
		if !isStepGroup(n) || len(out) >= MaxSteps {
			for _, k := range n.kids {
				walk(k)
			}
			return
		}
		caption, names := "", []string(nil)
		kids := n.kids[:0]
		shapes := 0
		for _, k := range n.kids {
			if k.name == "title" {
				if caption == "" {
					caption = textOf(k)
				}
				continue
			}
			kids = append(kids, k)
			if k.name != "" {
				shapes++
				if name := partName(k); name != "" && len(names) < maxNames {
					names = append(names, name)
				}
			}
		}
		n.kids = kids
		if caption == "" {
			caption = n.attr("aria-label")
		}
		if caption = strings.Join(strings.Fields(caption), " "); caption == "" {
			caption = "Step " + strconv.Itoa(len(out)+1)
		}
		own := partName(n)
		attrs := []xml.Attr{{Name: xml.Name{Local: "data-step"}, Value: strconv.Itoa(len(out) + 1)}}
		for _, a := range n.attrs {
			switch a.Name.Local {
			case "class", "data-step", "aria-label", "data-id", "id":
			default:
				attrs = append(attrs, a)
			}
		}
		if len(names) == 0 && shapes > 0 {
			if own == "" {
				own = "zen-step-" + strconv.Itoa(len(out)+1)
			}
			names = []string{own}
		}
		if own != "" {
			attrs = append(attrs, xml.Attr{Name: xml.Name{Local: "data-id"}, Value: own})
		}
		n.attrs = attrs
		out = append(out, Step{IDs: names, Caption: caption})
	}
	walk(root)
	return out
}

func textOf(n *svgNode) string {
	var sb strings.Builder
	sb.WriteString(n.text)
	for _, k := range n.kids {
		sb.WriteString(textOf(k))
	}
	return sb.String()
}

// The characters markdown and its extensions read are written as references in the SVG, which is put
// on one line: no line of it can end an HTML block or a container.
var svgEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&#34;", "'", "&#39;",
	"$", "&#36;", "{", "&#123;", "}", "&#125;", "\n", " ", "\r", " ")

func writeSVG(sb *strings.Builder, n *svgNode) {
	if n.name == "" {
		sb.WriteString(svgEscaper.Replace(n.text))
		return
	}
	sb.WriteString("<" + n.name)
	for _, a := range n.attrs {
		if a.Name.Space != "" || a.Name.Local == "xmlns" {
			continue
		}
		sb.WriteString(" " + a.Name.Local + `="` + svgEscaper.Replace(a.Value) + `"`)
	}
	sb.WriteString(">")
	for _, k := range n.kids {
		writeSVG(sb, k)
	}
	sb.WriteString("</" + n.name + ">")
}

// plainCaption is a caption as markdown that reads as exactly its text. A colon is a reference, so a
// step without parts is not read as "names: caption".
func plainCaption(s string) string {
	var sb strings.Builder
	for _, r := range s {
		switch {
		case r == ':':
			sb.WriteString("&#58;")
			continue
		case r < 0x80 && strings.ContainsRune("!\"#$%&'()*+,-./;<=>?@[\\]^_`{|}~", r):
			sb.WriteByte('\\')
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

// InlineSVG renders a steps block over an SVG the caller holds. Its step groups (<g class="step"> or
// data-step) are the steps, their <title> or aria-label the captions (plain text), and the data-id of a
// group's children the parts the list names. opts: "class" is added to the element around the svg;
// "start", "play" and "speed" are the block's options.
//
// The caller's manifest must allow the SVG's elements and attributes, "data-step" and "data-id" on g
// among them: what it does not allow is removed with the rest of the page's sanitising. Every element
// needs one allowed attribute. When the steps plugin is off for the page the finished drawing and the
// numbered list are returned, with a warning.
func InlineSVG(ctx plugins.Context, svg string, opts map[string]string) (string, error) {
	root, err := parseSVG(svg)
	if err != nil {
		return "", err
	}
	list := takeSteps(root)
	classes := []string{"zen-steps-svg"}
	for _, c := range strings.Fields(opts["class"]) {
		if classRE.MatchString(c) {
			classes = append(classes, c)
		}
	}
	var fig strings.Builder
	fig.WriteString(`<div class="` + strings.Join(classes, " ") + `">`)
	writeSVG(&fig, root)
	fig.WriteString(`</div>`)

	if ctx.Markdown != nil && len(list) > 0 {
		var src strings.Builder
		src.WriteString(":::steps")
		var attrs []string
		for _, k := range []string{"start", "speed"} {
			if v := opts[k]; classRE.MatchString(v) || isNumber(v) {
				attrs = append(attrs, k+"="+v)
			}
		}
		if v, ok := opts["play"]; ok && v != "false" {
			attrs = append(attrs, "play")
		}
		if len(attrs) > 0 {
			src.WriteString("{" + strings.Join(attrs, " ") + "}")
		}
		src.WriteString("\n")
		for _, s := range list {
			src.WriteString("- ")
			if len(s.IDs) > 0 {
				src.WriteString(strings.Join(s.IDs, ", ") + ": ")
			}
			src.WriteString(plainCaption(s.Caption) + "\n")
		}
		src.WriteString("\n" + fig.String() + "\n:::\n")
		out, err := ctx.Markdown(src.String())
		if err != nil {
			return "", err
		}
		if strings.Contains(out, stepsWrapper) {
			return out, nil
		}
		if ctx.Warn != nil {
			ctx.Warn("the steps plugin is off, so the finished drawing is shown; turn it on for the step controls")
		}
	}

	var sb strings.Builder
	sb.WriteString(`<div class="zen-block zen-steps">`)
	if len(list) > 0 {
		sb.WriteString(`<ol class="zen-steps-list">`)
		for _, s := range list {
			sb.WriteString("<li>" + html.EscapeString(s.Caption) + "</li>")
		}
		sb.WriteString(`</ol>`)
	}
	sb.WriteString(`<div class="zen-steps-figure">` + fig.String() + `</div></div>`)
	return sb.String(), nil
}

func isNumber(s string) bool {
	_, err := strconv.ParseUint(s, 10, 32)
	return err == nil
}
