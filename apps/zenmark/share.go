package app

import (
	"errors"
	"path"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/mcp"
)

// Share with Agents (ui/selection-menu, phase 3): the selection is written to one file in Zenmark's settings
// folder, which `zenmd mcp` reads for the same folder. The text is never logged; only that it was shared.

// maxShare is the longest selection that is shared, in bytes.
const maxShare = 1 << 20

// sharing remembers that this app wrote the share, so that quitting removes it and nothing else.
type sharing struct {
	mu   sync.Mutex
	path string // the global config.yml the share sits beside; "" when nothing was shared
}

// ShareSelection shares the selected text of a page with agents, replacing what was shared before; an empty text
// stops sharing. Only `zenmd mcp` for the open folder can read it, for an hour, and it goes when the app quits.
func (z *Zen) ShareSelection(page, title, text string) (err error) {
	defer z.logCall("ShareSelection", &err)
	if err := requireFeature("agents"); err != nil {
		return err
	}
	gp := z.globalPath
	if gp == "" {
		var gerr error
		if gp, gerr = config.GlobalPath(); gerr != nil {
			return errors.New("Zenmark has no settings folder to share through.")
		}
	}
	if text == "" {
		z.share.mu.Lock()
		defer z.share.mu.Unlock()
		return mcp.RemoveShare(gp)
	}
	ws := z.s.Workspace()
	if ws == nil {
		return errors.New("Open a folder first.")
	}
	if len(text) > maxShare {
		return errors.New("The selection is too long to share.")
	}
	if page != "" {
		if c := path.Clean(page); strings.ContainsRune(page, 0) || path.IsAbs(page) || c == ".." || strings.HasPrefix(c, "../") {
			return errors.New("That page is not in the open folder.")
		}
	}
	if utf8.RuneCountInString(title) > 300 {
		title = string([]rune(title)[:300])
	}
	z.share.mu.Lock()
	defer z.share.mu.Unlock()
	if err := mcp.WriteShare(gp, mcp.Shared{Root: ws.Root, Path: page, Title: title, Text: text, At: time.Now()}); err != nil {
		return errors.New("The selection could not be shared.")
	}
	z.share.path = gp
	return nil
}

// unshare removes the share this app wrote; the app calls it when it quits.
func (z *Zen) unshare() {
	z.share.mu.Lock()
	defer z.share.mu.Unlock()
	if z.share.path != "" {
		_ = mcp.RemoveShare(z.share.path)
		z.share.path = ""
	}
}
