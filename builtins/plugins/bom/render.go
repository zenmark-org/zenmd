package bom

import (
	"html"
	"net/url"
	"strconv"
	"strings"

	"github.com/zenmark-org/zenmd/engine/parts"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

// row is a part with what was found for it, the texts not yet escaped.
type row struct {
	parts.Part
	picture string // URL, "" for none
	link    string // the opening <a> tag to its page, "" for none
}

type renderer struct {
	ctx  plugins.Context
	list parts.List
	rows []row
}

func newRenderer(ctx plugins.Context, attrs map[string]string, partsFile string, list parts.List) *renderer {
	r := &renderer{ctx: ctx, list: list}
	f := newFinder(ctx, attrs, partsFile)
	links := map[string]string{}
	for _, p := range list.Parts {
		out := row{Part: p}
		if rel, _ := f.picture(p); rel != "" {
			segs := strings.Split(rel, "/")
			for i, s := range segs {
				segs[i] = url.PathEscape(s)
			}
			out.picture = "/_ws/" + strings.Join(segs, "/")
		}
		if rel, _ := f.page(p); rel != "" {
			if links[rel] == "" {
				links[rel] = openLink(ctx, relative(ctx.Path, rel))
			}
			out.link = links[rel]
		}
		r.rows = append(r.rows, out)
	}
	return r
}

// openLink is the opening tag of a link to dest, made by the page's own
// pipeline when it has one, so it works as every page link does.
func openLink(ctx plugins.Context, dest string) string {
	if ctx.Markdown != nil && !strings.ContainsAny(dest, "<>\n\r\\") {
		if out, err := ctx.Markdown("[x](<" + dest + ">)"); err == nil {
			if a := anchorRE.FindString(out); a != "" {
				return a
			}
		}
	}
	return `<a href="` + html.EscapeString(dest) + `">`
}

var esc = html.EscapeString

// data are the attributes by which a drawing can point at a part.
func data(p parts.Part) string {
	return ` data-part="` + esc(p.ID) + `" data-refs="` + esc(strings.Join(p.Refs, " ")) + `"`
}

func span(out *strings.Builder, class, text string) {
	if text != "" {
		out.WriteString(`<span class="` + class + `">` + esc(text) + `</span>`)
	}
}

func number(n int, one string) string {
	if n != 1 {
		one += "s"
	}
	return strconv.Itoa(n) + " " + one
}

func (r *renderer) summary(t parts.Totals) string {
	s := number(t.Parts, "part") + " · " + strconv.Itoa(t.Have) + " in hand"
	if t.HasCost {
		s += " · " + parts.Money(r.list.Currency, t.Cost)
	}
	return esc(s)
}

func (r *renderer) group(g string) (out []row) {
	for _, p := range r.rows {
		if p.Group == g {
			out = append(out, p)
		}
	}
	return out
}

func (r *renderer) table(out *strings.Builder) {
	costs := r.list.Totals().HasCost
	out.WriteString(`<div class="zb-table">`)
	for _, g := range r.list.Groups {
		out.WriteString(`<div class="zen-block zb-group"><div class="zen-block-body"><div class="zt-scroll"><table><caption>` + esc(g) + `</caption><thead><tr>`)
		for _, h := range []string{"Status", "Part", "Refs", "Qty", "Cost", "Used for"} {
			if h != "Cost" || costs {
				out.WriteString(`<th scope="col">` + h + `</th>`)
			}
		}
		out.WriteString(`</tr></thead><tbody>`)
		for _, p := range r.group(g) {
			out.WriteString(`<tr` + data(p.Part) + `><td><input type="checkbox" class="zen-tick" disabled="" aria-label="` + string(p.Status) + `"`)
			if p.Status == parts.Have {
				out.WriteString(` checked=""`)
			}
			out.WriteString(`>`)
			if p.Status == parts.Ordered {
				out.WriteString(` <span class="zb-ordered">ordered</span>`)
			}
			out.WriteString(`</td><td>`)
			if p.link != "" {
				out.WriteString(p.link + esc(p.Name) + `</a>`)
			} else {
				out.WriteString(esc(p.Name))
			}
			span(out, "zb-value", p.Value)
			r.supplier(out, p.Part)
			out.WriteString(`</td><td>` + esc(strings.Join(p.Refs, " ")) + `</td><td>` + strconv.Itoa(p.Qty) + `</td>`)
			if costs {
				cost := ""
				if p.HasCost {
					cost = parts.Money(r.list.Currency, p.Cost)
				}
				out.WriteString(`<td>` + esc(cost) + `</td>`)
			}
			out.WriteString(`<td>` + esc(p.Used) + `</td></tr>`)
		}
		out.WriteString(`</tbody></table></div></div><div class="zen-block-bar zb-totals">` + r.summary(r.list.GroupTotals(g)) + `</div></div>`)
	}
	out.WriteString(`<div class="zb-total">Total: ` + r.summary(r.list.Totals()) + `</div></div>`)
}

// supplier is where a part comes from: a link for an http or https url, any
// other url as plain text.
func (r *renderer) supplier(out *strings.Builder, p parts.Part) {
	if p.Supplier == "" && p.URL == "" {
		return
	}
	out.WriteString(`<span class="zb-supplier">`)
	switch {
	case parts.SafeURL(p.URL):
		u, _ := url.Parse(p.URL)
		text := p.Supplier
		if text == "" {
			text = u.Host
		}
		dest := strings.ReplaceAll(u.String(), `\`, "%5C")
		out.WriteString(openLink(r.ctx, dest) + esc(text) + `</a>`)
	default:
		out.WriteString(esc(strings.TrimSpace(p.Supplier + " " + p.URL)))
	}
	out.WriteString(`</span>`)
}

// badges maps a status to the marker of the .zen-status badge: dashed, half, filled.
var badges = map[parts.Status]string{parts.Needed: "specified", parts.Ordered: "in-progress", parts.Have: "done"}

func (r *renderer) cards(out *strings.Builder) {
	out.WriteString(`<div class="zb-cards">`)
	for _, g := range r.list.Groups {
		out.WriteString(`<div class="zb-section"><div class="zb-group-name">` + esc(g) + `</div><div class="zb-grid">`)
		for _, p := range r.group(g) {
			open, shut := `<div class="zb-card"`+data(p.Part)+`>`, `</div>`
			if p.link != "" {
				open, shut = `<a class="zb-card"`+data(p.Part)+strings.TrimPrefix(p.link, "<a"), `</a>`
			}
			out.WriteString(open)
			if p.picture != "" {
				out.WriteString(`<span class="zb-pic"><img src="` + esc(p.picture) + `" alt="" loading="lazy"></span>`)
			} else {
				span(out, "zb-noimg", p.Name)
			}
			out.WriteString(`<span class="zb-text">`)
			if p.picture != "" {
				span(out, "zb-name", p.Name)
			}
			span(out, "zb-value", p.Value)
			out.WriteString(`<span class="zb-meta">`)
			span(out, "zb-qty", "× "+strconv.Itoa(p.Qty))
			span(out, "zb-refs", strings.Join(p.Refs, " "))
			out.WriteString(`</span><span class="zen-status zen-status-` + badges[p.Status] + `">` + string(p.Status) + `</span></span>` + shut)
		}
		out.WriteString(`</div></div>`)
	}
	out.WriteString(`<div class="zb-total">Total: ` + r.summary(r.list.Totals()) + `</div></div>`)
}
