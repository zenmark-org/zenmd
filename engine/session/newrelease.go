package session

import (
	"github.com/zenmark-org/zenmd/builtins"
	"path"
	"strings"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/sitetemplates"
)

// releaseNotes is the id of the page template whose folder suggests v<next version>.
const releaseNotes = "release-notes"

// ruleFor is the page template id the open folder's path rules give the page rel ("" for none).
// A rule is for a folder's entries, not for its index.md or README.md.
func (s *Session) ruleFor(rel string) string {
	_, rules := s.templateContext()
	return sitetemplates.RuleTemplate(rules, rel)
}

// SuggestPageName is the name New Page offers in folder ("releases/", "" for the top):
// for a folder whose path rule is release-notes it is v plus the next minor version after the
// newest release there (v0.1.0 when there is none). It is "" for any other folder, which keeps
// the dialog's own suggestion.
func (s *Session) SuggestPageName(folder string) (r0 string) {
	folder = strings.Trim(strings.ReplaceAll(folder, `\`, "/"), "/")
	if strings.HasPrefix(folder, "..") || strings.ContainsRune(folder, 0) {
		return ""
	}
	if s.ruleFor(path.Join(folder, "x.md")) != releaseNotes {
		return ""
	}
	root, _ := s.templateContext()
	if root == "" {
		return ""
	}
	return sitetemplates.SuggestReleaseName(root, folder)
}

// pageOptions is what sitetemplates.PageText needs for the open folder: its path rules, the
// templates folder and the built-in page templates (installed first, as the listing does).
func (s *Session) pageOptions(name, template, title string) sitetemplates.NewPageOptions {
	root, rules := s.templateContext()
	t := s.Templates()
	dir, _ := t.env.dir()
	if dir != "" {
		_ = sitetemplates.InstallPages(dir, t.env.pages)
	}
	if rules == nil {
		rules = []config.TemplateRule{}
	}
	return sitetemplates.NewPageOptions{Folder: root, Dir: dir, Builtins: s.pagePre, Path: name, Template: template, Title: title, Rules: rules}
}

// ruledPageText is the starting text of the new page rel when a path rule of the open folder
// names a page template: its layout and fields as frontmatter, then its skeleton. false when no
// rule or template applies.
func (s *Session) ruledPageText(rel string) (string, bool) {
	id := s.ruleFor(rel)
	if id == "" {
		return "", false
	}
	_, text, err := sitetemplates.PageText(s.pageOptions(rel, id, ""))
	return text, err == nil
}

// PageTemplateFor is the page template a path rule of the open folder gives the page name ("" for
// none): New Page preselects it in its Template picker.
func (s *Session) PageTemplateFor(name string) string {
	rel, err := sitetemplates.PagePath(name)
	if err != nil {
		return ""
	}
	return s.ruleFor(rel)
}

// CreatePageFrom creates the page name from the page template id ("" lets the folder's path rule
// decide, as CreatePage does): the template's layout, its required fields with their defaults and
// its skeleton, with the title (the file name's when empty). An existing file is never replaced.
func (s *Session) CreatePageFrom(name, template, title string) (r0 string, err error) {
	defer s.logFail("CreatePageFrom", &err)
	if err := s.writable(); err != nil {
		return "", err
	}
	if err := s.folderOnly(); err != nil {
		return "", err
	}
	rel, text, err := sitetemplates.PageText(s.pageOptions(name, template, title))
	if err != nil {
		return "", err
	}
	return rel, s.create(rel, text)
}

// NewPageIn is `zenmd new page`: it writes the page o describes into the folder o.Folder, which need
// not be open. It fills the templates folder and the built-in page templates in from the settings
// (globalPath), reads the folder's path rules when o.Rules is nil, and returns the page's path.
func NewPageIn(globalPath string, o sitetemplates.NewPageOptions) (string, error) {
	env := siteEnv{globalPath: globalPath, pages: builtins.PageTemplates()}
	if dir, _ := env.dir(); dir != "" {
		_ = sitetemplates.InstallPages(dir, env.pages)
		o.Dir = dir
	}
	o.Builtins = env.pages
	if o.Rules == nil && o.Folder != "" {
		o.Rules = config.Load(globalPath, o.Folder).TemplateRules()
	}
	return sitetemplates.NewPage(o)
}
