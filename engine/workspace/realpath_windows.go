//go:build windows

package workspace

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// realPath is the path Windows really opens for p: symlinks and junctions followed (filepath.EvalSymlinks
// leaves junctions alone since Go 1.23), short names (PROGRA~1) made long and the case the disk has
// (GetFinalPathNameByHandle). Containment is checked on it (packaging/windows, Security).
func realPath(p string) (string, error) {
	if _, err := filepath.EvalSymlinks(p); err != nil {
		return "", err // a missing path stays fs.ErrNotExist, as on Unix
	}
	name, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return "", err
	}
	// FILE_FLAG_BACKUP_SEMANTICS opens folders too; no access is asked for, only the handle's path.
	h, err := windows.CreateFile(name, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
	if err != nil {
		return "", err
	}
	return plainPath(windows.UTF16ToString(buf[:n])), nil
}

// plainPath drops the \\?\ prefix GetFinalPathNameByHandle gives: \\?\C:\x is C:\x, \\?\UNC\srv\share is \\srv\share.
func plainPath(p string) string {
	switch {
	case strings.HasPrefix(p, `\\?\UNC\`):
		return `\\` + p[len(`\\?\UNC\`):]
	case strings.HasPrefix(p, `\\?\`):
		return p[len(`\\?\`):]
	}
	return p
}
