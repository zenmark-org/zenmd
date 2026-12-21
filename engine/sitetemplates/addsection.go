package sitetemplates

// zenmd blueprint add-section: a new section in a folder that is already in use. It makes the section's
// folder and its index page (from the section-index page template), adds a link to the home page after
// the links that are there, and adds the path rule to .zenmd.yml. Nothing else is read for changing and
// nothing else changes: every other byte of the home page and of .zenmd.yml stays as it was.
// Everything is checked before anything is written, and a failure puts back what was written.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing/fstest"

	"gopkg.in/yaml.v3"
)

// AddSectionOptions says what the new section is: its title, the page template its pages follow ("" for
// none: no path rule) and its folder name ("" takes it from the title).
type AddSectionOptions struct{ Title, Template, Folder string }

// AddSectionResult says what was made and what was changed, as paths from the folder.
type AddSectionResult struct {
	Folder string   // the section's folder name
	Files  []string // the new index, then the files that changed
}

var sectionFolderRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

// AddSection adds a section to folder. tdir is the templates folder (page templates in tdir/pages are found
// like in Settings; "" for none) and pages the built-in page templates.
func AddSection(folder string, o AddSectionOptions, tdir string, pages fs.FS) (AddSectionResult, error) {
	root, err := filepath.Abs(folder)
	if err != nil {
		return AddSectionResult{}, err
	}
	if fi, err := os.Stat(root); err != nil || !fi.IsDir() {
		return AddSectionResult{}, fmt.Errorf("%s is not a folder", folder)
	}
	title := strings.TrimSpace(o.Title)
	switch {
	case title == "":
		return AddSectionResult{}, errors.New("the section needs a title")
	case strings.ContainsAny(title, "\r\n\x00") || len([]rune(title)) > 200:
		return AddSectionResult{}, errors.New("the title must be one line of at most 200 characters")
	}
	slug := o.Folder
	if slug == "" {
		slug = slugify(title)
		if slug == "" {
			return AddSectionResult{}, errors.New("the title gives no folder name; choose one with --folder")
		}
	}
	if !sectionFolderRE.MatchString(slug) || strings.HasSuffix(slug, ".") || strings.Contains(slug, "{{") {
		return AddSectionResult{}, fmt.Errorf("the folder name %q must be one plain name of letters, digits, . - and _", slug)
	}
	if _, err := os.Lstat(filepath.Join(root, slug)); err == nil {
		return AddSectionResult{}, fmt.Errorf("%s already exists in the folder", slug)
	}

	// The page templates: the folder's own, then this Mac's, then the built-in ones (FindPage).
	own := fstest.MapFS{}
	for _, id := range []string{o.Template, DefaultIndexTemplate} {
		if id == "" {
			continue
		}
		b, _, ok := FindPage(tdir, pages, root, id)
		if !ok {
			if id == o.Template {
				return AddSectionResult{}, fmt.Errorf("there is no page template %q (zenmd templates list shows them)", id)
			}
			return AddSectionResult{}, fmt.Errorf("the page template %s is not available", id)
		}
		own[".zen/templates/"+id+".yml"] = &fstest.MapFile{Data: b}
	}
	layout, rules := readConfig(root)
	pattern := slug + "/**"
	for _, r := range rules {
		if o.Template != "" && r.pattern == pattern {
			return AddSectionResult{}, fmt.Errorf(".zenmd.yml already has a rule for %s", pattern)
		}
	}

	// The home page and .zenmd.yml, as they will be.
	homeName, err := homeOf(root)
	if err != nil {
		return AddSectionResult{}, err
	}
	if homeName == "" {
		return AddSectionResult{}, errors.New("the folder has no home page (index.md, or README.md) to link the section from")
	}
	homeOld, err := readRegular(filepath.Join(root, homeName), maxHomeBytes)
	if err != nil {
		return AddSectionResult{}, err
	}
	homeNew := insertLink(string(homeOld), "- ["+escapeLinkText(title)+"]("+slug+"/index.md)")
	var cfgOld []byte
	cfgNew, haveCfg := "", false
	if o.Template != "" {
		switch data, err := readRegular(filepath.Join(root, WorkspaceConfig), 1<<20); {
		case err == nil:
			cfgOld, haveCfg = data, true
			if cfgNew, err = addRule(string(data), pattern, o.Template); err != nil {
				return AddSectionResult{}, err
			}
		case errors.Is(err, fs.ErrNotExist):
			cfgNew = "# Settings for this folder. Edit freely: zen reads this file again when it changes.\nversion: 1\n\ntemplates:\n  " + q(pattern) + ": " + o.Template + "\n"
		default:
			return AddSectionResult{}, err
		}
	}

	// The index page, from the same generator that makes a blueprint's sections.
	today := now().Format("2006-01-02")
	t := Template{Layout: layout, PageSource: pages, fsys: own,
		Home:     &Home{Title: title, Template: DefaultIndexTemplate},
		Sections: []Section{{ID: "new", Title: title, Folder: slug, Template: o.Template}}}
	if tdir != "" {
		t.PagesDir = PagesDir(tdir)
	}
	gens, _, err := t.generate(map[string]string{"title": title, "author": "", "date": today, "today": today, "folder": filepath.Base(root)})
	if err != nil {
		return AddSectionResult{}, err
	}
	index := ""
	for _, g := range gens {
		if g.dest == slug+"/index.md" {
			index = g.data
		}
	}
	if index == "" {
		return AddSectionResult{}, errors.New("the section's index page could not be made")
	}

	// Write: the folder and its index, then the link, then the rule; put everything back on a failure.
	var undo []func()
	rollback := func() {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
	}
	if err := os.Mkdir(filepath.Join(root, slug), 0o755); err != nil {
		return AddSectionResult{}, err
	}
	undo = append(undo, func() { _ = os.Remove(filepath.Join(root, slug)) })
	f, err := os.OpenFile(filepath.Join(root, slug, "index.md"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		rollback()
		return AddSectionResult{}, err
	}
	_, werr := f.WriteString(index)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	undo = append(undo, func() { _ = os.Remove(filepath.Join(root, slug, "index.md")) })
	if werr != nil {
		rollback()
		return AddSectionResult{}, werr
	}
	res := AddSectionResult{Folder: slug, Files: []string{slug + "/index.md"}}
	if err := replaceFile(filepath.Join(root, homeName), homeNew); err != nil {
		rollback()
		return AddSectionResult{}, err
	}
	undo = append(undo, func() { _ = replaceFile(filepath.Join(root, homeName), string(homeOld)) })
	res.Files = append(res.Files, homeName)
	if o.Template != "" {
		cfgPath := filepath.Join(root, WorkspaceConfig)
		if haveCfg {
			err = replaceFile(cfgPath, cfgNew)
			undo = append(undo, func() { _ = replaceFile(cfgPath, string(cfgOld)) })
		} else {
			err = os.WriteFile(cfgPath, []byte(cfgNew), 0o644) // a file that is not there is made, never replaced
			undo = append(undo, func() { _ = os.Remove(cfgPath) })
			if errors.Is(err, fs.ErrExist) {
				err = nil
			}
		}
		if err != nil {
			rollback()
			return AddSectionResult{}, err
		}
		res.Files = append(res.Files, WorkspaceConfig)
	}
	return res, nil
}

// WorkspaceConfig is the name of a folder's settings file.
const WorkspaceConfig = ".zenmd.yml"

// replaceFile replaces the file p with data (written beside it, then renamed), keeping its permissions.
func replaceFile(p, data string) error {
	mode := os.FileMode(0o644)
	if fi, err := os.Lstat(p); err == nil {
		if !fi.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", filepath.Base(p))
		}
		mode = fi.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".zenmd-tmp-")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.WriteString(data)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(name, mode)
	}
	if werr == nil {
		werr = os.Rename(name, p)
	}
	if werr != nil {
		_ = os.Remove(name)
	}
	return werr
}

func escapeLinkText(s string) string {
	return strings.NewReplacer("[", `\[`, "]", `\]`).Replace(s)
}

// insertLink puts the list item line after the last list link at the left margin of the page (and the
// indented lines under it), or at the end of the page when it has none.
func insertLink(text, item string) string {
	crlf := strings.Contains(text, "\r\n")
	lines := strings.Split(text, "\n")
	last, i := -1, 0
	if len(lines) > 0 && strings.TrimRight(lines[0], "\r") == "---" {
		for i = 1; i < len(lines) && strings.TrimRight(lines[i], "\r") != "---"; i++ {
		}
		i++
	}
	fenced := false
	for ; i < len(lines); i++ {
		l := strings.TrimRight(lines[i], "\r")
		if t := strings.TrimLeft(l, " "); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fenced = !fenced
			continue
		}
		if !fenced && listLinkRE.MatchString(l) {
			last = i
		}
	}
	add := item
	if crlf {
		add += "\r"
	}
	if last >= 0 {
		end := last
		for end+1 < len(lines) && strings.TrimSpace(lines[end+1]) != "" && (strings.HasPrefix(lines[end+1], " ") || strings.HasPrefix(lines[end+1], "\t")) {
			end++
		}
		out := append([]string{}, lines[:end+1]...)
		out = append(out, add)
		out = append(out, lines[end+1:]...)
		res := strings.Join(out, "\n")
		if end+1 == len(lines) {
			res += "\n" // the list ended the page with no newline
		}
		return res
	}
	eol := "\n"
	if crlf {
		eol = "\r\n"
	}
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += eol
	}
	if text != "" && !strings.HasSuffix(text, eol+eol) {
		text += eol
	}
	return text + item + eol
}

var templatesKeyRE = regexp.MustCompile(`^templates[ \t]*:(.*)$`)

// addRule adds the rule pattern: name to the templates: key of a .zenmd.yml, keeping every other line as it is.
// It handles the usual shapes (a block, an empty {}, no key) and refuses one it cannot edit safely.
func addRule(data, pattern, name string) (string, error) {
	crlf := strings.Contains(data, "\r\n")
	eol := "\n"
	if crlf {
		eol = "\r\n"
	}
	entry := func(indent string) string { return indent + q(pattern) + ": " + name }
	lines := strings.Split(data, "\n")
	key := -1
	for i, l := range lines {
		if templatesKeyRE.MatchString(strings.TrimRight(l, "\r")) {
			key = i
			break
		}
	}
	var out string
	if key < 0 {
		out = data
		if out != "" && !strings.HasSuffix(out, "\n") {
			out += eol
		}
		if out != "" && !strings.HasSuffix(out, eol+eol) {
			out += eol
		}
		out += "templates:" + eol + entry("  ") + eol
	} else {
		rest := strings.TrimSpace(templatesKeyRE.FindStringSubmatch(strings.TrimRight(lines[key], "\r"))[1])
		comment := ""
		if i := strings.Index(rest, "#"); i >= 0 {
			rest, comment = strings.TrimSpace(rest[:i]), " "+strings.TrimSpace(rest[i:])
		}
		cr := ""
		if crlf {
			cr = "\r"
		}
		switch rest {
		case "{}", "":
			insertAt, indent := key, "  "
			if rest == "{}" {
				lines[key] = "templates:" + comment + cr
			} else {
				first := true
				for j := key + 1; j < len(lines); j++ {
					l := strings.TrimRight(lines[j], "\r")
					if strings.TrimSpace(l) == "" || strings.HasPrefix(strings.TrimSpace(l), "#") {
						continue
					}
					if !strings.HasPrefix(l, " ") && !strings.HasPrefix(l, "\t") {
						break
					}
					if first {
						indent = l[:len(l)-len(strings.TrimLeft(l, " \t"))]
						first = false
					}
					insertAt = j
				}
			}
			ins := append([]string{}, lines[:insertAt+1]...)
			ins = append(ins, entry(indent)+cr)
			ins = append(ins, lines[insertAt+1:]...)
			out = strings.Join(ins, "\n")
		default:
			return "", fmt.Errorf(".zenmd.yml writes templates: in a form that is not edited here; add the line %s: %s under templates: yourself", q(pattern), name)
		}
	}
	var check struct {
		Templates map[string]any `yaml:"templates"`
	}
	if err := yaml.Unmarshal([]byte(out), &check); err != nil || check.Templates[pattern] != name {
		return "", errors.New(".zenmd.yml could not be edited safely; add the rule yourself: templates: { " + q(pattern) + ": " + name + " }")
	}
	return out, nil
}
