// Package specs is the working part of the spec book. :::spec-board shows
// every spec of a folder (pages at <root>/**/spec.md) by status or by wave,
// read from their frontmatter, and the page checks catch what breaks parallel
// work: an owns overlap inside a wave, a missing, late or circular
// dependency, and test files a spec promises that do not exist.
//
// The board is plain HTML and CSS: no script. specs.css also defines the one
// status badge, .zen-status and .zen-status-<state>, which the spec layout
// uses. See specs/plugins/specs/spec.md.
package specs

import (
	"embed"
	"fmt"
	"io/fs"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

//go:embed assets/specs.css
var assets embed.FS

type plugin struct{}

// New returns the specs plugin. It implements BlockHook, PageCheckHook and
// AssetProvider.
func New() plugins.Plugin { return plugin{} }

func errNotOwned(name string) error { return fmt.Errorf("specs does not own %q", name) }

func (plugin) Manifest() plugins.Manifest {
	return plugins.Manifest{
		ID:          "specs",
		Version:     "0.1.0",
		APIVersion:  plugins.APIVersion,
		Category:    "links",
		Description: "A board of the folder's specs by status or wave, and checks for overlapping work",
		Default:     true,
		Blocks:      []string{"spec-board"},
		Config: map[string]plugins.Option{
			"root": {Type: "string", Default: defaultRoot, Description: "Folder whose spec.md pages are the specs"},
		},
		Help: plugins.Help{
			Summary: "spec-board lists the specs of the folder (pages at specs/**/spec.md, or the folder in the root option) from their frontmatter. by=status shows a column for each status, by=wave a table for each wave. It is plain HTML, so it works in exported sites and in print. On spec pages it also checks, for Problems and zenmd check: unknown, late and circular dependencies, owns entries that overlap within a wave, and test files that do not exist.",
			Snippets: []plugins.Snippet{
				{Title: "Specs by status", Markdown: ":::spec-board\n:::\n"},
				{Title: "Specs by wave", Markdown: ":::spec-board{by=wave}\n:::\n"},
			},
		},
	}
}

func (plugin) Assets() fs.FS {
	sub, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err)
	}
	return sub
}

func (plugin) Entry() plugins.Assets { return plugins.Assets{CSS: []string{"specs.css"}} }

// CheckPage runs the spec checks on a spec page; any other page has none.
func (plugin) CheckPage(ctx plugins.Context, fm map[string]any, src []byte) []plugins.Problem {
	rootOpt, _ := ctx.Config["root"].(string)
	root, _ := cleanRoot(rootOpt)
	if _, ok := idOf(root, ctx.Path); !ok {
		return nil
	}
	title := ""
	var list []spec
	if ctx.Pages != nil {
		pages := ctx.Pages(root + "/**/spec.md")
		for _, p := range pages {
			if p.Path == ctx.Path {
				title = p.Title
			}
		}
		list = specsFromPages(root, pages)
	}
	me := parseSpec(ctx.Path, root, title, fm)
	f := newFolder(root, me, list)
	var out []plugins.Problem
	out = append(out, checkBad(me)...)
	out = append(out, f.checkDeps()...)
	out = append(out, f.checkCycle()...)
	out = append(out, f.checkOwns()...)
	out = append(out, checkTestFiles(ctx, me, src)...)
	return out
}
