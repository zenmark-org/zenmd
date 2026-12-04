// Package installcli links the zenmd command (and its zen alias, which stops
// working in 0.4.0) into a folder on the PATH, or removes those links. The
// Zenmark menu item Install Command Line Tool… and build/darwin/installcli
// (task install) share this code.
//
// It only replaces or removes links that point at Zenmark: into a Zenmark.app
// bundle, at any zenmd executable (a development build), or at the old bin/zen
// of a zen checkout. A different tool called zen or zenmd is left alone.
package installcli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	name  = "zenmd"
	alias = "zen" // removed in 0.4.0
)

// ErrNoApp: the executable to link does not exist.
var ErrNoApp = errors.New("Zenmark.app not found")

// Linker links Target into Dir. Dev is true when Target is a development
// build and not the zenmd of an app bundle.
type Linker struct {
	Dir, Target string
	Dev         bool
}

// Report is what Install or Uninstall did.
type Report struct {
	Linked   []string // "link -> target" lines
	Removed  []string // removed link paths
	Warnings []string // links left alone because they are not Zenmark's
	Err      error    // the first real failure
}

// State is the condition of Dir/zenmd.
type State int

const (
	Absent  State = iota // nothing there
	Ours                 // a link into Zenmark
	Foreign              // a file or link that is not Zenmark's
)

// State classifies Dir/zenmd.
func (l Linker) State() State { return l.state(filepath.Join(l.Dir, name)) }

// Install links zenmd and the zen alias into Dir.
func (l Linker) Install() Report {
	var r Report
	if fi, err := os.Stat(l.Target); err != nil || fi.IsDir() {
		where := l.Target
		if !l.Dev {
			where = filepath.Dir(filepath.Dir(filepath.Dir(l.Target))) // the .app
		}
		r.Err = fmt.Errorf("%w: %s", ErrNoApp, where)
		return r
	}
	if err := os.MkdirAll(l.Dir, 0o755); err != nil {
		r.Err = err
		return r
	}
	fail := func(err error) {
		if r.Err == nil {
			r.Err = err
		}
	}
	for _, n := range []string{name, alias} {
		link := filepath.Join(l.Dir, n)
		switch state := l.state(link); state {
		case Absent, Ours:
			if state == Ours {
				if err := os.Remove(link); err != nil {
					fail(err)
					continue
				}
			}
			if err := os.Symlink(l.Target, link); err != nil {
				fail(err)
				continue
			}
			r.Linked = append(r.Linked, fmt.Sprintf("%s -> %s", link, l.Target))
		default:
			r.Warnings = append(r.Warnings, fmt.Sprintf("%s is not a link into Zenmark.app (another tool?); left alone", link))
		}
	}
	return r
}

// Uninstall removes the links in Dir that are Zenmark's.
func (l Linker) Uninstall() Report {
	var r Report
	names := []string{name, alias}
	states := []State{l.state(filepath.Join(l.Dir, name)), l.state(filepath.Join(l.Dir, alias))} // before removing: zen may point at zenmd
	for i, n := range names {
		link := filepath.Join(l.Dir, n)
		switch states[i] {
		case Ours:
			if err := os.Remove(link); err != nil {
				if r.Err == nil {
					r.Err = err
				}
				continue
			}
			r.Removed = append(r.Removed, link)
		case Foreign:
			r.Warnings = append(r.Warnings, fmt.Sprintf("%s is not a link into Zenmark.app; left alone", link))
		}
	}
	return r
}

// OnPath reports whether dir is one of the folders of pathEnv (a PATH value).
func OnPath(dir, pathEnv string) bool {
	if dir == "" {
		return false
	}
	dir = filepath.Clean(dir)
	for _, p := range filepath.SplitList(pathEnv) {
		if p != "" && filepath.Clean(p) == dir {
			return true
		}
	}
	return false
}

// ProfileLine is the line for the shell profile that puts dir on the PATH.
// A folder inside home is written with $HOME.
func ProfileLine(dir, home string) string {
	if home != "" {
		if rel, err := filepath.Rel(home, dir); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			dir = "$HOME/" + filepath.ToSlash(rel)
		}
	}
	return fmt.Sprintf(`export PATH="%s:$PATH"`, dir)
}

// BundleTarget returns the zenmd inside the app bundle that exe (the running
// executable) belongs to, or false when exe is not in <name>.app/Contents/MacOS
// or has no zenmd beside it.
func BundleTarget(exe string) (string, bool) {
	macos := filepath.Dir(exe)
	contents := filepath.Dir(macos)
	if filepath.Base(macos) != "MacOS" || filepath.Base(contents) != "Contents" || !strings.HasSuffix(filepath.Dir(contents), ".app") {
		return "", false
	}
	t := filepath.Join(macos, name)
	if fi, err := os.Stat(t); err != nil || fi.IsDir() {
		return "", false
	}
	return t, true
}

// Run is the command line of build/darwin/installcli.
//
//	-app /Applications/Zenmark.app -dir /usr/local/bin [-uninstall]
//	-exe bin/zenmd -dir ~/.local/bin   # a development build
func Run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("installcli", flag.ContinueOnError)
	fs.SetOutput(stderr)
	app := fs.String("app", "/Applications/Zenmark.app", "the installed Zenmark.app")
	exe := fs.String("exe", "", "link this executable instead of the one in -app (a development build)")
	dir := fs.String("dir", "/usr/local/bin", "the folder for the links")
	uninstall := fs.Bool("uninstall", false, "remove the links instead")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	target := *exe
	if target == "" {
		target = filepath.Join(*app, "Contents", "MacOS", name)
	}
	if abs, err := filepath.Abs(target); err == nil {
		target = abs
	}
	l := Linker{Dir: *dir, Target: target, Dev: *exe != ""}
	var r Report
	if *uninstall {
		r = l.Uninstall()
	} else {
		r = l.Install()
	}
	for _, s := range r.Linked {
		fmt.Fprintf(stdout, "Linked %s\n", s)
	}
	for _, s := range r.Removed {
		fmt.Fprintf(stdout, "Removed %s\n", s)
	}
	for _, s := range r.Warnings {
		fmt.Fprintf(stderr, "installcli: warning: %s\n", s)
	}
	if r.Err != nil {
		if errors.Is(r.Err, ErrNoApp) {
			fmt.Fprintf(stderr, "installcli: %v. Copy bin/Zenmark.app to /Applications first (or set APP_PATH).\n", r.Err)
		} else {
			fmt.Fprintf(stderr, "installcli: %v\n", r.Err)
		}
		return 1
	}
	return 0
}

// state classifies path: missing, a link into Zenmark.app (possibly through other
// links, such as zen -> zenmd -> the bundle, or dangling), or anything else.
func (l Linker) state(path string) State {
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return Absent
	}
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return Foreign
	}
	for hops := 0; hops < 8; hops++ {
		to, err := os.Readlink(path)
		if err != nil {
			return Foreign
		}
		if !filepath.IsAbs(to) {
			to = filepath.Join(filepath.Dir(path), to)
		}
		to = filepath.Clean(to)
		if l.isZen(to) {
			return Ours
		}
		if fi, err := os.Lstat(to); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			return Foreign
		}
		path = to
	}
	return Foreign
}

// isZen reports whether p is one of Zenmark's executables: inside a Zenmark.app
// bundle, the development executable this run links (or its zen sibling), any
// executable named zenmd (a development build of a checkout; switching between
// it and the app needs no manual rm), or the bin/zen of a zen checkout (the
// development link made before the rename).
func (l Linker) isZen(p string) bool {
	if l.Dev && (p == l.Target || p == filepath.Join(filepath.Dir(l.Target), alias)) {
		return true
	}
	if filepath.Base(p) == name {
		return true
	}
	if dir := filepath.Dir(p); filepath.Base(p) == alias && filepath.Base(dir) == "bin" {
		if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "build", "darwin", "installcli")); err == nil {
			return true
		}
	}
	parts := strings.Split(p, string(filepath.Separator))
	for i := 0; i+3 < len(parts); i++ {
		// Zen.app is the bundle's name before the Zenmark rename: its links are Ours to replace.
		if (strings.EqualFold(parts[i], "Zenmark.app") || strings.EqualFold(parts[i], "Zen.app")) && parts[i+1] == "Contents" && parts[i+2] == "MacOS" {
			return true
		}
	}
	return false
}
