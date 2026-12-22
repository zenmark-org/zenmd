package app

import (
	"errors"

	"github.com/zenmark-org/zenmd/apps/zenmark/cliset"
	"github.com/zenmark-org/zenmd/engine/session"
	"github.com/zenmark-org/zenmd/engine/sitetemplates"
)

// BlueprintSaved is what Save This Folder as Blueprint… made: the blueprint's folder, how many sections and
// starting pages it has, the folder's own page templates it copied and what was left out.
type BlueprintSaved struct {
	Path      string   `json:"path"`
	Sections  int      `json:"sections"`
	Pages     int      `json:"pages"`
	Templates []string `json:"templates"`
	Notes     []string `json:"notes"`
}

// BlueprintCheck is what the blueprint's preview shows: zenmd blueprint check (cliset.BlueprintCheck).
type BlueprintCheck = cliset.BlueprintCheck

// SectionAdded is what Add Section… made and changed, as paths from the open folder.
type SectionAdded struct {
	Folder string   `json:"folder"`
	Files  []string `json:"files"`
}

// openRoot is the open folder's root; an error when none is open or it is one file opened alone.
func (z *Zen) openRoot() (string, error) {
	ws := z.s.Workspace()
	if ws == nil || ws.Single {
		return "", errors.New("open a folder first")
	}
	return ws.Root, nil
}

// NewBlueprint starts the blueprint id in the blueprints folder (zenmd blueprint new), from the blueprint
// from when given, and returns its folder. An id that is there is never overwritten.
func (z *Zen) NewBlueprint(id, from string) (r0 string, err error) {
	defer z.logCall("NewBlueprint", &err)
	if err := requireFeature("newsite"); err != nil {
		return "", err
	}
	if z.ro {
		return "", session.ErrReadOnly
	}
	return z.s.Templates().New(id, from)
}

// SaveBlueprint makes a blueprint of the open folder (zenmd blueprint save). keepPages is --pages: "all",
// "none" or a comma list of pages.
func (z *Zen) SaveBlueprint(id, keepPages string) (r0 BlueprintSaved, err error) {
	defer z.logCall("SaveBlueprint", &err)
	if err := requireFeature("newsite"); err != nil {
		return BlueprintSaved{}, err
	}
	if z.ro {
		return BlueprintSaved{}, session.ErrReadOnly
	}
	root, err := z.openRoot()
	if err != nil {
		return BlueprintSaved{}, err
	}
	res, err := cliset.SaveBlueprint(z.s.Templates(), id, root, cliset.SaveOptionsOf(keepPages))
	if err != nil {
		return BlueprintSaved{}, err
	}
	return BlueprintSaved{Path: res.Dir, Sections: res.Sections, Pages: res.Pages, Templates: nonNil(res.Templates), Notes: nonNil(res.Notes)}, nil
}

// CheckBlueprint builds the blueprint into a temporary folder and checks it (zenmd blueprint check).
func (z *Zen) CheckBlueprint(id string) (r0 BlueprintCheck, err error) {
	defer z.logCall("CheckBlueprint", &err)
	if err := requireFeature("newsite"); err != nil {
		return BlueprintCheck{}, err
	}
	return cliset.CheckBlueprint(z.s.Templates(), z.globalPath, id)
}

// AddSection adds a section to the open folder (zenmd blueprint add-section): its folder and index page, the
// link on the home page and the path rule in .zenmd.yml. template and folder may be "".
func (z *Zen) AddSection(title, template, folder string) (r0 SectionAdded, err error) {
	defer z.logCall("AddSection", &err)
	if err := requireFeature("editor"); err != nil {
		return SectionAdded{}, err
	}
	if z.ro {
		return SectionAdded{}, session.ErrReadOnly
	}
	root, err := z.openRoot()
	if err != nil {
		return SectionAdded{}, err
	}
	res, err := cliset.AddSection(z.s.Templates(), root, sitetemplates.AddSectionOptions{Title: title, Template: template, Folder: folder})
	if err != nil {
		return SectionAdded{}, err
	}
	return SectionAdded{Folder: res.Folder, Files: nonNil(res.Files)}, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
