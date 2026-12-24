package agents

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/zenmark-org/zenmd/engine/config"
)

// NotAllowed is the start of the message of ErrNotAllowed: the frontend recognises the refusal by it.
const NotAllowed = "agent not allowed"

// ErrNotAllowed is what asking an agent that was not allowed gives.
var ErrNotAllowed = errors.New(NotAllowed)

// StoreFile is the permission file's name, beside config.yml.
const StoreFile = "agents-allowed.json"

// StorePath is the permission file in the settings folder dir.
func StorePath(dir string) string { return filepath.Join(dir, StoreFile) }

// Key is what a permission is for: the agent's id, the full path of its program, its arguments and the names of its
// extra variables. Changing any of them is another command, which asks again.
//
// An agent that is a model server has no program: its permission is for the id, the address and the model.
func (a Agent) Key() string {
	if a.Endpoint != "" {
		return strings.Join([]string{a.ID, KindEndpoint, a.Endpoint, a.Model}, "\x00")
	}
	env := slices.Clone(a.Env)
	slices.Sort(env)
	parts := []string{a.ID, a.Found, strings.Join(a.Run, "\x1f"), strings.Join(env, "\x1f"), a.Preset}
	return strings.Join(parts, "\x00")
}

func fingerprint(a Agent) string {
	h := sha256.Sum256([]byte(a.Key()))
	return hex.EncodeToString(h[:])
}

// Store remembers which agents the user allowed to receive text, in one file beside config.yml (mode 0600) that the app
// and `zenmd ask` share. A permission is the fingerprint of the command, never a yes for an id alone.
type Store struct {
	path string
	mu   sync.Mutex
}

// NewStore is the store in the settings folder dir (the folder of config.yml).
func NewStore(dir string) *Store { return &Store{path: StorePath(dir)} }

type storeFile struct {
	Version int               `json:"version"`
	Allowed map[string]string `json:"allowed"`
	// Images is the permission to receive photos, an entry of its own; Sees is the models that passed the picture check.
	Images map[string]string `json:"images,omitempty"`
	Sees   map[string]bool   `json:"sees,omitempty"`
}

// read is the file; a missing or damaged one has no permissions.
func (s *Store) read() storeFile {
	f := storeFile{Version: 1, Allowed: map[string]string{}}
	b, err := os.ReadFile(s.path)
	if err != nil || len(b) > 1<<20 {
		return f
	}
	var got storeFile
	if json.Unmarshal(b, &got) != nil || got.Allowed == nil {
		return f
	}
	got.Version = 1
	return got
}

func (s *Store) write(f storeFile) error {
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return config.WriteAtomic(s.path, append(b, '\n'), 0o600)
}

// Allowed reports whether this very command was allowed. An agent whose program was not found never is (a server has no program).
func (s *Store) Allowed(a Agent) bool {
	if !a.Usable() {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read().Allowed[a.ID] == fingerprint(a)
}

// Allow remembers the agent and its command; an older permission of the same id is replaced.
func (s *Store) Allow(a Agent) error {
	if !a.Usable() {
		return errors.New("The program of this agent was not found, so it cannot be allowed.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.read()
	f.Allowed[a.ID] = fingerprint(a)
	return s.write(f)
}

// Forget takes the permission of the agent id back.
func (s *Store) Forget(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.read()
	_, text := f.Allowed[id]
	_, photos := f.Images[id]
	if !text && !photos {
		return nil
	}
	delete(f.Allowed, id)
	delete(f.Images, id)
	return s.write(f)
}
