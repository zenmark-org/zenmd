package readerfiles

import (
	"io"
	"io/fs"
	"log/slog"
	"net/url"
	"path"
	"slices"
	"strings"

	"golang.org/x/net/html"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/dialects"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
	"github.com/zenmark-org/zenmd/engine/workspace"
)

// maxPage is the most of a page that is read for its references.
const maxPage = 8 << 20

// Blocks and inline directives that name files, known without a registry of plugins.
var (
	fileBlocks  = []string{"include", "literalinclude", "lini", "mermaid", "diagram", "bom", "breadboard", "pinout", "openapi", "figure", "image", "steps", "table", "list-table", "csv-table"}
	fileInlines = []string{"download", "doc"}
	// fileAttrs are the options of a block that name a file, besides what plugins.FileRef finds.
	fileAttrs = []string{"src", "file", "path"}
)

type scanner struct {
	fsys     fs.FS
	plugins  *plugins.Registry
	dialects *dialects.Registry
	config   *config.Config
}

func newScanner(fsys fs.FS, opts []Option) *scanner {
	s := &scanner{fsys: fsys}
	for _, o := range opts {
		o(s)
	}
	return s
}

// follow reads the pages, and every page they refer to that exists, and returns the files referred to.
func (s *scanner) follow(pages []string, exists func(string) bool) (refs map[string]bool, capped bool) {
	refs = map[string]bool{}
	read := map[string]bool{}
	queue := slices.Clone(pages)
	for _, p := range queue {
		read[p] = true
	}
	found := newRecorder(s.plugins)
	for len(queue) > 0 {
		page := queue[0]
		queue = queue[1:]
		s.page(found, page, func(p string) {
			if refs[p] {
				return
			}
			if len(refs) >= maxReferences {
				capped = true
				return
			}
			refs[p] = true
			if IsPage(p) && !read[p] && exists(p) {
				read[p] = true
				queue = append(queue, p)
			}
		})
	}
	return refs, capped
}

// page renders one page with a registry that only notes what blocks name, and gives every file of the folder the
// page refers to.
func (s *scanner) page(rec *recorder, page string, add func(string)) {
	f, err := s.fsys.Open(page)
	if err != nil {
		return
	}
	src, err := io.ReadAll(io.LimitReader(f, maxPage))
	f.Close()
	if err != nil {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			slog.Error("readerfiles: panic", "page", page, "panic", r)
		}
	}()

	// local resolves a path written on the page, or from the folder's root, and keeps it when it stays inside.
	local := func(written string, fromRoot bool) {
		from := page
		if fromRoot {
			from = ""
		}
		p, err := plugins.ResolvePath(from, written)
		if err != nil || p == "." || leftOut(p) {
			return
		}
		add(p)
		if path.Ext(p) == "" { // [text](guide) is guide.md
			add(p + ".md")
		}
	}
	// target is a link's destination: an address, percent-encoded, perhaps with a query or a fragment.
	target := func(href string) {
		if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(href, "//") || hasScheme(href) {
			return
		}
		href, _, _ = strings.Cut(href, "#")
		href, _, _ = strings.Cut(href, "?")
		if t, err := url.PathUnescape(href); err == nil {
			href = t
		}
		if href != "" {
			local(href, false)
		}
	}
	// named is a file written in a block's option: a path, which some write encoded as in a link.
	named := func(v string, alsoRoot bool) {
		v = strings.TrimSpace(v)
		if v == "" || hasScheme(v) || strings.HasPrefix(v, "//") {
			return
		}
		written := []string{v}
		if t, err := url.PathUnescape(v); err == nil && t != v {
			written = append(written, t)
		}
		for _, w := range written {
			local(w, false)
			if alsoRoot {
				local(w, true)
			}
		}
	}

	rec.named, rec.target = named, target
	r := render.New(rec.registry, s.config, links(target))
	if s.dialects != nil {
		r = r.WithDialects(s.dialects)
	}
	out, err := r.Render(page, src)
	if err != nil {
		return
	}
	frontmatter(out.Frontmatter, func(v string) { named(v, true) })
	// HTML written in the page keeps its own addresses.
	z := html.NewTokenizer(strings.NewReader(out.HTML))
	for {
		switch z.Next() {
		case html.ErrorToken:
			return
		case html.StartTagToken, html.SelfClosingTagToken:
			for _, a := range z.Token().Attr {
				switch a.Key {
				case "src", "href", "poster", "data":
					target(a.Val)
				case "srcset":
					for _, one := range strings.Split(a.Val, ",") {
						if f := strings.Fields(one); len(f) > 0 {
							target(f[0])
						}
					}
				}
			}
		}
	}
}

// frontmatter gives the values that look like the path of a file, such as cover: images/a.png.
func frontmatter(v any, add func(string)) {
	switch x := v.(type) {
	case string:
		ext := path.Ext(x)
		if len(ext) > 1 && len(ext) <= 10 && !strings.ContainsAny(ext, " \t") && !strings.ContainsAny(x, "\n*") && len(x) < 1024 {
			add(x)
		}
	case []any:
		for _, e := range x {
			frontmatter(e, add)
		}
	case map[string]any:
		for _, e := range x {
			frontmatter(e, add)
		}
	}
}

// hasScheme reports whether s starts with a URL scheme such as "https:".
func hasScheme(s string) bool {
	u, err := url.Parse(s)
	if err == nil {
		return u.Scheme != ""
	}
	i := strings.IndexByte(s, ':')
	return i > 0 && !strings.ContainsAny(s[:i], "/ ")
}

// links is the renderer's resolver: it notes every destination and resolves none.
type links func(href string)

func (l links) ResolveLink(_, href string) workspace.Link {
	l(href)
	return workspace.Link{Kind: "broken"}
}

// recorder is the one plugin of the scan: it owns every block and inline directive that may name a file, notes
// the names and renders containers' content so that what is inside is read too.
type recorder struct {
	registry *plugins.Registry
	blocks   []string
	inlines  []string
	named    func(v string, alsoRoot bool)
	target   func(href string)
}

func newRecorder(reg *plugins.Registry) *recorder {
	r := &recorder{blocks: slices.Clone(fileBlocks), inlines: slices.Clone(fileInlines)}
	if reg != nil {
		for _, p := range reg.Plugins() {
			r.blocks = append(r.blocks, p.Manifest().Blocks...)
			r.inlines = append(r.inlines, p.Manifest().Inlines...)
		}
	}
	slices.Sort(r.blocks)
	slices.Sort(r.inlines)
	r.blocks, r.inlines = slices.Compact(r.blocks), slices.Compact(r.inlines)
	r.registry = plugins.NewRegistry()
	if err := r.registry.Register(r); err != nil {
		slog.Error("readerfiles: the scan has no blocks", "err", err)
	}
	return r
}

// Manifest is the recorder's (plugins.Plugin).
func (r *recorder) Manifest() plugins.Manifest {
	return plugins.Manifest{ID: "readerfiles", Version: "1.0.0", APIVersion: plugins.APIVersion, Default: true,
		Blocks: r.blocks, Inlines: r.inlines}
}

// RenderBlock notes the files a block names (plugins.BlockHook).
func (r *recorder) RenderBlock(ctx plugins.Context, b plugins.Block) (string, error) {
	// include reads a file next to the page, else from the folder's root.
	root := b.Name == "include" || b.Name == "literalinclude" || b.Name == "csv-table"
	if p, _, ok := plugins.FileRef(b); ok {
		r.named(p, root)
	}
	for _, k := range fileAttrs {
		r.named(b.Attrs[k], root)
	}
	if !b.Fenced && b.Body != "" && ctx.Markdown != nil {
		out, err := ctx.Markdown(b.Body)
		return out, err
	}
	return "", nil
}

// RenderInline notes the file of :download[path] and :doc[title <path>] (plugins.InlineHook).
func (r *recorder) RenderInline(_ plugins.Context, i plugins.Inline) (string, error) {
	if i.Name == "download" || i.Name == "doc" {
		t := strings.TrimSpace(i.Text)
		if open := strings.LastIndexByte(t, '<'); open >= 0 && strings.HasSuffix(t, ">") {
			t = t[open+1 : len(t)-1]
		}
		r.target(t)
	}
	return "", nil
}
