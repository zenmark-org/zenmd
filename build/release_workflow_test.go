package build_test

import (
	"os"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// The release workflow builds with the repository variable ADDONS (empty when
// unset), so the official DMG has the add-ons the project chose, and the
// release notes list them.
func TestReleaseUsesAddons(t *testing.T) {
	b, err := os.ReadFile("../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Jobs map[string]struct {
			Env   map[string]string `yaml:"env"`
			Steps []struct {
				Run string            `yaml:"run"`
				Env map[string]string `yaml:"env"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(b, &wf); err != nil {
		t.Fatal(err)
	}
	job := wf.Jobs["dmg"]
	if got := strings.ReplaceAll(job.Env["ADDONS"], " ", ""); got != "${{vars.ADDONS}}" {
		t.Fatalf("job env ADDONS = %q, want ${{ vars.ADDONS }}", job.Env["ADDONS"])
	}
	// The steps that build and publish inherit it; none overrides it.
	release := false
	for _, s := range job.Steps {
		if v, ok := s.Env["ADDONS"]; ok {
			t.Errorf("step %q overrides ADDONS = %q", s.Run, v)
		}
		if strings.Contains(s.Run, "task release") {
			release = true
		}
	}
	if !release {
		t.Fatal("no step runs `task release`")
	}

	// The notes task of the Taskfile writes the add-ons of the build.
	tf, err := os.ReadFile("../Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Tasks map[string]struct {
			Cmds []any `yaml:"cmds"`
		} `yaml:"tasks"`
	}
	if err := yaml.Unmarshal(tf, &f); err != nil {
		t.Fatal(err)
	}
	notes := false
	for _, c := range f.Tasks["release:notes"].Cmds {
		if s, ok := c.(string); ok && strings.Contains(s, "ADDONS") && strings.Contains(s, "release-notes.md") {
			notes = true
		}
	}
	if !notes {
		t.Error("release:notes does not add the add-ons of the build to the notes")
	}
}

// The dmg job makes and signs update.json with the secret ZEN_UPDATE_KEY, as a dry run unless a tag started it,
// and publishes nothing from a manual run (specs/app/updates).
func TestReleaseSignsUpdateManifest(t *testing.T) {
	b, err := os.ReadFile("../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{"secrets.ZEN_UPDATE_KEY", "release:update", "startsWith(github.ref, 'refs/tags/') && '0' || '1'", "bin/update.json.sig"} {
		if !strings.Contains(s, want) {
			t.Errorf("release.yml lacks %q", want)
		}
	}
	keys, err := os.ReadFile("update-keys.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(keys), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") && len(l) < 40 {
			t.Errorf("update-keys.txt has a line that is not a key: %q", l)
		}
	}
}

// The Windows command line (specs/packaging/windows, phase 1): release.sh builds
// zenmd_<v>_windows_<arch>.zip with zenmd.exe for both architectures, lists them in
// SHA256SUMS, and the release workflow and Taskfile carry them to the release.
func TestReleaseAttachesWindowsZips(t *testing.T) {
	sh, err := os.ReadFile("cli/release.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"GOOS=windows", "zenmd.exe", "_windows_", ".zip", "SHA256SUMS", "amd64", "arm64"} {
		if !strings.Contains(string(sh), want) {
			t.Errorf("release.sh lacks %q", want)
		}
	}
	wf, err := os.ReadFile("../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(wf), "dist/*.zip") {
		t.Error("the release workflow's cli job does not upload dist/*.zip")
	}
	tf, err := os.ReadFile("../Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"_windows_*.zip", "_windows_{amd64,arm64}.zip"} {
		if !strings.Contains(string(tf), want) {
			t.Errorf("Taskfile.yml lacks %q", want)
		}
	}
}

// The Windows job (specs/packaging/windows item 8): it runs on windows-latest, on
// pull requests, from ci.yml and by hand, and compares its demo export with the Linux one.
func TestWindowsWorkflow(t *testing.T) {
	b, err := os.ReadFile("../.github/workflows/windows.yml")
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		On   map[string]any `yaml:"on"`
		Jobs map[string]struct {
			RunsOn any `yaml:"runs-on"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(b, &wf); err != nil {
		t.Fatal(err)
	}
	for _, ev := range []string{"pull_request", "workflow_call", "workflow_dispatch"} {
		if _, ok := wf.On[ev]; !ok {
			t.Errorf("windows.yml does not run on %s", ev)
		}
	}
	onWindows := false
	for _, j := range wf.Jobs {
		if j.RunsOn == "windows-latest" {
			onWindows = true
		}
	}
	if !onWindows {
		t.Error("no job runs on windows-latest")
	}
	s := string(b)
	for _, want := range []string{"export site examples/demo", "TestSiteCompare", "ZENMD_SITE_LINUX", "go-version-file: go.mod", "actions/checkout@v7", "actions/setup-go@v7"} {
		if !strings.Contains(s, want) {
			t.Errorf("windows.yml lacks %q", want)
		}
	}
	ci, err := os.ReadFile("../.github/workflows/ci.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ci), "uses: ./.github/workflows/windows.yml") {
		t.Error("ci.yml does not call windows.yml")
	}
}

// The windows job builds the MSIX bundle with the signing secrets, signed only (-RequireSigned) when a tag
// started it, and the dmg job publishes what it made (specs/packaging/windows, phase 3).
func TestReleaseBuildsSignedMSIX(t *testing.T) {
	b, err := os.ReadFile("../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Jobs map[string]struct {
			RunsOn string `yaml:"runs-on"`
			If     string `yaml:"if"`
			Needs  any    `yaml:"needs"`
			Steps  []struct {
				Run  string            `yaml:"run"`
				Env  map[string]string `yaml:"env"`
				With map[string]any    `yaml:"with"`
			} `yaml:"steps"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal(b, &wf); err != nil {
		t.Fatal(err)
	}
	win, ok := wf.Jobs["windows"]
	if !ok || win.RunsOn != "windows-latest" {
		t.Fatalf("no windows job on windows-latest: %+v", win)
	}
	built := false
	for _, s := range win.Steps {
		if !strings.Contains(s.Run, "package.ps1") {
			continue
		}
		built = true
		for _, k := range []string{"WINDOWS_CERT_PFX_BASE64", "WINDOWS_CERT_PASSWORD", "WINDOWS_PUBLISHER"} {
			if !strings.Contains(s.Env[k], "secrets."+k) {
				t.Errorf("the build step's %s is %q, want the secret", k, s.Env[k])
			}
		}
		if !strings.Contains(s.Run, "-RequireSigned") || !strings.Contains(s.Env["REQUIRE_SIGNED"], "refs/tags/") {
			t.Error("a tag does not require a signed build")
		}
	}
	if !built {
		t.Fatal("the windows job does not run package.ps1")
	}
	if !strings.Contains(strings.Join(anyList(wf.Jobs["dmg"].Needs), ","), "windows") {
		t.Error("the publishing job does not wait for the windows job")
	}
	// Without any signing secret a tag skips the windows job, and the rest is published; the publishing job still
	// needs every other job to pass, and the windows job too when it ran.
	if win.If != "needs.windows-signing.outputs.build == 'true'" {
		t.Errorf("the windows job runs if %q", win.If)
	}
	for _, want := range []string{"needs.test.result == 'success'", "needs.cli.result == 'success'", "needs.docs.result == 'success'",
		"needs.windows-signing.result == 'success'", "(needs.windows.result == 'success' || needs.windows-signing.outputs.build == 'false')"} {
		if !strings.Contains(wf.Jobs["dmg"].If, want) {
			t.Errorf("the publishing job's condition lacks %q", want)
		}
	}
	tf, err := os.ReadFile("../Taskfile.yml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tf), "Zenmark.appinstaller") || !strings.Contains(string(tf), ".msixbundle") {
		t.Error("release:publish does not upload the MSIX bundle and the App Installer file")
	}
	// The signing inputs are only ever read from secrets, never written in the repository.
	ps, err := os.ReadFile("windows/installer/package.ps1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(ps), "Remove-Item -Force $pfx") {
		t.Error("package.ps1 does not remove the certificate file")
	}
}

func anyList(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, e := range x {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
