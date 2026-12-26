package ios

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

// The Xcode project is an old-style property list; this reads it as text.

type plist struct {
	s string
	i int
}

func (p *plist) space() {
	for p.i < len(p.s) {
		switch {
		case strings.ContainsRune(" \t\r\n", rune(p.s[p.i])):
			p.i++
		case strings.HasPrefix(p.s[p.i:], "//"):
			if n := strings.IndexByte(p.s[p.i:], '\n'); n >= 0 {
				p.i += n
			} else {
				p.i = len(p.s)
			}
		case strings.HasPrefix(p.s[p.i:], "/*"):
			if n := strings.Index(p.s[p.i+2:], "*/"); n >= 0 {
				p.i += n + 4
			} else {
				p.i = len(p.s)
			}
		default:
			return
		}
	}
}

func (p *plist) next() byte {
	p.space()
	if p.i >= len(p.s) {
		return 0
	}
	return p.s[p.i]
}

func (p *plist) expect(c byte) {
	if p.next() != c {
		panic(fmt.Sprintf("project: want %q at byte %d", c, p.i))
	}
	p.i++
}

func (p *plist) value() any {
	switch p.next() {
	case '{':
		p.i++
		d := map[string]any{}
		for p.next() != '}' {
			k := p.str()
			p.expect('=')
			d[k] = p.value()
			p.expect(';')
		}
		p.i++
		return d
	case '(':
		p.i++
		a := []any{}
		for p.next() != ')' {
			a = append(a, p.value())
			if p.next() == ',' {
				p.i++
			}
		}
		p.i++
		return a
	}
	return p.str()
}

func (p *plist) str() string {
	var b strings.Builder
	if p.next() == '"' {
		for p.i++; p.i < len(p.s) && p.s[p.i] != '"'; p.i++ {
			if p.s[p.i] == '\\' {
				p.i++
			}
			b.WriteByte(p.s[p.i])
		}
		p.expect('"')
		return b.String()
	}
	start := p.i
	for p.i < len(p.s) && !strings.ContainsRune(" \t\r\n;=,(){}\"", rune(p.s[p.i])) && !strings.HasPrefix(p.s[p.i:], "/*") {
		p.i++
	}
	if start == p.i {
		panic(fmt.Sprintf("project: no value at byte %d", p.i))
	}
	return p.s[start:p.i]
}

type project struct {
	objects map[string]any
	parent  map[string]string // file or group -> group
	root    map[string]any
}

func (pr project) obj(id any) map[string]any {
	s, _ := id.(string)
	o, _ := pr.objects[s].(map[string]any)
	return o
}

func list(v any) []any { a, _ := v.([]any); return a }

func str(v any) string { s, _ := v.(string); return s }

// filePath is a file reference's path from the project's folder.
func (pr project) filePath(id string) string {
	o := pr.obj(id)
	p := str(o["path"])
	if str(o["sourceTree"]) == "<group>" {
		if up, ok := pr.parent[id]; ok {
			return path.Join(pr.filePath(up), p)
		}
	}
	return p
}

// settings are a target's build settings in each of its configurations, over the project's.
func (pr project) settings(target map[string]any) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, owner := range []map[string]any{pr.root, target} {
		for _, id := range list(pr.obj(owner["buildConfigurationList"])["buildConfigurations"]) {
			c := pr.obj(id)
			name := str(c["name"])
			if out[name] == nil {
				out[name] = map[string]any{}
			}
			set, _ := c["buildSettings"].(map[string]any)
			for k, v := range set {
				out[name][k] = v
			}
		}
	}
	return out
}

// links are the paths of what a target's Frameworks phase links.
func (pr project) links(target map[string]any) []string {
	var out []string
	for _, ph := range list(target["buildPhases"]) {
		phase := pr.obj(ph)
		if str(phase["isa"]) != "PBXFrameworksBuildPhase" {
			continue
		}
		for _, f := range list(phase["files"]) {
			if ref := str(pr.obj(f)["fileRef"]); ref != "" {
				out = append(out, pr.filePath(ref))
			}
		}
	}
	return out
}

func readProject(t *testing.T) (pr project) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("Zenmark.xcodeproj", "project.pbxproj"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if r := recover(); r != nil {
			t.Fatal(r)
		}
	}()
	top, _ := (&plist{s: string(data)}).value().(map[string]any)
	pr.objects, _ = top["objects"].(map[string]any)
	pr.root = pr.obj(top["rootObject"])
	if pr.root == nil {
		t.Fatal("no root object in the project")
	}
	pr.parent = map[string]string{}
	for id := range pr.objects {
		for _, child := range list(pr.obj(id)["children"]) {
			pr.parent[str(child)] = id
		}
	}
	return pr
}

// TestTargets: one target for each app, both device families, every orientation on iPad and a launch screen
// (specs/kit/ios, behaviour 12).
func TestTargets(t *testing.T) {
	pr := readProject(t)
	var targets []map[string]any
	for _, id := range list(pr.root["targets"]) {
		if tg := pr.obj(id); str(tg["productType"]) == "com.apple.product-type.application" {
			targets = append(targets, tg)
		}
	}
	used := map[string]string{}
	for _, app := range apps(t) {
		t.Run(app, func(t *testing.T) {
			bundle := "org.zenmark.ios." + app
			var found []map[string]any
			for _, tg := range targets {
				for _, set := range pr.settings(tg) {
					if str(set["PRODUCT_BUNDLE_IDENTIFIER"]) == bundle {
						found = append(found, tg)
						break
					}
				}
			}
			if len(found) != 1 {
				t.Fatalf("%d application targets with bundle id %s, want one of its own", len(found), bundle)
			}
			tg := found[0]
			name := str(tg["name"])
			if other := used[name]; other != "" {
				t.Fatalf("target %s is also %s's", name, other)
			}
			used[name] = app
			var engines []string
			for _, p := range pr.links(tg) {
				if strings.HasSuffix(p, "Engine.xcframework") {
					engines = append(engines, p)
				}
			}
			if want := "build/" + app + "/Engine.xcframework"; !slices.Equal(engines, []string{want}) {
				t.Errorf("links %v, want %s", engines, want)
			}
			sets := pr.settings(tg)
			if len(sets) == 0 {
				t.Fatal("no configurations")
			}
			for conf, set := range sets {
				if got := str(set["PRODUCT_BUNDLE_IDENTIFIER"]); got != bundle {
					t.Errorf("%s: bundle id %q", conf, got)
				}
				if got := str(set["TARGETED_DEVICE_FAMILY"]); got != "1,2" {
					t.Errorf("%s: TARGETED_DEVICE_FAMILY %q", conf, got)
				}
				if str(set["INFOPLIST_KEY_UILaunchScreen_Generation"]) != "YES" {
					t.Errorf("%s: no launch screen generation", conf)
				}
				orientations := strings.Fields(str(set["INFOPLIST_KEY_UISupportedInterfaceOrientations_iPad"]))
				sort.Strings(orientations)
				if want := []string{"UIInterfaceOrientationLandscapeLeft", "UIInterfaceOrientationLandscapeRight",
					"UIInterfaceOrientationPortrait", "UIInterfaceOrientationPortraitUpsideDown"}; !slices.Equal(orientations, want) {
					t.Errorf("%s: iPad orientations %v", conf, orientations)
				}
				for k := range set {
					if strings.Contains(k, "UIRequiresFullScreen") {
						t.Errorf("%s: %s is set", conf, k)
					}
				}
			}
		})
	}
	// Nor in a property list of an app.
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "build" {
			return fs.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".plist") && d.Name() != "project.pbxproj" {
			return nil
		}
		data, err := os.ReadFile(p)
		if strings.Contains(string(data), "UIRequiresFullScreen") {
			t.Errorf("%s sets UIRequiresFullScreen", p)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

var (
	cCommentRE = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*`)
	cPrepRE    = regexp.MustCompile(`(?m)^\s*#[^\n]*$`)
	cFuncRE    = regexp.MustCompile(`([A-Za-z_][\w \t\n\*]*?)\b(ZM\w*)\s*\(([^)]*)\)\s*;`)
)

// cType is a C type written one way: no const or extern, one space between words, stars at the end.
func cType(s string) string {
	stars := strings.Count(s, "*")
	words := slices.DeleteFunc(strings.Fields(strings.ReplaceAll(s, "*", " ")), func(w string) bool { return w == "const" || w == "extern" })
	return strings.Join(words, " ") + strings.Repeat("*", stars)
}

// headerFuncs are the ZM functions a header declares, as "result(type,type)".
func headerFuncs(src string) map[string]string {
	src = cPrepRE.ReplaceAllString(cCommentRE.ReplaceAllString(src, " "), "")
	out := map[string]string{}
	for _, m := range cFuncRE.FindAllStringSubmatch(src, -1) {
		var params []string
		for _, p := range strings.Split(m[3], ",") {
			if p = strings.TrimSpace(p); p == "" || p == "void" {
				continue
			}
			// drop the parameter's name, which follows the last space or star
			if i := strings.LastIndexAny(p, " \t\n*"); i >= 0 {
				p = p[:i+1]
			}
			params = append(params, cType(p))
		}
		out[m[2]] = cType(m[1]) + "(" + strings.Join(params, ",") + ")"
	}
	return out
}

// goC is the C type of a cgo export's parameter or result.
func goC(t *testing.T, e ast.Expr) string {
	t.Helper()
	switch x := e.(type) {
	case *ast.StarExpr:
		return goC(t, x.X) + "*"
	case *ast.SelectorExpr:
		switch name := fmt.Sprint(x.X) + "." + x.Sel.Name; name {
		case "C.char":
			return "char"
		case "C.int":
			return "int"
		case "C.longlong":
			return "long long"
		case "unsafe.Pointer":
			return "void*"
		default:
			t.Fatalf("an export uses %s: add its C type here", name)
		}
	}
	t.Fatalf("an export uses a type this test does not know: %T", e)
	return ""
}

// exports are the functions kit/ios/bridge/capi gives C, written as headerFuncs does.
func exports(t *testing.T) map[string]string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), filepath.Join("..", "..", "kit", "ios", "bridge", "capi", "export.go"), nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Doc == nil || !slices.ContainsFunc(fn.Doc.List, func(c *ast.Comment) bool { return c.Text == "//export "+fn.Name.Name }) {
			continue
		}
		var params []string
		for _, field := range fn.Type.Params.List {
			for range max(1, len(field.Names)) {
				params = append(params, goC(t, field.Type))
			}
		}
		result := "void"
		if r := fn.Type.Results; r != nil {
			result = goC(t, r.List[0].Type)
		}
		out[fn.Name.Name] = result + "(" + strings.Join(params, ",") + ")"
	}
	return out
}

// The functions of the spec's Interfaces section.
var specFuncs = map[string]string{
	"ZMInfo":  "char*()",
	"ZMOpen":  "char*(char*,char*)",
	"ZMCall":  "char*(long long,char*,char*)",
	"ZMServe": "void*(long long,char*,int*,char**,long long*)",
	"ZMClose": "void(long long)",
	"ZMFree":  "void(void*)",
}

func TestExports(t *testing.T) {
	got := exports(t)
	if fmt.Sprint(got) != fmt.Sprint(specFuncs) {
		t.Errorf("capi exports\n %v\nthe spec says\n %v", got, specFuncs)
	}
	// The reader of headers reads the spec's own block.
	const block = `#include <x.h>
/* comment ZMNo(); */
char *ZMInfo(void);                        // the app's BuildInfo
char *ZMOpen(char *dir, char *dataDir);    // {"session"}
char *ZMCall(long long session, char *method, char *json);
void *ZMServe(long long session, char *path, int *status, char **mime, long long *length);
void  ZMClose(long long session);
extern void  ZMFree(void *p);
`
	if h := headerFuncs(block); fmt.Sprint(h) != fmt.Sprint(specFuncs) {
		t.Errorf("headerFuncs: %v", h)
	}
}

// The header the Swift code sees declares exactly what capi exports.
func TestHeader(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "kit", "ios", "Sources", "ZMBridge", "include", "ZMBridge.h"))
	if os.IsNotExist(err) {
		t.Skip("kit/ios/Sources/ZMBridge/include/ZMBridge.h does not exist yet")
	}
	if err != nil {
		t.Fatal(err)
	}
	if got, want := headerFuncs(string(data)), exports(t); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("ZMBridge.h declares\n %v\ncapi exports\n %v", got, want)
	}
}
