package catalog

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// request is what the fake catalog server saw.
type request struct {
	Path, UserAgent, Cookie string
}

// remote is a catalog server for tests: an httptest TLS server, a key pair made here, and the packs it lists.
type remote struct {
	t    *testing.T
	srv  *httptest.Server
	pub  ed25519.PublicKey
	priv ed25519.PrivateKey

	mu        sync.Mutex
	reqs      []request
	packs     []Pack
	archives  map[string][]byte // by file name under /packs/
	generated time.Time
	down      bool                 // answer 503
	badSig    bool                 // sign with another key
	tamper    map[string][]byte    // a file name to the bytes served instead of the archive
	redirect  map[string]string    // a path to the Location it answers with
	unsigned  bool                 // serve no .sig
}

func newRemote(t *testing.T) *remote {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	r := &remote{t: t, pub: pub, priv: priv, archives: map[string][]byte{}, tamper: map[string][]byte{}, redirect: map[string]string{},
		generated: time.Date(2026, 11, 22, 18, 0, 0, 0, time.UTC)}
	r.srv = httptest.NewTLSServer(http.HandlerFunc(r.serve))
	t.Cleanup(r.srv.Close)
	return r
}

func (r *remote) serve(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.reqs = append(r.reqs, request{req.URL.Path, req.Header.Get("User-Agent"), req.Header.Get("Cookie")})
	http.SetCookie(w, &http.Cookie{Name: "track", Value: "1", Path: "/"})
	if loc, ok := r.redirect[req.URL.Path]; ok {
		http.Redirect(w, req, loc, http.StatusFound)
		return
	}
	if r.down {
		http.Error(w, "down", http.StatusServiceUnavailable)
		return
	}
	switch {
	case req.URL.Path == "/index.json" || req.URL.Path == "/alias-index":
		w.Write(r.indexBytes())
	case req.URL.Path == "/index.json.sig":
		if r.unsigned {
			http.NotFound(w, req)
			return
		}
		key := r.priv
		if r.badSig {
			_, key, _ = ed25519.GenerateKey(rand.Reader)
		}
		w.Write([]byte(base64.StdEncoding.EncodeToString(ed25519.Sign(key, r.indexBytes()))))
	case strings.HasPrefix(req.URL.Path, "/packs/"):
		name := strings.TrimPrefix(req.URL.Path, "/packs/")
		if b, ok := r.tamper[name]; ok {
			w.Write(b)
			return
		}
		if b, ok := r.archives[name]; ok {
			w.Write(b)
			return
		}
		http.NotFound(w, req)
	default:
		http.NotFound(w, req)
	}
}

func (r *remote) indexBytes() []byte {
	idx := Index{Schema: 1, Source: "test", Generated: r.generated, Packs: append([]Pack{}, r.packs...)}
	b, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		r.t.Fatal(err)
	}
	return b
}

// add publishes one version of a pack. zen is its requires.zen ("" for none).
func (r *remote) add(id, kind, version, extra, zen string) Pack {
	r.t.Helper()
	var es []tf
	if kind == "page" {
		es = pagePack(id, version)
	} else {
		es = blueprintPack(id, version, extra)
	}
	data := tarGz(r.t, es...)
	sum := sha256.Sum256(data)
	name := id + "-" + version + ".tar.gz"
	p := Pack{ID: id, Kind: kind, Version: version, Name: "Name of " + id, URL: r.srv.URL + "/packs/" + name,
		SHA256: hex.EncodeToString(sum[:]), Size: int64(len(data)), Requires: Requires{Zen: zen}}
	if kind == "blueprint" && strings.Contains(extra, "templates:") {
		inner := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(strings.SplitN(extra, "templates:", 2)[1]), "["), "]")
		for _, x := range strings.Split(inner, ",") {
			if x = strings.TrimSpace(x); x != "" {
				p.Requires.Templates = append(p.Requires.Templates, x)
			}
		}
	}
	r.mu.Lock()
	r.archives[name] = data
	r.packs = append(r.packs, p)
	r.mu.Unlock()
	return p
}

func (r *remote) requests() []request {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]request(nil), r.reqs...)
}

func (r *remote) reset() {
	r.mu.Lock()
	r.reqs = nil
	r.mu.Unlock()
}

func (r *remote) paths() string {
	var p []string
	for _, q := range r.requests() {
		p = append(p, q.Path)
	}
	return strings.Join(p, " ")
}

func (r *remote) setGenerated(t time.Time) {
	r.mu.Lock()
	r.generated = t
	r.mu.Unlock()
}

func (r *remote) set(f func()) {
	r.mu.Lock()
	f()
	r.mu.Unlock()
}

func (r *remote) source(name string) Source {
	return Source{Name: name, URL: r.srv.URL + "/", Key: []ed25519.PublicKey{r.pub}}
}

// remoteEnv is an Env that talks to r and keeps everything in temporary folders.
func remoteEnv(t *testing.T, r *remote) Env {
	t.Helper()
	env := testEnv(t)
	env.Client = r.srv.Client()
	env.CacheDir = filepath.Join(filepath.Dir(env.TemplatesDir), "cache")
	env.Now = func() time.Time { return time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC) }
	return env
}

// planned checks the sources and plans; failures of the check are returned too.
func planned(t *testing.T, env Env, srcs ...Source) ([]Item, []error) {
	t.Helper()
	idx, errs := Check(t.Context(), env, srcs)
	items, err := Plan(env, idx)
	if err != nil {
		t.Fatal(err)
	}
	return items, errs
}

func item(items []Item, id string) *Item {
	for i := range items {
		if items[i].ID == id {
			return &items[i]
		}
	}
	return nil
}
