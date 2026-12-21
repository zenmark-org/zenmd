package cli

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/catalog"
	"github.com/zenmark-org/zenmd/engine/config"
)

func runCat(t *testing.T, cwd, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := runCatalog(args, cwd, strings.NewReader(stdin), &out, &errOut)
	return code, out.String(), errOut.String()
}

// catalogTemplates is the templates folder a catalog command installs into (home(t) moves it).
func catalogTemplates(t *testing.T) string {
	t.Helper()
	gp, err := config.GlobalPath()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(filepath.Dir(gp), "templates")
}

func writeTo(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func packFolder(t *testing.T, dir, id, version string) string {
	t.Helper()
	f := filepath.Join(dir, id)
	writeTo(t, filepath.Join(f, "blueprint.yml"), "id: "+id+"\nname: Name of "+id+"\nversion: "+version+"\ndescription: A test\n")
	writeTo(t, filepath.Join(f, "README.md"), "# "+id+"\n")
	return f
}

func TestCatalogPackIndexInstall(t *testing.T) {
	home(t)
	work := t.TempDir()
	src := packFolder(t, work, "techdocs", "2.4.0")
	out := filepath.Join(work, "dist")

	code, stdout, stderr := runCat(t, work, "", "pack", src, "-o", out, "--zen", ">=0.7.0", "--url-prefix", "https://e.test/dl/", "--changes", "No slides.")
	if code != 0 {
		t.Fatalf("pack: %d %s", code, stderr)
	}
	if !strings.Contains(stdout, "techdocs-2.4.0.tar.gz") {
		t.Errorf("stdout: %s", stdout)
	}
	var entry catalog.Pack
	b, err := os.ReadFile(filepath.Join(out, "techdocs-2.4.0.json"))
	if err != nil || json.Unmarshal(b, &entry) != nil {
		t.Fatalf("entry: %v %s", err, b)
	}
	if entry.URL != "https://e.test/dl/techdocs-2.4.0.tar.gz" || entry.Requires.Zen != ">=0.7.0" || entry.Changes != "No slides." || entry.SHA256 == "" || entry.Kind != "blueprint" {
		t.Errorf("entry: %+v", entry)
	}

	// index, signed with a key from a file.
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	keyFile := filepath.Join(work, "key")
	writeTo(t, keyFile, base64.StdEncoding.EncodeToString(priv)+"\n")
	idx := filepath.Join(out, "index.json")
	code, stdout, stderr = runCat(t, work, "", "index", out, "-o", idx, "--sign-key-file", keyFile, "--source", "acme")
	if code != 0 {
		t.Fatalf("index: %d %s", code, stderr)
	}
	index, _ := os.ReadFile(idx)
	sig, err := os.ReadFile(idx + ".sig")
	if err != nil {
		t.Fatal(err)
	}
	if err := catalog.VerifyIndex(index, sig, []ed25519.PublicKey{pub}); err != nil {
		t.Errorf("signature: %v", err)
	}
	if strings.Contains(stdout+stderr, base64.StdEncoding.EncodeToString(priv)) {
		t.Error("the key was printed")
	}
	// A second run reads the entries again and does not take index.json for one.
	if code, _, stderr = runCat(t, work, "", "index", out, "-o", idx, "--sign-key-file", keyFile, "--source", "acme"); code != 0 {
		t.Fatalf("index again: %d %s", code, stderr)
	}

	// install asks first; no is the default.
	archive := filepath.Join(out, "techdocs-2.4.0.tar.gz")
	tdir := catalogTemplates(t)
	for _, no := range []string{"", "n\n", "\n", "yes please\n"} {
		code, _, stderr = runCat(t, work, no, "install", archive)
		if code != 1 || !strings.Contains(stderr, "not installed") {
			t.Errorf("answer %q: %d %s", no, code, stderr)
		}
		if _, err := os.Stat(filepath.Join(tdir, "blueprints", "techdocs")); err == nil {
			t.Fatalf("answer %q installed it", no)
		}
	}
	code, stdout, stderr = runCat(t, work, "y\n", "install", archive)
	if code != 0 || !strings.Contains(stdout, "Installed techdocs 2.4.0") {
		t.Fatalf("install: %d %s %s", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "not signed") {
		t.Errorf("no warning about the unsigned source: %s", stderr)
	}
	if _, err := os.Stat(filepath.Join(tdir, "blueprints", "techdocs", "README.md")); err != nil {
		t.Error(err)
	}
	// Again: up to date, an error.
	if code, _, stderr = runCat(t, work, "", "install", "--yes", archive); code != 1 || !strings.Contains(stderr, "up to date") {
		t.Errorf("again: %d %s", code, stderr)
	}
	// A folder, with --yes and the entry file for size and SHA-256 checks.
	src2 := packFolder(t, work, "mine", "1.0.0")
	if code, stdout, stderr = runCat(t, work, "", "install", "--yes", src2); code != 0 || !strings.Contains(stdout, "Installed mine 1.0.0") {
		t.Errorf("folder: %d %s %s", code, stdout, stderr)
	}
	// --entry: the archive must match its entry.
	other := t.TempDir()
	code, _, stderr = runCat(t, work, "", "pack", packFolder(t, other, "other", "1.0.0"), "-o", other)
	if code != 0 {
		t.Fatal(stderr)
	}
	if code, _, stderr = runCat(t, work, "", "install", "--yes", "--entry", filepath.Join(other, "other-1.0.0.json"), filepath.Join(other, "other-1.0.0.tar.gz")); code != 0 {
		t.Errorf("entry: %d %s", code, stderr)
	}
	code, _, stderr = runCat(t, work, "", "install", "--yes", "--entry", filepath.Join(out, "techdocs-2.4.0.json"), filepath.Join(other, "other-1.0.0.tar.gz"))
	if code != 1 {
		t.Errorf("mismatched entry: %d %s", code, stderr)
	}

	// A bad pack stops with nothing written.
	bad := filepath.Join(work, "bad")
	writeTo(t, filepath.Join(bad, "blueprint.yml"), "id: bad\nname: Bad\nversion: 1.0.0\n")
	writeTo(t, filepath.Join(bad, "run.sh"), "#!/bin/sh\n")
	if code, _, stderr = runCat(t, work, "", "install", "--yes", bad); code != 1 || !strings.Contains(stderr, "not allowed") {
		t.Errorf("bad: %d %s", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(tdir, "blueprints", "bad")); err == nil {
		t.Error("bad pack installed")
	}
}

func TestCatalogIndexKey(t *testing.T) {
	home(t)
	work := t.TempDir()
	out := filepath.Join(work, "dist")
	if code, _, stderr := runCat(t, work, "", "pack", packFolder(t, work, "techdocs", "1.0.0"), "-o", out, "--url-prefix", "https://e.test/"); code != 0 {
		t.Fatal(stderr)
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	secret := base64.StdEncoding.EncodeToString(priv)
	idx := filepath.Join(work, "index.json")

	// From the environment.
	t.Setenv("ZEN_CATALOG_KEY", secret)
	code, stdout, stderr := runCat(t, work, "", "index", out, "-o", idx)
	if code != 0 {
		t.Fatalf("env key: %d %s", code, stderr)
	}
	if strings.Contains(stdout+stderr, secret) {
		t.Error("the key was printed")
	}
	index, _ := os.ReadFile(idx)
	sig, _ := os.ReadFile(idx + ".sig")
	if err := catalog.VerifyIndex(index, sig, []ed25519.PublicKey{pub}); err != nil {
		t.Errorf("signature: %v", err)
	}
	t.Setenv("ZEN_CATALOG_KEY", "")

	// A key as a flag value is refused, whatever its shape, and never echoed.
	for _, args := range [][]string{
		{"--sign-key", secret}, {"--sign-key=" + secret}, {"--key", secret}, {"--private-key=" + secret}, {"--sign-key-value", secret},
	} {
		os.Remove(idx)
		code, stdout, stderr = runCat(t, work, "", append([]string{"index", out, "-o", idx}, args...)...)
		if code != 2 || !strings.Contains(stderr, "--sign-key-file") || strings.Contains(stdout+stderr, secret) {
			t.Errorf("%v: %d %q", args, code, stderr)
		}
		if _, err := os.Stat(idx); err == nil {
			t.Errorf("%v wrote an index", args)
		}
	}

	// A bad key file: refused, and its content is not in the message.
	bad := filepath.Join(work, "bad.key")
	writeTo(t, bad, "SUPERSECRETTEXT")
	if code, stdout, stderr = runCat(t, work, "", "index", out, "-o", idx, "--sign-key-file", bad); code != 1 || strings.Contains(stdout+stderr, "SUPERSECRETTEXT") {
		t.Errorf("bad key: %d %q", code, stderr)
	}
	if code, _, _ = runCat(t, work, "", "index", out, "-o", idx, "--sign-key-file", filepath.Join(work, "missing")); code != 1 {
		t.Errorf("missing key file: %d", code)
	}

	// No key: an unsigned catalog, said so, and no .sig.
	os.Remove(idx)
	os.Remove(idx + ".sig")
	code, _, stderr = runCat(t, work, "", "index", out, "-o", idx)
	if code != 0 || !strings.Contains(stderr, "unsigned") {
		t.Errorf("unsigned: %d %s", code, stderr)
	}
	if _, err := os.Stat(idx + ".sig"); err == nil {
		t.Error("a signature for an unsigned catalog")
	}

	// An entry whose archive is missing or changed is refused.
	if err := os.WriteFile(filepath.Join(out, "techdocs-1.0.0.tar.gz"), []byte("changed"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr = runCat(t, work, "", "index", out, "-o", idx); code != 1 || !strings.Contains(stderr, "techdocs-1.0.0") {
		t.Errorf("changed archive: %d %s", code, stderr)
	}
	if code, _, _ = runCat(t, work, "", "index", out); code != 2 {
		t.Errorf("no -o: %d", code)
	}
}

func TestCatalogListInstalled(t *testing.T) {
	home(t)
	work := t.TempDir()
	if code, _, stderr := runCat(t, work, "", "list", "--installed"); code != 0 {
		t.Fatalf("empty: %d %s", code, stderr)
	}
	src := packFolder(t, work, "techdocs", "2.4.0")
	if code, _, stderr := runCat(t, work, "", "install", "--yes", src); code != 0 {
		t.Fatal(stderr)
	}
	code, stdout, _ := runCat(t, work, "", "list", "--installed")
	if code != 0 || !strings.Contains(stdout, "techdocs") || !strings.Contains(stdout, "2.4.0") || !strings.Contains(stdout, "blueprint") || !strings.Contains(stdout, "local") || !strings.Contains(stdout, "up to date") {
		t.Errorf("text: %d %q", code, stdout)
	}
	code, stdout, _ = runCat(t, work, "", "list", "--installed", "--json")
	var items []struct {
		ID, Kind, Installed, Source, State string
	}
	if code != 0 || json.Unmarshal([]byte(stdout), &items) != nil || len(items) != 1 || items[0].ID != "techdocs" || items[0].Installed != "2.4.0" || items[0].State != "up-to-date" {
		t.Errorf("json: %d %q %+v", code, stdout, items)
	}
	// Edit it: listed as edited.
	writeTo(t, filepath.Join(catalogTemplates(t), "blueprints", "techdocs", "README.md"), "mine")
	if _, stdout, _ = runCat(t, work, "", "list", "--installed"); !strings.Contains(stdout, "edited") {
		t.Errorf("edited: %q", stdout)
	}
}

func TestCatalogUsage(t *testing.T) {
	home(t)
	work := t.TempDir()
	for _, args := range [][]string{
		nil, {"bogus"}, {"list"}, {"list", "--available"}, {"install"}, {"install", "a", "b"}, {"pack"}, {"pack", "x"}, {"index"},
		{"install", "--nope", "x"}, {"list", "--installed", "extra"},
		{"update"}, {"check"}, {"sources"}, {"use-new", "x"}, {"keep-mine", "x"}, {"search", "x"}, {"show", "x"},
	} {
		if code, _, stderr := runCat(t, work, "", args...); code != 2 {
			t.Errorf("%v: code %d %s", args, code, stderr)
		}
	}
	if _, _, stderr := runCat(t, work, "", "update"); !strings.Contains(stderr, "not available") {
		t.Errorf("update: %s", stderr)
	}
	// Through the real entry point; it never opens the app.
	r := run(t, work, nil, "catalog", "list", "--installed")
	if r.code != 0 || r.launched || r.inited {
		t.Errorf("%+v", r)
	}
	if h := run(t, work, nil, "help"); !strings.Contains(h.stdout, "zenmd catalog install") || !strings.Contains(h.stdout, "zenmd catalog pack") || !strings.Contains(h.stdout, "zenmd catalog index") {
		t.Error("help does not list the catalog commands")
	}
}
