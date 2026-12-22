package cliset

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/session"
	"github.com/zenmark-org/zenmd/engine/sitetemplates"
	"github.com/zenmark-org/zenmd/internal/cli"
)

// InitSite is `zenmd init` and `zenmd blueprint` of the command-line build:
// it lists blueprints, makes one, writes a newer built-in beside the user's
// copy, or creates a site, and tells what it did on stdout. The folders it
// shows (--dir) are printed, never opened.
func InitSite(i cli.Init, stdout, stderr io.Writer) error {
	return InitSiteWith(nil)(i, stdout, stderr)
}

// InitSiteWith is InitSite for a build that has a file manager: the app passes
// desktop.Reveal. `zenmd init --dir` and `zenmd templates --dir` still print the
// path and never call it; it is for the callers that show a folder on request.
func InitSiteWith(reveal func(dir string) error) cli.Initer {
	return InitWith(Templates(), reveal)
}

// InitWith is InitSiteWith with the built-in blueprints given (the app's tests replace them).
func InitWith(presets fs.FS, reveal func(dir string) error) cli.Initer {
	_ = reveal // init only prints folders (specs/packaging/linux-cli, Security)
	return func(i cli.Init, stdout, stderr io.Writer) error {
		globalPath, _ := config.GlobalPath()
		s := session.New(session.Options{GlobalPath: globalPath, Presets: presets})
		defer s.Close()
		return RunInit(s.Templates(), i, stdout, stderr)
	}
}

// RunInit does the work of InitSite on the templates api it is given.
func RunInit(tpls session.TemplatesAPI, i cli.Init, stdout, stderr io.Writer) error {
	defer func() { // what happened to the templates folder (the sites move) is told once
		for _, n := range tpls.Notes() {
			fmt.Fprintln(stderr, "zenmd: "+n)
		}
	}()
	if i.Pages {
		return initPages(tpls, i, stdout, stderr)
	}
	if i.ShowDir {
		dir, _ := tpls.Folder()
		if dir == "" {
			return errors.New("there is no blueprints folder")
		}
		fmt.Fprintln(stdout, sitetemplates.BlueprintsDir(dir))
		return nil
	}
	if i.New {
		out, err := tpls.New(i.Template, i.From)
		if err != nil {
			return err
		}
		fmt.Fprintf(stdout, "Made the blueprint %s in %s. Edit its blueprint.yml, then try it with: zenmd init --blueprint %s <folder>\n", i.Template, out, i.Template)
		return nil
	}
	if i.Show {
		return showBlueprint(tpls, i, stdout)
	}
	if i.Check {
		return checkBlueprintCmd(tpls, i, stdout, stderr)
	}
	if i.Save {
		return saveBlueprintCmd(tpls, i, stdout, stderr)
	}
	if i.AddSection {
		return addSectionCmd(tpls, i, stdout)
	}
	if i.Update {
		res, err := tpls.Update(i.Template)
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, updateSummary(i.Template, res))
		return nil
	}

	l := tpls.Listing()
	for _, w := range l.Warnings {
		fmt.Fprintln(stderr, "zenmd: "+w)
	}
	if l.Note != "" {
		fmt.Fprintln(stderr, "zenmd: "+l.Note)
	}
	if i.List {
		width := 0
		for _, t := range l.Templates {
			width = max(width, len(t.ID))
		}
		for _, t := range l.Templates {
			switch {
			case t.Err != "":
				fmt.Fprintf(stdout, "%-*s  (invalid: %s)\n", width, t.ID, t.Err)
			default:
				line := fmt.Sprintf("%-*s  %s", width, t.ID, t.Name)
				if t.Description != "" {
					line += " — " + t.Description
				}
				if t.Update != "" {
					line += fmt.Sprintf(" [update available: %s, see zenmd init --update %s]", t.Update, t.ID)
				}
				fmt.Fprintln(stdout, line)
			}
		}
		if len(l.Templates) == 0 {
			fmt.Fprintln(stdout, "No blueprints.")
		}
		return nil
	}

	var t sitetemplates.Template
	found := false
	for _, x := range l.Templates {
		if x.ID == i.Template {
			t, found = x, true
		}
	}
	if !found {
		var ids []string
		for _, x := range l.Templates {
			if x.Err == "" {
				ids = append(ids, x.ID)
			}
		}
		return cli.UsageError(fmt.Sprintf("there is no blueprint %q (blueprints: %s)", i.Template, strings.Join(ids, ", ")))
	}
	if t.Err != "" {
		return fmt.Errorf("blueprint %s is not valid: %s", t.ID, t.Err)
	}
	if l.Holds(i.Dir) {
		return errors.New("choose a folder outside the blueprints folder")
	}
	res, err := sitetemplates.Create(t, i.Dir, i.Values)
	if err != nil {
		return err
	}
	n := fmt.Sprintf("%d files", len(res.Files))
	if len(res.Files) == 1 {
		n = "1 file"
	}
	shown := shownFolder(i.Dir)
	fmt.Fprintf(stdout, "Created %s in %s (%s). Open it with: zenmd %s\n", n, shown, t.Name, shellQuote(shown))
	return nil
}

// shownFolder names dir the short way: relative to the current folder when it
// is inside it ("." for the folder itself).
func shownFolder(dir string) string {
	if cwd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(cwd, dir); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return rel
		}
	}
	return dir
}

// shellQuote quotes s for a shell only when it needs it.
func shellQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._-/+,:@") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// updateSummary says what an update did.
func updateSummary(id string, res sitetemplates.UpdateResult) string {
	if res.InPlace {
		return fmt.Sprintf("Updated %s in place: %s. It had no edits of yours.", id, res.Path)
	}
	return fmt.Sprintf("Wrote the newer %s to %s. Your copy has edits, so it was left as it is: compare the two, keep what you like, then delete the new one.", id, res.Path)
}

// initPages is zenmd templates: the page templates (list, show, update) and the templates folder (--dir).
func initPages(tpls session.TemplatesAPI, i cli.Init, stdout, stderr io.Writer) error {
	if i.ShowDir {
		dir, _ := tpls.Folder()
		if dir == "" {
			return errors.New("there is no templates folder")
		}
		fmt.Fprintln(stdout, dir)
		return nil
	}
	if i.Update {
		res, err := tpls.UpdatePage(i.Template)
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, updateSummary(i.Template, res))
		return nil
	}
	l := tpls.PagesIn(i.Dir) // the folder zenmd is run in: its own .zen/templates show too
	for _, w := range l.Warnings {
		fmt.Fprintln(stderr, "zenmd: "+w)
	}
	if l.Note != "" {
		fmt.Fprintln(stderr, "zenmd: "+l.Note)
	}
	if i.List {
		if i.JSON {
			b, err := json.MarshalIndent(l.Templates, "", "  ")
			if err != nil {
				return err
			}
			fmt.Fprintln(stdout, string(b))
			return nil
		}
		width := 0
		for _, p := range l.Templates {
			width = max(width, len(p.ID))
		}
		label := ""
		for _, p := range l.Templates { // already by category, then name
			if p.CategoryLabel != label {
				if label != "" {
					fmt.Fprintln(stdout)
				}
				label = p.CategoryLabel
				fmt.Fprintln(stdout, label)
			}
			if p.Error != "" {
				fmt.Fprintf(stdout, "  %-*s  (invalid: %s)  %s\n", width, p.ID, p.Error, p.Path)
				continue
			}
			line := fmt.Sprintf("  %-*s  %-9s", width, p.ID, SourceLabel(p.Source, p.Edited))
			if p.Version != "" {
				line += "  " + p.Version
			}
			line += "  " + p.Name
			if p.Update != "" {
				line += fmt.Sprintf("  [update available: %s, see zenmd templates update %s]", p.Update, p.ID)
			}
			fmt.Fprintln(stdout, strings.TrimRight(line, " "))
		}
		if len(l.Templates) == 0 {
			fmt.Fprintln(stdout, "No page templates.")
		}
		return nil
	}
	for _, p := range l.Templates {
		if p.ID != i.Template {
			continue
		}
		if p.Error != "" {
			return fmt.Errorf("page template %s is not valid: %s", p.ID, p.Error)
		}
		if i.JSON {
			b, err := json.MarshalIndent(p, "", "  ")
			if err != nil {
				return err
			}
			fmt.Fprintln(stdout, string(b))
			return nil
		}
		showPage(stdout, p)
		return nil
	}
	var ids []string
	for _, p := range l.Templates {
		ids = append(ids, p.ID)
	}
	return cli.UsageError(fmt.Sprintf("there is no page template %q (page templates: %s)", i.Template, strings.Join(ids, ", ")))
}

func SourceLabel(src string, edited bool) string {
	switch src {
	case sitetemplates.SourceFolder:
		return "this folder"
	case sitetemplates.SourceCustom:
		return "custom"
	}
	if edited {
		return "built-in, edited"
	}
	return "built-in"
}

func showPage(w io.Writer, p session.PageTemplateInfo) {
	fmt.Fprintf(w, "%s: %s\n", p.ID, p.Name)
	if p.Description != "" {
		fmt.Fprintln(w, p.Description)
	}
	from := SourceLabel(p.Source, p.Edited)
	if p.Path != "" {
		from += ", " + p.Path
	}
	layout := p.Layout
	if layout == "" {
		layout = "the folder's layout"
	}
	meta := "Layout: " + layout + "\nPlugins: " + listOrNone(p.Plugins) + "\nUsed by: " + listOrNone(p.UsedBy) + "\nFrom: " + from
	if p.Version != "" {
		meta += "\nVersion: " + p.Version
	}
	fmt.Fprintln(w, meta)
	if len(p.Rules) > 0 {
		fmt.Fprintln(w, "Rules here: "+strings.Join(p.Rules, ", "))
	}
	fmt.Fprintln(w, "\nFields")
	if len(p.Fields) == 0 {
		fmt.Fprintln(w, "  (none)")
	}
	width := 0
	for _, f := range p.Fields {
		width = max(width, len(f.Name))
	}
	for _, f := range p.Fields {
		line := fmt.Sprintf("  %-*s  %-7s", width, f.Name, f.Type)
		if f.Required {
			line += "  required"
		}
		if f.Default != "" {
			line += "  default " + f.Default
		}
		fmt.Fprintln(w, strings.TrimRight(line, " "))
	}
	if len(p.Outline) > 0 {
		fmt.Fprintln(w, "\nStructure")
		for _, o := range p.Outline {
			fmt.Fprintln(w, "  "+strings.Repeat("  ", o.Depth)+"- "+o.Text)
		}
	}
	fmt.Fprintln(w, "\nSkeleton")
	for _, line := range strings.Split(strings.TrimRight(p.Skeleton, "\n"), "\n") {
		fmt.Fprintln(w, strings.TrimRight("  "+line, " "))
	}
}

func listOrNone(ids []string) string {
	if len(ids) == 0 {
		return "none"
	}
	return strings.Join(ids, ", ")
}

// blueprintShown is zenmd blueprint show --json: the blueprint's head and the tree it is made of.
type blueprintShown struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Version     string `json:"version"`
	sitetemplates.Tree
}

// showBlueprint is zenmd blueprint show <id>: what the blueprint is made of, in sidebar order (the
// home, each section with its index, the root pages), each as <title> <page template> <layout> <plugins>,
// then the layouts and plugins it needs.
func showBlueprint(tpls session.TemplatesAPI, i cli.Init, stdout io.Writer) error {
	var head sitetemplates.Template
	found := false
	var ids []string
	for _, x := range tpls.Listing().Templates {
		if x.Err == "" {
			ids = append(ids, x.ID)
		}
		if x.ID == i.Template {
			head, found = x, true
		}
	}
	if !found {
		return cli.UsageError(fmt.Sprintf("there is no blueprint %q (blueprints: %s)", i.Template, strings.Join(ids, ", ")))
	}
	tree, err := tpls.Tree(i.Template)
	if err != nil {
		return err
	}
	if i.JSON {
		b, err := json.MarshalIndent(blueprintShown{head.ID, head.Name, head.Description, head.Version, tree}, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, string(b))
		return nil
	}
	fmt.Fprintf(stdout, "%s: %s\n", head.ID, head.Name)
	if head.Description != "" {
		fmt.Fprintln(stdout, head.Description)
	}
	fmt.Fprintln(stdout, "Version: "+head.Version)
	fmt.Fprintln(stdout, "\nMade of")
	type row struct{ name, template, layout, plugins string }
	var rows []row
	var walk func(ns []sitetemplates.Node, depth int)
	walk = func(ns []sitetemplates.Node, depth int) {
		for _, n := range ns {
			name := n.Title
			switch n.Role {
			case "home":
				name = "Home"
			case "index":
				name = "index"
			}
			tpl := n.Template
			if tpl == "" {
				tpl = "-"
			}
			rows = append(rows, row{strings.Repeat("  ", depth) + name, tpl, n.Layout, strings.Join(n.Plugins, ", ")})
			walk(n.Children, depth+1)
		}
	}
	walk(tree.Nodes, 0)
	if len(rows) == 0 {
		fmt.Fprintln(stdout, "  files only")
	}
	var wn, wt, wl int
	for _, r := range rows {
		wn, wt, wl = max(wn, len([]rune(r.name))), max(wt, len(r.template)), max(wl, len(r.layout))
	}
	for _, r := range rows {
		pad := strings.Repeat(" ", wn-len([]rune(r.name)))
		fmt.Fprintln(stdout, strings.TrimRight(fmt.Sprintf("  %s%s  %-*s  %-*s  %s", r.name, pad, wt, r.template, wl, r.layout, r.plugins), " "))
	}
	fmt.Fprintln(stdout, "\nNeeds")
	fmt.Fprintln(stdout, "  Layouts: "+listOrNone(tree.Needs.Layouts))
	fmt.Fprintln(stdout, "  Plugins: "+listOrNone(tree.Needs.Plugins))
	if len(tree.Notes) > 0 {
		fmt.Fprintln(stdout, "\nNotes")
		for _, n := range tree.Notes {
			fmt.Fprintln(stdout, "  "+n)
		}
	}
	return nil
}

// BlueprintProblem is one problem `zenmd check` finds in the blueprint's temporary folder.
type BlueprintProblem struct {
	Page     string `json:"page"`
	Line     int    `json:"line"`
	Severity string `json:"severity"`
	Rule     string `json:"rule"`
	Message  string `json:"message"`
	Fix      string `json:"fix"`
}

// BlueprintCheck is the result of zenmd blueprint check: what the structure check found on a folder made
// from the blueprint, and the notes on how the blueprint itself is made (sitetemplates.Resolve).
type BlueprintCheck struct {
	ID       string             `json:"id"`
	Pages    int                `json:"pages"`
	Errors   int                `json:"errors"`
	Warnings int                `json:"warnings"`
	Problems []BlueprintProblem `json:"problems"` // errors and warnings, by page
	Notes    []string           `json:"notes"`
}

// CheckBlueprint builds the blueprint id into a temporary folder, runs the structure check on it (the same
// engine as zenmd check) and adds the notes of its tree. A blueprint that cannot be resolved or built is an
// error that says why. The temporary folder is removed.
func CheckBlueprint(tpls session.TemplatesAPI, globalPath, id string) (BlueprintCheck, error) {
	var head sitetemplates.Template
	found := false
	var ids []string
	for _, x := range tpls.Listing().Templates {
		if x.Err == "" {
			ids = append(ids, x.ID)
		}
		if x.ID == id {
			head, found = x, true
		}
	}
	if !found {
		return BlueprintCheck{}, cli.UsageError(fmt.Sprintf("there is no blueprint %q (blueprints: %s)", id, strings.Join(ids, ", ")))
	}
	tree, err := tpls.Tree(id)
	if err != nil {
		return BlueprintCheck{}, err
	}
	res := BlueprintCheck{ID: id, Problems: []BlueprintProblem{}, Notes: append([]string{}, tree.Notes...)}
	folder, cleanup, err := sitetemplates.BuildTemp(head, nil)
	if err != nil {
		return res, err
	}
	defer cleanup()
	rep, err := session.CheckFolder(session.SiteEnv{GlobalPath: globalPath, Version: cli.Version}, session.CheckOptions{Dir: folder})
	if err != nil {
		return res, err
	}
	res.Pages = rep.Pages
	for _, r := range rep.Results {
		for _, p := range r.Problems {
			switch p.Severity {
			case "error":
				res.Errors++
			case "warning":
				res.Warnings++
			default:
				continue
			}
			res.Problems = append(res.Problems, BlueprintProblem{Page: r.Path, Line: p.Line, Severity: p.Severity, Rule: p.Rule, Message: strings.Join(strings.Fields(p.Message), " "), Fix: p.Fix})
		}
	}
	return res, nil
}

// checkBlueprintCmd is zenmd blueprint check <id> [--json]: the notes, then one line per problem as zenmd check
// prints them (<page>:<line>: <severity>: <message>) on stdout, the summary on stderr. It fails on errors.
func checkBlueprintCmd(tpls session.TemplatesAPI, i cli.Init, stdout, stderr io.Writer) error {
	globalPath, _ := config.GlobalPath()
	res, err := CheckBlueprint(tpls, globalPath, i.Template)
	if err != nil {
		return err
	}
	if i.JSON {
		b, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			return err
		}
		fmt.Fprintln(stdout, string(b))
	} else {
		for _, n := range res.Notes {
			fmt.Fprintf(stdout, "%s: note: %s\n", res.ID, n)
		}
		for _, p := range res.Problems {
			if p.Line > 0 {
				fmt.Fprintf(stdout, "%s:%d: %s: %s\n", p.Page, p.Line, p.Severity, p.Message)
			} else {
				fmt.Fprintf(stdout, "%s: %s: %s\n", p.Page, p.Severity, p.Message)
			}
		}
	}
	fmt.Fprintf(stderr, "Checked %s: %d pages, %d errors, %d warnings, %d notes\n", res.ID, res.Pages, res.Errors, res.Warnings, len(res.Notes))
	if res.Errors > 0 {
		return fmt.Errorf("blueprint %s has %d %s", res.ID, res.Errors, map[bool]string{true: "error", false: "errors"}[res.Errors == 1])
	}
	return nil
}

// SaveOptionsOf reads --pages: "" and "all" keep every page, "none" none, anything else is a comma list of
// pages (paths from the folder).
func SaveOptionsOf(pages string) sitetemplates.SaveOptions {
	switch strings.TrimSpace(pages) {
	case "", "all":
		return sitetemplates.SaveOptions{}
	case "none":
		return sitetemplates.SaveOptions{KeepSet: true}
	}
	o := sitetemplates.SaveOptions{KeepSet: true}
	for _, p := range strings.Split(pages, ",") {
		if p = strings.TrimSpace(p); p != "" {
			o.Keep = append(o.Keep, p)
		}
	}
	return o
}

// SaveBlueprint makes the blueprint id from the folder (zenmd blueprint save). The built-in blueprints are
// installed first, so an id that is one of theirs is refused.
func SaveBlueprint(tpls session.TemplatesAPI, id, folder string, o sitetemplates.SaveOptions) (sitetemplates.SaveResult, error) {
	tpls.Listing()
	dir, _ := tpls.Folder()
	if dir == "" {
		return sitetemplates.SaveResult{}, errors.New("there is no blueprints folder")
	}
	return sitetemplates.Save(dir, nil, id, folder, o)
}

func saveBlueprintCmd(tpls session.TemplatesAPI, i cli.Init, stdout, stderr io.Writer) error {
	res, err := SaveBlueprint(tpls, i.Template, i.Dir, SaveOptionsOf(i.KeepPages))
	if err != nil {
		return err
	}
	for _, n := range res.Notes {
		fmt.Fprintln(stderr, "zenmd: "+n)
	}
	fmt.Fprintf(stdout, "Saved the blueprint %s in %s (%s, %s). Check it with: zenmd blueprint check %s\n", i.Template, res.Dir,
		countOf(res.Sections, "section", "sections"), countOf(res.Pages, "starting page", "starting pages"), i.Template)
	return nil
}

func countOf(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// AddSection adds a section to a folder in use (zenmd blueprint add-section).
func AddSection(tpls session.TemplatesAPI, folder string, o sitetemplates.AddSectionOptions) (sitetemplates.AddSectionResult, error) {
	dir, _ := tpls.Folder()
	return sitetemplates.AddSection(folder, o, dir, builtins.PageTemplates())
}

func addSectionCmd(tpls session.TemplatesAPI, i cli.Init, stdout io.Writer) error {
	res, err := AddSection(tpls, i.Dir, sitetemplates.AddSectionOptions{Title: i.Title, Template: i.SectionTemplate, Folder: i.SectionFolder})
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Added the section %s to %s: made %s, changed %s.\n", i.Title, shownFolder(i.Dir), res.Files[0], strings.Join(res.Files[1:], " and "))
	return nil
}
