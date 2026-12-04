package lini

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strings"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

// Diagnostic is one error or warning of the lini tool, 1-based in the figure's source.
type Diagnostic struct {
	Code, Severity, Message string // "P001", "error" | "warning", "expected '{'"
	Line, Col               int
}

// StaticOptions are the options of a static compile.
type StaticOptions struct{ Theme string } // "" (follow the system), "light", "dark"

// ErrNoTool is what a hook returns when the lini tool is not there.
var ErrNoTool = errors.New("the lini tool was not found")

var (
	staticHook func(ctx context.Context, src string, o StaticOptions) ([]byte, []Diagnostic, error)
	checkHook  func(ctx context.Context, src string) ([]Diagnostic, error)
)

// SetStatic installs the static compiler (the lini add-on does); nil removes it.
func SetStatic(f func(ctx context.Context, src string, o StaticOptions) ([]byte, []Diagnostic, error)) {
	staticHook = f
}

// SetCheck installs the checker (the lini add-on does); nil removes it.
func SetCheck(f func(ctx context.Context, src string) ([]Diagnostic, error)) { checkHook = f }

// The page's output, its colour scheme and the --lini mode, read from the
// render context. INTEGRATION: until plugins.Context has Output (and the site
// builder passes the scheme and the mode), these return "" / "" / "auto", so
// the app and every build keep browser figures. At merge, switch them to
// ctx.Output and wherever the scheme and the export.lini option end up.
var (
	outputOf = func(plugins.Context) string { return "" }
	schemeOf = func(plugins.Context) string { return "" }
	modeOf   = func(plugins.Context) string { return "auto" }
)

const maxSource = 200 * 1024 // bytes of source a figure may have (as lini.js)

// diagLine is a diagnostic as a page warning: "11:18: expected '{' (P001)",
// with the file's name first when the figure comes from a file.
func diagLine(file string, d Diagnostic) string {
	s := fmt.Sprintf("%d:%d: %s", d.Line, d.Col, d.Message)
	if d.Code != "" {
		s += " (" + d.Code + ")"
	}
	if file != "" {
		s = file + ":" + s
	}
	return s
}

func warnDiags(ctx plugins.Context, file string, ds []Diagnostic) {
	if ctx.Warn == nil {
		return
	}
	for _, d := range ds {
		ctx.Warn(diagLine(file, d))
	}
}

var titleRE = regexp.MustCompile(`(?s)<title[^>]*>(.*?)</title>`)

// altOf is the figure's <title>, else "Lini figure".
func altOf(svg []byte) string {
	if m := titleRE.FindSubmatch(svg); m != nil {
		if t := strings.Join(strings.Fields(html.UnescapeString(string(m[1]))), " "); t != "" {
			if r := []rune(t); len(r) > 200 {
				t = string(r[:200])
			}
			return t
		}
	}
	return "Lini figure"
}

// staticImage is the finished figure: an image, never inline SVG (the page
// sanitiser forbids <style>, which every Lini SVG needs).
func staticImage(svg []byte) string {
	return `<div class="zen-lini zen-lini-static" data-drawn><img src="data:image/svg+xml;base64,` +
		base64.StdEncoding.EncodeToString(svg) + `" alt="` + html.EscapeString(altOf(svg)) + `"></div>`
}

// renderTool runs the hooks for one figure. It returns the static html when
// the figure is made static, "" when it stays a browser figure, and an error
// only when the mode is "static" and a figure could not be made.
func renderTool(ctx plugins.Context, file, src string) (string, error) {
	mode := modeOf(ctx)
	out := outputOf(ctx)
	wantStatic := mode != "browser" && (out == "site" || (out == "print" && mode == "static"))
	big := len(src) > maxSource
	if wantStatic && !big && strings.TrimSpace(src) != "" {
		if staticHook == nil {
			if mode == "static" {
				return "", ErrNoTool
			}
		} else {
			theme := schemeOf(ctx)
			if theme != "light" && theme != "dark" {
				theme = ""
			}
			svg, diags, err := staticHook(context.Background(), src, StaticOptions{Theme: theme})
			switch {
			case errors.Is(err, ErrNoTool):
				if mode == "static" {
					return "", ErrNoTool
				}
				return "", nil
			case err != nil:
				if len(diags) > 0 {
					warnDiags(ctx, file, diags)
				} else if ctx.Warn != nil {
					ctx.Warn(err.Error())
				}
				if mode == "static" {
					return "", fmt.Errorf("lini: the figure did not compile: %w", err)
				}
				return "", nil
			}
			warnDiags(ctx, file, diags)
			return staticImage(svg), nil
		}
	}
	if checkHook != nil && !big && strings.TrimSpace(src) != "" {
		diags, err := checkHook(context.Background(), src)
		switch {
		case errors.Is(err, ErrNoTool):
		case err != nil:
			if ctx.Warn != nil {
				ctx.Warn(err.Error())
			}
		default:
			warnDiags(ctx, file, diags)
		}
	}
	return "", nil
}
