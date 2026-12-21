package session

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/zenmark-org/zenmd/builtins/themes"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/extplugins"
	"github.com/zenmark-org/zenmd/engine/render"
	"github.com/zenmark-org/zenmd/engine/site"
)

// Site themes (engine/export-theme): the built-ins of builtins/themes and the folder's own in .zen/themes/<id>/,
// each a theme.yml with tokens, dark and css. A folder theme is trusted like a folder layout: the user allows it in
// Settings first, for the exact files it has, and a build without that permission uses the default theme.

const themesDir = ".zen/themes"

// maxThemeFile is the largest file a theme folder may hold (a font); a folder over 500 files or 20 MB is refused
// by extplugins.ScanFolder.
const maxThemeFile = 8 << 20

// ThemeInfo is one theme of Settings › Export › Website.
type ThemeInfo struct {
	ID          string `json:"id"`
	Description string `json:"description"`
	Source      string `json:"source"` // builtin | folder
	Status      string `json:"status"` // on | blocked | undecided | invalid
	Problem     string `json:"problem"`
}

// folderTheme is a theme folder as it was read: the subject of a trust decision.
type folderTheme struct {
	dir, hash string
	guard     *extplugins.Guard
	file      config.ThemeFile
	files     map[string][]byte
	warns     []string
}

func (f *folderTheme) Dir() string           { return f.dir }
func (f *folderTheme) Hash() (string, error) { return f.hash, nil }
func (f *folderTheme) Changed() bool         { return f.guard.Changed() }

// loadFolderTheme reads .zen/themes/<id>/ of root: every file (no symlink out, no special file), hashed as a
// plugin folder is, and checked unchanged after reading.
func loadFolderTheme(root, id string) (*folderTheme, error) {
	if !config.ThemeName(id) {
		return nil, errors.New("not a theme name")
	}
	dir := filepath.Join(root, filepath.FromSlash(themesDir), id)
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() {
		return nil, errors.New("no such theme")
	}
	real, hash, fp, err := extplugins.ScanFolder(dir)
	if err != nil {
		return nil, err
	}
	t := &folderTheme{dir: real, hash: hash, files: map[string][]byte{}}
	t.guard = extplugins.NewGuard(fp, func() (string, error) { return extplugins.FolderFingerprint(real) })
	err = filepath.WalkDir(real, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || d.Name() == ".DS_Store" {
			return nil
		}
		rel, _ := filepath.Rel(real, p)
		rel = filepath.ToSlash(rel)
		full, err := extplugins.ResolveInside(real, rel, "theme file")
		if err != nil {
			return err
		}
		data, err := extplugins.ReadRegular(full, maxThemeFile)
		if err != nil {
			return fmt.Errorf("%s: %v", rel, err)
		}
		t.files[rel] = data
		return nil
	})
	if err != nil {
		return nil, err
	}
	if _, h, _, err := extplugins.ScanFolder(real); err != nil || h != hash {
		return nil, errors.New("the theme changed while it was read")
	}
	data, ok := t.files["theme.yml"]
	if !ok {
		return nil, errors.New("no theme.yml")
	}
	delete(t.files, "theme.yml")
	t.file, t.warns, err = config.ParseThemeFile(data)
	if err != nil {
		return nil, err
	}
	return t, nil
}

// builtinTheme reads a built-in theme.
func builtinTheme(name string) (config.ThemeFile, map[string][]byte, error) {
	files := map[string][]byte{}
	sub, err := fs.Sub(themes.FS(), name)
	if err != nil {
		return config.ThemeFile{}, nil, err
	}
	err = fs.WalkDir(sub, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(sub, p)
		files[p] = b
		return err
	})
	if err != nil {
		return config.ThemeFile{}, nil, err
	}
	f, _, err := config.ParseThemeFile(files["theme.yml"])
	delete(files, "theme.yml")
	return f, files, err
}

// siteTheme resolves export.theme for a build of root: the named theme (built-in, or an allowed folder theme)
// under the folder's own tokens, the footer rendered and sanitised. nil when the folder sets no theme.
func siteTheme(root string, trust *extplugins.Trust, th config.Theme) (*site.Theme, []string) {
	if !th.Set() {
		return nil, nil
	}
	var warns []string
	name := th.Name
	if name == "" {
		name = "default"
	}
	var (
		file  config.ThemeFile
		files map[string][]byte
	)
	if themes.Has(name) {
		var err error
		if file, files, err = builtinTheme(name); err != nil {
			warns = append(warns, "export.theme: the built-in theme "+name+" could not be read")
		}
	} else {
		ft, err := loadFolderTheme(root, name)
		switch {
		case err != nil:
			warns = append(warns, fmt.Sprintf("export.theme: theme %s: %v; the default theme is used", name, err))
		default:
			allowed, decided := trust.Decision(ft, root)
			switch {
			case !decided:
				warns = append(warns, "export.theme: theme "+name+" is a folder theme that has not been allowed; allow it in Settings › Export › Website. The default theme is used")
			case !allowed:
				warns = append(warns, "export.theme: theme "+name+" is blocked; the default theme is used")
			default:
				file, files = ft.file, ft.files
				for _, w := range ft.warns {
					warns = append(warns, "theme "+name+": "+w)
				}
			}
		}
	}
	st := &site.Theme{
		Tokens: mergeTokens(file.Tokens, th.Tokens), Dark: mergeTokens(file.Dark, th.Dark),
		Files: files, CSS: file.CSS, UserCSS: th.CSS,
		Logo: th.Logo, Favicon: th.Favicon, Social: th.Social,
		Title: filepath.Base(root), Switch: th.Switch,
	}
	if th.Footer != "" {
		st.Footer = footerHTML(th.Footer)
	}
	return st, warns
}

func mergeTokens(base, over map[string]string) map[string]string {
	if len(base)+len(over) == 0 {
		return nil
	}
	out := map[string]string{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		out[k] = v
	}
	return out
}

// footerHTML renders one line of markdown like page text (the same sanitiser), with HTML written as text.
func footerHTML(md string) template.HTML {
	md = strings.NewReplacer("<", "&lt;", ">", "&gt;").Replace(md)
	out, err := render.HTML([]byte(md))
	if err != nil {
		return ""
	}
	out = strings.TrimSpace(out)
	out = strings.TrimSuffix(strings.TrimPrefix(out, "<p>"), "</p>")
	return template.HTML(out)
}

// Themes lists the site themes for Settings › Export › Website: the built-ins, then the folder's own by id.
func (s *Session) Themes() []ThemeInfo {
	var out []ThemeInfo
	for _, n := range themes.Names {
		f, _, _ := builtinTheme(n)
		out = append(out, ThemeInfo{ID: n, Description: f.Description, Source: "builtin", Status: "on"})
	}
	s.mu.Lock()
	var root string
	if s.ws != nil {
		root = s.ws.Root()
	}
	s.mu.Unlock()
	if root == "" {
		return out
	}
	entries, _ := os.ReadDir(filepath.Join(root, filepath.FromSlash(themesDir)))
	var ids []string
	for _, e := range entries {
		if e.IsDir() && config.ThemeName(e.Name()) && !themes.Has(e.Name()) {
			ids = append(ids, e.Name())
		}
	}
	sort.Strings(ids)
	for _, id := range ids {
		info := ThemeInfo{ID: id, Source: "folder"}
		ft, err := loadFolderTheme(root, id)
		if err != nil {
			info.Status, info.Problem = "invalid", err.Error()
			out = append(out, info)
			continue
		}
		info.Description = ft.file.Description
		info.Problem = strings.Join(ft.warns, "; ")
		switch allowed, decided := s.trust.Decision(ft, root); {
		case !decided:
			info.Status = "undecided"
		case allowed:
			info.Status = "on"
		default:
			info.Status = "blocked"
		}
		out = append(out, info)
	}
	return out
}

// ThemeTrust records the user's decision about a folder theme. Allowing asks first, in the native dialog, as for a
// layout; blocking does not.
func (s *Session) ThemeTrust(id string, allow bool) (err error) {
	defer s.logFail("ThemeTrust", &err)
	s.mu.Lock()
	var root string
	if s.ws != nil {
		root = s.ws.Root()
	}
	s.mu.Unlock()
	if root == "" || themes.Has(id) {
		return errors.New("unknown theme")
	}
	ft, err := loadFolderTheme(root, id)
	if err != nil {
		return errors.New("unknown theme")
	}
	if allow {
		if !s.canAsk() {
			return errors.New("zen cannot ask for confirmation now; try again in a moment")
		}
		msg := "Allow the site theme \"" + id + "\" of this folder? Its stylesheets, fonts and images (" + path.Join(themesDir, id) +
			") are copied into the websites you export from " + filepath.Base(root) + "."
		if !s.ask(msg) {
			return nil
		}
	}
	if err := s.trust.Set(ft, root, allow); err != nil {
		if errors.Is(err, extplugins.ErrChanged) {
			return errors.New("the theme changed; check it and allow it again")
		}
		return err
	}
	logTrust("theme", id, allow)
	return nil
}

// ThemeForm is the Theme part of Settings › Export › Website: the keys of export.theme the form shows. An empty
// field is not set. A form that is sent replaces these keys of the folder's export.theme for that build.
type ThemeForm struct {
	Name       string `json:"name"`
	Accent     string `json:"accent"`
	Text       string `json:"text"`       // the fg token
	Background string `json:"background"` // the bg token
	FontBody   string `json:"fontBody"`
	FontUI     string `json:"fontUI"`
	Logo       string `json:"logo"`
	Favicon    string `json:"favicon"`
	Footer     string `json:"footer"`
	CSS        string `json:"css"` // the folder's own stylesheet (export.theme.css); several are shown joined by ", "
}

// themeFormTokens maps the form's token fields to the tokens they set.
func (f *ThemeForm) tokens() []struct{ token, val string } {
	return []struct{ token, val string }{{"accent", f.Accent}, {"fg", f.Text}, {"bg", f.Background}, {"font-body", f.FontBody}, {"font-ui", f.FontUI}}
}

// themeFormOf is the form for export.theme; nil when the folder sets no theme.
func themeFormOf(th config.Theme) *ThemeForm {
	if !th.Set() {
		return nil
	}
	return &ThemeForm{
		Name: th.Name, Accent: th.Tokens["accent"], Text: th.Tokens["fg"], Background: th.Tokens["bg"],
		FontBody: th.Tokens["font-body"], FontUI: th.Tokens["font-ui"],
		Logo: th.Logo, Favicon: th.Favicon, Footer: th.Footer, CSS: strings.Join(th.CSS, ", "),
	}
}

// check validates the form as export.theme is validated; the first problem is the error.
func (f *ThemeForm) check() error {
	if f.Name != "" && !config.ThemeName(f.Name) {
		return errors.New("the theme name must be lower-case letters, digits, '-' and '_'")
	}
	labels := map[string]string{"accent": "Accent", "fg": "Text", "bg": "Background", "font-body": "Body font", "font-ui": "Interface font"}
	for _, t := range f.tokens() {
		if t.val != "" && !config.ValidToken(t.token, t.val) {
			if strings.HasPrefix(t.token, "font") {
				return fmt.Errorf("%s must be a list of font names, such as Georgia, serif", labels[t.token])
			}
			return fmt.Errorf("%s must be a CSS colour, such as #0b5fff", labels[t.token])
		}
	}
	for _, p := range []struct{ label, val string }{{"The logo", f.Logo}, {"The favicon", f.Favicon}} {
		if _, ok := config.ThemePath(p.val); p.val != "" && !ok {
			return errors.New(p.label + " must be a file inside the folder")
		}
	}
	if f.Favicon != "" && !strings.HasSuffix(strings.ToLower(f.Favicon), ".png") && !strings.HasSuffix(strings.ToLower(f.Favicon), ".svg") && !strings.HasSuffix(strings.ToLower(f.Favicon), ".ico") {
		return errors.New("the favicon must be a .png, .svg or .ico file")
	}
	for _, c := range f.cssList() {
		if p, ok := config.ThemePath(c); !ok || !strings.HasSuffix(strings.ToLower(p), ".css") {
			return errors.New("your stylesheet must be a .css file inside the folder")
		}
	}
	if strings.ContainsAny(f.Footer, "\r\n") || len(f.Footer) > 500 {
		return errors.New("the footer is one line of up to 500 characters")
	}
	return nil
}

func (f *ThemeForm) cssList() []string {
	var out []string
	for _, c := range strings.Split(f.CSS, ",") {
		if c = strings.TrimSpace(c); c != "" {
			out = append(out, c)
		}
	}
	return out
}

// apply puts the form's values over th, through the same checks as the config; what fails is a warning.
func (f *ThemeForm) apply(th *config.Theme) []string {
	var warns []string
	if f.Name != "" && !config.ThemeName(f.Name) {
		warns = append(warns, "export.theme.name: must be a theme name; the default theme is used")
		th.Name = ""
	} else {
		th.Name = f.Name
	}
	tokens := map[string]string{}
	for k, v := range th.Tokens {
		tokens[k] = v
	}
	for _, t := range f.tokens() {
		delete(tokens, t.token)
		if t.val == "" {
			continue
		}
		if !config.ValidToken(t.token, t.val) {
			warns = append(warns, "export.theme.tokens."+t.token+": not a valid value; the default is kept")
			continue
		}
		tokens[t.token] = t.val
	}
	th.Tokens = tokens
	path := func(key, v string) string {
		if v == "" {
			return ""
		}
		p, ok := config.ThemePath(v)
		if !ok {
			warns = append(warns, "export.theme."+key+": must be a path inside the folder; left out")
		}
		return p
	}
	th.Logo, th.Favicon = path("logo", f.Logo), path("favicon", f.Favicon)
	th.CSS = nil
	for _, c := range f.cssList() {
		if p := path("css", c); p != "" {
			th.CSS = append(th.CSS, p)
		}
	}
	th.Footer = f.Footer
	if i := strings.IndexAny(th.Footer, "\r\n"); i >= 0 {
		th.Footer = th.Footer[:i]
	}
	return warns
}

// themeKeys are the export: keys Save as folder defaults writes for the form: a key is written when the form has a
// value or the folder had one (to empty it).
func (f *ThemeForm) keys(had config.Theme) []config.ExportKey {
	var keys []config.ExportKey
	add := func(key, val, was string) {
		if val != "" || was != "" {
			keys = append(keys, config.StrKey("theme."+key, val))
		}
	}
	add("name", f.Name, had.Name)
	for _, t := range f.tokens() {
		add("tokens."+t.token, t.val, had.Tokens[t.token])
	}
	add("logo", f.Logo, had.Logo)
	add("favicon", f.Favicon, had.Favicon)
	add("footer", f.Footer, had.Footer)
	// Several stylesheets in the folder, shown joined, are left as they are.
	if joined := strings.Join(had.CSS, ", "); !(len(had.CSS) > 1 && f.CSS == joined) {
		add("css", strings.Join(f.cssList(), ", "), joined)
	}
	return keys
}

// PreviewTheme builds the open folder with the form's options into a temporary folder (never the export folder)
// and returns its index.html. The previous preview of the session is removed first.
func (s *Session) PreviewTheme(o BuildOptions) (index string, err error) {
	defer s.logFail("PreviewTheme", &err)
	if o.Theme != nil {
		if err := o.Theme.check(); err != nil {
			return "", err
		}
	}
	s.buildMu.Lock()
	old := s.preview
	s.preview = ""
	s.buildMu.Unlock()
	if old != "" {
		_ = os.RemoveAll(old)
	}
	dir, err := os.MkdirTemp("", "zen-theme-preview-")
	if err != nil {
		return "", err
	}
	o.Out = filepath.Join(dir, "site")
	o.Clean, o.Print = false, false
	if _, err := s.build(context.Background(), o, nil, false); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	s.buildMu.Lock()
	s.preview = dir
	s.buildMu.Unlock()
	index = filepath.Join(o.Out, "index.html")
	if _, err := os.Stat(index); err != nil {
		return "", errors.New("the preview has no home page")
	}
	return index, nil
}
