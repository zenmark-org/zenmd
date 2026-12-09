package specs

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

const defaultRoot = "specs"

var statuses = []string{"draft", "specified", "in-progress", "done"}

var statusNames = map[string]string{"draft": "Draft", "specified": "Specified", "in-progress": "In progress", "done": "Done", "other": "Other"}

type spec struct {
	ID, Path, Title string
	Status          string // as written (draft when missing)
	Wave            int
	HasWave         bool
	DependsOn       []string
	Owns            []string // normalised
	Target, Branch  string
	Bad             []string // notes about values that were ignored
}

// known reports whether the status is one of the four.
func (s spec) known() bool {
	for _, k := range statuses {
		if s.Status == k {
			return true
		}
	}
	return false
}

// statusClass is the suffix of the spec's .zen-status-<state> class.
func (s spec) statusClass() string {
	if s.known() {
		return s.Status
	}
	return "other"
}

func (s spec) done() bool { return s.Status == "done" }

// cleanRoot normalises a root folder; ok is false when it is not a plain
// folder path (glob characters or "..").
func cleanRoot(r string) (string, bool) {
	r = norm(r)
	if r == "" {
		return defaultRoot, true
	}
	if strings.ContainsAny(r, "*?[{") || r == ".." || strings.HasPrefix(r, "../") || strings.Contains(r, "/../") || strings.HasSuffix(r, "/..") || strings.ContainsAny(r, "\x00\n") {
		return defaultRoot, false
	}
	return r, true
}

// idOf gives the id of the spec page at path under root.
func idOf(root, path string) (string, bool) {
	rest, ok := strings.CutPrefix(path, root+"/")
	if !ok {
		return "", false
	}
	id, ok := strings.CutSuffix(rest, "/spec.md")
	if !ok || id == "" || id == "_template" || strings.HasPrefix(id, "_template/") {
		return "", false
	}
	return id, true
}

// specsFromPages reads the specs out of the pages, in the order given.
func specsFromPages(root string, pages []plugins.PageInfo) []spec {
	root, _ = cleanRoot(root)
	var out []spec
	for _, p := range pages {
		if _, ok := idOf(root, p.Path); ok {
			out = append(out, parseSpec(p.Path, root, p.Title, p.Frontmatter))
		}
	}
	return out
}

// parseSpec reads one spec's frontmatter. A bad value is left out and noted in Bad.
func parseSpec(path, root, title string, fm map[string]any) spec {
	root, _ = cleanRoot(root)
	id, _ := idOf(root, path)
	s := spec{ID: id, Path: path, Title: title, Status: "draft"}
	if v, ok := fm["status"]; ok && v != nil {
		if str := strings.TrimSpace(fmt.Sprint(v)); str != "" {
			s.Status = str
		}
	}
	if v, ok := fm["wave"]; ok && v != nil {
		if n, ok := toInt(v); ok {
			s.Wave, s.HasWave = n, true
		} else {
			s.Bad = append(s.Bad, `"wave" must be an integer; it was ignored`)
		}
	}
	if v, ok := fm["depends-on"]; ok && v != nil {
		if l, ok := toStrings(v); ok {
			for _, d := range l {
				if d = strings.TrimSpace(d); d != "" {
					s.DependsOn = append(s.DependsOn, d)
				}
			}
		} else {
			s.Bad = append(s.Bad, `"depends-on" must be a list of strings; it was ignored`)
		}
	}
	if v, ok := fm["owns"]; ok && v != nil {
		if l, ok := toStrings(v); ok {
			for _, o := range l {
				if o = norm(o); o != "" {
					s.Owns = append(s.Owns, o)
				}
			}
		} else {
			s.Bad = append(s.Bad, `"owns" must be a list of strings; it was ignored`)
		}
	}
	s.Target = scalar(fm["target"])
	s.Branch = scalar(fm["branch"])
	return s
}

func scalar(v any) string {
	switch v.(type) {
	case nil, map[string]any, []any:
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		if n > -1e9 && n < 1e9 {
			return int(n), true
		}
	case uint64:
		if n < 1e9 {
			return int(n), true
		}
	case float64:
		if n == math.Trunc(n) && math.Abs(n) < 1e9 {
			return int(n), true
		}
	}
	return 0, false
}

func toStrings(v any) ([]string, bool) {
	switch l := v.(type) {
	case []string:
		return l, true
	case []any:
		out := make([]string, 0, len(l))
		for _, e := range l {
			s, ok := e.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	}
	return nil, false
}

// byWaveID orders specs by wave (no wave last), then id.
func sortSpecs(l []spec) {
	sort.SliceStable(l, func(i, j int) bool {
		a, b := l[i], l[j]
		if a.HasWave != b.HasWave {
			return a.HasWave
		}
		if a.HasWave && a.Wave != b.Wave {
			return a.Wave < b.Wave
		}
		return a.ID < b.ID
	})
}
