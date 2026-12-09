package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/kit/updates"
)

type updRig struct {
	t                   *testing.T
	deps                updateDeps
	latest              updates.Manifest
	priv                ed25519.PrivateKey
	fetchErr            error
	downloads, verifies int
	installed           [][2]string
	out, errb           bytes.Buffer
	dir                 string
}

func newUpdRig(t *testing.T) *updRig {
	t.Helper()
	r := &updRig{t: t, dir: t.TempDir()}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	r.priv = priv
	r.latest = updates.Manifest{Version: "0.9.1", Date: "2026-12-20", Notes: "Fixes and more.", SHA256: strings.Repeat("ab", 32), Size: 10,
		MinimumSystem: "13.0", URL: "https://github.com/zenmark-org/zenmd/releases/download/v0.9.1/Zenmark-0.9.1.dmg"}
	r.deps = updateDeps{
		Version: "0.9.0", Exe: "/Applications/Zenmark.app/Contents/MacOS/zenmd", System: "14.0",
		Keys: []ed25519.PublicKey{pub}, CacheDir: filepath.Join(r.dir, "cache"), StateDir: filepath.Join(r.dir, "state"),
		Fetch: func(context.Context) ([]byte, []byte, error) {
			if r.fetchErr != nil {
				return nil, nil, r.fetchErr
			}
			data, _ := json.Marshal(r.latest)
			return data, []byte(base64.StdEncoding.EncodeToString(ed25519.Sign(r.priv, data))), nil
		},
		Download: func(_ context.Context, m updates.Manifest, cache string, _ func(int64, int64)) (string, error) {
			r.downloads++
			p := filepath.Join(cache, m.Version, "Zenmark-"+m.Version+".dmg")
			os.MkdirAll(filepath.Dir(p), 0o755)
			os.WriteFile(p, []byte("dmg"), 0o644)
			return p, nil
		},
		Verify: func(dmg, stage string, want updates.Identity) (string, error) {
			r.verifies++
			app := filepath.Join(stage, "Zenmark.app")
			os.MkdirAll(app, 0o755)
			return app, nil
		},
		Identity: func(string) (updates.Identity, error) {
			return updates.Identity{TeamID: "ABCDE12345", BundleID: "org.zenmark.zenmark", Version: "0.9.0"}, nil
		},
		Install: func(staged, target string) error {
			r.installed = append(r.installed, [2]string{staged, target})
			return nil
		},
		Writable: func(string) bool { return true },
	}
	return r
}

func (r *updRig) run(stdin string, args ...string) int {
	r.t.Helper()
	r.out.Reset()
	r.errb.Reset()
	return runUpdate(args, strings.NewReader(stdin), &r.out, &r.errb, r.deps)
}

func TestUpdateCheck(t *testing.T) {
	r := newUpdRig(t)
	if code := r.run("", "--check"); code != 10 {
		t.Fatalf("available: exit %d, %s", code, r.errb.String())
	}
	out := r.out.String()
	if !strings.HasPrefix(out, "Zenmark 0.9.0 — 0.9.1 is available (2026-12-20)\n") || !strings.Contains(out, "Fixes and more.") {
		t.Errorf("output: %q", out)
	}
	if r.downloads != 0 {
		t.Error("--check downloaded")
	}

	r.latest.Version = "0.9.0"
	if code := r.run("", "--check"); code != 0 || r.out.String() != "Zenmark 0.9.0 — up to date\n" {
		t.Errorf("up to date: exit %d %q", code, r.out.String())
	}

	r.fetchErr = errors.New("connection refused 10.0.0.9")
	if code := r.run("", "--check"); code != 1 || !strings.Contains(r.errb.String(), "The update could not be checked.") || strings.Contains(r.errb.String(), "10.0.0.9") {
		t.Errorf("error: exit %d %q", code, r.errb.String())
	}
	r.fetchErr = nil
	r.deps.Keys = nil
	if code := r.run("", "--check"); code != 1 || !strings.Contains(r.errb.String(), "updates are not set up in this build") {
		t.Errorf("no keys: exit %d %q", code, r.errb.String())
	}
	r = newUpdRig(t)
	if code := r.run("", "--bogus"); code != 2 {
		t.Errorf("unknown option: exit %d", code)
	}
	if code := r.run("", "extra"); code != 2 {
		t.Errorf("unknown argument: exit %d", code)
	}
}

func TestUpdateWhileRunning(t *testing.T) {
	r := newUpdRig(t)
	if err := updates.MarkRunning(r.deps.StateDir, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	if code := r.run("", "--yes"); code != 0 {
		t.Fatalf("exit %d: %s", code, r.errb.String())
	}
	if !strings.Contains(r.out.String(), "Zenmark will update when you quit it") {
		t.Errorf("output: %q", r.out.String())
	}
	if len(r.installed) != 0 {
		t.Error("installed under a running app")
	}
	if r.downloads != 1 || r.verifies != 1 {
		t.Errorf("downloads %d verifies %d", r.downloads, r.verifies)
	}
	ready, ok := updates.ReadReady(r.deps.StateDir)
	if !ok || ready.Version != "0.9.1" || ready.Notes != "Fixes and more." || !strings.HasSuffix(ready.App, filepath.Join("0.9.1", "Zenmark.app")) {
		t.Errorf("handoff: %+v %v", ready, ok)
	}
}

func TestUpdateInstalls(t *testing.T) {
	r := newUpdRig(t)
	if code := r.run("", "--yes"); code != 0 {
		t.Fatalf("exit %d: %s", code, r.errb.String())
	}
	if len(r.installed) != 1 || r.installed[0][1] != "/Applications/Zenmark.app" ||
		r.installed[0][0] != filepath.Join(r.deps.CacheDir, "0.9.1", "Zenmark.app") {
		t.Errorf("install: %v", r.installed)
	}
	if !strings.Contains(r.out.String(), "Updated Zenmark to 0.9.1") {
		t.Errorf("output: %q", r.out.String())
	}

	// Without --yes it asks, and a plain Enter means no.
	r = newUpdRig(t)
	if code := r.run("\n"); code != 0 || len(r.installed) != 0 || r.downloads != 0 {
		t.Errorf("declined: exit %d installed %v downloads %d", code, r.installed, r.downloads)
	}
	if !strings.Contains(r.out.String(), "0.9.1") {
		t.Errorf("the question does not name the version: %q", r.out.String())
	}
	r = newUpdRig(t)
	if code := r.run("y\n"); code != 0 || len(r.installed) != 1 {
		t.Errorf("confirmed: exit %d installed %v: %s", code, r.installed, r.errb.String())
	}

	// Up to date: nothing to ask.
	r = newUpdRig(t)
	r.latest.Version = "0.9.0"
	if code := r.run(""); code != 0 || len(r.installed) != 0 || !strings.Contains(r.out.String(), "up to date") {
		t.Errorf("up to date: exit %d %q", code, r.out.String())
	}
}

func TestUpdateCannotInstall(t *testing.T) {
	cases := map[string]func(*updateDeps){
		"dev build":             func(d *updateDeps) { d.Version = "dev" },
		"run from a disk image": func(d *updateDeps) { d.Exe = "/Volumes/Zenmark/Zenmark.app/Contents/MacOS/zenmd" },
		"folder not writable":   func(d *updateDeps) { d.Writable = func(string) bool { return false } },
	}
	for why, mut := range cases {
		r := newUpdRig(t)
		mut(&r.deps)
		code := r.run("", "--yes")
		if code != 1 || !strings.Contains(r.errb.String(), why) || !strings.Contains(r.errb.String(), "https://github.com/zenmark-org/zenmd/releases/latest") {
			t.Errorf("%s: exit %d %q", why, code, r.errb.String())
		}
		if r.downloads != 0 || len(r.installed) != 0 {
			t.Errorf("%s: acted anyway", why)
		}
	}
}

func TestUpdateNotInCLIBuild(t *testing.T) {
	old := BuildKind
	BuildKind = "command line"
	t.Cleanup(func() { BuildKind = old })
	r := newUpdRig(t)
	fetched := false
	r.deps.Fetch = func(context.Context) ([]byte, []byte, error) { fetched = true; return nil, nil, errors.New("no") }
	for _, args := range [][]string{{}, {"--check"}, {"--yes"}} {
		if code := r.run("", args...); code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
		want := "zenmd update is part of the Zenmark app; on this system, download a new release from https://github.com/zenmark-org/zenmd/releases"
		if !strings.Contains(r.errb.String(), want) {
			t.Errorf("%v: message %q", args, r.errb.String())
		}
	}
	if fetched {
		t.Error("the command-line build made a request")
	}
}

func TestInstallUpdateMode(t *testing.T) {
	var got []any
	old := installHelper
	installHelper = func(pid int, staged, target string) error { got = []any{pid, staged, target}; return nil }
	t.Cleanup(func() { installHelper = old })
	var errb bytes.Buffer
	if code := runInstallUpdate([]string{"123", "/c/Zenmark.app", "/Applications/My Apps/Zenmark.app"}, &errb); code != 0 {
		t.Fatalf("exit %d %s", code, errb.String())
	}
	if len(got) != 3 || got[0] != 123 || got[1] != "/c/Zenmark.app" || got[2] != "/Applications/My Apps/Zenmark.app" {
		t.Errorf("got %v", got)
	}
	for _, args := range [][]string{{}, {"x", "/a", "/b"}, {"1", "/a"}, {"1", "/a", "/b", "/c"}, {"-1", "/a", "/b"}} {
		if code := runInstallUpdate(args, &errb); code == 0 {
			t.Errorf("%v accepted", args)
		}
	}
	installHelper = func(int, string, string) error { return errors.New("rename failed") }
	if code := runInstallUpdate([]string{"1", "/a", "/b"}, &errb); code != 1 {
		t.Errorf("a failed install: exit %d", code)
	}
}

func TestRunDispatchesUpdate(t *testing.T) {
	old := BuildKind
	BuildKind = "command line"
	t.Cleanup(func() { BuildKind = old })
	var out, errb bytes.Buffer
	if code := Run([]string{"update", "--check"}, t.TempDir(), &out, &errb, nil, nil, nil, nil); code != 2 || !strings.Contains(errb.String(), "zenmd update is part of the Zenmark app") {
		t.Errorf("exit %d: %q", code, errb.String())
	}
	if !strings.Contains(usage, "zenmd update [--check] [--yes]") {
		t.Error("zenmd help does not list update")
	}
}
