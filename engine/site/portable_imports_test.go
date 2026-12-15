package site

import (
	"encoding/json"
	"github.com/zenmark-org/zenmd/builtins/plugins/lini"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/plugins"
	renderer "github.com/zenmark-org/zenmd/engine/render"
	"reflect"
	"strings"
	"testing"
)

func TestLocalImports(t *testing.T) {
	for name, tc := range map[string]struct {
		src   string
		files []string
		ok    bool
	}{
		"from":              {`import { x } from "./a.js"; export default {}`, []string{"a.js"}, true},
		"default":           {"import x from './a.js'\nexport default {}", []string{"a.js"}, true},
		"side effect":       {`import "./a.js"`, []string{"a.js"}, true},
		"re-export star":    {`export * from "./a.js"`, []string{"a.js"}, true},
		"re-export named":   {`export { y } from './a.js'`, []string{"a.js"}, true},
		"multi-line":        {"import {\n  a,\n  b,\n} from \"./a.js\";", []string{"a.js"}, true},
		"two files":         {"import a from './a.js'\nimport b from './sub/b.js'", []string{"a.js", "sub/b.js"}, true},
		"twice":             {"import a from './a.js'\nimport { b } from './a.js'", []string{"a.js"}, true},
		"no imports":        {"// import things\nexport default { m: 'import.meta' }", nil, true},
		"bare name":         {`import x from "lodash"`, nil, false},
		"absolute":          {`import x from "/_plugins/x/x.js"`, nil, false},
		"url":               {`import x from "https://x.example/x.js"`, nil, false},
		"leaves the module": {`import x from "../x.js"`, nil, false},
		"leaves by clean":   {`import x from "./a/../../x.js"`, nil, false},
		"dynamic":           {`const m = await import(u)`, nil, false},
		"dynamic literal":   {`import("./a.js")`, nil, false},
		"one bad of two":    {"import a from './a.js'\nimport b from 'b'", nil, false},
		"query":             {`import a from "./a.js?x"`, nil, false},
		"mjs":               {`import a from "./a.mjs"`, nil, false},
		"backslash":         {`import a from ".\\a.js"`, nil, false},
		"not a js file":     {`import a from "./a.json"`, nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			files, ok := localImports([]byte(tc.src))
			if ok != tc.ok || (ok && !reflect.DeepEqual(files, tc.files)) {
				t.Errorf("localImports(%q) = %v, %v; want %v, %v", tc.src, files, ok, tc.files, tc.ok)
			}
		})
	}
}

func importsFake(entry string, extra map[string]string) *fake {
	f := newFake()
	f.page("p1.md", "P1", `<div data-zen-plugin="steps">x</div>`)
	f.with("p1.md", func(p *Page) { p.JS = []string{"/_plugins/steps/steps.js?v=1"} })
	f.assets["/_plugins/steps/steps.js"] = entry
	for k, v := range extra {
		f.assets["/_plugins/steps/"+k] = v
	}
	return f
}

func moduleMap(t *testing.T, page, key string) map[string]string {
	t.Helper()
	for _, m := range moduleRE.FindAllStringSubmatch(page, -1) {
		if m[1] == key {
			var files map[string]string
			if err := json.Unmarshal([]byte(m[2]), &files); err != nil {
				t.Fatal(err)
			}
			return files
		}
	}
	return nil
}

func TestPortableCarriesImports(t *testing.T) {
	entry := "import { c } from \"./svgclean.js\";\nimport \"./sub/x.js\";\nexport default { c }"
	extra := map[string]string{
		"svgclean.js": "import { d } from './sub/x.js';\nexport const c = d",
		"sub/x.js":    "import './y.js';\nexport const d = 1",
		"sub/y.js":    "export const y = 2",
	}
	rep, out := build(t, listingFake{importsFake(entry, extra)}, Options{Portable: true})
	if len(rep.Warnings) != 0 {
		t.Errorf("warnings %v", rep.Warnings)
	}
	for _, page := range []string{read(t, out, "p1.html"), read(t, out, "print.html")} {
		files := moduleMap(t, page, "plugin:steps")
		want := map[string]string{"steps.js": entry, "svgclean.js": extra["svgclean.js"], "sub/x.js": extra["sub/x.js"], "sub/y.js": extra["sub/y.js"]}
		if !reflect.DeepEqual(files, want) {
			t.Errorf("module map %v", files)
		}
	}
	p1 := read(t, out, "p1.html")
	// The page lists only the entry script.
	contains(t, "p1", p1, `"js":["/_plugins/steps/steps.js"]`)
	lacks(t, "p1", p1, `"/_plugins/steps/svgclean.js"`)
	// Carried files are not copied beside the page.
	for _, f := range []string{"steps.js", "svgclean.js", "sub/x.js", "sub/y.js"} {
		if has(out, "_zen/plugins/steps/"+f) {
			t.Errorf("portable build copied %s", f)
		}
	}

	// A file imported twice and a cycle are carried once each (the runtime fails the cycle).
	cyc := map[string]string{"a.js": "import './b.js'", "b.js": "import './a.js'"}
	rep, out = build(t, listingFake{importsFake("import './a.js'\nimport './b.js'\nexport default {}", cyc)}, Options{Portable: true})
	if len(rep.Warnings) != 0 || len(moduleMap(t, read(t, out, "p1.html"), "plugin:steps")) != 3 {
		t.Errorf("cycle: %v %v", rep.Warnings, moduleMap(t, read(t, out, "p1.html"), "plugin:steps"))
	}

	// Hosted: unchanged. Files are copied, nothing is inlined.
	rep, out = build(t, listingFake{importsFake(entry, extra)}, Options{})
	p1 = read(t, out, "p1.html")
	lacks(t, "hosted", p1, "data-zen-module")
	if len(rep.Warnings) != 0 || read(t, out, "_zen/plugins/steps/steps.js") != entry || read(t, out, "_zen/plugins/steps/svgclean.js") != extra["svgclean.js"] {
		t.Errorf("hosted: %v", rep.Warnings)
	}
}

func TestPortableRejectsOtherImports(t *testing.T) {
	for name, tc := range map[string]struct {
		entry string
		extra map[string]string
	}{
		"bare":          {"import x from 'lodash';\nexport default {}", nil},
		"absolute":      {"import x from '/_plugins/steps/svgclean.js';\nexport default {}", map[string]string{"svgclean.js": "export default 1"}},
		"leaves module": {"import x from '../other/x.js';\nexport default {}", nil},
		"dynamic":       {"export default { async mount() { await import('./svgclean.js') } }", map[string]string{"svgclean.js": "export default 1"}},
		"deep bare":     {"import x from './svgclean.js';\nexport default {}", map[string]string{"svgclean.js": "import y from 'y'; export default 1"}},
		"deep dynamic":  {"import x from './svgclean.js';\nexport default {}", map[string]string{"svgclean.js": "export default () => import(u)"}},
	} {
		t.Run(name, func(t *testing.T) {
			rep, out := build(t, listingFake{importsFake(tc.entry, tc.extra)}, Options{Portable: true})
			if !hasWarn(rep, "uses imports; not supported in portable mode") {
				t.Errorf("no warning: %v", rep.Warnings)
			}
			p1 := read(t, out, "p1.html")
			lacks(t, "p1", p1, `data-zen-module="plugin:steps"`, "steps.js")
		})
	}
	// A relative import of a file the module does not have is also left out, with its own warning.
	rep, out := build(t, listingFake{importsFake("import x from './gone.js';\nexport default {}", nil)}, Options{Portable: true})
	if !hasWarn(rep, "gone.js") {
		t.Errorf("no warning: %v", rep.Warnings)
	}
	lacks(t, "p1", read(t, out, "p1.html"), `data-zen-module="plugin:steps"`)
}

const (
	wantBrowserWarn = "lini: browser draws in the reader's browser, which a portable site cannot do; Lini figures are images made by the lini tool"
	wantNoToolWarn  = "Lini figures in a portable site need the lini tool: install it with `cargo install lini`; they are shown as source"
)

// The lini plugin warns on every figure that the browser mode is read as auto; the build reports it once.
func TestPortableLiniWarnsOnce(t *testing.T) {
	f := liniFake()
	for _, p := range []string{"a.md", "b.md", "c.md"} {
		f.page(p, p, liniStatic).with(p, func(pg *Page) {
			pg.CSS = []string{"/_plugins/lini/lini.css?v=1"}
			pg.Warnings = []string{wantBrowserWarn, wantBrowserWarn}
		})
	}
	rep, _ := build(t, listingFake{f}, Options{Portable: true})
	if len(rep.Warnings) != 1 || rep.Warnings[0] != "site: "+wantBrowserWarn {
		t.Errorf("warnings %q", rep.Warnings)
	}
}

// Without the tool the figures stay source and lini.js (which draws with a Worker) is left out: one warning, not one per page.
func TestPortableLiniWithoutTool(t *testing.T) {
	f := liniFake()
	f.assets["/_plugins/lini/lini.js"] = "import { q } from './queue.js';\nconst w = (u) => import(u);\nexport default {}"
	f.assets["/_plugins/lini/queue.js"] = "export const q = 1"
	for _, p := range []string{"a.md", "b.md", "c.md"} {
		f.page(p, p, liniBrowser).with(p, func(pg *Page) {
			pg.CSS = []string{"/_plugins/lini/lini.css?v=1"}
			pg.JS = []string{"/_plugins/lini/lini.js?v=1"}
		})
	}
	rep, out := build(t, listingFake{f}, Options{Portable: true})
	if len(rep.Warnings) != 1 || rep.Warnings[0] != "site: "+wantNoToolWarn {
		t.Errorf("warnings %q", rep.Warnings)
	}
	a := read(t, out, "a.html")
	contains(t, "a", a, `<pre>`)
	lacks(t, "a", a, `data-zen-module="plugin:lini"`)
	// Hosted keeps the script and says nothing.
	rep, out = build(t, listingFake{f}, Options{})
	if len(rep.Warnings) != 0 || !strings.Contains(read(t, out, "a.html"), "lini.js") {
		t.Errorf("hosted: %v", rep.Warnings)
	}
}

// The warning reaches the site as the renderer wraps it (plugin "lini": …), from the real plugin through the
// real render path, once per figure and page: the build still reports it once.
func TestPortableLiniWarnsOnceThroughRender(t *testing.T) {
	reg := plugins.NewRegistry()
	if err := reg.Register(lini.New()); err != nil {
		t.Fatal(err)
	}
	r := renderer.New(reg, config.Default(), nil).WithOutput("site", map[string]string{"lini": "browser", "portable": "true"})
	f := liniFake()
	for _, p := range []string{"a.md", "b.md", "c.md"} {
		pg, err := r.Render(p, []byte("```lini\n|box| \"A\"\n```\n\n```lini\n|box| \"B\"\n```\n"))
		if err != nil {
			t.Fatal(err)
		}
		if len(pg.Warnings) == 0 || !strings.HasSuffix(pg.Warnings[0], lini.BrowserInPortable) {
			t.Fatalf("the render gave %q", pg.Warnings)
		}
		f.page(p, p, pg.HTML).with(p, func(x *Page) { x.Warnings = pg.Warnings })
	}
	if lini.BrowserInPortable != wantBrowserWarn || LiniBrowserWarn != wantBrowserWarn {
		t.Error("the lini message and the site's copy differ")
	}
	rep, _ := build(t, listingFake{f}, Options{Portable: true})
	if len(rep.Warnings) != 1 || rep.Warnings[0] != "site: "+wantBrowserWarn {
		t.Errorf("warnings %q", rep.Warnings)
	}
}
