package config

import (
	"reflect"
	"strings"
	"testing"
)

// export.theme is read into a Theme: every key, with the folder's keys (and tokens) over the global ones.
func TestThemeParsed(t *testing.T) {
	c := loadKeys(t, "", `export:
  theme:
    name: paper
    scheme: dark
    switch: true
    tokens:
      accent: "#0b5fff"
      fg: "#1a1a1a"
      font-body: "Georgia, serif"
      font-ui: Inter, system-ui, sans-serif
      radius: 8px
      measure: 70ch
    dark:
      accent: "#7aa7ff"
    css: [theme/site.css, theme/more.css]
    logo: images/logo.svg
    favicon: images/icon.png
    footer: "© 2026 Ada · [Source](https://example.com)"
    social: images/card.png
`)
	th, warns := c.Theme()
	if len(warns) != 0 {
		t.Fatalf("warnings: %v", warns)
	}
	want := Theme{
		Name: "paper", Scheme: "dark", Switch: true,
		Tokens: map[string]string{"accent": "#0b5fff", "fg": "#1a1a1a", "font-body": "Georgia, serif", "font-ui": "Inter, system-ui, sans-serif", "radius": "8px", "measure": "70ch"},
		Dark:   map[string]string{"accent": "#7aa7ff"},
		CSS:    []string{"theme/site.css", "theme/more.css"},
		Logo:   "images/logo.svg", Favicon: "images/icon.png", Social: "images/card.png",
		Footer: "© 2026 Ada · [Source](https://example.com)",
	}
	if !reflect.DeepEqual(th, want) {
		t.Errorf("got  %+v\nwant %+v", th, want)
	}
	if !th.Set() {
		t.Error("a theme with keys is set")
	}
}

func TestThemeUnset(t *testing.T) {
	for _, in := range []string{"", "export:\n  out: x\n", "export:\n  theme:\n    scheme: dark\n"} {
		th, warns := loadKeys(t, "", in).Theme()
		if th.Set() || len(warns) != 0 {
			t.Errorf("%q: %+v set, warns %v", in, th, warns)
		}
	}
	var nilCfg *Config
	if th, _ := nilCfg.Theme(); th.Set() {
		t.Error("nil config")
	}
}

// The folder wins over the global config key by key, tokens and dark one by one too.
func TestThemeMerged(t *testing.T) {
	c := loadKeys(t,
		"export:\n  theme:\n    name: docs\n    footer: global\n    tokens:\n      accent: red\n      fg: black\n    dark:\n      fg: white\n",
		"export:\n  theme:\n    name: paper\n    tokens:\n      accent: blue\n")
	th, warns := c.Theme()
	if len(warns) != 0 {
		t.Fatal(warns)
	}
	if th.Name != "paper" || th.Footer != "global" || th.Tokens["accent"] != "blue" || th.Tokens["fg"] != "black" || th.Dark["fg"] != "white" {
		t.Errorf("merged: %+v", th)
	}
}

// A bad value is a warning and is dropped; the rest is kept.
func TestThemeBadValues(t *testing.T) {
	c := loadKeys(t, "", `export:
  theme:
    name: "../x"
    tokens:
      accent: "red; } body { display:none"
      fg: "url(https://x)"
      bg: "#12345"
      rule: "#abc"
      font-ui: "Inter</style>"
      radius: 8
      measure: wide
      colour: red
      focus: rgb(10 20 30 / 50%)
    dark: nope
    css: [ok.css, ../up.css, /abs.css, "a\\b.css", 3]
    logo: /etc/passwd
    favicon: icon.gif
    social: ../card.png
    footer: "line one\nline two"
    switch: maybe
`)
	th, warns := c.Theme()
	if th.Name != "" {
		t.Errorf("name kept: %q", th.Name)
	}
	if !reflect.DeepEqual(th.Tokens, map[string]string{"rule": "#abc", "focus": "rgb(10 20 30 / 50%)"}) {
		t.Errorf("tokens: %v", th.Tokens)
	}
	if !reflect.DeepEqual(th.CSS, []string{"ok.css"}) || th.Logo != "" || th.Favicon != "" || th.Social != "" || th.Footer != "line one" || th.Switch || th.Dark != nil {
		t.Errorf("kept: %+v", th)
	}
	all := strings.Join(warns, "\n")
	for _, w := range []string{
		"export.theme.name", "export.theme.tokens.accent", "export.theme.tokens.fg", "export.theme.tokens.bg",
		"export.theme.tokens.font-ui", "export.theme.tokens.radius", "export.theme.tokens.measure", "export.theme.tokens.colour: not a theme token",
		"export.theme.dark", "export.theme.css", "export.theme.logo", "export.theme.favicon", "export.theme.social", "export.theme.footer", "export.theme.switch",
	} {
		if !strings.Contains(all, w) {
			t.Errorf("no warning for %s in\n%s", w, all)
		}
	}
	// Values never reach a warning as they are (they may hold anything).
	if strings.Contains(all, "</style>") || strings.Contains(all, "display:none") {
		t.Errorf("a value is quoted in the warnings:\n%s", all)
	}
}

func TestValidToken(t *testing.T) {
	good := map[string][]string{
		"accent":    {"#fff", "#ffff", "#0b5fff", "#0b5fff80", "red", "RebeccaPurple", "transparent", "currentColor", "rgb(1, 2, 3)", "rgba(1,2,3,.5)", "hsl(210 50% 40%)", "oklch(0.7 0.1 200)", "color-mix(in srgb, red 40%, blue)"},
		"font-body": {"Georgia, serif", `"New York", Georgia, serif`, "'Iowan Old Style', serif", "system-ui"},
		"radius":    {"0", "8px", "0.5rem", ".25em"},
		"measure":   {"70ch", "40rem", "720px", "60em"},
	}
	bad := map[string][]string{
		"accent":    {"", "#ggg", "#12345", "notacolour", "red;", "rgb(1,2,3", "url(x)", "rgb(1,2,3)) x", "var(--x)", "expression(alert(1))", "red}"},
		"font-body": {"", "Georgia; color: red", "a{b}", `"unclosed, serif`, "x</style>", "url(x)", strings.Repeat("a", 300)},
		"radius":    {"", "8", "-1px", "8 px", "calc(1px)", "1vw"},
		"measure":   {"", "70", "wide", "50%"},
		"nope":      {"red"},
	}
	for k, vs := range good {
		for _, v := range vs {
			if !ValidToken(k, v) {
				t.Errorf("%s: %q refused", k, v)
			}
		}
	}
	for k, vs := range bad {
		for _, v := range vs {
			if ValidToken(k, v) {
				t.Errorf("%s: %q accepted", k, v)
			}
		}
	}
	// Every documented token has a kind.
	for _, k := range ThemeTokens {
		if tokenKinds[k] == "" {
			t.Errorf("%s has no kind", k)
		}
	}
}

// A theme.yml (a folder theme, or a built-in one) gives tokens, dark and css.
func TestParseThemeFile(t *testing.T) {
	f, warns, err := ParseThemeFile([]byte("tokens:\n  accent: '#0b5fff'\n  bad: x\ndark:\n  accent: '#7aa7ff'\ncss: [site.css, ../x.css]\ndescription: Blue\n"))
	if err != nil {
		t.Fatal(err)
	}
	if f.Tokens["accent"] != "#0b5fff" || f.Dark["accent"] != "#7aa7ff" || !reflect.DeepEqual(f.CSS, []string{"site.css"}) || f.Description != "Blue" {
		t.Errorf("%+v", f)
	}
	if len(warns) != 2 {
		t.Errorf("warns %v", warns)
	}
	if _, _, err := ParseThemeFile([]byte("- a\n")); err == nil {
		t.Error("a list is not a theme")
	}
}
