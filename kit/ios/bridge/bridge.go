// Command bridge is the engine of the iPhone app (specs/app/ios), built as a C archive. It holds one read-only
// session with no prompter and no watcher, so nothing in a folder is ever trusted or run.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/zenmark-org/zenmd/engine/session"
)

// bridge is the open folder. Calls share the session; opening takes it alone to swap it.
type bridge struct {
	mu sync.RWMutex
	s  *session.Session
}

var (
	errUnknownMethod = errors.New("unknown method")
	errBadRequest    = errors.New("the request is not valid")
)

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

// Open opens the folder dir, keeping plugin data under dataDir, and answers {"name","home"} or {"error"}. It replaces
// the open folder; a folder that does not open leaves it.
func (b *bridge) Open(dir, dataDir string) []byte {
	name := filepath.Base(dir)
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return errorJSON(name + ": not a folder that can be opened")
	}
	if dataDir == "" {
		return errorJSON("no data folder")
	}
	s := session.New(session.Options{ConfigDir: dataDir, ReadOnly: true, Registry: newRegistry()})
	if err := s.Open(dir); err != nil {
		msg := strings.ReplaceAll(s.OpenError(err).Error(), dir, name)
		s.Close()
		return errorJSON(msg)
	}
	ws := s.Workspace()
	out, err := json.Marshal(struct {
		Name string `json:"name"`
		Home string `json:"home"`
	}{ws.Name, ws.Home})
	if err != nil {
		s.Close()
		return errorJSON(err.Error())
	}
	b.swap(s)
	return out
}

// swap makes s the session and closes the one before it, once no call is using it.
func (b *bridge) swap(s *session.Session) {
	b.mu.Lock()
	old := b.s
	b.s = s
	b.mu.Unlock()
	if old != nil {
		old.Close()
	}
}

// Close closes the open folder.
func (b *bridge) Close() { b.swap(nil) }

// current is the open session, nil when none. A caller that uses it holds b.mu or is the only caller.
func (b *bridge) current() *session.Session { return b.s }

// Call runs one of the methods the page and the app may use and answers its result as JSON, or {"error"}.
func (b *bridge) Call(method, params string) []byte {
	var run func(*session.Session, request) (any, error)
	switch method {
	case "tree":
		run = tree
	case "page":
		run = func(s *session.Session, r request) (any, error) { return s.Page(r.Path) }
	case "search":
		run = func(s *session.Session, r request) (any, error) {
			return s.Search(context.Background(), r.Query, session.SearchOptions{})
		}
	case "storageGet", "storageSet", "storageKeys":
		run = func(s *session.Session, r request) (any, error) { return storage(s, method, r) }
	default:
		return errorJSON(errUnknownMethod.Error())
	}
	var r request
	if err := json.Unmarshal([]byte(params), &r); err != nil {
		return errorJSON(errBadRequest.Error())
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	s := b.current()
	if s == nil {
		return errorJSON(session.ErrNoWorkspace.Error())
	}
	v, err := run(s, r)
	if err != nil {
		return errorJSON(err.Error())
	}
	out, err := json.Marshal(v)
	if err != nil {
		return errorJSON(err.Error())
	}
	return out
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
