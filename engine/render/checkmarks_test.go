package render

import (
	"strings"
	"testing"
)

const (
	// as the page has them, after the sanitiser
	tickOn  = `<input type="checkbox" class="zen-tick" disabled="" checked="">`
	tickOff = `<input type="checkbox" class="zen-tick" disabled="">`
)

// count is how many checks (of either kind) the html has.
func countTicks(html string) int { return strings.Count(html, `class="zen-tick"`) }

func TestTaskListTick(t *testing.T) {
	p := render(t, plain(), "- [x] done\n- [ ] todo\n- [X] also\n")
	contains(t, p.HTML, tickOn+" done", tickOff+" todo", tickOn+" also")
	if n := countTicks(p.HTML); n != 3 {
		t.Errorf("%d ticks in %q", n, p.HTML)
	}
}

func TestCheckMarkup(t *testing.T) {
	p := render(t, plain(), "a [x] b [ ] c\n")
	contains(t, p.HTML, "a "+tickOn+" b "+tickOff+" c")
	lacks(t, p.HTML, "<img", "<script", "&#", "✓", "✔", "☑", "☐")
}

func TestTableCellChecks(t *testing.T) {
	cases := []struct {
		name, src string
		want      []string
	}{
		{"whole cell", "| a | b |\n|---|---|\n| x | [x] |\n| y | [ ] |\n", []string{"<td>" + tickOn + "</td>", "<td>" + tickOff + "</td>"}},
		{"capital", "| a |\n|---|\n| [X] |\n", []string{"<td>" + tickOn + "</td>"}},
		{"starts the cell", "| a |\n|---|\n| [x] Done |\n", []string{"<td>" + tickOn + " Done</td>"}},
		{"two in a cell", "| a |\n|---|\n| [x] [ ] |\n", []string{"<td>" + tickOn + " " + tickOff + "</td>"}},
		{"spaces around", "| a |\n|---|\n|    [ ]    |\n", []string{"<td>" + tickOff + "</td>"}},
		{"header cell", "| [x] | b |\n|---|---|\n| 1 | 2 |\n", []string{"<th>" + tickOn + "</th>"}},
		{"crlf", "| a |\r\n|---|\r\n| [x] |\r\n", []string{"<td>" + tickOn + "</td>"}},
	}
	for _, c := range cases {
		p := render(t, plain(), c.src)
		t.Run(c.name, func(t *testing.T) { contains(t, p.HTML, c.want...) })
	}
}

func TestInlineChecks(t *testing.T) {
	cases := []struct {
		name, src string
		want      []string
	}{
		{"paragraph", "Status [x] done\n", []string{"Status " + tickOn + " done"}},
		{"start", "[x] first\n", []string{"<p>" + tickOn + " first</p>"}},
		{"end", "last [ ]\n", []string{"<p>last " + tickOff + "</p>"}},
		{"alone", "[x]\n", []string{"<p>" + tickOn + "</p>"}},
		{"before punctuation", "ok [x]. yes [ ], no [x]; (see [X]) [ ]! [x]? [x]:\n", []string{
			tickOn + ".", tickOff + ",", tickOn + ";", tickOn + ")", tickOff + "!", tickOn + "?", tickOn + ":"}},
		{"heading", "# Plan [x]\n", []string{"<h1", tickOn + "</h1>"}},
		{"quote", "> done [x]\n", []string{"<blockquote>", "done " + tickOn}},
		{"list item", "- item [x] here\n", []string{"item " + tickOn + " here"}},
		{"footnote", "a[^1]\n\n[^1]: note [x]\n", []string{"note " + tickOn}},
		{"emphasis", "**[x]** done\n", []string{"<strong>" + tickOn + "</strong> done"}},
		{"after soft break", "line\n[x] next\n", []string{"line\n" + tickOn + " next"}},
		{"before soft break", "a [x]\nnext\n", []string{"a " + tickOn + "\nnext"}},
		{"crlf", "a [x]\r\nb [ ]\r\n", []string{"a " + tickOn, "b " + tickOff}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := render(t, plain(), c.src)
			contains(t, p.HTML, c.want...)
		})
	}
}

func TestNotAChecks(t *testing.T) {
	cases := []struct{ name, src string }{
		{"in a word", "a[x] and [x]s and a[ ]b\n"},
		{"code span", "use `[x]` here\n"},
		{"code block", "```\n[x] [ ]\n```\n"},
		{"indented code", "    [x] code\n"},
		{"link text", "see [a [x] b](https://example.com)\n"},
		{"link", "see [x](https://example.com)\n"},
		{"reference", "see [x][r]\n\n[r]: https://example.com\n"},
		{"defined reference", "see [x] now\n\n[x]: https://example.com\n"},
		{"image alt", "![a [x] b](https://example.com/i.png)\n"},
		{"raw html", "<span>[x]</span>\n"},
		{"html block", "<div>\n[x]\n</div>\n"},
		{"escaped", `\[x\] and \[ \]` + "\n"},
		{"two words", "a [xx] b [y] c [] d\n"},
		{"next to emphasis", "[x]**b** and **a**[x]\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := render(t, plain(), c.src)
			lacks(t, p.HTML, "zen-tick", "<input")
		})
	}
	// the escaped and the defined forms keep their text
	p := render(t, plain(), `\[x\]`+"\n")
	contains(t, p.HTML, "[x]")
	p = render(t, plain(), "see [x] now\n\n[x]: https://example.com\n")
	contains(t, p.HTML, `<a `, `>x</a>`)
}

func TestCheckPlainText(t *testing.T) {
	// the title and the heading anchor keep the source characters
	p := render(t, plain(), "# Plan [x] and [ ]\n\ntext\n")
	if p.Title != "Plan [x] and [ ]" {
		t.Errorf("title %q", p.Title)
	}
	contains(t, p.HTML, `id="plan-x-and--"`)
	if got := New(nil, nil, nil).Title("a.md", []byte("# Plan [x] and [ ]\n")); got != "Plan [x] and [ ]" {
		t.Errorf("Title() %q", got)
	}
	// a task list keeps its text in the title too
	if got := New(nil, nil, nil).Title("a.md", []byte("# [X] Done\n")); got != "[X] Done" {
		t.Errorf("Title() %q", got)
	}
}
