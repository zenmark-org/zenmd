package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/zenmark-org/zenmd/engine/releases"
	"github.com/zenmark-org/zenmd/internal/atomicfile"
)

// ReleaseConfig holds the releases: keys of the folder's .zenmd.yml
// (releases.changelog and releases.folder). Both are paths relative to the
// workspace; "" means the key is not set.
type ReleaseConfig struct {
	Changelog string
	Folder    string
}

const (
	defaultChangelog = "CHANGELOG.md"
	defaultReleases  = "releases"
)

// runRelease is `zenmd release import [changelog] [--folder <dir>] [--force] [--dry-run]`:
// one release page for each version of a Keep a Changelog file, and one draft
// for the unreleased changes. It leaves pages edited by hand alone.
func runRelease(args []string, cwd string, stdout, stderr io.Writer, cfg ReleaseConfig) int {
	var rest []string
	var folder string
	var haveFolder, force, dry bool
	var perr error
	for i := 0; i < len(args) && perr == nil; i++ {
		arg := args[i]
		name, val, hasVal := strings.Cut(arg, "=")
		switch {
		case arg == "-h" || arg == "--help":
			fmt.Fprint(stdout, usage)
			return 0
		case name == "--folder":
			switch {
			case hasVal && val != "":
				folder, haveFolder = val, true
			case !hasVal && i+1 < len(args) && args[i+1] != "":
				i++
				folder, haveFolder = args[i], true
			default:
				perr = usageError("--folder needs a value")
			}
		case arg == "--force":
			force = true
		case arg == "--dry-run":
			dry = true
		case strings.HasPrefix(arg, "-") && arg != "-":
			perr = usageError("unknown option " + arg)
		default:
			rest = append(rest, arg)
		}
	}
	if perr != nil {
		return fail(stderr, perr)
	}
	if len(rest) == 0 || rest[0] != "import" {
		return fail(stderr, usageError("zenmd release what? try: zenmd release import [changelog] [--folder <dir>] [--force] [--dry-run]"))
	}
	rest = rest[1:]
	if len(rest) > 1 {
		return fail(stderr, usageError("zenmd release import takes at most one changelog"))
	}

	rootDir := root(cwd)
	// The changelog: the argument (from where zenmd runs), else the config key, else CHANGELOG.md.
	changelog := filepath.Join(rootDir, defaultChangelog)
	switch {
	case len(rest) == 1:
		changelog = absFrom(cwd, rest[0])
	case cfg.Changelog != "":
		changelog = absFrom(rootDir, cfg.Changelog)
	}
	dir := filepath.Join(rootDir, defaultReleases)
	switch {
	case haveFolder:
		dir = absFrom(cwd, folder)
	case cfg.Folder != "":
		dir = absFrom(rootDir, cfg.Folder)
	}
	if err := insideWorkspace(rootDir, dir); err != nil {
		return fail(stderr, fmt.Errorf("%s is not inside %s", displayPath(cwd, dir), rootDir))
	}

	src, err := os.ReadFile(changelog)
	if err != nil {
		return fail(stderr, fmt.Errorf("cannot read the changelog: %v", errors.Unwrap(err)))
	}
	cl, warns := releases.Parse(src)
	for _, w := range warns {
		fmt.Fprintf(stderr, "zenmd: %s: line %d: %s\n", filepath.Base(changelog), w.Line, w.Message)
	}
	if cl.Unreleased == nil && len(cl.Releases) == 0 {
		return fail(stderr, fmt.Errorf("%s has no sections (## [x.y.z] - YYYY-MM-DD or ## [Unreleased])", filepath.Base(changelog)))
	}

	// Links written for the changelog's folder must work from the pages' folder.
	if rc, err1 := filepath.Rel(rootDir, filepath.Dir(changelog)); err1 == nil {
		if rf, err2 := filepath.Rel(rootDir, dir); err2 == nil {
			cl = cl.Relink(releases.RelativeFix(filepath.ToSlash(rc), filepath.ToSlash(rf)))
		}
	}

	existing := map[string][]byte{}
	wanted := []string{releases.UnreleasedPath}
	for _, r := range cl.Releases {
		wanted = append(wanted, releases.PagePath(r.Version))
	}
	for _, name := range wanted {
		p := filepath.Join(dir, name)
		fi, err := os.Lstat(p)
		switch {
		case err != nil:
			continue
		case !fi.Mode().IsRegular():
			existing[name] = []byte{} // a link or a folder: not ours, so it is kept
		default:
			b, err := os.ReadFile(p)
			if err != nil {
				return fail(stderr, err)
			}
			existing[name] = b
		}
	}
	acts := releases.Plan(cl, existing, force)

	say := func(verb, name string) { fmt.Fprintf(stdout, "%s %s\n", verb, name) }
	would := func(v string) string {
		if dry {
			return "would " + v
		}
		return map[string]string{"write": "wrote", "update": "updated", "remove": "removed"}[v]
	}
	var nWrote, nUpdated, nSame, nKept, nRemoved int
	hasUnreleased := cl.HasUnreleased()
	for _, a := range acts {
		p := filepath.Join(dir, a.Path)
		switch a.Kind {
		case releases.Write, releases.Update:
			if !dry {
				if err := writePage(dir, p, a.Data); err != nil {
					return fail(stderr, fmt.Errorf("%s: %v (nothing else was written)", a.Path, err))
				}
			}
			if a.Kind == releases.Write {
				say(would("write"), a.Path)
				nWrote++
			} else {
				say(would("update"), a.Path)
				nUpdated++
			}
		case releases.Unchanged:
			say("unchanged", a.Path)
			nSame++
		case releases.Keep:
			say("kept ("+a.Why+")", a.Path)
			nKept++
			if a.Path == releases.UnreleasedPath {
				hasUnreleased = true
			}
		case releases.Remove:
			if !dry {
				if err := os.Remove(p); err != nil {
					return fail(stderr, fmt.Errorf("%s: %v", a.Path, err))
				}
			}
			say(would("remove"), a.Path)
			nRemoved++
		}
	}

	// The index: the list between the markers, when the index has them.
	indexPath := filepath.Join(dir, "index.md")
	if old, err := os.ReadFile(indexPath); err == nil {
		if out, ok := releases.UpdateIndex(old, releases.IndexList(cl, hasUnreleased)); !ok {
			fmt.Fprintf(stderr, "zenmd: index.md is not updated: add %s and %s where the list of releases goes\n", releases.StartMarker, releases.EndMarker)
		} else if string(out) == string(old) {
			say("unchanged", "index.md")
			nSame++
		} else {
			if !dry {
				if err := writePage(dir, indexPath, out); err != nil {
					return fail(stderr, fmt.Errorf("index.md: %v", err))
				}
			}
			say(would("update"), "index.md")
			nUpdated++
		}
	}

	prefix := ""
	if dry {
		prefix = "dry run, nothing written: "
	}
	fmt.Fprintf(stdout, "%s%d wrote, %d updated, %d unchanged, %d kept, %d removed\n", prefix, nWrote, nUpdated, nSame, nKept, nRemoved)
	return 0
}

// writePage writes a file atomically, keeping the mode of the file it replaces (0644 for a new one).
func writePage(dir, path string, data []byte) error {
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(path); err == nil {
		mode = fi.Mode().Perm()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := atomicfile.Write(path, data); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}

func absFrom(base, p string) string {
	if !filepath.IsAbs(p) {
		p = filepath.Join(base, p)
	}
	return filepath.Clean(p)
}

func displayPath(cwd, p string) string {
	if r, err := filepath.Rel(cwd, p); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	return p
}

// insideWorkspace checks that dir, after links are resolved, is the workspace or below it.
func insideWorkspace(rootDir, dir string) error {
	r, err := resolveExisting(rootDir)
	if err != nil {
		return err
	}
	d, err := resolveExisting(dir)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(r, d)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("outside")
	}
	return nil
}

// resolveExisting resolves the links of the longest part of p that exists and
// puts the rest back, so a folder that is not made yet can be checked.
func resolveExisting(p string) (string, error) {
	p = filepath.Clean(p)
	var tail []string
	for cur := p; ; {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				real = filepath.Join(real, tail[i])
			}
			return real, nil
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", errors.New("no such folder")
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}
