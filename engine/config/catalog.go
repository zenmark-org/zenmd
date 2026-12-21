package config

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// catalog: is how this Mac looks for newer blueprints and page templates (specs/engine/template-catalog, behaviour 4).
// Only config.yml sets it, so that opening a folder never decides where templates come from: the key in a folder's
// .zenmd.yml is ignored with a note.
//
//	catalog:
//	  check: weekly            # daily | weekly | never
//	  sources:
//	    - name: official       # built in; only "off" can be set
//	      off: true
//	    - name: acme
//	      url: https://templates.acme.example/
//	      key: "ed25519:BASE64…"
//	    - name: mine
//	      url: https://mine.example/
//	      unsigned: true       # no key: used only because you said so
//
// The official source's address and key are built in (engine/catalog); config.yml can turn it off and nothing else.

// OfficialSourceName is the source that is always there.
const OfficialSourceName = "official"

// CatalogSource is one entry of catalog.sources. Key is "ed25519:<base64>", not yet read as a key (engine/catalog
// does that). Unsigned says the user confirmed a source that has no key.
type CatalogSource struct {
	Name, URL, Key string
	Unsigned, Off  bool
}

// CatalogSettings are the catalog: keys of config.yml. Check is daily, weekly (the default) or never.
type CatalogSettings struct {
	Check   string
	Sources []CatalogSource
}

// DefaultCatalogCheck is how often Zenmark looks for updates when config.yml does not say.
const DefaultCatalogCheck = "weekly"

var sourceNameRE = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// ValidSourceName reports whether n can name a source (it is also a folder name in the cache).
func ValidSourceName(n string) bool { return sourceNameRE.MatchString(n) }

// Catalog returns the catalog: settings of config.yml, with the default check. A nil Config gives the defaults.
func (c *Config) Catalog() CatalogSettings {
	out := CatalogSettings{Check: DefaultCatalogCheck}
	if c == nil {
		return out
	}
	if c.catalog.Check != "" {
		out.Check = c.catalog.Check
	}
	out.Sources = append([]CatalogSource(nil), c.catalog.Sources...)
	return out
}

func parseCatalog(v any, warn func(string, ...any)) CatalogSettings {
	var out CatalogSettings
	if v == nil {
		return out
	}
	m, ok := v.(map[string]any)
	if !ok {
		warn("catalog must be a mapping with check and sources; the key is ignored")
		return out
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		switch k {
		case "check":
			s, _ := m[k].(string)
			switch s {
			case "daily", "weekly", "never":
				out.Check = s
			default:
				warn("catalog.check must be daily, weekly or never")
			}
		case "sources":
			out.Sources = parseCatalogSources(m[k], warn)
		default:
			warn("unknown key catalog.%s", k)
		}
	}
	return out
}

func parseCatalogSources(v any, warn func(string, ...any)) []CatalogSource {
	if v == nil {
		return nil
	}
	list, ok := v.([]any)
	if !ok {
		warn("catalog.sources must be a list of sources (name, url, key)")
		return nil
	}
	var out []CatalogSource
	seen := map[string]bool{}
	for i, e := range list {
		m, ok := e.(map[string]any)
		if !ok {
			warn("catalog.sources[%d] must be a mapping with name, url and key", i)
			continue
		}
		var s CatalogSource
		bad := false
		fields := make([]string, 0, len(m))
		for k := range m {
			fields = append(fields, k)
		}
		sort.Strings(fields)
		for _, k := range fields {
			str, isStr := m[k].(string)
			b, isBool := m[k].(bool)
			switch {
			case k == "name" && isStr:
				s.Name = strings.TrimSpace(str)
			case k == "url" && isStr:
				s.URL = strings.TrimSpace(str)
			case k == "key" && isStr:
				s.Key = strings.TrimSpace(str)
			case k == "unsigned" && isBool:
				s.Unsigned = b
			case k == "off" && isBool:
				s.Off = b
			case k == "name" || k == "url" || k == "key" || k == "unsigned" || k == "off":
				warn("catalog.sources[%d].%s has the wrong type", i, k)
				bad = true
			default:
				warn("unknown key catalog.sources[%d].%s", i, k)
			}
		}
		switch {
		case bad:
			continue
		case s.Name == OfficialSourceName:
			if s.URL != "" || s.Key != "" || s.Unsigned {
				warn("catalog.sources: the address and key of the official source are built in; only off can be set")
			}
			s.URL, s.Key, s.Unsigned = "", "", false
		case !ValidSourceName(s.Name):
			warn("catalog.sources[%d]: name must use lower case letters, digits and - (for example acme)", i)
			continue
		case s.URL == "":
			warn("catalog.sources: %s needs a url", s.Name)
			continue
		case !strings.HasPrefix(s.URL, "https://"):
			warn("catalog.sources: the url of %s must start with https://", s.Name)
			continue
		case s.Key != "" && s.Unsigned:
			warn("catalog.sources: %s has a key or unsigned: true, not both", s.Name)
			continue
		}
		if seen[s.Name] {
			warn("catalog.sources: %s is listed twice; the first one is used", s.Name)
			continue
		}
		seen[s.Name] = true
		out = append(out, s)
	}
	return out
}

// Editing config.yml's catalog.sources. The file is read as YAML, one source is changed, and the file is written
// back with two-space indentation; comments and the other keys stay, but their layout may be normalised.

func editCatalogDoc(src []byte, edit func(sources *yaml.Node) error) ([]byte, error) {
	bom := ""
	text := string(src)
	if strings.HasPrefix(text, "\xEF\xBB\xBF") {
		bom, text = text[:3], text[3:]
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return nil, errors.New("the settings file is not valid YAML; edit it by hand")
	}
	if len(doc.Content) == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	top := doc.Content[0]
	if top.Kind != yaml.MappingNode {
		return nil, errors.New("the settings file must be a mapping of settings; edit it by hand")
	}
	cat := catMapValue(top, "catalog")
	if cat == nil || (cat.Kind == yaml.ScalarNode && cat.Tag == "!!null") {
		cat = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		catSetMapValue(top, "catalog", cat)
	}
	if cat.Kind != yaml.MappingNode || cat.Alias != nil {
		return nil, errors.New("catalog in the settings file is not a mapping; edit it by hand")
	}
	srcs := catMapValue(cat, "sources")
	if srcs == nil || (srcs.Kind == yaml.ScalarNode && srcs.Tag == "!!null") {
		srcs = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		catSetMapValue(cat, "sources", srcs)
	}
	if srcs.Kind != yaml.SequenceNode {
		return nil, errors.New("catalog.sources in the settings file is not a list; edit it by hand")
	}
	if err := edit(srcs); err != nil {
		return nil, err
	}
	if len(srcs.Content) == 0 { // nothing left: drop the empty list, and the empty catalog with it
		catRemoveKey(cat, "sources")
		if len(cat.Content) == 0 {
			catRemoveKey(top, "catalog")
		}
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	out := buf.String()
	if len(top.Content) == 0 {
		out = ""
	}
	// Read the result back: it must still be valid and give the sources the edit meant.
	var check map[string]any
	if err := yaml.Unmarshal([]byte(out), &check); err != nil {
		return nil, fmt.Errorf("the edited settings did not read back: %v", err)
	}
	return []byte(bom + out), nil
}

func catMapValue(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			v := m.Content[i+1]
			if v.Kind == yaml.AliasNode {
				return v.Alias
			}
			return v
		}
	}
	return nil
}

func catSetMapValue(m *yaml.Node, key string, v *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = v
			return
		}
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, v)
}

func catRemoveKey(m *yaml.Node, key string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content = append(m.Content[:i], m.Content[i+2:]...)
			return
		}
	}
}

func catFind(srcs *yaml.Node, name string) int {
	for i, e := range srcs.Content {
		if e.Kind == yaml.MappingNode {
			if n := catMapValue(e, "name"); n != nil && n.Value == name {
				return i
			}
		}
	}
	return -1
}

func catScalar(v string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v}
}

func catBool(b bool) *yaml.Node {
	v := "false"
	if b {
		v = "true"
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: v}
}

// AddCatalogSource adds a source to catalog.sources of the text of config.yml. The name must be new and valid, the
// url https, and the source needs a key or Unsigned (not both). The official source cannot be added.
func AddCatalogSource(src []byte, s CatalogSource) ([]byte, error) {
	switch {
	case s.Name == OfficialSourceName:
		return nil, errors.New("official is the built-in source and is always there")
	case !ValidSourceName(s.Name):
		return nil, fmt.Errorf("%q is not a source name: use lower case letters, digits and - (for example acme)", s.Name)
	case !strings.HasPrefix(s.URL, "https://") || len(s.URL) <= len("https://"):
		return nil, errors.New("a source's address must start with https://")
	case s.Key != "" && s.Unsigned:
		return nil, errors.New("a source has a key or is unsigned, not both")
	case s.Key == "" && !s.Unsigned:
		return nil, errors.New("a source needs --key ed25519:<key>, or --unsigned to use it without one")
	}
	return editCatalogDoc(src, func(srcs *yaml.Node) error {
		if catFind(srcs, s.Name) >= 0 {
			return fmt.Errorf("there is already a source called %s", s.Name)
		}
		e := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{catScalar("name"), catScalar(s.Name), catScalar("url"), catScalar(s.URL)}}
		if s.Key != "" {
			e.Content = append(e.Content, catScalar("key"), catScalar(s.Key))
		}
		if s.Unsigned {
			e.Content = append(e.Content, catScalar("unsigned"), catBool(true))
		}
		srcs.Content = append(srcs.Content, e)
		return nil
	})
}

// RemoveCatalogSource removes a source. The official one can only be turned off.
func RemoveCatalogSource(src []byte, name string) ([]byte, error) {
	if name == OfficialSourceName {
		return nil, errors.New("the official source cannot be removed; turn it off with: zenmd catalog sources off official")
	}
	return editCatalogDoc(src, func(srcs *yaml.Node) error {
		i := catFind(srcs, name)
		if i < 0 {
			return fmt.Errorf("there is no source called %s in config.yml", name)
		}
		srcs.Content = append(srcs.Content[:i], srcs.Content[i+1:]...)
		return nil
	})
}

// SetCatalogSourceOff turns a source off or on. The official source has no entry until it is turned off.
func SetCatalogSourceOff(src []byte, name string, off bool) ([]byte, error) {
	return editCatalogDoc(src, func(srcs *yaml.Node) error {
		i := catFind(srcs, name)
		if i < 0 {
			if name != OfficialSourceName {
				return fmt.Errorf("there is no source called %s in config.yml", name)
			}
			if off {
				srcs.Content = append(srcs.Content, &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{catScalar("name"), catScalar(name), catScalar("off"), catBool(true)}})
			}
			return nil
		}
		e := srcs.Content[i]
		if off {
			catSetMapValue(e, "off", catBool(true))
			return nil
		}
		catRemoveKey(e, "off")
		if name == OfficialSourceName && len(e.Content) == 2 { // only its name is left: the entry says nothing
			srcs.Content = append(srcs.Content[:i], srcs.Content[i+1:]...)
		}
		return nil
	})
}
