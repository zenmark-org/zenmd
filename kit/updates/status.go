package updates

import "time"

// State is where an update is: the value of Status.State.
type State string

const (
	StateIdle          State = "idle"
	StateChecking      State = "checking"
	StateUpToDate      State = "up-to-date"
	StateAvailable     State = "available"
	StateDownloading   State = "downloading"
	StateReady         State = "ready"
	StateError         State = "error"
	StateCannotInstall State = "cannot-install"
)

// Prefs are the three global settings (config.yml, `updates:`). Check is
// daily, weekly or off; Download is auto or ask; Install is on-quit or ask.
type Prefs struct {
	Check    string `json:"check"`
	Download string `json:"download"`
	Install  string `json:"install"`
}

// DefaultPrefs are the settings of a Mac that has none.
func DefaultPrefs() Prefs { return Prefs{Check: "daily", Download: "auto", Install: "on-quit"} }

// Normalize replaces each value that is not one of the allowed ones by its default.
func (p Prefs) Normalize() Prefs {
	d := DefaultPrefs()
	if !oneOf(p.Check, "daily", "weekly", "off") {
		p.Check = d.Check
	}
	if !oneOf(p.Download, "auto", "ask") {
		p.Download = d.Download
	}
	if !oneOf(p.Install, "on-quit", "ask") {
		p.Install = d.Install
	}
	return p
}

// Valid reports whether every value is an allowed one.
func (p Prefs) Valid() bool { return p == p.Normalize() }

func oneOf(s string, list ...string) bool {
	for _, x := range list {
		if s == x {
			return true
		}
	}
	return false
}

// Status is what the app and the command line show. Error is plain text for the
// user, never a technical detail.
type Status struct {
	Current   string    `json:"current"`
	Latest    string    `json:"latest"`
	State     State     `json:"state"`
	Notes     string    `json:"notes"`
	Date      string    `json:"date"`
	Error     string    `json:"error"`
	Why       string    `json:"why"` // for cannot-install: "dev build", "not signed", "run from a disk image", "folder not writable"
	CheckedAt time.Time `json:"checkedAt"`
	// Progress is the percent downloaded while State is downloading.
	Progress int `json:"progress"`
	// Note is a message for the next look at Settings › Updates (an install that failed, or "Drag Zenmark to
	// Applications to finish the update"); it is given once.
	Note string `json:"note"`
	// Updated and UpdatedNotes tell, once, that the app was updated to this version.
	Updated      string `json:"updated"`
	UpdatedNotes string `json:"updatedNotes"`
	Prefs        Prefs  `json:"prefs"`
}
