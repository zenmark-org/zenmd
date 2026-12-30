// Package bom renders :::bom, a hardware project's parts list (engine/parts)
// as a table by group with totals and as picture cards. Go draws both views, so
// the list reads without a script; assets/bom.js adds the Table | Cards switch.
// CheckPage reports what is wrong in the parts file of a page's blocks.
package bom

import (
	"embed"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"slices"
	"strings"

	"github.com/zenmark-org/zenmd/engine/parts"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

//go:embed assets/bom.js assets/bom.css
var assets embed.FS

const (
	defaultSrc    = "hardware/parts.yml"
	defaultImages = "assets/images/parts"
	defaultPages  = "docs/wiki/parts"
	// switchable marks a block with the switch, and so one that needs the script.
	switchable = "zb-switchable"
)

type plugin struct{}

// New returns the parts list plugin.
func New() plugins.Plugin { return plugin{} }

func (plugin) Manifest() plugins.Manifest {
	both := []string{"data-part", "data-refs"}
	return plugins.Manifest{
		ID:          "bom",
		Version:     "0.1.0",
		APIVersion:  plugins.APIVersion,
		Category:    "figures",
		Description: "A hardware project's parts list as a table with totals or as picture cards",
		Default:     false,
		Blocks:      []string{"bom"},
		Config: map[string]plugins.Option{
			"src":    {Type: "string", Default: defaultSrc, Description: "The parts file, from the folder's root (.yml, .yaml or .csv)"},
			"images": {Type: "string", Default: defaultImages, Description: "Folder of the parts' pictures, named <id>.png, .jpg, .webp or .svg"},
			"pages":  {Type: "string", Default: defaultPages, Description: "Folder of the parts' pages, named <id>.md"},
		},
		Allow: []plugins.AllowRule{
			{Element: "div", Attrs: both},
			{Element: "tr", Attrs: both},
			{Element: "a", Attrs: both},
			{Element: "img", Attrs: []string{"loading"}},
			{Element: "input", Attrs: []string{"aria-label"}},
		},
		Help: plugins.Help{
			Summary: "bom shows the parts list of a hardware project from hardware/parts.yml (or the file in src, YAML or CSV): a table by group with totals, or picture cards, with a switch between the two. A part has id and name, and optionally refs, qty, value, group, status (needed, ordered, have), cost, supplier, url, used, image and page. view=cards starts with the cards, switch=false hides the switch, group= and status= show only some parts. Problems in the file are reported in Problems and by zenmd check.",
			Snippets: []plugins.Snippet{
				{Title: "The parts list", Markdown: ":::bom\n:::\n"},
				{Title: "Cards of what is still needed", Markdown: ":::bom{src=/hardware/parts.yml view=cards status=needed}\n:::\n"},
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

func (plugin) Entry() plugins.Assets {
	return plugins.Assets{CSS: []string{"bom.css"}, JS: []string{"bom.js"}}
}

// ScriptFree reports a block without the switch.
func (plugin) ScriptFree(out string) bool { return !strings.Contains(out, switchable) }

var options = map[string]bool{"src": true, "view": true, "images": true, "pages": true, "group": true, "status": true, "switch": true}

// setting is the block's attribute, else the plugin option, else def. root says
// the value did not come from the block: it is then from the folder's root.
func setting(ctx plugins.Context, attrs map[string]string, key, def string) (value string, root bool) {
	if v := strings.TrimSpace(attrs[key]); v != "" {
		return v, false
	}
	if v, _ := ctx.Config[key].(string); strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v), true
	}
	return def, true
}

// source is a parts file as a block names it.
type source struct {
	rel      string // folder-relative
	list     parts.List
	problems []parts.Problem
	missing  bool // there is no such file
}

// load reads the parts file of a block with these attributes.
func load(ctx plugins.Context, attrs map[string]string) (source, error) {
	written, root := setting(ctx, attrs, "src", defaultSrc)
	if root {
		written = "/" + strings.TrimLeft(written, "/")
	}
	if ctx.ReadFile == nil {
		return source{}, errors.New("a parts list needs an open folder")
	}
	rel, err := plugins.ResolvePath(ctx.Path, written)
	switch {
	case errors.Is(err, plugins.ErrOutside):
		return source{}, fmt.Errorf("%s is outside the folder", written)
	case err != nil:
		return source{}, errors.New("the path of the parts file is not valid")
	case !hasExt(rel, ".yml", ".yaml", ".csv"):
		return source{}, fmt.Errorf("%s: a parts file is .yml, .yaml or .csv", written)
	}
	src := source{rel: rel}
	data, err := ctx.ReadFile(written)
	if err != nil {
		if src.missing = absent(ctx.Workspace, rel); src.missing {
			return src, nil
		}
		return src, err
	}
	src.list, src.problems = parts.Parse(rel, data)
	return src, nil
}

func (plugin) RenderBlock(ctx plugins.Context, b plugins.Block) (string, error) {
	plugins.WarnUnknownOptions(ctx, b.Attrs, options)
	warn := func(format string, args ...any) {
		if ctx.Warn != nil {
			ctx.Warn(fmt.Sprintf(format, args...))
		}
	}
	view := "table"
	switch v := b.Attrs["view"]; v {
	case "cards", "table":
		view = v
	case "":
	default:
		warn("view %q is not table or cards", v)
	}
	var status []parts.Status
	for _, s := range strings.Split(b.Attrs["status"], ",") {
		st := parts.Status(strings.ToLower(strings.TrimSpace(s)))
		switch {
		case st.Known():
			status = append(status, st)
		case st != "":
			warn("status %q is not needed, ordered or have", st)
		}
	}
	src, err := load(ctx, b.Attrs)
	if err != nil {
		return "", err
	}
	if len(src.list.Parts) == 0 {
		// A file that cannot be read says why; an empty or missing one is not an error.
		if len(src.problems) > 0 && src.problems[0].Severity == "error" {
			return "", fmt.Errorf("%s: %s", src.rel, src.problems[0].Message)
		}
		return empty("No parts yet. Add them to " + src.rel + "."), nil
	}
	list := src.list.Filter(strings.TrimSpace(b.Attrs["group"]), status)
	// A status filter of unknown words only shows nothing rather than everything.
	if len(list.Parts) == 0 || (strings.TrimSpace(b.Attrs["status"]) != "" && len(status) == 0) {
		return empty("No parts match."), nil
	}

	r := newRenderer(ctx, b.Attrs, src.rel, list)
	var out strings.Builder
	class := "zb zb-view-" + view
	both := b.Attrs["switch"] != "false"
	if both {
		class += " " + switchable
	}
	out.WriteString(`<div class="` + class + `">`)
	if both || view == "table" {
		r.table(&out)
	}
	if both || view == "cards" {
		r.cards(&out)
	}
	out.WriteString(`</div>`)
	return out.String(), nil
}

func empty(text string) string {
	return `<div class="zb"><div class="zb-empty">` + html.EscapeString(text) + `</div></div>`
}

func hasExt(p string, exts ...string) bool {
	i := strings.LastIndexByte(p, '.')
	return i >= 0 && slices.Contains(exts, strings.ToLower(p[i:]))
}
