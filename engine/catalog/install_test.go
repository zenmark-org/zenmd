package catalog

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/sitetemplates"
)

func bp(env Env, id string) string {
	return filepath.Join(sitetemplates.BlueprintsDir(env.TemplatesDir), id)
}
func pg(env Env, id string) string {
	return filepath.Join(sitetemplates.PagesDir(env.TemplatesDir), id+".yml")
}

func TestInstallChecksFirst(t *testing.T) {
	good := tarGz(t, blueprintPack("techdocs", "2.4.0", "")...)
	want := entryOf(good, "techdocs", "blueprint", "2.4.0")
	badManifest := tarGz(t, blueprintPack("techdocs", "2.4.0", "bogus: 1\n")...)
	huge := want
	huge.Size = MaxPacked + 1

	for name, c := range map[string]struct {
		data []byte
		want Pack
	}{
		"size does not match":       {good, withSize(want, want.Size+1)},
		"size over the limit":       {good, huge},
		"sha256 does not match":     {good, withSHA(want, strings.Repeat("0", 64))},
		"sha256 is not there":       {good, withSHA(want, "")},
		"manifest is not valid":     {badManifest, entryOf(badManifest, "techdocs", "blueprint", "2.4.0")},
		"archive is not an archive": {[]byte("nope"), entryOf([]byte("nope"), "techdocs", "blueprint", "2.4.0")},
	} {
		t.Run(name, func(t *testing.T) {
			env := testEnv(t)
			w := c.want
			if _, err := InstallArchive(env, c.data, &w, "test"); err == nil {
				t.Fatal("installed")
			}
			if !empty(env.TemplatesDir) {
				t.Errorf("something was written under %s", env.TemplatesDir)
			}
			if !empty(env.TempDir) {
				t.Error("scratch folder left behind")
			}
		})
	}

	env := testEnv(t)
	res, err := InstallArchive(env, good, &want, "test")
	if err != nil || res.Status != StatusInstalled || res.Version != "2.4.0" {
		t.Fatalf("%+v %v", res, err)
	}
	if readFile(t, filepath.Join(bp(env, "techdocs"), "README.md")) != "# techdocs 2.4.0\n" {
		t.Error("files not installed")
	}
	if !empty(env.TempDir) {
		t.Error("scratch folder left behind")
	}
	rec := readFile(t, filepath.Join(sitetemplates.BlueprintsDir(env.TemplatesDir), sitetemplates.RecordFile))
	if !strings.Contains(rec, "techdocs: 2.4.0") || !strings.Contains(rec, "test") {
		t.Errorf("record:\n%s", rec)
	}
}

func withSize(p Pack, n int64) Pack { p.Size = n; return p }
func withSHA(p Pack, s string) Pack { p.SHA256 = s; return p }

// archives writes the packs as <id>-<version>.tar.gz files in one folder.
func archives(t *testing.T, dir string, packs map[string][]tf) {
	t.Helper()
	for name, es := range packs {
		writeFile(t, filepath.Join(dir, name), tarGz(t, es...))
	}
}

func TestBlueprintBringsTemplates(t *testing.T) {
	env := testEnv(t)
	src := t.TempDir()
	archives(t, src, map[string][]tf{
		"techdocs-2.4.0.tar.gz": blueprintPack("techdocs", "2.4.0", "templates: [how-to, overview]\n"),
		"how-to-1.2.0.tar.gz":   pagePack("how-to", "1.2.0"),
		"how-to-1.3.0.tar.gz":   pagePack("how-to", "1.3.0"),
		"overview-1.0.0.tar.gz": pagePack("overview", "1.0.0"),
	})
	res, err := InstallLocal(env, filepath.Join(src, "techdocs-2.4.0.tar.gz"), InstallOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res) != 3 {
		t.Fatalf("results: %+v", res)
	}
	if !exists(bp(env, "techdocs")) || !strings.Contains(readFile(t, pg(env, "how-to")), "version: 1.3.0") || !exists(pg(env, "overview")) {
		t.Error("the blueprint and its page templates must all be installed (the newest how-to wins)")
	}

	// A template that is not beside it is skipped with a note; the blueprint still installs.
	env = testEnv(t)
	src = t.TempDir()
	archives(t, src, map[string][]tf{"techdocs-2.4.0.tar.gz": blueprintPack("techdocs", "2.4.0", "templates: [how-to]\n")})
	res, err = InstallLocal(env, filepath.Join(src, "techdocs-2.4.0.tar.gz"), InstallOptions{})
	if err != nil || len(res) != 1 || !strings.Contains(strings.Join(notes(res), "\n"), "how-to") {
		t.Fatalf("%+v %v", res, err)
	}

	// A page template that fails its checks stops everything before anything is written.
	env = testEnv(t)
	src = t.TempDir()
	archives(t, src, map[string][]tf{
		"techdocs-2.4.0.tar.gz": blueprintPack("techdocs", "2.4.0", "templates: [how-to]\n"),
		"how-to-1.2.0.tar.gz":   {file("how-to/template.yml", "id: how-to\n"), file("how-to/x.js", "x")},
	})
	if _, err = InstallLocal(env, filepath.Join(src, "techdocs-2.4.0.tar.gz"), InstallOptions{}); err == nil {
		t.Fatal("installed")
	}
	if !empty(env.TemplatesDir) {
		t.Error("something was written")
	}

	// A folder source finds the page templates in the folders beside it, or in ../pages.
	env = testEnv(t)
	repo := t.TempDir()
	writeFile(t, filepath.Join(repo, "blueprints/techdocs/blueprint.yml"), []byte(blueprintYML("techdocs", "2.4.0", "templates: [how-to]\n")))
	writeFile(t, filepath.Join(repo, "pages/how-to/template.yml"), []byte(pageYML("how-to", "1.2.0")))
	if _, err = InstallLocal(env, filepath.Join(repo, "blueprints/techdocs"), InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	if !exists(pg(env, "how-to")) {
		t.Error("page template from ../pages not installed")
	}
}

func notes(rs []Result) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Note)
	}
	return out
}

func TestUpdateEditedAndUntouched(t *testing.T) {
	env := testEnv(t)
	src := t.TempDir()
	install := func(version string, force bool) (Result, error) {
		p := filepath.Join(src, "techdocs-"+version+".tar.gz")
		writeFile(t, p, tarGz(t, blueprintPack("techdocs", version, "")...))
		res, err := InstallLocal(env, p, InstallOptions{Force: force})
		if len(res) > 0 {
			return res[0], err
		}
		return Result{}, err
	}
	if _, err := install("1.0.0", false); err != nil {
		t.Fatal(err)
	}

	// Untouched: replaced in place.
	res, err := install("1.1.0", false)
	if err != nil || res.Status != StatusUpdated || res.Path != bp(env, "techdocs") {
		t.Fatalf("%+v %v", res, err)
	}
	if !strings.Contains(readFile(t, filepath.Join(bp(env, "techdocs"), "blueprint.yml")), "1.1.0") || exists(bp(env, "techdocs")+".new") {
		t.Error("not replaced in place")
	}

	// Same or lower version: refused; with Force it is installed.
	var up sitetemplates.UpToDateError
	if _, err = install("1.1.0", false); !errors.As(err, &up) {
		t.Errorf("same version: %v", err)
	}
	if _, err = install("1.0.0", false); err == nil || !strings.Contains(err.Error(), "older") {
		t.Errorf("lower version: %v", err)
	}

	// Edited: never touched, the new version goes beside it.
	edited := filepath.Join(bp(env, "techdocs"), "README.md")
	writeFile(t, edited, []byte("my own words\n"))
	res, err = install("1.2.0", false)
	if err != nil || res.Status != StatusNewCopy || res.Path != bp(env, "techdocs")+".new" {
		t.Fatalf("%+v %v", res, err)
	}
	if readFile(t, edited) != "my own words\n" {
		t.Error("the edited copy was touched")
	}
	if !strings.Contains(readFile(t, filepath.Join(bp(env, "techdocs")+".new", "blueprint.yml")), "1.2.0") {
		t.Error("the new version is not in .new")
	}
	// A second update with .new still there does not overwrite it.
	if _, err = install("1.3.0", false); err == nil || !strings.Contains(err.Error(), "techdocs.new") {
		t.Errorf("second update: %v", err)
	}

	// Forced older version replaces an untouched copy only.
	env2 := testEnv(t)
	p := filepath.Join(src, "techdocs-1.1.0.tar.gz")
	if _, err = InstallLocal(env2, p, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err = InstallLocal(env2, filepath.Join(src, "techdocs-1.0.0.tar.gz"), InstallOptions{Force: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readFile(t, filepath.Join(bp(env2, "techdocs"), "blueprint.yml")), "1.0.0") {
		t.Error("force did not install the older version")
	}

	// Deleted: an explicit install brings it back.
	if err = os.RemoveAll(bp(env2, "techdocs")); err != nil {
		t.Fatal(err)
	}
	if res, err = func() (Result, error) {
		rs, err := InstallLocal(env2, filepath.Join(src, "techdocs-1.1.0.tar.gz"), InstallOptions{})
		return rs[0], err
	}(); err != nil || res.Status != StatusInstalled || !exists(bp(env2, "techdocs")) {
		t.Errorf("%+v %v", res, err)
	}

	// A folder of the same name that the user made is theirs: the new one goes to .new.
	env3 := testEnv(t)
	writeFile(t, filepath.Join(bp(env3, "techdocs"), "blueprint.yml"), []byte(blueprintYML("techdocs", "0.1.0", "")))
	rs, err := InstallLocal(env3, filepath.Join(src, "techdocs-1.1.0.tar.gz"), InstallOptions{})
	if err != nil || rs[0].Status != StatusNewCopy || !strings.Contains(readFile(t, filepath.Join(bp(env3, "techdocs"), "blueprint.yml")), "0.1.0") {
		t.Errorf("%+v %v", rs, err)
	}
}

func TestPageUpdateEditedAndUntouched(t *testing.T) {
	env := testEnv(t)
	src := t.TempDir()
	install := func(version string) (Result, error) {
		p := filepath.Join(src, "how-to-"+version+".tar.gz")
		writeFile(t, p, tarGz(t, pagePack("how-to", version)...))
		rs, err := InstallLocal(env, p, InstallOptions{})
		if len(rs) > 0 {
			return rs[0], err
		}
		return Result{}, err
	}
	if res, err := install("1.0.0"); err != nil || res.Status != StatusInstalled {
		t.Fatalf("%+v %v", res, err)
	}
	if res, err := install("1.1.0"); err != nil || res.Status != StatusUpdated || !strings.Contains(readFile(t, pg(env, "how-to")), "1.1.0") {
		t.Fatalf("%+v %v", res, err)
	}
	writeFile(t, pg(env, "how-to"), []byte("id: how-to\nname: Mine\nversion: 1.1.0\n"))
	res, err := install("1.2.0")
	if err != nil || res.Status != StatusNewCopy || res.Path != pg(env, "how-to")+".new" {
		t.Fatalf("%+v %v", res, err)
	}
	if !strings.Contains(readFile(t, pg(env, "how-to")), "Mine") {
		t.Error("edited page template touched")
	}
}

func TestInstallFolder(t *testing.T) {
	env := testEnv(t)
	src := filepath.Join(t.TempDir(), "mine")
	writeFile(t, filepath.Join(src, "blueprint.yml"), []byte(blueprintYML("mine", "1.0.0", "")))
	writeFile(t, filepath.Join(src, "sub/page.md"), []byte("# x\n"))
	writeFile(t, filepath.Join(src, ".DS_Store"), []byte("junk"))
	rs, err := InstallLocal(env, src, InstallOptions{})
	if err != nil || len(rs) != 1 {
		t.Fatalf("%+v %v", rs, err)
	}
	if !exists(filepath.Join(bp(env, "mine"), "sub/page.md")) || exists(filepath.Join(bp(env, "mine"), ".DS_Store")) {
		t.Error("files")
	}

	// The same rules as an archive: a link, a script and a big file refuse the folder.
	for name, mk := range map[string]func(dir string){
		"symlink": func(dir string) { _ = os.Symlink("/etc/passwd", filepath.Join(dir, "l.md")) },
		"script":  func(dir string) { writeFile(t, filepath.Join(dir, "x.sh"), []byte("x")) },
		"big":     func(dir string) { writeFile(t, filepath.Join(dir, "big.md"), make([]byte, MaxFile+1)) },
		"fifo":    func(dir string) { mkfifo(t, filepath.Join(dir, "f.md")) },
	} {
		t.Run(name, func(t *testing.T) {
			env := testEnv(t)
			dir := filepath.Join(t.TempDir(), "bad")
			writeFile(t, filepath.Join(dir, "blueprint.yml"), []byte(blueprintYML("bad", "1.0.0", "")))
			mk(dir)
			if _, err := InstallLocal(env, dir, InstallOptions{}); err == nil {
				t.Fatal("installed")
			}
			if !empty(env.TemplatesDir) || !empty(env.TempDir) {
				t.Error("something was left behind")
			}
		})
	}
}

func TestInstalled(t *testing.T) {
	env := testEnv(t)
	src := t.TempDir()
	archives(t, src, map[string][]tf{"techdocs-1.0.0.tar.gz": blueprintPack("techdocs", "1.0.0", ""), "how-to-1.0.0.tar.gz": pagePack("how-to", "1.0.0")})
	for _, n := range []string{"techdocs-1.0.0.tar.gz", "how-to-1.0.0.tar.gz"} {
		if _, err := InstallLocal(env, filepath.Join(src, n), InstallOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, pg(env, "how-to"), []byte("id: how-to\nname: Mine\nversion: 1.0.0\n"))
	items, err := Installed(env)
	if err != nil || len(items) != 2 {
		t.Fatalf("%+v %v", items, err)
	}
	by := map[string]Item{}
	for _, it := range items {
		by[it.ID] = it
	}
	if it := by["techdocs"]; it.Kind != "blueprint" || it.Installed != "1.0.0" || it.Source != "local" || it.State != StateUpToDate {
		t.Errorf("%+v", it)
	}
	if it := by["how-to"]; it.Kind != "page" || it.State != StateEdited {
		t.Errorf("%+v", it)
	}
}
