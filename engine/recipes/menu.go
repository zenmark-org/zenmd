package recipes

// A menu is a page that links recipes under a course or a day (specs/plugins/menu-planner).
// assets/planner.js of builtins/plugins/menuplanner writes the same text for Copy as markdown;
// its testdata/menu.json holds the two together.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zenmark-org/zenmd/engine/layouts"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
)

const (
	// MaxPicks is the most recipes a menu holds.
	MaxPicks = 100
	// MaxMenuTitle is the longest title of a menu, in characters.
	MaxMenuTitle = 200

	maxSlug = 60
)

// Courses are the courses of a meal; Days and Meals make the ones of a week ("Monday Dinner").
var (
	Courses = []string{"Breakfast", "Starter", "Soup", "Main", "Side", "Dessert", "Drink", "Snack"}
	Days    = []string{"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday"}
	Meals   = []string{"Breakfast", "Lunch", "Dinner"}
)

// Pick is a recipe of a menu. Path is from the folder's root; Course is one of Courses, or for a
// week a day and a meal such as "Monday Dinner".
type Pick struct{ Path, Title, Course string }

// Menu is a menu page to be written.
type Menu struct {
	Title    string
	Date     time.Time
	Servings int // 0 leaves servings: out
	Week     bool
	Picks    []Pick
}

// GoneError is WriteMenu's error for recipes that are not pages of the folder.
type GoneError struct{ Paths []string }

// Error names the recipes that are gone.
func (e *GoneError) Error() string {
	return "not a page of the folder: " + strings.Join(e.Paths, ", ")
}

// CourseFor is the course a recipe of the category (its folder's name) starts in.
func CourseFor(category string) string {
	name := strings.ToLower(category)
	for _, c := range Courses {
		if l := strings.ToLower(c); name == l || name == l+"s" {
			return c
		}
	}
	return "Main"
}

func oneOf(list []string, s string) (string, bool) {
	for _, v := range list {
		if strings.EqualFold(v, s) {
			return v, true
		}
	}
	return "", false
}

// Course reads a course as written ("soup", or for a week "monday", "Monday Lunch",
// "monday-lunch") and returns its name; a day alone is its dinner.
func Course(s string, week bool) (string, bool) {
	if !week {
		return oneOf(Courses, strings.TrimSpace(s))
	}
	f := strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == '-' })
	if len(f) < 1 || len(f) > 2 {
		return "", false
	}
	day, ok := oneOf(Days, f[0])
	meal := "Dinner"
	if len(f) == 2 {
		var found bool
		meal, found = oneOf(Meals, f[1])
		ok = ok && found
	}
	if !ok {
		return "", false
	}
	return day + " " + meal, true
}

// CommonServings is the servings most of the recipes have, the smallest of those that tie, 0
// when none says.
func CommonServings(servings []int) int {
	count := map[int]int{}
	best := 0
	for _, n := range servings {
		if n <= 0 {
			continue
		}
		count[n]++
		if best == 0 || count[n] > count[best] || (count[n] == count[best] && n < best) {
			best = n
		}
	}
	return best
}

var unaccent = strings.NewReplacer(
	"ă", "a", "â", "a", "á", "a", "à", "a", "ä", "a", "å", "a", "ã", "a", "ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ñ", "n", "ó", "o", "ò", "o", "ô", "o", "ö", "o", "õ", "o", "ø", "o",
	"ș", "s", "ş", "s", "ț", "t", "ţ", "t", "ú", "u", "ù", "u", "û", "u", "ü", "u", "ß", "ss")

// reserved are slugs that would be a folder's index page, or a device on Windows.
var reserved = []string{"index", "readme", "con", "prn", "aux", "nul",
	"com1", "com2", "com3", "com4", "com5", "com6", "com7", "com8", "com9",
	"lpt1", "lpt2", "lpt3", "lpt4", "lpt5", "lpt6", "lpt7", "lpt8", "lpt9"}

// Slug is the file name, without .md, of a menu with the title: lower case ASCII letters, digits
// and "-", at most 60 characters.
func Slug(title string) string {
	var b strings.Builder
	gap := false
	for _, r := range unaccent.Replace(strings.ToLower(title)) {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteByte('-')
		}
		gap = false
		b.WriteRune(r)
		if b.Len() >= maxSlug {
			break
		}
	}
	s := b.String()
	if len(s) > maxSlug {
		s = s[:maxSlug]
	}
	s = strings.Trim(s, "-")
	switch {
	case s == "":
		return "menu"
	case slices.Contains(reserved, s):
		return "menu-" + s
	}
	return s
}

// title is the menu's title on one line, "Menu for <date>" without one.
func (m Menu) title() string {
	if t := plain(m.Title); t != "" {
		return t
	}
	return "Menu for " + m.Date.Format("2006-01-02")
}

// escapeText writes s so that markdown shows it as it is, in a heading or a link's text.
func escapeText(s string) string {
	var b strings.Builder
	for _, r := range plain(s) {
		if strings.ContainsRune("\\`*_[]<>&#~{}$", r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// linkTo is the link destination of the page at p from a page in the folder dir.
func linkTo(dir, p string) string {
	var from []string
	if dir = path.Clean(dir); dir != "." {
		from = strings.Split(dir, "/")
	}
	to := strings.Split(p, "/")
	same := 0
	for same < len(from) && same < len(to)-1 && from[same] == to[same] {
		same++
	}
	var parts []string
	for range from[same:] {
		parts = append(parts, "..")
	}
	for _, seg := range to[same:] {
		var b strings.Builder
		for i := 0; i < len(seg); i++ {
			c := seg[i]
			if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '.' || c == '_' || c == '~' {
				b.WriteByte(c)
			} else {
				fmt.Fprintf(&b, "%%%02X", c)
			}
		}
		parts = append(parts, b.String())
	}
	return strings.Join(parts, "/")
}

// Markdown is the page's text, its links relative to the folder menuDir (from the root).
func (m Menu) Markdown(menuDir string) []byte {
	var b strings.Builder
	b.WriteString("---\n")
	if m.Servings > 0 {
		b.WriteString("servings: " + strconv.Itoa(m.Servings) + "\n")
	}
	b.WriteString("date: " + m.Date.Format("2006-01-02") + "\n---\n")
	b.WriteString("# " + escapeText(m.title()) + "\n\n## Courses\n\n")
	line := func(course string, p Pick) {
		b.WriteString("- **" + escapeText(course) + ":** [" + escapeText(p.Title) + "](" + linkTo(menuDir, p.Path) + ")\n")
	}
	if !m.Week {
		for _, p := range m.Picks {
			line(p.Course, p)
		}
		b.WriteString("\n")
	} else {
		for _, day := range Days {
			headed := false
			for _, meal := range Meals {
				for _, p := range m.Picks {
					if c, ok := Course(p.Course, true); !ok || c != day+" "+meal {
						continue
					}
					if !headed {
						b.WriteString("### " + day + "\n\n")
						headed = true
					}
					line(meal, p)
				}
			}
			if headed {
				b.WriteString("\n")
			}
		}
	}
	b.WriteString("## Shopping list\n\n:::shopping-list{from=page}\n:::\n\n## Ahead of time\n\n- [ ] What to buy or cook the day before\n")
	return []byte(b.String())
}

// ReadPick is the recipe at p (from the folder's root), with its title, in the course. It is a
// GoneError when p is not a markdown page of the folder: a link may not lead out of it.
func ReadPick(root, p, course string) (Pick, error) {
	gone := &GoneError{[]string{p}}
	if !fs.ValidPath(p) || !strings.EqualFold(path.Ext(p), ".md") || strings.Contains(p, `\`) {
		return Pick{}, gone
	}
	f, err := layouts.FolderFS(root).Open(p)
	if err != nil {
		return Pick{}, gone
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > plugins.MaxReadFile {
		return Pick{}, gone
	}
	src, err := io.ReadAll(io.LimitReader(f, plugins.MaxReadFile))
	if err != nil {
		return Pick{}, gone
	}
	return Pick{Path: p, Title: render.TitleOf(p, src), Course: course}, nil
}

// check says what is wrong with the menu, or which of its recipes are gone.
func (m Menu) check(root string) error {
	switch {
	case len(m.Picks) == 0:
		return errors.New("a menu needs a recipe")
	case len(m.Picks) > MaxPicks:
		return fmt.Errorf("a menu holds at most %d recipes", MaxPicks)
	case utf8.RuneCountInString(m.Title) > MaxMenuTitle:
		return fmt.Errorf("the title is longer than %d characters", MaxMenuTitle)
	case m.Servings < 0 || m.Servings > MaxServings:
		return fmt.Errorf("servings must be a whole number from 1 to %d", MaxServings)
	}
	var gone []string
	for _, p := range m.Picks {
		if c, ok := Course(p.Course, m.Week); !ok || c != p.Course {
			return fmt.Errorf("%q is not a course", p.Course)
		}
		if _, err := ReadPick(root, p.Path, p.Course); err != nil {
			gone = append(gone, p.Path)
		}
	}
	if gone != nil {
		return &GoneError{gone}
	}
	return nil
}

// within reports whether the resolved path p is the resolved folder root or inside it.
func within(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// menuFolder makes the folder dir of root, when it is not there, and returns where it really is.
// It takes no "..", no hidden folder and no link that leads out of root.
func menuFolder(root, dir string) (string, error) {
	bad := errors.New(dir + " is not a folder of this folder")
	if !fs.ValidPath(dir) || strings.ContainsAny(dir, "\\:\x00") {
		return "", bad
	}
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", errors.New("the folder cannot be reached")
	}
	cur := real
	if dir == "." {
		return cur, nil
	}
	for _, seg := range strings.Split(dir, "/") {
		if strings.HasPrefix(seg, ".") {
			return "", bad
		}
		next := filepath.Join(cur, seg)
		if err := os.Mkdir(next, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return "", errors.New(dir + " cannot be made")
		}
		resolved, err := filepath.EvalSymlinks(next)
		if err != nil || !within(real, resolved) {
			return "", bad
		}
		if info, err := os.Stat(resolved); err != nil || !info.IsDir() {
			return "", bad
		}
		cur = resolved
	}
	return cur, nil
}

// WriteMenu writes m as a new page of the folder menuDir (from root, made when missing) and
// returns its path from root. It never overwrites: a taken name gets -2, -3 and so on.
func WriteMenu(root, menuDir string, m Menu) (rel string, err error) {
	menuDir = path.Clean(menuDir)
	m.Title = plain(m.Title)
	if err := m.check(root); err != nil {
		return "", err
	}
	dir, err := menuFolder(root, menuDir)
	if err != nil {
		return "", err
	}
	slug, text := Slug(m.title()), m.Markdown(menuDir)
	for n := 1; n <= 1000; n++ {
		name := slug + ".md"
		if n > 1 {
			name = slug + "-" + strconv.Itoa(n) + ".md"
		}
		full := filepath.Join(dir, name)
		// O_EXCL takes no existing file, a link included.
		f, err := os.OpenFile(full, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", errors.New("the menu cannot be written")
		}
		_, werr := f.Write(text)
		if cerr := f.Close(); werr != nil || cerr != nil {
			_ = os.Remove(full)
			return "", errors.New("the menu cannot be written")
		}
		return path.Join(menuDir, name), nil
	}
	return "", errors.New("there are too many menus named " + slug)
}
