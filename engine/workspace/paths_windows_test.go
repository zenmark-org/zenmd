//go:build windows

package workspace

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func mkws(t *testing.T) (*Workspace, string) {
	t.Helper()
	return fixture(t, map[string]string{"a.md": "# A\n", "sub/b.md": "# B\n"})
}

// Pages and links keep "/"; files on disk use "\".
func TestWindowsRootHasDriveAndPagesKeepSlash(t *testing.T) {
	w, dir := mkws(t)
	if filepath.VolumeName(w.Root()) == "" {
		t.Errorf("the root %q has no drive", w.Root())
	}
	files, err := w.Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.Contains(f, `\`) {
			t.Errorf("page %q has a backslash", f)
		}
	}
	p, err := w.Resolve("sub/b.md")
	if err != nil || p != filepath.Join(w.Root(), "sub", "b.md") {
		t.Errorf("Resolve = %q, %v (dir %s)", p, err, dir)
	}
}

// Resolve rejects .., another drive, drive-relative paths, UNC and rooted paths.
func TestWindowsResolveRefuses(t *testing.T) {
	w, _ := mkws(t)
	for _, rel := range []string{
		`..\x.md`, `../x.md`, `sub/../../x.md`,
		`C:\Windows\win.ini`, `D:\x.md`, `C:x.md`, `c:/x.md`,
		`\\server\share\x.md`, `//server/share/x.md`, `\x.md`, `/x.md`,
		`\\?\C:\Windows\win.ini`,
	} {
		if _, err := w.Resolve(rel); !errors.Is(err, ErrOutside) {
			t.Errorf("Resolve(%q) = %v, want ErrOutside", rel, err)
		}
	}
}

// A colon in a name is an alternate data stream (a.md:secret): refused.
func TestWindowsResolveRefusesStreams(t *testing.T) {
	w, _ := mkws(t)
	for _, rel := range []string{"a.md:secret", "a.md::$DATA", "sub/b.md:x:$DATA", "new.md:s"} {
		if _, err := w.Resolve(rel); !errors.Is(err, ErrOutside) {
			t.Errorf("Resolve(%q) = %v, want ErrOutside", rel, err)
		}
		if _, err := w.Read(rel); err == nil {
			t.Errorf("Read(%q) worked", rel)
		}
		if err := w.Write(rel, []byte("x")); err == nil {
			t.Errorf("Write(%q) worked", rel)
		}
	}
}

// Containment compares case-insensitively: the same folder in another case is
// inside, and a sibling that only shares a prefix is not.
func TestWindowsContainsIgnoresCase(t *testing.T) {
	w, _ := mkws(t)
	if !w.contains(strings.ToUpper(w.Root())) {
		t.Error("the root in upper case is not inside")
	}
	if !w.contains(strings.ToLower(filepath.Join(w.Root(), "Sub", "B.md"))) {
		t.Error("a file in lower case is not inside")
	}
	if w.contains(w.Root() + "x") {
		t.Error("a sibling sharing the prefix is inside")
	}
	if w.contains(filepath.Join(filepath.Dir(w.Root()), "other")) {
		t.Error("a sibling folder is inside")
	}
	// Resolve itself finds a page by a different case.
	if _, err := w.Resolve("SUB/B.MD"); err != nil {
		t.Errorf("Resolve in another case: %v", err)
	}
}

// Another drive is outside, whatever the path after it.
func TestWindowsOtherDriveIsOutside(t *testing.T) {
	w, _ := mkws(t)
	vol := filepath.VolumeName(w.Root())
	other := "Z:"
	if strings.EqualFold(vol, other) {
		other = "Y:"
	}
	if w.contains(other + `\` + strings.TrimPrefix(w.Root(), vol)) {
		t.Error("a path on another drive is inside")
	}
}

// A folder opens by drive path, by UNC path and by \\?\ long path.
func TestWindowsOpenForms(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("# A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	vol := filepath.VolumeName(dir)
	forms := map[string]string{
		"drive":    dir,
		"unc":      `\\localhost\` + strings.TrimSuffix(vol, ":") + `$` + strings.TrimPrefix(dir, vol),
		"verbatim": `\\?\` + dir,
		"slashes":  filepath.ToSlash(dir),
	}
	for name, form := range forms {
		w, err := Open(form)
		if err != nil {
			if name == "unc" {
				t.Logf("administrative share not available: %v", err)
				continue
			}
			t.Errorf("%s: Open(%q): %v", name, form, err)
			continue
		}
		files, _ := w.Files()
		if len(files) != 1 || files[0] != "a.md" {
			t.Errorf("%s: files = %v", name, files)
		}
	}
}

// A path of more than 260 characters opens, reads and writes.
func TestWindowsLongPath(t *testing.T) {
	dir := t.TempDir()
	deep := dir
	for len(deep) < 300 {
		deep = filepath.Join(deep, strings.Repeat("d", 40))
	}
	long := `\\?\` + deep
	if err := os.MkdirAll(long, 0o755); err != nil {
		t.Skipf("long paths are not available: %v", err)
	}
	if err := os.WriteFile(filepath.Join(long, "a.md"), []byte("# Long\n"), 0o644); err != nil {
		t.Skipf("long paths are not available: %v", err)
	}
	w, err := Open(long)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if b, err := w.Read("a.md"); err != nil || string(b) != "# Long\n" {
		t.Errorf("Read = %q, %v", b, err)
	}
	if err := w.Write("b.md", []byte("# B\n")); err != nil {
		t.Errorf("Write: %v", err)
	}
}

// A junction (or a symlink) in the folder that leads outside is refused, as a
// symlink is on Unix.
func TestWindowsJunctionOutsideIsRefused(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.md"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	w, dir := mkws(t)
	link := filepath.Join(dir, "out")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil {
		t.Skipf("no junction: %v %s", err, out)
	}
	for _, rel := range []string{"out/secret.md", "out", "out/new.md"} {
		if _, err := w.Resolve(rel); !errors.Is(err, ErrOutside) {
			t.Errorf("Resolve(%q) = %v, want ErrOutside", rel, err)
		}
	}
	if _, err := w.Read("out/secret.md"); err == nil {
		t.Error("Read followed the junction")
	}
	if err := w.Write("out/new.md", []byte("x")); err == nil {
		t.Error("Write followed the junction")
	}
	if _, err := os.Stat(filepath.Join(outside, "new.md")); err == nil {
		t.Error("a file was written outside")
	}
}

// Short names (PROGRA~1 style) resolve to the long name before the check.
func TestWindowsShortNameIsResolved(t *testing.T) {
	dir := t.TempDir()
	long := filepath.Join(dir, "A Long Folder Name")
	if err := os.MkdirAll(long, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(long, "a.md"), []byte("# A\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	short := filepath.Join(dir, "ALONGF~1")
	if _, err := os.Stat(short); err != nil {
		t.Skip("8.3 names are off on this volume")
	}
	p, err := w.Resolve("ALONGF~1/a.md")
	if err != nil || !strings.EqualFold(p, filepath.Join(w.Root(), "A Long Folder Name", "a.md")) {
		t.Errorf("Resolve = %q, %v", p, err)
	}
}

func TestWindowsPlainPath(t *testing.T) {
	for in, want := range map[string]string{`\\?\C:\a\b`: `C:\a\b`, `\\?\UNC\srv\share\x`: `\\srv\share\x`, `C:\a`: `C:\a`} {
		if got := plainPath(in); got != want {
			t.Errorf("plainPath(%q) = %q, want %q", in, got, want)
		}
	}
}
