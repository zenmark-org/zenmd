package spelling

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func archive(t *testing.T, members ...[2]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	w := tar.NewWriter(z)
	for _, m := range members {
		if err := w.WriteHeader(&tar.Header{Name: m[0], Mode: 0o644, Size: int64(len(m[1])), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(m[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func good(t *testing.T) []byte {
	return archive(t, [2]string{"package/index.aff", "SET UTF-8\n"}, [2]string{"package/index.dic", "1\nșoarece\n"},
		[2]string{"package/license", "MPL 1.1\n"}, [2]string{"package/index.js", "nope"}, [2]string{"../escape", "nope"})
}

// serve offers the handler's file as Romanian, with the checksum of body.
func serve(t *testing.T, body []byte, h http.HandlerFunc) {
	t.Helper()
	if h == nil {
		h = func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }
	}
	srv := httptest.NewServer(h)
	old, oldClient := offered[0], client
	sum := sha256.Sum256(body)
	offered[0].url, offered[0].sha256, client = srv.URL+"/ro.tgz", hex.EncodeToString(sum[:]), srv.Client()
	t.Cleanup(func() { offered[0], client = old, oldClient; srv.Close() })
}

func TestPinned(t *testing.T) {
	o := offered[0]
	if o.ID != "ro" || o.url != "https://registry.npmjs.org/dictionary-ro/-/dictionary-ro-3.0.0.tgz" ||
		o.sha256 != "8ba62190dd452deecb25357873d4c69d17731a6bd17adfe8577023c2029047e0" {
		t.Errorf("%+v", o)
	}
	l := Offered()
	want := Language{ID: "ro", Name: "Romanian", Version: "3.3.10", Source: "Rospell", License: "MPL 1.1"}
	if len(l) != 1 || l[0] != want {
		t.Errorf("Offered() = %+v", l)
	}
}

func TestInstall(t *testing.T) {
	serve(t, good(t), nil)
	s := store(t)
	l, err := s.Install(context.Background(), "ro", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := Language{ID: "ro", Name: "Romanian", Version: "3.3.10", Source: "Rospell", License: "MPL 1.1", Installed: true}
	if l != want {
		t.Errorf("%+v", l)
	}
	if got := files(t, s); strings.Join(got, " ") != "ro.aff ro.dic ro.license.txt ro.yml" {
		t.Errorf("files %q", got)
	}
	if got := read(t, s.Dir+"/ro.license.txt"); got != "MPL 1.1\n" {
		t.Errorf("licence %q", got)
	}
	if got := read(t, s.Dir+"/ro.yml"); !strings.Contains(got, offered[0].sha256) {
		t.Errorf("yml without the checksum: %q", got)
	}
	list, err := s.List()
	if err != nil || len(list) != 2 || list[1] != want {
		t.Errorf("list %+v %v", list, err)
	}
	if _, err := s.Install(context.Background(), "fr", nil); err == nil {
		t.Error("installed a language that is not offered")
	}
}

func TestRequest(t *testing.T) {
	body := good(t)
	var got http.Header
	serve(t, body, func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		_, _ = w.Write(body)
	})
	old := Version
	Version = "9.9.9"
	defer func() { Version = old }()
	if _, err := store(t).Install(context.Background(), "ro", nil); err != nil {
		t.Fatal(err)
	}
	if got.Get("User-Agent") != "zenmd/9.9.9" || got.Get("Cookie") != "" || got.Get("Referer") != "" || got.Get("Authorization") != "" {
		t.Errorf("headers %v", got)
	}
}

func TestChecksum(t *testing.T) {
	body := good(t)
	other := archive(t, [2]string{"package/index.aff", "x"})
	serve(t, body, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(other) })
	s := store(t)
	if _, err := s.Install(context.Background(), "ro", nil); err == nil {
		t.Fatal("accepted another file")
	}
	if got := files(t, s); len(got) != 0 {
		t.Errorf("files %q", got)
	}
}

func TestArchive(t *testing.T) {
	a, d, l := [2]string{"package/index.aff", "SET UTF-8\n"}, [2]string{"package/index.dic", "1\nx\n"}, [2]string{"package/license", "l"}
	for name, body := range map[string][]byte{
		"no dic":     archive(t, a, l),
		"no licence": archive(t, a, d),
		"huge aff":   archive(t, [2]string{"package/index.aff", strings.Repeat("#", 4<<20+1)}, d, l),
		"not gzip":   []byte("hello"),
		"too big":    bytes.Repeat([]byte("x"), 5<<20),
	} {
		serve(t, body, nil)
		s := store(t)
		if _, err := s.Install(context.Background(), "ro", nil); err == nil {
			t.Errorf("%s: installed", name)
		}
		if got := files(t, s); len(got) != 0 {
			t.Errorf("%s: files %q", name, got)
		}
	}
}

func TestStopped(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	body := good(t)
	serve(t, body, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body[:10])
		w.(http.Flusher).Flush()
		cancel()
		<-r.Context().Done()
	})
	s := store(t)
	if _, err := s.Install(ctx, "ro", nil); err == nil {
		t.Fatal("no error")
	}
	if got := files(t, s); len(got) != 0 {
		t.Errorf("files %q", got)
	}
}

func TestNoNetwork(t *testing.T) {
	serve(t, good(t), nil)
	offered[0].url = "http://127.0.0.1:1/ro.tgz"
	_, err := store(t).Install(context.Background(), "ro", nil)
	if err == nil || !strings.Contains(err.Error(), "Could not download Romanian. Check your connection.") {
		t.Fatalf("err = %v", err)
	}
}
