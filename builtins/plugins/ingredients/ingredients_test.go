package ingredients

import (
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
)

func page(t *testing.T, src string) render.Page {
	t.Helper()
	reg := plugins.NewRegistry()
	if err := reg.Register(New()); err != nil {
		t.Fatal(err)
	}
	p, err := render.New(reg, nil, nil).Render("recipes/a.md", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func block(list string) string { return ":::ingredients{servings=4}\n" + list + "\n:::\n" }

func TestBlock(t *testing.T) {
	p := page(t, block("- 200 g flour\n\n### Top\n\n- **2** eggs, [free range](https://example.com)\n- [ ] 3 pears\n- <script>alert(1)</script>"))
	for _, w := range []string{`class="zi-bar zen-block"`, `<span class="zi-count">4</span>`, `class="zi-list"`, "<h3", `data-amount="200"`, `data-kind="metric"`,
		`<strong><span class="zi-amount" data-amount="2">2</span></strong> eggs`, `data-amount="3"`, `href="https://example.com"`} {
		if !strings.Contains(p.HTML, w) {
			t.Errorf("missing %q in\n%s", w, p.HTML)
		}
	}
	if strings.Contains(p.HTML, "<script") {
		t.Errorf("a script got through:\n%s", p.HTML)
	}
	if len(p.Warnings) != 0 {
		t.Errorf("warnings %v", p.Warnings)
	}
	if len(p.Assets.JS) != 1 || len(p.Assets.CSS) != 1 {
		t.Errorf("assets %+v", p.Assets)
	}
	if w := strings.Join(page(t, ":::ingredients{servings=4 bogus=1}\n- 1 egg\n:::\n").Warnings, " "); !strings.Contains(w, "bogus") {
		t.Errorf("an unknown option gives no warning: %q", w)
	}
}

func TestServings(t *testing.T) {
	const list = ":::ingredients\n- 1 egg\n:::\n"
	for fm, want := range map[string]string{"servings: 6": "6", `servings: "6"`: "6"} {
		if p := page(t, "---\n"+fm+"\n---\n"+list); !strings.Contains(p.HTML, `<span class="zi-count">`+want+`<`) || len(p.Warnings) != 0 {
			t.Errorf("%s: %v\n%s", fm, p.Warnings, p.HTML)
		}
	}
	if p := page(t, "---\nservings: 6\n---\n"+block("- 1 egg")); !strings.Contains(p.HTML, `<span class="zi-count">4<`) {
		t.Errorf("the option wins:\n%s", p.HTML)
	}
	for _, fm := range []string{"title: x", "servings: many", "servings: 0", "servings: 1000", "servings: 2.5"} {
		p := page(t, "---\n"+fm+"\n---\n"+list)
		if strings.Contains(p.HTML, "zi-bar") || !strings.Contains(p.HTML, "1 egg") || !strings.Contains(strings.Join(p.Warnings, " "), "servings") {
			t.Errorf("%s: want the plain list and a warning: %v\n%s", fm, p.Warnings, p.HTML)
		}
	}
	if p := page(t, ":::ingredients{servings=few}\n- 1 egg\n:::\n"); strings.Contains(p.HTML, "zi-bar") || !strings.Contains(p.HTML+strings.Join(p.Warnings, " "), "few") {
		t.Errorf("a wrong option: %v\n%s", p.Warnings, p.HTML)
	}
	// Nothing to scale: no bar.
	if p := page(t, block("- salt\n- pepper")); strings.Contains(p.HTML, "zi-bar") {
		t.Errorf("a bar with nothing to scale:\n%s", p.HTML)
	}
}

func TestAmounts(t *testing.T) {
	amt := func(attrs, text string) string { return `<span class="zi-amount" ` + attrs + `>` + text + `</span>` }
	for in, want := range map[string]string{
		"200 g flour":             amt(`data-amount="200" data-kind="metric"`, "200") + " g flour",
		"200g flour":              amt(`data-amount="200" data-kind="metric"`, "200") + "g flour",
		"1.5 l water":             amt(`data-amount="1.5" data-kind="metric"`, "1.5") + " l water",
		"1,5 l apă":               amt(`data-amount="1.5" data-kind="metric" data-sep="comma"`, "1,5") + " l apă",
		"0.125 l milk":            amt(`data-amount="0.125" data-kind="metric"`, "0.125") + " l milk",
		"1/2 lemon":               amt(`data-amount="0.5"`, "1/2") + " lemon",
		"1 1/2 cups milk":         amt(`data-amount="1.5"`, "1 1/2") + " cups milk",
		"½ onion":                 amt(`data-amount="0.5"`, "½") + " onion",
		"1½ tbsp oil":             amt(`data-amount="1.5"`, "1½") + " tbsp oil",
		"2-3 carrots":             amt(`data-amount="2" data-to="3"`, "2-3") + " carrots",
		"2–3 carrots":             amt(`data-amount="2" data-to="3"`, "2–3") + " carrots",
		"2 to 3 carrots":          amt(`data-amount="2" data-to="3"`, "2 to 3") + " carrots",
		"200 g (7 oz) flour":      amt(`data-amount="200" data-kind="metric"`, "200") + " g (" + amt(`data-amount="7"`, "7") + " oz) flour",
		"7 oz / 200 g flour":      amt(`data-amount="7"`, "7") + " oz / " + amt(`data-amount="200" data-kind="metric"`, "200") + " g flour",
		"1 cup (2 sticks) butter": amt(`data-amount="1"`, "1") + " cup (" + amt(`data-amount="2"`, "2") + " sticks) butter",
		"2 tins (400 g each)":     amt(`data-amount="2"`, "2") + " tins (400 g each)",
		"1 28-oz tin":             amt(`data-amount="1"`, "1") + " 28-oz tin",
		"2 x 400 g tins":          amt(`data-amount="2"`, "2") + " x 400 g tins",
		"200 g (70% cocoa) dark":  amt(`data-amount="200" data-kind="metric"`, "200") + " g (70% cocoa) dark",
		"200 g - 300 g rice":      amt(`data-amount="200" data-kind="metric"`, "200") + " g - " + amt(`data-amount="300" data-kind="metric"`, "300") + " g rice",
		"1 cup plus 2 tbsp milk":  amt(`data-amount="1"`, "1") + " cup plus " + amt(`data-amount="2"`, "2") + " tbsp milk",
		"1 lb 4 oz beef":          amt(`data-amount="1"`, "1") + " lb " + amt(`data-amount="4"`, "4") + " oz beef",
		"3":                       amt(`data-amount="3"`, "3"),
		"2 gherkins":              amt(`data-amount="2"`, "2") + " gherkins",
	} {
		p := page(t, block("- "+in))
		if !strings.Contains(p.HTML, "<li>"+want+"</li>") || len(p.Warnings) != 0 {
			t.Errorf("%q: %v\nwant %s\n%s", in, p.Warnings, want, p.HTML)
		}
	}
	for _, in := range []string{"salt", "a pinch of salt", "1-inch piece of ginger", "70% chocolate", "00 flour", "7up"} {
		p := page(t, block("- 1 egg\n- "+in))
		if !strings.Contains(p.HTML, "<li>"+in+"</li>") || len(p.Warnings) != 0 {
			t.Errorf("%q should stay as written: %v\n%s", in, p.Warnings, p.HTML)
		}
	}
}

func TestUnclearAmounts(t *testing.T) {
	for _, in := range []string{"1.500 g flour", "1,500 g flour", "1/0 cup milk"} {
		p := page(t, block("- 1 egg\n- "+in))
		amount := strings.Fields(in)[0]
		if !strings.Contains(p.HTML, "<li>"+in+"</li>") || len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], amount) {
			t.Errorf("%q: %v\n%s", in, p.Warnings, p.HTML)
		}
	}
}
