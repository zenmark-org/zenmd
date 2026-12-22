package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/internal/atomicfile"
)

// The cache of one source is <CacheDir>/<source>/:
//
//	index.json, index.json.sig   the last catalog that was accepted (and its signature)
//	state.json                   the last accepted "generated" (rollback protection), when it was checked, and the
//	                             versions you chose to keep your copy against ("keep mine")
const (
	indexFile = "index.json"
	sigFile   = "index.json.sig"
	stateFile = "state.json"
)

type srcState struct {
	Generated time.Time         `json:"generated"`
	Checked   time.Time         `json:"checked"`
	Keep      map[string]string `json:"keep,omitempty"` // "<kind>/<id>" to the version whose new copy you declined
}

func sourceDir(env Env, name string) (string, error) {
	if env.CacheDir == "" {
		return "", errors.New("no cache folder")
	}
	if !config.ValidSourceName(name) {
		return "", fmt.Errorf("%q is not a source name", name)
	}
	return filepath.Join(env.CacheDir, name), nil
}

func readState(env Env, name string) srcState {
	var st srcState
	if dir, err := sourceDir(env, name); err == nil {
		if b, err := os.ReadFile(filepath.Join(dir, stateFile)); err == nil {
			_ = json.Unmarshal(b, &st)
		}
	}
	return st
}

func writeState(env Env, name string, st srcState) error {
	dir, err := sourceDir(env, name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(dir, stateFile), append(b, '\n'))
}

// LastChecked is when the source's catalog was last fetched and accepted; zero when it never was.
func LastChecked(env Env, source string) time.Time { return readState(env, source).Checked }

func keepKey(kind, id string) string { return kind + "/" + id }

// saveCache writes an accepted catalog and moves the rollback mark.
func saveCache(env Env, name string, index, sig []byte, generated time.Time) error {
	dir, err := sourceDir(env, name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := atomicfile.Write(filepath.Join(dir, indexFile), index); err != nil {
		return err
	}
	if sig == nil {
		_ = os.Remove(filepath.Join(dir, sigFile))
	} else if err := atomicfile.Write(filepath.Join(dir, sigFile), sig); err != nil {
		return err
	}
	st := readState(env, name)
	if generated.After(st.Generated) {
		st.Generated = generated
	}
	st.Checked = env.now()
	return writeState(env, name, st)
}

// loadCache reads a source's cached catalog, and checks it again with the source's keys.
func loadCache(env Env, s Source) (*Index, time.Time, error) {
	dir, err := sourceDir(env, s.Name)
	if err != nil {
		return nil, time.Time{}, err
	}
	data, err := os.ReadFile(filepath.Join(dir, indexFile))
	if err != nil {
		return nil, time.Time{}, err
	}
	if len(s.Key) > 0 {
		sig, err := os.ReadFile(filepath.Join(dir, sigFile))
		if err != nil {
			return nil, time.Time{}, errors.New("the cached catalog has no signature")
		}
		if err := VerifyIndex(data, sig, s.Key); err != nil {
			return nil, time.Time{}, fmt.Errorf("the cached catalog: %w", err)
		}
	}
	idx, err := ParseIndex(data)
	if err != nil {
		return nil, time.Time{}, err
	}
	idx.Unsigned = len(s.Key) == 0
	return idx, readState(env, s.Name).Checked, nil
}
