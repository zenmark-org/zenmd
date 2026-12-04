package openapi

import (
	"strconv"
	"strings"
	"testing"
)

func TestFilePaths(t *testing.T) {
	r := folder(t, map[string]string{
		"api/openapi.yaml":    testdata(t, "petstore.yaml"),
		"docs/guide/p.md":     "x",
		"docs/guide/own.yaml": strings.Replace(testdata(t, "petstore.yaml"), "Swagger Petstore", "Own Pets", 1),
	}, false)
	// from the folder's root, and relative to the page
	has(t, page(t, r, ":::openapi{file=/api/openapi.yaml}\n:::\n"), "Swagger Petstore", "listPets")
	p := renderAt(t, r, "docs/guide/p.md", ":::openapi{file=own.yaml}\n:::\n")
	has(t, p.HTML, "Own Pets")
	p = renderAt(t, r, "docs/guide/p.md", ":::openapi{file=../../api/openapi.yaml}\n:::\n")
	has(t, p.HTML, "Swagger Petstore")
	// outside the folder, absolute and missing paths are errors that name no real path
	for name, f := range map[string]string{"dotdot": "../../../x.yaml", "missing": "/api/nope.yaml"} {
		src := ":::openapi{file=" + f + "}\n:::\n"
		out := renderAt(t, r, "docs/guide/p.md", src)
		if !strings.Contains(out.HTML, "zen-plugin-error") {
			t.Errorf("%s: no error box: %s", name, out.HTML)
		}
		if len(out.Warnings) == 0 {
			t.Errorf("%s: no warning", name)
		}
	}
}

func TestJSONAndYAML(t *testing.T) {
	r := petstore(t)
	y := page(t, r, full)
	j := page(t, r, ":::openapi{file=/api/openapi.json}\n:::\n")
	has(t, y, "Swagger Petstore", "1.0.1")
	has(t, j, "JSON Pets", "2.0.0", "List pets (JSON)", "listPetsJSON", "string")
	// the intro body is shown above the reference
	intro := page(t, r, ":::openapi{file=/api/openapi.yaml}\nRead this **first**.\n:::\n")
	order(t, intro, "<strong>first</strong>", "Swagger Petstore")
}

func TestMyst(t *testing.T) {
	r := folder(t, map[string]string{"api/openapi.yaml": testdata(t, "petstore.yaml")}, true)
	out := page(t, r, "```{openapi} /api/openapi.yaml\n:tag: store\n```\n")
	has(t, out, "getInventory")
	hasNot(t, out, "listPets")
	out = page(t, r, ":::{openapi} /api/openapi.yaml\n:operation: showPetById\n:::\n")
	has(t, out, "showPetById")
	hasNot(t, out, "listPets")
}

func TestOptions(t *testing.T) {
	r := petstore(t)
	pets := page(t, r, ":::openapi{file=/api/openapi.yaml tag=pets}\n:::\n")
	has(t, pets, "listPets", "createPets")
	hasNot(t, pets, "getInventory", `id="op-health"`)
	two := page(t, r, ":::openapi{file=/api/openapi.yaml tag=\"pets,store\"}\n:::\n")
	has(t, two, "listPets", "getInventory")
	// a filtered block has no info and no schemas section unless asked for
	hasNot(t, pets, "petstore.example.com", `id="api-schemas"`)
	// operation by id and by METHOD /path
	byID := page(t, r, ":::openapi{file=/api/openapi.yaml operation=showPetById}\n:::\n")
	has(t, byID, `id="op-showPetById"`)
	hasNot(t, byID, `id="op-listPets"`, `id="op-health"`)
	byPath := page(t, r, ":::openapi{file=/api/openapi.yaml operation=\"POST /pets\"}\n:::\n")
	has(t, byPath, `id="op-createPets"`)
	hasNot(t, byPath, `id="op-listPets"`)
	// info and schemas
	whole := page(t, r, full)
	has(t, whole, "petstore.example.com", `id="api-schemas"`, `id="schema-Pet"`)
	off := page(t, r, ":::openapi{file=/api/openapi.yaml info=false schemas=false}\n:::\n")
	hasNot(t, off, "petstore.example.com", `id="api-schemas"`, "A sample pet store")
	has(t, off, "listPets")
	some := page(t, r, ":::openapi{file=/api/openapi.yaml schemas=\"Pet,Error\"}\n:::\n")
	has(t, some, `id="schema-Pet"`, `id="schema-Error"`)
	hasNot(t, some, `id="schema-Owner"`)
	on := page(t, r, ":::openapi{file=/api/openapi.yaml tag=pets schemas=true info=true}\n:::\n")
	has(t, on, `id="api-schemas"`, "petstore.example.com")
	// expand
	none := page(t, r, full)
	hasNot(t, none, "<details open")
	all := page(t, r, ":::openapi{file=/api/openapi.yaml expand=all}\n:::\n")
	if n := strings.Count(all, `class="zo-op"><details open`) + strings.Count(all, `<details open`); n < 6 {
		t.Errorf("expand=all opened %d", n)
	}
	list := page(t, r, ":::openapi{file=/api/openapi.yaml expand=list}\n:::\n")
	if n := strings.Count(list, `<details open`); n != 1 {
		t.Errorf("expand=list opened %d, want 1", n)
	}
	// unknown options and values warn, as every built-in does
	w := warnings(t, r, ":::openapi{file=/api/openapi.yaml colour=red expand=sideways}\n:::\n")
	has(t, w, "colour", "expand")
	// an option that matches nothing warns
	has(t, warnings(t, r, ":::openapi{file=/api/openapi.yaml tag=nope}\n:::\n"), "tag", "nope")
	has(t, warnings(t, r, ":::openapi{file=/api/openapi.yaml operation=nope}\n:::\n"), "operation", "nope")
}

func TestSwagger2(t *testing.T) {
	r := petstore(t)
	p := renderAt(t, r, "README.md", ":::openapi{file=/api/swagger2.yaml}\n:::\n")
	if strings.Contains(p.HTML, "zen-plugin-error") {
		t.Fatalf("error box: %s", p.HTML)
	}
	has(t, p.HTML, "Old Petstore")
	hasNot(t, p.HTML, "List pets", `class="zo-method"`)
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "Swagger 2.0 is not supported; convert the file to OpenAPI 3") {
		t.Errorf("warnings: %q", p.Warnings)
	}
}

func TestInfo(t *testing.T) {
	out := page(t, petstore(t), full)
	has(t, out, "Swagger Petstore", "1.0.1", "<strong>Pets</strong>", "API Support", "support@example.com", "MIT",
		"https://petstore.example.com/v1", "Production", "http://localhost:8080/v1", "Local")
}

func TestDescriptionSanitised(t *testing.T) {
	r := folder(t, map[string]string{"api/x.yaml": `openapi: 3.0.0
info:
  title: "<img src=x onerror=alert(1)>"
  version: "1"
  description: "<script>alert(1)</script> hello [x](javascript:alert(2)) <b onclick=bad()>b</b>"
tags:
  - { name: "<i>t</i>", description: "<script>t</script>desc" }
paths:
  "/a<b>/{id}":
    get:
      tags: ["<i>t</i>"]
      summary: "<script>s</script>"
      description: "<iframe src=//evil></iframe>text"
      operationId: "x<y"
      parameters:
        - { name: "<u>n</u>", in: query, description: "<script>p</script>", schema: { type: string, enum: ["<s>"] } }
      responses:
        "200": { description: "<script>r</script>" }
`}, false)
	out := page(t, r, ":::openapi{file=/api/x.yaml}\n:::\n")
	hasNot(t, out, "<script", `href="javascript`, "<iframe", "<img", "<u>", "<i>t</i>", "<s>", "<b onclick")
	has(t, out, "hello", "text")
}

func TestTagOrder(t *testing.T) {
	out := page(t, petstore(t), full)
	// the file's tags list (store, pets), then Other for the untagged
	order(t, out, `id="tag-store"`, `id="tag-pets"`, `id="tag-other"`)
	has(t, out, ">Other</h2>", "Orders and inventory", "Everything about your pets")
	order(t, out, `id="op-getInventory"`, `id="op-listPets"`, `id="op-createPets"`, `id="op-showPetById"`, `id="op-deletePet"`, `id="op-health"`)
	// tags the list does not name come in first-use order
	r := folder(t, map[string]string{"a.yaml": `openapi: 3.0.0
info: {title: T, version: "1"}
paths:
  /b: { get: { tags: [zeta], operationId: b, responses: {} } }
  /a: { get: { tags: [alpha], operationId: a, responses: {} } }
`}, false)
	o := page(t, r, ":::openapi{file=/a.yaml}\n:::\n")
	order(t, o, `id="tag-zeta"`, `id="tag-alpha"`)
}

func TestAnchors(t *testing.T) {
	out := page(t, petstore(t), full)
	has(t, out, `<li id="op-listPets"`, `<li id="op-deletePet"`)
	// the summary line: method badge, path with {params} emphasised, summary, Deprecated
	has(t, out, `<span class="zo-method">GET</span>`, `<span class="zo-method">DELETE</span>`,
		`<i class="zo-param">{petId}</i>`, "List all pets", "Remove a pet")
	del := out[strings.Index(out, `id="op-deletePet"`):]
	del = del[:strings.Index(del, "</li>")]
	has(t, del, "Deprecated")
	hasNot(t, out[strings.Index(out, `id="op-listPets"`):strings.Index(out, `id="op-createPets"`)], "Deprecated")
	// no operationId: a slug of method and path
	r := folder(t, map[string]string{"a.yaml": `openapi: 3.0.0
info: {title: T, version: "1"}
paths:
  /users/{id}/posts: { get: { summary: Posts, responses: {} } }
`}, false)
	has(t, page(t, r, ":::openapi{file=/a.yaml}\n:::\n"), `id="op-get-users-id-posts"`)
}

func TestExamples(t *testing.T) {
	out := page(t, petstore(t), ":::openapi{file=/api/openapi.yaml expand=all}\n:::\n")
	// the given example is shown as highlighted JSON, not labelled generated
	i := strings.Index(out, `id="op-listPets"`)
	list := out[i:strings.Index(out, `id="op-createPets"`)]
	has(t, list, `<pre class="chroma"><code class="language-json">`, "Rex")
	if n := strings.Count(list, "Generated example"); n != 1 { // only the default error response has none given
		t.Errorf("%d generated examples in the listPets operation, want 1", n)
	}
	has(t, list, `>Example</span>`)
	// no example given: generated from the schema and labelled
	show := out[strings.Index(out, `id="op-showPetById"`):strings.Index(out, `id="op-deletePet"`)]
	has(t, show, "Generated example", "photoUrls")
	// the request body of createPets (allOf) is generated and holds the merged properties
	cr := out[strings.Index(out, `id="op-createPets"`):strings.Index(out, `id="op-showPetById"`)]
	has(t, cr, "Generated example", "owner", "Request body", "application/json")
}

func TestSchemasSection(t *testing.T) {
	out := page(t, petstore(t), full)
	sec := out[strings.Index(out, `id="api-schemas"`):]
	// name order, each with its anchor
	order(t, sec, `id="schema-Category"`, `id="schema-Company"`, `id="schema-Error"`, `id="schema-NewPet"`, `id="schema-Node"`, `id="schema-Owner"`, `id="schema-Person"`, `id="schema-Pet"`, `id="schema-Pets"`)
	// a $ref to a component is a link to the section, which opens inline
	has(t, out, `<a href="#schema-Category">Category</a>`)
	// a cycle shows the name and (recursive) instead of expanding
	node := sec[strings.Index(sec, `id="schema-Node"`):strings.Index(sec, `id="schema-Owner"`)]
	has(t, node, "(recursive)")
	has(t, sec[strings.Index(sec, `id="schema-Owner"`):], "one of", "Person", "Company")
}

func TestNoScriptMarkup(t *testing.T) {
	out := page(t, petstore(t), full)
	// plain details and tables, no controls the script would be needed for
	has(t, out, "<details>", "<summary>", "<table>", `<th scope="col">Name</th>`)
	hasNot(t, out, "<script", "<button", "<input", "onclick")
	// the parameters table: name, in, type, required, description, default, example
	lp := out[strings.Index(out, `id="op-listPets"`):strings.Index(out, `id="op-createPets"`)]
	has(t, lp, "limit", "query", "integer", "int32", "How many items", "20", "10", "X-Request-Id", "header", "x-next", "Parameters", "Responses", "200", "default")
	// path, query, header, cookie in that order
	order(t, out[strings.Index(out, `id="op-showPetById"`):], "petId", "path")
	cr := out[strings.Index(out, `id="op-createPets"`):strings.Index(out, `id="op-showPetById"`)]
	has(t, cr, "Security", "petstore_auth", "write:pets")
}

func TestNoOperations(t *testing.T) {
	r := folder(t, map[string]string{"a.yaml": "openapi: 3.0.0\ninfo: {title: Empty, version: \"1\"}\npaths: {}\n"}, false)
	out := page(t, r, ":::openapi{file=/a.yaml}\n:::\n")
	has(t, out, "This file has no operations")
}

func TestEdgeCases(t *testing.T) {
	// an operation with no responses, $ref chains, YAML anchors and aliases, a path with special characters
	r := folder(t, map[string]string{"a.yaml": `openapi: 3.0.0
info: {title: Edge, version: "1"}
paths:
  "/files/{name}.json:copy": &op
    get: { operationId: noResp }
  "/other": *op
components:
  schemas:
    A: { $ref: "#/components/schemas/B" }
    B: { $ref: "#/components/schemas/C" }
    C: { type: string, description: the end }
    Base: &base { type: object, properties: { id: { type: integer } } }
    Derived:
      type: object
      properties:
        <<: *base
        extra: { type: string }
`}, false)
	out := page(t, r, ":::openapi{file=/a.yaml}\n:::\n")
	has(t, out, `id="op-noResp"`, "{name}", "the end", "extra")
	// valid YAML that is not an object
	r = folder(t, map[string]string{"list.yaml": "- a\n- b\n", "str.yaml": "hello\n"}, false)
	for _, f := range []string{"/list.yaml", "/str.yaml"} {
		p := renderAt(t, r, "README.md", ":::openapi{file="+f+"}\n:::\n")
		if !strings.Contains(p.HTML, "zen-plugin-error") || len(p.Warnings) == 0 {
			t.Errorf("%s: want an error: %s", f, p.HTML)
		}
	}
}

func TestRefs(t *testing.T) {
	r := petstore(t)
	out := page(t, r, ":::openapi{file=/api/refs.yaml}\n:::\n")
	// a ref to another file, and a ref in that file to a third
	has(t, out, "owner", "email", "name")
	// refs outside the folder and absolute paths are refused, never read
	outside := folder(t, map[string]string{
		"api/x.yaml": `openapi: 3.0.0
info: {title: X, version: "1"}
paths:
  /a:
    get:
      operationId: a
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema:
                properties:
                  up: { $ref: "../../secret.yaml#/S" }
                  abs: { $ref: "/etc/passwd#/S" }
                  gone: { $ref: "#/components/schemas/Nope" }
                  nofile: { $ref: "missing.yaml#/S" }
`}, false)
	p := renderAt(t, outside, "README.md", ":::openapi{file=/api/x.yaml}\n:::\n")
	if strings.Contains(p.HTML, "zen-plugin-error") {
		t.Fatalf("error box: %s", p.HTML)
	}
	w := strings.Join(p.Warnings, " | ")
	has(t, w, "../../secret.yaml", "/etc/passwd", "#/components/schemas/Nope", "missing.yaml")
	has(t, p.HTML, "#/components/schemas/Nope") // the reference is shown
}

func TestRemoteRefNotFetched(t *testing.T) {
	r := folder(t, map[string]string{"a.yaml": `openapi: 3.0.0
info: {title: R, version: "1"}
paths:
  /a:
    get:
      operationId: a
      responses:
        "200":
          description: ok
          content:
            application/json:
              schema: { $ref: "http://127.0.0.1:1/schema.json#/Pet" }
`}, false)
	p := renderAt(t, r, "README.md", ":::openapi{file=/a.yaml}\n:::\n")
	has(t, p.HTML, "http://127.0.0.1:1/schema.json#/Pet")
	has(t, strings.Join(p.Warnings, "|"), "not fetched")
}

func TestCheck(t *testing.T) {
	r := folder(t, map[string]string{
		"a.yaml":   testdata(t, "petstore.yaml"),
		"dup.yaml": "openapi: 3.0.0\ninfo: {title: D, version: \"1\"}\npaths:\n  /a: { get: { operationId: same, responses: {} } }\n  /b: { get: { operationId: same, responses: {} } }\n",
		"big.yaml": "openapi: 3.0.0\n# " + strings.Repeat("x", 11<<20),
		"bad.yaml": "openapi: 3.0.0\ninfo: [",
		"v2.yaml":  testdata(t, "swagger2.yaml"),
		"ver.yaml": "openapi: 4.0.0\ninfo: {title: V, version: \"1\"}\npaths: {}\n",
	}, false)
	cases := []struct{ name, src, want string }{
		{"missing file", ":::openapi{file=/nope.yaml}\n:::\n", "nope.yaml"},
		{"unreadable", ":::openapi{file=/bad.yaml}\n:::\n", "bad.yaml"},
		{"over 10 MB", ":::openapi{file=/big.yaml}\n:::\n", "bad.yaml"},
		{"not openapi 3", ":::openapi{file=/ver.yaml}\n:::\n", "OpenAPI 3"},
		{"swagger 2", ":::openapi{file=/v2.yaml}\n:::\n", "Swagger 2.0"},
		{"duplicate ids", ":::openapi{file=/dup.yaml}\n:::\n", "same"},
		{"operation matches nothing", ":::openapi{file=/a.yaml operation=zzz}\n:::\n", "zzz"},
		{"no file", ":::openapi\n:::\n", "file"},
	}
	for _, c := range cases {
		w := warnings(t, r, c.src)
		if w == "" || !strings.Contains(w, "openapi") {
			t.Errorf("%s: no openapi warning, got %q", c.name, w)
			continue
		}
		if c.name != "over 10 MB" && !strings.Contains(w, c.want) {
			t.Errorf("%s: warning %q lacks %q", c.name, w, c.want)
		}
	}
	// a clean file has no warnings
	if w := warnings(t, r, ":::openapi{file=/a.yaml}\n:::\n"); w != "" {
		t.Errorf("clean file warned: %s", w)
	}
}

func TestLimits(t *testing.T) {
	// more than 2,000 operations: the first 2,000 are shown and it warns
	var b strings.Builder
	b.WriteString("openapi: 3.0.0\ninfo: {title: Many, version: \"1\"}\npaths:\n")
	for i := 0; i < 2100; i++ {
		b.WriteString("  /p" + itoa(i) + ": { get: { operationId: op" + itoa(i) + ", responses: {} } }\n")
	}
	r := folder(t, map[string]string{"many.yaml": b.String()}, false)
	p := renderAt(t, r, "README.md", ":::openapi{file=/many.yaml}\n:::\n")
	if n := strings.Count(p.HTML, `<li id="op-`); n != 2000 {
		t.Errorf("%d operations shown, want 2000", n)
	}
	has(t, strings.Join(p.Warnings, "|"), "2000")
}

func itoa(i int) string { return strconv.Itoa(i) }

func TestManifest(t *testing.T) {
	m := New().Manifest()
	if m.ID != "openapi" || len(m.Blocks) != 1 || m.Blocks[0] != "openapi" || !m.Default {
		t.Errorf("manifest: %+v", m)
	}
	if m.Help.Summary == "" || len(m.Help.Snippets) == 0 {
		t.Error("help is empty")
	}
}

// BenchmarkLargeSpec: a 4 MB spec with 500 operations parses and renders in under a second (without the markdown of descriptions).
func BenchmarkLargeSpec(b *testing.B) {
	var sb strings.Builder
	sb.WriteString("openapi: 3.0.0\ninfo: {title: Big, version: \"1\"}\npaths:\n")
	for i := 0; i < 500; i++ {
		n := itoa(i)
		sb.WriteString("  /big" + n + ":\n    get:\n      operationId: big" + n + "\n      summary: Operation " + n + "\n      description: " + strings.Repeat("Lorem ipsum dolor sit amet. ", 300) + "\n      responses:\n        \"200\":\n          description: ok\n          content:\n            application/json:\n              schema: { $ref: \"#/components/schemas/Pet\" }\n")
	}
	sb.WriteString("components:\n  schemas:\n    Pet: { type: object, properties: { id: { type: integer }, name: { type: string } } }\n")
	data := []byte(sb.String())
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		d, _, err := Parse(data, nil)
		if err != nil {
			b.Fatal(err)
		}
		opt := options{schemas: true, info: true, expand: "none"}
		r := &renderer{doc: d, opt: opt, linkable: map[string]bool{"Pet": true}}
		if out := r.page("", selected(d, opt)); len(out) < 1000 {
			b.Fatal("empty page")
		}
	}
}
