package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zenmark-org/zenmd/builtins"
	"github.com/zenmark-org/zenmd/engine/config"
	"github.com/zenmark-org/zenmd/engine/session"
	"github.com/zenmark-org/zenmd/engine/session/sessiontest"
)

const bookConfig = "version: 1\nlayouts:\n  \"**/index.md\": landing\n  \"recipes/**\": recipe\ntemplates:\n  \"recipes/**\": recipe\n  \"techniques/**\": technique\n"

func book(config string) map[string]string {
	return map[string]string{
		".zenmd.yml":             config,
		"index.md":               "# Cookbook\n",
		"recipes/index.md":       "# Recipes\n",
		"recipes/soups/index.md": "# Soups\n",
		"recipes/mains/index.md": "---\ntitle: Main dishes\n---\n",
		"techniques/index.md":    "# Techniques\n",
	}
}

// serveAdd starts a server with the add options; allow is --allow-add.
func serveAdd(t *testing.T, files map[string]string, allow bool) (*client, string) {
	t.Helper()
	dir := sessiontest.Tree(t, files)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "cfg"))
	gp := filepath.Join(t.TempDir(), "config.yml")
	s := session.New(session.Options{GlobalPath: gp, Version: "test"})
	if err := s.Open(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	c := &client{t: t, in: inW, out: bufio.NewReaderSize(outR, 1<<20), done: make(chan error, 1), stop: cancel}
	go func() {
		err := Serve(ctx, s, nil, inR, outW, WithAdd(AddOptions{Allow: allow, PageTemplates: builtins.PageTemplates(), Plugins: builtins.Plugins(), GlobalPath: gp}))
		outW.Close()
		c.done <- err
	}()
	t.Cleanup(func() {
		cancel()
		inW.Close()
		select {
		case <-c.done:
		case <-time.After(5 * time.Second):
			t.Error("Serve did not stop")
		}
	})
	return c, dir
}

func toolList(c *client) map[string]obj {
	m := c.request(1, "tools/list", obj{})
	out := map[string]obj{}
	for _, x := range m["result"].(obj)["tools"].([]any) {
		out[x.(obj)["name"].(string)] = x.(obj)
	}
	return out
}

// tree is every file of dir.
func tree(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	slices.Sort(out)
	return out
}

func readAt(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func photo(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{uint8(x * 7), uint8(y * 5), 90, 255})
		}
	}
	return img
}

func jpg(t *testing.T) string {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, photo(200, 120), nil); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

func pngData(t *testing.T) string {
	var b bytes.Buffer
	if err := png.Encode(&b, photo(200, 120)); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b.Bytes())
}

// hugePNG is only a header that says 10000 × 10000 pixels.
func hugePNG() string {
	ihdr := []byte("IHDR")
	ihdr = binary.BigEndian.AppendUint32(ihdr, 10000)
	ihdr = binary.BigEndian.AppendUint32(ihdr, 10000)
	ihdr = append(ihdr, 8, 2, 0, 0, 0)
	out := append([]byte("\x89PNG\r\n\x1a\n"), 0, 0, 0, 13)
	out = append(out, ihdr...)
	out = binary.BigEndian.AppendUint32(out, crc32.ChecksumIEEE(ihdr))
	return base64.StdEncoding.EncodeToString(out)
}

// hugeWebP is only a header: a VP8X canvas of 10000 × 10000.
func hugeWebP() string {
	chunk := []byte{0, 0, 0, 0, 0x0f, 0x27, 0, 0x0f, 0x27, 0}
	out := []byte("RIFF")
	out = binary.LittleEndian.AppendUint32(out, uint32(4+8+len(chunk)))
	out = append(out, "WEBPVP8X"...)
	out = binary.LittleEndian.AppendUint32(out, uint32(len(chunk)))
	return base64.StdEncoding.EncodeToString(append(out, chunk...))
}

const soupBody = "# Lentil soup\n\nA thick soup.\n\n## Ingredients\n\n:::ingredients\n- 200 g lentils\n:::\n\n## Method\n\n1. Rinse.\n2. Simmer.\n"

func soup(body string, fields obj) obj {
	return obj{"template": "recipe", "category": "recipes/soups", "page": obj{"fields": fields, "body": body}}
}

func TestAddOffByDefault(t *testing.T) {
	c, dir := serveAdd(t, book(bookConfig), false)
	before := tree(t, dir)
	list := toolList(c)
	if list["add_page"] != nil || list["page_templates"] != nil {
		t.Fatal("listed without the flag")
	}
	m := c.request(1, "tools/call", obj{"name": "add_page", "arguments": soup(soupBody, obj{})})
	if errCode(m) != codeBadParams {
		t.Fatalf("called without the flag: %v", m)
	}
	if !slices.Equal(before, tree(t, dir)) {
		t.Fatal("wrote")
	}

	for name, x := range map[string]struct {
		config string
		allow  bool
		on     bool
	}{
		"flag":      {bookConfig, true, true},
		"key":       {bookConfig + "mcp:\n  add: true\n", false, false}, // a folder cannot turn it on: only the flag
		"key false": {bookConfig + "mcp:\n  add: false\n", false, false},
		"not bool":  {bookConfig + "mcp:\n  add: \"yes please\"\n", false, false},
	} {
		c, _ := serveAdd(t, book(x.config), x.allow)
		list := toolList(c)
		if (list["add_page"] != nil) != x.on || (list["page_templates"] != nil) != x.on {
			t.Errorf("%s: listed %v", name, list["add_page"] != nil)
			continue
		}
		if !x.on {
			continue
		}
		a := list["add_page"]["annotations"].(obj)
		if a["readOnlyHint"] != false || a["destructiveHint"] != false || a["idempotentHint"] != false {
			t.Errorf("%s: annotations %v", name, a)
		}
		if list["page_templates"]["annotations"].(obj)["readOnlyHint"] != true {
			t.Errorf("%s: page_templates is read only", name)
		}
	}
}

func TestPageTemplates(t *testing.T) {
	c, _ := serveAdd(t, book(bookConfig), true)
	r := c.call("page_templates", obj{})
	if isErr(r) {
		t.Fatal(text(r))
	}
	all := r["structuredContent"].(obj)["templates"].([]any)
	if len(all) != 2 {
		t.Fatalf("templates: %s", text(r))
	}
	recipe := all[0].(obj)
	if recipe["id"] != "recipe" {
		t.Fatalf("first %v", recipe["id"])
	}
	fields := map[string]obj{}
	for _, f := range recipe["fields"].([]any) {
		fields[f.(obj)["name"].(string)] = f.(obj)
	}
	if fields["servings"]["type"] != "int" || fields["servings"]["required"] != true || fields["cover"] != nil {
		t.Errorf("fields: %v", fields)
	}
	if c := fields["difficulty"]["choices"].([]any); len(c) != 3 {
		t.Errorf("choices: %v", c)
	}
	for _, want := range []string{"Ingredients", "Method", "## Ingredients", ":::ingredients", "recipes/soups", "Main dishes"} {
		if !strings.Contains(text(r), want) {
			t.Errorf("no %q", want)
		}
	}
	if len(recipe["categories"].([]any)) != 2 {
		t.Errorf("categories: %v", recipe["categories"])
	}
}

func TestAddPageSanitised(t *testing.T) {
	c, dir := serveAdd(t, book(bookConfig), true)
	body := soupBody + "\n<script>alert(1)</script>\n<b>bold</b> [link](https://evil.example) ![x](../../secret.png)\n\n```mermaid\ngraph TD\n```\n\n:::hero\nx\n:::\n"
	r := c.call("add_page", soup(body, obj{
		"title": "Lentil soup", "servings": 2, "difficulty": "easy", "made-up": "x",
		"cover": "../../x.png", "cuisine": "A\n---\nlayout: landing", "_folder": "recipes/mains",
		"_pictures": []any{obj{"photo": 0, "box": []any{0, 0, 1, 1}, "role": "cover"}},
		"pictures":  []any{obj{"photo": 0, "box": []any{0, 0, 1, 1}, "role": "cover"}},
	}))
	if isErr(r) {
		t.Fatal(text(r))
	}
	page := readAt(t, dir, "recipes/soups/lentil-soup.md")
	for _, bad := range []string{"<script", "alert(1)", "<b>", "evil.example)", "![x]", "made-up", "cover:", "\nlayout: landing\n---\n#", "_pictures"} {
		if strings.Contains(page, bad) {
			t.Errorf("%q in the page:\n%s", bad, page)
		}
	}
	if !strings.HasPrefix(page, "---\nlayout: recipe\n") || strings.Count(page, "\nlayout:") != 1 || !strings.Contains(page, "servings: 2") {
		t.Errorf("frontmatter:\n%s", page)
	}
	if strings.Contains(page, "\n:::hero") && !strings.Contains(page, "```\n:::hero") {
		t.Errorf("a block the template does not list is not shown as code:\n%s", page)
	}

	// A template with no fields of its own must not take frontmatter from the body.
	for i, start := range []string{"\uFEFF\n", "<!-- a -->", "[a]: b\n"} {
		title := fmt.Sprintf("Knife %d", i)
		r = c.call("add_page", obj{"template": "technique", "category": "techniques", "page": obj{
			"fields": obj{"title": title}, "body": start + "---\nlayout: landing\ndraft: true\n---\n\nHold it.\n"}})
		if isErr(r) {
			t.Fatal(text(r))
		}
		got := readAt(t, dir, fmt.Sprintf("techniques/knife-%d.md", i))
		meta, _, _ := config.SplitFrontmatter([]byte(got))
		if meta["draft"] != nil || meta["layout"] == "landing" {
			t.Errorf("frontmatter from the body:\n%s", got)
		}
	}
	// Text before the title is refused.
	r = c.call("add_page", soup("---\nlayout: landing\n---\n"+soupBody, obj{}))
	if !isErr(r) || !strings.Contains(text(r), "# Title") {
		t.Errorf("text before the title: %s", text(r))
	}
}

func TestAddPageLimits(t *testing.T) {
	c, dir := serveAdd(t, book(bookConfig), true)
	before := tree(t, dir)
	img := func(data, typ string) obj { return obj{"data": data, "type": typ} }
	cover := []any{obj{"image": 0, "role": "cover"}}
	small := jpg(t)
	big := base64.StdEncoding.EncodeToString(append([]byte{0xff, 0xd8, 0xff}, make([]byte, 10<<20)...))
	thirteen := []any{}
	for range 13 {
		thirteen = append(thirteen, obj{"image": 0, "role": "cover"})
	}
	for name, x := range map[string]struct {
		images, pictures []any
		body             string
		want             string
	}{
		"five":      {[]any{img(small, "image/jpeg"), img(small, "image/jpeg"), img(small, "image/jpeg"), img(small, "image/jpeg"), img(small, "image/jpeg")}, cover, soupBody, "4 images"},
		"too big":   {[]any{img(big, "image/jpeg")}, cover, soupBody, "10 MB"},
		"pixels":    {[]any{img(hugePNG(), "image/png")}, cover, soupBody, "40 megapixels"},
		"webp":      {[]any{img(hugeWebP(), "image/webp")}, cover, soupBody, "40 megapixels"},
		"gif":       {[]any{img(small, "image/gif")}, cover, soupBody, "JPEG, PNG or WebP"},
		"mismatch":  {[]any{img(small, "image/png")}, cover, soupBody, "JPEG, PNG or WebP"},
		"base64":    {[]any{img("%%%", "image/png")}, cover, soupBody, "base64"},
		"no image":  {nil, cover, soupBody, "no image"},
		"box":       {[]any{img(small, "image/jpeg")}, []any{obj{"image": 0, "role": "cover", "box": []any{0, 0, 1}}}, soupBody, "box"},
		"thirteen":  {[]any{img(small, "image/jpeg")}, thirteen, soupBody, "12 pictures"},
		"long body": {nil, nil, soupBody + strings.Repeat("a", 48001), "48,000"},
		"no body":   {nil, nil, "# Only a title\n", "no text"},
	} {
		args := soup(x.body, obj{})
		if x.images != nil {
			args["images"] = x.images
		}
		if x.pictures != nil {
			args["pictures"] = x.pictures
		}
		r := c.call("add_page", args)
		if !isErr(r) || !strings.Contains(text(r), x.want) {
			t.Errorf("%s: %v %s", name, isErr(r), text(r))
		}
	}
	if !slices.Equal(before, tree(t, dir)) {
		t.Fatalf("wrote: %v", tree(t, dir))
	}
	// A line over the limit is still refused, and the server reads on.
	c.send(strings.Repeat("x", maxAddLine+1))
	if m := c.recv(); errCode(m) != codeInvalid {
		t.Errorf("long line: %v", m)
	}
	c.request(2, "ping", nil)
}

func TestAddPageSaves(t *testing.T) {
	files := book(bookConfig)
	files["recipes/soups/lentil-soup.md"] = "# Mine\n"
	files["assets/images/recipes/soups/lentil-soup-2.png"] = "mine"
	c, dir := serveAdd(t, files, true)
	args := soup(soupBody, obj{"title": "Lentil soup"})
	args["images"] = []any{obj{"data": jpg(t), "type": "image/jpeg"}, obj{"data": pngData(t), "type": "image/png"}}
	args["pictures"] = []any{
		obj{"image": 0, "box": []any{0.05, 0.08, 0.9, 0.35}, "role": "cover", "alt": "A bowl"},
		obj{"image": 1, "role": "step", "step": 2, "alt": "Simmering"},
	}
	r := c.call("add_page", args)
	if isErr(r) {
		t.Fatal(text(r))
	}
	out := r["structuredContent"].(obj)
	if out["path"] != "recipes/soups/lentil-soup-3.md" {
		t.Fatalf("path: %s", text(r))
	}
	var pics []string
	for _, p := range out["pictures"].([]any) {
		pics = append(pics, p.(string))
	}
	want := []string{"assets/images/recipes/soups/lentil-soup-3.jpeg", "assets/images/recipes/soups/lentil-soup-3-2.jpeg"}
	if !slices.Equal(pics, want) {
		t.Fatalf("pictures %v", pics)
	}
	for _, p := range want {
		if _, err := jpeg.Decode(strings.NewReader(readAt(t, dir, p))); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	page := readAt(t, dir, "recipes/soups/lentil-soup-3.md")
	if strings.Contains(page, "cover:") || !strings.Contains(page, "![Simmering](../../assets/images/recipes/soups/lentil-soup-3-2.jpeg)") {
		t.Errorf("page:\n%s", page)
	}
	if readAt(t, dir, "recipes/soups/lentil-soup.md") != "# Mine\n" || readAt(t, dir, "assets/images/recipes/soups/lentil-soup-2.png") != "mine" {
		t.Error("replaced a file")
	}
	if p, ok := out["problems"].([]any); !ok || len(p) != 0 {
		t.Errorf("problems: %s", text(r))
	}
	if !strings.Contains(text(r), "Servings: not given, set to 4") {
		t.Errorf("notes: %s", text(r))
	}

	// The problems zenmd check finds on the new page are in the answer.
	r = c.call("add_page", soup("# Plain\n\nJust words.\n", obj{}))
	if isErr(r) {
		t.Fatal(text(r))
	}
	if p := r["structuredContent"].(obj)["problems"].([]any); len(p) == 0 {
		t.Errorf("no problems: %s", text(r))
	}
}

func TestAddPageErrors(t *testing.T) {
	outside := t.TempDir()
	c, dir := serveAdd(t, book(bookConfig), true)
	if err := os.Symlink(outside, filepath.Join(dir, "recipes", "linked")); err != nil {
		t.Skip(err)
	}
	os.WriteFile(filepath.Join(outside, "index.md"), []byte("# Out\n"), 0o644)
	before := tree(t, dir)
	for name, x := range map[string]struct {
		template, category string
		want               []string
	}{
		"template":    {"how-to", "recipes/soups", []string{"recipe", "technique"}},
		"no template": {"", "recipes/soups", []string{"recipe", "technique"}},
		"category":    {"recipe", "recipes/cakes", []string{"recipes/soups", "recipes/mains"}},
		"other part":  {"recipe", "techniques", []string{"recipes/soups"}},
		"escape":      {"recipe", "recipes/soups/../../..", []string{"recipes/soups"}},
		"link":        {"recipe", "recipes/linked", []string{"recipes/soups"}},
		"none":        {"recipe", "", []string{"recipes/soups"}},
	} {
		args := soup(soupBody, obj{})
		args["template"], args["category"] = x.template, x.category
		r := c.call("add_page", args)
		if !isErr(r) {
			t.Errorf("%s: %s", name, text(r))
			continue
		}
		for _, w := range x.want {
			if !strings.Contains(text(r), w) {
				t.Errorf("%s: %q does not name %s", name, text(r), w)
			}
		}
	}
	m := c.request(1, "tools/call", obj{"name": "add_page", "arguments": obj{"template": "recipe", "category": "recipes/soups"}})
	if errCode(m) != codeBadParams {
		t.Errorf("no page: %v", m)
	}
	if !slices.Equal(before, tree(t, dir)) || len(tree(t, outside)) != 1 {
		t.Fatal("wrote")
	}
	r := c.call("add_page", soup(soupBody, obj{"servings": "many", "difficulty": "brutal"}))
	if isErr(r) || !strings.Contains(text(r), "set to 4") || !strings.Contains(text(r), "brutal") {
		t.Errorf("unsure fields: %s", text(r))
	}
}
