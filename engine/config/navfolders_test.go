package config

import (
	"strings"
	"testing"
)

func TestNavFoldersKey(t *testing.T) {
	var nilCfg *Config
	if !Default().NavFolders() || !nilCfg.NavFolders() {
		t.Error("auto is the default")
	}
	c := loadChecks(t, "", "nav:\n  folders: off\n")
	if c.NavFolders() || len(c.Warnings()) != 0 {
		t.Errorf("off: %v %v", c.NavFolders(), c.Warnings())
	}
	if c := loadChecks(t, "", "nav:\n  folders: auto\n"); !c.NavFolders() || len(c.Warnings()) != 0 {
		t.Errorf("auto: %v", c.Warnings())
	}
	// the global file sets it, the folder's file wins
	if c := loadChecks(t, "nav:\n  folders: off\n", ""); c.NavFolders() {
		t.Error("global off")
	}
	if c := loadChecks(t, "nav:\n  folders: off\n", "nav:\n  folders: auto\n"); !c.NavFolders() {
		t.Error("the folder's auto wins over the global off")
	}
	if c := loadChecks(t, "nav:\n  folders: auto\n", "nav:\n  folders: off\n"); c.NavFolders() {
		t.Error("the folder's off wins over the global auto")
	}
	// bad values warn and count as auto
	for _, bad := range []string{"nav:\n  folders: maybe\n", "nav:\n  folders: true\n", "nav:\n  folders: 3\n", "nav: off\n", "nav:\n  - folders\n"} {
		c := loadChecks(t, "", bad)
		if !c.NavFolders() {
			t.Errorf("%q counts as auto", bad)
		}
		if w := c.Warnings(); len(w) != 1 || !strings.Contains(w[0], "nav") {
			t.Errorf("%q: warnings %v", bad, w)
		}
	}
	// a bad folder value is auto even under a global off
	if c := loadChecks(t, "nav:\n  folders: off\n", "nav:\n  folders: maybe\n"); !c.NavFolders() {
		t.Error("bad value is auto")
	}
	// an unknown key under nav warns and is ignored
	c = loadChecks(t, "", "nav:\n  folders: off\n  sort: title\n")
	if c.NavFolders() {
		t.Error("the known key still applies")
	}
	if w := c.Warnings(); len(w) != 1 || !strings.Contains(w[0], "nav.sort") {
		t.Errorf("warnings %v", w)
	}
	if c := loadChecks(t, "", "nav:\n"); !c.NavFolders() || len(c.Warnings()) != 0 {
		t.Errorf("empty nav: %v", c.Warnings())
	}
	if len(loadChecks(t, "", "nav:\n  folders: off\n").Extra) != 0 {
		t.Error("nav is not an unknown key")
	}
}
