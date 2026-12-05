package app

import "github.com/zenmark-org/zenmd/engine/session"

// CheckInfo is one check of this build for Settings › Checks (ui/check-settings):
// its id, name and summary, what config.yml and .zenmd.yml say, and what applies.
type CheckInfo = session.CheckInfo

// Checks lists the checks of this build (spelling only with Vale, lini only
// with the Lini add-on) with their values for the open folder.
func (z *Zen) Checks() []CheckInfo { return z.s.Checks() }

// SetCheck turns a check on or off in config.yml ("global") or the open
// folder's .zenmd.yml ("workspace"); the open pages are checked again.
func (z *Zen) SetCheck(id, which string, on bool) error { return z.s.SetCheck(id, which, on) }
