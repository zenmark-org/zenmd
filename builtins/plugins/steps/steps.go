// Package steps shows how something is built, one part at a time. A :::steps
// container (or ```{steps} in MyST) holds a list of steps, each naming parts of
// a figure and a caption, and then the figure itself, such as a Lini drawing
// whose parts keep their ids as data-id.
//
// Go splits the body, renders the figure through ctx.Markdown and writes the
// steps as a numbered list over it, so a page without scripts, a feed and print
// read well. assets/steps.js, once the figure is drawn, hides the parts of later
// steps and builds the controls; the look is the plugin kit's frame and quiet
// buttons (docs/wiki/PLUGIN-UI.md), and steps.css holds only the layout.
package steps

import (
	"embed"
	"fmt"
	"html"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

//go:embed assets/steps.css assets/steps.js
var assets embed.FS

// MaxSteps is the number of steps of one block; the rest are dropped with a warning.
const MaxSteps = 200

const maxNames = 200 // part names in one step

// knownOptions are the options the block reads (the dialect adds title and arg itself).
var knownOptions = map[string]bool{"start": true, "play": true, "speed": true, "title": true, "arg": true, "id": true, "class": true}

var (
	itemRE   = regexp.MustCompile(`^ {0,3}(?:[-*+]|\d{1,9}[.)])[ \t]+(.*)$`)
	nameRE   = regexp.MustCompile(`^[^\s,:<>"'` + "`" + `]{1,100}$`)
	pWrapRE  = regexp.MustCompile(`(?s)^\s*<p>(.*)</p>\s*$`)
	classRE  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]{0,63}$`)
	speedSet = map[string]bool{"slow": true, "normal": true, "fast": true}
)

// Step is one list item: the part names it shows and its caption (inline markdown).
type Step struct {
	IDs     []string
	Caption string
}

type plugin struct{}

// New returns the steps plugin.
func New() plugins.Plugin { return plugin{} }

func (plugin) Manifest() plugins.Manifest {
	return plugins.Manifest{
		ID:          "steps",
		Version:     "0.1.0",
		APIVersion:  plugins.APIVersion,
		Description: "Build steps: a figure shown one part at a time",
		Default:     false,
		Blocks:      []string{"steps"},
		Help: plugins.Help{
			Summary: "Steps show how something is built, one part at a time. List the steps (part names, a colon, a caption), then add a figure whose parts have ids, such as a Lini drawing. The reader steps with the buttons, the slider or the arrow keys, and new parts draw or fade in. A name matches a part exactly, or `prefix*` matches all that start with it; parts in no step are always shown. Options: start (a number or last), play, speed (slow, normal, fast). Print shows the finished figure and the list.",
			Snippets: []plugins.Snippet{
				{Title: "A figure in steps", Markdown: ":::steps\n- board: The board\n- u1, r*: The chip and its resistors\n- w*: The wires\n\n```lini\n{ layout: drawing; }\n|sketch#board| { draw: move(0, 0) line(60, 0) line(0, 40) line(-60, 0) line(0, -40); fill: none; }\n|sketch#u1| { draw: move(10, 10) line(15, 0) line(0, 10) line(-15, 0) line(0, -10); }\n|sketch#r1| { draw: move(35, 10) line(10, 0) line(0, 4) line(-10, 0) line(0, -4); }\n|sketch#w1| { draw: move(25, 20) line(25, 0); fill: none; }\n```\n:::\n"},
				{Title: "Start at the end, and play", Markdown: ":::steps{start=last play speed=slow}\n- a: First part\n- b: Second part\n\n```lini\n|box#a| \"A\"\n|box#b| \"B\"\n```\n:::\n"},
				{Title: "The MyST form", Markdown: "::::{steps}\n- a: First part\n- b: Second part\n\n```lini\n|box#a| \"A\"\n|box#b| \"B\"\n```\n::::\n"},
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
	return plugins.Assets{CSS: []string{"steps.css"}, JS: []string{"steps.js"}}
}

// ParseSteps splits a block's body into its leading list of steps and the rest
// (the figure). Each item reads "names: caption": names separated by commas,
// then the caption. An item whose text before the first colon is not a list of
// names is a caption with no parts. The list ends at the first line that is
// not an item (blank lines between items are fine). ok is false without a
// step or without a figure.
func ParseSteps(body string) (steps []Step, rest string, ok bool) {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	i := 0
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	for i < len(lines) {
		if strings.TrimSpace(lines[i]) == "" {
			j := i
			for j < len(lines) && strings.TrimSpace(lines[j]) == "" {
				j++
			}
			if j >= len(lines) || !itemRE.MatchString(lines[j]) {
				break
			}
			i = j
			continue
		}
		m := itemRE.FindStringSubmatch(lines[i])
		if m == nil {
			break
		}
		steps = append(steps, parseItem(m[1]))
		i++
	}
	rest = strings.Join(lines[i:], "\n")
	return steps, rest, len(steps) > 0 && strings.TrimSpace(rest) != ""
}

func parseItem(text string) Step {
	text = strings.TrimSpace(text)
	if k := strings.Index(text, ":"); k > 0 {
		var ids []string
		valid := true
		for _, n := range strings.Split(text[:k], ",") {
			n = strings.TrimSpace(n)
			if n == "" {
				continue
			}
			if !nameRE.MatchString(n) {
				valid = false
				break
			}
			ids = append(ids, n)
		}
		if valid && len(ids) > 0 {
			if len(ids) > maxNames {
				ids = ids[:maxNames]
			}
			return Step{IDs: ids, Caption: strings.TrimSpace(text[k+1:])}
		}
	}
	return Step{Caption: text}
}

func (plugin) RenderBlock(ctx plugins.Context, b plugins.Block) (string, error) {
	if b.Name != "steps" {
		return "", fmt.Errorf("steps does not own %q", b.Name)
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
	if v, ok := b.Attrs["start"]; ok && v != "last" {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err != nil || n < 1 {
			warn("option :start: must be a step number (1 or more) or last, and was ignored")
		}
	}
	if v, ok := b.Attrs["speed"]; ok && !speedSet[v] {
		warn("option :speed: must be slow, normal or fast, and was ignored")
	}
	var user []string
	for _, tok := range strings.Fields(b.Attrs["class"]) {
		if classRE.MatchString(tok) && !strings.HasPrefix(tok, "zen-") {
			user = append(user, tok)
		}
	}
	classes := strings.Join(append([]string{"zen-block", "zen-steps"}, user...), " ")

	markdown := func(src string) (string, error) {
		if strings.TrimSpace(src) == "" {
			return "", nil
		}
		if ctx.Markdown == nil {
			return "<p>" + html.EscapeString(strings.TrimSpace(src)) + "</p>", nil
		}
		return ctx.Markdown(src)
	}

	steps, rest, ok := ParseSteps(b.Body)
	if !ok {
		warn("needs a list of steps and then a figure")
		h, err := markdown(b.Body)
		if err != nil {
			return "", err
		}
		return `<div class="` + classes + ` zen-steps-plain">` + h + `</div>`, nil
	}
	if len(steps) > MaxSteps {
		steps = steps[:MaxSteps]
		warn("only the first " + strconv.Itoa(MaxSteps) + " steps are shown; the rest were dropped")
	}

	var sb strings.Builder
	sb.WriteString(`<div class="` + classes + `"><ol class="zen-steps-list">`)
	for _, s := range steps {
		sb.WriteString("<li>")
		if len(s.IDs) > 0 {
			sb.WriteString("<code>" + html.EscapeString(strings.Join(s.IDs, ", ")) + "</code>")
		}
		if s.Caption != "" {
			if len(s.IDs) > 0 {
				sb.WriteString(" ")
			}
			c, err := markdown(s.Caption)
			if err != nil {
				return "", err
			}
			if m := pWrapRE.FindStringSubmatch(c); m != nil && !strings.Contains(m[1], "<p>") {
				c = m[1]
			}
			sb.WriteString(strings.TrimSpace(c))
		}
		sb.WriteString("</li>")
	}
	sb.WriteString(`</ol><div class="zen-steps-figure">`)
	fig, err := markdown(rest)
	if err != nil {
		return "", err
	}
	sb.WriteString(fig)
	sb.WriteString(`</div></div>`)
	return sb.String(), nil
}
