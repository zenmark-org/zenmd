package bom

import (
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/zenmark-org/zenmd/engine/parts"
	"github.com/zenmark-org/zenmd/engine/plugins"
)

// maxImages caps the listing of the pictures folder.
const maxImages = 20000

// pictureExts are the extensions of a part's picture, the preferred one first.
var pictureExts = []string{".png", ".jpg", ".jpeg", ".webp", ".svg"}

var pageExts = []string{".md", ".markdown"}

// absent reports that the folder has nothing at rel, not even a link.
func absent(workspace, rel string) bool {
	if workspace == "" {
		return false
	}
	_, err := os.Lstat(filepath.Join(workspace, filepath.FromSlash(rel)))
	return errors.Is(err, fs.ErrNotExist)
}

// finder looks up the pictures and pages of the parts of one file. It gives
// only files and folders that are really inside the open folder.
type finder struct {
	root, partsFile, pages string
	images                 map[string]string // lower-case name without extension -> folder-relative file
}

func newFinder(ctx plugins.Context, attrs map[string]string, partsFile string) *finder {
	f := &finder{partsFile: partsFile, images: map[string]string{}}
	if ctx.Workspace == "" {
		return f
	}
	root, err := filepath.EvalSymlinks(ctx.Workspace)
	if err != nil {
		return f
	}
	f.root = root
	dir := func(key, def string) (string, bool) {
		v, _ := setting(ctx, attrs, key, def)
		rel, err := plugins.ResolvePath("", v)
		return rel, err == nil
	}
	if rel, ok := dir("pages", defaultPages); ok {
		f.pages = rel
	}
	if rel, ok := dir("images", defaultImages); ok {
		f.list(rel)
	}
	return f
}

// real is the file or folder at rel with its links followed, false when there
// is none or it is outside the folder.
func (f *finder) real(rel string) (string, fs.FileInfo, bool) {
	if f.root == "" {
		return "", nil, false
	}
	p, err := filepath.EvalSymlinks(filepath.Join(f.root, filepath.FromSlash(rel)))
	if err != nil || (p != f.root && !strings.HasPrefix(p, f.root+string(filepath.Separator))) {
		return "", nil, false
	}
	info, err := os.Stat(p)
	return p, info, err == nil
}

// file reports whether rel is a regular file of the folder with one of the
// extensions, as is what it links to.
func (f *finder) file(rel string, exts []string) bool {
	p, info, ok := f.real(rel)
	return ok && info.Mode().IsRegular() && hasExt(rel, exts...) && hasExt(p, exts...)
}

// list indexes the pictures of the folder dir by name.
func (f *finder) list(dir string) {
	p, info, ok := f.real(dir)
	if !ok || !info.IsDir() {
		return
	}
	d, err := os.Open(p)
	if err != nil {
		return
	}
	defer d.Close()
	entries, _ := d.ReadDir(maxImages)
	rank := func(name string) int { return slices.Index(pictureExts, strings.ToLower(path.Ext(name))) }
	for _, e := range entries {
		name := e.Name()
		if rank(name) < 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSuffix(name, path.Ext(name)))
		old, found := f.images[key]
		if found && (rank(path.Base(old)) < rank(name) || rank(path.Base(old)) == rank(name) && path.Base(old) < name) {
			continue
		}
		if rel := path.Join(dir, name); f.file(rel, pictureExts) {
			f.images[key] = rel
		}
	}
}

// named resolves a path the parts file wrote, from its folder.
func (f *finder) named(p string, exts []string) (string, bool) {
	rel, err := plugins.ResolvePath(f.partsFile, p)
	return rel, err == nil && f.file(rel, exts)
}

// picture is the part's picture: its image, else the one named by its id.
// broken says the image it names cannot be used.
func (f *finder) picture(p parts.Part) (rel string, broken bool) {
	if p.Image != "" {
		if rel, ok := f.named(p.Image, pictureExts); ok {
			return rel, false
		}
		broken = true
	}
	return f.images[strings.ToLower(p.ID)], broken
}

// page is the part's page: its page, else <pages>/<id>.md when that is there.
// broken says the page it names is not.
func (f *finder) page(p parts.Part) (rel string, broken bool) {
	if p.Page != "" {
		if rel, ok := f.named(p.Page, pageExts); ok {
			return rel, false
		}
		return "", true
	}
	if f.pages != "" && parts.ValidID(p.ID) {
		if rel := path.Join(f.pages, p.ID+".md"); f.file(rel, pageExts) {
			return rel, false
		}
	}
	return "", false
}

func escapePath(p string) string {
	segs := strings.Split(p, "/")
	for i, s := range segs {
		if s != ".." {
			segs[i] = strings.ReplaceAll(url.PathEscape(s), "&", "%26")
		}
	}
	return strings.Join(segs, "/")
}

// relative is the workspace path to as a link destination on the page from.
func relative(from, to string) string {
	var dir []string
	if d := path.Dir(from); d != "." && d != "/" {
		dir = strings.Split(d, "/")
	}
	t := strings.Split(to, "/")
	n := 0
	for n < len(dir) && n < len(t)-1 && dir[n] == t[n] {
		n++
	}
	return strings.Repeat("../", len(dir)-n) + escapePath(strings.Join(t[n:], "/"))
}

var anchorRE = regexp.MustCompile(`<a\b[^>]*>`)
