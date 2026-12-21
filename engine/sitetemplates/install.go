package sitetemplates

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"github.com/zenmark-org/zenmd/internal/atomicfile"
	"gopkg.in/yaml.v3"
)

// RecordFile records which built-in presets were installed, and in which
// version; it sits in <templates dir>/blueprints and in <templates dir>/pages.
const RecordFile = ".zen-templates.yml"

// record is what an install wrote. Fingerprints are the SHA-256 of what each
// install wrote ("sha256:<hex>"): a copy that still matches is untouched and an
// update may replace it in place. A record from before fingerprints has none,
// and its copies count as edited.
type record struct {
	Installed    map[string]string `yaml:"installed"`
	Fingerprints map[string]string `yaml:"fingerprints,omitempty"`
	Sources      map[string]string `yaml:"sources,omitempty"` // where an id came from (a catalog source); none for the built-in ones
}

func readRecord(folder string) record {
	var r record
	if data, err := os.ReadFile(filepath.Join(folder, RecordFile)); err == nil {
		_ = yaml.Unmarshal(data, &r)
	}
	if r.Installed == nil {
		r.Installed = map[string]string{}
	}
	if r.Fingerprints == nil {
		r.Fingerprints = map[string]string{}
	}
	if r.Sources == nil {
		r.Sources = map[string]string{}
	}
	return r
}

func writeRecord(folder string, r record) error {
	data, err := yaml.Marshal(r)
	if err != nil {
		return err
	}
	head := "# Written by Zenmark: which built-in templates were installed here, in which version,\n# and a fingerprint of what was written (a copy you have not edited can be updated in place).\n# A template that is listed here and was deleted is not installed again.\n"
	return atomicfile.Write(filepath.Join(folder, RecordFile), append([]byte(head), data...))
}

// fingerprintFS is the SHA-256 of a folder's files (their paths and contents,
// in name order), as "sha256:<hex>". Folders themselves are not part of it.
func fingerprintFS(fsys fs.FS) (string, error) {
	h := sha256.New()
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		fmt.Fprintf(h, "%s\x00", p)
		if !d.Type().IsRegular() { // a link or special file: its presence counts
			fmt.Fprintf(h, "%s\x00", d.Type())
			return nil
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%d\x00", len(data))
		h.Write(data)
		return nil
	})
	if err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}

// fingerprintDir is fingerprintFS of a real folder; a link or a missing folder is an error.
func fingerprintDir(dir string) (string, error) {
	fi, err := os.Lstat(dir)
	if err != nil {
		return "", err
	}
	if !fi.IsDir() {
		return "", errors.New(dir + " is not a folder")
	}
	return fingerprintFS(os.DirFS(dir))
}

// fingerprintBytes is the fingerprint of one file.
func fingerprintBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// UpdateResult says what an update did: Path is the copy that was replaced
// (InPlace) or the new copy written beside the user's edited one.
type UpdateResult struct {
	Path    string
	InPlace bool
}

// builtinIDs lists the valid presets of a bundle, sorted.
func builtinIDs(builtins fs.FS) ([]Template, error) {
	list, _ := Builtins(builtins)
	var out []Template
	for _, t := range list {
		if t.Err == "" {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("no built-in templates")
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Install copies the built-in presets that were never installed into
// <dir>/blueprints. A copy that is older than its built-in and still matches the
// fingerprint of its install is updated in place, silently. Any other installed
// template is never overwritten and one the user
// deleted is not installed again (the record remembers). A folder the user
// made with the same name is theirs and is left alone. An error means the
// folder cannot be written; the presets can then be used from the bundle.
func Install(dir string, builtins fs.FS) error {
	sites := BlueprintsDir(dir)
	if err := os.MkdirAll(sites, 0o755); err != nil {
		return err
	}
	list, err := builtinIDs(builtins)
	if err != nil {
		return err
	}
	rec := readRecord(sites)
	changed := false
	for _, t := range list {
		if have, done := rec.Installed[t.ID]; done {
			// A copy nobody edited follows the built-in; an edited one, one
			// without a fingerprint and a deleted one are left alone. The
			// exception is a copy from before fingerprints that is exactly a
			// version zen shipped: nobody edited it, so it follows too, whatever
			// version the record says (an old update wrote <id>.new and moved it on).
			copyPath := filepath.Join(sites, t.ID)
			old := false
			if _, ok := rec.Fingerprints[t.ID]; !ok {
				if cur, err := fingerprintDir(copyPath); err == nil && slices.Contains(shipped[t.ID], cur) {
					rec.Fingerprints[t.ID], old, changed = cur, true, true
				}
			}
			if want, ok := rec.Fingerprints[t.ID]; ok && (old || newer(t.Version, have)) {
				if cur, err := fingerprintDir(copyPath); err == nil && cur == want {
					if fp, err := fingerprintFS(t.fsys); err == nil && replaceTree(t.fsys, copyPath) == nil {
						rec.Installed[t.ID], rec.Fingerprints[t.ID] = t.Version, fp
						slog.Info("blueprint "+t.ID+" updated to "+t.Version+" (your copy was not edited)", "source", "app")
						changed = true
					}
				}
			}
			continue
		}
		dest := filepath.Join(sites, t.ID)
		if _, err := os.Lstat(dest); err == nil {
			continue // the user's own
		}
		if err := copyTree(t.fsys, dest); err != nil {
			return fmt.Errorf("installing %s: %w", t.ID, err)
		}
		rec.Installed[t.ID] = t.Version
		if fp, err := fingerprintFS(t.fsys); err == nil {
			rec.Fingerprints[t.ID] = fp
		}
		changed = true
	}
	if changed || !fileExists(filepath.Join(sites, RecordFile)) {
		return writeRecord(sites, rec)
	}
	return nil
}

func fileExists(p string) bool { _, err := os.Lstat(p); return err == nil }

// Update brings the built-in template id to its newer version. A copy that
// still matches the fingerprint of its install is untouched, and is replaced
// in place. An edited copy (or one whose install recorded no fingerprint) is
// never touched: the new version is written to <dir>/blueprints/<id>.new
// beside it instead.
func Update(dir string, builtins fs.FS, id string) (UpdateResult, error) {
	sites := BlueprintsDir(dir)
	rec := readRecord(sites)
	have, ok := rec.Installed[id]
	if !ok {
		return UpdateResult{}, fmt.Errorf("%q is not a built-in blueprint that was installed here", id)
	}
	var t *Template
	list, _ := Builtins(builtins)
	for i := range list {
		if list[i].ID == id && list[i].Err == "" {
			t = &list[i]
		}
	}
	if t == nil {
		return UpdateResult{}, fmt.Errorf("this zen has no built-in blueprint %q", id)
	}
	if !newer(t.Version, have) {
		return UpdateResult{}, UpToDateError{id, have}
	}
	return InstallFrom(dir, t.fsys, id, Origin{Kind: KindBlueprint, Version: t.Version})
}

// replaceTree replaces the folder dest with a copy of src. The new copy is
// made beside it first, and the old one is put back when the swap fails.
func replaceTree(src fs.FS, dest string) error {
	parent, base := filepath.Dir(dest), filepath.Base(dest)
	staged := filepath.Join(parent, ".tmp-update-"+base)
	old := filepath.Join(parent, ".tmp-old-"+base)
	_ = os.RemoveAll(staged)
	_ = os.RemoveAll(old)
	if err := copyTree(src, staged); err != nil {
		return err
	}
	if err := os.Rename(dest, old); err != nil {
		os.RemoveAll(staged)
		return err
	}
	if err := os.Rename(staged, dest); err != nil {
		_ = os.Rename(old, dest)
		os.RemoveAll(staged)
		return err
	}
	return os.RemoveAll(old)
}

// copyTree copies a template folder to dest through a temporary folder, so a
// failure leaves nothing half done. Files are 0644, folders 0755.
func copyTree(src fs.FS, dest string) error {
	parent := filepath.Dir(dest)
	tmp, err := os.MkdirTemp(parent, ".tmp-install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	err = fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		target := filepath.Join(tmp, filepath.FromSlash(p))
		switch {
		case d.IsDir():
			return os.MkdirAll(target, 0o755)
		case d.Type().IsRegular():
			data, err := fs.ReadFile(src, p)
			if err != nil {
				return err
			}
			return os.WriteFile(target, data, 0o644)
		}
		return nil // links and special files are not copied
	})
	if err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

// The two kinds of template an install can bring.
const (
	KindBlueprint = "blueprint"
	KindPage      = "page"
)

// Origin says where a copy comes from: its Kind, the Source it was found in
// ("" for a built-in one) and its Version. Force allows the same or an older
// version over the installed one.
type Origin struct {
	Kind, Source, Version string
	Force                 bool
}

// UpToDateError is returned when the installed version is the one offered.
type UpToDateError struct{ ID, Version string }

// Error says which template is up to date, and at which version.
func (e UpToDateError) Error() string {
	return fmt.Sprintf("%s is up to date (version %s)", e.ID, e.Version)
}

// InstallFrom installs one template from fsys, the folder of a blueprint
// (blueprint.yml and its files) or of a page template (template.yml), as the
// template id of <dir>/blueprints or <dir>/pages, and records its source and
// version. It is what Update does for a built-in one:
//   - a copy that was never installed (or that was deleted: the record forgives
//     an explicit install) is written;
//   - a copy that still matches the fingerprint of its install is replaced in place;
//   - an edited copy, one without a fingerprint and a folder of the same name that
//     you made are never touched: the new version is written to <id>.new
//     (<id>.yml.new for a page template) beside it.
//
// The same or an older version than the recorded one is an error, unless
// o.Force is set. The caller has checked fsys; nothing is written before this
// function has read it.
func InstallFrom(dir string, fsys fs.FS, id string, o Origin) (UpdateResult, error) {
	if !idRE.MatchString(id) {
		return UpdateResult{}, fmt.Errorf("%q is not a template id", id)
	}
	if !versionRE.MatchString(o.Version) {
		return UpdateResult{}, fmt.Errorf("%q is not a version such as 1.0.0", o.Version)
	}
	var folder, dest string
	var fp string
	var data []byte // a page template's file
	var cur func() (string, bool)
	switch o.Kind {
	case KindBlueprint:
		folder = BlueprintsDir(dir)
		dest = filepath.Join(folder, id)
		var err error
		if fp, err = fingerprintFS(fsys); err != nil {
			return UpdateResult{}, err
		}
		cur = func() (string, bool) { c, err := fingerprintDir(dest); return c, err == nil }
	case KindPage:
		folder = PagesDir(dir)
		dest = filepath.Join(folder, id+".yml")
		b, err := fs.ReadFile(fsys, "template.yml")
		if err != nil {
			return UpdateResult{}, fmt.Errorf("%s: template.yml is missing", id)
		}
		if len(b) > maxPageTemplate {
			return UpdateResult{}, fmt.Errorf("%s: template.yml is too large (more than %d KB)", id, maxPageTemplate/1024)
		}
		data, fp = b, fingerprintBytes(b)
		cur = func() (string, bool) {
			c, ok := readPageFile(dest)
			return fingerprintBytes(c), ok
		}
	default:
		return UpdateResult{}, fmt.Errorf("%q is not a kind of template (blueprint or page)", o.Kind)
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return UpdateResult{}, err
	}
	rec := readRecord(folder)
	have, recorded := rec.Installed[id]
	if recorded && !o.Force {
		switch {
		case have == o.Version:
			return UpdateResult{}, UpToDateError{id, have}
		case newer(have, o.Version):
			return UpdateResult{}, fmt.Errorf("%s %s is older than the installed %s (an older version needs --force)", id, o.Version, have)
		}
	}
	put := func(to string) error { // writes the new version at to
		if o.Kind == KindPage {
			return atomicfile.Write(to, data)
		}
		return copyTree(fsys, to)
	}
	finish := func(res UpdateResult) (UpdateResult, error) {
		rec.Installed[id], rec.Fingerprints[id] = o.Version, fp
		if o.Source != "" {
			rec.Sources[id] = o.Source
		} else {
			delete(rec.Sources, id)
		}
		return res, writeRecord(folder, rec)
	}
	if !fileExists(dest) { // new, or deleted (an explicit install brings it back)
		if err := put(dest); err != nil {
			return UpdateResult{}, fmt.Errorf("installing %s: %w", id, err)
		}
		return finish(UpdateResult{Path: dest})
	}
	if want, ok := rec.Fingerprints[id]; ok && recorded {
		if c, ok := cur(); ok && c == want {
			if o.Kind == KindPage {
				err := atomicfile.Write(dest, data)
				if err != nil {
					return UpdateResult{}, fmt.Errorf("updating %s: %w", id, err)
				}
			} else if err := replaceTree(fsys, dest); err != nil {
				return UpdateResult{}, fmt.Errorf("updating %s: %w", id, err)
			}
			return finish(UpdateResult{Path: dest, InPlace: true})
		}
	}
	newDest := dest + ".new"
	if fileExists(newDest) {
		return UpdateResult{}, fmt.Errorf("%s already exists; compare it with your copy and delete it first", filepath.Base(newDest))
	}
	if err := put(newDest); err != nil {
		return UpdateResult{}, err
	}
	if !recorded { // the user's own: it stays theirs and unrecorded
		return UpdateResult{Path: newDest}, nil
	}
	// The record moves on to the new version, and keeps the fingerprint of the
	// copy the user edited (it matches nothing, so it stays "edited").
	rec.Installed[id] = o.Version
	if o.Source != "" {
		rec.Sources[id] = o.Source
	}
	return UpdateResult{Path: newDest}, writeRecord(folder, rec)
}

// InstalledItem is one id of an install record, as zenmd catalog list shows it.
type InstalledItem struct {
	ID, Kind, Version string
	Source            string // "" for a built-in install
	Edited            bool   // the copy no longer matches its install (or none was recorded)
	HasNew            bool   // an <id>.new is waiting beside it
}

// InstalledItems lists what the records of <dir>/blueprints and <dir>/pages
// say was installed and still has its copy, blueprints first, each sorted by id.
func InstalledItems(dir string) []InstalledItem {
	var out []InstalledItem
	for _, kind := range []string{KindBlueprint, KindPage} {
		folder, ext := BlueprintsDir(dir), ""
		if kind == KindPage {
			folder, ext = PagesDir(dir), ".yml"
		}
		rec := readRecord(folder)
		ids := make([]string, 0, len(rec.Installed))
		for id := range rec.Installed {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			dest := filepath.Join(folder, id+ext)
			if !fileExists(dest) {
				continue // deleted
			}
			it := InstalledItem{ID: id, Kind: kind, Version: rec.Installed[id], Source: rec.Sources[id], HasNew: fileExists(dest + ".new")}
			want, ok := rec.Fingerprints[id]
			var cur string
			if kind == KindPage {
				b, _ := readPageFile(dest)
				cur = fingerprintBytes(b)
			} else {
				cur, _ = fingerprintDir(dest)
			}
			it.Edited = !ok || cur != want
			out = append(out, it)
		}
	}
	return out
}
