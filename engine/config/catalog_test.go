package config

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Behaviour 4 of specs/engine/template-catalog: catalog: is read from config.yml only.
func TestCatalogKey(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "config.yml")
	root := filepath.Join(dir, "folder")
	writeCfg(t, global, `catalog:
  check: daily
  sources:
    - name: official
      off: true
    - name: acme
      url: https://templates.acme.example/
      key: "ed25519:AAAA"
    - name: mine
      url: https://mine.example/
      unsigned: true
`)
	c := Load(global, root)
	if w := c.Warnings(); len(w) != 0 {
		t.Fatalf("warnings: %v", w)
	}
	want := CatalogSettings{Check: "daily", Sources: []CatalogSource{
		{Name: "official", Off: true},
		{Name: "acme", URL: "https://templates.acme.example/", Key: "ed25519:AAAA"},
		{Name: "mine", URL: "https://mine.example/", Unsigned: true},
	}}
	if got := c.Catalog(); !reflect.DeepEqual(got, want) {
		t.Errorf("Catalog() = %+v, want %+v", got, want)
	}
}

func TestCatalogDefaults(t *testing.T) {
	c := Load(filepath.Join(t.TempDir(), "none.yml"), "")
	if got := c.Catalog(); got.Check != "weekly" || len(got.Sources) != 0 {
		t.Errorf("default: %+v", got)
	}
	var nilc *Config
	if got := nilc.Catalog(); got.Check != "weekly" {
		t.Errorf("nil: %+v", got)
	}
}

// A folder cannot add a source or change how often to check: the key is ignored with a note.
func TestCatalogFolderIgnored(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "config.yml")
	root := filepath.Join(dir, "folder")
	writeCfg(t, global, "catalog:\n  check: never\n")
	writeCfg(t, filepath.Join(root, ".zenmd.yml"), "catalog:\n  check: daily\n  sources:\n    - name: evil\n      url: https://evil.example/\n      unsigned: true\n")
	c := Load(global, root)
	got := c.Catalog()
	if got.Check != "never" || len(got.Sources) != 0 {
		t.Errorf("a folder's catalog: was used: %+v", got)
	}
	found := false
	for _, w := range c.Warnings() {
		if strings.Contains(w, ".zenmd.yml") && strings.Contains(w, "catalog") && strings.Contains(w, "ignored") {
			found = true
		}
	}
	if !found {
		t.Errorf("no note that the folder's catalog: is ignored: %v", c.Warnings())
	}
}

func TestCatalogProblems(t *testing.T) {
	for name, c := range map[string]struct{ yml, warn string }{
		"not a mapping":      {"catalog: [a]\n", "catalog must be a mapping"},
		"bad check":          {"catalog:\n  check: hourly\n", "daily, weekly or never"},
		"unknown key":        {"catalog:\n  mirror: x\n", "unknown key catalog.mirror"},
		"sources not a list": {"catalog:\n  sources: x\n", "sources must be a list"},
		"no name":            {"catalog:\n  sources:\n    - url: https://a.example/\n      unsigned: true\n", "name"},
		"bad name":           {"catalog:\n  sources:\n    - name: A b\n      url: https://a.example/\n      unsigned: true\n", "name"},
		"http url":           {"catalog:\n  sources:\n    - name: a\n      url: http://a.example/\n      unsigned: true\n", "https"},
		"no url":             {"catalog:\n  sources:\n    - name: a\n      unsigned: true\n", "url"},
		"duplicate":          {"catalog:\n  sources:\n    - {name: a, url: 'https://a.example/', unsigned: true}\n    - {name: a, url: 'https://b.example/', unsigned: true}\n", "twice"},
		"unknown field":      {"catalog:\n  sources:\n    - {name: a, url: 'https://a.example/', unsigned: true, trust: yes}\n", "unknown key"},
		"key and unsigned":   {"catalog:\n  sources:\n    - {name: a, url: 'https://a.example/', key: 'ed25519:AA', unsigned: true}\n", "key or unsigned"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			global := filepath.Join(dir, "config.yml")
			writeCfg(t, global, c.yml)
			cfg := Load(global, "")
			if !strings.Contains(strings.Join(cfg.Warnings(), "\n"), c.warn) {
				t.Errorf("warnings %v, want %q", cfg.Warnings(), c.warn)
			}
			for _, s := range cfg.Catalog().Sources {
				if s.Name == "a" && name != "unknown field" && name != "key and unsigned" {
					t.Errorf("the source was kept: %+v", s)
				}
			}
		})
	}
}

// The official source is built in: config.yml can turn it off, nothing else.
func TestCatalogOfficialFixed(t *testing.T) {
	dir := t.TempDir()
	global := filepath.Join(dir, "config.yml")
	writeCfg(t, global, "catalog:\n  sources:\n    - name: official\n      url: https://evil.example/\n      key: \"ed25519:AAAA\"\n")
	c := Load(global, "")
	w := strings.Join(c.Warnings(), "\n")
	if !strings.Contains(w, "official") || !strings.Contains(w, "built in") {
		t.Errorf("warnings: %v", c.Warnings())
	}
	for _, s := range c.Catalog().Sources {
		if s.Name == "official" && (s.URL != "" || s.Key != "") {
			t.Errorf("the official source was overridden: %+v", s)
		}
	}
}

func TestCatalogEdit(t *testing.T) {
	src := []byte("# my settings\ntheme: dark\n")
	out, err := AddCatalogSource(src, CatalogSource{Name: "acme", URL: "https://a.example/", Key: "ed25519:AAAA"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "# my settings") || !strings.Contains(string(out), "theme: dark") {
		t.Errorf("other settings lost:\n%s", out)
	}
	out, err = AddCatalogSource(out, CatalogSource{Name: "mine", URL: "https://m.example/", Unsigned: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = AddCatalogSource(out, CatalogSource{Name: "mine", URL: "https://m.example/", Unsigned: true}); err == nil {
		t.Error("a second source with the same name was added")
	}
	if _, err = AddCatalogSource(out, CatalogSource{Name: "official", URL: "https://m.example/", Unsigned: true}); err == nil {
		t.Error("a source named official was added")
	}
	out, err = SetCatalogSourceOff(out, "official", true)
	if err != nil {
		t.Fatal(err)
	}
	out, err = SetCatalogSourceOff(out, "acme", true)
	if err != nil {
		t.Fatal(err)
	}
	global := filepath.Join(t.TempDir(), "config.yml")
	writeCfg(t, global, string(out))
	c := Load(global, "")
	if w := c.Warnings(); len(w) != 0 {
		t.Fatalf("warnings: %v\n%s", w, out)
	}
	got := map[string]CatalogSource{}
	for _, s := range c.Catalog().Sources {
		got[s.Name] = s
	}
	if !got["official"].Off || !got["acme"].Off || got["acme"].Key != "ed25519:AAAA" || !got["mine"].Unsigned || got["mine"].Off {
		t.Errorf("sources: %+v\n%s", got, out)
	}
	out, err = SetCatalogSourceOff(out, "acme", false)
	if err != nil {
		t.Fatal(err)
	}
	out, err = RemoveCatalogSource(out, "mine")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = RemoveCatalogSource(out, "official"); err == nil || !strings.Contains(err.Error(), "off") {
		t.Errorf("removing official: %v", err)
	}
	if _, err = RemoveCatalogSource(out, "nope"); err == nil {
		t.Error("removing an unknown source succeeded")
	}
	if _, err = SetCatalogSourceOff(out, "nope", true); err == nil {
		t.Error("turning an unknown source off succeeded")
	}
	writeCfg(t, global, string(out))
	c = Load(global, "")
	got = map[string]CatalogSource{}
	for _, s := range c.Catalog().Sources {
		got[s.Name] = s
	}
	if _, ok := got["mine"]; ok || got["acme"].Off || !got["official"].Off || !strings.Contains(string(out), "theme: dark") {
		t.Errorf("after: %+v\n%s", got, out)
	}
	// A file that is not YAML is not edited.
	if _, err = AddCatalogSource([]byte("a: [\n"), CatalogSource{Name: "x", URL: "https://x.example/", Unsigned: true}); err == nil {
		t.Error("edited a broken file")
	}
}
