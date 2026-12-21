package app

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zenmark-org/zenmd/engine/catalog"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

// catalogRepo is a catalog server for the tests: an https test server that lists the packs made so far. Its source is
// unsigned (the tests confirm it), so no key is needed.
type catalogRepo struct {
	t    *testing.T
	srv  *httptest.Server
	dir  string
	mu   sync.Mutex
	list []catalog.Pack
	gen  time.Time
	down bool
	hits []string
}

func newCatalogRepo(t *testing.T) *catalogRepo {
	t.Helper()
	r := &catalogRepo{t: t, dir: t.TempDir(), gen: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)}
	r.srv = httptest.NewTLSServer(http.HandlerFunc(r.serve))
	t.Cleanup(r.srv.Close)
	return r
}

func (r *catalogRepo) serve(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hits = append(r.hits, req.URL.Path)
	if r.down {
		http.Error(w, "down", http.StatusServiceUnavailable)
		return
	}
	switch {
	case req.URL.Path == "/index.json":
		b, _, err := catalog.BuildIndex(r.list, "mine", nil)
		if err != nil {
			r.t.Error(err)
		}
		w.Write(r.withGenerated(b))
	case strings.HasPrefix(req.URL.Path, "/packs/"):
		http.ServeFile(w, req, filepath.Join(r.dir, "out", strings.TrimPrefix(req.URL.Path, "/packs/")))
	default:
		http.NotFound(w, req)
	}
}

// withGenerated moves the catalog's time on (BuildIndex stamps now; a later publish must be newer than the last).
func (r *catalogRepo) withGenerated(b []byte) []byte {
	i := strings.Index(string(b), `"generated": "`)
	if i < 0 {
		return b
	}
	s := string(b)
	j := i + len(`"generated": "`)
	k := strings.Index(s[j:], `"`)
	return []byte(s[:j] + r.gen.Format(time.RFC3339) + s[j+k:])
}

// publish packs a page template at version and lists it.
func (r *catalogRepo) publish(id, version, skeleton string) {
	r.t.Helper()
	src := filepath.Join(r.dir, "src", id)
	if err := os.MkdirAll(src, 0o755); err != nil {
		r.t.Fatal(err)
	}
	yml := "id: " + id + "\nname: Name of " + id + "\nversion: " + version + "\ndescription: About " + id + "\nskeleton: |\n  " + skeleton + "\n"
	if err := os.WriteFile(filepath.Join(src, "template.yml"), []byte(yml), 0o644); err != nil {
		r.t.Fatal(err)
	}
	p, err := catalog.PackFolder(src, filepath.Join(r.dir, "out"))
	if err != nil {
		r.t.Fatal(err)
	}
	p.URL = r.srv.URL + "/packs/" + catalog.ArchiveName(p)
	p.Changes = "Changes in " + version
	r.mu.Lock()
	defer r.mu.Unlock()
	var keep []catalog.Pack
	for _, q := range r.list {
		if q.ID != id || q.Version != version {
			keep = append(keep, q)
		}
	}
	r.list = append(keep, p)
	r.gen = r.gen.Add(time.Hour)
}

func (r *catalogRepo) set(f func()) { r.mu.Lock(); f(); r.mu.Unlock() }

func (r *catalogRepo) count() int { r.mu.Lock(); defer r.mu.Unlock(); return len(r.hits) }

// catalogZen is a Zen over temporary settings and cache folders whose catalog client talks to repo.
func catalogZen(t *testing.T, repo *catalogRepo) (*Zen, *sink, string) {
	t.Helper()
	cfg := t.TempDir()
	ev := &sink{}
	z, err := newZen(zenOptions{Registry: plugins.NewRegistry(), GlobalPath: filepath.Join(cfg, "config.yml"), Events: ev, Dialogs: &fakeDialogs{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(z.close)
	z.catalog.client = repo.srv.Client()
	z.catalog.cacheDir = filepath.Join(t.TempDir(), "catalog")
	z.catalog.now = func() time.Time { return time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC) }
	return z, ev, cfg
}

func addRepo(t *testing.T, z *Zen, repo *catalogRepo) {
	t.Helper()
	if _, err := z.CatalogSetSource(CatalogSourceEdit{Action: "add", Name: "mine", URL: repo.srv.URL + "/", Unsigned: true, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
}

func findItem(items []CatalogItem, id string) *CatalogItem {
	for i := range items {
		if items[i].ID == id {
			return &items[i]
		}
	}
	return nil
}

func TestCatalogUnsignedNeedsConfirm(t *testing.T) {
	repo := newCatalogRepo(t)
	z, _, cfg := catalogZen(t, repo)
	_, err := z.CatalogSetSource(CatalogSourceEdit{Action: "add", Name: "mine", URL: repo.srv.URL + "/", Unsigned: true})
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "confirm") {
		t.Fatalf("an unsigned source without the confirmation: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(cfg, "config.yml")); strings.Contains(string(b), "mine") {
		t.Errorf("the source was written: %s", b)
	}
	if _, err := z.CatalogSetSource(CatalogSourceEdit{Action: "add", Name: "plain", URL: "http://x.example/", Unsigned: true, Confirmed: true}); err == nil {
		t.Error("an http address was accepted")
	}
	if _, err := z.CatalogSetSource(CatalogSourceEdit{Action: "add", Name: "bad", URL: repo.srv.URL + "/"}); err == nil {
		t.Error("a source with no key and not unsigned was accepted")
	}
	srcs, err := z.CatalogSetSource(CatalogSourceEdit{Action: "add", Name: "mine", URL: repo.srv.URL + "/", Unsigned: true, Confirmed: true})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, s := range srcs {
		if s.Name == "mine" {
			found = true
			if s.Signed || s.Off || s.Official || s.URL != repo.srv.URL+"/" {
				t.Errorf("source: %+v", s)
			}
		}
	}
	if !found {
		t.Fatalf("sources: %+v", srcs)
	}
}

func TestCatalogSources(t *testing.T) {
	repo := newCatalogRepo(t)
	z, _, _ := catalogZen(t, repo)
	srcs, err := z.CatalogSources()
	if err != nil || len(srcs) != 1 || srcs[0].Name != "official" || !srcs[0].Official {
		t.Fatalf("sources: %+v %v", srcs, err)
	}
	if _, err := z.CatalogSetSource(CatalogSourceEdit{Action: "remove", Name: "official"}); err == nil {
		t.Error("the official source was removed")
	}
	srcs, err = z.CatalogSetSource(CatalogSourceEdit{Action: "off", Name: "official"})
	if err != nil || !srcs[0].Off {
		t.Fatalf("off: %+v %v", srcs, err)
	}
	srcs, _ = z.CatalogSetSource(CatalogSourceEdit{Action: "on", Name: "official"})
	if srcs[0].Off {
		t.Errorf("on: %+v", srcs)
	}
	addRepo(t, z, repo)
	srcs, err = z.CatalogSetSource(CatalogSourceEdit{Action: "remove", Name: "mine"})
	if err != nil || len(srcs) != 1 {
		t.Errorf("remove: %+v %v", srcs, err)
	}
	if _, err := z.CatalogSetSource(CatalogSourceEdit{Action: "frobnicate", Name: "mine"}); err == nil {
		t.Error("an unknown action")
	}
}

func TestCatalogCheckAndItems(t *testing.T) {
	repo := newCatalogRepo(t)
	repo.publish("notes", "1.0.0", "# {{title}}")
	z, ev, _ := catalogZen(t, repo)
	addRepo(t, z, repo)

	// Before a check there is no catalog: CatalogItems reads only the cache and asks no one.
	items, err := z.CatalogItems()
	if err != nil || findItem(items, "notes") != nil || repo.count() != 0 {
		t.Fatalf("before a check: %+v %v hits=%d", items, err, repo.count())
	}
	items, err = z.CatalogCheck()
	if err != nil {
		t.Fatal(err)
	}
	it := findItem(items, "notes")
	if it == nil || it.State != "available" || it.Kind != "page" || it.Newest != "1.0.0" || it.Source != "mine" || !it.Unsigned || it.Name != "Name of notes" || it.Changes != "Changes in 1.0.0" {
		t.Fatalf("notes: %+v", it)
	}
	if !hasEvent(ev, EventCatalogChanged) {
		t.Error("no catalog:changed after a check")
	}
	n := repo.count()
	if strings.Join(repo.hits, " ") != "/index.json" { // unsigned: the index and nothing else
		t.Errorf("requests: %v", repo.hits)
	}
	items, err = z.CatalogItems()
	if err != nil || findItem(items, "notes") == nil || repo.count() != n {
		t.Errorf("from the cache: %+v %v hits=%d", items, err, repo.count())
	}
	srcs, _ := z.CatalogSources()
	for _, s := range srcs {
		if s.Name == "mine" && (s.LastChecked == "" || s.Problem != "") {
			t.Errorf("mine after a check: %+v", s)
		}
	}
}

func TestCatalogInstallUpdateKeepMine(t *testing.T) {
	repo := newCatalogRepo(t)
	repo.publish("notes", "1.0.0", "# {{title}}")
	z, ev, cfg := catalogZen(t, repo)
	addRepo(t, z, repo)
	if _, err := z.CatalogCheck(); err != nil {
		t.Fatal(err)
	}
	res, err := z.CatalogInstall("notes")
	if err != nil || len(res) == 0 || res[0].ID != "notes" {
		t.Fatalf("install: %+v %v", res, err)
	}
	file := filepath.Join(cfg, "templates", "pages", "notes.yml")
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("not installed: %v", err)
	}
	if !hasEvent(ev, EventCatalogChanged) {
		t.Error("no catalog:changed after an install")
	}
	items, _ := z.CatalogItems()
	if it := findItem(items, "notes"); it == nil || it.State != "up-to-date" || it.Installed != "1.0.0" {
		t.Fatalf("after install: %+v", it)
	}
	if _, err := z.CatalogInstall("nosuch"); err == nil {
		t.Error("an unknown id installed")
	}

	// An untouched copy is replaced in place.
	repo.publish("notes", "1.1.0", "# {{title}} again")
	items, _ = z.CatalogCheck()
	if it := findItem(items, "notes"); it == nil || it.State != "update" || !it.Outdated || it.Newest != "1.1.0" || it.HasNew {
		t.Fatalf("update waiting: %+v", it)
	}
	res, err = z.CatalogUpdate([]string{"notes"})
	if err != nil || len(res) != 1 || res[0].Status == "" {
		t.Fatalf("update: %+v %v", res, err)
	}
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), "1.1.0") {
		t.Errorf("not replaced: %s", b)
	}

	// An edited copy is never touched: the new version goes beside it.
	b, _ := os.ReadFile(file)
	if err := os.WriteFile(file, append(b, []byte("# my edit\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	repo.publish("notes", "1.2.0", "# {{title}} third")
	z.CatalogCheck()
	if _, err := z.CatalogUpdate([]string{"notes"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(file); !strings.Contains(string(got), "my edit") {
		t.Fatalf("the edit was lost: %s", got)
	}
	items, _ = z.CatalogItems()
	it := findItem(items, "notes")
	if it == nil || !it.HasNew || it.State != "edited" {
		t.Fatalf("with a .new: %+v", it)
	}
	changes, err := z.CatalogDiff("notes")
	if err != nil || len(changes) == 0 || changes[0].Status != "changed" || changes[0].Diff == "" {
		t.Fatalf("diff: %+v %v", changes, err)
	}
	if err := z.CatalogKeepMine("notes"); err != nil {
		t.Fatal(err)
	}
	items, _ = z.CatalogItems()
	if it := findItem(items, "notes"); it == nil || it.HasNew || it.Outdated {
		t.Errorf("after keep mine: %+v", it)
	}
	if _, err := z.CatalogDiff("notes"); err == nil {
		t.Error("a diff with nothing waiting")
	}
	// A newer version is offered again; use the new one.
	repo.publish("notes", "1.3.0", "# {{title}} fourth")
	z.CatalogCheck()
	z.CatalogUpdate([]string{"notes"})
	if err := z.CatalogUseNew("notes"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); !strings.Contains(string(b), "1.3.0") {
		t.Errorf("not the new version: %s", b)
	}
	if _, err := os.Stat(file + ".old"); err != nil {
		t.Errorf("my copy was not kept as .old: %v", err)
	}
}

func TestCatalogOffline(t *testing.T) {
	repo := newCatalogRepo(t)
	repo.publish("notes", "1.0.0", "# {{title}}")
	z, _, _ := catalogZen(t, repo)
	addRepo(t, z, repo)
	if _, err := z.CatalogCheck(); err != nil {
		t.Fatal(err)
	}
	repo.set(func() { repo.down = true })
	items, err := z.CatalogCheck()
	if err != nil {
		t.Fatalf("a failed check is not an error of the call: %v", err)
	}
	it := findItem(items, "notes")
	if it == nil || !it.Offline || it.State != "available" {
		t.Fatalf("offline item: %+v", it)
	}
	srcs, _ := z.CatalogSources()
	var mine CatalogSourceInfo
	for _, s := range srcs {
		if s.Name == "mine" {
			mine = s
		}
	}
	if mine.Problem == "" || mine.CachedOn == "" {
		t.Errorf("the source says nothing about the failure: %+v", mine)
	}
	if _, err := z.CatalogInstall("notes"); err == nil {
		t.Error("installed while the source is down")
	}
	repo.set(func() { repo.down = false })
	items, _ = z.CatalogCheck()
	if it := findItem(items, "notes"); it == nil || it.Offline {
		t.Errorf("back online: %+v", it)
	}
}

func TestCatalogSchedule(t *testing.T) {
	repo := newCatalogRepo(t)
	repo.publish("notes", "1.0.0", "# {{title}}")
	z, ev, cfg := catalogZen(t, repo)
	addRepo(t, z, repo)
	open := false
	z.catalog.windowOpen = func() bool { return open }

	z.catalogTick()
	if repo.count() != 0 {
		t.Fatalf("checked with no window open: %v", repo.hits)
	}
	open = true
	z.catalogTick()
	if repo.count() == 0 {
		t.Fatal("not checked though due, with a window open")
	}
	if !hasEvent(ev, EventCatalogChanged) {
		t.Error("no catalog:changed after the scheduled check")
	}
	n := repo.count()
	z.catalogTick() // weekly by default, and just checked
	if repo.count() != n {
		t.Errorf("checked again at once: %v", repo.hits)
	}
	z.catalog.now = func() time.Time { return time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC) }
	z.catalogTick()
	if repo.count() == n {
		t.Error("not checked a week later")
	}

	// check: never makes no request.
	if err := os.WriteFile(filepath.Join(cfg, "config.yml"), []byte("catalog:\n  check: never\n  sources:\n    - name: mine\n      url: "+repo.srv.URL+"/\n      unsigned: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	z.catalog.now = func() time.Time { return time.Date(2027, 3, 1, 9, 0, 0, 0, time.UTC) }
	n = repo.count()
	z.catalogTick()
	if repo.count() != n {
		t.Error("checked with check: never")
	}
}

func TestCatalogReadOnly(t *testing.T) {
	repo := newCatalogRepo(t)
	z, _, _ := catalogZen(t, repo)
	z.ro = true
	if _, err := z.CatalogInstall("notes"); err == nil {
		t.Error("install in a read-only app")
	}
	if _, err := z.CatalogSetSource(CatalogSourceEdit{Action: "off", Name: "official"}); err == nil {
		t.Error("a source change in a read-only app")
	}
	if err := z.CatalogKeepMine("notes"); err == nil {
		t.Error("keep mine in a read-only app")
	}
}
