package build_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// manifest maps each file of a folder (slash path) to the SHA-256 of its bytes.
func manifest(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		m[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// compareSites says how two exported sites differ: files only in one, files
// whose bytes differ (and whether only the line endings do).
func compareSites(t *testing.T, a, b string) []string {
	t.Helper()
	ma, mb := manifest(t, a), manifest(t, b)
	var diffs []string
	for p, h := range ma {
		other, ok := mb[p]
		switch {
		case !ok:
			diffs = append(diffs, "only in the first: "+p)
		case other != h:
			x, _ := os.ReadFile(filepath.Join(a, filepath.FromSlash(p)))
			y, _ := os.ReadFile(filepath.Join(b, filepath.FromSlash(p)))
			if bytes.Equal(bytes.ReplaceAll(x, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(y, []byte("\r\n"), []byte("\n"))) {
				diffs = append(diffs, "line endings differ: "+p)
			} else {
				diffs = append(diffs, "content differs: "+p)
			}
		}
	}
	for p := range mb {
		if _, ok := ma[p]; !ok {
			diffs = append(diffs, "only in the second: "+p)
		}
	}
	sort.Strings(diffs)
	return diffs
}

// The comparison itself: equal folders match, and a missing file, a changed
// file and a CRLF are each reported.
func TestCompareSitesFindsDifferences(t *testing.T) {
	mk := func(files map[string]string) string {
		d := t.TempDir()
		for n, c := range files {
			p := filepath.Join(d, filepath.FromSlash(n))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return d
	}
	base := map[string]string{"index.html": "<p>a</p>\n", "docs/x.html": "<p>x</p>\n"}
	if d := compareSites(t, mk(base), mk(base)); len(d) != 0 {
		t.Errorf("equal folders differ: %v", d)
	}
	other := mk(map[string]string{"index.html": "<p>a</p>\r\n", "docs/y.html": "<p>x</p>\n"})
	got := strings.Join(compareSites(t, mk(base), other), "|")
	for _, want := range []string{"line endings differ: index.html", "only in the first: docs/x.html", "only in the second: docs/y.html"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

// TestSiteCompare is the CI check of specs/packaging/windows item 6: the demo
// site exported on Windows (ZENMD_SITE_OTHER) is the same files, byte for
// byte, as the one the Linux job exported (ZENMD_SITE_LINUX). It runs only
// when both folders are given.
func TestSiteCompare(t *testing.T) {
	linux, other := os.Getenv("ZENMD_SITE_LINUX"), os.Getenv("ZENMD_SITE_OTHER")
	if linux == "" || other == "" {
		t.Skip("ZENMD_SITE_LINUX and ZENMD_SITE_OTHER name the two exported sites")
	}
	if len(manifest(t, linux)) == 0 {
		t.Fatalf("%s has no files", linux)
	}
	for _, d := range compareSites(t, linux, other) {
		t.Error(d)
	}
}
