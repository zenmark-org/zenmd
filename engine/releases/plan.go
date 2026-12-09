package releases

import (
	"bytes"
	"sort"
	"strings"
)

// ActionKind is what a run does with one file.
type ActionKind string

const (
	// Write makes a page that is not there yet.
	Write ActionKind = "write"
	// Update rewrites a page that is out of date.
	Update ActionKind = "update"
	// Unchanged leaves a page that is up to date.
	Unchanged ActionKind = "unchanged"
	// Keep leaves a page alone: it was edited by hand or was not generated.
	Keep ActionKind = "keep"
	// Remove deletes the generated page of an unreleased section that is gone.
	Remove ActionKind = "remove"
)

// Action is one file of a run.
type Action struct {
	Kind ActionKind
	Path string // relative to the folder, such as "v1.2.3.md"
	Data []byte // for write and update
	Why  string // for keep: "edited by hand" or "not generated"
}

// UnreleasedPath is the page of the unreleased changes.
const UnreleasedPath = "unreleased.md"

// PagePath is the file name of a version's page.
func PagePath(version string) string { return "v" + version + ".md" }

// state of an existing page.
type state int

const (
	notGenerated state = iota
	edited
	untouched
)

// inspect tells whether an existing page was made by this command and is still as it wrote it.
func inspect(page []byte) state {
	meta, body, ok := splitFrontmatter(page)
	if !ok || meta["generated"] != Generator {
		return notGenerated
	}
	if h := meta["source-hash"]; h == "" || h != hash(body) {
		return edited
	}
	return untouched
}

// splitFrontmatter reads the plain `key: value` lines of a leading --- block
// (enough for the keys this package writes) and returns the text after it.
func splitFrontmatter(src []byte) (meta map[string]string, body []byte, ok bool) {
	rest := bytes.TrimPrefix(src, []byte("\xEF\xBB\xBF"))
	first, n := cutLine(rest)
	if strings.TrimRight(first, " \t") != "---" {
		return nil, src, false
	}
	meta = map[string]string{}
	for pos := n; pos < len(rest); {
		line, m := cutLine(rest[pos:])
		pos += m
		if t := strings.TrimRight(line, " \t"); t == "---" || t == "..." {
			return meta, rest[pos:], true
		}
		if k, v, found := strings.Cut(line, ":"); found && !strings.HasPrefix(k, " ") {
			meta[strings.TrimSpace(k)] = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return nil, src, false
}

func cutLine(b []byte) (string, int) {
	i := bytes.IndexByte(b, '\n')
	if i < 0 {
		return string(b), len(b)
	}
	return strings.TrimSuffix(string(b[:i]), "\r"), i + 1
}

// sorted returns the releases newest first.
func (cl Changelog) sorted() []Release {
	out := append([]Release(nil), cl.Releases...)
	sort.SliceStable(out, func(i, j int) bool { return compareVersions(out[i].Version, out[j].Version) > 0 })
	return out
}

// HasUnreleased reports whether the changelog has unreleased changes to show.
func (cl Changelog) HasUnreleased() bool {
	return cl.Unreleased != nil && (cl.Unreleased.Intro != "" || cl.Unreleased.Body != "")
}

// Plan decides what to do with each page, given what is in the folder
// (existing maps file names to their contents). Pages come unreleased first,
// then newest first. A generated page is rewritten only when nobody edited its
// body; force also rewrites edited generated pages, never pages that were not generated.
func Plan(cl Changelog, existing map[string][]byte, force bool) []Action {
	var acts []Action
	decide := func(path string, data []byte) {
		old, have := existing[path]
		if !have {
			acts = append(acts, Action{Kind: Write, Path: path, Data: data})
			return
		}
		switch st := inspect(old); {
		case st == notGenerated:
			acts = append(acts, Action{Kind: Keep, Path: path, Why: "not generated"})
		case st == edited && !force:
			acts = append(acts, Action{Kind: Keep, Path: path, Why: "edited by hand"})
		case bytes.Equal(old, data):
			acts = append(acts, Action{Kind: Unchanged, Path: path})
		default:
			acts = append(acts, Action{Kind: Update, Path: path, Data: data})
		}
	}
	if cl.HasUnreleased() {
		decide(UnreleasedPath, Page(*cl.Unreleased, nil))
	} else if old, have := existing[UnreleasedPath]; have {
		switch st := inspect(old); {
		case st == notGenerated:
			acts = append(acts, Action{Kind: Keep, Path: UnreleasedPath, Why: "not generated"})
		case st == edited && !force:
			acts = append(acts, Action{Kind: Keep, Path: UnreleasedPath, Why: "edited by hand"})
		default:
			acts = append(acts, Action{Kind: Remove, Path: UnreleasedPath})
		}
	}
	for _, r := range cl.sorted() {
		decide(PagePath(r.Version), Page(r, nil))
	}
	return acts
}
