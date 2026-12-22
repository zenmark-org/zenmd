package app

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/kit/updates"
)

// The updates service (specs/app/updates): the Wails service behind Settings › Updates, the
// Zenmark › Check for Updates… menu item and the quit hook. It is a separate service from Zen so the
// feature can be left out of a build: every method starts with requireFeature("updates"). The work itself
// is kit/updates; this file holds the state, the schedule and the quit hook.

const (
	releasePage = "https://github.com/zenmark-org/zenmd/releases/latest"
	// appInstallerURL is the App Installer file of the latest release (packaging/windows, phase 3): Windows
	// updates the MSIX from it, at launch and in the background.
	appInstallerURL  = "https://github.com/zenmark-org/zenmd/releases/latest/download/Zenmark.appinstaller"
	appInstallerNote = "Windows installs Zenmark's updates through App Installer. The update opens there."
	dragNote         = "Drag Zenmark to Applications to finish the update"
	firstCheckAfter  = 30 * time.Second
)

// updateClock is the time the schedule uses; tests fake it.
type updateClock interface {
	Now() time.Time
	AfterFunc(d time.Duration, f func()) (stop func() bool)
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }
func (realClock) AfterFunc(d time.Duration, f func()) func() bool {
	return time.AfterFunc(d, f).Stop
}

// updatesOptions are the parts of the service that tests replace. Zero values of the function fields get the
// real thing; Keys is never defaulted here (nil means "no keys built in"), NewUpdates sets the built-in ones.
type updatesOptions struct {
	Events     EventSink
	Version    string // the running version
	Exe        string // the running executable
	Pid        int
	ConfigPath string // the global config.yml
	StateDir   string // updates.json, running.pid, ready.json
	CacheDir   string // downloaded DMGs and the checked copies, <version>/
	Keys       []ed25519.PublicKey
	Clock      updateClock
	System     string // the running macOS version

	Fetch    updates.FetchFunc
	Download func(ctx context.Context, m updates.Manifest, cacheDir string, progress func(done, total int64)) (string, error)
	Verify   func(dmg, stageDir string, want updates.Identity) (string, error)
	Identity func(exe string) (updates.Identity, error)
	Spawn    func(name string, args ...string) error
	Open     func(target string) error
	Quit     func()
	Writable func(target string) bool
	Go       func(func())

	// AppInstaller: the MSIX App Installer file does the updating (Windows). No schedule, no feed; Check for
	// Updates… opens the file, which shows the update in App Installer.
	AppInstaller bool
}

// Updates is the service. Make it with NewUpdates.
type Updates struct {
	o updatesOptions

	mu          sync.Mutex
	st          updates.Status
	m           updates.Manifest
	dmg, staged string
	stopTimer   func() bool
	dlCancel    context.CancelFunc
	requested   bool // Restart now was chosen: the next quit installs
	spawned     bool
	stopped     bool
	ident       *updates.Identity
	watchers    []func()
	note        string // given once, by UpdateStatus
	updated     string
	updatedNote string
}

func newUpdates(o updatesOptions) *Updates {
	if o.Clock == nil {
		o.Clock = realClock{}
	}
	if o.Exe == "" {
		o.Exe, _ = os.Executable()
	}
	if o.Pid == 0 {
		o.Pid = os.Getpid()
	}
	if o.Fetch == nil {
		o.Fetch = func(ctx context.Context) ([]byte, []byte, error) {
			return updates.Fetch(ctx, http.DefaultClient, updates.FeedBase)
		}
	}
	if o.Download == nil {
		o.Download = func(ctx context.Context, m updates.Manifest, cache string, progress func(int64, int64)) (string, error) {
			return updates.Download(ctx, http.DefaultClient, m, cache, progress)
		}
	}
	if o.Verify == nil {
		o.Verify = updates.VerifyApp
	}
	if o.Identity == nil {
		o.Identity = updates.RunningIdentity
	}
	if o.Spawn == nil {
		o.Spawn = updates.Spawn
	}
	if o.Open == nil {
		o.Open = updates.Open
	}
	if o.Quit == nil {
		o.Quit = func() {}
	}
	if o.Writable == nil {
		o.Writable = updates.FolderWritable
	}
	if o.Go == nil {
		o.Go = func(f func()) { go f() }
	}
	if o.System == "" {
		o.System = updates.SystemVersion()
	}
	return &Updates{o: o, st: updates.Status{Current: o.Version, State: updates.StateIdle}}
}

// NewUpdates makes the service of the running app: the built-in keys (kit/updates.BuiltInKeys), the real
// network and programs. configDir is the settings folder (config.yml and the state live there); cacheDir is
// ~/Library/Caches/zenmark/updates; quit asks the app to quit through its normal path; open opens a file or
// an address.
func NewUpdates(events EventSink, version, configDir, cacheDir string, quit func(), open func(string) error) *Updates {
	updates.UserAgent = "Zenmark/" + version
	o := updatesOptions{
		Events: events, Version: version, ConfigPath: filepath.Join(configDir, "config.yml"),
		StateDir: filepath.Join(configDir, "updates"), CacheDir: cacheDir, Quit: quit,
	}
	o.Keys = updates.BuiltInKeys()
	o.AppInstaller = runtime.GOOS == "windows"
	if open != nil {
		o.Open = open
	}
	return newUpdates(o)
}

func (u *Updates) statePath() string { return filepath.Join(u.o.StateDir, "updates.json") }

func (u *Updates) target() string { return updates.AppBundle(u.o.Exe) }

// ---- the schedule

// Start begins the background work: the first check 30 seconds after launch, then every day (or week, as
// updates.check says). It also marks the app as running for `zenmd update`, and finds out whether this
// launch follows an update. A build without the feature does nothing.
func (u *Updates) Start() {
	if requireFeature("updates") != nil || u.o.AppInstaller {
		return
	}
	os.MkdirAll(u.o.StateDir, 0o700)
	updates.MarkRunning(u.o.StateDir, u.o.Pid)
	u.afterUpdate()
	u.mu.Lock()
	u.stopped = false
	u.stopTimer = u.o.Clock.AfterFunc(firstCheckAfter, u.tick)
	u.mu.Unlock()
}

// Stop ends the schedule and removes the running marker.
func (u *Updates) Stop() {
	u.mu.Lock()
	u.stopped = true
	if u.stopTimer != nil {
		u.stopTimer()
	}
	if u.dlCancel != nil {
		u.dlCancel()
	}
	u.mu.Unlock()
	if hasFeature("updates") {
		updates.ClearRunning(u.o.StateDir)
	}
}

func (u *Updates) tick() {
	p := u.prefs()
	if p.Check != "off" {
		u.check(context.Background())
	}
	every := 24 * time.Hour
	if p.Check == "weekly" {
		every = 7 * 24 * time.Hour
	}
	u.mu.Lock()
	if !u.stopped {
		u.stopTimer = u.o.Clock.AfterFunc(every, u.tick)
	}
	u.mu.Unlock()
}

// afterUpdate reads what the last run left: an install that went through (shown once, cache removed) or
// one that failed (the helper's note).
func (u *Updates) afterUpdate() {
	saved := updates.LoadState(u.statePath())
	u.mu.Lock()
	if p := saved.Installing; p != nil {
		if p.Version == u.o.Version {
			u.updated, u.updatedNote = p.Version, p.Notes
			pruneCache(u.o.CacheDir)
		}
		saved.Installing = nil
		updates.SaveState(u.statePath(), saved)
	}
	if n := updates.ReadNote(); n != "" {
		u.note = n
		updates.ClearNote()
	}
	u.mu.Unlock()
}

// pruneCache removes the folders of every version from the cache.
func pruneCache(dir string) {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if e.IsDir() && updates.IsSemver(e.Name()) {
			os.RemoveAll(filepath.Join(dir, e.Name()))
		}
	}
}

// ---- the service methods

// UpdateStatus is where the update is. A note and "updated to" are given once.
func (u *Updates) UpdateStatus() (updates.Status, error) {
	if err := requireFeature("updates"); err != nil {
		return updates.Status{}, err
	}
	u.adopt()
	u.mu.Lock()
	s := u.snapshotLocked()
	u.note, u.updated, u.updatedNote = "", "", ""
	u.mu.Unlock()
	return s, nil
}

// CheckForUpdates checks at once, whatever updates.check says.
func (u *Updates) CheckForUpdates() (updates.Status, error) {
	if err := requireFeature("updates"); err != nil {
		return updates.Status{}, err
	}
	if u.o.AppInstaller {
		err := u.o.Open(appInstallerURL)
		return updates.Status{Current: u.o.Version, State: updates.StateIdle, Note: appInstallerNote, Prefs: u.prefs()}, err
	}
	u.check(context.Background())
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.snapshotLocked(), nil
}

// DownloadUpdate downloads and checks the update that CheckForUpdates found (updates.download: ask).
func (u *Updates) DownloadUpdate() error {
	if err := requireFeature("updates"); err != nil {
		return err
	}
	u.mu.Lock()
	ok := u.m.Version != "" && (u.st.State == updates.StateAvailable || u.st.State == updates.StateError)
	u.mu.Unlock()
	if !ok {
		return errors.New("there is no update to download")
	}
	u.download()
	return nil
}

// RestartToUpdate quits through the normal path (unsaved pages are asked about first) and installs the
// update. When the folder that holds the app is not writable it opens the checked DMG instead.
func (u *Updates) RestartToUpdate() error {
	if err := requireFeature("updates"); err != nil {
		return err
	}
	u.mu.Lock()
	if u.st.State != updates.StateReady {
		u.mu.Unlock()
		return errors.New("no update is ready")
	}
	if !u.o.Writable(u.target()) {
		dmg := u.dmg
		u.note = dragNote
		u.mu.Unlock()
		err := u.o.Open(dmg)
		u.emit()
		return err
	}
	u.requested = true
	u.mu.Unlock()
	u.o.Quit()
	return nil
}

// BeforeQuit is the quit hook: call it when the app has decided to quit (every page is settled). With an
// update ready it starts the new bundle's helper, which installs once this process is gone, and returns true.
// updates.install: ask installs only after Restart now. A download still running is cancelled and nothing is
// installed.
func (u *Updates) BeforeQuit() bool {
	if requireFeature("updates") != nil {
		return false
	}
	u.adopt()
	u.mu.Lock()
	if u.dlCancel != nil {
		u.dlCancel()
	}
	if u.st.State != updates.StateReady || u.spawned {
		u.mu.Unlock()
		return u.spawned
	}
	if u.prefsLocked().Install != "on-quit" && !u.requested {
		u.mu.Unlock()
		return false
	}
	target := u.target()
	if target == "" || !u.o.Writable(target) {
		u.mu.Unlock()
		return false
	}
	staged := u.staged
	helper := filepath.Join(staged, "Contents", "MacOS", "zenmd")
	saved := updates.LoadState(u.statePath())
	saved.Installing = &updates.Pending{Version: u.m.Version, Notes: u.m.Notes}
	u.mu.Unlock()

	os.MkdirAll(u.o.StateDir, 0o700)
	updates.SaveState(u.statePath(), saved)
	if err := u.o.Spawn(helper, "__install-update", strconv.Itoa(u.o.Pid), staged, target); err != nil {
		log.Printf("updates: could not start the installer: %v", err)
		saved.Installing = nil
		updates.SaveState(u.statePath(), saved)
		return false
	}
	u.mu.Lock()
	u.spawned = true
	u.mu.Unlock()
	return true
}

// QuitCancelled tells the service the quit did not happen: a Restart now no longer installs.
func (u *Updates) QuitCancelled() {
	u.mu.Lock()
	u.requested = false
	u.mu.Unlock()
}

// MenuLabel is the text of the Zenmark menu item: Check for Updates…, Download Zenmark 0.9.1… or Restart to
// Update…. A build without the feature has none ("").
func (u *Updates) MenuLabel() string {
	if requireFeature("updates") != nil {
		return ""
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	switch u.st.State {
	case updates.StateReady:
		return "Restart to Update…"
	case updates.StateAvailable:
		return "Download Zenmark " + u.st.Latest + "…"
	}
	return "Check for Updates…"
}

// OpenReleasePage opens the releases page, for a build that cannot install the update itself.
func (u *Updates) OpenReleasePage() error {
	if err := requireFeature("updates"); err != nil {
		return err
	}
	return u.o.Open(releasePage)
}

// SetUpdatePrefs saves the three settings in config.yml (the rest of the file stays).
func (u *Updates) SetUpdatePrefs(p updates.Prefs) (updates.Status, error) {
	if err := requireFeature("updates"); err != nil {
		return updates.Status{}, err
	}
	if !p.Valid() {
		return updates.Status{}, errors.New("not a valid setting for automatic updates")
	}
	if err := writePrefs(u.o.ConfigPath, p); err != nil {
		return updates.Status{}, err
	}
	u.emit()
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.snapshotLocked(), nil
}

// ---- checking and downloading

func (u *Updates) check(ctx context.Context) {
	u.adopt()
	u.mu.Lock()
	switch u.st.State {
	case updates.StateChecking, updates.StateDownloading:
		u.mu.Unlock()
		return
	}
	prev := u.st
	u.st.State = updates.StateChecking
	u.st.Error, u.st.Why = "", ""
	u.mu.Unlock()
	u.emit()

	saved := updates.LoadState(u.statePath())
	res, err := updates.Check(ctx, u.o.Fetch, u.o.Keys, u.o.System, u.o.Version, saved.Seen)

	u.mu.Lock()
	u.st.CheckedAt = u.o.Clock.Now()
	switch {
	case err != nil:
		u.st.State, u.st.Error = updates.StateError, errorText(err)
		u.mu.Unlock()
		u.emit()
		return
	case res.Replay: // an old manifest: ignored, the state stays
		keep := prev
		keep.CheckedAt = u.st.CheckedAt
		u.st = keep
		u.mu.Unlock()
		u.emit()
		return
	}
	if v := updates.Max(saved.Seen, res.Manifest.Version); v != saved.Seen {
		saved.Seen = v
		os.MkdirAll(u.o.StateDir, 0o700)
		updates.SaveState(u.statePath(), saved)
	}
	if !res.Newer {
		u.st.State, u.st.Latest, u.st.Notes, u.st.Date = updates.StateUpToDate, res.Manifest.Version, "", ""
		u.mu.Unlock()
		u.emit()
		return
	}
	alreadyReady := prev.State == updates.StateReady && u.m.Version == res.Manifest.Version && u.staged != ""
	u.m = res.Manifest
	u.st.Latest, u.st.Notes, u.st.Date = res.Manifest.Version, res.Manifest.Notes, res.Manifest.Date
	if alreadyReady {
		u.st.State = updates.StateReady
		u.mu.Unlock()
		u.emit()
		return
	}
	u.mu.Unlock()

	if why := u.cannotInstall(); why != "" {
		u.mu.Lock()
		u.st.State, u.st.Why = updates.StateCannotInstall, why
		u.mu.Unlock()
		u.emit()
		return
	}
	if u.prefs().Download == "auto" {
		u.mu.Lock()
		u.st.State = updates.StateDownloading
		u.st.Progress = 0
		u.mu.Unlock()
		u.emit()
		u.o.Go(u.download)
		return
	}
	u.mu.Lock()
	u.st.State = updates.StateAvailable
	u.mu.Unlock()
	u.emit()
}

func errorText(err error) string {
	var ce *updates.CheckError
	switch {
	case errors.Is(err, updates.ErrNoKeys):
		return updates.ErrNoKeys.Error()
	case errors.As(err, &ce):
		return ce.Message
	}
	return updates.MsgNotChecked
}

// cannotInstall is why this running app cannot install the update, or "".
func (u *Updates) cannotInstall() string {
	id := u.identity()
	if why := updates.CannotInstall(u.o.Version, u.o.Exe, id); why != "" {
		return why
	}
	if t := u.target(); t == "" || !u.o.Writable(t) {
		return "folder not writable"
	}
	return ""
}

func (u *Updates) identity() updates.Identity {
	u.mu.Lock()
	if u.ident != nil {
		defer u.mu.Unlock()
		return *u.ident
	}
	u.mu.Unlock()
	id, _ := u.o.Identity(u.o.Exe)
	u.mu.Lock()
	u.ident = &id
	u.mu.Unlock()
	return id
}

// download downloads the update in u.m, checks the app and marks it ready. A quit cancels it.
func (u *Updates) download() {
	u.mu.Lock()
	if u.dlCancel != nil || u.m.Version == "" {
		u.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	u.dlCancel = cancel
	m := u.m
	u.st.State, u.st.Progress, u.st.Error = updates.StateDownloading, 0, ""
	u.mu.Unlock()
	u.emit()
	defer func() {
		cancel()
		u.mu.Lock()
		u.dlCancel = nil
		u.mu.Unlock()
	}()

	last := -1
	dmg, err := u.o.Download(ctx, m, u.o.CacheDir, func(done, total int64) {
		if total <= 0 {
			return
		}
		pct := int(done * 100 / total)
		if pct == last {
			return
		}
		last = pct
		u.mu.Lock()
		u.st.Progress = pct
		u.mu.Unlock()
		u.emit()
	})
	if err != nil {
		u.failDownload(ctx, "The update could not be downloaded.")
		return
	}
	want := u.identity()
	want.Version = m.Version
	staged, err := u.o.Verify(dmg, filepath.Join(u.o.CacheDir, m.Version), want)
	if err != nil {
		os.RemoveAll(filepath.Join(u.o.CacheDir, m.Version))
		u.failDownload(ctx, "The downloaded update was rejected: "+err.Error())
		return
	}
	u.mu.Lock()
	u.dmg, u.staged = dmg, staged
	u.st.State, u.st.Progress, u.st.Error = updates.StateReady, 100, ""
	u.mu.Unlock()
	u.emit()
}

func (u *Updates) failDownload(ctx context.Context, text string) {
	u.mu.Lock()
	if ctx.Err() != nil { // the app is quitting: not an error, and nothing is kept
		u.st.State = updates.StateAvailable
	} else {
		u.st.State, u.st.Error = updates.StateError, text
	}
	u.mu.Unlock()
	u.emit()
}

// adopt picks up an update that `zenmd update` checked and staged while the app was running.
func (u *Updates) adopt() {
	if requireFeature("updates") != nil {
		return
	}
	r, ok := updates.ReadReady(u.o.StateDir)
	if !ok {
		return
	}
	u.mu.Lock()
	if u.st.State == updates.StateReady {
		u.mu.Unlock()
		return
	}
	info, err := os.Stat(r.App)
	if err != nil || !info.IsDir() || !updates.Newer(updates.Manifest{Version: r.Version}, u.o.Version, "") {
		u.mu.Unlock()
		updates.ClearReady(u.o.StateDir)
		return
	}
	u.m = updates.Manifest{Version: r.Version, Notes: r.Notes, Date: r.Date}
	u.dmg, u.staged = r.DMG, r.App
	u.st.State, u.st.Latest, u.st.Notes, u.st.Date, u.st.Error, u.st.Progress = updates.StateReady, r.Version, r.Notes, r.Date, "", 100
	u.mu.Unlock()
	updates.ClearReady(u.o.StateDir)
	u.emit()
}

// ---- status and events

func (u *Updates) snapshotLocked() updates.Status {
	s := u.st
	s.Current = u.o.Version
	s.Prefs = u.prefsLocked()
	s.Note, s.Updated, s.UpdatedNotes = u.note, u.updated, u.updatedNote
	return s
}

func (u *Updates) emit() {
	u.mu.Lock()
	s := u.snapshotLocked()
	watchers := append([]func(){}, u.watchers...)
	u.mu.Unlock()
	if u.o.Events != nil {
		u.o.Events.Emit("updates:changed", s)
	}
	for _, f := range watchers {
		f()
	}
}

// OnChange calls fn each time the update state changes (the menu item's label follows it).
func (u *Updates) OnChange(fn func()) {
	u.mu.Lock()
	u.watchers = append(u.watchers, fn)
	u.mu.Unlock()
}

// MenuAction is what Zenmark › Check for Updates… does: with an update ready it restarts to install it, with
// one to download (updates.download: ask) it downloads, and otherwise it shows Settings › Updates (show)
// and checks at once.
func (u *Updates) MenuAction(show func()) {
	if requireFeature("updates") != nil {
		return
	}
	if u.o.AppInstaller {
		_ = u.o.Open(appInstallerURL)
		return
	}
	u.adopt()
	u.mu.Lock()
	state := u.st.State
	u.mu.Unlock()
	switch state {
	case updates.StateReady:
		_ = u.RestartToUpdate()
	case updates.StateAvailable:
		if show != nil {
			show()
		}
		_ = u.DownloadUpdate()
	default:
		if show != nil {
			show()
		}
		_, _ = u.CheckForUpdates()
	}
}

func (u *Updates) prefs() updates.Prefs {
	return readPrefs(u.o.ConfigPath)
}

func (u *Updates) prefsLocked() updates.Prefs { return readPrefs(u.o.ConfigPath) }

// ---- config.yml

// readPrefs reads `updates:` of the global config.yml; a missing file, a missing key or a bad value is the default.
func readPrefs(path string) updates.Prefs {
	p := updates.DefaultPrefs()
	data, err := os.ReadFile(path)
	if err != nil {
		return p
	}
	var doc struct {
		Updates map[string]any `yaml:"updates"`
	}
	if yaml.Unmarshal(data, &doc) != nil {
		return p
	}
	str := func(key string) string { s, _ := doc.Updates[key].(string); return s }
	got := updates.Prefs{Check: str("check"), Download: str("download"), Install: str("install")}
	if got.Check != "" && (updates.Prefs{Check: got.Check, Download: p.Download, Install: p.Install}).Valid() {
		p.Check = got.Check
	}
	if got.Download != "" && (updates.Prefs{Check: p.Check, Download: got.Download, Install: p.Install}).Valid() {
		p.Download = got.Download
	}
	if got.Install != "" && (updates.Prefs{Check: p.Check, Download: p.Download, Install: got.Install}).Valid() {
		p.Install = got.Install
	}
	return p
}

// writePrefs sets updates.check, updates.download and updates.install in config.yml, keeping the other keys and comments.
func writePrefs(path string, p updates.Prefs) error {
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	var doc yaml.Node
	if len(bytes.TrimSpace(data)) > 0 {
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return fmt.Errorf("config.yml is not valid YAML: %w", err)
		}
	}
	if doc.Kind == 0 {
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	top := doc.Content[0]
	if top.Kind != yaml.MappingNode {
		return errors.New("config.yml is not a mapping of keys")
	}
	sub := yamlMapping(top, "updates")
	for _, kv := range [][2]string{{"check", p.Check}, {"download", p.Download}, {"install", p.Install}} {
		setYAMLString(sub, kv[0], kv[1])
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return err
	}
	enc.Close()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return config.WriteAtomic(path, buf.Bytes(), 0o644)
}

func yamlMapping(m *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			if m.Content[i+1].Kind != yaml.MappingNode {
				m.Content[i+1] = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			}
			return m.Content[i+1]
		}
	}
	v := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, v)
	return v
}

func setYAMLString(m *yaml.Node, key, val string) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: val}
			return
		}
	}
	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: val})
}

// updatesFolderWarning is the warning for a folder's .zenmd.yml that has an updates: key: updates are a
// setting of this Mac (config.yml) and the folder's key is ignored. "" when there is none.
func updatesFolderWarning(yml []byte) string {
	var top map[string]any
	if yaml.Unmarshal(yml, &top) != nil {
		return ""
	}
	if _, ok := top["updates"]; !ok {
		return ""
	}
	return "updates: is a setting of this Mac (config.yml); the key in .zenmd.yml is ignored"
}

// UpdatesService is what the page can call (the Wails service): the six methods of the feature and nothing
// else. The quit hook, Start, Stop and the menu's callbacks stay on Updates, out of the page's reach.
type UpdatesService struct{ u *Updates }

// Service is the bound service of u.
func (u *Updates) Service() *UpdatesService { return &UpdatesService{u} }

// UpdateStatus is where the update is. A note and "updated to" are given once.
func (s *UpdatesService) UpdateStatus() (updates.Status, error) { return s.u.UpdateStatus() }

// CheckForUpdates checks at once, whatever updates.check says.
func (s *UpdatesService) CheckForUpdates() (updates.Status, error) { return s.u.CheckForUpdates() }

// DownloadUpdate downloads and checks the update that CheckForUpdates found (updates.download: ask).
func (s *UpdatesService) DownloadUpdate() error { return s.u.DownloadUpdate() }

// RestartToUpdate quits through the normal path and installs the update.
func (s *UpdatesService) RestartToUpdate() error { return s.u.RestartToUpdate() }

// OpenReleasePage opens the releases page.
func (s *UpdatesService) OpenReleasePage() error { return s.u.OpenReleasePage() }

// SetUpdatePrefs saves the three settings in config.yml.
func (s *UpdatesService) SetUpdatePrefs(p updates.Prefs) (updates.Status, error) {
	return s.u.SetUpdatePrefs(p)
}
