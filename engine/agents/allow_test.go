package agents

import (
	"os"
	"path/filepath"
	"testing"
)

// Behaviour 24: Allow is remembered for the agent and its command (the program's full path, its arguments and its env:
// names), in one file beside config.yml, mode 0600; changing the command asks again; the app and zenmd ask share it.
func TestAllowed(t *testing.T) {
	dir := t.TempDir()
	a := Agent{ID: "claude", Run: []string{"claude", "-p"}, Env: []string{"A"}, Found: "/usr/local/bin/claude"}
	s := NewStore(dir)
	if s.Allowed(a) {
		t.Fatal("allowed before anything was said")
	}
	if err := s.Allow(a); err != nil {
		t.Fatal(err)
	}
	if !s.Allowed(a) {
		t.Fatal("not allowed after Allow")
	}
	// Another store on the same folder (zenmd ask beside the app) sees it.
	if !NewStore(dir).Allowed(a) {
		t.Error("a second store does not share the permission")
	}
	// The file is beside config.yml, readable by the user only.
	path := StorePath(dir)
	if filepath.Dir(path) != dir {
		t.Errorf("the file is at %s", path)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", fi.Mode().Perm())
	}
	// No temporary files are left.
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("the folder has %d entries", len(entries))
	}

	changed := map[string]Agent{
		"the program": {ID: "claude", Run: []string{"claude", "-p"}, Env: []string{"A"}, Found: "/opt/homebrew/bin/claude"},
		"an argument": {ID: "claude", Run: []string{"claude", "-p", "--verbose"}, Env: []string{"A"}, Found: "/usr/local/bin/claude"},
		"an env name": {ID: "claude", Run: []string{"claude", "-p"}, Env: []string{"A", "B"}, Found: "/usr/local/bin/claude"},
		"no env":      {ID: "claude", Run: []string{"claude", "-p"}, Found: "/usr/local/bin/claude"},
		"the id":      {ID: "other", Run: []string{"claude", "-p"}, Env: []string{"A"}, Found: "/usr/local/bin/claude"},
		"split args":  {ID: "claude", Run: []string{"claude", "-", "p"}, Env: []string{"A"}, Found: "/usr/local/bin/claude"},
		"not found":   {ID: "claude", Run: []string{"claude", "-p"}, Env: []string{"A"}},
		"joined":      {ID: "claude", Run: []string{"claude -p"}, Env: []string{"A"}, Found: "/usr/local/bin/claude"},
	}
	for what, c := range changed {
		if s.Allowed(c) {
			t.Errorf("still allowed after %s changed", what)
		}
	}
	// The order of the env names does not matter.
	two := Agent{ID: "x", Run: []string{"p"}, Env: []string{"B", "A"}, Found: "/p"}
	if err := s.Allow(two); err != nil {
		t.Fatal(err)
	}
	if !s.Allowed(Agent{ID: "x", Run: []string{"p"}, Env: []string{"A", "B"}, Found: "/p"}) {
		t.Error("the order of env: names matters")
	}

	// Forget takes the permission back, for that agent only.
	if err := s.Forget("claude"); err != nil {
		t.Fatal(err)
	}
	if s.Allowed(a) || !s.Allowed(two) {
		t.Error("Forget did not forget exactly that agent")
	}
	if err := s.Forget("never-allowed"); err != nil {
		t.Errorf("forgetting an unknown agent: %v", err)
	}
	// Asking again after a change replaces the old permission.
	if err := s.Allow(changed["an argument"]); err != nil {
		t.Fatal(err)
	}
	if s.Allowed(a) || !s.Allowed(changed["an argument"]) {
		t.Error("the old command is still allowed")
	}
}

func TestAllowedWithDamagedFile(t *testing.T) {
	dir := t.TempDir()
	a := Agent{ID: "x", Run: []string{"p"}, Found: "/p"}
	if err := os.WriteFile(StorePath(dir), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewStore(dir)
	if s.Allowed(a) {
		t.Error("a damaged file allowed an agent")
	}
	if err := s.Allow(a); err != nil {
		t.Fatal(err)
	}
	if !NewStore(dir).Allowed(a) {
		t.Error("the file was not repaired")
	}
	// A file that says yes to everything is not trusted.
	if err := os.WriteFile(StorePath(dir), []byte(`{"allowed":{"x":"yes"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if NewStore(dir).Allowed(a) {
		t.Error("a made-up entry allowed an agent")
	}
	// An agent that has no program is never allowed.
	nf := Agent{ID: "y", Run: []string{"p"}}
	_ = NewStore(dir).Allow(nf)
	if NewStore(dir).Allowed(nf) {
		t.Error("an agent whose program was not found was allowed")
	}
}
