package structure

import "testing"

func TestParseDuration(t *testing.T) {
	good := map[any]int{
		"20m": 20, "20 min": 20, "45 minutes": 45, "1h": 60, "2 hours": 120, "1h30m": 90, "1 h 30 min": 90, " 1H 5M ": 65,
		"90m": 90, "0m": 0, "20": 20, 20: 20, int64(15): 15, 30.0: 30,
	}
	for in, want := range good {
		if got, ok := ParseDuration(in); !ok || got != want {
			t.Errorf("ParseDuration(%#v) = %d, %v; want %d", in, got, ok, want)
		}
	}
	for _, in := range []any{"", " ", "soon", "h", "m", "-5m", "1.5h", "30m1h", "20 m extra", "99999999999999999999m", -5, 2.5, true, nil, []any{"20m"}} {
		if got, ok := ParseDuration(in); ok || got != 0 {
			t.Errorf("ParseDuration(%#v) = %d, %v; want no duration", in, got, ok)
		}
	}
}

func TestDurationFieldIsChecked(t *testing.T) {
	tpl, err := Parse("r", []byte("fields:\n  prep: { type: duration }\n"))
	if err != nil {
		t.Fatal(err)
	}
	if ps := Check(Analyse([]byte("---\nprep: 1h30m\n---\n# A\n")), tpl, nil); len(ps) != 0 {
		t.Errorf("a duration is a problem: %+v", ps)
	}
	ps := Check(Analyse([]byte("---\nprep: a while\n---\n# A\n")), tpl, nil)
	if len(ps) != 1 || ps[0].Rule != "fields" || ps[0].Message != "prep must be a duration such as 20m or 1h30m" {
		t.Errorf("problems %+v", ps)
	}
}
