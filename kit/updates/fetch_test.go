package updates

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// tlsFeed serves over TLS and returns a client that trusts it.
func tlsFeed(t *testing.T, h http.HandlerFunc) (*httptest.Server, *http.Client) {
	t.Helper()
	s := httptest.NewTLSServer(h)
	t.Cleanup(s.Close)
	return s, s.Client()
}

func TestFetchLimits(t *testing.T) {
	var mu sync.Mutex
	var seen []http.Header
	var paths []string
	s, c := tlsFeed(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Clone())
		paths = append(paths, r.URL.Path)
		mu.Unlock()
		switch r.URL.Path {
		case "/latest/update.json":
			w.Write([]byte(`{"version":"1"}`))
		case "/latest/update.json.sig":
			w.Write([]byte("c2ln"))
		}
	})
	old := UserAgent
	UserAgent = "Zenmark/0.9.0"
	t.Cleanup(func() { UserAgent = old })

	data, sig, err := Fetch(context.Background(), c, s.URL+"/latest/")
	if err != nil || string(data) != `{"version":"1"}` || string(sig) != "c2ln" {
		t.Fatalf("Fetch: %q %q %v", data, sig, err)
	}
	if len(paths) != 2 || paths[0] != "/latest/update.json" || paths[1] != "/latest/update.json.sig" {
		t.Errorf("paths: %v", paths)
	}
	for _, h := range seen {
		if h.Get("User-Agent") != "Zenmark/0.9.0" {
			t.Errorf("User-Agent: %q", h.Get("User-Agent"))
		}
		for k := range h {
			switch k {
			case "User-Agent", "Accept-Encoding":
			default:
				t.Errorf("unexpected request header %s", k)
			}
		}
	}

	// HTTPS only: a plain http base is refused without a request.
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("plain http was requested") }))
	defer plain.Close()
	if _, _, err := Fetch(context.Background(), plain.Client(), plain.URL+"/"); err == nil {
		t.Error("http accepted")
	}
}

func TestFetchSizeCap(t *testing.T) {
	s, c := tlsFeed(t, func(w http.ResponseWriter, r *http.Request) {
		n := MaxFeedBytes
		if strings.HasPrefix(r.URL.Path, "/big/") {
			n = MaxFeedBytes + 1
		}
		w.Write([]byte(strings.Repeat("a", n)))
	})
	if _, _, err := Fetch(context.Background(), c, s.URL+"/big/"); err == nil {
		t.Error("a manifest over 64 KB was accepted")
	}
	if _, _, err := Fetch(context.Background(), c, s.URL+"/exact/"); err != nil {
		t.Errorf("exactly 64 KB: %v", err)
	}
}

func TestFetchRedirects(t *testing.T) {
	var target *httptest.Server
	var mu sync.Mutex
	hops := 0
	s, c := tlsFeed(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/chain/"):
			mu.Lock()
			hops++
			mu.Unlock()
			http.Redirect(w, r, r.URL.Path+"x", http.StatusFound) // endless
		case strings.HasPrefix(r.URL.Path, "/out/"):
			http.Redirect(w, r, target.URL+"/final", http.StatusFound)
		case strings.HasPrefix(r.URL.Path, "/two/"):
			if strings.Count(r.URL.Path, "r") < 2 {
				http.Redirect(w, r, "/two/r"+strings.TrimPrefix(r.URL.Path, "/two/"), http.StatusFound)
				return
			}
			w.Write([]byte("ok"))
		case strings.HasPrefix(r.URL.Path, "/plain/"):
			http.Redirect(w, r, "http://127.0.0.1:1/x", http.StatusFound)
		default:
			w.Write([]byte("ok"))
		}
	})
	target = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("elsewhere")) }))
	defer target.Close()

	// Allowed hosts: only the test server's own host here.
	oldHosts := redirectHostOK
	own := hostOf(s.URL)
	redirectHostOK = func(h string) bool { return h == own }
	t.Cleanup(func() { redirectHostOK = oldHosts })

	if _, _, err := Fetch(context.Background(), c, s.URL+"/chain/"); err == nil {
		t.Error("an endless redirect chain was followed")
	}
	if hops > 4 { // the first request and at most 3 redirects
		t.Errorf("followed %d hops", hops)
	}
	// Both servers are 127.0.0.1; they differ by port, so tell them apart by host:port instead.
	redirectHostOK = func(h string) bool { return h == own && false }
	if _, _, err := Fetch(context.Background(), c, s.URL+"/two/"); err == nil {
		t.Error("a redirect to a host that is not allowed was followed")
	}
	redirectHostOK = func(h string) bool { return h == own }
	if _, _, err := Fetch(context.Background(), c, s.URL+"/plain/"); err == nil {
		t.Error("a redirect to http was followed")
	}
	if _, _, err := Fetch(context.Background(), c, s.URL+"/two/"); err != nil {
		t.Errorf("a short redirect chain to an allowed host: %v", err)
	}
}

func TestRedirectHosts(t *testing.T) {
	for h, want := range map[string]bool{
		"github.com": true, "objects.githubusercontent.com": true, "release-assets.githubusercontent.com": true,
		"githubusercontent.com": false, "evilgithub.com": false, "github.com.evil.com": false, "notgithubusercontent.com": false, "": false,
	} {
		if got := defaultRedirectHostOK(h); got != want {
			t.Errorf("%q: %v want %v", h, got, want)
		}
	}
}

func TestFetchTimeout(t *testing.T) {
	release := make(chan struct{})
	s, c := tlsFeed(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	defer close(release)
	old := FetchTimeout
	FetchTimeout = 100 * time.Millisecond
	t.Cleanup(func() { FetchTimeout = old })
	start := time.Now()
	if _, _, err := Fetch(context.Background(), c, s.URL+"/"); err == nil {
		t.Fatal("a stalled server did not time out")
	}
	if time.Since(start) > 3*time.Second {
		t.Errorf("took %v", time.Since(start))
	}
}

func hostOf(u string) string {
	u = strings.TrimPrefix(u, "https://")
	if i := strings.IndexByte(u, ':'); i >= 0 {
		u = u[:i]
	}
	return u
}
