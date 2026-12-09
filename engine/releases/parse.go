package releases

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

var (
	linkDefRE = regexp.MustCompile(`^ {0,3}\[[^\]]+\]:\s*\S+`)
	h2RE      = regexp.MustCompile(`^## +(.*?) *#*\s*$`)
	h3RE      = regexp.MustCompile(`^###( +.*)?$`)
	fenceRE   = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
	// A section heading: [1.2.3] - 2026-11-25, or 1.2.3 - 2026-11-25; the version part is checked later.
	titleRE = regexp.MustCompile(`^\[?([^\]\s]+)\]?(?:\s+[-–—]\s+(\S+))?`)
)

// fence tracks fenced code blocks line by line.
type fence struct {
	open  bool
	ch    byte
	count int
}

// line reports whether the line is inside a fence or is a fence line.
func (f *fence) line(s string) bool {
	m := fenceRE.FindStringSubmatch(s)
	if f.open {
		if m != nil && m[1][0] == f.ch && len(m[1]) >= f.count && strings.TrimSpace(s[strings.Index(s, m[1])+len(m[1]):]) == "" {
			f.open = false
		}
		return true
	}
	if m != nil {
		f.open, f.ch, f.count = true, m[1][0], len(m[1])
		return true
	}
	return false
}

// Parse reads a Keep a Changelog file. A section that cannot be used is
// skipped with a warning that names its line.
func Parse(src []byte) (Changelog, []Warning) {
	text := strings.ReplaceAll(string(src), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")

	type raw struct {
		head  string
		line  int
		lines []string
	}
	var secs []raw
	var f fence
	for i, l := range lines {
		if f.line(l) {
			if len(secs) > 0 {
				secs[len(secs)-1].lines = append(secs[len(secs)-1].lines, l)
			}
			continue
		}
		if m := h2RE.FindStringSubmatch(l); m != nil {
			secs = append(secs, raw{head: m[1], line: i + 1})
			continue
		}
		if len(secs) > 0 {
			secs[len(secs)-1].lines = append(secs[len(secs)-1].lines, l)
		}
	}

	var cl Changelog
	var warns []Warning
	warn := func(line int, format string, a ...any) {
		warns = append(warns, Warning{line, fmt.Sprintf(format, a...)})
	}
	seen := map[string]bool{}
	for _, s := range secs {
		head := strings.TrimSpace(s.head)
		if strings.EqualFold(strings.Trim(head, "[]"), "unreleased") {
			if cl.Unreleased != nil {
				warn(s.line, "a second Unreleased section was skipped")
				continue
			}
			r := build(s.lines, "Unreleased", "", s.line)
			cl.Unreleased = &r
			continue
		}
		// Only headings that look like a version are sections; the rest is ignored.
		if !strings.HasPrefix(head, "[") && !(head != "" && (head[0] >= '0' && head[0] <= '9' || head[0] == 'v' && len(head) > 1 && head[1] >= '0' && head[1] <= '9')) {
			continue
		}
		m := titleRE.FindStringSubmatch(head)
		if m == nil {
			warn(s.line, "the heading %q is not a version and a date", head)
			continue
		}
		version, date := m[1], m[2]
		switch {
		case !ValidVersion(version):
			warn(s.line, "%q is not a semver version; the section was skipped", version)
		case date == "":
			warn(s.line, "version %s has no date; the section was skipped", version)
		case !validDate(date):
			warn(s.line, "version %s has a date that is not YYYY-MM-DD (%q); the section was skipped", version, date)
		case seen[version]:
			warn(s.line, "version %s appears twice; the second section was skipped", version)
		default:
			seen[version] = true
			cl.Releases = append(cl.Releases, build(s.lines, version, date, s.line))
		}
	}
	return cl, warns
}

func validDate(d string) bool {
	t, err := time.Parse("2006-01-02", d)
	return err == nil && t.Format("2006-01-02") == d
}

// build makes a Release from the lines under a section heading.
func build(lines []string, version, date string, line int) Release {
	var intro, body []string
	var f fence
	inBody := false
	for _, l := range lines {
		if f.line(l) {
			if inBody {
				body = append(body, l)
			} else {
				intro = append(intro, l)
			}
			continue
		}
		if linkDefRE.MatchString(l) {
			continue
		}
		if h3RE.MatchString(l) {
			inBody = true
			body = append(body, l[1:])
			continue
		}
		if inBody {
			body = append(body, l)
		} else {
			intro = append(intro, l)
		}
	}
	return Release{
		Version: version, Date: date, Line: line,
		Intro: strings.TrimSpace(strings.Join(intro, "\n")),
		Body:  trimBlank(strings.Join(body, "\n")),
	}
}

// trimBlank removes blank lines at both ends and ends the text with one newline; "" stays "".
func trimBlank(s string) string {
	s = strings.Trim(s, "\n")
	s = strings.TrimRight(s, " \t\n")
	if strings.TrimSpace(s) == "" {
		return ""
	}
	return s + "\n"
}
