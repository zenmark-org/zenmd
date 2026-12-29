package session

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/dialects"
	"github.com/zenmark-org/zenmd/engine/extplugins"
	"github.com/zenmark-org/zenmd/engine/index"
	"github.com/zenmark-org/zenmd/engine/layouts"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/render"
	"github.com/zenmark-org/zenmd/engine/scriptplugins"
	"github.com/zenmark-org/zenmd/engine/watch"
	"github.com/zenmark-org/zenmd/engine/workspace"
)

// Event names the session emits.
const (
	EventWorkspaceChanged = "workspace:changed"
	EventPageChanged      = "page:changed"
	// EventPluginsChanged (no payload) follows any change to the external
	// plugin set or to a trust decision, and a folder open: the page side
	// unmounts its plugins and loads them again from the current page.
	EventPluginsChanged = "plugins:changed"
)

// Events delivers the session's events (docs/wiki/PLAN.md "Service API"); the app
// forwards them to its frontend. A session works without one.
type Events interface {
	Emit(name string, data any)
}

// Prompter asks the user a yes/no question: allow a plugin or a layout. A
// session without one never asks and never decides anything.
//
// A prompter may also implement TrustPrompter (a dedicated trust dialog) and
// Readier (cannot show anything yet, at start-up).
type Prompter interface {
	Confirm(message string) bool
}

// TrustPrompter is implemented by prompters that have a dedicated trust prompt.
type TrustPrompter interface{ ConfirmTrust(message string) bool }

// Readier is implemented by prompters that cannot show anything yet at
// start-up (before the application window exists).
type Readier interface{ Ready() bool }

// NavNode, Workspace, Crumb, Page and Startup are the JSON shapes of
// docs/wiki/PLAN.md "Service API".
type NavNode struct {
	Title    string    `json:"title"`
	Path     string    `json:"path"`
	Kind     string    `json:"kind"`
	Children []NavNode `json:"children"`
}

// Workspace is the open folder: its name, home page and sidebar tree.
type Workspace struct {
	Root  string `json:"root"`
	Name  string `json:"name"`
	Home  string `json:"home"`
	Title string `json:"title"` // the home page's first heading, else Name
	Logo  string `json:"logo"`  // "/_ws/<path>" of the folder's logo, "" for Zenmark's mark
	// ConfigFile is the name of the folder's settings file in use: ".zenmd.yml", or the old name while only that exists.
	ConfigFile string    `json:"configFile,omitempty"`
	Tree       []NavNode `json:"tree"`
	// Single is set when one markdown file was opened on its own (OpenFile): the folder is not scanned, Tree
	// has the one page, and File is its name. Name is then the file's name too.
	Single bool   `json:"single,omitempty"`
	File   string `json:"file,omitempty"`
}

// Crumb is one step of a page's breadcrumb.
type Crumb struct {
	Title string `json:"title"`
	Path  string `json:"path"`
}

// PageAssets are the stylesheets and scripts a page loads, as URLs.
type PageAssets struct {
	CSS []string `json:"css"`
	JS  []string `json:"js"`
}

// PageLayout is the layout a page is shown with; article and builtin when it
// chose none.
type PageLayout struct {
	Name   string `json:"name"`
	Source string `json:"source"` // builtin | folder | user
}

// Page is a rendered page: its HTML, frontmatter, layout, breadcrumb, assets and warnings.
type Page struct {
	Layout      PageLayout     `json:"layout"`
	Path        string         `json:"path"`
	Title       string         `json:"title"`
	HTML        string         `json:"html"`
	Frontmatter map[string]any `json:"frontmatter"`
	Breadcrumb  []Crumb        `json:"breadcrumb"`
	Assets      PageAssets     `json:"assets"`
	Warnings    []string       `json:"warnings"`
	// Structure is what the page lacks against its page template and its layout's structure
	// (engine/structure), for Problems › Structure; empty when it follows them.
	Structure []StructureProblem `json:"structure"`
	// Template is the page template the page follows and why (Page Info); Outline is that template's named
	// sections with what the page has (the editor's outline strip), [] when it follows none.
	Template TemplateWhy   `json:"template"`
	Outline  []OutlineItem `json:"outline"`
}

// AddonInfo is one add-on of an app's build as the frontend sees it (kit/addons).
type AddonInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Summary string `json:"summary"`
	// Status is one line about the add-on as it is now (kit/addons Addon.Status); empty when it has none.
	Status string `json:"status,omitempty"`
}

// BuildInfo is what an app's build is made of (kit/assembly): its features, add-ons,
// built-in plugins, layouts, site templates and theme. Settings › This build
// and `zenmd version --verbose` show it.
type BuildInfo struct {
	App       string      `json:"app"`
	Features  []string    `json:"features"`
	Addons    []AddonInfo `json:"addons"`
	Plugins   []string    `json:"plugins"`
	Layouts   []string    `json:"layouts"`
	Templates []string    `json:"templates"` // the blueprints (the assembly's templates: key)
	// PageTemplates are the built-in page templates; the app sets them.
	PageTemplates []string `json:"pageTemplates,omitempty"`
	Dialects      []string `json:"dialects"`
	Theme         string   `json:"theme"`
	// Version is the app's version ("dev" when unstamped), shown in Zenmark › About; set by the app, not the assembly.
	Version string `json:"version,omitempty"`
}

// Startup is what an app shows first: the workspace, the page, the mode and,
// when the folder given at launch did not open, why. The app fills Addons with
// the add-ons its build includes (none: omitted).
type Startup struct {
	Workspace *Workspace  `json:"workspace"`
	Page      string      `json:"page"`
	Mode      string      `json:"mode"`
	Error     string      `json:"error,omitempty"` // the folder given at launch did not open: why
	Addons    []AddonInfo `json:"addons,omitempty"`
	Build     *BuildInfo  `json:"build,omitempty"` // the app's assembly; nil for an embedder that sets none
	// DialectHint is the id of a markdown dialect the folder looks written for
	// and has not turned on (Session.DialectHint), or empty.
	DialectHint string `json:"dialectHint,omitempty"`
}

// PageChanged is the payload of page:changed.
type PageChanged struct {
	Path string `json:"path"`
	// Dependent is set when the page's file did not change but what it shows
	// did: a glossary index or a term page whose folder gained, lost or
	// changed a term, or a page that lists the folder's pages (Context.Pages)
	// whose list changed. The page view re-renders; the editor has nothing to
	// reload.
	Dependent bool `json:"dependent,omitempty"`
}

// ErrNoWorkspace is returned by calls that need an open folder when there is none.
var ErrNoWorkspace = errors.New("no folder is open")

var errNoWorkspace = ErrNoWorkspace

// Session holds the open folder and everything derived from it. All fields
// below mu are swapped together.
type Session struct {
	base       *plugins.Registry // built-in plugins
	reg        *plugins.Registry // base plus the allowed plugins of the open folder (guarded by mu)
	globalPath string
	output     string            // Options.Output
	navFolders string            // Options.NavFolders
	export     map[string]string // Options.Export
	readOnly   bool              // Options.ReadOnly: writes return ErrReadOnly
	configDir  string            // settings folder: user plugins, trust, plugin data; "" for none
	events     Events
	prompter   Prompter
	version    string           // asset versioning of the built-ins
	runtime    fs.FS            // the browser runtime for Build and Print
	presets    fs.FS            // the built-in site templates
	pagePre    fs.FS            // the built-in page templates
	tmplNotes  []string         // what happened to the templates folder, shown under Problems on every page (guarded by mu)
	now        func() time.Time // the clock of the print cover's date
	buildMu    sync.Mutex
	building   *runningBuild // the build in progress (buildui.go), guarded by buildMu
	preview    string        // the temporary folder of the last theme preview (theme.go), guarded by buildMu
	trust      *extplugins.Trust
	lbase      *layouts.Registry  // built-in layouts
	dbase      *dialects.Registry // markdown dialects the build has
	hints      hintStore          // dismissed dialect hints (dialects.go)
	lreg       *layouts.Registry  // lbase plus the allowed layouts of the open folder (guarded by mu)
	lay        *layoutState       // guarded by mu
	site       *layoutSite        // where pages sit in the folder (guarded by mu)
	ext        *extState          // guarded by mu
	streams    streams            // running plugin streams (stream.go)
	spelling   spellingMemory     // the words spelling marked in each page, for SelectionInfo (dictionary.go)
	reloadMu   sync.Mutex         // serialises loading the external plugins (open, trust changes, plugin edits)
	life       context.Context
	stop       context.CancelFunc // ends every plugin call (the session closes)

	mu      sync.Mutex
	ws      *workspace.Workspace
	cfg     *config.Config
	r       *render.Renderer
	idx     *index.Index
	tree    []NavNode
	slugs   map[string]string   // frontmatter slug -> path
	navWarn map[string][]string // lower-cased path -> duplicate slug warnings
	current string              // last page served

	pview      *pagesView // the folder's pages for Context.Pages (pagecheck.go; guarded by mu)
	pagesStale bool       // the pages changed since the last page:changed round (guarded by mu)
	usersMu    sync.Mutex
	pageUsers  map[string]bool // pages whose last render called Context.Pages (guarded by usersMu)

	noWatch bool // open does not start a watcher (the static build)

	watchMu  sync.Mutex          // serialises watcher start/stop
	w        interface{ Stop() } // *watch.Watcher for a folder, a fileWatcher for one file
	watchGen int                 // bumped by every start and stop; a late async start compares it

	openMu      sync.Mutex
	openCancel  context.CancelFunc // cancels the open in progress, nil when none
	openGen     int
	openTimeout time.Duration // 0 = from limits.openTimeout (tests set it)

	indexCtx     context.Context       // set while open indexes: cancel stops the index (guarded by mu)
	indexStep    func(done, total int) // progress of that index (guarded by mu)
	indexErr     error                 // why that index stopped (guarded by mu)
	logo         string                // the logo URL the frontend last got, to tell when it changed (guarded by mu)
	pageCount    int                   // pages the last index covered, for the log (guarded by mu)
	indexTook    time.Duration         // how long that index took (guarded by mu)
	noticeLogged string                // the config notice already in the log (guarded by mu)
	configFile   string                // the settings file name the frontend last got (guarded by mu)
	logoWarned   string                // the logo path already reported in the log (guarded by mu)
}

// Options configures a Session; every field is optional.
type Options struct {
	GlobalPath  string             // config.yml; "" for none
	ConfigDir   string             // trust, plugin data, user plugins/layouts, templates; default: the folder of GlobalPath
	Registry    *plugins.Registry  // built-in plugins; nil = the default set
	Layouts     *layouts.Registry  // built-in layouts; nil = the default set
	Dialects    *dialects.Registry // markdown dialects the build has; the folder's .zenmd.yml turns them on; nil = the default set
	Events      Events             // may be nil
	Prompter    Prompter           // may be nil: never asks
	Runtime     fs.FS              // the browser runtime (zen.js, zen.css) for Build and Print; nil = the embedded runtime package
	Presets     fs.FS              // the built-in site templates; nil = the default set
	PagePresets fs.FS              // the built-in page templates; nil = the default set
	Watch       bool               // live reload: watch the open folder
	ReadOnly    bool               // refuse every write to the folder and the settings files (ErrReadOnly); reading and exporting still work
	Version     string             // asset versioning of the built-ins; "" = "dev"
	// Output and Export say what this session renders for: Output is "site" or "print" for a headless session that
	// renders an export (Context.Output), Export its export options (Context.Export). The app's reading session sets
	// neither, so its pages never carry what an export asked for.
	Output string
	Export map[string]string
	// NavFolders overrides the nav.folders config key: "auto" or "off"; "" follows the config.
	NavFolders string
}

// New creates a session with no folder open. Call Close when done.
func New(o Options) *Session {
	configDir := o.ConfigDir
	if configDir == "" && o.GlobalPath != "" {
		configDir = filepath.Dir(o.GlobalPath)
	}
	reg := o.Registry
	if reg == nil {
		reg = DefaultPlugins()
	}
	version := o.Version
	if version == "" {
		version = "dev"
	}
	if reg.AssetVersion() == "" {
		reg.SetAssetVersion(version) // built-in assets are versioned by the app version
	}
	lbase := o.Layouts
	if lbase == nil {
		lbase = builtins.Layouts(version)
	}
	presets := o.Presets
	if presets == nil {
		presets = builtins.SiteTemplates()
	}
	pagePre := o.PagePresets
	if pagePre == nil {
		pagePre = builtins.PageTemplates()
	}
	dbase := o.Dialects
	if dbase == nil {
		dbase = builtins.Dialects()
	}
	life, stop := context.WithCancel(context.Background())
	s := &Session{
		base: reg, reg: reg, lbase: lbase, lreg: lbase, dbase: dbase,
		globalPath: o.GlobalPath, configDir: configDir,
		events: o.Events, prompter: o.Prompter,
		version: version, runtime: o.Runtime, presets: presets, pagePre: pagePre, now: time.Now,
		trust: extplugins.LoadTrust(""), life: life, stop: stop,
		noWatch: !o.Watch, readOnly: o.ReadOnly, output: o.Output, export: o.Export, navFolders: o.NavFolders,
	}
	if configDir != "" {
		s.trust = extplugins.LoadTrust(filepath.Join(configDir, "trusted-plugins.yml"))
	}
	return s
}

// DefaultPlugins is the built-in plugin set (builtins.Plugins), in order:
// codeblock, diagram, check, quiz, sandbox.
func DefaultPlugins() *plugins.Registry { return builtins.Plugins() }

// Close stops the watcher, every plugin call, the streams and the script
// helpers. The session is not used afterwards.
func (s *Session) Close() {
	s.stopWatch()
	s.stop()              // ends every plugin call
	scriptplugins.Reset() // the script helpers go with them
	s.streams.cancelAll()
	s.streams.wait(3 * time.Second)
	s.buildMu.Lock()
	if s.preview != "" {
		_ = os.RemoveAll(s.preview) // the last theme preview
		s.preview = ""
	}
	s.buildMu.Unlock()
}

// emit sends an event unless there is nobody to send it to.
func (s *Session) emit(name string, data any) {
	if s.events != nil {
		s.events.Emit(name, data)
	}
}

// stopWatch ends the watcher; a watcher still starting is dropped. It must
// not be called from the watch callback.
func (s *Session) stopWatch() {
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	s.watchGen++ // a watcher still starting is dropped
	if s.w != nil {
		s.w.Stop()
		s.w = nil
	}
}

// rebuildLocked reloads config, renderer and index and reports whether the
// tree changed.
func (s *Session) rebuildLocked() bool {
	if s.ws == nil {
		s.cfg, s.r, s.idx, s.tree, s.slugs, s.navWarn = nil, nil, nil, nil, nil, nil
		s.pview, s.pagesStale = nil, false
		return true
	}
	s.cfg = config.Load(s.globalPath, s.configRootLocked())
	s.logNoticeLocked()
	// Options with scope user come from the global config only.
	global := config.Load(s.globalPath, "").ForPage(nil)
	s.reg.SetUserOptions(func(id string) map[string]any {
		_, opts, _ := global.Plugin(id)
		return opts
	})
	s.r = render.New(s.reg, s.cfg, &slugResolver{ws: s.ws, slugs: s.slugs}).WithLayouts(s.lreg, s.siteOrNil()).WithDialects(s.dbase).WithOutput(s.output, s.export).WithReadOnly(s.readOnly) // reindex refreshes the slugs
	return s.reindexLocked()
}

// ConfigNotice is the text of the Problems item for a folder that still has
// the old settings file (or both files): "" when it has not, or none is open.
func (s *Session) ConfigNotice() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ws == nil {
		return ""
	}
	return s.cfg.Notice()
}

// logNoticeLocked writes the config notice to the log once for as long as it
// stays the same.
func (s *Session) logNoticeLocked() {
	n := s.cfg.Notice()
	if n != "" {
		n = s.ws.Root() + "\x00" + n // another folder with the same notice is logged too
	}
	if n != s.noticeLogged && n != "" {
		slog.Warn(s.cfg.Notice(), "source", "workspace")
	}
	s.noticeLogged = n
}

// reindexLocked rebuilds the index and reports whether the tree changed.
func (s *Session) reindexLocked() bool {
	files := s.ws.Opened() // the listing open made, once
	var err error
	if files == nil {
		files, err = s.ws.Files()
	}
	if err != nil && s.idx != nil {
		// The folder grew past the limits while open: keep the current tree.
		return false
	}
	s.pageCount = len(files)
	srcs := make(map[string][]byte, len(files))
	read := func(p string) []byte {
		if b, ok := srcs[p]; ok {
			return b
		}
		b, _ := s.ws.Read(p)
		srcs[p] = b
		return b
	}
	// Frontmatter first: slugs decide which links are internal.
	metas := make(map[string]index.Meta, len(files))
	fms := make(map[string]map[string]any, len(files)) // the frontmatter of every page, for Context.Pages
	slugOf := map[string]string{}
	known := make(map[string]bool, len(files))
	for i, p := range files {
		if i&63 == 0 && s.indexStoppedLocked() {
			return false
		}
		known[strings.ToLower(p)] = true
		fm, _, _ := config.SplitFrontmatter(read(p))
		m, slug, _ := index.ParseMeta(fm) // warnings are added when the page renders
		metas[p] = m
		fms[p] = fm
		if slug != "" {
			slugOf[p] = slug
		}
	}
	slugs, dup := buildSlugs(slugOf)
	s.navWarn = make(map[string][]string, len(dup))
	for p, w := range dup {
		s.navWarn[strings.ToLower(p)] = w
	}
	s.slugs = slugs
	s.r = render.New(s.reg, s.cfg, &slugResolver{ws: s.ws, slugs: slugs}).WithLayouts(s.lreg, s.siteOrNil()).WithDialects(s.dbase).WithOutput(s.output, s.export).WithReadOnly(s.readOnly)
	s.r = s.r.WithLinkPages(filePages(files)) // glob toctree entries count for the sidebar on the first build
	meta := func(p string) index.Meta {
		m := metas[p]
		if m.Parent != "" && !known[strings.ToLower(m.Parent)] {
			if sp, ok := slugs[m.Parent]; ok {
				m.Parent = sp // files win over slugs
			}
		}
		return m
	}

	done := 0
	links := func(p string) []string {
		// Called once per page while the index is built: progress and cancel.
		if s.indexStoppedLocked() {
			return nil
		}
		done++
		if s.indexStep != nil {
			s.indexStep(done, len(files))
		}
		var out []string
		for _, l := range s.r.Links(p, read(p)) {
			if l.Kind == "internal" && l.Path != "" {
				out = append(out, l.Path)
			}
		}
		return out
	}
	ptitles := make(map[string]string, len(files))
	titles := func(p string) string {
		if s.indexStoppedLocked() {
			return ""
		}
		t := s.r.Title(p, read(p))
		ptitles[p] = t
		return t
	}
	folders := s.cfg.NavFolders()
	switch s.navFolders {
	case "auto":
		folders = true
	case "off":
		folders = false
	}
	idx := index.BuildWithOptions(files, s.ws.Home(), links, titles, meta, index.Options{Folders: folders})
	if s.indexStoppedLocked() {
		return false
	}
	changed := s.idx == nil || !s.idx.Equal(idx)
	s.idx = idx
	s.tree = navNodes(idx.Tree())
	s.site = newLayoutSite(s.ws, idx, s.tree, files, s.r.Title)
	view := newPagesView(s.ws.Root(), files, fms, func(p string) string {
		if t, ok := ptitles[p]; ok {
			return t
		}
		return s.r.Title(p, read(p)) // the index did not ask for it; the source is already read
	})
	s.setPagesLocked(view)
	s.r = s.r.WithLayouts(s.lreg, s.site).WithPages(view.list, s.pagesUsed)
	return changed
}

// indexStoppedLocked reports whether the index open is building was cancelled
// or ran out of time; the reason is kept in indexErr.
func (s *Session) indexStoppedLocked() bool {
	if s.indexErr != nil {
		return true
	}
	if s.indexCtx != nil {
		s.indexErr = s.indexCtx.Err()
	}
	return s.indexErr != nil
}

// siteOrNil is the layout site as a layouts.Site, nil (not a typed nil) when
// there is none yet.
func (s *Session) siteOrNil() layouts.Site {
	if s.site == nil {
		return nil
	}
	return s.site
}

func navNodes(ns []index.Node) []NavNode {
	out := make([]NavNode, 0, len(ns))
	for _, n := range ns {
		out = append(out, NavNode{Title: n.Title, Path: n.Path, Kind: n.Kind, Children: navNodes(n.Children)})
	}
	return out
}

func (s *Session) workspaceLocked() *Workspace {
	if s.ws == nil {
		return nil
	}
	logo := s.logoLocked()
	s.logo = logo
	file := ""
	if !s.ws.Single() { // one file has no settings file of its own
		_, legacy, _ := config.WorkspaceConfigPath(s.ws.Root())
		file = config.WorkspaceFile
		if legacy {
			file = config.LegacyWorkspaceFile
		}
	}
	s.configFile = file
	return &Workspace{Root: s.ws.Root(), Name: s.ws.Name(), Home: s.ws.Home(), Title: s.titleLocked(), Logo: logo, ConfigFile: file, Tree: s.tree,
		Single: s.ws.Single(), File: s.ws.File()}
}

// titleLocked is the folder's title for the sidebar: the first heading of the
// home page, from the index (no file is read), else the folder's name.
func (s *Session) titleLocked() string {
	home := s.ws.Home()
	if home == "" {
		return s.ws.Name()
	}
	var find func([]NavNode) string
	find = func(ns []NavNode) string {
		for _, n := range ns {
			if n.Kind == "page" && n.Path == home {
				return n.Title
			}
			if t := find(n.Children); t != "" {
				return t
			}
		}
		return ""
	}
	t := strings.TrimSpace(find(s.tree))
	// A page without a heading is titled by its file name: that is not a title.
	if t == "" || t == strings.TrimSuffix(path.Base(home), path.Ext(home)) {
		return s.ws.Name()
	}
	return t
}

// logoChangedLocked reports whether the logo URL differs from the one the
// frontend last got.
func (s *Session) logoChangedLocked() bool {
	if s.ws == nil {
		return false
	}
	return s.logoLocked() != s.logo
}

// configFileChangedLocked reports whether the name of the settings file in use
// differs from the one the frontend last got (the old file was renamed).
func (s *Session) configFileChangedLocked() bool {
	if s.ws.Single() {
		return false
	}
	_, legacy, _ := config.WorkspaceConfigPath(s.ws.Root())
	return legacy != (s.configFile == config.LegacyWorkspaceFile)
}

// logoLocked is the /_ws/ URL of the logo the config names, "" when there is
// none or it cannot be used. The file is opened through the workspace's
// confined asset access (inside the folder, an image, no link out of it), so a
// logo outside the folder falls back to the mark. A bad one is logged once.
func (s *Session) logoLocked() string {
	p := s.cfg.Logo()
	if p == "" {
		s.logoWarned = ""
		return ""
	}
	f, err := s.ws.Asset(p)
	if err != nil {
		if s.logoWarned != p {
			s.logoWarned = p
			slog.Warn("logo "+p+" is not used: "+err.Error(), "source", "workspace")
		}
		return ""
	}
	version := ""
	if fi, err := f.Stat(); err == nil {
		version = workspace.VersionOf(fi)
	}
	f.Close()
	s.logoWarned = ""
	segs := strings.Split(p, "/")
	for i, seg := range segs {
		segs[i] = url.PathEscape(seg)
	}
	u := "/_ws/" + strings.Join(segs, "/")
	if version != "" {
		u += "?v=" + url.QueryEscape(version)
	}
	return u
}

// Workspace is the open folder with its sidebar tree; nil when none is open.
func (s *Session) Workspace() *Workspace {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.workspaceLocked()
}

// Home is the page shown first in the open folder; "" when none is open.
func (s *Session) Home() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ws == nil {
		return ""
	}
	return s.ws.Home()
}

// Current is the page last served by Page, "" when none was.
func (s *Session) Current() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current
}

// renderSnap is what a render needs from the state, taken under the lock so
// the backends of external plugins run without holding it.
type renderSnap struct {
	r         *render.Renderer
	root      string
	extWarns  []string
	tmplWarns []string
	navWarn   []string
	idxWarn   []string
	crumbs    []Crumb
	structure structEnv
}

func (s *Session) snapLocked(path string) renderSnap {
	sn := renderSnap{r: s.r, root: s.ws.Root(), structure: s.structEnvLocked()}
	if s.ext != nil {
		sn.extWarns = append(sn.extWarns, s.ext.warns...)
	}
	sn.tmplWarns = append(sn.tmplWarns, s.tmplNotes...)
	sn.navWarn = append(sn.navWarn, s.navWarn[strings.ToLower(path)]...)
	sn.idxWarn = s.idx.Warnings(path)
	sn.crumbs = []Crumb{}
	for _, c := range s.idx.Breadcrumb(path) {
		sn.crumbs = append(sn.crumbs, Crumb{Title: c.Title, Path: c.Path})
	}
	return sn
}

// render runs the pipeline on src outside the state lock.
func (sn renderSnap) render(path string, src []byte) (Page, error) {
	rp, err := sn.r.Render(path, src)
	if err != nil {
		return Page{}, cleanErrFor(sn.root, path, err)
	}
	p := Page{
		Path: path, Title: rp.Title, HTML: rp.HTML, Layout: PageLayout{Name: rp.Layout.Name, Source: rp.Layout.Source},
		Frontmatter: rp.Frontmatter, Breadcrumb: sn.crumbs,
		Assets:   PageAssets{CSS: rp.Assets.CSS, JS: rp.Assets.JS},
		Warnings: rp.Warnings,
	}
	p.Structure, p.Template, p.Outline = sn.structure.checkPage(path, src)
	if p.Path == "" {
		p.Path = path
	}
	if p.Frontmatter == nil {
		p.Frontmatter = map[string]any{}
	}
	if p.Assets.CSS == nil {
		p.Assets.CSS = []string{}
	}
	if p.Assets.JS == nil {
		p.Assets.JS = []string{}
	}
	p.Warnings = append(p.Warnings, sn.extWarns...)
	p.Warnings = append(p.Warnings, sn.tmplWarns...)
	_, _, navWarn := index.ParseMeta(p.Frontmatter)
	p.Warnings = append(p.Warnings, navWarn...)
	p.Warnings = append(p.Warnings, sn.navWarn...)
	p.Warnings = append(p.Warnings, sn.idxWarn...)
	if p.Warnings == nil {
		p.Warnings = []string{}
	}
	return p, nil
}

// Page renders a workspace page.
func (s *Session) Page(path string) (r0 Page, err error) {
	defer s.logFail("Page", &err)
	if !isMarkdownPath(path) {
		return Page{}, s.cleanErr(path, workspace.ErrNotMarkdown)
	}
	s.mu.Lock()
	if s.ws == nil {
		s.mu.Unlock()
		return Page{}, errNoWorkspace
	}
	ws := s.ws
	src, err := s.ws.Read(path)
	if err != nil {
		err = s.cleanErr(path, err)
		s.mu.Unlock()
		return Page{}, err
	}
	sn := s.snapLocked(path)
	s.mu.Unlock()

	s.forgetPagesUser(path) // the render says again whether it uses Context.Pages
	start := time.Now()
	p, err := sn.render(path, src) // backends run here, not under the lock
	if err == nil {
		logRendered(sn.root, p, time.Since(start), s.ConfigNotice(), sn.tmplWarns...)
		s.mu.Lock()
		if s.ws == ws {
			s.current = path
		}
		s.mu.Unlock()
	}
	return p, err
}

// Source returns the markdown of a page, or the text of a settings file for
// the editor (zen:config/global, zen:config/workspace).
func (s *Session) Source(path string) (r0 string, err error) {
	defer s.logFail("Source", &err)
	if which, ok := configWhich(path); ok {
		return s.configSource(which)
	}
	return s.PageSource(path)
}

// PageSource returns the markdown of a page: a markdown file inside the
// open folder.
func (s *Session) PageSource(path string) (string, error) {
	if !isMarkdownPath(path) {
		return "", s.cleanErr(path, workspace.ErrNotMarkdown)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ws == nil {
		return "", errNoWorkspace
	}
	src, err := s.ws.Read(path)
	if err != nil {
		return "", s.cleanErr(path, err)
	}
	return string(src), nil
}

// Preview renders unsaved text as if it were path.
func (s *Session) Preview(path, content string) (r0 Page, err error) {
	defer s.logFail("Preview", &err)
	if !isMarkdownPath(path) {
		return Page{}, s.cleanErr(path, workspace.ErrNotMarkdown)
	}
	s.mu.Lock()
	if s.ws == nil {
		s.mu.Unlock()
		return Page{}, errNoWorkspace
	}
	if _, err := s.ws.Resolve(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		err = s.cleanErr(path, err)
		s.mu.Unlock()
		return Page{}, err
	}
	sn := s.snapLocked(path)
	s.mu.Unlock()
	return sn.render(path, []byte(content))
}

// Save writes a page.
func (s *Session) Save(path, content string) (err error) {
	defer s.logFail("Save", &err)
	if err := s.writable(); err != nil {
		return err
	}
	if which, ok := configWhich(path); ok {
		return s.saveConfig(which, content)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ws == nil {
		return errNoWorkspace
	}
	err = s.cleanErr(path, s.ws.Write(path, []byte(content)))
	if err == nil {
		logApp(slog.LevelInfo, "page saved", "path", path)
	}
	return err
}

// cleanErr turns an error into a message without absolute paths.
func (s *Session) cleanErr(rel string, err error) error {
	root := ""
	if s.ws != nil {
		root = s.ws.Root()
	}
	return cleanErrFor(root, rel, err)
}

// cleanErrFor is cleanErr for a workspace at root ("" for none).
func cleanErrFor(root, rel string, err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, workspace.ErrOutside), errors.Is(err, workspace.ErrTooLarge),
		errors.Is(err, workspace.ErrNotMarkdown), errors.Is(err, workspace.ErrNotAsset):
		return fmt.Errorf("%s: %s", rel, strings.TrimPrefix(rootErr(err).Error(), "workspace: "))
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%s: not found", rel)
	case errors.Is(err, fs.ErrPermission):
		return fmt.Errorf("%s: permission denied", rel)
	}
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return fmt.Errorf("%s: %v", rel, pe.Err)
	}
	msg := err.Error()
	if root != "" {
		msg = strings.ReplaceAll(msg, root+string(os.PathSeparator), "")
		msg = strings.ReplaceAll(msg, root, ".")
	}
	return errors.New(msg)
}

func rootErr(err error) error {
	for _, e := range []error{workspace.ErrOutside, workspace.ErrTooLarge, workspace.ErrNotMarkdown, workspace.ErrNotAsset} {
		if errors.Is(err, e) {
			return e
		}
	}
	return err
}

// handle is the watch callback. It never stops the watcher.
func (s *Session) handle(evs []watch.Event) {
	s.mu.Lock()
	if s.ws == nil {
		s.mu.Unlock()
		return
	}
	var pages []string
	seen := map[string]bool{}
	reindex, assets, cfg := false, false, false
	for _, e := range evs {
		logApp(slog.LevelDebug, "file event", "path", e.Path, "kind", string(e.Kind))
		switch {
		case e.Path == config.WorkspaceFile || e.Path == config.LegacyWorkspaceFile:
			cfg = true
			logApp(slog.LevelInfo, "config reloaded", "file", e.Path)
		case isMarkdownPath(e.Path):
			reindex = true
			if !seen[e.Path] {
				seen[e.Path] = true
				pages = append(pages, e.Path)
			}
		default:
			assets = true
			if s.site != nil && (e.Path == "assets" || strings.HasPrefix(e.Path, "assets/")) {
				s.site.images.Reset()
			}
		}
	}
	changed := false
	if cfg {
		changed = s.rebuildLocked() // plugins may change titles and links
	} else if reindex {
		changed = s.reindexLocked()
	}
	if (assets || cfg) && s.logoChangedLocked() {
		changed = true // the logo file or the logo: key changed
	}
	var ws *Workspace
	if changed {
		ws = s.workspaceLocked()
	}
	if (assets || cfg) && s.current != "" && !seen[s.current] {
		pages = append(pages, s.current)
	}
	dependent := ""
	if reindex && !seen[s.current] {
		dependent = s.folderDependentLocked(pages)
	}
	// A page's frontmatter or title changed, or a page came or went: the pages that listed the folder show it again.
	var listing []string
	if s.pagesStale {
		s.pagesStale = false
		for _, p := range s.pagesUsersLocked() {
			if !seen[p] && p != dependent {
				listing = append(listing, p)
			}
		}
	}
	s.mu.Unlock()

	if ws != nil {
		s.emit(EventWorkspaceChanged, ws)
	}
	for _, p := range pages {
		s.emit(EventPageChanged, PageChanged{Path: p})
	}
	if dependent != "" {
		s.emit(EventPageChanged, PageChanged{Path: dependent, Dependent: true})
	}
	for _, p := range listing {
		s.emit(EventPageChanged, PageChanged{Path: p, Dependent: true})
	}
	if cfg {
		s.reconcileStreams() // a plugin may have been switched off
	}
}

// folderDependentLocked returns the open page when it reads the other pages of
// its folder (a glossary index, or a term page with its neighbours) and one of
// changed is in that folder; "" otherwise. Only these two layouts read their
// folder, and only the open page is checked, so a change costs one read.
func (s *Session) folderDependentLocked(changed []string) string {
	cur := s.current
	if cur == "" || s.ws == nil {
		return ""
	}
	near := false
	for _, p := range changed {
		if p != cur && path.Dir(p) == path.Dir(cur) {
			near = true
			break
		}
	}
	if !near {
		return ""
	}
	src, err := s.ws.Read(cur)
	if err != nil {
		return ""
	}
	fm, _, _ := config.SplitFrontmatter(src)
	switch layouts.Resolve(cur, fm, s.cfg.ForPage(fm).Layouts()).Name {
	case "glossary", "term":
		return cur
	}
	return ""
}

// reloadConfig re-reads the config files after one was saved in the editor
// and re-renders: the tree may change (plugins) and the page always may.
func (s *Session) reloadConfig() {
	s.mu.Lock()
	if s.ws == nil {
		s.mu.Unlock()
		return
	}
	changed := s.rebuildLocked()
	if s.ws != nil && (s.logoChangedLocked() || s.configFileChangedLocked()) {
		changed = true
	}
	var ws *Workspace
	if changed {
		ws = s.workspaceLocked()
	}
	current := s.current
	s.mu.Unlock()
	if ws != nil {
		s.emit(EventWorkspaceChanged, ws)
	}
	if current != "" {
		s.emit(EventPageChanged, PageChanged{Path: current})
	}
	s.reconcileStreams()
}

func isMarkdownPath(p string) bool {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".md", ".markdown":
		return true
	}
	return false
}
