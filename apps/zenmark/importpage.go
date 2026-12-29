package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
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

// ImportFile is a chosen file and what it is for (ui/import-window). The frontend names it by its id.
type ImportFile struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`    // "photo" or "text"
	Photo   string `json:"photo"`   // a photo: the prepared picture as a data: address
	Preview string `json:"preview"` // a text file: its first lines
	Role    string `json:"role"`    // "recipe", "dish", "step" or "" (not used)
	Step    int    `json:"step"`
}

// ImportRole is the role the user gives a chosen file.
type ImportRole struct {
	ID   int    `json:"id"`
	Role string `json:"role"`
	Step int    `json:"step"`
}

// ImportFiles is what was chosen; ID is "" when the choosing was cancelled.
type ImportFiles struct {
	ID           string                    `json:"id"`
	Kind         string                    `json:"kind"` // "text" with a text file, else "photos"
	Files        []ImportFile              `json:"files"`
	Templates    []pageimport.TemplateInfo `json:"templates"`
	KeepOriginal bool                      `json:"keepOriginal"`
}

// ImportDropped is the event after files were dropped on the window: the list, or why nothing was added.
type ImportDropped struct {
	ImportFiles
	Error string `json:"error"`
}

// EventImportFiles carries an ImportDropped.
const eventImportFiles = "import:files"

// ImportOptions are the choices of the dialog before reading.
type ImportOptions struct {
	Agent    string `json:"agent"` // "" is the default one
	Template string `json:"template"`
}

// ImportFix is a draft's text as it is now, with the fix to make in it: a field's value, or a section to add. With
// neither, the checks are only worked out again.
type ImportFix struct {
	Text    string `json:"text"`
	Folder  string `json:"folder"`
	Name    string `json:"name"`
	Field   string `json:"field"`
	Value   string `json:"value"`
	Section string `json:"section"`
}

// ImportFixed is the text with the fix, the line of an added section (from 1) and what there is to check now.
type ImportFixed struct {
	Text   string             `json:"text"`
	Line   int                `json:"line"`
	Checks []pageimport.Check `json:"checks"`
}

// ImportResult is the draft of an import.
type ImportResult struct {
	Folder  string              `json:"folder"`
	Name    string              `json:"name"`
	Text    string              `json:"text"`
	Folders []pageimport.Folder `json:"folders"`
	Check   []string            `json:"check"`
	Checks  []pageimport.Check  `json:"checks"`
	// The pictures found (engine/import-images), and the page's numbered steps.
	Pictures    []ImportPicture `json:"pictures"`
	Steps       int             `json:"steps"`
	StepHeading string          `json:"stepHeading"`
}

// ImportPicture is a picture found in what was read. Source is the id of the chosen file it is in. Src is its whole
// source as a data: address for a text file; for photos the dialog has the photo already.
type ImportPicture struct {
	Source int        `json:"source"`
	Photo  int        `json:"photo"`
	Box    [4]float64 `json:"box"`
	Role   string     `json:"role"`
	Step   int        `json:"step"`
	Alt    string     `json:"alt"`
	Src    string     `json:"src"`
}

// ImportSave is the page as the user checked it.
type ImportSave struct {
	Folder       string `json:"folder"`
	Name         string `json:"name"`
	Text         string `json:"text"`
	KeepOriginal bool   `json:"keepOriginal"`
	// Pictures are the found ones to save, with their roles as chosen. The chosen photos are saved by their own roles
	// (SetImportRoles).
	Pictures []pageimport.Picture `json:"pictures,omitempty"`
}

// importSource is a chosen file that Go keeps.
type importSource struct {
	pageimport.Source
	file ImportFile
}

type importJob struct {
	root string
	// sources are replaced as a whole, never changed in place: importJob hands out copies.
	sources []importSource
	lastID  int
	cache   *pageimport.Cache
	// The read that made the draft: its options, its kind, and the ids of the sources in options.Files, in order.
	options pageimport.Options
	kind    pageimport.Kind
	read    []int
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

// pickImport opens the file chooser; no files is a cancelled choosing.
func (z *Zen) pickImport() ([]string, error) {
	var picker filesPicker
	if d, ok := z.dialogs.(*desktop.DialogSet); ok {
		if d.Ready() {
			picker = d
		}
	} else if d, ok := z.dialogs.(filesPicker); ok {
		picker = d
	}
	if picker == nil {
		return nil, errors.New("no dialogs available")
	}
	return picker.PickFiles("New from Photo or File", append(slices.Clone(pageimport.PhotoExts), pageimport.TextExts...))
}

func isText(path string) bool {
	return slices.Contains(pageimport.TextExts, strings.ToLower(filepath.Ext(path)))
}

func sourcesOf(list []importSource) []pageimport.Source {
	out := make([]pageimport.Source, len(list))
	for i, s := range list {
		out[i] = s.Source
	}
	return out
}

// checkSources is pageimport.AcceptsSources; having nothing to read yet is in order here.
func checkSources(list []importSource) error {
	if _, err := pageimport.AcceptsSources(sourcesOf(list)); err != nil && !errors.Is(err, pageimport.ErrNoSource) {
		return err
	}
	return nil
}

// loadSource is a chosen file as the dialog shows it, refused when it cannot be used.
func loadSource(o pageimport.Options, path string) (importSource, error) {
	s := importSource{Source: pageimport.Source{File: path}}
	s.file = ImportFile{Name: filepath.Base(path), Kind: "photo"}
	switch {
	case isText(path):
		s.file.Kind = "text"
		preview, err := firstLines(path)
		if err != nil {
			return s, fmt.Errorf("%s could not be read.", s.file.Name)
		}
		s.file.Preview = preview
	default:
		b, err := o.Photo(path)
		if err != nil {
			return s, err
		}
		s.file.Photo = "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(b)
	}
	return s, nil
}

// firstLines are the first lines of a text file, for its card.
func firstLines(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 2000))
	if err != nil {
		return "", err
	}
	text := strings.ToValidUTF8(strings.ReplaceAll(strings.TrimPrefix(string(b), "\uFEFF"), "\r\n", "\n"), "")
	lines := strings.SplitAfter(text, "\n")
	return strings.Join(lines[:min(len(lines), 8)], ""), nil
}

// pictureRole makes s a picture of the page: the dish photo when there is none, else the next step.
func pictureRole(s *importSource, list []importSource) {
	dish, last := false, 0
	for _, x := range list {
		dish = dish || x.Role == pageimport.RoleDish
		if x.Role == pageimport.RoleStep {
			last = max(last, x.Step)
		}
	}
	if s.Role, s.Step = pageimport.RoleDish, 0; dish {
		s.Role, s.Step = pageimport.RoleStep, last+1
	}
}

// addSources appends the files to list. A text file is always read, so the photos that were read become pictures. A
// photo that is added is a picture, unless nothing is read yet: it is never sent without the user's word.
func addSources(o pageimport.Options, list []importSource, last int, files []string) ([]importSource, int, error) {
	list = slices.Clone(list)
	for _, f := range files {
		if slices.ContainsFunc(list, func(s importSource) bool { return filepath.Clean(s.File) == filepath.Clean(f) }) {
			continue
		}
		s, err := loadSource(o, f)
		if err != nil {
			return nil, 0, err
		}
		last++
		s.file.ID = last
		hasText := slices.ContainsFunc(list, func(x importSource) bool { return isText(x.File) })
		switch {
		case isText(f):
			for i := range list {
				if list[i].Role == pageimport.RoleRecipe && !isText(list[i].File) {
					pictureRole(&list[i], list)
				}
			}
			s.Role = pageimport.RoleRecipe
		case !hasText && len(pageimport.Read(sourcesOf(list))) == 0:
			s.Role = pageimport.RoleRecipe
		default:
			pictureRole(&s, list)
		}
		list = append(list, s)
	}
	for _, s := range list {
		if !isText(s.File) && s.Role != pageimport.RoleRecipe {
			if err := o.CheckPhoto(s.File); err != nil {
				return nil, 0, err
			}
		}
	}
	return list, last, checkSources(list)
}

func (z *Zen) importFiles(id string, j importJob) ImportFiles {
	r := ImportFiles{ID: id, Kind: string(pageimport.KindPhotos), Files: []ImportFile{},
		Templates: pageimport.Templates(z.pageImport(j.root)), KeepOriginal: config.Load(z.globalPath, j.root).ImportKeepOriginal()}
	for _, s := range j.sources {
		f := s.file
		f.Role, f.Step = s.Role, s.Step
		if f.Kind == "text" {
			r.Kind = string(pageimport.KindText)
		}
		r.Files = append(r.Files, f)
	}
	return r
}

func noImport() ImportFiles {
	return ImportFiles{Files: []ImportFile{}, Templates: []pageimport.TemplateInfo{}}
}

// PickImport opens the file chooser for New from Photo or File… and keeps what was chosen. Photos alone are all
// read; with a text file they are the dish photo and steps 1, 2, 3 and so on.
func (z *Zen) PickImport() (r ImportFiles, err error) {
	defer z.logImport("PickImport", &err)
	r = noImport()
	if err := requireImport(); err != nil {
		return r, err
	}
	if err := z.s.CanImport(); err != nil {
		return r, err
	}
	root := z.importRoot()
	files, err := z.pickImport()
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
	j := &importJob{root: root, cache: o.Cache}
	next := 0
	for i, f := range files {
		s, err := loadSource(o, f)
		if err != nil {
			return r, err
		}
		j.lastID++
		s.file.ID = j.lastID
		switch {
		case kind == pageimport.KindPhotos || isText(f):
			s.Role = pageimport.RoleRecipe
		case next == 0:
			s.Role, next = pageimport.RoleDish, i+1
		default:
			s.Role, s.Step = pageimport.RoleStep, next
			next++
		}
		if kind == pageimport.KindText && !isText(f) {
			// A photo that cannot be saved is refused here, before the agent is asked.
			if err := o.CheckPhoto(f); err != nil {
				return r, err
			}
		}
		j.sources = append(j.sources, s)
	}
	// The steps count from 1, whatever the place of the text file among the photos.
	step := 0
	for i := range j.sources {
		if j.sources[i].Role == pageimport.RoleStep {
			step++
			j.sources[i].Step = step
		}
	}
	z.imports.mu.Lock()
	z.imports.next++
	id := fmt.Sprintf("import-%d", z.imports.next)
	z.imports.jobs = map[string]*importJob{id: j}
	r = z.importFiles(id, *j)
	z.imports.mu.Unlock()
	desktop.LogApp(slog.LevelInfo, "import chosen", "kind", r.Kind, "files", len(files))
	return r, nil
}

// addImport adds files to the import id and gives the new list.
func (z *Zen) addImport(id string, files []string) (ImportFiles, error) {
	j, err := z.importJob(id)
	if err != nil {
		return noImport(), err
	}
	o := z.pageImport(j.root)
	o.Cache = j.cache
	list, last, err := addSources(o, j.sources, j.lastID, files)
	if err != nil {
		return noImport(), err
	}
	z.updateJob(id, func(j *importJob) { j.sources, j.lastID = list, last })
	j.sources = list
	desktop.LogApp(slog.LevelInfo, "import added", "files", len(files))
	return z.importFiles(id, j), nil
}

// AddImportFiles opens the chooser again and appends what is picked, within the limits; all of it, or nothing.
func (z *Zen) AddImportFiles(id string) (r ImportFiles, err error) {
	defer z.logImport("AddImportFiles", &err)
	if err := requireImport(); err != nil {
		return noImport(), err
	}
	if _, err := z.importJob(id); err != nil {
		return noImport(), err
	}
	files, err := z.pickImport()
	if err != nil || len(files) == 0 {
		return noImport(), err
	}
	return z.addImport(id, files)
}

// dropImport adds photos and text files dropped on the window to the open import. false means there is no import to
// take them, so the drop is the window's.
func (z *Zen) dropImport(files []string) bool {
	z.imports.mu.Lock()
	id := ""
	for k := range z.imports.jobs {
		id = k
	}
	z.imports.mu.Unlock()
	if _, err := z.importJob(id); err != nil || len(files) == 0 || slices.ContainsFunc(files, func(f string) bool {
		e := strings.ToLower(filepath.Ext(f))
		return !slices.Contains(pageimport.PhotoExts, e) && !slices.Contains(pageimport.TextExts, e)
	}) {
		return false
	}
	r, err := z.addImport(id, files)
	event := ImportDropped{ImportFiles: r}
	if err != nil {
		desktop.LogApp(slog.LevelWarn, "import call failed", "method", "drop")
		event.Error = err.Error()
	}
	if z.events != nil {
		z.events.Emit(eventImportFiles, event)
	}
	return true
}

// SetImportRoles is the list as the user has it: each file's role. A file that is not named is removed.
func (z *Zen) SetImportRoles(id string, roles []ImportRole) (err error) {
	defer z.logImport("SetImportRoles", &err)
	if err := requireImport(); err != nil {
		return err
	}
	j, err := z.importJob(id)
	if err != nil {
		return err
	}
	o := z.pageImport(j.root)
	o.Cache = j.cache
	list := []importSource{}
	seen := map[int]bool{}
	for _, r := range roles {
		i := slices.IndexFunc(j.sources, func(s importSource) bool { return s.file.ID == r.ID })
		if i < 0 || seen[r.ID] {
			return errors.New("That file is not one of the chosen ones.")
		}
		seen[r.ID] = true
		s := j.sources[i]
		s.Role, s.Step = r.Role, r.Step
		if !isText(s.File) && s.Role != pageimport.RoleRecipe {
			if err := o.CheckPhoto(s.File); err != nil {
				return err
			}
		}
		list = append(list, s)
	}
	if err := checkSources(list); err != nil {
		return err
	}
	z.updateJob(id, func(j *importJob) { j.sources = list })
	return nil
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

// importOptions are the engine's options for a read of the job. Only the Recipe sources are in them.
func (z *Zen) importOptions(j importJob, o ImportOptions) pageimport.Options {
	out := z.pageImport(j.root)
	out.Template, out.Files, out.Cache = o.Template, pageimport.Read(sourcesOf(j.sources)), j.cache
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
	return out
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
	kind, err := pageimport.AcceptsSources(sourcesOf(j.sources))
	if err != nil {
		return j, pageimport.Options{}, r, err
	}
	j.kind = kind
	po := z.importOptions(j, o)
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
	kind, err := pageimport.AcceptsSources(sourcesOf(j.sources))
	if err != nil {
		return err
	}
	if kind == pageimport.KindPhotos {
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
	kind, err := pageimport.AcceptsSources(sourcesOf(j.sources))
	if err != nil {
		return "", err
	}
	photos := kind == pageimport.KindPhotos
	if photos && !a.TakesImages() {
		return "", agents.ErrTextOnly
	}
	rj, po, r, err := z.importRequest(id, o)
	if err != nil {
		return "", err
	}
	var read []int
	for _, s := range rj.sources {
		if s.Role == pageimport.RoleRecipe {
			read = append(read, s.file.ID)
		}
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
	// The draft of an earlier read stays until this one has made its own.
	z.updateJob(id, func(j *importJob) { j.run = run })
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
			z.updateJob(id, func(j *importJob) {
				if j.run == run {
					j.options, j.kind, j.read, j.draft = po, kind, read, &d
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
		Checks: pageimport.Checks(j.options, *d), Pictures: []ImportPicture{}, Steps: d.Steps, StepHeading: d.StepHeading}
	for _, p := range d.Pictures {
		pic := ImportPicture{Photo: p.Photo, Box: p.Box, Role: p.Role, Step: p.Step, Alt: p.Alt}
		at := p.Photo
		if j.kind == pageimport.KindText {
			at = 0
		}
		if at >= 0 && at < len(j.read) {
			pic.Source = j.read[at]
		}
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
	if j.draft == nil {
		return pageimport.FreeName(j.options, folder, name), nil
	}
	o := z.savedOptions(j)
	if slices.ContainsFunc(j.draft.Pictures, func(p pageimport.Picture) bool { return p.Role == pageimport.RoleCover }) {
		o.CoverPicture = true
	}
	return pageimport.FreeName(o, folder, name), nil
}

// savedOptions are the options of the read with the pictures chosen now.
func (z *Zen) savedOptions(j importJob) pageimport.Options {
	o := j.options
	image := slices.ContainsFunc(pageimport.Templates(o), func(t pageimport.TemplateInfo) bool { return t.ID == o.Template && t.Dish })
	dish, attached := pageimport.SourcePictures(sourcesOf(j.sources), j.kind, image)
	// A photo that was read and is now the dish photo is saved as a cover of its own.
	if dish != "" && slices.Contains(o.Files, dish) {
		attached, dish = append(attached, pageimport.Attached{File: dish, Role: pageimport.RoleCover}), ""
	}
	o.Dish, o.Attached = dish, nil
	for _, a := range attached {
		if a.Role != "" {
			o.Attached = append(o.Attached, a)
		}
	}
	o.CoverPicture = dish != "" || slices.ContainsFunc(o.Attached, func(a pageimport.Attached) bool { return a.Role == pageimport.RoleCover })
	return o
}

// savedDraft is the draft to write: the found pictures the user keeps, then the chosen photos. A file that was
// removed gives no picture and is not kept as an original.
func savedDraft(j importJob, o *pageimport.Options, s ImportSave) pageimport.Draft {
	present := func(file string) bool {
		return slices.ContainsFunc(j.sources, func(x importSource) bool { return x.File == file })
	}
	covered := o.Dish != "" || slices.ContainsFunc(o.Attached, func(a pageimport.Attached) bool { return a.Role == pageimport.RoleCover })
	var pictures []pageimport.Picture
	for _, p := range s.Pictures {
		at := p.Photo
		if j.kind == pageimport.KindText {
			at = 0
		}
		if p.Photo < 0 || at >= len(o.Files) || !present(o.Files[at]) {
			continue
		}
		if covered && p.Role == pageimport.RoleCover {
			continue
		}
		pictures = append(pictures, p)
	}
	if o.KeepOriginal && j.kind == pageimport.KindPhotos {
		var files []string
		moved := map[int]int{}
		for i, f := range o.Files {
			if present(f) {
				moved[i] = len(files)
				files = append(files, f)
			}
		}
		if len(files) == 0 {
			o.KeepOriginal = false
		} else {
			o.Files = files
			for i := range pictures {
				pictures[i].Photo = moved[pictures[i].Photo]
			}
		}
	}
	for i, a := range o.Attached {
		pictures = append(pictures, pageimport.Picture{Photo: -1 - i, Box: [4]float64{0, 0, 1, 1}, Role: a.Role, Step: a.Step})
	}
	return pageimport.Draft{Folder: s.Folder, Name: s.Name, Text: s.Text, Pictures: pictures}
}

// FixImport makes a fix in the draft's text and works the checks out again. Nothing is written.
func (z *Zen) FixImport(id string, f ImportFix) (r ImportFixed, err error) {
	defer z.logImport("FixImport", &err)
	r.Checks = []pageimport.Check{}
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
	d := *j.draft
	if slices.ContainsFunc(d.Folders, func(x pageimport.Folder) bool { return x.Path == f.Folder }) {
		d.Folder = f.Folder
	}
	if name := strings.TrimSpace(f.Name); name != "" && !strings.ContainsAny(name, `/\`) {
		d.Name = name
	}
	r.Text = f.Text
	switch {
	case f.Field != "":
		r.Text, err = pageimport.FixField(f.Text, f.Field, f.Value)
	case f.Section != "":
		r.Text, r.Line, err = pageimport.AddSection(j.options, f.Text, f.Section)
	}
	if err != nil {
		return ImportFixed{Checks: []pageimport.Check{}}, err
	}
	r.Checks = pageimport.Recheck(j.options, d, r.Text)
	return r, nil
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
	o := z.savedOptions(j)
	o.KeepOriginal = s.KeepOriginal
	draft := savedDraft(j, &o, s)
	page, err = z.s.SaveImported(func(root string) (string, error) {
		if root != j.root {
			return "", errImportGone
		}
		return pageimport.SaveWithAttached(o, draft)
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
	desktop.LogApp(slog.LevelInfo, "import saved", "photos", len(j.read), "keep", s.KeepOriginal, "bytes", len(s.Text))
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
