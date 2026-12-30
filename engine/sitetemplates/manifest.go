// Package sitetemplates starts a folder from a blueprint (formerly a site
// template): a plain folder with a blueprint.yml (or the legacy template.yml)
// and the files to copy, and optionally sections that are built into folders.
// Blueprints are listed from a blueprints folder the user can edit, built-in presets are
// installed there once, and creating a site never overwrites anything.
//
// Placeholders are plain text replacement; nothing in a template is executed.
package sitetemplates

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Ask is a value asked when a site is created. Default may hold {{folder}}, {{date}}, {{user}} (the full name of the account on this computer) and
// {{key}} of an ask before it. Type is "" (text) or "boolean": a yes/no whose value is
// "true" or "false", set with --set key=true (the app shows a checkbox). A section may be
// made only when a boolean ask is true (Section.When, Page.When).
type Ask struct{ Key, Label, Default, Type string }

// AskBoolean is the Type of a yes/no ask.
const AskBoolean = "boolean"

// parseBool reads true/yes/on/1 and false/no/off/0, in any case.
func parseBool(s string) (v, ok bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "yes", "on", "1":
		return true, true
	case "false", "no", "off", "0":
		return false, true
	}
	return false, false
}

// Needs says which layouts and plugins (built-in ids) a template's files use:
// `requires: { layouts: [...], plugins: [...] }` in blueprint.yml. kit/assembly
// checks an app includes them.
type Needs struct {
	Layouts []string `json:"layouts"`
	Plugins []string `json:"plugins"`
}

// Template is one site template. Err is set for an invalid one, which is
// listed but cannot be used.
type Template struct {
	ID, Name, Description, Version, Dir string
	Order                               int
	Requires                            Needs // layouts and plugins the template's files use
	Ask                                 []Ask
	Builtin                             bool   // installed from zen's presets
	Update                              string // newer built-in version, "" if none
	Err                                 string // invalid: why

	Layout        string    // layout: the folder's default layout (written to .zenmd.yml)
	Home          *Home     // home: the start page; nil without sections
	HomeFile      string    // home.file: its name, index.md (also "") or README.md
	Sections      []Section // sections: folders, index pages and path rules built on creation
	Files         []string  // files: other files copied as they are (all files are copied anyway)
	PageTemplates []string  // templates: page template ids copied into .zen/templates

	// PageSource is where the built-in page templates are (<id>.yml); the
	// blueprint's own .zen/templates wins. The session sets it.
	PageSource fs.FS
	// PagesDir is templates/pages on this Mac: its copies come after the
	// blueprint's own and before the built-in ones. "" for none.
	PagesDir string

	ignore []string // names or paths not copied
	// overlays: a boolean ask to a folder of the blueprint whose files are copied over the root when it is true.
	overlays []overlay
	fsys     fs.FS // where the files are; set by List and Builtins
}

const (
	maxManifest  = 64 * 1024
	defaultOrder = 100
)

var (
	idRE      = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	askKeyRE  = regexp.MustCompile(`^[a-z][A-Za-z0-9_-]{0,31}$`)
	versionRE = regexp.MustCompile(`^\d+\.\d+\.\d+(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)
)

// reserved names are filled by zen and cannot be asked.
var reserved = map[string]bool{"date": true, "folder": true, "user": true}

// ParseManifest reads a blueprint.yml. Unknown keys are an error, so a typo
// never goes unnoticed. The result has no Dir or files; List adds them.
func ParseManifest(data []byte) (Template, error) {
	var t Template
	if len(data) > maxManifest {
		return t, errors.New("blueprint.yml is too large (more than 64 KB)")
	}
	var doc yaml.Node
	if err := yaml.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF")))).Decode(&doc); err != nil {
		return t, fmt.Errorf("blueprint.yml: %v", err)
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return t, errors.New("blueprint.yml must be a mapping with keys such as id and name")
	}
	m := doc.Content[0]
	seen := map[string]bool{}
	t.Order, t.Version = defaultOrder, "0.0.0"
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i].Value, m.Content[i+1]
		seen[k] = true
		str := func(dst *string) error {
			if v.Kind != yaml.ScalarNode {
				return fmt.Errorf("%s must be text", k)
			}
			*dst = strings.TrimSpace(v.Value)
			return nil
		}
		var err error
		switch k {
		case "id":
			err = str(&t.ID)
		case "name":
			err = str(&t.Name)
		case "description":
			err = str(&t.Description)
		case "version":
			var s string
			if err = str(&s); err == nil && s != "" {
				t.Version = s
			}
		case "order":
			if err = v.Decode(&t.Order); err != nil {
				err = errors.New("order must be a whole number")
			}
		case "ignore":
			if v.Kind != yaml.SequenceNode {
				err = errors.New("ignore must be a list of names")
				break
			}
			for _, x := range v.Content {
				if x.Kind != yaml.ScalarNode || x.Value == "" {
					err = errors.New("ignore must be a list of names")
					break
				}
				t.ignore = append(t.ignore, x.Value)
			}
		case "requires":
			t.Requires, err = parseNeeds(v)
		case "layout":
			err = str(&t.Layout)
			if err == nil && t.Layout != "" && !idRE.MatchString(t.Layout) {
				err = fmt.Errorf("layout %q must be a layout id such as docs", t.Layout)
			}
		case "home":
			if v, t.HomeFile, err = homeFile(v); err == nil {
				t.Home, err = parseHome(v)
			}
		case "overlays":
			t.overlays, err = parseOverlays(v)
		case "sections":
			t.Sections, err = parseSections(v)
		case "files":
			t.Files, err = parseNames(k, v)
		case "templates":
			t.PageTemplates, err = parseNames(k, v)
			for _, id := range t.PageTemplates {
				if err == nil && !idRE.MatchString(id) {
					err = fmt.Errorf("templates: %q must be a page template id such as how-to", id)
				}
			}
		case "ask":
			t.Ask, err = parseAsk(v)
		default:
			err = fmt.Errorf("unknown key %q", k)
		}
		if err != nil {
			return Template{}, fmt.Errorf("blueprint.yml: %v", err)
		}
	}
	boolean := func(key string) bool {
		for _, a := range t.Ask {
			if a.Key == key && a.Type == AskBoolean {
				return true
			}
		}
		return false
	}
	for _, o := range t.overlays {
		if !boolean(o.ask) {
			return Template{}, fmt.Errorf("blueprint.yml: overlays: %q must name a boolean ask (type: boolean)", o.ask)
		}
	}
	for _, sec := range t.Sections {
		if sec.When != "" && !boolean(sec.When) {
			return Template{}, fmt.Errorf("blueprint.yml: section %s: when: %q must name a boolean ask (type: boolean)", sec.ID, sec.When)
		}
		for _, p := range sec.Pages {
			if p.Template != "" && !slices.Contains(t.PageTemplates, p.Template) {
				return Template{}, fmt.Errorf("blueprint.yml: section %s: page %s: template %q must be listed in templates:", sec.ID, p.File, p.Template)
			}
			if p.When != "" && !boolean(p.When) {
				return Template{}, fmt.Errorf("blueprint.yml: section %s: page %s: when: %q must name a boolean ask (type: boolean)", sec.ID, p.File, p.When)
			}
		}
	}
	if t.Home != nil {
		for _, p := range t.Home.Pages {
			if len(p.Files) > 0 {
				return Template{}, fmt.Errorf("blueprint.yml: home: page %s: files: is for section pages only", p.File)
			}
			if p.Template != "" && !slices.Contains(t.PageTemplates, p.Template) {
				return Template{}, fmt.Errorf("blueprint.yml: home: page %s: template %q must be listed in templates:", p.File, p.Template)
			}
			if p.When != "" && !boolean(p.When) {
				return Template{}, fmt.Errorf("blueprint.yml: home: page %s: when: %q must name a boolean ask (type: boolean)", p.File, p.When)
			}
		}
	}
	switch {
	case !seen["id"] || t.ID == "":
		return Template{}, errors.New("blueprint.yml: id is required (lower case letters, digits and -)")
	case !idRE.MatchString(t.ID):
		return Template{}, fmt.Errorf("blueprint.yml: id %q must use lower case letters, digits and -, and start with a letter", t.ID)
	case t.Name == "":
		return Template{}, errors.New("blueprint.yml: name is required")
	case !versionRE.MatchString(t.Version):
		return Template{}, fmt.Errorf("blueprint.yml: version %q is not a version such as 1.0.0", t.Version)
	}
	return t, nil
}

// overlay is one entry of overlays:.
type overlay struct{ ask, folder string }

func parseOverlays(v *yaml.Node) ([]overlay, error) {
	if v.Kind == yaml.ScalarNode && v.Tag == "!!null" {
		return nil, nil
	}
	var out []overlay
	err := mapping(v, "overlays", func(k string, x *yaml.Node) error {
		if x.Kind != yaml.ScalarNode || !safeRel(x.Value) {
			return fmt.Errorf("overlays: %s must be a folder of the blueprint", k)
		}
		out = append(out, overlay{k, x.Value})
		return nil
	})
	return out, err
}

// homeFile takes file: out of the home: mapping and returns the rest. Only index.md and README.md are a
// folder's home.
func homeFile(v *yaml.Node) (*yaml.Node, string, error) {
	if v.Kind != yaml.MappingNode {
		return v, "", nil
	}
	rest, file := *v, ""
	rest.Content = nil
	for i := 0; i+1 < len(v.Content); i += 2 {
		if v.Content[i].Value != "file" {
			rest.Content = append(rest.Content, v.Content[i], v.Content[i+1])
			continue
		}
		x := v.Content[i+1]
		if x.Kind != yaml.ScalarNode || (x.Value != "index.md" && x.Value != "README.md") {
			return v, "", errors.New("home: file must be index.md or README.md")
		}
		file = x.Value
	}
	return &rest, file, nil
}

// parseAsk reads the ask: mapping; title always comes first.
func parseAsk(v *yaml.Node) ([]Ask, error) {
	if v.Kind == yaml.ScalarNode && v.Tag == "!!null" {
		return nil, nil
	}
	if v.Kind != yaml.MappingNode {
		return nil, errors.New("ask must be a mapping of keys to { label, default }")
	}
	var out []Ask
	for i := 0; i+1 < len(v.Content); i += 2 {
		key, spec := v.Content[i].Value, v.Content[i+1]
		switch {
		case !askKeyRE.MatchString(key):
			return nil, fmt.Errorf("ask key %q must start with a lower case letter and use letters, digits, _ and -", key)
		case reserved[key]:
			return nil, fmt.Errorf("ask key %q is filled in by zen and cannot be asked", key)
		}
		a := Ask{Key: key, Label: key}
		if spec.Kind == yaml.ScalarNode && spec.Tag == "!!null" {
			out = append(out, a)
			continue
		}
		if spec.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("ask %s must be a mapping with label and default", key)
		}
		for j := 0; j+1 < len(spec.Content); j += 2 {
			f, x := spec.Content[j].Value, spec.Content[j+1]
			if x.Kind != yaml.ScalarNode {
				return nil, fmt.Errorf("ask %s: %s must be text", key, f)
			}
			switch f {
			case "label":
				if x.Value != "" {
					a.Label = x.Value
				}
			case "default":
				a.Default = x.Value
			case "type":
				if x.Value != "" && x.Value != "string" && x.Value != AskBoolean {
					return nil, fmt.Errorf("ask %s: type must be string or boolean", key)
				}
				if x.Value == AskBoolean {
					a.Type = AskBoolean
				}
			default:
				return nil, fmt.Errorf("ask %s: unknown key %q", key, f)
			}
		}
		if a.Type == AskBoolean {
			b, ok := parseBool(a.Default)
			if a.Default != "" && !ok {
				return nil, fmt.Errorf("ask %s: the default of a boolean must be true or false", key)
			}
			a.Default = fmt.Sprint(b)
		}
		out = append(out, a)
	}
	for i, a := range out {
		if a.Key == "title" && i > 0 {
			copy(out[1:i+1], out[:i])
			out[0] = a
		}
	}
	return out, nil
}

// parseNeeds reads the requires: mapping.
func parseNeeds(v *yaml.Node) (Needs, error) {
	var n Needs
	if v.Kind == yaml.ScalarNode && v.Tag == "!!null" {
		return n, nil
	}
	if v.Kind != yaml.MappingNode {
		return n, errors.New("requires must be a mapping with layouts and plugins")
	}
	for i := 0; i+1 < len(v.Content); i += 2 {
		key, list := v.Content[i].Value, v.Content[i+1]
		var dst *[]string
		switch key {
		case "layouts":
			dst = &n.Layouts
		case "plugins":
			dst = &n.Plugins
		default:
			return Needs{}, fmt.Errorf("requires: unknown key %q (want layouts or plugins)", key)
		}
		if list.Kind != yaml.SequenceNode {
			return Needs{}, fmt.Errorf("requires: %s must be a list of ids", key)
		}
		for _, x := range list.Content {
			if x.Kind != yaml.ScalarNode || !idRE.MatchString(x.Value) {
				return Needs{}, fmt.Errorf("requires: %s must be ids such as docs (lower case letters, digits and -)", key)
			}
			*dst = append(*dst, x.Value)
		}
	}
	return n, nil
}
