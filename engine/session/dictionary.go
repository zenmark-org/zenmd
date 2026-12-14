package session

import (
	"log/slog"
	"strings"
	"sync"

	"github.com/zenmark-org/zenmd/engine/config"
)

// EventDictionaryChanged (no payload) follows a word added to or removed from the dictionary: every window checks
// its page again, so the marks follow without a reload.
const EventDictionaryChanged = "dictionary:changed"

// spellingCheck says whether a Vale check is a spelling check: Vale.Spelling, or any check whose name ends in
// .Spelling.
func spellingCheck(check string) bool { return strings.HasSuffix(check, ".Spelling") }

// spellingMemory is what the last lint of each page found that spelling marks, for SelectionInfo: the alerts as Vale
// gave them, before the dictionary took its words out, so a word added later still reads as marked (and is then
// known). It lives for the open folder.
type spellingMemory struct {
	mu     sync.Mutex
	root   string
	alerts map[string][]string // page -> the words spelling marked
}

const maxRemembered = 64 // pages

func (m *spellingMemory) remember(root, path string, words []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.root != root || m.alerts == nil {
		m.root, m.alerts = root, map[string][]string{}
	}
	if len(m.alerts) >= maxRemembered {
		for k := range m.alerts {
			delete(m.alerts, k)
			break
		}
	}
	m.alerts[path] = words
}

func (m *spellingMemory) marked(root, path, word string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.root != root {
		return false
	}
	for _, w := range m.alerts[path] {
		if w == word {
			return true
		}
	}
	return false
}

// AddWord adds a word to the dictionary: of the open folder (.zenmd.yml, created when there is none) or, with
// global, of every folder (config.yml). Only the dictionary: key changes. Every window is told
// (dictionary:changed). It is a write, so it goes through the read-only guard. The word is never logged.
func (s *Session) AddWord(word string, global bool) (err error) {
	defer s.logFail("AddWord", &err)
	return s.editDictionary(word, global, true)
}

// RemoveWord takes a word out of the dictionary (Undo of AddWord, and zenmd dictionary remove).
func (s *Session) RemoveWord(word string, global bool) (err error) {
	defer s.logFail("RemoveWord", &err)
	return s.editDictionary(word, global, false)
}

func (s *Session) editDictionary(word string, global, add bool) error {
	if err := s.writable(); err != nil {
		return err
	}
	which := "workspace"
	if global {
		which = "global"
	}
	src, err := s.configSource(which)
	if err != nil {
		return err
	}
	words := []string{strings.TrimSpace(word)}
	var out []byte
	if add {
		out, err = config.AddWords([]byte(src), words)
	} else {
		out, err = config.RemoveWords([]byte(src), words)
	}
	if err != nil {
		return err
	}
	if string(out) == src {
		return nil // already so
	}
	if err := s.saveConfig(which, string(out)); err != nil {
		return err
	}
	logApp(slog.LevelInfo, "dictionary changed", "file", which, "added", add, "size", len(word))
	s.emit(EventDictionaryChanged, nil)
	return nil
}
