package site

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/zenmark-org/zenmd/engine/config"
)

// Theme is the look of a site (engine/export-theme): what the caller resolved from export.theme. nil, the default,
// leaves the site exactly as the app looks.
type Theme struct {
	// Tokens and Dark are design tokens (config.ThemeTokens), written into _zen/theme.css as custom properties. A
	// value that is not a valid token (config.ValidToken) is left out with a warning. Without Dark, Tokens hold in
	// both schemes.
	Tokens, Dark map[string]string
	// Files are the files of the theme's folder (stylesheets, fonts, images), copied into _zen/theme/ as they are;
	// CSS names the stylesheets among them, loaded in order after the plugins' styles.
	Files map[string][]byte
	CSS   []string
	// UserCSS are export.theme.css: stylesheets of the folder (workspace paths), loaded last.
	UserCSS []string
	// Logo, Favicon and Social are workspace paths, copied like any file a page links to.
	Logo, Favicon, Social string
	// Footer is one line of HTML, already sanitised like page text by the caller.
	Footer template.HTML
	// Title is the site's title, beside the logo in the sidebar header.
	Title string
	// Switch shows a light/dark switch in the top bar when the scheme is auto.
	Switch bool
}

const themeDir = zenDir + "/theme"

// themeOut is what a theme writes once per build and every page links to (paths from the site root).
type themeOut struct {
	css                   []string // stylesheets after the plugins' ones, in order
	logo, favicon, social string
}

// remoteCSSRE finds what loads from the web in a stylesheet: @import of an http(s) URL, or url(http…).
var remoteCSSRE = regexp.MustCompile(`(?i)(@import\s+(url\()?\s*["']?\s*(https?:)?//|url\(\s*["']?\s*(https?:)?//)`)

// prepareTheme writes the theme's files and theme.css and checks its paths. It runs before the pages.
func (s *site) prepareTheme() error {
	th := s.o.Theme
	if th == nil {
		return nil
	}
	out := &themeOut{}
	names := make([]string, 0, len(th.Files))
	for n := range th.Files {
		names = append(names, n)
	}
	sort.Strings(names)
	written := map[string]bool{}
	for _, n := range names {
		rel, ok := cleanRel(n)
		if !ok {
			s.warn("", "theme file "+shorten(n)+" is outside the theme's folder; left out")
			continue
		}
		data := th.Files[n]
		if strings.EqualFold(path.Ext(rel), ".css") && remoteCSSRE.Match(data) {
			s.warn("", "theme stylesheet "+rel+" loads files from the web; the site's security policy blocks them, so copy them into the theme")
		}
		if err := s.writeFile(themeDir+"/"+rel, data); err != nil {
			return err
		}
		written[n] = true
	}
	for _, c := range th.CSS {
		if !written[c] {
			if _, ok := cleanRel(c); ok {
				s.warn("", "theme stylesheet "+shorten(c)+" is missing; left out")
			}
			continue
		}
		out.css = append(out.css, themeDir+"/"+c)
	}
	css, warns := themeCSS(th.Tokens, th.Dark)
	for _, w := range warns {
		s.warn("", w)
	}
	if err := s.writeFile(zenDir+"/theme.css", css); err != nil {
		return err
	}
	out.css = append(out.css, zenDir+"/theme.css")
	for _, u := range th.UserCSS {
		if p, ok := s.themeFile("export.theme.css", u); ok {
			out.css = append(out.css, p)
		}
	}
	out.logo, _ = s.themeFile("export.theme.logo", th.Logo)
	out.favicon, _ = s.themeFile("export.theme.favicon", th.Favicon)
	out.social, _ = s.themeFile("export.theme.social", th.Social)
	s.theme = out
	return nil
}

// themeFile copies a file of the folder named by export.theme; "" and false (with a warning) when it cannot be.
func (s *site) themeFile(key, p string) (string, bool) {
	if p == "" {
		return "", false
	}
	rel, ok := cleanRel(p)
	if !ok {
		s.warn("", key+": "+shorten(p)+" is outside the folder; left out")
		return "", false
	}
	if _, err := s.copyThemeFile(rel); err != nil {
		s.warn("", key+": "+shorten(rel)+": "+err.Error()+"; left out")
		return "", false
	}
	return rel, true
}

// themeCSS is _zen/theme.css: the tokens as custom properties for light and dark, and the rules that use the
// tokens zen.css does not know (the measure). Every value is checked again here.
func themeCSS(light, dark map[string]string) ([]byte, []string) {
	var warns []string
	decls := func(m map[string]string, where string) string {
		var b strings.Builder
		for _, k := range config.ThemeTokens {
			v, ok := m[k]
			if !ok {
				continue
			}
			if !config.ValidToken(k, v) {
				warns = append(warns, fmt.Sprintf("export.theme.%s.%s: not a valid value; the default is kept", where, k))
				continue
			}
			fmt.Fprintf(&b, "  --%s: %s;\n", k, v)
		}
		for k := range m {
			if !inList(config.ThemeTokens, k) {
				warns = append(warns, fmt.Sprintf("export.theme.%s.%s: not a theme token; left out", where, k))
			}
		}
		// Primary buttons follow the accent unless the theme sets their colour.
		if _, ok := m["accent"]; ok && config.ValidToken("accent", m["accent"]) {
			if _, set := m["btn-primary-bg"]; !set {
				b.WriteString("  --btn-primary-bg: var(--accent);\n")
			}
		}
		return b.String()
	}
	var b bytes.Buffer
	b.WriteString("/* The site's theme (export.theme), written by zenmd. Loaded after zen.css and the theme's stylesheets. */\n")
	l := decls(light, "tokens")
	if len(dark) == 0 {
		// Without dark: the light values hold in both schemes (and over tokens.css's dark values).
		if l != "" {
			fmt.Fprintf(&b, ":root,\n:root:not([data-theme=\"light\"]) {\n%s}\n", l)
		}
	} else {
		if l != "" {
			fmt.Fprintf(&b, ":root {\n%s}\n", l)
		}
		if d := decls(dark, "dark"); d != "" {
			fmt.Fprintf(&b, "@media (prefers-color-scheme: dark) {\n  :root:not([data-theme=\"light\"]) {\n%s  }\n}\n", indent(d))
			fmt.Fprintf(&b, ":root[data-theme=\"dark\"] {\n%s}\n", d)
		}
	}
	if _, ok := light["measure"]; ok || dark["measure"] != "" {
		b.WriteString(".zen-page { max-width: calc(var(--measure) + 2 * var(--zen-page-pad-x)); }\n.zen-page[data-layout] { max-width: none; }\n")
	}
	sort.Strings(warns)
	return b.Bytes(), warns
}

func indent(s string) string {
	lines := strings.SplitAfter(s, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = "  " + l
		}
	}
	return strings.Join(lines, "")
}

func inList(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var (
	firstParaRE = regexp.MustCompile(`(?s)<p(\s[^>]*)?>(.*?)</p>`)
	tagRE       = regexp.MustCompile(`(?s)<[^>]*>`)
	spaceRE     = regexp.MustCompile(`\s+`)
)

// firstParagraph is the text of the page's first paragraph, for og:description: tags removed, at most 300 characters.
func firstParagraph(body string) string {
	m := firstParaRE.FindStringSubmatch(body)
	if m == nil {
		return ""
	}
	t := strings.TrimSpace(spaceRE.ReplaceAllString(html.UnescapeString(tagRE.ReplaceAllString(m[2], "")), " "))
	if r := []rune(t); len(r) > 300 {
		t = strings.TrimSpace(string(r[:299])) + "…"
	}
	return t
}
