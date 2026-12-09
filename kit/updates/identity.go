package updates

import (
	"os"
	"path/filepath"
	"strings"
)

// Identity is who an app says it is: the Team ID it is signed with, its bundle id and its version.
type Identity struct{ TeamID, BundleID, Version string }

// CannotInstall says why this build cannot update itself, or "" when it can. version is the running version,
// exe the running executable.
func CannotInstall(version, exe string, id Identity) string {
	switch {
	case !IsSemver(version):
		return "dev build"
	case id.TeamID == "" || AppBundle(exe) == "":
		return "not signed"
	case strings.HasPrefix(exe, "/Volumes/") || strings.Contains(exe, "/AppTranslocation/"):
		return "run from a disk image"
	}
	return ""
}

// AppBundle is the .app folder that holds the executable, or "" when it is not inside one.
func AppBundle(exe string) string {
	p := filepath.Clean(exe)
	for dir := filepath.Dir(p); dir != "/" && dir != "." && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if strings.HasSuffix(dir, ".app") {
			return dir
		}
	}
	return ""
}

// FolderWritable reports whether a new item can be made next to target (the folder that holds the app).
func FolderWritable(target string) bool {
	f, err := os.CreateTemp(filepath.Dir(target), ".zenmark-write-test-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	return true
}
