// Package builtins is the default set of zenmd: the built-in plugins, page
// layouts and site templates, ready to hand to a session or a renderer.
//
// The sub-packages hold the pieces (plugins/codeblock, plugins/diagram,
// plugins/check, plugins/quiz, plugins/sandbox, plugins/rating, layouts and blueprints);
// this package assembles them, so there is one list that the Zenmark app, the
// zenmd command and an embedding program all use:
//
//	reg := builtins.Plugins()
//	lay := builtins.Layouts("1.0.0")
//	tpl := builtins.SiteTemplates()
//
// An embedder that wants fewer built-ins builds its own plugins.Registry and
// registers only the sub-packages it needs.
package builtins

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/zenmark-org/zenmd/builtins/blueprints"
	"github.com/zenmark-org/zenmd/builtins/dialects/comment"
	"github.com/zenmark-org/zenmd/builtins/dialects/myst"
	"github.com/zenmark-org/zenmd/builtins/layouts"
	"github.com/zenmark-org/zenmd/builtins/pagetemplates"
	"github.com/zenmark-org/zenmd/builtins/plugins/aside"
	"github.com/zenmark-org/zenmd/builtins/plugins/bom"
	"github.com/zenmark-org/zenmd/builtins/plugins/breadboard"
	"github.com/zenmark-org/zenmd/builtins/plugins/callout"
	"github.com/zenmark-org/zenmd/builtins/plugins/cards"
	"github.com/zenmark-org/zenmd/builtins/plugins/check"
	"github.com/zenmark-org/zenmd/builtins/plugins/codeblock"
	"github.com/zenmark-org/zenmd/builtins/plugins/diagram"
	"github.com/zenmark-org/zenmd/builtins/plugins/dropdown"
	"github.com/zenmark-org/zenmd/builtins/plugins/figure"
	"github.com/zenmark-org/zenmd/builtins/plugins/include"
	"github.com/zenmark-org/zenmd/builtins/plugins/ingredients"
	"github.com/zenmark-org/zenmd/builtins/plugins/lini"
	"github.com/zenmark-org/zenmd/builtins/plugins/math"
	"github.com/zenmark-org/zenmd/builtins/plugins/measure"
	"github.com/zenmark-org/zenmd/builtins/plugins/menuplanner"
	"github.com/zenmark-org/zenmd/builtins/plugins/openapi"
	"github.com/zenmark-org/zenmd/builtins/plugins/pinout"
	"github.com/zenmark-org/zenmd/builtins/plugins/quiz"
	"github.com/zenmark-org/zenmd/builtins/plugins/quote"
	"github.com/zenmark-org/zenmd/builtins/plugins/rating"
	"github.com/zenmark-org/zenmd/builtins/plugins/sandbox"
	"github.com/zenmark-org/zenmd/builtins/plugins/specs"
	"github.com/zenmark-org/zenmd/builtins/plugins/steps"
	"github.com/zenmark-org/zenmd/builtins/plugins/table"
	"github.com/zenmark-org/zenmd/builtins/plugins/tabs"
	"github.com/zenmark-org/zenmd/builtins/plugins/terms"
	"github.com/zenmark-org/zenmd/builtins/plugins/text"
	"github.com/zenmark-org/zenmd/builtins/plugins/timer"
	"github.com/zenmark-org/zenmd/builtins/plugins/todo"
	"github.com/zenmark-org/zenmd/builtins/plugins/xref"
	"github.com/zenmark-org/zenmd/engine/dialects"
	enginelayouts "github.com/zenmark-org/zenmd/engine/layouts"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

// Plugins returns a registry with every built-in plugin, in order: codeblock,
// diagram, check, quiz, sandbox, rating, ingredients, callout, figure, table, math, tabs, dropdown, cards, text, quote, aside, include, terms, xref, lini, steps, openapi, specs, todo, timer, menu-planner, measure, pinout, bom, breadboard. Each call returns a fresh registry.
func Plugins() *plugins.Registry {
	r := plugins.NewRegistry()
	for _, p := range []plugins.Plugin{codeblock.New(), diagram.New(), check.New(), quiz.New(), sandbox.New(), rating.New(), ingredients.New(), callout.New(), figure.New(), table.New(), math.New(), tabs.New(), dropdown.New(), cards.New(), text.New(), quote.New(), aside.New(), include.New(), terms.New(), xref.New(), lini.New(), steps.New(), openapi.New(), specs.New(), todo.New(), timer.New(), menuplanner.New(), measure.New(), pinout.New(), bom.New(), breadboard.New()} {
		if err := r.Register(p); err != nil {
			panic(err) // the built-ins are fixed: a clash is a programming error
		}
	}
	return r
}

// Layouts returns a registry with the built-in layouts: article, docs, post,
// landing, wide, handout, term, glossary, release, slides and course. version is the ?v= of their
// asset URLs (the app version).
func Layouts(version string) *enginelayouts.Registry {
	return layouts.Registry(version)
}

// SiteTemplates returns the built-in site templates, one folder per preset:
// techdocs, learning and planner.
func SiteTemplates() fs.FS {
	return blueprints.FS
}

// PageTemplates returns the built-in page templates, one <id>.yml each:
// overview, tutorial, how-to, explanation, reference, term and release-notes.
// A blueprint copies the ones it names into the folder it makes.
func PageTemplates() fs.FS {
	return pagetemplates.FS
}

// PluginIDs lists the built-in plugins in the order Plugins registers them.
var PluginIDs = []string{"codeblock", "diagram", "check", "quiz", "sandbox", "rating", "ingredients", "callout", "figure", "table", "math", "tabs", "dropdown", "cards", "text", "quote", "aside", "include", "terms", "xref", "lini", "steps", "openapi", "specs", "todo", "timer", "menu-planner", "measure", "pinout", "bom", "breadboard"}

func newPlugin(id string) plugins.Plugin {
	switch id {
	case "codeblock":
		return codeblock.New()
	case "diagram":
		return diagram.New()
	case "lini":
		return lini.New()
	case "steps":
		return steps.New()
	case "check":
		return check.New()
	case "quiz":
		return quiz.New()
	case "sandbox":
		return sandbox.New()
	case "rating":
		return rating.New()
	case "ingredients":
		return ingredients.New()
	case "callout":
		return callout.New()
	case "figure":
		return figure.New()
	case "table":
		return table.New()
	case "math":
		return math.New()
	case "tabs":
		return tabs.New()
	case "dropdown":
		return dropdown.New()
	case "cards":
		return cards.New()
	case "xref":
		return xref.New()
	case "text":
		return text.New()
	case "quote":
		return quote.New()
	case "aside":
		return aside.New()
	case "include":
		return include.New()
	case "terms":
		return terms.New()
	case "openapi":
		return openapi.New()
	case "specs":
		return specs.New()
	case "todo":
		return todo.New()
	case "timer":
		return timer.New()
	case "menu-planner":
		return menuplanner.New()
	case "measure":
		return measure.New()
	case "pinout":
		return pinout.New()
	case "bom":
		return bom.New()
	case "breadboard":
		return breadboard.New()
	}
	return nil
}

// unknown is the error for an id that is not one of known.
func unknown(kind, id string, known []string) error {
	return fmt.Errorf("unknown %s %q; known %ss: %s", kind, id, kind, strings.Join(known, ", "))
}

// check rejects unknown and repeated ids.
func checkIDs(kind string, ids, known []string) error {
	seen := map[string]bool{}
	for _, id := range ids {
		if !slices.Contains(known, id) {
			return unknown(kind, id, known)
		}
		if seen[id] {
			return fmt.Errorf("%s %q is listed twice", kind, id)
		}
		seen[id] = true
	}
	return nil
}

// PluginsFor returns a registry with only the built-in plugins named, in the
// order given (an empty list gives an empty registry). An unknown or repeated
// id is an error that lists the known ids. Plugins() is PluginsFor with all.
func PluginsFor(ids []string) (*plugins.Registry, error) {
	if err := checkIDs("plugin", ids, PluginIDs); err != nil {
		return nil, err
	}
	r := plugins.NewRegistry()
	for _, id := range ids {
		if err := r.Register(newPlugin(id)); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// LayoutsFor returns a registry with the built-in layouts named, in the order
// given, for the app version. article, the fallback layout, is always there:
// first when ids does not list it.
func LayoutsFor(version string, ids []string) (*enginelayouts.Registry, error) {
	if err := checkIDs("layout", ids, layouts.IDs); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		ids = []string{"article"} // layouts.Registry without ids means all of them
	}
	return layouts.Registry(version, ids...), nil
}

// SiteTemplatesFor returns the built-in site templates named, one folder per
// template, in the order given. An empty list gives an empty file system.
func SiteTemplatesFor(ids []string) (fs.FS, error) {
	return blueprints.Sub(ids...)
}

// DialectIDs lists the built-in markdown dialects in the order Dialects
// registers them.
var DialectIDs = []string{"myst", "comment"}

func newDialect(id string) dialects.Dialect {
	switch id {
	case "myst":
		return myst.New()
	case "comment":
		return comment.New()
	}
	return nil
}

// Dialects returns a registry with every built-in markdown dialect (myst, comment).
func Dialects() *dialects.Registry {
	r, err := DialectsFor(DialectIDs)
	if err != nil {
		panic(err) // the built-ins are fixed
	}
	return r
}

// DialectsFor returns a registry with only the built-in dialects named, in the
// order given (an empty list gives an empty registry). An unknown or repeated
// id is an error that lists the known ids.
func DialectsFor(ids []string) (*dialects.Registry, error) {
	if err := checkIDs("dialect", ids, DialectIDs); err != nil {
		return nil, err
	}
	ds := make([]dialects.Dialect, 0, len(ids))
	for _, id := range ids {
		ds = append(ds, newDialect(id))
	}
	return dialects.NewRegistry(ds...)
}
