package blueprints_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

// snapshot reads every file of a folder as slash path → text, with today's date written DATE (in names too).
func snapshot(t *testing.T, root string) map[string]string {
	t.Helper()
	today := time.Now().Format("2006-01-02")
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		b, _ := os.ReadFile(p)
		out[strings.ReplaceAll(filepath.ToSlash(rel), today, "DATE")] = strings.ReplaceAll(string(b), today, "DATE")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func frontmatterOf(t *testing.T, name, src string) map[string]any {
	t.Helper()
	m := map[string]any{}
	if !strings.HasPrefix(src, "---\n") {
		return m
	}
	i := strings.Index(src[4:], "\n---\n")
	if i < 0 {
		t.Fatalf("%s: frontmatter is not closed", name)
	}
	if err := yaml.Unmarshal([]byte(src[4:4+i+1]), &m); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return m
}

// keepsPages compares a fresh folder with the snapshot of the version before it (testdata/<id>-<old>): each page
// is still made, at the same path or at the one moves gives, with the same frontmatter plus the keys add allows
// (the layout, now written because the page template says it); the settings keep their plugins; the assets are
// byte for byte; and every other file is one of extra, or a page template of the folder.
func keepsPages(t *testing.T, id, old string, moves map[string]string, add map[string][]string, extra []string) {
	t.Helper()
	root := fresh(t, id)
	got := snapshot(t, root)
	want := snapshot(t, filepath.Join("testdata", id+"-"+old))
	known := map[string]bool{}
	for rel, w := range want {
		switch {
		case rel == ".zenmd.yml":
			known[rel] = true
			g := got[rel]
			for _, line := range strings.Split(w, "\n") {
				if strings.HasPrefix(line, "layouts:") || strings.HasPrefix(line, `  "`) || strings.HasPrefix(line, "# Settings") || strings.HasPrefix(line, "# zenmd export") || line == "" {
					continue
				}
				if !strings.Contains(g, line) {
					t.Errorf(".zenmd.yml lost %q:\n%s", line, g)
				}
			}
			if strings.Contains(g, "layouts:") {
				t.Errorf(".zenmd.yml still has layouts: rules; the page templates give the layouts:\n%s", g)
			}
			if !regexp.MustCompile(`(?m)^layout: \w+$`).MatchString(g) || !strings.Contains(g, "templates:") {
				t.Errorf(".zenmd.yml lacks the folder layout and the path rules:\n%s", g)
			}
		case strings.HasPrefix(rel, "assets/"):
			known[rel] = true
			if got[rel] != w {
				t.Errorf("%s differs", rel)
			}
		default:
			dst := rel
			if m, ok := moves[rel]; ok {
				dst = m
			}
			known[dst] = true
			g, ok := got[dst]
			if !ok {
				t.Errorf("%s is no longer made (looked for %s)", rel, dst)
				continue
			}
			wf, gf := frontmatterOf(t, rel, w), frontmatterOf(t, dst, g)
			allowed := map[string]bool{}
			for _, k := range add[rel] {
				allowed[k] = true
			}
			for k, v := range wf {
				if gv, ok := gf[k]; !ok || !sameValue(gv, v) {
					t.Errorf("%s: frontmatter %s was %v, is %v", dst, k, v, gf[k])
				}
			}
			for k := range gf {
				if _, had := wf[k]; !had && !allowed[k] {
					t.Errorf("%s: new frontmatter key %s (%v)", dst, k, gf[k])
				}
			}
			for k := range allowed {
				if _, ok := gf[k]; !ok {
					t.Errorf("%s: expected the frontmatter key %s", dst, k)
				}
			}
			if strings.Contains(g, "{{") {
				t.Errorf("%s has a placeholder left", dst)
			}
		}
	}
	for _, e := range extra {
		known[e] = true
		if _, ok := got[e]; !ok {
			t.Errorf("expected the new file %s", e)
		}
	}
	var unknown []string
	for rel := range got {
		if !known[rel] && !strings.HasPrefix(rel, ".zen/templates/") {
			unknown = append(unknown, rel)
		}
	}
	sort.Strings(unknown)
	if len(unknown) > 0 {
		t.Errorf("files nobody expects: %v", unknown)
	}
	if got["index.md"] == "" {
		t.Error("no home")
	}
}

func sameValue(a, b any) bool {
	ay, _ := yaml.Marshal(a)
	by, _ := yaml.Marshal(b)
	return string(ay) == string(by)
}

// learning 1.4.0 makes the pages of 1.3.0: the home, the first path, the glossary (now a folder: its index is the
// old glossary page, and each term is a page) and how to write a path. Each section gets an index.
func TestLearningKeepsItsPages(t *testing.T) {
	keepsPages(t, "learning", "1.3.0",
		map[string]string{"glossary.md": "glossary/index.md"},
		map[string][]string{
			"paths/first-path/index.md": {"layout"},
			"glossary.md":               {"layout", "nav"},
			"authoring.md":              {"layout"},
		},
		[]string{"paths/index.md", "glossary/cue.md", "glossary/habit.md", "glossary/reward.md", "glossary/routine.md"})
}

// planner 1.4.0 makes the pages of 1.3.0, each with the layout of its page template; weeks, decisions and meetings
// are folders, so each gets an index.
func TestPlannerKeepsItsPages(t *testing.T) {
	keepsPages(t, "planner", "1.3.0", nil,
		map[string][]string{
			"roadmap.md":                         {"layout"},
			"ideas.md":                           {"layout"},
			"weeks/DATE.md":                      {"layout"},
			"decisions/0001-record-decisions.md": {"layout"},
			"decisions/template.md":              {"layout"},
			"meetings/template.md":               {"layout"},
		},
		[]string{"weeks/index.md", "decisions/index.md", "meetings/index.md"})
}
