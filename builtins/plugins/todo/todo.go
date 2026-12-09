// Package todo is the todo block: a quiet marked box for a gap in a page, in
// the zen form (```todo and :::todo) and the MyST form (```{todo} and
// :::{todo}). The reader shows it; an exported site or print leaves it out
// unless the export includes drafts. Its page check lists every todo of the
// page as a suggestion, so Problems and zenmd check find them all.
package todo

import (
	"embed"
	"fmt"
	"html"
	"io/fs"
	"strings"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

//go:embed assets/todo.css
var assets embed.FS

type plugin struct{}

// New returns the todo plugin. It implements BlockHook, PageCheckHook and
// AssetProvider.
func New() plugins.Plugin { return plugin{} }

func (plugin) Manifest() plugins.Manifest {
	return plugins.Manifest{
		ID:          "todo",
		Version:     "0.1.0",
		APIVersion:  plugins.APIVersion,
		Category:    "text",
		Description: "Marks a gap in a page; Problems and zenmd check list every one",
		Default:     true,
		Blocks:      []string{"todo"},
		Help: plugins.Help{
			Summary: "A todo block marks something still to write. The reader shows it as a quiet box with a dashed edge. An exported site or PDF leaves it out unless the export includes drafts. Problems and zenmd check list every todo of the folder as a suggestion, with its first line. The MyST form {todo} works too.",
			Snippets: []plugins.Snippet{
				{Title: "Todo block", Markdown: ":::todo\nExplain how the cache is cleared.\n:::\n"},
				{Title: "Todo in a fence", Markdown: "```todo\nAdd a diagram of the request flow.\n```\n"},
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

func (plugin) Entry() plugins.Assets { return plugins.Assets{CSS: []string{"todo.css"}} }

func (plugin) RenderBlock(ctx plugins.Context, b plugins.Block) (string, error) {
	if b.Name != "todo" {
		return "", fmt.Errorf("todo does not own %q", b.Name)
	}
	// Left out of an export, unless it includes drafts.
	if ctx.Output != "" && ctx.Export["drafts"] != "true" {
		return "", nil
	}
	body := strings.TrimSpace(b.Body)
	var inner string
	if body != "" {
		if ctx.Markdown != nil {
			h, err := ctx.Markdown(body)
			if err != nil {
				return "", err
			}
			inner = h
		} else {
			inner = "<p>" + html.EscapeString(body) + "</p>"
		}
	}
	return `<div class="zen-block zen-todo"><div class="zen-block-body"><span class="zen-todo-label">Todo</span>` + inner + `</div></div>`, nil
}
