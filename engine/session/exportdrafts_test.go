package session

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

// draftsProbe draws the drafts export option it was given, so a test can see what plugins learn.
type draftsProbe struct{}

func (draftsProbe) Manifest() plugins.Manifest {
	return plugins.Manifest{ID: "probe", Version: "0.1.0", APIVersion: plugins.APIVersion, Default: true, Blocks: []string{"probe"}}
}

func (draftsProbe) RenderBlock(ctx plugins.Context, _ plugins.Block) (string, error) {
	return "<p>output=" + ctx.Output + " drafts=" + ctx.Export["drafts"] + "</p>", nil
}

func probeRegistry(t *testing.T) *plugins.Registry {
	t.Helper()
	r := plugins.NewRegistry()
	if err := r.Register(draftsProbe{}); err != nil {
		t.Fatal(err)
	}
	return r
}

// Plugins learn whether an export includes drafts (Context.Export["drafts"]), for a site and for print, so a
// block such as todo can leave itself out of an export unless drafts are on (#40).
func TestExportTellsPluginsAboutDrafts(t *testing.T) {
	dir := tree(t, map[string]string{"README.md": "# Home\n\n:::probe\n:::\n"})
	cfg := t.TempDir()
	for _, c := range []struct {
		drafts bool
		want   string
	}{{false, "drafts=false"}, {true, "drafts=true"}} {
		r := runBuild(t, dir, cfg, SiteOptions{Drafts: c.drafts, Out: filepath.Join(t.TempDir(), "out")}, func(e *SiteEnv) { e.Registry = probeRegistry(t) })
		if r.err != nil {
			t.Fatal(r.err)
		}
		if home := r.read(t, "README.html"); !strings.Contains(home, "output=site "+c.want) {
			t.Errorf("site, drafts %v: want %q in\n%s", c.drafts, c.want, home)
		}
	}

	app := New(Options{GlobalPath: filepath.Join(cfg, "config.yml"), Registry: probeRegistry(t)})
	defer app.Close()
	if err := app.Open(dir); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		drafts bool
		want   string
	}{{false, "drafts=false"}, {true, "drafts=true"}} {
		doc, err := app.PrintDocument(PrintOptions{Drafts: c.drafts})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(doc, "output=print "+c.want) {
			t.Errorf("print, drafts %v: want %q", c.drafts, c.want)
		}
	}
	// The reading view is no export: no output, no export options.
	if p, err := app.Page("README.md"); err != nil || !strings.Contains(p.HTML, "output= drafts=</p>") {
		t.Errorf("reading view: %v %s", err, p.HTML)
	}
}
