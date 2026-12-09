package releases

import "testing"

func TestIndexList(t *testing.T) {
	cl := Changelog{Releases: []Release{
		{Version: "1.0.0", Date: "2026-01-01"},
		{Version: "1.10.0", Date: "2026-03-01"},
		{Version: "1.2.0", Date: "2026-02-01"},
		{Version: "1.10.0-rc.1", Date: "2026-02-20"},
	}}
	want := "- [v1.10.0](v1.10.0.md): 2026-03-01\n- [v1.10.0-rc.1](v1.10.0-rc.1.md): 2026-02-20\n- [v1.2.0](v1.2.0.md): 2026-02-01\n- [v1.0.0](v1.0.0.md): 2026-01-01\n"
	if got := IndexList(cl, false); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	if got := IndexList(cl, true); got != "- [Unreleased](unreleased.md)\n"+want {
		t.Errorf("with unreleased:\n%s", got)
	}
}

func TestUpdateIndex(t *testing.T) {
	list := "- [v1.0.0](v1.0.0.md): 2026-01-01\n"
	in := "# Releases\n\nIntro.\n\n<!-- generated: zenmd release import -->\n- old\n<!-- end generated -->\n\nAfter.\n"
	out, ok := UpdateIndex([]byte(in), list)
	want := "# Releases\n\nIntro.\n\n<!-- generated: zenmd release import -->\n" + list + "<!-- end generated -->\n\nAfter.\n"
	if !ok || string(out) != want {
		t.Errorf("ok=%v\n%s", ok, out)
	}
	// Twice gives the same.
	out2, _ := UpdateIndex(out, list)
	if string(out2) != want {
		t.Errorf("not stable:\n%s", out2)
	}
	// No markers, only a start marker, or the end before the start: left alone.
	for _, bad := range []string{"# Releases\n", "<!-- generated: zenmd release import -->\nx\n", "<!-- end generated -->\n<!-- generated: zenmd release import -->\n"} {
		out, ok := UpdateIndex([]byte(bad), list)
		if ok || string(out) != bad {
			t.Errorf("%q: ok=%v out=%q", bad, ok, out)
		}
	}
}
