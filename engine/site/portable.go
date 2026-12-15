package site

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
)

// A module that imports another file of its own folder is carried whole: the
// imported files travel in the page with it and the runtime loads them from
// Blob URLs. Any other import (a bare name, an absolute path, a path out of
// the module, import()) cannot be resolved from a Blob URL. The check is a
// scan, not a parser: it finds `import x from`, `import "x"`, `import {…}`,
// `import(…)` and `export … from`. Words in comments or strings that look like
// imports can only make a file kept that then fails to load, never run code
// that was not in the module.
var (
	staticImportRE  = regexp.MustCompile(`(?m)(^|[;}])[ \t]*(import\s*[\w{*$"']|export\s*(\*|\{[^}]*\})\s*from\b)`)
	dynamicImportRE = regexp.MustCompile(`\bimport\s*\(`)
	// the specifier of a static import or re-export, in the same positions as staticImportRE
	importSpecRE = regexp.MustCompile(`(?m)(?:^|[;}])[ \t]*(?:import\s*(?:(?:[\w$*\s,]|\{[^}]*\})*?\s*from\s*)?|export\s*(?:\*(?:\s+as\s+[\w$]+)?|\{[^}]*\})\s*from\s*)["']([^"'\n]*)["']`)
)

// maxModuleFiles bounds the files one module carries.
const maxModuleFiles = 64

// errImports says that a script has an import a portable page cannot carry.
var errImports = errors.New("uses imports; not supported in portable mode")

// localImports returns the files a script imports, as cleaned paths relative to
// the script's folder ("svgclean.js", "sub/a.js"). ok is false when the script
// has any other kind of import: not a "./" specifier, one that leaves the folder
// or does not end in ".js", one with a query or a backslash, or import().
func localImports(src []byte) (files []string, ok bool) {
	if dynamicImportRE.Match(src) {
		return nil, false
	}
	all := staticImportRE.FindAllIndex(src, -1)
	specs := importSpecRE.FindAllSubmatch(src, -1)
	if len(all) != len(specs) {
		return nil, false
	}
	seen := map[string]bool{}
	for _, m := range specs {
		spec := string(m[1])
		if !strings.HasPrefix(spec, "./") || strings.ContainsAny(spec, "\\?#\x00") {
			return nil, false
		}
		c := path.Clean(spec)
		if c == "." || c == ".." || strings.HasPrefix(c, "../") || !fs.ValidPath(c) || !strings.HasSuffix(c, ".js") {
			return nil, false
		}
		if !seen[c] {
			seen[c] = true
			files = append(files, c)
		}
	}
	return files, true
}

// carryScript reads the script a (and the files it imports, recursively, from
// its own module) with read, and adds them to files, keyed by their path in the
// module. It returns errImports for a script with an import that cannot be
// carried, and the read error for a file that cannot be read.
func carryScript(read func(assetRef) ([]byte, error), a assetRef, files map[string]string) error {
	return carry(read, a, files, true)
}

func carry(read func(assetRef) ([]byte, error), a assetRef, files map[string]string, entry bool) error {
	if _, done := files[a.file]; done {
		return nil
	}
	src, err := read(a)
	if err != nil {
		if entry {
			return err
		}
		return fmt.Errorf("imports %s: %w", a.file, err)
	}
	// Reserve the name first: a file that imports itself, or a cycle, ends here.
	files[a.file] = string(src)
	deps, ok := localImports(src)
	if !ok {
		return errImports
	}
	for _, d := range deps {
		if len(files) >= maxModuleFiles {
			return errors.New("more files than a portable module may carry")
		}
		file := path.Join(path.Dir(a.file), d)
		ref, ok := parseAssetURL("/_" + a.kind + "/" + a.id + "/" + file)
		if !ok {
			return errImports
		}
		if err := carry(read, ref, files, false); err != nil {
			return err
		}
	}
	return nil
}

// The two Lini messages of a portable build are about the whole build, not a page: they are reported once.
const (
	// LiniBrowserWarn is what the lini plugin warns on each figure when export.lini is browser in a portable build.
	LiniBrowserWarn = "lini: browser draws in the reader's browser, which a portable site cannot do; Lini figures are images made by the lini tool"
	liniNoToolWarn  = "Lini figures in a portable site need the lini tool: install it with `cargo install lini`; they are shown as source"
)

// rejectedScript is the warning (page, message) for a module left out because of its imports. Lini's script
// draws with a Worker, which a page from disk cannot run: that is one build warning, not one per page.
func rejectedScript(page string, a assetRef) (string, string) {
	if a.module() == "plugin:lini" {
		return "", liniNoToolWarn
	}
	return page, a.url + ": " + errImports.Error() + "; left out"
}

// pageWarn records a warning a page's render gave; the build-wide ones are recorded once, without the page.
func (s *site) pageWarn(page, msg string) {
	// the renderer wraps a plugin's warning as `plugin "lini": …`
	if strings.HasSuffix(msg, LiniBrowserWarn) {
		page, msg = "", LiniBrowserWarn
	}
	s.warn(page, msg)
}

// moduleFiles groups the script files of a page by module, sorted.
type moduleFiles struct {
	key   string
	files map[string]string // file -> text
}

func sortedModules(m map[string]map[string]string) []moduleFiles {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]moduleFiles, 0, len(keys))
	for _, k := range keys {
		out = append(out, moduleFiles{key: k, files: m[k]})
	}
	return out
}
