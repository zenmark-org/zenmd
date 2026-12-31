package bridge

import (
	"encoding/json"
	"io/fs"
	"os"
	"strings"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/readerfiles"
	"github.com/zenmark-org/zenmd/engine/session"
)

// readerFiles is the call "readerFiles" (specs/app/reader-copy): what the open copy of a folder still needs from its
// source. The request is {} or {"paths": [the files of the source]}. The answer is
//
//	{"referenced": [files the copy's pages refer to], "excluded": [those of paths that export.exclude leaves out]}
//
// Only the copy is read, never the source. A referenced file need not exist, in the copy or anywhere.
func (b *Bridge) readerFiles(id int64, params string) []byte {
	var r struct {
		Paths []string `json:"paths"`
	}
	if err := json.Unmarshal([]byte(params), &r); err != nil {
		return errorJSON(errBadRequest.Error())
	}
	out := errorJSON(session.ErrNoWorkspace.Error())
	b.use(id, func(s *session.Session) {
		ws := s.Workspace()
		if ws == nil {
			return
		}
		// Read afresh: the settings may have been copied again since the folder was opened.
		cfg := config.Load("", ws.Root)
		var exclude []string
		if build, _, err := cfg.Build(); err == nil {
			exclude = build.Exclude
		}
		fsys := os.DirFS(ws.Root)
		var pages []string
		err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				if p == "." {
					return err
				}
			case d.IsDir():
				if p != "." && readerfiles.SkipDir(d.Name(), !strings.Contains(p, "/")) {
					return fs.SkipDir
				}
			case d.Type().IsRegular() && readerfiles.IsPage(p) && !readerfiles.Excluded(exclude, p):
				if _, ok := readerfiles.Wanted(p); ok {
					pages = append(pages, p)
				}
			}
			return nil
		})
		if err != nil {
			out = errorJSON("the copy cannot be read")
			return
		}
		opts := []readerfiles.Option{readerfiles.WithConfig(cfg)}
		if b.cfg.Plugins != nil {
			opts = append(opts, readerfiles.WithPlugins(b.cfg.Plugins()))
		}
		if b.cfg.Dialects != nil {
			opts = append(opts, readerfiles.WithDialects(b.cfg.Dialects()))
		}
		refs, err := readerfiles.References(fsys, pages, opts...)
		if err != nil {
			out = errorJSON("the copy cannot be read")
			return
		}
		excluded := []string{}
		for _, p := range r.Paths {
			if readerfiles.Excluded(exclude, p) {
				excluded = append(excluded, p)
			}
		}
		j, err := json.Marshal(map[string][]string{"referenced": refs, "excluded": excluded})
		if err == nil {
			out = j
		}
	})
	return out
}
