package measure

import (
	"math"
	"strings"
	"testing"
)

func near(a, b float64) bool {
	if math.IsInf(a, 0) || math.IsInf(b, 0) {
		return a == b
	}
	return math.Abs(a-b) <= math.Max(math.Abs(a), math.Abs(b))*1e-6+1e-14
}

func TestParseValue(t *testing.T) {
	for _, c := range []struct {
		in   string
		num  float64
		unit string
	}{
		{"3.31 V", 3.31, "V"}, {"330Ω", 330, "Ω"}, {"330 ohm", 330, "Ω"}, {"330 Ohms", 330, "Ω"}, {"330 \u2126", 330, "Ω"},
		{"4 mA", 0.004, "A"}, {"16 MB", 16e6, "B"}, {"1.2k", 1200, ""}, {"4k7", 4700, ""}, {"4k7Ω", 4700, "Ω"},
		{"2u2F", 2.2e-6, "F"}, {"−0.2 V", -0.2, "V"}, {"-0.2V", -0.2, "V"}, {"+5 V", 5, "V"},
		{"100 nF", 1e-7, "F"}, {"22 pF", 22e-12, "F"}, {"10 µH", 1e-5, "H"}, {"10 μH", 1e-5, "H"}, {"10 uH", 1e-5, "H"},
		{"16 MHz", 16e6, "Hz"}, {"50 Hz", 50, "Hz"}, {"2 GHz", 2e9, "Hz"}, {"3 W", 3, "W"}, {"10 ms", 0.01, "s"}, {"2 s", 2, "s"},
		{"25 °C", 25, "°C"}, {"25℃", 25, "°C"}, {"8 B", 8, "B"}, {"42", 42, ""}, {"5 M", 5e6, ""},
		{"3,3 V", 3.3, "V"}, {"0,125 A", 0.125, "A"}, {"1,000 Ω", 1000, "Ω"}, {"1,234.5 V", 1234.5, "V"}, {"12,5V", 12.5, "V"},
		{"  3.3\u00a0V ", 3.3, "V"}, {".5 A", 0.5, "A"},
	} {
		v, ok := ParseValue(c.in)
		if !ok || v.Open || !near(v.Num, c.num) || v.Unit != c.unit {
			t.Errorf("ParseValue(%q) = %+v %v, want %v %q", c.in, v, ok, c.num, c.unit)
		}
	}
	for _, in := range []string{"OL", "ol", " OL "} {
		if v, ok := ParseValue(in); !ok || !v.Open {
			t.Errorf("ParseValue(%q) = %+v %v, want open", in, v, ok)
		}
	}
	for _, in := range []string{"", "V", "abc", "3 blinks", "3.3 V DC", "1.2.3 V", "4k7k", "NaN", "Inf", "1e400", strings.Repeat("9", 400), "3 KV", "2026-12-30"} {
		if v, ok := ParseValue(in); ok {
			t.Errorf("ParseValue(%q) = %+v, want not a value", in, v)
		}
	}
}

func TestParseExpect(t *testing.T) {
	inf := math.Inf(1)
	for _, c := range []struct {
		in, kind, unit string
		lo, hi         float64
	}{
		{"3.2 to 3.4 V", "range", "V", 3.2, 3.4},
		{"3.2–3.4 V", "range", "V", 3.2, 3.4},
		{"3.2 – 3.4V", "range", "V", 3.2, 3.4},
		{"3.2\u00a0—  3.4 V", "range", "V", 3.2, 3.4},
		{"3.2-3.4 V", "range", "V", 3.2, 3.4},
		{"−0.2 to 0.2 V", "range", "V", -0.2, 0.2},
		{"-0.2 - 0.2 V", "range", "V", -0.2, 0.2},
		{"3.4 to 3.2 V", "range", "V", 3.2, 3.4},
		{"3.4 to 3.2 mA", "range", "A", 0.0032, 0.0034},
		{"3 to 5 mA", "range", "A", 0.003, 0.005},
		{"900 mV to 1.1 V", "range", "V", 0.9, 1.1},
		{"500 to 2 kΩ", "range", "Ω", 500, 2000},
		{"330 Ω ±5%", "range", "Ω", 313.5, 346.5},
		{"330Ω +/- 5 %", "range", "Ω", 313.5, 346.5},
		{"5 V ± 0.25 V", "range", "V", 4.75, 5.25},
		{"5 V ±250 mV", "range", "V", 4.75, 5.25},
		{"5 V ± 0.25", "range", "V", 4.75, 5.25},
		{"100 mA ± 5", "range", "A", 0.095, 0.105},
		{"10 ±1", "range", "", 9, 11},
		{"10±10%", "range", "", 9, 11},
		{"-5 V ±10%", "range", "V", -5.5, -4.5},
		{"≥ 3 V", "min", "V", 3, inf},
		{">= 3 V", "min", "V", 3, inf},
		{"> 3 V", "min", "V", 3, inf},
		{"min 3 V", "min", "V", 3, inf},
		{"Min. 3V", "min", "V", 3, inf},
		{"≤ 10 mA", "max", "A", -inf, 0.01},
		{"<= 10 mA", "max", "A", -inf, 0.01},
		{"< 10 mA", "max", "A", -inf, 0.01},
		{"max 10 mA", "max", "A", -inf, 0.01},
		{"16 MB", "equal", "B", 16e6, 16e6},
		{"4k7", "equal", "", 4700, 4700},
	} {
		e := ParseExpect(c.in)
		if e.Kind != c.kind || e.Unit != c.unit || !near(e.Lo, c.lo) || !near(e.Hi, c.hi) {
			t.Errorf("ParseExpect(%q) = %+v, want %s %q %v %v", c.in, e, c.kind, c.unit, c.lo, c.hi)
		}
		if e.Text == "" {
			t.Errorf("ParseExpect(%q) has no text", c.in)
		}
	}
	if e := ParseExpect("OL"); e.Kind != "open" {
		t.Errorf("OL: %+v", e)
	}
	for _, in := range []string{"Blinks every second", "", "3 to 4 to 5 V", "5 V ± 1 A", "3 V to 4 A", "≥ soon", "OL to 4 V"} {
		if e := ParseExpect(in); e.Kind != "text" {
			t.Errorf("ParseExpect(%q) = %+v, want text", in, e)
		}
	}
}

func TestLooksLikeValue(t *testing.T) {
	for _, in := range []string{"3 KV", "≥ soon", "5 V ± 1 A", "max 3 volts", "-3 V DC", "± 2"} {
		if !LooksLikeValue(in) {
			t.Errorf("%q looks like a value", in)
		}
	}
	for _, in := range []string{"", "Blinks every second", "maximum brightness", "LED on", "- none"} {
		if LooksLikeValue(in) {
			t.Errorf("%q does not look like a value", in)
		}
	}
}

func TestJudge(t *testing.T) {
	for _, c := range []struct {
		expect, measured string
		want             Verdict
		reason           string // substring; "" means no reason
	}{
		{"3.2 to 3.4 V", "3.31 V", "pass", ""},
		{"3.2 to 3.4 V", "3.2 V", "pass", ""},
		{"3.2 to 3.4 V", "3400 mV", "pass", ""},
		{"3.2 to 3.4 V", "3.05 V", "fail", "measured 3.05 V, expected 3.2 to 3.4 V"},
		{"3.2 to 3.4 V", "900 mV", "fail", "measured 900 mV"},
		{"3.2 to 3.4 V", "3.31", "pass", ""}, // a bare number takes the expected unit
		{"330 Ω ±5%", "329 Ω", "pass", ""},
		{"4k7 ±1%", "4.7 kΩ", "pass", ""},
		{"3.3 V", "3300 mV", "pass", ""},
		{"3.3 V", "3.31 V", "fail", "expected 3.3 V"},
		{"≥ 3 V", "3 V", "pass", ""},
		{"> 3 V", "3 V", "fail", "expected > 3 V"},
		{"> 3 V", "3.001 V", "pass", ""},
		{"< 10 mA", "10 mA", "fail", "" + "measured 10 mA"},
		{"≤ 10 mA", "10 mA", "pass", ""},
		{"> 0 V", "0 V", "fail", "measured 0 V"},
		{"max 10 mA", "4 mA", "pass", ""},
		{"OL", "OL", "pass", ""},
		{"OL", "12 Ω", "fail", "expected OL"},
		{"> 1 MΩ", "OL", "pass", ""},
		{"< 1 Ω", "OL", "fail", "measured OL"},
		{"16 MB", "16 MB", "pass", ""},
		{"3.2 to 3.4 V", "", "open", ""},
		{"3.2 to 3.4 V", "—", "open", ""},
		{"3.2 to 3.4 V", "not yet", "open", ""},
		{"Blinks every second", "yes", "open", ""},
		{"", "3 V", "open", ""},
		{"3.2 to 3.4 V", "3 A", "open", "units do not match: measured 3 A, expected 3.2 to 3.4 V"},
	} {
		v, r := Judge(ParseExpect(c.expect), c.measured)
		if v != c.want || (c.reason == "") != (r == "") || !strings.Contains(r, c.reason) {
			t.Errorf("Judge(%q, %q) = %s %q, want %s %q", c.expect, c.measured, v, r, c.want, c.reason)
		}
	}
	for in, want := range map[string]Verdict{"pass": "pass", "PASS": "pass", "ok": "pass", "OK": "pass", "✓": "pass", "✔": "pass", "fail": "fail", "Fail": "fail", "✗": "fail", "✘": "fail", " open ": "open"} {
		if v, ok := ParseResult(in); !ok || v != want {
			t.Errorf("ParseResult(%q) = %q %v", in, v, ok)
		}
	}
	for _, in := range []string{"", "pending", "passed with a note"} {
		if v, ok := ParseResult(in); ok {
			t.Errorf("ParseResult(%q) = %q", in, v)
		}
	}
}
