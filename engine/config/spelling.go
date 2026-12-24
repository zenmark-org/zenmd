package config

// spelling.languages is which languages pages are spell checked in: in config.yml for every folder, in a folder's
// .zenmd.yml instead of that list, and a page's `lang:` frontmatter instead of both (engine/spelling-languages). This
// file reads the key and edits it in the text of a settings file.

import (
	"bytes"
	"errors"
	"reflect"
	"slices"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/zenmark-org/zenmd/engine/spelling"
)

const maxLanguages = 100

// SpellingLanguages is the languages to check a page with this frontmatter in: the page's lang, else the folder's
// spelling.languages, else the global one, else English. Empty means spelling is off, whatever the page says. The
// installed word lists, which count on every page, are not added to a page's lang here: the caller knows which they
// are.
func (c *Config) SpellingLanguages(frontmatter map[string]any) []string {
	var set []string
	if c != nil {
		set = c.spelling
	}
	if set == nil {
		set = []string{spelling.English}
	}
	if len(set) == 0 {
		return []string{}
	}
	if id := PageLanguage(frontmatter); id != "" {
		return []string{id}
	}
	return slices.Clone(set)
}

// PageLanguage is the language of the lang: key (ro for ro-RO), or "".
func PageLanguage(frontmatter map[string]any) string {
	s, _ := frontmatter["lang"].(string)
	id, _, _ := strings.Cut(strings.ReplaceAll(strings.ToLower(strings.TrimSpace(s)), "_", "-"), "-")
	if !spelling.ValidID(id) {
		return ""
	}
	return id
}

// languagesOf reads a list of ids; ok is false when it is not one.
func languagesOf(v any) (ids []string, ok bool) {
	list, ok := v.([]any)
	if !ok || len(list) > maxLanguages {
		return nil, false
	}
	ids = []string{}
	for _, item := range list {
		s, isStr := item.(string)
		id := spelling.NormalizeID(s)
		if !isStr || !spelling.ValidID(id) {
			return nil, false
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids, true
}

// parseSpelling reads the spelling: key of a config file. A later file's list replaces an earlier one's.
func (c *Config) parseSpelling(v any, warn func(string, ...any)) {
	if v == nil {
		return
	}
	m, ok := v.(map[string]any)
	if !ok {
		warn("spelling must be a mapping (languages: [en])")
		return
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if k != "languages" {
			warn("unknown key spelling.%s", k)
			continue
		}
		if m[k] == nil {
			continue
		}
		if ids, ok := languagesOf(m[k]); ok {
			c.spelling = ids
		} else {
			warn("spelling.languages must be a list of language ids such as [en, ro]; the key is ignored")
		}
	}
}

// SpellingLanguagesIn reads spelling.languages of one settings file's text; ok is false when it does not set it.
func SpellingLanguagesIn(src []byte) (ids []string, ok bool) {
	doc, err := decodeMap(bytes.TrimPrefix(src, []byte("\xEF\xBB\xBF")))
	if err != nil {
		return nil, false
	}
	m, _ := doc["spelling"].(map[string]any)
	return languagesOf(m["languages"])
}

// SetSpellingLanguages sets spelling.languages in the text of a settings file and returns the new file ("" in, a new
// file out); nil ids take the key out. Only its lines change, as with SetCheck and AddWords, and a file this cannot
// edit is an error.
func SetSpellingLanguages(src []byte, ids []string) ([]byte, error) {
	bom, text := "", string(src)
	if strings.HasPrefix(text, "\xEF\xBB\xBF") {
		bom, text = text[:3], text[3:]
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return nil, errNotYAML
	}
	var top *yaml.Node
	if len(doc.Content) > 0 {
		if top = doc.Content[0]; isNullNode(top) {
			top = nil
		} else if top.Kind != yaml.MappingNode {
			return nil, errNotMapping
		}
	}
	lines := splitLines(text)
	eol := "\n"
	for _, l := range lines {
		if l.end != "" {
			eol = l.end
			break
		}
	}
	out, err := editLanguages(lines, top, ids, eol)
	if err != nil {
		return nil, err
	}
	if out == nil {
		return src, nil
	}
	result := joinLines(out)
	if err := checkLanguagesEdit(text, result, ids); err != nil {
		return nil, err
	}
	return []byte(bom + result), nil
}

var errSpellingByHand = errors.New("could not change spelling.languages in the settings file; edit it by hand")

func mapEntry(m *yaml.Node, name string) (key, val *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == name {
			return m.Content[i], m.Content[i+1]
		}
	}
	return nil, nil
}

func flowList(ids []string) string {
	q := make([]string, len(ids))
	for i, id := range ids {
		q[i] = quoteWord(id)
	}
	return "[" + strings.Join(q, ", ") + "]"
}

// editLanguages returns the new lines, or nil when nothing changes.
func editLanguages(lines []fmLine, top *yaml.Node, ids []string, eol string) ([]fmLine, error) {
	lines = slices.Clone(lines)
	appendBlock := func() []fmLine {
		if ids == nil {
			return nil
		}
		if n := len(lines); n > 0 && lines[n-1].end == "" {
			lines[n-1].end = eol
		}
		return append(lines, fmLine{"spelling:", eol}, fmLine{"  languages: " + flowList(ids), eol})
	}
	if top == nil {
		return appendBlock(), nil
	}
	key, val := mapEntry(top, "spelling")
	if key == nil {
		return appendBlock(), nil
	}
	at := key.Line - 1
	if val.Kind == yaml.AliasNode || val.Anchor != "" || key.Anchor != "" || at < 0 || at >= len(lines) || key.Column != 1 {
		return nil, errSpellingByHand
	}
	nl := func(i int) {
		if lines[i].end == "" {
			lines[i].end = eol
		}
	}
	if isNullNode(val) {
		if ids == nil {
			return nil, nil
		}
		_, rest, _ := strings.Cut(lines[at].text, ":")
		_, comment := splitComment(rest)
		lines[at].text = "spelling:" + comment
		nl(at)
		return splice(lines, at+1, at+1, []fmLine{{"  languages: " + flowList(ids), eol}}), nil
	}
	if val.Kind != yaml.MappingNode {
		return nil, errSpellingByHand
	}
	lkey, list := mapEntry(val, "languages")
	if lkey != nil {
		if old, ok := languagesOf(nodeValue(list)); ok && ids != nil && slices.Equal(old, ids) {
			return nil, nil
		}
		if list.Kind == yaml.AliasNode || list.Anchor != "" {
			return nil, errSpellingByHand
		}
	} else if ids == nil {
		return nil, nil
	}

	if val.Style&yaml.FlowStyle != 0 { // spelling: {languages: [en]}
		l := lines[at].text
		open := strings.Index(l, "{")
		closeAt := strings.LastIndex(l, "}")
		if open < 0 || closeAt < open || val.Line != key.Line {
			return nil, errSpellingByHand
		}
		var parts []string
		for i := 0; i+1 < len(val.Content); i += 2 {
			if val.Content[i].Value != "languages" {
				return nil, errSpellingByHand
			}
		}
		if ids != nil {
			parts = []string{"languages: " + flowList(ids)}
		}
		lines[at].text = l[:open] + "{" + strings.Join(parts, ", ") + "}" + l[closeAt+1:]
		return lines, nil
	}

	if lkey == nil { // the mapping has other keys only
		indent := strings.Repeat(" ", val.Content[0].Column-1)
		nl(at)
		return splice(lines, at+1, at+1, []fmLine{{indent + "languages: " + flowList(ids), eol}}), nil
	}
	la := lkey.Line - 1
	if la <= at || la >= len(lines) {
		return nil, errSpellingByHand
	}
	indent := indentOf(lines[la].text)
	end := la + 1 // the line after the value
	block := list.Kind == yaml.SequenceNode && list.Style&yaml.FlowStyle == 0
	switch {
	case block:
		lineOf := map[string]fmLine{}
		for i, it := range list.Content {
			if it.Line-1 != la+1+i { // comments or blank lines inside would be lost
				return nil, errSpellingByHand
			}
			lineOf[spelling.NormalizeID(it.Value)] = lines[it.Line-1]
		}
		end = la + 1 + len(list.Content)
		if ids != nil && len(ids) > 0 {
			dash := indentOf(lines[la+1].text)
			var items []fmLine
			for _, id := range ids {
				l, ok := lineOf[id]
				if !ok {
					l = fmLine{dash + "- " + quoteWord(id), eol}
				}
				l.end = eol
				items = append(items, l)
			}
			items[len(items)-1].end = lines[end-1].end
			return splice(lines, la+1, end, items), nil
		}
	case list.Kind == yaml.SequenceNode:
		l := lines[la].text
		open := strings.Index(l, "[")
		if open < 0 || list.Line != lkey.Line {
			return nil, errSpellingByHand
		}
		closeAt := flowEnd(l, open)
		if closeAt < 0 {
			return nil, errSpellingByHand
		}
		if ids != nil {
			lines[la].text = l[:open] + flowList(ids) + l[closeAt+1:]
			return lines, nil
		}
	case list.Line != lkey.Line && !isNullNode(list):
		return nil, errSpellingByHand
	}
	if ids != nil {
		lines[la].text = indent + "languages: " + flowList(ids)
		return splice(lines, la+1, end, nil), nil
	}
	if len(val.Content) == 2 { // nothing else under spelling:
		la = at
	}
	return splice(lines, la, end, nil), nil
}

func nodeValue(n *yaml.Node) any {
	var v any
	if n.Decode(&v) != nil {
		return nil
	}
	return v
}

// checkLanguagesEdit decodes both texts and requires the only difference to be spelling.languages.
func checkLanguagesEdit(before, after string, ids []string) error {
	b, err := decodeMap([]byte(before))
	if err != nil {
		return errNotYAML
	}
	a, err := decodeMap([]byte(after))
	if err != nil {
		return errSpellingByHand
	}
	if b == nil {
		b = map[string]any{}
	}
	if a == nil {
		a = map[string]any{}
	}
	m, _ := b["spelling"].(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	if ids == nil {
		delete(m, "languages")
	} else {
		list := make([]any, len(ids))
		for i, id := range ids {
			list[i] = id
		}
		m["languages"] = list
	}
	b["spelling"] = m
	// A spelling: key with nothing left under it is as good as none.
	for _, doc := range []map[string]any{a, b} {
		if m, _ := doc["spelling"].(map[string]any); len(m) == 0 {
			delete(doc, "spelling")
		}
	}
	if !reflect.DeepEqual(a, b) {
		return errSpellingByHand
	}
	return nil
}
