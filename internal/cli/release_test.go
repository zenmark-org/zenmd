package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const relLog = `# Changelog

## [Unreleased]

### Added
- Soon ([guide](docs/guide.md)).

## [1.1.0] - 2026-02-01

### Fixed
- A bug.

## [1.0.0] - 2026-01-01

### Added
- First.

[1.0.0]: https://example.com/1.0.0
`

type relResult struct {
	code        int
	out, errOut string
}

func relRun(t *testing.T, cwd string, cfg ReleaseConfig, args ...string) relResult {
	t.Helper()
	var out, errOut bytes.Buffer
	code := runRelease(args, cwd, &out, &errOut, cfg)
	return relResult{code, out.String(), errOut.String()}
}

func relSite(t *testing.T, changelog string) string {
	t.Helper()
	dir := filepath.Join(home(t), "site")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "CHANGELOG.md"), []byte(changelog), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func relRead(t *testing.T, p ...string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(p...))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestReport(t *testing.T) {
	dir := relSite(t, relLog)
	r := relRun(t, dir, ReleaseConfig{}, "import")
	if r.code != 0 {
		t.Fatalf("code %d err %q", r.code, r.errOut)
	}
	for _, want := range []string{"wrote unreleased.md", "wrote v1.1.0.md", "wrote v1.0.0.md", "3 wrote, 0 updated, 0 unchanged, 0 kept, 0 removed"} {
		if !strings.Contains(r.out, want) {
			t.Errorf("output lacks %q:\n%s", want, r.out)
		}
	}
	if got := relRead(t, dir, "releases", "v1.0.0.md"); !strings.Contains(got, "version: \"1.0.0\"") || strings.Contains(got, "example.com/1.0.0") {
		t.Errorf("page:\n%s", got)
	}
	if got := relRead(t, dir, "releases", "unreleased.md"); !strings.Contains(got, "[guide](../docs/guide.md)") {
		t.Errorf("link not rewritten:\n%s", got)
	}

	// Again: nothing changes.
	r = relRun(t, dir, ReleaseConfig{}, "import")
	if r.code != 0 || !strings.Contains(r.out, "unchanged v1.1.0.md") || !strings.Contains(r.out, "0 wrote, 0 updated, 3 unchanged") {
		t.Errorf("second run:\n%s%s", r.out, r.errOut)
	}

	// An edited page is kept and reported; --force rewrites it.
	p := filepath.Join(dir, "releases", "v1.1.0.md")
	os.WriteFile(p, []byte(strings.Replace(relRead(t, p), "- A bug.", "- A bug, my words.", 1)), 0o644)
	r = relRun(t, dir, ReleaseConfig{}, "import")
	if !strings.Contains(r.out, "kept (edited by hand) v1.1.0.md") || !strings.Contains(r.out, "1 kept") || r.code != 0 {
		t.Errorf("kept:\n%s", r.out)
	}
	if !strings.Contains(relRead(t, p), "my words") {
		t.Error("edited page was overwritten")
	}
	r = relRun(t, dir, ReleaseConfig{}, "import", "--force")
	if !strings.Contains(r.out, "updated v1.1.0.md") || strings.Contains(relRead(t, p), "my words") {
		t.Errorf("force:\n%s", r.out)
	}

	// The Unreleased section empties: its page is removed.
	os.WriteFile(filepath.Join(dir, "CHANGELOG.md"), []byte(strings.Replace(relLog, "### Added\n- Soon ([guide](docs/guide.md)).\n", "", 1)), 0o644)
	r = relRun(t, dir, ReleaseConfig{}, "import")
	if !strings.Contains(r.out, "removed unreleased.md") {
		t.Errorf("remove:\n%s", r.out)
	}
	if _, err := os.Stat(filepath.Join(dir, "releases", "unreleased.md")); err == nil {
		t.Error("unreleased.md still there")
	}
}

func TestReportErrors(t *testing.T) {
	dir := relSite(t, "# Changelog\n\nNothing here.\n")
	if r := relRun(t, dir, ReleaseConfig{}, "import"); r.code != 1 || !strings.Contains(r.errOut, "no sections") {
		t.Errorf("no sections: %d %q", r.code, r.errOut)
	}
	if r := relRun(t, dir, ReleaseConfig{}, "import", "missing.md"); r.code != 1 || r.errOut == "" {
		t.Errorf("missing file: %d %q", r.code, r.errOut)
	}
	// Warnings go to stderr and the exit code stays 0.
	dir = relSite(t, "## [1.0.0] - 2026-01-01\n\n### Added\n- a\n\n## [bad] - 2026-01-01\n")
	r := relRun(t, dir, ReleaseConfig{}, "import")
	if r.code != 0 || !strings.Contains(r.errOut, "line 6") || strings.Contains(r.out, "line 6") {
		t.Errorf("warning: %d out %q err %q", r.code, r.out, r.errOut)
	}
	// Usage.
	if r := relRun(t, dir, ReleaseConfig{}); r.code != 2 {
		t.Errorf("no subcommand: %d", r.code)
	}
	if r := relRun(t, dir, ReleaseConfig{}, "import", "--nope"); r.code != 2 {
		t.Errorf("bad flag: %d", r.code)
	}
	if r := relRun(t, dir, ReleaseConfig{}, "import", "a.md", "b.md"); r.code != 2 {
		t.Errorf("two files: %d", r.code)
	}
}

func TestDryRun(t *testing.T) {
	dir := relSite(t, relLog)
	r := relRun(t, dir, ReleaseConfig{}, "import", "--dry-run")
	if r.code != 0 || !strings.Contains(r.out, "would write v1.0.0.md") {
		t.Errorf("%d\n%s%s", r.code, r.out, r.errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, "releases")); err == nil {
		t.Error("--dry-run made the folder")
	}
	// With pages in place, it reports updates and removals and changes nothing.
	relRun(t, dir, ReleaseConfig{}, "import")
	os.WriteFile(filepath.Join(dir, "CHANGELOG.md"), []byte(strings.Replace(strings.Replace(relLog, "- First.", "- First, reworded.", 1), "### Added\n- Soon ([guide](docs/guide.md)).\n", "", 1)), 0o644)
	before := relRead(t, dir, "releases", "v1.0.0.md")
	r = relRun(t, dir, ReleaseConfig{}, "import", "--dry-run")
	if !strings.Contains(r.out, "would update v1.0.0.md") || !strings.Contains(r.out, "would remove unreleased.md") {
		t.Errorf("dry run:\n%s", r.out)
	}
	if relRead(t, dir, "releases", "v1.0.0.md") != before {
		t.Error("--dry-run changed a page")
	}
	if _, err := os.Stat(filepath.Join(dir, "releases", "unreleased.md")); err != nil {
		t.Error("--dry-run removed a page")
	}
}

func TestIndexMarkers(t *testing.T) {
	dir := relSite(t, relLog)
	os.MkdirAll(filepath.Join(dir, "releases"), 0o755)
	idx := filepath.Join(dir, "releases", "index.md")
	os.WriteFile(idx, []byte("---\nlayout: index\n---\n\n<!-- generated: zenmd release import -->\n<!-- end generated -->\n"), 0o644)
	r := relRun(t, dir, ReleaseConfig{}, "import")
	got := relRead(t, idx)
	if !strings.Contains(r.out, "updated index.md") || !strings.Contains(got, "- [Unreleased](unreleased.md)\n- [v1.1.0](v1.1.0.md): 2026-02-01\n- [v1.0.0](v1.0.0.md): 2026-01-01\n<!-- end generated -->") {
		t.Errorf("%s\n%s", r.out, got)
	}
	// Without markers the index is left alone and the run says how.
	os.WriteFile(idx, []byte("# Releases\n"), 0o644)
	r = relRun(t, dir, ReleaseConfig{}, "import")
	if relRead(t, idx) != "# Releases\n" || !strings.Contains(r.errOut, "<!-- generated: zenmd release import -->") {
		t.Errorf("no markers: %q", r.errOut)
	}
}

func TestDefaults(t *testing.T) {
	dir := relSite(t, relLog)
	os.MkdirAll(filepath.Join(dir, "notes"), 0o755)
	os.WriteFile(filepath.Join(dir, "notes", "HISTORY.md"), []byte("## [2.0.0] - 2026-05-05\n\n### Added\n- Two.\n"), 0o644)

	// Config values apply.
	r := relRun(t, dir, ReleaseConfig{Changelog: "notes/HISTORY.md", Folder: "out/rel"}, "import")
	if r.code != 0 || !strings.Contains(r.out, "wrote v2.0.0.md") {
		t.Fatalf("%d\n%s%s", r.code, r.out, r.errOut)
	}
	relRead(t, dir, "out", "rel", "v2.0.0.md")
	// Flags and the argument win.
	r = relRun(t, dir, ReleaseConfig{Changelog: "notes/HISTORY.md", Folder: "out/rel"}, "import", "CHANGELOG.md", "--folder", "other")
	if r.code != 0 {
		t.Fatalf("%d %s", r.code, r.errOut)
	}
	relRead(t, dir, "other", "v1.1.0.md")
	r = relRun(t, dir, ReleaseConfig{}, "import", "--folder=eq")
	relRead(t, dir, "eq", "v1.1.0.md")
	// The built-in defaults: CHANGELOG.md and releases/. Run from a subfolder, they are the workspace's.
	os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("version: 1\n"), 0o644)
	sub := filepath.Join(dir, "notes")
	if r := relRun(t, sub, ReleaseConfig{}, "import"); r.code != 0 {
		t.Fatalf("%d %s", r.code, r.errOut)
	}
	relRead(t, dir, "releases", "v1.0.0.md")
}

func TestFolderOutsideRefused(t *testing.T) {
	dir := relSite(t, relLog)
	os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("version: 1\n"), 0o644)
	outside := t.TempDir()
	for _, args := range [][]string{{"import", "--folder", "../escape"}, {"import", "--folder", outside}} {
		r := relRun(t, dir, ReleaseConfig{}, args...)
		if r.code != 1 || !strings.Contains(r.errOut, "not inside") {
			t.Errorf("%v: %d %q", args, r.code, r.errOut)
		}
	}
	if r := relRun(t, dir, ReleaseConfig{Folder: "../escape"}, "import"); r.code != 1 {
		t.Errorf("config folder: %d", r.code)
	}
	// A symlink out of the workspace is followed before the check.
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Skip("no symlinks")
	}
	if r := relRun(t, dir, ReleaseConfig{}, "import", "--folder", "link/sub"); r.code != 1 || !strings.Contains(r.errOut, "not inside") {
		t.Errorf("symlink: %d %q", r.code, r.errOut)
	}
	entries, _ := os.ReadDir(outside)
	if len(entries) != 0 {
		t.Errorf("wrote outside the workspace: %v", entries)
	}
}

func TestWriteFailureKeepsOld(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores folder permissions")
	}
	dir := relSite(t, relLog)
	relRun(t, dir, ReleaseConfig{}, "import")
	folder := filepath.Join(dir, "releases")
	before := relRead(t, folder, "v1.0.0.md")
	os.WriteFile(filepath.Join(dir, "CHANGELOG.md"), []byte(strings.Replace(relLog, "- First.", "- First, reworded.", 1)), 0o644)
	os.Chmod(folder, 0o555)
	t.Cleanup(func() { os.Chmod(folder, 0o755) })
	r := relRun(t, dir, ReleaseConfig{}, "import")
	if r.code != 1 || r.errOut == "" {
		t.Errorf("%d %q", r.code, r.errOut)
	}
	if relRead(t, folder, "v1.0.0.md") != before {
		t.Error("the old page changed")
	}
	entries, _ := os.ReadDir(folder)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".tmp") {
			t.Errorf("temporary file left: %s", e.Name())
		}
	}
}

func TestImportedPagesCheckClean(t *testing.T) {
	dir := relSite(t, relLog)
	os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("version: 1\n"), 0o644)
	os.MkdirAll(filepath.Join(dir, "docs"), 0o755)
	os.WriteFile(filepath.Join(dir, "docs", "guide.md"), []byte("# Guide\n"), 0o644)
	if r := relRun(t, dir, ReleaseConfig{}, "import"); r.code != 0 {
		t.Fatalf("%d %s", r.code, r.errOut)
	}
	r := run(t, dir, nil, "check", "--severity", "warning")
	// Every line, the unreleased page's included, must be clean.
	for _, l := range strings.Split(strings.TrimSpace(r.stdout), "\n") {
		if l == "" || strings.HasPrefix(l, "Checked ") {
			continue
		}
		t.Errorf("check: %s", l)
	}
	if r.code != 0 {
		t.Errorf("check exit code %d\n%s", r.code, r.stdout)
	}
}

func TestInHelp(t *testing.T) {
	r := run(t, t.TempDir(), nil, "help")
	if !strings.Contains(r.stdout, "zenmd release import") {
		t.Errorf("help does not list zenmd release import:\n%s", r.stdout)
	}
}

func TestOwnChangelog(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "CHANGELOG.md"))
	if err != nil {
		t.Fatal(err)
	}
	dir := relSite(t, string(src))
	r := relRun(t, dir, ReleaseConfig{}, "import")
	if r.code != 0 || r.errOut != "" {
		t.Fatalf("code %d, warnings:\n%s", r.code, r.errOut)
	}
	// Right after a release the Unreleased section is empty, and then there is no unreleased page.
	if !strings.Contains(r.out, "wrote v0.8.0.md") {
		t.Errorf("no page for 0.8.0:\n%s", r.out)
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "releases"))
	if len(entries) < 2 {
		t.Errorf("only %d pages", len(entries))
	}
}

// The releases: key of .zenmd.yml reaches the command through Run.
func TestReleaseConfigKeys(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, ".zenmd.yml"), []byte("version: 1\nreleases:\n  changelog: notes/CHANGES.md\n  folder: docs/rel\n"), 0o644)
	os.MkdirAll(filepath.Join(dir, "notes"), 0o755)
	os.WriteFile(filepath.Join(dir, "notes", "CHANGES.md"), []byte("# Changelog\n\n## [1.0.0] - 2026-01-02\n\n### Added\n\n- First.\n"), 0o644)
	r := run(t, dir, nil, "release", "import")
	if r.code != 0 {
		t.Fatalf("%d %s", r.code, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "docs", "rel", "v1.0.0.md")); err != nil {
		t.Fatalf("page not written where releases.folder says: %v\n%s", err, r.stdout)
	}
}
