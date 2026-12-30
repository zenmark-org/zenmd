package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/zenmark-org/zenmd/engine/breadboard"
	"github.com/zenmark-org/zenmd/internal/atomicfile"
)

const breadboardUsage = `usage: zenmd breadboard draw <file>... [-o <dir>] [--pages]
       zenmd breadboard check <file>...`

const maxBreadboardPage = 4 << 20 // a page larger than this is not rewritten

// runBreadboard is `zenmd breadboard draw <file>... [-o <dir>] [--pages]` and `zenmd breadboard check <file>...`.
// draw writes <name>.svg beside each <name>.breadboard.yml (or in -o); with --pages it also replaces the
// wiring table between a page's <!-- breadboard:<path> --> and <!-- /breadboard --> lines, in the pages of
// the current folder. check prints each problem as <file>:<line>: <severity>: <message>. Both exit with 1
// when a problem is an error (draw writes nothing for that file) and 2 for a wrong request.
func runBreadboard(args []string, cwd string, stdout, stderr io.Writer) int {
	usage := func(msg string) int {
		if msg != "" {
			fmt.Fprintln(stderr, "zenmd breadboard: "+msg)
		}
		fmt.Fprintln(stderr, breadboardUsage)
		return 2
	}
	if len(args) == 0 || (args[0] != "draw" && args[0] != "check") {
		return usage("")
	}
	draw := args[0] == "draw"
	var files []string
	out, pages := "", false
	for i := 1; i < len(args); i++ {
		switch a := args[i]; {
		case draw && a == "--pages":
			pages = true
		case draw && (a == "-o" || a == "--output"):
			if i++; i >= len(args) {
				return usage(a + " needs a folder")
			}
			out = args[i]
		case draw && strings.HasPrefix(a, "-o="):
			out = strings.TrimPrefix(a, "-o=")
		case strings.HasPrefix(a, "-"):
			return usage("unknown option " + a)
		default:
			files = append(files, a)
		}
	}
	if len(files) == 0 {
		return usage("name a .breadboard.yml file")
	}
	abs := func(p string) string {
		if filepath.IsAbs(p) {
			return filepath.Clean(p)
		}
		return filepath.Join(cwd, p)
	}

	code := 0
	fail := func(err error) {
		fmt.Fprintln(stderr, "zenmd breadboard: "+err.Error())
		code = 1
	}
	tables := map[string]string{} // layout file -> wiring tables
	written := map[string]string{}
	for _, name := range files {
		data, err := readLimited(abs(name), breadboard.MaxFile)
		if err != nil {
			fail(err)
			continue
		}
		l, probs := breadboard.Parse(data)
		probs = append(probs, l.Check()...)
		bad := false
		to := stdout
		if draw {
			to = stderr
		}
		for _, p := range probs {
			fmt.Fprintf(to, "%s:%d: %s: %s\n", name, p.Line, p.Severity, p.Message)
			bad = bad || p.Severity == "error"
		}
		if bad {
			code = 1
			continue
		}
		if !draw {
			continue
		}
		base := filepath.Base(abs(name))
		base = strings.TrimSuffix(base, filepath.Ext(base))
		base = strings.TrimSuffix(base, ".breadboard")
		dir := filepath.Dir(abs(name))
		if out != "" {
			dir = abs(out)
		}
		target := filepath.Join(dir, base+".svg")
		if other, ok := written[target]; ok {
			fail(fmt.Errorf("%s and %s would both write %s", other, name, target))
			continue
		}
		written[target] = name
		if err := os.MkdirAll(dir, 0o755); err != nil {
			fail(err)
			continue
		}
		if err := atomicfile.Write(target, []byte(l.File()+"\n")); err != nil {
			fail(err)
			continue
		}
		fmt.Fprintln(stdout, "wrote "+target)
		tables[abs(name)] = l.WiringMarkdown()
	}
	if pages && len(tables) > 0 {
		if err := writeBreadboardPages(cwd, tables, stdout, stderr); err != nil {
			fail(err)
		}
	}
	return code
}

// readLimited reads a regular file, one byte past max at most, so Parse can say it is too large.
func readLimited(path string, max int) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New(path + " is not a file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, int64(max)+1))
}

// writeBreadboardPages replaces the tables in the pages of the folder at root. Hidden folders, node_modules
// and links are left alone.
func writeBreadboardPages(root string, tables map[string]string, stdout, stderr io.Writer) error {
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "node_modules") {
				return filepath.SkipDir
			}
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if !d.Type().IsRegular() || (ext != ".md" && ext != ".markdown") {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.Size() > maxBreadboardPage {
			return err
		}
		page, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		updated := replaceTables(page, func(name string) (string, bool) {
			from := filepath.Dir(path)
			if strings.HasPrefix(name, "/") {
				from = root
			}
			table, ok := tables[filepath.Join(from, filepath.FromSlash(name))]
			return table, ok
		}, func(line int) {
			fmt.Fprintf(stderr, "%s:%d: warning: no <!-- /breadboard --> line ends this table; left as it is\n", rel, line)
		})
		if bytes.Equal(updated, page) {
			return nil
		}
		if err := atomicfile.Write(path, updated); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "updated "+rel)
		return nil
	})
}

var (
	breadboardStartRE = regexp.MustCompile(`^[ \t]{0,3}<!--[ \t]*breadboard:(.+?)[ \t]*-->[ \t]*\r?\n?$`)
	breadboardEndRE   = regexp.MustCompile(`^[ \t]{0,3}<!--[ \t]*/breadboard[ \t]*-->[ \t]*\r?\n?$`)
	pageFenceRE       = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
)

// replaceTables returns page with the lines between each pair of markers whose file table knows replaced by
// its table; every other byte stays. Markers shown in a code fence are not markers. unclosed is told the
// line of a start marker that has no end.
func replaceTables(page []byte, table func(name string) (string, bool), unclosed func(line int)) []byte {
	lines := bytes.SplitAfter(page, []byte("\n"))
	var out bytes.Buffer
	copied := 0 // lines[:copied] are in out
	fence, start, name := "", -1, ""
	drop := func() {
		if start >= 0 {
			if _, ok := table(name); ok {
				unclosed(start + 1)
			}
		}
		start = -1
	}
	for i, line := range lines {
		if m := pageFenceRE.FindSubmatch(line); m != nil {
			switch mark := string(m[1]); {
			case fence == "":
				fence = mark
			case mark[0] == fence[0] && len(mark) >= len(fence) && len(bytes.TrimSpace(line[len(m[0]):])) == 0:
				fence = ""
			}
			continue
		}
		if fence != "" {
			continue
		}
		if m := breadboardStartRE.FindSubmatch(line); m != nil {
			drop()
			start, name = i, string(m[1])
			continue
		}
		if start < 0 || !breadboardEndRE.Match(line) {
			continue
		}
		if t, ok := table(name); ok {
			eol := "\n"
			if bytes.HasSuffix(lines[start], []byte("\r\n")) {
				eol = "\r\n"
			}
			out.Write(bytes.Join(lines[copied:start+1], nil))
			if t != "" {
				out.WriteString(strings.ReplaceAll(t, "\n", eol) + eol)
			}
			copied = i
		}
		start = -1
	}
	drop()
	out.Write(bytes.Join(lines[copied:], nil))
	return out.Bytes()
}
