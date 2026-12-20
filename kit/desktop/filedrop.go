package desktop

import (
	"io/fs"
	"os"
	"strings"
)

// pickDropped returns the first path that is a folder or a .md/.markdown file, "" if none. stat follows
// symlinks (os.Stat); a missing path is skipped.
func pickDropped(files []string, stat func(string) (fs.FileInfo, error)) string {
	for _, p := range files {
		fi, err := stat(p)
		if err != nil {
			continue
		}
		if fi.IsDir() {
			return p
		}
		if l := strings.ToLower(p); fi.Mode().IsRegular() && (strings.HasSuffix(l, ".md") || strings.HasSuffix(l, ".markdown")) {
			return p
		}
	}
	return ""
}

// handleDrop opens what was dropped on the main window: the first folder or markdown file, by the steps of
// handleOpenWith without its launchArg check (a drop is never one of the process's own arguments).
func handleDrop(files []string, o Options, closeEditors func() bool, emit func(string, any), warn func(title, msg string)) {
	handleDropWith(files, o, os.Stat, closeEditors, emit, warn)
}

func handleDropWith(files []string, o Options, stat func(string) (fs.FileInfo, error), closeEditors func() bool, emit func(string, any), warn func(title, msg string)) {
	path := pickDropped(files, stat)
	if path == "" {
		warn("Could not open", "Drop a folder or a markdown file.")
		return
	}
	if !closeEditors() {
		return // an editor kept its unsaved changes
	}
	payload, err := o.OpenWith(path)
	if err != nil {
		warn("Could not open", err.Error())
		return
	}
	if payload != nil {
		emit(o.OpenedEvent, payload)
	}
}
