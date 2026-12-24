package pageimport

import (
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"slices"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/sitetemplates"
	"github.com/zenmark-org/zenmd/engine/structure"
)

// template is the page template of an import: what Settings shows of it and what it is checked against.
type template struct {
	page   sitetemplates.PageTemplate
	checks *structure.Template
	image  string // the first field of type image, "" for none
	source bool   // it has a source field
}

func templatesDir(globalPath string) string {
	if globalPath == "" {
		return ""
	}
	dir, _ := config.Load(globalPath, "").TemplatesDir(filepath.Dir(globalPath))
	return dir
}

func pages(o Options) []sitetemplates.PageTemplate {
	list, _ := sitetemplates.ListPages(templatesDir(o.GlobalPath), builtins.PageTemplates(), o.Root)
	return list
}

func describe(p sitetemplates.PageTemplate) (image string, source bool) {
	for _, f := range p.Fields {
		if f.Type == "image" && image == "" {
			image = f.Name
		}
		source = source || f.Name == "source"
	}
	return image, source
}

// ErrNoTemplate is wrapped when the template of an import is missing or cannot be read.
var ErrNoTemplate = sitetemplates.ErrNoTemplate

func load(o Options) (template, error) {
	if o.Template == "" {
		return template{}, fmt.Errorf("Choose a template: %w", ErrNoTemplate)
	}
	all := pages(o)
	i := slices.IndexFunc(all, func(p sitetemplates.PageTemplate) bool { return p.ID == o.Template })
	if i < 0 {
		return template{}, fmt.Errorf("there is no page template %q: %w", o.Template, ErrNoTemplate)
	}
	t := template{page: all[i]}
	if t.page.Err != "" {
		return template{}, errors.New("page template " + o.Template + " is not valid: " + t.page.Err)
	}
	data, _, ok := sitetemplates.FindPage(templatesDir(o.GlobalPath), builtins.PageTemplates(), o.Root, o.Template)
	if !ok {
		return template{}, fmt.Errorf("there is no page template %q: %w", o.Template, ErrNoTemplate)
	}
	checks, err := structure.Parse(o.Template, data)
	if err != nil {
		return template{}, err
	}
	t.checks = checks
	t.image, t.source = describe(t.page)
	return t, nil
}

// TemplateInfo is a page template the dialog offers.
type TemplateInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Dish: it has a picture field, so a photo can be marked as the dish photo. Original: it has a source field, so
	// the original can be kept and linked.
	Dish     bool `json:"dish"`
	Original bool `json:"original"`
}

// Templates are the page templates of the folder.
func Templates(o Options) []TemplateInfo {
	out := []TemplateInfo{}
	for _, p := range pages(o) {
		if p.Err != "" {
			continue
		}
		image, source := describe(p)
		out = append(out, TemplateInfo{ID: p.ID, Name: p.Name, Dish: image != "", Original: source})
	}
	return out
}

// DefaultTemplate is the template the folder's path rules give a page in folder (a path in the folder, "" for the top).
// At the top, where no rule applies, it is the first rule's: in a cookbook, Recipe. "" means the user chooses.
func DefaultTemplate(o Options, folder string) string {
	rules := config.Load(o.GlobalPath, o.Root).TemplateRules()
	if folder == "." {
		folder = ""
	}
	if id := sitetemplates.RuleTemplate(rules, path.Join(folder, "page.md")); id != "" {
		return id
	}
	if folder == "" && len(rules) > 0 {
		return rules[0].Name
	}
	return ""
}
