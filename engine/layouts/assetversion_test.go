package layouts

import (
	"strings"
	"testing"
	"testing/fstest"
)

func builtinWith(t *testing.T, css, js string) *Layout {
	t.Helper()
	l, err := LoadFS(fstest.MapFS{
		"layout.yml": {Data: []byte("id: demo\nversion: 0.1.0\ndescription: d\ncss: [a.css]\njs: [a.js]\n")},
		"a.css":      {Data: []byte(css)},
		"a.js":       {Data: []byte(js)},
	}, "demo")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// A built-in layout's ?v= is a hash of its asset files, not the app version.
func TestBuiltinAssetVersionIsContentHash(t *testing.T) {
	a := builtinWith(t, "x{}", "1")
	same := builtinWith(t, "x{}", "1")
	css := builtinWith(t, "y{}", "1")
	js := builtinWith(t, "x{}", "2")
	if len(a.AssetVersion()) != 12 {
		t.Fatalf("version %q", a.AssetVersion())
	}
	if a.AssetVersion() != same.AssetVersion() {
		t.Error("unchanged files changed the version")
	}
	if a.AssetVersion() == css.AssetVersion() || a.AssetVersion() == js.AssetVersion() {
		t.Error("changed file kept the version")
	}
	u := a.URLs("0.8.0")
	if u.CSS[0] != "/_layouts/demo/a.css?v="+a.AssetVersion() || strings.Contains(u.JS[0], "0.8.0") {
		t.Errorf("urls %v", u)
	}
	if h, _ := a.Hash(); h != "" {
		t.Errorf("built-in Hash must stay empty, got %q", h)
	}
}
