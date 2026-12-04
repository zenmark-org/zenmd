package openapi

import (
	"errors"
	"io/fs"
	"strings"
	"testing"
)

// parse reads testdata/petstore.yaml (or src) with no other file to read.
func parse(t *testing.T, src string) (*Doc, []string) {
	t.Helper()
	d, w, err := Parse([]byte(src), func(rel string) ([]byte, error) { return nil, fs.ErrNotExist })
	if err != nil {
		t.Fatal(err)
	}
	return d, w
}

func schema(t *testing.T, d *Doc, name string) *Schema {
	t.Helper()
	for _, s := range d.Schemas {
		if s.Name == name {
			return s.Schema
		}
	}
	t.Fatalf("no schema %s", name)
	return nil
}

func prop(t *testing.T, s *Schema, name string) Prop {
	t.Helper()
	for _, p := range s.Props {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("no property %s in %+v", name, s)
	return Prop{}
}

func TestSchemas(t *testing.T) {
	d, w := parse(t, testdata(t, "petstore.yaml"))
	if len(w) != 0 {
		t.Errorf("warnings: %v", w)
	}
	pet := schema(t, d, "Pet")
	if pet.Type != "object" || len(pet.Props) != 6 {
		t.Fatalf("Pet: %+v", pet)
	}
	// property order is the file's
	var names []string
	for _, p := range pet.Props {
		names = append(names, p.Name)
	}
	if strings.Join(names, ",") != "id,name,tag,status,category,photoUrls" {
		t.Errorf("order: %v", names)
	}
	if p := prop(t, pet, "id"); !p.Required || p.Schema.Type != "integer" || p.Schema.Format != "int64" {
		t.Errorf("id: %+v", p)
	}
	if p := prop(t, pet, "tag"); p.Required || !p.Schema.Nullable || p.Schema.Description != "A free-form tag" {
		t.Errorf("tag: %+v", p)
	}
	st := prop(t, pet, "status").Schema
	if len(st.Enum) != 3 || !st.HasDefault {
		t.Errorf("status: %+v", st)
	}
	nm := prop(t, pet, "name").Schema
	if nm.MinLength == nil || *nm.MinLength != 1 || nm.MaxLength == nil || *nm.MaxLength != 40 || nm.Pattern != "^[A-Za-z ]+$" {
		t.Errorf("name constraints: %+v", nm)
	}
	if ph := prop(t, pet, "photoUrls").Schema; ph.Type != "array" || ph.Items == nil || ph.Items.Type != "string" {
		t.Errorf("photoUrls: %+v", ph)
	}
	if c := prop(t, pet, "category").Schema; c.Name != "Category" || len(c.Props) != 2 {
		t.Errorf("category ref: %+v", c)
	}
	// allOf is merged: NewPet has Pet's properties and owner, owner is required
	np := schema(t, d, "NewPet")
	if len(np.Props) != 7 || !prop(t, np, "owner").Required || !prop(t, np, "id").Required {
		t.Errorf("NewPet: %+v", np)
	}
	// oneOf lists each choice
	ow := schema(t, d, "Owner")
	if len(ow.OneOf) != 2 || ow.OneOf[0].Name != "Person" || ow.OneOf[1].Name != "Company" {
		t.Errorf("Owner: %+v", ow)
	}
	// 3.1 type lists: ["string","null"]
	d, _ = parse(t, testdata(t, "petstore.json"))
	it := d.Ops[0].Responses[0].Content[0].Schema.Items
	if it.Type != "string" || !it.Nullable {
		t.Errorf("type list: %+v", it)
	}
	// schemas are in name order
	d, _ = parse(t, testdata(t, "petstore.yaml"))
	for i := 1; i < len(d.Schemas); i++ {
		if d.Schemas[i-1].Name > d.Schemas[i].Name {
			t.Errorf("schemas out of order: %s before %s", d.Schemas[i-1].Name, d.Schemas[i].Name)
		}
	}
}

func TestOperations(t *testing.T) {
	d, _ := parse(t, testdata(t, "petstore.yaml"))
	if d.Title != "Swagger Petstore" || d.APIVersion != "1.0.1" || len(d.Servers) != 2 || len(d.Ops) != 6 {
		t.Fatalf("doc: %+v (%d ops)", d, len(d.Ops))
	}
	var show *Operation
	for _, o := range d.Ops {
		if o.ID == "showPetById" {
			show = o
		}
	}
	// a path-level parameter reaches the operation
	if show == nil || len(show.Params) != 1 || show.Params[0].Name != "petId" || !show.Params[0].Required {
		t.Fatalf("showPetById: %+v", show)
	}
}

func TestRecursive(t *testing.T) {
	d, w := parse(t, testdata(t, "petstore.yaml"))
	if len(w) != 0 {
		t.Errorf("warnings: %v", w)
	}
	n := schema(t, d, "Node")
	items := prop(t, n, "children").Schema.Items
	if items == nil || !items.Recursive || items.Name != "Node" {
		t.Errorf("a schema that refers to itself through an array: %+v", items)
	}
	// a plain cycle and a long chain do not hang or overflow
	var b strings.Builder
	b.WriteString("openapi: 3.0.0\ninfo: {title: C, version: \"1\"}\npaths: {}\ncomponents:\n  schemas:\n    A: { $ref: \"#/components/schemas/B\" }\n    B: { $ref: \"#/components/schemas/A\" }\n    Self: { type: object, properties: { me: { $ref: \"#/components/schemas/Self\" } } }\n")
	for i := 0; i < 200; i++ {
		b.WriteString("    L" + itoa(i) + ": { $ref: \"#/components/schemas/L" + itoa(i+1) + "\" }\n")
	}
	b.WriteString("    L200: { type: string }\n")
	d, _ = parse(t, b.String())
	if s := schema(t, d, "Self"); !prop(t, s, "me").Schema.Recursive {
		t.Error("Self.me is not recursive")
	}
	// Example stops too
	_ = Example(schema(t, d, "Self"))
}

func TestGeneratedExample(t *testing.T) {
	d, _ := parse(t, testdata(t, "petstore.yaml"))
	ex := Example(schema(t, d, "Pet"))
	got := jsonText(ex)
	for _, want := range []string{`"id": 0`, `"name": "string"`, `"status": "available"`, `"photoUrls": [`, `"category": {`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	// property order is the schema's; an enum takes its first value, a format its sample
	if strings.Index(got, `"id"`) > strings.Index(got, `"name"`) {
		t.Errorf("order: %s", got)
	}
	d, _ = parse(t, `openapi: 3.0.0
info: {title: F, version: "1"}
paths: {}
components:
  schemas:
    F:
      type: object
      properties:
        e: { type: string, format: email }
        u: { type: string, format: uuid }
        dt: { type: string, format: date-time }
        d: { type: string, format: date }
        b: { type: boolean }
        n: { type: number }
        en: { type: string, enum: [x, y] }
        ex: { type: string, example: given }
        arr: { type: array, items: { type: integer } }
`)
	got = jsonText(Example(schema(t, d, "F")))
	for _, want := range []string{`"e": "user@example.com"`, `"u": "00000000-0000-0000-0000-000000000000"`, `"dt": "2024-01-01T00:00:00Z"`, `"d": "2024-01-01"`, `"b": true`, `"n": 0`, `"en": "x"`, `"ex": "given"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	// the depth limit: a chain 10 deep stops at 4
	var b strings.Builder
	b.WriteString("openapi: 3.0.0\ninfo: {title: D, version: \"1\"}\npaths: {}\ncomponents:\n  schemas:\n")
	for i := 0; i < 10; i++ {
		b.WriteString("    D" + itoa(i) + ": { type: object, properties: { next: { $ref: \"#/components/schemas/D" + itoa(i+1) + "\" }, v: { type: string } } }\n")
	}
	b.WriteString("    D10: { type: object, properties: { end: { type: string } } }\n")
	d, _ = parse(t, b.String())
	got = jsonText(Example(schema(t, d, "D0")))
	if strings.Contains(got, `"end"`) || strings.Count(got, `"next"`) > 5 || !strings.Contains(got, `"next"`) {
		t.Errorf("depth limit: %s", got)
	}
	// a schema's example wins, and so does a default
	d, _ = parse(t, "openapi: 3.0.0\ninfo: {title: E, version: \"1\"}\npaths: {}\ncomponents:\n  schemas:\n    E: { type: object, example: { a: 1 } }\n")
	if got := jsonText(Example(schema(t, d, "E"))); !strings.Contains(got, `"a": 1`) {
		t.Errorf("schema example: %s", got)
	}
}

func TestRefsInParse(t *testing.T) {
	files := map[string]string{
		"schemas/pet.yaml":   testdata(t, "schemas/pet.yaml"),
		"schemas/owner.yaml": testdata(t, "schemas/owner.yaml"),
	}
	var read []string
	rd := func(rel string) ([]byte, error) {
		read = append(read, rel)
		if s, ok := files[rel]; ok {
			return []byte(s), nil
		}
		return nil, errors.New("not found")
	}
	d, w, err := Parse([]byte(testdata(t, "refs.yaml")), rd)
	if err != nil {
		t.Fatal(err)
	}
	if len(w) != 0 {
		t.Errorf("warnings: %v", w)
	}
	// the nested ref is read relative to the file that holds it
	if strings.Join(read, ",") != "schemas/pet.yaml,schemas/owner.yaml" {
		t.Errorf("read %v", read)
	}
	s := d.Ops[0].Responses[0].Content[0].Schema
	if prop(t, s, "owner").Schema.Props[0].Name != "email" {
		t.Errorf("owner: %+v", s)
	}
}

func TestRemoteRefNotFetchedInParse(t *testing.T) {
	src := "openapi: 3.0.0\ninfo: {title: R, version: \"1\"}\npaths:\n  /a:\n    get:\n      operationId: a\n      responses:\n        \"200\":\n          description: ok\n          content:\n            application/json:\n              schema: { $ref: \"https://example.invalid/s.json#/S\" }\n"
	called := false
	_, w, err := Parse([]byte(src), func(rel string) ([]byte, error) { called = true; return nil, errors.New("no") })
	if err != nil {
		t.Fatal(err)
	}
	if called {
		t.Error("a URL ref went to the reader")
	}
	if len(w) != 1 || !strings.Contains(w[0], "https://example.invalid/s.json#/S") || !strings.Contains(w[0], "not fetched") {
		t.Errorf("warnings: %v", w)
	}
}

func TestYAMLAliasBomb(t *testing.T) {
	var b strings.Builder
	b.WriteString("openapi: 3.0.0\ninfo: {title: Bomb, version: \"1\"}\npaths: {}\nx-a: &a [x, x, x, x, x, x, x, x, x, x]\n")
	prev := "a"
	for i := 0; i < 12; i++ {
		cur := "b" + itoa(i)
		b.WriteString("x-" + cur + ": &" + cur + " [*" + prev + ", *" + prev + ", *" + prev + ", *" + prev + ", *" + prev + ", *" + prev + ", *" + prev + ", *" + prev + ", *" + prev + "]\n")
		prev = cur
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _, err := Parse([]byte(b.String()), nil)
		if err == nil {
			t.Error("the alias bomb was expanded")
		}
	}()
	<-done
}

func TestFileSizeLimit(t *testing.T) {
	big := "openapi: 3.0.0\n# " + strings.Repeat("x", MaxFile)
	if _, _, err := Parse([]byte(big), nil); err == nil || !strings.Contains(err.Error(), "10 MB") {
		t.Errorf("err = %v", err)
	}
}

func TestNotOpenAPI3(t *testing.T) {
	for name, src := range map[string]string{
		"list":    "- a\n",
		"scalar":  "hello\n",
		"swagger": "swagger: \"2.0\"\ninfo: {title: S, version: \"1\"}\n",
		"v4":      "openapi: 4.0.0\n",
		"none":    "info: {title: N}\n",
		"broken":  "openapi: [",
	} {
		_, _, err := Parse([]byte(src), nil)
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	// Swagger 2.0 is the one error that still carries the title
	d, _, err := Parse([]byte("swagger: \"2.0\"\ninfo: {title: S, version: \"1\"}\n"), nil)
	if err != ErrSwagger2 || d == nil || d.Title != "S" {
		t.Errorf("swagger 2: %v %+v", err, d)
	}
}
