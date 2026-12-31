package engine_test

import (
	"os/exec"
	"sort"
	"strings"
	"testing"
)

const module = "github.com/zenmark-org/zenmd/"

// goList runs go list and returns its output lines.
func goList(t *testing.T, args ...string) []string {
	t.Helper()
	cmd := exec.Command("go", append([]string{"list"}, args...)...)
	out, err := cmd.Output()
	if err != nil {
		var msg string
		if ee, ok := err.(*exec.ExitError); ok {
			msg = string(ee.Stderr)
		}
		t.Fatalf("go list %v: %v\n%s", args, err, msg)
	}
	return strings.Fields(string(out))
}

// TestPackageLayout lists the packages of the module that hold code: the
// public ones under engine/ and builtins/, and the internal ones.
func TestPackageLayout(t *testing.T) {
	public := []string{
		"engine",
		"engine/agents", "engine/catalog", "engine/config", "engine/dialects", "engine/extplugins", "engine/index", "engine/layouts", "engine/lint", "engine/mcp", "engine/pageimport", "engine/pagesetup", "engine/parts", "engine/measure", "engine/breadboard",
		"engine/plugins", "engine/recipes", "engine/releases", "engine/render", "engine/scriptplugins", "engine/search", "engine/session",
		"engine/readerfiles", "engine/session/sessiontest", "engine/site", "engine/sitetemplates", "engine/spelling", "engine/structure", "engine/watch", "engine/workspace",
		"builtins", "builtins/themes", "builtins/dialects/myst", "builtins/dialects/comment", "builtins/layouts", "builtins/blueprints", "builtins/pagetemplates",
		"builtins/plugins/check", "builtins/plugins/codeblock", "builtins/plugins/diagram", "builtins/plugins/ingredients", "builtins/plugins/lini", "builtins/plugins/steps",
		"builtins/plugins/quiz", "builtins/plugins/rating", "builtins/plugins/sandbox", "builtins/plugins/specs", "builtins/plugins/todo", "builtins/plugins/timer", "builtins/plugins/menuplanner", "builtins/plugins/measure", "builtins/plugins/pinout", "builtins/plugins/bom", "builtins/plugins/breadboard",
		"builtins/plugins/callout", "builtins/plugins/figure", "builtins/plugins/table", "builtins/plugins/math", "builtins/plugins/openapi", "builtins/plugins/tabs", "builtins/plugins/dropdown", "builtins/plugins/cards", "builtins/plugins/text", "builtins/plugins/quote", "builtins/plugins/aside", "builtins/plugins/include", "builtins/plugins/terms", "builtins/plugins/xref",
	}
	internal := []string{"internal/atomicfile", "internal/cli", "internal/proc"}
	apps := []string{"apps/ios", "apps/ios/cookbook", "apps/ios/zenmark", "apps/zenmark", "apps/zenmark/cliset"}
	kit := []string{"kit/addons", "kit/addons/cmd/check", "kit/assembly", "kit/assembly/cmd/gen", "kit/desktop", "kit/desktop/installcli", "kit/ios/bridge", "kit/ios/bridge/capi", "kit/updates", "kit/updates/cmd/manifest", "kit/updates/cmd/sign"}
	got := func(patterns ...string) []string {
		var out []string
		for _, p := range goList(t, patterns...) {
			out = append(out, strings.TrimPrefix(p, module))
		}
		sort.Strings(out)
		return out
	}
	for _, c := range []struct {
		name string
		want []string
		got  []string
	}{
		{"public", public, got("./../engine/...", "./../builtins/...")},
		{"internal", internal, got("./../internal/...")},
		{"apps", apps, got("./../apps/...")},
		{"kit", kit, got("./../kit/...")},
	} {
		want := append([]string(nil), c.want...)
		sort.Strings(want)
		if strings.Join(want, " ") != strings.Join(c.got, " ") {
			t.Errorf("%s packages:\n got  %v\n want %v", c.name, c.got, want)
		}
	}
	// The old homes are gone.
	for _, old := range []string{"internal/core", "internal/plugins", "internal/layouts", "internal/sitetemplates"} {
		for _, p := range goList(t, "-e", "./../internal/...") {
			if strings.HasPrefix(strings.TrimPrefix(p, module), old) {
				t.Errorf("%s still exists", p)
			}
		}
	}
}

// TestBoundaries enforces the import rules: nothing under engine/ or
// builtins/ depends (even indirectly) on apps/, kit/, internal/cli or
// Wails; and engine/ imports builtins/ only where it must: engine/session,
// the front door, uses the default set when it is not given one (tests and
// examples may import builtins freely).
func TestBoundaries(t *testing.T) {
	forbidden := []string{module + "apps", module + "kit", module + "internal/cli", "github.com/wailsapp/"}
	pkgs := goList(t, "./../engine/...", "./../builtins/...")
	for _, pkg := range pkgs {
		for _, dep := range goList(t, "-deps", pkg) {
			for _, f := range forbidden {
				if dep == f || strings.HasPrefix(dep, f+"/") || (strings.HasSuffix(f, "/") && strings.HasPrefix(dep, f)) {
					t.Errorf("%s depends on %s", pkg, dep)
				}
			}
		}
	}
	// go list reports the non-test imports only.
	for _, pkg := range pkgs {
		if !strings.HasPrefix(pkg, module+"engine") || pkg == module+"engine/session" {
			continue
		}
		for _, imp := range goList(t, "-f", `{{join .Imports " "}}`, pkg) {
			if strings.HasPrefix(imp, module+"builtins") {
				t.Errorf("%s imports %s: engine packages import builtins only in tests and examples", pkg, imp)
			}
		}
	}
}

// TestRuntimeStdlibOnly: the Go package that embeds the browser runtime
// (runtime/, imported as .../zenmd/runtime) imports only the standard
// library, so any engine consumer can take it.
func TestRuntimeStdlibOnly(t *testing.T) {
	pkg := module + "runtime"
	for _, imp := range goList(t, "-f", `{{join .Imports " "}}`, pkg) {
		if strings.Contains(strings.Split(imp, "/")[0], ".") {
			t.Errorf("%s imports %s: only the standard library is allowed", pkg, imp)
		}
	}
}

// TestKitDoesNotImportApps: the kit is below the apps (engine < kit < apps),
// so no package under kit/ depends, even indirectly, on apps/.
func TestKitDoesNotImportApps(t *testing.T) {
	for _, pkg := range goList(t, "./../kit/...") {
		for _, dep := range goList(t, "-deps", pkg) {
			if strings.HasPrefix(dep, module+"apps") || dep == module+"internal/cli" {
				t.Errorf("%s depends on %s", pkg, dep)
			}
		}
	}
}
