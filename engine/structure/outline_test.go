package structure

import (
	"reflect"
	"testing"
)

func TestOutline(t *testing.T) {
	tpl := mustTemplate(t, `id: t
structure:
  - heading: { level: 1, count: 1 }
  - section: { heading: "Before you start", optional: true }
  - section:
      heading: Steps
      contains:
        - section: { heading: "Check", level: 3 }
  - section: { heading: "/^(Troubleshooting|Next steps)$/", optional: true, repeat: true }
  - end: {}
`)
	src := "# T\n\n## Steps\n\n### Check\n\n## Next steps\n"
	got := Outline(Analyse([]byte(src)), tpl)
	type row struct {
		Text         string
		Depth        int
		Present, Opt bool
	}
	var rows []row
	for _, o := range got {
		rows = append(rows, row{o.Text, o.Depth, o.Present, o.Optional})
	}
	want := []row{{"Before you start", 0, false, true}, {"Steps", 0, true, false}, {"Check", 1, true, false}, {"Next steps", 0, true, true}}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("%+v\nwant %+v", rows, want)
	}
	if got[1].Line != 3 {
		t.Errorf("Steps is on line 3: %+v", got[1])
	}
	if o := Outline(Analyse([]byte("# T\n")), nil); len(o) != 0 {
		t.Errorf("no template, no outline: %v", o)
	}
}
