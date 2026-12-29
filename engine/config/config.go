// Package config answers "which settings apply to this page" by merging
// defaults, the global config file, the workspace `.zenmd.yml` and the page's
// frontmatter. Configuration is data only: nothing in it is executed,
// included or resolved as a path.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	// WorkspaceFile is the name of the workspace config file in the root.
	WorkspaceFile = ".zenmd.yml"

	schemaVersion  = 1
	defaultTheme   = "system"
	maxFrontmatter = 64 * 1024   // bytes of YAML between the delimiters
	maxConfigFile  = 1024 * 1024 // bytes read from a config file
)

// plugin is what one or more merged layers say about a plugin.
type plugin struct {
	enabled bool
	options map[string]any
}

// Config is the merged global + workspace configuration.
type Config struct {
	// Extra holds unknown top-level keys from the config files (workspace
	// wins over global). Each one also produces a warning.
	Extra map[string]any

	theme      string
	plugins    map[string]plugin
	warnings   []string
	notices    []string // the old names still in use: the settings file, the old build: key (Notices)
	limits     Limits
	layouts    LayoutDefaults
	dialects   []string            // markdown.dialects of the folder's .zenmd.yml
	mcpAdd     bool                // mcp.add (mcp.go): whether zenmd mcp may add pages
	logo       string              // logo: a folder-relative image path (the folder's, else the global one)
	navFolders string              // nav.folders: "off" turns folder groups in the sidebar off; "" and "auto" leave them on
	importKeep bool                // import.keep-original: keep the original of an imported page (engine/page-import)
	checks     map[string]bool     // check: the switches the files set (spelling, structure, links, lini); a missing one is on
	releases   Releases            // releases: the defaults of zenmd release import (the folder's .zenmd.yml)
	dictionary []string            // dictionary: the words of both files (dictionary_edit.go)
	dictSet    map[string]struct{} // the words as InDictionary compares them; built by Load
	spelling   []string            // spelling.languages (spelling.go): the folder's, else the global one; nil when not set
	catalog    CatalogSettings     // catalog: the template sources of config.yml (catalog.go); a folder cannot set them
	agents     AgentSettings       // agents: the command-line agents of config.yml (agents.go); a folder cannot set them

	templates     any            // the global templates: key ({ dir }), read by TemplatesDir
	templateRules []TemplateRule // the folder's templates: path rules (pattern to page template)
	build         map[string]any // merged export: sections, checked by Build
	buildErr      error          // an export: key that is not a mapping
}

// LayoutRule maps a path pattern (glob: * within a folder, ** across folders)
// to the name of a layout.
type LayoutRule struct{ Pattern, Name string }

// LayoutDefaults are the layouts the config files choose for pages that do not
// name one: the layout of every page, and the rules by path. Rules are tried
// in order and the first match wins; the workspace's rules come before the
// global ones.
type LayoutDefaults struct {
	Default string
	Rules   []LayoutRule
}

// Limits caps the folder scan when a workspace opens (see core/workspace).
// Zero means "use the built-in default". Only the global config sets them,
// so a folder cannot raise its own limits.
type Limits struct {
	Files       int // markdown files
	Entries     int // files and folders visited
	OpenTimeout int // seconds opening a folder may take
}

// Hard ceilings for configured limits.
const (
	MaxLimitFiles   = 100_000
	MaxLimitEntries = 5_000_000
	MaxOpenTimeout  = 600 // seconds

	// DefaultOpenTimeout is how long opening a folder may take when
	// limits.openTimeout is not set.
	DefaultOpenTimeout = 30
)

// Dialects returns the markdown dialects the folder's .zenmd.yml turns on, in
// order (none by default). Only the folder chooses them: the global config
// and a page's frontmatter cannot. An id that no build has is the caller's to
// report.
func (c *Config) Dialects() []string {
	if c == nil {
		return nil
	}
	return append([]string(nil), c.dialects...)
}

// CheckIDs are the checks the check: mapping switches, in the order Settings lists them.
var CheckIDs = []string{"spelling", "structure", "links", "lini"}

func isCheck(id string) bool {
	for _, c := range CheckIDs {
		if c == id {
			return true
		}
	}
	return false
}

// Check reports whether a check is on: "spelling", "structure", "links" or "lini" (check.<id>, on by
// default; the folder's .zenmd.yml wins over the global config). plugins.lint: false counts as
// check.spelling: false when check.spelling is not given. An id that is not a check is on.
func (c *Config) Check(id string) bool {
	if c == nil {
		return true
	}
	if on, ok := c.checks[id]; ok {
		return on
	}
	if id == "spelling" {
		if p, ok := c.plugins["lint"]; ok {
			return p.enabled
		}
	}
	return true
}

// SetCheck overrides a check for this Config only (the command line's --no-<check> flags); nothing is written.
func (c *Config) SetCheck(id string, on bool) {
	if c.checks == nil {
		c.checks = map[string]bool{}
	}
	c.checks[id] = on
}

// PageSpelling reports whether Vale checks a page with this frontmatter: the spelling check is on, and the
// page's own plugins.lint: false does not switch it off.
func (c *Config) PageSpelling(frontmatter map[string]any) bool {
	if _, given := c.checks["spelling"]; !given && c != nil {
		// only the old key: the page's frontmatter may turn it back on
		on, _, mentioned := c.ForPage(frontmatter).Plugin("lint")
		return !mentioned || on
	}
	if !c.Check("spelling") {
		return false
	}
	if v, ok := frontmatter["plugins"]; ok && v != nil {
		m := map[string]plugin{}
		mergePlugins(m, v, func(string, ...any) {})
		if p, ok := m["lint"]; ok && !p.enabled {
			return false
		}
	}
	return true
}

// CheckLinks reports whether pages are checked for links and images whose
// target is missing from the folder (check.links, on by default).
func (c *Config) CheckLinks() bool { return c.Check("links") }

// CheckValues reads the check switches one config file sets (the text of config.yml or .zenmd.yml): a key
// that is missing, not a check or not a boolean is left out.
func CheckValues(src []byte) map[string]bool {
	out := map[string]bool{}
	doc, err := decodeMap(bytes.TrimPrefix(src, []byte("\xEF\xBB\xBF")))
	if err != nil {
		return out
	}
	m, _ := doc["check"].(map[string]any)
	for k, v := range m {
		if b, ok := v.(bool); ok && isCheck(k) {
			out[k] = b
		}
	}
	return out
}

// parseCheck reads the check: mapping of a config file: one boolean per check.
func (c *Config) parseCheck(v any, warn func(string, ...any)) {
	if v == nil {
		return
	}
	m, ok := v.(map[string]any)
	if !ok {
		warn("check must be a mapping (links: false)")
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !isCheck(k) {
			warn("unknown key check.%s", k)
			continue
		}
		switch b := m[k].(type) {
		case bool:
			c.SetCheck(k, b)
		case nil:
		default:
			warn("check.%s must be true or false", k)
		}
	}
}

// parseNav reads the nav: key (nav.folders: auto or off). A bad value counts as auto.
func (c *Config) parseNav(v any, warn func(string, ...any)) {
	if v == nil {
		return
	}
	m, ok := v.(map[string]any)
	if !ok {
		warn("nav must be a mapping (folders: off)")
		c.navFolders = "auto"
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if k != "folders" {
			warn("nav.%s is not a known key (folders)", k)
			continue
		}
		if s, ok := m[k].(string); ok && (s == "auto" || s == "off") {
			c.navFolders = s
		} else if m[k] != nil {
			warn("nav.folders must be auto or off")
			c.navFolders = "auto"
		}
	}
}

// Releases holds the releases: key, the defaults of zenmd release import:
// the changelog file and the folder of release pages, both relative to the
// workspace ("" when not set).
type Releases struct{ Changelog, Folder string }

// parseReleases reads the releases: key (changelog, folder).
func (c *Config) parseReleases(v any, warn func(string, ...any)) {
	if v == nil {
		return
	}
	m, ok := v.(map[string]any)
	if !ok {
		warn("releases must be a mapping (changelog, folder)")
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		s, isStr := m[k].(string)
		switch {
		case k != "changelog" && k != "folder":
			warn("releases.%s is not a known key (changelog, folder)", k)
		case !isStr || strings.TrimSpace(s) == "":
			warn("releases.%s must be a path inside the folder", k)
		case k == "changelog":
			c.releases.Changelog = s
		default:
			c.releases.Folder = s
		}
	}
}

// Releases returns the releases: key of the folder's .zenmd.yml.
func (c *Config) Releases() Releases {
	if c == nil {
		return Releases{}
	}
	return c.releases
}

// NavFolders reports nav.folders: true for auto (the default), false for off. The folder's .zenmd.yml wins over
// the global config.
func (c *Config) NavFolders() bool { return c == nil || c.navFolders != "off" }

// Logo returns the folder's logo as a clean, slash-separated path inside the
// folder ("" for none): the folder's .zenmd.yml wins over the global config.
// It is checked here (no .., not absolute, an image) and again where it is
// opened.
func (c *Config) Logo() string {
	if c == nil {
		return ""
	}
	return c.logo
}

// logoExts are the image files a logo may be.
var logoExts = map[string]bool{".svg": true, ".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true}

// parseLogo validates a logo: value. ok is false when it is not usable.
func parseLogo(v any) (string, bool) {
	s, isStr := v.(string)
	if !isStr || strings.TrimSpace(s) == "" {
		return "", false
	}
	s = strings.TrimSpace(s)
	if strings.ContainsAny(s, "\\\x00") || strings.HasPrefix(s, "/") || filepath.IsAbs(s) || strings.Contains(s, ":") {
		return "", false
	}
	clean := path.Clean(s)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || !logoExts[strings.ToLower(path.Ext(clean))] {
		return "", false
	}
	return clean, true
}

// parseMarkdown reads the markdown: mapping of a .zenmd.yml.
func parseMarkdown(v any, warn func(string, ...any)) []string {
	if v == nil {
		return nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		warn("markdown must be a mapping (dialects: [myst])")
		return nil
	}
	var ids []string
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if k != "dialects" {
			warn("unknown key markdown.%s", k)
			continue
		}
		raw := m[k]
		if raw == nil {
			continue
		}
		l, ok := raw.([]any)
		if !ok {
			warn("markdown.dialects must be a list of dialect ids such as myst")
			return nil
		}
		valid := true
		var got []string
		for _, x := range l {
			id, isStr := x.(string)
			if !isStr || !dialectIDRE.MatchString(id) {
				warn("markdown.dialects: %v is not a dialect id such as myst", x)
				valid = false
				continue
			}
			if !contains(got, id) {
				got = append(got, id)
			}
		}
		if valid {
			ids = got
		}
	}
	return ids
}

// Limits returns the configured folder limits (zero fields: defaults).
func (c *Config) Limits() Limits {
	if c == nil {
		return Limits{}
	}
	return c.limits
}

// Settings are the effective settings for one page.
type Settings struct {
	Theme    string
	Warnings []string

	plugins map[string]plugin
	layouts LayoutDefaults
}

// Layouts returns the default layout and the layout rules of the config files.
func (s Settings) Layouts() LayoutDefaults {
	return LayoutDefaults{Default: s.layouts.Default, Rules: append([]LayoutRule(nil), s.layouts.Rules...)}
}

// FolderName is the global settings folder inside os.UserConfigDir(). Until
// 0.8.0 it was "zen", which collided with the Zen browser (see Migrate).
const FolderName = "zenmark"

// GlobalPath returns <os.UserConfigDir()>/zenmark/config.yml.
func GlobalPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, FolderName, "config.yml"), nil
}

// Default returns the built-in configuration.
func Default() *Config {
	return &Config{
		Extra:   map[string]any{},
		theme:   defaultTheme,
		plugins: map[string]plugin{},
	}
}

// Load reads the global file and <workspaceRoot>/.zenmd.yml on top of the
// defaults. A missing file is not an error; an unreadable or invalid file
// contributes nothing but a warning. An empty path skips that layer.
func Load(globalPath, workspaceRoot string) *Config {
	c := Default()
	if globalPath != "" {
		c.loadFile(globalPath, true)
	}
	if workspaceRoot != "" {
		path, legacy, both := WorkspaceConfigPath(workspaceRoot)
		if n := Notice(legacy, both); n != "" {
			c.notices = append(c.notices, n)
		}
		c.loadFile(path, false)
	}
	c.dictSet = dictionarySet(c.dictionary)
	return c
}

// Notices are the texts about old names the config still uses: the folder's
// old settings file, and the old build: key of either file (see export.go).
// Pages carry them as warnings (ForPage); they are not load warnings, so a
// build does not print them twice.
func (c *Config) Notices() []string {
	if c == nil {
		return nil
	}
	return append([]string(nil), c.notices...)
}

// Notice is Notices as one text, one line each, or "".
func (c *Config) Notice() string {
	return strings.Join(c.Notices(), "\n")
}

// Warnings returns the problems found while loading the config files.
func (c *Config) Warnings() []string {
	return append([]string(nil), c.warnings...)
}

// ForPage returns the effective settings for a page with the given
// frontmatter: defaults < global < workspace < frontmatter.
func (c *Config) ForPage(frontmatter map[string]any) Settings {
	if c == nil {
		c = Default()
	}
	s := Settings{
		Theme:    c.theme,
		Warnings: append([]string(nil), c.warnings...),
		plugins:  make(map[string]plugin, len(c.plugins)),
		layouts:  LayoutDefaults{Default: c.layouts.Default, Rules: append([]LayoutRule(nil), c.layouts.Rules...)},
	}
	for id, p := range c.plugins {
		s.plugins[id] = plugin{enabled: p.enabled, options: cloneMap(p.options)}
	}
	s.Warnings = append(s.Warnings, c.notices...)
	warn := func(format string, args ...any) {
		s.Warnings = append(s.Warnings, "frontmatter: "+fmt.Sprintf(format, args...))
	}
	if v, ok := frontmatter["theme"]; ok {
		if t, ok := v.(string); ok && validTheme(t) {
			s.Theme = t
		} else {
			warn("theme must be system, light or dark")
		}
	}
	if _, ok := frontmatter["markdown"]; ok {
		warn("markdown can only be set in the folder's .zenmd.yml")
	}
	if v, ok := frontmatter["plugins"]; ok && v != nil {
		mergePlugins(s.plugins, v, warn)
	}
	return s
}

// Plugin reports whether the plugin is enabled and with which options.
// mentioned is false when no layer names the plugin; the caller then uses
// the plugin's own default. The options map is a copy and never nil.
func (s Settings) Plugin(id string) (enabled bool, options map[string]any, mentioned bool) {
	p, ok := s.plugins[id]
	if !ok {
		return false, map[string]any{}, false
	}
	options = cloneMap(p.options)
	if options == nil {
		options = map[string]any{}
	}
	return p.enabled, options, true
}

// SplitFrontmatter separates a leading YAML block (between a first line
// `---` and the next `---` or `...` line) from the body. Without
// frontmatter it returns an empty map and src unchanged. Invalid or
// non-mapping YAML returns an empty map, the body without the block, and a
// warning. A block larger than 64 KB is treated as body.
func SplitFrontmatter(src []byte) (meta map[string]any, body []byte, warning string) {
	meta = map[string]any{}
	rest := bytes.TrimPrefix(src, []byte("\xEF\xBB\xBF"))

	line, next := cutLine(rest)
	if !isDelimiter(line, false) {
		return meta, src, ""
	}
	start := next
	for pos := start; pos < len(rest); {
		if pos-start > maxFrontmatter {
			return meta, src, ""
		}
		line, n := cutLine(rest[pos:])
		if isDelimiter(line, true) {
			block := rest[start:pos]
			body = rest[pos+n:]
			m, err := decodeMap(block)
			if err != nil {
				return meta, body, "frontmatter ignored: " + err.Error()
			}
			if m != nil {
				meta = m
			}
			return meta, body, ""
		}
		pos += n
	}
	return meta, src, "" // never closed: not frontmatter
}

// cutLine returns the first line of b without its line ending, and the
// number of bytes the line occupies including the ending.
func cutLine(b []byte) (line []byte, n int) {
	i := bytes.IndexByte(b, '\n')
	if i < 0 {
		return b, len(b)
	}
	return bytes.TrimSuffix(b[:i], []byte("\r")), i + 1
}

func isDelimiter(line []byte, closing bool) bool {
	line = bytes.TrimRight(line, " \t\r")
	return string(line) == "---" || (closing && string(line) == "...")
}

// decodeMap decodes one YAML document into plain maps. An empty document
// yields a nil map; anything but a mapping is an error. yaml.v3 itself
// rejects documents with excessive alias expansion.
func decodeMap(data []byte) (map[string]any, error) {
	var v any
	dec := yaml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&v); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, fmt.Errorf("invalid YAML: %w", err)
	}
	if v == nil {
		return nil, nil
	}
	m, ok := normalize(v).(map[string]any)
	if !ok {
		return nil, errors.New("expected a YAML mapping")
	}
	return m, nil
}

// normalize turns map[any]any (non-string keys) into map[string]any so the
// result is JSON-friendly plain data.
func normalize(v any) any {
	switch t := v.(type) {
	case map[string]any:
		for k, e := range t {
			t[k] = normalize(e)
		}
		return t
	case map[any]any:
		m := make(map[string]any, len(t))
		for k, e := range t {
			m[fmt.Sprint(k)] = normalize(e)
		}
		return m
	case []any:
		for i, e := range t {
			t[i] = normalize(e)
		}
		return t
	}
	return v
}

func (c *Config) loadFile(path string, global bool) {
	warn := func(format string, args ...any) {
		c.warnings = append(c.warnings, path+": "+fmt.Sprintf(format, args...))
	}
	data, err := readCapped(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			warn("ignored: %v", err)
		}
		return
	}
	doc, err := decodeMap(bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF")))
	if err != nil {
		warn("ignored: %v", err)
		return
	}
	if v, ok := doc["version"]; ok {
		n, isInt := v.(int)
		switch {
		case !isInt || n < 1:
			warn("ignored: version must be %d", schemaVersion)
			return
		case n > schemaVersion:
			warn("ignored: version %d is newer than this zen understands (%d)", n, schemaVersion)
			return
		}
	}

	keys := make([]string, 0, len(doc))
	for k := range doc {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := doc[k]
		switch k {
		case "version":
		case "mcp":
			if global {
				warn("mcp can only be set in a folder's .zenmd.yml")
				continue
			}
			c.parseMCP(v, warn)
		case "theme":
			if t, ok := v.(string); ok && validTheme(t) {
				c.theme = t
			} else {
				warn("theme must be system, light or dark")
			}
		case "plugins":
			if v != nil {
				mergePlugins(c.plugins, v, warn)
			}
		case "layout":
			if n, ok := v.(string); ok && validLayoutName(n) {
				c.layouts.Default = n
			} else if v != nil {
				warn("layout must be a layout name such as docs")
			}
		case "layouts":
			if v == nil {
				continue
			}
			rules, ok := orderedRules(data, "layouts", "a layout such as docs", warn)
			if !ok {
				warn("layouts must be a mapping of path patterns to layout names")
				continue
			}
			// The file's own rules come before those of the layers below it.
			c.layouts.Rules = append(rules, c.layouts.Rules...)
		case "markdown":
			if global {
				warn("markdown can only be set in a folder's .zenmd.yml")
				continue
			}
			c.dialects = parseMarkdown(v, warn)
		case "check":
			c.parseCheck(v, warn)
		case "import":
			c.parseImport(v, warn)
		case "nav":
			c.parseNav(v, warn)
		case "spelling":
			c.parseSpelling(v, warn)
		case "dictionary":
			c.dictionary = append(c.dictionary, parseDictionary(v, warn)...)
		case "releases":
			if global {
				warn("releases can only be set in a folder's .zenmd.yml")
				continue
			}
			c.parseReleases(v, warn)
		case "logo":
			if l, ok := parseLogo(v); ok {
				c.logo = l
			} else if v != nil {
				warn("logo must be an image path inside the folder, such as img/logo.svg")
			}
		case "build":
			c.legacyBuild(path, doc, v)
		case "export":
			c.mergeBuild(v)
		case "templates":
			if global { // the templates folder: { dir: ... }
				c.templates = v
				continue
			}
			if v == nil {
				continue
			}
			rules, ok := orderedRules(data, "templates", "a page template such as how-to", warn)
			if !ok {
				warn("templates must be a mapping of path patterns to page template ids")
				continue
			}
			for _, r := range rules {
				c.templateRules = append(c.templateRules, TemplateRule{r.Pattern, r.Name})
			}
		case "agents":
			// Which programs Zenmark runs is a setting of this Mac: a folder cannot decide it (ui/selection-menu).
			if !global {
				warn("agents: is a setting of this Mac (config.yml); the key in .zenmd.yml is ignored")
				continue
			}
			c.agents = parseAgents(v, warn)
		case "catalog":
			// Where templates come from is a setting of this Mac: a folder cannot add a source (template-catalog, 4).
			if !global {
				warn("catalog: is a setting of this Mac (config.yml); the key in .zenmd.yml is ignored")
				continue
			}
			c.catalog = parseCatalog(v, warn)
		case "updates":
			// Zenmark's own updates (apps/zenmark, the updates feature) read check, download and install from
			// config.yml themselves; the key is a setting of this Mac, not of a folder.
			if !global {
				warn("updates: is a setting of this Mac (config.yml); the key in .zenmd.yml is ignored")
			}
		case "limits":
			if !global {
				warn("limits can only be set in the global config")
				continue
			}
			c.limits = parseLimits(v, warn)
		default:
			c.Extra[k] = v
			warn("unknown key %q", k)
		}
	}
}

// validLayoutName reports whether n looks like a layout id: [a-z][a-z0-9-]*.
func validLayoutName(n string) bool {
	if n == "" || n[0] < 'a' || n[0] > 'z' {
		return false
	}
	for i := 0; i < len(n); i++ {
		c := n[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

// orderedRules reads the `layouts` mapping of a config file in file order (a
// Go map would lose it). Entries whose pattern or name is not valid are left
// out with a warning. ok is false when the key is not a mapping.
func orderedRules(data []byte, key, what string, warn func(string, ...any)) (rules []LayoutRule, ok bool) {
	var doc yaml.Node
	if yaml.Unmarshal(bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF")), &doc) != nil || len(doc.Content) == 0 {
		return nil, false
	}
	top := doc.Content[0]
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value != key {
			continue
		}
		m := top.Content[i+1]
		if m.Kind != yaml.MappingNode {
			return nil, false
		}
		for j := 0; j+1 < len(m.Content); j += 2 {
			pattern, val := m.Content[j].Value, m.Content[j+1]
			if val.Kind != yaml.ScalarNode || val.Tag != "!!str" || !validLayoutName(val.Value) {
				warn("%s: %q must name %s", key, pattern, what)
				continue
			}
			if pattern == "" {
				warn("%s: a pattern is empty", key)
				continue
			}
			rules = append(rules, LayoutRule{Pattern: pattern, Name: val.Value})
		}
		return rules, true
	}
	return nil, false
}

func parseLimits(v any, warn func(string, ...any)) Limits {
	var l Limits
	m, ok := v.(map[string]any)
	if !ok {
		if v != nil {
			warn("limits must be a mapping")
		}
		return l
	}
	get := func(key string, max int) int {
		raw, ok := m[key]
		if !ok {
			return 0
		}
		n, ok := raw.(int)
		switch {
		case !ok || n < 1:
			warn("limits.%s must be a whole number above 0", key)
			return 0
		case n > max:
			warn("limits.%s is capped at %d", key, max)
			return max
		}
		return n
	}
	l.Files = get("files", MaxLimitFiles)
	l.Entries = get("entries", MaxLimitEntries)
	l.OpenTimeout = get("openTimeout", MaxOpenTimeout)
	for k := range m {
		if k != "files" && k != "entries" && k != "openTimeout" {
			warn("unknown key limits.%s", k)
		}
	}
	return l
}

func readCapped(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxConfigFile+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxConfigFile {
		return nil, fmt.Errorf("larger than %d bytes", maxConfigFile)
	}
	return data, nil
}

func validTheme(t string) bool {
	return t == "system" || t == "light" || t == "dark"
}

// mergePlugins applies one layer's `plugins` value on top of dst. A bool
// switches the plugin and keeps lower-layer options; a mapping switches it
// on and merges options key by key.
func mergePlugins(dst map[string]plugin, layer any, warn func(string, ...any)) {
	m, ok := layer.(map[string]any)
	if !ok {
		warn("plugins must be a mapping of plugin id to true, false or options")
		return
	}
	ids := make([]string, 0, len(m))
	for id := range m {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		p := dst[id]
		switch v := m[id].(type) {
		case bool:
			p.enabled = v
		case map[string]any:
			p.enabled = true
			if p.options == nil {
				p.options = make(map[string]any, len(v))
			}
			for k, o := range v {
				p.options[k] = cloneValue(o)
			}
		default:
			warn("plugin %q must be true, false or a mapping of options", id)
			continue
		}
		dst[id] = p
	}
}

func cloneMap(m map[string]any) map[string]any {
	if m == nil {
		return nil
	}
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = cloneValue(v)
	}
	return out
}

func cloneValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		return cloneMap(t)
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = cloneValue(e)
		}
		return out
	}
	return v
}
