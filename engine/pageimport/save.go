package pageimport

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/sitetemplates"
)

const originals = "assets/originals"

// writeData writes a new file's content; the tests make it fail.
var writeData = func(f *os.File, b []byte) error {
	_, err := f.Write(b)
	return err
}

func coverPath(name string) string { return "images/" + name + ".jpg" }

// slug is a file name from a title, as New Page makes it: "Bean soup" becomes "bean-soup".
func slug(s string) string {
	s = strings.TrimSpace(s)
	for _, ext := range []string{".md", ".markdown"} {
		if len(s) > len(ext) && strings.EqualFold(s[len(s)-len(ext):], ext) {
			s = s[:len(s)-len(ext)]
		}
	}
	var b strings.Builder
	dash, n := false, 0
	for _, r := range strings.ToLower(s) {
		if n >= 80 {
			break
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			b.WriteRune(r)
			dash, n = false, n+1
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash, n = true, n+1
		}
	}
	out := strings.TrimSuffix(b.String(), "-")
	switch out {
	case "":
		return "page"
	case "index", "readme": // a folder's home page
		return out + "-page"
	}
	return out
}

// exists reports whether p is there. A path that cannot be looked at (a file where a folder should be, a name that is too
// long) counts as free: writing it then fails with the reason, where trying -2, -3 and so on would never end.
func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// FreeName is name, or name-2, -3 and so on, so that neither the page nor its pictures replace a file of folder.
func FreeName(o Options, folder, name string) string {
	name = slug(name)
	if folder == "" {
		return name
	}
	dir := filepath.Join(o.Root, filepath.FromSlash(folder))
	for n, c := 2, name; ; n++ {
		if !exists(filepath.Join(dir, c+".md")) && (o.Dish == "" || !exists(filepath.Join(dir, filepath.FromSlash(coverPath(c))))) &&
			(!o.CoverPicture || !hasPicture(o.Root, folder, c)) {
			return c
		}
		c = name + "-" + strconv.Itoa(n)
	}
}

// saved is what a save has made, so that a failure can take it away.
type saved struct{ files, dirs []string }

func (s *saved) undo() {
	for _, f := range slices.Backward(s.files) {
		_ = os.Remove(f)
	}
	for _, d := range slices.Backward(s.dirs) {
		_ = os.Remove(d) // only when it is empty
	}
}

// write makes a new file at rel below root, with its folders. It never goes through a link and never replaces a file.
func (s *saved) write(root, rel string, data []byte) error {
	parts := strings.Split(rel, "/")
	cur := root
	for i, part := range parts[:len(parts)-1] {
		cur = filepath.Join(cur, part)
		at := strings.Join(parts[:i+1], "/")
		fi, err := os.Lstat(cur)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if err := os.Mkdir(cur, 0o755); err != nil {
				return plain(at, err)
			}
			s.dirs = append(s.dirs, cur)
		case err != nil:
			return plain(at, err)
		case fi.Mode()&os.ModeSymlink != 0:
			return fmt.Errorf("%s is a link; nothing is written through links", at)
		case !fi.IsDir():
			return fmt.Errorf("%s is not a folder", at)
		}
	}
	cur = filepath.Join(cur, parts[len(parts)-1])
	f, err := os.OpenFile(cur, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return plain(rel, err)
	}
	s.files = append(s.files, cur)
	err = writeData(f, data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return plain(rel, err)
	}
	return nil
}

// plain is an error without the path of the folder.
func plain(rel string, err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		err = pe.Err
	}
	return fmt.Errorf("%s: %v", rel, err)
}

// Save writes the draft's page and its pictures together, or nothing, and returns the page's path in the folder. No
// file is replaced: a name that is taken gets -2. The folder must be a category and no link is followed.
func Save(o Options, d Draft) (string, error) {
	page, files, err := Files(o, d)
	if err != nil {
		return "", err
	}
	var s saved
	done := false
	defer func() {
		if !done {
			s.undo()
		}
	}()
	for _, f := range files {
		if err := s.write(o.Root, f.Path, f.data); err != nil {
			return "", err
		}
	}
	done = true
	return page, nil
}

// Files are what Save would write, the page last, and the page's path. It writes nothing.
func Files(o Options, d Draft) (string, []File, error) {
	kind, err := Accepts(o.Files, o.Dish)
	if err != nil {
		return "", nil, err
	}
	t, err := load(o)
	if err != nil {
		return "", nil, err
	}
	folders, err := Folders(o)
	if err != nil {
		return "", nil, err
	}
	if d.Folder == "" {
		return "", nil, errNoFolder
	}
	if !slices.ContainsFunc(folders, func(f Folder) bool { return f.Path == d.Folder }) {
		return "", nil, offList(d.Folder, folders)
	}
	clean, err := sitetemplates.PagePath(d.Name)
	if err != nil {
		return "", nil, err
	}
	if strings.ContainsAny(d.Name, `/\`) || strings.Contains(clean, "/") {
		return "", nil, errors.New("the name is a file name, not a path")
	}
	if strings.TrimSpace(d.Text) == "" {
		return "", nil, errors.New("the page is empty")
	}
	o.CoverPicture = !o.NoPictures && hasCover(d.Pictures)
	name := FreeName(o, d.Folder, clean)
	at := func(rel string) string { return path.Join(d.Folder, rel) }
	page := at(name + ".md")

	files, text, err := pictureFiles(o, t, d, name, d.Text)
	if err != nil {
		return "", nil, err
	}
	add := func(rel string, b []byte) { files = append(files, File{Path: rel, Size: len(b), data: b}) }
	if o.Dish != "" && t.image != "" {
		b, err := o.photo(o.Dish)
		if err != nil {
			return "", nil, err
		}
		if text, err = setField(text, t.image, coverPath(name)); err != nil {
			return "", nil, err
		}
		add(at(coverPath(name)), b)
	}
	if o.KeepOriginal && kind == KindPhotos && t.source {
		var photos []string
		for _, f := range o.Files {
			if !o.isDish(f) {
				photos = append(photos, f)
			}
		}
		up := ""
		if d.Folder != "." {
			up = strings.Repeat("../", strings.Count(d.Folder, "/")+1)
		}
		var links []string
		taken := map[string]bool{}
		n := 1
		for i, f := range photos {
			b, err := o.photo(f)
			if err != nil {
				return "", nil, err
			}
			file := name + ".jpg"
			for ; taken[file] || exists(filepath.Join(o.Root, originals, file)); file = name + "-" + strconv.Itoa(n) + ".jpg" {
				n++
			}
			taken[file] = true
			add(originals+"/"+file, b)
			label := "Original photo"
			if len(photos) > 1 {
				label += " " + strconv.Itoa(i+1)
			}
			links = append(links, "["+label+"]("+up+originals+"/"+file+")")
		}
		meta, _, _ := config.SplitFrontmatter([]byte(text))
		source := strings.Join(links, " ")
		if own, ok := meta["source"].(string); ok && strings.TrimSpace(own) != "" {
			source = strings.TrimSpace(own) + " — " + source
		}
		if text, err = setField(text, "source", source); err != nil {
			return "", nil, err
		}
	}
	add(page, []byte(text))
	return page, files, nil
}

// setField sets one frontmatter key of a page, leaving the other lines as they are.
func setField(text, key, value string) (string, error) {
	b, err := yaml.Marshal(map[string]string{key: value})
	if err != nil {
		return "", errors.New("the frontmatter could not be written")
	}
	line := strings.TrimRight(string(b), "\n")
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(lines) == 0 || lines[0] != "---" {
		return "---\n" + line + "\n---\n" + text, nil
	}
	end := slices.Index(lines[1:], "---") + 1
	if end == 0 {
		return "", errors.New("the frontmatter has no closing --- line")
	}
	for i := 1; i < end; i++ {
		if !strings.HasPrefix(lines[i], key+":") {
			continue
		}
		j := i + 1
		for j < end && (strings.HasPrefix(lines[j], " ") || strings.HasPrefix(lines[j], "\t")) {
			j++
		}
		return strings.Join(slices.Replace(lines, i, j, line), "\n"), nil
	}
	return strings.Join(slices.Insert(lines, end, line), "\n"), nil
}
