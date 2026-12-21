package sitetemplates

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// BuildTemp builds the blueprint t into a new temporary folder named after its id, the way a new site
// is made (Create, with values for the questions; none gives the defaults), and returns that folder and a
// function that removes it. zenmd blueprint check runs the structure check on it, the same engine as zenmd check.
func BuildTemp(t Template, values map[string]string) (folder string, cleanup func(), err error) {
	if t.Err != "" {
		return "", nil, fmt.Errorf("blueprint %s is not valid: %s", t.ID, t.Err)
	}
	if !idRE.MatchString(t.ID) {
		return "", nil, errors.New("the blueprint has no valid id")
	}
	parent, err := os.MkdirTemp("", "zenmd-blueprint-")
	if err != nil {
		return "", nil, err
	}
	cleanup = func() { _ = os.RemoveAll(parent) }
	folder = filepath.Join(parent, t.ID)
	if _, err := Create(t, folder, values); err != nil {
		cleanup()
		return "", nil, err
	}
	return folder, cleanup, nil
}
