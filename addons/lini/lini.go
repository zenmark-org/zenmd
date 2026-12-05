//go:build addon_lini

// Package lini is the Lini figures add-on: with the `lini` command-line tool it
// draws figures as finished SVG when a site is exported, and checks them, for
// Problems and `zenmd check`. Importing it (apps/<app>/addons_lini.go, under
// the addon_lini tag) registers the add-on and installs the hooks of
// builtins/plugins/lini. Without the tag none of this is linked.
//
// The tool is run only by this package, only the binary found by Find, with
// the figure on stdin and fixed arguments, an empty working directory, no
// environment but PATH, a timeout and capped output. Nothing from a page
// reaches its command line or environment.
package lini

import (
	"bytes"
	"container/list"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	plugin "github.com/zenmark-org/zenmd/builtins/plugins/lini"
	"github.com/zenmark-org/zenmd/kit/addons"
)

const (
	defaultTimeout = 10 * time.Second
	maxOutput      = 4 << 20 // bytes of stdout read from the tool
	maxStderr      = 64 << 10
)

// timeout is what one run may take (a variable for the tests).
var timeout = defaultTimeout

func init() {
	addons.Register(addons.Addon{
		ID:      "lini",
		Name:    "Lini figures",
		Summary: "Draws Lini figures as SVG when a site is exported, and checks them, with the lini tool",
		Status:  status,
	})
	plugin.SetStatic(Static)
	plugin.SetCheck(Check)
}

// ---- finding the tool

type found struct {
	version string
	err     error
}

var (
	foundMu sync.Mutex
	foundBy = map[string]found{} // path -> the answer of `lini --version`, once per process
)

func resetFound() {
	foundMu.Lock()
	foundBy = map[string]found{}
	foundMu.Unlock()
	cacheMu.Lock()
	cache, order, cacheSz = map[string]*list.Element{}, list.New(), 0
	cacheMu.Unlock()
}

var versionRE = regexp.MustCompile(`(\d+)\.(\d+)(?:\.(\d+))?`)

const notFound = "lini not found: install it with `cargo install lini`"

// candidates are the places to look, in order: $ZEN_LINI, a helper bundled in
// the app, PATH, then where cargo and Homebrew install tools: an app started
// from the Finder has a short PATH without them.
func candidates() []string {
	var c []string
	if p := os.Getenv("ZEN_LINI"); p != "" {
		c = append(c, p)
	}
	if exe, err := os.Executable(); err == nil { // Contents/MacOS/<app> -> Contents/Helpers/lini
		c = append(c, filepath.Join(filepath.Dir(exe), "..", "Helpers", "lini"))
	}
	if p, err := exec.LookPath("lini"); err == nil {
		c = append(c, p)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		c = append(c, filepath.Join(home, ".cargo", "bin", "lini"), filepath.Join(home, ".local", "bin", "lini"))
	}
	for _, d := range brewDirs {
		c = append(c, filepath.Join(d, "lini"))
	}
	return c
}

// brewDirs are where Homebrew installs tools (a variable for the tests).
var brewDirs = []string{"/opt/homebrew/bin", "/usr/local/bin"}

func version(path string) (string, error) {
	foundMu.Lock()
	if f, ok := foundBy[path]; ok {
		foundMu.Unlock()
		return f.version, f.err
	}
	foundMu.Unlock()
	var v string
	var err error
	if st, e := os.Stat(path); e != nil || st.IsDir() {
		err = errors.New("not a program")
	} else {
		var out []byte
		out, _, err = run(context.Background(), path, "", "--version")
		if err == nil {
			m := versionRE.FindStringSubmatch(string(out))
			switch {
			case m == nil:
				err = errors.New("no version")
			case m[1] != "1":
				err = fmt.Errorf("lini %s.%s is not a 1.x version", m[1], m[2])
			default:
				v = m[0]
			}
		}
	}
	foundMu.Lock()
	foundBy[path] = found{v, err}
	foundMu.Unlock()
	return v, err
}

// Find returns the lini binary and its version. It needs a 1.x version; a
// missing tool or another major version is an error.
func Find() (path, version_ string, err error) {
	var last error
	for _, c := range candidates() {
		v, e := version(c)
		if e == nil {
			return c, v, nil
		}
		last = e
	}
	if last != nil {
		return "", "", fmt.Errorf("%s (%v)", notFound, last)
	}
	return "", "", errors.New(notFound)
}

// status is the add-on's line in Settings and `zenmd version --verbose`: the
// tool that will run, with its version and path, or how to get it.
func status() string {
	path, v, err := Find()
	if err != nil {
		return strings.ReplaceAll(notFound, "`", "")
	}
	return "lini " + v + " at " + path
}

// ---- running it

type capped struct {
	buf bytes.Buffer
	max int
	hit bool
}

func (c *capped) Write(p []byte) (int, error) {
	if c.buf.Len()+len(p) > c.max {
		c.hit = true
		return 0, errors.New("output limit")
	}
	return c.buf.Write(p)
}

// run runs path with the arguments and src on stdin: an empty working
// directory, PATH as the only environment, a timeout, capped output. It
// returns stdout and stderr.
func run(ctx context.Context, path, src string, args ...string) (stdout, stderr []byte, err error) {
	dir, err := os.MkdirTemp("", "zen-lini-")
	if err != nil {
		return nil, nil, transient(err)
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	cmd.Stdin = strings.NewReader(src)
	out, errb := &capped{max: maxOutput}, &capped{max: maxStderr}
	cmd.Stdout, cmd.Stderr = out, errb
	cmd.WaitDelay = time.Second
	err = cmd.Run()
	if out.hit {
		return nil, nil, transient(errors.New("lini: the figure is too large (output over 4 MB)"))
	}
	if ctx.Err() != nil {
		return nil, nil, transient(fmt.Errorf("lini: timed out after %v", timeout))
	}
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) { // the tool did not run to completion
			err = transient(err)
		}
	}
	return out.buf.Bytes(), errb.buf.Bytes(), err
}

// transientError is a failure that says nothing about the figure (a timeout,
// a failed start, the output cap): it is never cached.
type transientError struct{ err error }

func (e transientError) Error() string { return e.err.Error() }
func (e transientError) Unwrap() error { return e.err }

func transient(err error) error { return transientError{err} }

func isTransient(err error) bool {
	var t transientError
	return errors.As(err, &t)
}

// ---- results, cached by the source and the options

type entry struct {
	key   string
	done  chan struct{} // closed when the result is in
	svg   []byte
	diags []plugin.Diagnostic
	err   error
}

// The cache keeps at most maxEntries results and maxBytes of SVG, dropping the
// least recently used first (variables for the tests).
var (
	maxEntries = 256
	maxBytes   = 64 << 20
)

var (
	cacheMu sync.Mutex
	cache   = map[string]*list.Element{} // key -> element of order, whose value is *entry
	order   = list.New()                 // front = most recently used
	cacheSz int
)

func (e *entry) size() int { return len(e.svg) } // the bytes that matter; the entry count bounds the rest

func dropLocked(el *list.Element) {
	e := el.Value.(*entry)
	order.Remove(el)
	delete(cache, e.key)
	cacheSz -= e.size()
}

// cached runs f once per key, for all callers at the same time. f runs under
// no caller's context. Only a result of the tool having run to its end is
// kept, a success or a real compile error; anything else (a timeout, a failed
// start) is dropped so the next render tries again.
func cached(kind, theme, src string, f func(*entry)) *entry {
	k := fmt.Sprintf("%x", sha256.Sum256([]byte(kind+"\x00"+theme+"\x00"+src)))
	cacheMu.Lock()
	if el, ok := cache[k]; ok {
		order.MoveToFront(el)
		e := el.Value.(*entry)
		cacheMu.Unlock()
		<-e.done
		return e
	}
	e := &entry{key: k, done: make(chan struct{})}
	cache[k] = order.PushFront(e)
	cacheMu.Unlock()
	f(e)
	cacheMu.Lock()
	if el, ok := cache[k]; ok && el.Value.(*entry) == e {
		if isTransient(e.err) {
			dropLocked(el)
		} else {
			cacheSz += e.size()
			for order.Len() > 1 && (order.Len() > maxEntries || cacheSz > maxBytes) {
				last := order.Back()
				if last.Value.(*entry) == e {
					break
				}
				dropLocked(last)
			}
		}
	}
	cacheMu.Unlock()
	close(e.done)
	return e
}

func tool() (string, error) {
	p, _, err := Find()
	if err != nil {
		return "", fmt.Errorf("%w: %v", plugin.ErrNoTool, err)
	}
	return p, nil
}

type report struct {
	Diagnostics []struct {
		Code     string `json:"code"`
		Severity string `json:"severity"`
		Message  string `json:"message"`
		Span     struct {
			Line int `json:"line"`
			Col  int `json:"col"`
		} `json:"span"`
	} `json:"diagnostics"`
}

// Check runs `lini - --check --json` and returns the errors and warnings.
func Check(ctx context.Context, src string) ([]plugin.Diagnostic, error) {
	p, err := tool()
	if err != nil {
		return nil, err
	}
	src = strings.ReplaceAll(src, "\r\n", "\n")
	e := cached("check", "", src, func(e *entry) {
		out, _, rerr := run(context.Background(), p, src, "-", "--check", "--json")
		var r report
		if len(bytes.TrimSpace(out)) == 0 || json.Unmarshal(out, &r) != nil {
			if rerr == nil {
				rerr = errors.New("lini: no diagnostics in the output")
			}
			if !isTransient(rerr) && !errors.As(rerr, new(*exec.ExitError)) {
				rerr = transient(rerr)
			}
			e.err = rerr
			return
		}
		for _, d := range r.Diagnostics { // a tool exiting 1 for an error still gave its report
			if d.Severity == "error" || d.Severity == "warning" {
				e.diags = append(e.diags, plugin.Diagnostic{Code: d.Code, Severity: d.Severity, Message: d.Message, Line: d.Span.Line, Col: d.Span.Col})
			}
		}
	})
	return e.diags, e.err
}

// Static runs `lini - --format svg [--theme T]` and returns the SVG with the
// figure's diagnostics. A figure that does not compile gives no SVG, an error
// and, when the check can tell, its diagnostics.
func Static(ctx context.Context, src string, o plugin.StaticOptions) ([]byte, []plugin.Diagnostic, error) {
	p, err := tool()
	if err != nil {
		return nil, nil, err
	}
	src = strings.ReplaceAll(src, "\r\n", "\n")
	args := []string{"-", "--format", "svg"}
	if o.Theme == "light" || o.Theme == "dark" {
		args = append(args, "--theme", o.Theme)
	}
	e := cached("svg", o.Theme, src, func(e *entry) {
		out, errb, rerr := run(context.Background(), p, src, args...)
		if rerr == nil && !bytes.Contains(out, []byte("<svg")) {
			rerr = errors.New("lini printed no SVG")
		}
		if rerr != nil {
			e.err = rerr
			if msg := strings.TrimSpace(string(errb)); msg != "" {
				e.err = fmt.Errorf("%w: %s", rerr, firstLine(msg))
			}
			return
		}
		e.svg = out
	})
	diags, cerr := Check(ctx, src)
	if cerr != nil && e.err == nil {
		diags = nil // the SVG is fine: a failed check is not a failed figure
	}
	if e.err != nil {
		return nil, diags, e.err
	}
	return e.svg, diags, nil
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(s, "\n")
	if len(l) > 200 {
		l = l[:200]
	}
	return l
}
