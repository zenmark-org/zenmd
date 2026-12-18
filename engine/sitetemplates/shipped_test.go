package sitetemplates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An install from before fingerprints has none in its record. A copy that is
// exactly a version zen shipped was never edited: it follows the built-in,
// also when an update was once written beside it and the record moved on.
func TestInstallAdoptsOldCopies(t *testing.T) {
	for _, recorded := range []string{"1.0.0", "1.1.0"} {
		dir := filepath.Join(t.TempDir(), "templates")
		old := builtinsFS("1.0.0")
		if err := Install(dir, old); err != nil {
			t.Fatal(err)
		}
		copyDir := filepath.Join(dir, "blueprints", "techdocs")
		fp, err := fingerprintDir(copyDir)
		if err != nil {
			t.Fatal(err)
		}
		was := shipped
		shipped = map[string][]string{"techdocs": {"sha256:other", fp}}
		defer func() { shipped = was }()
		record := "installed:\n  techdocs: " + recorded + "\n  planner: 2.0.0\n"
		put(t, dir, map[string]string{"blueprints/.zen-templates.yml": record})

		// Edited: left alone, whatever the record says.
		readme := read(t, dir, "blueprints/techdocs/README.md")
		put(t, dir, map[string]string{"blueprints/techdocs/README.md": "mine"})
		if err := Install(dir, builtinsFS("1.1.0")); err != nil {
			t.Fatal(err)
		}
		if read(t, dir, "blueprints/techdocs/README.md") != "mine" || strings.Contains(read(t, dir, "blueprints/techdocs/blueprint.yml"), "1.1.0") {
			t.Fatalf("%s: an edited copy changed", recorded)
		}

		// Exactly as shipped: updated in place, and recorded with a fingerprint.
		put(t, dir, map[string]string{"blueprints/techdocs/README.md": readme})
		if err := Install(dir, builtinsFS("1.1.0")); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(read(t, dir, "blueprints/techdocs/blueprint.yml"), "1.1.0") {
			t.Errorf("%s: an untouched old copy was not updated", recorded)
		}
		rec := readRecord(filepath.Join(dir, "blueprints"))
		if now, _ := fingerprintDir(copyDir); rec.Installed["techdocs"] != "1.1.0" || rec.Fingerprints["techdocs"] != now {
			t.Errorf("%s: record %+v", recorded, rec)
		}
		// A copy zen never shipped gets no fingerprint.
		if rec.Fingerprints["planner"] != "" {
			t.Errorf("%s: planner was adopted", recorded)
		}

		// Deleted stays deleted.
		if err := os.RemoveAll(copyDir); err != nil {
			t.Fatal(err)
		}
		put(t, dir, map[string]string{"blueprints/.zen-templates.yml": record})
		if err := Install(dir, builtinsFS("1.1.0")); err != nil {
			t.Fatal(err)
		}
		if fileExists(copyDir) {
			t.Errorf("%s: a deleted copy came back", recorded)
		}
	}
}
