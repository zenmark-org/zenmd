package pageimport

import (
	"github.com/zenmark-org/zenmd/builtins"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFolders(t *testing.T) {
	root := cookbook(t)
	outside := t.TempDir()
	write(t, filepath.Join(outside, "index.md"), "# Outside\n")
	if err := os.Symlink(outside, filepath.Join(root, "recipes", "link")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "recipes/.hidden/index.md"), "# Hidden\n")
	got, err := Folders(Options{PageTemplates: builtins.PageTemplates(), Plugins: builtins.Plugins(), Root: root, Template: "recipe"})
	if err != nil {
		t.Fatal(err)
	}
	want := []Folder{{"recipes/mains", "Main dishes"}, {"recipes/soups", "Soups"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("folders = %v", got)
	}
	// no categories: the section itself
	bare := t.TempDir()
	write(t, filepath.Join(bare, ".zenmd.yml"), "templates:\n  \"recipes/**\": recipe\n")
	write(t, filepath.Join(bare, "recipes/index.md"), "# Recipes\n")
	got, _ = Folders(Options{PageTemplates: builtins.PageTemplates(), Plugins: builtins.Plugins(), Root: bare, Template: "recipe"})
	if !reflect.DeepEqual(got, []Folder{{"recipes", "Recipes"}}) {
		t.Errorf("bare = %v", got)
	}
	// no rule for the template: every folder with an index page
	got, _ = Folders(Options{PageTemplates: builtins.PageTemplates(), Plugins: builtins.Plugins(), Root: bare, Template: "how-to"})
	if !reflect.DeepEqual(got, []Folder{{"recipes", "Recipes"}}) {
		t.Errorf("no rule = %v", got)
	}
	got, _ = Folders(Options{PageTemplates: builtins.PageTemplates(), Plugins: builtins.Plugins(), Root: t.TempDir(), Template: "how-to"})
	if !reflect.DeepEqual(got, []Folder{{".", "Top of the folder"}}) {
		t.Errorf("empty = %v", got)
	}
}

func TestUnknownFolder(t *testing.T) {
	o := options(t)
	for in, want := range map[string]string{
		"Soups": "recipes/soups", "soups": "recipes/soups", "recipes/mains": "recipes/mains", "Main dishes": "recipes/mains",
		"Puddings": "", "../..": "", "/etc": "", "recipes": "", "recipes/drafts": "",
	} {
		d, err := Parse(o, "---\n_folder: \""+in+"\"\n---\n# X\n\nText.\n")
		if err != nil {
			t.Fatal(err)
		}
		if d.Folder != want {
			t.Errorf("%q: %q, want %q", in, d.Folder, want)
		}
	}
	// chosen by you
	o.Folder = "recipes/mains"
	if d, err := Parse(o, answer); err != nil || d.Folder != "recipes/mains" {
		t.Errorf("chosen: %q %v", d.Folder, err)
	}
	o.Folder = "recipes/nowhere"
	if _, err := Parse(o, answer); err == nil {
		t.Error("a folder off the list")
	}
}
