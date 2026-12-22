//go:build addon_lini

package lini

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	plugin "github.com/zenmark-org/zenmd/builtins/plugins/lini"
	"github.com/zenmark-org/zenmd/kit/addons"
)

// TestMain keeps the tests off a lini installed on this machine: no real
// ~/.cargo/bin or Homebrew folder is looked at.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "lini-home")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", home)
	os.Setenv("USERPROFILE", home)
	brewDirs = nil
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

// fake writes a shell script named lini into a temp dir and points $ZEN_LINI at
// it. The script gets $body in a shell case on its arguments; $COUNT is a file
// where each run appends its mode.
func fake(t *testing.T, body string) (dir string) {
	t.Helper()
	dir = t.TempDir()
	script := "#!/bin/sh\n" + body
	if err := os.WriteFile(filepath.Join(dir, "lini"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ZEN_LINI", filepath.Join(dir, "lini"))
	resetFound()
	t.Cleanup(resetFound)
	return dir
}

const okSVG = `<svg xmlns="http://www.w3.org/2000/svg"><title>T</title><rect/></svg>`

// counting is a tool that logs each mode to $COUNT (set by the test) and answers all three modes.
func counting(t *testing.T) (countFile string) {
	t.Helper()
	countFile = filepath.Join(t.TempDir(), "count")
	t.Setenv("COUNT_FILE", countFile) // the empty env of a run hides it, so it is baked into the script instead
	fake(t, `case "$*" in
*--version*) echo "lini 1.1.1" ;;
*--check*) cat >/dev/null; echo check >> '`+countFile+`'; echo '{"file":"<stdin>","diagnostics":[{"code":"W001","severity":"warning","message":"odd","span":{"line":3,"col":4}}]}' ;;
*) cat >/dev/null; echo svg "$*" >> '`+countFile+`'; echo '`+okSVG+`' ;;
esac
`)
	return countFile
}

func lines(t *testing.T, f string) []string {
	t.Helper()
	b, _ := os.ReadFile(f)
	s := strings.TrimSpace(string(b))
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func TestRegistered(t *testing.T) {
	var got *addons.Addon
	for _, a := range addons.List() {
		if a.ID == "lini" {
			a := a
			got = &a
		}
	}
	if got == nil || !addons.Has("lini") {
		t.Fatal("the lini add-on did not register")
	}
	if got.Name != "Lini figures" || got.Summary != "Draws Lini figures as SVG when a site is exported, and checks them, with the lini tool" {
		t.Errorf("registered %+v", *got)
	}
}

func TestFindOrder(t *testing.T) {
	onPath := t.TempDir()
	os.WriteFile(filepath.Join(onPath, "lini"), []byte("#!/bin/sh\necho 'lini 1.0.0'\n"), 0o755)
	t.Setenv("PATH", onPath+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("ZEN_LINI", "")
	resetFound()
	p, v, err := Find()
	if err != nil || p != filepath.Join(onPath, "lini") || v != "1.0.0" {
		t.Fatalf("PATH: %q %q %v", p, v, err)
	}
	dir := fake(t, "echo 'lini 1.4.2'\n")
	p, v, err = Find()
	if err != nil || p != filepath.Join(dir, "lini") || v != "1.4.2" {
		t.Fatalf("ZEN_LINI first: %q %q %v", p, v, err)
	}
}

// An app started from the Finder has a short PATH (/usr/bin:/bin:/usr/sbin:/sbin),
// without ~/.cargo/bin where `cargo install lini` puts the tool.
func TestFindOutsideAShortPath(t *testing.T) {
	home := t.TempDir()
	cargo := filepath.Join(home, ".cargo", "bin")
	os.MkdirAll(cargo, 0o755)
	os.WriteFile(filepath.Join(cargo, "lini"), []byte("#!/bin/sh\necho 'lini 1.1.1'\n"), 0o755)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows reads this one
	t.Setenv("PATH", "/usr/bin:/bin:/usr/sbin:/sbin")
	t.Setenv("ZEN_LINI", "")
	resetFound()
	t.Cleanup(resetFound)
	p, v, err := Find()
	if err != nil || p != filepath.Join(cargo, "lini") || v != "1.1.1" {
		t.Fatalf("~/.cargo/bin: %q %q %v", p, v, err)
	}
}

func TestFindVersion(t *testing.T) {
	for _, tc := range []struct {
		out  string
		want bool
	}{{"lini 1.1.1", true}, {"lini 2.0.0", false}, {"lini 0.9.0", false}, {"nonsense", false}} {
		fake(t, "echo '"+tc.out+"'\n")
		t.Setenv("PATH", t.TempDir()) // nothing else to fall back on
		_, _, err := Find()
		if (err == nil) != tc.want {
			t.Errorf("%q: err %v, want ok=%v", tc.out, err, tc.want)
		}
	}
	// not found at all
	t.Setenv("ZEN_LINI", "")
	t.Setenv("PATH", t.TempDir())
	resetFound()
	_, _, err := Find()
	if err == nil || !strings.Contains(err.Error(), "lini not found: install it with `cargo install lini`") {
		t.Errorf("not found: %v", err)
	}
}

func TestFindRunsVersionOnce(t *testing.T) {
	f := filepath.Join(t.TempDir(), "n")
	fake(t, "echo v >> '"+f+"'\necho 'lini 1.1.1'\n")
	for i := 0; i < 3; i++ {
		if _, _, err := Find(); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(lines(t, f)); n != 1 {
		t.Errorf("--version ran %d times", n)
	}
}

func TestRunEnv(t *testing.T) {
	t.Setenv("SECRET_FROM_PAGE", "x")
	t.Setenv("HOME", "/nonexistent-home")
	t.Setenv("USERPROFILE", "/nonexistent-home") // Windows reads this one
	fake(t, `case "$*" in
*--version*) echo "lini 1.1.1" ;;
*) cat >/dev/null; echo "<svg><desc>$(env | grep -v '^_=' | grep -v '^PWD=' | grep -v '^SHLVL=' | sort | tr '\n' ' ')</desc></svg>" ;;
esac
`)
	svg, _, err := Static(context.Background(), "|box| \"A\"", plugin.StaticOptions{})
	if err != nil {
		t.Fatal(err)
	}
	s := string(svg)
	if strings.Contains(s, "SECRET_FROM_PAGE") || strings.Contains(s, "HOME=") {
		t.Errorf("env leaked: %s", s)
	}
	if !strings.Contains(s, "PATH=") {
		t.Errorf("PATH missing: %s", s)
	}
}

func TestRunWorkingDirIsEmpty(t *testing.T) {
	fake(t, `case "$*" in
*--version*) echo "lini 1.1.1" ;;
*) cat >/dev/null; echo "<svg><desc>files=$(ls -A | wc -l | tr -d ' ')</desc></svg>" ;;
esac
`)
	svg, _, err := Static(context.Background(), "x", plugin.StaticOptions{})
	if err != nil || !strings.Contains(string(svg), "files=0") {
		t.Errorf("%s %v", svg, err)
	}
}

func TestNoPageArgs(t *testing.T) {
	f := filepath.Join(t.TempDir(), "args")
	fake(t, `case "$*" in
*--version*) echo "lini 1.1.1" ;;
*--check*) cat >/dev/null; echo "$*" >> '`+f+`'; echo '{"diagnostics":[]}' ;;
*) cat >/dev/null; echo "$*" >> '`+f+`'; echo '`+okSVG+`' ;;
esac
`)
	hostile := "--output /etc/passwd; $(rm -rf /) -o x"
	if _, _, err := Static(context.Background(), hostile, plugin.StaticOptions{Theme: "dark"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Check(context.Background(), hostile); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(lines(t, f), "|")
	if got != "- --format svg --theme dark|- --check --json" {
		t.Errorf("arguments %q", got)
	}
}

func TestStaticArgsNoTheme(t *testing.T) {
	f := counting(t)
	if _, _, err := Static(context.Background(), "a", plugin.StaticOptions{}); err != nil {
		t.Fatal(err)
	}
	if l := lines(t, f); len(l) == 0 || l[0] != "svg - --format svg" {
		t.Errorf("%q", l)
	}
}

func TestRunTimeout(t *testing.T) {
	fake(t, `case "$*" in
*--version*) echo "lini 1.1.1" ;;
*) sleep 30 ;;
esac
`)
	old := timeout
	timeout = 300 * time.Millisecond
	t.Cleanup(func() { timeout = old })
	start := time.Now()
	_, _, err := Static(context.Background(), "x", plugin.StaticOptions{})
	if err == nil || time.Since(start) > 10*time.Second {
		t.Errorf("err %v after %v", err, time.Since(start))
	}
	if timeout != 300*time.Millisecond || defaultTimeout != 10*time.Second {
		t.Errorf("the default timeout is %v", defaultTimeout)
	}
}

func TestOutputCap(t *testing.T) {
	fake(t, `case "$*" in
*--version*) echo "lini 1.1.1" ;;
*) cat >/dev/null; echo '<svg>'; head -c 6000000 /dev/zero | tr '\0' 'a'; echo '</svg>' ;;
esac
`)
	_, _, err := Static(context.Background(), "x", plugin.StaticOptions{})
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("err %v", err)
	}
}

func TestNoSVG(t *testing.T) {
	fake(t, `case "$*" in
*--version*) echo "lini 1.1.1" ;;
*--check*) cat >/dev/null; echo '{"diagnostics":[]}' ;;
*) cat >/dev/null ;;
esac
`)
	svg, _, err := Static(context.Background(), "x", plugin.StaticOptions{})
	if err == nil || svg != nil {
		t.Errorf("%q %v", svg, err)
	}
}

func TestCache(t *testing.T) {
	f := counting(t)
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		svg, diags, err := Static(ctx, "|box| \"A\"", plugin.StaticOptions{})
		if err != nil || len(svg) == 0 || len(diags) != 1 {
			t.Fatal(string(svg), diags, err)
		}
	}
	if d, err := Check(ctx, "|box| \"A\""); err != nil || len(d) != 1 {
		t.Fatal(d, err)
	}
	if got := strings.Join(lines(t, f), ","); got != "svg - --format svg,check" {
		t.Errorf("runs %q: one compile and one check per figure", got)
	}
	// another theme or another source is another run
	Static(ctx, "|box| \"A\"", plugin.StaticOptions{Theme: "dark"})
	Static(ctx, "|box| \"B\"", plugin.StaticOptions{})
	if n := len(lines(t, f)); n != 5 {
		t.Errorf("runs %d, want 5 (the check of a source is shared across themes)", n)
	}
}

func TestCacheConcurrent(t *testing.T) {
	f := counting(t)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); Static(context.Background(), "same", plugin.StaticOptions{}) }()
	}
	wg.Wait()
	if n := len(lines(t, f)); n != 2 {
		t.Errorf("runs %d, want 2 for two identical figures at once", n)
	}
}

func TestCheckDiagnostics(t *testing.T) {
	fake(t, `case "$*" in
*--version*) echo "lini 1.1.1" ;;
*) cat >/dev/null; echo '{"file":"<stdin>","diagnostics":[{"code":"L001","severity":"error","message":"unterminated string literal","span":{"start":6,"end":9,"line":1,"col":7,"endLine":2,"endCol":1}},{"code":"H1","severity":"hint","message":"h","span":{"line":1,"col":1}}]}'; exit 1 ;;
esac
`)
	d, err := Check(context.Background(), "x")
	if err != nil || len(d) != 1 {
		t.Fatalf("%v %v", d, err)
	}
	if d[0] != (plugin.Diagnostic{Code: "L001", Severity: "error", Message: "unterminated string literal", Line: 1, Col: 7}) {
		t.Errorf("%+v", d[0])
	}
}

func TestStaticCompileErrorGivesDiagnostics(t *testing.T) {
	fake(t, `case "$*" in
*--version*) echo "lini 1.1.1" ;;
*--check*) cat >/dev/null; echo '{"diagnostics":[{"code":"P001","severity":"error","message":"expected {","span":{"line":2,"col":3}}]}'; exit 1 ;;
*) cat >/dev/null; echo 'error: nope' >&2; exit 1 ;;
esac
`)
	svg, d, err := Static(context.Background(), "x", plugin.StaticOptions{})
	if err == nil || svg != nil || len(d) != 1 || d[0].Line != 2 || errors.Is(err, plugin.ErrNoTool) {
		t.Errorf("%q %v %v", svg, d, err)
	}
}

func TestNoToolIsErrNoTool(t *testing.T) {
	t.Setenv("ZEN_LINI", "")
	t.Setenv("PATH", t.TempDir())
	resetFound()
	if _, _, err := Static(context.Background(), "x", plugin.StaticOptions{}); !errors.Is(err, plugin.ErrNoTool) {
		t.Errorf("static: %v", err)
	}
	if _, err := Check(context.Background(), "x"); !errors.Is(err, plugin.ErrNoTool) {
		t.Errorf("check: %v", err)
	}
}

func TestCRLFFigure(t *testing.T) {
	fake(t, `case "$*" in
*--version*) echo "lini 1.1.1" ;;
*) cat > /dev/null; echo '`+okSVG+`' ;;
esac
`)
	if svg, _, err := Static(context.Background(), "a\r\nb\r\n", plugin.StaticOptions{}); err != nil || len(svg) == 0 {
		t.Error(err)
	}
}

// A radio-sized figure (60+ parts) is just a bigger stdin: it goes through well within the timeout.
func TestBigSource(t *testing.T) {
	fake(t, `case "$*" in
*--version*) echo "lini 1.1.1" ;;
*) wc -c | tr -d ' ' | sed 's|.*|<svg><desc>&</desc></svg>|' ;;
esac
`)
	var b strings.Builder
	for i := 0; i < 80; i++ {
		fmt.Fprintf(&b, "|box#p%d| \"part %d\"\n", i, i)
	}
	svg, _, err := Static(context.Background(), b.String(), plugin.StaticOptions{})
	if err != nil || !strings.Contains(string(svg), fmt.Sprint(b.Len())) {
		t.Errorf("%s %v", svg, err)
	}
}

func TestCacheBounded(t *testing.T) {
	f := counting(t)
	oe := maxEntries
	maxEntries = 8
	t.Cleanup(func() { maxEntries = oe })
	if oe != 256 || maxBytes != 64<<20 {
		t.Fatalf("limits %d %d", oe, maxBytes)
	}
	ctx := context.Background()
	for i := 0; i < 9; i++ {
		Check(ctx, fmt.Sprintf("fig %d", i))
	}
	n := len(lines(t, f))
	Check(ctx, "fig 8") // recent: cached
	if got := len(lines(t, f)); got != n {
		t.Errorf("a recent figure ran again (%d -> %d)", n, got)
	}
	Check(ctx, "fig 0") // oldest: dropped, runs again
	if got := len(lines(t, f)); got != n+1 {
		t.Errorf("an old figure did not run again (%d -> %d)", n, got)
	}
}

func TestCacheBoundedBytes(t *testing.T) {
	f := counting(t)
	ob := maxBytes
	maxBytes = 3*len(okSVG) + 10 // room for three SVGs
	t.Cleanup(func() { maxBytes = ob })
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		Static(ctx, fmt.Sprintf("fig %d", i), plugin.StaticOptions{})
	}
	svgRuns := func() int {
		n := 0
		for _, l := range lines(t, f) {
			if strings.HasPrefix(l, "svg") {
				n++
			}
		}
		return n
	}
	n := svgRuns()
	Static(ctx, "fig 4", plugin.StaticOptions{})
	if got := svgRuns(); got != n {
		t.Errorf("a recent figure compiled again (%d -> %d)", n, got)
	}
	Static(ctx, "fig 0", plugin.StaticOptions{})
	if got := svgRuns(); got != n+1 {
		t.Errorf("an old figure did not compile again (%d -> %d)", n, got)
	}
}

func TestTimeoutNotCached(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "slept")
	fake(t, `case "$*" in
*--version*) echo "lini 1.1.1" ;;
*--check*) cat >/dev/null; echo '{"diagnostics":[]}' ;;
*) cat >/dev/null; if [ ! -e '`+marker+`' ]; then touch '`+marker+`'; sleep 30; fi; echo '`+okSVG+`' ;;
esac
`)
	old := timeout
	timeout = 300 * time.Millisecond
	t.Cleanup(func() { timeout = old })
	if _, _, err := Static(context.Background(), "x", plugin.StaticOptions{}); err == nil {
		t.Fatal("first call should time out")
	}
	svg, _, err := Static(context.Background(), "x", plugin.StaticOptions{})
	if err != nil || len(svg) == 0 {
		t.Errorf("second call: %q %v", svg, err)
	}
}

func TestCancelledContextNotCached(t *testing.T) {
	counting(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// a caller's own context does not decide the result for everyone
	if svg, _, err := Static(ctx, "x", plugin.StaticOptions{}); err != nil || len(svg) == 0 {
		t.Errorf("%q %v", svg, err)
	}
}

func TestCompileErrorCached(t *testing.T) {
	f := filepath.Join(t.TempDir(), "n")
	fake(t, `case "$*" in
*--version*) echo "lini 1.1.1" ;;
*--check*) cat >/dev/null; echo '{"diagnostics":[{"code":"P001","severity":"error","message":"bad","span":{"line":1,"col":1}}]}'; exit 1 ;;
*) cat >/dev/null; echo svg >> '`+f+`'; echo 'error: bad' >&2; exit 1 ;;
esac
`)
	for i := 0; i < 3; i++ {
		if _, d, err := Static(context.Background(), "bad", plugin.StaticOptions{}); err == nil || len(d) != 1 {
			t.Fatal(d, err)
		}
	}
	if n := len(lines(t, f)); n != 1 {
		t.Errorf("an invalid figure ran %d times", n)
	}
}

// The add-on tells Settings and `zenmd version --verbose` which tool will run.
func TestStatusLine(t *testing.T) {
	var status func() string
	for _, a := range addons.List() {
		if a.ID == "lini" {
			status = a.Status
		}
	}
	if status == nil {
		t.Fatal("the lini add-on has no Status")
	}
	dir := fake(t, "echo 'lini 1.1.1'\n")
	t.Setenv("PATH", t.TempDir())
	want := "lini 1.1.1 at " + filepath.Join(dir, "lini")
	if got := status(); got != want {
		t.Errorf("found: %q, want %q", got, want)
	}
	// Another major version is no tool.
	fake(t, "echo 'lini 2.0.0'\n")
	t.Setenv("PATH", t.TempDir())
	if got := status(); got != "lini not found: install it with cargo install lini" {
		t.Errorf("2.x: %q", got)
	}
	// Not there at all.
	t.Setenv("ZEN_LINI", "")
	t.Setenv("PATH", t.TempDir())
	resetFound()
	if got := status(); got != "lini not found: install it with cargo install lini" {
		t.Errorf("missing: %q", got)
	}
	// One line, no markup.
	if strings.ContainsAny(status(), "\n`") {
		t.Errorf("status has a line break or a backtick: %q", status())
	}
}
