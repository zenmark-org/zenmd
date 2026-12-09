package releases

import (
	"net/url"
	"path"
	"regexp"
	"strings"
)

// linkRE finds the target of an inline link or image: ](target) or ](target "title").
var linkRE = regexp.MustCompile(`(\]\()(<[^>\n]*>|[^)\s]*)`)

// RelativeFix returns a function that rewrites a link written in the
// changelog so that it works from a page. Both folders are slash paths
// relative to the same base, such as the workspace ("" is the base itself).
// Links with a scheme, anchors and absolute paths stay as they are.
func RelativeFix(changelogDir, folder string) func(string) string {
	from, to := cleanDir(changelogDir), cleanDir(folder)
	return func(link string) string {
		if link == "" || link[0] == '#' || link[0] == '/' || hasScheme(link) {
			return link
		}
		rest := ""
		if i := strings.IndexAny(link, "#?"); i >= 0 {
			link, rest = link[:i], link[i:]
		}
		if p, err := url.PathUnescape(link); err == nil {
			link = p
		}
		target := path.Join(from, link)
		return escapePath(relPath(to, target)) + rest
	}
}

func cleanDir(d string) string {
	d = path.Clean(strings.ReplaceAll(d, "\\", "/"))
	if d == "." {
		return ""
	}
	return d
}

func hasScheme(s string) bool {
	i := strings.IndexByte(s, ':')
	if i <= 0 {
		return false
	}
	for j := 0; j < i; j++ {
		c := s[j]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || j > 0 && (c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.')) {
			return false
		}
	}
	return true
}

// relPath is the path of target as seen from the folder dir; both are clean slash paths.
func relPath(dir, target string) string {
	d, t := splitPath(dir), splitPath(target)
	i := 0
	for i < len(d) && i < len(t) && d[i] == t[i] {
		i++
	}
	parts := make([]string, 0, len(d)-i+len(t)-i)
	for j := i; j < len(d); j++ {
		parts = append(parts, "..")
	}
	parts = append(parts, t[i:]...)
	if len(parts) == 0 {
		return "."
	}
	return strings.Join(parts, "/")
}

func splitPath(p string) []string {
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

func escapePath(p string) string { return strings.ReplaceAll(p, " ", "%20") }

// relink applies fix to the link targets of markdown, outside fenced code.
func relink(md string, fix func(string) string) string {
	if fix == nil || md == "" {
		return md
	}
	lines := strings.Split(md, "\n")
	var f fence
	for i, l := range lines {
		if f.line(l) {
			continue
		}
		lines[i] = linkRE.ReplaceAllStringFunc(l, func(m string) string {
			sub := linkRE.FindStringSubmatch(m)
			target := sub[2]
			if strings.HasPrefix(target, "<") {
				return sub[1] + "<" + fix(target[1:len(target)-1]) + ">"
			}
			return sub[1] + fix(target)
		})
	}
	return strings.Join(lines, "\n")
}

// Relink returns the changelog with fix applied to the links of every section.
func (cl Changelog) Relink(fix func(string) string) Changelog {
	out := Changelog{Releases: make([]Release, len(cl.Releases))}
	re := func(r Release) Release {
		r.Intro, r.Body = relink(r.Intro, fix), relink(r.Body, fix)
		return r
	}
	if cl.Unreleased != nil {
		u := re(*cl.Unreleased)
		out.Unreleased = &u
	}
	for i, r := range cl.Releases {
		out.Releases[i] = re(r)
	}
	return out
}

// pageBody is the text of a page under its frontmatter: the opening
// paragraph, then the sections. It has no heading 1: the layout's title is the version.
func pageBody(r Release) string {
	switch {
	case r.Intro != "" && r.Body != "":
		return r.Intro + "\n\n" + r.Body
	case r.Intro != "":
		return r.Intro + "\n"
	}
	return r.Body
}

// Page returns the file for a release: frontmatter with the layout, version,
// date, generated and source-hash, then the body. fix, when given, rewrites
// the links of the body.
func Page(r Release, fix func(link string) string) []byte {
	r.Intro, r.Body = relink(r.Intro, fix), relink(r.Body, fix)
	body := pageBody(r)
	var sb strings.Builder
	sb.WriteString("---\nlayout: release\n")
	if r.Version == "Unreleased" {
		sb.WriteString("version: Unreleased\ndraft: true\n")
	} else {
		sb.WriteString("version: \"" + r.Version + "\"\ndate: " + r.Date + "\n")
	}
	sb.WriteString("generated: " + Generator + "\nsource-hash: " + hash([]byte(body)) + "\n---\n")
	sb.WriteString(body)
	return []byte(sb.String())
}
