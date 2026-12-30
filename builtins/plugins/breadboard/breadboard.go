// Package breadboard draws a breadboard layout file: :::breadboard{src=…}
// shows the board, the controller, the parts and the wires, built up one step
// at a time with the steps plugin's controls, and the wiring tables under it.
// engine/breadboard does the reading and drawing; `zenmd breadboard` shares it.
package breadboard

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/zenmark-org/zenmd/builtins/plugins/steps"
	"github.com/zenmark-org/zenmd/engine/breadboard"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

//go:embed assets/breadboard.css assets/breadboard.js
var assets embed.FS

type plugin struct{}

// New returns the breadboard plugin.
func New() plugins.Plugin { return plugin{} }

// The elements and attributes of engine/breadboard's drawing. The sanitiser lowercases names; the HTML
// parser puts viewBox back.
var allow = func() []plugins.AllowRule {
	rule := func(element, attrs string) plugins.AllowRule {
		return plugins.AllowRule{Element: element, Attrs: strings.Fields(attrs)}
	}
	paint := "fill fill-opacity stroke stroke-width stroke-opacity data-paper "
	return []plugins.AllowRule{
		rule("svg", "viewbox width height font-family role aria-label data-breadboard"),
		rule("g", "data-id data-step"),
		rule("rect", paint+"x y width height rx"),
		rule("circle", paint+"cx cy r"),
		rule("ellipse", paint+"cx cy rx ry"),
		rule("line", paint+"x1 y1 x2 y2 stroke-linecap"),
		rule("path", paint+"d stroke-linecap stroke-dasharray"),
		rule("text", paint+"x y font-size text-anchor font-weight transform"),
	}
}()

func (plugin) Manifest() plugins.Manifest {
	return plugins.Manifest{
		ID:          "breadboard",
		Version:     "0.1.0",
		APIVersion:  plugins.APIVersion,
		Category:    "figures",
		Description: "Breadboard layouts: parts and wires, one step at a time",
		Default:     false,
		Blocks:      []string{"breadboard"},
		Allow:       allow,
		Help: plugins.Help{
			Summary: "Draws a breadboard from a layout file (<name>.breadboard.yml): the board, the controller with its pin names, each part in its holes and each wire, built up one step at a time, with the wiring table under it. Turn the steps plugin on too. Options: src, steps=false (the finished board), table=false, and the steps' start, play and speed. zenmd breadboard draw writes the same drawing as an SVG file, and zenmd breadboard check lists a file's problems.",
			Snippets: []plugins.Snippet{
				{Title: "A layout", Markdown: ":::breadboard{src=/hardware/breadboard/led.breadboard.yml}\n:::\n"},
				{Title: "The finished board only", Markdown: ":::breadboard{src=/hardware/breadboard/led.breadboard.yml steps=false table=false}\n:::\n"},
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

func (plugin) Entry() plugins.Assets {
	return plugins.Assets{CSS: []string{"breadboard.css"}, JS: []string{"breadboard.js"}}
}

var knownOptions = map[string]bool{"src": true, "steps": true, "table": true, "start": true, "play": true, "speed": true, "title": true, "arg": true}

// fileOf is the layout a block names: its src option, or the MyST argument.
func fileOf(attrs map[string]string) string {
	if v := strings.TrimSpace(attrs["src"]); v != "" {
		return v
	}
	return strings.TrimSpace(attrs["arg"])
}

// load reads and parses a layout. The error is for a file that gives nothing to draw.
func load(ctx plugins.Context, src string) (breadboard.Layout, []breadboard.Problem, error) {
	if ctx.ReadFile == nil {
		return breadboard.Layout{}, nil, errors.New("needs an open folder")
	}
	data, err := ctx.ReadFile(src)
	if err != nil {
		return breadboard.Layout{}, nil, err
	}
	l, probs := breadboard.Parse(data)
	if len(l.Parts) == 0 && len(l.Wires) == 0 && l.Controller == nil && l.Meter == nil {
		if len(probs) > 0 {
			return l, probs, fmt.Errorf("%s:%d: %s", src, probs[0].Line, probs[0].Message)
		}
		return l, nil, fmt.Errorf("%s has nothing to draw", src)
	}
	return l, append(probs, l.Check()...), nil
}

// RenderBlock draws the layout. Its problems are the page's (CheckPage), not warnings of the render.
func (plugin) RenderBlock(ctx plugins.Context, b plugins.Block) (string, error) {
	if b.Name != "breadboard" {
		return "", fmt.Errorf("breadboard does not own %q", b.Name)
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
		warn("option :" + k + ": is not supported and was ignored")
	}
	src := fileOf(b.Attrs)
	if src == "" {
		return "", errors.New("needs src=, the path of a .breadboard.yml file")
	}
	l, _, err := load(ctx, src)
	if err != nil {
		return "", err
	}

	var sb strings.Builder
	if b.Attrs["steps"] == "false" {
		// The finished board: the steps' groups are only groups.
		svg := strings.ReplaceAll(titleRE.ReplaceAllString(l.SVG(), ""), `<g class="step">`, `<g data-step="0">`)
		sb.WriteString(`<div class="zen-block zen-breadboard"><div class="zen-breadboard-figure">` + svg + `</div></div>`)
	} else {
		opts := map[string]string{"class": "zen-breadboard-figure"}
		for _, k := range []string{"start", "play", "speed"} {
			if v, ok := b.Attrs[k]; ok {
				opts[k] = v
			}
		}
		out, err := steps.InlineSVG(ctx, l.SVG(), opts)
		if err != nil {
			return "", err
		}
		sb.WriteString(out)
	}
	if md := l.WiringMarkdown(); md != "" && b.Attrs["table"] != "false" && ctx.Markdown != nil {
		table, err := ctx.Markdown(md)
		if err != nil {
			return "", err
		}
		sb.WriteString("\n" + table)
	}
	return sb.String(), nil
}

var titleRE = regexp.MustCompile(`<title>[^<]*</title>`)

var (
	fenceRE = regexp.MustCompile("^ {0,3}(`{3,}|~{3,}|:{3,})[ \t]*(.*)$")
	srcRE   = regexp.MustCompile(`(?:^|[\s{])src=(?:"([^"]*)"|'([^']*)'|([^\s}]+))`)
)

const maxChecked = 20 // layouts checked on one page

// use is a breadboard block in a page's source.
type use struct {
	line int
	src  string
}

// uses finds the breadboard blocks of a page, leaving out what is only shown in a code fence.
func uses(page string) []use {
	var out []use
	lines := strings.Split(page, "\n")
	fence := "" // the marker of the code fence we are in
	for i := 0; i < len(lines) && len(out) < maxChecked; i++ {
		m := fenceRE.FindStringSubmatch(strings.TrimRight(lines[i], "\r"))
		if m == nil {
			continue
		}
		mark, rest := m[1], strings.TrimSpace(m[2])
		if fence != "" {
			if rest == "" && mark[0] == fence[0] && len(mark) >= len(fence) {
				fence = ""
			}
			continue
		}
		name, after, directive := rest, "", false
		if k := strings.IndexAny(rest, " \t{"); k >= 0 {
			name, after = rest[:k], rest[k:]
		}
		if strings.HasPrefix(rest, "{") { // MyST: {breadboard} path
			if end := strings.IndexByte(rest, '}'); end > 0 {
				name, after, directive = rest[1:end], rest[end+1:], true
			}
		}
		if name != "breadboard" {
			// Any other code fence hides what is in it; a MyST directive or a colon container does not.
			if mark[0] != ':' && !directive {
				fence = mark
			}
			continue
		}
		src := ""
		if s := srcRE.FindStringSubmatch(after); s != nil {
			src = s[1] + s[2] + s[3]
		} else if f := strings.Fields(after); len(f) > 0 && !strings.HasPrefix(f[0], "{") {
			src = f[0]
		} else if i+1 < len(lines) {
			src, _ = strings.CutPrefix(strings.TrimSpace(lines[i+1]), ":src:")
			if src == strings.TrimSpace(lines[i+1]) {
				src = ""
			}
		}
		if src = strings.TrimSpace(src); src != "" {
			out = append(out, use{i + 1, src})
		}
		if mark[0] != ':' {
			fence = mark
		}
	}
	return out
}

// CheckPage lists the problems of the layouts the page shows, at the line of each block.
func (plugin) CheckPage(ctx plugins.Context, _ map[string]any, src []byte) []plugins.Problem {
	var out []plugins.Problem
	seen := map[string]bool{}
	for _, u := range uses(string(src)) {
		if seen[u.src] {
			continue
		}
		seen[u.src] = true
		_, probs, err := load(ctx, u.src)
		if len(probs) == 0 && err != nil {
			out = append(out, plugins.Problem{Line: u.line, Severity: "error", Message: err.Error()})
		}
		// Errors first: the warnings say what was made of a layout that is wrong.
		slices.SortStableFunc(probs, func(a, b breadboard.Problem) int { return strings.Compare(a.Severity, b.Severity) })
		for _, p := range probs {
			at := u.src
			if p.Line > 0 {
				at += ":" + strconv.Itoa(p.Line)
			}
			out = append(out, plugins.Problem{Line: u.line, Severity: p.Severity, Message: at + ": " + p.Message})
		}
	}
	return out
}
