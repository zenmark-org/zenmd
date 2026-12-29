package sitetemplates

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Home is the index.md start page: a short contents page that links each
// section in order (the sidebar is built from links). With a Template it has
// that page template's structure (the overview), and Pages are extra root
// pages, such as a slides deck, linked from it.
type Home struct {
	Title, Template string
	Tagline         string // {{tagline}} of the home template, as index.tagline is for an index
	Pages           []Page
}

// Section is one part of a blueprint: a folder with an index page (or one
// file), the page template its pages follow, and its starting pages.
type Section struct {
	ID, Title string
	Folder    string // a folder section: <folder>/index.md and the pages in it
	File      string // a file section: this one page
	Template  string // page template id: a path rule in .zenmd.yml, and the skeleton of the pages
	Index     Index
	Order     string // "", "newest-first" or "title": written as nav: { sort: ... } on the index
	Pages     []Page
	When      string // the key of a boolean ask: the section, its pages and the blueprint's files in its folder are made only when it is true
}

// Index says how a folder section's index.md is made: a landing page with
// cards by default, a layout, or the body of a page template.
type Index struct {
	Layout, Template, Tagline, Title string
}

// Page is a starting page of a section.
type Page struct {
	File, Title, Layout string
	Template            string   // page template id: the page's skeleton, and template: in its frontmatter
	Files               []string // blueprint files made only with this page: in the section's folder, or under assets/
	Set                 []KV     // frontmatter fields, in file order
	Body                string   // the page's text, in place of its template's skeleton
	When                string   // the key of a boolean ask: the page is made, and linked, only when it is true
	Example             bool     // an example page: example: true in its frontmatter and a first line that says so
}

// ExampleNote is the first line of an example page: a comment in its frontmatter.
const ExampleNote = "# This is an example page. Replace it with your own, or delete it."

// KV is one frontmatter field.
type KV struct{ Key, Value string }

var orders = map[string]bool{"newest-first": true, "title": true}

func parseNames(key string, v *yaml.Node) ([]string, error) {
	if v.Kind == yaml.ScalarNode && v.Tag == "!!null" {
		return nil, nil
	}
	if v.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("%s must be a list", key)
	}
	var out []string
	for _, x := range v.Content {
		if x.Kind != yaml.ScalarNode || x.Value == "" {
			return nil, fmt.Errorf("%s must be a list of names", key)
		}
		out = append(out, x.Value)
	}
	return out, nil
}

func parseHome(v *yaml.Node) (*Home, error) {
	h := &Home{}
	if v.Kind == yaml.ScalarNode && v.Tag == "!!null" {
		return h, nil
	}
	if v.Kind != yaml.MappingNode {
		return nil, errors.New("home must be a mapping such as { title: \"{{title}}\" }")
	}
	for i := 0; i+1 < len(v.Content); i += 2 {
		k, x := v.Content[i].Value, v.Content[i+1]
		var err error
		switch k {
		case "title":
			if x.Kind != yaml.ScalarNode {
				return nil, errors.New("home: title must be text")
			}
			h.Title = x.Value
		case "template":
			if h.Template, err = text("home template", x); err == nil && !idRE.MatchString(h.Template) {
				err = errors.New("home: template must be a page template id such as overview")
			}
		case "tagline":
			h.Tagline, err = text("home tagline", x)
		case "pages":
			if h.Pages, err = parsePages("home", x); err == nil {
				for _, p := range h.Pages {
					if !safeRel(strings.ReplaceAll(strings.ReplaceAll(p.File, "{{", ""), "}}", "")) || !strings.HasSuffix(p.File, ".md") {
						err = fmt.Errorf("home: page %q must be a .md file name", p.File)
					}
				}
			}
		default:
			err = fmt.Errorf("home: unknown key %q", k)
		}
		if err != nil {
			return nil, err
		}
	}
	return h, nil
}

// mapping walks a mapping node, giving each key's value to fn.
func mapping(v *yaml.Node, what string, fn func(k string, x *yaml.Node) error) error {
	if v.Kind != yaml.MappingNode {
		return fmt.Errorf("%s must be a mapping", what)
	}
	for i := 0; i+1 < len(v.Content); i += 2 {
		if err := fn(v.Content[i].Value, v.Content[i+1]); err != nil {
			return err
		}
	}
	return nil
}

func text(what string, x *yaml.Node) (string, error) {
	if x.Kind != yaml.ScalarNode {
		return "", fmt.Errorf("%s must be text", what)
	}
	return strings.TrimSpace(x.Value), nil
}

func parseSections(v *yaml.Node) ([]Section, error) {
	if v.Kind == yaml.ScalarNode && v.Tag == "!!null" {
		return nil, nil
	}
	if v.Kind != yaml.SequenceNode {
		return nil, errors.New("sections must be a list")
	}
	var out []Section
	ids := map[string]bool{}
	for n, item := range v.Content {
		var s Section
		what := fmt.Sprintf("sections[%d]", n+1)
		err := mapping(item, what, func(k string, x *yaml.Node) (err error) {
			switch k {
			case "id":
				s.ID, err = text(what+" id", x)
			case "title":
				s.Title, err = text(what+" title", x)
			case "folder":
				s.Folder, err = text(what+" folder", x)
			case "file":
				s.File, err = text(what+" file", x)
			case "template":
				s.Template, err = text(what+" template", x)
			case "order":
				s.Order, err = text(what+" order", x)
			case "when":
				s.When, err = text(what+" when", x)
				if err == nil && !askKeyRE.MatchString(s.When) {
					err = fmt.Errorf("%s when: must be the key of a boolean ask", what)
				}
			case "index":
				err = mapping(x, what+" index", func(ik string, ix *yaml.Node) (err error) {
					switch ik {
					case "layout":
						s.Index.Layout, err = text("index layout", ix)
					case "template":
						s.Index.Template, err = text("index template", ix)
					case "tagline":
						s.Index.Tagline, err = text("index tagline", ix)
					case "title":
						s.Index.Title, err = text("index title", ix)
					default:
						err = fmt.Errorf("%s index: unknown key %q", what, ik)
					}
					return
				})
			case "pages":
				s.Pages, err = parsePages(what, x)
			default:
				err = fmt.Errorf("%s: unknown key %q", what, k)
			}
			return
		})
		if err != nil {
			return nil, err
		}
		if err := s.check(what, ids); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, nil
}

func parsePages(what string, v *yaml.Node) ([]Page, error) {
	if v.Kind == yaml.ScalarNode && v.Tag == "!!null" {
		return nil, nil
	}
	if v.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("%s pages must be a list", what)
	}
	var out []Page
	for _, item := range v.Content {
		var p Page
		err := mapping(item, what+" page", func(k string, x *yaml.Node) (err error) {
			switch k {
			case "file":
				p.File, err = text("page file", x)
			case "title":
				p.Title, err = text("page title", x)
			case "layout":
				p.Layout, err = text("page layout", x)
			case "template":
				p.Template, err = text("page template", x)
				if err == nil && !idRE.MatchString(p.Template) {
					err = fmt.Errorf("%s page template: %q must be a page template id such as how-to", what, p.Template)
				}
			case "files":
				p.Files, err = parseNames("page files", x)
				for _, f := range p.Files {
					if err == nil && !safeRel(f) {
						err = fmt.Errorf("%s page files: %q must be a plain path inside the section folder", what, f)
					}
				}
			case "body":
				p.Body, err = text("page body", x)
			case "when":
				p.When, err = text("page when", x)
				if err == nil && !askKeyRE.MatchString(p.When) {
					err = fmt.Errorf("%s page when: must be the key of a boolean ask", what)
				}
			case "example":
				var v string
				if v, err = text("page example", x); err == nil {
					var ok bool
					if p.Example, ok = parseBool(v); !ok {
						err = fmt.Errorf("%s page example: must be true or false", what)
					}
				}
			case "set":
				err = mapping(x, "page set", func(sk string, sx *yaml.Node) error {
					val, err := text("set "+sk, sx)
					p.Set = append(p.Set, KV{sk, val})
					return err
				})
			default:
				err = fmt.Errorf("%s page: unknown key %q", what, k)
			}
			return
		})
		if err != nil {
			return nil, err
		}
		if p.File == "" {
			return nil, fmt.Errorf("%s: a page needs a file", what)
		}
		if p.Layout != "" && p.Template != "" {
			return nil, fmt.Errorf("%s: page %s has both layout: and template:", what, p.File)
		}
		if p.Title == "" {
			p.Title = strings.TrimSuffix(path.Base(p.File), ".md")
		}
		out = append(out, p)
	}
	return out, nil
}

// pageFile is where a page's files: entry f is: under assets/ from the blueprint's root, such as a picture
// found by name, else in the section's folder.
func pageFile(folder, f string) string {
	if strings.HasPrefix(f, "assets/") {
		return f
	}
	return path.Join(folder, f)
}

// safeRel reports whether p is a plain relative slash path inside the folder.
func safeRel(p string) bool {
	if p == "" || strings.ContainsAny(p, "\\\x00") || path.IsAbs(p) {
		return false
	}
	c := path.Clean(p)
	return c == p && c != "." && c != ".." && !strings.HasPrefix(c, "../")
}

func (s Section) check(what string, ids map[string]bool) error {
	switch {
	case !idRE.MatchString(s.ID):
		return fmt.Errorf("%s: id %q must use lower case letters, digits and -", what, s.ID)
	case ids[s.ID]:
		return fmt.Errorf("%s: id %q is used twice", what, s.ID)
	case s.Title == "":
		return fmt.Errorf("%s (%s): title is required", what, s.ID)
	case (s.Folder == "") == (s.File == ""):
		return fmt.Errorf("%s (%s): give either folder: or file:", what, s.ID)
	case s.Folder != "" && !safeRel(s.Folder), s.File != "" && (!safeRel(s.File) || !strings.HasSuffix(s.File, ".md")):
		return fmt.Errorf("%s (%s): folder and file must be plain paths inside the new folder (a file ends in .md)", what, s.ID)
	case s.Template != "" && !idRE.MatchString(s.Template), s.Index.Template != "" && !idRE.MatchString(s.Index.Template):
		return fmt.Errorf("%s (%s): template must be a page template id such as how-to", what, s.ID)
	case s.Index.Layout != "" && !idRE.MatchString(s.Index.Layout):
		return fmt.Errorf("%s (%s): index layout must be a layout id such as landing", what, s.ID)
	case s.Order != "" && !orders[s.Order]:
		return fmt.Errorf("%s (%s): order %q must be newest-first or title", what, s.ID, s.Order)
	case s.File != "" && (len(s.Pages) > 0 || s.Index != Index{}):
		return fmt.Errorf("%s (%s): a file section has no index or pages", what, s.ID)
	}
	for _, p := range s.Pages {
		if !safeRel(strings.ReplaceAll(strings.ReplaceAll(p.File, "{{", ""), "}}", "")) || !strings.HasSuffix(p.File, ".md") || s.Folder == "" {
			return fmt.Errorf("%s (%s): page %q must be a .md file name inside the section folder", what, s.ID, p.File)
		}
	}
	ids[s.ID] = true
	return nil
}

// activeSections are the sections to make: those without a when:, and those
// whose boolean ask is true.
func (t Template) activeSections(vals map[string]string) []Section {
	var out []Section
	for _, s := range t.Sections {
		if s.When != "" {
			if on, _ := parseBool(vals[s.When]); !on {
				continue
			}
		}
		out = append(out, s)
	}
	return out
}

// activePages are the pages to make: those without a when:, and those whose boolean ask is true.
func activePages(pages []Page, vals map[string]string) []Page {
	var out []Page
	for _, p := range pages {
		if p.When != "" {
			if on, _ := parseBool(vals[p.When]); !on {
				continue
			}
		}
		out = append(out, p)
	}
	return out
}

// markExample makes a page an example: its frontmatter starts with the note, as a YAML comment, and ends with
// example: true. The note is not in the body, because a layout reads the first paragraph after the title (the
// definition of a term, the summary of a how-to) and a line above it would hide that paragraph.
func markExample(content string) string {
	fields, body := "", content
	if strings.HasPrefix(content, "---\n") {
		if i := strings.Index(content[4:], "\n---\n"); i >= 0 {
			fields, body = content[4:4+i+1], content[4+i+5:]
		}
	}
	return "---\n" + ExampleNote + "\n" + fields + "example: true\n---\n" + body
}

// inactive reports whether dest is a file of a section that is not made: its
// file, or anything under its folder.
func (t Template) inactive(dest string, vals map[string]string) bool {
	if len(t.Sections) == 0 {
		return false
	}
	on := map[string]bool{}
	for _, s := range t.activeSections(vals) {
		on[s.ID] = true
	}
	for _, s := range t.Sections {
		if on[s.ID] {
			if f := replace(s.Folder, vals); f != "" { // the files of a page that is not made
				for _, p := range s.Pages {
					if len(activePages([]Page{p}, vals)) > 0 {
						continue
					}
					for _, pf := range p.Files {
						if dest == pageFile(f, replace(pf, vals)) {
							return true
						}
					}
				}
			}
			continue
		}
		if s.File != "" && dest == replace(s.File, vals) {
			return true
		}
		if f := replace(s.Folder, vals); f != "" && (dest == f || strings.HasPrefix(dest, f+"/")) {
			return true
		}
	}
	return false
}

// pageTemplate is what a section needs of a page template file: its
// skeleton, its layout and the defaults of its fields. Checking comes later.
type pageTemplate struct {
	ID       string    `yaml:"id"`
	Name     string    `yaml:"name"`
	Layout   string    `yaml:"layout"`
	Skeleton string    `yaml:"skeleton"`
	Fields   yaml.Node `yaml:"fields"`
}

type field struct{ key, def string }

func (p pageTemplate) defaults() []field {
	var out []field
	if p.Fields.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(p.Fields.Content); i += 2 {
		var f struct {
			Default string `yaml:"default"`
		}
		_ = p.Fields.Content[i+1].Decode(&f)
		if f.Default != "" {
			out = append(out, field{p.Fields.Content[i].Value, f.Default})
		}
	}
	return out
}

// pageTemplateBytes finds a page template: the blueprint's own
// .zen/templates first, then templates/pages on this Mac, then the built-in
// ones.
func (t Template) pageTemplateBytes(id string) ([]byte, bool) {
	if id == "" || strings.ContainsAny(id, `/\`) || strings.HasPrefix(id, ".") {
		return nil, false
	}
	if t.fsys != nil {
		if b, err := fs.ReadFile(t.fsys, ".zen/templates/"+id+".yml"); err == nil {
			return b, true
		}
	}
	if t.PagesDir != "" {
		if b, ok := readPageFile(filepath.Join(t.PagesDir, id+".yml")); ok {
			return b, true
		}
	}
	if t.PageSource != nil {
		if b, err := fs.ReadFile(t.PageSource, id+".yml"); err == nil {
			return b, true
		}
	}
	return nil, false
}

// pageTemplateOrNone is pageTemplate, and no error for an empty id.
func (t Template) pageTemplateOrNone(id string) (pageTemplate, error) {
	if id == "" {
		return pageTemplate{}, nil
	}
	return t.pageTemplate(id)
}

func (t Template) pageTemplate(id string) (pageTemplate, error) {
	b, ok := t.pageTemplateBytes(id)
	if !ok {
		return pageTemplate{}, fmt.Errorf("the page template %q is not available (it is not in the blueprint's .zen/templates, in templates/pages or among the built-in ones)", id)
	}
	var p pageTemplate
	if err := yaml.Unmarshal(b, &p); err != nil {
		return p, fmt.Errorf("page template %s: %v", id, err)
	}
	return p, nil
}

var plainRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/+-]*$`)

// scalar is s as a YAML value: plain when that is safe, quoted otherwise.
func scalar(s string) string {
	s = strings.NewReplacer("\r", " ", "\n", " ").Replace(s)
	switch strings.ToLower(s) {
	case "true", "false", "yes", "no", "on", "off", "null", "y", "n":
		return `"` + s + `"`
	}
	if plainRE.MatchString(s) {
		return s
	}
	b, err := yaml.Marshal(s)
	if err != nil {
		return `""`
	}
	return strings.TrimRight(string(b), "\n")
}

// frontmatter writes a --- block of fields.
func frontmatter(kvs []KV) string {
	if len(kvs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("---\n")
	for _, kv := range kvs {
		v := kv.Value
		if kv.Key == "version" && !strings.HasPrefix(v, `"`) && !strings.HasPrefix(v, "'") { // 1.10 stays 1.10
			v = `"` + strings.ReplaceAll(v, `"`, `\"`) + `"`
		}
		b.WriteString(kv.Key + ": " + v + "\n")
	}
	b.WriteString("---\n")
	return b.String()
}

func setKV(kvs []KV, k, v string) []KV {
	for i := range kvs {
		if kvs[i].Key == k {
			kvs[i].Value = v
			return kvs
		}
	}
	return append(kvs, KV{k, v})
}

// sectionLinks is a markdown list of links to every section, relative to the
// page at dir ("" for the root), without the section whose folder is skip.
func sectionLinks(secs []Section, dir, skip string) string {
	var b strings.Builder
	for _, s := range secs {
		if skip != "" && s.Folder == skip {
			continue // an index does not link to itself
		}
		target := s.File
		if s.Folder != "" {
			target = s.Folder + "/index.md"
		}
		fmt.Fprintf(&b, "- [%s](%s)\n", s.Title, relTo(dir, target))
	}
	return strings.TrimRight(b.String(), "\n")
}

// fileLinks lists the other markdown files of files: as links after the
// sections, so the sidebar finds them.
func (t Template) fileLinks() string {
	var b strings.Builder
	for _, f := range t.Files {
		if strings.HasSuffix(strings.ToLower(f), ".md") && safeRel(f) {
			fmt.Fprintf(&b, "\n- [%s](%s)", strings.TrimSuffix(path.Base(f), path.Ext(f)), f)
		}
	}
	return b.String()
}

// relTo is target (a root-relative slash path) as a link from the folder dir.
func relTo(dir, target string) string {
	if dir == "" || dir == "." {
		return target
	}
	up := strings.Repeat("../", strings.Count(dir, "/")+1)
	return up + target
}

// generated is a file the sections write.
type generated struct{ dest, data, extra string }

// generate works out the files the sections make: index.md, each section's
// index and pages, the page templates and the .zenmd.yml fragment. vals are
// the values of the site (title, author, ...).
func (t Template) generate(vals map[string]string) ([]generated, string, error) {
	if len(t.Sections) == 0 && t.Layout == "" && len(t.PageTemplates) == 0 {
		return nil, "", nil
	}
	var out []generated
	var rules []string
	secs := t.activeSections(vals)
	tagline := "" // {{tagline}} of an index: the section's index.tagline
	pageVals := func(dir, skip, title string, extra []KV) map[string]string {
		v := make(map[string]string, len(vals)+4)
		for k, x := range vals {
			v[k] = x
		}
		v["site"] = vals["title"]
		v["title"] = title
		v["sections"] = sectionLinks(secs, dir, skip)
		v["tagline"] = tagline
		for _, kv := range extra {
			v[kv.Key] = kv.Value
		}
		return v
	}
	// body renders a page template's skeleton for a page and returns the
	// frontmatter fields the template adds.
	body := func(id, dir, skip, title string, set []KV) (string, []KV, string, error) {
		pt, err := t.pageTemplate(id)
		if err != nil {
			return "", nil, "", err
		}
		var kvs []KV
		pv := pageVals(dir, skip, title, set)
		for _, d := range pt.defaults() {
			val := replace(d.def, pv)
			if val == "" { // {{tagline}} of an index with none: no field
				continue
			}
			if strings.HasPrefix(val, "{") && strings.HasSuffix(val, "}") { // a flow mapping, such as nav: { children: folder }
				kvs = append(kvs, KV{d.key, val})
				continue
			}
			kvs = append(kvs, KV{d.key, scalar(val)})
		}
		for _, kv := range set {
			val := replace(kv.Value, pv)
			// A flow mapping, such as layoutOptions: { id: first-path }, or a list, such as equipment: [Pot, Spoon].
			if strings.HasPrefix(val, "{ ") && strings.HasSuffix(val, " }") || strings.HasPrefix(val, "[") && strings.HasSuffix(val, "]") {
				kvs = setKV(kvs, kv.Key, val)
				continue
			}
			kvs = setKV(kvs, kv.Key, scalar(val))
		}
		for _, kv := range kvs { // fields can be used as {{version}}
			pv[kv.Key] = strings.Trim(kv.Value, `"`)
		}
		return replace(pt.Skeleton, pv), kvs, pt.Layout, nil
	}

	if len(secs) > 0 {
		ht, hpages, htemplate := "{{title}}", []Page(nil), DefaultHomeTemplate
		if t.Home != nil {
			if t.Home.Title != "" {
				ht = t.Home.Title
			}
			hpages = t.Home.Pages
			if t.Home.Template != "" {
				htemplate = t.Home.Template
			}
		}
		title := replace(ht, vals)
		var fm []KV // the H1 of the page is its title: no title: here
		if t.Home != nil {
			tagline = replace(t.Home.Tagline, vals)
		}
		b, kvs, layout, err := body(htemplate, "", "", title, nil)
		tagline = ""
		if err != nil {
			return nil, "", fmt.Errorf("home: %w", err)
		}
		if layout != "" && layout != t.Layout {
			fm = append(fm, KV{"layout", layout})
		}
		fm = append(fm, kvs...)
		text := strings.TrimRight(b, "\n")
		for _, p := range activePages(hpages, vals) { // extra root pages, linked after the sections
			ptitle := replace(p.Title, vals)
			text += fmt.Sprintf("\n- [%s](%s)", ptitle, replace(p.File, vals))
			set := make([]KV, 0, len(p.Set))
			for _, kv := range p.Set {
				set = append(set, KV{kv.Key, replace(kv.Value, vals)})
			}
			var content string
			if p.Layout != "" {
				pfm := []KV{{"layout", scalar(p.Layout)}, {"template", "false"}}
				for _, kv := range set {
					pfm = append(pfm, KV{kv.Key, scalar(kv.Value)})
				}
				content = frontmatter(pfm) + layoutBody(p.Layout, ptitle)
			} else if p.Template != "" { // its own page template, named in its frontmatter
				c, err := t.templatedPage(p, "", ptitle, set, body)
				if err != nil {
					return nil, "", fmt.Errorf("home: page %s: %w", p.File, err)
				}
				content = c
			} else {
				content = frontmatter(append([]KV(nil), set...)) + "# " + ptitle + "\n"
			}
			if p.Body != "" {
				content = withBody(content, pageBody(p, ptitle, set, vals))
			}
			if p.Example {
				content = markExample(content)
			}
			out = append(out, generated{dest: replace(p.File, vals), data: content})
		}
		out = append(out, generated{dest: "index.md", data: frontmatter(fm) + text + t.fileLinks() + "\n"})
	}
	for _, s := range secs {
		for _, id := range []string{s.Template, s.Index.Template} {
			if _, err := t.pageTemplateOrNone(id); err != nil {
				return nil, "", fmt.Errorf("section %s: %w", s.ID, err)
			}
		}
		stitle := replace(s.Title, vals)
		if s.File != "" {
			content, err := t.sectionPage(s.Template, "", stitle, nil, body)
			if err != nil {
				return nil, "", err
			}
			out = append(out, generated{dest: replace(s.File, vals), data: content})
			if s.Template != "" {
				rules = append(rules, fmt.Sprintf("  %q: %s", replace(s.File, vals), s.Template))
			}
			continue
		}
		folder := replace(s.Folder, vals)
		// The index page: a page template, section-index when none is given.
		tid, layoutOverride, forceLayout, _ := s.indexSpec()
		tagline = replace(s.Index.Tagline, vals)
		b, kvs, layout, err := body(tid, folder, folder, stitle, nil)
		tagline = ""
		if err != nil {
			return nil, "", fmt.Errorf("section %s: index: %w", s.ID, err)
		}
		if layoutOverride != "" {
			layout = layoutOverride
		}
		var idx []KV
		if layout != "" && (forceLayout || layout != t.Layout) {
			idx = append(idx, KV{"layout", layout})
		}
		idx = append(idx, kvs...)
		text := strings.TrimRight(b, "\n") + "\n"
		// the sidebar is built from links; a glossary lists its terms itself, and an index with an order takes
		// its folder's pages (nav: { children: folder }), so links would only repeat its cards
		if pages := activePages(s.Pages, vals); len(pages) > 0 && layout != "glossary" && s.Order == "" {
			var links []string
			for _, p := range pages {
				if hasOwnIndex(p, pages) {
					continue // the index of its subfolder lists it
				}
				links = append(links, fmt.Sprintf("- [%s](%s)", replace(p.Title, vals), replace(p.File, vals)))
			}
			text += "\n" + strings.Join(links, "\n") + "\n"
		}
		if s.Order != "" {
			idx = setKV(idx, "nav", "{ children: folder, sort: "+s.Order+" }")
		}
		out = append(out, generated{dest: folder + "/index.md", data: frontmatter(idx) + text})
		if s.Template != "" {
			rules = append(rules, fmt.Sprintf("  %q: %s", folder+"/**", s.Template))
		}
		// The starting pages.
		for _, p := range activePages(s.Pages, vals) {
			ptitle := replace(p.Title, vals)
			set := make([]KV, 0, len(p.Set))
			for _, kv := range p.Set {
				set = append(set, KV{kv.Key, replace(kv.Value, vals)})
			}
			for _, f := range p.Files {
				if t.fsys == nil {
					break
				}
				if st, err := fs.Stat(t.fsys, pageFile(s.Folder, f)); err != nil || !st.Mode().IsRegular() {
					return nil, "", fmt.Errorf("section %s: page %s: the file %q is not in the blueprint", s.ID, p.File, f)
				}
			}
			var content string
			if p.Layout != "" { // its own layout: no skeleton, and it follows no template
				fm := []KV{{"layout", scalar(p.Layout)}, {"template", "false"}}
				for _, kv := range set {
					fm = append(fm, KV{kv.Key, scalar(kv.Value)})
				}
				content = frontmatter(fm) + layoutBody(p.Layout, ptitle)
			} else if p.Template != "" { // its own page template, named in its frontmatter
				var err error
				if content, err = t.templatedPage(p, folder, ptitle, set, body); err != nil {
					return nil, "", fmt.Errorf("section %s: page %s: %w", s.ID, p.File, err)
				}
			} else {
				var err error
				if content, err = t.sectionPage(s.Template, folder, ptitle, set, body); err != nil {
					return nil, "", err
				}
				if s.Template != "" {
					// the layout comes from the folder's default unless the template differs (sectionPage)
				}
			}
			if p.Body != "" {
				content = withBody(content, pageBody(p, ptitle, set, vals))
			}
			if p.Example {
				content = markExample(content)
			}
			out = append(out, generated{dest: path.Join(folder, replace(p.File, vals)), data: content})
		}
	}
	// The page templates, copied so the folder carries its own structure.
	for _, id := range t.PageTemplates {
		if t.fsys != nil {
			if _, err := fs.Stat(t.fsys, ".zen/templates/"+id+".yml"); err == nil {
				continue // the blueprint ships its own file: it is copied as it is
			}
		}
		b, ok := t.pageTemplateBytes(id)
		if !ok {
			return nil, "", fmt.Errorf("templates: the page template %q is not available", id)
		}
		out = append(out, generated{dest: ".zen/templates/" + id + ".yml", data: string(b)})
	}
	// .zenmd.yml: the layout and the path rules.
	var frag strings.Builder
	if t.Layout != "" {
		frag.WriteString("layout: " + t.Layout + "\n")
	}
	if len(rules) > 0 {
		frag.WriteString("\n# Pages in these folders follow a page template (.zen/templates).\ntemplates:\n" + strings.Join(rules, "\n") + "\n")
	}
	return out, frag.String(), nil
}

// hasOwnIndex reports whether p is in a subfolder of the section whose index.md is one of pages too.
func hasOwnIndex(p Page, pages []Page) bool {
	dir := path.Dir(p.File)
	if dir == "." || path.Base(p.File) == "index.md" {
		return false
	}
	for _, q := range pages {
		if q.File == dir+"/index.md" {
			return true
		}
	}
	return false
}

// withBody puts text in place of what follows the frontmatter of content.
func withBody(content, text string) string {
	text = strings.TrimRight(text, "\n") + "\n"
	if strings.HasPrefix(content, "---\n") {
		if i := strings.Index(content, "\n---\n"); i >= 0 {
			return content[:i+len("\n---\n")] + text
		}
	}
	return text
}

// pageBody is p's own body with its placeholders filled in: the values of the site, its set: fields and its title.
func pageBody(p Page, title string, set []KV, vals map[string]string) string {
	v := make(map[string]string, len(vals)+len(set)+2)
	for k, x := range vals {
		v[k] = x
	}
	v["site"] = vals["title"]
	for _, kv := range set {
		v[kv.Key] = kv.Value
	}
	v["title"] = title
	return replace(p.Body, v)
}

// templatedPage writes a page that names its page template: template: in its frontmatter, then the
// template's fields.
func (t Template) templatedPage(p Page, dir, title string, set []KV, body func(id, dir, skip, title string, set []KV) (string, []KV, string, error)) (string, error) {
	b, kvs, layout, err := body(p.Template, dir, "", title, set)
	if err != nil {
		return "", err
	}
	var fm []KV
	if layout != "" && layout != t.Layout {
		fm = append(fm, KV{"layout", layout})
	}
	fm = append(fm, KV{"template", scalar(p.Template)})
	return frontmatter(append(fm, kvs...)) + b, nil
}

// sectionPage writes one page from a page template (or a bare one without).
func (t Template) sectionPage(tmplID, dir, title string, set []KV, body func(id, dir, skip, title string, set []KV) (string, []KV, string, error)) (string, error) {
	var fm []KV // the H1 is the title: no title: next to it
	if tmplID == "" {
		for _, kv := range set {
			fm = append(fm, KV{kv.Key, scalar(kv.Value)})
		}
		return frontmatter(fm) + "# " + title + "\n", nil
	}
	b, kvs, layout, err := body(tmplID, dir, "", title, set)
	if err != nil {
		return "", err
	}
	if layout != "" && layout != t.Layout {
		fm = append(fm, KV{"layout", layout})
	}
	return frontmatter(append(fm, kvs...)) + b, nil
}

// layoutBody is a starting body for a page with its own layout.
func layoutBody(layout, title string) string {
	if layout == "slides" {
		return "# " + title + "\n\nWhat this is, in one line.\n\nNote: Say hello and why this matters.\n\n---\n\n## The problem\n\n- What is hard today\n- Who feels it\n\n---\n\n## The idea\n\n- What it does\n- Why it works\n\n---\n\n## What you get\n\n- The first result\n- The next step\n\n---\n\n## Try it\n\nWhere to start.\n"
	}
	return "# " + title + "\n"
}
