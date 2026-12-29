package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/search"
	"github.com/zenmark-org/zenmd/engine/session"
)

var errNoFolder = errors.New("mcp: no folder is open")

// tool is one tool of the server: its listing, and the code that answers a call. run gets the decoded arguments
// (checked against the tool's own struct) and returns the text, the structured form of it (nil for plain text), or
// a failure, which becomes an isError result.
type tool struct {
	Name, Title, Description string
	Schema                   map[string]any
	writes                   bool       // it makes files; the others only read
	args                     func() any // a pointer to the arguments' struct, with a check of the required ones
	run                      func(sv *server, a any) (text string, structured any, err error)
}

func schema(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func str(desc string) map[string]any  { return map[string]any{"type": "string", "description": desc} }
func flag(desc string) map[string]any { return map[string]any{"type": "boolean", "description": desc} }

type (
	listArgs   struct{ Glob string }
	readArgs   struct{ Path *string }
	searchArgs struct {
		Query      *string
		Case, Word bool
	}
	checkArgs    struct{ Path string }
	glossaryArgs struct{ Folder string }
	noArgs       struct{}
)

// tools are listed in this order, always.
var tools = []*tool{
	{
		Name: "list_pages", Title: "List pages",
		Description: "List the markdown pages of the folder: the path and title of each, in path order. glob keeps the paths that match it: * and ? match inside a name, ** any folders; a pattern with no / matches the file name at any depth.",
		Schema:      schema(map[string]any{"glob": str("a pattern such as guides/*.md or *.md")}),
		args:        func() any { return &listArgs{} },
		run:         (*server).listPages,
	},
	{
		Name: "read_page", Title: "Read a page",
		Description: "Return the markdown of one page, as it is on disk. path is relative to the folder. Hidden files and files that are not markdown are not available.",
		Schema:      schema(map[string]any{"path": str("the page, relative to the folder, such as guides/install.md")}, "path"),
		args:        func() any { return &readArgs{} },
		run:         (*server).readPage,
	},
	{
		Name: "search", Title: "Search the pages",
		Description: "Find text in the pages: plain text, never a pattern, ignoring case and accents unless case is set. Returns the matches by page, with line numbers.",
		Schema: schema(map[string]any{"query": str("the text to find, at most 200 characters"), "case": flag("match letter case"),
			"word": flag("match whole words only")}, "query"),
		args: func() any { return &searchArgs{} },
		run:  (*server).search,
	},
	{
		Name: "check", Title: "Check the folder",
		Description: "List the structure and link problems of the folder's pages, as zenmd check does. path limits it to one page.",
		Schema:      schema(map[string]any{"path": str("one page, relative to the folder")}),
		args:        func() any { return &checkArgs{} },
		run:         (*server).check,
	},
	{
		Name: "glossary", Title: "Read the glossary",
		Description: "List the glossary terms with their definitions. folder names one glossary folder; without it every glossary of the folder is listed.",
		Schema:      schema(map[string]any{"folder": str("a glossary folder, relative to the folder")}),
		args:        func() any { return &glossaryArgs{} },
		run:         (*server).glossary,
	},
	{
		Name: "selection", Title: "The text the user shared",
		Description: "Return the text the user shared with agents from Zenmark (Share with Agents), with its page and title. It answers \"Nothing is shared.\" when nothing is shared for this folder or the share is over an hour old.",
		Schema:      schema(map[string]any{}),
		args:        func() any { return &noArgs{} },
		run:         (*server).selection,
	},
}

// tools are the server's tools: the ones that add pages only when adding is on.
func (sv *server) tools() []*tool {
	if sv.add == nil {
		return tools
	}
	return slices.Concat(tools, addTools)
}

func (sv *server) findTool(name string) *tool {
	for _, t := range sv.tools() {
		if t.Name == name {
			return t
		}
	}
	return nil
}

// callTool decodes the arguments strictly (a wrong type or a name the tool does not have is a -32602) and runs the
// tool. A failure of the tool itself is an isError result, which a model can read and act on.
func (sv *server) callTool(t *tool, raw json.RawMessage) (map[string]any, *rpcError) {
	a := t.args()
	if r := bytes.TrimSpace(raw); len(r) > 0 && !bytes.Equal(r, []byte("null")) {
		dec := json.NewDecoder(bytes.NewReader(r))
		dec.DisallowUnknownFields()
		if err := dec.Decode(a); err != nil || dec.More() {
			return nil, &rpcError{Code: codeBadParams, Message: "Invalid params: the arguments of " + t.Name + " are not right"}
		}
	}
	switch a := a.(type) {
	case *readArgs:
		if a.Path == nil {
			return nil, &rpcError{Code: codeBadParams, Message: "Invalid params: path is required"}
		}
	case *addArgs:
		if a.Page == nil {
			return nil, &rpcError{Code: codeBadParams, Message: "Invalid params: page is required"}
		}
	case *searchArgs:
		if a.Query == nil {
			return nil, &rpcError{Code: codeBadParams, Message: "Invalid params: query is required"}
		}
	}
	text, structured, err := t.run(sv, a)
	if err != nil {
		return map[string]any{"content": []any{textContent(err.Error())}, "isError": true}, nil
	}
	res := map[string]any{"content": []any{textContent(text)}}
	if structured != nil {
		res["structuredContent"] = structured
	}
	return res, nil
}

func textContent(s string) map[string]any { return map[string]any{"type": "text", "text": s} }

// cutNote ends a text that was cut to MaxAnswer.
const cutNote = "\n\n[The answer was cut here: it is over 256 KB.]"

// capText cuts s to MaxAnswer bytes, at a character, and says so.
func capText(s string) string {
	if len(s) <= MaxAnswer {
		return s
	}
	n := MaxAnswer - len(cutNote)
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + cutNote
}

// fit makes the JSON of an answer that has total items, with the first n of them given by build(n) (which says
// itself that it is cut). Over MaxAnswer it tries fewer items until it fits; cut says it had to.
func fit(total int, build func(n int) any) (body []byte, cut bool) {
	n := total
	for {
		body, _ = json.Marshal(build(n))
		if len(body) <= MaxAnswer || n == 0 {
			return body, n < total
		}
		n = n * 3 / 4
		if n > 0 && len(body) > 4*MaxAnswer { // far over: jump
			n = n * MaxAnswer / len(body)
		}
	}
}

// listed is an answer made of items: the JSON text and the same as a value.
func listed(total int, build func(n int) any) (string, any, error) {
	body, _ := fit(total, build)
	return string(body), json.RawMessage(body), nil
}

var (
	errOutside  = errors.New("That path is outside the folder.")
	errHidden   = errors.New("Hidden files are not available.")
	errNotMD    = errors.New("Only markdown pages are available.")
	errNotFound = errors.New("That page was not found.")
)

func isMarkdown(p string) bool {
	switch strings.ToLower(path.Ext(p)) {
	case ".md", ".markdown":
		return true
	}
	return false
}

func hiddenPath(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if seg != "" && seg != "." && (strings.HasPrefix(seg, ".") || seg == "node_modules" || seg == "vendor") {
			return true
		}
	}
	return false
}

// pagePath checks a path the client gave: relative, inside the folder (also after symlinks), not hidden and
// markdown. It returns the clean slash path. The page is then read through the session, which resolves it again
// with the workspace.
func (sv *server) pagePath(p string) (string, error) {
	if p == "" {
		return "", errors.New("The path is empty.")
	}
	if strings.ContainsRune(p, 0) || filepath.IsAbs(p) || strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) {
		return "", errOutside
	}
	clean := path.Clean(p)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return "", errOutside
	}
	if hiddenPath(clean) {
		return "", errHidden
	}
	if !isMarkdown(clean) {
		return "", errNotMD
	}
	real, err := filepath.EvalSymlinks(filepath.Join(sv.root, filepath.FromSlash(clean)))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", errNotFound
		}
		return "", errNotFound
	}
	rel, err := filepath.Rel(sv.root, real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", errOutside
	}
	rel = filepath.ToSlash(rel)
	if hiddenPath(rel) {
		return "", errHidden
	}
	if !isMarkdown(rel) {
		return "", errNotMD
	}
	return clean, nil
}

type pageRef struct {
	Path  string `json:"path"`
	Title string `json:"title"`
}

func (sv *server) listPages(a any) (string, any, error) {
	pat := a.(*listArgs).Glob
	if pat != "" {
		if _, err := globMatch(pat, "x"); err != nil {
			return "", nil, errors.New("The glob is not valid.")
		}
	}
	ft, err := sv.s.FileTree()
	if err != nil {
		return "", nil, err
	}
	var all []pageRef
	var walk func(ns []session.FileNode)
	walk = func(ns []session.FileNode) {
		for _, n := range ns {
			if n.Kind == "page" {
				all = append(all, pageRef{n.Path, n.Title})
			}
			walk(n.Children)
		}
	}
	walk(ft.Nodes)
	sort.Slice(all, func(i, j int) bool { return all[i].Path < all[j].Path })
	pages := []pageRef{}
	for _, p := range all {
		if pat != "" {
			if ok, _ := globMatch(pat, p.Path); !ok {
				continue
			}
		}
		if _, err := sv.pagePath(p.Path); err != nil { // a link out of the folder, a hidden target
			continue
		}
		pages = append(pages, p)
	}
	return listed(len(pages), func(n int) any {
		return map[string]any{"pages": pages[:n], "total": len(pages), "truncated": n < len(pages)}
	})
}

func (sv *server) readPage(a any) (string, any, error) {
	p, err := sv.pagePath(*a.(*readArgs).Path)
	if err != nil {
		return "", nil, err
	}
	src, err := sv.s.PageSource(p)
	if err != nil {
		return "", nil, errors.New("The page could not be read: " + err.Error())
	}
	return capText(src), nil, nil
}

type matchOut struct {
	Line int    `json:"line"`
	Col  int    `json:"col"`
	Text string `json:"text"`
}
type searchPageOut struct {
	Path    string     `json:"path"`
	Title   string     `json:"title"`
	Matches []matchOut `json:"matches"`
}

func (sv *server) search(a any) (string, any, error) {
	q := a.(*searchArgs)
	switch {
	case strings.TrimSpace(*q.Query) == "":
		return "", nil, errors.New("The query is empty.")
	case utf8.RuneCountInString(*q.Query) > search.MaxQuery:
		return "", nil, errors.New("The query is longer than 200 characters.")
	}
	res, err := sv.s.Search(sv.ctx, *q.Query, session.SearchOptions{Case: q.Case, Word: q.Word})
	if err != nil {
		return "", nil, errors.New("The search failed: " + err.Error())
	}
	pages := make([]searchPageOut, 0, len(res.Pages))
	for _, p := range res.Pages {
		o := searchPageOut{Path: p.Path, Title: p.Title, Matches: []matchOut{}}
		for _, m := range p.Matches {
			o.Matches = append(o.Matches, matchOut{m.Line, m.Col, strings.TrimSpace(m.Text)})
		}
		pages = append(pages, o)
	}
	return listed(len(pages), func(n int) any {
		total := 0
		for _, p := range pages[:n] {
			total += len(p.Matches)
		}
		return map[string]any{"pages": pages[:n], "total": total, "truncated": res.Truncated || n < len(pages), "skipped": res.Skipped}
	})
}

type problemOut struct {
	Page     string `json:"page"`
	Line     int    `json:"line"`
	Severity string `json:"severity"`
	Rule     string `json:"rule"`
	Message  string `json:"message"`
	Fix      string `json:"fix"`
}

func (sv *server) check(a any) (string, any, error) {
	only := ""
	if p := a.(*checkArgs).Path; p != "" {
		var err error
		if only, err = sv.pagePath(p); err != nil {
			return "", nil, err
		}
	}
	gp, _ := config.GlobalPath()
	rep, err := session.CheckFolder(session.SiteEnv{GlobalPath: gp, Version: Version}, session.CheckOptions{Dir: sv.root})
	if err != nil {
		return "", nil, errors.New("The check failed: " + err.Error())
	}
	probs := []problemOut{}
	for _, r := range rep.Results {
		if only != "" && r.Path != only {
			continue
		}
		for _, p := range r.Problems {
			probs = append(probs, problemOut{r.Path, p.Line, p.Severity, p.Rule, strings.Join(strings.Fields(p.Message), " "), p.Fix})
		}
	}
	sort.SliceStable(probs, func(i, j int) bool {
		if probs[i].Page != probs[j].Page {
			return probs[i].Page < probs[j].Page
		}
		return probs[i].Line < probs[j].Line
	})
	pages := rep.Pages
	if only != "" {
		pages = 1
	}
	return listed(len(probs), func(n int) any {
		return map[string]any{"pages": pages, "problems": probs[:n], "total": len(probs), "truncated": n < len(probs)}
	})
}

func (sv *server) glossary(a any) (string, any, error) {
	folder := strings.Trim(strings.ReplaceAll(a.(*glossaryArgs).Folder, `\`, "/"), "/")
	if folder != "" {
		if c := path.Clean(folder); strings.ContainsRune(folder, 0) || path.IsAbs(folder) || c == ".." || strings.HasPrefix(c, "../") {
			return "", nil, errOutside
		} else if hiddenPath(c) {
			return "", nil, errHidden
		}
	}
	gp, _ := config.GlobalPath()
	g, err := session.OpenGlossaryFiles(gp, sv.root)
	if err != nil {
		return "", nil, errors.New("The glossary could not be read.")
	}
	folders := []string{folder}
	if folder == "" {
		if folders, err = sv.s.GlossaryFolders(); err != nil {
			return "", nil, errors.New("The glossary could not be read.")
		}
	}
	terms := []session.TermEntry{}
	for _, f := range folders {
		ts, err := g.List(f)
		if err != nil {
			return "", nil, errors.New("The glossary could not be read: " + err.Error())
		}
		terms = append(terms, ts...)
	}
	return listed(len(terms), func(n int) any {
		return map[string]any{"terms": terms[:n], "total": len(terms), "truncated": n < len(terms)}
	})
}

// canon is a folder as a comparison key: absolute, with symlinks and dot segments gone.
func canon(p string) string {
	if p == "" || !filepath.IsAbs(p) {
		return ""
	}
	p = filepath.Clean(p)
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

func (sv *server) selection(any) (string, any, error) {
	none := func() (string, any, error) {
		return "Nothing is shared.", map[string]any{"shared": false}, nil
	}
	sh, ok := sv.shared()
	if !ok || sh.Text == "" || canon(sh.Root) == "" || canon(sh.Root) != canon(sv.root) {
		return none()
	}
	if age := now().Sub(sh.At); age >= ShareTTL || age < -5*time.Minute {
		return none()
	}
	out := map[string]any{"shared": true, "path": sh.Path, "title": sh.Title, "text": sh.Text, "at": sh.At.UTC().Format(time.RFC3339)}
	body, _ := fit(1, func(n int) any {
		if n == 0 { // too long as it is: the text is cut
			cut := min(len(sh.Text), MaxAnswer-2048)
			for cut > 0 && cut < len(sh.Text) && !utf8.RuneStart(sh.Text[cut]) {
				cut--
			}
			out["text"] = sh.Text[:cut] + cutNote
			out["truncated"] = true
		}
		return out
	})
	return string(body), json.RawMessage(body), nil
}

// globMatch matches a slash path against a pattern: * and ? inside a name, ** for any number of folders. A
// pattern with no slash matches the file name at any depth.
func globMatch(pattern, name string) (bool, error) {
	if !strings.Contains(pattern, "/") && pattern != "**" {
		return path.Match(pattern, path.Base(name))
	}
	return matchSegs(strings.Split(pattern, "/"), strings.Split(name, "/"))
}

func matchSegs(pat, name []string) (bool, error) {
	for len(pat) > 0 {
		if pat[0] == "**" {
			if len(pat) == 1 {
				return true, nil
			}
			for i := 0; i <= len(name); i++ {
				if ok, err := matchSegs(pat[1:], name[i:]); ok || err != nil {
					return ok, err
				}
			}
			return false, nil
		}
		if len(name) == 0 {
			_, err := path.Match(pat[0], "")
			return false, err
		}
		ok, err := path.Match(pat[0], name[0])
		if err != nil || !ok {
			return false, err
		}
		pat, name = pat[1:], name[1:]
	}
	return len(name) == 0, nil
}
