package app

// File › Build Website… (⇧⌘B) and Settings › Website: the parts of the dialog
// that need the GUI (the output folder panel, the browser, Finder). The build
// itself is the session's.

import (
	"errors"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/zenmark-org/zenmd/kit/desktop"
)

// revealPath shows a folder in Finder; tests replace it.
var revealPath = func(p string) error { return desktop.Reveal(p) }

// PickBuildFolder shows the folder panel (New Folder allowed) and returns the
// chosen folder, "" on cancel. It does not open the folder; the build still
// checks it like any other output.
func (z *Zen) PickBuildFolder() (r0 string, err error) {
	defer z.logCall("PickBuildFolder", &err)
	if err := requireFeature("export"); err != nil {
		return "", err
	}
	if d, ok := z.dialogs.(*desktop.DialogSet); ok && d.Ready() {
		return d.PickFolderTitled("Choose Output Folder")
	}
	if z.dialogs == nil {
		return "", errors.New("no dialogs available")
	}
	return z.dialogs.PickFolder()
}

// OpenBuiltSite opens the index.html of the last build of the open folder in
// the default browser. It opens nothing else.
func (z *Zen) OpenBuiltSite(out string) (err error) {
	defer z.logCall("OpenBuiltSite", &err)
	if err := requireFeature("export"); err != nil {
		return err
	}
	index, err := z.s.BuiltSite(out)
	if err != nil {
		return err
	}
	if z.open == nil {
		return errors.New("cannot open the browser")
	}
	return z.open(fileURL(index))
}

// RevealBuiltSite shows the output folder of the last build in Finder.
func (z *Zen) RevealBuiltSite(out string) (err error) {
	defer z.logCall("RevealBuiltSite", &err)
	if err := requireFeature("export"); err != nil {
		return err
	}
	if _, err := z.s.BuiltSite(out); err != nil {
		return err
	}
	return revealPath(out)
}

func fileURL(p string) string { return (&url.URL{Scheme: "file", Path: filepath.ToSlash(p)}).String() }

// Settings › Export › Website › Theme (engine/export-theme).

// Themes lists the site themes: the built-ins, then the folder's own with their status.
func (z *Zen) Themes() (r0 []ThemeInfo, err error) {
	if err := requireFeature("export"); err != nil {
		return nil, err
	}
	return z.s.Themes(), nil
}

// ThemeTrust records the user's decision about a folder theme (allowing asks first).
func (z *Zen) ThemeTrust(id string, allow bool) (err error) {
	defer z.logCall("ThemeTrust", &err)
	if err := requireFeature("export"); err != nil {
		return err
	}
	return z.s.ThemeTrust(id, allow)
}

// themeFileKinds are the files each picker of the Theme part offers.
var themeFileKinds = map[string]struct {
	title string
	exts  []string
}{
	"logo":    {"Choose Logo", []string{".svg", ".png", ".jpg", ".jpeg", ".webp", ".avif", ".gif"}},
	"favicon": {"Choose Favicon", []string{".png", ".svg", ".ico"}},
	"css":     {"Choose Stylesheet", []string{".css"}},
}

// fileDialogs is implemented by dialogs that can pick a file (the native ones).
type fileDialogs interface {
	PickFileIn(title, dir string, exts []string) (string, error)
}

// PickThemeFile shows the file panel in the open folder for a logo, favicon or stylesheet ("logo", "favicon" or
// "css") and returns the file relative to the folder, "" on cancel. A file outside the folder, or of another
// kind, is refused.
func (z *Zen) PickThemeFile(kind string) (r0 string, err error) {
	defer z.logCall("PickThemeFile", &err)
	if err := requireFeature("export"); err != nil {
		return "", err
	}
	k, ok := themeFileKinds[kind]
	if !ok {
		return "", errors.New("unknown kind of file")
	}
	root := ""
	if w := z.s.Workspace(); w != nil {
		root = w.Root
	}
	if root == "" {
		return "", errors.New("no folder is open")
	}
	var fd fileDialogs
	if d, ok := z.dialogs.(*desktop.DialogSet); ok && d.Ready() {
		fd = d
	} else if d, ok := z.dialogs.(fileDialogs); ok {
		fd = d
	}
	if fd == nil {
		return "", errors.New("no dialogs available")
	}
	picked, err := fd.PickFileIn(k.title, root, k.exts)
	if err != nil || picked == "" {
		return "", err
	}
	return themeRel(root, picked, k.exts)
}

// themeRel is picked relative to root (both symlink-resolved), refused when outside it or not of exts.
func themeRel(root, picked string, exts []string) (string, error) {
	realRoot, err1 := filepath.EvalSymlinks(root)
	real, err2 := filepath.EvalSymlinks(picked)
	if err1 != nil || err2 != nil {
		return "", errors.New("that file cannot be read")
	}
	rel, err := filepath.Rel(realRoot, real)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", errors.New("choose a file inside the folder; the website can only use the folder's own files")
	}
	ext := strings.ToLower(filepath.Ext(rel))
	for _, e := range exts {
		if ext == e {
			return filepath.ToSlash(rel), nil
		}
	}
	return "", errors.New("that is not a file of this kind")
}

// PreviewTheme builds the open folder with the form's options into a temporary folder and opens its home page in
// the browser. It never writes into the export folder.
func (z *Zen) PreviewTheme(o BuildOptions) (err error) {
	defer z.logCall("PreviewTheme", &err)
	if err := requireFeature("export"); err != nil {
		return err
	}
	index, err := z.s.PreviewTheme(o)
	if err != nil {
		return err
	}
	if z.open == nil {
		return errors.New("cannot open the browser")
	}
	return z.open(fileURL(index))
}
