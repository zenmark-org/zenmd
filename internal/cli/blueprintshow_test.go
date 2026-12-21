package cli

import (
	"reflect"
	"strings"
	"testing"
)

// zenmd blueprint show <id> [--json] and zenmd templates show <id> [--json] reach the Initer.
func TestBlueprintShowParses(t *testing.T) {
	h := t.TempDir()
	vals := func() map[string]string { return map[string]string{} }
	r := run(t, h, nil, "blueprint", "show", "techdocs")
	if want := (Init{Dir: h, Show: true, Template: "techdocs", Values: vals()}); r.code != 0 || !r.inited || !reflect.DeepEqual(r.i, want) {
		t.Errorf("blueprint show: code %d, %+v", r.code, r.i)
	}
	r = run(t, h, nil, "blueprint", "show", "techdocs", "--json")
	if want := (Init{Dir: h, Show: true, Template: "techdocs", JSON: true, Values: vals()}); r.code != 0 || !reflect.DeepEqual(r.i, want) {
		t.Errorf("blueprint show --json: code %d, %+v", r.code, r.i)
	}
	r = run(t, h, nil, "templates", "show", "how-to", "--json")
	if want := (Init{Dir: h, Pages: true, Show: true, Template: "how-to", JSON: true, Values: vals()}); r.code != 0 || !reflect.DeepEqual(r.i, want) {
		t.Errorf("templates show --json: code %d, %+v", r.code, r.i)
	}
	for _, bad := range [][]string{
		{"blueprint", "show"}, {"blueprint", "show", "a", "b"}, {"blueprint", "list", "--json"}, {"blueprint", "new", "a", "--json"},
		{"templates", "update", "how-to", "--json"},
	} {
		if r := run(t, h, nil, bad...); r.code != 2 || r.inited {
			t.Errorf("%v should be a usage error: %d %q", bad, r.code, r.stderr)
		}
	}
	if r := run(t, h, nil, "--help"); !strings.Contains(r.stdout, "zenmd blueprint show <id> [--json]") {
		t.Errorf("help lacks blueprint show:\n%s", r.stdout)
	}
}
