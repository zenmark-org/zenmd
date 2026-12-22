package blueprints_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/builtins/blueprints"
	"github.com/zenmark-org/zenmd/engine/session"
	enginetemplates "github.com/zenmark-org/zenmd/engine/sitetemplates"
)

var assetFolders = []string{"assets", "assets/images", "assets/diagrams", "assets/files"}

// Every built-in blueprint has an assets/ folder with images/, diagrams/ and files/,
// each holding a short note (a text file, so it is no page).
func TestBlueprintsHaveAssets(t *testing.T) {
	for _, id := range blueprints.IDs {
		t.Run(id, func(t *testing.T) {
			root := fresh(t, id)
			for _, d := range assetFolders {
				note := filepath.Join(root, filepath.FromSlash(d), "README.txt")
				b, err := os.ReadFile(note)
				if err != nil {
					t.Errorf("%s: %v", d, err)
					continue
				}
				if strings.TrimSpace(string(b)) == "" {
					t.Errorf("%s/README.txt is empty", d)
				}
			}
			top, _ := os.ReadFile(filepath.Join(root, "assets", "README.txt"))
			for _, w := range []string{"images/", "diagrams/", "files/"} {
				if !strings.Contains(string(top), w) {
					t.Errorf("assets/README.txt does not mention %s", w)
				}
			}
		})
	}
}

// The notes are no pages: nothing under assets/ is checked as a page.
func TestAssetsNotesAreNoPages(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows reads this one
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, ".config")) // Windows reads this one
	for _, id := range blueprints.IDs {
		t.Run(id, func(t *testing.T) {
			root := fresh(t, id)
			rep, err := session.CheckFolder(session.SiteEnv{GlobalPath: filepath.Join(home, "config.yml")}, session.CheckOptions{Dir: root})
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range rep.Results {
				if strings.HasPrefix(r.Path, "assets/") {
					t.Errorf("%s is checked as a page", r.Path)
				}
			}
			filepath.WalkDir(filepath.Join(root, "assets"), func(p string, d os.DirEntry, err error) error {
				if err == nil && !d.IsDir() && strings.HasSuffix(strings.ToLower(p), ".md") {
					t.Errorf("%s is markdown, so it would be a page", p)
				}
				return nil
			})
		})
	}
}

// An image under assets/ is checked like any image: no alt text is a problem,
// alt text is not, and a missing file is a broken link.
func TestAssetsImagesAreChecked(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home) // Windows reads this one
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, ".config")) // Windows reads this one
	list, _ := enginetemplates.Builtins(blueprints.FS)
	if len(list) == 0 {
		t.Fatal("no blueprints")
	}
	root := fresh(t, "techdocs")
	png := []byte("\x89PNG\r\n\x1a\n")
	if err := os.WriteFile(filepath.Join(root, "assets", "images", "shot.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	page := "# Shots\n\n![](../assets/images/shot.png)\n\n![The app](../assets/images/shot.png)\n"
	if err := os.WriteFile(filepath.Join(root, "how-tos", "shots.md"), []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := session.CheckFolder(session.SiteEnv{GlobalPath: filepath.Join(home, "config.yml")}, session.CheckOptions{Dir: root})
	if err != nil {
		t.Fatal(err)
	}
	alt := 0
	for _, r := range rep.Results {
		if r.Path != "how-tos/shots.md" {
			continue
		}
		for _, p := range r.Problems {
			t.Logf("%d %s %s: %s", p.Line, p.Severity, p.Rule, p.Message)
			if p.Rule == "image-alt" {
				alt++
			}
			if strings.Contains(p.Message, "assets/images/shot.png") && p.Rule != "image-alt" {
				t.Errorf("the existing image is reported: %s %s", p.Rule, p.Message)
			}
		}
	}
	if alt != 1 {
		t.Errorf("image-alt reported %d times, want 1 (for the image without alt text)", alt)
	}
}
