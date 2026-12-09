package updates

import "testing"

func TestCannotInstall(t *testing.T) {
	ok := Identity{TeamID: "ABCDE12345", BundleID: "org.zenmark.zenmark", Version: "0.9.0"}
	app := "/Applications/Zenmark.app/Contents/MacOS/zenmd"
	cases := []struct {
		name, version, exe string
		id                 Identity
		want               string
	}{
		{"fine", "0.9.0", app, ok, ""},
		{"dev build", "dev", app, ok, "dev build"},
		{"empty version", "", app, ok, "dev build"},
		{"ad hoc", "0.9.0", app, Identity{BundleID: "org.zenmark.zenmark"}, "not signed"},
		{"disk image", "0.9.0", "/Volumes/Zenmark 0.9.0/Zenmark.app/Contents/MacOS/zenmd", ok, "run from a disk image"},
		{"translocated", "0.9.0", "/private/var/folders/ab/T/AppTranslocation/1234/d/Zenmark.app/Contents/MacOS/zenmd", ok, "run from a disk image"},
		{"not a bundle", "0.9.0", "/usr/local/bin/zenmd", ok, "not signed"},
	}
	for _, c := range cases {
		if got := CannotInstall(c.version, c.exe, c.id); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

func TestAppBundle(t *testing.T) {
	for exe, want := range map[string]string{
		"/Applications/Zenmark.app/Contents/MacOS/zenmd":               "/Applications/Zenmark.app",
		"/Users/me/My Apps/Zenmark.app/Contents/MacOS/zenmd":           "/Users/me/My Apps/Zenmark.app",
		"/usr/local/bin/zenmd":                                         "",
		"/Applications/Zenmark.app/Contents/Helpers/vale":              "/Applications/Zenmark.app",
		"/x/Zenmark.app.old/Contents/MacOS/zenmd":                      "",
	} {
		if got := AppBundle(exe); got != want {
			t.Errorf("AppBundle(%q) = %q, want %q", exe, got, want)
		}
	}
}

func TestFolderWritable(t *testing.T) {
	d := t.TempDir()
	if !FolderWritable(d + "/Zenmark.app") {
		t.Error("a temp folder is writable")
	}
	if FolderWritable("/nonexistent-zenmark-folder/Zenmark.app") {
		t.Error("a missing folder is not writable")
	}
}
