package spelling

// Vale keeps one affix class per flag, so a prefix class (PFX) and a suffix class (SFX) that share a flag overwrite
// each other, and words Hunspell accepts are marked. In the installed copy the prefix class gets a flag of its own,
// and everything that carried the old flag carries the new one too: the words of the .dic, the flag aliases (AF) and
// the continuation flags of affix rules. The files are edited byte by byte, in their own encoding.

import (
	"bytes"
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// flagType is the FLAG directive: how a run of flags is read.
type flagType struct {
	kind string // "", "UTF-8", "long" or "num"; "" is one byte a flag, as Hunspell and Vale read it, also in UTF-8 files
	utf8 bool   // the .aff is UTF-8: a new flag must not be half a character
}

func (t flagType) split(s string) []string {
	var out []string
	switch {
	case t.kind == "num":
		for _, f := range strings.Split(s, ",") {
			if f != "" {
				out = append(out, f)
			}
		}
	case t.kind == "long":
		for len(s) > 1 {
			out, s = append(out, s[:2]), s[2:]
		}
	case t.kind == "UTF-8":
		for len(s) > 0 {
			_, n := utf8.DecodeRuneInString(s)
			out, s = append(out, s[:n]), s[n:]
		}
	default:
		for i := range len(s) {
			out = append(out, s[i:i+1])
		}
	}
	return out
}

// class is the flag a class header or rule names: the first one, so the first byte of a longer name.
func (t flagType) class(s string) string {
	if f := t.split(s); len(f) > 0 {
		return f[0]
	}
	return s
}

// add is the run of flags s with the flags more after it.
func (t flagType) add(s string, more []string) string {
	if t.kind == "num" {
		return strings.Join(append([]string{s}, more...), ",")
	}
	return s + strings.Join(more, "")
}

// unused returns a flag that is not used, and marks it used.
func (t flagType) unused(used map[string]bool) (string, error) {
	pick := func(f string) bool {
		if used[f] {
			return false
		}
		used[f] = true
		return true
	}
	const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	switch t.kind {
	case "num":
		for n := 65000; n > 0; n-- {
			if f := strconv.Itoa(n); pick(f) {
				return f, nil
			}
		}
	case "long":
		for i := range len(letters) {
			for j := range len(letters) {
				if f := letters[i:i+1] + letters[j:j+1]; pick(f) {
					return f, nil
				}
			}
		}
	default:
		for i := range len(letters) {
			if f := letters[i : i+1]; pick(f) {
				return f, nil
			}
		}
		for _, f := range "!$%&+-.:;<=>@^_`|~'[]{}" {
			if pick(string(f)) {
				return string(f), nil
			}
		}
		if t.kind == "UTF-8" {
			for r := rune(0x100); r < 0x2000; r++ {
				if pick(string(r)) {
					return string(r), nil
				}
			}
		} else if !t.utf8 {
			for b := 0xA1; b <= 0xFF; b++ {
				if f := string([]byte{byte(b)}); pick(f) {
					return f, nil
				}
			}
		}
	}
	return "", errors.New("it uses every flag, so its prefix and suffix classes cannot be separated")
}

// span is where a field of a line is.
type span struct{ from, to int }

func fieldsOf(line []byte) []span {
	var out []span
	for i := 0; i < len(line); {
		if c := line[i]; c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			i++
			continue
		}
		j := i
		for j < len(line) && line[j] != ' ' && line[j] != '\t' && line[j] != '\r' && line[j] != '\n' {
			j++
		}
		out = append(out, span{i, j})
		i = j
	}
	return out
}

func text(line []byte, s span) string { return string(line[s.from:s.to]) }

func replace(line []byte, s span, with string) []byte {
	return slices.Concat(line[:s.from], []byte(with), line[s.to:])
}

// slashAt is the index of the first / that is not written \/ and does not start the word; -1 when there is none.
func slashAt(b []byte) int {
	for i := 1; i < len(b); i++ {
		if b[i] == '/' && b[i-1] != '\\' {
			return i
		}
	}
	return -1
}

// dicFlags is where the flags of a .dic entry are.
func dicFlags(line []byte) (span, bool) {
	line = bytes.TrimRight(line, "\r\n")
	if len(line) == 0 || line[0] == '\t' {
		return span{}, false
	}
	// The word ends where the morphological fields start: a tab, or a space before a tag such as po:
	end := len(line)
	for i := range line {
		if line[i] == '\t' || (line[i] == ' ' && i+3 < len(line) && line[i+3] == ':') {
			end = i
			break
		}
	}
	at := slashAt(line[:end])
	if at < 0 {
		return span{}, false
	}
	s := span{at + 1, at + 1}
	for s.to < end && line[s.to] != ' ' {
		s.to++
	}
	return s, s.to > s.from
}

// ruleFlags is where the continuation flags of an affix rule's add field are.
func ruleFlags(line []byte, field span) (span, bool) {
	at := slashAt(line[field.from:field.to])
	if at < 0 && field.to > field.from && line[field.from] == '/' {
		at = 0
	}
	if at < 0 {
		return span{}, false
	}
	return span{field.from + at + 1, field.to}, true
}

// flagDirectives name flags that are not affix classes: they are used, and are not picked.
var flagDirectives = map[string]bool{
	"CIRCUMFIX": true, "COMPOUNDBEGIN": true, "COMPOUNDEND": true, "COMPOUNDFLAG": true, "COMPOUNDFORBIDFLAG": true,
	"COMPOUNDMIDDLE": true, "COMPOUNDPERMITFLAG": true, "COMPOUNDROOT": true, "FORBIDDENWORD": true, "FORCEUCASE": true,
	"KEEPCASE": true, "LEMMA_PRESENT": true, "NEEDAFFIX": true, "NOSUGGEST": true, "ONLYINCOMPOUND": true,
	"ONLYUPCASE": true, "PSEUDOROOT": true, "SUBSTANDARD": true, "SYLLABLENUM": true, "WARN": true,
}

type affixLine struct {
	n      int // index of the line
	fields []span
	header bool
}

// separateFlags returns the pair with no flag on both a prefix and a suffix class. A pair without one comes back as it
// is.
func separateFlags(aff, dic []byte) ([]byte, []byte, error) {
	affLines := bytes.SplitAfter(aff, []byte("\n"))
	t := flagType{utf8: setOf(aff) == "UTF8"}
	var rules, aliases []affixLine
	var directives [][2]string // name, value
	for n, line := range affLines {
		from := 0
		if n == 0 && bytes.HasPrefix(line, bom) {
			from = len(bom)
		}
		fs := fieldsOf(line[from:])
		for i := range fs {
			fs[i].from, fs[i].to = fs[i].from+from, fs[i].to+from
		}
		if len(fs) < 2 {
			continue
		}
		switch key := text(line, fs[0]); key {
		case "FLAG":
			t.kind = text(line, fs[1])
			if t.kind != "long" && t.kind != "num" && t.kind != "UTF-8" {
				t.kind = ""
			}
		case "PFX", "SFX":
			rules = append(rules, affixLine{n: n, fields: fs})
		case "AF":
			aliases = append(aliases, affixLine{n: n, fields: fs})
		default:
			if flagDirectives[key] || key == "COMPOUNDRULE" {
				directives = append(directives, [2]string{key, text(line, fs[1])})
			}
		}
	}
	if len(aliases) > 0 {
		aliases = aliases[1:] // the first AF line is the count
	}

	// A class is a header line (flag, Y or N, count) and then its count of rules.
	prefix, suffix, used := map[string]bool{}, map[string]bool{}, map[string]bool{}
	left := map[string]int{}
	for i, r := range rules {
		line := affLines[r.n]
		kind, flag := text(line, r.fields[0]), t.class(text(line, r.fields[1]))
		used[flag] = true
		if kind == "PFX" {
			prefix[flag] = true
		} else {
			suffix[flag] = true
		}
		if left[kind+" "+flag] == 0 && len(r.fields) >= 4 {
			if n, err := strconv.Atoi(text(line, r.fields[3])); err == nil {
				if y := text(line, r.fields[2]); y == "Y" || y == "N" {
					left[kind+" "+flag], rules[i].header = n, true
					continue
				}
			}
		}
		left[kind+" "+flag]--
	}
	var shared []string
	for f := range prefix {
		if suffix[f] {
			shared = append(shared, f)
		}
	}
	if len(shared) == 0 {
		return aff, dic, nil
	}
	slices.Sort(shared)

	mark := func(run string) {
		for _, f := range t.split(run) {
			used[f] = true
		}
	}
	for _, d := range directives {
		v := d[1]
		switch {
		case d[0] != "COMPOUNDRULE":
			mark(v)
		case t.kind == "long" || t.kind == "num": // (aa)(bb)*
			for _, f := range strings.FieldsFunc(v, func(r rune) bool { return strings.ContainsRune("()*?", r) }) {
				mark(f)
			}
		default:
			mark(strings.NewReplacer("(", "", ")", "", "*", "", "?", "").Replace(v))
		}
	}
	aliased := len(aliases) > 0
	for _, a := range aliases {
		mark(text(affLines[a.n], a.fields[1]))
	}
	for _, r := range rules {
		if r.header || aliased || len(r.fields) < 4 {
			continue
		}
		if s, ok := ruleFlags(affLines[r.n], r.fields[3]); ok {
			mark(text(affLines[r.n], s))
		}
	}
	dicLines := bytes.SplitAfter(dic, []byte("\n"))
	if !aliased {
		for _, line := range dicLines[min(1, len(dicLines)):] {
			if s, ok := dicFlags(line); ok {
				mark(text(line, s))
			}
		}
	}

	renamed := map[string]string{}
	for _, f := range shared {
		n, err := t.unused(used)
		if err != nil {
			return nil, nil, err
		}
		renamed[f] = n
	}
	// carry adds to the run at s the new flags of the shared flags it has.
	carry := func(line []byte, s span) []byte {
		var more []string
		run := text(line, s)
		have := t.split(run)
		for _, f := range shared {
			if slices.Contains(have, f) {
				more = append(more, renamed[f])
			}
		}
		if more == nil {
			return line
		}
		return replace(line, s, t.add(run, more))
	}
	// Each line is edited from its end, so that the earlier places stay right.
	for _, r := range rules {
		line := affLines[r.n]
		if !r.header && !aliased && len(r.fields) >= 4 {
			if s, ok := ruleFlags(line, r.fields[3]); ok {
				line = carry(line, s)
			}
		}
		if text(line, r.fields[0]) == "PFX" {
			if n, ok := renamed[t.class(text(line, r.fields[1]))]; ok {
				line = replace(line, r.fields[1], n)
			}
		}
		affLines[r.n] = line
	}
	for _, a := range aliases {
		affLines[a.n] = carry(affLines[a.n], a.fields[1])
	}
	if !aliased {
		for i := 1; i < len(dicLines); i++ {
			if s, ok := dicFlags(dicLines[i]); ok {
				dicLines[i] = carry(dicLines[i], s)
			}
		}
	}
	return bytes.Join(affLines, nil), bytes.Join(dicLines, nil), nil
}
