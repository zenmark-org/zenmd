package releases

import (
	"bytes"
	"strings"
)

const (
	// StartMarker opens the list that the command rewrites in a releases index.
	StartMarker = "<!-- generated: " + Generator + " -->"
	// EndMarker closes that list.
	EndMarker = "<!-- end generated -->"
)

// IndexList is the list between the markers: unreleased first when its page
// exists, then each version newest first, as `- [v1.2.3](v1.2.3.md): <date>`.
func IndexList(cl Changelog, hasUnreleased bool) string {
	var sb strings.Builder
	if hasUnreleased {
		sb.WriteString("- [Unreleased](" + UnreleasedPath + ")\n")
	}
	for _, r := range cl.sorted() {
		sb.WriteString("- [v" + r.Version + "](" + PagePath(r.Version) + "): " + r.Date + "\n")
	}
	return sb.String()
}

// UpdateIndex replaces what is between the markers of an index page with list.
// It returns ok=false, and the page as it was, when the markers are not there.
func UpdateIndex(index []byte, list string) (out []byte, ok bool) {
	s := bytes.Index(index, []byte(StartMarker))
	if s < 0 {
		return index, false
	}
	after := s + len(StartMarker)
	e := bytes.Index(index[after:], []byte(EndMarker))
	if e < 0 {
		return index, false
	}
	e += after
	nl := "\n"
	if bytes.Contains(index, []byte("\r\n")) {
		nl = "\r\n"
		list = strings.ReplaceAll(list, "\n", nl)
	}
	var b bytes.Buffer
	b.Write(index[:after])
	b.WriteString(nl)
	b.WriteString(list)
	b.Write(index[e:])
	return b.Bytes(), true
}
