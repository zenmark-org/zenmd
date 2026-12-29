package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/engine/agents"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/pageimport"
	"github.com/zenmark-org/zenmd/kit/desktop"
)

// New from Photo or File… (engine/page-import). The frontend never sees a path: Go keeps the chosen files under a
// draft id until Save, Cancel, another folder or the end of the app. Only counts, sizes and outcomes are logged: never
// a file name, a text, an answer or a page.

// ImportFile is a chosen file: its name, and for a photo the prepared picture as a data: address.
type ImportFile struct {
	Name  string `json:"name"`
	Photo string `json:"photo"`
}

// ImportFiles is what was chosen; ID is "" when the choosing was cancelled.
type ImportFiles struct {
	ID           string                    `json:"id"`
	Kind         string                    `json:"kind"` // "photos" or "text"
	Files        []ImportFile              `json:"files"`
	Templates    []pageimport.TemplateInfo `json:"templates"`
	KeepOriginal bool                      `json:"keepOriginal"`
}

// ImportOptions are the choices of the dialog before reading.
type ImportOptions struct {
	Agent    string `json:"agent"` // "" is the default one
	Template string `json:"template"`
	Dish     int    `json:"dish"` // the index of the dish photo, -1 for none
}

// ImportResult is the draft of an import.
type ImportResult struct {
	Folder  string              `json:"folder"`
	Name    string              `json:"name"`
	Text    string              `json:"text"`
	Folders []pageimport.Folder `json:"folders"`
	Check   []string            `json:"check"`
	// The pictures found (engine/import-images), and the page's numbered steps.
	Pictures    []ImportPicture `json:"pictures"`
	Steps       int             `json:"steps"`
	StepHeading string          `json:"stepHeading"`
}

// ImportPicture is a picture of a draft. Src is its whole source as a data: address for a text file; for photos the
// dialog has the photo already.
type ImportPicture struct {
	Photo int        `json:"photo"`
	Box   [4]float64 `json:"box"`
	Role  string     `json:"role"`
	Step  int        `json:"step"`
	Alt   string     `json:"alt"`
	Src   string     `json:"src"`
}

// ImportSave is the page as the user checked it.
type ImportSave struct {
	Folder       string `json:"folder"`
	Name         string `json:"name"`
	Text         string `json:"text"`
	KeepOriginal bool   `json:"keepOriginal"`
	// Pictures are the ones to save, with their roles as chosen.
	Pictures []pageimport.Picture `json:"pictures,omitempty"`
}

type importJob struct {
	root  string
	kind  pageimport.Kind
	files []string
	// photos are the ones chosen with a text file (engine/import-text-photos); they are never sent.
	photos  []string
	cache   *pageimport.Cache
	options pageimport.Options // of the read that made the draft
	draft   *pageimport.Draft
	run     string // the request that reads, "" for none
}

type imports struct {
	mu   sync.Mutex
	next int
	jobs map[string]*importJob
}

var errImportGone = errors.New("This import is over. Choose the files again.")

// filesPicker is implemented by dialogs that can pick several files (the native ones).
type filesPicker interface {
	PickFiles(title string, exts []string) ([]string, error)
}

func requireImport() error {
	if err := requireFeature("editor"); err != nil {
		return err
	}
	return requireFeature("agents")
}

// logImport logs that a call failed, without the message: it may hold a file's or a page's name.
func (z *Zen) logImport(method string, err *error) {
	if *err != nil {
		desktop.LogApp(slog.LevelWarn, "import call failed", "method", method)
	}
}

func (z *Zen) importRoot() string {
	if w := z.s.Workspace(); w != nil {
		return w.Root
	}
	return ""
}

// dropImports ends every import and stops what is reading.
func (z *Zen) dropImports() {
	z.imports.mu.Lock()
	jobs := z.imports.jobs
	z.imports.jobs = nil
	z.imports.mu.Unlock()
	for _, j := range jobs {
		z.agentRuns.stop(j.run)
	}
}

// importJob is a copy of the job id, while the folder it was made in is open.
func (z *Zen) importJob(id string) (importJob, error) {
	root := z.importRoot()
	z.imports.mu.Lock()
	defer z.imports.mu.Unlock()
	j := z.imports.jobs[id]
	if j == nil {
		return importJob{}, errImportGone
	}
	if j.root != root {
		delete(z.imports.jobs, id)
		return importJob{}, errImportGone
	}
	return *j, nil
}

func (z *Zen) updateJob(id string, f func(*importJob)) {
	z.imports.mu.Lock()
	defer z.imports.mu.Unlock()
	if j := z.imports.jobs[id]; j != nil {
		f(j)
	}
}

// PickImport opens the file chooser for New from Photo or File… and keeps what was chosen.
func (z *Zen) PickImport() (r ImportFiles, err error) {
	defer z.logImport("PickImport", &err)
	r = ImportFiles{Files: []ImportFile{}, Templates: []pageimport.TemplateInfo{}}
	if err := requireImport(); err != nil {
		return r, err
	}
	if err := z.s.CanImport(); err != nil {
		return r, err
	}
	var picker filesPicker
	if d, ok := z.dialogs.(*desktop.DialogSet); ok {
		if d.Ready() {
			picker = d
		}
	} else if d, ok := z.dialogs.(filesPicker); ok {
		picker = d
	}
	if picker == nil {
		return r, errors.New("no dialogs available")
	}
	root := z.importRoot()
	files, err := picker.PickFiles("New from Photo or File", append(slices.Clone(pageimport.PhotoExts), pageimport.TextExts...))
	if err != nil || len(files) == 0 {
		return r, err
	}
	z.dropImports()
	kind, err := pageimport.Accepts(files, "")
	if err != nil {
		return r, err
	}
	o := z.pageImport(root)
	o.Cache = &pageimport.Cache{}
	own, photos := pageimport.Split(files)
	for _, f := range files {
		file := ImportFile{Name: filepath.Base(f)}
		if kind == pageimport.KindPhotos || slices.Contains(photos, f) {
			// An attached photo is refused here, before the agent is asked, when it cannot be saved.
			if slices.Contains(photos, f) {
				if err := o.CheckPhoto(f); err != nil {
					return ImportFiles{Files: []ImportFile{}, Templates: []pageimport.TemplateInfo{}}, err
				}
			}
			b, err := o.Photo(f)
			if err != nil {
				return ImportFiles{Files: []ImportFile{}, Templates: []pageimport.TemplateInfo{}}, err
			}
			file.Photo = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b)
		} else if _, err := os.Stat(f); err != nil {
			return ImportFiles{Files: []ImportFile{}, Templates: []pageimport.TemplateInfo{}}, fmt.Errorf("%s could not be read.", file.Name)
		}
		r.Files = append(r.Files, file)
	}
	r.Kind = string(kind)
	r.Templates = pageimport.Templates(o)
	r.KeepOriginal = config.Load(z.globalPath, root).ImportKeepOriginal()
	z.imports.mu.Lock()
	z.imports.next++
	r.ID = fmt.Sprintf("import-%d", z.imports.next)
	z.imports.jobs = map[string]*importJob{r.ID: {root: root, kind: kind, files: own, photos: photos, cache: o.Cache}}
	z.imports.mu.Unlock()
	desktop.LogApp(slog.LevelInfo, "import chosen", "kind", r.Kind, "files", len(files))
	return r, nil
}

// pageImport is what every import in the folder root has: the build's templates and plugins, and config.yml.
func (z *Zen) pageImport(root string) pageimport.Options {
	return pageimport.Options{Root: root, GlobalPath: z.globalPath, PageTemplates: builtins.PageTemplates(), Plugins: builtins.Plugins()}
}

// ImportTemplateFor is the template the dialog preselects for the folder of the page being read; "" when you choose.
func (z *Zen) ImportTemplateFor(folder string) string {
	root := z.importRoot()
	if root == "" || requireImport() != nil {
		return ""
	}
	return pageimport.DefaultTemplate(z.pageImport(root), strings.Trim(folder, "/"))
}

// importOptions are the engine's options for the job.
func (z *Zen) importOptions(j importJob, o ImportOptions) (pageimport.Options, error) {
	out := z.pageImport(j.root)
	out.Template, out.Files, out.Cache = o.Template, j.files, j.cache
	if o.Dish >= 0 {
		if o.Dish >= len(j.files) || j.kind != pageimport.KindPhotos {
			return out, errors.New("Choose the dish photo among the photos.")
		}
		out.Dish = j.files[o.Dish]
	}
	out.Problems = func(rel, text string) []string {
		f, err := z.s.AssistFacts(rel, text, 0, 0)
		if err != nil {
			return nil
		}
		var msgs []string
		for _, p := range f.Problems {
			msgs = append(msgs, p.Message)
		}
		return msgs
	}
	return out, nil
}

func (z *Zen) importRequest(id string, o ImportOptions) (importJob, pageimport.Options, agents.Request, error) {
	var r agents.Request
	if err := requireImport(); err != nil {
		return importJob{}, pageimport.Options{}, r, err
	}
	j, err := z.importJob(id)
	if err != nil {
		return j, pageimport.Options{}, r, err
	}
	po, err := z.importOptions(j, o)
	if err != nil {
		return j, po, r, err
	}
	r, err = pageimport.Request(po)
	return j, po, r, err
}

// ImportPrompt is the exact text that StartImport sends: the permission dialog shows it.
func (z *Zen) ImportPrompt(id string, o ImportOptions) (p string, err error) {
	defer z.logImport("ImportPrompt", &err)
	_, _, r, err := z.importRequest(id, o)
	if err != nil {
		return "", err
	}
	return agents.Prompt(r)
}

// ImportAllow remembers that the agent may receive what this import sends: photos, or text.
func (z *Zen) ImportAllow(id string, o ImportOptions) (err error) {
	defer z.logImport("ImportAllow", &err)
	if err := requireImport(); err != nil {
		return err
	}
	j, err := z.importJob(id)
	if err != nil {
		return err
	}
	a, _, store, err := z.agentByID(o.Agent)
	if err != nil {
		return err
	}
	if j.kind == pageimport.KindPhotos {
		err = store.AllowImages(a)
	} else {
		err = store.Allow(a)
	}
	if err != nil {
		return err
	}
	z.agentsChanged()
	return nil
}

// StartImport reads the files with the agent and returns the request's id at once: the answer comes as agent:output
// events (CancelAgent stops it), and ImportDraft gives the page after the last one. Nothing is written.
func (z *Zen) StartImport(id string, o ImportOptions) (run string, err error) {
	defer z.logImport("StartImport", &err)
	if err := requireImport(); err != nil {
		return "", err
	}
	j, err := z.importJob(id)
	if err != nil {
		return "", err
	}
	a, _, store, err := z.agentByID(o.Agent)
	if err != nil {
		return "", err
	}
	photos := j.kind == pageimport.KindPhotos
	if photos && !a.TakesImages() {
		return "", agents.ErrTextOnly
	}
	_, po, r, err := z.importRequest(id, o)
	if err != nil {
		return "", err
	}
	if _, err := agents.Prompt(r); err != nil {
		return "", err
	}
	if !a.Usable() {
		return "", fmt.Errorf("The program of the agent %q was not found. Install it, or give its full path in config.yml.", a.ID)
	}
	allowed := store.Allowed(a)
	if photos {
		allowed = store.AllowedImages(a)
	}
	if !allowed {
		return "", fmt.Errorf("%w: %s", agents.ErrNotAllowed, a.ID)
	}
	z.agentRuns.stop(j.run)
	run, ctx, ok := z.agentRuns.start(context.Background())
	if !ok {
		return "", errors.New("Zenmark is closing.")
	}
	z.updateJob(id, func(j *importJob) { j.run, j.options, j.draft = run, po, nil })
	limits := z.agentLimits
	go func() {
		defer z.agentRuns.done(run)
		start := time.Now()
		var answer bytes.Buffer
		err := func() error {
			if photos {
				sees, err := store.Sees(ctx, a)
				if err != nil {
					return err
				}
				if !sees {
					return agents.ErrCannotSee
				}
			}
			w := &agentWriter{z: z, id: run}
			if err := agents.AskWith(ctx, a, r, &teeWriter{&answer, w}, limits); err != nil {
				return err
			}
			d, err := pageimport.Parse(po, answer.String())
			if err != nil {
				return err
			}
			if len(j.photos) > 0 {
				po.Attached, _ = pageimport.DefaultRoles(j.photos, "", d.Steps)
				if err := pageimport.Attach(po, &d); err != nil {
					return err
				}
				d.Check = append(d.Check, pageimport.LeftOut(po.Attached, d.Steps)...)
			}
			z.updateJob(id, func(j *importJob) {
				if j.run == run {
					j.options.Attached = po.Attached
					j.options.CoverPicture = slices.ContainsFunc(d.Pictures, func(p pageimport.Picture) bool { return p.Role == pageimport.RoleCover })
					j.draft = &d
				}
			})
			return nil
		}()
		msg := ""
		if err != nil {
			msg = err.Error()
		}
		z.emitAgent(AgentOutput{ID: run, Done: true, Error: msg})
		desktop.LogApp(slog.LevelInfo, "import finished", "agent", a.ID, "outcome", agentOutcome(err),
			"photos", len(r.Images), "answer", answer.Len(), "ms", time.Since(start).Milliseconds())
	}()
	return run, nil
}

// teeWriter keeps the answer and passes it on.
type teeWriter struct {
	keep *bytes.Buffer
	to   *agentWriter
}

func (t *teeWriter) Write(p []byte) (int, error) {
	t.keep.Write(p)
	return t.to.Write(p)
}

// ImportDraft is the page that was read, not yet saved.
func (z *Zen) ImportDraft(id string) (r ImportResult, err error) {
	defer z.logImport("ImportDraft", &err)
	if err := requireImport(); err != nil {
		return r, err
	}
	j, err := z.importJob(id)
	if err != nil {
		return r, err
	}
	if j.draft == nil {
		return r, errors.New("Nothing has been read yet.")
	}
	d := j.draft
	r = ImportResult{Folder: d.Folder, Name: d.Name, Text: d.Text, Folders: d.Folders, Check: d.Check,
		Pictures: []ImportPicture{}, Steps: d.Steps, StepHeading: d.StepHeading}
	for _, p := range d.Pictures {
		pic := ImportPicture{Photo: p.Photo, Box: p.Box, Role: p.Role, Step: p.Step, Alt: p.Alt}
		if j.kind == pageimport.KindText {
			b, err := j.options.DraftSource(p.Photo)
			if err != nil {
				return ImportResult{}, err
			}
			pic.Src = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b)
		}
		r.Pictures = append(r.Pictures, pic)
	}
	return r, nil
}

// ImportName is the name the page would get in folder: name, or name-2 and so on when it is taken.
func (z *Zen) ImportName(id, folder, name string) (r string, err error) {
	defer z.logImport("ImportName", &err)
	if err := requireImport(); err != nil {
		return "", err
	}
	j, err := z.importJob(id)
	if err != nil {
		return "", err
	}
	if j.draft == nil || !slices.ContainsFunc(j.draft.Folders, func(f pageimport.Folder) bool { return f.Path == folder }) {
		folder = ""
	}
	return pageimport.FreeName(j.options, folder, name), nil
}

// SaveImport writes the page and its pictures, or nothing, and returns the page's path. Keep the original is
// remembered in the folder's .zenmd.yml (import.keep-original).
func (z *Zen) SaveImport(id string, s ImportSave) (page string, err error) {
	defer z.logImport("SaveImport", &err)
	if err := requireImport(); err != nil {
		return "", err
	}
	j, err := z.importJob(id)
	if err != nil {
		return "", err
	}
	if j.draft == nil {
		return "", errors.New("Nothing has been read yet.")
	}
	o := j.options
	o.KeepOriginal = s.KeepOriginal
	page, err = z.s.SaveImported(func(root string) (string, error) {
		if root != j.root {
			return "", errImportGone
		}
		return pageimport.SaveWithAttached(o, pageimport.Draft{Folder: s.Folder, Name: s.Name, Text: s.Text, Pictures: s.Pictures})
	})
	if err != nil {
		return "", err
	}
	z.imports.mu.Lock()
	delete(z.imports.jobs, id)
	z.imports.mu.Unlock()
	if j.kind == pageimport.KindPhotos && s.KeepOriginal != config.Load(z.globalPath, j.root).ImportKeepOriginal() {
		if err := rememberKeep(j.root, s.KeepOriginal); err != nil {
			desktop.LogApp(slog.LevelWarn, "import: keep-original was not remembered")
		}
	}
	desktop.LogApp(slog.LevelInfo, "import saved", "photos", len(j.files), "keep", s.KeepOriginal, "bytes", len(s.Text))
	return page, nil
}

// rememberKeep writes import.keep-original in the folder's settings file.
func rememberKeep(root string, on bool) error {
	file, _, _ := config.WorkspaceConfigPath(root)
	if fi, err := os.Lstat(file); err == nil && !fi.Mode().IsRegular() {
		return errors.New("the settings file is not a regular file")
	}
	src, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	out, err := config.SetImportKeepOriginal(src, on)
	if err != nil {
		return err
	}
	return config.WriteAtomic(file, out, 0o644)
}

// CancelImport drops the import and stops what is reading.
func (z *Zen) CancelImport(id string) error {
	z.imports.mu.Lock()
	j := z.imports.jobs[id]
	delete(z.imports.jobs, id)
	z.imports.mu.Unlock()
	if j != nil {
		z.agentRuns.stop(j.run)
	}
	return nil
}
