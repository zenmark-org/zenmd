// Package pinout draws a module's pins as a labelled diagram from a table
// (specs/plugins/pinout). :::pinout holds a markdown table with the columns
// Pin, Name, Side and, optionally, Use and Kind, or names a CSV or YAML file of
// the folder with src=. Go lays the pins out on the outline of the module as an
// SVG and writes the same pins as a table under it.
//
// Cells are plain text: every one is escaped into SVG text, a <title> or a
// table cell, and none is rendered as markdown. assets/pinout.js links a pin
// with its row and marks the drawing for the figure view (plugins/diagrams).
package pinout

import (
	"embed"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"sort"
	"strings"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

//go:embed assets/pinout.css assets/pinout.js
var assets embed.FS

const defaultTitle = "Pinout"

var columns = []string{"pin", "name", "side", "use", "kind"}

var knownOptions = map[string]bool{
	"title": true, "src": true, "table": true, "used": true, "part": true,
	"pin": true, "name": true, "side": true, "use": true, "kind": true,
	"arg": true, "id": true, "class": true, // the dialects add these
}

type plugin struct{}

// New returns the pinout plugin.
func New() plugins.Plugin { return plugin{} }

func (plugin) Manifest() plugins.Manifest {
	return plugins.Manifest{
		ID:          "pinout",
		Version:     "0.1.0",
		APIVersion:  plugins.APIVersion,
		Category:    "figures",
		Description: "Pinout diagrams: a module's pins drawn from a table",
		Default:     false,
		Blocks:      []string{"pinout"},
		Allow:       allow,
		Help: plugins.Help{
			Summary: "A pinout draws a module's pins from a table with the columns Pin, Name, Side (left, right, top, bottom) and optionally Use and Kind (power, ground, gpio, analog, bus, control, nc), or from a file with src=pins.csv or .yml. Pointing at a pin lights its row. Options: title, part, table=false, used=true (only pins with a use), and pin=, name=, side=, use=, kind= to rename columns.",
			Snippets: []plugins.Snippet{
				{Title: "A board's pins", Markdown: ":::pinout{title=\"FeatherS3[D]\" part=feathers3d}\n| Pin | Name | Side  | Use    | Kind    |\n|-----|------|-------|--------|---------|\n| 1   | RST  | left  |        | control |\n| 2   | 3V3  | left  | 3.3 V  | power   |\n| 4   | GND  | left  | Ground | ground  |\n| 7   | IO14 | right | LED    | gpio    |\n| 8   | IO17 | right | Button | gpio    |\n:::\n"},
				{Title: "Only the pins in use, no table", Markdown: ":::pinout{title=Sensor used=true table=false}\n| Pin | Name | Side | Use  | Kind  |\n|-----|------|------|------|-------|\n| 1   | VCC  | top  | 3V3  | power |\n| 2   | SDA  | top  | Data | bus   |\n| 3   | NC   | top  |      | nc    |\n:::\n"},
			},
		},
	}
}

// allow is what the drawing and table need beyond the base policy.
var allow = []plugins.AllowRule{
	{Element: "svg", Attrs: []string{"viewbox", "width", "height", "font-family", "font-size", "data-pinout"}},
	{Element: "g", Attrs: []string{"data-i", "data-pin", "data-net", "data-used", "data-muted"}},
	{Element: "rect", Attrs: []string{"x", "y", "width", "height", "rx", "fill", "stroke", "stroke-width", "stroke-dasharray", "data-base", "data-ring", "data-part"}},
	{Element: "line", Attrs: []string{"x1", "y1", "x2", "y2", "stroke", "stroke-width"}},
	{Element: "circle", Attrs: []string{"cx", "cy", "r", "fill"}},
	{Element: "text", Attrs: []string{"x", "y", "text-anchor", "dominant-baseline", "font-size", "font-weight", "fill", "transform", "data-muted"}},
	{Element: "title"},
	{Element: "tr", Attrs: []string{"data-i"}},
	{Element: "th", Attrs: []string{"scope"}},
}

func (plugin) Assets() fs.FS {
	sub, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err)
	}
	return sub
}

func (plugin) Entry() plugins.Assets {
	return plugins.Assets{CSS: []string{"pinout.css"}, JS: []string{"pinout.js"}}
}

// colOptions is the column names a block's options rename.
func colOptions(attrs map[string]string) map[string]string {
	m := map[string]string{}
	for _, c := range columns {
		if v := strings.TrimSpace(attrs[c]); v != "" {
			m[c] = v
		}
	}
	return m
}

func off(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "false", "no", "0", "off":
		return true
	}
	return false
}

// load reads the pins of a block: its src file, else its body. The error is a
// source that cannot be read.
func load(ctx plugins.Context, attrs map[string]string, body string) ([]Pin, []plugins.Problem, error) {
	cols := colOptions(attrs)
	src := strings.TrimSpace(attrs["src"])
	if src == "" {
		pins, probs := ParseTable(body, cols)
		return pins, probs, nil
	}
	if ctx.ReadFile == nil {
		return nil, nil, errors.New("src needs an open folder")
	}
	data, err := ctx.ReadFile(src)
	if err != nil {
		return nil, nil, err
	}
	pins, probs := ParseFile(src, data, cols)
	for i := range pins {
		pins[i].Line = 0 // a line of the file, not of the page
	}
	for i := range probs {
		probs[i].Line = 0
	}
	if strings.TrimSpace(body) != "" {
		probs = append(probs, plugins.Problem{Severity: "warning", Message: "with src the block's body is ignored"})
	}
	return pins, probs, nil
}

func (plugin) RenderBlock(ctx plugins.Context, b plugins.Block) (string, error) {
	if b.Name != "pinout" {
		return "", fmt.Errorf("pinout does not own %q", b.Name)
	}
	warn := func(msg string) {
		if ctx.Warn != nil {
			ctx.Warn(msg)
		}
	}
	var unknown []string
	for k := range b.Attrs {
		if !knownOptions[k] {
			unknown = append(unknown, k)
		}
	}
	sort.Strings(unknown)
	for _, k := range unknown {
		warn("option " + k + " is not supported and was ignored")
	}

	pins, probs, err := load(ctx, b.Attrs, b.Body)
	if err != nil {
		return "", err
	}
	for _, p := range probs {
		warn(p.Message)
	}
	usedOnly := false
	if v, ok := b.Attrs["used"]; ok && !off(v) {
		usedOnly = true
		pins = used(pins)
	}

	const open = `<div class="zen-block zen-pinout"><div class="zen-block-body">`
	if len(pins) == 0 {
		return open + `<div class="zen-block-status">No pins</div></div></div>`, nil
	}
	title := strings.TrimSpace(b.Attrs["title"])
	if title == "" {
		title = strings.TrimSpace(b.Attrs["arg"])
	}
	if title == "" {
		title = defaultTitle
	}
	var sb strings.Builder
	sb.WriteString(open + `<div class="zen-pinout-drawing">`)
	sb.WriteString(draw(title, strings.TrimSpace(b.Attrs["part"]), pins, usedOnly))
	sb.WriteString(`</div>`)
	if !off(b.Attrs["table"]) {
		writeTable(&sb, pins, b.Attrs)
	}
	sb.WriteString(`</div></div>`)
	return sb.String(), nil
}

// used is the pins that have a use.
func used(pins []Pin) []Pin {
	out := make([]Pin, 0, len(pins))
	for _, p := range pins {
		if p.Use != "" {
			out = append(out, p)
		}
	}
	return out
}

// writeTable lists the pins in the drawing's order; data-i pairs a row with its pin.
func writeTable(sb *strings.Builder, pins []Pin, attrs map[string]string) {
	sb.WriteString(`<div class="zen-pinout-table"><table><thead><tr>`)
	for _, h := range [][2]string{{"pin", "Pin"}, {"name", "Name"}, {"use", "Use"}, {"kind", "Kind"}} {
		label := h[1]
		if v := strings.TrimSpace(attrs[h[0]]); v != "" {
			label = v
		}
		sb.WriteString(`<th scope="col">` + html.EscapeString(clip(label, maxCell)) + `</th>`)
	}
	sb.WriteString(`</tr></thead><tbody>`)
	for i, p := range pins {
		fmt.Fprintf(sb, `<tr data-i="%d">`, i)
		for _, v := range []string{p.Number, p.Name, p.Use, p.Kind} {
			sb.WriteString("<td>" + html.EscapeString(v) + "</td>")
		}
		sb.WriteString("</tr>")
	}
	sb.WriteString(`</tbody></table></div>`)
}
