package site

import (
	"strings"
	"testing"
)

const liniStatic = `<div data-zen-plugin="lini" data-zen-name="lini"><div class="zen-lini zen-lini-static" data-drawn><img src="data:image/svg+xml;base64,PHN2Zz48L3N2Zz4=" alt="Lini figure"></div></div>`
const liniBrowser = `<div data-zen-plugin="lini" data-zen-name="lini"><div class="zen-lini"><pre>|box| "A"</pre></div></div>`

// liniFake serves the lini plugin's files as the app does: the script, the style and the compiler.
func liniFake() *fake {
	f := newFake()
	f.assets["/_plugins/lini/lini.css"] = ".zen-lini{}"
	f.assets["/_plugins/lini/lini.js"] = "/*lini.js*/"
	f.assets["/_plugins/lini/lini_wasm.js"] = "/*wasm glue*/"
	f.assets["/_plugins/lini/lini_wasm_bg.wasm"] = "\x00asm"
	f.assets["/_plugins/lini/lini.worker.js"] = "/*worker*/"
	return f
}

func compilerFiles(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	for name := range listing(t, dir) {
		if strings.Contains(name, "lini_wasm") {
			out = append(out, name)
		}
	}
	return out
}

// A site whose figures are all drawn already carries no compiler and loads no lini script.
func TestStaticSiteHasNoCompiler(t *testing.T) {
	for _, portable := range []bool{false, true} {
		f := liniFake()
		f.page("a.md", "A", liniStatic).with("a.md", func(p *Page) { p.CSS = []string{"/_plugins/lini/lini.css?v=1"} })
		f.page("b.md", "B", liniStatic).with("b.md", func(p *Page) { p.CSS = []string{"/_plugins/lini/lini.css?v=1"} })
		_, out := build(t, listingFake{f}, Options{Portable: portable})
		if got := compilerFiles(t, out); len(got) != 0 {
			t.Errorf("portable=%v: the compiler was copied: %v", portable, got)
		}
		if has(out, "_zen/plugins/lini/lini.js") || has(out, "_zen/plugins/lini/lini.worker.js") {
			t.Errorf("portable=%v: a lini script was copied: %v", portable, listing(t, out))
		}
		if !has(out, "_zen/plugins/lini/lini.css") {
			t.Errorf("portable=%v: the style is still needed", portable)
		}
		if page := read(t, out, "a.html"); strings.Contains(page, "lini.js") || !strings.Contains(page, "zen-lini-static") {
			t.Errorf("portable=%v: page:\n%s", portable, page)
		}
	}
}

// One figure that the browser draws brings the compiler back, for the whole site; static figures stay as they are.
func TestMixedPageKeepsCompiler(t *testing.T) {
	f := liniFake()
	f.page("a.md", "A", liniStatic+liniBrowser).with("a.md", func(p *Page) {
		p.CSS = []string{"/_plugins/lini/lini.css?v=1"}
		p.JS = []string{"/_plugins/lini/lini.js?v=1"}
	})
	f.page("b.md", "B", liniStatic).with("b.md", func(p *Page) { p.CSS = []string{"/_plugins/lini/lini.css?v=1"} })
	_, out := build(t, listingFake{f}, Options{Portable: false})
	if got := compilerFiles(t, out); len(got) != 2 {
		t.Errorf("the compiler files: %v", got)
	}
	if !has(out, "_zen/plugins/lini/lini.js") {
		t.Errorf("the script is missing: %v", listing(t, out))
	}
	if page := read(t, out, "a.html"); !strings.Contains(page, "zen-lini-static") || !strings.Contains(page, "<pre>") {
		t.Errorf("a.html:\n%s", page)
	}
}

// A plugin with styles and no script of its own keeps its extra files, as before.
func TestStyleOnlyPluginKeepsExtras(t *testing.T) {
	f := newFake()
	f.page("a.md", "A", `<div data-zen-plugin="fancy">x</div>`).with("a.md", func(p *Page) { p.CSS = []string{"/_plugins/fancy/fancy.css?v=1"} })
	f.assets["/_plugins/fancy/fancy.css"] = "@font-face{src:url(f.woff2)}"
	f.assets["/_plugins/fancy/f.woff2"] = "font"
	_, out := build(t, listingFake{f}, Options{})
	if !has(out, "_zen/plugins/fancy/f.woff2") {
		t.Errorf("the style's font was not copied: %v", listing(t, out))
	}
}

// A static figure is a data: image: the pages' content security policy must let it show, and nothing else of data:.
func TestCSPAllowsDataImages(t *testing.T) {
	for _, portable := range []bool{false, true} {
		f := liniFake()
		f.page("a.md", "A", liniStatic)
		_, out := build(t, listingFake{f}, Options{Portable: portable})
		for _, file := range []string{"a.html", "print.html"} {
			page := read(t, out, file)
			if !strings.Contains(page, "img-src ") || !strings.Contains(page, " data: https:") {
				t.Errorf("portable=%v %s: img-src does not allow data:", portable, file)
			}
			if strings.Contains(page, "default-src data:") || strings.Contains(page, "script-src data:") || strings.Contains(page, "script-src 'self' data:") {
				t.Errorf("portable=%v %s: data: is allowed beyond images", portable, file)
			}
		}
	}
}
