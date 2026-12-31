package assembly

import (
	"fmt"
	"slices"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/builtins/blueprints"
	"github.com/zenmark-org/zenmd/builtins/layouts"
	"github.com/zenmark-org/zenmd/builtins/pagetemplates"
	enginetemplates "github.com/zenmark-org/zenmd/engine/sitetemplates"
)

// knownFeatures are the optional pieces of the app itself (specs/kit/features,
// specs/kit/shell-features), in the order Settings › This build lists them.
var knownFeatures = []string{"reader", "nav", "find", "editor", "inspector", "print", "export", "newsite", "developer", "updates", "agents"}

// featureNeeds says which features a feature requires. newsite needs templates
// and the PDF items of export need print; Check and the app handle those.
var featureNeeds = map[string][]string{
	"nav": {"reader"}, "find": {"reader"}, "editor": {"reader"}, "inspector": {"reader"},
	"print": {"reader"}, "export": {"reader"},
	"agents": {"reader", "inspector"},
}

// iosFeatures are the optional pieces of an iPhone and iPad app (specs/kit/ios); capture is Add by voice; trial shows the trial's Demo and Results.
var iosFeatures = []string{"reader", "nav", "find", "listen", "capture", "trial"}

var iosFeatureNeeds = map[string][]string{"nav": {"reader"}, "find": {"reader"}, "listen": {"reader"}, "capture": {"reader"}, "trial": {"reader"}}

// addonNeeds says which features an add-on requires (vale's Linting tab shows
// only when the inspector is also there).
var addonNeeds = map[string][]string{"vale": {"reader"}}

// knownAddons are the add-ons that exist: the folders under addons/ (a test
// compares them, and the Taskfile's ADDONS_KNOWN, with this list).
var knownAddons = []string{"lini", "vale"}

// BuiltinCatalog is what this repository ships: the add-ons, the built-in
// plugins and layouts, the site templates and the themes, with what the layouts
// and templates declare they need.
func BuiltinCatalog() (Catalog, error) {
	c := Catalog{
		Features:        append([]string(nil), knownFeatures...),
		FeatureNeeds:    cloneNeeds(featureNeeds),
		IOSFeatures:     append([]string(nil), iosFeatures...),
		IOSFeatureNeeds: cloneNeeds(iosFeatureNeeds),
		AddonNeeds:      cloneNeeds(addonNeeds),
		Addons:          append([]string(nil), knownAddons...),
		Plugins:         append([]string(nil), builtins.PluginIDs...),
		Layouts:         append([]string(nil), layouts.IDs...),
		Templates:       append([]string(nil), blueprints.IDs...),
		Dialects:        append([]string(nil), builtins.DialectIDs...),
		Themes:          []string{DefaultTheme},
		LayoutNeeds:     map[string]Needs{},
		TemplateNeeds:   map[string]Needs{},
	}
	for _, l := range layouts.All() {
		m := l.Manifest()
		if len(m.Requires) > 0 {
			c.LayoutNeeds[m.ID] = Needs{Plugins: append([]string(nil), m.Requires...)}
		}
	}
	// Each blueprint with its files: it may ship page templates of its own in .zen/templates.
	built, _ := enginetemplates.Builtins(blueprints.FS)
	for _, id := range c.Templates {
		i := slices.IndexFunc(built, func(t enginetemplates.Template) bool { return t.ID == id })
		if i < 0 {
			return Catalog{}, fmt.Errorf("site template %s: not built in", id)
		}
		t := built[i]
		if t.Err != "" {
			return Catalog{}, fmt.Errorf("site template %s: %s", id, t.Err)
		}
		// What a blueprint needs is worked out from its page templates (engine/sitetemplates Resolve), plus
		// what its blueprint.yml still writes by hand.
		t.PageSource = pagetemplates.FS
		tree, err := enginetemplates.Resolve(t, func(layout string) []string { return c.LayoutNeeds[layout].Plugins })
		if err != nil {
			return Catalog{}, fmt.Errorf("site template %s: %w", id, err)
		}
		c.TemplateNeeds[id] = Needs{
			Layouts: union(tree.Needs.Layouts, t.Requires.Layouts),
			Plugins: union(tree.Needs.Plugins, t.Requires.Plugins),
		}
	}
	return c, nil
}

// union is the ids of a, then those of b that a lacks.
func union(a, b []string) []string {
	out := append([]string(nil), a...)
	for _, x := range b {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}

func cloneNeeds(m map[string][]string) map[string][]string {
	out := make(map[string][]string, len(m))
	for k, v := range m {
		out[k] = append([]string(nil), v...)
	}
	return out
}
