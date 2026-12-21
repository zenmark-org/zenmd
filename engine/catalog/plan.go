package catalog

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/zenmark-org/zenmd/engine/sitetemplates"
	"gopkg.in/yaml.v3"
)

// Statuses of an update that was only planned (--dry-run); the real ones are in install.go.
const (
	StatusWouldUpdate = "would-update"   // an untouched copy would be replaced in place
	StatusWouldKeep   = "would-new-copy" // an edited copy would stay, and the new version go to <id>.new
)

// recorded is the ids the install records name, by kind: it includes the ones whose copy was deleted, which
// sitetemplates.InstalledItems leaves out. (Reading is all this does; the records are written by sitetemplates.)
func recorded(env Env) map[string]map[string]string {
	out := map[string]map[string]string{sitetemplates.KindBlueprint: {}, sitetemplates.KindPage: {}}
	for kind, dir := range map[string]string{sitetemplates.KindBlueprint: sitetemplates.BlueprintsDir(env.TemplatesDir), sitetemplates.KindPage: sitetemplates.PagesDir(env.TemplatesDir)} {
		var r struct {
			Installed map[string]string `yaml:"installed"`
		}
		if b, err := os.ReadFile(filepath.Join(dir, sitetemplates.RecordFile)); err == nil && yaml.Unmarshal(b, &r) == nil {
			for id, v := range r.Installed {
				out[kind][id] = v
			}
		}
	}
	return out
}

func ofKind(packs []Pack, kind string) []Pack {
	var out []Pack
	for _, p := range packs {
		if p.Kind == kind {
			out = append(out, p)
		}
	}
	return out
}

// sourceNames lists the catalogs' names: official first, then the others in name order.
func sourceNames(idx map[string]*Index) []string {
	var names []string
	for n := range idx {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		if (names[i] == OfficialName) != (names[j] == OfficialName) {
			return names[i] == OfficialName
		}
		return names[i] < names[j]
	})
	return names
}

// deps picks, from the same catalog, the page templates a blueprint's pack names.
func deps(env Env, ix *Index, p Pack) (found []Pack, missing []string) {
	if p.Kind != sitetemplates.KindBlueprint {
		return nil, nil
	}
	for _, tid := range p.Requires.Templates {
		if tid == p.ID {
			continue
		}
		if c := Choose(env, ofKind(ix.Packs, sitetemplates.KindPage), tid); c.Best != nil {
			found = append(found, *c.Best)
		} else {
			missing = append(missing, tid)
		}
	}
	return found, missing
}

// Plan lays what is installed beside the catalogs and says, for each template, what can be done. A copy that was
// installed from a source (or that is built in, which counts as the official source at its version) is compared
// with that source's catalog only; the newest version that fits wins. Nothing is fetched.
func Plan(env Env, idx map[string]*Index) ([]Item, error) {
	installed, err := Installed(env)
	if err != nil {
		return nil, err
	}
	keeps := map[string]srcState{}
	keep := func(source, kind, id string) string {
		st, ok := keeps[source]
		if !ok {
			st = readState(env, source)
			keeps[source] = st
		}
		return st.Keep[keepKey(kind, id)]
	}
	var out []Item
	seen := map[string]bool{}
	for _, it := range installed {
		seen[keepKey(it.Kind, it.ID)] = true
		lookup := it.Source
		if lookup == "" {
			lookup = OfficialName
		}
		ix := idx[lookup]
		if ix == nil {
			out = append(out, it)
			continue
		}
		it.Source, it.Unsigned = lookup, ix.Unsigned
		edited := it.State == StateEdited
		ch := Choose(env, ofKind(ix.Packs, it.Kind), it.ID)
		newer := ch.Best != nil && compareVersions(ch.Best.Version, it.Installed) > 0
		switch {
		case newer && keep(lookup, it.Kind, it.ID) != ch.Best.Version:
			it.Newest, it.Pack = ch.Best.Version, ch.Best
			it.deps, it.missing = deps(env, ix, *ch.Best)
			if !edited {
				it.State = StateUpdate
			}
		case ch.Blocked != nil && compareVersions(ch.Blocked.Version, it.Installed) > 0:
			it.Newest, it.Needs = ch.Blocked.Version, ch.Needs
			if !edited {
				it.State = StateNeeds
			}
		default:
			it.Newest = it.Installed
			if ch.Best != nil && !newer { // the entry of this version, for show and search
				it.Pack = ch.Best
			}
		}
		out = append(out, it)
	}
	rec := recorded(env)
	for _, name := range sourceNames(idx) {
		ix := idx[name]
		done := map[string]bool{}
		for _, p := range ix.Packs {
			k := keepKey(p.Kind, p.ID)
			if seen[k] || done[k] {
				continue
			}
			done[k] = true
			ch := Choose(env, ofKind(ix.Packs, p.Kind), p.ID)
			it := Item{ID: p.ID, Kind: p.Kind, Source: name, Unsigned: ix.Unsigned, State: StateAvailable}
			if _, was := rec[p.Kind][p.ID]; was {
				it.State = StateDeleted
			}
			switch {
			case ch.Best != nil:
				it.Newest, it.Pack = ch.Best.Version, ch.Best
				it.deps, it.missing = deps(env, ix, *ch.Best)
			case ch.Blocked != nil:
				it.Newest, it.Pack, it.Needs, it.State = ch.Blocked.Version, ch.Blocked, ch.Needs, StateNeeds
			}
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// ItemFor finds the pack to install for an id: the newest fitting version, or the given one (which must fit too). With
// source "" every catalog is searched, and an id listed by more than one is ambiguous.
func ItemFor(env Env, idx map[string]*Index, id, version, source string) (Item, error) {
	names := sourceNames(idx)
	if source != "" {
		if idx[source] == nil {
			return Item{}, fmt.Errorf("there is no catalog from the source %q (is it on, and has it been checked? zenmd catalog check)", source)
		}
		names = []string{source}
	}
	var found []Item
	var reasons []string
	for _, name := range names {
		ix := idx[name]
		kinds := map[string]bool{}
		for _, p := range ix.Packs {
			if p.ID == id {
				kinds[p.Kind] = true
			}
		}
		for kind := range kinds {
			packs := ofKind(ix.Packs, kind)
			var pick *Pack
			if version == "" {
				ch := Choose(env, packs, id)
				if ch.Best == nil {
					reasons = append(reasons, fmt.Sprintf("%s %s needs %s", id, ch.Blocked.Version, ch.Needs))
					continue
				}
				pick = ch.Best
			} else {
				for i := range packs {
					if packs[i].ID == id && packs[i].Version == version {
						pick = &packs[i]
					}
				}
				if pick == nil {
					reasons = append(reasons, fmt.Sprintf("%s has no version %s in %s", id, version, name))
					continue
				}
				if why := fits(env, pick.Requires); why != "" {
					reasons = append(reasons, fmt.Sprintf("%s %s needs %s", id, version, why))
					continue
				}
			}
			it := Item{ID: id, Kind: kind, Newest: pick.Version, Source: name, Unsigned: ix.Unsigned, State: StateAvailable, Pack: pick}
			it.deps, it.missing = deps(env, ix, *pick)
			found = append(found, it)
		}
	}
	switch {
	case len(found) == 1:
		for _, have := range sitetemplates.InstalledItems(env.TemplatesDir) {
			if have.ID == id && have.Kind == found[0].Kind {
				found[0].Installed = have.Version
			}
		}
		return found[0], nil
	case len(found) > 1:
		var from []string
		for _, f := range found {
			from = append(from, f.Source+" ("+f.Kind+")")
		}
		return Item{}, fmt.Errorf("%s is in more than one catalog: %s; choose one with --source", id, strings.Join(from, ", "))
	case len(reasons) > 0:
		return Item{}, errors.New(strings.Join(reasons, "; "))
	case version != "":
		return Item{}, fmt.Errorf("no template %s version %s in the catalogs", id, version)
	}
	return Item{}, fmt.Errorf("no template %s in the catalogs (zenmd catalog list --available shows what there is)", id)
}

func isDeleted(env Env, kind, id string) bool {
	if _, ok := recorded(env)[kind][id]; !ok {
		return false
	}
	for _, it := range sitetemplates.InstalledItems(env.TemplatesDir) {
		if it.ID == id && it.Kind == kind {
			return false
		}
	}
	return true
}

func installedVersion(env Env, kind, id string) string {
	for _, it := range sitetemplates.InstalledItems(env.TemplatesDir) {
		if it.ID == id && it.Kind == kind {
			return it.Version
		}
	}
	return ""
}

// prepareDownload downloads a pack and checks it against its index entry (size, SHA-256, manifest, archive rules).
func prepareDownload(ctx context.Context, env Env, p Pack) (*Prepared, error) {
	data, err := download(ctx, env, p.URL, p.Size)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", p.ID, p.Version, err)
	}
	pr, err := PrepareArchive(env, data, &p)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", p.ID, p.Version, err)
	}
	return pr, nil
}

// Install downloads the item's pack and the page templates a blueprint names (from the same source), checks all of
// them, and only then writes them through sitetemplates.InstallFrom: a new copy is written, an untouched one is replaced
// in place, an edited one is kept and the new version goes to <id>.new. A template you deleted is brought back.
// The first result is the item itself.
func Install(ctx context.Context, env Env, it Item, force bool) ([]Result, error) {
	switch {
	case it.Pack == nil:
		return nil, fmt.Errorf("%s: there is nothing to install", it.ID)
	case it.State == StateNeeds:
		return nil, fmt.Errorf("%s %s needs %s, so it is not installed", it.ID, it.Newest, it.Needs)
	case len(it.missing) > 0:
		return nil, fmt.Errorf("%s needs the page templates %s, which %s does not list (or none of their versions fits), so nothing was installed", it.ID, strings.Join(it.missing, ", "), it.Source)
	case env.TemplatesDir == "":
		return nil, errors.New("no templates folder")
	}
	main, err := prepareDownload(ctx, env, *it.Pack)
	if err != nil {
		return nil, err
	}
	defer main.Close()
	for _, d := range it.deps {
		if have := installedVersion(env, d.Kind, d.ID); have != "" && !force && compareVersions(have, d.Version) >= 0 {
			continue // as new or newer already: nothing to download
		}
		n, err := prepareDownload(ctx, env, d)
		if err != nil {
			return nil, err
		}
		main.Needs = append(main.Needs, n)
	}
	res, err := main.Install(env, InstallOptions{Source: it.Source, Force: force || isDeleted(env, it.Kind, it.ID)})
	var up sitetemplates.UpToDateError
	if errors.As(err, &up) { // the version is there already: not a failure
		first := Result{ID: it.ID, Kind: it.Kind, Version: up.Version, Status: StatusUpToDate, Note: err.Error()}
		return append([]Result{first}, res...), nil
	}
	return res, err
}

// Update installs the newer version of each item that has one: an untouched copy is replaced in place, an edited
// copy gets <id>.new, and a deleted or up-to-date one is left alone. With dryRun it only says what it would do.
func Update(ctx context.Context, env Env, items []Item, dryRun bool) ([]Result, error) {
	var out []Result
	var errs []error
	for _, it := range items {
		if it.Pack == nil || (it.State != StateUpdate && it.State != StateEdited) || compareVersions(it.Pack.Version, it.Installed) <= 0 {
			continue
		}
		if dryRun {
			dest := templatePath(env, it.Kind, it.ID)
			r := Result{ID: it.ID, Kind: it.Kind, Version: it.Pack.Version, Path: dest, Status: StatusWouldUpdate}
			if it.State == StateEdited {
				r.Path, r.Status = dest+".new", StatusWouldKeep
			}
			out = append(out, r)
			continue
		}
		rs, err := Install(ctx, env, it, false)
		for _, r := range rs {
			if r.Status != StatusUpToDate {
				out = append(out, r)
			}
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", it.ID, err))
		}
	}
	return out, errors.Join(errs...)
}

func templatePath(env Env, kind, id string) string {
	if kind == sitetemplates.KindPage {
		return filepath.Join(sitetemplates.PagesDir(env.TemplatesDir), id+".yml")
	}
	return filepath.Join(sitetemplates.BlueprintsDir(env.TemplatesDir), id)
}

// waiting finds the installed template that has a <id>.new beside it.
func waiting(env Env, id string) (sitetemplates.InstalledItem, string, error) {
	if env.TemplatesDir == "" {
		return sitetemplates.InstalledItem{}, "", errors.New("no templates folder")
	}
	var hits []sitetemplates.InstalledItem
	for _, it := range sitetemplates.InstalledItems(env.TemplatesDir) {
		if it.ID == id && it.HasNew {
			hits = append(hits, it)
		}
	}
	switch len(hits) {
	case 0:
		return sitetemplates.InstalledItem{}, "", fmt.Errorf("there is no new version of %s waiting beside your copy", id)
	case 1:
		return hits[0], templatePath(env, hits[0].Kind, id), nil
	}
	return sitetemplates.InstalledItem{}, "", fmt.Errorf("%s is both a blueprint and a page template and both have a new version waiting; deal with them by hand", id)
}

// UseNew makes <id>.new the template: your copy moves to <id>.old (which must not exist yet), and the record follows,
// so the new copy counts as untouched.
func UseNew(env Env, id string) error {
	it, dest, err := waiting(env, id)
	if err != nil {
		return err
	}
	old, fresh := dest+".old", dest+".new"
	if pathExists(old) {
		return fmt.Errorf("%s already exists; move or delete it first so that your copy is not lost", filepath.Base(old))
	}
	// Check the new copy as an install would, before anything moves.
	src := fresh
	if it.Kind == sitetemplates.KindPage {
		data, err := os.ReadFile(fresh)
		if err != nil {
			return err
		}
		tmp, err := os.MkdirTemp(env.TempDir, "zen-catalog-new-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(tmp)
		if err := os.WriteFile(filepath.Join(tmp, sitetemplates.LegacyManifestFile), data, 0o644); err != nil {
			return err
		}
		src = tmp
	}
	p, err := PrepareFolder(env, src)
	if err != nil {
		return fmt.Errorf("the new copy does not pass the checks: %w", err)
	}
	defer p.Close()
	if p.ID != id || p.Kind != it.Kind {
		return fmt.Errorf("the new copy is %s (%s), not %s", p.ID, p.Kind, id)
	}
	if err := os.Rename(dest, old); err != nil {
		return err
	}
	_, err = sitetemplates.InstallFrom(env.TemplatesDir, p.fsys, id, sitetemplates.Origin{Kind: it.Kind, Source: it.Source, Version: p.Version, Force: true})
	if err != nil {
		_ = os.RemoveAll(dest)
		if rerr := os.Rename(old, dest); rerr != nil {
			return fmt.Errorf("%w (and your copy could not be put back: it is %s)", err, old)
		}
		return err
	}
	return os.RemoveAll(fresh)
}

// KeepMine deletes <id>.new and remembers that version, so it is not offered again; a newer one is.
func KeepMine(env Env, id string) error {
	it, dest, err := waiting(env, id)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(dest + ".new"); err != nil {
		return err
	}
	if env.CacheDir == "" {
		return nil
	}
	source := it.Source
	if source == "" {
		source = OfficialName
	}
	st := readState(env, source)
	if st.Keep == nil {
		st.Keep = map[string]string{}
	}
	st.Keep[keepKey(it.Kind, id)] = it.Version
	return writeState(env, source, st)
}

func pathExists(p string) bool { _, err := os.Lstat(p); return err == nil }
