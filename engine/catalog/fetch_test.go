package catalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Behaviour 7: a check asks for index.json and its signature, nothing else; no cookies; User-Agent zen/<v>;
// a failed check uses the cache; check: never makes no request.
func TestCheckRequests(t *testing.T) {
	r := newRemote(t)
	r.add("techdocs", "blueprint", "2.4.0", "", ">=0.7.0")
	env := remoteEnv(t, r)
	src := r.source("acme")

	idx, errs := Check(t.Context(), env, []Source{src})
	if len(errs) != 0 || idx["acme"] == nil || len(idx["acme"].Packs) != 1 {
		t.Fatalf("%v %+v", errs, idx)
	}
	if got := r.paths(); got != "/index.json /index.json.sig" {
		t.Errorf("a check made the requests %q", got)
	}
	for _, q := range r.requests() {
		if q.UserAgent != "zen/0.8.0" {
			t.Errorf("User-Agent %q", q.UserAgent)
		}
	}
	// The server sets a cookie every time; a second check must not send it back.
	r.reset()
	if _, errs = Check(t.Context(), env, []Source{src}); len(errs) != 0 {
		t.Fatal(errs)
	}
	for _, q := range r.requests() {
		if q.Cookie != "" {
			t.Errorf("a cookie was sent: %q", q.Cookie)
		}
	}

	// A failed check falls back to the cache and says so.
	r.set(func() { r.down = true })
	r.reset()
	idx, errs = Check(t.Context(), env, []Source{src})
	if len(errs) != 1 || idx["acme"] == nil || len(idx["acme"].Packs) != 1 {
		t.Fatalf("fallback: %v %+v", errs, idx)
	}
	var ce *CheckError
	if !asCheckError(errs[0], &ce) || ce.Source != "acme" || !ce.UsedCache || ce.Cached.IsZero() {
		t.Errorf("error: %#v", errs[0])
	}
	if !strings.Contains(errs[0].Error(), "acme") {
		t.Errorf("error text: %v", errs[0])
	}
	// The cache is also there with no network call at all.
	r.reset()
	idx, errs = LoadCached(env, []Source{src})
	if len(errs) != 0 || idx["acme"] == nil || len(r.requests()) != 0 {
		t.Errorf("LoadCached: %v %+v %d requests", errs, idx, len(r.requests()))
	}
	if lc := LastChecked(env, "acme"); !lc.Equal(env.Now()) {
		t.Errorf("last checked %v", lc)
	}

	// No cache and no network: an error, no index.
	env2 := remoteEnv(t, r)
	idx, errs = Check(t.Context(), env2, []Source{src})
	if len(errs) != 1 || idx["acme"] != nil {
		t.Errorf("no cache: %v %+v", errs, idx)
	}

	// A source that is off is not asked.
	r.reset()
	off := src
	off.Off = true
	if idx, errs = Check(t.Context(), env, []Source{off}); len(errs) != 0 || len(idx) != 0 || len(r.requests()) != 0 {
		t.Errorf("off source: %v %v %d", errs, idx, len(r.requests()))
	}
}

func asCheckError(err error, target **CheckError) bool {
	ce, ok := err.(*CheckError)
	if ok {
		*target = ce
	}
	return ok
}

func TestDue(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		mode string
		last time.Time
		want bool
	}{
		{"never", time.Time{}, false},
		{"never", now.Add(-100 * 24 * time.Hour), false},
		{"daily", time.Time{}, true},
		{"daily", now.Add(-25 * time.Hour), true},
		{"daily", now.Add(-23 * time.Hour), false},
		{"weekly", now.Add(-6 * 24 * time.Hour), false},
		{"weekly", now.Add(-8 * 24 * time.Hour), true},
		{"", now.Add(-8 * 24 * time.Hour), true}, // the default is weekly
		{"", now.Add(-1 * 24 * time.Hour), false},
		{"daily", now.Add(time.Hour), true}, // a clock that went back: check
	} {
		if got := Due(c.mode, c.last, now); got != c.want {
			t.Errorf("Due(%q, %v) = %v", c.mode, now.Sub(c.last), got)
		}
	}
}

// Redirects are followed over HTTPS only, at most 5.
func TestRedirects(t *testing.T) {
	r := newRemote(t)
	r.add("techdocs", "blueprint", "2.4.0", "", "")
	env := remoteEnv(t, r)
	src := r.source("acme")

	// Four hops over HTTPS: fine.
	r.set(func() {
		r.redirect["/index.json"] = "/h1"
		r.redirect["/h1"] = "/h2"
		r.redirect["/h2"] = "/h3"
		r.redirect["/h3"] = "/alias-index"
	})
	if idx, errs := Check(t.Context(), env, []Source{src}); len(errs) != 0 || idx["acme"] == nil {
		t.Fatalf("four redirects: %v", errs)
	}

	// Too many hops: refused.
	r2 := newRemote(t)
	r2.add("techdocs", "blueprint", "2.4.0", "", "")
	env2 := remoteEnv(t, r2)
	r2.set(func() {
		r2.redirect["/index.json"] = "/a1"
		r2.redirect["/a1"] = "/a2"
		r2.redirect["/a2"] = "/a3"
		r2.redirect["/a3"] = "/a4"
		r2.redirect["/a4"] = "/a5"
		r2.redirect["/a5"] = "/a6"
		r2.redirect["/a6"] = "/index.json"
	})
	_, errs := Check(t.Context(), env2, []Source{r2.source("acme")})
	if len(errs) != 1 || !strings.Contains(errs[0].Error(), "redirect") {
		t.Errorf("more than 5 redirects: %v", errs)
	}
	if n := len(r2.requests()); n > 7 {
		t.Errorf("%d requests for a redirect loop", n)
	}

	// A redirect to plain http is refused, and the plain server never sees a request.
	plain := 0
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { plain++ }))
	defer hs.Close()
	r3 := newRemote(t)
	r3.add("techdocs", "blueprint", "2.4.0", "", "")
	env3 := remoteEnv(t, r3)
	r3.set(func() { r3.redirect["/index.json"] = hs.URL + "/index.json" })
	_, errs = Check(t.Context(), env3, []Source{r3.source("acme")})
	if len(errs) != 1 || plain != 0 || !strings.Contains(errs[0].Error(), "https") {
		t.Errorf("redirect to http: %v (plain server saw %d)", errs, plain)
	}
}

// Only https addresses are used: a source over http is refused before any request.
func TestHTTPSOnly(t *testing.T) {
	hits := 0
	hs := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits++ }))
	defer hs.Close()
	r := newRemote(t)
	env := remoteEnv(t, r)
	src := r.source("plain")
	src.URL = hs.URL + "/"
	idx, errs := Check(context.Background(), env, []Source{src})
	if len(errs) != 1 || len(idx) != 0 || hits != 0 || !strings.Contains(errs[0].Error(), "https") {
		t.Errorf("%v %v %d", errs, idx, hits)
	}
}
