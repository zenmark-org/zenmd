//go:build darwin

package updates

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var good = Identity{TeamID: "ABCDE12345", BundleID: "org.zenmark.zenmark", Version: "0.9.1"}

// mountRig is a fake DMG: a folder the fake hdiutil "mounts".
type mountRig struct {
	mount      string
	team       string
	bundle     string
	version    string
	verify     error // codesign --verify
	spctl      error
	attach     error
	detached   int
	attachArgs []string
	runner     *fakeRunner
}

func newMountRig(t *testing.T) *mountRig {
	t.Helper()
	r := &mountRig{mount: t.TempDir(), team: good.TeamID, bundle: good.BundleID, version: good.Version}
	r.addApp(t, "Zenmark.app")
	r.runner = &fakeRunner{script: func(name string, args ...string) ([]byte, error, bool) {
		switch name {
		case "hdiutil":
			if args[0] == "attach" {
				r.attachArgs = args
				if r.attach != nil {
					return []byte("hdiutil: attach failed"), r.attach, true
				}
				return []byte(fmt.Sprintf(`<?xml version="1.0"?><plist><dict><key>system-entities</key><array><dict><key>mount-point</key><string>%s</string></dict></array></dict></plist>`, r.mount)), nil, true
			}
			if args[0] == "detach" {
				r.detached++
				return nil, nil, true
			}
		case "codesign":
			if args[0] == "--verify" {
				if r.verify != nil {
					return []byte("a sealed resource is missing or invalid"), r.verify, true
				}
				return nil, nil, true
			}
			if args[0] == "-dv" {
				return []byte("Identifier=" + r.bundle + "\nTeamIdentifier=" + r.team + "\n"), nil, true
			}
		case "plutil":
			switch args[1] {
			case "CFBundleIdentifier":
				return []byte(r.bundle), nil, true
			case "CFBundleShortVersionString":
				return []byte(r.version), nil, true
			}
		case "spctl":
			if r.spctl != nil {
				return []byte("rejected"), r.spctl, true
			}
			return []byte("accepted"), nil, true
		}
		return nil, nil, false
	}}
	useRunner(t, r.runner)
	return r
}

// addApp puts a tiny app folder on the fake disk.
func (r *mountRig) addApp(t *testing.T, name string) {
	t.Helper()
	dir := filepath.Join(r.mount, name, "Contents", "MacOS")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "zenmd"), []byte("#!/bin/sh\n"), 0o755)
	os.WriteFile(filepath.Join(r.mount, name, "Contents", "Info.plist"), []byte("plist"), 0o644)
}

func TestVerifyRejects(t *testing.T) {
	dmg := "/tmp/Zenmark 0.9.1; rm -rf ~.dmg" // spaces and a ; are one argument, never a shell
	type tc struct {
		name  string
		setup func(*testing.T, *mountRig)
		want  string // part of the error; "" means it passes
	}
	cases := []tc{
		{"passes", func(*testing.T, *mountRig) {}, ""},
		{"wrong team", func(_ *testing.T, r *mountRig) { r.team = "OTHER99999" }, "Team ID"},
		{"no team (ad hoc)", func(_ *testing.T, r *mountRig) { r.team = "not set" }, "Team ID"},
		{"wrong bundle id", func(_ *testing.T, r *mountRig) { r.bundle = "org.evil.app" }, "bundle id"},
		{"wrong version", func(_ *testing.T, r *mountRig) { r.version = "0.9.2" }, "version"},
		{"unsigned", func(_ *testing.T, r *mountRig) { r.verify = errors.New("exit 1") }, "signature"},
		{"not notarised", func(_ *testing.T, r *mountRig) { r.spctl = errors.New("exit 3") }, "notaris"},
		{"cannot mount", func(_ *testing.T, r *mountRig) { r.attach = errors.New("exit 1") }, "open the disk image"},
		{"two apps", func(t *testing.T, r *mountRig) { r.addApp(t, "Other.app") }, "exactly one"},
		{"no app", func(t *testing.T, r *mountRig) { os.RemoveAll(filepath.Join(r.mount, "Zenmark.app")) }, "Zenmark.app"},
		{"another name", func(t *testing.T, r *mountRig) {
			os.Rename(filepath.Join(r.mount, "Zenmark.app"), filepath.Join(r.mount, "Evil.app"))
		}, "Zenmark.app"},
		{"app is a symlink", func(t *testing.T, r *mountRig) {
			elsewhere := t.TempDir()
			os.Rename(filepath.Join(r.mount, "Zenmark.app"), filepath.Join(elsewhere, "Zenmark.app"))
			os.Symlink(filepath.Join(elsewhere, "Zenmark.app"), filepath.Join(r.mount, "Zenmark.app"))
		}, "Zenmark.app"},
		{"app inside a symlinked folder", func(t *testing.T, r *mountRig) {
			elsewhere := t.TempDir()
			os.Rename(filepath.Join(r.mount, "Zenmark.app"), filepath.Join(elsewhere, "Zenmark.app"))
			os.Symlink(elsewhere, filepath.Join(r.mount, "Apps"))
		}, "Zenmark.app"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newMountRig(t)
			c.setup(t, r)
			stage := filepath.Join(t.TempDir(), "stage")
			app, err := VerifyApp(dmg, stage, good)
			if c.want == "" {
				if err != nil {
					t.Fatalf("rejected: %v", err)
				}
				if app != filepath.Join(stage, "Zenmark.app") {
					t.Errorf("app path %s", app)
				}
				if _, err := os.Stat(filepath.Join(app, "Contents", "MacOS", "zenmd")); err != nil {
					t.Errorf("the copy is incomplete: %v", err)
				}
			} else {
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Fatalf("error %v, want it to mention %q", err, c.want)
				}
				if _, err := os.Stat(filepath.Join(stage, "Zenmark.app")); err == nil {
					t.Error("a rejected copy was kept")
				}
			}
			if c.name != "cannot mount" && r.detached != 1 {
				t.Errorf("detached %d times", r.detached)
			}
			// The mount flags and the path as one argument.
			if c.name != "cannot mount" || true {
				joined := strings.Join(r.attachArgs, " ")
				for _, f := range []string{"-nobrowse", "-readonly", "-noautoopen", "-mountrandom"} {
					if !strings.Contains(joined, f) {
						t.Errorf("attach lacks %s: %v", f, r.attachArgs)
					}
				}
				if r.attachArgs[len(r.attachArgs)-1] != dmg {
					t.Errorf("the dmg path is not the last, single argument: %q", r.attachArgs)
				}
			}
			for _, call := range r.runner.calls {
				if strings.HasPrefix(call, "sh ") || strings.HasPrefix(call, "bash ") || strings.HasPrefix(call, "/bin/sh") {
					t.Errorf("a shell was used: %q", call)
				}
			}
		})
	}
}

func TestRunningIdentity(t *testing.T) {
	r := newMountRig(t)
	app := filepath.Join(t.TempDir(), "My Apps", "Zenmark.app")
	os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755)
	id, err := RunningIdentity(filepath.Join(app, "Contents", "MacOS", "zenmd"))
	if err != nil || id != good {
		t.Fatalf("%+v %v", id, err)
	}
	r.team = "not set"
	if id, _ := RunningIdentity(filepath.Join(app, "Contents", "MacOS", "zenmd")); id.TeamID != "" {
		t.Errorf("an ad-hoc app must have no Team ID, got %q", id.TeamID)
	}
	if _, err := RunningIdentity("/usr/local/bin/zenmd"); err == nil {
		t.Error("a binary outside a bundle has an identity")
	}
}

// TestVerifyMountsAndCopies is the real round trip: a DMG made with hdiutil that holds an
// ad-hoc-signed app, mounted, copied with ditto and detached. Only the Team ID and the
// notarisation are faked: an ad-hoc app has neither.
func TestVerifyMountsAndCopies(t *testing.T) {
	for _, tool := range []string{"hdiutil", "ditto", "codesign", "plutil"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not available", tool)
		}
	}
	work := t.TempDir()
	src := filepath.Join(work, "src")
	app := filepath.Join(src, "Zenmark.app")
	os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755)
	os.WriteFile(filepath.Join(app, "Contents", "MacOS", "zenmd"), []byte("#!/bin/sh\nexit 0\n"), 0o755)
	os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>zenmd</string>
<key>CFBundleIdentifier</key><string>org.zenmark.zenmark</string>
<key>CFBundleShortVersionString</key><string>0.9.1</string>
<key>CFBundlePackageType</key><string>APPL</string>
</dict></plist>`), 0o644)
	if out, err := exec.Command("codesign", "--force", "--sign", "-", app).CombinedOutput(); err != nil {
		t.Skipf("cannot ad-hoc sign here: %v %s", err, out)
	}
	dmg := filepath.Join(work, "Zenmark test.dmg")
	if out, err := exec.Command("hdiutil", "create", "-srcfolder", src, "-volname", "ZenmarkTest", "-fs", "HFS+", "-format", "UDZO", "-ov", dmg).CombinedOutput(); err != nil {
		t.Skipf("cannot make a disk image here: %v %s", err, out)
	}

	var mountPoint string
	rf := &fakeRunner{script: func(name string, args ...string) ([]byte, error, bool) {
		switch {
		case name == "hdiutil" && args[0] == "attach":
			out, err := exec.Command(name, args...).CombinedOutput()
			if m := regexp.MustCompile(`<key>mount-point</key>\s*<string>([^<]*)</string>`).FindSubmatch(out); m != nil {
				mountPoint = string(m[1])
			}
			return out, err, true
		case name == "codesign" && args[0] == "-dv":
			return []byte("TeamIdentifier=ABCDE12345\n"), nil, true
		case name == "spctl":
			return []byte("accepted"), nil, true
		}
		return nil, nil, false
	}}
	useRunner(t, rf)
	t.Cleanup(func() {
		if mountPoint != "" {
			exec.Command("hdiutil", "detach", "-force", mountPoint).Run()
		}
	})

	stage := filepath.Join(work, "stage")
	got, err := VerifyApp(dmg, stage, good)
	if err != nil {
		t.Fatalf("VerifyApp: %v", err)
	}
	if got != filepath.Join(stage, "Zenmark.app") {
		t.Errorf("app %s", got)
	}
	if out, err := exec.Command("codesign", "--verify", "--deep", "--strict", got).CombinedOutput(); err != nil {
		t.Errorf("the copy does not verify: %v %s", err, out)
	}
	if mountPoint == "" {
		t.Fatal("no mount point was read")
	}
	if out, _ := exec.Command("mount").Output(); strings.Contains(string(out), mountPoint) {
		t.Error("the disk image is still mounted")
	}
	if !strings.HasPrefix(mountPoint, os.TempDir()) && !strings.HasPrefix(mountPoint, "/private") {
		t.Logf("mount point %s", mountPoint)
	}
}
