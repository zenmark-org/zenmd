package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
)

// helpersDir is where builds keep their sources and cargo's target folder,
// relative to the manifest's folder (the repository root).
const helpersDir = "build/darwin/helpers"

// runCargo runs cargo with args in dir; tests replace it. It never uses a shell.
var runCargo = func(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("cargo", args...)
	cmd.Dir = dir
	return cmd.CombinedOutput()
}

// stampPath is the file next to a built helper that records its source.
func stampPath(src string) string { return src + ".built" }

func stampLine(it item) string { return it.sha + " " + it.triple + "\n" }

// checkStamp says whether the built helper of it exists and was built from
// the entry's tarball and target.
func checkStamp(it item) error {
	fi, err := os.Stat(it.src)
	if err != nil || !fi.Mode().IsRegular() {
		return fmt.Errorf("%s is not built", it.src)
	}
	b, err := os.ReadFile(stampPath(it.src))
	if err != nil {
		return fmt.Errorf("%s has no build stamp", it.src)
	}
	if string(b) != stampLine(it) {
		return fmt.Errorf("%s was built from another source or target", it.src)
	}
	return nil
}

// buildOne builds a helper from its source tarball with cargo, unless it is
// already built from the same tarball and target. root is the folder paths in
// the entry are relative to.
func buildOne(it item, root string) error {
	b := it.build
	if err := checkStamp(it); err == nil {
		if fi, err := os.Stat(licensePath(it.src)); err == nil && fi.Mode().IsRegular() {
			fmt.Printf("helper %s built, skipping build\n", it.name)
			return nil
		}
	}
	fmt.Printf("helper %s <- %s (%s)\n", it.name, b.URL, it.triple)
	tgz, err := download(b.URL)
	if err != nil {
		return err
	}
	if got := hex.EncodeToString(sha256Of(tgz)); got != it.sha {
		return fmt.Errorf("tarball sha256 mismatch for %s: got %s", b.URL, got)
	}
	srcRoot := filepath.Join(root, helpersDir, "src")
	if err := extractAll(tgz, srcRoot); err != nil {
		return err
	}
	manifestToml := path.Join(helpersDir, "src", b.Dir, "Cargo.toml")
	if fi, err := os.Stat(filepath.Join(root, filepath.FromSlash(manifestToml))); err != nil || !fi.Mode().IsRegular() {
		return fmt.Errorf("%s/Cargo.toml not found in the tarball", b.Dir)
	}
	var notice bytes.Buffer
	for _, l := range b.Licenses {
		txt, err := os.ReadFile(filepath.Join(srcRoot, filepath.FromSlash(l)))
		if err != nil {
			return fmt.Errorf("license %s not found in the tarball", l)
		}
		fmt.Fprintf(&notice, "== %s ==\n%s\n\n", l, strings.TrimRight(string(txt), "\n"))
	}
	targetDir := path.Join(helpersDir, "target")
	built := filepath.Join(root, filepath.FromSlash(targetDir), it.triple, "release", b.Bin)
	if err := os.Remove(built); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	out, err := runCargo(root, "build", "--release", "--locked", "--target", it.triple, "--bin", b.Bin,
		"--manifest-path", manifestToml, "--target-dir", targetDir)
	if err != nil {
		return cargoError(it, out, err)
	}
	bin, err := os.ReadFile(built)
	if err != nil {
		return fmt.Errorf("cargo built no %s: %w", built, err)
	}
	if err := os.MkdirAll(filepath.Dir(it.src), 0o755); err != nil {
		return err
	}
	os.Remove(stampPath(it.src)) // a failure below leaves no stamp for a half-made helper
	if err := writeAtomic(licensePath(it.src), notice.Bytes(), 0o644); err != nil {
		return err
	}
	if err := writeAtomic(it.src, bin, 0o755); err != nil {
		return err
	}
	return writeAtomic(stampPath(it.src), []byte(stampLine(it)), 0o644)
}

// cargoError turns a failed cargo run into a message for the developer.
func cargoError(it item, out []byte, err error) error {
	if errors.Is(err, exec.ErrNotFound) {
		addon := it.addon
		if addon == "" {
			addon = it.name
		}
		return fmt.Errorf("%s: building it needs Rust (cargo); install it from rustup.rs, or build without the %s add-on (ADDONS=vale)", it.name, addon)
	}
	if bytes.Contains(out, []byte("may not be installed")) {
		return fmt.Errorf("%s: rustup target add %s", it.name, it.triple)
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) > 20 {
		lines = lines[len(lines)-20:]
	}
	return fmt.Errorf("cargo build failed: %v\n%s", err, strings.Join(lines, "\n"))
}

// extractAll unpacks a .tar.gz under dest. Nothing is written when any member
// has a path that leaves dest (`..`, absolute) or is a link or special file.
// An existing top-level folder of the tarball is replaced.
func extractAll(tgz []byte, dest string) error {
	type fileEntry struct {
		name string
		dir  bool
		body []byte
	}
	gz, err := gzip.NewReader(bytes.NewReader(tgz))
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	var entries []fileEntry
	var total int64
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}
		name := strings.TrimPrefix(h.Name, "./")
		name = strings.TrimSuffix(name, "/")
		if name == "" || name == "." {
			continue
		}
		if err := checkMember(name); err != nil {
			return fmt.Errorf("tarball member refused: %w", err)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			entries = append(entries, fileEntry{name: name, dir: true})
		case tar.TypeReg:
			b, err := io.ReadAll(io.LimitReader(tr, maxMember+1))
			if err != nil {
				return err
			}
			if total += int64(len(b)); len(b) > maxMember || total > maxTarball {
				return fmt.Errorf("member %s too large", name)
			}
			entries = append(entries, fileEntry{name: name, body: b})
		case tar.TypeXGlobalHeader:
		default:
			return fmt.Errorf("tarball member %s is a link or special file", name)
		}
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	tops := map[string]bool{}
	for _, e := range entries {
		top, _, _ := strings.Cut(e.name, "/")
		if !tops[top] {
			tops[top] = true
			if err := os.RemoveAll(filepath.Join(dest, top)); err != nil {
				return err
			}
		}
	}
	for _, e := range entries {
		p := filepath.Join(dest, filepath.FromSlash(e.name))
		if e.dir {
			if err := os.MkdirAll(p, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, e.body, 0o644); err != nil {
			return err
		}
	}
	return nil
}
