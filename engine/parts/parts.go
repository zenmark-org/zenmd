// Package parts reads a hardware project's parts list, a YAML or CSV file,
// checks it and works out its totals (specs/plugins/bom). It has no HTML: the
// bom plugin draws the list and zenmd parts prints it.
package parts

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// Status says whether a part is in hand.
type Status string

// The statuses; a part without one is Needed.
const (
	Needed  Status = "needed"
	Ordered Status = "ordered"
	Have    Status = "have"
)

// Other is the group of a part that names none. It comes last.
const Other = "Other"

// MaxFile is the most bytes a parts file may hold.
const MaxFile = 1 << 20

// MaxParts is the most parts a file may list.
const MaxParts = 2000

// The largest quantity and cost per piece, so that totals stay finite.
const (
	maxQty  = 1_000_000
	maxCost = 1e9
)

// Part is one line of the list.
type Part struct {
	ID, Name, Value, Group, Supplier, URL, Used, Image, Page string
	Refs                                                     []string
	Qty                                                      int
	Cost                                                     float64 // per piece; 0 with HasCost false
	HasCost                                                  bool
	Status                                                   Status
	Line                                                     int // in the file, for problems
}

// List is a parsed parts file.
type List struct {
	Currency string
	Groups   []string // the groups that have parts, in order
	Parts    []Part
}

// Problem is something wrong in the file. Severity is "error" (the file, or an
// id, cannot be relied on) or "warning".
type Problem struct {
	Line              int
	Severity, Message string
}

// Totals sums a list: Parts counts its lines, Pieces their quantities, Have the
// lines in hand, and Cost is qty × cost over the parts that have a cost.
type Totals struct {
	Parts, Pieces, Have int
	Cost                float64
	HasCost             bool
}

var idRE = regexp.MustCompile(`^[a-z0-9-]+$`)

// ValidID reports whether id is lower case letters, digits and dashes.
func ValidID(id string) bool { return idRE.MatchString(id) }

// Known reports whether s is one of the statuses.
func (s Status) Known() bool { return s == Needed || s == Ordered || s == Have }

// SafeURL reports whether u may be drawn as a link: http or https with a host.
func SafeURL(u string) bool {
	v, err := url.Parse(u)
	return err == nil && (strings.EqualFold(v.Scheme, "http") || strings.EqualFold(v.Scheme, "https")) && v.Host != ""
}

// Money writes an amount in the currency: €1.20, 2.50 CHF, or the number alone
// without one. It has two decimals, and up to four when the amount needs them.
func Money(currency string, v float64) string {
	s := strconv.FormatFloat(v, 'f', 4, 64)
	for range 2 {
		s = strings.TrimSuffix(s, "0")
	}
	switch c := strings.ToUpper(currency); c {
	case "":
		return s
	case "EUR":
		return "€" + s
	case "USD":
		return "$" + s
	case "GBP":
		return "£" + s
	default:
		return s + " " + currency
	}
}

// Filter is the list with only the parts of group ("" for every group; case is
// ignored) and of one of the statuses (none for every status).
func (l List) Filter(group string, status []Status) List {
	out := List{Currency: l.Currency}
	for _, p := range l.Parts {
		if (group == "" || strings.EqualFold(p.Group, group)) && (len(status) == 0 || slices.Contains(status, p.Status)) {
			out.Parts = append(out.Parts, p)
		}
	}
	out.Groups = groupsOf(l.Groups, out.Parts)
	return out
}

// Totals sums the whole list.
func (l List) Totals() Totals { return totals(l.Parts, func(Part) bool { return true }) }

// GroupTotals sums the parts of one group.
func (l List) GroupTotals(group string) Totals {
	return totals(l.Parts, func(p Part) bool { return p.Group == group })
}

func totals(list []Part, in func(Part) bool) (t Totals) {
	for _, p := range list {
		if !in(p) {
			continue
		}
		t.Parts++
		t.Pieces += p.Qty
		if p.Status == Have {
			t.Have++
		}
		if p.HasCost {
			t.HasCost = true
			t.Cost += float64(p.Qty) * p.Cost
		}
	}
	return t
}

// groupsOf is the groups that have parts: those of order first, then by first
// use, Other last unless order places it.
func groupsOf(order []string, list []Part) []string {
	used := map[string]bool{}
	for _, p := range list {
		used[p.Group] = true
	}
	var out []string
	add := func(g string) {
		if used[g] {
			out = append(out, g)
			used[g] = false
		}
	}
	for _, g := range order {
		add(g)
	}
	for _, p := range list {
		if p.Group != Other {
			add(p.Group)
		}
	}
	add(Other)
	return out
}

// raw is a part as the file wrote it: text, not yet checked.
type raw struct {
	line   int
	fields map[string]string
	refs   []string
}

type parser struct {
	probs []Problem
}

func (p *parser) add(line int, sev, format string, args ...any) {
	p.probs = append(p.probs, Problem{Line: max(line, 1), Severity: sev, Message: clean(fmt.Sprintf(format, args...))})
}

// clean is s as one line without control characters.
func clean(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s))
}

// short quotes a value in a message, cut when it is long.
func short(s string) string {
	if r := []rune(s); len(r) > 60 {
		s = string(r[:60]) + "…"
	}
	return `"` + s + `"`
}

// Parse reads the parts file name (its extension says YAML or CSV). A file
// that cannot be read gives an empty list and one error.
func Parse(name string, data []byte) (List, []Problem) {
	p := &parser{}
	if len(data) > MaxFile {
		p.add(1, "error", "the file is larger than 1 MB")
		return List{}, p.probs
	}
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	var currency string
	var groups []string
	var raws []raw
	var err error
	switch strings.ToLower(path.Ext(name)) {
	case ".yml", ".yaml":
		currency, groups, raws, err = p.yaml(data)
	case ".csv":
		raws, err = p.csv(data)
	default:
		err = errors.New("a parts file is .yml, .yaml or .csv")
	}
	if err != nil {
		p.probs = nil
		p.add(errLine(err), "error", "%s", err)
		return List{}, p.probs
	}
	if len(raws) > MaxParts {
		p.add(raws[MaxParts].line, "error", "more than %d parts; the rest are left out", MaxParts)
		raws = raws[:MaxParts]
	}
	l := List{Currency: currency}
	ids, refs := map[string]bool{}, map[string]bool{}
	for _, r := range raws {
		part, ok := p.part(r)
		if !ok {
			continue
		}
		if ids[part.ID] {
			p.add(r.line, "error", "duplicate id %s", short(part.ID))
		}
		ids[part.ID] = true
		for _, ref := range part.Refs {
			if refs[ref] {
				p.add(r.line, "warning", "duplicate ref %s", short(ref))
			}
			refs[ref] = true
		}
		l.Parts = append(l.Parts, part)
	}
	l.Groups = groupsOf(groups, l.Parts)
	return l, p.probs
}

var lineRE = regexp.MustCompile(`line (\d+)`)

// errLine is the line a YAML or CSV error names, 1 without one.
func errLine(err error) int {
	if m := lineRE.FindStringSubmatch(err.Error()); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 1
}

// part checks one raw part; ok is false when it has no id or no name.
func (p *parser) part(r raw) (Part, bool) {
	f := func(k string) string { return clean(r.fields[k]) }
	out := Part{
		ID: f("id"), Name: f("name"), Value: f("value"), Group: f("group"), Supplier: f("supplier"), URL: f("url"),
		Used: f("used"), Image: f("image"), Page: f("page"), Status: Needed, Line: r.line,
	}
	switch {
	case out.ID == "":
		p.add(r.line, "warning", "a part has no id and is left out")
		return out, false
	case out.Name == "":
		p.add(r.line, "warning", "part %s has no name and is left out", short(out.ID))
		return out, false
	case !ValidID(out.ID):
		p.add(r.line, "warning", "id %s is not lower case letters, digits and -", short(out.ID))
	}
	if out.Group == "" {
		out.Group = Other
	}
	for _, ref := range r.refs {
		if ref = clean(ref); ref != "" {
			out.Refs = append(out.Refs, ref)
		}
	}
	out.Qty = max(len(out.Refs), 1)
	if s := f("qty"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n >= 1 && n <= maxQty {
			out.Qty = n
		} else {
			p.add(r.line, "warning", "qty %s is not a whole number of 1 or more", short(s))
		}
	}
	if s := f("cost"); s != "" {
		if v, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(v) && v >= 0 && v <= maxCost {
			out.Cost, out.HasCost = v+0, true
		} else {
			p.add(r.line, "warning", "cost %s is not a number", short(s))
		}
	}
	if s := f("status"); s != "" {
		if st := Status(strings.ToLower(s)); st.Known() {
			out.Status = st
		} else {
			p.add(r.line, "warning", "unknown status %s (needed, ordered or have)", short(s))
		}
	}
	if out.URL != "" && !SafeURL(out.URL) {
		p.add(r.line, "warning", "url %s is not http or https", short(out.URL))
	}
	return out, true
}

func splitRefs(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ';' || r == ',' || unicode.IsSpace(r) })
}

// hasAlias reports whether the document uses a YAML alias. They are refused:
// a few lines of them expand into gigabytes.
func hasAlias(n *yaml.Node) bool {
	return n.Kind == yaml.AliasNode || slices.ContainsFunc(n.Content, hasAlias)
}

// pairs calls fn for each key and value of a mapping.
func pairs(n *yaml.Node, fn func(key string, v *yaml.Node)) {
	for i := 0; i+1 < len(n.Content); i += 2 {
		fn(n.Content[i].Value, n.Content[i+1])
	}
}

func scalar(n *yaml.Node) string {
	if n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
		return ""
	}
	return n.Value
}

func (p *parser) yaml(data []byte) (currency string, groups []string, out []raw, err error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return "", nil, nil, fmt.Errorf("not YAML: %s", strings.TrimPrefix(err.Error(), "yaml: "))
	}
	if len(doc.Content) == 0 {
		return "", nil, nil, nil
	}
	if hasAlias(&doc) {
		return "", nil, nil, errors.New("YAML aliases are not allowed")
	}
	root := doc.Content[0]
	if root.Tag == "!!null" {
		return "", nil, nil, nil
	}
	if root.Kind != yaml.MappingNode {
		return "", nil, nil, errors.New("the file needs a parts: list")
	}
	pairs(root, func(key string, v *yaml.Node) {
		switch key {
		case "currency":
			currency = clean(scalar(v))
		case "groups":
			for _, g := range v.Content {
				if s := clean(scalar(g)); s != "" {
					groups = append(groups, s)
				}
			}
		case "parts":
			if v.Tag == "!!null" {
				return
			}
			if v.Kind != yaml.SequenceNode {
				err = errors.New("parts: is not a list")
				return
			}
			for _, item := range v.Content {
				if item.Kind != yaml.MappingNode {
					p.add(item.Line, "warning", "an entry of parts: is not a part (id:, name:)")
					continue
				}
				r := raw{line: item.Line, fields: map[string]string{}}
				pairs(item, func(k string, val *yaml.Node) {
					switch {
					case k != "refs":
						r.fields[k] = scalar(val)
					case val.Kind == yaml.SequenceNode:
						for _, x := range val.Content {
							r.refs = append(r.refs, scalar(x))
						}
					default:
						r.refs = splitRefs(scalar(val))
					}
				})
				out = append(out, r)
			}
		}
	})
	return currency, groups, out, err
}

func (p *parser) csv(data []byte) ([]raw, error) {
	head, _, _ := bytes.Cut(data, []byte("\n"))
	r := csv.NewReader(bytes.NewReader(data))
	if bytes.Count(head, []byte(";")) > bytes.Count(head, []byte(",")) {
		r.Comma = ';'
	}
	r.FieldsPerRecord = -1
	var cols []string
	var out []raw
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("not CSV: %w", err)
		}
		if strings.TrimSpace(strings.Join(rec, "")) == "" {
			continue
		}
		if cols == nil {
			for _, c := range rec {
				cols = append(cols, strings.ToLower(strings.TrimSpace(c)))
			}
			if !slices.Contains(cols, "id") || !slices.Contains(cols, "name") {
				return nil, errors.New("the first line of a CSV parts file names the columns, with id and name")
			}
			continue
		}
		line, _ := r.FieldPos(0)
		row := raw{line: line, fields: map[string]string{}}
		for i, v := range rec {
			if i >= len(cols) {
				break
			}
			if cols[i] == "refs" {
				row.refs = splitRefs(v)
			} else {
				row.fields[cols[i]] = v
			}
		}
		out = append(out, row)
	}
}
