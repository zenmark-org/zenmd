// Package assembly says what an app is made of. One file, apps/<app>/
// app-assembly.yml, lists the app's add-ons, built-in plugins, layouts, site
// templates and theme; the build includes exactly that (specs/kit/assembly).
//
//	app: zenmark
//	platform: desktop   # the default, or ios (specs/kit/ios)
//	features: all   # or a list: reader, nav, find, editor, inspector, print, export, newsite, developer, updates, agents
//	addons: [vale]
//	plugins: all
//	layouts: [article, docs, course]
//	blueprints: [learning]   # templates: is the old name, still read
//	dialects: [myst]
//	theme: default
//
// Load reads and checks the file against a Catalog of what exists (BuiltinCatalog
// for the built-ins of this repository); cmd/gen turns it into Go code.
package assembly

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Assembly is one app's make-up. Lists are in the order the app shows them.
type Assembly struct {
	App                                                     string
	Platform                                                string   // PlatformDesktop or PlatformIOS; "" in an Assembly built in code means desktop
	Features, Addons, Plugins, Layouts, Templates, Dialects []string // Dialects: the markdown dialects (engine/dialects); a missing key means none
	Theme                                                   string
	Notices                                                 []string // old names still in use, such as templates: for blueprints:
}

// Needs is what a layout or a template requires of the assembly.
type Needs struct{ Layouts, Plugins []string }

// Catalog is what exists: the known ids of each kind (in built-in order) and
// what the layouts and templates require.
type Catalog struct {
	Features, Addons, Plugins, Layouts, Templates, Themes []string
	Dialects                                              []string // the markdown dialects that exist
	LayoutNeeds, TemplateNeeds                            map[string]Needs
	// FeatureNeeds says which features a feature requires; AddonNeeds which
	// features an add-on requires. Check reads both.
	FeatureNeeds, AddonNeeds map[string][]string
	// IOSFeatures and IOSFeatureNeeds are Features and FeatureNeeds of an assembly with platform: ios.
	IOSFeatures     []string
	IOSFeatureNeeds map[string][]string
}

// The platforms an app is built for.
const (
	PlatformDesktop = "desktop"
	PlatformIOS     = "ios"
)

const noAddonsOnIOS = "add-ons are not possible on ios: an add-on is a program the app would have to start, and iOS apps cannot start programs"

// features are the features of a platform and what each needs.
func (c Catalog) features(platform string) ([]string, map[string][]string) {
	if platform == PlatformIOS {
		return c.IOSFeatures, c.IOSFeatureNeeds
	}
	return c.Features, c.FeatureNeeds
}

// DefaultTheme is the look of every app until themes exist.
const DefaultTheme = "default"

// FallbackLayout is always present, listed or not.
const FallbackLayout = "article"

var idRE = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// ValidID reports whether s may be an id in an assembly (and so in generated
// code and build tags).
func ValidID(s string) bool { return idRE.MatchString(s) }

const maxFile = 64 * 1024

// Load reads the assembly at path, expands `all` against cat and checks it.
// Unknown keys, unknown ids and unmet dependencies are errors that name the
// problem and, for ids, the known ones.
func Load(path string, cat Catalog) (Assembly, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Assembly{}, err
	}
	a, err := parse(data, cat)
	if err != nil {
		return Assembly{}, fmt.Errorf("%s: %w", path, err)
	}
	if err := Check(a, cat); err != nil {
		return Assembly{}, fmt.Errorf("%s: %w", path, err)
	}
	return a, nil
}

func parse(data []byte, cat Catalog) (Assembly, error) {
	var a Assembly
	if len(data) > maxFile {
		return a, errors.New("assembly is too large (more than 64 KB)")
	}
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	var doc yaml.Node
	if err := yaml.NewDecoder(bytes.NewReader(data)).Decode(&doc); err != nil {
		return a, fmt.Errorf("assembly is not valid YAML: %s", strings.TrimPrefix(err.Error(), "yaml: "))
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return a, errors.New("assembly must be a mapping with keys app, features, addons, plugins, layouts, blueprints, dialects and theme")
	}
	m := doc.Content[0]
	// platform comes first, wherever it is written: it decides what features and all mean.
	a.Platform = PlatformDesktop
	if v := value(m, "platform"); v != nil {
		p, err := scalar("platform", v)
		if err != nil {
			return Assembly{}, err
		}
		if p != PlatformDesktop && p != PlatformIOS {
			return Assembly{}, fmt.Errorf("unknown platform %q; known platforms: %s, %s", p, PlatformDesktop, PlatformIOS)
		}
		a.Platform = p
	}
	features, _ := cat.features(a.Platform)
	a.Features = slices.Clone(features) // a missing features key means all, so an old file never makes an app read-only
	featuresAll := value(m, "features") == nil
	seen := map[string]bool{}
	for i := 0; i+1 < len(m.Content); i += 2 {
		k, v := m.Content[i].Value, m.Content[i+1]
		if seen[k] {
			return a, fmt.Errorf("key %q is listed twice", k)
		}
		seen[k] = true
		var err error
		switch k {
		case "platform": // read above
		case "app":
			a.App, err = scalar(k, v)
		case "theme":
			a.Theme, err = scalar(k, v)
		case "features":
			a.Features, err = list(k, v, features)
			featuresAll = isAll(v)
		case "addons":
			a.Addons, err = list(k, v, cat.Addons)
		case "plugins":
			a.Plugins, err = list(k, v, cat.Plugins)
		case "layouts":
			a.Layouts, err = list(k, v, cat.Layouts)
		case "blueprints", "templates": // templates: is the old name, still read
			if k == "templates" {
				if seen["blueprints"] {
					return a, errors.New("templates: is the old name of blueprints:; use only blueprints:")
				}
				a.Notices = append(a.Notices, "templates: in the assembly is now blueprints:; rename the key")
			} else if seen["templates"] {
				return a, errors.New("templates: is the old name of blueprints:; use only blueprints:")
			}
			a.Templates, err = list(k, v, cat.Templates)
		case "dialects":
			a.Dialects, err = list(k, v, cat.Dialects)
		default:
			keys := "app, features, addons, plugins, layouts, blueprints, dialects, theme"
			if a.Platform == PlatformIOS {
				keys = "app, platform, features, addons, plugins, layouts, blueprints, dialects, theme"
			}
			err = fmt.Errorf("unknown key %q; known keys: %s", k, keys)
		}
		if err != nil {
			return Assembly{}, err
		}
	}
	if featuresAll && len(a.Templates) == 0 {
		// all means every feature that can work: newsite needs a template to start from.
		a.Features = slices.DeleteFunc(a.Features, func(f string) bool { return f == "newsite" })
	}
	if a.App == "" {
		return Assembly{}, errors.New("app is required (the app id, such as zenmark)")
	}
	if a.Theme == "" {
		a.Theme = DefaultTheme
	}
	return a, nil
}

// FeaturesFor is the features a build for channel really has: the Mac App Store build (channel
// "appstore") has no updates, because the store updates the app (specs/app/updates, 1), and no agents,
// because a sandboxed app cannot start the user's programs (ui/selection-menu). The
// generated assembly is the same for every channel, so the channel is applied where the app runs.
func FeaturesFor(features []string, channel string) []string {
	if channel != "appstore" {
		return features
	}
	return slices.DeleteFunc(slices.Clone(features), func(f string) bool { return f == "updates" || f == "agents" })
}

// value is the node of a key of the mapping m, nil when m does not have it.
func value(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// isAll reports whether a list value is `all` or [all].
func isAll(v *yaml.Node) bool {
	if v.Kind == yaml.ScalarNode {
		return v.Value == "all"
	}
	return v.Kind == yaml.SequenceNode && len(v.Content) == 1 && v.Content[0].Value == "all"
}

func scalar(key string, v *yaml.Node) (string, error) {
	if v.Kind != yaml.ScalarNode {
		return "", fmt.Errorf("%s must be a single id", key)
	}
	return strings.TrimSpace(v.Value), nil
}

// list reads a list of ids, or `all` (alone) for every id of the catalog.
func list(key string, v *yaml.Node, all []string) ([]string, error) {
	if v.Kind == yaml.ScalarNode && v.Tag == "!!null" {
		return nil, nil
	}
	if v.Kind == yaml.ScalarNode && v.Value == "all" {
		return slices.Clone(all), nil
	}
	if v.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("%s must be a list of ids (or all)", key)
	}
	var out []string
	for _, x := range v.Content {
		if x.Kind != yaml.ScalarNode {
			return nil, fmt.Errorf("%s must be a list of ids", key)
		}
		out = append(out, strings.TrimSpace(x.Value))
	}
	if slices.Contains(out, "all") {
		if len(out) > 1 {
			return nil, fmt.Errorf("%s: all cannot be mixed with other ids", key)
		}
		return slices.Clone(all), nil
	}
	return out, nil
}

// kinds names each list for messages: key, singular, plural.
var kinds = []struct{ key, one, many string }{
	{"features", "feature", "features"},
	{"addons", "add-on", "add-ons"},
	{"plugins", "plugin", "plugins"},
	{"layouts", "layout", "layouts"},
	{"blueprints", "blueprint", "blueprints"},
	{"dialects", "dialect", "dialects"},
}

// Check verifies ids (known to the catalog, none twice), the theme and the
// dependencies: a template that needs a layout or plugin the assembly lacks, a
// layout that needs a plugin, and templates without any layout. The fallback
// layout article is always present. The features are those of the platform, and iOS takes no add-ons.
func Check(a Assembly, cat Catalog) error {
	if !ValidID(a.App) {
		return fmt.Errorf("app %q must be an id such as zenmark (lower case letters, digits and -)", a.App)
	}
	platform := a.Platform
	switch platform {
	case "":
		platform = PlatformDesktop
	case PlatformDesktop, PlatformIOS:
	default:
		return fmt.Errorf("unknown platform %q; known platforms: %s, %s", platform, PlatformDesktop, PlatformIOS)
	}
	if platform == PlatformIOS && len(a.Addons) > 0 {
		return errors.New(noAddonsOnIOS)
	}
	features, featureNeeds := cat.features(platform)
	lists := [][]string{a.Features, a.Addons, a.Plugins, a.Layouts, a.Templates, a.Dialects}
	known := [][]string{features, cat.Addons, cat.Plugins, cat.Layouts, cat.Templates, cat.Dialects}
	for i, k := range kinds {
		seen := map[string]bool{}
		for _, id := range lists[i] {
			if !ValidID(id) || !slices.Contains(known[i], id) {
				if k.key == "features" && platform == PlatformIOS {
					return fmt.Errorf("unknown feature %q for platform ios; known ios features: %s", id, strings.Join(known[i], ", "))
				}
				return fmt.Errorf("unknown %s %q; known %s: %s", k.one, id, k.many, strings.Join(known[i], ", "))
			}
			if seen[id] {
				return fmt.Errorf("%s %q is listed twice", k.one, id)
			}
			seen[id] = true
		}
	}
	if !ValidID(a.Theme) || !slices.Contains(cat.Themes, a.Theme) {
		return fmt.Errorf("unknown theme %q; known themes: %s", a.Theme, strings.Join(cat.Themes, ", "))
	}

	var problems []string
	for _, f := range a.Features {
		for _, need := range featureNeeds[f] {
			if !slices.Contains(a.Features, need) {
				problems = append(problems, fmt.Sprintf("feature %s needs feature %s", f, need))
			}
		}
	}
	for _, ad := range a.Addons {
		for _, need := range cat.AddonNeeds[ad] {
			if !slices.Contains(a.Features, need) {
				problems = append(problems, fmt.Sprintf("add-on %s needs feature %s", ad, need))
			}
		}
	}
	if slices.Contains(a.Features, "newsite") && len(a.Templates) == 0 {
		problems = append(problems, "feature newsite needs at least one blueprint")
	}
	if !slices.Contains(a.Features, "reader") {
		for _, k := range []struct {
			ids  []string
			name string
		}{{a.Plugins, "plugins"}, {a.Layouts, "layouts"}, {a.Dialects, "dialects"}} {
			if len(k.ids) > 0 {
				problems = append(problems, k.name+" need feature reader")
			}
		}
	}
	hasLayout := func(id string) bool { return id == FallbackLayout || slices.Contains(a.Layouts, id) }
	noLayouts := len(a.Layouts) == 0 && len(a.Templates) > 0
	if noLayouts {
		problems = append(problems, "blueprints are listed but layouts is empty; blueprints need the layouts they use")
	}
	for _, l := range a.Layouts {
		for _, p := range cat.LayoutNeeds[l].Plugins {
			if !slices.Contains(a.Plugins, p) {
				problems = append(problems, fmt.Sprintf("layout %s needs plugin %s", l, p))
			}
		}
	}
	for _, t := range a.Templates {
		need := cat.TemplateNeeds[t]
		if !noLayouts {
			for _, l := range need.Layouts {
				if !hasLayout(l) {
					problems = append(problems, fmt.Sprintf("blueprint %s needs layout %s", t, l))
				}
			}
		}
		for _, p := range need.Plugins {
			if !slices.Contains(a.Plugins, p) {
				problems = append(problems, fmt.Sprintf("blueprint %s needs plugin %s", t, p))
			}
		}
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "; "))
	}
	return nil
}
