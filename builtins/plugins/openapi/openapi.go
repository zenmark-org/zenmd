// Package openapi renders an API reference from an OpenAPI 3 file of the
// folder, the way Swagger UI does: operations grouped by tag with their
// parameters, request bodies, responses, schemas and examples.
//
//	:::openapi{file=/api/openapi.yaml}
//	:::
//
// The block is rendered in Go as plain HTML (details, tables, code), so it
// reads in a feed, in print and with scripts off. openapi.js adds a filter,
// Expand all and Collapse all, Copy buttons and opening the operation named
// by the URL's fragment. It never sends a request: there is no "Try it out".
//
// The file, and the files its $refs name, are read through Context.ReadFile,
// so they stay inside the open folder. A $ref to a URL is never fetched.
// Everything a problem could be is a page warning, which is what zenmd check
// and the Problems console report.
package openapi

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

//go:embed assets/openapi.css assets/openapi.js
var assets embed.FS

type plugin struct{}

// New returns the openapi plugin.
func New() plugins.Plugin { return plugin{} }

func (plugin) Manifest() plugins.Manifest {
	return plugins.Manifest{
		ID:          "openapi",
		Version:     "0.1.0",
		APIVersion:  plugins.APIVersion,
		Category:    "code",
		Description: "An API reference from an OpenAPI 3 file of the folder",
		Default:     true,
		Blocks:      []string{"openapi"},
		Allow: []plugins.AllowRule{
			{Element: "details", Attrs: []string{"open"}},
			{Element: "summary"},
		},
		Help: plugins.Help{
			Summary: "Shows every endpoint of an OpenAPI 3.0 or 3.1 file (JSON or YAML) of the folder, grouped by tag, with its parameters, request body, responses, schemas and examples, as Swagger UI does. file= is relative to the page or, with a leading /, from the folder's root. The body is an intro shown above the reference. tag= and operation= show part of the API, schemas=, info= and expand= (none, all or list) choose what else shows. The page never calls the API: there is no Try it out. $refs to other files of the folder are followed; a $ref to a URL is never fetched. Swagger 2.0 files are not supported.",
			Snippets: []plugins.Snippet{
				{Title: "The whole API", Markdown: ":::openapi{file=/api/openapi.yaml}\n:::\n"},
				{Title: "One tag, open at first", Markdown: ":::openapi{file=/api/openapi.yaml tag=pets expand=all}\nThe pet endpoints.\n:::\n"},
				{Title: "One operation, MyST form", Markdown: "```{openapi} /api/openapi.yaml\n:operation: listPets\n```\n"},
			},
		},
	}
}

func (plugin) Assets() fs.FS {
	sub, err := fs.Sub(assets, "assets")
	if err != nil {
		panic(err)
	}
	return sub
}

func (plugin) Entry() plugins.Assets {
	return plugins.Assets{CSS: []string{"openapi.css"}, JS: []string{"openapi.js"}}
}

var known = map[string]bool{"file": true, "arg": true, "tag": true, "operation": true, "schemas": true, "expand": true, "info": true}

func (plugin) RenderBlock(ctx plugins.Context, b plugins.Block) (string, error) {
	if b.Name != "openapi" {
		return "", fmt.Errorf("openapi does not own %q", b.Name)
	}
	warn := func(format string, a ...any) {
		if ctx.Warn != nil {
			ctx.Warn(fmt.Sprintf(format, a...))
		}
	}
	keys := make([]string, 0, len(b.Attrs))
	for k := range b.Attrs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !known[k] {
			warn("option :%s: is not supported and was ignored", k)
		}
	}

	file, intro, ok := plugins.FileRef(b)
	if !ok {
		return "", errors.New("needs a file, such as :::openapi{file=/api/openapi.yaml}")
	}
	if ctx.ReadFile == nil {
		return "", errors.New("needs an open folder to read the file from")
	}
	data, err := ctx.ReadFile(file)
	if err != nil {
		return "", err
	}

	read := func(rel string) ([]byte, error) {
		main, err := plugins.ResolvePath(ctx.Path, file)
		if err != nil {
			return nil, errors.New("the file is outside the folder")
		}
		full, err := plugins.ResolvePath(main, rel)
		if err != nil {
			if errors.Is(err, plugins.ErrOutside) {
				return nil, errors.New("it is outside the folder")
			}
			return nil, errors.New("the path is not valid")
		}
		return ctx.ReadFile("/" + full)
	}
	doc, warnings, err := Parse(data, read)
	if errors.Is(err, ErrSwagger2) {
		warn("%s", err)
		return titleOnly(doc), nil
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w", file, err)
	}
	for _, w := range warnings {
		warn("%s", w)
	}

	opt := options{schemas: true, info: true, expand: "none"}
	if v := strings.TrimSpace(b.Attrs["tag"]); v != "" {
		opt.tags = map[string]bool{}
		for _, t := range strings.Split(v, ",") {
			if t = strings.TrimSpace(t); t != "" {
				opt.tags[t] = true
			}
		}
	}
	opt.op = strings.TrimSpace(b.Attrs["operation"])
	if !opt.whole() { // part of the API: no info and no schemas unless asked for
		opt.info, opt.schemas = false, false
	}
	if v, set := b.Attrs["info"]; set {
		opt.info = boolOption(v, "info", warn, opt.info)
	}
	if v, set := b.Attrs["schemas"]; set {
		switch t := strings.TrimSpace(v); strings.ToLower(t) {
		case "", "true", "yes", "on":
			opt.schemas = true
		case "false", "no", "off":
			opt.schemas = false
		default:
			opt.schemas, opt.names = true, map[string]bool{}
			have := map[string]bool{}
			for _, s := range doc.Schemas {
				have[s.Name] = true
			}
			for _, n := range strings.Split(t, ",") {
				if n = strings.TrimSpace(n); n != "" {
					opt.names[n] = true
					if !have[n] {
						warn("option :schemas: %q is not a schema of the file", n)
					}
				}
			}
		}
	}
	switch v := strings.ToLower(strings.TrimSpace(b.Attrs["expand"])); v {
	case "", "none", "all", "list":
		if v != "" {
			opt.expand = v
		}
	default:
		warn("option :expand: has a value that is not supported (none, all or list) and was ignored")
	}

	ops := selected(doc, opt)
	if len(ops) == 0 && len(doc.Ops) > 0 {
		if v := b.Attrs["operation"]; v != "" {
			warn("option :operation: %q matches no operation", v)
		}
		if v := b.Attrs["tag"]; v != "" {
			warn("option :tag: %q matches no operation", v)
		}
	}

	r := &renderer{ctx: ctx, doc: doc, opt: opt, linkable: map[string]bool{}}
	if opt.schemas {
		for _, s := range doc.Schemas {
			if opt.names == nil || opt.names[s.Name] {
				r.linkable[s.Name] = true
			}
		}
	}
	return r.page(r.md(intro), ops), nil
}

func boolOption(v, name string, warn func(string, ...any), def bool) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "true", "yes", "on":
		return true
	case "false", "no", "off":
		return false
	}
	warn("option :%s: has a value that is not supported (true or false) and was ignored", name)
	return def
}
