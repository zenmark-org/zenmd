package desktop

import (
	"errors"
	"io/fs"
	"os"
	"testing"
	"testing/fstest"
)

// fakeStat answers for a table of paths: "dir" is a folder, "file" a file, absent is missing.
func fakeStat(kinds map[string]string) func(string) (fs.FileInfo, error) {
	m := fstest.MapFS{}
	for p, k := range kinds {
		if k == "dir" {
			m[p[1:]+"/x"] = &fstest.MapFile{} // makes the folder
		} else {
			m[p[1:]] = &fstest.MapFile{}
		}
	}
	return func(p string) (fs.FileInfo, error) {
		if _, ok := kinds[p]; !ok {
			return nil, os.ErrNotExist
		}
		return fs.Stat(m, p[1:])
	}
}

var dropKinds = map[string]string{
	"/d/proj": "dir", "/d/notes.md": "file", "/d/A.MARKDOWN": "file", "/d/b.markdown": "file",
	"/d/a.txt": "file", "/d/pic.png": "file", "/d/dir.md": "dir",
}

func TestPickDroppedFolder(t *testing.T) {
	if got := pickDropped([]string{"/d/proj"}, fakeStat(dropKinds)); got != "/d/proj" {
		t.Fatalf("got %q", got)
	}
	if got := pickDropped([]string{"/d/dir.md"}, fakeStat(dropKinds)); got != "/d/dir.md" {
		t.Fatalf("a folder named dir.md: got %q", got)
	}
}

func TestPickDroppedMarkdown(t *testing.T) {
	for _, p := range []string{"/d/notes.md", "/d/A.MARKDOWN", "/d/b.markdown"} {
		if got := pickDropped([]string{p}, fakeStat(dropKinds)); got != p {
			t.Errorf("%s: got %q", p, got)
		}
	}
	for _, p := range []string{"/d/a.txt", "/d/pic.png"} {
		if got := pickDropped([]string{p}, fakeStat(dropKinds)); got != "" {
			t.Errorf("%s: got %q, want none", p, got)
		}
	}
}

func TestPickDroppedFirstOpenable(t *testing.T) {
	got := pickDropped([]string{"/d/pic.png", "/gone.md", "/d/notes.md", "/d/proj"}, fakeStat(dropKinds))
	if got != "/d/notes.md" {
		t.Fatalf("got %q", got)
	}
}

func TestPickDroppedNone(t *testing.T) {
	if got := pickDropped(nil, fakeStat(dropKinds)); got != "" {
		t.Fatalf("empty: %q", got)
	}
	if got := pickDropped([]string{"/gone.md", "/d/pic.png"}, fakeStat(dropKinds)); got != "" {
		t.Fatalf("none: %q", got)
	}
}

type dropRig struct {
	opened  []string
	emitted []emitted
	warned  []string
	asked   int
}

func (r *dropRig) handle(files []string, o Options, editorOK bool) {
	handleDropWith(files, o, fakeStat(dropKinds), func() bool { r.asked++; return editorOK },
		func(name string, data any) { r.emitted = append(r.emitted, emitted{name, data}) },
		func(title, msg string) { r.warned = append(r.warned, title+": "+msg) })
}

func (r *dropRig) options(err error) Options {
	return Options{OpenedEvent: "workspace:opened", OpenWith: func(p string) (any, error) {
		r.opened = append(r.opened, p)
		if err != nil {
			return nil, err
		}
		return "startup:" + p, nil
	}}
}

func TestHandleDropOpens(t *testing.T) {
	r := &dropRig{}
	r.handle([]string{"/d/pic.png", "/d/proj", "/d/notes.md"}, r.options(nil), true)
	if len(r.opened) != 1 || r.opened[0] != "/d/proj" || len(r.emitted) != 1 ||
		r.emitted[0].name != "workspace:opened" || r.emitted[0].data != "startup:/d/proj" {
		t.Fatalf("opened %v emitted %+v", r.opened, r.emitted)
	}
}

func TestHandleDropEditorCancels(t *testing.T) {
	r := &dropRig{}
	r.handle([]string{"/d/notes.md"}, r.options(nil), false)
	if r.asked != 1 || len(r.opened) != 0 || len(r.emitted) != 0 || len(r.warned) != 0 {
		t.Fatalf("asked %d opened %v emitted %+v warned %v", r.asked, r.opened, r.emitted, r.warned)
	}
}

func TestHandleDropNothingToOpen(t *testing.T) {
	r := &dropRig{}
	r.handle([]string{"/d/pic.png", "/gone"}, r.options(nil), true)
	if r.asked != 0 || len(r.opened) != 0 || len(r.emitted) != 0 {
		t.Fatalf("asked %d opened %v emitted %+v", r.asked, r.opened, r.emitted)
	}
	if len(r.warned) != 1 || r.warned[0] != "Could not open: Drop a folder or a markdown file." {
		t.Fatalf("warned %v", r.warned)
	}
}

func TestHandleDropOpenError(t *testing.T) {
	r := &dropRig{}
	r.handle([]string{"/d/notes.md"}, r.options(errors.New("boom")), true)
	if len(r.warned) != 1 || r.warned[0] != "Could not open: boom" || len(r.emitted) != 0 {
		t.Fatalf("warned %v emitted %+v", r.warned, r.emitted)
	}
}

func TestHandleDropIgnoresLaunchArgs(t *testing.T) {
	old := os.Args
	os.Args = []string{"zenmd", "/d/notes.md"}
	defer func() { os.Args = old }()
	r := &dropRig{}
	r.handle([]string{"/d/notes.md"}, r.options(nil), true)
	if len(r.opened) != 1 || len(r.emitted) != 1 {
		t.Fatalf("opened %v emitted %+v", r.opened, r.emitted)
	}
}
