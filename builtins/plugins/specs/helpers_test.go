package specs

import (
	"fmt"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

func pg(path, title string, fm map[string]any) plugins.PageInfo {
	return plugins.PageInfo{Path: path, Title: title, Frontmatter: fm}
}

// fake is a Context with a fake Pages and ReadFile, and the warnings it collected.
type fake struct {
	ctx   plugins.Context
	warns *[]string
}

func newCtx(path string, pages []plugins.PageInfo, files map[string]string) fake {
	var warns []string
	ctx := plugins.Context{
		Path:   path,
		Config: map[string]any{},
		Pages: func(glob string) []plugins.PageInfo {
			var out []plugins.PageInfo
			for _, p := range pages {
				if plugins.MatchGlob(glob, p.Path) {
					out = append(out, p)
				}
			}
			return out
		},
		ReadFile: func(p string) ([]byte, error) {
			p = strings.TrimPrefix(p, "/")
			if s, ok := files[p]; ok {
				return []byte(s), nil
			}
			return nil, fmt.Errorf("no such file: %s", p)
		},
		Warn: func(m string) { warns = append(warns, m) },
	}
	return fake{ctx, &warns}
}

func sp(id, status string, wave int, extra map[string]any) plugins.PageInfo {
	fm := map[string]any{"status": status, "wave": wave}
	for k, v := range extra {
		fm[k] = v
	}
	return pg("specs/"+id+"/spec.md", "Title of "+id, fm)
}

func block(t *testing.T, f fake, attrs map[string]string) string {
	t.Helper()
	out, err := New().(plugins.BlockHook).RenderBlock(f.ctx, plugins.Block{Name: "spec-board", Attrs: attrs})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func check(t *testing.T, f fake, fm map[string]any, src string) []plugins.Problem {
	t.Helper()
	return New().(plugins.PageCheckHook).CheckPage(f.ctx, fm, []byte(src))
}

func has(ps []plugins.Problem, sev, sub string) bool {
	for _, p := range ps {
		if p.Severity == sev && strings.Contains(p.Message, sub) {
			return true
		}
	}
	return false
}

// checkSpec checks the page of the spec with this id, giving its own frontmatter.
func checkSpec(t *testing.T, pages []plugins.PageInfo, files map[string]string, id, src string) []plugins.Problem {
	t.Helper()
	path := "specs/" + id + "/spec.md"
	var fm map[string]any
	for _, p := range pages {
		if p.Path == path {
			fm = p.Frontmatter
		}
	}
	return check(t, newCtx(path, pages, files), fm, src)
}
