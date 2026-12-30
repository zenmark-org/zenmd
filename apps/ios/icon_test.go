package ios

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestZenmarkIcon: the iOS app uses the Mac app's icon (build/appicon.icon, made in Icon
// Composer). The copy in its App folder, which Xcode builds as AppIcon, must not drift from it.
func TestZenmarkIcon(t *testing.T) {
	src := filepath.Join("..", "..", "build", "appicon.icon")
	dst := filepath.Join("zenmark", "App", "AppIcon.icon")
	files := func(root string) map[string][]byte {
		got := map[string][]byte{}
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || d.Name() == ".DS_Store" {
				return err
			}
			b, err := os.ReadFile(p)
			rel, _ := filepath.Rel(root, p)
			got[rel] = b
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	want, have := files(src), files(dst)
	if len(want) == 0 || len(want) != len(have) {
		t.Fatalf("%s has %d files, %s has %d: copy it again (cp -R build/appicon.icon apps/ios/zenmark/App/AppIcon.icon)", src, len(want), dst, len(have))
	}
	for name, b := range want {
		if !bytes.Equal(b, have[name]) {
			t.Errorf("%s differs from %s: copy it again", filepath.Join(dst, name), filepath.Join(src, name))
		}
	}
	project, err := os.ReadFile(filepath.Join("Zenmark.xcodeproj", "project.pbxproj"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(project), "ASSETCATALOG_COMPILER_APPICON_NAME = AppIcon;"); n != 2 {
		t.Errorf("Zenmark's Debug and Release settings should name AppIcon; found %d", n)
	}
}
