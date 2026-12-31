// Package bridge is the engine as the iPhone and iPad apps use it (specs/kit/ios): a read-only session for each open
// folder, with no prompter and no watcher, so nothing in a folder is ever trusted or run. It is pure Go; the C
// interface is package capi.
package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/zenmark-org/zenmd/engine/dialects"
	"github.com/zenmark-org/zenmd/engine/layouts"
	"github.com/zenmark-org/zenmd/engine/plugins"
	"github.com/zenmark-org/zenmd/engine/session"
)

// Config is what an app is made of, from its assembly. A nil function means the engine's default set.
type Config struct {
	Info     session.BuildInfo
	Plugins  func() *plugins.Registry
	Layouts  func(version string) *layouts.Registry
	Dialects func() *dialects.Registry
}

// Bridge holds the open folders of an app. It is safe for use from several threads.
type Bridge struct {
	cfg Config

	mu       sync.Mutex
	last     int64 // the number of the latest session; numbers are never used again
	sessions map[int64]*folder
}

// folder is one open session. Calls share it; closing takes it alone, so it waits for the calls that run.
type folder struct {
	mu sync.RWMutex
	s  *session.Session // nil once closed
}

var (
	errUnknownMethod = errors.New("unknown method")
	errBadRequest    = errors.New("the request is not valid")
)

// New is a bridge for the app c, with no folder open.
func New(c Config) *Bridge { return &Bridge{cfg: c, sessions: map[int64]*folder{}} }

func errorJSON(msg string) []byte {
	b, _ := json.Marshal(map[string]string{"error": msg}) // a map of strings cannot fail
	return b
}

// guardText and guardServe turn a panic into an error: none may cross into Swift.
func guardText(fn func() []byte) (out []byte) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("bridge: panic", "panic", r)
			out = errorJSON("internal error")
		}
	}()
	return fn()
}

func guardServe(fn func() (int, string, []byte)) (status int, mime string, body []byte) {
	defer func() {
		if r := recover(); r != nil {
			slog.Error("bridge: panic", "panic", r)
			status, mime, body = 500, textPlain, []byte("internal error")
		}
	}()
	return fn()
}

// Info is the app's BuildInfo as JSON. Its lists are never null.
func (b *Bridge) Info() []byte {
	return guardText(func() []byte {
		info := b.cfg.Info
		for _, l := range []*[]string{&info.Features, &info.Plugins, &info.Layouts, &info.Templates, &info.Dialects} {
			if *l == nil {
				*l = []string{}
			}
		}
		if info.Addons == nil {
			info.Addons = []session.AddonInfo{}
		}
		out, err := json.Marshal(info)
		if err != nil {
			return errorJSON(err.Error())
		}
		return out
	})
}

// newSession is a session with the app's set.
func (b *Bridge) newSession(dataDir string) *session.Session {
	version := b.cfg.Info.Version
	if version == "" {
		version = "dev"
	}
	o := session.Options{ConfigDir: dataDir, ReadOnly: true, Version: version, Registry: newRegistry(b.cfg.Plugins)}
	if b.cfg.Layouts != nil {
		o.Layouts = b.cfg.Layouts(version)
	}
	if b.cfg.Dialects != nil {
		o.Dialects = b.cfg.Dialects()
	}
	return session.New(o)
}

// Open opens the folder dir in a session of its own, keeping plugin data under dataDir, and answers
// {"session","name","home"} or {"error"}. The other open folders stay.
func (b *Bridge) Open(dir, dataDir string) []byte {
	return guardText(func() []byte {
		name := filepath.Base(dir)
		if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
			return errorJSON(name + ": not a folder that can be opened")
		}
		if dataDir == "" {
			return errorJSON("no data folder")
		}
		s := b.newSession(dataDir)
		if err := s.Open(dir); err != nil {
			msg := strings.ReplaceAll(s.OpenError(err).Error(), dir, name)
			s.Close()
			return errorJSON(msg)
		}
		ws := s.Workspace()

		b.mu.Lock()
		defer b.mu.Unlock()
		out, err := json.Marshal(struct {
			Session int64  `json:"session"`
			Name    string `json:"name"`
			Home    string `json:"home"`
		}{b.last + 1, ws.Name, ws.Home})
		if err != nil {
			s.Close()
			return errorJSON(err.Error())
		}
		b.last++
		b.sessions[b.last] = &folder{s: s}
		return out
	})
}

// lookup is the folder numbered id, nil when there is none.
func (b *Bridge) lookup(id int64) *folder {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.sessions[id]
}

// use runs fn with the session numbered id, which stays open until fn returns. It reports false, without running
// fn, when that session is closed or unknown.
func (b *Bridge) use(id int64, fn func(*session.Session)) bool {
	f := b.lookup(id)
	if f == nil {
		return false
	}
	f.mu.RLock()
	defer f.mu.RUnlock()
	if f.s == nil {
		return false
	}
	fn(f.s)
	return true
}

// CloseSession frees a session, once the calls using it have returned. A closed or unknown number is ignored.
func (b *Bridge) CloseSession(id int64) {
	b.mu.Lock()
	f := b.sessions[id]
	delete(b.sessions, id)
	b.mu.Unlock()
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	defer func() {
		if r := recover(); r != nil {
			slog.Error("bridge: panic", "panic", r)
		}
	}()
	s := f.s
	f.s = nil
	s.Close()
}

// Call runs one of the methods the page and the app may use and answers its result as JSON, or {"error"}. search is
// there only in an app with the find feature.
func (b *Bridge) Call(id int64, method, params string) []byte {
	return guardText(func() []byte {
		if method == "readerFiles" {
			return b.readerFiles(id, params)
		}
		var run func(*session.Session, request) (any, error)
		switch {
		case method == "tree":
			run = tree
		case method == "page":
			run = func(s *session.Session, r request) (any, error) { return s.Page(r.Path) }
		case method == "search" && slices.Contains(b.cfg.Info.Features, "find"):
			run = func(s *session.Session, r request) (any, error) {
				return s.Search(context.Background(), r.Query, session.SearchOptions{})
			}
		case method == "storageGet", method == "storageSet", method == "storageKeys":
			run = func(s *session.Session, r request) (any, error) { return storage(s, method, r) }
		default:
			return errorJSON(errUnknownMethod.Error())
		}
		var r request
		if err := json.Unmarshal([]byte(params), &r); err != nil {
			return errorJSON(errBadRequest.Error())
		}
		out := errorJSON(session.ErrNoWorkspace.Error())
		b.use(id, func(s *session.Session) {
			v, err := run(s, r)
			if err == nil {
				var j []byte
				if j, err = json.Marshal(v); err == nil {
					out = j
					return
				}
			}
			out = errorJSON(err.Error())
		})
		return out
	})
}

// request holds the parameters of every method.
type request struct {
	Path   string `json:"path"`
	Query  string `json:"query"`
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Key    string `json:"key"`
	Value  string `json:"value"` // JSON text
	Prefix string `json:"prefix"`
}

func tree(s *session.Session, _ request) (any, error) {
	ws := s.Workspace()
	if ws == nil {
		return nil, session.ErrNoWorkspace
	}
	return ws.Tree, nil
}

// storage is the storage of a plugin or layout, the RuntimeHost's only writes. They go to the data folder.
func storage(s *session.Session, method string, r request) (any, error) {
	var get func(id, key string) (string, error)
	var set func(id, key, value string) error
	var keys func(id, prefix string) ([]string, error)
	switch r.Kind {
	case "plugin":
		get, set, keys = s.PluginStorageGet, s.PluginStorageSet, s.PluginStorageKeys
	case "layout":
		get, set, keys = s.LayoutStorageGet, s.LayoutStorageSet, s.LayoutStorageKeys
	default:
		return nil, errBadRequest
	}
	switch method {
	case "storageGet":
		return get(r.ID, r.Key)
	case "storageSet":
		return nil, set(r.ID, r.Key, r.Value)
	}
	found, err := keys(r.ID, r.Prefix)
	if found == nil {
		found = []string{}
	}
	return found, err
}
