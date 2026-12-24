package config

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// SetCheck sets check.<id> in the text of a config file (config.yml or .zenmd.yml) and returns the new
// file ("" in, a new file out). Only the lines of the check: block change: comments, other keys, their
// order, line endings and a BOM stay. A file that already says so comes back as it is.
//
// The edit is checked by reading the result back. A file this cannot edit (invalid YAML, a top level that
// is not a mapping, check written as an alias or anchor, a mapping over several lines in flow style) is an
// error, and the caller writes nothing.
func SetCheck(src []byte, id string, on bool) ([]byte, error) {
	if !isCheck(id) {
		return nil, fmt.Errorf("%q is not a check", id)
	}
	return setSwitch(src, "check", id, on)
}

// SetImportKeepOriginal sets import.keep-original in the text of a config file, as SetCheck sets a check.
func SetImportKeepOriginal(src []byte, on bool) ([]byte, error) {
	return setSwitch(src, "import", "keep-original", on)
}

// setSwitch sets the boolean <section>.<id> and changes nothing else.
func setSwitch(src []byte, section, id string, on bool) ([]byte, error) {
	bom, text := "", string(src)
	if strings.HasPrefix(text, "\xEF\xBB\xBF") {
		bom, text = text[:3], text[3:]
	}
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return nil, errors.New("the settings file is not valid YAML; edit it by hand")
	}
	lines := splitLines(text)
	eol := "\n"
	for _, l := range lines {
		if l.end != "" {
			eol = l.end
			break
		}
	}
	value := strconv.FormatBool(on)
	appendLines := func(ls []fmLine, add ...fmLine) []fmLine {
		ls = append([]fmLine(nil), ls...)
		if n := len(ls); n > 0 && ls[n-1].end == "" {
			ls[n-1].end = eol
		}
		return append(ls, add...)
	}
	block := func(indent string) fmLine { return fmLine{indent + id + ": " + value, eol} }

	var out []fmLine
	switch {
	case len(doc.Content) == 0:
		out = appendLines(lines, fmLine{section + ":", eol}, block("  "))
	case doc.Content[0].Kind != yaml.MappingNode:
		return nil, errors.New("the settings file must be a mapping of settings; edit it by hand")
	default:
		var err error
		out, err = editCheck(lines, doc.Content[0], section, id, on, eol, block, appendLines)
		if err != nil {
			return nil, err
		}
		if out == nil {
			return src, nil
		}
	}
	result := bom + joinLines(out)
	if err := checkCheckEdit(text, result[len(bom):], section, id, on); err != nil {
		return nil, err
	}
	return []byte(result), nil
}

// editCheck returns the new lines, or nil when nothing changes.
func editCheck(lines []fmLine, top *yaml.Node, section, id string, on bool, eol string,
	block func(string) fmLine, appendLines func([]fmLine, ...fmLine) []fmLine) ([]fmLine, error) {

	var key, val *yaml.Node
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value == section {
			key, val = top.Content[i], top.Content[i+1]
		}
	}
	if key == nil {
		return appendLines(lines, fmLine{section + ":", eol}, block("  ")), nil
	}
	if val.Kind == yaml.AliasNode || val.Anchor != "" || key.Anchor != "" {
		return nil, errors.New(section + " in the settings file uses an alias; edit it by hand")
	}
	at := key.Line - 1
	if at < 0 || at >= len(lines) {
		return nil, errors.New("could not place " + section + " in the settings file; edit it by hand")
	}
	value := strconv.FormatBool(on)
	nl := func(l fmLine) string {
		if l.end == "" {
			return eol
		}
		return l.end
	}

	switch {
	case val.Kind == yaml.ScalarNode && val.Tag == "!!null":
		out := append([]fmLine(nil), lines...)
		out[at] = fmLine{section + ":", nl(lines[at])}
		return splice(out, at+1, at+1, []fmLine{block("  ")}), nil

	case val.Kind == yaml.MappingNode && val.Style&yaml.FlowStyle != 0:
		l := lines[at].text
		if strings.Count(l, "{") != strings.Count(l, "}") {
			return nil, errors.New(section + " in the settings file spans several lines; edit it by hand")
		}
		var kept []*yaml.Node
		found := false
		for i := 0; i+1 < len(val.Content); i += 2 {
			k, v := val.Content[i], val.Content[i+1]
			if k.Value == id {
				found = true
				if b, ok := boolOf(v); ok && b == on {
					return nil, nil
				}
				v = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: value}
			}
			kept = append(kept, k, v)
		}
		if !found {
			kept = append([]*yaml.Node{{Kind: yaml.ScalarNode, Tag: "!!str", Value: id}, {Kind: yaml.ScalarNode, Tag: "!!bool", Value: value}}, kept...)
		}
		b, err := yaml.Marshal(&yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Style: yaml.FlowStyle, Content: kept})
		if err != nil {
			return nil, err
		}
		out := append([]fmLine(nil), lines...)
		out[at] = fmLine{section + ": " + string(bytes.TrimSpace(b)), nl(lines[at])}
		return out, nil

	case val.Kind == yaml.MappingNode:
		indent := "  "
		if len(val.Content) > 0 {
			indent = strings.Repeat(" ", val.Content[0].Column-1)
		}
		for i := 0; i+1 < len(val.Content); i += 2 {
			k, v := val.Content[i], val.Content[i+1]
			if k.Value != id {
				continue
			}
			if v.Kind != yaml.ScalarNode || v.Anchor != "" {
				return nil, errors.New(section + "." + id + " in the settings file is not a simple value; edit it by hand")
			}
			if b, ok := boolOf(v); ok && b == on {
				return nil, nil
			}
			d := k.Line - 1
			if d < 0 || d >= len(lines) || v.Line != k.Line {
				return nil, errors.New("could not place " + section + "." + id + " in the settings file; edit it by hand")
			}
			_, rest, _ := strings.Cut(lines[d].text, ":")
			_, comment := splitComment(rest)
			out := append([]fmLine(nil), lines...)
			out[d] = fmLine{indent + id + ": " + value + comment, lines[d].end}
			return out, nil
		}
		return splice(append([]fmLine(nil), lines...), at+1, at+1, []fmLine{block(indent)}), nil
	}
	return nil, errors.New(section + " in the settings file must be a mapping; edit it by hand")
}

func boolOf(n *yaml.Node) (bool, bool) {
	var b bool
	if n.Kind != yaml.ScalarNode || n.Tag != "!!bool" || n.Decode(&b) != nil {
		return false, false
	}
	return b, true
}

// checkCheckEdit decodes both texts and requires the only difference to be <section>.<id>.
func checkCheckEdit(before, after, section, id string, on bool) error {
	b, err := decodeMap([]byte(before))
	if err != nil {
		return errors.New("the settings file is not valid YAML; edit it by hand")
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
	m, _ := b[section].(map[string]any)
	if m == nil {
		m = map[string]any{}
	}
	m[id] = on
	b[section] = m
	if !reflect.DeepEqual(a, b) {
		return errors.New("the change to the settings file could not be made safely; edit it by hand")
	}
	return nil
}
