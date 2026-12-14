package config

import (
	"errors"
	"reflect"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"
)

// The dictionary is the words that spelling alerts leave alone: `dictionary:` is a list of words in config.yml (every
// folder) and in a folder's .zenmd.yml. The two lists are joined (Config.Dictionary). This file reads the key, matches
// words against it and edits it in the text of a settings file.

const (
	maxWordLen    = 100   // runes
	maxDictionary = 50000 // words in one list
)

// validWord reports whether w can be a word of the dictionary: some text with no white space or control characters.
func validWord(w string) bool {
	if w == "" || !utf8.ValidString(w) || utf8.RuneCountInString(w) > maxWordLen {
		return false
	}
	for _, r := range w {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// parseDictionary reads the value of a `dictionary:` key: a list of words. Anything else warns and gives no words.
func parseDictionary(v any, warn func(string, ...any)) []string {
	if v == nil {
		return nil
	}
	list, ok := v.([]any)
	if !ok || len(list) > maxDictionary {
		warn("dictionary must be a list of words; the key is ignored")
		return nil
	}
	words := make([]string, 0, len(list))
	for _, item := range list {
		w, ok := item.(string)
		if !ok || !validWord(w) {
			warn("dictionary must be a list of words (each one text with no spaces); the key is ignored")
			return nil
		}
		words = append(words, w)
	}
	return words
}

func sortWords(words []string) {
	sort.SliceStable(words, func(i, j int) bool {
		a, b := strings.ToLower(words[i]), strings.ToLower(words[j])
		if a != b {
			return a < b
		}
		return words[i] < words[j]
	})
}

// SortedWords is words with each one once, in the order the dictionary is kept: by letters without regard to case, then
// capitals first.
func SortedWords(words []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, w := range words {
		if !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	sortWords(out)
	return out
}

// Dictionary is the words of both settings files, each once, sorted.
func (c *Config) Dictionary() []string {
	if c == nil {
		return nil
	}
	return SortedWords(c.dictionary)
}

// InDictionary reports whether a spelling alert on word is covered by the dictionary: a word in lower case also covers
// its capitalised form ("widget" covers "Widget"); a word with a capital covers that spelling only. Letters are
// compared after normalisation (é as one character or as e and an accent), and ’ is '.
func (c *Config) InDictionary(word string) bool {
	if c == nil || len(c.dictionary) == 0 {
		return false
	}
	set := c.dictSet
	if set == nil {
		set = dictionarySet(c.dictionary)
	}
	_, ok := set[normalizeWord(word)]
	return ok
}

func dictionarySet(words []string) map[string]struct{} {
	set := make(map[string]struct{}, len(words)*2)
	for _, w := range words {
		n := normalizeWord(w)
		set[n] = struct{}{}
		if n == strings.ToLower(n) {
			if r, size := utf8.DecodeRuneInString(n); size > 0 {
				set[string(unicode.ToUpper(r))+n[size:]] = struct{}{}
			}
		}
	}
	return set
}

// marks maps a combining mark to the letters it composes, as pairs of a letter and the letter with the mark. There is
// no unicode/norm in the standard library: this covers the Latin letters, which is what a spelling dictionary holds.
var marks = map[rune]string{
	0x300: "aàeèiìoòuù",
	0x301: "aáeéiíoóuúyýcćnńsśzźlĺrŕ",
	0x302: "aâeêiîoôuûcĉgĝhĥjĵsŝwŵyŷ",
	0x303: "aãnñoõiĩuũ",
	0x304: "aāeēiīoōuū",
	0x306: "aăeĕgğiĭoŏuŭ",
	0x307: "cċeėgġzż",
	0x308: "aäeëiïoöuüyÿ",
	0x30A: "aåuů",
	0x30B: "oőuű",
	0x30C: "cčdďeěnňrřsštťzžaǎiǐoǒuǔ",
	0x327: "cçsştţgģkķlļnņrŗ",
	0x328: "aąeęiįuų",
}

var compose = func() map[[2]rune]rune {
	m := map[[2]rune]rune{}
	for mark, pairs := range marks {
		r := []rune(pairs)
		for i := 0; i+1 < len(r); i += 2 {
			m[[2]rune{r[i], mark}] = r[i+1]
			m[[2]rune{unicode.ToUpper(r[i]), mark}] = unicode.ToUpper(r[i+1])
		}
	}
	return m
}()

// normalizeWord composes a letter and its combining mark into one character and writes ’ as '.
func normalizeWord(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r == '’' || r == '‘' {
			r = '\''
		}
		if r >= 0x300 && r <= 0x36F && len(out) > 0 {
			if c, ok := compose[[2]rune{out[len(out)-1], r}]; ok {
				out[len(out)-1] = c
				continue
			}
		}
		out = append(out, r)
	}
	return string(out)
}

// SameWord reports whether two words are the same word of the dictionary: the comparison RemoveWords makes (white space
// around them does not count, nor does ’ against ').
func SameWord(a, b string) bool {
	return normalizeWord(strings.TrimSpace(a)) == normalizeWord(strings.TrimSpace(b))
}

// DictionaryWords reads the dictionary: key of one settings file's text. A file with no such key has no words.
func DictionaryWords(src []byte) ([]string, error) {
	text := strings.TrimPrefix(string(src), "\xEF\xBB\xBF")
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return nil, errNotYAML
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}
	if doc.Content[0].Kind != yaml.MappingNode {
		return nil, errNotMapping
	}
	_, val := dictionaryKey(doc.Content[0])
	if val == nil {
		return nil, nil
	}
	return wordsOfNode(val)
}

var (
	errNotYAML    = errors.New("the settings file is not valid YAML; edit it by hand")
	errNotMapping = errors.New("the settings file must be a mapping of settings; edit it by hand")
	errNotList    = errors.New("dictionary in the settings file must be a list of words; edit it by hand")
)

func dictionaryKey(top *yaml.Node) (key, val *yaml.Node) {
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value == "dictionary" {
			return top.Content[i], top.Content[i+1]
		}
	}
	return nil, nil
}

func isNullNode(n *yaml.Node) bool { return n.Kind == yaml.ScalarNode && n.Tag == "!!null" }

func wordsOfNode(val *yaml.Node) ([]string, error) {
	if val.Kind == yaml.AliasNode || val.Anchor != "" {
		return nil, errors.New("dictionary in the settings file uses an alias; edit it by hand")
	}
	if isNullNode(val) {
		return nil, nil
	}
	if val.Kind != yaml.SequenceNode {
		return nil, errNotList
	}
	words := make([]string, 0, len(val.Content))
	for _, it := range val.Content {
		if it.Kind != yaml.ScalarNode || it.Tag != "!!str" || it.Anchor != "" || !validWord(it.Value) {
			return nil, errNotList
		}
		words = append(words, it.Value)
	}
	return words, nil
}

// AddWords adds words to the dictionary: key in the text of a settings file (config.yml or .zenmd.yml) and returns the
// new file ("" in, a new file out). Only the lines of the dictionary: key change: comments, the other keys, their
// order, line endings and a BOM stay. The words are kept sorted, one word is there once, and words YAML would read as
// something else (no, null, 1.0) are quoted. A file that already has the words comes back as it is.
//
// The edit is checked by reading the result back. A file this cannot edit (invalid YAML, a top level that is not a
// mapping, dictionary that is not a list of words or has comments inside it, an alias, a flow list over several lines)
// is an error and the caller writes nothing.
func AddWords(src []byte, words []string) ([]byte, error) { return editWords(src, words, true) }

// RemoveWords takes words out of the dictionary: key; the key goes when the last word does. A file without them comes
// back as it is. The same checks as AddWords.
func RemoveWords(src []byte, words []string) ([]byte, error) { return editWords(src, words, false) }

func editWords(src []byte, words []string, add bool) ([]byte, error) {
	var want []string
	for _, w := range words {
		w = strings.TrimSpace(w)
		if !validWord(w) {
			if !add {
				continue // nothing like it is in the dictionary
			}
			return nil, errors.New("a word of the dictionary is one piece of text with no spaces")
		}
		want = append(want, w)
	}
	if len(want) == 0 {
		return src, nil
	}
	bom, text := "", string(src)
	if strings.HasPrefix(text, "\xEF\xBB\xBF") {
		bom, text = text[:3], text[3:]
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return nil, errNotYAML
	}
	lines := splitLines(text)
	eol := "\n"
	for _, l := range lines {
		if l.end != "" {
			eol = l.end
			break
		}
	}
	newBlock := func(indent string, list []string) []fmLine {
		out := make([]fmLine, 0, len(list))
		for _, w := range list {
			out = append(out, fmLine{indent + "- " + quoteWord(w), eol})
		}
		return out
	}
	appendTo := func(ls []fmLine, add ...fmLine) []fmLine {
		ls = append([]fmLine(nil), ls...)
		if n := len(ls); n > 0 && ls[n-1].end == "" {
			ls[n-1].end = eol
		}
		return append(ls, add...)
	}

	var current []string
	var key, val *yaml.Node
	switch {
	case len(doc.Content) == 0:
	case doc.Content[0].Kind != yaml.MappingNode:
		return nil, errNotMapping
	default:
		key, val = dictionaryKey(doc.Content[0])
		if val != nil {
			var err error
			if current, err = wordsOfNode(val); err != nil {
				return nil, err
			}
		}
	}

	next := mergeWords(current, want, add)
	if next == nil { // nothing changes
		return src, nil
	}
	var out []fmLine
	switch {
	case val == nil:
		out = appendTo(lines, append([]fmLine{{"dictionary:", eol}}, newBlock("  ", next)...)...)
	default:
		var err error
		if out, err = rewriteKey(lines, key, val, next, eol, newBlock); err != nil {
			return nil, err
		}
	}
	result := bom + joinLines(out)
	if err := checkWordsEdit(text, result[len(bom):], next); err != nil {
		return nil, err
	}
	return []byte(result), nil
}

// mergeWords is the words after the change: nil when nothing changes, else a non-nil list (empty when the key goes).
func mergeWords(current, want []string, add bool) []string {
	has := func(list []string, w string) bool {
		n := normalizeWord(w)
		for _, x := range list {
			if normalizeWord(x) == n {
				return true
			}
		}
		return false
	}
	out := append([]string{}, current...)
	changed := false
	for _, w := range want {
		if add {
			if !has(out, w) {
				out = append(out, w)
				changed = true
			}
			continue
		}
		n := normalizeWord(w)
		kept := out[:0:0]
		for _, x := range out {
			if normalizeWord(x) == n {
				changed = true
				continue
			}
			kept = append(kept, x)
		}
		out = kept
	}
	if !changed {
		return nil
	}
	if add {
		sortWords(out)
	}
	return out
}

// quoteWord writes a word as a YAML scalar: plain when it reads back as the same text, else quoted.
func quoteWord(w string) string {
	b, err := yaml.Marshal(w)
	if err != nil {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(w) + `"`
	}
	return strings.TrimRight(string(b), "\r\n")
}

// rewriteKey writes the new list in place of the old value of the dictionary key.
func rewriteKey(lines []fmLine, key, val *yaml.Node, next []string, eol string, newBlock func(string, []string) []fmLine) ([]fmLine, error) {
	if key.Anchor != "" {
		return nil, errors.New("dictionary in the settings file uses an alias; edit it by hand")
	}
	at := key.Line - 1
	if at < 0 || at >= len(lines) {
		return nil, errors.New("could not place dictionary in the settings file; edit it by hand")
	}
	rest, ok := keyAt(lines[at].text, "dictionary")
	if !ok || indentOf(lines[at].text) != "" {
		return nil, errors.New("could not place dictionary in the settings file; edit it by hand")
	}
	cp := func() []fmLine { return append([]fmLine(nil), lines...) }
	endOf := func(l fmLine) string {
		if l.end == "" {
			return eol
		}
		return l.end
	}

	switch {
	case isNullNode(val): // `dictionary:` with nothing, or ~ or null
		if len(next) == 0 {
			return cp(), nil
		}
		_, comment := splitComment(rest)
		if strings.TrimSpace(rest) != "" && !strings.HasPrefix(strings.TrimSpace(rest), "#") && !isNullWord(strings.TrimSpace(strings.TrimSuffix(rest, comment))) {
			return nil, errNotList
		}
		out := cp()
		out[at] = fmLine{"dictionary:" + comment, lines[at].end}
		items := newBlock("  ", next)
		if lines[at].end == "" {
			out[at].end = eol
			items[len(items)-1].end = ""
		}
		return splice(out, at+1, at+1, items), nil

	case val.Kind == yaml.SequenceNode && val.Style&yaml.FlowStyle != 0:
		l := lines[at].text
		open := strings.Index(l, "[")
		if open < 0 || strings.Count(l, "[") != strings.Count(l, "]") || val.Line != key.Line {
			return nil, errors.New("dictionary in the settings file spans several lines; edit it by hand")
		}
		closeAt := flowEnd(l, open)
		if closeAt < 0 {
			return nil, errors.New("dictionary in the settings file spans several lines; edit it by hand")
		}
		if len(next) == 0 {
			return splice(cp(), at, at+1, nil), nil
		}
		quoted := make([]string, len(next))
		for i, w := range next {
			quoted[i] = quoteWord(w)
		}
		out := cp()
		out[at] = fmLine{l[:open] + "[" + strings.Join(quoted, ", ") + "]" + l[closeAt+1:], lines[at].end}
		return out, nil

	case val.Kind == yaml.SequenceNode:
		if len(val.Content) == 0 {
			return nil, errNotList
		}
		if strings.TrimSpace(rest) != "" && !strings.HasPrefix(strings.TrimSpace(rest), "#") {
			return nil, errNotList
		}
		first, last := val.Content[0], val.Content[len(val.Content)-1]
		lineOf := map[int]*yaml.Node{}
		for _, it := range val.Content {
			lineOf[it.Line-1] = it
		}
		end := last.Line // exclusive index of the line after the last item
		if end > len(lines) || first.Line-1 <= at {
			return nil, errors.New("could not place dictionary in the settings file; edit it by hand")
		}
		// Every line between the key and the last item is an item: a comment or a blank line inside would be lost.
		for i := at + 1; i < end; i++ {
			it := lineOf[i]
			if it == nil || !strings.HasPrefix(strings.TrimLeft(lines[i].text, " "), "-") {
				return nil, errors.New("dictionary in the settings file has comments or blank lines inside it; edit it by hand")
			}
		}
		// Items keep their own lines (and comments); a new word gets a line like the others.
		lineFor := map[string]fmLine{}
		for _, it := range val.Content {
			lineFor[normalizeWord(it.Value)] = lines[it.Line-1]
		}
		dash := indentOf(lines[first.Line-1].text)
		var items []fmLine
		for _, w := range next {
			if l, ok := lineFor[normalizeWord(w)]; ok {
				items = append(items, fmLine{l.text, eol})
			} else {
				items = append(items, fmLine{dash + "- " + quoteWord(w), eol})
			}
		}
		if len(items) > 0 {
			items[len(items)-1].end = lines[end-1].end // a file with no final line break keeps none
		}
		out := cp()
		if len(next) == 0 {
			// the key line and its items go; a comment after the key goes with it
			return splice(out, at, end, nil), nil
		}
		keyLine := lines[at]
		keyLine.end = endOf(keyLine)
		return splice(out, at, end, append([]fmLine{keyLine}, items...)), nil
	}
	return nil, errNotList
}

func isNullWord(s string) bool { return s == "~" || s == "null" || s == "Null" || s == "NULL" }

// flowEnd is the index of the ] that closes the [ at open, skipping quoted words; -1 when there is none.
func flowEnd(l string, open int) int {
	for i := open + 1; i < len(l); i++ {
		switch l[i] {
		case '"':
			for i++; i < len(l) && l[i] != '"'; i++ {
				if l[i] == '\\' {
					i++
				}
			}
		case '\'':
			for i++; i < len(l); i++ {
				if l[i] == '\'' {
					if i+1 < len(l) && l[i+1] == '\'' {
						i++
						continue
					}
					break
				}
			}
		case ']':
			return i
		}
	}
	return -1
}

// checkWordsEdit decodes both texts and requires the only difference to be dictionary.
func checkWordsEdit(before, after string, want []string) error {
	b, err := decodeMap([]byte(before))
	if err != nil {
		return errNotYAML
	}
	a, err := decodeMap([]byte(after))
	if err != nil {
		return errors.New("the change would make the settings file invalid; edit it by hand")
	}
	if b == nil {
		b = map[string]any{}
	}
	if a == nil {
		a = map[string]any{}
	}
	if len(want) == 0 {
		delete(b, "dictionary")
	} else {
		list := make([]any, len(want))
		for i, w := range want {
			list[i] = w
		}
		b["dictionary"] = list
	}
	if !reflect.DeepEqual(a, b) {
		return errors.New("the change to the settings file could not be made safely; edit it by hand")
	}
	return nil
}
