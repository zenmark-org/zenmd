package catalog

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/zenmark-org/zenmd/engine/sitetemplates"
)

// Status of one install.
const (
	StatusInstalled = "installed" // a new copy
	StatusUpdated   = "updated"   // an untouched copy replaced in place
	StatusNewCopy   = "new-copy"  // an edited copy kept; the new version is in <id>.new
	StatusUpToDate  = "up-to-date"
)

// LocalSource is the source name recorded for a local archive or folder.
const LocalSource = "local"

// InstallOptions are the choices of an install.
type InstallOptions struct {
	Source string // recorded as the copy's source; "" is "local"
	Force  bool   // allow the same or an older version over the installed one
}

// Result is what an install did to one template.
type Result struct {
	ID, Kind, Version, Path, Status, Note string
}

func (o InstallOptions) source() string {
	if o.Source == "" {
		return LocalSource
	}
	return o.Source
}

// Install writes the checked pack, after the page templates it needs, through
// sitetemplates.InstallFrom: a new copy is written, an untouched one replaced
// in place, an edited one kept with the new version in <id>.new. A page
// template that is already at this version is reported and skipped.
func (p *Prepared) Install(env Env, o InstallOptions) ([]Result, error) {
	if env.TemplatesDir == "" {
		return nil, errors.New("no templates folder")
	}
	var out []Result
	for _, n := range p.Needs {
		r, err := n.installOne(env, InstallOptions{Source: o.Source, Force: o.Force})
		var up sitetemplates.UpToDateError
		if errors.As(err, &up) {
			r = Result{ID: n.ID, Kind: n.Kind, Version: up.Version, Status: StatusUpToDate, Note: err.Error()}
			err = nil
		}
		if err != nil {
			return out, fmt.Errorf("%s: %w", n.ID, err)
		}
		out = append(out, r)
	}
	r, err := p.installOne(env, o)
	if err != nil {
		return out, err
	}
	if len(p.Notes) > 0 {
		r.Note = strings.TrimSpace(r.Note + " " + strings.Join(p.Notes, " "))
	}
	return append([]Result{r}, out...), nil
}

func (p *Prepared) installOne(env Env, o InstallOptions) (Result, error) {
	res, err := sitetemplates.InstallFrom(env.TemplatesDir, p.fsys, p.ID, sitetemplates.Origin{
		Kind: p.Kind, Source: o.source(), Version: p.Version, Force: o.Force,
	})
	if err != nil {
		return Result{}, err
	}
	r := Result{ID: p.ID, Kind: p.Kind, Version: p.Version, Path: res.Path, Status: StatusInstalled}
	switch {
	case res.InPlace:
		r.Status = StatusUpdated
	case strings.HasSuffix(res.Path, ".new"):
		r.Status = StatusNewCopy
		r.Note = "You edited this template, so it was not changed. The new version is in " + res.Path + "."
	}
	return r, nil
}

// InstallArchive checks an archive (against its index entry, when there is
// one) and installs it, and nothing else: the page templates a blueprint names
// come from InstallLocal or from a source.
func InstallArchive(env Env, data []byte, want *Pack, source string) (Result, error) {
	p, err := PrepareArchive(env, data, want)
	if err != nil {
		return Result{}, err
	}
	defer p.Close()
	rs, err := p.Install(env, InstallOptions{Source: source})
	if len(rs) == 0 {
		return Result{}, err
	}
	return rs[0], err
}

// PrepareLocal checks a local .tar.gz or folder, and the page templates its
// blueprint names that lie beside it. All of it is checked before the caller
// installs anything.
func PrepareLocal(env Env, src string) (*Prepared, error) {
	fi, err := os.Stat(src)
	if err != nil {
		return nil, fmt.Errorf("%s: no such file or folder", src)
	}
	var p *Prepared
	if fi.IsDir() {
		p, err = PrepareFolder(env, src)
	} else {
		var data []byte
		if fi.Size() > MaxPacked {
			return nil, errors.New("the archive is larger than 5 MB")
		}
		if data, err = readLimited(src, MaxPacked); err == nil {
			p, err = PrepareArchive(env, data, nil)
		}
	}
	if err != nil {
		return nil, err
	}
	p.src = src
	for _, tid := range p.Requires.Templates {
		if tid == p.ID {
			continue
		}
		found, ok := findBeside(src, fi.IsDir(), tid)
		if !ok {
			p.Notes = append(p.Notes, fmt.Sprintf("The page template %s it names was not found beside it, so it was not installed.", tid))
			continue
		}
		n, err := PrepareLocal(env, found)
		if err == nil && (n.Kind != sitetemplates.KindPage || n.ID != tid) {
			n.Close()
			err = fmt.Errorf("it is not the page template %s", tid)
		}
		if err != nil {
			p.Close()
			return nil, fmt.Errorf("page template %s (%s): %w", tid, found, err)
		}
		p.Needs = append(p.Needs, n)
	}
	return p, nil
}

// InstallLocal is PrepareLocal and Install in one step.
func InstallLocal(env Env, src string, o InstallOptions) ([]Result, error) {
	p, err := PrepareLocal(env, src)
	if err != nil {
		return nil, err
	}
	defer p.Close()
	return p.Install(env, o)
}

func readLimited(p string, max int64) ([]byte, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err == nil && int64(len(b)) > max {
		err = errors.New("the archive is larger than 5 MB")
	}
	return b, err
}

// findBeside looks for the pack of template id tid where a source like src
// would keep it: next to an archive (<id>-<version>.tar.gz, the newest, or a
// folder <id>), next to a folder, or in a pages/ folder beside blueprints/.
func findBeside(src string, srcIsDir bool, tid string) (string, bool) {
	src = filepath.Clean(src)
	here := filepath.Dir(src)
	dirs := []string{here, filepath.Join(here, "pages"), filepath.Join(filepath.Dir(here), "pages")}
	for _, d := range dirs {
		if best := newestArchive(d, tid); best != "" {
			return best, true
		}
		f := filepath.Join(d, tid)
		if filepath.Clean(f) != src {
			if fi, err := os.Stat(filepath.Join(f, sitetemplates.LegacyManifestFile)); err == nil && fi.Mode().IsRegular() {
				return f, true
			}
		}
	}
	return "", false
}

func newestArchive(dir, tid string) string {
	es, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	best, bestV := "", ""
	for _, e := range es {
		n := e.Name()
		v, ok := strings.CutSuffix(strings.TrimPrefix(n, tid+"-"), ".tar.gz")
		if !strings.HasPrefix(n, tid+"-") || !ok || !semverRE.MatchString(v) || !e.Type().IsRegular() {
			continue
		}
		if best == "" || compareVersions(v, bestV) > 0 {
			best, bestV = filepath.Join(dir, n), v
		}
	}
	return best
}

// Installed lists what the install records of the templates folder say was
// installed and still has its copy: its version, its source ("" for a built-in
// one) and whether the copy is still as it was written.
func Installed(env Env) ([]Item, error) {
	if env.TemplatesDir == "" {
		return nil, errors.New("no templates folder")
	}
	var out []Item
	for _, it := range sitetemplates.InstalledItems(env.TemplatesDir) {
		st := StateUpToDate
		if it.Edited || it.HasNew {
			st = StateEdited
		}
		out = append(out, Item{ID: it.ID, Kind: it.Kind, Installed: it.Version, Source: it.Source, State: st})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Kind < out[j].Kind })
	return out, nil
}
