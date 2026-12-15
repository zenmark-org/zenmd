package agents

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The facts of an Edit or Insert prompt (behaviour 76) and the line helpers that Edit, Insert and zenmd ask share
// (behaviours 73, 74, 80). Facts come from one engine call, session.AssistFacts; this file only formats them.

const (
	// MaxProblems is how many problems of the target are sent.
	MaxProblems = 100
	// MaxPages is how many pages of the folder are listed.
	MaxPages = 400
	// MaxPageList is how many characters the page list has.
	MaxPageList = 16000
)

// Problem is one thing wrong in the target: its line (1-based in the page, 0 for the page as a whole) and its message.
type Problem struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

// PageRef is a page of the folder: its path in the folder (never an absolute path) and its title.
type PageRef struct {
	Path  string `json:"path"`
	Title string `json:"title"`
}

// Facts is what the prompt knows about the page and its folder.
type Facts struct {
	Problems []Problem `json:"problems"`
	Pages    []PageRef `json:"pages"`
}

// ProblemsText is the problems, one "line n: message" per line, in line order. "" without problems.
func (f Facts) ProblemsText() string {
	ps := append([]Problem(nil), f.Problems...)
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].Line < ps[j].Line })
	var b strings.Builder
	for _, p := range ps {
		msg := oneLine(p.Message, 400)
		if p.Line > 0 {
			fmt.Fprintf(&b, "line %d: %s\n", p.Line, msg)
		} else {
			b.WriteString("page: " + msg + "\n")
		}
	}
	return b.String()
}

func pageLine(p PageRef) string {
	title := oneLine(p.Title, 120)
	if title == "" {
		return oneLine(p.Path, 400) + "\n"
	}
	return oneLine(p.Path, 400) + " — " + title + "\n"
}

// FitPages is the first of pages whose lines, written as PagesText does, are together at most max characters and at most
// MaxPages (max 0 is no character limit).
func FitPages(pages []PageRef, max int) []PageRef {
	size := 0
	for i, p := range pages {
		size += utf8.RuneCountInString(pageLine(p))
		if i >= MaxPages || (max > 0 && size > max) {
			return pages[:i]
		}
	}
	return pages
}

// PagesText is the folder's pages as "path — title" lines, whole lines only, at most max characters (0: no limit).
func (f Facts) PagesText(max int) string {
	var b strings.Builder
	for _, p := range FitPages(f.Pages, max) {
		b.WriteString(pageLine(p))
	}
	return b.String()
}

// CheckText is the line of the new-problem check (behaviour 77): "1 new problem: line 14: …", with the problems under it
// when there are several, and "2 problems fixed". "" when there is nothing to say.
func CheckText(added []Problem, fixed int) string {
	var parts []string
	switch len(added) {
	case 0:
	case 1:
		parts = append(parts, "1 new problem: "+problemLine(added[0]))
	default:
		lines := []string{strconv.Itoa(len(added)) + " new problems:"}
		for _, p := range added {
			lines = append(lines, "  "+problemLine(p))
		}
		parts = append(parts, strings.Join(lines, "\n"))
	}
	switch fixed {
	case 0:
	case 1:
		parts = append(parts, "1 problem fixed")
	default:
		parts = append(parts, strconv.Itoa(fixed)+" problems fixed")
	}
	return strings.Join(parts, "\n")
}

func problemLine(p Problem) string {
	if p.Line > 0 {
		return fmt.Sprintf("line %d: %s", p.Line, oneLine(p.Message, 400))
	}
	return oneLine(p.Message, 400)
}

// --- lines, sections and splices ---

// ErrOutside says that a line or a range is not in the page.
var ErrOutside = errors.New("outside the page")

// ErrNoSection says that no heading has the given text.
var ErrNoSection = errors.New("no such section")

// splitLines is text as lines, without their line breaks. A final line break does not start another line; text "" is one
// empty line.
func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if text == "" {
		return []string{""}
	}
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// LineCount is the number of lines of text.
func LineCount(text string) int { return len(splitLines(text)) }

// Lines is the lines from to (1-based, inclusive) of text, as text: each with its line break.
func Lines(text string, from, to int) (string, error) {
	ls := splitLines(text)
	if from < 1 || to < from || to > len(ls) {
		return "", ErrOutside
	}
	return strings.Join(ls[from-1:to], "\n") + "\n", nil
}

// ReplaceLines is text with its lines from to replaced by answer: the answer's own trailing line breaks are not used, so
// what stood after the lines (a blank line, the next heading) stays where it was. A text that had no final line break
// has none afterwards.
func ReplaceLines(text string, from, to int, answer string) (string, error) {
	ls := splitLines(text)
	if from < 1 || to < from || to > len(ls) {
		return "", ErrOutside
	}
	var mid []string
	if a := strings.TrimRight(strings.ReplaceAll(answer, "\r\n", "\n"), "\n"); a != "" {
		mid = strings.Split(a, "\n")
	}
	out := append(append(append([]string(nil), ls[:from-1]...), mid...), ls[to:]...)
	return join(out, text), nil
}

// InsertAfterLine is text with answer put after its line n, on lines of its own: a blank line is added before it unless line
// n is blank, and after it unless the next line is blank or there is none.
func InsertAfterLine(text string, n int, answer string) (string, error) {
	ls := splitLines(text)
	if n < 1 || n > len(ls) {
		return "", ErrOutside
	}
	a := strings.TrimRight(strings.ReplaceAll(answer, "\r\n", "\n"), "\n")
	if strings.TrimSpace(a) == "" {
		return text, nil
	}
	if strings.TrimSpace(text) == "" {
		return a + "\n", nil // an empty page is the new text
	}
	mid := strings.Split(a, "\n")
	if strings.TrimSpace(ls[n-1]) != "" {
		mid = append([]string{""}, mid...)
	}
	if n < len(ls) && strings.TrimSpace(ls[n]) != "" {
		mid = append(mid, "")
	}
	out := append(append(append([]string(nil), ls[:n]...), mid...), ls[n:]...)
	return join(out, text), nil
}

func join(lines []string, original string) string {
	out := strings.Join(lines, "\n")
	if original == "" || strings.HasSuffix(original, "\n") {
		out += "\n"
	}
	return out
}

var atx = regexp.MustCompile(`^ {0,3}(#{1,6})[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$`)

// Heading is a heading line of a page.
type Heading struct {
	Line  int // 1-based
	Level int
	Title string
}

// Headings are the page's ATX headings. Lines of the frontmatter and of code fences hold none.
func Headings(text string) []Heading {
	ls := splitLines(text)
	var out []Heading
	i := 0
	if len(ls) > 0 && strings.TrimRight(ls[0], " \t") == "---" {
		for j := 1; j < len(ls); j++ {
			if t := strings.TrimRight(ls[j], " \t"); t == "---" || t == "..." {
				i = j + 1
				break
			}
		}
	}
	fence, flen := byte(0), 0
	for ; i < len(ls); i++ {
		l := strings.TrimLeft(ls[i], " ")
		if len(ls[i])-len(l) <= 3 && len(l) >= 3 && (l[0] == '`' || l[0] == '~') {
			n := len(l) - len(strings.TrimLeft(l, string(l[0])))
			if n >= 3 {
				switch {
				case fence == 0 && !(l[0] == '`' && strings.Contains(l[n:], "`")):
					fence, flen = l[0], n
					continue
				case fence == l[0] && n >= flen && strings.TrimSpace(l[n:]) == "":
					fence = 0
					continue
				}
			}
		}
		if fence != 0 {
			continue
		}
		if m := atx.FindStringSubmatch(ls[i]); m != nil {
			out = append(out, Heading{Line: i + 1, Level: len(m[1]), Title: strings.TrimSpace(m[2])})
		}
	}
	return out
}

// TopOfPage is the title of the text before the first heading.
const TopOfPage = "Top of page"

// SectionAt is the section the cursor's line is in: the lines from its heading to the line before the next heading of the
// same or a higher level, without the blank lines at its end. The text before the first heading is "Top of page"; when
// that has no text (or the page has no heading at all) the section is the whole page, with the title "". Lines are 1-based.
func SectionAt(text string, line int) (from, to int, title string) {
	ls := splitLines(text)
	hs := Headings(text)
	n := len(ls)
	cur := -1
	for i, h := range hs {
		if h.Line <= line {
			cur = i
		}
	}
	end := func(next int) int { // the last line before next that has text, at least from
		e := next - 1
		for e > from && strings.TrimSpace(ls[e-1]) == "" {
			e--
		}
		return e
	}
	if cur < 0 {
		from = 1
		if len(hs) == 0 {
			return 1, n, ""
		}
		to = end(hs[0].Line)
		if strings.TrimSpace(strings.Join(ls[:to], "")) == "" {
			return 1, n, ""
		}
		return from, to, TopOfPage
	}
	h := hs[cur]
	from = h.Line
	next := n + 1
	for _, o := range hs[cur+1:] {
		if o.Level <= h.Level {
			next = o.Line
			break
		}
	}
	return from, end(next), h.Title
}

// FindSection is the lines of the first heading whose text is the given one (case and spacing ignored; leading # marks are
// allowed): the same range as SectionAt gives for that heading.
func FindSection(text, heading string) (from, to int, err error) {
	want := normHeading(strings.TrimLeft(strings.TrimSpace(heading), "#"))
	for _, h := range Headings(text) {
		if normHeading(h.Title) == want && want != "" {
			from, to, _ = SectionAt(text, h.Line)
			return from, to, nil
		}
	}
	return 0, 0, ErrNoSection
}

func normHeading(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
