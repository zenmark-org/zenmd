package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/engine/agents"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/pageimport"
)

const importUsage = `Usage: zenmd import <file>... [--template <id>] [--folder <path>] [--name <file>] [--recipe <file>]...
                    [--dish <photo>] [--step <n>=<photo>]... [--agent <id>] [--keep-original] [--no-images]
                    [--save] [--dry-run] [--json] [--yes]

Turn a photo or a text file into a page with your agent, such as a recipe. Without --save the page is printed and nothing
is written. With --save the page is written into the folder you are in and its path is printed. The suggested path and
what to check go to standard error.

Pictures of the dish and of the steps that the agent finds in the photos, or that a text file links from its own folder,
are cut out, trimmed and saved in assets/images/ under the page's name.

With a text file you may give up to 6 photos too. They are not sent to the agent: they become the page's pictures, the
first one the cover and the next ones steps 1, 2, 3 and so on. A photo past the last step is left out.

Photos alone are all read, as the pages of one page. --recipe marks the ones that are read: the other photos are then
pictures, as with a text file, and are never sent. --dish and --step mark a picture too.

  <file>           1 to 6 photos of one page (JPEG, PNG; on a Mac also HEIC, WebP) or one text file (.md, .txt), and up
                   to 6 photos that are pictures of the page
  --template       the page template (default: the one the folder's path rules give; in a cookbook, recipe)
  --folder         the category, a folder such as recipes/soups (default: the agent picks one of them)
  --name           the file name (default: from the title; a name that is taken gets -2)
  --recipe <file>  a photo the agent reads (repeat it for more pages)
  --dish           a photo of the dish: it becomes the page's picture and is not sent to the agent; with a text file,
                   the other photos start at step 1
  --step <n>=<photo>
                   the photo of step n, not sent to the agent (repeat it for more; two photos of one step are both kept)
  --agent          the agent to use (default: agents.default, else the first). Photos need preset: claude or endpoint:
  --keep-original  with --save, keep the photo in assets/originals/ and link to it from source (also the
                   import.keep-original setting of .zenmd.yml); it is published if you export the folder as a website
  --no-images      leave the pictures out
  --save           write the page and its pictures; no file is replaced
  --dry-run        list the files --save would write, with their sizes, and write nothing
  --json           print the draft as JSON: text, folder, name, pictures and checks
  --yes            send without asking, for this run only

The first time an agent gets text, and the first time it gets photos, zenmd asks in the terminal, as zenmd ask does.
Exit code 0 done, 1 refused or failed (nothing is written), 2 for a wrong request.
`

// runImport is `zenmd import` (engine/page-import).
func runImport(args []string, cwd string, stdout, stderr io.Writer) int {
	var templateID, folder, name, dish, agentID string
	var keep, save, yes, noImages, dryRun, asJSON bool
	var files, stepFlags, recipes []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		flag, val, hasVal := arg, "", false
		if strings.HasPrefix(arg, "--") {
			flag, val, hasVal = strings.Cut(arg, "=")
		}
		var into *string
		var step, recipe string
		switch {
		case arg == "-h" || arg == "--help":
			fmt.Fprint(stdout, importUsage)
			return 0
		case arg == "--save":
			save = true
		case arg == "--yes":
			yes = true
		case arg == "--no-images":
			noImages = true
		case arg == "--dry-run":
			dryRun = true
		case arg == "--keep-original":
			keep = true
		case arg == "--json":
			asJSON = true
		case flag == "--recipe":
			into = &recipe
		case flag == "--step":
			into = &step
		case flag == "--template":
			into = &templateID
		case flag == "--folder":
			into = &folder
		case flag == "--name":
			into = &name
		case flag == "--dish":
			into = &dish
		case flag == "--agent":
			into = &agentID
		case strings.HasPrefix(arg, "-") && arg != "-":
			return fail(stderr, usageError("unknown option "+arg))
		default:
			files = append(files, arg)
		}
		if into != nil {
			if !hasVal && i+1 < len(args) {
				i++
				val = args[i]
			}
			if val == "" {
				return fail(stderr, usageError(flag+" needs a value"))
			}
			*into = val
		}
		if step != "" {
			stepFlags = append(stepFlags, step)
		}
		if recipe != "" {
			recipes = append(recipes, recipe)
		}
	}
	if asJSON && (save || dryRun) {
		return fail(stderr, usageError("--json prints the draft; it does not go with --save or --dry-run"))
	}
	if len(files) == 0 && len(recipes) == 0 && len(stepFlags) == 0 {
		return fail(stderr, usageError("zenmd import needs a photo or a text file (zenmd import --help)"))
	}
	abs := func(p string) string {
		if p == "" || filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(cwd, p)
	}
	for i := range files {
		files[i] = abs(files[i])
	}
	dish = abs(dish)
	// A photo may be named by one flag, once. It need not be among the files.
	var steps []pageimport.Attached
	named := map[string]bool{}
	if dish != "" {
		named[filepath.Clean(dish)] = true
	}
	all := slices.Clone(files)
	add := func(f string) {
		if !slices.ContainsFunc(all, samePath(f)) {
			all = append(all, f)
		}
	}
	read := map[string]bool{}
	for _, v := range recipes {
		f := abs(v)
		if named[filepath.Clean(f)] {
			return fail(stderr, namedTwice(f))
		}
		named[filepath.Clean(f)], read[filepath.Clean(f)] = true, true
		add(f)
	}
	for _, v := range stepFlags {
		number, photo, ok := strings.Cut(v, "=")
		if !ok || photo == "" {
			return fail(stderr, usageError("--step takes <n>=<photo>"))
		}
		photo = abs(photo)
		n, err := strconv.Atoi(number)
		switch {
		case err != nil:
			return fail(stderr, usageError(filepath.Base(photo)+": --step takes <n>=<photo>, n being the step's number"))
		case n < 1:
			return fail(stderr, usageError(fmt.Sprintf("%s: there is no step %d", filepath.Base(photo), n)))
		case named[filepath.Clean(photo)]:
			return fail(stderr, namedTwice(photo))
		}
		named[filepath.Clean(photo)] = true
		steps = append(steps, pageimport.Attached{File: photo, Role: pageimport.RoleStep, Step: n})
		add(photo)
	}
	// The roles: a text file is read; photos are all read unless --recipe says which, or there is a text file.
	textFile := slices.ContainsFunc(all, isTextFile)
	sources := []pageimport.Source{}
	var photos []string // the pictures, without the dish photo of a photo import
	if dish != "" && !slices.ContainsFunc(all, samePath(dish)) {
		sources = append(sources, pageimport.Source{File: dish, Role: pageimport.RoleDish})
	}
	for _, f := range all {
		s := pageimport.Source{File: f}
		i := slices.IndexFunc(steps, func(a pageimport.Attached) bool { return samePath(a.File)(f) })
		switch {
		case dish != "" && samePath(dish)(f):
			s.Role = pageimport.RoleDish
		case i >= 0:
			s.Role, s.Step = pageimport.RoleStep, steps[i].Step
		case isTextFile(f) || read[filepath.Clean(f)] || !textFile && len(recipes) == 0:
			s.Role = pageimport.RoleRecipe
		}
		sources = append(sources, s)
		if s.Role == pageimport.RoleStep || s.Role == "" {
			if slices.ContainsFunc(photos, samePath(f)) {
				return fail(stderr, namedTwice(f))
			}
			photos = append(photos, f)
		}
	}
	kind, err := pageimport.AcceptsSources(sources)
	if err != nil {
		return fail(stderr, err)
	}
	cover := ""
	files = pageimport.Read(sources)
	if kind == pageimport.KindText {
		cover, dish = dish, ""
		switch {
		case cover == "":
		case slices.ContainsFunc(all, samePath(cover)):
			// In the order the photos were given in.
			photos = slices.DeleteFunc(slices.Clone(all), isTextFile)
		default:
			photos = append([]string{cover}, photos...)
		}
	}
	if noImages {
		photos, steps = nil, nil
	}

	gp, err := config.GlobalPath()
	if err != nil {
		return fail(stderr, err)
	}
	// Only config.yml: a folder cannot decide which program is run.
	cfg := config.Load(gp, "")
	if w := folderAgentsWarning(cwd); w != "" {
		fmt.Fprintln(stderr, "zenmd: "+w)
	}
	agent, err := agents.Pick(cfg, agentID)
	if err != nil {
		return fail(stderr, err)
	}
	dir := root(cwd)
	here := ""
	if rel, err := filepath.Rel(dir, cwd); err == nil && rel != "." {
		here = filepath.ToSlash(rel)
	}
	o := pageimport.Options{PageTemplates: builtins.PageTemplates(), Plugins: builtins.Plugins(), Root: dir, Template: templateID, Name: name, Dish: dish, Files: files, GlobalPath: gp, Cache: &pageimport.Cache{}, NoPictures: noImages}
	if o.Template == "" {
		if o.Template = pageimport.DefaultTemplate(o, here); o.Template == "" {
			return fail(stderr, usageError("choose a page template with --template; zenmd templates list shows them"))
		}
	}
	fails := func(err error) int {
		if errors.Is(err, pageimport.ErrNoTemplate) {
			return fail(stderr, usageError(err.Error()+"; zenmd templates list shows them"))
		}
		return fail(stderr, err)
	}
	if folder != "" {
		folders, err := pageimport.Folders(o)
		if err != nil {
			return fails(err)
		}
		clean := strings.Trim(filepath.ToSlash(folder), "/")
		on := func(p string) bool {
			return slices.ContainsFunc(folders, func(f pageimport.Folder) bool { return f.Path == p })
		}
		if !on(clean) && on(path.Join(here, clean)) {
			clean = path.Join(here, clean)
		}
		if !on(clean) {
			return fail(stderr, &pageimport.OffList{Folder: folder, Folders: folders})
		}
		o.Folder = clean
	}
	// Before the agent is asked: every attached photo can be used.
	for _, f := range photos {
		if err := o.CheckPhoto(f); err != nil {
			return fail(stderr, err)
		}
	}
	sendsPhotos := kind == pageimport.KindPhotos
	if sendsPhotos && !agent.TakesImages() {
		return fail(stderr, agents.ErrTextOnly)
	}
	r, err := pageimport.Request(o)
	if err != nil {
		return fails(err)
	}
	prompt, err := agents.Prompt(r)
	if err != nil {
		return fail(stderr, err)
	}
	if !agent.Usable() {
		return fail(stderr, fmt.Errorf("The program of the agent %s was not found (%s). Install it, or give its full path in config.yml.", agent.ID, agent.Command()))
	}

	store := agents.NewStore(filepath.Dir(gp))
	allowed := store.Allowed(agent)
	if sendsPhotos {
		allowed = store.AllowedImages(agent)
	}
	if !yes && !allowed {
		ok, err := askTerminal(importQuestion(agent, r, prompt))
		if err != nil {
			return fail(stderr, fmt.Errorf("The agent %s has not been allowed, and zenmd cannot ask (%v). Allow it in Zenmark, or give --yes to send this once.", agent.ID, err))
		}
		if !ok {
			return fail(stderr, fmt.Errorf("The agent %s was not allowed, so nothing was sent.", agent.ID))
		}
		if sendsPhotos {
			err = store.AllowImages(agent)
		} else {
			err = store.Allow(agent)
		}
		if err != nil {
			return fail(stderr, err)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if sendsPhotos {
		sees, err := store.Sees(ctx, agent)
		if err != nil {
			return fail(stderr, err)
		}
		if !sees {
			return fail(stderr, agents.ErrCannotSee)
		}
	}
	var answer bytes.Buffer
	if err := agents.Ask(ctx, agent, r, &answer); err != nil {
		return fail(stderr, err)
	}
	d, err := pageimport.Parse(o, answer.String())
	if err != nil {
		return fails(err)
	}
	if len(photos) > 0 {
		o.Attached, err = attachedRoles(photos, cover, o.Dish, steps, d.Steps)
		if err != nil {
			return fail(stderr, err)
		}
		if err := pageimport.Attach(o, &d); err != nil {
			return fails(err)
		}
		d.Check = append(d.Check, pageimport.LeftOut(o.Attached, d.Steps)...)
	}

	if d.Folder == "" {
		fmt.Fprintf(stderr, "Suggested: %s.md (no category fits)\n", d.Name)
	} else {
		fmt.Fprintf(stderr, "Suggested: %s\n", path.Join(d.Folder, d.Name+".md"))
	}
	if len(d.Check) > 0 {
		fmt.Fprintln(stderr, "To check:")
		for _, c := range d.Check {
			fmt.Fprintln(stderr, "  - "+c)
		}
	}
	if asJSON {
		return printDraft(o, d, stdout, stderr)
	}
	if !save && !dryRun {
		fmt.Fprint(stdout, d.Text)
		return 0
	}
	if d.Folder == "" {
		var list []string
		for _, f := range d.Folders {
			list = append(list, "  "+f.Path)
		}
		return fail(stderr, fmt.Errorf("No category fits, so nothing was written. Give one with --folder:\n%s", strings.Join(list, "\n")))
	}
	o.KeepOriginal = keep || config.Load(gp, dir).ImportKeepOriginal()
	if dryRun {
		_, list, err := pageimport.FilesWithAttached(o, d)
		if err != nil {
			return fails(err)
		}
		// The attached photos' files stand last before the page, in the order of the draft's pictures.
		var roles []string
		for _, p := range d.Pictures {
			if p.Photo >= 0 || p.Role == "" {
				continue
			}
			role := p.Role
			if role == pageimport.RoleStep {
				role += " " + strconv.Itoa(p.Step)
			}
			roles = append(roles, role+", "+filepath.Base(o.Attached[-1-p.Photo].File))
		}
		first := len(list) - 1 - len(roles)
		for i, f := range list {
			note := ""
			if i >= first && i < len(list)-1 {
				note = ": " + roles[i-first]
			}
			fmt.Fprintf(stdout, "%s (%d bytes)%s\n", f.Path, f.Size, note)
		}
		return 0
	}
	page, err := pageimport.SaveWithAttached(o, d)
	if err != nil {
		return fails(err)
	}
	fmt.Fprintln(stdout, page)
	return 0
}

func samePath(a string) func(string) bool {
	return func(b string) bool { return filepath.Clean(a) == filepath.Clean(b) }
}

func namedTwice(photo string) error { return usageError(filepath.Base(photo) + " is named twice") }

// attachedRoles are the default roles of the attached photos, with the ones --step gives. steps is how many numbered
// steps the page has. cover is the --dish photo among them; dish is one that is not among them, so they start at step 1.
func attachedRoles(photos []string, cover, dish string, given []pageimport.Attached, steps int) ([]pageimport.Attached, error) {
	var roles []pageimport.Attached
	if dish != "" {
		roles, _ = pageimport.DefaultRoles(append([]string{dish}, photos...), dish, steps)
		roles = roles[1:]
	} else {
		roles, _ = pageimport.DefaultRoles(photos, cover, steps)
	}
	for _, g := range given {
		if i := slices.IndexFunc(roles, func(a pageimport.Attached) bool { return samePath(g.File)(a.File) }); i >= 0 {
			roles[i].Role, roles[i].Step = g.Role, g.Step
		}
	}
	if err := pageimport.CheckRoles(roles, steps); err != nil {
		return nil, usageError(strings.TrimSuffix(err.Error(), "."))
	}
	return roles, nil
}

func isTextFile(f string) bool {
	return slices.Contains(pageimport.TextExts, strings.ToLower(filepath.Ext(f)))
}

// printDraft prints the draft and what there is to check as JSON.
func printDraft(o pageimport.Options, d pageimport.Draft, stdout, stderr io.Writer) int {
	type picture struct {
		pageimport.Picture
		File string `json:"file,omitempty"` // the chosen photo it is in
	}
	out := struct {
		Text     string             `json:"text"`
		Folder   string             `json:"folder"`
		Name     string             `json:"name"`
		Pictures []picture          `json:"pictures"`
		Checks   []pageimport.Check `json:"checks"`
	}{d.Text, d.Folder, d.Name, []picture{}, pageimport.Checks(o, d)}
	for _, p := range d.Pictures {
		x := picture{Picture: p}
		switch {
		case p.Photo < 0 && -1-p.Photo < len(o.Attached):
			x.File = filepath.Base(o.Attached[-1-p.Photo].File)
		case p.Photo >= 0 && p.Photo < len(o.Files) && !isTextFile(o.Files[0]):
			x.File = filepath.Base(o.Files[p.Photo])
		}
		out.Pictures = append(out.Pictures, x)
	}
	e := json.NewEncoder(stdout)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	if err := e.Encode(out); err != nil {
		return fail(stderr, err)
	}
	return 0
}

// importQuestion is the question before an agent's first import: what runs, the photos and the exact text.
func importQuestion(a agents.Agent, r agents.Request, prompt string) string {
	what := "this text"
	if len(r.Images) > 0 {
		size := 0
		for _, im := range r.Images {
			size += len(im.Data)
		}
		what = fmt.Sprintf("%d %s (%d KB, prepared without the camera's details) and this text", len(r.Images), plural(len(r.Images), "photo", "photos"), (size+1023)/1024)
	}
	if a.Endpoint != "" {
		return fmt.Sprintf("zenmd will ask the agent %s, a model server on this Mac:\n  %s\n\nand send it %s. They go to that server on this Mac and nowhere else:\n\n%s\n"+
			"Allow it, and remember the permission? [y/N] ", a.ID, a.Command(), what, indent(prompt))
	}
	return fmt.Sprintf("zenmd will run the agent %s:\n  %s\n\nand send it %s, which it may pass to its provider:\n\n%s\n"+
		"Allow it, and remember the permission? [y/N] ", a.ID, a.Command(), what, indent(prompt))
}
