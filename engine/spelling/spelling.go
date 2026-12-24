// Package spelling holds the languages Vale checks spelling against besides its own English: the ones Zenmark offers
// (downloaded only when asked, from a built-in address with a built-in checksum) and the dictionary files you add.
//
// The store is one folder, spelling/ beside config.yml, shared by all folders: <id>.dic and <id>.aff (Hunspell files,
// prepared for Vale), <id>.yml (what it is) and <id>.license.txt. The .yml is written last and removed first: a
// language without it does not exist. The package uses only the standard library.
package spelling

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// English is Vale's own language: it is always installed and has no files.
const English = "en"

// Language is one language of the list.
type Language struct {
	ID, Name, Version, Source, License string
	Installed, WordList                bool
}

// Try is the trial run: it loads the language id from dir (dir/<id>.dic and .aff) with Vale. A nil Try is skipped.
type Try func(ctx context.Context, dir, id string) error

// Store is the folder of installed languages. With an empty Dir nothing is installed and nothing can be.
type Store struct{ Dir string }

// StoreFor is the store beside the settings file config.yml ("" gives a store with no folder).
func StoreFor(configPath string) Store {
	if configPath == "" {
		return Store{}
	}
	return Store{Dir: filepath.Join(filepath.Dir(configPath), "spelling")}
}

var idRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// ValidID reports whether id can name a language: lower-case letters, digits, - and _.
func ValidID(id string) bool { return idRE.MatchString(id) }

var regionRE = regexp.MustCompile(`^([a-z]{2,3})[-_][a-z]{2}([-_].*)?$`)

// NormalizeID is an id as it is compared: lower case, without a region (ro-RO is ro).
func NormalizeID(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	if m := regionRE.FindStringSubmatch(id); m != nil {
		return m[1]
	}
	return id
}

// idFor is the id of a dictionary file: its name in lower case, without the region (fr_FR.dic is fr).
func idFor(path string) string {
	name := filepath.Base(path)
	name = NormalizeID(strings.TrimSuffix(name, filepath.Ext(name)))
	name = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' {
			return r
		}
		return '-'
	}, name)
	name = strings.Trim(name, "-_")
	return name[:min(len(name), 32)]
}

// names are the names of common languages, for files added with no --name.
var names = map[string]string{
	"bg": "Bulgarian", "ca": "Catalan", "cs": "Czech", "da": "Danish", "de": "German", "el": "Greek", "es": "Spanish",
	"fr": "French", "hr": "Croatian", "hu": "Hungarian", "it": "Italian", "nb": "Norwegian", "nl": "Dutch",
	"pl": "Polish", "pt": "Portuguese", "ro": "Romanian", "ru": "Russian", "sk": "Slovak", "sl": "Slovenian",
	"sr": "Serbian", "sv": "Swedish", "tr": "Turkish", "uk": "Ukrainian",
}

var english = Language{ID: English, Name: "English", Source: "Built in", Installed: true}

// files of one language, the .yml (the commit point) last.
func filesOf(id string) []string {
	return []string{id + ".dic", id + ".aff", id + ".license.txt", id + ".yml"}
}

// Installed returns the language id when its files are there.
func (s Store) Installed(id string) (Language, bool) {
	if id == English {
		return english, true
	}
	if s.Dir == "" || !ValidID(id) {
		return Language{}, false
	}
	for _, f := range []string{id + ".dic", id + ".aff"} {
		if fi, err := os.Lstat(filepath.Join(s.Dir, f)); err != nil || !fi.Mode().IsRegular() {
			return Language{}, false
		}
	}
	b, err := readRegular(filepath.Join(s.Dir, id+".yml"), 64<<10)
	if err != nil {
		return Language{}, false
	}
	l := Language{ID: id, Name: id, Installed: true}
	for _, line := range strings.Split(string(b), "\n") {
		key, val, _ := strings.Cut(line, ": ")
		if v, err := strconv.Unquote(val); err == nil {
			switch key {
			case "name":
				l.Name = v
			case "version":
				l.Version = v
			case "source":
				l.Source = v
			case "license":
				l.License = v
			}
		} else if key == "wordlist" {
			l.WordList = val == "true"
		}
	}
	return l, true
}

// meta is the text of a language's .yml.
func meta(l Language, checksum string) []byte {
	return fmt.Appendf(nil, "name: %s\nsource: %s\nversion: %s\nlicense: %s\nchecksum: %s\nwordlist: %t\n",
		strconv.Quote(l.Name), strconv.Quote(l.Source), strconv.Quote(l.Version), strconv.Quote(l.License),
		strconv.Quote(checksum), l.WordList)
}

// List is English, then the installed languages by name, then the offered ones that are not installed.
func (s Store) List() ([]Language, error) {
	var installed []Language
	if s.Dir != "" {
		entries, err := os.ReadDir(s.Dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("could not read the spelling folder: %w", err)
		}
		for _, e := range entries {
			if id, ok := strings.CutSuffix(e.Name(), ".yml"); ok && id != English {
				if l, ok := s.Installed(id); ok {
					installed = append(installed, l)
				}
			}
		}
	}
	sort.Slice(installed, func(i, j int) bool {
		if installed[i].Name != installed[j].Name {
			return installed[i].Name < installed[j].Name
		}
		return installed[i].ID < installed[j].ID
	})
	out := append([]Language{english}, installed...)
	for _, o := range Offered() {
		if _, ok := s.Installed(o.ID); !ok {
			out = append(out, o)
		}
	}
	return out, nil
}

// Remove deletes the files of a language. English cannot be removed.
func (s Store) Remove(id string) error {
	if id == English {
		return errors.New("English is built in and cannot be removed; turn it off with zenmd spelling use")
	}
	if _, ok := s.Installed(id); !ok {
		return fmt.Errorf("%s is not installed", id)
	}
	unlock, err := s.Lock()
	if err != nil {
		return err
	}
	defer unlock()
	files := filesOf(id)
	for i := len(files) - 1; i >= 0; i-- { // the .yml first
		if err := os.Remove(filepath.Join(s.Dir, files[i])); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("could not remove %s: %w", id, err)
		}
	}
	return nil
}

const (
	lockWait  = 10 * time.Second
	lockStale = 30 * time.Second // a lock is held for a few renames: an old one was left by a stopped process
)

// Lock keeps other processes and goroutines from changing the store (and the settings that go with it) until unlock.
func (s Store) Lock() (unlock func(), err error) {
	if s.Dir == "" {
		return nil, errors.New("no settings folder on this system")
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return nil, fmt.Errorf("could not make the spelling folder: %w", err)
	}
	path := filepath.Join(s.Dir, ".lock")
	for start := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			f.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		if fi, serr := os.Stat(path); serr == nil && time.Since(fi.ModTime()) > lockStale {
			_ = os.Remove(path)
		}
		if time.Since(start) > lockWait {
			return nil, fmt.Errorf("the spelling folder is busy: %w", err)
		}
	}
}

// keep stages the files of a language in a folder of the store, tries them there and moves them into place. A failure
// or a stop leaves what was there before.
func (s Store) keep(ctx context.Context, l Language, files map[string][]byte, try Try) error {
	if s.Dir == "" {
		return errors.New("no settings folder on this system")
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return fmt.Errorf("could not make the spelling folder: %w", err)
	}
	// Folders left by a process that was killed.
	old, _ := filepath.Glob(filepath.Join(s.Dir, ".stage-*"))
	for _, d := range old {
		if fi, err := os.Stat(d); err == nil && time.Since(fi.ModTime()) > time.Hour {
			_ = os.RemoveAll(d)
		}
	}
	stage, err := os.MkdirTemp(s.Dir, ".stage-*")
	if err != nil {
		return fmt.Errorf("could not write to the spelling folder: %w", err)
	}
	defer os.RemoveAll(stage)
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(stage, name), b, 0o644); err != nil {
			return fmt.Errorf("could not write %s: %w", name, err)
		}
	}
	if try != nil {
		if err := try(ctx, stage, l.ID); err != nil && ctx.Err() == nil {
			return fmt.Errorf("Vale cannot load %s: %w", l.Name, err)
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	unlock, err := s.Lock()
	if err != nil {
		return err
	}
	defer unlock()

	names := filesOf(l.ID)
	// The old files step aside, the .yml first; on a failure they come back, the .yml last.
	var aside []string
	restore := func() {
		for _, n := range names {
			_ = os.Remove(filepath.Join(s.Dir, n))
		}
		for i := len(aside) - 1; i >= 0; i-- {
			_ = os.Rename(filepath.Join(stage, "old-"+aside[i]), filepath.Join(s.Dir, aside[i]))
		}
	}
	for i := len(names) - 1; i >= 0; i-- {
		err := os.Rename(filepath.Join(s.Dir, names[i]), filepath.Join(stage, "old-"+names[i]))
		if err == nil {
			aside = append(aside, names[i])
		} else if !errors.Is(err, fs.ErrNotExist) {
			restore()
			return fmt.Errorf("could not replace %s: %w", l.Name, err)
		}
	}
	for _, n := range names {
		if _, ok := files[n]; !ok {
			continue
		}
		if err := os.Rename(filepath.Join(stage, n), filepath.Join(s.Dir, n)); err != nil {
			restore()
			return fmt.Errorf("could not save %s: %w", l.Name, err)
		}
	}
	return nil
}

// cleanName makes a name one line of at most 64 runes.
func cleanName(name string) string {
	name = strings.Join(strings.FieldsFunc(name, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }), " ")
	if utf8.RuneCountInString(name) > 64 {
		name = string([]rune(name)[:64])
	}
	return name
}
