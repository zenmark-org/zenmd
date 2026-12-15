package lini

import (
	"context"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/engine/plugins"
)

// testCtx is the output, the scheme and the --lini mode a test renders with; renderBlk puts them into the
// context the way the renderer does (Export is nil when there is no output).
var testCtx struct{ output, scheme, mode string }

func setCtx(t *testing.T, output, scheme, mode string) {
	t.Helper()
	testCtx.output, testCtx.scheme, testCtx.mode = output, scheme, mode
	t.Cleanup(func() { testCtx.output, testCtx.scheme, testCtx.mode = "", "", ""; SetStatic(nil); SetCheck(nil) })
}

type calls struct{ static, check int }

func renderBlk(t *testing.T, ctx plugins.Context, b plugins.Block) (string, []string, error) {
	t.Helper()
	var warns []string
	ctx.Warn = func(m string) { warns = append(warns, m) }
	if ctx.Output == "" && testCtx.output != "" {
		ctx.Output = testCtx.output
		ctx.Export = map[string]string{"scheme": testCtx.scheme, "lini": testCtx.mode}
	}
	if b.Name == "" {
		b.Name = "lini"
	}
	out, err := New().(plugins.BlockHook).RenderBlock(ctx, b)
	return out, warns, err
}

const svgDoc = `<svg xmlns="http://www.w3.org/2000/svg"><title>Flow of jobs</title><rect/></svg>`

func TestStaticImage(t *testing.T) {
	setCtx(t, "site", "", "auto")
	var c calls
	var gotSrc string
	SetStatic(func(_ context.Context, src string, _ StaticOptions) ([]byte, []Diagnostic, error) {
		c.static++
		gotSrc = src
		return []byte(svgDoc), nil, nil
	})
	out, warns, err := renderBlk(t, plugins.Context{}, plugins.Block{Body: "|box| \"A\"\n", Fenced: true})
	if err != nil || len(warns) != 0 {
		t.Fatal(err, warns)
	}
	m := regexp.MustCompile(`^<div class="zen-lini zen-lini-static"><img src="data:image/svg\+xml;base64,([A-Za-z0-9+/=]+)" alt="([^"]*)"></div>$`).FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("output %s", out)
	}
	raw, err := base64.StdEncoding.DecodeString(m[1])
	if err != nil || string(raw) != svgDoc {
		t.Errorf("payload %q %v", raw, err)
	}
	if gotSrc != "|box| \"A\"\n" || c.static != 1 {
		t.Errorf("src %q calls %d", gotSrc, c.static)
	}
	if strings.Contains(out, "<pre") || strings.Contains(out, "<svg") {
		t.Errorf("source or inline svg left in %s", out)
	}
}

func TestStaticAlt(t *testing.T) {
	setCtx(t, "site", "", "auto")
	for svg, want := range map[string]string{
		svgDoc: `alt="Flow of jobs"`,
		`<svg xmlns="http://www.w3.org/2000/svg"><rect/></svg>`:                                  `alt="Lini figure"`,
		`<svg xmlns="http://www.w3.org/2000/svg"><title>a &quot;b&quot; &lt;c&gt;</title></svg>`: `alt="a &#34;b&#34; &lt;c&gt;"`,
		`<svg xmlns="http://www.w3.org/2000/svg"><title>  </title></svg>`:                        `alt="Lini figure"`,
	} {
		SetStatic(func(context.Context, string, StaticOptions) ([]byte, []Diagnostic, error) {
			return []byte(svg), nil, nil
		})
		out, _, err := renderBlk(t, plugins.Context{}, plugins.Block{Body: "x"})
		if err != nil || !strings.Contains(out, want) {
			t.Errorf("%s: %s %v (want %s)", svg, out, err, want)
		}
	}
}

func TestStaticTheme(t *testing.T) {
	for scheme, want := range map[string]string{"": "", "light": "light", "dark": "dark", "auto": ""} {
		setCtx(t, "site", scheme, "auto")
		got := "unset"
		SetStatic(func(_ context.Context, _ string, o StaticOptions) ([]byte, []Diagnostic, error) {
			got = o.Theme
			return []byte(svgDoc), nil, nil
		})
		if _, _, err := renderBlk(t, plugins.Context{}, plugins.Block{Body: "x"}); err != nil || got != want {
			t.Errorf("scheme %q: theme %q, want %q (%v)", scheme, got, want, err)
		}
	}
}

func TestAppStaysBrowser(t *testing.T) {
	setCtx(t, "", "", "auto")
	var c calls
	SetStatic(func(context.Context, string, StaticOptions) ([]byte, []Diagnostic, error) {
		c.static++
		return []byte(svgDoc), nil, nil
	})
	out, _, err := renderBlk(t, plugins.Context{}, plugins.Block{Body: "|box| \"A\""})
	if err != nil || c.static != 0 || out != `<div class="zen-lini"><pre>|box| &#34;A&#34;</pre></div>` {
		t.Errorf("%s calls %d %v", out, c.static, err)
	}
}

func TestBrowserMode(t *testing.T) {
	setCtx(t, "site", "", "browser")
	var c calls
	SetStatic(func(context.Context, string, StaticOptions) ([]byte, []Diagnostic, error) {
		c.static++
		return []byte(svgDoc), nil, nil
	})
	out, _, _ := renderBlk(t, plugins.Context{}, plugins.Block{Body: "x"})
	if c.static != 0 || !strings.Contains(out, "<pre>") {
		t.Errorf("%s calls %d", out, c.static)
	}
}

func TestPrintIsBrowserUnlessStatic(t *testing.T) {
	setCtx(t, "print", "", "auto")
	SetStatic(func(context.Context, string, StaticOptions) ([]byte, []Diagnostic, error) {
		return []byte(svgDoc), nil, nil
	})
	if out, _, _ := renderBlk(t, plugins.Context{}, plugins.Block{Body: "x"}); strings.Contains(out, "<img") {
		t.Errorf("auto in print: %s", out)
	}
	testCtx.mode = "static"
	if out, _, _ := renderBlk(t, plugins.Context{}, plugins.Block{Body: "x"}); !strings.Contains(out, "<img") {
		t.Errorf("static in print: %s", out)
	}
}

func TestNoHookNoStatic(t *testing.T) {
	setCtx(t, "site", "", "auto")
	out, warns, err := renderBlk(t, plugins.Context{}, plugins.Block{Body: "x"})
	if err != nil || len(warns) != 0 || out != `<div class="zen-lini"><pre>x</pre></div>` {
		t.Errorf("%s %v %v", out, warns, err)
	}
}

var p001 = Diagnostic{Code: "P001", Severity: "error", Message: "expected '{'", Line: 11, Col: 18}

func TestCheckWarnings(t *testing.T) {
	setCtx(t, "", "", "auto")
	SetCheck(func(context.Context, string) ([]Diagnostic, error) {
		return []Diagnostic{p001, {Code: "W002", Severity: "warning", Message: "unused", Line: 2, Col: 1}}, nil
	})
	out, warns, err := renderBlk(t, plugins.Context{}, plugins.Block{Body: "x"})
	if err != nil || !strings.Contains(out, "<pre>") {
		t.Fatal(out, err)
	}
	if strings.Join(warns, "|") != "11:18: expected '{' (P001)|2:1: unused (W002)" {
		t.Errorf("warnings %q", warns)
	}
}

func TestCheckFileName(t *testing.T) {
	setCtx(t, "", "", "auto")
	SetCheck(func(context.Context, string) ([]Diagnostic, error) { return []Diagnostic{p001}, nil })
	ctx := plugins.Context{ReadFile: func(string) ([]byte, error) { return []byte("a\r\nb\r\n"), nil }}
	_, warns, err := renderBlk(t, ctx, plugins.Block{Attrs: map[string]string{"file": "figures/radio.lini"}})
	if err != nil || strings.Join(warns, "|") != "figures/radio.lini:11:18: expected '{' (P001)" {
		t.Errorf("%q %v", warns, err)
	}
}

func TestCheckErrorIsWarning(t *testing.T) {
	setCtx(t, "", "", "auto")
	SetCheck(func(context.Context, string) ([]Diagnostic, error) { return nil, errors.New("boom") })
	_, warns, err := renderBlk(t, plugins.Context{}, plugins.Block{Body: "x"})
	if err != nil || len(warns) != 1 || !strings.Contains(warns[0], "boom") {
		t.Errorf("%q %v", warns, err)
	}
}

// A check reuses the compile: when the static hook ran, the check hook does not.
func TestCheckReusesStatic(t *testing.T) {
	setCtx(t, "site", "", "auto")
	var c calls
	SetStatic(func(context.Context, string, StaticOptions) ([]byte, []Diagnostic, error) {
		c.static++
		return []byte(svgDoc), []Diagnostic{{Code: "W1", Severity: "warning", Message: "w", Line: 1, Col: 2}}, nil
	})
	SetCheck(func(context.Context, string) ([]Diagnostic, error) { c.check++; return nil, nil })
	_, warns, _ := renderBlk(t, plugins.Context{}, plugins.Block{Body: "x"})
	if c.static != 1 || c.check != 0 || strings.Join(warns, "|") != "1:2: w (W1)" {
		t.Errorf("%+v %q", c, warns)
	}
}

func TestStaticCompileError(t *testing.T) {
	setCtx(t, "site", "", "auto")
	SetStatic(func(context.Context, string, StaticOptions) ([]byte, []Diagnostic, error) {
		return nil, []Diagnostic{p001}, errors.New("lini: compile failed")
	})
	out, warns, err := renderBlk(t, plugins.Context{}, plugins.Block{Body: "bad"})
	if err != nil || !strings.Contains(out, "<pre>bad</pre>") || strings.Contains(out, "<img") {
		t.Fatalf("auto keeps the source: %s %v", out, err)
	}
	if len(warns) != 1 || warns[0] != "11:18: expected '{' (P001)" {
		t.Errorf("warnings %q", warns)
	}
	// --lini static: the render fails, so the export exits 1.
	testCtx.mode = "static"
	if _, _, err := renderBlk(t, plugins.Context{}, plugins.Block{Body: "bad"}); err == nil {
		t.Error("static mode with a compile error must fail")
	}
}

func TestStaticCompileErrorWithoutDiagnostics(t *testing.T) {
	setCtx(t, "site", "", "auto")
	SetStatic(func(context.Context, string, StaticOptions) ([]byte, []Diagnostic, error) {
		return nil, nil, errors.New("exit status 2")
	})
	out, warns, err := renderBlk(t, plugins.Context{}, plugins.Block{Body: "bad"})
	if err != nil || !strings.Contains(out, "<pre>") || len(warns) != 1 || !strings.Contains(warns[0], "exit status 2") {
		t.Errorf("%s %q %v", out, warns, err)
	}
}

func TestStaticRequired(t *testing.T) {
	setCtx(t, "site", "", "static")
	// no add-on: no hook
	_, _, err := renderBlk(t, plugins.Context{}, plugins.Block{Body: "x"})
	if err == nil || !strings.Contains(err.Error(), "the lini tool was not found") {
		t.Errorf("no hook: %v", err)
	}
	// the add-on without the tool
	SetStatic(func(context.Context, string, StaticOptions) ([]byte, []Diagnostic, error) { return nil, nil, ErrNoTool })
	_, _, err = renderBlk(t, plugins.Context{}, plugins.Block{Body: "x"})
	if err == nil || !strings.Contains(err.Error(), "the lini tool was not found") {
		t.Errorf("no tool: %v", err)
	}
	// auto: no tool is not a warning, the figure stays a browser figure
	testCtx.mode = "auto"
	out, warns, err := renderBlk(t, plugins.Context{}, plugins.Block{Body: "x"})
	if err != nil || len(warns) != 0 || !strings.Contains(out, "<pre>") {
		t.Errorf("auto: %s %q %v", out, warns, err)
	}
}

func TestStaticFromFileCRLF(t *testing.T) {
	setCtx(t, "site", "", "auto")
	var got string
	SetStatic(func(_ context.Context, src string, _ StaticOptions) ([]byte, []Diagnostic, error) {
		got = src
		return []byte(svgDoc), nil, nil
	})
	ctx := plugins.Context{ReadFile: func(string) ([]byte, error) { return []byte("a\r\nb\r\n"), nil }}
	if _, _, err := renderBlk(t, ctx, plugins.Block{Attrs: map[string]string{"file": "f.lini"}}); err != nil || got != "a\nb\n" {
		t.Errorf("%q %v", got, err)
	}
}

func TestStaticSkipsHugeSource(t *testing.T) {
	setCtx(t, "site", "", "auto")
	var c calls
	SetStatic(func(context.Context, string, StaticOptions) ([]byte, []Diagnostic, error) {
		c.static++
		return []byte(svgDoc), nil, nil
	})
	out, _, _ := renderBlk(t, plugins.Context{}, plugins.Block{Body: strings.Repeat("a", 200*1024+1)})
	if c.static != 0 || strings.Contains(out, "<img") {
		t.Errorf("calls %d", c.static)
	}
}

// In a portable build the browser cannot draw (a page opened from disk has no Worker or wasm): browser reads as auto.
func TestPortableBrowserIsStatic(t *testing.T) {
	const warn = "lini: browser draws in the reader's browser, which a portable site cannot do; Lini figures are images made by the lini tool"
	for _, tc := range []struct {
		name, portable string
		static         bool
	}{{"portable", "true", true}, {"hosted", "false", false}, {"unset", "", false}} {
		t.Run(tc.name, func(t *testing.T) {
			setCtx(t, "", "", "")
			var c calls
			SetStatic(func(context.Context, string, StaticOptions) ([]byte, []Diagnostic, error) {
				c.static++
				return []byte(svgDoc), nil, nil
			})
			ctx := plugins.Context{Output: "site", Export: map[string]string{"lini": "browser", "portable": tc.portable}}
			out, warns, err := renderBlk(t, ctx, plugins.Block{Body: "|box| \"A\"\n", Fenced: true})
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.Contains(out, "zen-lini-static"); got != tc.static || (c.static == 1) != tc.static {
				t.Errorf("static=%v calls=%d: %s", got, c.static, out)
			}
			if got := len(warns) == 1 && warns[0] == warn; got != tc.static || (!tc.static && len(warns) != 0) {
				t.Errorf("warnings %q", warns)
			}
		})
	}
	// static and auto are unchanged by the flag, and say nothing about it.
	for _, mode := range []string{"static", "auto"} {
		setCtx(t, "", "", "")
		SetStatic(func(context.Context, string, StaticOptions) ([]byte, []Diagnostic, error) {
			return []byte(svgDoc), nil, nil
		})
		ctx := plugins.Context{Output: "site", Export: map[string]string{"lini": mode, "portable": "true"}}
		out, warns, err := renderBlk(t, ctx, plugins.Block{Body: "x"})
		if err != nil || !strings.Contains(out, "zen-lini-static") || len(warns) != 0 {
			t.Errorf("%s: %s %q %v", mode, out, warns, err)
		}
	}
	// No tool: the figure stays source, as today.
	setCtx(t, "", "", "")
	SetStatic(func(context.Context, string, StaticOptions) ([]byte, []Diagnostic, error) { return nil, nil, ErrNoTool })
	ctx := plugins.Context{Output: "site", Export: map[string]string{"lini": "browser", "portable": "true"}}
	out, _, err := renderBlk(t, ctx, plugins.Block{Body: "x"})
	if err != nil || !strings.Contains(out, "<pre>") {
		t.Errorf("no tool: %s %v", out, err)
	}
}
