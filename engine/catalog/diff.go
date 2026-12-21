package catalog

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/zenmark-org/zenmd/engine/sitetemplates"
)

// FileChange is one file that differs between your copy and the new version in <id>.new. Status is "added" (only in
// the new version), "removed" (only in yours) or "changed". Diff is a line diff for a text file, "" for any other.
type FileChange struct {
	Path, Status, Diff string
}

// Diff compares your copy of a template with the new version waiting beside it, file by file, in path order.
func Diff(env Env, id string) ([]FileChange, error) {
	it, dest, err := waiting(env, id)
	if err != nil {
		return nil, err
	}
	mine, theirs := map[string]string{}, map[string]string{}
	if it.Kind == sitetemplates.KindPage {
		mine[id+".yml"], theirs[id+".yml"] = dest, dest+".new"
	} else if mine, err = files(dest); err == nil {
		theirs, err = files(dest + ".new")
	}
	if err != nil {
		return nil, err
	}
	paths := map[string]bool{}
	for p := range mine {
		paths[p] = true
	}
	for p := range theirs {
		paths[p] = true
	}
	var names []string
	for p := range paths {
		names = append(names, p)
	}
	sort.Strings(names)
	var out []FileChange
	for _, p := range names {
		a, aok := mine[p]
		b, bok := theirs[p]
		var ad, bd []byte
		if aok {
			if ad, err = os.ReadFile(a); err != nil {
				return nil, err
			}
		}
		if bok {
			if bd, err = os.ReadFile(b); err != nil {
				return nil, err
			}
		}
		c := FileChange{Path: p, Status: "changed"}
		switch {
		case aok && !bok:
			c.Status = "removed"
		case !aok && bok:
			c.Status = "added"
		case bytes.Equal(ad, bd):
			continue
		}
		if isText(ad) && isText(bd) {
			c.Diff = lineDiff(splitLines(ad), splitLines(bd))
		}
		out = append(out, c)
	}
	return out, nil
}

// files maps the slash paths of the regular files under dir to their real paths.
func files(dir string) (map[string]string, error) {
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !d.Type().IsRegular() || d.Name() == ".DS_Store" {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = p
		return nil
	})
	return out, err
}

func isText(b []byte) bool {
	return len(b) <= MaxFile && utf8.Valid(b) && !bytes.Contains(b, []byte{0})
}

func splitLines(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	s := strings.TrimSuffix(string(b), "\n")
	return strings.Split(s, "\n")
}

// lineDiff is a small line diff (longest common subsequence): lines in both start with a space, lines only in the old
// one with "-", only in the new one with "+". Three lines of context are kept around each change and the rest is
// left out, marked with "…".
func lineDiff(a, b []string) string {
	if len(a)*len(b) > 4_000_000 {
		return "(too long to compare line by line)"
	}
	n, m := len(a), len(b)
	l := make([][]int32, n+1)
	for i := range l {
		l[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				l[i][j] = l[i+1][j+1] + 1
			} else if l[i+1][j] >= l[i][j+1] {
				l[i][j] = l[i+1][j]
			} else {
				l[i][j] = l[i][j+1]
			}
		}
	}
	type op struct {
		c byte
		s string
	}
	var ops []op
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && a[i] == b[j]:
			ops = append(ops, op{' ', a[i]})
			i++
			j++
		case j >= m || (i < n && l[i+1][j] >= l[i][j+1]):
			ops = append(ops, op{'-', a[i]})
			i++
		default:
			ops = append(ops, op{'+', b[j]})
			j++
		}
	}
	const ctx = 3
	show := make([]bool, len(ops))
	for k, o := range ops {
		if o.c != ' ' {
			for x := max(0, k-ctx); x <= min(len(ops)-1, k+ctx); x++ {
				show[x] = true
			}
		}
	}
	var sb strings.Builder
	gap := false
	for k, o := range ops {
		if !show[k] {
			gap = true
			continue
		}
		if gap {
			sb.WriteString("…\n")
			gap = false
		}
		fmt.Fprintf(&sb, "%c%s\n", o.c, o.s)
	}
	if gap {
		sb.WriteString("…\n")
	}
	return sb.String()
}
