package pageimport

// The checks of a draft (ui/import-window): what Draft.Check says, with a kind and, where there is one, a fix in
// place. The fixes return new text: nothing is written before Save.

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/zenmark-org/zenmd/engine/sitetemplates"
)

// The kinds of a check.
const (
	CheckField   = "field"   // a field that is missing or guessed: Field, and the guess in Value
	CheckSection = "section" // a section of the template that the page lacks: Section
	CheckUnsure  = "unsure"  // what the agent was not sure of; Quote is a phrase of the note that the page has
	CheckName    = "name"    // the name was taken: Value is the free one
	CheckOther   = "other"
)

// Check is one thing to look at before saving. Text is the line of Draft.Check.
type Check struct {
	Kind    string `json:"kind"`
	Text    string `json:"text"`
	Field   string `json:"field"`
	Section string `json:"section"`
	Quote   string `json:"quote"`
	Value   string `json:"value"`
}

var (
	missingRE  = regexp.MustCompile(`^Missing section '(.+)'$`)
	takenRE    = regexp.MustCompile(`^.+(?:\.md exists|has a picture already), so the name is (.+)$`)
	requiredRE = regexp.MustCompile(`^(\S+) is required by the .+ (?:template|layout)$`)
	labelRE    = regexp.MustCompile(`^([^:]+): (.*)$`)
)

// Checks are d.Check, each with its kind.
func Checks(o Options, d Draft) []Check { return classify(o, d.Check, d.Text) }

// Recheck are the checks of d once its text is edited into text: what was found in the page is found again, and a
// field that was missing and is there now is gone.
func Recheck(o Options, d Draft, text string) []Check {
	t, err := load(o)
	if err != nil {
		return classify(o, d.Check, text)
	}
	rel := d.Name + ".md"
	if d.Folder != "" && d.Folder != "." {
		rel = d.Folder + "/" + rel
	}
	found := func(text string) []string {
		at := Draft{Name: d.Name, Text: text, Check: []string{}}
		check(o, t, rel, &at)
		return at.Check
	}
	old := found(d.Text)
	var lines []string
	for _, c := range classify(o, d.Check, d.Text) {
		if slices.Contains(old, c.Text) {
			continue
		}
		if c.Kind == CheckField && fieldValue(d.Text, c.Field) == "" && fieldValue(text, c.Field) != "" {
			continue
		}
		lines = append(lines, c.Text)
	}
	for _, m := range found(text) {
		if !slices.Contains(lines, m) {
			lines = append(lines, m)
		}
	}
	return classify(o, lines, text)
}

// fieldValue is the field of the page's frontmatter as text, "" for none. The title is the first heading.
func fieldValue(text, field string) string {
	fm, body := split(text)
	if field == "title" {
		for _, l := range strings.Split(body, "\n") {
			if h, ok := strings.CutPrefix(l, "# "); ok && heading(h) != "Untitled" {
				return heading(h)
			}
		}
		return ""
	}
	if v := fm[field]; v != nil {
		return strings.TrimSpace(fmt.Sprint(v))
	}
	return ""
}

func classify(o Options, lines []string, text string) []Check {
	fields := map[string]string{"Title": "title"} // the label of a note, and the field
	if t, err := load(o); err == nil {
		for _, f := range t.page.Fields {
			// A list cannot be typed into one box, and a picture is chosen among the sources.
			if f.Name != "" && f.Type != "list" && f.Type != "image" && settable(f.Name) {
				fields[strings.ToUpper(f.Name[:1])+f.Name[1:]] = f.Name
			}
		}
	}
	known := func(name string) bool {
		for _, f := range fields {
			if f == name {
				return true
			}
		}
		return false
	}
	out := make([]Check, 0, len(lines))
	for _, line := range lines {
		c := Check{Kind: CheckOther, Text: line}
		if note, ok := strings.CutPrefix(line, "Unsure: "); ok {
			c.Kind, c.Quote = CheckUnsure, quoted(note, text)
		} else if m := missingRE.FindStringSubmatch(line); m != nil {
			c.Kind, c.Section = CheckSection, m[1]
		} else if m := takenRE.FindStringSubmatch(line); m != nil {
			c.Kind, c.Value = CheckName, m[1]
		} else if m := requiredRE.FindStringSubmatch(line); m != nil && known(m[1]) {
			c.Kind, c.Field = CheckField, m[1]
		} else if m := labelRE.FindStringSubmatch(line); m != nil && fields[m[1]] != "" {
			c.Kind, c.Field = CheckField, fields[m[1]]
			if _, v, ok := strings.Cut(m[2], ", set to "); ok {
				c.Value = v
			}
		}
		out = append(out, c)
	}
	return out
}

// quotes are the marks that open a quotation, and the ones that close it.
var quotes = map[rune]string{'\'': "'’", '‘': "’", '"': `"`, '“': "”\"", '„': "“”"}

// quoted is the first phrase the note quotes that the text has, "" for none. An apostrophe inside a word opens and
// closes nothing.
func quoted(note, text string) string {
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	before := ' '
	for i, r := range note {
		opens := quotes[r]
		inWord := word(before)
		before = r
		if opens == "" || inWord {
			continue
		}
		rest := note[i+utf8.RuneLen(r):]
		for j, q := range rest {
			if !strings.ContainsRune(opens, q) {
				continue
			}
			if next, _ := utf8.DecodeRuneInString(rest[j+utf8.RuneLen(q):]); word(next) {
				continue
			}
			if phrase := strings.TrimSpace(rest[:j]); phrase != "" && strings.Contains(text, phrase) {
				return phrase
			}
			break
		}
	}
	return ""
}

var fieldRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)

// settable reports whether a fix may set the field: never the layout or its options, which decide how the page runs.
func settable(field string) bool {
	return fieldRE.MatchString(field) && field != "layout" && field != "layoutOptions"
}

const fixMark = "zenfix"

// FixField is text with the field set to value, on one line. The title is the page's first heading.
func FixField(text, field, value string) (string, error) {
	if !settable(field) {
		return "", errors.New("That field cannot be set here.")
	}
	value = plainText(value)
	if value == "" {
		return "", errors.New("Give a value.")
	}
	if field == "title" {
		return setTitle(text, value), nil
	}
	var v any = value
	if n, err := strconv.Atoi(value); err == nil {
		v = n
	} else if b, err := strconv.ParseBool(value); err == nil && (value == "true" || value == "false") {
		v = b
	}
	out, err := setField(text, field, fixMark)
	if err != nil {
		return "", err
	}
	return strings.Replace(out, field+": "+fixMark, field+": "+scalar(v), 1), nil
}

// bodyStart is the first line after the frontmatter.
func bodyStart(lines []string) int {
	if len(lines) > 0 && lines[0] == "---" {
		if end := slices.Index(lines[1:], "---"); end >= 0 {
			return end + 2
		}
	}
	return 0
}

// headings are the lines of the body's headings of level 1 and 2, those in code left out.
func headings(lines []string) []int {
	var out []int
	fence := ""
	for i := bodyStart(lines); i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		switch {
		case fence != "":
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
		case strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~"):
			fence = t[:3]
		case strings.HasPrefix(lines[i], "# ") || strings.HasPrefix(lines[i], "## "):
			out = append(out, i)
		}
	}
	return out
}

func setTitle(text, title string) string {
	lines := strings.Split(text, "\n")
	for _, i := range headings(lines) {
		if strings.HasPrefix(lines[i], "# ") {
			lines[i] = "# " + title
			return strings.Join(lines, "\n")
		}
	}
	return strings.Join(slices.Insert(lines, bodyStart(lines), "# "+title, ""), "\n")
}

// AddSection is text with "## section" where the template of o puts it, and the heading's line, from 1. A section
// that is there already is left as it is.
func AddSection(o Options, text, section string) (string, int, error) {
	t, err := load(o)
	if err != nil {
		return "", 0, err
	}
	var names []string
	for _, e := range t.checks.Structure {
		if e.Kind == "section" && e.Text != "" {
			names = append(names, e.Text)
		}
	}
	at := slices.IndexFunc(names, func(n string) bool { return strings.EqualFold(n, section) })
	if at < 0 {
		return "", 0, fmt.Errorf("the template %s has no such section: %w", o.Template, sitetemplates.ErrNoTemplate)
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	heads := headings(lines)
	find := func(name string) int {
		for _, i := range heads {
			if h, ok := strings.CutPrefix(lines[i], "## "); ok && strings.EqualFold(heading(h), name) {
				return i
			}
		}
		return -1
	}
	if i := find(names[at]); i >= 0 {
		return text, i + 1, nil
	}
	// Before the next section of the template that is there, else after the one before.
	pos := -1
	for _, n := range names[at+1:] {
		if i := find(n); i >= 0 {
			pos = i
			break
		}
	}
	for _, n := range slices.Backward(names[:at]) {
		if pos >= 0 {
			break
		}
		if i := find(n); i >= 0 {
			pos = len(lines)
			if k := slices.IndexFunc(heads, func(h int) bool { return h > i }); k >= 0 {
				pos = heads[k]
			}
		}
	}
	if pos < 0 {
		if k := slices.IndexFunc(heads, func(h int) bool { return strings.HasPrefix(lines[h], "## ") }); k >= 0 {
			pos = heads[k]
		}
	}
	add := "## " + names[at]
	if pos < 0 || pos >= len(lines) {
		kept := strings.TrimRight(strings.Join(lines, "\n"), "\n")
		return kept + "\n\n" + add + "\n\n", strings.Count(kept, "\n") + 3, nil
	}
	insert, line := []string{add, "", ""}, pos+1
	if pos > 0 && strings.TrimSpace(lines[pos-1]) != "" {
		insert, line = append([]string{""}, insert...), line+1
	}
	return strings.Join(slices.Insert(lines, pos, insert...), "\n"), line, nil
}
