package ios

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/kit/assembly"
)

// apps is every app of this folder: a folder with an app-assembly.yml.
func apps(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("*", "app-assembly.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range files {
		out = append(out, filepath.Dir(f))
	}
	if len(out) < 2 {
		t.Fatalf("apps %v: want zenmark and cookbook at least", out)
	}
	return out
}

// TestAssembliesGenerated: each app's assembly_gen.go is what the generator writes for its app-assembly.yml today;
// after editing the YAML run go run ./kit/assembly/cmd/gen apps/ios/<app>.
func TestAssembliesGenerated(t *testing.T) {
	cat, err := assembly.BuiltinCatalog()
	if err != nil {
		t.Fatal(err)
	}
	for _, app := range apps(t) {
		t.Run(app, func(t *testing.T) {
			a, err := assembly.Load(filepath.Join(app, "app-assembly.yml"), cat)
			if err != nil {
				t.Fatal(err)
			}
			if a.Platform != "ios" || a.App != app {
				t.Errorf("platform %q, app %q", a.Platform, a.App)
			}
			want, err := assembly.Generate(a, "main")
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(filepath.Join(app, "assembly_gen.go"))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != string(want) {
				t.Errorf("assembly_gen.go is out of date; run: go run ./kit/assembly/cmd/gen apps/ios/%s", app)
			}
		})
	}
}

// build.sh refuses a name that is not an app's before it builds anything.
func TestBuildScriptRejectsNames(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	for _, name := range []string{"Zenmark", "../zenmark", "a b", "-x", "", "zenmark;true", "nosuchapp"} {
		out, err := exec.Command(bash, "build.sh", "zenmark", name).CombinedOutput()
		if err == nil || !strings.Contains(string(out), "app") || strings.Contains(string(out), "xcrun") {
			t.Errorf("%q: %v %s", name, err, out)
		}
	}
}
