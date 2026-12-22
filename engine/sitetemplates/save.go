package sitetemplates

// zenmd blueprint save: a folder in use becomes a blueprint (specs/engine/templates-blueprints,
// "Making your own blueprint"). The sections come from the links of the folder's home page, the page
// template of each from the folder's own path rules (.zenmd.yml templates:), the folder's page
// templates are copied, and the pages are kept as starting pages (all of them by default).
//
// A kept page is a starting page of its section, so a new folder gets it written from the page template's
// skeleton (what the generator does for every blueprint). Its text is not copied: a blueprint holds the
// structure of a folder, not its content.
//
// The folder is only read, with no link followed: a link in the folder is skipped, and a home page that is a
// link is refused. The one thing written is the new blueprint folder, in the blueprints folder.

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// SaveOptions says which pages are kept as starting pages. With KeepSet false every page of every
// section is kept; with it true only the pages listed in Keep (slash paths from the folder, such as
// "tutorials/first-steps.md"), and none when Keep is empty.
type SaveOptions struct {
	KeepSet bool
	Keep    []string
}

// SaveResult is what Save made.
type SaveResult struct {
	Dir       string   // the new blueprint folder
	Sections  int      // sections made from the home page's links
	Pages     int      // starting pages kept
	Templates []string // the folder's own page templates, copied
	Notes     []string // what was left out, and why
}

const (
	maxHomeBytes     = 1 << 20
	maxPagesPerSect  = 200
	maxSavedSections = 100
	maxSavedTemplate = 256 << 10
	maxSavedCopies   = 64
)

// readRegular reads the file p when it is a regular file (never a link) of at most max bytes.
func readRegular(p string, max int64) ([]byte, error) {
	fi, err := os.Lstat(p)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file (links are not followed)", filepath.Base(p))
	}
	if fi.Size() > max {
		return nil, fmt.Errorf("%s is too large", filepath.Base(p))
	}
	return os.ReadFile(p)
}

// realDir reports whether p is a folder and not a link.
func realDir(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.IsDir()
}

// homeOf finds a folder's own page, index.md and then README.md, never through a link. "" when there is none.
func homeOf(dir string) (string, error) {
	for _, name := range []string{"index.md", "README.md"} {
		fi, err := os.Lstat(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		if !fi.Mode().IsRegular() {
			return "", fmt.Errorf("%s is not a regular file (links are not followed)", name)
		}
		return name, nil
	}
	return "", nil
}

// splitFront separates a page's frontmatter fields from its text.
func splitFront(data []byte) (map[string]any, string) {
	s := strings.TrimPrefix(string(data), "\xEF\xBB\xBF")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	if !strings.HasPrefix(s, "---\n") {
		return nil, s
	}
	rest := "\n" + s[4:]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return nil, s
	}
	fields := map[string]any{}
	if err := yaml.Unmarshal([]byte(rest[:end]), &fields); err != nil {
		fields = nil
	}
	body := rest[end+4:]
	if i := strings.IndexByte(body, '\n'); i >= 0 {
		body = body[i+1:]
	} else {
		body = ""
	}
	return fields, body
}

func fmString(fm map[string]any, key string) string {
	if v, ok := fm[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

var (
	listLinkRE = regexp.MustCompile(`^(?:[-*+]|\d{1,3}[.)])\s+\[([^\]]*)\]\(([^)]*)\)`)
	h1RE       = regexp.MustCompile(`(?m)^#[ \t]+(.+?)[ \t#]*$`)
	slugRE     = regexp.MustCompile(`[^a-z0-9]+`)
)

// link is a top-level list link of a page.
type link struct{ text, target string }

// topLinks are the links that start a list item at the left margin of the page, in order. Code blocks are left out.
func topLinks(body string) []link {
	var out []link
	fenced := false
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(strings.TrimLeft(line, " "), "```") || strings.HasPrefix(strings.TrimLeft(line, " "), "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if m := listLinkRE.FindStringSubmatch(line); m != nil {
			out = append(out, link{strings.TrimSpace(m[1]), m[2]})
		}
	}
	return out
}

// localTarget turns a link destination into a clean slash path inside the folder; ok is false for an external,
// absolute, empty or outside link.
func localTarget(dest string) (string, bool) {
	dest = strings.TrimSpace(dest)
	if strings.HasPrefix(dest, "<") {
		if i := strings.Index(dest, ">"); i > 0 {
			dest = dest[1:i]
		}
	} else if i := strings.IndexAny(dest, " \t"); i >= 0 {
		dest = dest[:i] // a title after the destination
	}
	if i := strings.IndexAny(dest, "#?"); i >= 0 {
		dest = dest[:i]
	}
	if dest == "" || strings.Contains(dest, "://") || strings.HasPrefix(dest, "mailto:") || strings.HasPrefix(dest, "/") || strings.HasPrefix(dest, "\\") {
		return "", false
	}
	if u, err := url.PathUnescape(dest); err == nil {
		dest = u
	}
	slash := strings.HasSuffix(dest, "/")
	c := path.Clean(strings.ReplaceAll(dest, "\\", "/"))
	if c == "." || c == ".." || strings.HasPrefix(c, "../") || strings.ContainsRune(c, 0) || strings.Contains(c, "{{") || strings.Contains(c, "}}") {
		return "", false
	}
	if slash {
		c += "/"
	}
	return c, true
}

// cleanText is s on one line, with no placeholders, for a title.
func cleanText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = strings.NewReplacer("{{", "{", "}}", "}").Replace(s)
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200])
	}
	return s
}

func slugify(s string) string {
	s = strings.Trim(slugRE.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if len(s) > 60 {
		s = strings.Trim(s[:60], "-")
	}
	return s
}

// ruleList is a folder's .zenmd.yml templates: path rules, in file order.
type ruleList []struct{ pattern, name string }

// readConfig reads the layout: and the templates: rules of a folder's .zenmd.yml (never through a link).
func readConfig(dir string) (layout string, rules ruleList) {
	data, err := readRegular(filepath.Join(dir, ".zenmd.yml"), 1<<20)
	if err != nil {
		return "", nil
	}
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return "", nil
	}
	m := doc.Content[0]
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i].Value, m.Content[i+1]
		switch {
		case k == "layout" && v.Kind == yaml.ScalarNode && idRE.MatchString(v.Value):
			layout = v.Value
		case k == "templates" && v.Kind == yaml.MappingNode:
			for j := 0; j+1 < len(v.Content); j += 2 {
				if n := v.Content[j+1]; n.Kind == yaml.ScalarNode && pageIDRE.MatchString(n.Value) {
					rules = append(rules, struct{ pattern, name string }{v.Content[j].Value, n.Value})
				}
			}
		}
	}
	return layout, rules
}

// globRE turns a path pattern (** crosses folders, * does not) into a regexp.
func globRE(p string) *regexp.Regexp {
	var b strings.Builder
	b.WriteString("^")
	for i := 0; i < len(p); i++ {
		switch {
		case strings.HasPrefix(p[i:], "**/"):
			b.WriteString("(?:.*/)?")
			i += 2
		case strings.HasPrefix(p[i:], "**"):
			b.WriteString(".*")
			i++
		case p[i] == '*':
			b.WriteString("[^/]*")
		case p[i] == '?':
			b.WriteString("[^/]")
		default:
			b.WriteString(regexp.QuoteMeta(string(p[i])))
		}
	}
	b.WriteString("$")
	re, err := regexp.Compile(b.String())
	if err != nil {
		return regexp.MustCompile(`$^`)
	}
	return re
}

// templateFor is the page template of the first rule that matches the page p ("" for none).
func (r ruleList) templateFor(p string) string {
	for _, x := range r {
		if globRE(x.pattern).MatchString(p) {
			return x.name
		}
	}
	return ""
}

// sketch is what a folder says about its blueprint.
type sketch struct {
	layout      string
	home        Home
	sections    []Section
	pageCount   int
	notes       []string
	ownTemplate []string // ids of the folder's .zen/templates, in name order
}

// sketchFolder reads folder: its home page, the sections its links name, their templates and pages.
func sketchFolder(folder string, o SaveOptions) (*sketch, error) {
	homeName, err := homeOf(folder)
	if err != nil {
		return nil, err
	}
	if homeName == "" {
		return nil, errors.New("the folder has no home page (index.md, or README.md) to build the sections from")
	}
	data, err := readRegular(filepath.Join(folder, homeName), maxHomeBytes)
	if err != nil {
		return nil, err
	}
	fm, body := splitFront(data)
	sk := &sketch{}
	var rules ruleList
	sk.layout, rules = readConfig(folder)
	sk.home = Home{Title: "{{title}}"}
	if t := fmString(fm, "template"); idRE.MatchString(t) {
		sk.home.Template = t
	}
	keep := map[string]bool{}
	for _, k := range o.Keep {
		keep[path.Clean(strings.ReplaceAll(k, "\\", "/"))] = true
	}
	used := map[string]bool{}
	ids := map[string]bool{}
	for _, l := range topLinks(body) {
		if len(sk.sections) >= maxSavedSections {
			sk.notes = append(sk.notes, fmt.Sprintf("only the first %d links of the home page became sections", maxSavedSections))
			break
		}
		target, ok := localTarget(l.target)
		if !ok {
			continue
		}
		s := Section{}
		switch dir := strings.HasSuffix(target, "/"); {
		case dir || realDir(filepath.Join(folder, filepath.FromSlash(target))):
			s.Folder = strings.TrimSuffix(target, "/")
		case strings.EqualFold(path.Base(target), "index.md") || strings.EqualFold(path.Base(target), "README.md"):
			if d := path.Dir(target); d != "." {
				s.Folder = d
			}
		case strings.HasSuffix(strings.ToLower(target), ".md"):
			s.File = target
		}
		if (s.Folder == "") == (s.File == "") {
			continue // the home itself, or something that is not a page
		}
		key := s.Folder + s.File
		if used[key] {
			continue
		}
		used[key] = true
		if s.Folder != "" {
			if !realDir(filepath.Join(folder, filepath.FromSlash(s.Folder))) || !safeRel(s.Folder) {
				sk.notes = append(sk.notes, fmt.Sprintf("%q is not a folder here, so it is not a section", l.target))
				continue
			}
		} else if fi, err := os.Lstat(filepath.Join(folder, filepath.FromSlash(s.File))); err != nil || !fi.Mode().IsRegular() || !safeRel(s.File) {
			sk.notes = append(sk.notes, fmt.Sprintf("%q is not a page here, so it is not a section", l.target))
			continue
		}
		base := s.Folder
		if s.File != "" {
			base = strings.TrimSuffix(s.File, path.Ext(s.File))
		}
		s.ID = slugify(path.Base(base))
		if s.ID == "" || (s.ID[0] >= '0' && s.ID[0] <= '9') {
			s.ID = "s-" + s.ID
		}
		for n := 2; ids[s.ID]; n++ {
			s.ID = fmt.Sprintf("%s-%d", strings.TrimSuffix(s.ID, fmt.Sprintf("-%d", n-1)), n)
		}
		ids[s.ID] = true
		s.Title = cleanText(l.text)
		if s.Title == "" {
			s.Title = cleanText(path.Base(base))
		}
		if s.File != "" {
			s.Template = rules.templateFor(s.File)
			sk.sections = append(sk.sections, s)
			continue
		}
		s.Template = rules.templateFor(s.Folder + "/x.md")
		sk.indexOf(folder, &s)
		sk.pagesOf(folder, &s, o, keep)
		sk.sections = append(sk.sections, s)
	}
	if len(sk.sections) == 0 {
		return nil, fmt.Errorf("the home page (%s) has no list of links to sections: a line such as \"- [Tutorials](tutorials/index.md)\" makes a section", homeName)
	}
	sk.ownTemplate = ownTemplates(folder, &sk.notes)
	return sk, nil
}

// indexOf reads how a section's own index page is made: its page template (a layout becomes a template), its nav sort.
func (sk *sketch) indexOf(folder string, s *Section) {
	name, err := homeOf(filepath.Join(folder, filepath.FromSlash(s.Folder)))
	if err != nil || name == "" {
		return
	}
	data, err := readRegular(filepath.Join(folder, filepath.FromSlash(s.Folder), name), maxHomeBytes)
	if err != nil {
		return
	}
	fm, _ := splitFront(data)
	switch t, layout := fmString(fm, "template"), fmString(fm, "layout"); {
	case idRE.MatchString(t):
		s.Index.Template = t
	case layout == "glossary":
		s.Index.Template = GlossaryIndexTemplate
	case layout != "" && layout != "landing":
		sk.notes = append(sk.notes, fmt.Sprintf("%s: the index uses the layout %s; the blueprint's index uses the page template %s instead", s.Folder, layout, DefaultIndexTemplate))
	}
	if nav, ok := fm["nav"].(map[string]any); ok {
		if sort, _ := nav["sort"].(string); orders[sort] {
			s.Order = sort
		}
	}
}

// pagesOf lists the pages of a section's folder as starting pages: the ones its index links first, then the rest by name.
func (sk *sketch) pagesOf(folder string, s *Section, o SaveOptions, keep map[string]bool) {
	dir := filepath.Join(folder, filepath.FromSlash(s.Folder))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	have := map[string]bool{}
	for _, e := range entries {
		n := e.Name()
		if e.Type().IsRegular() && strings.HasSuffix(strings.ToLower(n), ".md") && !strings.HasPrefix(n, ".") &&
			!strings.EqualFold(n, "index.md") && !strings.EqualFold(n, "README.md") && !strings.Contains(n, "{{") && safeRel(n) {
			have[n] = true
		}
	}
	var order []string
	if name, _ := homeOf(dir); name != "" {
		if data, err := readRegular(filepath.Join(dir, name), maxHomeBytes); err == nil {
			_, body := splitFront(data)
			for _, l := range topLinks(body) {
				if t, ok := localTarget(l.target); ok && have[t] {
					order = append(order, t)
					delete(have, t)
				}
			}
		}
	}
	var rest []string
	for n := range have {
		rest = append(rest, n)
	}
	sort.Strings(rest)
	for _, n := range append(order, rest...) {
		if o.KeepSet && !keep[s.Folder+"/"+n] {
			continue
		}
		if len(s.Pages) >= maxPagesPerSect {
			sk.notes = append(sk.notes, fmt.Sprintf("%s: only the first %d pages are kept", s.Folder, maxPagesPerSect))
			break
		}
		data, err := readRegular(filepath.Join(dir, n), maxHomeBytes)
		if err != nil {
			continue
		}
		fm, body := splitFront(data)
		p := Page{File: n, Title: fmString(fm, "title")}
		if p.Title == "" {
			if m := h1RE.FindStringSubmatch(body); m != nil {
				p.Title = m[1]
			}
		}
		if p.Title = cleanText(p.Title); p.Title == "" {
			p.Title = cleanText(strings.TrimSuffix(n, path.Ext(n)))
		}
		switch t, layout := fmString(fm, "template"), fmString(fm, "layout"); {
		case idRE.MatchString(t) && t != s.Template:
			p.Template = t
		case t == "false" && layout != "" && idRE.MatchString(layout):
			p.Layout = layout
		}
		s.Pages = append(s.Pages, p)
		sk.pageCount++
	}
}

// ownTemplates are the ids of the folder's own .zen/templates, which are not read through links.
func ownTemplates(folder string, notes *[]string) []string {
	dir := filepath.Join(folder, ".zen", "templates")
	if !realDir(filepath.Join(folder, ".zen")) || !realDir(dir) {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var ids []string
	for _, e := range entries {
		id := strings.TrimSuffix(e.Name(), ".yml")
		switch {
		case !strings.HasSuffix(e.Name(), ".yml") || !pageIDRE.MatchString(id):
		case !e.Type().IsRegular():
			*notes = append(*notes, fmt.Sprintf("the page template %s is a link, so it was not copied", e.Name()))
		case len(ids) >= maxSavedCopies:
		default:
			ids = append(ids, id)
		}
	}
	return ids
}

func q(s string) string { return strconv.Quote(s) }

// manifest writes the sketch as a blueprint.yml; templates, when not empty, is the templates: list.
func (sk *sketch) manifest(id, folderName string, templates []string) string {
	var b strings.Builder
	name := strings.ToUpper(id[:1]) + strings.ReplaceAll(id[1:], "-", " ")
	fmt.Fprintf(&b, "# Saved from the folder %s. Edit it, then try it: zenmd blueprint check %s\n", cleanText(folderName), id)
	fmt.Fprintf(&b, "id: %s\nname: %s\ndescription: %s\nversion: 1.0.0\norder: 100\n\n", id, q(name), q("Saved from "+cleanText(folderName)))
	b.WriteString("ask:\n  title:  { label: Site title, default: \"{{folder}}\" }\n  author: { label: Author, default: \"{{user}}\" }\n\n")
	if sk.layout != "" {
		fmt.Fprintf(&b, "layout: %s\n\n", sk.layout)
	}
	b.WriteString("home:\n  title: \"{{title}}\"\n")
	if sk.home.Template != "" {
		fmt.Fprintf(&b, "  template: %s\n", sk.home.Template)
	}
	b.WriteString("\nsections:\n")
	for _, s := range sk.sections {
		fmt.Fprintf(&b, "  - id: %s\n    title: %s\n", s.ID, q(s.Title))
		if s.File != "" {
			fmt.Fprintf(&b, "    file: %s\n", q(s.File))
		} else {
			fmt.Fprintf(&b, "    folder: %s\n", q(s.Folder))
		}
		if s.Template != "" {
			fmt.Fprintf(&b, "    template: %s\n", s.Template)
		}
		if s.Index.Template != "" {
			fmt.Fprintf(&b, "    index: { template: %s }\n", s.Index.Template)
		}
		if s.Order != "" {
			fmt.Fprintf(&b, "    order: %s\n", s.Order)
		}
		if len(s.Pages) > 0 {
			b.WriteString("    pages:\n")
			for _, p := range s.Pages {
				fmt.Fprintf(&b, "      - { file: %s, title: %s", q(p.File), q(p.Title))
				if p.Template != "" {
					fmt.Fprintf(&b, ", template: %s", p.Template)
				}
				if p.Layout != "" {
					fmt.Fprintf(&b, ", layout: %s", p.Layout)
				}
				b.WriteString(" }\n")
			}
		}
	}
	if len(templates) > 0 {
		fmt.Fprintf(&b, "\n# Page templates copied into the new folder's .zen/templates\ntemplates: [%s]\n", strings.Join(templates, ", "))
	}
	return b.String()
}

// Save makes the blueprint id from folder in the blueprints folder of dir (the templates folder, as
// BlueprintsDir takes it): <dir>/blueprints/<id>. It refuses an id that is not lower case letters, digits and -
// starting with a letter, and an id that is already there, and it never overwrites. builtins is not used yet.
func Save(dir string, builtins fs.FS, id, folder string, o SaveOptions) (SaveResult, error) {
	_ = builtins
	if !newIDRE.MatchString(id) {
		return SaveResult{}, fmt.Errorf("the id %q must use lower case letters, digits and -, and start with a letter", id)
	}
	if dir == "" {
		return SaveResult{}, errors.New("there is no blueprints folder")
	}
	abs, err := filepath.Abs(folder)
	if err != nil {
		return SaveResult{}, err
	}
	if fi, err := os.Stat(abs); err != nil || !fi.IsDir() {
		return SaveResult{}, fmt.Errorf("%s is not a folder", folder)
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	if tdir, err := filepath.EvalSymlinks(dir); err == nil {
		dir = tdir
	}
	if rel, err := filepath.Rel(dir, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return SaveResult{}, errors.New("choose a folder outside the templates folder")
	}
	sites := BlueprintsDir(dir)
	dest := filepath.Join(sites, id)
	if _, err := os.Lstat(dest); err == nil {
		return SaveResult{}, fmt.Errorf("%s already exists in the blueprints folder", id)
	}
	sk, err := sketchFolder(abs, o)
	if err != nil {
		return SaveResult{}, err
	}
	// The page templates the blueprint uses and does not ship are listed, so a new folder gets a copy of them.
	check := func(templates []string) (Template, error) {
		t, err := ParseManifest([]byte(sk.manifest(id, filepath.Base(abs), templates)))
		if err != nil {
			return t, fmt.Errorf("the folder cannot be made a blueprint: %w", err)
		}
		return t, nil
	}
	t, err := check(nil)
	if err != nil {
		return SaveResult{}, err
	}
	var templates []string
	add := func(id string) {
		for _, x := range templates {
			if x == id {
				return
			}
		}
		templates = append(templates, id)
	}
	for _, x := range sk.ownTemplate {
		add(x)
	}
	for _, x := range t.Used() {
		if x != DefaultHomeTemplate && x != DefaultIndexTemplate {
			add(x)
		}
	}
	sort.Strings(templates)
	text := sk.manifest(id, filepath.Base(abs), templates)
	if _, err := check(templates); err != nil {
		return SaveResult{}, err
	}

	if err := os.MkdirAll(sites, 0o755); err != nil {
		return SaveResult{}, err
	}
	tmp, err := os.MkdirTemp(sites, ".tmp-save-")
	if err != nil {
		return SaveResult{}, err
	}
	defer os.RemoveAll(tmp)
	if err := os.WriteFile(filepath.Join(tmp, ManifestFile), []byte(text), 0o644); err != nil {
		return SaveResult{}, err
	}
	var copied []string
	if len(sk.ownTemplate) > 0 {
		if err := os.MkdirAll(filepath.Join(tmp, ".zen", "templates"), 0o755); err != nil {
			return SaveResult{}, err
		}
		for _, x := range sk.ownTemplate {
			data, err := readRegular(filepath.Join(abs, ".zen", "templates", x+".yml"), maxSavedTemplate)
			if err != nil {
				sk.notes = append(sk.notes, fmt.Sprintf("the page template %s was not copied: %v", x, err))
				continue
			}
			if err := os.WriteFile(filepath.Join(tmp, ".zen", "templates", x+".yml"), bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF")), 0o644); err != nil {
				return SaveResult{}, err
			}
			copied = append(copied, x)
		}
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return SaveResult{}, err
	}
	if err := os.Rename(tmp, dest); err != nil {
		return SaveResult{}, err
	}
	return SaveResult{Dir: dest, Sections: len(sk.sections), Pages: sk.pageCount, Templates: copied, Notes: sk.notes}, nil
}
