package index

import (
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// ent is one entry of a page's child list once folders are grouped: a page, or a folder group.
type ent struct {
	id int  // the page, when g is nil
	g  *grp // a folder group
}

// grp is a folder group: a node with no page of its own.
type grp struct {
	title, path string
	members     []ent
}

// folderPass is what groupFolders reads and changes.
type folderPass struct {
	seq      []string
	par      []int
	children [][]int // ordered children of each page; groupFolders moves pages under index pages
	raw      [][]int // the same before nav.order, to keep a group where it was when its members are reordered
	metas    []Meta
	arrange  func(p int, ids []int, skip map[int]bool)
	// orphans are the index pages in Other pages (no link placed them), by their folder: a group of that
	// folder takes its index from here. adopted are the ones taken; requeue lays one out again when it was
	// laid out before it got its new children.
	orphans map[string]int
	adopted map[int]bool
	requeue func(int)
}

var numberPrefix = regexp.MustCompile(`^\d+[-_. ]+`)

// FolderTitle is the sidebar title of a folder group: "getting-started" -> "Getting started". A leading number
// prefix is dropped, - and _ become spaces, and the first letter is capitalised; the rest is left as it is.
// A name with nothing left is returned as it is.
func FolderTitle(name string) string {
	s := numberPrefix.ReplaceAllString(name, "")
	s = strings.Join(strings.Fields(strings.NewReplacer("-", " ", "_", " ").Replace(s)), " ")
	if s == "" {
		return name
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[size:]
}

// keyOf is the first folder name of p below base ("" is the top of the folder); ok is false when p is in base
// itself or outside it. Names are compared as they are on disk, so case differences are two folders.
func keyOf(p, base string) (key string, ok bool) {
	dir := path.Dir(p)
	if dir == "." {
		return "", false
	}
	if base != "" {
		if !strings.HasPrefix(dir, base+"/") {
			return "", false
		}
		dir = dir[len(base)+1:]
	}
	if i := strings.IndexByte(dir, '/'); i >= 0 {
		dir = dir[:i]
	}
	return dir, true
}

// groupFolders groups the children of every page by subfolder (nav.folders: auto) and returns each page's
// entries. It changes children and par: the pages of a folder whose index page is among them become the index
// page's children. Pages that are hidden (or under a hidden page) never count towards a group.
func groupFolders(f *folderPass, roots, others []int) [][]ent {
	n := len(f.seq)
	layout := make([][]ent, n)
	// hidden as the tree will have it, before any page moves: an index page that is not hidden has the same
	// pages hidden under it as the page they move from.
	hid := make([]bool, n)
	queue := append(append([]int(nil), roots...), others...)
	for q := 0; q < len(queue); q++ {
		i := queue[q]
		hid[i] = f.metas[i].Hidden || f.par[i] >= 0 && hid[f.par[i]]
		queue = append(queue, f.children[i]...)
	}

	queue = append(append(queue[:0], roots...), others...)
	done := make([]bool, n)
	f.requeue = func(i int) {
		if done[i] {
			queue = append(queue, i)
		}
	}
	for q := 0; q < len(queue); q++ {
		i := queue[q]
		done[i] = true
		base := ""
		if d := path.Dir(f.seq[i]); d != "." {
			base = d
		}
		list := f.children[i]
		var order []int // where each group goes: the children as they are without their members' nav.order
		if f.raw[i] != nil {
			order = append([]int(nil), f.raw[i]...)
		}
		ents := f.groupIDs(list, order, base, i, hid)
		layout[i] = ents
		flat := f.children[i][:0:0]
		flat = appendPages(flat, ents)
		f.children[i] = flat
		queue = append(queue, flat...)
	}
	return layout
}

// groupIDs groups ids (the ordered children of page owner) by the folder below base. order, when set, is the
// same pages as they were before nav.order: it places the groups.
func (f *folderPass) groupIDs(ids, order []int, base string, owner int, hid []bool) []ent {
	keyed := map[string][]int{}
	var keys []string
	for _, id := range ids {
		if hid[id] {
			continue
		}
		if k, ok := keyOf(f.seq[id], base); ok {
			if _, seen := keyed[k]; !seen {
				keys = append(keys, k)
			}
			keyed[k] = append(keyed[k], id)
		}
	}
	grouped := map[int]string{} // member -> key
	for _, k := range keys {
		if len(keyed[k]) >= 2 {
			for _, id := range keyed[k] {
				grouped[id] = k
			}
		}
	}
	if len(grouped) == 0 {
		return pageEnts(ids)
	}
	if order != nil {
		// Place the groups by the order the pages have without the members' nav.order.
		skip := map[int]bool{}
		for id := range grouped {
			skip[id] = true
		}
		f.arrange(owner, order, skip)
	} else {
		order = ids
	}
	var out []ent
	done := map[string]bool{}
	for _, id := range order {
		k, in := grouped[id]
		if !in {
			out = append(out, ent{id: id})
			continue
		}
		if done[k] {
			continue
		}
		done[k] = true
		members := keyed[k]
		folder := folderOf(f.seq[members[0]], base)
		head := f.indexOf(members, folder)
		if o, ok := f.orphans[folder]; head < 0 && ok && !hid[o] {
			// the folder's index page sits in Other pages: it heads its folder here
			delete(f.orphans, folder)
			f.adopted[o] = true
			f.par[o] = owner
			head = o
			f.requeue(o)
		}
		if head >= 0 {
			// the folder's index page stands in the group's place and the others move under it, after its
			// own children
			for _, m := range members {
				if m != head {
					f.par[m] = head
					f.children[head] = append(f.children[head], m)
				}
			}
			if f.raw != nil {
				f.raw[head] = nil
			}
			out = append(out, ent{id: head})
			continue
		}
		out = append(out, ent{g: &grp{title: FolderTitle(k), path: folder, members: f.groupIDs(members, nil, folder, owner, hid)}})
	}
	return out
}

// indexOf finds the page of members that heads folder: its index.md, else its README.md, sitting directly in it.
func (f *folderPass) indexOf(members []int, folder string) int {
	found := -1
	for _, m := range members {
		if path.Dir(f.seq[m]) != folder {
			continue
		}
		switch strings.ToLower(path.Base(f.seq[m])) {
		case "index.md":
			return m
		case "readme.md":
			if found < 0 {
				found = m
			}
		}
	}
	return found
}

// folderOf is the folder of p that is one name below base.
func folderOf(p, base string) string {
	parts := strings.Split(path.Dir(p), "/")
	depth := 1
	if base != "" {
		depth = len(strings.Split(base, "/")) + 1
	}
	return strings.Join(parts[:depth], "/")
}

func pageEnts(ids []int) []ent {
	out := make([]ent, len(ids))
	for i, id := range ids {
		out[i] = ent{id: id}
	}
	return out
}

// appendPages appends the pages of ents, members of groups included, to ids.
func appendPages(ids []int, ents []ent) []int {
	for _, e := range ents {
		if e.g != nil {
			ids = appendPages(ids, e.g.members)
		} else {
			ids = append(ids, e.id)
		}
	}
	return ids
}

// entNodes builds the child nodes of one page from its entries; hidden pages are left out.
func entNodes(ents []ent, built []Node, hidden []bool) []Node {
	var out []Node
	for _, e := range ents {
		if e.g == nil {
			if !hidden[e.id] {
				out = append(out, built[e.id])
			}
			continue
		}
		if ch := entNodes(e.g.members, built, hidden); len(ch) > 0 {
			out = append(out, Node{Title: e.g.title, Path: e.g.path, Kind: "group", Children: ch})
		}
	}
	return out
}
