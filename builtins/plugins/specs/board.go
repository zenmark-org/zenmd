package specs

import (
	"html"
	"html/template"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

type boardData struct {
	Cols  []col
	Waves []waveSec
}

type col struct {
	Class, Name string
	Count       int
	Cards       []card
}

type card struct {
	Link        template.HTML
	ID          string
	WaveText    string
	Target      string
	StatusClass string
	StatusName  string
	DependsOn   string
}

type waveSec struct {
	Name  string
	Count int
	Rows  []card
}

var anchorRE = regexp.MustCompile(`(?s)<a\b.*?</a>`)

// relPath is the path to `to` from the folder of the page `from`.
func relPath(from, to string) string {
	f := strings.Split(from, "/")
	f = f[:len(f)-1]
	t := strings.Split(to, "/")
	i := 0
	for i < len(f) && i < len(t)-1 && f[i] == t[i] {
		i++
	}
	parts := make([]string, 0, len(f)-i+len(t)-i)
	for j := i; j < len(f); j++ {
		parts = append(parts, "..")
	}
	return strings.Join(append(parts, t[i:]...), "/")
}

func escapeMD(s string) string {
	var sb strings.Builder
	for _, r := range s {
		switch {
		case r == '\n' || r == '\r':
			sb.WriteByte(' ')
		case r < 128 && strings.ContainsRune("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", r):
			sb.WriteByte('\\')
			sb.WriteRune(r)
		default:
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// link is a link to the spec's page, made by the page's own pipeline when it
// has one (so it works as every page link does) and by hand otherwise. The
// destination is always a workspace path made here, never from frontmatter.
func link(ctx plugins.Context, s spec) template.HTML {
	dest := relPath(ctx.Path, s.Path)
	title := s.Title
	if title == "" {
		title = s.ID
	}
	if ctx.Markdown != nil && !strings.ContainsAny(dest, "<>\n\r\\&") {
		if out, err := ctx.Markdown("[" + escapeMD(title) + "](<" + dest + ">)"); err == nil {
			if a := anchorRE.FindString(out); a != "" {
				return template.HTML(a)
			}
		}
	}
	segs := strings.Split(dest, "/")
	for i, g := range segs {
		if g != ".." {
			segs[i] = url.PathEscape(g)
		}
	}
	return template.HTML(`<a href="` + html.EscapeString(strings.Join(segs, "/")) + `">` + html.EscapeString(title) + `</a>`)
}

func toCard(ctx plugins.Context, s spec) card {
	c := card{Link: link(ctx, s), ID: s.ID, Target: s.Target, StatusClass: s.statusClass(), DependsOn: strings.Join(s.DependsOn, ", ")}
	c.StatusName = statusNames[c.StatusClass]
	if !s.known() {
		c.StatusName = s.Status
	}
	if s.HasWave {
		c.WaveText = "wave " + strconv.Itoa(s.Wave)
	}
	return c
}

var boardTmpl = template.Must(template.New("board").Parse(`
{{- define "status" -}}
<div class="zen-spec-board zen-spec-board-status"><div class="zen-spec-cols">
{{- range .Cols}}
<section class="zen-spec-col zen-spec-col-{{.Class}}"><h3 class="zen-spec-col-head"><span class="zen-status zen-status-{{.Class}}">{{.Name}}</span> <span class="zen-spec-count">{{.Count}}</span></h3>
{{- if .Cards}}<ul class="zen-spec-cards">
{{- range .Cards}}<li class="zen-block zen-spec-card">{{.Link}}<div class="zen-spec-meta"><code>{{.ID}}</code>{{if .WaveText}} · {{.WaveText}}{{end}}{{if .Target}} · {{.Target}}{{end}}</div></li>{{end -}}
</ul>{{else}}<p class="zen-spec-none">None</p>{{end}}</section>
{{- end}}
</div></div>
{{- end -}}
{{- define "wave" -}}
<div class="zen-spec-board zen-spec-board-wave">
{{- range .Waves}}
<section class="zen-spec-wave"><h3 class="zen-spec-wave-head">{{.Name}} <span class="zen-spec-count">{{.Count}}</span></h3>
<div class="zen-spec-table"><table><thead><tr><th>Spec</th><th>Status</th><th>Depends on</th><th>Target</th></tr></thead><tbody>
{{- range .Rows}}<tr><td>{{.Link}}</td><td><span class="zen-status zen-status-{{.StatusClass}}">{{.StatusName}}</span></td><td>{{.DependsOn}}</td><td>{{.Target}}</td></tr>{{end -}}
</tbody></table></div></section>
{{- end}}
</div>
{{- end -}}
`))

var emptyTmpl = template.Must(template.New("empty").Parse(`<div class="zen-spec-board"><p class="zen-spec-empty">No specs under <code>{{.}}/</code></p></div>`))

// RenderBlock draws :::spec-board.
func (plugin) RenderBlock(ctx plugins.Context, b plugins.Block) (string, error) {
	if b.Name != "spec-board" {
		return "", errNotOwned(b.Name)
	}
	warn := func(m string) {
		if ctx.Warn != nil {
			ctx.Warn(m)
		}
	}
	by := strings.TrimSpace(b.Attrs["by"])
	switch by {
	case "", "status":
		by = "status"
	case "wave":
	default:
		warn(`by="` + by + `" is not supported (use status or wave); showing by status`)
		by = "status"
	}
	rootOpt, _ := ctx.Config["root"].(string)
	if r := b.Attrs["root"]; strings.TrimSpace(r) != "" {
		rootOpt = r
	}
	root, ok := cleanRoot(rootOpt)
	if !ok {
		warn("root is not a plain folder path; using " + defaultRoot)
	}
	var list []spec
	if ctx.Pages != nil {
		list = specsFromPages(root, ctx.Pages(root+"/**/spec.md"))
	}
	if len(list) == 0 {
		return execute(emptyTmpl, root)
	}
	sortSpecs(list)
	if by == "wave" {
		return execute(boardTmpl.Lookup("wave"), boardData{Waves: waves(ctx, list)})
	}
	return execute(boardTmpl.Lookup("status"), boardData{Cols: columns(ctx, list, warn)})
}

func columns(ctx plugins.Context, list []spec, warn func(string)) []col {
	cols := make([]col, 0, 5)
	idx := map[string]int{}
	for _, st := range statuses {
		idx[st] = len(cols)
		cols = append(cols, col{Class: st, Name: statusNames[st]})
	}
	other := col{Class: "other", Name: statusNames["other"]}
	for _, s := range list {
		c := toCard(ctx, s)
		if s.known() {
			k := &cols[idx[s.Status]]
			k.Cards = append(k.Cards, c)
			continue
		}
		warn("spec " + strconv.Quote(s.ID) + " has an unknown status " + strconv.Quote(s.Status))
		other.Cards = append(other.Cards, c)
	}
	if len(other.Cards) > 0 {
		cols = append(cols, other)
	}
	for i := range cols {
		cols[i].Count = len(cols[i].Cards)
	}
	return cols
}

func waves(ctx plugins.Context, list []spec) []waveSec {
	var out []waveSec
	for _, s := range list { // sorted: waves ascending, no wave last
		name := "No wave"
		if s.HasWave {
			name = "Wave " + strconv.Itoa(s.Wave)
		}
		if len(out) == 0 || out[len(out)-1].Name != name {
			out = append(out, waveSec{Name: name})
		}
		w := &out[len(out)-1]
		w.Rows = append(w.Rows, toCard(ctx, s))
		w.Count++
	}
	return out
}

func execute(t *template.Template, data any) (string, error) {
	var sb strings.Builder
	if err := t.Execute(&sb, data); err != nil {
		return "", err
	}
	return sb.String(), nil
}
