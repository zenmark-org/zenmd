package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/zenmark-org/zenmd/engine/catalog"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/session"
	"github.com/zenmark-org/zenmd/engine/sitetemplates"
	"github.com/zenmark-org/zenmd/internal/cli"
)

// The template catalog in Zenmark (specs/engine/template-catalog, phase 3): the service methods of Settings › Templates and
// New from Blueprint…, and the scheduled check. All of it calls engine/catalog, as zenmd catalog does; nothing here
// decides what is installed.

// EventCatalogChanged (no payload) follows every check and install: the windows read the catalog again.
const EventCatalogChanged = "catalog:changed"

// catalogTickEvery is how often the scheduler looks at the clock; catalog.check says how often it asks the network.
const catalogTickEvery = 30 * time.Minute

// catalogService is the state of the catalog calls. The zero value works; tests set the fields.
type catalogService struct {
	client     *http.Client     // nil: a plain client
	cacheDir   string           // "": <user cache dir>/zen/catalog, as zenmd uses
	now        func() time.Time // nil: time.Now
	windowOpen func() bool      // nil: a window is open when the GUI runs (z.windows)

	checkMu  sync.Mutex // one check at a time
	mu       sync.Mutex
	problems map[string]catalogProblem // by source, from the last check
	stop     chan struct{}
}

type catalogProblem struct {
	reason string
	cached time.Time // the date of the cached catalog that is shown instead; zero when there is none
}

// CatalogItem is one line of Settings › Templates and New from Blueprint…: an installed or available blueprint or page
// template. State is up-to-date, update, edited, available, needs or deleted. Outdated says a newer version fits and
// Update would bring it; HasNew says the new version waits beside an edited copy as <id>.new. Offline says its source could
// not be reached at the last check (only the catalog is cached, so it cannot be installed or updated now).
type CatalogItem struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Installed   string   `json:"installed"`
	Newest      string   `json:"newest"`
	Source      string   `json:"source"`
	State       string   `json:"state"`
	Needs       string   `json:"needs"`
	Changes     string   `json:"changes"`
	Layouts     []string `json:"layouts"`
	Plugins     []string `json:"plugins"`
	Templates   []string `json:"templates"`
	Unsigned    bool     `json:"unsigned"`
	Outdated    bool     `json:"outdated"`
	HasNew      bool     `json:"hasNew"`
	Offline     bool     `json:"offline"`
}

// CatalogSourceInfo is one source of Settings › Templates › Sources. LastChecked and CachedOn are RFC 3339 times ("" for
// none). Problem is why the last check failed or why the source is not used; CachedOn is the date of the cached catalog
// shown instead.
type CatalogSourceInfo struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	Signed      bool   `json:"signed"`
	Off         bool   `json:"off"`
	Official    bool   `json:"official"`
	LastChecked string `json:"lastChecked"`
	Problem     string `json:"problem"`
	CachedOn    string `json:"cachedOn"`
}

// CatalogSourceEdit is a change to catalog.sources: Action is add, remove, on or off. An add needs Key ("ed25519:…") or
// Unsigned; an unsigned one also needs Confirmed, which only the dialog's button sets.
type CatalogSourceEdit struct {
	Action    string `json:"action"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Key       string `json:"key"`
	Unsigned  bool   `json:"unsigned"`
	Confirmed bool   `json:"confirmed"`
}

// CatalogResult is what an install or update did for one template.
type CatalogResult struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Version string `json:"version"`
	Path    string `json:"path"`
	Status  string `json:"status"`
	Note    string `json:"note"`
}

// CatalogChange is one file that differs between your copy and the new version waiting beside it (Show the Changes).
type CatalogChange struct {
	Path   string `json:"path"`
	Status string `json:"status"`
	Diff   string `json:"diff"`
}

func (c *catalogService) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

func (c *catalogService) cache() string {
	if c.cacheDir != "" {
		return c.cacheDir
	}
	if d, err := os.UserCacheDir(); err == nil && d != "" {
		return filepath.Join(d, "zen", "catalog")
	}
	return ""
}

// catalogEnv is what the catalog works with: this Mac's templates folder and cache, and what this build has.
func (z *Zen) catalogEnv() (catalog.Env, error) {
	dir := z.s.Templates().Dir()
	if dir == "" {
		return catalog.Env{}, errors.New("There is no templates folder.")
	}
	env := catalog.Env{TemplatesDir: dir, AppVersion: cli.Version, CacheDir: z.catalog.cache(), Client: z.catalog.client, Now: z.catalog.now}
	for _, l := range builtinLayouts(cli.Version).All() {
		env.Layouts = append(env.Layouts, l.Manifest().ID)
	}
	for _, m := range builtinPlugins().All() {
		env.Plugins = append(env.Plugins, m.ID)
	}
	return env, nil
}

// catalogConfig is config.yml's catalog: settings, read again each call so a hand edit applies at once.
func (z *Zen) catalogConfig() config.CatalogSettings {
	if z.globalPath == "" {
		return config.Default().Catalog()
	}
	return config.Load(z.globalPath, "").Catalog()
}

func (z *Zen) catalogSources() ([]catalog.Source, []string) {
	return catalog.SourcesFromConfig(z.catalogConfig())
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

// catalogItems plans the installed and listed templates over idx.
func (z *Zen) catalogItems(env catalog.Env, idx map[string]*catalog.Index) ([]CatalogItem, error) {
	items, err := catalog.Plan(env, idx)
	if err != nil {
		return nil, err
	}
	hasNew := map[string]bool{}
	for _, it := range sitetemplates.InstalledItems(env.TemplatesDir) {
		if it.HasNew {
			hasNew[it.Kind+"/"+it.ID] = true
		}
	}
	z.catalog.mu.Lock()
	problems := z.catalog.problems
	z.catalog.mu.Unlock()
	out := make([]CatalogItem, 0, len(items))
	for _, it := range items {
		c := CatalogItem{ID: it.ID, Kind: it.Kind, Installed: it.Installed, Newest: it.Newest, Source: it.Source, State: string(it.State),
			Needs: it.Needs, Unsigned: it.Unsigned, HasNew: hasNew[it.Kind+"/"+it.ID],
			Layouts: []string{}, Plugins: []string{}, Templates: []string{}}
		if p := it.Pack; p != nil {
			c.Name, c.Description, c.Changes = p.Name, p.Description, p.Changes
			c.Layouts, c.Plugins, c.Templates = nonNil(p.Requires.Layouts), nonNil(p.Requires.Plugins), nonNil(p.Requires.Templates)
			c.Outdated = (it.State == catalog.StateUpdate || it.State == catalog.StateEdited) && it.Installed != "" && it.Newest != "" && it.Newest != it.Installed && p.Version == it.Newest
		}
		_, c.Offline = problems[it.Source]
		out = append(out, c)
	}
	return out, nil
}

// CatalogItems lists what is installed and what the catalogs last checked list, from the cache: it asks no one.
func (z *Zen) CatalogItems() (r0 []CatalogItem, err error) {
	defer z.logCall("CatalogItems", &err)
	if err := requireFeature("reader"); err != nil {
		return nil, err
	}
	env, err := z.catalogEnv()
	if err != nil {
		return nil, err
	}
	srcs, _ := z.catalogSources()
	idx, errs := catalog.LoadCached(env, srcs)
	z.catalog.mu.Lock()
	if z.catalog.problems == nil {
		z.catalog.problems = map[string]catalogProblem{}
	}
	for _, e := range errs { // a source that is not used at all (no key yet, not https): say why
		var ce *catalog.CheckError
		if errors.As(e, &ce) {
			if _, ok := z.catalog.problems[ce.Source]; !ok {
				z.catalog.problems[ce.Source] = catalogProblem{reason: ce.Err.Error()}
			}
		}
	}
	z.catalog.mu.Unlock()
	return z.catalogItems(env, idx)
}

// CatalogCheck fetches the catalogs now (index.json and its signature, nothing else) and lists the result. A source that
// cannot be reached is not an error of the call: its cached catalog is used and the source says why (CatalogSources).
// It emits catalog:changed.
func (z *Zen) CatalogCheck() (r0 []CatalogItem, err error) {
	defer z.logCall("CatalogCheck", &err)
	if err := requireFeature("reader"); err != nil {
		return nil, err
	}
	return z.checkCatalog(context.Background())
}

func (z *Zen) checkCatalog(ctx context.Context) ([]CatalogItem, error) {
	z.catalog.checkMu.Lock()
	defer z.catalog.checkMu.Unlock()
	env, err := z.catalogEnv()
	if err != nil {
		return nil, err
	}
	srcs, _ := z.catalogSources()
	idx, errs := catalog.Check(ctx, env, srcs)
	problems := map[string]catalogProblem{}
	for _, e := range errs {
		var ce *catalog.CheckError
		if errors.As(e, &ce) {
			p := catalogProblem{reason: ce.Err.Error()}
			if ce.UsedCache {
				p.cached = ce.Cached
			}
			problems[ce.Source] = p
		}
	}
	z.catalog.mu.Lock()
	z.catalog.problems = problems
	z.catalog.mu.Unlock()
	items, err := z.catalogItems(env, idx)
	z.catalogChanged()
	return items, err
}

func (z *Zen) catalogChanged() {
	if z.events != nil {
		z.events.Emit(EventCatalogChanged, nil)
	}
}

// catalogIndex is the catalog to choose from for an install or update: fetched now, as zenmd catalog install does, so that
// the version installed is the one the source lists today. unreachable names the sources that failed (their cached
// catalog is in the map when they have one).
func (z *Zen) catalogIndex(ctx context.Context) (env catalog.Env, idx map[string]*catalog.Index, unreachable map[string]string, err error) {
	if env, err = z.catalogEnv(); err != nil {
		return env, nil, nil, err
	}
	srcs, _ := z.catalogSources()
	idx, errs := catalog.Check(ctx, env, srcs)
	unreachable = map[string]string{}
	for _, e := range errs {
		var ce *catalog.CheckError
		if errors.As(e, &ce) {
			unreachable[ce.Source] = ce.Err.Error()
		}
	}
	if len(idx) == 0 {
		return env, nil, unreachable, errors.New("No catalog could be fetched, and none is cached.")
	}
	return env, idx, unreachable, nil
}

func toResults(rs []catalog.Result) []CatalogResult {
	out := make([]CatalogResult, 0, len(rs))
	for _, r := range rs {
		out = append(out, CatalogResult{ID: r.ID, Kind: r.Kind, Version: r.Version, Path: r.Path, Status: r.Status, Note: r.Note})
	}
	return out
}

// CatalogInstall downloads template id from its catalog and installs it, with the page templates a blueprint needs. The
// click is the consent; nothing is installed otherwise. Emits catalog:changed.
func (z *Zen) CatalogInstall(id string) (r0 []CatalogResult, err error) {
	defer z.logCall("CatalogInstall", &err)
	if err := requireFeature("reader"); err != nil {
		return nil, err
	}
	if z.ro {
		return nil, session.ErrReadOnly
	}
	ctx := context.Background()
	env, idx, down, err := z.catalogIndex(ctx)
	if err != nil {
		return nil, err
	}
	it, err := catalog.ItemFor(env, idx, id, "", "")
	if err != nil {
		return nil, err
	}
	if why, bad := down[it.Source]; bad {
		return nil, fmt.Errorf("Couldn't reach %s (%s), so %s is not installed.", it.Source, why, id)
	}
	res, err := catalog.Install(ctx, env, it, false)
	z.catalogChanged()
	return toResults(res), err
}

// CatalogUpdate installs the newer version of each id: an untouched copy is replaced in place, an edited copy gets <id>.new
// beside it. Emits catalog:changed.
func (z *Zen) CatalogUpdate(ids []string) (r0 []CatalogResult, err error) {
	defer z.logCall("CatalogUpdate", &err)
	if err := requireFeature("reader"); err != nil {
		return nil, err
	}
	if z.ro {
		return nil, session.ErrReadOnly
	}
	ctx := context.Background()
	env, idx, down, err := z.catalogIndex(ctx)
	if err != nil {
		return nil, err
	}
	all, err := catalog.Plan(env, idx)
	if err != nil {
		return nil, err
	}
	var pick []catalog.Item
	for _, id := range ids {
		n := 0
		for _, it := range all {
			if it.ID == id && it.Installed != "" {
				if why, bad := down[it.Source]; bad {
					return nil, fmt.Errorf("Couldn't reach %s (%s), so %s is not updated.", it.Source, why, id)
				}
				pick = append(pick, it)
				n++
			}
		}
		if n == 0 {
			return nil, fmt.Errorf("%s is not installed.", id)
		}
	}
	res, err := catalog.Update(ctx, env, pick, false)
	z.catalogChanged()
	return toResults(res), err
}

// CatalogUseNew makes the new version beside an edited copy the template; yours moves to <id>.old.
func (z *Zen) CatalogUseNew(id string) (err error) {
	defer z.logCall("CatalogUseNew", &err)
	if err := requireFeature("reader"); err != nil {
		return err
	}
	if z.ro {
		return session.ErrReadOnly
	}
	env, err := z.catalogEnv()
	if err != nil {
		return err
	}
	if err := catalog.UseNew(env, id); err != nil {
		return err
	}
	z.catalogChanged()
	return nil
}

// CatalogKeepMine deletes the new version beside an edited copy; this version is not offered again.
func (z *Zen) CatalogKeepMine(id string) (err error) {
	defer z.logCall("CatalogKeepMine", &err)
	if err := requireFeature("reader"); err != nil {
		return err
	}
	if z.ro {
		return session.ErrReadOnly
	}
	env, err := z.catalogEnv()
	if err != nil {
		return err
	}
	if err := catalog.KeepMine(env, id); err != nil {
		return err
	}
	z.catalogChanged()
	return nil
}

// CatalogDiff lists the files that differ between your copy and the new version beside it, with a line diff for text.
func (z *Zen) CatalogDiff(id string) (r0 []CatalogChange, err error) {
	defer z.logCall("CatalogDiff", &err)
	if err := requireFeature("reader"); err != nil {
		return nil, err
	}
	env, err := z.catalogEnv()
	if err != nil {
		return nil, err
	}
	changes, err := catalog.Diff(env, id)
	if err != nil {
		return nil, err
	}
	out := make([]CatalogChange, 0, len(changes))
	for _, c := range changes {
		out = append(out, CatalogChange{Path: c.Path, Status: c.Status, Diff: c.Diff})
	}
	return out, nil
}

// CatalogSources lists the sources of config.yml (and the built-in official one), with when each was last checked and
// why the last check failed, if it did.
func (z *Zen) CatalogSources() (r0 []CatalogSourceInfo, err error) {
	defer z.logCall("CatalogSources", &err)
	if err := requireFeature("reader"); err != nil {
		return nil, err
	}
	env, _ := z.catalogEnv()
	srcs, _ := z.catalogSources()
	z.catalog.mu.Lock()
	problems := z.catalog.problems
	z.catalog.mu.Unlock()
	out := make([]CatalogSourceInfo, 0, len(srcs))
	for _, s := range srcs {
		si := CatalogSourceInfo{Name: s.Name, URL: s.URL, Signed: len(s.Key) > 0, Off: s.Off, Official: s.Official}
		if env.CacheDir != "" {
			si.LastChecked = stamp(catalog.LastChecked(env, s.Name))
		}
		if p, ok := problems[s.Name]; ok && !s.Off {
			si.Problem, si.CachedOn = p.reason, stamp(p.cached)
		}
		out = append(out, si)
	}
	return out, nil
}

// CatalogSetSource adds, removes, turns on or turns off a source in config.yml. An unsigned source is added only with
// Confirmed, which the dialog's button sets after saying that its catalog is not checked by a signature.
func (z *Zen) CatalogSetSource(e CatalogSourceEdit) (r0 []CatalogSourceInfo, err error) {
	defer z.logCall("CatalogSetSource", &err)
	if err := requireFeature("reader"); err != nil {
		return nil, err
	}
	if z.ro {
		return nil, session.ErrReadOnly
	}
	if z.globalPath == "" {
		return nil, errors.New("Zenmark has no settings folder here, so no source can be set.")
	}
	src, err := os.ReadFile(z.globalPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, errors.New("config.yml could not be read.")
	}
	var out []byte
	switch e.Action {
	case "add":
		switch {
		case e.Unsigned && e.Key != "":
			return nil, errors.New("A source has a key or is unsigned, not both.")
		case e.Unsigned && !e.Confirmed:
			return nil, errors.New("Confirm that you trust this source: it has no key, so its catalog cannot be checked by a signature, and its templates are marked Unsigned.")
		case e.Key != "":
			if _, kerr := catalog.ParseKey(e.Key); kerr != nil {
				return nil, kerr
			}
		}
		out, err = config.AddCatalogSource(src, config.CatalogSource{Name: e.Name, URL: e.URL, Key: e.Key, Unsigned: e.Unsigned})
	case "remove":
		out, err = config.RemoveCatalogSource(src, e.Name)
	case "on", "off":
		out, err = config.SetCatalogSourceOff(src, e.Name, e.Action == "off")
	default:
		return nil, errors.New("The action must be add, remove, on or off.")
	}
	if err != nil {
		return nil, err
	}
	if string(out) != string(src) {
		if err := config.WriteAtomic(z.globalPath, out, 0o644); err != nil {
			return nil, err
		}
	}
	z.catalogChanged()
	return z.CatalogSources()
}

// ---- the scheduled check

// catalogLast is when the catalogs were last checked and accepted: the latest of the sources.
func (z *Zen) catalogLast(env catalog.Env, srcs []catalog.Source) time.Time {
	var last time.Time
	for _, s := range srcs {
		if t := catalog.LastChecked(env, s.Name); t.After(last) {
			last = t
		}
	}
	return last
}

// catalogTick is one look at the clock: it checks when catalog.check says a check is due, and only while a window is open.
func (z *Zen) catalogTick() {
	if !hasFeature("reader") {
		return
	}
	open := z.catalog.windowOpen
	if open == nil {
		open = func() bool { return z.windows != nil && z.windows.AnyOpen() }
	}
	if !open() {
		return
	}
	cs := z.catalogConfig()
	env, err := z.catalogEnv()
	if err != nil {
		return
	}
	srcs, _ := catalog.SourcesFromConfig(cs)
	on := false
	for _, s := range srcs {
		on = on || !s.Off
	}
	if !on || !catalog.Due(cs.Check, z.catalogLast(env, srcs), z.catalog.clock()) {
		return
	}
	_, _ = z.checkCatalog(context.Background())
}

// startCatalogSchedule runs catalogTick now and then until the app closes.
func (z *Zen) startCatalogSchedule() {
	z.catalog.mu.Lock()
	if z.catalog.stop != nil {
		z.catalog.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	z.catalog.stop = stop
	z.catalog.mu.Unlock()
	go func() {
		t := time.NewTicker(catalogTickEvery)
		defer t.Stop()
		z.catalogTick()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				z.catalogTick()
			}
		}
	}()
}

func (z *Zen) stopCatalogSchedule() {
	z.catalog.mu.Lock()
	if z.catalog.stop != nil {
		close(z.catalog.stop)
		z.catalog.stop = nil
	}
	z.catalog.mu.Unlock()
}
