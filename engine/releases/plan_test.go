package releases

import (
	"strings"
	"testing"
)

func testLog() Changelog {
	return Changelog{
		Unreleased: &Release{Version: "Unreleased", Body: "## Added\n\n- soon\n"},
		Releases: []Release{
			{Version: "1.1.0", Date: "2026-02-01", Body: "## Fixed\n\n- b\n"},
			{Version: "1.0.0", Date: "2026-01-01", Body: "## Added\n\n- a\n"},
		},
	}
}

func kinds(as []Action) string {
	var out []string
	for _, a := range as {
		out = append(out, string(a.Kind)+" "+a.Path)
	}
	return strings.Join(out, ", ")
}

func TestPlanFresh(t *testing.T) {
	got := kinds(Plan(testLog(), nil, false))
	want := "write unreleased.md, write v1.1.0.md, write v1.0.0.md"
	if got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	// Run again with what was written: nothing changes.
	existing := map[string][]byte{}
	for _, a := range Plan(testLog(), nil, false) {
		existing[a.Path] = a.Data
	}
	got = kinds(Plan(testLog(), existing, false))
	want = "unchanged unreleased.md, unchanged v1.1.0.md, unchanged v1.0.0.md"
	if got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	// A changed section is updated.
	cl := testLog()
	cl.Releases[0].Body = "## Fixed\n\n- b\n- c\n"
	if got := kinds(Plan(cl, existing, false)); !strings.Contains(got, "update v1.1.0.md") {
		t.Errorf("got %s", got)
	}
}

func TestUnreleased(t *testing.T) {
	acts := Plan(testLog(), nil, false)
	data := string(acts[0].Data)
	if !strings.Contains(data, "draft: true") {
		t.Errorf("unreleased page is not a draft:\n%s", data)
	}
	existing := map[string][]byte{"unreleased.md": acts[0].Data}
	// The section empties: the generated page goes.
	cl := testLog()
	cl.Unreleased = &Release{Version: "Unreleased"}
	if got := kinds(Plan(cl, existing, false)); !strings.HasPrefix(got, "remove unreleased.md") {
		t.Errorf("empty section: %s", got)
	}
	// The section is missing: the same.
	cl.Unreleased = nil
	if got := kinds(Plan(cl, existing, false)); !strings.HasPrefix(got, "remove unreleased.md") {
		t.Errorf("missing section: %s", got)
	}
	// Nothing to remove: nothing is said.
	if got := kinds(Plan(cl, nil, false)); strings.Contains(got, "unreleased") {
		t.Errorf("got %s", got)
	}
	// An unreleased.md that was not generated stays.
	acts2 := Plan(cl, map[string][]byte{"unreleased.md": []byte("---\ntitle: Mine\n---\nText\n")}, false)
	if acts2[0].Kind != Keep || acts2[0].Why != "not generated" {
		t.Errorf("%+v", acts2[0])
	}
	// An edited generated one stays too, unless --force.
	edited := []byte(strings.Replace(string(acts[0].Data), "- soon", "- soon, edited", 1))
	if a := Plan(cl, map[string][]byte{"unreleased.md": edited}, false)[0]; a.Kind != Keep || a.Why != "edited by hand" {
		t.Errorf("%+v", a)
	}
	if a := Plan(cl, map[string][]byte{"unreleased.md": edited}, true)[0]; a.Kind != Remove {
		t.Errorf("force: %+v", a)
	}
}

func TestKeepsEdited(t *testing.T) {
	cl := testLog()
	gen := map[string][]byte{}
	for _, a := range Plan(cl, nil, false) {
		gen[a.Path] = a.Data
	}
	find := func(as []Action, p string) Action {
		for _, a := range as {
			if a.Path == p {
				return a
			}
		}
		t.Fatalf("no action for %s in %s", p, kinds(as))
		return Action{}
	}
	cl.Releases[0].Body = "## Fixed\n\n- changed upstream\n"

	// Body edited by hand: kept.
	ex := map[string][]byte{"v1.1.0.md": []byte(strings.Replace(string(gen["v1.1.0.md"]), "- b", "- b (mine)", 1))}
	if a := find(Plan(cl, ex, false), "v1.1.0.md"); a.Kind != Keep || a.Why != "edited by hand" {
		t.Errorf("edited: %+v", a)
	}
	// --force rewrites it.
	if a := find(Plan(cl, ex, true), "v1.1.0.md"); a.Kind != Update || !strings.Contains(string(a.Data), "changed upstream") {
		t.Errorf("force: %+v", a)
	}
	// A page without generated: is never touched, even with --force.
	hand := map[string][]byte{"v1.1.0.md": []byte("---\nlayout: release\nversion: \"1.1.0\"\n---\nMy notes\n")}
	for _, force := range []bool{false, true} {
		if a := find(Plan(cl, hand, force), "v1.1.0.md"); a.Kind != Keep || a.Why != "not generated" {
			t.Errorf("hand-written, force=%v: %+v", force, a)
		}
	}
	// Only the body is hashed: edited frontmatter with the same body counts as unedited.
	fm := map[string][]byte{"v1.1.0.md": []byte(strings.Replace(string(gen["v1.1.0.md"]), "layout: release", "layout: release\nname: Nice", 1))}
	if a := find(Plan(cl, fm, false), "v1.1.0.md"); a.Kind != Update {
		t.Errorf("frontmatter edit: %+v", a)
	}
	// A generated page with no source-hash counts as edited.
	nohash := map[string][]byte{"v1.0.0.md": []byte("---\nlayout: release\ngenerated: zenmd release import\n---\nBody\n")}
	if a := find(Plan(cl, nohash, false), "v1.0.0.md"); a.Kind != Keep {
		t.Errorf("no hash: %+v", a)
	}
}
