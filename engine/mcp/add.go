package mcp

// Adding a page (engine/mcp-add-page): page_templates and add_page. They are listed only with --allow-add or the
// folder's mcp.add: true. add_page turns the client's JSON into the answer an import agent would give and hands it to
// engine/pageimport, so a page added here is checked and saved exactly as New from Photo or File… does it. Nothing
// is ever replaced or deleted.

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // the header of a JPEG
	_ "image/png"  // the header of a PNG
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/pageimport"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/session"
	"github.com/zenmark-org/zenmd/engine/sitetemplates"
	"github.com/zenmark-org/zenmd/engine/structure"
)

const (
	maxImages      = 4
	maxImageBytes  = 10 << 20 // all the images of one call, decoded
	maxImagePixels = 40_000_000
	maxAddPictures = 12
	maxFrontYAML   = 32 << 10 // pageimport reads no more
	// maxAddLine is the longest request line while adding is on: the images come as base64 in the line.
	maxAddLine = 15 << 20
)

const addInstructions = " To add a page (such as a recipe from a screenshot): call page_templates, then add_page with a " +
	"template, a category and the page. add_page only makes new files; it never changes or deletes one."

// AddOptions is what adding pages needs from the command: the build's page templates and plugins (engine packages
// don't import builtins), and config.yml.
type AddOptions struct {
	Allow         bool // --allow-add
	PageTemplates fs.FS
	Plugins       *plugins.Registry
	GlobalPath    string
}

// Option changes what Serve does.
type Option func(*server)

// WithAdd gives the server what it needs to add pages. They are added only with o.Allow or the folder's mcp.add: true.
func WithAdd(o AddOptions) Option {
	return func(sv *server) {
		if o.Allow || folderAllowsAdd(sv.root) {
			sv.add = &o
		}
	}
}

// folderAllowsAdd is mcp.add of the folder's own settings file (config.yml cannot turn it on for every folder).
func folderAllowsAdd(root string) bool {
	m, _ := config.Load("", root).Extra["mcp"].(map[string]any)
	on, _ := m["add"].(bool)
	return on
}

type (
	templatesArgs struct{}
	addArgs       struct {
		Template, Category string
		Page               *addPage
		Images             []addImage
		Pictures           []addPicture
	}
	addPage struct {
		Fields map[string]any
		Body   string
		Unsure []string
	}
	addImage struct {
		Data, Type string
	}
	addPicture struct {
		Image int
		Box   []float64
		Role  string
		Step  int
		Alt   string
	}
)

func arr(items map[string]any, desc string) map[string]any {
	return map[string]any{"type": "array", "items": items, "description": desc}
}

var addTools = []*tool{
	{
		Name: "page_templates", Title: "The templates for new pages",
		Description: "List the page templates a new page can be made from, each with its fields, headings, skeleton, block syntax and the categories it can go in. Call it before add_page.",
		Schema:      schema(map[string]any{}),
		args:        func() any { return &templatesArgs{} },
		run:         (*server).pageTemplates,
	},
	{
		Name: "add_page", Title: "Add a page", writes: true,
		Description: "Add one new page from a template, such as a recipe read from a screenshot. Write only what the source says: copy amounts, units and times as written, keep its language, leave out what is not there and name under page.unsure what you could not read well. " +
			"page.fields are the template's fields; page.body is markdown that starts with \"# Title\" and uses the template's headings, with no HTML, links or pictures of its own. " +
			"Pictures of the dish or of a step go in images (at most 4, 10 MB in all, base64 JPEG, PNG or WebP) and pictures (which part of which image, and its role). No file is changed or deleted; a name that is taken gets -2.",
		Schema: schema(map[string]any{
			"template": str("a template id from page_templates"),
			"category": str("a category path from page_templates, such as recipes/soups"),
			"page": schema(map[string]any{
				"fields": map[string]any{"type": "object", "description": "the template's fields, with title"},
				"body":   str("the markdown of the page, starting with # Title"),
				"unsure": arr(map[string]any{"type": "string"}, "what you could not read well"),
			}, "body"),
			"images": arr(schema(map[string]any{
				"data": str("the image, base64"),
				"type": map[string]any{"type": "string", "enum": []string{"image/jpeg", "image/png", "image/webp"}},
			}, "data", "type"), "the images the pictures are cut from"),
			"pictures": arr(schema(map[string]any{
				"image": map[string]any{"type": "integer", "description": "the image, counted from 0"},
				"box":   arr(map[string]any{"type": "number"}, "left, top, width, height, each 0 to 1 of the image; leave it out for the whole image"),
				"role":  map[string]any{"type": "string", "enum": []string{pageimport.RoleCover, pageimport.RoleStep}},
				"step":  map[string]any{"type": "integer", "description": "for a step picture, the number of the step"},
				"alt":   str("a few words on what it shows"),
			}, "image", "role"), "at most 12 pictures"),
		}, "template", "category", "page"),
		args: func() any { return &addArgs{} },
		run:  (*server).addPage,
	},
}

func (sv *server) importOptions(template string) pageimport.Options {
	return pageimport.Options{Root: sv.root, Template: template, PageTemplates: sv.add.PageTemplates,
		Plugins: sv.add.Plugins, GlobalPath: sv.add.GlobalPath}
}

// ruleTemplates are the templates the folder's path rules use, in the rules' order: only these add pages.
func (sv *server) ruleTemplates() []string {
	known := pageimport.Templates(sv.importOptions(""))
	var out []string
	for _, r := range config.Load(sv.add.GlobalPath, sv.root).TemplateRules() {
		if !slices.Contains(out, r.Name) && slices.ContainsFunc(known, func(t pageimport.TemplateInfo) bool { return t.ID == r.Name }) {
			out = append(out, r.Name)
		}
	}
	return out
}

type fieldOut struct {
	Name     string   `json:"name"`
	Type     string   `json:"type,omitempty"`
	Required bool     `json:"required"`
	Default  string   `json:"default,omitempty"`
	Choices  []string `json:"choices,omitempty"`
}

type pluginOut struct {
	ID      string   `json:"id"`
	Summary string   `json:"summary"`
	Syntax  []string `json:"syntax"`
}

type templateOut struct {
	ID         string              `json:"id"`
	Name       string              `json:"name"`
	Fields     []fieldOut          `json:"fields"`
	Headings   []string            `json:"headings"`
	Hint       string              `json:"hint,omitempty"`
	Skeleton   string              `json:"skeleton"`
	Plugins    []pluginOut         `json:"plugins"`
	Categories []pageimport.Folder `json:"categories"`
}

func (sv *server) pageTemplates(any) (string, any, error) {
	dir := ""
	if gp := sv.add.GlobalPath; gp != "" {
		dir, _ = config.Load(gp, "").TemplatesDir(filepath.Dir(gp))
	}
	list, _ := sitetemplates.ListPages(dir, sv.add.PageTemplates, sv.root)
	out := []templateOut{}
	for _, id := range sv.ruleTemplates() {
		i := slices.IndexFunc(list, func(p sitetemplates.PageTemplate) bool { return p.ID == id })
		if i < 0 {
			continue
		}
		p := list[i]
		data, _, ok := sitetemplates.FindPage(dir, sv.add.PageTemplates, sv.root, id)
		if !ok {
			continue
		}
		checks, err := structure.Parse(id, data)
		if err != nil {
			continue
		}
		t := templateOut{ID: id, Name: p.Name, Fields: []fieldOut{}, Headings: []string{}, Hint: p.ImportHint,
			Skeleton: p.Skeleton, Plugins: []pluginOut{}, Categories: []pageimport.Folder{}}
		for _, f := range p.Fields {
			// Pictures are passed as pictures, and the layout's options are the template's own.
			if f.Type == "image" || strings.HasPrefix(f.Name, "layoutOptions.") {
				continue
			}
			t.Fields = append(t.Fields, fieldOut{f.Name, f.Type, f.Required, f.Default, checks.Fields[f.Name].Enum})
		}
		for _, e := range checks.Structure {
			if (e.Kind == "section" || e.Kind == "heading") && e.Text != "" {
				t.Headings = append(t.Headings, e.Text)
			}
		}
		if sv.add.Plugins != nil {
			for _, m := range sv.add.Plugins.All() {
				if !slices.Contains(p.Plugins, m.ID) {
					continue
				}
				po := pluginOut{ID: m.ID, Summary: m.Help.Summary, Syntax: []string{}}
				for _, s := range m.Help.Snippets[:min(2, len(m.Help.Snippets))] {
					po.Syntax = append(po.Syntax, plugins.Fences(s.Markdown))
				}
				t.Plugins = append(t.Plugins, po)
			}
		}
		folders, err := pageimport.Folders(sv.importOptions(id))
		if err != nil {
			return "", nil, errors.New("The categories could not be read.")
		}
		t.Categories = append(t.Categories, folders...)
		out = append(out, t)
	}
	return listed(len(out), func(n int) any {
		return map[string]any{"templates": out[:n], "total": len(out), "truncated": n < len(out)}
	})
}

type addOut struct {
	Path     string       `json:"path"`
	Pictures []string     `json:"pictures"`
	Notes    []string     `json:"notes"`
	Problems []problemOut `json:"problems"`
}

func (sv *server) addPage(a any) (string, any, error) {
	in := a.(*addArgs)
	rules := sv.ruleTemplates()
	if len(rules) == 0 {
		return "", nil, errors.New("This folder has no path rule that gives a page template (templates: in .zenmd.yml), so no page can be added.")
	}
	if !slices.Contains(rules, in.Template) {
		return "", nil, fmt.Errorf("%q is not a template of this folder. The templates are: %s", in.Template, strings.Join(rules, ", "))
	}
	o := sv.importOptions(in.Template)
	folders, err := pageimport.Folders(o)
	if err != nil {
		return "", nil, errors.New("The categories could not be read.")
	}
	if len(folders) == 0 {
		return "", nil, errors.New("This template has no category: a folder with an index.md under its part of the site.")
	}
	o.Folder = strings.TrimSuffix(in.Category, "/")
	if !slices.ContainsFunc(folders, func(f pageimport.Folder) bool { return f.Path == o.Folder }) {
		return "", nil, &pageimport.OffList{Folder: fmt.Sprintf("%q", in.Category), Folders: folders}
	}

	tmp, err := os.MkdirTemp("", "zenmd-add-")
	if err != nil {
		return "", nil, errors.New("The page could not be prepared.")
	}
	defer os.RemoveAll(tmp)
	if o.Files, err = writeImages(tmp, in); err != nil {
		return "", nil, err
	}
	d, files, page, err := buildPage(o, in)
	if err != nil {
		return "", nil, imageNames(err.Error(), len(in.Images))
	}
	saved, err := pageimport.Save(o, d)
	if err != nil {
		return "", nil, imageNames("Nothing was added: "+err.Error(), len(in.Images))
	}
	out := addOut{Path: saved, Pictures: []string{}, Notes: []string{}, Problems: []problemOut{}}
	if saved == page { // else another program took the name in between, and the names are not these
		for _, f := range files {
			if f.Path != page {
				out.Pictures = append(out.Pictures, f.Path)
			}
		}
	}
	out.Problems = sv.problemsOf(saved, out.Problems)
	for _, c := range d.Check {
		if !slices.ContainsFunc(out.Problems, func(p problemOut) bool { return p.Message == c }) {
			out.Notes = append(out.Notes, note(c, len(in.Images)))
		}
	}
	body, _ := json.Marshal(out)
	return capText(string(body)), json.RawMessage(body), nil
}

// problemsOf is what zenmd check finds on the page rel.
func (sv *server) problemsOf(rel string, out []problemOut) []problemOut {
	rep, err := session.CheckFolder(session.SiteEnv{GlobalPath: sv.add.GlobalPath, Version: Version}, session.CheckOptions{Dir: sv.root})
	if err != nil {
		return out
	}
	for _, r := range rep.Results {
		if r.Path != rel {
			continue
		}
		for _, p := range r.Problems {
			out = append(out, problemOut{r.Path, p.Line, p.Severity, p.Rule, strings.Join(strings.Fields(p.Message), " "), p.Fix})
		}
	}
	return out
}

// buildPage is the way into engine/pageimport: the draft of the page as the import builds it, and what Save will
// write. o.Files are the call's images on disk (or one name that is never read, when there is none).
func buildPage(o pageimport.Options, in *addArgs) (pageimport.Draft, []pageimport.File, string, error) {
	o.Cache = &pageimport.Cache{}
	// The problems are asked for once, after the page is written.
	o.Problems = func(string, string) []string { return nil }
	answer, err := answerFor(o, in)
	if err != nil {
		return pageimport.Draft{}, nil, "", err
	}
	d, err := pageimport.Parse(o, answer)
	if err != nil {
		if strings.HasPrefix(err.Error(), "No ") {
			err = errors.New("The page has no text under its title.")
		}
		return d, nil, "", err
	}
	page, files, err := pageimport.Files(o, d)
	return d, files, page, err
}

// answerFor writes the call as the answer of an import agent: frontmatter, then the body. Each value is one line of
// JSON, which is YAML, so no value can end the frontmatter or add a key.
func answerFor(o pageimport.Options, in *addArgs) (string, error) {
	body := strings.TrimLeft(strings.ReplaceAll(in.Page.Body, "\r\n", "\n"), "\uFEFF \t\n")
	if utf8.RuneCountInString(body) > pageimport.MaxTextFile {
		return "", errors.New("The body is longer than 48,000 characters.")
	}
	// A page starts with its title, so nothing in the body can be read as the page's frontmatter.
	if !strings.HasPrefix(body, "# ") && hasTitle(body) {
		return "", errors.New("The body must start with its \"# Title\" line.")
	}

	list, _ := sitetemplates.ListPages(templatesDirOf(o.GlobalPath), o.PageTemplates, o.Root)
	names := []string{"title"}
	for _, p := range list {
		if p.ID == o.Template {
			for _, f := range p.Fields {
				if f.Name != "title" && f.Type != "image" && !strings.HasPrefix(f.Name, "_") {
					names = append(names, f.Name)
				}
			}
		}
	}

	var b strings.Builder
	line := func(key string, v any) error {
		var j bytes.Buffer
		enc := json.NewEncoder(&j)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(v); err != nil {
			return errors.New("A field of the page is not a value.")
		}
		b.WriteString(key + ": " + j.String())
		return nil
	}
	for _, n := range names {
		if v, ok := in.Page.Fields[n]; ok {
			if err := line(n, v); err != nil {
				return "", err
			}
		}
	}
	unsure := append([]string{}, in.Page.Unsure...)
	var unknown []string
	for k := range in.Page.Fields {
		if !slices.Contains(names, k) && !strings.HasPrefix(k, "_") {
			unknown = append(unknown, k)
		}
	}
	slices.Sort(unknown)
	for _, k := range unknown[:min(10, len(unknown))] {
		unsure = append(unsure, fmt.Sprintf("%q is not a field you can set, so it was left out", k))
	}
	for i := range len(in.Images) {
		if !slices.ContainsFunc(in.Pictures, func(p addPicture) bool { return p.Image == i }) {
			unsure = append(unsure, fmt.Sprintf("image %d has no picture, so it was not used", i))
		}
	}
	if err := line("_unsure", unsure); err != nil {
		return "", err
	}
	// Always given, so that nothing else is read as the list of pictures.
	pictures := []map[string]any{}
	for _, p := range in.Pictures {
		box := p.Box
		if box == nil {
			box = []float64{0, 0, 1, 1}
		}
		alt := []rune(p.Alt)
		pictures = append(pictures, map[string]any{"photo": p.Image, "box": box, "role": p.Role, "step": p.Step, "alt": string(alt[:min(200, len(alt))])})
	}
	if err := line("_pictures", pictures); err != nil {
		return "", err
	}
	if b.Len() > maxFrontYAML {
		return "", errors.New("The fields are longer than 32 KB.")
	}
	return "---\n" + b.String() + "---\n" + body, nil
}

// hasTitle reports whether a line of body outside a code fence is a "# " heading, as Parse looks for one.
func hasTitle(body string) bool {
	fence := ""
	for _, l := range strings.Split(body, "\n") {
		t := strings.TrimSpace(l)
		switch {
		case fence != "":
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
		case strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~"):
			fence = t[:3]
		case strings.HasPrefix(l, "# "):
			return true
		}
	}
	return false
}

func templatesDirOf(globalPath string) string {
	if globalPath == "" {
		return ""
	}
	dir, _ := config.Load(globalPath, "").TemplatesDir(filepath.Dir(globalPath))
	return dir
}

// writeImages checks the call's images, all before any is decoded, and writes them into dir, where pageimport reads
// them as it reads chosen photos.
func writeImages(dir string, in *addArgs) ([]string, error) {
	switch {
	case len(in.Images) > maxImages:
		return nil, errors.New("A call takes at most 4 images.")
	case len(in.Pictures) > maxAddPictures:
		return nil, errors.New("A page takes at most 12 pictures.")
	case len(in.Pictures) > 0 && len(in.Images) == 0:
		return nil, errors.New("There is no image for the pictures: give it in images.")
	}
	for _, p := range in.Pictures {
		if p.Box != nil && len(p.Box) != 4 {
			return nil, errors.New("A box is four numbers: left, top, width and height.")
		}
	}
	if len(in.Images) == 0 {
		return []string{filepath.Join(dir, "none.jpg")}, nil // never read
	}
	tooBig := errors.New("The images are more than 10 MB in all.")
	total := 0
	for _, im := range in.Images {
		total += len(im.Data)
	}
	if total > base64.StdEncoding.EncodedLen(maxImageBytes)+4*maxImages {
		return nil, tooBig
	}
	var files []string
	total = 0
	for i, im := range in.Images {
		data, err := base64.StdEncoding.DecodeString(im.Data)
		if err != nil {
			return nil, fmt.Errorf("Image %d is not base64.", i)
		}
		if total += len(data); total > maxImageBytes {
			return nil, tooBig
		}
		ext, w, h := imageHeader(data)
		if ext == "" || im.Type != map[string]string{".jpg": "image/jpeg", ".png": "image/png", ".webp": "image/webp"}[ext] {
			return nil, fmt.Errorf("Image %d is not a JPEG, PNG or WebP picture of the type it says.", i)
		}
		if w <= 0 || h <= 0 || w > maxImagePixels/h {
			return nil, fmt.Errorf("Image %d is larger than 40 megapixels.", i)
		}
		file := filepath.Join(dir, fmt.Sprintf("image-%d%s", i, ext))
		if err := os.WriteFile(file, data, 0o600); err != nil {
			return nil, errors.New("The images could not be prepared.")
		}
		files = append(files, file)
	}
	return files, nil
}

// imageHeader is the type (as an extension) and the size that data says it has, read without decoding its pixels;
// "" for another type.
func imageHeader(data []byte) (ext string, w, h int) {
	if len(data) > 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		w, h = webpSize(data[12:])
		if w == 0 {
			return "", 0, 0
		}
		return ".webp", w, h
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	switch {
	case err != nil:
		return "", 0, 0
	case format == "jpeg":
		return ".jpg", cfg.Width, cfg.Height
	case format == "png":
		return ".png", cfg.Width, cfg.Height
	}
	return "", 0, 0
}

// webpSize is the largest size that a chunk of a WebP file declares.
func webpSize(b []byte) (w, h int) {
	for len(b) >= 8 {
		kind, n := string(b[:4]), int(binary.LittleEndian.Uint32(b[4:8]))
		c := b[8:]
		cw, ch := 0, 0
		switch {
		case kind == "VP8X" && len(c) >= 10:
			cw = 1 + int(c[4]) | int(c[5])<<8 | int(c[6])<<16
			ch = 1 + int(c[7]) | int(c[8])<<8 | int(c[9])<<16
		case kind == "VP8 " && len(c) >= 10 && c[3] == 0x9d && c[4] == 0x01 && c[5] == 0x2a:
			cw, ch = int(binary.LittleEndian.Uint16(c[6:]))&0x3fff, int(binary.LittleEndian.Uint16(c[8:]))&0x3fff
		case kind == "VP8L" && len(c) >= 5 && c[0] == 0x2f:
			v := binary.LittleEndian.Uint32(c[1:])
			cw, ch = int(v&0x3fff)+1, int(v>>14&0x3fff)+1
		}
		if cw*ch > w*h {
			w, h = cw, ch
		}
		if n < 0 || n+n%2 > len(c) {
			break
		}
		b = c[n+n%2:]
	}
	return w, h
}

// imageNames is a message of pageimport with the images named as the client knows them.
func imageNames(s string, images int) error {
	for i := range images {
		for _, ext := range []string{".jpg", ".png", ".webp"} {
			s = strings.ReplaceAll(s, fmt.Sprintf("image-%d%s", i, ext), fmt.Sprintf("image %d", i))
		}
	}
	return errors.New(s)
}

// note words a line of the import's "To check" for a call that has no photo of a page.
func note(s string, images int) string {
	s = imageNames(s, images).Error()
	if strings.HasPrefix(s, "Unsure: ") {
		return s
	}
	s = strings.Replace(s, "not in the photo", "not given", 1)
	return strings.Replace(s, " is in the photo and was not read. Import it on its own.", " was not added: add it with its own add_page call.", 1)
}
