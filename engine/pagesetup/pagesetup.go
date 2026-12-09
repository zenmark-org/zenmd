package pagesetup

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/zenmark-org/zenmd/engine/config"
	"gopkg.in/yaml.v3"
)

// The option names, as in `--page-size` and `export.pdf.page-size`.
const (
	FieldPageSize = "page-size"
	FieldMargins  = "margins"
	FieldHeader   = "header"
	FieldFooter   = "footer"
)

// Fields lists the four options in the order of the form.
var Fields = []string{FieldPageSize, FieldMargins, FieldHeader, FieldFooter}

const (
	// MaxText is the longest header or footer, in characters.
	MaxText = 200
	// DefaultMargins is today's margin: half an inch, 36 pt.
	DefaultMargins = "0.5in"
	// MinTextMargin is the room a header or footer needs in its margin, 10 mm in points.
	MinTextMargin = 10 * 72 / 25.4

	ptPerMM = 72 / 25.4
)

// Setup is a checked page setup.
type Setup struct {
	Paper          string     // "auto", "a4", "a5", "letter", "legal"
	Width, Height  float64    // points; 0, 0 for auto
	Margins        [4]float64 // points: top, right, bottom, left
	Header, Footer string     // with placeholders, as given (control characters removed)
}

// Vars are the values of the placeholders. Page and Pages count the cover page too.
type Vars struct {
	Title, Folder, Date string
	Page, Pages         int
	// Cover says the PDF starts with a cover page, which has no header or footer.
	Cover bool
}

// Error is a wrong option; Field is its name (FieldMargins) so that the caller can name the flag or the key.
type Error struct{ Field, Msg string }

// Error is the option and what is wrong with it, "margins: …".
func (e *Error) Error() string { return e.Field + ": " + e.Msg }

// Field is the option an error from this package is about, "" for any other error.
func Field(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Field
	}
	return ""
}

func bad(field, format string, args ...any) error {
	return &Error{field, fmt.Sprintf(format, args...)}
}

type paper struct{ w, h float64 }

var papers = map[string]paper{
	"auto":   {0, 0},
	"a4":     {595, 842},
	"a5":     {420, 595},
	"letter": {612, 792},
	"legal":  {612, 1008},
}

// Papers are the paper names, in the order the form lists them.
var Papers = []string{"auto", "a4", "a5", "letter", "legal"}

// Defaults is the setup of today's PDF: the system's paper, half-inch margins, no header and no footer.
func Defaults() Setup {
	return Setup{Paper: "auto", Margins: [4]float64{36, 36, 36, 36}}
}

// Default reports that this is today's output: no second pass draws anything. The zero Setup is the default too.
func (s Setup) Default() bool {
	return s == Setup{} || s == Defaults()
}

// Normal returns s, or Defaults for the zero Setup.
func (s Setup) Normal() Setup {
	if s == (Setup{}) {
		return Defaults()
	}
	return s
}

// autoSize is what the margins of an "auto" paper are checked against: the smaller of A4 and Letter each way.
var autoSize = paper{595, 792}

// Parse checks the four options. Empty paper is auto, empty margins are 0.5in, empty header and footer are none.
func Parse(paperName, margins, header, footer string) (Setup, error) {
	s := Setup{}
	name := strings.ToLower(strings.TrimSpace(paperName))
	if name == "" {
		name = "auto"
	}
	p, ok := papers[name]
	if !ok {
		return s, bad(FieldPageSize, "unknown paper %q; use auto, a4, a5, letter or legal", paperName)
	}
	s.Paper, s.Width, s.Height = name, p.w, p.h

	m, err := parseMargins(margins)
	if err != nil {
		return s, err
	}
	s.Margins = m
	size := p
	if p.w == 0 {
		size = autoSize
	}
	if lr := m[1] + m[3]; lr > size.w/2+1e-9 {
		return s, bad(FieldMargins, "the left and right margins add up to %.0f pt, more than half the paper width (%.0f pt)", lr, size.w/2)
	}
	if tb := m[0] + m[2]; tb > size.h/2+1e-9 {
		return s, bad(FieldMargins, "the top and bottom margins add up to %.0f pt, more than half the paper height (%.0f pt)", tb, size.h/2)
	}

	if s.Header, err = checkText(FieldHeader, header); err != nil {
		return s, err
	}
	if s.Footer, err = checkText(FieldFooter, footer); err != nil {
		return s, err
	}
	if s.Header != "" && m[0] < MinTextMargin-1e-6 {
		return s, bad(FieldHeader, "a header needs a top margin of at least 10 mm; the top margin is %.1f mm", m[0]/ptPerMM)
	}
	if s.Footer != "" && m[2] < MinTextMargin-1e-6 {
		return s, bad(FieldFooter, "a footer needs a bottom margin of at least 10 mm; the bottom margin is %.1f mm", m[2]/ptPerMM)
	}
	return s, nil
}

var lengthRE = regexp.MustCompile(`^(\d+(?:\.\d+)?|\.\d+)(mm|cm|in|pt)$`)

// ParseLength turns "20mm", "2.5cm", "0.5in" or "36pt" into points. A bare number, a negative one or another unit is an error.
func ParseLength(s string) (float64, error) {
	t := strings.ToLower(strings.TrimSpace(s))
	m := lengthRE.FindStringSubmatch(t)
	if m == nil {
		return 0, fmt.Errorf("%q is not a length: write a number and mm, cm, in or pt, such as 20mm", s)
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, fmt.Errorf("%q is not a length: write a number and mm, cm, in or pt, such as 20mm", s)
	}
	switch m[2] {
	case "mm":
		v *= ptPerMM
	case "cm":
		v *= ptPerMM * 10
	case "in":
		v *= 72
	}
	return v, nil
}

// parseMargins reads one to four lengths as CSS does and returns top, right, bottom, left.
func parseMargins(s string) ([4]float64, error) {
	f := strings.Fields(s)
	if len(f) == 0 {
		f = []string{DefaultMargins}
	}
	if len(f) > 4 {
		return [4]float64{}, bad(FieldMargins, "give one to four lengths, such as 20mm or \"25mm 20mm\"; there are %d", len(f))
	}
	v := make([]float64, len(f))
	for i, x := range f {
		p, err := ParseLength(x)
		if err != nil {
			return [4]float64{}, bad(FieldMargins, "%v", err)
		}
		v[i] = p
	}
	switch len(v) {
	case 1:
		return [4]float64{v[0], v[0], v[0], v[0]}, nil
	case 2:
		return [4]float64{v[0], v[1], v[0], v[1]}, nil
	case 3:
		return [4]float64{v[0], v[1], v[2], v[1]}, nil
	}
	return [4]float64{v[0], v[1], v[2], v[3]}, nil
}

// known are the placeholders, in the order the errors list them.
var known = []string{"title", "folder", "page", "pages", "date"}

func knownList() string {
	var b []string
	for _, k := range known {
		b = append(b, "{"+k+"}")
	}
	return strings.Join(b, ", ")
}

// stripControls removes control characters, line and paragraph separators and invalid UTF-8.
func stripControls(s string) string {
	s = strings.ToValidUTF8(s, "")
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == ' ' || r == ' ' {
			return -1
		}
		return r
	}, s)
}

// checkText removes control characters from a header or footer and checks its length and its placeholders.
func checkText(field, text string) (string, error) {
	text = stripControls(text)
	if n := len([]rune(text)); n > MaxText {
		return "", bad(field, "at most %d characters; there are %d", MaxText, n)
	}
	for i := 0; i < len(text); {
		switch text[i] {
		case '{':
			if i+1 < len(text) && text[i+1] == '{' {
				i += 2
				continue
			}
			end := strings.IndexByte(text[i:], '}')
			if end < 0 {
				return "", bad(field, "a { is never closed; write {{ for a literal {")
			}
			name := text[i+1 : i+end]
			if !isKnown(name) {
				return "", bad(field, "unknown placeholder {%s}; the known ones are %s", name, knownList())
			}
			i += end + 1
		default:
			i++
		}
	}
	return text, nil
}

func isKnown(name string) bool {
	for _, k := range known {
		if k == name {
			return true
		}
	}
	return false
}

// Expand fills in the placeholders of a header or footer for one page. {{ writes a {. A placeholder that is not known
// stays as written (Parse refuses it before). Control characters are removed and the result has at most MaxText characters.
func Expand(text string, v Vars) string {
	text = stripControls(text)
	var b strings.Builder
	for i := 0; i < len(text); {
		if text[i] != '{' {
			b.WriteByte(text[i])
			i++
			continue
		}
		if i+1 < len(text) && text[i+1] == '{' {
			b.WriteByte('{')
			i += 2
			continue
		}
		end := strings.IndexByte(text[i:], '}')
		if end < 0 {
			b.WriteString(text[i:])
			break
		}
		name := text[i+1 : i+end]
		val, ok := "", true
		switch name {
		case "title":
			val = v.Title
		case "folder":
			val = v.Folder
		case "date":
			val = v.Date
		case "page":
			val = strconv.Itoa(v.Page)
		case "pages":
			val = strconv.Itoa(v.Pages)
		default:
			ok = false
		}
		if ok {
			b.WriteString(stripControls(val))
		} else {
			b.WriteString(text[i : i+end+1])
		}
		i += end + 1
	}
	out := b.String()
	if r := []rune(out); len(r) > MaxText {
		out = string(r[:MaxText])
	}
	return out
}

// Raw is the four options as text, as the config files give them; Has tells which were set.
type Raw struct {
	PageSize, Margins, Header, Footer string
	set                               uint8
}

func bit(field string) uint8 {
	for i, f := range Fields {
		if f == field {
			return 1 << i
		}
	}
	return 0
}

// Has reports whether the option was set (an empty header that was set still counts, to turn a header off).
func (r Raw) Has(field string) bool { return r.set&bit(field) != 0 }

// Set sets an option by its name.
func (r *Raw) Set(field, value string) {
	switch field {
	case FieldPageSize:
		r.PageSize = value
	case FieldMargins:
		r.Margins = value
	case FieldHeader:
		r.Header = value
	case FieldFooter:
		r.Footer = value
	default:
		return
	}
	r.set |= bit(field)
}

// Get returns an option by its name.
func (r Raw) Get(field string) string {
	switch field {
	case FieldPageSize:
		return r.PageSize
	case FieldMargins:
		return r.Margins
	case FieldHeader:
		return r.Header
	case FieldFooter:
		return r.Footer
	}
	return ""
}

// Parse checks the options.
func (r Raw) Parse() (Setup, error) { return Parse(r.PageSize, r.Margins, r.Header, r.Footer) }

// maxConfig bounds a config file that is read here.
const maxConfig = 1 << 20

// Load reads export.pdf.page-size, .margins, .header and .footer of the global config file and over it the folder's
// .zenmd.yml, key by key. An empty path skips a layer; a file that is missing or is not valid YAML adds nothing
// (engine/config reports those); a key of the wrong type is an error that names it.
func Load(globalPath, root string) (Raw, error) {
	var r Raw
	paths := []string{globalPath}
	if root != "" {
		p, _, _ := config.WorkspaceConfigPath(root)
		paths = append(paths, p)
	}
	for _, p := range paths {
		if p == "" {
			continue
		}
		if err := r.readFile(p); err != nil {
			return r, err
		}
	}
	return r, nil
}

func (r *Raw) readFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxConfig))
	if err != nil {
		return nil
	}
	var doc map[string]any
	if yaml.Unmarshal(data, &doc) != nil {
		return nil
	}
	export, _ := doc["export"].(map[string]any)
	pdf, _ := export["pdf"].(map[string]any)
	for _, field := range Fields {
		v, ok := pdf[field]
		if !ok {
			continue
		}
		s, ok := v.(string)
		if !ok {
			return &Error{"export.pdf." + field, "must be text"}
		}
		r.Set(field, s)
	}
	return nil
}
