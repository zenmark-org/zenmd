package sitetemplates

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func bpFS(version, readme string) fstest.MapFS {
	return fstest.MapFS{
		"blueprint.yml": {Data: []byte("id: mine\nname: Mine\nversion: " + version + "\n")},
		"README.md":     {Data: []byte(readme)},
	}
}

func TestInstallFromBlueprint(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "templates")
	o := func(v string) Origin { return Origin{Kind: KindBlueprint, Source: "acme", Version: v} }

	res, err := InstallFrom(dir, bpFS("1.0.0", "one"), "mine", o("1.0.0"))
	if err != nil || res.InPlace || res.Path != filepath.Join(dir, "blueprints", "mine") {
		t.Fatalf("%+v %v", res, err)
	}
	rec := read(t, dir, "blueprints/.zen-templates.yml")
	if !strings.Contains(rec, "mine: 1.0.0") || !strings.Contains(rec, "sources:") || !strings.Contains(rec, "mine: acme") {
		t.Errorf("record:\n%s", rec)
	}

	// Untouched: replaced in place.
	res, err = InstallFrom(dir, bpFS("1.1.0", "two"), "mine", o("1.1.0"))
	if err != nil || !res.InPlace || read(t, dir, "blueprints/mine/README.md") != "two" {
		t.Fatalf("%+v %v", res, err)
	}

	// Same or older: refused, with a distinct error for the same version.
	var up UpToDateError
	if _, err = InstallFrom(dir, bpFS("1.1.0", "x"), "mine", o("1.1.0")); !errors.As(err, &up) {
		t.Errorf("same: %v", err)
	}
	if _, err = InstallFrom(dir, bpFS("1.0.0", "x"), "mine", o("1.0.0")); err == nil || !strings.Contains(err.Error(), "older") {
		t.Errorf("older: %v", err)
	}

	// Edited: never touched; the new version goes to .new.
	if err = os.WriteFile(filepath.Join(dir, "blueprints/mine/README.md"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = InstallFrom(dir, bpFS("1.2.0", "three"), "mine", o("1.2.0"))
	if err != nil || res.InPlace || !strings.HasSuffix(res.Path, "mine.new") || read(t, dir, "blueprints/mine/README.md") != "mine" || read(t, dir, "blueprints/mine.new/README.md") != "three" {
		t.Fatalf("%+v %v", res, err)
	}
	if _, err = InstallFrom(dir, bpFS("1.3.0", "four"), "mine", o("1.3.0")); err == nil || !strings.Contains(err.Error(), "mine.new") {
		t.Errorf("second .new: %v", err)
	}

	// Force installs an older version over an untouched copy.
	dir2 := filepath.Join(t.TempDir(), "templates")
	for _, v := range []string{"1.1.0", "1.0.0"} {
		oo := o(v)
		oo.Force = true
		if _, err = InstallFrom(dir2, bpFS(v, v), "mine", oo); err != nil {
			t.Fatal(err)
		}
	}
	if read(t, dir2, "blueprints/mine/README.md") != "1.0.0" {
		t.Error("force")
	}

	// The record is listed by Installed.
	items := InstalledItems(dir2)
	if len(items) != 1 || items[0].ID != "mine" || items[0].Source != "acme" || items[0].Version != "1.0.0" || items[0].Kind != KindBlueprint || items[0].Edited {
		t.Errorf("%+v", items)
	}

	// A bad id or kind is refused before anything is written.
	for _, c := range []struct{ id, kind string }{{"../x", KindBlueprint}, {"", KindBlueprint}, {"ok", "plugin"}} {
		if _, err = InstallFrom(filepath.Join(t.TempDir(), "t"), bpFS("1.0.0", "x"), c.id, Origin{Kind: c.kind, Version: "1.0.0"}); err == nil {
			t.Errorf("%+v accepted", c)
		}
	}
}

func TestInstallFromPage(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "templates")
	page := func(v string) fstest.MapFS {
		return fstest.MapFS{"template.yml": {Data: []byte("id: how-to\nname: How\nversion: " + v + "\n")}}
	}
	o := func(v string) Origin { return Origin{Kind: KindPage, Source: "acme", Version: v} }
	res, err := InstallFrom(dir, page("1.0.0"), "how-to", o("1.0.0"))
	if err != nil || res.Path != filepath.Join(dir, "pages", "how-to.yml") {
		t.Fatalf("%+v %v", res, err)
	}
	if res, err = InstallFrom(dir, page("1.1.0"), "how-to", o("1.1.0")); err != nil || !res.InPlace || !strings.Contains(read(t, dir, "pages/how-to.yml"), "1.1.0") {
		t.Fatalf("%+v %v", res, err)
	}
	if err = os.WriteFile(filepath.Join(dir, "pages/how-to.yml"), []byte("mine"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = InstallFrom(dir, page("1.2.0"), "how-to", o("1.2.0"))
	if err != nil || res.InPlace || !strings.HasSuffix(res.Path, "how-to.yml.new") || read(t, dir, "pages/how-to.yml") != "mine" {
		t.Fatalf("%+v %v", res, err)
	}
	items := InstalledItems(dir)
	if len(items) != 1 || items[0].Kind != KindPage || !items[0].Edited || !items[0].HasNew {
		t.Errorf("%+v", items)
	}
}

// Update (the built-in one) keeps working through the same code and leaves no source in the record.
func TestUpdateStillBuiltin(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "templates")
	if err := Install(dir, builtinsFS("1.0.0")); err != nil {
		t.Fatal(err)
	}
	if _, err := Update(dir, builtinsFS("1.1.0"), "techdocs"); err != nil {
		t.Fatal(err)
	}
	if rec := read(t, dir, "blueprints/.zen-templates.yml"); strings.Contains(rec, "sources:") {
		t.Errorf("record:\n%s", rec)
	}
}
