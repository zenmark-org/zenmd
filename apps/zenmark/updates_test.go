package app

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zenmark-org/zenmd/kit/updates"
)

// ---- a fake clock: timers run when the test advances it

type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
}
type fakeTimer struct {
	at      time.Time
	f       func()
	stopped bool
}

func (c *fakeClock) Now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.now }
func (c *fakeClock) AfterFunc(d time.Duration, f func()) func() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &fakeTimer{at: c.now.Add(d), f: f}
	c.timers = append(c.timers, t)
	return func() bool { c.mu.Lock(); defer c.mu.Unlock(); was := !t.stopped; t.stopped = true; return was }
}

// Advance moves time forward, running every timer that falls due, in order.
func (c *fakeClock) Advance(d time.Duration) {
	end := c.Now().Add(d)
	for {
		c.mu.Lock()
		var next *fakeTimer
		for _, t := range c.timers {
			if !t.stopped && !t.at.After(end) && (next == nil || t.at.Before(next.at)) {
				next = t
			}
		}
		if next == nil {
			c.now = end
			c.mu.Unlock()
			return
		}
		next.stopped = true
		c.now = next.at
		c.mu.Unlock()
		next.f()
	}
}

// ---- the rig

type updRig struct {
	t                   *testing.T
	u                   *Updates
	ev                  *sink
	clock               *fakeClock
	priv                ed25519.PrivateKey
	pub                 ed25519.PublicKey
	latest              updates.Manifest
	fetches             int
	fetchErr            error
	downloads, verifies int
	downloadErr         error
	verifyErr           error
	spawned             [][]string
	opened              []string
	quits               int
	writable            bool
	dir                 string
	opts                updatesOptions
}

func withUpdatesFeature(t *testing.T, on bool) {
	t.Helper()
	old := assemblyInfo
	info := old
	info.Features = slices.DeleteFunc(slices.Clone(old.Features), func(f string) bool { return f == "updates" })
	if on {
		info.Features = append(info.Features, "updates")
	}
	assemblyInfo = info
	t.Cleanup(func() { assemblyInfo = old })
}

func newUpdRig(t *testing.T, mut ...func(*updRig)) *updRig {
	t.Helper()
	withUpdatesFeature(t, true)
	r := &updRig{t: t, ev: &sink{}, clock: &fakeClock{now: time.Date(2026, 12, 9, 9, 0, 0, 0, time.UTC)}, writable: true, dir: t.TempDir()}
	noteFile := filepath.Join(r.dir, "note.txt") // never the user's real one
	oldNote := updates.NotePath
	updates.NotePath = func() string { return noteFile }
	t.Cleanup(func() { updates.NotePath = oldNote })
	r.pub, r.priv, _ = ed25519.GenerateKey(rand.Reader)
	r.latest = updates.Manifest{Version: "0.9.1", Date: "2026-12-20", Notes: "Fixes.", SHA256: strings.Repeat("ab", 32), Size: 10, MinimumSystem: "13.0",
		URL: "https://github.com/zenmark-org/zenmd/releases/download/v0.9.1/Zenmark-0.9.1.dmg"}
	for _, f := range mut {
		f(r)
	}
	r.opts = updatesOptions{
		Events: r.ev, Version: "0.9.0", Exe: "/Applications/Zenmark.app/Contents/MacOS/zenmd", Pid: 4242,
		ConfigPath: filepath.Join(r.dir, "config.yml"), StateDir: filepath.Join(r.dir, "state"), CacheDir: filepath.Join(r.dir, "cache"),
		Keys: []ed25519.PublicKey{r.pub}, Clock: r.clock, System: "14.0",
		Fetch: func(context.Context) ([]byte, []byte, error) {
			r.fetches++
			if r.fetchErr != nil {
				return nil, nil, r.fetchErr
			}
			data, _ := json.Marshal(r.latest)
			return data, []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(r.priv, data))), nil
		},
		Download: func(_ context.Context, m updates.Manifest, cache string, progress func(int64, int64)) (string, error) {
			r.downloads++
			if r.downloadErr != nil {
				return "", r.downloadErr
			}
			p := filepath.Join(cache, m.Version, "Zenmark-"+m.Version+".dmg")
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, []byte("dmg"), 0o644)
			if progress != nil {
				progress(m.Size, m.Size)
			}
			return p, nil
		},
		Verify: func(dmg, stage string, want updates.Identity) (string, error) {
			r.verifies++
			if r.verifyErr != nil {
				return "", r.verifyErr
			}
			app := filepath.Join(stage, "Zenmark.app")
			os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755)
			os.WriteFile(filepath.Join(app, "Contents", "MacOS", "zenmd"), []byte("#!/bin/sh"), 0o755)
			return app, nil
		},
		Identity: func(string) (updates.Identity, error) {
			return updates.Identity{TeamID: "ABCDE12345", BundleID: "org.zenmark.zenmark", Version: "0.9.0"}, nil
		},
		Spawn: func(name string, args ...string) error {
			r.spawned = append(r.spawned, append([]string{name}, args...))
			return nil
		},
		Open:     func(target string) error { r.opened = append(r.opened, target); return nil },
		Quit:     func() { r.quits++ },
		Writable: func(string) bool { return r.writable },
		Go:       func(f func()) { f() },
	}
	return r
}

func (r *updRig) start(mut ...func(*updatesOptions)) *Updates {
	r.t.Helper()
	for _, m := range mut {
		m(&r.opts)
	}
	r.u = newUpdates(r.opts)
	r.t.Cleanup(r.u.Stop)
	return r.u
}

func (r *updRig) config(yml string) {
	r.t.Helper()
	if err := os.WriteFile(r.opts.ConfigPath, []byte(yml), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *updRig) status() updates.Status {
	r.t.Helper()
	st, err := r.u.UpdateStatus()
	if err != nil {
		r.t.Fatal(err)
	}
	return st
}

// ---- tests

func TestRequiresFeature(t *testing.T) {
	r := newUpdRig(t)
	withUpdatesFeature(t, false)
	u := r.start()
	want := ErrFeatureMissing("updates")
	if _, err := u.UpdateStatus(); !errors.Is(err, want) && (err == nil || err.Error() != "this app is built without updates") {
		t.Errorf("UpdateStatus: %v", err)
	}
	if _, err := u.CheckForUpdates(); err == nil || err.Error() != "this app is built without updates" {
		t.Errorf("CheckForUpdates: %v", err)
	}
	if err := u.DownloadUpdate(); err == nil || err.Error() != "this app is built without updates" {
		t.Errorf("DownloadUpdate: %v", err)
	}
	if err := u.RestartToUpdate(); err == nil || err.Error() != "this app is built without updates" {
		t.Errorf("RestartToUpdate: %v", err)
	}
	if _, err := u.SetUpdatePrefs(updates.DefaultPrefs()); err == nil {
		t.Error("SetUpdatePrefs")
	}
	if err := u.OpenReleasePage(); err == nil {
		t.Error("OpenReleasePage")
	}
	u.Start()
	r.clock.Advance(48 * time.Hour)
	if r.fetches != 0 {
		t.Errorf("a background check ran without the feature (%d)", r.fetches)
	}
	if u.BeforeQuit() {
		t.Error("BeforeQuit did something without the feature")
	}
	if _, err := os.Stat(r.opts.StateDir); err == nil {
		t.Error("state written without the feature")
	}
}

func TestSchedule(t *testing.T) {
	// daily is the default
	r := newUpdRig(t)
	r.start().Start()
	r.clock.Advance(29 * time.Second)
	if r.fetches != 0 {
		t.Fatalf("checked before 30 s: %d", r.fetches)
	}
	r.clock.Advance(2 * time.Second)
	if r.fetches != 1 {
		t.Fatalf("no check 30 s after launch: %d", r.fetches)
	}
	r.clock.Advance(23 * time.Hour)
	if r.fetches != 1 {
		t.Errorf("checked again within the day: %d", r.fetches)
	}
	r.clock.Advance(time.Hour)
	if r.fetches != 2 {
		t.Errorf("no daily check: %d", r.fetches)
	}
	r.clock.Advance(24 * time.Hour)
	if r.fetches != 3 {
		t.Errorf("no second daily check: %d", r.fetches)
	}

	// weekly
	r = newUpdRig(t)
	r.config("updates:\n  check: weekly\n")
	r.start().Start()
	r.clock.Advance(time.Minute)
	if r.fetches != 1 {
		t.Fatalf("weekly: first check %d", r.fetches)
	}
	r.clock.Advance(6 * 24 * time.Hour)
	if r.fetches != 1 {
		t.Errorf("weekly checked early: %d", r.fetches)
	}
	r.clock.Advance(24 * time.Hour)
	if r.fetches != 2 {
		t.Errorf("weekly: %d", r.fetches)
	}

	// off: no request at all, however long it runs
	r = newUpdRig(t)
	r.config("updates:\n  check: off\n")
	r.start().Start()
	r.clock.Advance(30 * 24 * time.Hour)
	if r.fetches != 0 {
		t.Errorf("off still made %d requests", r.fetches)
	}
	// Turning it on in Settings takes effect without a restart.
	if _, err := r.u.SetUpdatePrefs(updates.Prefs{Check: "daily", Download: "auto", Install: "on-quit"}); err != nil {
		t.Fatal(err)
	}
	r.clock.Advance(48 * time.Hour)
	if r.fetches == 0 {
		t.Error("switching from off to daily did not start checking")
	}
}

func TestCheckNow(t *testing.T) {
	r := newUpdRig(t)
	r.config("updates:\n  check: off\n")
	u := r.start()
	st, err := u.CheckForUpdates()
	if err != nil {
		t.Fatal(err)
	}
	if r.fetches != 1 || st.Latest != "0.9.1" || st.Current != "0.9.0" {
		t.Errorf("fetches %d, %+v", r.fetches, st)
	}
	if st.CheckedAt.IsZero() {
		t.Error("CheckedAt not set")
	}
	if len(r.ev.all()) == 0 || r.ev.all()[0].Name != "updates:changed" {
		t.Errorf("events: %+v", r.ev.all())
	}
	// Up to date.
	r.latest.Version = "0.9.0"
	if st, _ = u.CheckForUpdates(); st.State != updates.StateUpToDate {
		t.Errorf("same version: %+v", st)
	}
}

func TestDownloadModes(t *testing.T) {
	// auto (the default): downloaded and checked in the background, then ready.
	r := newUpdRig(t)
	u := r.start()
	st, _ := u.CheckForUpdates()
	if st.State != updates.StateReady || st.Latest != "0.9.1" || st.Notes != "Fixes." {
		t.Fatalf("auto: %+v", st)
	}
	if r.downloads != 1 || r.verifies != 1 {
		t.Errorf("downloads %d verifies %d", r.downloads, r.verifies)
	}
	if u.MenuLabel() != "Restart to Update…" {
		t.Errorf("menu: %q", u.MenuLabel())
	}

	// ask: nothing downloads until the user says so.
	r = newUpdRig(t)
	r.config("updates:\n  download: ask\n")
	u = r.start()
	st, _ = u.CheckForUpdates()
	if st.State != updates.StateAvailable || r.downloads != 0 {
		t.Fatalf("ask: %+v downloads %d", st, r.downloads)
	}
	if u.MenuLabel() != "Download Zenmark 0.9.1…" {
		t.Errorf("menu: %q", u.MenuLabel())
	}
	if err := u.DownloadUpdate(); err != nil {
		t.Fatal(err)
	}
	if st = r.status(); st.State != updates.StateReady || r.downloads != 1 {
		t.Errorf("after Download: %+v", st)
	}
	// Nothing to download when there is no update.
	r = newUpdRig(t)
	u = r.start()
	if err := u.DownloadUpdate(); err == nil {
		t.Error("DownloadUpdate without a known update")
	}

	// A bad download or a failed check of the app is an error, never ready.
	r = newUpdRig(t)
	r.verifyErr = errors.New("the app is signed by another team")
	u = r.start()
	st, _ = u.CheckForUpdates()
	if st.State != updates.StateError || !strings.Contains(st.Error, "another team") {
		t.Errorf("verify error: %+v", st)
	}
	if u.MenuLabel() == "Restart to Update…" {
		t.Error("a rejected update offers a restart")
	}
	r = newUpdRig(t)
	r.downloadErr = errors.New("connection lost")
	u = r.start()
	if st, _ = u.CheckForUpdates(); st.State != updates.StateError || st.Error == "" {
		t.Errorf("download error: %+v", st)
	}
}

func TestCheckErrors(t *testing.T) {
	r := newUpdRig(t)
	r.fetchErr = errors.New("no route to host 10.1.2.3")
	u := r.start()
	st, err := u.CheckForUpdates()
	if err != nil || st.State != updates.StateError || st.Error != "The update could not be checked." {
		t.Errorf("%+v %v", st, err)
	}
	if strings.Contains(st.Error, "10.1.2.3") {
		t.Error("a technical detail reached the user")
	}
	// No keys built in: the status says so.
	r = newUpdRig(t)
	u = r.start(func(o *updatesOptions) { o.Keys = nil })
	st, _ = u.CheckForUpdates()
	if st.State != updates.StateError || st.Error != "updates are not set up in this build" {
		t.Errorf("no keys: %+v", st)
	}
	// A system that is too old.
	r = newUpdRig(t, func(r *updRig) { r.latest.MinimumSystem = "15.0" })
	u = r.start()
	if st, _ = u.CheckForUpdates(); st.State != updates.StateError || !strings.Contains(st.Error, "needs macOS 15") {
		t.Errorf("old system: %+v", st)
	}
	// The newest seen is remembered, so an older manifest later is ignored.
	r = newUpdRig(t)
	r.latest.Version = "0.9.5"
	u = r.start(func(o *updatesOptions) { o.Version = "0.9.0" })
	u.CheckForUpdates()
	r.latest.Version = "0.9.2"
	if st, _ = u.CheckForUpdates(); st.State != updates.StateUpToDate && st.State != updates.StateReady {
		t.Errorf("replay: %+v", st)
	}
	if st.Latest == "0.9.2" {
		t.Errorf("an older manifest was taken: %+v", st)
	}
}

func TestCannotInstallStatus(t *testing.T) {
	cases := map[string]func(*updatesOptions){
		"dev build": func(o *updatesOptions) { o.Version = "dev" },
		"not signed": func(o *updatesOptions) {
			o.Identity = func(string) (updates.Identity, error) { return updates.Identity{BundleID: "x"}, nil }
		},
		"run from a disk image": func(o *updatesOptions) { o.Exe = "/Volumes/Zenmark/Zenmark.app/Contents/MacOS/zenmd" },
		"folder not writable":   func(o *updatesOptions) { o.Writable = func(string) bool { return false } },
	}
	for why, mut := range cases {
		r := newUpdRig(t)
		u := r.start(mut)
		st, _ := u.CheckForUpdates()
		if st.State != updates.StateCannotInstall || st.Why != why || st.Latest != "0.9.1" {
			t.Errorf("%s: %+v", why, st)
		}
		if r.downloads != 0 {
			t.Errorf("%s: downloaded anyway", why)
		}
		if err := u.RestartToUpdate(); err == nil {
			t.Errorf("%s: RestartToUpdate worked", why)
		}
	}
}

func ready(t *testing.T, r *updRig) *Updates {
	t.Helper()
	u := r.start()
	if st, _ := u.CheckForUpdates(); st.State != updates.StateReady {
		t.Fatalf("not ready: %+v", st)
	}
	return u
}

func TestQuitHook(t *testing.T) {
	// on-quit (the default): a normal quit installs.
	r := newUpdRig(t)
	u := ready(t, r)
	if !u.BeforeQuit() || len(r.spawned) != 1 {
		t.Fatalf("on-quit did not install: %v", r.spawned)
	}
	got := r.spawned[0]
	wantHelper := filepath.Join(r.opts.CacheDir, "0.9.1", "Zenmark.app", "Contents", "MacOS", "zenmd")
	if got[0] != wantHelper || got[1] != "__install-update" || got[2] != "4242" ||
		got[3] != filepath.Join(r.opts.CacheDir, "0.9.1", "Zenmark.app") || got[4] != "/Applications/Zenmark.app" {
		t.Errorf("helper command: %q", got)
	}
	if u.BeforeQuit() && len(r.spawned) != 1 {
		t.Error("the helper started twice")
	}

	// ask: a normal quit does not install.
	r = newUpdRig(t)
	r.config("updates:\n  install: ask\n")
	u = ready(t, r)
	if u.BeforeQuit() || len(r.spawned) != 0 {
		t.Errorf("ask installed on quit: %v", r.spawned)
	}
	// ... but Restart now does, through the normal quit.
	if err := u.RestartToUpdate(); err != nil {
		t.Fatal(err)
	}
	if r.quits != 1 {
		t.Errorf("quit called %d times", r.quits)
	}
	if len(r.spawned) != 0 {
		t.Error("the helper started before the quit went through")
	}
	if !u.BeforeQuit() || len(r.spawned) != 1 {
		t.Errorf("after Restart now the quit did not install: %v", r.spawned)
	}

	// A cancelled quit (an unsaved page, Cancel) cancels the install.
	r = newUpdRig(t)
	r.config("updates:\n  install: ask\n")
	u = ready(t, r)
	u.RestartToUpdate()
	u.QuitCancelled()
	if u.BeforeQuit() || len(r.spawned) != 0 {
		t.Errorf("a cancelled quit still installed: %v", r.spawned)
	}

	// Nothing ready: nothing to do.
	r = newUpdRig(t)
	u = r.start()
	if u.BeforeQuit() || len(r.spawned) != 0 {
		t.Error("installed without an update")
	}
	// A quit during a download leaves no partial install.
	r = newUpdRig(t)
	started := make(chan struct{})
	release := make(chan struct{})
	var cancelled atomic.Bool
	r.opts.Go = func(f func()) { go f() }
	u = r.start(func(o *updatesOptions) {
		o.Download = func(ctx context.Context, m updates.Manifest, _ string, _ func(int64, int64)) (string, error) {
			close(started)
			select {
			case <-ctx.Done():
				cancelled.Store(true)
			case <-release:
			}
			return "", ctx.Err()
		}
	})
	u.CheckForUpdates()
	<-started
	if u.BeforeQuit() {
		t.Error("installed while downloading")
	}
	time.Sleep(50 * time.Millisecond)
	if !cancelled.Load() {
		t.Error("the download was not cancelled by the quit")
	}
	close(release)
	if len(r.spawned) != 0 || r.verifies != 0 {
		t.Errorf("partial install: spawned %v, verifies %d", r.spawned, r.verifies)
	}
}

func TestNotWritableOpensDMG(t *testing.T) {
	r := newUpdRig(t)
	u := ready(t, r)
	// The folder becomes read-only after the check (a standard user).
	r.writable = false
	if err := u.RestartToUpdate(); err != nil {
		t.Fatal(err)
	}
	dmg := filepath.Join(r.opts.CacheDir, "0.9.1", "Zenmark-0.9.1.dmg")
	if len(r.opened) != 1 || r.opened[0] != dmg {
		t.Errorf("opened %v, want the checked DMG %s", r.opened, dmg)
	}
	if r.quits != 0 {
		t.Error("quit although it cannot install")
	}
	if st := r.status(); !strings.Contains(st.Note, "Drag Zenmark to Applications to finish the update") {
		t.Errorf("note: %q", st.Note)
	}
	// And a quit does not try either.
	if u.BeforeQuit() || len(r.spawned) != 0 {
		t.Errorf("quit tried to install: %v", r.spawned)
	}
}

func TestAfterUpdate(t *testing.T) {
	r := newUpdRig(t)
	u := ready(t, r)
	u.RestartToUpdate()
	u.BeforeQuit()
	u.Stop()
	if _, err := os.Stat(filepath.Join(r.opts.CacheDir, "0.9.1")); err != nil {
		t.Fatalf("the cache must stay until the new app runs: %v", err)
	}

	// The new app starts: it is 0.9.1 now.
	r2 := *r
	r2.opts.Version = "0.9.1"
	r2.opts.Events = &sink{}
	u2 := newUpdates(r2.opts)
	t.Cleanup(u2.Stop)
	u2.Start()
	st, err := u2.UpdateStatus()
	if err != nil {
		t.Fatal(err)
	}
	if st.Updated != "0.9.1" || st.UpdatedNotes != "Fixes." {
		t.Errorf("after the update: %+v", st)
	}
	if _, err := os.Stat(filepath.Join(r.opts.CacheDir, "0.9.1")); err == nil {
		t.Error("the cache was not removed")
	}
	// Shown once.
	if st, _ = u2.UpdateStatus(); st.Updated != "" {
		t.Errorf("shown twice: %+v", st)
	}
	u2.Stop()
	u3 := newUpdates(r2.opts)
	t.Cleanup(u3.Stop)
	u3.Start()
	if st, _ = u3.UpdateStatus(); st.Updated != "" {
		t.Errorf("shown again after a restart: %+v", st)
	}
}

func TestAfterFailedInstall(t *testing.T) {
	r := newUpdRig(t)
	u := ready(t, r)
	u.RestartToUpdate()
	u.BeforeQuit()
	u.Stop()
	// The helper put the old app back and left a note.
	oldNote := updates.NotePath
	updates.NotePath = func() string { return filepath.Join(r.dir, "note.txt") }
	t.Cleanup(func() { updates.NotePath = oldNote })
	os.WriteFile(updates.NotePath(), []byte("The update could not be installed."), 0o644)

	u2 := newUpdates(r.opts) // still 0.9.0
	t.Cleanup(u2.Stop)
	u2.Start()
	st, _ := u2.UpdateStatus()
	if st.Note != "The update could not be installed." || st.Updated != "" {
		t.Errorf("%+v", st)
	}
	if st, _ = u2.UpdateStatus(); st.Note != "" {
		t.Errorf("the note showed twice: %+v", st)
	}
}

func TestConfigKeys(t *testing.T) {
	r := newUpdRig(t)
	u := r.start()
	if p := r.status().Prefs; p != updates.DefaultPrefs() || p.Check != "daily" || p.Download != "auto" || p.Install != "on-quit" {
		t.Errorf("defaults: %+v", p)
	}
	r.config("# my settings\ntheme: dark\nupdates:\n  check: weekly\n  download: ask\n  install: ask\n")
	if p := r.status().Prefs; p != (updates.Prefs{Check: "weekly", Download: "ask", Install: "ask"}) {
		t.Errorf("read: %+v", p)
	}
	// Bad values fall back to the defaults, one by one.
	r.config("updates:\n  check: hourly\n  download: ask\n  install: 3\n")
	if p := r.status().Prefs; p != (updates.Prefs{Check: "daily", Download: "ask", Install: "on-quit"}) {
		t.Errorf("bad values: %+v", p)
	}
	// Settings write them to config.yml and keep the rest of the file.
	r.config("# my settings\ntheme: dark\n")
	if _, err := u.SetUpdatePrefs(updates.Prefs{Check: "off", Download: "ask", Install: "on-quit"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(r.opts.ConfigPath)
	for _, want := range []string{"# my settings", "theme: dark", "updates:", "check: off", "download: ask", "install: on-quit"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("config.yml lacks %q:\n%s", want, data)
		}
	}
	if p := r.status().Prefs; p.Check != "off" {
		t.Errorf("not read back: %+v", p)
	}
	// An invalid value is refused and nothing is written.
	if _, err := u.SetUpdatePrefs(updates.Prefs{Check: "hourly", Download: "ask", Install: "ask"}); err == nil {
		t.Error("hourly accepted")
	}
	// The file is created when it does not exist.
	os.Remove(r.opts.ConfigPath)
	if _, err := u.SetUpdatePrefs(updates.DefaultPrefs()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(r.opts.ConfigPath); err != nil {
		t.Errorf("not created: %v", err)
	}

	// A .zenmd.yml with an updates: key is a warning: it is a setting of this Mac.
	if w := updatesFolderWarning([]byte("title: X\nupdates:\n  check: off\n")); !strings.Contains(w, "updates") || !strings.Contains(w, "config.yml") {
		t.Errorf("warning: %q", w)
	}
	if w := updatesFolderWarning([]byte("title: X\n")); w != "" {
		t.Errorf("warning without the key: %q", w)
	}
	if w := updatesFolderWarning([]byte("{broken")); w != "" {
		t.Errorf("warning for broken yaml: %q", w)
	}
}

func TestAdoptsReadyFromCLI(t *testing.T) {
	r := newUpdRig(t)
	u := r.start(func(o *updatesOptions) { o.Pid = os.Getpid() })
	u.Start()
	// zenmd update, run while the app is open, checked and staged the update and says so.
	app := filepath.Join(r.opts.CacheDir, "0.9.1", "Zenmark.app")
	os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755)
	if !updates.AppRunning(r.opts.StateDir) {
		t.Error("the app does not mark itself as running")
	}
	if err := updates.WriteReady(r.opts.StateDir, updates.Ready{Version: "0.9.1", Notes: "From the CLI.", DMG: "/x.dmg", App: app}); err != nil {
		t.Fatal(err)
	}
	st := r.status()
	if st.State != updates.StateReady || st.Latest != "0.9.1" || st.Notes != "From the CLI." {
		t.Errorf("not adopted: %+v", st)
	}
	if r.downloads != 0 {
		t.Error("downloaded again")
	}
	if !u.BeforeQuit() || len(r.spawned) != 1 {
		t.Errorf("did not install on quit: %v", r.spawned)
	}
	// A handed-over update that is not newer, or whose app is gone, is ignored.
	r2 := newUpdRig(t)
	u2 := r2.start()
	updates.WriteReady(r2.opts.StateDir, updates.Ready{Version: "0.9.1", App: filepath.Join(r2.dir, "gone.app")})
	if st := r2.status(); st.State == updates.StateReady {
		t.Errorf("a missing app was adopted: %+v", st)
	}
	_ = u2
	r3 := newUpdRig(t)
	u3 := r3.start()
	updates.WriteReady(r3.opts.StateDir, updates.Ready{Version: "0.9.0", App: app})
	if st := r3.status(); st.State == updates.StateReady {
		t.Errorf("a version that is not newer was adopted: %+v", st)
	}
	_ = u3
}

func TestOpenReleasePage(t *testing.T) {
	r := newUpdRig(t)
	u := r.start()
	if err := u.OpenReleasePage(); err != nil {
		t.Fatal(err)
	}
	if len(r.opened) != 1 || r.opened[0] != "https://github.com/zenmark-org/zenmd/releases/latest" {
		t.Errorf("opened %v", r.opened)
	}
}

func TestOnChange(t *testing.T) {
	r := newUpdRig(t)
	u := r.start()
	var labels []string
	u.OnChange(func() { labels = append(labels, u.MenuLabel()) })
	u.CheckForUpdates()
	if len(labels) == 0 || labels[len(labels)-1] != "Restart to Update…" {
		t.Errorf("labels seen by the menu: %v", labels)
	}
}

func TestMenuAction(t *testing.T) {
	// Check for Updates… checks, shows Settings › Updates; with an update ready it restarts instead.
	r := newUpdRig(t)
	r.config("updates:\n  install: ask\n")
	u := r.start()
	var shown int
	u.MenuAction(func() { shown++ })
	if r.fetches != 1 || shown != 1 {
		t.Errorf("fetches %d shown %d", r.fetches, shown)
	}
	// Now ready: the same item restarts.
	u.MenuAction(func() { shown++ })
	if r.quits != 1 {
		t.Errorf("quits %d", r.quits)
	}
	if r.fetches != 1 {
		t.Errorf("checked again: %d", r.fetches)
	}
}

// The bound service gives the page exactly the six methods of the spec: the quit hook, Start and Stop, which
// start a program or end the schedule, are not callable from a page.
func TestBoundMethodsOnly(t *testing.T) {
	r := newUpdRig(t)
	svc := r.start().Service()
	typ := reflect.TypeOf(svc)
	var got []string
	for i := 0; i < typ.NumMethod(); i++ {
		got = append(got, typ.Method(i).Name)
	}
	want := []string{"CheckForUpdates", "DownloadUpdate", "OpenReleasePage", "RestartToUpdate", "SetUpdatePrefs", "UpdateStatus"}
	if !slices.Equal(got, want) {
		t.Errorf("bound methods %v, want %v", got, want)
	}
	st, err := svc.CheckForUpdates()
	if err != nil || st.Latest != "0.9.1" {
		t.Errorf("%+v %v", st, err)
	}
	withUpdatesFeature(t, false)
	if _, err := svc.UpdateStatus(); err == nil {
		t.Error("the service works without the feature")
	}
}
