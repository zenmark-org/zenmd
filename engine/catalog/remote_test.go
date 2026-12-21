package catalog

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/sitetemplates"
)

// Behaviour 2 and 7: a changed signature or the wrong key is refused, and nothing is cached from it.
func TestCheckRefusesBadSignature(t *testing.T) {
	r := newRemote(t)
	r.add("techdocs", "blueprint", "2.4.0", "", "")
	env := remoteEnv(t, r)

	r.set(func() { r.badSig = true })
	idx, errs := Check(t.Context(), env, []Source{r.source("acme")})
	if len(errs) != 1 || idx["acme"] != nil || !strings.Contains(errs[0].Error(), "signature") {
		t.Fatalf("bad signature: %v %+v", errs, idx)
	}
	r.set(func() { r.badSig = false; r.unsigned = true }) // no .sig for a signed source
	if idx, errs = Check(t.Context(), env, []Source{r.source("acme")}); len(errs) != 1 || idx["acme"] != nil {
		t.Fatalf("missing signature: %v %+v", errs, idx)
	}
	r.set(func() { r.unsigned = false })
	other, _, _ := ed25519.GenerateKey(rand.Reader)
	wrong := r.source("acme")
	wrong.Key = []ed25519.PublicKey{other}
	if idx, errs = Check(t.Context(), env, []Source{wrong}); len(errs) != 1 || idx["acme"] != nil {
		t.Fatalf("wrong key: %v %+v", errs, idx)
	}
	// Two keys (current, next): the second one verifies.
	rotated := r.source("acme")
	rotated.Key = []ed25519.PublicKey{other, r.pub}
	if idx, errs = Check(t.Context(), env, []Source{rotated}); len(errs) != 0 || idx["acme"] == nil {
		t.Fatalf("rotated key: %v", errs)
	}
	// What was accepted is not replaced by a bad catalog, and the bad one is not cached.
	r.set(func() { r.badSig = true })
	idx, errs = Check(t.Context(), env, []Source{r.source("acme")})
	if len(errs) != 1 || idx["acme"] == nil {
		t.Fatalf("fallback after a bad signature: %v", errs)
	}
}

// Behaviour 5: an unsigned source is used only when it is confirmed (Unsigned); its items are marked.
func TestUnsignedNeedsConfirm(t *testing.T) {
	r := newRemote(t)
	r.add("techdocs", "blueprint", "2.4.0", "", "")
	r.set(func() { r.unsigned = true })
	env := remoteEnv(t, r)
	src := Source{Name: "mine", URL: r.srv.URL + "/"}

	idx, errs := Check(t.Context(), env, []Source{src})
	if len(errs) != 1 || idx["mine"] != nil || len(r.requests()) != 0 {
		t.Fatalf("unconfirmed: %v %+v %d requests", errs, idx, len(r.requests()))
	}
	src.Unsigned = true
	items, errs := planned(t, env, src)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	it := item(items, "techdocs")
	if it == nil || !it.Unsigned || it.State != StateAvailable || it.Source != "mine" {
		t.Fatalf("item: %+v", it)
	}
	if got := r.paths(); got != "/index.json" {
		t.Errorf("an unsigned source asked for %q", got)
	}
	// A signed source's items are not marked.
	r2 := newRemote(t)
	r2.add("techdocs", "blueprint", "2.4.0", "", "")
	env2 := remoteEnv(t, r2)
	items, _ = planned(t, env2, r2.source("acme"))
	if it := item(items, "techdocs"); it == nil || it.Unsigned {
		t.Errorf("signed item: %+v", it)
	}
}

// Behaviour 4: the official source is built in, its keys are compiled in, and with none built in yet it is
// never used (nothing unsigned is accepted for it).
func TestOfficialSource(t *testing.T) {
	src := OfficialSource()
	if src.Name != "official" || !src.Official || src.URL != "https://github.com/zenmark-org/templates/releases/latest/download/" {
		t.Fatalf("%+v", src)
	}
	if len(src.Key) > 2 {
		t.Errorf("%d keys", len(src.Key))
	}
	if len(src.Key) == 0 {
		env := remoteEnv(t, newRemote(t))
		env.Client = nil // a real request would use the default client: there must be none
		idx, errs := Check(t.Context(), env, []Source{src})
		if len(errs) != 1 || len(idx) != 0 || !strings.Contains(errs[0].Error(), "no key built in yet") {
			t.Errorf("%v %v", errs, idx)
		}
	}

	// From the config: official is always first, can be off, and its key and address cannot be set.
	c := config.CatalogSettings{Check: "weekly", Sources: []config.CatalogSource{
		{Name: "official", Off: true, URL: "https://evil.example/", Key: "ed25519:AAAA"},
		{Name: "acme", URL: "https://a.example/", Key: "ed25519:" + strings.Repeat("A", 43) + "="},
		{Name: "mine", URL: "https://m.example/", Unsigned: true},
		{Name: "bare", URL: "https://b.example/"},
		{Name: "badkey", URL: "https://c.example/", Key: "ed25519:xx"},
	}}
	srcs, problems := SourcesFromConfig(c)
	names := []string{}
	for _, s := range srcs {
		names = append(names, s.Name)
	}
	if strings.Join(names, ",") != "official,acme,mine" {
		t.Errorf("sources %v", names)
	}
	o := srcs[0]
	if !o.Off || !o.Official || o.URL != OfficialURL || len(o.Key) != len(OfficialSource().Key) {
		t.Errorf("official: %+v", o)
	}
	if len(srcs[1].Key) != 1 || srcs[1].Unsigned || !srcs[2].Unsigned || len(srcs[2].Key) != 0 {
		t.Errorf("acme/mine: %+v %+v", srcs[1], srcs[2])
	}
	p := strings.Join(problems, "\n")
	for _, want := range []string{"official", "bare", "badkey"} {
		if !strings.Contains(p, want) {
			t.Errorf("no problem about %q in %q", want, p)
		}
	}
	// No settings at all: just the official source.
	srcs, _ = SourcesFromConfig(config.CatalogSettings{})
	if len(srcs) != 1 || srcs[0].Name != "official" || srcs[0].Off {
		t.Errorf("default sources: %+v", srcs)
	}
}

// Behaviour 8: an older catalog is refused (the cache is used), a lower version needs --force.
func TestRollback(t *testing.T) {
	r := newRemote(t)
	r.add("techdocs", "blueprint", "2.4.0", "", "")
	env := remoteEnv(t, r)
	src := r.source("acme")
	if _, errs := Check(t.Context(), env, []Source{src}); len(errs) != 0 {
		t.Fatal(errs)
	}
	r.add("techdocs", "blueprint", "2.5.0", "", "")
	r.setGenerated(time.Date(2026, 11, 21, 0, 0, 0, 0, time.UTC)) // older than the one accepted
	idx, errs := Check(t.Context(), env, []Source{src})
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "older") {
		t.Fatalf("an older catalog: %v", errs)
	}
	if idx["acme"] == nil || len(idx["acme"].Packs) != 1 {
		t.Errorf("the cached catalog was not used: %+v", idx["acme"])
	}
	// The same date is fine (a re-check), a newer one too.
	r.setGenerated(time.Date(2026, 11, 22, 18, 0, 0, 0, time.UTC))
	if idx, errs = Check(t.Context(), env, []Source{src}); len(errs) != 0 || len(idx["acme"].Packs) != 2 {
		t.Fatalf("same date: %v", errs)
	}

	// A lower version than the installed one is refused without force.
	items, _ := planned(t, env, src)
	it := item(items, "techdocs")
	if _, err := Install(t.Context(), env, *it, false); err != nil {
		t.Fatal(err)
	}
	old, err := ItemFor(env, idx, "techdocs", "2.4.0", "acme")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Install(t.Context(), env, old, false); err == nil || !strings.Contains(err.Error(), "older") {
		t.Errorf("a lower version: %v", err)
	}
	if res, err := Install(t.Context(), env, old, true); err != nil || res[0].Version != "2.4.0" {
		t.Errorf("forced: %+v %v", res, err)
	}
}

// Behaviour 6 through Plan: a newer version that needs more is listed as needs, never chosen.
func TestPlanStates(t *testing.T) {
	r := newRemote(t)
	r.add("techdocs", "blueprint", "2.4.0", "", ">=0.7.0")
	r.add("techdocs", "blueprint", "3.0.0", "", ">=0.9.0")
	r.add("future", "blueprint", "1.0.0", "", ">=0.9.0")
	r.add("slides", "blueprint", "1.0.0", "layouts: [slides]\n", "")
	r.packs[len(r.packs)-1].Requires.Layouts = []string{"slides"}
	env := remoteEnv(t, r)
	items, errs := planned(t, env, r.source("acme"))
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	td := item(items, "techdocs")
	if td == nil || td.State != StateAvailable || td.Newest != "2.4.0" || td.Pack == nil || td.Pack.Version != "2.4.0" {
		t.Errorf("techdocs: %+v", td)
	}
	if f := item(items, "future"); f == nil || f.State != StateNeeds || f.Needs != "Zenmark 0.9" || f.Newest != "1.0.0" {
		t.Errorf("future: %+v", f)
	}
	if s := item(items, "slides"); s == nil || s.State != StateNeeds || !strings.Contains(s.Needs, "layout slides") {
		t.Errorf("slides: %+v", s)
	}
	if _, err := Install(t.Context(), env, *item(items, "future"), false); err == nil || !strings.Contains(err.Error(), "Zenmark 0.9") {
		t.Errorf("installing a pack that needs more: %v", err)
	}
	if exists(bp(env, "future")) {
		t.Error("future was installed")
	}
}

// Behaviours 9 and 3 over the network: the checks come before any write, the page templates come from the same source.
func TestRemoteInstall(t *testing.T) {
	r := newRemote(t)
	r.add("techdocs", "blueprint", "2.4.0", "templates: [how-to, overview]\n", "")
	r.add("how-to", "page", "1.2.0", "", "")
	r.add("how-to", "page", "1.3.0", "", "")
	r.add("overview", "page", "1.0.0", "", "")
	env := remoteEnv(t, r)
	items, errs := planned(t, env, r.source("acme"))
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	res, err := Install(t.Context(), env, *item(items, "techdocs"), false)
	if err != nil || len(res) != 3 {
		t.Fatalf("%+v %v", res, err)
	}
	if !exists(bp(env, "techdocs")) || !strings.Contains(readFile(t, pg(env, "how-to")), "version: 1.3.0") || !exists(pg(env, "overview")) {
		t.Error("the blueprint and its page templates must be installed (the newest how-to)")
	}
	rec := readFile(t, filepath.Join(sitetemplates.BlueprintsDir(env.TemplatesDir), sitetemplates.RecordFile))
	if !strings.Contains(rec, "acme") {
		t.Errorf("record has no source:\n%s", rec)
	}
	if !empty(env.TempDir) {
		t.Error("scratch folder left behind")
	}
	// Only the archives that were needed were fetched.
	for _, q := range r.requests() {
		if strings.Contains(q.Path, "how-to-1.2.0") {
			t.Errorf("fetched %s", q.Path)
		}
	}
	// Planned again: everything is up to date, and a second install says so.
	items, _ = planned(t, env, r.source("acme"))
	if td := item(items, "techdocs"); td == nil || td.State != StateUpToDate || td.Installed != "2.4.0" || td.Source != "acme" {
		t.Errorf("after: %+v", td)
	}

	// A page template the source does not list: nothing is written.
	r2 := newRemote(t)
	r2.add("techdocs", "blueprint", "2.4.0", "templates: [missing]\n", "")
	env2 := remoteEnv(t, r2)
	items, _ = planned(t, env2, r2.source("acme"))
	if _, err := Install(t.Context(), env2, *item(items, "techdocs"), false); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("missing page template: %v", err)
	}
	if !empty(env2.TemplatesDir) {
		t.Error("something was written")
	}
}

// Behaviour 9: size, SHA-256 and manifest are checked from the signed index before anything is written.
func TestRemoteInstallChecksFirst(t *testing.T) {
	good := tarGz(t, blueprintPack("techdocs", "2.4.0", "")...)
	for name, serve := range map[string][]byte{
		"tampered":  tarGz(t, blueprintPack("techdocs", "2.4.0", "name2: x\n")...),
		"not a tar": []byte("nope"),
		"too big":   append(append([]byte(nil), good...), make([]byte, 5000)...),
		"short":     good[:len(good)-3],
	} {
		t.Run(name, func(t *testing.T) {
			r := newRemote(t)
			p := r.add("techdocs", "blueprint", "2.4.0", "", "")
			r.set(func() { r.tamper["techdocs-2.4.0.tar.gz"] = serve })
			env := remoteEnv(t, r)
			items, _ := planned(t, env, r.source("acme"))
			_ = p
			if _, err := Install(t.Context(), env, *item(items, "techdocs"), false); err == nil {
				t.Fatal("installed")
			}
			if !empty(env.TemplatesDir) || !empty(env.TempDir) {
				t.Error("something was written or left behind")
			}
		})
	}
	// An index that lists a huge size is refused by the parser, so a download never starts.
	r := newRemote(t)
	r.add("techdocs", "blueprint", "2.4.0", "", "")
	r.packs[0].Size = MaxPacked + 1
	env := remoteEnv(t, r)
	idx, errs := Check(t.Context(), env, []Source{r.source("acme")})
	if len(errs) != 1 || idx["acme"] != nil {
		t.Errorf("huge size: %v", errs)
	}
}

// A download stops at the declared size plus one byte.
func TestDownloadLimit(t *testing.T) {
	r := newRemote(t)
	r.add("techdocs", "blueprint", "2.4.0", "", "")
	r.set(func() { r.tamper["techdocs-2.4.0.tar.gz"] = make([]byte, 1<<20) })
	env := remoteEnv(t, r)
	items, _ := planned(t, env, r.source("acme"))
	_, n, err := fetchLimited(t.Context(), env, items[0].Pack.URL, items[0].Pack.Size)
	if err == nil {
		t.Error("an oversized body was accepted")
	}
	if n > items[0].Pack.Size+1 {
		t.Errorf("read %d bytes for a declared size of %d", n, items[0].Pack.Size)
	}
}

// publish a new version to the remote, check and plan.
func bump(t *testing.T, r *remote, env Env, id, version string) []Item {
	t.Helper()
	r.add(id, "blueprint", version, "", "")
	r.setGenerated(r.generated.Add(time.Hour))
	items, errs := planned(t, env, r.source("acme"))
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	return items
}

// Behaviour 10: an untouched copy is replaced in place; an edited one gets .new; dry-run writes nothing.
func TestRemoteUpdate(t *testing.T) {
	r := newRemote(t)
	r.add("techdocs", "blueprint", "1.0.0", "", "")
	r.add("notes", "blueprint", "1.0.0", "", "")
	env := remoteEnv(t, r)
	items, _ := planned(t, env, r.source("acme"))
	for _, id := range []string{"techdocs", "notes"} {
		if _, err := Install(t.Context(), env, *item(items, id), false); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(bp(env, "notes"), "README.md"), []byte("my own words\n"))
	r.add("techdocs", "blueprint", "1.1.0", "", "")
	r.add("notes", "blueprint", "1.1.0", "", "")
	r.setGenerated(r.generated.Add(time.Hour))
	items, _ = planned(t, env, r.source("acme"))
	if td := item(items, "techdocs"); td.State != StateUpdate || td.Installed != "1.0.0" || td.Newest != "1.1.0" {
		t.Errorf("techdocs: %+v", td)
	}
	if n := item(items, "notes"); n.State != StateEdited || n.Newest != "1.1.0" {
		t.Errorf("notes: %+v", n)
	}

	// --dry-run reports and writes nothing.
	before := tree(t, env.TemplatesDir)
	res, err := Update(t.Context(), env, items, true)
	if err != nil || len(res) != 2 {
		t.Fatalf("dry run: %+v %v", res, err)
	}
	if after := tree(t, env.TemplatesDir); after != before {
		t.Error("a dry run wrote something")
	}
	st := map[string]string{}
	for _, x := range res {
		st[x.ID] = x.Status
	}
	if st["techdocs"] != StatusWouldUpdate || st["notes"] != StatusWouldKeep {
		t.Errorf("dry-run statuses: %v", st)
	}

	res, err = Update(t.Context(), env, items, false)
	if err != nil || len(res) != 2 {
		t.Fatalf("%+v %v", res, err)
	}
	if !strings.Contains(readFile(t, filepath.Join(bp(env, "techdocs"), "blueprint.yml")), "1.1.0") || exists(bp(env, "techdocs")+".new") {
		t.Error("untouched copy not replaced in place")
	}
	if readFile(t, filepath.Join(bp(env, "notes"), "README.md")) != "my own words\n" || !exists(bp(env, "notes")+".new") {
		t.Error("the edited copy was touched or .new is missing")
	}
	// Updating again is a no-op.
	items, _ = planned(t, env, r.source("acme"))
	if td := item(items, "techdocs"); td.State != StateUpToDate {
		t.Errorf("after update: %+v", td)
	}
	res, err = Update(t.Context(), env, items, false)
	if err != nil || len(res) != 0 {
		t.Errorf("second update: %+v %v", res, err)
	}
}

func tree(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, _ := os.ReadFile(p)
		sum := sha256.Sum256(b)
		rel, _ := filepath.Rel(dir, p)
		out = append(out, rel+" "+hex.EncodeToString(sum[:]))
		return nil
	})
	sort.Strings(out)
	return strings.Join(out, "\n")
}

// installEdited installs techdocs 1.0.0, edits it, and gets 1.1.0 beside it as .new.
func installEdited(t *testing.T) (*remote, Env, Source) {
	t.Helper()
	r := newRemote(t)
	r.add("techdocs", "blueprint", "1.0.0", "", "")
	env := remoteEnv(t, r)
	src := r.source("acme")
	items, _ := planned(t, env, src)
	if _, err := Install(t.Context(), env, *item(items, "techdocs"), false); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(bp(env, "techdocs"), "README.md"), []byte("my own words\n"))
	items = bump(t, r, env, "techdocs", "1.1.0")
	if _, err := Update(t.Context(), env, items, false); err != nil {
		t.Fatal(err)
	}
	if !exists(bp(env, "techdocs") + ".new") {
		t.Fatal("no .new")
	}
	return r, env, src
}

// Behaviour 10: Use the new version keeps yours as .old; Keep mine removes .new and is remembered.
func TestUseNewKeepMine(t *testing.T) {
	r, env, src := installEdited(t)
	if err := UseNew(env, "techdocs"); err != nil {
		t.Fatal(err)
	}
	if readFile(t, filepath.Join(bp(env, "techdocs")+".old", "README.md")) != "my own words\n" {
		t.Error("yours is not in .old")
	}
	if !strings.Contains(readFile(t, filepath.Join(bp(env, "techdocs"), "blueprint.yml")), "1.1.0") || exists(bp(env, "techdocs")+".new") {
		t.Error(".new did not become the template")
	}
	// The record follows: the copy is untouched now, so the next update replaces it in place.
	items, _ := planned(t, env, src)
	if td := item(items, "techdocs"); td.State != StateUpToDate || td.Installed != "1.1.0" {
		t.Errorf("after use-new: %+v", td)
	}
	items = bump(t, r, env, "techdocs", "1.2.0")
	if _, err := Update(t.Context(), env, items, false); err != nil {
		t.Fatal(err)
	}
	if exists(bp(env, "techdocs")+".new") || !strings.Contains(readFile(t, filepath.Join(bp(env, "techdocs"), "blueprint.yml")), "1.2.0") {
		t.Error("the used copy was not updated in place")
	}
	if err := UseNew(env, "techdocs"); err == nil {
		t.Error("use-new with no .new succeeded")
	}
	// An existing .old is never overwritten.
	writeFile(t, filepath.Join(bp(env, "techdocs"), "README.md"), []byte("edited again\n"))
	items = bump(t, r, env, "techdocs", "1.3.0")
	if _, err := Update(t.Context(), env, items, false); err != nil {
		t.Fatal(err)
	}
	if err := UseNew(env, "techdocs"); err == nil || !strings.Contains(err.Error(), ".old") {
		t.Errorf("use-new over an existing .old: %v", err)
	}
	if !exists(bp(env, "techdocs")+".new") || readFile(t, filepath.Join(bp(env, "techdocs"), "README.md")) != "edited again\n" {
		t.Error("a refused use-new changed something")
	}

	// Keep mine.
	r2, env2, src2 := installEdited(t)
	if err := KeepMine(env2, "techdocs"); err != nil {
		t.Fatal(err)
	}
	if exists(bp(env2, "techdocs")+".new") || readFile(t, filepath.Join(bp(env2, "techdocs"), "README.md")) != "my own words\n" {
		t.Error("keep-mine left .new or changed the copy")
	}
	items, _ = planned(t, env2, src2)
	if td := item(items, "techdocs"); td.State != StateEdited {
		t.Errorf("after keep-mine: %+v", td)
	}
	if res, err := Update(t.Context(), env2, items, false); err != nil || len(res) != 0 || exists(bp(env2, "techdocs")+".new") {
		t.Errorf("1.1.0 was offered again: %+v %v", res, err)
	}
	// A newer version is offered again.
	items = bump(t, r2, env2, "techdocs", "1.2.0")
	if td := item(items, "techdocs"); td.Newest != "1.2.0" {
		t.Errorf("1.2.0 not offered: %+v", td)
	}
	if _, err := Update(t.Context(), env2, items, false); err != nil || !exists(bp(env2, "techdocs")+".new") {
		t.Errorf("1.2.0: %v", err)
	}
	if err := KeepMine(env2, "nothing"); err == nil {
		t.Error("keep-mine for an unknown id succeeded")
	}
}

// Behaviour 10: the diff lists added, removed and changed files, with a line diff for text.
func TestDiff(t *testing.T) {
	_, env, _ := installEdited(t)
	mine, theirs := bp(env, "techdocs"), bp(env, "techdocs")+".new"
	writeFile(t, filepath.Join(mine, "only-mine.md"), []byte("x\n"))
	writeFile(t, filepath.Join(theirs, "only-new.md"), []byte("y\n"))
	writeFile(t, filepath.Join(mine, "pic.png"), []byte{0, 1, 2})
	writeFile(t, filepath.Join(theirs, "pic.png"), []byte{0, 1, 3})
	writeFile(t, filepath.Join(mine, "notes.md"), []byte("one\ntwo\nthree\n"))
	writeFile(t, filepath.Join(theirs, "notes.md"), []byte("one\n2\nthree\nfour\n"))
	changes, err := Diff(env, "techdocs")
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]FileChange{}
	for _, c := range changes {
		by[c.Path] = c
	}
	if by["only-mine.md"].Status != "removed" || by["only-new.md"].Status != "added" || by["blueprint.yml"].Status != "changed" || by["README.md"].Status != "changed" {
		t.Errorf("changes: %+v", changes)
	}
	if _, ok := by["unchanged.md"]; ok {
		t.Error("listed an unchanged file")
	}
	d := by["notes.md"].Diff
	for _, want := range []string{"-two", "+2", "+four", " one"} {
		if !strings.Contains(d, want) {
			t.Errorf("line diff has no %q:\n%s", want, d)
		}
	}
	if strings.Contains(d, "-one") || strings.Contains(d, "+one") {
		t.Errorf("unchanged line shown as changed:\n%s", d)
	}
	if by["pic.png"].Status != "changed" || by["pic.png"].Diff != "" {
		t.Errorf("binary file: %+v", by["pic.png"])
	}
	if !sort.SliceIsSorted(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path }) {
		t.Error("changes are not in path order")
	}
	if _, err := Diff(env, "nothing"); err == nil {
		t.Error("diff of an unknown id succeeded")
	}
}

// Page templates: the same answers on <id>.yml, <id>.yml.new and <id>.yml.old.
func TestUseNewPage(t *testing.T) {
	r := newRemote(t)
	r.add("how-to", "page", "1.0.0", "", "")
	env := remoteEnv(t, r)
	src := r.source("acme")
	items, _ := planned(t, env, src)
	if _, err := Install(t.Context(), env, *item(items, "how-to"), false); err != nil {
		t.Fatal(err)
	}
	writeFile(t, pg(env, "how-to"), []byte(pageYML("how-to", "1.0.0")+"# mine\n"))
	r.add("how-to", "page", "1.1.0", "", "")
	r.setGenerated(r.generated.Add(time.Hour))
	items, _ = planned(t, env, src)
	if it := item(items, "how-to"); it.State != StateEdited || it.Newest != "1.1.0" {
		t.Fatalf("%+v", it)
	}
	if _, err := Update(t.Context(), env, items, false); err != nil || !exists(pg(env, "how-to")+".new") {
		t.Fatalf("update: %v", err)
	}
	changes, err := Diff(env, "how-to")
	if err != nil || len(changes) != 1 || changes[0].Status != "changed" || !strings.Contains(changes[0].Diff, "# mine") {
		t.Errorf("diff: %+v %v", changes, err)
	}
	if err := UseNew(env, "how-to"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readFile(t, pg(env, "how-to")+".old"), "# mine") || !strings.Contains(readFile(t, pg(env, "how-to")), "1.1.0") || exists(pg(env, "how-to")+".new") {
		t.Error("use-new on a page template")
	}
}

// Behaviour 13: a template you deleted is not installed again by an update; an explicit install brings it back.
func TestDeletedStaysDeleted(t *testing.T) {
	r := newRemote(t)
	r.add("techdocs", "blueprint", "1.0.0", "", "")
	r.add("how-to", "page", "1.0.0", "", "")
	env := remoteEnv(t, r)
	src := r.source("acme")
	items, _ := planned(t, env, src)
	for _, id := range []string{"techdocs", "how-to"} {
		if _, err := Install(t.Context(), env, *item(items, id), false); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.RemoveAll(bp(env, "techdocs")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(pg(env, "how-to")); err != nil {
		t.Fatal(err)
	}
	r.add("techdocs", "blueprint", "1.1.0", "", "")
	r.add("how-to", "page", "1.1.0", "", "")
	r.setGenerated(r.generated.Add(time.Hour))
	items, _ = planned(t, env, src)
	for _, id := range []string{"techdocs", "how-to"} {
		if it := item(items, id); it == nil || it.State != StateDeleted || it.Pack == nil {
			t.Fatalf("%s: %+v", id, it)
		}
	}
	res, err := Update(t.Context(), env, items, false)
	if err != nil || len(res) != 0 || exists(bp(env, "techdocs")) || exists(pg(env, "how-to")) {
		t.Fatalf("update brought it back: %+v %v", res, err)
	}
	for _, id := range []string{"techdocs", "how-to"} {
		if _, err := Install(t.Context(), env, *item(items, id), false); err != nil {
			t.Fatalf("install %s: %v", id, err)
		}
	}
	if !exists(bp(env, "techdocs")) || !strings.Contains(readFile(t, pg(env, "how-to")), "1.1.0") {
		t.Error("an explicit install did not bring them back")
	}
	// The same version that was deleted comes back too.
	if err := os.RemoveAll(bp(env, "techdocs")); err != nil {
		t.Fatal(err)
	}
	items, _ = planned(t, env, src)
	if _, err := Install(t.Context(), env, *item(items, "techdocs"), false); err != nil || !exists(bp(env, "techdocs")) {
		t.Errorf("same version: %v", err)
	}
}

// Behaviour 12: nothing here changes a folder made from a blueprint.
func TestFoldersUntouched(t *testing.T) {
	r := newRemote(t)
	r.add("techdocs", "blueprint", "1.0.0", "", "")
	env := remoteEnv(t, r)
	src := r.source("acme")
	items, _ := planned(t, env, src)
	if _, err := Install(t.Context(), env, *item(items, "techdocs"), false); err != nil {
		t.Fatal(err)
	}
	// A folder made from it: its own copies of the templates and pages written.
	site := filepath.Join(filepath.Dir(env.TemplatesDir), "mysite")
	writeFile(t, filepath.Join(site, ".zenmd.yml"), []byte("theme: dark\n"))
	writeFile(t, filepath.Join(site, ".zen", "templates", "how-to.yml"), []byte(pageYML("how-to", "0.1.0")))
	writeFile(t, filepath.Join(site, "index.md"), []byte("# Mine\n"))
	before := tree(t, site)
	for _, v := range []string{"1.1.0", "1.2.0"} {
		items = bump(t, r, env, "techdocs", v)
		if _, err := Update(t.Context(), env, items, false); err != nil {
			t.Fatal(err)
		}
	}
	if err := KeepMine(env, "techdocs"); err == nil {
		t.Log("keep-mine with nothing to keep is refused") // the folder must still be the same either way
	}
	if after := tree(t, site); after != before {
		t.Errorf("the folder changed:\n%s\n---\n%s", before, after)
	}
}

// Behaviour 11: the bundled copies and the downloaded ones are one set; the newer wins and the start-up install needs no network.
func TestBundledAndDownloaded(t *testing.T) {
	bundled := func(version string) fstest.MapFS {
		return fstest.MapFS{
			"techdocs/blueprint.yml": {Data: []byte(blueprintYML("techdocs", version, ""))},
			"techdocs/README.md":     {Data: []byte("bundled " + version + "\n")},
		}
	}
	r := newRemote(t)
	r.add("techdocs", "blueprint", "1.1.0", "", "")
	env := remoteEnv(t, r)
	src := r.source("acme")

	// First run, offline: the bundled copy is installed with no request at all.
	if err := sitetemplates.Install(env.TemplatesDir, bundled("1.0.0")); err != nil {
		t.Fatal(err)
	}
	if len(r.requests()) != 0 {
		t.Fatal("the start-up install made a request")
	}
	items, _ := Installed(env)
	if len(items) != 1 || items[0].Installed != "1.0.0" || items[0].Source != "" {
		t.Fatalf("%+v", items)
	}

	// A bundled copy counts as the source "official": the official catalog's newer version is an update.
	off := r.source("official")
	off.Official = true
	planItems, _ := planned(t, env, off)
	it := item(planItems, "techdocs")
	if it == nil || it.State != StateUpdate || it.Newest != "1.1.0" || it.Installed != "1.0.0" {
		t.Fatalf("bundled vs downloaded: %+v", it)
	}
	// Another source does not claim it.
	other, _ := planned(t, env, src)
	if it := item(other, "techdocs"); it == nil || it.State != StateUpToDate {
		t.Errorf("another source claimed a bundled copy: %+v", it)
	}
	if _, err := Update(t.Context(), env, planItems, false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readFile(t, filepath.Join(bp(env, "techdocs"), "README.md")), "1.1.0") && !strings.Contains(readFile(t, filepath.Join(bp(env, "techdocs"), "blueprint.yml")), "1.1.0") {
		t.Error("not updated")
	}

	// The app is updated and now bundles an older version than what was downloaded: the download stays.
	r.set(func() { r.down = true }) // offline
	if err := sitetemplates.Install(env.TemplatesDir, bundled("1.0.5")); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(bp(env, "techdocs"), "blueprint.yml")); !strings.Contains(got, "1.1.0") {
		t.Errorf("an older bundle replaced the download:\n%s", got)
	}
	// ... and a newer bundle replaces an untouched downloaded copy, offline.
	if err := sitetemplates.Install(env.TemplatesDir, bundled("1.2.0")); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(bp(env, "techdocs"), "blueprint.yml")); !strings.Contains(got, "1.2.0") {
		t.Errorf("a newer bundle did not win:\n%s", got)
	}
	// Offline, the plan is still there from the cache.
	items2, errs := planned(t, env, off)
	if len(errs) != 1 || item(items2, "techdocs") == nil || item(items2, "techdocs").State != StateUpToDate {
		t.Errorf("offline plan: %v %+v", errs, item(items2, "techdocs"))
	}
}

