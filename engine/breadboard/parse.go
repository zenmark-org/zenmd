// Package breadboard reads a breadboard layout (<name>.breadboard.yml), checks
// it, draws it as an SVG with one group per step and writes its wiring tables.
// It imports nothing from the renderer: the breadboard plugin and the
// `zenmd breadboard` command share it.
package breadboard

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// MaxFile is the most bytes of a layout file that are read.
const MaxFile = 256 << 10

// MaxItems is the most parts and wires, together, of one layout.
const MaxItems = 300

const (
	maxText     = 120 // runes of a label, value or caption
	maxHoles    = 64  // holes of one part
	restCaption = "The rest"
)

// Layout is a breadboard layout.
type Layout struct {
	Board      string // "full", "half"
	Controller *Controller
	Parts      map[string]Part
	Wires      map[string]Wire
	Steps      []Step
	Meter      *Meter

	partIDs, wireIDs []string // the file's order
}

// Controller sits across the centre gap. Pins is row -> board column -> name.
type Controller struct {
	Name string
	From int // the column of the body's left edge
	Pins map[string]map[int]string
	Line int
}

// Part is one component; its id is its ref.
type Part struct {
	Kind, Value, Colour, Label string
	Pins                       int // of an ic
	Holes                      []string
	Line                       int
}

// Wire joins two holes, or a meter's jack and a hole.
type Wire struct {
	From, To, Colour, Does string
	Line                   int
}

// Step shows parts, wires, "board" (the controller) and "meter".
type Step struct {
	Caption string
	Show    []string
	Line    int
}

// Meter is the multimeter drawn above the board.
type Meter struct {
	Dial, Reads string
	Line        int
}

// Problem is something wrong in a layout. Line is 1-based, 0 for the whole file.
type Problem struct {
	Line              int
	Severity, Message string
}

type report []Problem

func (p *report) errorf(line int, format string, args ...any) {
	*p = append(*p, Problem{line, "error", fmt.Sprintf(format, args...)})
}

func (p *report) warnf(line int, format string, args ...any) {
	*p = append(*p, Problem{line, "warning", fmt.Sprintf(format, args...)})
}

var yamlLineRE = regexp.MustCompile(`line (\d+)`)

// Parse reads a layout. What no step shows is added to a last step, "The rest".
// The layout holds what could be read; Check finds what is wrong with it.
func Parse(data []byte) (Layout, []Problem) {
	l := Layout{Board: "full", Parts: map[string]Part{}, Wires: map[string]Wire{}}
	var p report
	if len(data) > MaxFile {
		p.errorf(0, "the file is larger than %d KB", MaxFile>>10)
		return l, p
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		line := 0
		if m := yamlLineRE.FindStringSubmatch(err.Error()); m != nil {
			line, _ = strconv.Atoi(m[1])
		}
		p.errorf(line, "not valid YAML: %s", strings.TrimPrefix(err.Error(), "yaml: "))
		return l, p
	}
	if len(doc.Content) == 0 {
		return l, p
	}
	for _, e := range p.entries(doc.Content[0], "the file") {
		switch e.key {
		case "board":
			switch s := p.text(e.value, "board"); s {
			case "full", "half":
				l.Board = s
			default:
				p.errorf(e.line, "board is full or half, not %q", s)
			}
		case "controller":
			l.Controller = p.controller(e.value)
		case "parts":
			for _, it := range p.entries(e.value, "parts") {
				if len(l.partIDs)+len(l.wireIDs) > MaxItems {
					break
				}
				if _, ok := l.Parts[it.key]; !ok {
					l.partIDs = append(l.partIDs, it.key)
				}
				l.Parts[it.key] = p.part(it)
			}
		case "wires":
			for _, it := range p.entries(e.value, "wires") {
				if len(l.partIDs)+len(l.wireIDs) > MaxItems {
					break
				}
				if _, ok := l.Wires[it.key]; !ok {
					l.wireIDs = append(l.wireIDs, it.key)
				}
				l.Wires[it.key] = p.wire(it)
			}
		case "steps":
			l.Steps = p.steps(e.value)
		case "meter":
			m := &Meter{Line: e.line}
			for _, f := range p.entries(e.value, "meter") {
				switch f.key {
				case "dial":
					m.Dial = p.text(f.value, "dial")
				case "reads":
					m.Reads = p.text(f.value, "reads")
				default:
					p.warnf(f.line, "meter has no %q", f.key)
				}
			}
			l.Meter = m
		default:
			p.warnf(e.line, "unknown key %q", e.key)
		}
	}
	if len(l.partIDs)+len(l.wireIDs) > MaxItems {
		p.errorf(0, "more than %d parts and wires", MaxItems)
		return Layout{Board: l.Board, Parts: map[string]Part{}, Wires: map[string]Wire{}}, p
	}
	l.addRest(&p)
	return l, p
}

// addRest puts what no step shows into a last step.
func (l *Layout) addRest(p *report) {
	shown := map[string]bool{}
	for _, s := range l.Steps {
		for _, id := range s.Show {
			shown[id] = true
		}
	}
	var want []string
	if l.Controller != nil {
		want = append(want, "board")
	}
	if l.Meter != nil {
		want = append(want, "meter")
	}
	want = append(append(want, l.partOrder()...), l.wireOrder()...)
	rest := slices.DeleteFunc(want, func(id string) bool { return shown[id] })
	if len(rest) == 0 {
		return
	}
	l.Steps = append(l.Steps, Step{Caption: restCaption, Show: rest})
	p.warnf(0, "no step shows %s; added to a last step %q", clip(strings.Join(rest, ", "), 100), restCaption)
}

type entry struct {
	key   string
	line  int
	value *yaml.Node
}

// entries are a mapping's keys and values in the file's order. Aliases are refused, so a small file stays small.
func (p *report) entries(n *yaml.Node, what string) []entry {
	if n.Kind == yaml.ScalarNode && n.Tag == "!!null" {
		return nil
	}
	if n.Kind != yaml.MappingNode {
		p.errorf(n.Line, "%s is not a list of keys and values", what)
		return nil
	}
	seen := map[string]bool{}
	var out []entry
	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]
		if k.Kind != yaml.ScalarNode {
			p.errorf(k.Line, "a key of %s is not text", what)
			continue
		}
		if seen[k.Value] {
			p.errorf(k.Line, "%q is used twice in %s", clip(k.Value, 40), what)
			continue
		}
		seen[k.Value] = true
		out = append(out, entry{k.Value, k.Line, v})
	}
	return out
}

func (p *report) list(n *yaml.Node, what string) []*yaml.Node {
	if n.Kind != yaml.SequenceNode {
		p.errorf(n.Line, "%s is not a list", what)
		return nil
	}
	return n.Content
}

// text is a scalar on one line, cut to maxText.
func (p *report) text(n *yaml.Node, what string) string {
	if n.Kind != yaml.ScalarNode {
		p.errorf(n.Line, "%s is not a text", what)
		return ""
	}
	if n.Tag == "!!null" {
		return ""
	}
	s := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return ' '
		}
		if unicode.IsControl(r) || r == 0xFFFE || r == 0xFFFF {
			return -1
		}
		return r
	}, n.Value)
	return clip(strings.TrimSpace(s), maxText)
}

func (p *report) number(n *yaml.Node, what string) int {
	v, err := strconv.Atoi(p.text(n, what))
	if err != nil {
		p.errorf(n.Line, "%s is not a number", what)
	}
	return v
}

func (p *report) controller(n *yaml.Node) *Controller {
	c := &Controller{From: 1, Pins: map[string]map[int]string{}, Line: n.Line}
	for _, f := range p.entries(n, "controller") {
		switch f.key {
		case "name":
			c.Name = p.text(f.value, "name")
		case "from":
			if v := p.number(f.value, "from"); v >= 1 && v <= 63 {
				c.From = v
			} else {
				p.errorf(f.line, "from is a column of the board")
			}
		case "pins":
			for _, row := range p.entries(f.value, "pins") {
				if len(row.key) != 1 || row.key[0] < 'a' || row.key[0] > 'j' {
					p.errorf(row.line, "pins are in rows a to j, not %q", clip(row.key, 10))
					continue
				}
				pins := map[int]string{}
				for _, pin := range p.entries(row.value, "row "+row.key) {
					col, err := strconv.Atoi(pin.key)
					if err != nil || col < 1 || col > 63 {
						p.errorf(pin.line, "pin column %q is not on the board", clip(pin.key, 10))
						continue
					}
					pins[col] = p.text(pin.value, "a pin name")
				}
				c.Pins[row.key] = pins
			}
		default:
			p.warnf(f.line, "controller has no %q", f.key)
		}
	}
	return c
}

func (p *report) part(it entry) Part {
	part := Part{Line: it.line}
	for _, f := range p.entries(it.value, "part "+clip(it.key, 40)) {
		switch f.key {
		case "kind":
			part.Kind = p.text(f.value, "kind")
		case "value":
			part.Value = p.text(f.value, "value")
		case "colour":
			part.Colour = p.text(f.value, "colour")
		case "label":
			part.Label = p.text(f.value, "label")
		case "pins":
			part.Pins = p.number(f.value, "pins")
		case "holes":
			holes := p.list(f.value, "holes")
			if len(holes) > maxHoles {
				p.errorf(f.line, "a part has at most %d holes", maxHoles)
				holes = holes[:maxHoles]
			}
			for _, h := range holes {
				part.Holes = append(part.Holes, p.text(h, "a hole"))
			}
		default:
			p.warnf(f.line, "a part has no %q", f.key)
		}
	}
	return part
}

func (p *report) wire(it entry) Wire {
	w := Wire{Line: it.line}
	for _, f := range p.entries(it.value, "wire "+clip(it.key, 40)) {
		switch f.key {
		case "from":
			w.From = p.text(f.value, "from")
		case "to":
			w.To = p.text(f.value, "to")
		case "colour":
			w.Colour = p.text(f.value, "colour")
		case "does":
			w.Does = p.text(f.value, "does")
		default:
			p.warnf(f.line, "a wire has no %q", f.key)
		}
	}
	return w
}

func (p *report) steps(n *yaml.Node) []Step {
	var out []Step
	items := p.list(n, "steps")
	if len(items) > MaxItems {
		p.errorf(n.Line, "more than %d steps", MaxItems)
		items = items[:MaxItems]
	}
	for _, item := range items {
		s := Step{Line: item.Line}
		for _, f := range p.entries(item, "a step") {
			switch f.key {
			case "caption":
				s.Caption = p.text(f.value, "caption")
			case "show":
				names := p.list(f.value, "show")
				if len(names) > MaxItems+2 {
					p.errorf(f.line, "a step shows too much")
					names = names[:MaxItems+2]
				}
				for _, id := range names {
					s.Show = append(s.Show, p.text(id, "a name"))
				}
			default:
				p.warnf(f.line, "a step has no %q", f.key)
			}
		}
		out = append(out, s)
	}
	return out
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
