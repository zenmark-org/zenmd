package agents

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// The syntax guide of an Edit or Insert prompt (ui/selection-menu, phase 2f, behaviour 75): what the page's own plugins
// can add to it, as each plugin says it itself (its Manifest.Help, the text Settings › Plugins shows), so that any agent,
// a small local one included, writes Zenmark's blocks and not Mermaid or HTML.

// MaxGuide is the longest guide, in characters.
const MaxGuide = 12000

// GuideRule ends every guide.
const GuideRule = "To add a figure, a diagram, a callout, tabs, steps or another block, use these blocks as shown; " +
	"do not use Mermaid, HTML or another syntax unless the page already does."

// GuideSnippet is one example of a plugin: a title and the markdown to copy.
type GuideSnippet struct {
	Title    string `json:"title"`
	Markdown string `json:"markdown"`
}

// GuidePlugin is what the guide needs of a plugin that is switched on for the page.
type GuidePlugin struct {
	ID       string         `json:"id"`
	Blocks   []string       `json:"blocks"`
	Inlines  []string       `json:"inlines"`
	Summary  string         `json:"summary"`
	Snippets []GuideSnippet `json:"snippets"`
}

// Guide is the guide for ps: the plugins in the order of GuideOrder, then the rule. It is at most MaxGuide characters; a
// plugin that does not fit is listed by name only. No plugins give no guide ("").
func Guide(ps []GuidePlugin, instruction, target string) string {
	return GuideWithin(ps, instruction, target, true)
}

// guideMode is how much of each plugin the guide says: all, its summary only, or its name.
type guideMode int

const (
	guideSnippets guideMode = iota
	guideSummaries
	guideNames
)

// GuideWithin is Guide with or without the plugins' snippets (the prompt's limit cuts them, behaviour 78).
func GuideWithin(ps []GuidePlugin, instruction, target string, snippets bool) string {
	mode := guideSnippets
	if !snippets {
		mode = guideSummaries
	}
	return guideText(ps, instruction, target, mode)
}

func guideText(ps []GuidePlugin, instruction, target string, mode guideMode) string {
	body := guideBody(ps, instruction, target, mode)
	if body == "" {
		return ""
	}
	return body + "\n" + GuideRule + "\n"
}

// GuideBody is Guide without the rule: the part the prompt marks as data.
func GuideBody(ps []GuidePlugin, instruction, target string) string {
	return guideBody(ps, instruction, target, guideSnippets)
}

const guideHead = "Blocks this page can use:\n\n"

func guideBody(ps []GuidePlugin, instruction, target string, mode guideMode) string {
	if len(ps) == 0 {
		return ""
	}
	ordered := GuideOrder(ps, instruction, target)
	names := make([]string, len(ordered))
	fulls := make([]string, len(ordered))
	for i, p := range ordered {
		names[i] = guideName(p)
		fulls[i] = guideFull(p, mode == guideSnippets)
	}
	room := MaxGuide - utf8.RuneCountInString(guideHead) - utf8.RuneCountInString(GuideRule) - 2
	// What every plugin still to come needs, at least: its name.
	rest := 0
	for _, n := range names {
		rest += utf8.RuneCountInString(n)
	}
	var b strings.Builder
	used := 0
	for i := range ordered {
		rest -= utf8.RuneCountInString(names[i])
		entry := names[i]
		if full := fulls[i]; mode != guideNames && full != names[i] && used+utf8.RuneCountInString(full)+rest <= room {
			entry = full
		}
		b.WriteString(entry)
		used += utf8.RuneCountInString(entry)
	}
	out := guideHead + b.String()
	if utf8.RuneCountInString(out) > room+utf8.RuneCountInString(guideHead) {
		out = string([]rune(out)[:room+utf8.RuneCountInString(guideHead)])
	}
	return strings.TrimRight(out, "\n") + "\n"
}

func guideName(p GuidePlugin) string {
	line := "- " + p.ID
	if len(p.Blocks) > 0 {
		line += ": blocks " + strings.Join(p.Blocks, ", ")
	}
	if len(p.Inlines) > 0 {
		line += "; inlines " + strings.Join(p.Inlines, ", ")
	}
	return line + "\n"
}

func guideFull(p GuidePlugin, snippets bool) string {
	var b strings.Builder
	b.WriteString("### " + p.ID + "\n")
	if len(p.Blocks) > 0 {
		b.WriteString("Blocks: " + strings.Join(p.Blocks, ", ") + "\n")
	}
	if len(p.Inlines) > 0 {
		b.WriteString("Inlines: " + strings.Join(p.Inlines, ", ") + "\n")
	}
	if s := strings.TrimSpace(p.Summary); s != "" {
		b.WriteString(s + "\n")
	}
	if snippets && len(p.Snippets) > 0 {
		sn := p.Snippets[0]
		b.WriteString("\nExample, " + oneLine(sn.Title, 100) + ":\n\n" + strings.TrimRight(strings.ToValidUTF8(sn.Markdown, "�"), "\n") + "\n")
	}
	b.WriteString("\n")
	return b.String()
}

// GuideOrder is the plugins in the order of the guide: those the instruction names (by id or by the name of a block or
// inline, as a whole word, a plural too), then those the target already uses, then the rest, each group in the order given.
func GuideOrder(ps []GuidePlugin, instruction, target string) []GuidePlugin {
	words := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(instruction), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_'
	}) {
		words[w] = true
		words[strings.TrimSuffix(w, "s")] = true
	}
	var named, used, rest []GuidePlugin
	for _, p := range ps {
		all := append(append([]string{p.ID}, p.Blocks...), p.Inlines...)
		isNamed, isUsed := false, false
		for _, n := range all {
			if words[strings.ToLower(n)] {
				isNamed = true
			}
		}
		for _, n := range p.Blocks {
			if usesBlock(target, n) {
				isUsed = true
			}
		}
		for _, n := range p.Inlines {
			if usesInline(target, n) {
				isUsed = true
			}
		}
		switch {
		case isNamed:
			named = append(named, p)
		case isUsed:
			used = append(used, p)
		default:
			rest = append(rest, p)
		}
	}
	return append(append(named, used...), rest...)
}

func nameByte(c byte) bool {
	return c == '-' || c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// usesBlock says whether text has a block of that name: a container (:::name, ::::{name}) or a code fence (```name).
func usesBlock(text, name string) bool {
	if name == "" {
		return false
	}
	for _, open := range []string{":::" + name, "```" + name, "~~~" + name, "{" + name + "}"} {
		for from := 0; ; {
			i := strings.Index(text[from:], open)
			if i < 0 {
				break
			}
			end := from + i + len(open)
			if open == "{"+name+"}" || end >= len(text) || !nameByte(text[end]) {
				return true
			}
			from = end
		}
	}
	return false
}

func usesInline(text, name string) bool { return name != "" && strings.Contains(text, ":"+name+"[") }
