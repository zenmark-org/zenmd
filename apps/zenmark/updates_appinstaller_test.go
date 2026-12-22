package app

import (
	"time"

	"testing"

	"github.com/zenmark-org/zenmd/kit/updates"
)

// On Windows (packaging/windows, phase 3) the MSIX App Installer file does the updating: Windows checks it at
// launch and in the background. The app never fetches the macOS feed there; Check for Updates… opens the
// App Installer file, which shows the update in App Installer.

func TestAppInstallerMenuOpensTheInstallerFile(t *testing.T) {
	r := newUpdRig(t)
	u := r.start(func(o *updatesOptions) { o.AppInstaller = true })
	u.Start()
	u.MenuAction(func() { t.Error("Settings was shown") })
	if len(r.opened) != 1 || r.opened[0] != appInstallerURL {
		t.Errorf("opened %q, want the App Installer file", r.opened)
	}
	if r.fetches != 0 {
		t.Errorf("fetched the feed %d times", r.fetches)
	}
}

func TestAppInstallerCheckOpensTheInstallerFile(t *testing.T) {
	r := newUpdRig(t)
	u := r.start(func(o *updatesOptions) { o.AppInstaller = true })
	st, err := u.CheckForUpdates()
	if err != nil {
		t.Fatal(err)
	}
	if len(r.opened) != 1 || r.opened[0] != appInstallerURL {
		t.Errorf("opened %q", r.opened)
	}
	if st.State != updates.StateIdle || st.Note == "" || r.fetches != 0 {
		t.Errorf("status %+v, fetches %d", st, r.fetches)
	}
	if got := u.MenuLabel(); got != "Check for Updates…" {
		t.Errorf("menu label %q", got)
	}
}

// The schedule never runs: no check 30 seconds after launch.
func TestAppInstallerHasNoSchedule(t *testing.T) {
	r := newUpdRig(t)
	u := r.start(func(o *updatesOptions) { o.AppInstaller = true })
	u.Start()
	r.clock.Advance(48 * time.Hour)
	if r.fetches != 0 {
		t.Errorf("fetched the feed %d times", r.fetches)
	}
}

func TestAppInstallerURLIsTheLatestRelease(t *testing.T) {
	const want = "https://github.com/zenmark-org/zenmd/releases/latest/download/Zenmark.appinstaller"
	if appInstallerURL != want {
		t.Errorf("appInstallerURL = %q, want %q", appInstallerURL, want)
	}
}
