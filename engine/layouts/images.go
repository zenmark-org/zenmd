package layouts

// Pages find their picture by name (specs/engine/page-images): a page at
// <dir>/<name>.md takes assets/images/<dir>/<name>.<ext>, else the picture of
// its folder or of one above it.

import (
	"io"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/zenmark-org/zenmd/engine/config"
)

const (
	imageDir     = "assets/images"
	maxImageSize = 20 << 20
	// The caps on one listing: links inside the folder may form loops.
	maxImageDepth   = 16
	maxImageEntries = 20000
)

// imageExts are the extensions of a picture, the preferred one first.
var imageExts = []string{".jpeg", ".jpg", ".png", ".webp", ".avif", ".svg"}

// ImageSite is a Site that knows the pictures of the folder. Without it a page
// has only the picture its cover: names.
type ImageSite interface {
	Site
	PageImages() *Images
}

// ImageFor is the workspace-relative image file of the page at pagePath in the
// folder fsys (see FolderFS), false when it has none. It lists assets/images
// on every call; keep an Images to look up many pages.
func ImageFor(fsys fs.FS, pagePath string) (file string, ok bool) {
	return NewImages(fsys).For(pagePath)
}

// Images is the index of the pictures under assets/images of one folder. It is
// listed once, at the first lookup, and kept until Reset. It is safe for use
// by several goroutines.
type Images struct {
	fsys  fs.FS
	mu    sync.Mutex
	index map[string]imageFile // by lower-case path under assets/images, no extension
}

type imageFile struct {
	file string
	rank int // place of its extension in imageExts
}

// NewImages is the pictures of the folder fsys (see FolderFS).
func NewImages(fsys fs.FS) *Images { return &Images{fsys: fsys} }

// Reset drops the listing: a file under assets/images changed.
func (m *Images) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.index = nil
}

// For is the picture of the page: its own by path, else its folder's, else
// that of a folder above, up to but not including the root.
func (m *Images) For(pagePath string) (string, bool) {
	if f, ok := m.Own(pagePath); ok {
		return f, true
	}
	dir := path.Dir(pagePath)
	if isIndexPage(pagePath) {
		dir = path.Dir(dir) // its own folder's picture is its own
	}
	for ; dir != "." && dir != "/"; dir = path.Dir(dir) {
		if f, ok := m.lookup(dir); ok {
			return f, true
		}
	}
	return "", false
}

// Own is the picture of the page by its path, with no folder to fall back on.
// An index page's is its folder's; the home's is "cover".
func (m *Images) Own(pagePath string) (string, bool) {
	key := strings.TrimSuffix(pagePath, path.Ext(pagePath))
	if isIndexPage(pagePath) {
		if key = path.Dir(pagePath); key == "." {
			key = "cover"
		}
	}
	return m.lookup(key)
}

func isIndexPage(p string) bool {
	base := path.Base(p)
	return strings.EqualFold(strings.TrimSuffix(base, path.Ext(base)), "index")
}

func (m *Images) lookup(key string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.index == nil {
		m.index = map[string]imageFile{}
		if m.fsys != nil && m.isDir("assets") && m.isDir(imageDir) {
			left := maxImageEntries
			m.list(imageDir, 0, &left)
		}
	}
	f, ok := m.index[strings.ToLower(key)]
	return f.file, ok
}

// linkFS is a filesystem that can say what a symbolic link leads to; false
// when that is nothing it may serve.
type linkFS interface {
	follow(name string) (target string, info fs.FileInfo, ok bool)
}

// entry is what the directory entry at name is: itself, or the target of a
// link that stays in the folder.
func (m *Images) entry(name string, e fs.DirEntry) (target string, info fs.FileInfo, ok bool) {
	if e.Type()&fs.ModeSymlink != 0 {
		l, isLink := m.fsys.(linkFS)
		if !isLink {
			return "", nil, false
		}
		return l.follow(name)
	}
	info, err := e.Info()
	return name, info, err == nil
}

// isDir reports whether name is a directory of the folder.
func (m *Images) isDir(name string) bool {
	entries, err := fs.ReadDir(m.fsys, path.Dir(name))
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.Name() == path.Base(name) {
			_, info, ok := m.entry(name, e)
			return ok && info.IsDir()
		}
	}
	return false
}

func (m *Images) list(dir string, depth int, left *int) {
	entries, err := fs.ReadDir(m.fsys, dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if *left <= 0 {
			return
		}
		*left--
		name := dir + "/" + e.Name()
		target, info, ok := m.entry(name, e)
		switch {
		case !ok:
		case info.IsDir():
			if depth < maxImageDepth {
				m.list(name, depth+1, left)
			}
		case info.Mode().IsRegular() && info.Size() <= maxImageSize:
			// A link must lead to a picture too, as /_ws/ requires.
			rank := extRank(name)
			if rank < 0 || extRank(target) < 0 {
				continue
			}
			key := strings.ToLower(strings.TrimPrefix(name[:len(name)-len(path.Ext(name))], imageDir+"/"))
			if old, found := m.index[key]; !found || rank < old.rank || (rank == old.rank && name < old.file) {
				m.index[key] = imageFile{name, rank}
			}
		}
	}
}

func extRank(name string) int {
	ext := strings.ToLower(path.Ext(name))
	for i, x := range imageExts {
		if ext == x {
			return i
		}
	}
	return -1
}

// FolderFS is the folder at root as a filesystem for Images: it opens nothing
// that a symbolic link would take out of the folder.
func FolderFS(root string) fs.FS {
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	return folderFS{filepath.Clean(root)}
}

type folderFS struct{ root string }

// real is the path of name with its links resolved, false when it is outside
// the folder.
func (f folderFS) real(name string) (string, bool) {
	if !fs.ValidPath(name) {
		return "", false
	}
	p, err := filepath.EvalSymlinks(filepath.Join(f.root, filepath.FromSlash(name)))
	if err != nil {
		return "", false
	}
	rel, err := filepath.Rel(f.root, p)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return p, true
}

func (f folderFS) Open(name string) (fs.File, error) {
	p, ok := f.real(name)
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return os.Open(p)
}

func (f folderFS) follow(name string) (string, fs.FileInfo, bool) {
	p, ok := f.real(name)
	if !ok {
		return "", nil, false
	}
	info, err := os.Stat(p)
	if err != nil {
		return "", nil, false
	}
	return filepath.ToSlash(p), info, true
}

// ---- the picture a layout gets ---------------------------------------------

// maxFrontmatterRead caps what is read of a child page to find its cover:.
const maxFrontmatterRead = 64 << 10

// Image is the URL of the page's picture, "" for none: its cover:, else the
// picture by its path, else its folder's.
func (d *Data) Image() string { return d.picture(d.Path, d.frontmatter, (*Images).For) }

// OwnImage is Image without the folder's picture.
func (d *Data) OwnImage() string { return d.picture(d.Path, d.frontmatter, (*Images).Own) }

func (d *Data) picture(page string, meta map[string]any, find func(*Images, string) (string, bool)) string {
	if d.resolve == nil {
		return ""
	}
	if cover, ok := meta["cover"].(string); ok && cover != "" {
		// A child's relative cover is relative to the child, not to this page.
		if u, err := url.Parse(cover); page != d.Path && err == nil && u.Scheme == "" && !strings.HasPrefix(cover, "/") {
			cover = "/" + path.Join(path.Dir(page), cover)
		}
		if u, ok := d.resolve(cover); ok {
			return u
		}
	}
	if d.images == nil {
		return ""
	}
	file, ok := find(d.images, page)
	if !ok {
		return ""
	}
	parts := strings.Split(file, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	u, _ := d.resolve("/" + strings.Join(parts, "/"))
	return u
}

// childMeta is the frontmatter of the page at p, nil when it cannot be read.
func (d *Data) childMeta(p string) map[string]any {
	if d.images == nil || d.images.fsys == nil {
		return nil
	}
	f, err := d.images.fsys.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxFrontmatterRead))
	if err != nil {
		return nil
	}
	meta, _, _ := config.SplitFrontmatter(b)
	return meta
}
