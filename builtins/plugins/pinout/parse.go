package pinout

import (
	"encoding/csv"
	"fmt"
	"path"
	"regexp"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

// Pin is one row of the source. Line is its line in the block's body (or in the
// file), from 1.
type Pin struct {
	Number, Name, Side, Use, Kind string
	Line                          int
}

const (
	// MaxPins is the most pins of one module.
	MaxPins = 200
	maxSide = 80  // pins on one side
	maxCell = 120 // characters of one cell
)

var sides = map[string]string{
	"": "left", "left": "left", "l": "left", "right": "right", "r": "right",
	"top": "top", "t": "top", "bottom": "bottom", "b": "bottom",
}

// kinds are the kinds of a pin, in the legend's order.
var kinds = []string{"power", "ground", "gpio", "analog", "bus", "control", "nc"}

var delimRE = regexp.MustCompile(`^:?-+:?$`)

// record is one row of a source: its cells by lower-case column name.
type record struct {
	cells map[string]string
	line  int
}

func warning(line int, format string, a ...any) plugins.Problem {
	return plugins.Problem{Line: line, Severity: "warning", Message: fmt.Sprintf(format, a...)}
}

// ParseTable reads the first markdown pipe table of body. cols renames the
// columns: its keys are pin, name, side, use and kind.
func ParseTable(body string, cols map[string]string) ([]Pin, []plugins.Problem) {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	for i := 0; i+1 < len(lines); i++ {
		if !strings.Contains(lines[i], "|") {
			continue
		}
		head := splitRow(lines[i])
		if !isDelimiter(lines[i+1], len(head)) {
			continue
		}
		for c := range head {
			head[c] = strings.ToLower(head[c])
		}
		var recs []record
		for j := i + 2; j < len(lines) && strings.TrimSpace(lines[j]) != ""; j++ {
			recs = append(recs, row(head, splitRow(lines[j]), j+1))
		}
		return build(head, recs, cols)
	}
	return nil, []plugins.Problem{warning(0, "the block has no table")}
}

// splitRow splits a row of a pipe table as GFM does: at every pipe without a
// backslash before it, the outer pipes being optional.
func splitRow(line string) []string {
	s := strings.TrimSpace(line)
	s = strings.TrimPrefix(s, "|")
	var out []string
	var cell strings.Builder
	open := false // text after the last pipe
	for i := 0; i < len(s); i++ {
		switch {
		case s[i] == '\\' && i+1 < len(s) && s[i+1] == '|':
			cell.WriteByte('|')
			open = true
			i++
		case s[i] == '|':
			out = append(out, strings.TrimSpace(cell.String()))
			cell.Reset()
			open = false
		default:
			cell.WriteByte(s[i])
			open = true
		}
	}
	if open {
		out = append(out, strings.TrimSpace(cell.String()))
	}
	return out
}

func isDelimiter(line string, n int) bool {
	cells := splitRow(line)
	if len(cells) != n || n == 0 || !strings.Contains(line, "-") {
		return false
	}
	for _, c := range cells {
		if !delimRE.MatchString(c) {
			return false
		}
	}
	return true
}

func row(head, cells []string, line int) record {
	r := record{cells: make(map[string]string, len(head)), line: line}
	for c, h := range head {
		if _, seen := r.cells[h]; !seen && c < len(cells) {
			r.cells[h] = cells[c]
		}
	}
	return r
}

// ParseFile reads a .csv file (the first row names the columns) or a .yml or
// .yaml file (a list of maps, on its own or under "pins").
func ParseFile(name string, data []byte, cols map[string]string) ([]Pin, []plugins.Problem) {
	var head []string
	var recs []record
	var err error
	switch strings.ToLower(path.Ext(name)) {
	case ".csv":
		head, recs, err = readCSV(data)
	case ".yml", ".yaml":
		head, recs, err = readYAML(data)
	default:
		return nil, []plugins.Problem{warning(0, "src must be a .csv, .yml or .yaml file: %s", clip(name, 100))}
	}
	if err != nil {
		return nil, []plugins.Problem{warning(0, "%s cannot be read: %v", clip(name, 100), err)}
	}
	return build(head, recs, cols)
}

func readCSV(data []byte) (head []string, recs []record, err error) {
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(data), "\ufeff")))
	r.LazyQuotes = true
	r.TrimLeadingSpace = true
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		return nil, nil, fmt.Errorf("it is empty")
	}
	for _, h := range rows[0] {
		head = append(head, strings.ToLower(strings.TrimSpace(h)))
	}
	for i, cells := range rows[1:] {
		recs = append(recs, row(head, cells, i+2))
	}
	return head, recs, nil
}

func readYAML(data []byte) (head []string, recs []record, err error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, nil, fmt.Errorf("it is not valid YAML")
	}
	var list *yaml.Node
	if len(doc.Content) == 1 {
		list = doc.Content[0]
		if list.Kind == yaml.MappingNode {
			top := list
			list = nil
			for i := 0; i+1 < len(top.Content); i += 2 {
				if strings.EqualFold(top.Content[i].Value, "pins") {
					list = top.Content[i+1]
				}
			}
		}
	}
	if list == nil || list.Kind != yaml.SequenceNode {
		return nil, nil, fmt.Errorf("it has no list of pins")
	}
	seen := map[string]bool{}
	for _, item := range list.Content {
		if item.Kind == yaml.AliasNode {
			item = item.Alias
		}
		if item.Kind != yaml.MappingNode {
			continue
		}
		r := record{cells: map[string]string{}, line: item.Line}
		for i := 0; i+1 < len(item.Content) && i < 64; i += 2 {
			k := strings.ToLower(strings.TrimSpace(item.Content[i].Value))
			v := item.Content[i+1]
			if v.Kind == yaml.AliasNode {
				v = v.Alias
			}
			if !seen[k] {
				seen[k] = true
				head = append(head, k)
			}
			if v.Kind == yaml.ScalarNode && v.Tag != "!!null" {
				r.cells[k] = v.Value
			}
		}
		recs = append(recs, r)
		if len(recs) > 10*MaxPins {
			break
		}
	}
	return head, recs, nil
}

// cell is a cell's text on one line, cut to maxCell characters.
func cell(s string) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	return clip(s, maxCell)
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// build turns the rows of a source into pins, applying the columns' names, the
// sides, the kinds and the limits.
func build(head []string, recs []record, cols map[string]string) ([]Pin, []plugins.Problem) {
	col := map[string]string{}
	for _, c := range columns {
		col[c] = c
		if v := strings.TrimSpace(cols[c]); v != "" {
			col[c] = strings.ToLower(v)
		}
	}
	has := map[string]bool{}
	for _, h := range head {
		has[h] = true
	}
	var missing []string
	for _, c := range [][2]string{{"pin", "Pin"}, {"name", "Name"}} {
		if !has[col[c[0]]] {
			name := c[1]
			if v := strings.TrimSpace(cols[c[0]]); v != "" {
				name = clip(v, 40)
			}
			missing = append(missing, fmt.Sprintf("no %q column", name))
		}
	}
	if len(missing) > 0 {
		return nil, []plugins.Problem{warning(0, "the table has %s", strings.Join(missing, " and "))}
	}

	var pins []Pin
	var probs []plugins.Problem
	numbers := map[string]bool{}
	perSide := map[string]int{}
	sideFull, allFull := false, false
	for _, r := range recs {
		p := Pin{
			Number: cell(r.cells[col["pin"]]), Name: cell(r.cells[col["name"]]),
			Use: cell(r.cells[col["use"]]), Line: r.line,
		}
		if p.Number == "" && p.Name == "" {
			continue
		}
		if len(pins) >= MaxPins {
			if !allFull {
				allFull = true
				probs = append(probs, warning(r.line, "only the first %d pins are drawn; the rest were dropped", MaxPins))
			}
			break
		}
		side := cell(r.cells[col["side"]])
		var ok bool
		if p.Side, ok = sides[strings.ToLower(side)]; !ok {
			probs = append(probs, warning(r.line, "side %q is not left, right, top or bottom; the pin is on the left", side))
			p.Side = "left"
		}
		if perSide[p.Side] >= maxSide {
			if !sideFull {
				sideFull = true
				probs = append(probs, warning(r.line, "only %d pins fit on one side; the rest were dropped", maxSide))
			}
			continue
		}
		if kind := cell(r.cells[col["kind"]]); kind != "" {
			for _, k := range kinds {
				if strings.EqualFold(kind, k) {
					p.Kind = k
				}
			}
			if p.Kind == "" {
				probs = append(probs, warning(r.line, "kind %q is not one of %s", kind, strings.Join(kinds, ", ")))
			}
		}
		if p.Number != "" {
			if numbers[p.Number] {
				probs = append(probs, warning(r.line, "pin number %q is used twice", p.Number))
			}
			numbers[p.Number] = true
		}
		perSide[p.Side]++
		pins = append(pins, p)
	}
	return pins, probs
}
