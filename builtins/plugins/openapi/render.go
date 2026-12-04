package openapi

import (
	"html"
	"regexp"
	"strconv"
	"strings"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/alecthomas/chroma/v2/lexers"
	"github.com/alecthomas/chroma/v2/styles"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

// options are what the block asks to show.
type options struct {
	tags    map[string]bool // nil: every tag
	op      string          // "" or an operationId or "METHOD /path"
	schemas bool
	names   map[string]bool // only these schemas; nil for all
	expand  string          // none, all or list
	info    bool
}

func (o options) whole() bool { return o.tags == nil && o.op == "" }

// renderer writes one block.
type renderer struct {
	ctx       plugins.Context
	doc       *Doc
	opt       options
	linkable  map[string]bool // component schemas the Schemas section shows
	highlight int             // bytes of examples highlighted so far
}

const maxHighlight = 4 << 20

func esc(s string) string { return html.EscapeString(s) }

// md renders markdown through the page; without a pipeline it is plain text.
func (r *renderer) md(src string) string {
	src = strings.TrimSpace(src)
	if src == "" {
		return ""
	}
	if r.ctx.Markdown != nil {
		if out, err := r.ctx.Markdown(src); err == nil {
			return out
		}
	}
	return "<p>" + esc(src) + "</p>"
}

// selected is the operations the options ask for, with the warnings for an
// option that matches nothing given by the caller.
func selected(d *Doc, o options) []*Operation {
	var out []*Operation
	for _, op := range d.Ops {
		if o.op != "" && !(op.ID == o.op || strings.EqualFold(op.Method+" "+op.Path, o.op)) {
			continue
		}
		if o.tags != nil {
			hit := false
			for _, t := range op.Tags {
				hit = hit || o.tags[t]
			}
			if !hit {
				continue
			}
		}
		out = append(out, op)
	}
	return out
}

func (r *renderer) page(intro string, ops []*Operation) string {
	var sb strings.Builder
	sb.WriteString(`<div class="zen-block zo"><div class="zen-block-body">`)
	if intro != "" {
		sb.WriteString(`<div class="zo-intro">` + intro + `</div>`)
	}
	if r.opt.info {
		sb.WriteString(r.info())
	}
	sb.WriteString(`<div class="zo-ref">`)
	if len(ops) == 0 {
		msg := "This file has no operations"
		if len(r.doc.Ops) > 0 {
			msg = "No operation matches"
		}
		sb.WriteString(`<div class="zo-empty">` + msg + `</div>`)
	} else {
		r.groups(&sb, ops)
	}
	sb.WriteString(`</div>`)
	if r.opt.schemas {
		sb.WriteString(r.schemasSection())
	}
	sb.WriteString(`</div></div>`)
	return sb.String()
}

// titleOnly is what a Swagger 2.0 file shows.
func titleOnly(d *Doc) string {
	return `<div class="zen-block zo"><div class="zen-block-body"><div class="zo-info"><div class="zo-title"><strong>` + esc(d.Title) + `</strong></div></div></div></div>`
}

func (r *renderer) info() string {
	d := r.doc
	var sb strings.Builder
	sb.WriteString(`<div class="zo-info">`)
	if d.Title != "" || d.APIVersion != "" {
		sb.WriteString(`<div class="zo-title"><strong>` + esc(d.Title) + `</strong>`)
		if d.APIVersion != "" {
			sb.WriteString(` <span class="zo-version">` + esc(d.APIVersion) + `</span>`)
		}
		sb.WriteString(`</div>`)
	}
	sb.WriteString(r.md(d.Description))
	var meta []string
	if c := d.Contact; c.Name != "" || c.URL != "" || c.Email != "" {
		var parts []string
		for _, s := range []string{c.Name, c.URL, c.Email} {
			if s != "" {
				parts = append(parts, esc(s))
			}
		}
		meta = append(meta, "Contact: "+strings.Join(parts, ", "))
	}
	if l := d.License; l.Name != "" || l.URL != "" {
		parts := []string{}
		for _, s := range []string{l.Name, l.URL} {
			if s != "" {
				parts = append(parts, esc(s))
			}
		}
		meta = append(meta, "License: "+strings.Join(parts, ", "))
	}
	if len(meta) > 0 {
		sb.WriteString(`<div class="zo-meta">` + strings.Join(meta, ` <span class="zo-sep">&middot;</span> `) + `</div>`)
	}
	if len(d.Servers) > 0 {
		sb.WriteString(`<div class="zo-label">Servers</div><ul class="zo-servers">`)
		for _, s := range d.Servers {
			sb.WriteString(`<li><code>` + esc(s.URL) + `</code>`)
			if s.Description != "" {
				sb.WriteString(` <span class="zo-note">` + esc(s.Description) + `</span>`)
			}
			sb.WriteString(`</li>`)
		}
		sb.WriteString(`</ul>`)
	}
	sb.WriteString(`</div>`)
	return sb.String()
}

// groups writes the operations by tag: the file's tags list first, then the
// others as they first appear, then Other.
func (r *renderer) groups(sb *strings.Builder, ops []*Operation) {
	byTag := map[string][]*Operation{}
	var firstUse []string
	for _, op := range ops {
		t := ""
		if len(op.Tags) > 0 {
			t = op.Tags[0]
		}
		if _, ok := byTag[t]; !ok {
			firstUse = append(firstUse, t)
		}
		byTag[t] = append(byTag[t], op)
	}
	var order []string
	desc := map[string]string{}
	for _, t := range r.doc.Tags {
		desc[t.Name] = t.Description
		if _, ok := byTag[t.Name]; ok {
			order = append(order, t.Name)
		}
	}
	listed := map[string]bool{}
	for _, t := range order {
		listed[t] = true
	}
	for _, t := range firstUse {
		if t != "" && !listed[t] {
			order = append(order, t)
		}
	}
	if _, ok := byTag[""]; ok {
		order = append(order, "")
	}
	first := true
	for _, t := range order {
		name, id := t, "tag-"+anchorOf(t)
		if t == "" {
			name, id = "Other", "tag-other"
		}
		sb.WriteString(`<div class="zo-tag"><h2 id="` + esc(id) + `">` + esc(name) + `</h2>`)
		if d := r.md(desc[t]); d != "" {
			sb.WriteString(`<div class="zo-tagdesc">` + d + `</div>`)
		}
		sb.WriteString(`<ul class="zo-ops">`)
		for _, op := range byTag[t] {
			open := r.opt.expand == "all" || r.opt.expand == "list" && first
			first = false
			r.operation(sb, op, open)
		}
		sb.WriteString(`</ul></div>`)
	}
}

var paramRE = regexp.MustCompile(`\{[^{}]*\}`)

// pathHTML escapes a path and emphasises its {params}.
func pathHTML(p string) string {
	var sb strings.Builder
	last := 0
	for _, m := range paramRE.FindAllStringIndex(p, -1) {
		sb.WriteString(esc(p[last:m[0]]) + `<i class="zo-param">` + esc(p[m[0]:m[1]]) + `</i>`)
		last = m[1]
	}
	sb.WriteString(esc(p[last:]))
	return sb.String()
}

func (r *renderer) operation(sb *strings.Builder, op *Operation, open bool) {
	cls := "zo-op"
	if op.Deprecated {
		cls += " zo-deprecated"
	}
	sb.WriteString(`<li id="` + esc(op.Anchor) + `" class="` + cls + `"><details`)
	if open {
		sb.WriteString(" open")
	}
	sb.WriteString(`><summary><span class="zo-method">` + esc(op.Method) + `</span> <span class="zo-path">` + pathHTML(op.Path) + `</span>`)
	if op.Summary != "" {
		sb.WriteString(` <span class="zo-summary">` + esc(op.Summary) + `</span>`)
	}
	if op.Deprecated {
		sb.WriteString(` <span class="zo-badge">Deprecated</span>`)
	}
	sb.WriteString(`</summary><div class="zo-detail">`)
	sb.WriteString(`<div class="zo-pathrow"><code class="zo-pathcode">` + esc(op.Method+" "+op.Path) + `</code></div>`)
	if d := r.md(op.Description); d != "" {
		sb.WriteString(`<div class="zo-desc">` + d + `</div>`)
	}
	if len(op.Params) > 0 {
		sb.WriteString(`<h3>Parameters</h3>` + r.paramTable(op.Params, true))
	}
	if b := op.Body; b != nil {
		sb.WriteString(`<h3>Request body</h3>`)
		if b.Required {
			sb.WriteString(`<div class="zo-note">Required</div>`)
		}
		if d := r.md(b.Description); d != "" {
			sb.WriteString(`<div class="zo-desc">` + d + `</div>`)
		}
		for _, m := range b.Content {
			sb.WriteString(r.mediaHTML(m))
		}
	}
	if len(op.Responses) > 0 {
		sb.WriteString(`<h3>Responses</h3>`)
		for _, resp := range op.Responses {
			sb.WriteString(`<div class="zo-resp"><div class="zo-rhead"><code class="zo-status">` + esc(resp.Status) + `</code>`)
			if resp.Description != "" {
				sb.WriteString(` <span class="zo-rdesc">` + esc(resp.Description) + `</span>`)
			}
			sb.WriteString(`</div>`)
			if len(resp.Headers) > 0 {
				sb.WriteString(`<div class="zo-label">Headers</div>` + r.paramTable(resp.Headers, false))
			}
			for _, m := range resp.Content {
				sb.WriteString(r.mediaHTML(m))
			}
			sb.WriteString(`</div>`)
		}
	}
	if len(op.Security) > 0 {
		sb.WriteString(`<h3>Security</h3><ul class="zo-security">`)
		for _, s := range op.Security {
			sb.WriteString(`<li><code>` + esc(s.Name) + `</code>`)
			if len(s.Scopes) > 0 {
				sb.WriteString(` <span class="zo-note">` + esc(strings.Join(s.Scopes, ", ")) + `</span>`)
			}
			sb.WriteString(`</li>`)
		}
		sb.WriteString(`</ul>`)
	}
	sb.WriteString(`</div></details></li>`)
}

// paramTable is a table of parameters (with the In and Required columns) or
// of response headers (without).
func (r *renderer) paramTable(ps []Param, full bool) string {
	var sb strings.Builder
	sb.WriteString(`<table><thead><tr><th scope="col">Name</th>`)
	if full {
		sb.WriteString(`<th scope="col">In</th>`)
	}
	sb.WriteString(`<th scope="col">Type</th>`)
	if full {
		sb.WriteString(`<th scope="col">Required</th>`)
	}
	sb.WriteString(`<th scope="col">Description</th>`)
	if full {
		sb.WriteString(`<th scope="col">Default</th><th scope="col">Example</th>`)
	}
	sb.WriteString(`</tr></thead><tbody>`)
	for _, p := range ps {
		sb.WriteString(`<tr><td><code>` + esc(p.Name) + `</code>`)
		if p.Deprecated {
			sb.WriteString(` <span class="zo-badge">Deprecated</span>`)
		}
		sb.WriteString(`</td>`)
		if full {
			sb.WriteString(`<td>` + esc(p.In) + `</td>`)
		}
		sb.WriteString(`<td>` + r.typeHTML(p.Schema, false) + consHTML(p.Schema) + `</td>`)
		if full {
			req := "No"
			if p.Required {
				req = "Yes"
			}
			sb.WriteString(`<td>` + req + `</td>`)
		}
		sb.WriteString(`<td>` + esc(p.Description) + `</td>`)
		if full {
			def, ex := "", ""
			if p.Schema != nil && p.Schema.HasDefault {
				def = `<code>` + esc(compact(p.Schema.Default)) + `</code>`
			}
			if p.HasExample {
				ex = `<code>` + esc(compact(p.Example)) + `</code>`
			}
			sb.WriteString(`<td>` + def + `</td><td>` + ex + `</td>`)
		}
		sb.WriteString(`</tr>`)
	}
	sb.WriteString(`</tbody></table>`)
	return sb.String()
}

// ---- schemas ----

func (r *renderer) nameHTML(s *Schema) string {
	if s.Component && r.linkable[s.Name] {
		return `<a href="#schema-` + esc(anchorOf(s.Name)) + `">` + esc(s.Name) + `</a>`
	}
	return esc(s.Name)
}

// typeHTML is the type of a schema as one line. A named schema is its name
// (a link to the Schemas section when that is shown), unless top is set.
func (r *renderer) typeHTML(s *Schema, top bool) string {
	switch {
	case s == nil:
		return ""
	case s.Unresolved != "":
		return `<code>` + esc(s.Unresolved) + `</code>`
	case s.Recursive:
		return r.nameHTML(s) + ` (recursive)`
	case s.Name != "" && !top:
		return r.nameHTML(s)
	}
	var out string
	switch {
	case len(s.OneOf) > 0 && len(s.Props) == 0:
		out = s.Choice
	case s.Type == "array":
		out = "array"
		if s.Items != nil {
			out += " of " + r.typeHTML(s.Items, false)
		}
	case s.Type == "object" || len(s.Props) > 0:
		out = "object"
		if s.AddProps != nil {
			out += " (map of " + r.typeHTML(s.AddProps, false) + ")"
		} else if s.AddAny {
			out += " (map)"
		}
	case s.Type == "":
		out = "any"
	default:
		out = esc(s.Type)
		if s.Format != "" {
			out += " (" + esc(s.Format) + ")"
		}
	}
	if s.Nullable {
		out += ", nullable"
	}
	if len(s.Enum) > 0 {
		vals := make([]string, len(s.Enum))
		for i, e := range s.Enum {
			vals[i] = "<code>" + esc(compact(e)) + "</code>"
		}
		out += `, one of ` + strings.Join(vals, ", ")
	}
	return out
}

// consHTML lists the limits of a schema.
func consHTML(s *Schema) string {
	if s == nil {
		return ""
	}
	var c []string
	num := func(label string, f *float64) {
		if f != nil {
			c = append(c, label+" "+strconv.FormatFloat(*f, 'g', -1, 64))
		}
	}
	cnt := func(label string, i *int) {
		if i != nil {
			c = append(c, label+" "+strconv.Itoa(*i))
		}
	}
	num("min", s.Minimum)
	num("max", s.Maximum)
	cnt("min length", s.MinLength)
	cnt("max length", s.MaxLength)
	cnt("min items", s.MinItems)
	cnt("max items", s.MaxItems)
	if s.Pattern != "" {
		c = append(c, "pattern <code>"+esc(s.Pattern)+"</code>")
	}
	if len(c) == 0 {
		return ""
	}
	return ` <span class="zo-cons">` + strings.Join(c, ", ") + `</span>`
}

const maxInline = 3 // levels of $ref a tree opens inline

// members is the property tree of a schema (its properties, its map value and its choices).
func (r *renderer) members(s *Schema, inl int) string {
	if s == nil || s.Recursive || s.Unresolved != "" {
		return ""
	}
	var sb strings.Builder
	for _, p := range s.Props {
		sb.WriteString(`<li><span class="zo-pname">` + esc(p.Name) + `</span> <span class="zo-ptype">` + r.typeHTML(p.Schema, false) + `</span>`)
		if p.Required {
			sb.WriteString(` <span class="zo-req">required</span>`)
		}
		if p.Schema != nil {
			sb.WriteString(consHTML(p.Schema))
			if p.Schema.HasDefault {
				sb.WriteString(` <span class="zo-cons">default <code>` + esc(compact(p.Schema.Default)) + `</code></span>`)
			}
			if p.Schema.Description != "" {
				sb.WriteString(` <span class="zo-pdesc">` + esc(p.Schema.Description) + `</span>`)
			}
			sb.WriteString(r.nested(p.Schema, false, inl))
		}
		sb.WriteString(`</li>`)
	}
	if s.AddProps != nil {
		sb.WriteString(`<li><span class="zo-pname">&lt;key&gt;</span> <span class="zo-ptype">` + r.typeHTML(s.AddProps, false) + `</span>` + r.nested(s.AddProps, false, inl) + `</li>`)
	}
	for _, c := range s.OneOf {
		sb.WriteString(`<li><span class="zo-choice">` + esc(s.Choice) + `</span> <span class="zo-ptype">` + r.typeHTML(c, false) + `</span>` + r.nested(c, false, inl) + `</li>`)
	}
	if sb.Len() == 0 {
		return ""
	}
	return `<ul class="zo-tree">` + sb.String() + `</ul>`
}

// nested is what sits under a schema in the tree: its members, in a details
// element that opens on request when the schema is a named one.
func (r *renderer) nested(s *Schema, top bool, inl int) string {
	if s == nil || s.Recursive || s.Unresolved != "" {
		return ""
	}
	if s.Type == "array" && s.Items != nil && len(s.Props) == 0 {
		return r.nested(s.Items, false, inl)
	}
	if s.Name != "" && !top {
		if inl >= maxInline {
			return ""
		}
		body := r.members(s, inl+1)
		if body == "" {
			return ""
		}
		return `<details class="zo-inline"><summary>Show ` + esc(s.Name) + `</summary>` + body + `</details>`
	}
	return r.members(s, inl)
}

// schemaHTML is a whole schema: its type line, description and tree.
func (r *renderer) schemaHTML(s *Schema) string {
	if s == nil {
		return ""
	}
	out := `<div class="zo-schema"><div class="zo-stype">` + r.typeHTML(s, true) + consHTML(s) + `</div>`
	if s.Description != "" {
		out += `<div class="zo-sdesc">` + esc(s.Description) + `</div>`
	}
	return out + r.nested(s, true, 0) + `</div>`
}

func (r *renderer) schemasSection() string {
	var sb strings.Builder
	n := 0
	for _, ns := range r.doc.Schemas {
		if r.opt.names != nil && !r.opt.names[ns.Name] {
			continue
		}
		if n == 0 {
			sb.WriteString(`<div class="zo-schemas"><h2 id="api-schemas">Schemas</h2><ul class="zo-ops">`)
		}
		n++
		sb.WriteString(`<li id="schema-` + esc(anchorOf(ns.Name)) + `" class="zo-op zo-schemarow"><details><summary><span class="zo-sname">` + esc(ns.Name) + `</span> <span class="zo-summary">` + r.typeText(ns.Schema) + `</span></summary><div class="zo-detail">` + r.schemaHTML(ns.Schema) + `</div></details></li>`)
	}
	if n == 0 {
		return ""
	}
	return sb.String() + `</ul></div>`
}

// typeText is the type of a schema in the summary line of the Schemas section: its kind, in plain text.
func (r *renderer) typeText(s *Schema) string {
	if s == nil {
		return ""
	}
	switch {
	case len(s.OneOf) > 0 && len(s.Props) == 0:
		return esc(s.Choice)
	case s.Type == "":
		return ""
	}
	return esc(s.Type)
}

// ---- media and examples ----

func (r *renderer) mediaHTML(m Media) string {
	var sb strings.Builder
	sb.WriteString(`<div class="zo-media"><div class="zo-mt"><code>` + esc(m.Type) + `</code></div>`)
	sb.WriteString(r.schemaHTML(m.Schema))
	switch {
	case len(m.Examples) > 0:
		for _, e := range m.Examples {
			label := e.Name
			if e.Summary != "" {
				label = e.Summary
			}
			sb.WriteString(r.exampleHTML("Example: "+label, m.Type, e.Value))
		}
	case m.HasExample:
		sb.WriteString(r.exampleHTML("Example", m.Type, m.Example))
	case m.Schema != nil:
		if ex := Example(m.Schema); ex != nil {
			sb.WriteString(r.exampleHTML("Generated example", m.Type, ex))
		}
	}
	sb.WriteString(`</div>`)
	return sb.String()
}

// exampleHTML shows an example as the media type writes it: JSON or YAML as
// highlighted code, other text as it is.
func (r *renderer) exampleHTML(label, mediaType string, v any) string {
	text, lang := exampleText(mediaType, v)
	return `<div class="zo-example"><div class="zo-exhead"><span class="zo-exlabel">` + esc(label) + `</span></div>` + r.codeHTML(text, lang) + `</div>`
}

func exampleText(mediaType string, v any) (text, lang string) {
	mt := strings.ToLower(mediaType)
	switch {
	case strings.Contains(mt, "yaml"):
		if s, ok := v.(string); ok {
			return s, "yaml"
		}
		return yamlText(v), "yaml"
	case strings.Contains(mt, "json") || mt == "" || mt == "*/*":
		return jsonText(v), "json"
	}
	if s, ok := v.(string); ok {
		return s, ""
	}
	return jsonText(v), "json"
}

type bare struct{}

func (bare) Start(bool, string) string { return "" }
func (bare) End(bool) string           { return "" }

// codeHTML is a code block with the codeblock plugin's classes (chroma, CSS
// classes only), written here because a plugin's output is not seen by that
// plugin's HTML hook.
func (r *renderer) codeHTML(code, lang string) string {
	plain := `<pre class="chroma"><code` + langClass(lang) + `>` + esc(code) + `</code></pre>`
	if lang == "" || r.highlight+len(code) > maxHighlight || len(code) > 256<<10 {
		return plain
	}
	lexer := lexers.Get(lang)
	if lexer == nil {
		return plain
	}
	it, err := lexer.Tokenise(nil, code)
	if err != nil {
		return plain
	}
	var sb strings.Builder
	f := chromahtml.New(chromahtml.WithClasses(true), chromahtml.WithAllClasses(true), chromahtml.WithPreWrapper(bare{}))
	if err := f.Format(&sb, styles.Fallback, it); err != nil {
		return plain
	}
	r.highlight += len(code)
	return `<pre class="chroma"><code` + langClass(lang) + `>` + sb.String() + `</code></pre>`
}

func langClass(lang string) string {
	if lang == "" {
		return ""
	}
	return ` class="language-` + lang + `"`
}

// compact is a value on one line: scalars as written, structures as JSON.
func compact(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case raw:
		return string(x)
	case nil:
		return "null"
	case bool:
		return strconv.FormatBool(x)
	}
	return strings.Join(strings.Fields(jsonText(v)), " ")
}
