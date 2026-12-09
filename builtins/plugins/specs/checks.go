package specs

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

// folder is the specs of the folder, with the one being checked read from its
// own frontmatter, and the specs of each wave.
type folder struct {
	root   string
	byID   map[string]spec
	byWave map[int][]spec
	me     spec
}

func newFolder(root string, me spec, list []spec) *folder {
	f := &folder{root: root, byID: make(map[string]spec, len(list)+1), byWave: map[int][]spec{}, me: me}
	for _, s := range list {
		if s.ID == me.ID {
			s = me
		}
		f.byID[s.ID] = s
		if s.HasWave {
			f.byWave[s.Wave] = append(f.byWave[s.Wave], s)
		}
	}
	if _, ok := f.byID[me.ID]; !ok {
		f.byID[me.ID] = me
		if me.HasWave {
			f.byWave[me.Wave] = append(f.byWave[me.Wave], me)
		}
	}
	return f
}

func problem(line int, sev, format string, a ...any) plugins.Problem {
	return plugins.Problem{Line: line, Severity: sev, Message: fmt.Sprintf(format, a...)}
}

func checkBad(me spec) []plugins.Problem {
	var out []plugins.Problem
	for _, b := range me.Bad {
		out = append(out, problem(0, "warning", "frontmatter %s", b))
	}
	return out
}

func (f *folder) checkDeps() []plugins.Problem {
	var out []plugins.Problem
	for _, d := range f.me.DependsOn {
		dep, ok := f.byID[d]
		if !ok {
			out = append(out, problem(0, "error", "depends on %q, which is not a spec under %s/", d, f.root))
			continue
		}
		if d != f.me.ID && f.me.HasWave && dep.HasWave && dep.Wave >= f.me.Wave && !dep.done() {
			out = append(out, problem(0, "warning", "depends on %q (wave %d), which is not in an earlier wave", d, dep.Wave))
		}
	}
	return out
}

// checkCycle finds the shortest depends-on cycle through the spec.
func (f *folder) checkCycle() []plugins.Problem {
	me := f.me.ID
	parent := map[string]string{}
	queue := []string{}
	reached := false
	visit := func(from, to string) {
		if _, ok := f.byID[to]; !ok || reached {
			return
		}
		if to == me {
			parent[me] = from
			reached = true
			return
		}
		if _, seen := parent[to]; !seen {
			parent[to] = from
			queue = append(queue, to)
		}
	}
	for _, d := range f.me.DependsOn {
		visit(me, d)
	}
	for len(queue) > 0 && !reached {
		n := queue[0]
		queue = queue[1:]
		for _, d := range f.byID[n].DependsOn {
			visit(n, d)
		}
	}
	if !reached {
		return nil
	}
	path := []string{me}
	for n := parent[me]; n != me; n = parent[n] {
		path = append(path, n)
	}
	// path is me and then the cycle backwards
	cyc := []string{me}
	for i := len(path) - 1; i >= 1; i-- {
		cyc = append(cyc, path[i])
	}
	cyc = append(cyc, me)
	return []plugins.Problem{problem(0, "error", "depends-on cycle: %s", strings.Join(cyc, " → "))}
}

func (f *folder) checkOwns() []plugins.Problem {
	me := f.me
	if !me.HasWave || me.done() || len(me.Owns) == 0 {
		return nil
	}
	var out []plugins.Problem
	for _, o := range f.byWave[me.Wave] {
		if o.ID == me.ID || o.done() {
			continue
		}
	pair:
		for _, mine := range me.Owns {
			for _, theirs := range o.Owns {
				if Overlap(mine, theirs) {
					out = append(out, problem(0, "error", "owns %q, which overlaps %q owned by %q (wave %d)", mine, theirs, o.ID, me.Wave))
					break pair
				}
			}
		}
	}
	return out
}

var (
	testsHeadRE = regexp.MustCompile(`(?i)^(#{1,6})\s+tests\s*#*\s*$`)
	headRE      = regexp.MustCompile(`^(#{1,6})\s`)
	spanRE      = regexp.MustCompile("`([^`\n]+)`")
	testSuffix  = []string{"_test.go", ".test.ts", ".test.js", "_test.py"}
)

// checkTestFiles warns about test files named in the Tests table that do not exist.
func checkTestFiles(ctx plugins.Context, me spec, src []byte) []plugins.Problem {
	if (me.Status != "in-progress" && !me.done()) || ctx.ReadFile == nil {
		return nil
	}
	var out []plugins.Problem
	level, fence := 0, false
	for i, line := range strings.Split(string(src), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
			continue
		}
		if fence {
			continue
		}
		if m := headRE.FindStringSubmatch(t); m != nil {
			if h := testsHeadRE.FindStringSubmatch(t); h != nil {
				level = len(h[1])
			} else if level > 0 && len(m[1]) <= level {
				level = 0
			}
			continue
		}
		if level == 0 || !strings.HasPrefix(t, "|") {
			continue
		}
		seen := map[string]bool{}
		for _, m := range spanRE.FindAllStringSubmatch(t, -1) {
			p := strings.TrimSpace(m[1])
			if j := strings.Index(p, ":"); j > 0 {
				p = strings.TrimSpace(p[:j])
			}
			if p == "" || seen[p] || !isTestFile(p) {
				continue
			}
			seen[p] = true
			if _, err := ctx.ReadFile("/" + strings.TrimLeft(p, "/")); err != nil {
				out = append(out, problem(i+1, "warning", "test file %q does not exist", p))
			}
		}
	}
	return out
}

func isTestFile(p string) bool {
	for _, s := range testSuffix {
		if strings.HasSuffix(p, s) {
			return true
		}
	}
	return false
}
