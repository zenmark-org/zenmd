package config

import "testing"

// export.lini is auto, static or browser; "" when it is not set (auto).
func TestExportLini(t *testing.T) {
	for in, want := range map[string]string{
		"":                           "",
		"export:\n  out: x\n":        "",
		"export:\n  lini: auto\n":    "auto",
		"export:\n  lini: static\n":  "static",
		"export:\n  lini: browser\n": "browser",
	} {
		b, warns, err := loadKeys(t, "", in).Build()
		if err != nil || len(warns) != 0 || b.Lini != want {
			t.Errorf("%q: lini %q, warns %v, err %v, want %q", in, b.Lini, warns, err, want)
		}
	}
	// The folder's value wins over the global one.
	b, _, err := loadKeys(t, "export:\n  lini: static\n", "export:\n  lini: browser\n").Build()
	if err != nil || b.Lini != "browser" {
		t.Errorf("folder wins: %+v %v", b, err)
	}
	b, _, err = loadKeys(t, "export:\n  lini: static\n", "export:\n  out: x\n").Build()
	if err != nil || b.Lini != "static" || b.Out != "x" {
		t.Errorf("global: %+v %v", b, err)
	}
	for _, v := range Linis {
		if !ValidLini(v) {
			t.Errorf("ValidLini(%q)", v)
		}
	}
	if ValidLini("") || ValidLini("Static") || ValidLini("svg") {
		t.Error("ValidLini accepts a wrong value")
	}
}

func TestExportLiniErrors(t *testing.T) {
	for in, want := range map[string]string{
		"export:\n  lini: svg\n":    "export.lini must be auto, static or browser",
		"export:\n  lini: true\n":   "export.lini must be auto, static or browser",
		"export:\n  lini: [auto]\n": "export.lini must be auto, static or browser",
	} {
		_, _, err := loadKeys(t, "", in).Build()
		if err == nil || err.Error() != want {
			t.Errorf("%q: %v, want %q", in, err, want)
		}
	}
}

// SaveExportKeys writes it like the other keys.
func TestSaveExportLini(t *testing.T) {
	root := t.TempDir()
	if _, err := SaveExportKeys(root, []ExportKey{StrKey("lini", "static")}, "nothing", true); err != nil {
		t.Fatal(err)
	}
	b, _, err := Load("", root).Build()
	if err != nil || b.Lini != "static" {
		t.Errorf("round trip: %+v %v", b, err)
	}
}
