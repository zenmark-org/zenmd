package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/engine/agents"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/pageimport"
)

const importUsage = `Usage: zenmd import <file>... [--template <id>] [--folder <path>] [--name <file>] [--dish <photo>]
                    [--agent <id>] [--keep-original] [--no-images] [--save] [--dry-run] [--yes]

Turn a photo or a text file into a page with your agent, such as a recipe. Without --save the page is printed and nothing
is written. With --save the page is written into the folder you are in and its path is printed. The suggested path and
what to check go to standard error.

Pictures of the dish and of the steps that the agent finds in the photos, or that a text file links from its own folder,
are cut out, trimmed and saved in assets/images/ under the page's name.

  <file>           1 to 6 photos of one page (JPEG, PNG; on a Mac also HEIC, WebP) or one text file (.md, .txt)
  --template       the page template (default: the one the folder's path rules give; in a cookbook, recipe)
  --folder         the category, a folder such as recipes/soups (default: the agent picks one of them)
  --name           the file name (default: from the title; a name that is taken gets -2)
  --dish           a photo of the dish: it becomes the page's picture and is not sent to the agent
  --agent          the agent to use (default: agents.default, else the first). Photos need preset: claude or endpoint:
  --keep-original  with --save, keep the photo in assets/originals/ and link to it from source (also the
                   import.keep-original setting of .zenmd.yml); it is published if you export the folder as a website
  --no-images      leave the pictures out
  --save           write the page and its pictures; no file is replaced
  --dry-run        list the files --save would write, with their sizes, and write nothing
  --yes            send without asking, for this run only

The first time an agent gets text, and the first time it gets photos, zenmd asks in the terminal, as zenmd ask does.
Exit code 0 done, 1 refused or failed (nothing is written), 2 for a wrong request.
`

// runImport is `zenmd import` (engine/page-import).
func runImport(args []string, cwd string, stdout, stderr io.Writer) int {
	var templateID, folder, name, dish, agentID string
	var keep, save, yes, noImages, dryRun bool
	var files []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		flag, val, hasVal := arg, "", false
		if strings.HasPrefix(arg, "--") {
			flag, val, hasVal = strings.Cut(arg, "=")
		}
		var into *string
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
	}
	if len(files) == 0 {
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
	kind, err := pageimport.Accepts(files, dish)
	if err != nil {
		return fail(stderr, err)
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
	photos := kind == pageimport.KindPhotos
	if photos && !agent.TakesImages() {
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
	if photos {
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
		if photos {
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
	if photos {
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
		_, list, err := pageimport.Files(o, d)
		if err != nil {
			return fails(err)
		}
		for _, f := range list {
			fmt.Fprintf(stdout, "%s (%d bytes)\n", f.Path, f.Size)
		}
		return 0
	}
	page, err := pageimport.Save(o, d)
	if err != nil {
		return fails(err)
	}
	fmt.Fprintln(stdout, page)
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
