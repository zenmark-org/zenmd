package render

import (
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/workspace"
)

// fakeLinks knows the files in `have`; anything else is broken.
type fakeLinks map[string]string // href -> kind

func (f fakeLinks) ResolveLink(from, href string) workspace.Link {
	if k, ok := f[href]; ok {
		return workspace.Link{Path: href, Kind: workspace.LinkKind(k)}
	}
	if strings.HasPrefix(href, "https://") || strings.HasPrefix(href, "javascript:") {
		return workspace.Link{Path: href, Kind: workspace.LinkKind("external")}
	}
	return workspace.Link{Path: href, Kind: workspace.LinkKind("broken")}
}

func brokenWarnings(t *testing.T, r *Renderer, src string) []string {
	t.Helper()
	p, err := r.Render("index.md", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, w := range p.Warnings {
		if strings.Contains(w, "broken ") {
			out = append(out, w)
		}
	}
	return out
}

func TestBrokenLinksWarned(t *testing.T) {
	r := New(nil, nil, fakeLinks{"ok.md": "internal", "pic.png": "asset"})
	src := "# T\n\n[gone](missing.md) and ![x](nope.png)\n\n[fine](ok.md) ![p](pic.png) [web](https://example.com) [anchor](#t)\n\n`[code](c.md)`\n\n```\n[block](b.md)\n```\n\n[again](other.md)\n"
	got := brokenWarnings(t, r, src)
	want := []string{
		"broken link: missing.md is not in this folder (line 3)",
		"broken image: nope.png is not in this folder (line 3)",
		"broken link: other.md is not in this folder (line 13)",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestBrokenLinksLineAfterFrontmatter(t *testing.T) {
	r := New(nil, nil, fakeLinks{})
	got := brokenWarnings(t, r, "---\ntitle: x\n---\n# T\n\n[gone](missing.md)\n")
	if len(got) != 1 || !strings.HasSuffix(got[0], "(line 6)") {
		t.Errorf("got %q", got)
	}
}

func TestBrokenLinksNotWithoutWorkspace(t *testing.T) {
	r := New(nil, nil, nil) // no folder to check against
	if got := brokenWarnings(t, r, "# T\n\n[gone](missing.md)\n"); len(got) != 0 {
		t.Errorf("got %q", got)
	}
}

func TestBrokenLinksUnsafeExternalNotWarned(t *testing.T) {
	r := New(nil, nil, fakeLinks{})
	if got := brokenWarnings(t, r, "# T\n\n[x](javascript:alert(1))\n"); len(got) != 0 {
		t.Errorf("got %q", got)
	}
}

func TestBrokenLinksConfigOff(t *testing.T) {
	dir := t.TempDir()
	if err := writeFile(dir+"/"+config.WorkspaceFile, "check:\n  links: false\n"); err != nil {
		t.Fatal(err)
	}
	cfg := config.Load("", dir)
	r := New(nil, cfg, fakeLinks{})
	if got := brokenWarnings(t, r, "# T\n\n[gone](missing.md)\n"); len(got) != 0 {
		t.Errorf("check.links: false must turn it off, got %q", got)
	}
}

// A replacement (inline roles, containers) changes the length of the body the parser
// sees: that must never move the line off the file or panic.
func growRenderers(t *testing.T) map[string]*Renderer {
	o := owner{xm("own", []string{"card"}, []string{"kbd"}, nil)}
	return map[string]*Renderer{
		"plain": New(newReg(t, o), nil, fakeLinks{}),
		"myst":  New(newReg(t, o), folderCfg(t, mystOn), fakeLinks{}).WithDialects(mystReg(t)),
	}
}

func TestBrokenLinksSurviveBodyGrowth(t *testing.T) {
	src := "[gone](missing.md) " + strings.Repeat(":kbd[A] {sub}`x` ", 200) + "\n"
	for name, r := range growRenderers(t) {
		got := brokenWarnings(t, r, src)
		if len(got) != 1 || !strings.HasSuffix(got[0], "(line 1)") {
			t.Errorf("%s: got %q", name, got)
		}
	}
}

func TestBrokenLinksAfterContainerAndRoles(t *testing.T) {
	src := "# T\n\n:::card\nline\nline\nline\n:::\n\n:kbd[A] and :kbd[B] " + strings.Repeat(":kbd[C] ", 50) + "\n\n[gone](missing.md)\n"
	for name, r := range growRenderers(t) {
		got := brokenWarnings(t, r, src)
		if len(got) != 1 || !strings.HasSuffix(got[0], "(line 11)") {
			t.Errorf("%s: got %q", name, got)
		}
	}
}
