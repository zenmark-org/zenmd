// Package menuplanner renders :::menu-planner, the folder's recipes as cards a reader ticks to make a
// menu page. Go draws the cards, so the list shows without a script; assets/planner.js does the
// picking, keeps it in ctx.storage and saves through the action below (engine/recipes WriteMenu).
package menuplanner

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/layouts"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/recipes"
	"github.com/zenmark-org/zenmd/engine/structure"
)

//go:embed assets/planner.js assets/planner.css
var assets embed.FS

const (
	defaultFrom = "recipes"
	menuDir     = "menus"
	maxPayload  = 64 << 10
)

type plugin struct{}

// New returns the menu planner plugin.
func New() plugins.Plugin { return plugin{} }

func (plugin) Manifest() plugins.Manifest {
	return plugins.Manifest{
		ID:          "menu-planner",
		Version:     "0.1.0",
		APIVersion:  plugins.APIVersion,
		Category:    "interactive",
		Description: "Tick recipes and save a menu page with its shopping list",
		Default:     true,
		Blocks:      []string{"menu-planner"},
		Allow: []plugins.AllowRule{
			{Element: "div", Attrs: []string{"data-path", "data-title", "data-course", "data-search", "data-servings", "data-readonly"}},
			{Element: "img", Attrs: []string{"loading"}},
		},
		Help: plugins.Help{
			Summary: "A menu planner shows the recipes of the folder as cards. Tick the ones you want, give each a course or a day, and Save makes a new page in menus/ that links them and has their shopping list. No page is overwritten. In an exported website it gives the page's markdown to copy.",
			Snippets: []plugins.Snippet{
				{Title: "A menu planner", Markdown: ":::menu-planner\n:::\n"},
				{Title: "The recipes of one folder", Markdown: ":::menu-planner{from=recipes/mains}\n:::\n"},
			},
		},
	}
}

var options = map[string]bool{"from": true, "arg": true, "title": true}

type recipe struct {
	path, title, category, image, meta, search string
}

func (plugin) RenderBlock(ctx plugins.Context, b plugins.Block) (string, error) {
	plugins.WarnUnknownOptions(ctx, b.Attrs, options)
	from := defaultFrom
	if v := strings.Trim(b.Attrs["from"], " /"); v != "" {
		from = v
	}
	if !fs.ValidPath(from) || from == "." || strings.ContainsAny(from, `*?\`) {
		return "", fmt.Errorf("from %q must be a folder of this folder, such as recipes", b.Attrs["from"])
	}

	var list []recipe
	var servings []int
	folderTitles := map[string]string{}
	if ctx.Pages != nil && ctx.Workspace != "" {
		global, _ := config.GlobalPath()
		cfg := config.Load(global, ctx.Workspace)
		folder := layouts.FolderFS(ctx.Workspace)
		images := layouts.NewImages(folder)
		for _, p := range ctx.Pages(from + "/**") {
			rel := strings.TrimPrefix(p.Path, from+"/")
			category := path.Dir(rel)
			if category == "." {
				category = ""
			}
			base := strings.ToLower(strings.TrimSuffix(path.Base(p.Path), path.Ext(p.Path)))
			if base == "index" || base == "readme" {
				if base == "index" {
					folderTitles[category] = p.Title
				}
				continue
			}
			if layouts.Resolve(p.Path, p.Frontmatter, cfg.ForPage(p.Frontmatter).Layouts()).Name != "recipe" {
				continue
			}
			if n, ok := recipes.ServingsOf(p.Frontmatter["servings"]); ok {
				servings = append(servings, n)
			}
			list = append(list, card(folder, images, p, category))
		}
	}
	// By folder, the recipes of no folder last.
	slices.SortStableFunc(list, func(a, b recipe) int {
		if (a.category == "") != (b.category == "") {
			if a.category == "" {
				return 1
			}
			return -1
		}
		if c := strings.Compare(a.category, b.category); c != 0 {
			return c
		}
		return strings.Compare(strings.ToLower(a.title), strings.ToLower(b.title))
	})

	var out strings.Builder
	attr := func(k, v string) { out.WriteString(" " + k + `="` + html.EscapeString(v) + `"`) }
	out.WriteString(`<div class="zm-planner"`)
	attr("data-servings", strconv.Itoa(recipes.CommonServings(servings)))
	if ctx.Output != "" || ctx.Workspace == "" {
		attr("data-readonly", "true")
	}
	out.WriteString(`><div class="zm-cols"><div class="zm-picker">`)
	if len(list) == 0 {
		out.WriteString(`<p class="zm-empty">No recipes under ` + html.EscapeString(from) + `/.</p>`)
	}
	for i, r := range list {
		if i == 0 || r.category != list[i-1].category {
			if i > 0 {
				out.WriteString(`</div></div>`)
			}
			out.WriteString(`<div class="zm-group"><div class="zm-cat">` + html.EscapeString(categoryName(r.category, folderTitles)) + `</div><div class="zm-cards">`)
		}
		out.WriteString(`<div class="zm-card"`)
		attr("data-path", r.path)
		attr("data-title", r.title)
		attr("data-course", recipes.CourseFor(path.Base(r.category)))
		attr("data-search", r.search)
		out.WriteString(`>`)
		if r.image != "" {
			out.WriteString(`<img src="` + html.EscapeString(r.image) + `" alt="" loading="lazy">`)
		}
		out.WriteString(`<div class="zm-text"><span class="zm-title">` + html.EscapeString(r.title) + `</span>`)
		if r.meta != "" {
			out.WriteString(` <span class="zm-meta">` + html.EscapeString(r.meta) + `</span>`)
		}
		out.WriteString(`</div></div>`)
	}
	if len(list) > 0 {
		out.WriteString(`</div></div>`)
	}
	out.WriteString(`</div></div></div>`)
	return out.String(), nil
}

// categoryName is the title of the folder's index page, else its name with a capital.
func categoryName(category string, titles map[string]string) string {
	if category == "" {
		return "Other" // the recipes of no folder
	}
	if t := titles[category]; t != "" {
		return t
	}
	name := strings.ReplaceAll(path.Base(category), "-", " ")
	r, n := utf8.DecodeRuneInString(name)
	return string(unicode.ToUpper(r)) + name[n:]
}

// words are the texts of a frontmatter list, or of one value.
func words(v any) (out []string) {
	switch t := v.(type) {
	case []any:
		for _, x := range t {
			if s, ok := x.(string); ok && s != "" {
				out = append(out, s)
			}
		}
	case string:
		if t != "" {
			out = []string{t}
		}
	}
	return out
}

// totalTime is prep plus cook as the recipe layout writes it, "" without either.
func totalTime(fm map[string]any) string {
	n := 0
	for _, k := range []string{"prep", "cook"} {
		if m, ok := structure.ParseDuration(fm[k]); ok && m > 0 {
			n += m
		}
	}
	switch h, m := n/60, n%60; {
	case n <= 0:
		return ""
	case h == 0:
		return fmt.Sprintf("%d min", m)
	case m == 0:
		return fmt.Sprintf("%d h", h)
	default:
		return fmt.Sprintf("%d h %d min", h, m)
	}
}

func card(folder fs.FS, images *layouts.Images, p plugins.PageInfo, category string) recipe {
	diet, tags := words(p.Frontmatter["diet"]), words(p.Frontmatter["tags"])
	var meta []string
	if t := totalTime(p.Frontmatter); t != "" {
		meta = append(meta, t)
	}
	meta = append(meta, diet...)
	search := strings.Join(append(append([]string{p.Title}, tags...), diet...), " ")
	return recipe{p.Path, p.Title, category, picture(folder, images, p), strings.Join(meta, " · "), strings.ToLower(search)}
}

// picture is the URL of the recipe's cover:, else of the picture by its path or its folder's
// (engine/page-images), "" for none.
func picture(folder fs.FS, images *layouts.Images, p plugins.PageInfo) string {
	if cover, ok := p.Frontmatter["cover"].(string); ok && cover != "" {
		u, err := url.Parse(cover)
		if err == nil && strings.EqualFold(u.Scheme, "https") && u.Host != "" {
			return cover
		}
		if file, err := plugins.ResolvePath(p.Path, cover); err == nil && isPicture(file) {
			if info, err := fs.Stat(folder, file); err == nil && info.Mode().IsRegular() {
				return wsURL(file)
			}
		}
	}
	if file, ok := images.For(p.Path); ok {
		return wsURL(file)
	}
	return ""
}

func isPicture(file string) bool {
	switch strings.ToLower(path.Ext(file)) {
	case ".jpeg", ".jpg", ".png", ".gif", ".webp", ".avif", ".svg":
		return true
	}
	return false
}

func wsURL(file string) string {
	parts := strings.Split(file, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return "/_ws/" + strings.Join(parts, "/")
}

type request struct {
	Op       string `json:"op"`
	Title    string `json:"title"`
	Servings int    `json:"servings"`
	Week     bool   `json:"week"`
	Picks    []struct {
		Path   string `json:"path"`
		Course string `json:"course"`
	} `json:"picks"`
}

// Action saves a menu as a new page of menus/: {path}, or {gone: [paths]} with nothing written
// when a picked recipe is no longer there.
func (plugin) Action(ctx plugins.Context, payload []byte) ([]byte, error) {
	if len(payload) > maxPayload {
		return nil, errors.New("the request is too large")
	}
	var req request
	if err := json.Unmarshal(payload, &req); err != nil {
		return nil, errors.New("the request is not valid JSON")
	}
	switch {
	case req.Op != "save":
		return nil, fmt.Errorf("unknown op %q", req.Op)
	case ctx.Workspace == "":
		return nil, errors.New("no folder is open")
	case len(req.Picks) > recipes.MaxPicks:
		return nil, fmt.Errorf("a menu holds at most %d recipes", recipes.MaxPicks)
	}
	m := recipes.Menu{Title: req.Title, Date: time.Now(), Servings: req.Servings, Week: req.Week}
	var gone []string
	for _, p := range req.Picks {
		pick, err := recipes.ReadPick(ctx.Workspace, p.Path, p.Course)
		if err != nil {
			gone = append(gone, p.Path)
			continue
		}
		m.Picks = append(m.Picks, pick)
	}
	if len(gone) == 0 {
		rel, err := recipes.WriteMenu(ctx.Workspace, menuDir, m)
		var lost *recipes.GoneError
		switch {
		case errors.As(err, &lost):
			gone = lost.Paths
		case err != nil:
			return nil, err
		default:
			return json.Marshal(map[string]string{"path": rel})
		}
	}
	return json.Marshal(map[string][]string{"gone": gone})
}

func (plugin) Assets() fs.FS {
	sub, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err)
	}
	return sub
}

func (plugin) Entry() plugins.Assets {
	return plugins.Assets{CSS: []string{"planner.css"}, JS: []string{"planner.js"}}
}
