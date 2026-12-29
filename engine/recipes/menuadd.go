package recipes

// Add to menu (specs/plugins/add-to-menu): put recipes into a menu page that is already there. Only
// lines are inserted; everything else of the page is kept byte for byte.

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/layouts"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
)

// menuHome is the folder whose pages can be added to.
const menuHome = "menus"

// ErrNoCourses is the error for a menu without a "## Courses" section.
var ErrNoCourses = errors.New("no ## Courses section")

var (
	addMu         sync.Mutex // one add at a time, so two windows cannot lose each other's line
	beforeReplace func()     // for tests: runs between reading a menu and replacing it
)

// Added says what AddToMenu did. Paths are from the folder's root.
type Added struct {
	Path    string   // the menu
	Added   []string // recipe paths added
	Already []string // recipe paths the menu already had
}

// MenuInfo is a menu page of the folder.
type MenuInfo struct {
	Path, Title      string
	Week, HasCourses bool
	Modified         time.Time
}

// isMenu reports whether the page at p follows the menu page template: its frontmatter says
// template: menu, or says no template and the folder's templates: rule for it does. As for every
// template rule, a folder's index page follows none.
func isMenu(rules []config.TemplateRule, p string, src []byte) bool {
	meta, _, _ := config.SplitFrontmatter(bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n")))
	switch v := meta["template"].(type) {
	case bool:
		if !v {
			return false
		}
	case string:
		if id := strings.TrimSpace(v); id != "" {
			return id == "menu"
		}
	}
	if base := strings.ToLower(path.Base(p)); base == "index.md" || base == "readme.md" {
		return false
	}
	for _, r := range rules {
		if layouts.Match(r.Pattern, p) {
			return r.Name == "menu"
		}
	}
	return false
}

// ListMenus are the menus under menuDir (from root), the last modified first.
func ListMenus(root, menuDir string) ([]MenuInfo, error) {
	list := []MenuInfo{}
	real, err := filepath.EvalSymlinks(root)
	if err != nil || !fs.ValidPath(menuDir) {
		return nil, errors.New("the folder cannot be reached")
	}
	dir, err := filepath.EvalSymlinks(filepath.Join(real, filepath.FromSlash(menuDir)))
	if err != nil || !within(real, dir) {
		return list, nil
	}
	rules := config.Load("", real).TemplateRules()
	err = filepath.WalkDir(dir, func(full string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return nil // an unreadable folder has no menus to offer
		case full != dir && strings.HasPrefix(d.Name(), "."):
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		case !d.Type().IsRegular() || !strings.EqualFold(filepath.Ext(full), ".md"):
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > plugins.MaxReadFile {
			return nil
		}
		src, err := os.ReadFile(full)
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(dir, full)
		if err != nil {
			return nil
		}
		p := path.Join(menuDir, filepath.ToSlash(rel))
		if !isMenu(rules, p, src) {
			return nil
		}
		o := outlineOf(src)
		list = append(list, MenuInfo{Path: p, Title: render.TitleOf(p, src), Week: o.week(), HasCourses: o.courses >= 0, Modified: info.ModTime()})
		return nil
	})
	slices.SortStableFunc(list, func(a, b MenuInfo) int { return b.Modified.Compare(a.Modified) })
	return list, err
}

// ---- the lines of a page ----

var (
	headingLine = regexp.MustCompile(`^ {0,3}(#{1,6})(?:[ \t]+(.*?))?[ \t]*$`)
	fenceLine   = regexp.MustCompile("^ {0,3}(```+|~~~+)(.*)$")
	itemLine    = regexp.MustCompile(`^ {0,3}(?:[-*+]|[0-9]{1,9}[.)])(?:[ \t]|$)`)
	breakLine   = regexp.MustCompile(`^ {0,3}(?:(?:-[ \t]*){3,}|(?:\*[ \t]*){3,}|(?:_[ \t]*){3,})$`)
	refLine     = regexp.MustCompile(`^ {0,3}\[[^\]]+\]:`)
)

type line struct {
	text  string // without its line end
	level int    // of an ATX heading, else 0
	title string // of the heading
	code  bool   // a fence, or inside one
}

type outline struct {
	raw          [][]byte // the lines with their ends
	lines        []line
	body         int // the first line after the frontmatter
	courses, end int // the "## Courses" heading (-1 for none) and the line after its section
}

func outlineOf(src []byte) outline {
	o := outline{raw: bytes.SplitAfter(src, []byte("\n")), courses: -1}
	if len(o.raw[len(o.raw)-1]) == 0 {
		o.raw = o.raw[:len(o.raw)-1]
	}
	for i, r := range o.raw {
		t := strings.TrimRight(string(r), "\r\n")
		if i == 0 {
			t = strings.TrimPrefix(t, "\uFEFF")
		}
		o.lines = append(o.lines, line{text: t})
	}
	if len(o.lines) > 0 && o.lines[0].text == "---" {
		for i := 1; i < len(o.lines); i++ {
			if t := strings.TrimRight(o.lines[i].text, " \t"); t == "---" || t == "..." {
				o.body = i + 1
				break
			}
		}
	}
	fence := ""
	for i := o.body; i < len(o.lines); i++ {
		l := &o.lines[i]
		if m := fenceLine.FindStringSubmatch(l.text); fence != "" {
			l.code = true
			if m != nil && strings.HasPrefix(m[1], fence) && strings.TrimSpace(m[2]) == "" {
				fence = ""
			}
		} else if m != nil {
			l.code, fence = true, m[1]
		} else if h := headingLine.FindStringSubmatch(l.text); h != nil {
			l.level, l.title = len(h[1]), strings.TrimSpace(h[2])
			if t := strings.TrimRight(l.title, "#"); t == "" || strings.HasSuffix(t, " ") {
				l.title = strings.TrimSpace(t)
			}
		}
	}
	for i := o.body; i < len(o.lines); i++ {
		if o.lines[i].level == 2 && strings.EqualFold(o.lines[i].title, "Courses") {
			o.courses, o.end = i, o.sectionEnd(i, len(o.lines))
			break
		}
	}
	return o
}

// sectionEnd is the next heading after i of the level of i or above, else limit.
func (o outline) sectionEnd(i, limit int) int {
	for j := i + 1; j < limit; j++ {
		if l := o.lines[j].level; l > 0 && l <= o.lines[i].level {
			return j
		}
	}
	return limit
}

// days are the day headings of the Courses section, by line.
func (o outline) days() map[int]int {
	out := map[int]int{}
	if o.courses < 0 {
		return out
	}
	for i := o.courses + 1; i < o.end; i++ {
		if o.lines[i].level != 3 {
			continue
		}
		if d, ok := oneOf(Days, o.lines[i].title); ok {
			out[i] = slices.Index(Days, d)
		}
	}
	return out
}

func (o outline) week() bool { return len(o.days()) > 0 }

func (o outline) blank(i int) bool { return strings.TrimSpace(o.lines[i].text) == "" }

// lastText is the last line that is not blank from the heading at i up to end.
func (o outline) lastText(i, end int) int {
	for j := end - 1; j > i; j-- {
		if !o.blank(j) {
			return j
		}
	}
	return i
}

// insert puts the new lines before line at, in the page's line ends.
func (o outline) insert(at int, add ...string) []byte {
	eol := "\n"
	for _, r := range o.raw {
		if bytes.HasSuffix(r, []byte("\r\n")) {
			eol = "\r\n"
			break
		}
	}
	var b bytes.Buffer
	for _, r := range o.raw[:at] {
		b.Write(r)
	}
	if at > 0 && !bytes.HasSuffix(o.raw[at-1], []byte("\n")) {
		b.WriteString(eol)
	}
	for _, s := range add {
		b.WriteString(s + eol)
	}
	for _, r := range o.raw[at:] {
		b.Write(r)
	}
	return b.Bytes()
}

// appendItem adds the item after the last list item of the section that starts at the heading head
// and ends before end; with no list, after the section's text.
func (o outline) appendItem(head, end int, item string) []byte {
	last := -1
	for i := head + 1; i < end; i++ {
		if t := o.lines[i].text; !o.lines[i].code && itemLine.MatchString(t) && !breakLine.MatchString(t) {
			last = i
		}
	}
	if last < 0 {
		p := o.lastText(head, end)
		add := []string{"", item}
		if p+1 < len(o.lines) && !o.blank(p+1) {
			add = append(add, "")
		}
		return o.insert(p+1, add...)
	}
	// The rest of the item: the lines right after it, and indented ones after blank lines.
	indented := func(i int) bool {
		return strings.HasPrefix(o.lines[i].text, "  ") || strings.HasPrefix(o.lines[i].text, "\t")
	}
	for i := last + 1; i < end; i++ {
		if o.blank(i) {
			continue
		}
		l := o.lines[i]
		other := l.level > 0 || l.code || strings.HasPrefix(l.text, ":::") || breakLine.MatchString(l.text)
		if !indented(i) && (o.blank(i-1) || other) {
			break
		}
		last = i
	}
	return o.insert(last+1, item)
}

// appendDay adds the item under "### <day>", making the heading in day order when it is missing.
func (o outline) appendDay(day, item string) []byte {
	want, days := slices.Index(Days, day), o.days()
	for i := o.courses + 1; i < o.end; i++ {
		if d, ok := days[i]; ok && d == want {
			return o.appendItem(i, o.sectionEnd(i, o.end), item)
		}
	}
	for i := o.courses + 1; i < o.end; i++ {
		if d, ok := days[i]; ok && d > want {
			add := []string{"### " + day, "", item, ""}
			if !o.blank(i - 1) {
				add = append([]string{""}, add...)
			}
			return o.insert(i, add...)
		}
	}
	p := o.lastText(o.courses, o.end)
	add := []string{"", "### " + day, "", item}
	if p+1 < len(o.lines) && !o.blank(p+1) {
		add = append(add, "")
	}
	return o.insert(p+1, add...)
}

// linked are the pages the Courses section of a menu in the folder dir links.
func (o outline) linked(dir string) map[string]bool {
	var section bytes.Buffer
	for _, r := range o.raw[o.courses:o.end] {
		section.Write(r)
	}
	section.WriteString("\n\n")
	for i := o.body; i < len(o.lines); i++ { // reference links may be defined anywhere
		if !o.lines[i].code && refLine.MatchString(o.lines[i].text) {
			section.WriteString(o.lines[i].text + "\n")
		}
	}
	out := map[string]bool{}
	for _, l := range Links(section.Bytes()) {
		if rest, ok := strings.CutPrefix(l, "/"); ok {
			out[path.Clean(rest)] = true
		} else {
			out[path.Join(dir, l)] = true
		}
	}
	return out
}

// ---- adding ----

// placed is where one recipe goes: the course, or for a week the day and the meal.
type placed struct{ day, label string }

func placeOf(p Pick, day string, week bool) (placed, error) {
	course := strings.TrimSpace(p.Course)
	usual := CourseFor(path.Base(path.Dir(p.Path)))
	if !week {
		if day != "" {
			return placed{}, errors.New("a day is for a week menu")
		}
		if course == "" {
			course = usual
		}
		c, ok := Course(course, false)
		if !ok {
			return placed{}, fmt.Errorf("%q is not a course", course)
		}
		return placed{label: c}, nil
	}
	meal, isMeal := oneOf(Meals, course)
	switch {
	case course == "":
		if meal = "Dinner"; usual == "Breakfast" {
			meal = usual
		}
	case !isMeal:
		both, ok := Course(course, true)
		if !ok {
			return placed{}, fmt.Errorf("%q is not a day and a meal", course)
		}
		day, meal, _ = strings.Cut(both, " ")
	}
	if day == "" {
		return placed{}, errors.New("a week menu needs a day")
	}
	d, ok := oneOf(Days, day)
	if !ok {
		return placed{}, fmt.Errorf("%q is not a day", day)
	}
	return placed{d, meal}, nil
}

// addLines is the menu's text with the picks, which are pages of the folder.
func addLines(menuPath string, src []byte, picks []Pick, day string) ([]byte, Added, error) {
	res := Added{Path: menuPath}
	dir := path.Dir(menuPath)
	for _, p := range picks {
		o := outlineOf(src)
		if o.courses < 0 {
			return nil, res, fmt.Errorf("%s has %w", menuPath, ErrNoCourses)
		}
		if o.linked(dir)[p.Path] {
			res.Already = append(res.Already, p.Path)
			continue
		}
		week := o.week()
		at, err := placeOf(p, day, week)
		if err != nil {
			return nil, res, err
		}
		item := "- **" + escapeText(at.label) + ":** [" + escapeText(p.Title) + "](" + linkTo(dir, p.Path) + ")"
		if week {
			src = o.appendDay(at.day, item)
		} else {
			src = o.appendItem(o.courses, o.end, item)
		}
		res.Added = append(res.Added, p.Path)
	}
	return src, res, nil
}

// menuFile is where the menu at menuPath really is. It takes only a regular .md file under menus/
// inside root: no "..", no hidden name and no link.
func menuFile(root, menuPath string) (string, fs.FileInfo, error) {
	bad := errors.New(menuPath + " is not a menu of this folder")
	if !fs.ValidPath(menuPath) || strings.ContainsAny(menuPath, "\\\x00") || !strings.EqualFold(path.Ext(menuPath), ".md") ||
		!strings.HasPrefix(menuPath, menuHome+"/") || strings.Contains(menuPath, "/.") {
		return "", nil, bad
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", nil, errors.New("the folder cannot be reached")
	}
	home, err := filepath.EvalSymlinks(filepath.Join(real, menuHome))
	if err != nil || !within(real, home) {
		return "", nil, bad
	}
	dir, err := filepath.EvalSymlinks(filepath.Join(real, filepath.FromSlash(path.Dir(menuPath))))
	if err != nil || !within(home, dir) {
		return "", nil, bad
	}
	full := filepath.Join(dir, path.Base(menuPath))
	info, err := os.Lstat(full)
	if err != nil || !info.Mode().IsRegular() {
		return "", nil, bad
	}
	if info.Size() > plugins.MaxReadFile {
		return "", nil, errors.New(menuPath + " is larger than 1 MB")
	}
	return full, info, nil
}

// replace writes data over the file at full in one step: a temp file beside it, then a rename.
func replace(full string, data []byte, mode fs.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(full), ".menu-*.tmp")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }() // gone already after the rename
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), full)
}

// AddToMenu puts the recipes into the menu at menuPath (from root). A pick's Course is a course,
// or for a week menu a meal (on day) or a day and a meal; "" follows the recipe's folder. The
// title is the recipe's own. A recipe the menu already links is left as it is. It returns the page
// as it is then, and with dryRun writes nothing.
func AddToMenu(root, menuPath string, picks []Pick, day string, dryRun bool) (Added, []byte, error) {
	none := Added{Path: menuPath}
	if len(picks) == 0 || len(picks) > MaxPicks {
		return none, nil, fmt.Errorf("add 1 to %d recipes at a time", MaxPicks)
	}
	checked := make([]Pick, len(picks))
	for i, p := range picks {
		pick, err := ReadPick(root, p.Path, p.Course)
		if err != nil {
			return none, nil, err
		}
		if pick.Path == menuPath {
			return none, nil, errors.New("a menu cannot hold itself")
		}
		checked[i] = pick
	}

	addMu.Lock()
	defer addMu.Unlock()
	rules := config.Load("", root).TemplateRules()
	for range 3 {
		full, info, err := menuFile(root, menuPath)
		if err != nil {
			return none, nil, err
		}
		src, err := readAll(full)
		if err != nil {
			return none, nil, errors.New(menuPath + " cannot be read")
		}
		if !isMenu(rules, menuPath, src) {
			return none, nil, errors.New(menuPath + " is not a menu: it does not follow the menu page template")
		}
		out, res, err := addLines(menuPath, src, checked, day)
		if err != nil {
			return none, nil, err
		}
		if dryRun || len(res.Added) == 0 {
			return res, out, nil
		}
		if beforeReplace != nil {
			beforeReplace()
		}
		if now, err := os.Lstat(full); err != nil || now.Size() != info.Size() || !now.ModTime().Equal(info.ModTime()) {
			continue // changed meanwhile: add to the new text
		}
		if err := replace(full, out, info.Mode().Perm()); err != nil {
			return none, nil, errors.New(menuPath + " cannot be written")
		}
		return res, out, nil
	}
	return none, nil, errors.New(menuPath + " keeps changing: try again")
}

func readAll(full string) ([]byte, error) {
	f, err := os.Open(full)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, plugins.MaxReadFile))
}

// ServingsIn is the servings: of the page at p (from root), 0 when it says none.
func ServingsIn(root, p string) int {
	if _, err := ReadPick(root, p, ""); err != nil {
		return 0
	}
	src, err := fs.ReadFile(layouts.FolderFS(root), p)
	if err != nil {
		return 0
	}
	meta, _, _ := config.SplitFrontmatter(bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n")))
	n, _ := ServingsOf(meta["servings"])
	return n
}
