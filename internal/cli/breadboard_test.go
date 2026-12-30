package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBreadboard(t *testing.T) {
	src, err := os.ReadFile("../../engine/breadboard/testdata/led.breadboard.yml")
	if err != nil {
		t.Fatal(err)
	}
	table, err := os.ReadFile("../../engine/breadboard/testdata/led.md")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	run := func(args ...string) (int, string, string) {
		var out, errb bytes.Buffer
		code := runBreadboard(args, dir, &out, &errb)
		return code, out.String(), errb.String()
	}
	write("hw/led.breadboard.yml", string(src))
	const start, end = "<!-- breadboard:../hw/led.breadboard.yml -->\n", "<!-- /breadboard -->\n"
	head, tail := "# LED\r\n\nBefore  \n", "After\t\n\nno newline"
	write("docs/led.md", head+start+"old\n| table |\n"+end+tail)
	write("docs/abs.md", "<!-- breadboard:/hw/led.breadboard.yml -->\n"+end)
	others := map[string]string{
		"docs/other.md":  "<!-- breadboard:../hw/other.breadboard.yml -->\nkeep\n" + end,
		"docs/open.md":   start + "keep\n",
		"docs/fence.md":  "```\n" + start + "keep\n" + end + "```\n",
		".hidden/x.md":   start + "keep\n" + end,
		"docs/notes.txt": start + "keep\n" + end,
		"docs/reopen.md": start + "keep\n<!-- breadboard:../hw/other.breadboard.yml -->\nkeep\n" + end,
	}
	for n, b := range others {
		write(n, b)
	}

	code, _, errs := run("draw", "hw/led.breadboard.yml")
	if code != 0 {
		t.Fatalf("draw: %d %s", code, errs)
	}
	svg := read("hw/led.svg")
	if !strings.HasPrefix(svg, "<svg ") || !strings.Contains(svg, `<g class="step"><title>`) || !strings.Contains(svg, `color="black"`) {
		t.Errorf("svg: %.200s", svg)
	}
	if read("docs/led.md") != head+start+"old\n| table |\n"+end+tail {
		t.Error("a page changed without --pages")
	}

	code, _, errs = run("draw", "-o", "out", "--pages", "hw/led.breadboard.yml")
	if code != 0 {
		t.Fatalf("draw --pages: %d %s", code, errs)
	}
	if read("out/led.svg") != svg {
		t.Error("-o writes another drawing")
	}
	if got, want := read("docs/led.md"), head+start+string(table)+end+tail; got != want {
		t.Errorf("page:\n%q\nwant\n%q", got, want)
	}
	if got := read("docs/abs.md"); !strings.Contains(got, "IO14 to the resistor") {
		t.Errorf("a path from the root: %q", got)
	}
	for n, b := range others {
		if read(n) != b {
			t.Errorf("%s changed:\n%s", n, read(n))
		}
	}
	for _, n := range []string{"docs/open.md", "docs/reopen.md"} {
		if !strings.Contains(errs, n) {
			t.Errorf("no warning for %s: %s", n, errs)
		}
	}

	if code, _, errs := run("check", "hw/led.breadboard.yml"); code != 0 || errs != "" {
		t.Errorf("check: %d %s", code, errs)
	}
	write("hw/bad.breadboard.yml", "parts:\n  R1: {kind: coil, holes: [a1, a3]}\n")
	code, out, _ := run("check", "hw/bad.breadboard.yml", "hw/led.breadboard.yml")
	if code != 1 || !strings.Contains(out, "\nhw/bad.breadboard.yml:2: error: ") {
		t.Errorf("check bad: %d %q", code, out)
	}
	if code, _, _ := run("draw", "hw/bad.breadboard.yml"); code != 1 {
		t.Errorf("draw bad: %d", code)
	}
	if _, err := os.Stat(filepath.Join(dir, "hw/bad.svg")); err == nil {
		t.Error("a layout with errors was drawn")
	}
	for _, args := range [][]string{nil, {"draw"}, {"paint", "x"}, {"check"}, {"draw", "--nope", "x"}, {"draw", "x", "-o"}, {"check", "--pages", "x"}} {
		if code, _, _ := run(args...); code != 2 {
			t.Errorf("%v: code %d", args, code)
		}
	}
	if code, _, _ := run("check", "gone.yml"); code != 1 {
		t.Errorf("missing file: %d", code)
	}
}
