// Package readerfiles says which files of a folder a reader needs (specs/app/reader-copy): the pages and the data
// their blocks read, the files pages refer to, and the pictures and documents. Code, CAD files, builds and
// node_modules are left out unless a page refers to one of them.
//
// Pages are read with the renderer of the app (engine/render), so a link, a picture or a block's file is what the
// page would show: nothing in a code sample counts. Nothing is written and no plugin of the folder runs.
package readerfiles

import (
	"io/fs"
	"log/slog"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/dialects"
	"github.com/zenmark-org/zenmd/engine/layouts"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

// Step is when a file is copied: pages are shown after the first.
type Step int

// The steps, in copy order.
const (
	StepPages      Step = 1 // pages, the data blocks read and the folder's settings
	StepReferenced Step = 2 // other files pages refer to
	StepPictures   Step = 3 // pictures and documents
)

// List is the files a reader needs, folder-relative, slash-separated and sorted.
type List struct {
	Pages      []string `json:"pages"`      // step 1
	Referenced []string `json:"referenced"` // step 2: referred to by pages and not already in step 1 or 3
	Pictures   []string `json:"pictures"`   // step 3
	Skipped    int      `json:"skipped"`    // files left out; folders that are left out are not counted
	Warnings   []string `json:"-"`
}

// maxReferences is the most different files the pages of a folder may refer to.
const maxReferences = 10000

// settingsFiles are the hidden files that are copied, wherever they are.
var settingsFiles = map[string]bool{config.WorkspaceFile: true, config.LegacyWorkspaceFile: true, ".zen-templates.yml": true}

var extensions = map[string]Step{
	".md": StepPages, ".markdown": StepPages,
	".yml": StepPages, ".yaml": StepPages, ".csv": StepPages, ".tsv": StepPages, ".json": StepPages, ".lini": StepPages, ".mmd": StepPages,
	".png": StepPictures, ".jpg": StepPictures, ".jpeg": StepPictures, ".gif": StepPictures, ".webp": StepPictures, ".svg": StepPictures,
	".avif": StepPictures, ".heic": StepPictures, ".pdf": StepPictures,
}

// SkipDir reports whether a folder is left out, with all in it: dot folders, node_modules, vendor and the top-level
// exports folder. atRoot is true for a folder directly in the folder that is read. It is the rule of
// engine/workspace's page scan.
func SkipDir(name string, atRoot bool) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" || (atRoot && name == config.ExportsDir)
}

// leftOut reports whether p is inside a folder that is left out, or is a hidden file that is not a settings file.
func leftOut(p string) bool {
	segs := strings.Split(p, "/")
	for i, s := range segs[:len(segs)-1] {
		if SkipDir(s, i == 0) {
			return true
		}
	}
	name := segs[len(segs)-1]
	return strings.HasPrefix(name, ".") && !settingsFiles[name]
}

// Wanted is the step a file is copied in for its name and place alone; false when only a reference takes it.
func Wanted(p string) (Step, bool) {
	if leftOut(p) {
		return 0, false
	}
	if settingsFiles[path.Base(p)] {
		return StepPages, true
	}
	step, ok := extensions[strings.ToLower(path.Ext(p))]
	return step, ok
}

// Excluded reports whether p matches one of the export.exclude globs, matched as publishing matches them. The
// folder's settings are never excluded.
func Excluded(globs []string, p string) bool {
	if settingsFiles[path.Base(p)] {
		return false
	}
	return slices.ContainsFunc(globs, func(g string) bool { return layouts.Match(g, p) })
}

// IsPage reports whether p is a markdown page by its name.
func IsPage(p string) bool {
	ext := strings.ToLower(path.Ext(p))
	return ext == ".md" || ext == ".markdown"
}

// Option says how pages are read.
type Option func(*scanner)

// WithPlugins also reads the file options and the content of the blocks of these plugins.
func WithPlugins(reg *plugins.Registry) Option { return func(s *scanner) { s.plugins = reg } }

// WithDialects reads the markdown dialects that the folder's config turns on.
func WithDialects(reg *dialects.Registry) Option { return func(s *scanner) { s.dialects = reg } }

// WithConfig is the folder's config.
func WithConfig(cfg *config.Config) Option { return func(s *scanner) { s.config = cfg } }

// files walks fsys and lists its regular files, without entering the folders that are left out. A symlink is not a
// regular file, so none is followed. A folder that cannot be read is a warning, not an end.
func files(fsys fs.FS) (all []string, warnings []string, err error) {
	err = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, werr error) error {
		if werr != nil {
			if p == "." {
				return werr
			}
			warnings = append(warnings, p+": cannot be read")
			return nil
		}
		if d.IsDir() {
			if p != "." && SkipDir(d.Name(), !strings.Contains(p, "/")) {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() {
			all = append(all, p)
		}
		return nil
	})
	return all, warnings, err
}

// Needed lists what a reader needs of the folder fsys. exclude are the folder's export.exclude globs: a file that
// matches one is left out unless a page refers to it.
func Needed(fsys fs.FS, exclude []string, opts ...Option) (List, error) {
	all, warnings, err := files(fsys)
	if err != nil {
		return List{}, err
	}
	present := make(map[string]bool, len(all))
	var pages []string
	for _, p := range all {
		present[p] = true
		if IsPage(p) && !leftOut(p) && !Excluded(exclude, p) {
			pages = append(pages, p)
		}
	}
	refs, capped := newScanner(fsys, opts).follow(pages, func(p string) bool { return present[p] })
	if capped {
		warnings = append(warnings, "pages refer to more than "+strconv.Itoa(maxReferences)+" files; the rest are left out")
	}

	l := List{Pages: []string{}, Referenced: []string{}, Pictures: []string{}, Warnings: warnings}
	for _, p := range all {
		step, wanted := Wanted(p)
		referred := refs[p]
		if wanted && Excluded(exclude, p) {
			wanted = false
			if referred && step != StepPictures {
				step = StepReferenced
			}
		}
		switch {
		case wanted && step == StepPages:
			l.Pages = append(l.Pages, p)
		case step == StepPictures && (wanted || referred):
			l.Pictures = append(l.Pictures, p)
		case referred:
			l.Referenced = append(l.Referenced, p)
		default:
			l.Skipped++
		}
	}
	sort.Strings(l.Pages)
	sort.Strings(l.Referenced)
	sort.Strings(l.Pictures)
	return l, nil
}

// References lists the files the pages refer to, and those the pages among them refer to: link and picture targets,
// a block's file options, a fence's file and includes. The files need not be in fsys, so that the list can be made
// from a copy that has only the pages. A reference that leaves the folder, has a scheme or goes into a folder that
// is left out is not listed.
func References(fsys fs.FS, pages []string, opts ...Option) ([]string, error) {
	refs, capped := newScanner(fsys, opts).follow(pages, func(p string) bool {
		fi, err := fs.Stat(fsys, p)
		return err == nil && fi.Mode().IsRegular()
	})
	if capped {
		slog.Warn("readerfiles: more references than are followed", "most", maxReferences)
	}
	out := make([]string, 0, len(refs))
	for p := range refs {
		out = append(out, p)
	}
	sort.Strings(out)
	return out, nil
}
