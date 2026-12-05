package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const helpersRel = "build/darwin/helpers"

type member struct {
	name, body, link string
	typ              byte // 0 means a regular file
}

// crate builds a .crate-like tar.gz.
func crate(t *testing.T, ms []member) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, m := range ms {
		h := &tar.Header{Name: m.name, Mode: 0o644, Typeflag: m.typ, Linkname: m.link}
		if h.Typeflag == 0 {
			h.Typeflag = tar.TypeReg
			h.Size = int64(len(m.body))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := tw.Write([]byte(m.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func goodCrate(t *testing.T) []byte {
	return crate(t, []member{
		{name: "lini-1.1.1/Cargo.toml", body: "[package]\n"},
		{name: "lini-1.1.1/Cargo.lock", body: "lock\n"},
		{name: "lini-1.1.1/src/main.rs", body: "fn main(){}\n"},
		{name: "lini-1.1.1/LICENSE", body: "MIT TEXT"},
		{name: "lini-1.1.1/LICENSES/google-sans", body: "SANS TEXT"},
		{name: "lini-1.1.1/LICENSES/phosphor", body: "PHOSPHOR TEXT"},
	})
}

func shaHex(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

type fixture struct {
	root, manifest, tgz, sha string
}

// buildFixture writes a crate and a manifest with one build entry (add-on
// "lini") into a temp folder that plays the repository root.
func buildFixture(t *testing.T, tgz []byte) *fixture {
	t.Helper()
	root := t.TempDir()
	f := &fixture{root: root, tgz: filepath.Join(root, "lini-1.1.1.crate"), sha: shaHex(tgz)}
	if err := os.WriteFile(f.tgz, tgz, 0o644); err != nil {
		t.Fatal(err)
	}
	f.manifest = filepath.Join(root, "resources.yml")
	f.write(t, f.yml(f.sha, "aarch64-apple-darwin", "x86_64-apple-darwin"))
	return f
}

func (f *fixture) yml(sha, arm, amd string) string {
	return fmt.Sprintf(`- name: lini
  addon: lini
  path:
    darwin-arm64: build/darwin/helpers/arm64/lini
    darwin-amd64: build/darwin/helpers/amd64/lini
  build:
    url: file://%s
    sha256: %s
    dir: lini-1.1.1
    bin: lini
    targets:
      darwin-arm64: %s
      darwin-amd64: %s
    licenses: [lini-1.1.1/LICENSE, lini-1.1.1/LICENSES/google-sans, lini-1.1.1/LICENSES/phosphor]
`, f.tgz, sha, arm, amd)
}

func (f *fixture) write(t *testing.T, y string) {
	t.Helper()
	if err := os.WriteFile(f.manifest, []byte(y), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) bin(arch string) string { return filepath.Join(f.root, helpersRel, arch, "lini") }

type cargoCall struct {
	dir  string
	args []string
}

// fakeCargo replaces runCargo: it records the calls and writes the binary
// cargo would build ("BIN <triple>") into the --target-dir.
func fakeCargo(t *testing.T) *[]cargoCall {
	t.Helper()
	var calls []cargoCall
	old := runCargo
	t.Cleanup(func() { runCargo = old })
	runCargo = func(dir string, args ...string) ([]byte, error) {
		calls = append(calls, cargoCall{dir, args})
		var triple, bin, td string
		for i, a := range args {
			switch a {
			case "--target":
				triple = args[i+1]
			case "--bin":
				bin = args[i+1]
			case "--target-dir":
				td = args[i+1]
			}
		}
		out := filepath.Join(dir, td, triple, "release", bin)
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return nil, err
		}
		return []byte("ok"), os.WriteFile(out, []byte("BIN "+triple), 0o755)
	}
	return &calls
}

func failingCargo(t *testing.T, out string, err error) {
	t.Helper()
	old := runCargo
	t.Cleanup(func() { runCargo = old })
	runCargo = func(string, ...string) ([]byte, error) { return []byte(out), err }
}

func TestBuildEntryValid(t *testing.T) {
	f := buildFixture(t, goodCrate(t))
	// A build entry and a pinned entry in the same manifest.
	pinned := "- name: other\n  path: {darwin-arm64: o, darwin-amd64: o}\n  sha256: " + strings.Repeat("a", 64) + "\n"
	f.write(t, f.yml(f.sha, "aarch64-apple-darwin", "x86_64-apple-darwin")+pinned)
	for _, target := range []string{"darwin-arm64", "darwin-amd64"} {
		items, err := loadAll(f.manifest, target)
		if err != nil || len(items) != 2 {
			t.Fatalf("%s: %v %v", target, items, err)
		}
		if items[0].build == nil || items[1].build != nil {
			t.Fatalf("%s: build entries wrong: %+v", target, items)
		}
	}
	items, _ := load(f.manifest, "darwin-amd64", []string{"lini"})
	if items[0].triple != "x86_64-apple-darwin" {
		t.Errorf("triple = %q", items[0].triple)
	}
}

func TestBuildEntryInvalid(t *testing.T) {
	f := buildFixture(t, goodCrate(t))
	good := f.yml(f.sha, "aarch64-apple-darwin", "x86_64-apple-darwin")
	cases := []struct{ name, from, to string }{
		{"with sha256", "  build:\n", "  sha256: " + strings.Repeat("a", 64) + "\n  build:\n"},
		{"with fetch", "  build:\n", "  fetch:\n    darwin-arm64: {url: 'https://x/y.tgz', sha256: " + strings.Repeat("a", 64) + ", member: m}\n  build:\n"},
		{"no url", "    url: file://" + f.tgz + "\n", ""},
		{"no sha", "    sha256: " + f.sha + "\n", ""},
		{"bad sha", "    sha256: " + f.sha + "\n", "    sha256: nothex\n"},
		{"no dir", "    dir: lini-1.1.1\n", ""},
		{"escaping dir", "    dir: lini-1.1.1\n", "    dir: ../x\n"},
		{"no bin", "    bin: lini\n", ""},
		{"bin with slash", "    bin: lini\n", "    bin: ../lini\n"},
		{"no targets", "    targets:\n      darwin-arm64: aarch64-apple-darwin\n      darwin-amd64: x86_64-apple-darwin\n", ""},
		{"unknown arch", "      darwin-amd64: x86_64-apple-darwin\n", "      linux-amd64: x86_64-unknown-linux-gnu\n"},
		{"triple with space", "aarch64-apple-darwin", "aarch64 apple; rm"},
		{"no licenses", "    licenses: [lini-1.1.1/LICENSE, lini-1.1.1/LICENSES/google-sans, lini-1.1.1/LICENSES/phosphor]\n", ""},
		{"licence escapes", "lini-1.1.1/LICENSE,", "../LICENSE,"},
		{"http url", "file://" + f.tgz, "http://example.com/x.crate"},
		{"unknown field", "    bin: lini\n", "    bin: lini\n    run: sh\n"},
	}
	for _, c := range cases {
		if !strings.Contains(good, c.from) {
			t.Fatalf("%s: fixture lacks %q", c.name, c.from)
		}
		f.write(t, strings.Replace(good, c.from, c.to, 1))
		if _, err := loadAll(f.manifest, "darwin-arm64"); err == nil {
			t.Errorf("%s: accepted", c.name)
		} else if !strings.Contains(err.Error(), "entry 1 (lini)") && !strings.Contains(err.Error(), "line ") {
			t.Errorf("%s: error does not name the entry: %v", c.name, err)
		}
	}
}

func TestBuildFetch(t *testing.T) {
	f := buildFixture(t, goodCrate(t))
	calls := fakeCargo(t)
	if err := fetchAll(f.manifest, "darwin-arm64", []string{"lini"}); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 {
		t.Fatalf("cargo ran %d times", len(*calls))
	}
	c := (*calls)[0]
	want := []string{"build", "--release", "--locked", "--target", "aarch64-apple-darwin", "--bin", "lini",
		"--manifest-path", helpersRel + "/src/lini-1.1.1/Cargo.toml", "--target-dir", helpersRel + "/target"}
	if !reflect.DeepEqual(c.args, want) {
		t.Errorf("args = %v\nwant   %v", c.args, want)
	}
	if c.dir != f.root {
		t.Errorf("cargo dir = %q, want %q", c.dir, f.root)
	}
	if b, err := os.ReadFile(f.bin("arm64")); err != nil || string(b) != "BIN aarch64-apple-darwin" {
		t.Errorf("binary: %q %v", b, err)
	}
	if fi, _ := os.Stat(f.bin("arm64")); fi == nil || fi.Mode()&0o111 == 0 {
		t.Error("binary is not executable")
	}
	stamp, err := os.ReadFile(f.bin("arm64") + ".built")
	if err != nil || string(stamp) != f.sha+" aarch64-apple-darwin\n" {
		t.Errorf("stamp: %q %v", stamp, err)
	}
	if !has(filepath.Join(f.root, helpersRel, "src/lini-1.1.1/Cargo.lock")) {
		t.Error("tarball not extracted")
	}
	if has(f.bin("amd64")) {
		t.Error("other architecture built")
	}
}

func TestBuildTarballEscapes(t *testing.T) {
	cases := map[string]member{
		"dotdot":   {name: "../evil", body: "x"},
		"nested":   {name: "lini-1.1.1/../../evil", body: "x"},
		"absolute": {name: "/tmp/evil-zen-test", body: "x"},
		"symlink":  {name: "lini-1.1.1/link", typ: tar.TypeSymlink, link: "/etc/passwd"},
		"hardlink": {name: "lini-1.1.1/hard", typ: tar.TypeLink, link: "lini-1.1.1/Cargo.toml"},
	}
	for name, m := range cases {
		t.Run(name, func(t *testing.T) {
			f := buildFixture(t, crate(t, []member{{name: "lini-1.1.1/Cargo.toml", body: "x"}, m}))
			calls := fakeCargo(t)
			if err := fetchAll(f.manifest, "darwin-arm64", []string{"lini"}); err == nil {
				t.Fatal("tarball accepted")
			}
			if len(*calls) != 0 || has(f.bin("arm64")) || has(f.bin("arm64")+".built") {
				t.Error("something was built")
			}
			for _, p := range []string{filepath.Join(f.root, helpersRel, "evil"), filepath.Join(f.root, "evil"), "/tmp/evil-zen-test"} {
				if has(p) {
					t.Errorf("%s was written", p)
				}
			}
		})
	}
}

func TestBuildWrongSHA(t *testing.T) {
	f := buildFixture(t, goodCrate(t))
	f.write(t, f.yml(strings.Repeat("0", 64), "aarch64-apple-darwin", "x86_64-apple-darwin"))
	calls := fakeCargo(t)
	err := fetchAll(f.manifest, "darwin-arm64", []string{"lini"})
	if err == nil || !strings.Contains(err.Error(), "sha256 mismatch") {
		t.Fatalf("err = %v", err)
	}
	if len(*calls) != 0 || has(f.bin("arm64")) || has(filepath.Join(f.root, helpersRel, "src")) {
		t.Error("something was built or extracted")
	}
}

func TestBuildStampSkips(t *testing.T) {
	f := buildFixture(t, goodCrate(t))
	calls := fakeCargo(t)
	for i := 0; i < 2; i++ {
		if err := fetchAll(f.manifest, "darwin-arm64", []string{"lini"}); err != nil {
			t.Fatal(err)
		}
	}
	if len(*calls) != 1 {
		t.Fatalf("cargo ran %d times, want 1", len(*calls))
	}
}

func TestBuildStampStale(t *testing.T) {
	f := buildFixture(t, goodCrate(t))
	calls := fakeCargo(t)
	fetch := func() {
		t.Helper()
		if err := fetchAll(f.manifest, "darwin-arm64", []string{"lini"}); err != nil {
			t.Fatal(err)
		}
	}
	fetch()
	// Another target in the manifest.
	f.write(t, f.yml(f.sha, "aarch64-apple-darwin-x", "x86_64-apple-darwin"))
	fetch()
	if len(*calls) != 2 {
		t.Fatalf("another target: cargo ran %d times", len(*calls))
	}
	// Another tarball.
	other := crate(t, []member{{name: "lini-1.1.1/Cargo.toml", body: "other"}, {name: "lini-1.1.1/LICENSE", body: "a"},
		{name: "lini-1.1.1/LICENSES/google-sans", body: "b"}, {name: "lini-1.1.1/LICENSES/phosphor", body: "c"}})
	if err := os.WriteFile(f.tgz, other, 0o644); err != nil {
		t.Fatal(err)
	}
	f.write(t, f.yml(shaHex(other), "aarch64-apple-darwin-x", "x86_64-apple-darwin"))
	fetch()
	if len(*calls) != 3 {
		t.Fatalf("another tarball: cargo ran %d times", len(*calls))
	}
	// A missing binary.
	os.Remove(f.bin("arm64"))
	fetch()
	if len(*calls) != 4 {
		t.Fatalf("missing binary: cargo ran %d times", len(*calls))
	}
}

func TestBuildNoCargo(t *testing.T) {
	f := buildFixture(t, goodCrate(t))
	failingCargo(t, "", &exec.Error{Name: "cargo", Err: exec.ErrNotFound})
	err := fetchAll(f.manifest, "darwin-arm64", []string{"lini"})
	want := "lini: building it needs Rust (cargo); install it from rustup.rs, or build without the lini add-on (ADDONS=vale)"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v", err)
	}
	if has(f.bin("arm64")) || has(f.bin("arm64")+".built") {
		t.Error("binary or stamp written")
	}
}

func TestBuildMissingTarget(t *testing.T) {
	f := buildFixture(t, goodCrate(t))
	failingCargo(t, "error[E0463]: can't find crate for `core`\n  = note: the `x86_64-apple-darwin` target may not be installed\n", errors.New("exit status 101"))
	err := fetchAll(f.manifest, "darwin-amd64", []string{"lini"})
	if err == nil || !strings.Contains(err.Error(), "lini: rustup target add x86_64-apple-darwin") {
		t.Fatalf("err = %v", err)
	}
}

func TestBuildCargoFailure(t *testing.T) {
	f := buildFixture(t, goodCrate(t))
	var out strings.Builder
	for i := 1; i <= 100; i++ {
		fmt.Fprintf(&out, "line %d\n", i)
	}
	failingCargo(t, out.String(), errors.New("exit status 101"))
	err := fetchAll(f.manifest, "darwin-arm64", []string{"lini"})
	if err == nil || !strings.Contains(err.Error(), "line 100") || strings.Contains(err.Error(), "line 1\n") || strings.Contains(err.Error(), "line 50\n") {
		t.Fatalf("err = %v", err)
	}
	if has(f.bin("arm64")) || has(f.bin("arm64")+".built") {
		t.Error("binary or stamp written")
	}
}

// A binary left in the target folder by an older build is not taken for the result.
func TestBuildLeftoverTarget(t *testing.T) {
	f := buildFixture(t, goodCrate(t))
	left := filepath.Join(f.root, helpersRel, "target/aarch64-apple-darwin/release/lini")
	if err := os.MkdirAll(filepath.Dir(left), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(left, []byte("OLD"), 0o755); err != nil {
		t.Fatal(err)
	}
	failingCargo(t, "", nil) // cargo "succeeds" and builds nothing
	if err := fetchAll(f.manifest, "darwin-arm64", []string{"lini"}); err == nil {
		t.Fatal("the leftover binary was used")
	}
	if has(f.bin("arm64")) || has(f.bin("arm64")+".built") {
		t.Error("binary or stamp written")
	}
}

func TestBuildDirNotInTarball(t *testing.T) {
	f := buildFixture(t, crate(t, []member{{name: "other-1.0/Cargo.toml", body: "x"}}))
	calls := fakeCargo(t)
	err := fetchAll(f.manifest, "darwin-arm64", []string{"lini"})
	if err == nil || !strings.Contains(err.Error(), "lini-1.1.1") {
		t.Fatalf("err = %v", err)
	}
	if len(*calls) != 0 {
		t.Error("cargo ran")
	}
}

func TestBuildLicenses(t *testing.T) {
	f := buildFixture(t, goodCrate(t))
	fakeCargo(t)
	if err := fetchAll(f.manifest, "darwin-arm64", []string{"lini"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(licensePath(f.bin("arm64")))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	last := -1
	for _, p := range []string{"lini-1.1.1/LICENSE", "MIT TEXT", "lini-1.1.1/LICENSES/google-sans", "SANS TEXT", "lini-1.1.1/LICENSES/phosphor", "PHOSPHOR TEXT"} {
		i := strings.Index(s, p)
		if i < 0 || i <= last {
			t.Fatalf("%q missing or out of order in:\n%s", p, s)
		}
		last = i
	}
}

func TestBuildBundle(t *testing.T) {
	f := buildFixture(t, goodCrate(t))
	fakeCargo(t)
	if err := fetchAll(f.manifest, "darwin-arm64", []string{"lini"}); err != nil {
		t.Fatal(err)
	}
	dest, lic := filepath.Join(t.TempDir(), "Helpers"), filepath.Join(t.TempDir(), "licenses")
	if err := run(f.manifest, "darwin-arm64", dest, lic, []string{"lini"}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "lini")); string(b) != "BIN aarch64-apple-darwin" {
		t.Errorf("bundled %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(lic, "lini.txt")); !strings.Contains(string(b), "MIT TEXT") {
		t.Errorf("licence %q", b)
	}
}

func TestBuildBundleStale(t *testing.T) {
	f := buildFixture(t, goodCrate(t))
	fakeCargo(t)
	if err := fetchAll(f.manifest, "darwin-arm64", []string{"lini"}); err != nil {
		t.Fatal(err)
	}
	check := func(name string) {
		t.Helper()
		dest := filepath.Join(t.TempDir(), "Helpers")
		lic := filepath.Join(t.TempDir(), "licenses")
		err := run(f.manifest, "darwin-arm64", dest, lic, []string{"lini"})
		if err == nil || !strings.Contains(err.Error(), "task darwin:fetch:helpers") {
			t.Fatalf("%s: err = %v", name, err)
		}
		if has(dest) || has(lic) {
			t.Fatalf("%s: something was copied", name)
		}
	}
	stamp := f.bin("arm64") + ".built"
	good, _ := os.ReadFile(stamp)
	os.WriteFile(stamp, []byte(strings.Repeat("0", 64)+" aarch64-apple-darwin\n"), 0o644)
	check("stale sha")
	os.WriteFile(stamp, []byte(f.sha+" other-target\n"), 0o644)
	check("stale target")
	os.Remove(stamp)
	check("no stamp")
	os.WriteFile(stamp, good, 0o644)
	os.Remove(f.bin("arm64"))
	check("no binary")
}

func TestBuildUniversal(t *testing.T) {
	f := buildFixture(t, goodCrate(t))
	calls := fakeCargo(t)
	if err := fetchAll(f.manifest, "darwin-arm64", []string{"lini"}); err != nil {
		t.Fatal(err)
	}
	// Only one architecture built: universal bundling fails before writing.
	bin := t.TempDir()
	lipo := "#!/bin/sh\nshift; shift; out=\"$1\"; shift\ncat \"$@\" > \"$out\"\n"
	if err := os.WriteFile(filepath.Join(bin, "lipo"), []byte(lipo), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	dest := filepath.Join(t.TempDir(), "Helpers")
	targets := []string{"darwin-arm64", "darwin-amd64"}
	if err := runUniversal(f.manifest, targets, dest, filepath.Join(t.TempDir(), "l"), []string{"lini"}); err == nil || has(dest) {
		t.Fatalf("universal with one architecture: %v", err)
	}
	// Both architectures, as `-fetch -arch universal` does.
	for _, tg := range targets {
		if err := fetchAll(f.manifest, tg, []string{"lini"}); err != nil {
			t.Fatal(err)
		}
	}
	if len(*calls) != 2 {
		t.Fatalf("cargo ran %d times, want 2", len(*calls))
	}
	if err := runUniversal(f.manifest, targets, dest, filepath.Join(t.TempDir(), "l"), []string{"lini"}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(dest, "lini"))
	if string(b) != "BIN aarch64-apple-darwinBIN x86_64-apple-darwin" {
		t.Errorf("merged %q", b)
	}
}

func TestBuildAddonGated(t *testing.T) {
	f := buildFixture(t, goodCrate(t))
	calls := fakeCargo(t)
	for _, addons := range [][]string{nil, {"vale"}} {
		if err := fetchAll(f.manifest, "darwin-arm64", addons); err != nil {
			t.Fatal(err)
		}
		dest := filepath.Join(t.TempDir(), "Helpers")
		if err := run(f.manifest, "darwin-arm64", dest, "", addons); err != nil || has(filepath.Join(dest, "lini")) {
			t.Fatalf("bundled without the add-on: %v", err)
		}
	}
	if len(*calls) != 0 || has(f.bin("arm64")) || has(filepath.Join(f.root, helpersRel, "src")) {
		t.Fatal("built without the add-on")
	}
	if err := fetchAll(f.manifest, "darwin-arm64", []string{"lini"}); err != nil || len(*calls) != 1 {
		t.Fatalf("with the add-on: %v, %d calls", err, len(*calls))
	}
}

// The repository's manifest validates for both architectures and has lini in it.
func TestManifestValid(t *testing.T) {
	for _, target := range []string{"darwin-arm64", "darwin-amd64"} {
		items, err := loadAll("../../../resources.yml", target)
		if err != nil {
			t.Fatal(err)
		}
		var found bool
		for _, it := range items {
			if it.name == "lini" {
				found = it.build != nil && it.build.Bin == "lini" && it.build.Dir == "lini-1.1.1" && len(it.build.Licenses) == 4
			}
		}
		if !found {
			t.Errorf("%s: lini build entry missing", target)
		}
	}
	items, err := load("../../../resources.yml", "darwin-arm64", []string{"lini"})
	if err != nil || len(items) != 1 || items[0].name != "lini" {
		t.Fatalf("ADDONS=lini bundles %v (%v)", items, err)
	}
}
