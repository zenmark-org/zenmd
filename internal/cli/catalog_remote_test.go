package cli

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/zenmark-org/zenmd/engine/catalog"
	"github.com/zenmark-org/zenmd/engine/config"
)

// fakeCat is a signed catalog served over TLS, for the commands that fetch.
type fakeCat struct {
	t     *testing.T
	srv   *httptest.Server
	pub   ed25519.PublicKey
	priv  ed25519.PrivateKey
	mu    sync.Mutex
	files map[string][]byte
	packs []catalog.Pack
	down  bool
	work  string
}

// newFakeCat starts the server, points the CLI's client and cache at it and at temporary folders, and writes
// config.yml with the source "acme" (signed with the server's key) and the official source off.
func newFakeCat(t *testing.T) *fakeCat {
	t.Helper()
	home(t)
	f := &fakeCat{t: t, files: map[string][]byte{}, work: t.TempDir()}
	f.pub, f.priv, _ = ed25519.GenerateKey(rand.Reader)
	f.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		b, ok := f.files[strings.TrimPrefix(r.URL.Path, "/")]
		if f.down || !ok {
			http.Error(w, "no", http.StatusServiceUnavailable)
			return
		}
		w.Write(b)
	}))
	t.Cleanup(f.srv.Close)
	oldClient, oldCache := catalogClient, catalogCacheDir
	catalogClient, catalogCacheDir = f.srv.Client(), filepath.Join(t.TempDir(), "cache")
	t.Cleanup(func() { catalogClient, catalogCacheDir = oldClient, oldCache })
	f.config("acme")
	return f
}

func (f *fakeCat) key() string { return "ed25519:" + base64.StdEncoding.EncodeToString(f.pub) }

// config writes config.yml with the official source off and one source called name.
func (f *fakeCat) config(name string) {
	gp, err := config.GlobalPath()
	if err != nil {
		f.t.Fatal(err)
	}
	writeTo(f.t, gp, "catalog:\n  sources:\n    - name: official\n      off: true\n    - name: "+name+"\n      url: "+f.srv.URL+"/\n      key: \""+f.key()+"\"\n")
}

func (f *fakeCat) page(id, version string) string {
	d := filepath.Join(f.work, "src-page", id+"-"+version, id)
	writeTo(f.t, filepath.Join(d, "template.yml"), "id: "+id+"\nname: Name of "+id+"\nversion: "+version+"\nskeleton: |\n  # {{title}}\n")
	return d
}

func (f *fakeCat) blueprint(id, version, extra string) string {
	d := filepath.Join(f.work, "src", id+"-"+version, id)
	writeTo(f.t, filepath.Join(d, "blueprint.yml"), "id: "+id+"\nname: Name of "+id+"\nversion: "+version+"\ndescription: A test "+id+"\n"+extra)
	writeTo(f.t, filepath.Join(d, "README.md"), "# "+id+" "+version+"\n")
	return d
}

// publish packs a folder, lists it, and rebuilds and signs the index.
func (f *fakeCat) publish(folder, changes string) {
	f.t.Helper()
	out := filepath.Join(f.work, "dist")
	p, err := catalog.PackFolder(folder, out)
	if err != nil {
		f.t.Fatal(err)
	}
	p.Changes = changes
	p.URL = f.srv.URL + "/" + catalog.ArchiveName(p)
	data, err := os.ReadFile(filepath.Join(out, catalog.ArchiveName(p)))
	if err != nil {
		f.t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.files[catalog.ArchiveName(p)] = data
	f.packs = append(f.packs, p)
	idx, sig, err := catalog.BuildIndex(f.packs, "acme", f.priv)
	if err != nil {
		f.t.Fatal(err)
	}
	f.files["index.json"], f.files["index.json.sig"] = idx, sig
}

func (f *fakeCat) setDown(d bool) { f.mu.Lock(); f.down = d; f.mu.Unlock() }

func mustRun(t *testing.T, work string, args ...string) string {
	t.Helper()
	code, out, errOut := runCat(t, work, "", args...)
	if code != 0 {
		t.Fatalf("%v: exit %d\n%s%s", args, code, out, errOut)
	}
	return out
}

func TestCatalogRemoteFlow(t *testing.T) {
	f := newFakeCat(t)
	work := t.TempDir()
	f.publish(f.blueprint("techdocs", "1.0.0", "templates: [how-to]\n"), "First.")
	f.publish(f.page("how-to", "1.0.0"), "")

	// Nothing is fetched until you ask; a first check finds nothing outdated.
	if code, _, _ := runCat(t, work, "", "check"); code != 0 {
		t.Fatalf("check: %d", code)
	}
	out := mustRun(t, work, "list", "--available")
	if !strings.Contains(out, "techdocs") || !strings.Contains(out, "how-to") || !strings.Contains(out, "acme") || !strings.Contains(out, "available") {
		t.Errorf("available:\n%s", out)
	}
	if out = mustRun(t, work, "list", "--installed"); strings.Contains(out, "techdocs") {
		t.Errorf("installed before install:\n%s", out)
	}
	if out = mustRun(t, work, "search", "tech"); !strings.Contains(out, "techdocs") || strings.Contains(out, "how-to") {
		t.Errorf("search:\n%s", out)
	}
	if out = mustRun(t, work, "search", "A", "test"); !strings.Contains(out, "techdocs") {
		t.Errorf("search description:\n%s", out)
	}
	if code, _, _ := runCat(t, work, "", "search", "zzzz"); code != 0 {
		t.Errorf("search with no match: %d", code)
	}
	out = mustRun(t, work, "show", "techdocs")
	if !strings.Contains(out, "1.0.0") || !strings.Contains(out, "First.") || !strings.Contains(out, "how-to") || !strings.Contains(out, "acme") {
		t.Errorf("show:\n%s", out)
	}

	// Install brings the page template it names.
	out = mustRun(t, work, "install", "techdocs")
	if !strings.Contains(out, "techdocs") || !strings.Contains(out, "how-to") {
		t.Errorf("install:\n%s", out)
	}
	tpl := catalogTemplates(t)
	if !exists(filepath.Join(tpl, "blueprints", "techdocs", "blueprint.yml")) || !exists(filepath.Join(tpl, "pages", "how-to.yml")) {
		t.Fatal("not installed")
	}
	if out = mustRun(t, work, "show", "techdocs"); !strings.Contains(out, "blueprint.yml") {
		t.Errorf("show lists the installed files:\n%s", out)
	}
	if code, _, stderr := runCat(t, work, "", "install", "techdocs"); code != 0 || !strings.Contains(stderr+"", "") {
		t.Errorf("second install: %d %s", code, stderr)
	}
	if code, _, stderr := runCat(t, work, "", "install", "nothing-here"); code != 1 || !strings.Contains(stderr, "nothing-here") {
		t.Errorf("unknown id: %d %s", code, stderr)
	}

	// A new version: check exits 10, list --outdated shows it, a dry run changes nothing, update replaces in place.
	f.publish(f.blueprint("techdocs", "1.1.0", "templates: [how-to]\n"), "Second.")
	code, stdout, stderr := runCat(t, work, "", "check")
	if code != ExitUpdateAvailable {
		t.Fatalf("check: %d\n%s%s", code, stdout, stderr)
	}
	if out = mustRun(t, work, "list", "--outdated"); !strings.Contains(out, "techdocs") || !strings.Contains(out, "1.1.0") || strings.Contains(out, "how-to") {
		t.Errorf("outdated:\n%s", out)
	}
	var rows []struct{ ID, Kind, Installed, Newest, Source, State string }
	if err := json.Unmarshal([]byte(mustRun(t, work, "list", "--json")), &rows); err != nil || len(rows) != 2 {
		t.Fatalf("json: %v %+v", err, rows)
	}
	for _, r := range rows {
		if r.ID == "techdocs" && (r.State != "update" || r.Installed != "1.0.0" || r.Newest != "1.1.0" || r.Source != "acme") {
			t.Errorf("row: %+v", r)
		}
	}
	before := readTo(t, filepath.Join(tpl, "blueprints", "techdocs", "blueprint.yml"))
	if out = mustRun(t, work, "update", "--dry-run", "--all"); !strings.Contains(out, "techdocs") || readTo(t, filepath.Join(tpl, "blueprints", "techdocs", "blueprint.yml")) != before {
		t.Errorf("dry run:\n%s", out)
	}
	mustRun(t, work, "update", "techdocs")
	if !strings.Contains(readTo(t, filepath.Join(tpl, "blueprints", "techdocs", "blueprint.yml")), "1.1.0") {
		t.Error("not updated in place")
	}
	if code, _, _ = runCat(t, work, "", "check"); code != 0 {
		t.Errorf("check after update: %d", code)
	}

	// Edited: update writes .new; diff, then use-new keeps yours as .old.
	writeTo(t, filepath.Join(tpl, "blueprints", "techdocs", "README.md"), "mine\n")
	f.publish(f.blueprint("techdocs", "1.2.0", "templates: [how-to]\n"), "Third.")
	if code, _, _ = runCat(t, work, "", "check"); code != ExitUpdateAvailable {
		t.Errorf("check with an edited copy: %d", code)
	}
	out = mustRun(t, work, "update", "--all")
	if !strings.Contains(out, "techdocs.new") || !exists(filepath.Join(tpl, "blueprints", "techdocs.new")) {
		t.Errorf("update of an edited copy:\n%s", out)
	}
	if readTo(t, filepath.Join(tpl, "blueprints", "techdocs", "README.md")) != "mine\n" {
		t.Error("edited copy touched")
	}
	if out = mustRun(t, work, "diff", "techdocs"); !strings.Contains(out, "README.md") || !strings.Contains(out, "-mine") || !strings.Contains(out, "+# techdocs 1.2.0") {
		t.Errorf("diff:\n%s", out)
	}
	mustRun(t, work, "use-new", "techdocs")
	if readTo(t, filepath.Join(tpl, "blueprints", "techdocs.old", "README.md")) != "mine\n" || exists(filepath.Join(tpl, "blueprints", "techdocs.new")) {
		t.Error("use-new")
	}
	if code, _, _ = runCat(t, work, "", "check"); code != 0 {
		t.Errorf("check after use-new: %d", code)
	}

	// Keep mine.
	writeTo(t, filepath.Join(tpl, "blueprints", "techdocs", "README.md"), "mine again\n")
	f.publish(f.blueprint("techdocs", "1.3.0", "templates: [how-to]\n"), "Fourth.")
	mustRun(t, work, "update", "techdocs")
	mustRun(t, work, "keep-mine", "techdocs")
	if exists(filepath.Join(tpl, "blueprints", "techdocs.new")) {
		t.Error("keep-mine left .new")
	}
	if code, _, _ = runCat(t, work, "", "update", "--all"); code != 0 || exists(filepath.Join(tpl, "blueprints", "techdocs.new")) {
		t.Error("1.3.0 offered again")
	}
	if code, _, _ = runCat(t, work, "", "check"); code != 0 {
		t.Errorf("check after keep-mine: %d", code)
	}
	for _, args := range [][]string{{"use-new", "techdocs"}, {"keep-mine", "techdocs"}, {"diff", "techdocs"}, {"use-new", "nope"}} {
		if code, _, _ := runCat(t, work, "", args...); code != 1 {
			t.Errorf("%v with nothing waiting: %d", args, code)
		}
	}
}

func readTo(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func TestCatalogInstallVersionAndSource(t *testing.T) {
	f := newFakeCat(t)
	work := t.TempDir()
	f.publish(f.blueprint("techdocs", "1.0.0", ""), "")
	f.publish(f.blueprint("techdocs", "1.1.0", ""), "")
	tpl := catalogTemplates(t)
	mustRun(t, work, "check")
	mustRun(t, work, "install", "techdocs@1.0.0")
	if !strings.Contains(readTo(t, filepath.Join(tpl, "blueprints", "techdocs", "blueprint.yml")), "1.0.0") {
		t.Error("techdocs@1.0.0")
	}
	if code, _, stderr := runCat(t, work, "", "install", "techdocs@0.9.0"); code != 1 || !strings.Contains(stderr, "0.9.0") {
		t.Errorf("a version that is not listed: %d %s", code, stderr)
	}
	mustRun(t, work, "update", "techdocs")
	// A lower version needs --force.
	if code, _, stderr := runCat(t, work, "", "install", "techdocs@1.0.0"); code != 1 || !strings.Contains(stderr, "older") {
		t.Errorf("lower: %d %s", code, stderr)
	}
	mustRun(t, work, "install", "techdocs@1.0.0", "--force")
	if !strings.Contains(readTo(t, filepath.Join(tpl, "blueprints", "techdocs", "blueprint.yml")), "1.0.0") {
		t.Error("--force")
	}
	mustRun(t, work, "install", "--source", "acme", "techdocs@1.1.0")
	if code, _, stderr := runCat(t, work, "", "install", "--source", "other", "techdocs"); code != 1 || !strings.Contains(stderr, "other") {
		t.Errorf("unknown source: %d %s", code, stderr)
	}
}

// Behaviour 7: a failed check uses the cache and says so; with no cache it fails.
func TestCatalogCheckFallsBackToCache(t *testing.T) {
	f := newFakeCat(t)
	work := t.TempDir()
	f.publish(f.blueprint("techdocs", "1.0.0", ""), "")
	if code, _, stderr := runCat(t, work, "", "list", "--available"); code != 1 || !strings.Contains(stderr, "zenmd catalog check") {
		t.Errorf("no cache yet: %d %s", code, stderr)
	}
	mustRun(t, work, "check")
	f.setDown(true)
	code, _, stderr := runCat(t, work, "", "check")
	if code != 0 || !strings.Contains(stderr, "acme") || !strings.Contains(stderr, "cache") {
		t.Errorf("failed check: %d %s", code, stderr)
	}
	if out := mustRun(t, work, "list", "--available"); !strings.Contains(out, "techdocs") {
		t.Errorf("from the cache:\n%s", out)
	}
	// With no cache at all a failed check is an error.
	catalogCacheDir = filepath.Join(t.TempDir(), "empty")
	if code, _, stderr := runCat(t, work, "", "check"); code != 1 || !strings.Contains(stderr, "acme") {
		t.Errorf("no cache: %d %s", code, stderr)
	}
}

// The official source has no key built in yet: it is refused rather than used unsigned.
func TestCatalogOfficialNoKey(t *testing.T) {
	home(t)
	catalogCacheDir = filepath.Join(t.TempDir(), "cache")
	oldClient := catalogClient
	catalogClient = &http.Client{Transport: failTransport{t}}
	t.Cleanup(func() { catalogClient = oldClient; catalogCacheDir = "" })
	work := t.TempDir()
	code, _, stderr := runCat(t, work, "", "check")
	if len(catalog.OfficialSource().Key) == 0 && (code != 1 || !strings.Contains(stderr, "no key built in yet")) {
		t.Errorf("%d %s", code, stderr)
	}
}

type failTransport struct{ t *testing.T }

func (f failTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.t.Errorf("a request was made to %s", r.URL)
	return nil, http.ErrNotSupported
}

func TestCatalogSources(t *testing.T) {
	f := newFakeCat(t)
	work := t.TempDir()
	gp, _ := config.GlobalPath()
	writeTo(t, gp, "theme: dark\n"+readTo(t, gp))

	out := mustRun(t, work, "sources")
	if !strings.Contains(out, "official") || !strings.Contains(out, "on") {
		t.Errorf("sources:\n%s", out)
	}
	// add: needs a key or --unsigned.
	if code, _, stderr := runCat(t, work, "", "sources", "add", "acme", f.srv.URL+"/"); code != 2 || !strings.Contains(stderr, "--unsigned") {
		t.Errorf("add without a key: %d %s", code, stderr)
	}
	for _, args := range [][]string{
		{"sources", "add", "acme", f.srv.URL + "/", "--key", f.key(), "--unsigned"},
		{"sources", "add", "acme", "http://plain.example/", "--unsigned"},
		{"sources", "add", "Bad Name", "https://a.example/", "--unsigned"},
		{"sources", "add", "acme", "https://a.example/", "--key", "ed25519:xx"},
		{"sources", "add", "official", "https://a.example/", "--unsigned"},
		{"sources", "add", "acme"},
		{"sources", "remove"}, {"sources", "off"}, {"sources", "bogus"},
	} {
		if code, _, stderr := runCat(t, work, "", args...); code == 0 {
			t.Errorf("%v succeeded: %s", args, stderr)
		}
	}
	if b := readTo(t, gp); strings.Contains(b, "plain.example") || strings.Contains(b, "Bad Name") {
		t.Errorf("a refused source was written:\n%s", b)
	}

	mustRun(t, work, "sources", "add", "mine", f.srv.URL+"/", "--unsigned")
	b := readTo(t, gp)
	if !strings.Contains(b, "theme: dark") || !strings.Contains(b, "name: mine") || !strings.Contains(b, "unsigned: true") {
		t.Errorf("config.yml:\n%s", b)
	}
	if code, _, _ := runCat(t, work, "", "sources", "add", "mine", f.srv.URL+"/", "--unsigned"); code == 0 {
		t.Error("a duplicate name was added")
	}
	if out = mustRun(t, work, "sources"); !strings.Contains(out, "mine") || !strings.Contains(out, "unsigned") || !strings.Contains(out, "acme") || !strings.Contains(out, "signed") {
		t.Errorf("sources:\n%s", out)
	}
	// The unsigned source is used, its items marked.
	f.publish(f.blueprint("techdocs", "1.0.0", ""), "")
	f.mu.Lock()
	delete(f.files, "index.json.sig")
	f.mu.Unlock()
	mustRun(t, work, "sources", "off", "acme")
	code, stdout, stderr := runCat(t, work, "", "check")
	if code != 0 {
		t.Fatalf("check: %d %s", code, stderr)
	}
	if out = mustRun(t, work, "list", "--available"); !strings.Contains(out, "techdocs") || !strings.Contains(out, "unsigned") {
		t.Errorf("unsigned item not marked:\n%s", out)
	}
	_ = stdout
	// off / on / remove.
	mustRun(t, work, "sources", "off", "official")
	mustRun(t, work, "sources", "on", "official")
	mustRun(t, work, "sources", "remove", "mine")
	if b = readTo(t, gp); strings.Contains(b, "name: mine") || !strings.Contains(b, "theme: dark") {
		t.Errorf("after remove:\n%s", b)
	}
	if code, _, stderr := runCat(t, work, "", "sources", "remove", "official"); code == 0 || !strings.Contains(stderr, "off") {
		t.Errorf("remove official: %d %s", code, stderr)
	}
	if code, _, _ := runCat(t, work, "", "sources", "remove", "nope"); code == 0 {
		t.Error("remove of an unknown source")
	}
	// config.yml is still valid for the rest of zen.
	if w := config.Load(gp, "").Warnings(); len(w) != 0 {
		t.Errorf("warnings: %v", w)
	}
}

func TestCatalogRemoteUsage(t *testing.T) {
	newFakeCat(t)
	work := t.TempDir()
	for _, args := range [][]string{
		{"update"}, {"use-new"}, {"keep-mine"}, {"diff"}, {"search"}, {"show"}, {"check", "x"}, {"list", "--available", "--installed"},
		{"install", "a@"}, {"install", "--source"}, {"update", "--all", "x"}, {"sources", "off", "a", "b"}, {"use-new", "a", "b"},
	} {
		if code, _, stderr := runCat(t, work, "", args...); code != 2 {
			t.Errorf("%v: code %d %s", args, code, stderr)
		}
	}
}
