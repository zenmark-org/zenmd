package blueprints_test

// Tests for the electronics blueprint (builtins/blueprints/electronics). It is loaded from its folder,
// not through IDs: registering it (embed line and IDs) is the lead's integration step.

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/builtins/pagetemplates"
	"github.com/zenmark-org/zenmd/engine/breadboard"
	"github.com/zenmark-org/zenmd/engine/parts"
	"github.com/zenmark-org/zenmd/engine/session"
	enginetemplates "github.com/zenmark-org/zenmd/engine/sitetemplates"
	"github.com/zenmark-org/zenmd/engine/structure"
)

func electronicsTemplate(t *testing.T) enginetemplates.Template {
	t.Helper()
	parent := t.TempDir()
	if err := os.CopyFS(filepath.Join(parent, "electronics"), os.DirFS("electronics")); err != nil {
		t.Fatalf("no electronics folder: %v", err)
	}
	list, _ := enginetemplates.Builtins(os.DirFS(parent))
	if len(list) != 1 {
		t.Fatalf("%d blueprints", len(list))
	}
	tp := list[0]
	if tp.Err != "" {
		t.Fatalf("electronics is invalid: %s", tp.Err)
	}
	tp.PageSource = pagetemplates.FS
	return tp
}

// electronics makes a project. The settings folder is a temporary one.
func electronics(t *testing.T, examples bool, more map[string]string) string {
	t.Helper()
	isolate(t)
	target := filepath.Join(t.TempDir(), "Lamp")
	vals := map[string]string{"title": "My lamp", "author": "Ana", "examples": "true"}
	if !examples {
		vals["examples"] = "false"
	}
	for k, v := range more {
		vals[k] = v
	}
	if _, err := enginetemplates.Create(electronicsTemplate(t), target, vals); err != nil {
		t.Fatal(err)
	}
	return target
}

func isolate(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("APPDATA", filepath.Join(home, ".config"))
}

func allFiles(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	err := fs.WalkDir(os.DirFS(root), ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// exampleFiles are the files only the button lamp example has.
var exampleFiles = []string{
	"hardware/breadboard/board.breadboard.yml", "hardware/breadboard/led.breadboard.yml",
	"hardware/breadboard/button.breadboard.yml", "hardware/breadboard/together.breadboard.yml",
	"docs/public/how-to/test-parts/index.md", "docs/public/how-to/test-parts/board.md",
	"docs/public/how-to/test-parts/led.md", "docs/public/how-to/test-parts/button.md",
	"docs/public/how-to/test-parts/together.md",
	"docs/public/assets/parts/controller.png", "docs/public/assets/parts/led-red.png",
	"docs/public/assets/parts/resistor-330.png", "docs/public/assets/parts/push-button.png",
	"docs/public/assets/parts/breadboard-half.png",
	"docs/wiki/parts/controller.md", "docs/wiki/parts/led-red.md", "docs/wiki/parts/resistor-330.md",
	"docs/wiki/parts/push-button.md", "docs/wiki/parts/breadboard-half.md",
	"docs/plan/specs/firmware/button-lamp/spec.md", "docs/plan/specs/hardware/main-board/spec.md",
	"docs/plan/specs/enclosure/box/spec.md",
	"renders/controller.py", "renders/led-red.py", "renders/resistor-330.py", "renders/push-button.py",
	"renders/breadboard-half.py",
}

var baseFiles = []string{
	"README.md", "CLAUDE.md", "AGENTS.md", "Makefile", ".zenmd.yml", ".gitignore",
	"docs/index.md", "docs/plan/index.md", "docs/plan/project.md", "docs/plan/rules.md",
	"docs/plan/specs/index.md", "docs/plan/specs/firmware/index.md", "docs/plan/specs/hardware/index.md",
	"docs/plan/specs/enclosure/index.md",
	"docs/public/index.md", "docs/public/how-to/index.md", "docs/public/how-to/measure.md",
	"docs/public/how-to/simulate.md", "docs/public/how-to/solder.md", "docs/public/how-to/enclosure.md",
	"docs/public/manual/index.md", "docs/public/manual/manual.md", "docs/public/assets/index.md",
	"docs/public/assets/diagrams/block-diagram.lini",
	"docs/public/assets/parts/.gitkeep", "docs/public/assets/breadboards/.gitkeep",
	"docs/public/assets/photos/.gitkeep", "docs/public/assets/ui/.gitkeep",
	"docs/wiki/index.md", "docs/wiki/bom.md", "docs/wiki/test-log.md", "docs/wiki/upgrades.md",
	"docs/wiki/parts/index.md",
	"hardware/README.md", "hardware/parts.yml", "firmware/README.md", "enclosure/README.md",
	"renders/README.md", "renders/lib/studio.py", "renders/lib/parts.py",
	"assets/README.txt", "assets/images/README.txt", "assets/diagrams/README.txt", "assets/files/README.txt",
	".zen/templates/project-home.yml", ".zen/templates/part.yml", ".zen/templates/bench-test.yml",
	".zen/templates/manual.yml", ".zen/templates/spec.yml", ".zen/templates/section-index.yml",
}

func TestElectronicsTree(t *testing.T) {
	tp := electronicsTemplate(t)
	if tp.ID != "electronics" || tp.Name != "Electronics project" {
		t.Errorf("id %q name %q", tp.ID, tp.Name)
	}
	var asks []string
	for _, a := range tp.Ask {
		asks = append(asks, a.Key+"="+a.Default)
	}
	if want := "title={{folder}},author={{user}},controller=ESP32-S3 board,examples=true"; strings.Join(asks, ",") != want {
		t.Errorf("asks %v", asks)
	}
	root := electronics(t, true, map[string]string{"controller": "FeatherS3[D]"})
	for _, f := range append(append([]string(nil), baseFiles...), exampleFiles...) {
		if !exists(root, f) {
			t.Errorf("%s is missing", f)
		}
	}
	if exists(root, "index.md") || exists(root, "_examples") {
		t.Error("the home is README.md and the overlay folder is not copied")
	}
	for _, f := range allFiles(t, root) {
		if strings.HasSuffix(f, ".md") || strings.HasSuffix(f, ".yml") {
			if !strings.HasPrefix(f, ".zen/") && strings.Contains(readFile(t, root, f), "{{") {
				t.Errorf("%s: a placeholder is left", f)
			}
		}
	}
	list, probs := parts.Parse("parts.yml", []byte(readFile(t, root, "hardware/parts.yml")))
	if len(probs) != 0 || len(list.Parts) != 5 {
		t.Fatalf("parts %v %+v", probs, list.Parts)
	}
	refs := map[string]string{}
	for _, p := range list.Parts {
		refs[p.ID] = strings.Join(p.Refs, ",")
	}
	for id, ref := range map[string]string{"controller": "U1", "led-red": "D1", "resistor-330": "R1", "push-button": "S1", "breadboard-half": ""} {
		if got, ok := refs[id]; !ok || got != ref {
			t.Errorf("part %s refs %q", id, got)
		}
	}
	if !strings.Contains(list.Parts[0].Name, "FeatherS3[D]") {
		t.Errorf("the controller is %q", list.Parts[0].Name)
	}
	if !strings.Contains(readFile(t, root, "README.md"), "# My lamp\n") {
		t.Error("the home has no title")
	}
	for _, f := range []string{"docs/public/how-to/test-parts/board.md", "docs/public/how-to/test-parts/led.md",
		"docs/public/how-to/test-parts/button.md", "docs/public/how-to/test-parts/together.md"} {
		src := readFile(t, root, f)
		for _, w := range []string{":::breadboard{", ":::check", ":::measure"} {
			if !strings.Contains(src, w) {
				t.Errorf("%s has no %s", f, w)
			}
		}
	}
	if !strings.Contains(readFile(t, root, "docs/plan/index.md"), ":::spec-board") {
		t.Error("the plan has no spec board")
	}
	if !strings.Contains(readFile(t, root, "docs/plan/project.md"), ":::pinout") {
		t.Error("the project page has no pinout")
	}
	// Scripts and drawings are copied byte for byte.
	for _, f := range []string{"renders/lib/studio.py", "renders/lib/parts.py", "Makefile"} {
		if src, err := os.ReadFile(filepath.Join("electronics", f)); err != nil || string(src) != readFile(t, root, f) {
			t.Errorf("%s differs: %v", f, err)
		}
	}
	for _, id := range []string{"controller", "led-red", "resistor-330", "push-button", "breadboard-half"} {
		f := "renders/" + id + ".py"
		if src, err := os.ReadFile(filepath.Join("electronics", "_examples", f)); err != nil || string(src) != readFile(t, root, f) {
			t.Errorf("%s differs: %v", f, err)
		}
	}
}

func TestElectronicsNoExample(t *testing.T) {
	root := electronics(t, false, nil)
	for _, f := range baseFiles {
		if !exists(root, f) {
			t.Errorf("%s is missing", f)
		}
	}
	for _, f := range exampleFiles {
		if exists(root, f) {
			t.Errorf("%s is made without the example", f)
		}
	}
	mention := regexp.MustCompile(`(?i)button lamp|button-lamp|led-red|resistor-330|test-parts/(board|led|button|together)|main-board`)
	for _, f := range allFiles(t, root) {
		if strings.HasPrefix(f, ".zen/") {
			continue
		}
		if m := mention.FindString(readFile(t, root, f)); m != "" {
			t.Errorf("%s mentions %q", f, m)
		}
	}
	list, probs := parts.Parse("parts.yml", []byte(readFile(t, root, "hardware/parts.yml")))
	if len(probs) != 0 || len(list.Parts) != 0 {
		t.Errorf("parts %v %+v", probs, list.Parts)
	}
	// Deleting the example pages by hand leaves no broken link.
	with := electronics(t, true, nil)
	for _, f := range exampleFiles {
		if strings.HasSuffix(f, ".md") && f != "docs/public/how-to/test-parts/index.md" {
			if err := os.Remove(filepath.Join(with, filepath.FromSlash(f))); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := os.RemoveAll(filepath.Join(with, "docs/public/how-to/test-parts")); err != nil {
		t.Fatal(err)
	}
	for _, p := range problems(t, with) {
		if strings.Contains(p, "broken") {
			t.Error(p)
		}
	}
}

var linkRE = regexp.MustCompile("\\]\\(([^)\\s]+)\\)|```lini +(\\S+)|\\{src=([^ }]+)")

func TestPublicLinks(t *testing.T) {
	for _, on := range []bool{true, false} {
		root := electronics(t, on, nil)
		for _, f := range allFiles(t, root) {
			if !strings.HasPrefix(f, "docs/public/") || !strings.HasSuffix(f, ".md") {
				continue
			}
			for _, m := range linkRE.FindAllStringSubmatch(readFile(t, root, f), -1) {
				target := m[1] + m[2] + m[3]
				if strings.Contains(target, "://") || strings.HasPrefix(target, "#") || strings.HasPrefix(target, "/hardware/breadboard/") {
					continue // a breadboard layout is drawn from hardware/, not linked
				}
				to := path.Join(path.Dir(f), strings.SplitN(target, "#", 2)[0])
				if !strings.HasPrefix(to, "docs/public/") || !exists(root, to) {
					t.Errorf("%s links %s", f, target)
				}
			}
		}
	}
}

func problems(t *testing.T, dir string) []string {
	t.Helper()
	rep, err := session.CheckFolder(session.SiteEnv{GlobalPath: filepath.Join(t.TempDir(), "config.yml")}, session.CheckOptions{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Pages == 0 {
		t.Error("no pages were checked")
	}
	var out []string
	for _, r := range rep.Results {
		for _, p := range r.Problems {
			if p.Severity != "suggestion" {
				out = append(out, r.Path+": "+p.Severity+": "+p.Message)
			}
		}
	}
	return out
}

// clean fails on every problem of the folder, of docs/public alone, of the parts and of the layouts,
// and on every page that renders with a warning.
func clean(t *testing.T, root string) {
	t.Helper()
	for _, dir := range []string{root, filepath.Join(root, "docs", "public")} {
		for _, p := range problems(t, dir) {
			t.Error(p)
		}
	}
	if _, probs := parts.Parse("parts.yml", []byte(readFile(t, root, "hardware/parts.yml"))); len(probs) != 0 {
		t.Errorf("parts: %+v", probs)
	}
	for _, f := range allFiles(t, root) {
		if strings.HasSuffix(f, ".breadboard.yml") {
			l, probs := breadboard.Parse([]byte(readFile(t, root, f)))
			if probs = append(probs, l.Check()...); len(probs) != 0 {
				t.Errorf("%s: %+v", f, probs)
			}
		}
	}
	s := specbookSession(t, root)
	for _, f := range allFiles(t, root) {
		if !strings.HasSuffix(f, ".md") || strings.HasPrefix(f, ".zen/") {
			continue
		}
		p, err := s.Page(f)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Warnings) != 0 || strings.Contains(p.HTML, "zen-plugin-error") {
			t.Errorf("%s: %v", f, p.Warnings)
		}
	}
}

func TestElectronicsClean(t *testing.T) {
	for _, on := range []bool{true, false} {
		clean(t, electronics(t, on, nil))
	}
}

// A title with [ and *, and a controller name with quotes, break nothing.
func TestElectronicsOddNames(t *testing.T) {
	root := electronics(t, true, map[string]string{"title": `Lamp [v2] *new*`, "controller": `The "S3": [mini]`})
	clean(t, root)
	list, _ := parts.Parse("parts.yml", []byte(readFile(t, root, "hardware/parts.yml")))
	if len(list.Parts) != 5 || !strings.Contains(list.Parts[0].Name, `The "S3": [mini]`) {
		t.Errorf("parts %+v", list.Parts)
	}
}

// New Page in docs/wiki/parts of a project without the example.
func TestElectronicsNewPart(t *testing.T) {
	root := electronics(t, false, nil)
	rel, err := enginetemplates.NewPage(enginetemplates.NewPageOptions{Folder: root, Builtins: pagetemplates.FS, Path: "docs/wiki/parts/fuse.md", Template: "part"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(readFile(t, root, rel), "layout: part") {
		t.Errorf("%s:\n%s", rel, readFile(t, root, rel))
	}
	for _, p := range problems(t, root) {
		t.Error(p)
	}
}

func TestElectronicsRules(t *testing.T) {
	root := electronics(t, true, nil)
	s := specbookSession(t, root)
	for page, layout := range map[string]string{
		"README.md": "project", "docs/index.md": "landing", "docs/public/index.md": "landing",
		"docs/public/how-to/index.md": "landing", "docs/public/how-to/solder.md": "course",
		"docs/public/how-to/test-parts/led.md": "course", "docs/public/manual/manual.md": "manual",
		"docs/plan/specs/firmware/button-lamp/spec.md": "spec", "docs/plan/specs/firmware/index.md": "landing",
		"docs/wiki/parts/led-red.md": "part", "docs/wiki/parts/index.md": "landing",
		"docs/plan/project.md": "wide", "docs/wiki/bom.md": "wide",
	} {
		p, err := s.Page(page)
		if err != nil {
			t.Fatal(err)
		}
		if p.Layout.Name != layout {
			t.Errorf("%s: layout %s, want %s", page, p.Layout.Name, layout)
		}
	}
	var cfg struct {
		Templates map[string]string
		Plugins   map[string]map[string]any
		Check     map[string]bool
		Export    map[string]string
	}
	if err := yaml.Unmarshal([]byte(readFile(t, root, ".zenmd.yml")), &cfg); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"specs", "steps", "lini", "bom", "pinout", "measure", "breadboard", "check", "figure"} {
		if _, ok := cfg.Plugins[id]; !ok {
			t.Errorf("plugin %s is not on", id)
		}
	}
	bom := cfg.Plugins["bom"]
	if bom["src"] != "hardware/parts.yml" || bom["images"] != "docs/public/assets/parts" || bom["pages"] != "docs/wiki/parts" {
		t.Errorf("bom %v", bom)
	}
	for p, id := range map[string]string{"docs/plan/specs/**": "spec", "docs/wiki/parts/**": "part", "docs/public/how-to/test-parts/**": "bench-test"} {
		if cfg.Templates[p] != id {
			t.Errorf("templates %s: %q", p, cfg.Templates[p])
		}
	}
	if !cfg.Check["links"] || cfg.Export["lini"] != "browser" {
		t.Errorf("check %v export %v", cfg.Check, cfg.Export)
	}
	// The parts list draws its cards with pictures and pages, and the part page its picture.
	for page, wants := range map[string][]string{
		"docs/wiki/bom.md":                     {"led-red.png", `data-path="docs/wiki/parts/led-red.md"`},
		"docs/wiki/parts/led-red.md":           {"led-red.png", "zl-part-picture"},
		"docs/public/how-to/test-parts/led.md": {"data-breadboard"},
	} {
		p, err := s.Page(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range wants {
			if !strings.Contains(p.HTML, w) {
				t.Errorf("%s: no %q", page, w)
			}
		}
	}
}

func TestMakefile(t *testing.T) {
	src := readFile(t, "electronics", "Makefile")
	for _, target := range []string{"check", "drawings", "renders", "parts", "site", "pdf"} {
		if !regexp.MustCompile(`(?m)^` + target + `:`).MatchString(src) {
			t.Errorf("no target %s", target)
		}
	}
	for _, w := range []string{`renders/%:`, "--background --factory-startup", "--python renders/", "SIZE ?= 1200", "SAMPLES ?= 64", "--samples",
		"in . docs/public; do", "--check --strict", "breadboard draw --pages", "docs/public/assets/breadboards",
		"export site -o exports/html", "export pdf", "/Applications/Blender.app", ".PHONY"} {
		if !strings.Contains(src, w) {
			t.Errorf("Makefile lacks %q", w)
		}
	}
	for _, bad := range []string{"python3", "curl", "wget", "pip ", "brew ", "idf.py", "kicad", "http"} {
		if strings.Contains(src, bad) {
			t.Errorf("Makefile uses %q", bad)
		}
	}
}

func TestAgentInstructions(t *testing.T) {
	root := electronics(t, true, nil)
	claude, agents := readFile(t, root, "CLAUDE.md"), readFile(t, root, "AGENTS.md")
	for _, h := range []string{"## Where things are", "## Rules", "## How-to pages", "## zenmd", "## Blocks", "## Pictures", "## Realistic pictures with Blender"} {
		if !strings.Contains(claude, "\n"+h+"\n") {
			t.Errorf("CLAUDE.md has no %q", h)
		}
	}
	if !strings.Contains(agents, "(CLAUDE.md)") {
		t.Error("AGENTS.md does not send the agent to CLAUDE.md")
	}
	ref, err := os.ReadFile("../../internal/cli/reference.go")
	if err != nil {
		t.Fatal(err)
	}
	cmds := []string{"check", "tree", "plugins guide", "layouts", "templates list", "templates show", "search", "parts", "breadboard check"}
	for _, c := range cmds {
		if !strings.Contains(claude, "zenmd "+c) {
			t.Errorf("CLAUDE.md does not name zenmd %s", c)
		}
	}
	for _, m := range regexp.MustCompile("`zenmd ([a-z]+(?: (?:guide|list|show|check|draw|site|pdf))?)").FindAllStringSubmatch(claude+agents, -1) {
		if !regexp.MustCompile(`\{"?` + "`?" + `zenmd ` + m[1] + `\b|[{]"zenmd ` + m[1] + `\b`).Match(ref) {
			t.Errorf("zenmd %s is not in internal/cli/reference.go", m[1])
		}
	}
	known := map[string]bool{}
	for _, p := range builtins.Plugins().All() {
		for _, b := range p.Blocks {
			known[b] = true
		}
	}
	named := map[string]bool{}
	for _, m := range regexp.MustCompile(":::([a-z][a-z-]*)|```([a-z]+)").FindAllStringSubmatch(claude, -1) {
		named[m[1]+m[2]] = true
	}
	for _, b := range []string{"bom", "pinout", "measure", "breadboard", "steps", "lini", "check", "figure", "spec-board"} {
		if !named[b] {
			t.Errorf("CLAUDE.md does not name the block %s", b)
		}
	}
	for b := range named {
		if !known[b] {
			t.Errorf("CLAUDE.md names %q, which no plugin draws", b)
		}
	}
	low := strings.ToLower(claude)
	for _, w := range []string{"renders/lib/studio.py", "renders/lib/parts.py", "make renders", "docs/public/assets/parts/", "blender 4", "never install", "download", "--background", "--factory-startup", "only", "2 minutes", "bom id", "1:1", "2:1", "millimet", "looked", "never edit", "zenmd check", "where it was bought", "measured", "landing"} {
		if !strings.Contains(low, w) {
			t.Errorf("CLAUDE.md does not say %q", w)
		}
	}
	// Every path is inside the project; no links out, tokens or personal data.
	for _, f := range []string{"CLAUDE.md", "AGENTS.md"} {
		src := readFile(t, root, f)
		for _, bad := range []string{"http://", "https://", "/Users/", "~/", "../", "TOKEN", "@"} {
			if strings.Contains(src, bad) {
				t.Errorf("%s holds %q", f, bad)
			}
		}
	}
	for _, f := range allFiles(t, root) {
		if strings.HasPrefix(f, ".zen/") || strings.HasSuffix(f, ".svg") || strings.HasSuffix(f, ".png") {
			continue
		}
		for _, bad := range []string{"https://", "/Users/", "Ana@"} {
			if strings.Contains(readFile(t, root, f), bad) {
				t.Errorf("%s holds %q", f, bad)
			}
		}
	}
}

func TestElectronicsPageTemplates(t *testing.T) {
	want := map[string][]string{
		"part":         {"layout: part", "## Pins", "## Test it", "## Where it is used", "value:", "package:", "refs:", "qty:", "datasheet:"},
		"bench-test":   {"## Get the parts", ":::check", "## Wire it", ":::breadboard", "## Run the test", "## Check what you see", ":::measure", "## If it fails", "**Next:**"},
		"project-home": {"layout: project", "## The way through", "## Folders", "## Commands", "```lini"},
		"manual":       {"layout: manual", "## What it does", "## Start", "## Use", "## If something is wrong", "## Care and safety", "## Facts", ":::figure"},
	}
	for id, words := range want {
		data, err := fs.ReadFile(pagetemplates.FS, id+".yml")
		if err != nil {
			t.Error(err)
			continue
		}
		for _, w := range words {
			if !strings.Contains(string(data), w) {
				t.Errorf("%s lacks %q", id, w)
			}
		}
		tpl, err := structure.Parse(id, data)
		if err != nil {
			t.Errorf("%s: %v", id, err)
			continue
		}
		var sk struct{ Skeleton string }
		_ = yaml.Unmarshal(data, &sk)
		page := strings.NewReplacer("{{title}}", "T", "{{slug}}", "t").Replace(sk.Skeleton)
		if ps := structure.Check(structure.Analyse([]byte(page)), tpl, nil); len(ps) != 0 {
			t.Errorf("%s: the skeleton does not pass its own check: %+v", id, ps)
		}
		if ps := structure.Check(structure.Analyse([]byte("# T\n\nText.\n")), tpl, nil); len(ps) == 0 {
			t.Errorf("%s: an empty page passes", id)
		}
	}
}
