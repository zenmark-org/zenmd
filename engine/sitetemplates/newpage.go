package sitetemplates

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/layouts"
)

// ErrNoTemplate is wrapped by the error for a page template that does not exist.
var ErrNoTemplate = errors.New("no such page template")

// ErrPageExists is the error for a new page whose file is already there.
var ErrPageExists = errors.New("a page with that name already exists")

// NewPageOptions describes one new page: `zenmd new page` and the New Page dialog both fill it.
type NewPageOptions struct {
	Folder   string            // the open folder's root
	Dir      string            // the templates folder (<config>/templates), "" for none
	Builtins fs.FS             // the built-in page templates, one <id>.yml each
	Path     string            // the page, as typed: "guides/deploy", "releases/v0.2.0.md"
	Template string            // a page template id; "" lets the folder's path rule decide; "none" is a plain page whatever the rules say
	Title    string            // "" takes it from the file name
	Sets     map[string]string // key=value: a field of the template, or a {{placeholder}} of its skeleton
	// Rules are the folder's path rules (.zenmd.yml templates:). nil reads them from Folder.
	Rules []config.TemplateRule
}

var digitsRE = regexp.MustCompile(`^\.[0-9]+$`)

// PagePath cleans a page name typed by the user into a folder path: .md is added unless the name
// ends in .md or .markdown, a dot followed only by digits (v0.2.0, 2026.11) is part of the name, any
// other extension is refused, and so are paths outside the folder and names starting with a dot.
func PagePath(name string) (string, error) {
	name = strings.TrimSpace(strings.ReplaceAll(name, `\`, "/"))
	name = strings.TrimLeft(name, "/")
	if name == "" || strings.HasSuffix(name, "/") {
		return "", errors.New("give the page a name")
	}
	if strings.ContainsRune(name, 0) {
		return "", errors.New("the name contains a NUL byte")
	}
	ext := strings.ToLower(path.Ext(name))
	if digitsRE.MatchString(ext) {
		ext = ""
	}
	switch ext {
	case ".md", ".markdown":
	case "":
		name += ".md"
	default:
		return "", fmt.Errorf("pages end in .md, not %s", ext)
	}
	clean := path.Clean(name)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", errors.New("the page must be inside the open folder")
	}
	for _, part := range strings.Split(clean, "/") {
		if strings.HasPrefix(part, ".") {
			return "", errors.New("names starting with a dot are hidden; pick another")
		}
	}
	return clean, nil
}

// IsHomeName tells a folder's home page (index.md, or the README.md that stands in for it).
func IsHomeName(rel string) bool {
	base := strings.ToLower(path.Base(rel))
	return base == "index.md" || base == "readme.md"
}

// RuleTemplate is the page template id the path rules give the page rel ("" for none). A rule is
// for the entries of a folder, so it does not apply to a folder's home (index.md or README.md).
func RuleTemplate(rules []config.TemplateRule, rel string) string {
	if IsHomeName(rel) {
		return ""
	}
	for _, r := range rules {
		if layouts.Match(r.Pattern, rel) {
			return r.Name
		}
	}
	return ""
}

// TitleOf turns "notes/my-first_deck.md" into "My first deck".
func TitleOf(rel string) string {
	base := strings.TrimSuffix(path.Base(rel), path.Ext(rel))
	if digitsRE.MatchString(path.Ext(rel)) {
		base = path.Base(rel)
	}
	t := strings.TrimSpace(strings.NewReplacer("-", " ", "_", " ").Replace(base))
	if t == "" {
		return "Untitled"
	}
	r := []rune(t)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

var pageFieldRE = regexp.MustCompile(`\{\{([A-Za-z][A-Za-z0-9_.-]*)\}\}`)

// PageText is the page o describes, not yet written: its folder path and its text. The text is the
// template's layout and its fields as frontmatter, then its skeleton ({{title}} and the fields
// filled). Fields: a required one gets its default; version comes from a v<semver> name, quoted
// ("0.2.0"); date defaults to today; a key=value set wins. A title: field is never written, because
// the page's title is its H1. Without a template the page is a plain "# Title".
func PageText(o NewPageOptions) (rel, text string, err error) {
	rel, err = PagePath(o.Path)
	if err != nil {
		return "", "", err
	}
	title := strings.TrimSpace(o.Title)
	if title == "" {
		title = TitleOf(rel)
	}
	id := o.Template
	if id == "none" {
		id = "" // opts out of the path rule, as template: false does in a page
	} else if id == "" {
		rules := o.Rules
		if rules == nil && o.Folder != "" {
			rules = config.Load("", o.Folder).TemplateRules()
		}
		id = RuleTemplate(rules, rel)
	}
	if id == "" {
		if len(o.Sets) > 0 {
			return "", "", errors.New("--set needs a page template (--template) to fill")
		}
		return rel, "# " + title + "\n", nil
	}
	data, _, ok := FindPage(o.Dir, o.Builtins, o.Folder, id)
	if !ok {
		return "", "", fmt.Errorf("there is no page template %q: %w", id, ErrNoTemplate)
	}
	tpl := parsePage(id, data)
	if tpl.Err != "" {
		return "", "", fmt.Errorf("page template %s is not valid: %s", id, tpl.Err)
	}

	today := now().Format("2006-01-02")
	stem := strings.TrimSuffix(path.Base(rel), path.Ext(rel))
	if digitsRE.MatchString(path.Ext(rel)) {
		stem = path.Base(rel)
	}
	vals := map[string]string{"title": title, "today": today, "date": today, "folder": path.Dir(rel), "slug": slugOf(stem)}
	if v, ok := parseNameVersion(stem); ok {
		vals["version"] = fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
	}
	known := map[string]bool{}
	for _, f := range tpl.Fields {
		known[f.Name] = true
	}
	for _, m := range pageFieldRE.FindAllStringSubmatch(tpl.Skeleton, -1) {
		known[m[1]] = true
	}
	for k, v := range o.Sets {
		if !known[k] {
			return "", "", fmt.Errorf("page template %s has no field %q", id, k)
		}
		vals[k] = v
	}
	fill := func(t string) string {
		return pageFieldRE.ReplaceAllStringFunc(t, func(m string) string {
			if v, ok := vals[m[2:len(m)-2]]; ok {
				return v
			}
			return m
		})
	}

	var fm, opts []string
	if tpl.Layout != "" && tpl.Layout != "article" {
		fm = append(fm, "layout: "+tpl.Layout)
	}
	for _, f := range tpl.Fields {
		if f.Name == "title" { // the H1 is the title
			continue
		}
		v, set := o.Sets[f.Name]
		if !set {
			if d, ok := vals[f.Name]; ok && (f.Name == "version" || f.Name == "date") {
				v = d // from the name, or today
			} else {
				v = fill(f.Default)
			}
		}
		switch {
		case v == "":
		case strings.HasPrefix(f.Name, "layoutOptions."):
			opts = append(opts, strings.TrimPrefix(f.Name, "layoutOptions.")+": "+yamlScalar(v))
		case f.Name == "version": // always quoted: 1.10 stays 1.10
			fm = append(fm, "version: "+quote(v))
		default:
			fm = append(fm, f.Name+": "+yamlScalar(v))
		}
	}
	if len(opts) > 0 {
		fm = append(fm, "layoutOptions: { "+strings.Join(opts, ", ")+" }")
	}
	body := fill(tpl.Skeleton)
	if len(fm) == 0 {
		return rel, body, nil
	}
	return rel, "---\n" + strings.Join(fm, "\n") + "\n---\n" + body, nil
}

// NewPage writes the page o describes (see PageText) into o.Folder and returns its folder path. It
// refuses a path outside the folder, a link on the way and a file that is already there, and it
// creates the folders it needs.
func NewPage(o NewPageOptions) (string, error) {
	rel, text, err := PageText(o)
	if err != nil {
		return "", err
	}
	if o.Folder == "" {
		return "", errors.New("there is no folder to write the page in")
	}
	root, err := filepath.Abs(o.Folder)
	if err != nil {
		return "", err
	}
	cur := root
	parts := strings.Split(rel, "/")
	for i, part := range parts {
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		switch {
		case err == nil && fi.Mode()&os.ModeSymlink != 0:
			return "", fmt.Errorf("%s is a link; pages are not written through links", strings.Join(parts[:i+1], "/"))
		case err == nil && i < len(parts)-1 && !fi.IsDir():
			return "", fmt.Errorf("%s is not a folder", strings.Join(parts[:i+1], "/"))
		case err == nil && i == len(parts)-1:
			return "", ErrPageExists
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return "", err
		}
	}
	if err := os.MkdirAll(filepath.Dir(cur), 0o755); err != nil {
		return "", err
	}
	f, err := os.OpenFile(cur, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return "", ErrPageExists
	}
	if err != nil {
		return "", err
	}
	if _, err := f.WriteString(text); err != nil {
		f.Close()
		os.Remove(cur)
		return "", err
	}
	return rel, f.Close()
}

// slugOf is a stable id from a name: "My course" becomes "my-course".
func slugOf(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	if id := strings.TrimSuffix(b.String(), "-"); id != "" {
		return id
	}
	return "page"
}

func quote(s string) string {
	return "\"" + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + "\""
}

// yamlScalar is s as a frontmatter value: plain when that is safe, else quoted.
func yamlScalar(s string) string {
	if s != "" && !strings.ContainsAny(s, ":#{}[],&*!|>'\"%@`") && strings.TrimSpace(s) == s {
		return s
	}
	return quote(s)
}

var nameVersionRE = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)$`)

type semver [3]int

func parseNameVersion(stem string) (semver, bool) {
	m := nameVersionRE.FindStringSubmatch(stem)
	if m == nil {
		return semver{}, false
	}
	var v semver
	for i := range v {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return semver{}, false
		}
		v[i] = n
	}
	return v, true
}

func (a semver) less(b semver) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// SuggestReleaseName is the name for the next release page in folder (a folder path such as
// "releases", "" for the top): v plus the next minor version after the newest release there, with the
// folder in front ("releases/v0.2.0"), and v0.1.0 when there is none. A release is a page named
// v<semver>, or one whose version: field says so. root is the open folder.
func SuggestReleaseName(root, folder string) string {
	folder = strings.Trim(strings.ReplaceAll(folder, `\`, "/"), "/")
	var newest semver
	found := false
	entries, _ := os.ReadDir(filepath.Join(root, filepath.FromSlash(folder)))
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || !strings.HasSuffix(strings.ToLower(name), ".md") {
			continue
		}
		v, ok := parseNameVersion(name[:len(name)-3])
		if !ok { // another name: its version: field counts
			b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(folder), name))
			if err != nil {
				continue
			}
			meta, _, _ := config.SplitFrontmatter(b)
			sv, _ := meta["version"].(string)
			if v, ok = parseNameVersion(strings.TrimSpace(sv)); !ok {
				continue
			}
		}
		if !found || newest.less(v) {
			newest, found = v, true
		}
	}
	next := "v0.1.0"
	if found {
		next = fmt.Sprintf("v%d.%d.0", newest[0], newest[1]+1)
	}
	if folder == "" {
		return next
	}
	return folder + "/" + next
}
