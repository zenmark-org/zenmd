package session

import (
	"fmt"
	"log/slog"

	"github.com/zenmark-org/zenmd/builtins/plugins/lini"
	"github.com/zenmark-org/zenmd/engine/config"
)

// CheckInfo is one check as Settings › Checks shows it: what it finds, what each config file says and
// what applies to the open folder.
type CheckInfo struct {
	ID      string `json:"id"`      // "spelling"
	Name    string `json:"name"`    // "Spelling and style"
	Summary string `json:"summary"` // what it finds
	Global  *bool  `json:"global"`  // config.yml's value, nil when unset
	Folder  *bool  `json:"folder"`  // .zenmd.yml's value, nil when unset or no folder
	On      bool   `json:"on"`      // what applies to the open folder
}

var checkTexts = map[string][2]string{
	"spelling":  {"Spelling and style", "Vale's alerts on the words and style of a page."},
	"structure": {"Page structure", "Sections and headings a page template or layout needs and the page lacks."},
	"links":     {"Links and images", "Links and images whose target is missing from the folder."},
	"lini":      {"Lini figures", "The errors and warnings of the lini tool for the figures of a page."},
}

// hasCheck says whether this build has the check: spelling needs the text linter (the vale add-on), lini
// needs the lini add-on's checker; structure and links are always there.
func hasCheck(id string) bool {
	switch id {
	case "spelling":
		return currentLinter() != nil
	case "lini":
		return lini.HasCheck()
	}
	return true
}

// Checks lists the checks this build has, in the order of the settings, with the value of each config file
// and the one that applies to the open folder.
func (s *Session) Checks() []CheckInfo {
	s.mu.Lock()
	cfg := s.cfg
	single := s.ws != nil && s.ws.Single()
	open := s.ws != nil
	s.mu.Unlock()
	global, folder := map[string]bool{}, map[string]bool{}
	if src, err := s.configSource("global"); err == nil {
		global = config.CheckValues([]byte(src))
	}
	if open && !single {
		if src, err := s.configSource("workspace"); err == nil {
			folder = config.CheckValues([]byte(src))
		}
	}
	var out []CheckInfo
	for _, id := range config.CheckIDs {
		if !hasCheck(id) {
			continue
		}
		c := CheckInfo{ID: id, Name: checkTexts[id][0], Summary: checkTexts[id][1], On: cfg.Check(id)}
		if v, ok := global[id]; ok {
			c.Global = &v
		}
		if v, ok := folder[id]; ok {
			c.Folder = &v
		}
		out = append(out, c)
	}
	return out
}

// SetCheck turns a check on or off in config.yml ("global") or the open folder's .zenmd.yml ("workspace"):
// only the check: block changes (comments and other keys stay; the file is created when there is none), and
// the open page is checked again. It is a write, so it goes through the read-only guard.
func (s *Session) SetCheck(id, which string, on bool) (err error) {
	defer s.logFail("SetCheck", &err)
	if err := s.writable(); err != nil {
		return err
	}
	if which != "global" && which != "workspace" {
		return fmt.Errorf("unknown settings file %q", which)
	}
	if !hasCheck(id) {
		return fmt.Errorf("check %s is not in this build", id)
	}
	src, err := s.configSource(which)
	if err != nil {
		return err
	}
	out, err := config.SetCheck([]byte(src), id, on)
	if err != nil {
		return err
	}
	if string(out) == src && src != "" {
		return nil // already so
	}
	if err := s.saveConfig(which, string(out)); err != nil {
		return err
	}
	logApp(slog.LevelInfo, "check switched", "id", id, "file", which, "on", on)
	return nil
}
