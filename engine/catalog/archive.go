package catalog

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/zenmark-org/zenmd/engine/sitetemplates"
	"gopkg.in/yaml.v3"
)

// allowedExt are the only file types a pack may hold. A pack is data, never
// code: anything else refuses the whole pack.
var allowedExt = map[string]bool{
	".yml": true, ".yaml": true, ".md": true, ".txt": true,
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true, ".svg": true,
}

const maxPageFile = 256 * 1024 // as sitetemplates reads a page template

// Prepared is a pack that passed every check and sits in a scratch folder,
// ready to install. Close removes the scratch folder.
type Prepared struct {
	ID, Kind, Version, Name, Description string
	Files                                []string // slash paths inside the pack, sorted
	Requires                             Requires // what the manifest names (zen is not in a manifest)
	Needs                                []*Prepared
	Notes                                []string

	scratch string
	fsys    fs.FS
	src     string // the local path it came from, "" for a download
}

// Close removes the scratch folder of the pack and of its page templates.
func (p *Prepared) Close() {
	if p == nil {
		return
	}
	for _, n := range p.Needs {
		n.Close()
	}
	if p.scratch != "" {
		_ = os.RemoveAll(p.scratch)
		p.scratch = ""
	}
}

// limits enforces the rules that hold for an archive and a folder alike.
type limits struct {
	entries int
	total   int64
	files   map[string]string // folded path -> path as written
	dirs    map[string]bool
}

func newLimits() *limits { return &limits{files: map[string]string{}, dirs: map[string]bool{}} }

func fold(p string) string { return strings.ToLower(p) }

func (l *limits) entry() error {
	l.entries++
	if l.entries > MaxEntries {
		return fmt.Errorf("the pack has more than %d entries", MaxEntries)
	}
	return nil
}

// file records a file of size n at rel (a clean slash path).
func (l *limits) file(rel string, n int64) error {
	if n > MaxFile {
		return fmt.Errorf("%s is larger than 1 MB", rel)
	}
	if l.total += n; l.total > MaxUnpacked {
		return errors.New("the unpacked pack is larger than 5 MB")
	}
	k := fold(rel)
	if prev, dup := l.files[k]; dup {
		if prev == rel {
			return fmt.Errorf("%s is listed twice", rel)
		}
		return fmt.Errorf("%s and %s differ only in case", prev, rel)
	}
	if l.dirs[k] {
		return fmt.Errorf("%s is both a file and a folder", rel)
	}
	for d := path.Dir(rel); d != "." && d != "/"; d = path.Dir(d) {
		if _, isFile := l.files[fold(d)]; isFile {
			return fmt.Errorf("%s is both a file and a folder", d)
		}
		l.dirs[fold(d)] = true
	}
	l.files[k] = rel
	return nil
}

func (l *limits) dir(rel string) error {
	k := fold(rel)
	if _, isFile := l.files[k]; isFile {
		return fmt.Errorf("%s is both a file and a folder", rel)
	}
	l.dirs[k] = true
	return nil
}

// cleanName turns an entry name into a slash path with no ".." or absolute part.
func cleanName(name string) (string, error) {
	n := name
	for strings.HasPrefix(n, "./") {
		n = n[2:]
	}
	n = strings.TrimSuffix(n, "/")
	if n == "" || n == "." || strings.HasPrefix(n, "/") || strings.ContainsAny(n, "\\\x00") {
		return "", fmt.Errorf("unsafe path %q in the archive", name)
	}
	for _, part := range strings.Split(n, "/") {
		if part == "" || part == "." || part == ".." {
			return "", fmt.Errorf("unsafe path %q in the archive", name)
		}
	}
	return n, nil
}

func allowedFile(rel string) error {
	if !allowedExt[strings.ToLower(path.Ext(rel))] {
		return fmt.Errorf("%s: this file type is not allowed in a pack (only %s)", rel, allowedList())
	}
	return nil
}

func allowedList() string {
	var l []string
	for e := range allowedExt {
		l = append(l, e)
	}
	sort.Strings(l)
	return strings.Join(l, " ")
}

func isJunk(rel string) bool { return path.Base(rel) == ".DS_Store" }

// capReader fails once more than n bytes have been read.
type capReader struct {
	r io.Reader
	n int64
}

var errTooBig = errors.New("the unpacked archive is larger than 5 MB")

func (c *capReader) Read(p []byte) (int, error) {
	if c.n <= 0 {
		return 0, errTooBig
	}
	if int64(len(p)) > c.n {
		p = p[:c.n]
	}
	n, err := c.r.Read(p)
	c.n -= int64(n)
	return n, err
}

func scratchDir(env Env) (string, error) {
	return os.MkdirTemp(env.TempDir, "zen-catalog-")
}

// PrepareArchive checks a .tar.gz and unpacks it into a scratch folder. Nothing
// is written anywhere else, and nothing is left behind when a check fails.
// With want (an index entry) its size, SHA-256, id, kind and version must match.
func PrepareArchive(env Env, data []byte, want *Pack) (*Prepared, error) {
	if len(data) > MaxPacked {
		return nil, errors.New("the archive is larger than 5 MB")
	}
	if want != nil {
		sum := sha256.Sum256(data)
		switch {
		case want.Size > MaxPacked:
			return nil, errors.New("the catalog lists a size over 5 MB")
		case want.Size != int64(len(data)):
			return nil, fmt.Errorf("the archive is %d bytes but the catalog says %d", len(data), want.Size)
		case !sha256RE.MatchString(strings.ToLower(want.SHA256)):
			return nil, errors.New("the catalog has no SHA-256 for this archive")
		case !strings.EqualFold(want.SHA256, hex.EncodeToString(sum[:])):
			return nil, errors.New("the archive's SHA-256 does not match the catalog")
		}
	}
	scratch, err := scratchDir(env)
	if err != nil {
		return nil, err
	}
	top, err := unpack(data, scratch)
	if err != nil {
		os.RemoveAll(scratch)
		return nil, err
	}
	p, err := checkTree(scratch, top, top, want)
	if err != nil {
		os.RemoveAll(scratch)
		return nil, err
	}
	p.scratch = scratch
	return p, nil
}

// unpack writes the archive's files under dir and returns the one top-level
// folder's name. It applies every archive rule while it reads.
func unpack(data []byte, dir string) (string, error) {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return "", errors.New("this is not a .tar.gz archive")
	}
	defer gz.Close()
	// A tar of at most 500 entries and 5 MB of files fits in 6 MB; more is a bomb.
	stream := &capReader{r: gz, n: MaxUnpacked + 1<<20}
	tr := tar.NewReader(stream)
	lim := newLimits()
	top := ""
	files := 0
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			if errors.Is(err, errTooBig) {
				return "", errTooBig
			}
			return "", fmt.Errorf("the archive cannot be read: %v", err)
		}
		if h.Typeflag == tar.TypeXGlobalHeader {
			continue
		}
		if err := lim.entry(); err != nil {
			return "", err
		}
		rel, err := cleanName(h.Name)
		if err != nil {
			return "", err
		}
		switch h.Typeflag {
		case tar.TypeReg, tar.TypeDir:
		case tar.TypeSymlink, tar.TypeLink:
			return "", fmt.Errorf("%s is a link; links are not allowed in a pack", rel)
		default:
			return "", fmt.Errorf("%s is a special file; only plain files and folders are allowed in a pack", rel)
		}
		parts := strings.SplitN(rel, "/", 2)
		if len(parts) == 1 && h.Typeflag == tar.TypeReg {
			return "", fmt.Errorf("the archive must hold one folder, <id>/; %s is outside it", rel)
		}
		switch {
		case top == "":
			if !idRE.MatchString(parts[0]) {
				return "", fmt.Errorf("the archive's folder %q is not a template id (lower case letters, digits and -)", parts[0])
			}
			top = parts[0]
		case parts[0] != top:
			return "", fmt.Errorf("the archive must hold one folder, <id>/; it has %s and %s", top, parts[0])
		}
		if h.Typeflag == tar.TypeDir {
			if err := lim.dir(rel); err != nil {
				return "", err
			}
			if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(rel)), 0o755); err != nil {
				return "", err
			}
			continue
		}
		if isJunk(rel) {
			continue
		}
		if err := allowedFile(rel); err != nil {
			return "", err
		}
		if err := lim.file(rel, h.Size); err != nil {
			return "", err
		}
		target := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return "", err
		}
		f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return "", err
		}
		_, err = io.CopyN(f, tr, h.Size)
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			if errors.Is(err, errTooBig) {
				return "", errTooBig
			}
			return "", fmt.Errorf("%s cannot be read: %v", rel, err)
		}
		files++
	}
	// Whatever follows the end of the tar must not be a bomb either.
	if _, err := io.Copy(io.Discard, stream); err != nil {
		if errors.Is(err, errTooBig) {
			return "", errTooBig
		}
		return "", fmt.Errorf("the archive cannot be read: %v", err)
	}
	if files == 0 || top == "" {
		return "", errors.New("the archive is empty (no files)")
	}
	return top, nil
}

// PrepareFolder checks a folder with the rules of an archive and copies it
// into a scratch folder.
func PrepareFolder(env Env, dir string) (*Prepared, error) {
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", dir)
	}
	scratch, err := scratchDir(env)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*Prepared, error) { os.RemoveAll(scratch); return nil, err }
	root := filepath.Join(scratch, "pack")
	lim := newLimits()
	files := 0
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relOS, _ := filepath.Rel(dir, p)
		if relOS == "." {
			return os.MkdirAll(root, 0o755)
		}
		rel := filepath.ToSlash(relOS)
		if err := lim.entry(); err != nil {
			return err
		}
		switch {
		case d.IsDir():
			if err := lim.dir(rel); err != nil {
				return err
			}
			return os.MkdirAll(filepath.Join(root, relOS), 0o755)
		case d.Type()&fs.ModeSymlink != 0:
			return fmt.Errorf("%s is a link; links are not allowed in a pack", rel)
		case !d.Type().IsRegular():
			return fmt.Errorf("%s is a special file; only plain files and folders are allowed in a pack", rel)
		case isJunk(rel):
			return nil
		}
		if err := allowedFile(rel); err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if err := lim.file(rel, info.Size()); err != nil {
			return err
		}
		in, err := os.Open(p)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(filepath.Join(root, relOS), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return err
		}
		n, err := io.Copy(out, io.LimitReader(in, MaxFile+1))
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err == nil && n != info.Size() {
			err = fmt.Errorf("%s changed while it was read", rel)
		}
		files++
		return err
	})
	if err != nil {
		return fail(err)
	}
	if files == 0 {
		return fail(errors.New("the folder is empty (no files)"))
	}
	p, err := checkTree(scratch, "pack", "", nil)
	if err != nil {
		return fail(err)
	}
	p.scratch = scratch
	return p, nil
}

// pageDoc is what a pack needs from a page template's own file.
type pageDoc struct {
	ID          string `yaml:"id"`
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	Version     string `yaml:"version"`
}

// checkTree reads the manifest of the pack folder scratch/folder. folderID is
// the id the manifest must have ("" for a local folder, whose name is free).
func checkTree(scratch, folder, folderID string, want *Pack) (*Prepared, error) {
	root := filepath.Join(scratch, folder)
	fsys := os.DirFS(root)
	p := &Prepared{fsys: fsys}
	err := fs.WalkDir(fsys, ".", func(n string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			p.Files = append(p.Files, n)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(p.Files)
	hasBP, hasTP := fileIn(p.Files, sitetemplates.ManifestFile), fileIn(p.Files, sitetemplates.LegacyManifestFile)
	switch {
	case hasBP && hasTP:
		return nil, errors.New("the pack has both blueprint.yml and template.yml; a blueprint has blueprint.yml and a page template template.yml")
	case hasBP:
		data, err := fs.ReadFile(fsys, sitetemplates.ManifestFile)
		if err != nil {
			return nil, err
		}
		t, err := sitetemplates.ParseManifest(data)
		if err != nil {
			return nil, err
		}
		p.Kind, p.ID, p.Version, p.Name, p.Description = sitetemplates.KindBlueprint, t.ID, t.Version, t.Name, t.Description
		p.Requires = Requires{Layouts: t.Requires.Layouts, Plugins: t.Requires.Plugins, Templates: t.PageTemplates}
	case hasTP:
		if len(p.Files) != 1 {
			return nil, errors.New("a page template pack holds only template.yml")
		}
		data, err := fs.ReadFile(fsys, sitetemplates.LegacyManifestFile)
		if err != nil {
			return nil, err
		}
		if len(data) > maxPageFile {
			return nil, errors.New("template.yml is larger than 256 KB")
		}
		var d pageDoc
		if err := yaml.Unmarshal(data, &d); err != nil {
			return nil, fmt.Errorf("template.yml: %v", strings.TrimPrefix(err.Error(), "yaml: "))
		}
		switch {
		case !idRE.MatchString(d.ID):
			return nil, fmt.Errorf("template.yml: id %q must use lower case letters, digits and -", d.ID)
		case strings.TrimSpace(d.Name) == "":
			return nil, errors.New("template.yml: name is required")
		case !semverRE.MatchString(d.Version):
			return nil, fmt.Errorf("template.yml: version %q is not a version such as 1.0.0", d.Version)
		}
		p.Kind, p.ID, p.Version, p.Name, p.Description = sitetemplates.KindPage, d.ID, d.Version, strings.TrimSpace(d.Name), strings.TrimSpace(d.Description)
	default:
		return nil, errors.New("the pack has no blueprint.yml or template.yml")
	}
	if folderID != "" && p.ID != folderID {
		return nil, fmt.Errorf("the manifest's id %q is not the archive's folder %q", p.ID, folderID)
	}
	if want != nil {
		switch {
		case want.ID != p.ID:
			return nil, fmt.Errorf("the catalog lists %s but the archive holds %s", want.ID, p.ID)
		case want.Version != p.Version:
			return nil, fmt.Errorf("the catalog lists %s %s but the archive holds version %s", want.ID, want.Version, p.Version)
		case want.Kind != "" && want.Kind != p.Kind:
			return nil, fmt.Errorf("the catalog lists %s as a %s but the archive holds a %s", want.ID, want.Kind, p.Kind)
		}
	}
	return p, nil
}

func fileIn(files []string, name string) bool {
	for _, f := range files {
		if f == name {
			return true
		}
	}
	return false
}
