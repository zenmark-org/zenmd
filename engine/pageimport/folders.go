package pageimport

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/sitetemplates"
)

const (
	maxDepth   = 8
	maxEntries = 20000
)

// Folders are the categories of the template's part of the folder: the folders below it (recipes/**) that have an
// index.md, the part itself when it has none below, and for a template with no path rule every folder with one.
func Folders(o Options) ([]Folder, error) {
	var bases []string
	for _, r := range config.Load(o.GlobalPath, o.Root).TemplateRules() {
		if r.Name != o.Template {
			continue
		}
		var lit []string
		parts := strings.Split(strings.Trim(r.Pattern, "/"), "/")
		for i, p := range parts {
			if strings.ContainsAny(p, "*?[{") || i == len(parts)-1 {
				break
			}
			if p == "." || p == ".." || strings.HasPrefix(p, ".") {
				lit = nil
				break
			}
			lit = append(lit, p)
		}
		if base := strings.Join(lit, "/"); !slices.Contains(bases, base) {
			bases = append(bases, base)
		}
	}
	ruled := len(bases) > 0
	if !ruled {
		bases = []string{""}
	}
	budget := maxEntries
	seen := map[string]bool{}
	var out []Folder
	add := func(rel string) {
		if !seen[rel] {
			seen[rel] = true
			out = append(out, Folder{rel, folderTitle(o.Root, rel)})
		}
	}
	for _, base := range bases {
		if base != "" && !realDir(o.Root, base) {
			continue
		}
		found := false
		var walk func(rel string, depth int)
		walk = func(rel string, depth int) {
			entries, _ := os.ReadDir(filepath.Join(o.Root, filepath.FromSlash(rel)))
			for _, e := range entries {
				if budget--; budget < 0 || depth >= maxDepth {
					return
				}
				// A link is not a folder here (ReadDir does not follow it).
				if !e.IsDir() || strings.HasPrefix(e.Name(), ".") || e.Name() == "node_modules" {
					continue
				}
				sub := path.Join(rel, e.Name())
				if hasIndex(o.Root, sub) {
					found = true
					add(sub)
				}
				walk(sub, depth+1)
			}
		}
		walk(base, 0)
		if !found && base != "" && hasIndex(o.Root, base) {
			add(base)
		}
	}
	if !ruled && len(out) == 0 {
		return []Folder{{".", "Top of the folder"}}, nil
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	// Two categories with one title are told apart by the folder above.
	count := map[string]int{}
	for _, f := range out {
		count[strings.ToLower(f.Title)]++
	}
	for i, f := range out {
		if count[strings.ToLower(f.Title)] > 1 && strings.Contains(f.Path, "/") {
			out[i].Title = folderTitle(o.Root, path.Dir(f.Path)) + " / " + f.Title
		}
	}
	return out, nil
}

// realDir reports whether rel is a folder of root with no link on the way.
func realDir(root, rel string) bool {
	cur := root
	for _, p := range strings.Split(rel, "/") {
		cur = filepath.Join(cur, p)
		fi, err := os.Lstat(cur)
		if err != nil || !fi.IsDir() {
			return false
		}
	}
	return true
}

func indexPath(root, rel string) string {
	return filepath.Join(root, filepath.FromSlash(rel), "index.md")
}

func hasIndex(root, rel string) bool {
	fi, err := os.Lstat(indexPath(root, rel))
	return err == nil && fi.Mode().IsRegular()
}

// folderTitle is the title of a folder: its index page's title: or first heading, else its name.
func folderTitle(root, rel string) string {
	if hasIndex(root, rel) {
		if f, err := os.Open(indexPath(root, rel)); err == nil {
			defer f.Close()
			b := make([]byte, 16<<10)
			n, _ := f.Read(b)
			meta, body, _ := config.SplitFrontmatter(b[:n])
			if t, ok := meta["title"].(string); ok && strings.TrimSpace(t) != "" && !strings.Contains(t, "{{") {
				return oneLine(t, 80)
			}
			for _, l := range strings.Split(string(body), "\n") {
				if t, ok := strings.CutPrefix(strings.TrimSpace(l), "# "); ok && !strings.Contains(t, "{{") {
					return oneLine(t, 80)
				}
			}
		}
	}
	return sitetemplates.TitleOf(rel + ".md")
}

// findFolder is the folder the answer names: by its path, or by its title; "" when it is not on the list.
func findFolder(folders []Folder, name string) string {
	name = strings.TrimSpace(strings.Trim(strings.TrimSpace(name), `"'`))
	if name == "" {
		return ""
	}
	for _, f := range folders {
		if f.Path == strings.Trim(name, "/") && !strings.HasPrefix(name, "/") {
			return f.Path
		}
	}
	found := ""
	for _, f := range folders {
		if strings.EqualFold(f.Title, name) {
			if found != "" {
				return ""
			}
			found = f.Path
		}
	}
	return found
}

// oneLine is s on one line, white space collapsed, cut to max characters.
func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(strings.ToValidUTF8(s, "�")), " ")
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}
