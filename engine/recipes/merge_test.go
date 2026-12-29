package recipes

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

type mergeCase struct {
	Name string `json:"name"`
	In   []struct {
		Line string `json:"line"`
		From string `json:"from"`
		Data Data   `json:"data"`
	} `json:"in"`
	Want []struct {
		Text string   `json:"text"`
		From []string `json:"from"`
	} `json:"want"`
}

// The cases are shared with the list in the browser (builtins/plugins/ingredients/assets/shopping.test.ts),
// which gets each line as Data.
func TestMerge(t *testing.T) {
	raw, err := os.ReadFile("testdata/merge.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []mergeCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			var in []Line
			for _, s := range c.In {
				l := ParseLine(s.Line)
				l.From = []string{s.From}
				if got := l.Data(); !reflect.DeepEqual(got, s.Data) {
					t.Errorf("%q: data %+v, want %+v", s.Line, got, s.Data)
				}
				in = append(in, l)
			}
			got := Merge(in)
			if len(got) != len(c.Want) {
				t.Fatalf("%d lines %+v, want %d", len(got), got, len(c.Want))
			}
			for i, w := range c.Want {
				if got[i].Text != w.Text || !reflect.DeepEqual(got[i].From, w.From) {
					t.Errorf("line %d: %q %v, want %q %v", i, got[i].Text, got[i].From, w.Text, w.From)
				}
			}
		})
	}
}

func TestMergeEmptyAndLong(t *testing.T) {
	if got := Merge(nil); len(got) != 0 {
		t.Errorf("%v", got)
	}
	var in []Line
	for i := range 500 {
		l := ParseLine(fmt.Sprintf("1 g thing%c%c", 'a'+i/26, 'a'+i%26))
		in = append(in, l, l)
	}
	got := Merge(in)
	if len(got) != 500 || got[499].Amount.Lo != 2 {
		t.Errorf("%d lines", len(got))
	}
}

func TestParseLine(t *testing.T) {
	for _, c := range []struct {
		in, item string
		amount   *Amount
	}{
		{"200g flour", "flour", &Amount{Lo: 200, Unit: "g"}},
		{"1 cup of milk", "milk", &Amount{Lo: 1, Unit: "cup"}},
		{"2 Tablespoons sugar", "sugar", &Amount{Lo: 2, Unit: "tbsp"}},
		{"200 g - 300 g rice", "rice", &Amount{Lo: 200, Hi: 300, Unit: "g"}},
		{"1 lb 4 oz beef", "beef", &Amount{Lo: 20, Unit: "oz"}},
		{"7 oz / 200 g flour", "flour", &Amount{Lo: 7, Unit: "oz"}},
		{"salt, to taste", "salt, to taste", nil},
		{"00 flour", "00 flour", nil},
		{"3 tomatoes (ripe)", "tomato", &Amount{Lo: 3}},
		{"[ ] 3 pears", "pear", &Amount{Lo: 3}},
	} {
		l := ParseLine(c.in)
		if l.Item != c.item || !reflect.DeepEqual(l.Amount, c.amount) {
			t.Errorf("%q: item %q amount %+v", c.in, l.Item, l.Amount)
		}
	}
	// A sum of two units of different families is never merged.
	a := ParseLine("1 cup plus 2 tbsp milk")
	if got := Merge([]Line{a, a}); len(got) != 2 {
		t.Errorf("%+v", got)
	}
	if got := ParseLine("salt\x1b[31m\u0007").Text; strings.ContainsAny(got, "\x1b\a") {
		t.Errorf("control characters kept: %q", got)
	}
}

func TestScale(t *testing.T) {
	for _, c := range []struct {
		in       string
		from, to int
		want     string
	}{
		{"200 g flour", 2, 4, "400 g flour"},
		{"2 tsp (9 g) oil", 2, 4, "4 tsp (18 g) oil"},
		{"2-3 carrots", 4, 6, "3–4½ carrots"},
		{"1,5 l water", 4, 2, "0,75 l water"},
		{"salt", 2, 4, "salt"},
		{"1 batch of sauce", 2, 2, "1 batch of sauce"},
		{"1 egg", 0, 4, "1 egg"},
	} {
		got := Scale(ParseLine(c.in), c.from, c.to)
		if got.Text != c.want {
			t.Errorf("Scale(%q, %d, %d) = %q, want %q", c.in, c.from, c.to, got.Text, c.want)
		}
	}
	// Scaled lines add up exactly.
	third := Scale(ParseLine("1 cup rice"), 3, 1)
	if got := Merge([]Line{third, third, third}); got[0].Text != "1 cup rice" {
		t.Errorf("%q", got[0].Text)
	}
}

func texts(ls []Line) (out []string) {
	for _, l := range ls {
		out = append(out, l.Text)
	}
	return out
}

func TestFromMarkdown(t *testing.T) {
	src, err := os.ReadFile("testdata/lentil-tomato-soup.md")
	if err != nil {
		t.Fatal(err)
	}
	servings, lines := FromMarkdown(src)
	if servings != 2 || len(lines) != 12 || lines[0].Text != "120 g brown or green lentils" || lines[4].Text != "2 garlic cloves" {
		t.Errorf("servings %d, lines %q", servings, texts(lines))
	}
	src, err = os.ReadFile("testdata/tofu-peanut-slaw.md")
	if err != nil {
		t.Fatal(err)
	}
	_, lines = FromMarkdown(src)
	if got := lines[len(lines)-1].Text; got != "1 batch of peanut and ginger sauce" {
		t.Errorf("link text: %q", got)
	}
	// Two blocks, groups, markup, a block in another block and one in a code fence.
	s, lines := FromMarkdown([]byte("```\n:::ingredients\n- 9 nope\n:::\n```\n\n:::ingredients{servings=4}\n### Dough\n\n- **500** g flour\n- `00` flour\n:::\n\n::::tabs\n:::ingredients{servings=2}\n- 1 *egg*\n:::\n::::\n"))
	want := []string{"500 g flour", "00 flour", "2 egg"}
	if s != 4 || !reflect.DeepEqual(texts(lines), want) {
		t.Errorf("servings %d, lines %q", s, texts(lines))
	}
	if s, lines := FromMarkdown([]byte("# A menu\n\n- [x](y.md)\n")); s != 0 || lines != nil {
		t.Errorf("%d %v", s, lines)
	}
}
