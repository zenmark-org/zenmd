package updates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func setPrefix(t *testing.T, p string) {
	t.Helper()
	old := urlPrefix
	urlPrefix = p
	t.Cleanup(func() { urlPrefix = old })
}

func manifestFor(base string, body []byte) Manifest {
	sum := sha256.Sum256(body)
	m := goodManifest()
	m.URL = base + "/Zenmark-0.9.1.dmg"
	m.SHA256 = hex.EncodeToString(sum[:])
	m.Size = int64(len(body))
	return m
}

func TestDownload(t *testing.T) {
	body := []byte(strings.Repeat("dmg-bytes-", 5000))
	var hits atomic.Int32
	var ua atomic.Value
	s, c := tlsFeed(t, func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		ua.Store(r.Header.Get("User-Agent"))
		w.Write(body)
	})
	setPrefix(t, s.URL+"/")
	oldUA := UserAgent
	UserAgent = "Zenmark/0.9.0"
	t.Cleanup(func() { UserAgent = oldUA })
	cache := t.TempDir()
	m := manifestFor(s.URL, body)

	// Old versions' folders and a stray file: only the semver folders of other versions go.
	os.MkdirAll(filepath.Join(cache, "0.8.0"), 0o755)
	os.WriteFile(filepath.Join(cache, "0.8.0", "Zenmark-0.8.0.dmg"), []byte("old"), 0o644)
	os.MkdirAll(filepath.Join(cache, "notes"), 0o755)

	var last, total int64
	dmg, err := Download(context.Background(), c, m, cache, func(d, t int64) { last, total = d, t })
	if err != nil {
		t.Fatal(err)
	}
	if dmg != filepath.Join(cache, "0.9.1", "Zenmark-0.9.1.dmg") {
		t.Errorf("path: %s", dmg)
	}
	if got, _ := os.ReadFile(dmg); string(got) != string(body) {
		t.Error("content differs")
	}
	if last != int64(len(body)) || total != int64(len(body)) {
		t.Errorf("progress %d/%d", last, total)
	}
	if ua.Load() != "Zenmark/0.9.0" {
		t.Errorf("User-Agent %v", ua.Load())
	}
	if _, err := os.Stat(filepath.Join(cache, "0.8.0")); err == nil {
		t.Error("an older version's folder was kept")
	}
	if _, err := os.Stat(filepath.Join(cache, "notes")); err != nil {
		t.Error("a non-version folder was removed")
	}
	if ents, _ := os.ReadDir(filepath.Join(cache, "0.9.1")); len(ents) != 1 {
		t.Errorf("left over files: %v", ents)
	}

	// A good file already in the cache is not downloaded again.
	before := hits.Load()
	if again, err := Download(context.Background(), c, m, cache, nil); err != nil || again != dmg || hits.Load() != before {
		t.Errorf("second call: %v %v hits %d->%d", again, err, before, hits.Load())
	}
	// A damaged cached file is replaced.
	os.WriteFile(dmg, []byte("damaged"), 0o644)
	if _, err := Download(context.Background(), c, m, cache, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(dmg); string(got) != string(body) {
		t.Error("a damaged cached file was not replaced")
	}
}

func TestDownloadMismatch(t *testing.T) {
	body := []byte(strings.Repeat("x", 4096))
	serve := func(b []byte) (*http.Client, string) {
		s, c := tlsFeed(t, func(w http.ResponseWriter, r *http.Request) { w.Write(b) })
		setPrefix(t, s.URL+"/")
		return c, s.URL
	}
	check := func(name string, c *http.Client, m Manifest) {
		t.Helper()
		cache := t.TempDir()
		_, err := Download(context.Background(), c, m, cache, nil)
		if err == nil {
			t.Errorf("%s: accepted", name)
		}
		var files []string
		filepath.WalkDir(cache, func(p string, d os.DirEntry, _ error) error {
			if !d.IsDir() {
				files = append(files, p)
			}
			return nil
		})
		if len(files) != 0 {
			t.Errorf("%s: left %v", name, files)
		}
	}
	// Same size, other bytes: the SHA-256 differs.
	other := []byte(strings.Repeat("y", 4096))
	c, u := serve(other)
	check("sha", c, manifestFor(u, body))
	// Shorter than the manifest says.
	c, u = serve(body[:100])
	check("short", c, manifestFor(u, body))
	// Longer than the manifest says: stops reading.
	c, u = serve(append(append([]byte{}, body...), body...))
	check("long", c, manifestFor(u, body))
}

func TestDownloadBadVersion(t *testing.T) {
	cache := t.TempDir()
	m := goodManifest()
	m.Version = "../../evil"
	if _, err := Download(context.Background(), http.DefaultClient, m, cache, nil); err == nil {
		t.Error("a version with .. was accepted")
	}
	m = goodManifest()
	m.URL = "https://example.com/x.dmg"
	if _, err := Download(context.Background(), http.DefaultClient, m, cache, nil); err == nil {
		t.Error("a url outside the releases was accepted")
	}
}

func TestDownloadOneAtATime(t *testing.T) {
	body := []byte(strings.Repeat("z", 2048))
	started := make(chan struct{})
	release := make(chan struct{})
	s, c := tlsFeed(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write(body[:10])
		w.(http.Flusher).Flush()
		close(started)
		<-release
		w.Write(body[10:])
	})
	setPrefix(t, s.URL+"/")
	m := manifestFor(s.URL, body)
	cache := t.TempDir()
	done := make(chan error, 1)
	go func() { _, err := Download(context.Background(), c, m, cache, nil); done <- err }()
	<-started
	if _, err := Download(context.Background(), c, m, cache, nil); !errors.Is(err, ErrBusy) {
		t.Errorf("second download: %v", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Errorf("first download: %v", err)
	}
	if _, err := Download(context.Background(), c, m, cache, nil); err != nil {
		t.Errorf("after the first finished: %v", err)
	}
}

func TestDownloadInterrupted(t *testing.T) {
	body := []byte(strings.Repeat("n", 100000))
	// The network goes away: the connection closes after part of the body.
	s, c := tlsFeed(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100000")
		w.Write(body[:1000])
		w.(http.Flusher).Flush()
		conn, _, err := w.(http.Hijacker).Hijack()
		if err == nil {
			conn.Close()
		}
	})
	setPrefix(t, s.URL+"/")
	cache := t.TempDir()
	if _, err := Download(context.Background(), c, manifestFor(s.URL, body), cache, nil); err == nil {
		t.Error("a cut connection was accepted")
	}
	// Quitting: the context is cancelled and nothing stays behind.
	started := make(chan struct{})
	s2, c2 := tlsFeed(t, func(w http.ResponseWriter, r *http.Request) {
		w.Write(body[:1000])
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
	})
	setPrefix(t, s2.URL+"/")
	ctx, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() { _, err := Download(ctx, c2, manifestFor(s2.URL, body), cache, nil); errc <- err }()
	<-started
	cancel()
	select {
	case err := <-errc:
		if err == nil {
			t.Error("a cancelled download succeeded")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("cancel did not stop the download")
	}
	var files []string
	filepath.WalkDir(cache, func(p string, d os.DirEntry, _ error) error {
		if !d.IsDir() {
			files = append(files, p)
		}
		return nil
	})
	if len(files) != 0 {
		t.Errorf("partial files left: %v", files)
	}
}
