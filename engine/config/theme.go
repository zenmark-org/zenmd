package config

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Theme is export.theme (engine/export-theme): the look of an exported website. The app itself never reads it.
// Every value has been checked: a token is a valid CSS colour, length or font list, and a path is relative and
// inside the folder (no "..", no absolute path). What was dropped is in the warnings of Config.Theme.
type Theme struct {
	Name, Scheme                  string
	Tokens, Dark                  map[string]string
	CSS                           []string
	Logo, Favicon, Footer, Social string
	Switch                        bool
}

// Set reports whether the theme changes anything beyond the scheme: a folder without it exports as before.
func (t Theme) Set() bool {
	return t.Name != "" || len(t.Tokens) > 0 || len(t.Dark) > 0 || len(t.CSS) > 0 || t.Logo != "" || t.Favicon != "" ||
		t.Footer != "" || t.Social != "" || t.Switch
}

// ThemeTokens are the design tokens a theme may set, in the order theme.css writes them. Each is the CSS custom
// property of the same name (accent is --accent). docs/public/zenmd lists them for theme authors.
var ThemeTokens = []string{
	"bg", "bg-subtle", "fg", "fg-muted", "rule", "accent", "focus",
	"btn-bg", "btn-bg-hover", "btn-primary-bg", "btn-primary-fg",
	"font-body", "font-ui", "font-mono",
	"radius", "measure",
}

// tokenKinds says how each token is checked: colour, font, length or measure.
var tokenKinds = map[string]string{
	"bg": "colour", "bg-subtle": "colour", "fg": "colour", "fg-muted": "colour", "rule": "colour", "accent": "colour", "focus": "colour",
	"btn-bg": "colour", "btn-bg-hover": "colour", "btn-primary-bg": "colour", "btn-primary-fg": "colour",
	"font-body": "font", "font-ui": "font", "font-mono": "font",
	"radius": "length", "measure": "measure",
}

// ThemeFaviconExts are the favicon types.
var ThemeFaviconExts = []string{".png", ".svg", ".ico"}

var (
	hexColourRE = regexp.MustCompile(`^#([0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`)
	// A colour function: rgb(), hsl(), oklch(), color-mix() … with numbers, percents, words, commas and slashes
	// inside, one level of nesting at most (color-mix(in srgb, rgb(…) 40%, blue)).
	colourFnRE = regexp.MustCompile(`^(rgba?|hsla?|hwb|lab|lch|oklab|oklch|color|color-mix)\(([-a-zA-Z0-9.,%/ #]|\((rgba?|hsla?|hwb|lab|lch|oklab|oklch|color)\([-a-zA-Z0-9.,%/ ]*\)\))*\)$`)
	lengthRE   = regexp.MustCompile(`^(0|[0-9]*\.?[0-9]+(px|rem|em))$`)
	measureRE  = regexp.MustCompile(`^[0-9]*\.?[0-9]+(ch|rem|em|px)$`)
	// A font family: letters, digits, spaces, '.', '_' and '-', or a quoted name of those.
	fontFamilyRE = regexp.MustCompile(`^\s*("[A-Za-z0-9 ._-]+"|'[A-Za-z0-9 ._-]+'|-?[A-Za-z0-9][A-Za-z0-9 ._-]*)\s*$`)
	themeNameRE  = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
)

// namedColours are the CSS colour keywords (CSS Color 4), lower case.
var namedColours = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(`transparent currentcolor aliceblue antiquewhite aqua aquamarine azure beige bisque black
blanchedalmond blue blueviolet brown burlywood cadetblue chartreuse chocolate coral cornflowerblue cornsilk crimson cyan
darkblue darkcyan darkgoldenrod darkgray darkgreen darkgrey darkkhaki darkmagenta darkolivegreen darkorange darkorchid
darkred darksalmon darkseagreen darkslateblue darkslategray darkslategrey darkturquoise darkviolet deeppink deepskyblue
dimgray dimgrey dodgerblue firebrick floralwhite forestgreen fuchsia gainsboro ghostwhite gold goldenrod gray green
greenyellow grey honeydew hotpink indianred indigo ivory khaki lavender lavenderblush lawngreen lemonchiffon lightblue
lightcoral lightcyan lightgoldenrodyellow lightgray lightgreen lightgrey lightpink lightsalmon lightseagreen lightskyblue
lightslategray lightslategrey lightsteelblue lightyellow lime limegreen linen magenta maroon mediumaquamarine mediumblue
mediumorchid mediumpurple mediumseagreen mediumslateblue mediumspringgreen mediumturquoise mediumvioletred midnightblue
mintcream mistyrose moccasin navajowhite navy oldlace olive olivedrab orange orangered orchid palegoldenrod palegreen
paleturquoise palevioletred papayawhip peachpuff peru pink plum powderblue purple rebeccapurple red rosybrown royalblue
saddlebrown salmon seagreen seashell sienna silver skyblue slateblue slategray slategrey snow springgreen steelblue tan
teal thistle tomato turquoise violet wheat white whitesmoke yellow yellowgreen`) {
		m[n] = true
	}
	return m
}()

// ValidToken reports whether value may be written as the theme token name: a CSS colour for the colours, a list of
// font families for the fonts, a length for radius and a reading width for measure. Nothing that could end the
// declaration, open a rule or load a resource passes.
func ValidToken(name, value string) bool {
	if len(value) == 0 || len(value) > 200 {
		return false
	}
	switch tokenKinds[name] {
	case "colour":
		return hexColourRE.MatchString(value) || namedColours[strings.ToLower(value)] || colourFnRE.MatchString(value)
	case "font":
		for _, f := range strings.Split(value, ",") {
			if !fontFamilyRE.MatchString(f) {
				return false
			}
		}
		return true
	case "length":
		return lengthRE.MatchString(value)
	case "measure":
		return measureRE.MatchString(value)
	}
	return false
}

// ThemeName reports whether n can name a theme: a built-in one, or a folder in .zen/themes/.
func ThemeName(n string) bool { return themeNameRE.MatchString(n) }

// ThemePath cleans a path of export.theme (logo, favicon, social, css): relative to the folder, with no "..", no
// absolute path, no backslash and no empty segment. The build checks again that it is a file inside the folder
// (no symlink out).
func ThemePath(p string) (string, bool) {
	if p == "" || strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\\\x00:") {
		return "", false
	}
	for _, s := range strings.Split(p, "/") {
		if s == "" || s == "." || s == ".." {
			return "", false
		}
	}
	return path.Clean(p), true
}

// Theme returns export.theme, merged (the folder's keys over the global ones), and warnings for the values it
// dropped. The warnings never quote a value. Unknown keys and the scheme's errors are Build's.
func (c *Config) Theme() (Theme, []string) {
	var t Theme
	if c == nil {
		return t, nil
	}
	m, ok := c.build["theme"].(map[string]any)
	if !ok {
		return t, nil
	}
	var warns []string
	warn := func(k, msg string) { warns = append(warns, "export.theme."+k+": "+msg) }
	text := func(k string) (string, bool) {
		v, ok := m[k]
		if !ok || v == nil {
			return "", false
		}
		s, ok := v.(string)
		if !ok {
			warn(k, "must be text; left out")
		}
		return s, ok && s != "" // an empty value is not set (Settings empties a field so)
	}
	if s, ok := m["scheme"].(string); ok && ValidScheme(s) {
		t.Scheme = s
	}
	if s, ok := text("name"); ok {
		if ThemeName(s) {
			t.Name = s
		} else {
			warn("name", "must be a theme name (lower-case letters, digits, '-' and '_'); the default theme is used")
		}
	}
	if v, ok := m["switch"]; ok {
		if b, ok := v.(bool); ok {
			t.Switch = b
		} else {
			warn("switch", "must be true or false; left out")
		}
	}
	var w []string
	t.Tokens, w = themeTokens(m["tokens"], "export.theme.tokens")
	warns = append(warns, w...)
	t.Dark, w = themeTokens(m["dark"], "export.theme.dark")
	warns = append(warns, w...)
	t.CSS, w = themeCSS(m["css"], "export.theme.css", ".css")
	warns = append(warns, w...)
	for _, k := range []string{"logo", "favicon", "social"} {
		s, ok := text(k)
		if !ok {
			continue
		}
		p, ok := ThemePath(s)
		if !ok {
			warn(k, "must be a path inside the folder; left out")
			continue
		}
		if k == "favicon" && !hasExt(p, ThemeFaviconExts...) {
			warn(k, "must be a .png, .svg or .ico file; left out")
			continue
		}
		switch k {
		case "logo":
			t.Logo = p
		case "favicon":
			t.Favicon = p
		case "social":
			t.Social = p
		}
	}
	if s, ok := text("footer"); ok {
		s = strings.TrimSpace(s)
		if i := strings.IndexAny(s, "\r\n"); i >= 0 {
			warn("footer", "must be one line; only the first is used")
			s = strings.TrimSpace(s[:i])
		}
		if len(s) > 500 {
			warn("footer", "is longer than 500 characters; left out")
			s = ""
		}
		t.Footer = s
	}
	sort.Strings(warns)
	return t, warns
}

func hasExt(p string, exts ...string) bool {
	e := strings.ToLower(path.Ext(p))
	for _, x := range exts {
		if e == x {
			return true
		}
	}
	return false
}

// themeTokens checks a mapping of tokens; nil when there is none.
func themeTokens(v any, where string) (map[string]string, []string) {
	if v == nil {
		return nil, nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, []string{where + ": must be a mapping of tokens; left out"}
	}
	var warns []string
	out := map[string]string{}
	for k, x := range m {
		if tokenKinds[k] == "" {
			warns = append(warns, fmt.Sprintf("%s.%s: not a theme token; left out", where, k))
			continue
		}
		s, ok := x.(string)
		if ok && s == "" {
			continue // not set
		}
		if !ok || !ValidToken(k, s) {
			warns = append(warns, fmt.Sprintf("%s.%s: not a valid %s; the default is kept", where, k, tokenKinds[k]))
			continue
		}
		out[k] = s
	}
	if len(out) == 0 {
		out = nil
	}
	sort.Strings(warns)
	return out, warns
}

// themeCSS checks a list of stylesheet paths.
func themeCSS(v any, where, ext string) ([]string, []string) {
	if v == nil {
		return nil, nil
	}
	if s, ok := v.(string); ok {
		v = []any{s}
	}
	list, ok := v.([]any)
	if !ok {
		return nil, []string{where + ": must be a list of stylesheets; left out"}
	}
	var out, warns []string
	for i, x := range list {
		s, ok := x.(string)
		if ok && s == "" {
			continue
		}
		p, okp := ThemePath(s)
		if !ok || !okp || !hasExt(p, ext) {
			warns = append(warns, fmt.Sprintf("%s[%d]: must be a %s file inside the folder; left out", where, i, ext))
			continue
		}
		out = append(out, p)
	}
	return out, warns
}

// ThemeFile is a theme.yml: a built-in theme, or a folder theme in .zen/themes/<id>/.
type ThemeFile struct {
	Description  string
	Tokens, Dark map[string]string
	CSS          []string // stylesheets of the theme's folder, in order
}

// ParseThemeFile reads a theme.yml. Bad tokens and paths are warnings and are dropped, as in export.theme.
func ParseThemeFile(data []byte) (ThemeFile, []string, error) {
	var f ThemeFile
	var m map[string]any
	if err := yaml.Unmarshal(data, &m); err != nil {
		return f, nil, errors.New("theme.yml must be a mapping with tokens, dark and css")
	}
	var warns, w []string
	if d, ok := m["description"].(string); ok {
		f.Description = d
	}
	f.Tokens, w = themeTokens(m["tokens"], "tokens")
	warns = append(warns, w...)
	f.Dark, w = themeTokens(m["dark"], "dark")
	warns = append(warns, w...)
	f.CSS, w = themeCSS(m["css"], "css", ".css")
	warns = append(warns, w...)
	return f, warns, nil
}
