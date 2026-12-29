package pageimport

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/zenmark-org/zenmd/engine/agents"
	"github.com/zenmark-org/zenmd/engine/session"
	"github.com/zenmark-org/zenmd/engine/sitetemplates"
	"github.com/zenmark-org/zenmd/engine/structure"
)

const maxUnsure = 30

// Parse turns the agent's answer into a draft: only the template's fields, each checked against its type and choices,
// the layout from the template, and the body without HTML, links, pictures or blocks the template does not list.
func Parse(o Options, answer string) (Draft, error) {
	var d Draft
	kind, err := Accepts(o.Files, o.Dish)
	if err != nil {
		return d, err
	}
	t, err := load(o)
	if err != nil {
		return d, err
	}
	folders, err := Folders(o)
	if err != nil {
		return d, err
	}
	d.Folders, d.Check = folders, []string{}
	what := "photo"
	if kind == KindText {
		what = "file"
	}
	none := fmt.Errorf("No %s was found in the %s.", strings.ToLower(oneLine(t.page.Name, 60)), what)

	answer = agents.CleanReplacement(answer)
	if strings.EqualFold(strings.Trim(strings.TrimSpace(answer), ".!`\"'*"), "NOTHING") {
		return d, none
	}
	fm, body := split(answer)

	a := allowed{}
	for _, m := range o.plugins() {
		if slices.Contains(t.page.Plugins, m.ID) {
			a.blocks = append(a.blocks, m.Blocks...)
			a.inlines = append(a.inlines, m.Inlines...)
		}
	}

	var unsure []string
	switch u := fm["_unsure"].(type) {
	case []any:
		for _, x := range u {
			unsure = append(unsure, fmt.Sprint(x))
		}
	case string:
		unsure = []string{u}
	}
	for _, u := range unsure {
		if u = plainText(u); u != "" && len(d.Check) < maxUnsure {
			d.Check = append(d.Check, "Unsure: "+u)
		}
	}

	// One page: what follows a second title is another one.
	lines := strings.Split(body, "\n")
	title, fence := "", ""
	for i, l := range lines {
		trimmed := strings.TrimSpace(l)
		if fence != "" {
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence = trimmed[:3]
			continue
		}
		h, ok := strings.CutPrefix(l, "# ")
		if !ok {
			continue
		}
		if title == "" {
			title = heading(h)
			continue
		}
		d.Check = append(d.Check, fmt.Sprintf("Another one, “%s”, is in the %s and was not read. Import it on its own.", heading(h), what))
		lines = lines[:i]
		break
	}
	body = strings.Trim(strings.Join(lines, "\n"), "\n")
	rest := false
	for _, l := range strings.Split(body, "\n") {
		rest = rest || strings.TrimSpace(l) != "" && !strings.HasPrefix(l, "# ")
	}
	if !rest {
		return d, none
	}
	if title == "" {
		s, _ := fm["title"].(string)
		if title = plainText(s); title == "" {
			title = "Untitled"
			d.Check = append(d.Check, "Title: not in the "+what)
		}
		body = "# " + title + "\n\n" + body
	}
	body = sanitise(body, a) + "\n"

	// The category: yours, else the agent's, when it is on the list.
	if o.Folder != "" {
		if !slices.ContainsFunc(folders, func(f Folder) bool { return f.Path == o.Folder }) {
			return d, offList(o.Folder, folders)
		}
		d.Folder = o.Folder
	} else if s, ok := fm["_folder"].(string); ok {
		d.Folder = findFolder(folders, s)
	}

	d.StepHeading = stepHeading(t)
	steps, _ := findSteps(body, d.StepHeading)
	d.Steps = len(steps)
	if !o.NoPictures {
		var found []Picture
		var notes []string
		if kind == KindText {
			if found, notes, err = textPictures(o, d.StepHeading); err != nil {
				return d, err
			}
		} else {
			raw, ok := fm["_pictures"]
			if !ok && !slices.ContainsFunc(t.page.Fields, func(f sitetemplates.PageField) bool { return f.Name == "pictures" }) {
				raw = fm["pictures"]
			}
			var sent []int
			for i, f := range o.Files {
				if !o.isDish(f) {
					sent = append(sent, i)
				}
			}
			found, notes = answerPictures(raw, sent)
		}
		d.Check = append(d.Check, notes...)
		d.Pictures = assign(o, t, found, &d)
	}
	o.CoverPicture = hasCover(d.Pictures)

	name := o.Name
	if name == "" {
		name = title
	}
	wanted := slug(name)
	d.Name = FreeName(o, d.Folder, wanted)
	if d.Name != wanted {
		d.Check = append(d.Check, fmt.Sprintf("%s.md exists, so the name is %s", wanted, d.Name))
	}

	front := fields(t, fm, title, d.Name, what, &d.Check)
	if o.Dish != "" && t.image != "" {
		front = append(front, t.image+": "+coverPath(d.Name))
	}
	d.Text = body
	if len(front) > 0 {
		d.Text = "---\n" + strings.Join(front, "\n") + "\n---\n" + body
	}

	rel := d.Name + ".md"
	switch {
	case d.Folder != "" && d.Folder != ".":
		rel = d.Folder + "/" + rel
	case d.Folder == "" && len(folders) > 0 && folders[0].Path != ".":
		rel = folders[0].Path + "/" + rel
	}
	check(o, t, rel, &d)
	return d, nil
}

// assign settles the roles: a dish photo keeps the cover, there is one cover, a step must be on the page, and a
// picture that cannot be cut out is dropped.
func assign(o Options, t template, found []Picture, d *Draft) []Picture {
	note := func(s string) {
		if !slices.Contains(d.Check, s) {
			d.Check = append(d.Check, s)
		}
	}
	out := []Picture{}
	cover := false
	for _, p := range found {
		if p.Role == RoleCover && o.Dish != "" && t.image != "" {
			if p.Step == 0 {
				continue
			}
			p.Role = RoleStep
		}
		switch {
		case p.Role == RoleCover && cover:
			note("A page has one cover picture: another one is not used.")
			p.Role = ""
		case p.Role == RoleCover:
			cover, p.Step = true, 0
		case p.Role == RoleStep && p.Step > d.Steps:
			note(fmt.Sprintf("A picture is not used: the page has no step %d.", p.Step))
			p.Role, p.Step = "", 0
		}
		if _, err := o.cut(p); err != nil {
			note("A picture was left out: " + err.Error() + ".")
			cover = cover && p.Role != RoleCover
			continue
		}
		out = append(out, p)
	}
	return out
}

// OffList is the refusal of a folder that is not a category.
type OffList struct {
	Folder  string
	Folders []Folder
}

// Error says which folder is not a category and which are.
func (e *OffList) Error() string {
	var paths []string
	for _, f := range e.Folders {
		paths = append(paths, f.Path)
	}
	return fmt.Sprintf("%s is not a category of this template. The folders are: %s", e.Folder, strings.Join(paths, ", "))
}

func offList(folder string, folders []Folder) error { return &OffList{folder, folders} }

// check adds what zenmd check finds, and the template's own structure.
func check(o Options, t template, rel string, d *Draft) {
	var found []string
	for _, p := range structure.Check(structure.Analyse([]byte(d.Text)), t.checks, nil) {
		if p.Rule != "fields" {
			found = append(found, p.Message)
		}
	}
	problems := o.Problems
	if problems == nil {
		problems = o.openProblems
	}
	found = append(found, problems(rel, d.Text)...)
	seen := map[string]bool{}
	for _, m := range found {
		// The pictures of this page are not written yet.
		if seen[m] || o.Dish != "" && strings.Contains(m, coverPath(d.Name)) {
			continue
		}
		seen[m] = true
		d.Check = append(d.Check, m)
	}
}

// openProblems opens the folder, as the app does, to ask what zenmd check finds in the page.
func (o Options) openProblems(rel, content string) []string {
	s := session.New(session.Options{GlobalPath: o.GlobalPath})
	defer s.Close()
	if s.Open(o.Root) != nil {
		return nil
	}
	f, err := s.AssistFacts(rel, content, 0, 0)
	if err != nil {
		return nil
	}
	var out []string
	for _, p := range f.Problems {
		out = append(out, p.Message)
	}
	return out
}

var keyRE = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_.-]*)[ \t]*:(.*)$`)

// split takes the frontmatter off the answer. A model that writes YAML that does not parse still has its lines read one
// at a time.
func split(answer string) (map[string]any, string) {
	answer = strings.ReplaceAll(answer, "\r\n", "\n")
	lines := strings.Split(strings.Trim(answer, " \t\n"), "\n")
	start := -1
	for i, l := range lines {
		if strings.TrimSpace(l) == "---" {
			start = i
			break
		}
		if strings.HasPrefix(l, "#") {
			break
		}
	}
	fm := map[string]any{}
	if start < 0 {
		return fm, strings.Join(lines, "\n")
	}
	end := -1
	for i := start + 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		return fm, strings.Join(lines[start+1:], "\n")
	}
	block := lines[start+1 : end]
	if len(strings.Join(block, "\n")) > 32<<10 {
		block = nil
	}
	if yaml.Unmarshal([]byte(strings.Join(block, "\n")), &fm) != nil || fm == nil {
		fm = map[string]any{}
		for _, l := range block {
			m := keyRE.FindStringSubmatch(l)
			if m == nil {
				continue
			}
			var one map[string]any
			if yaml.Unmarshal([]byte(l), &one) == nil && one != nil {
				fm[m[1]] = one[m[1]]
			} else {
				fm[m[1]] = strings.TrimSpace(m[2])
			}
		}
	}
	body := lines[end+1:]
	// A model may close a fence it opened around the frontmatter only.
	if len(body) > 0 && strings.TrimSpace(body[len(body)-1]) == "```" && start > 0 && strings.HasPrefix(strings.TrimSpace(lines[start-1]), "```") {
		body = body[:len(body)-1]
	}
	return fm, strings.Join(body, "\n")
}

// heading is the words of a heading line.
func heading(s string) string {
	s = plainText(strings.TrimRight(strings.TrimSpace(s), "#"))
	return strings.TrimSpace(strings.NewReplacer("**", "", "__", "", "`", "", "*", "").Replace(s))
}

var placeholderRE = regexp.MustCompile(`\{\{([A-Za-z][A-Za-z0-9_.-]*)\}\}`)

var now = time.Now

// fields is the frontmatter lines: the layout, then the template's fields in its order.
func fields(t template, fm map[string]any, title, name, what string, checks *[]string) []string {
	var out, opts []string
	if l := t.page.Layout; l != "" && l != "article" {
		out = append(out, "layout: "+l)
	}
	today := now().Format("2006-01-02")
	vals := map[string]string{"title": title, "today": today, "date": today, "slug": name}
	fill := func(s string) string {
		return placeholderRE.ReplaceAllStringFunc(s, func(m string) string { return vals[m[2:len(m)-2]] })
	}
	for _, f := range t.page.Fields {
		if f.Name == "title" || f.Type == "image" {
			continue
		}
		def := fill(f.Default)
		if f.Name == "date" {
			def = today
		}
		if key, ok := strings.CutPrefix(f.Name, "layoutOptions."); ok {
			if def != "" {
				opts = append(opts, key+": "+scalar(def))
			}
			continue
		}
		spec := t.checks.Fields[f.Name]
		label := strings.ToUpper(f.Name[:1]) + f.Name[1:]
		v, problem := value(f.Name, spec, fm[f.Name])
		if v != nil {
			out = append(out, f.Name+": "+scalar(v))
			continue
		}
		var set any
		if def != "" {
			if set, _ = value(f.Name, spec, def); set == nil {
				set = def
			}
			out = append(out, f.Name+": "+scalar(set))
		}
		switch {
		case problem != "" && set != nil:
			*checks = append(*checks, fmt.Sprintf("%s: %s, set to %v", label, problem, set))
		case problem != "":
			*checks = append(*checks, fmt.Sprintf("%s: %s, so it is left out", label, problem))
		case f.Required && set != nil:
			*checks = append(*checks, fmt.Sprintf("%s: not in the %s, set to %v", label, what, set))
		case f.Required:
			*checks = append(*checks, fmt.Sprintf("%s: not in the %s", label, what))
		}
	}
	if len(opts) > 0 {
		out = append(out, "layoutOptions: { "+strings.Join(opts, ", ")+" }")
	}
	return out
}

// value is the agent's value of a field as it is written, checked the way the structure check does. nil with "" is no
// value; nil with a reason is one that is dropped.
func value(name string, f structure.Field, raw any) (any, string) {
	var v any
	switch x := raw.(type) {
	case nil:
		return nil, ""
	case string:
		s := plainText(x)
		if s == "" {
			return nil, ""
		}
		v = s
		switch f.Type {
		case "int", "number":
			if n, err := strconv.Atoi(s); err == nil {
				v = n
			} else if n, err := strconv.ParseFloat(s, 64); err == nil && f.Type == "number" {
				v = n
			}
		case "bool":
			if b, err := strconv.ParseBool(s); err == nil {
				v = b
			}
		}
		for _, e := range f.Enum {
			if strings.EqualFold(e, s) {
				v = e
			}
		}
	case []any:
		list := []any{}
		for _, item := range x {
			switch item.(type) {
			case string, int, float64, bool:
				if s := plainText(fmt.Sprint(item)); s != "" && len(list) < 50 {
					list = append(list, s)
				}
			}
		}
		if len(list) == 0 {
			return nil, ""
		}
		v = list
	case time.Time:
		v = x.Format("2006-01-02")
	case int, int64, uint64, float64, bool:
		v = x
		if f.Type == "string" || f.Type == "text" || f.Type == "" {
			v = fmt.Sprint(x)
		}
	default:
		return nil, "it is not a value"
	}
	if f.Type == "" {
		if _, ok := v.([]any); ok {
			return nil, "it is not text"
		}
	}
	b, err := yaml.Marshal(map[string]any{name: v})
	if err != nil {
		return nil, "it is not a value"
	}
	f.Required, f.Severity = false, ""
	doc := structure.Analyse([]byte("---\n" + string(b) + "---\n"))
	for _, p := range structure.Check(doc, &structure.Template{Kind: "template", Fields: map[string]structure.Field{name: f}}, nil) {
		if p.Rule == "fields" {
			return nil, fmt.Sprintf("“%s” %s", oneLine(fmt.Sprint(v), 40), strings.TrimPrefix(strings.Replace(p.Message, "must be", "is not", 1), name+" "))
		}
	}
	return v, ""
}

// scalar is v as a frontmatter value on one line.
func scalar(v any) string {
	var n yaml.Node
	if err := n.Encode(v); err != nil {
		return `""`
	}
	if n.Kind == yaml.SequenceNode {
		n.Style = yaml.FlowStyle
	}
	b, err := yaml.Marshal(&n)
	if err != nil {
		return `""`
	}
	return strings.TrimSpace(string(b))
}

var errNoFolder = errors.New("Choose a category.")
