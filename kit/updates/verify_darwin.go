//go:build darwin

package updates

import (
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const appName = "Zenmark.app"

var (
	mountRe = regexp.MustCompile(`<key>mount-point</key>\s*<string>([^<]*)</string>`)
	teamRe  = regexp.MustCompile(`(?m)^TeamIdentifier=(\S+)`)
)

func run(name string, args ...string) (string, error) {
	out, err := Commands.Run(name, args...)
	return strings.TrimSpace(string(out)), err
}

// VerifyApp mounts the DMG read-only and hidden at a random mount point, copies the one Zenmark.app on it to
// stageDir with ditto, detaches, and checks the copy: its signature, its Team ID, bundle id and version
// against want, and its notarisation. A copy that fails any check is deleted. It returns the path of the
// copy. Every command runs with a fixed argument list, never through a shell.
func VerifyApp(dmg, stageDir string, want Identity) (app string, err error) {
	parent, err := os.MkdirTemp("", "zenmark-mount-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(parent)
	out, err := Commands.Run("hdiutil", "attach", "-nobrowse", "-readonly", "-noautoopen", "-mountrandom", parent, "-plist", dmg)
	m := mountRe.FindSubmatch(out)
	if err != nil || m == nil {
		return "", errors.New("could not open the disk image")
	}
	mount := html.UnescapeString(string(m[1]))
	defer func() {
		if _, derr := Commands.Run("hdiutil", "detach", mount); derr != nil {
			Commands.Run("hdiutil", "detach", "-force", mount)
		}
	}()

	src, err := findApp(mount)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		return "", err
	}
	dst := filepath.Join(stageDir, appName)
	if err := os.RemoveAll(dst); err != nil {
		return "", err
	}
	if _, err := run("ditto", src, dst); err != nil {
		os.RemoveAll(dst)
		return "", errors.New("could not copy the app from the disk image")
	}
	if err := checkApp(dst, want); err != nil {
		os.RemoveAll(dst)
		return "", err
	}
	return dst, nil
}

// findApp is the one real Zenmark.app folder at the top of the mounted disk.
func findApp(mount string) (string, error) {
	ents, err := os.ReadDir(mount)
	if err != nil {
		return "", errors.New("could not read the disk image")
	}
	var apps []os.DirEntry
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".app") && !strings.HasPrefix(e.Name(), ".") {
			apps = append(apps, e)
		}
	}
	switch {
	case len(apps) == 0:
		return "", errors.New("the disk image does not hold " + appName)
	case len(apps) > 1:
		return "", errors.New("the disk image must hold exactly one " + appName)
	}
	e := apps[0]
	if e.Name() != appName {
		return "", errors.New("the disk image does not hold " + appName)
	}
	if !e.IsDir() { // a symlink or a file
		return "", errors.New(appName + " on the disk image is not a plain folder")
	}
	return filepath.Join(mount, e.Name()), nil
}

func checkApp(app string, want Identity) error {
	if _, err := run("codesign", "--verify", "--deep", "--strict", app); err != nil {
		return errors.New("the signature of the update is not valid")
	}
	id, err := identityOf(app)
	if err != nil {
		return err
	}
	if id.TeamID == "" || id.TeamID != want.TeamID {
		return errors.New("the update is signed with a different Team ID")
	}
	if id.BundleID != want.BundleID {
		return errors.New("the update has a different bundle id")
	}
	if id.Version != want.Version {
		return fmt.Errorf("the update is version %s, not %s", id.Version, want.Version)
	}
	if _, err := run("spctl", "--assess", "--type", "execute", app); err != nil {
		return errors.New("the update is not notarised")
	}
	return nil
}

// identityOf reads the Team ID (empty when not signed or ad hoc), bundle id and version of an app bundle.
func identityOf(app string) (Identity, error) {
	var id Identity
	if out, err := run("codesign", "-dv", "--verbose=2", app); err == nil {
		if m := teamRe.FindStringSubmatch(out); m != nil && m[1] != "not" {
			id.TeamID = m[1]
		}
	}
	plist := filepath.Join(app, "Contents", "Info.plist")
	var err error
	if id.BundleID, err = run("plutil", "-extract", "CFBundleIdentifier", "raw", "-o", "-", plist); err != nil {
		return Identity{}, errors.New("could not read the app's Info.plist")
	}
	if id.Version, err = run("plutil", "-extract", "CFBundleShortVersionString", "raw", "-o", "-", plist); err != nil {
		return Identity{}, errors.New("could not read the app's Info.plist")
	}
	return id, nil
}

// RunningIdentity is the identity of the app bundle the executable belongs to.
func RunningIdentity(exe string) (Identity, error) {
	app := AppBundle(exe)
	if app == "" {
		return Identity{}, errors.New("not running from an app bundle")
	}
	return identityOf(app)
}
