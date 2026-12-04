package openapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Limits: a file over MaxFile is refused before it is decoded, at most maxOps
// operations are kept, and references and nesting stop at fixed depths.
const (
	// MaxFile is the largest OpenAPI file (or referenced file) that is read.
	MaxFile      = 10 << 20
	maxOps       = 2000
	maxDepth     = 40      // nesting of one schema, and a chain of $refs
	maxFiles     = 100     // files one document may reference
	maxNodes     = 1000000 // schema and example nodes one document may build
	exampleDepth = 4       // levels of a generated example
)

// ErrSwagger2 is returned by Parse, with the file's title in the Doc, for a Swagger 2.0 file.
var ErrSwagger2 = errors.New("Swagger 2.0 is not supported; convert the file to OpenAPI 3")

// Doc is what the block shows of an OpenAPI 3 file.
type Doc struct {
	Version     string // the openapi: field
	Title       string
	APIVersion  string // info.version
	Description string
	Contact     Contact
	License     License
	Servers     []Server
	Tags        []Tag // the file's tags list, in its order
	Ops         []*Operation
	Schemas     []NamedSchema // components.schemas, in name order
}

// Contact is info.contact.
type Contact struct{ Name, URL, Email string }

// License is info.license.
type License struct{ Name, URL string }

// Server is one entry of servers.
type Server struct{ URL, Description string }

// Tag is one entry of the tags list.
type Tag struct{ Name, Description string }

// NamedSchema is a component schema.
type NamedSchema struct {
	Name   string
	Schema *Schema
}

// Operation is one method of one path.
type Operation struct {
	Method      string // GET, POST ...
	Path        string
	ID          string // operationId
	Anchor      string // op-<id>
	Summary     string
	Description string
	Tags        []string
	Deprecated  bool
	Params      []Param
	Body        *Body
	Responses   []Response
	Security    []SecReq
}

// SecReq is one security scheme an operation needs, with its scopes.
type SecReq struct {
	Name   string
	Scopes []string
}

// Param is a parameter or a response header.
type Param struct {
	Name, In, Description string
	Required, Deprecated  bool
	Schema                *Schema
	Example               any
	HasExample            bool
}

// Body is a request body.
type Body struct {
	Description string
	Required    bool
	Content     []Media
}

// Media is one media type of a body or a response.
type Media struct {
	Type       string
	Schema     *Schema
	Example    any
	HasExample bool
	Examples   []NamedExample
}

// NamedExample is one entry of an examples map.
type NamedExample struct {
	Name, Summary string
	Value         any
}

// Response is one status code of an operation.
type Response struct {
	Status      string
	Description string
	Headers     []Param
	Content     []Media
}

// Schema is a schema with its references resolved. Name is set when it came
// from a $ref (Component when that is a components.schemas entry of the file
// itself); a cycle gives a Recursive stub that only has the name.
type Schema struct {
	Name       string
	Component  bool
	Recursive  bool
	Unresolved string // a $ref that led nowhere, as written

	Type, Format, Description string
	Nullable                  bool
	Enum                      []any
	Default                   any
	HasDefault                bool
	Example                   any
	HasExample                bool

	Items    *Schema
	Props    []Prop
	AddProps *Schema // additionalProperties as a schema
	AddAny   bool    // additionalProperties: true
	Choice   string  // "one of" or "any of"
	OneOf    []*Schema

	Minimum, Maximum     *float64
	MinLength, MaxLength *int
	MinItems, MaxItems   *int
	Pattern              string
}

// Prop is a property of an object schema.
type Prop struct {
	Name     string
	Schema   *Schema
	Required bool
}

// Obj is an ordered JSON object, as examples keep the order of the file.
type Obj struct {
	Keys []string
	Vals map[string]any
}

func (o *Obj) set(k string, v any) {
	if _, ok := o.Vals[k]; !ok {
		o.Keys = append(o.Keys, k)
	}
	o.Vals[k] = v
}

func newObj() *Obj { return &Obj{Vals: map[string]any{}} }

// raw is a number kept as written.
type raw string

// ---- decoding ----

// decode reads YAML or JSON into a node tree. The tree keeps the order of
// keys. A file with aliases is also decoded the usual way once, which is where
// yaml.v3 refuses an alias bomb.
func decode(data []byte) (n *yaml.Node, err error) {
	if len(data) > MaxFile {
		return nil, errors.New("the file is larger than 10 MB")
	}
	defer func() {
		if r := recover(); r != nil {
			n, err = nil, errors.New("the file cannot be read as YAML or JSON")
		}
	}()
	var doc yaml.Node
	if err := yaml.Unmarshal(bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF")), &doc); err != nil {
		return nil, errors.New("the file cannot be read as YAML or JSON")
	}
	if bytes.IndexByte(data, '*') >= 0 {
		var v any
		if err := yaml.Unmarshal(data, &v); err != nil {
			return nil, errors.New("the file cannot be read: " + firstLine(err.Error()))
		}
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil, errors.New("the file is empty")
	}
	root := deref(doc.Content[0])
	if root.Kind != yaml.MappingNode {
		return nil, errors.New("the file is not an OpenAPI document (it is not a mapping)")
	}
	return root, nil
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(s, "\n")
	return strings.TrimPrefix(s, "yaml: ")
}

// deref follows aliases.
func deref(n *yaml.Node) *yaml.Node {
	for i := 0; n != nil && n.Kind == yaml.AliasNode && n.Alias != nil && i < 20; i++ {
		n = n.Alias
	}
	return n
}

type pair struct {
	key string
	val *yaml.Node
}

// pairs lists a mapping's entries in file order, merge keys (<<) expanded in
// place and a key written out winning over a merged one.
func pairs(n *yaml.Node) []pair {
	n = deref(n)
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	explicit := map[string]bool{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if k := n.Content[i]; !(k.Kind == yaml.ScalarNode && k.Tag == "!!merge") {
			explicit[k.Value] = true
		}
	}
	var out []pair
	seen := map[string]bool{}
	var add func(n *yaml.Node, depth int)
	add = func(n *yaml.Node, depth int) {
		n = deref(n)
		if n == nil || n.Kind != yaml.MappingNode || depth > 8 {
			return
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Kind == yaml.ScalarNode && k.Tag == "!!merge" {
				if m := deref(v); m != nil && m.Kind == yaml.SequenceNode {
					for _, x := range m.Content {
						add(x, depth+1)
					}
				} else {
					add(v, depth+1)
				}
				continue
			}
			if depth > 0 && explicit[k.Value] || seen[k.Value] {
				continue
			}
			seen[k.Value] = true
			out = append(out, pair{k.Value, v})
		}
	}
	add(n, 0)
	return out
}

// get is the value of key in a mapping, nil when there is none.
func get(n *yaml.Node, key string) *yaml.Node {
	for _, p := range pairs(n) {
		if p.key == key {
			return deref(p.val)
		}
	}
	return nil
}

func text(n *yaml.Node) string {
	n = deref(n)
	if n == nil || n.Kind != yaml.ScalarNode || n.Tag == "!!null" {
		return ""
	}
	return n.Value
}

func getText(n *yaml.Node, key string) string { return text(get(n, key)) }

func getBool(n *yaml.Node, key string) bool {
	v := get(n, key)
	return v != nil && v.Kind == yaml.ScalarNode && v.Value == "true"
}

func getFloat(n *yaml.Node, key string) *float64 {
	v := get(n, key)
	if v == nil || v.Kind != yaml.ScalarNode {
		return nil
	}
	f, err := strconv.ParseFloat(v.Value, 64)
	if err != nil {
		return nil
	}
	return &f
}

func getInt(n *yaml.Node, key string) *int {
	f := getFloat(n, key)
	if f == nil || *f != float64(int(*f)) {
		return nil
	}
	i := int(*f)
	return &i
}

func seq(n *yaml.Node) []*yaml.Node {
	n = deref(n)
	if n == nil || n.Kind != yaml.SequenceNode {
		return nil
	}
	out := make([]*yaml.Node, len(n.Content))
	for i, c := range n.Content {
		out[i] = deref(c)
	}
	return out
}

// ---- the parser ----

type parser struct {
	read     func(rel string) ([]byte, error)
	files    map[string]*yaml.Node // path relative to the main file's folder ("" is the main file)
	failed   map[string]bool
	cache    map[string]*Schema
	building map[string]bool
	warned   map[string]bool
	warnings []string
	nodes    int
	root     *yaml.Node
}

func (p *parser) warn(format string, a ...any) {
	m := fmt.Sprintf(format, a...)
	if !p.warned[m] {
		p.warned[m] = true
		p.warnings = append(p.warnings, m)
	}
}

// Parse reads an OpenAPI 3 document (JSON or YAML). read gives the other files
// a $ref names, by a path relative to the document's folder; it may be nil. It
// returns the warnings of what could not be resolved. A Swagger 2.0 file gives
// ErrSwagger2 and a Doc with its title only.
func Parse(data []byte, read func(rel string) ([]byte, error)) (*Doc, []string, error) {
	root, err := decode(data)
	if err != nil {
		return nil, nil, err
	}
	d := &Doc{}
	info := get(root, "info")
	d.Title = getText(info, "title")
	if sw := getText(root, "swagger"); sw != "" {
		return &Doc{Title: d.Title}, nil, ErrSwagger2
	}
	v := getText(root, "openapi")
	if !strings.HasPrefix(v, "3.") {
		if v == "" {
			return nil, nil, errors.New("this is not an OpenAPI 3 file (there is no openapi: field)")
		}
		return nil, nil, fmt.Errorf("this is not an OpenAPI 3 file (openapi: %s)", v)
	}
	p := &parser{read: read, files: map[string]*yaml.Node{"": root}, failed: map[string]bool{}, cache: map[string]*Schema{},
		building: map[string]bool{}, warned: map[string]bool{}, root: root}
	d.Version = v
	d.APIVersion = getText(info, "version")
	d.Description = getText(info, "description")
	c := get(info, "contact")
	d.Contact = Contact{getText(c, "name"), getText(c, "url"), getText(c, "email")}
	l := get(info, "license")
	d.License = License{getText(l, "name"), getText(l, "url")}
	for _, s := range seq(get(root, "servers")) {
		if u := getText(s, "url"); u != "" {
			d.Servers = append(d.Servers, Server{u, getText(s, "description")})
		}
	}
	for _, t := range seq(get(root, "tags")) {
		if n := getText(t, "name"); n != "" {
			d.Tags = append(d.Tags, Tag{n, getText(t, "description")})
		}
	}
	p.operations(d)
	p.components(d)
	return d, p.warnings, nil
}

var methods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

func (p *parser) operations(d *Doc) {
	global := p.security(get(p.root, "security"))
	used := map[string]bool{}
	ids := map[string]bool{}
	for _, pp := range pairs(get(p.root, "paths")) {
		pathItem, file := p.item(pp.val, "")
		if pathItem == nil {
			continue
		}
		shared := p.params(get(pathItem, "parameters"), file)
		for _, m := range methods {
			on := get(pathItem, m)
			if on == nil {
				continue
			}
			if len(d.Ops) >= maxOps {
				p.warn("the file has more than %d operations; only the first %d are shown", maxOps, maxOps)
				return
			}
			o := &Operation{Method: strings.ToUpper(m), Path: pp.key, ID: getText(on, "operationId"),
				Summary: getText(on, "summary"), Description: getText(on, "description"), Deprecated: getBool(on, "deprecated")}
			for _, t := range seq(get(on, "tags")) {
				if s := text(t); s != "" {
					o.Tags = append(o.Tags, s)
				}
			}
			o.Params = mergeParams(shared, p.params(get(on, "parameters"), file))
			o.Body = p.body(get(on, "requestBody"), file)
			o.Responses = p.responses(get(on, "responses"), file)
			if sec := get(on, "security"); sec != nil {
				o.Security = p.security(sec)
			} else {
				o.Security = global
			}
			if o.ID != "" {
				if ids[o.ID] {
					p.warn("the operationId %q is used more than once", o.ID)
				}
				ids[o.ID] = true
			}
			base := "op-" + anchorOf(o.ID)
			if o.ID == "" {
				base = "op-" + anchorOf(strings.ToLower(o.Method)+" "+o.Path)
			}
			o.Anchor = base
			for n := 2; used[o.Anchor]; n++ {
				o.Anchor = base + "-" + strconv.Itoa(n)
			}
			used[o.Anchor] = true
			d.Ops = append(d.Ops, o)
		}
	}
}

// item resolves a path item that is a $ref.
func (p *parser) item(n *yaml.Node, file string) (*yaml.Node, string) {
	r := p.resolve(n, file)
	return r.node, r.file
}

// anchorOf turns an id or "get /a/{b}" into letters, digits, _ . and -.
func anchorOf(s string) string {
	var sb strings.Builder
	dash := false
	for _, r := range s {
		switch {
		case r < 128 && (r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '.'):
			sb.WriteRune(r)
			dash = false
		case !dash && sb.Len() > 0:
			sb.WriteByte('-')
			dash = true
		}
		if sb.Len() >= 100 {
			break
		}
	}
	return strings.Trim(sb.String(), "-")
}

func (p *parser) security(n *yaml.Node) []SecReq {
	var out []SecReq
	for _, req := range seq(n) {
		for _, pr := range pairs(req) {
			s := SecReq{Name: pr.key}
			for _, sc := range seq(pr.val) {
				s.Scopes = append(s.Scopes, text(sc))
			}
			out = append(out, s)
		}
	}
	return out
}

var inOrder = map[string]int{"path": 0, "query": 1, "header": 2, "cookie": 3}

// mergeParams puts an operation's parameters over the path's (same name and
// place), and groups them path, query, header, cookie.
func mergeParams(shared, own []Param) []Param {
	var out []Param
	for _, s := range shared {
		overridden := false
		for _, o := range own {
			overridden = overridden || o.Name == s.Name && o.In == s.In
		}
		if !overridden {
			out = append(out, s)
		}
	}
	out = append(out, own...)
	sort.SliceStable(out, func(i, j int) bool { return inOrder[out[i].In] < inOrder[out[j].In] })
	return out
}

func (p *parser) params(n *yaml.Node, file string) []Param {
	var out []Param
	for _, x := range seq(n) {
		r := p.resolve(x, file)
		if r.node == nil {
			continue
		}
		out = append(out, p.param(r.node, r.file, getText(r.node, "name")))
	}
	return out
}

func (p *parser) param(n *yaml.Node, file, name string) Param {
	pr := Param{Name: name, In: getText(n, "in"), Description: getText(n, "description"), Required: getBool(n, "required") || getText(n, "in") == "path",
		Deprecated: getBool(n, "deprecated")}
	if s := get(n, "schema"); s != nil {
		pr.Schema = p.schema(s, file, 0)
	} else if c := p.media(get(n, "content"), file); len(c) > 0 {
		pr.Schema = c[0].Schema
	}
	pr.Example, pr.HasExample = p.example(n, file)
	return pr
}

// example reads example: or the first of examples: of a parameter or media type.
func (p *parser) example(n *yaml.Node, file string) (any, bool) {
	if ex := get(n, "example"); ex != nil {
		return p.value(ex), true
	}
	if l := p.examples(get(n, "examples"), file); len(l) > 0 {
		return l[0].Value, true
	}
	return nil, false
}

func (p *parser) examples(n *yaml.Node, file string) []NamedExample {
	var out []NamedExample
	for _, pr := range pairs(n) {
		r := p.resolve(pr.val, file)
		if r.node == nil {
			continue
		}
		v := get(r.node, "value")
		if v == nil {
			continue
		}
		out = append(out, NamedExample{Name: pr.key, Summary: getText(r.node, "summary"), Value: p.value(v)})
	}
	return out
}

func (p *parser) media(n *yaml.Node, file string) []Media {
	var out []Media
	for _, pr := range pairs(n) {
		m := Media{Type: pr.key}
		if s := get(pr.val, "schema"); s != nil {
			m.Schema = p.schema(s, file, 0)
		}
		m.Example, m.HasExample = p.example(pr.val, file)
		if g := get(pr.val, "examples"); g != nil {
			m.Examples = p.examples(g, file)
		}
		out = append(out, m)
	}
	return out
}

func (p *parser) body(n *yaml.Node, file string) *Body {
	r := p.resolve(n, file)
	if r.node == nil {
		return nil
	}
	return &Body{Description: getText(r.node, "description"), Required: getBool(r.node, "required"), Content: p.media(get(r.node, "content"), r.file)}
}

func (p *parser) responses(n *yaml.Node, file string) []Response {
	var out []Response
	for _, pr := range pairs(n) {
		r := p.resolve(pr.val, file)
		if r.node == nil {
			continue
		}
		resp := Response{Status: pr.key, Description: getText(r.node, "description"), Content: p.media(get(r.node, "content"), r.file)}
		for _, h := range pairs(get(r.node, "headers")) {
			hr := p.resolve(h.val, r.file)
			if hr.node != nil {
				hp := p.param(hr.node, hr.file, h.key)
				hp.In = "header"
				resp.Headers = append(resp.Headers, hp)
			}
		}
		out = append(out, resp)
	}
	return out
}

func (p *parser) components(d *Doc) {
	var names []string
	nodes := map[string]*yaml.Node{}
	for _, pr := range pairs(get(get(p.root, "components"), "schemas")) {
		names = append(names, pr.key)
		nodes[pr.key] = pr.val
	}
	sort.Strings(names)
	for _, name := range names {
		s := p.component(name, nodes[name])
		d.Schemas = append(d.Schemas, NamedSchema{name, s})
	}
}

// component builds components.schemas.<name> the way a $ref to it is built,
// so both give the same schema.
func (p *parser) component(name string, n *yaml.Node) *Schema {
	key := "#/components/schemas/" + escapePointer(name)
	return p.named(key, name, true, n, "")
}

// ---- references ----

type resolved struct {
	node *yaml.Node
	file string
	key  string // file#pointer, "" when n was not a $ref
	name string // last segment of the pointer
	bad  string // the $ref as written, when it did not resolve
}

func escapePointer(s string) string { return strings.NewReplacer("~", "~0", "/", "~1").Replace(s) }

// resolve follows the $ref of n (and of what it leads to), or returns n itself.
func (p *parser) resolve(n *yaml.Node, file string) resolved {
	r := resolved{node: deref(n), file: file}
	for depth := 0; r.node != nil && depth < maxDepth; depth++ {
		ref := getText(r.node, "$ref")
		if ref == "" || r.node.Kind != yaml.MappingNode {
			return r
		}
		t, tf, key, name, ok := p.follow(ref, r.file)
		if !ok {
			return resolved{bad: ref, name: name, file: r.file}
		}
		r = resolved{node: t, file: tf, key: key, name: name}
	}
	if r.node != nil && getText(r.node, "$ref") != "" {
		p.warn("$ref chain too long at %q", getText(r.node, "$ref"))
		return resolved{bad: getText(r.node, "$ref"), file: file}
	}
	return r
}

// follow finds the target of one $ref: its node, file, key and name.
func (p *parser) follow(ref, file string) (*yaml.Node, string, string, string, bool) {
	filePart, ptr, _ := strings.Cut(ref, "#")
	name := ""
	if segs := splitPointer(ptr); len(segs) > 0 {
		name = segs[len(segs)-1]
	} else if filePart != "" {
		name = strings.TrimSuffix(path.Base(filePart), path.Ext(filePart))
	}
	target := file
	if filePart != "" {
		switch {
		case strings.Contains(filePart, "://") || strings.HasPrefix(filePart, "//"):
			p.warn("$ref %q is a URL and is not fetched", ref)
			return nil, "", "", name, false
		case strings.HasPrefix(filePart, "/") || strings.ContainsAny(filePart, "\\\x00") || len(filePart) > 1024:
			p.warn("$ref %q must be a path relative to its file; it was not read", ref)
			return nil, "", "", name, false
		}
		dir := "."
		if file != "" {
			dir = path.Dir(file)
		}
		target = path.Join(dir, filePart)
		if target == "." {
			target = ""
		}
	}
	root, err := p.load(target)
	if err != nil {
		p.warn("$ref %q cannot be resolved: %s", ref, err)
		return nil, "", "", name, false
	}
	node := root
	for _, seg := range splitPointer(ptr) {
		node = child(node, seg)
		if node == nil {
			p.warn("$ref %q does not resolve to anything", ref)
			return nil, "", "", name, false
		}
	}
	return node, target, target + "#" + ptr, name, true
}

func splitPointer(ptr string) []string {
	ptr = strings.TrimPrefix(ptr, "/")
	if ptr == "" {
		return nil
	}
	var out []string
	for _, s := range strings.Split(ptr, "/") {
		if u, err := url.PathUnescape(s); err == nil {
			s = u
		}
		out = append(out, strings.NewReplacer("~1", "/", "~0", "~").Replace(s))
	}
	return out
}

func child(n *yaml.Node, seg string) *yaml.Node {
	n = deref(n)
	if n == nil {
		return nil
	}
	switch n.Kind {
	case yaml.MappingNode:
		return get(n, seg)
	case yaml.SequenceNode:
		if i, err := strconv.Atoi(seg); err == nil && i >= 0 && i < len(n.Content) {
			return deref(n.Content[i])
		}
	}
	return nil
}

// load reads another file of the folder once.
func (p *parser) load(rel string) (*yaml.Node, error) {
	if n, ok := p.files[rel]; ok {
		return n, nil
	}
	if p.failed[rel] {
		return nil, errors.New("it could not be read")
	}
	if p.read == nil || len(p.files) >= maxFiles {
		p.failed[rel] = true
		return nil, errors.New("it could not be read")
	}
	data, err := p.read(rel)
	if err == nil {
		var n *yaml.Node
		if n, err = decode(data); err == nil {
			p.files[rel] = n
			return n, nil
		}
	}
	p.failed[rel] = true
	return nil, err
}

// ---- schemas ----

func (p *parser) schema(n *yaml.Node, file string, depth int) *Schema {
	p.nodes++
	if p.nodes > maxNodes {
		p.warn("the file is too large to show completely")
		return &Schema{}
	}
	r := p.resolve(n, file)
	if r.bad != "" {
		return &Schema{Unresolved: r.bad}
	}
	if r.node == nil {
		return &Schema{}
	}
	if r.key != "" {
		return p.named(r.key, r.name, r.key == "#/components/schemas/"+escapePointer(r.name), r.node, r.file)
	}
	if depth > maxDepth {
		return &Schema{Type: "object"}
	}
	return p.build(r.node, r.file, depth)
}

// named builds a schema that has a name (it was reached by a $ref, or is a
// component): once, and a stub when it is already being built.
func (p *parser) named(key, name string, component bool, n *yaml.Node, file string) *Schema {
	if s, ok := p.cache[key]; ok {
		return s
	}
	if p.building[key] {
		return &Schema{Name: name, Component: component, Recursive: true}
	}
	p.building[key] = true
	defer delete(p.building, key)
	var s *Schema
	if r := p.resolve(n, file); r.bad != "" {
		s = &Schema{Unresolved: r.bad}
	} else if r.node == nil {
		s = &Schema{}
	} else {
		s = p.build(r.node, r.file, 1)
	}
	s.Name, s.Component = name, component
	p.cache[key] = s
	return s
}

// build reads one schema object.
func (p *parser) build(n *yaml.Node, file string, depth int) *Schema {
	s := &Schema{Description: getText(n, "description"), Format: getText(n, "format"), Pattern: getText(n, "pattern"), Nullable: getBool(n, "nullable"),
		Minimum: getFloat(n, "minimum"), Maximum: getFloat(n, "maximum"), MinLength: getInt(n, "minLength"), MaxLength: getInt(n, "maxLength"),
		MinItems: getInt(n, "minItems"), MaxItems: getInt(n, "maxItems")}
	switch t := get(n, "type"); {
	case t == nil:
	case t.Kind == yaml.SequenceNode:
		for _, x := range seq(t) {
			if v := text(x); v == "null" {
				s.Nullable = true
			} else if s.Type == "" {
				s.Type = v
			}
		}
	default:
		s.Type = text(t)
	}
	for _, e := range seq(get(n, "enum")) {
		s.Enum = append(s.Enum, p.value(e))
	}
	if d := get(n, "default"); d != nil {
		s.Default, s.HasDefault = p.value(d), true
	}
	if e := get(n, "example"); e != nil {
		s.Example, s.HasExample = p.value(e), true
	} else if l := seq(get(n, "examples")); len(l) > 0 {
		s.Example, s.HasExample = p.value(l[0]), true
	}
	if it := get(n, "items"); it != nil {
		s.Items = p.schema(it, file, depth+1)
	}
	required := map[string]bool{}
	for _, r := range seq(get(n, "required")) {
		required[text(r)] = true
	}
	for _, pr := range pairs(get(n, "properties")) {
		s.Props = append(s.Props, Prop{Name: pr.key, Schema: p.schema(pr.val, file, depth+1)})
	}
	switch ap := get(n, "additionalProperties"); {
	case ap == nil:
	case ap.Kind == yaml.MappingNode:
		s.AddProps = p.schema(ap, file, depth+1)
	case ap.Kind == yaml.ScalarNode && ap.Value == "true":
		s.AddAny = true
	}
	for _, sub := range seq(get(n, "allOf")) {
		p.merge(s, p.schema(sub, file, depth+1))
	}
	for _, key := range []string{"oneOf", "anyOf"} {
		for _, sub := range seq(get(n, key)) {
			s.Choice = map[string]string{"oneOf": "one of", "anyOf": "any of"}[key]
			s.OneOf = append(s.OneOf, p.schema(sub, file, depth+1))
		}
	}
	for i := range s.Props {
		if required[s.Props[i].Name] {
			s.Props[i].Required = true
		}
	}
	if s.Type == "" {
		switch {
		case len(s.Props) > 0 || s.AddProps != nil || s.AddAny:
			s.Type = "object"
		case s.Items != nil:
			s.Type = "array"
		}
	}
	return s
}

// merge folds an allOf member into s.
func (p *parser) merge(s, sub *Schema) {
	if sub == nil || sub.Recursive || sub.Unresolved != "" {
		return
	}
	if s.Type == "" {
		s.Type = sub.Type
	}
	if s.Description == "" {
		s.Description = sub.Description
	}
	if s.Format == "" {
		s.Format = sub.Format
	}
	if s.Items == nil {
		s.Items = sub.Items
	}
	if s.AddProps == nil {
		s.AddProps, s.AddAny = sub.AddProps, s.AddAny || sub.AddAny
	}
	if s.Choice == "" && len(sub.OneOf) > 0 {
		s.Choice, s.OneOf = sub.Choice, sub.OneOf
	}
	if !s.HasExample && sub.HasExample {
		s.Example, s.HasExample = sub.Example, true
	}
	if !s.HasDefault && sub.HasDefault {
		s.Default, s.HasDefault = sub.Default, true
	}
	if len(s.Enum) == 0 {
		s.Enum = sub.Enum
	}
	for _, sp := range sub.Props {
		found := false
		for i := range s.Props {
			if s.Props[i].Name == sp.Name {
				s.Props[i].Required = s.Props[i].Required || sp.Required
				found = true
			}
		}
		if !found {
			s.Props = append(s.Props, sp)
		}
	}
}

// ---- values ----

// value turns a YAML node into plain values, in order: *Obj, []any, string,
// bool, nil and raw (a number as written).
func (p *parser) value(n *yaml.Node) any { return p.val(n, 0) }

func (p *parser) val(n *yaml.Node, depth int) any {
	p.nodes++
	n = deref(n)
	if n == nil || depth > 60 || p.nodes > maxNodes {
		return nil
	}
	switch n.Kind {
	case yaml.MappingNode:
		o := newObj()
		for _, pr := range pairs(n) {
			o.set(pr.key, p.val(pr.val, depth+1))
		}
		return o
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			out = append(out, p.val(c, depth+1))
		}
		return out
	}
	switch n.Tag {
	case "!!null":
		return nil
	case "!!bool":
		var b bool
		if n.Decode(&b) == nil {
			return b
		}
	case "!!int":
		var i int64
		if n.Decode(&i) == nil {
			return raw(strconv.FormatInt(i, 10))
		}
	case "!!float":
		var f float64
		if n.Decode(&f) == nil && f == f && f < 1e308 && f > -1e308 {
			return raw(strconv.FormatFloat(f, 'g', -1, 64))
		}
	}
	return n.Value
}

// ---- generated examples ----

// Example makes an example value of a schema: its example, else its default,
// else one built from its type, format and enum. Arrays hold one item, and it
// stops at four levels. Objects keep their properties' order.
func Example(s *Schema) any { return generate(s, 0) }

func generate(s *Schema, depth int) any {
	if s == nil {
		return nil
	}
	if s.HasExample {
		return s.Example
	}
	if s.HasDefault {
		return s.Default
	}
	if len(s.Enum) > 0 {
		return s.Enum[0]
	}
	if len(s.OneOf) > 0 && len(s.Props) == 0 {
		return generate(s.OneOf[0], depth)
	}
	if s.Recursive || s.Unresolved != "" {
		return newObj()
	}
	switch s.Type {
	case "object":
		o := newObj()
		if depth > exampleDepth {
			return o
		}
		for _, pr := range s.Props {
			o.set(pr.Name, generate(pr.Schema, depth+1))
		}
		if s.AddProps != nil {
			o.set("additionalProp1", generate(s.AddProps, depth+1))
		}
		return o
	case "array":
		if s.Items == nil || depth > exampleDepth {
			return []any{}
		}
		return []any{generate(s.Items, depth+1)}
	case "integer":
		if s.Minimum != nil {
			return raw(strconv.FormatInt(int64(*s.Minimum), 10))
		}
		return raw("0")
	case "number":
		if s.Minimum != nil {
			return raw(strconv.FormatFloat(*s.Minimum, 'g', -1, 64))
		}
		return raw("0")
	case "boolean":
		return true
	case "string":
		return sampleString(s.Format)
	}
	if len(s.Props) > 0 {
		o := newObj()
		for _, pr := range s.Props {
			o.set(pr.Name, generate(pr.Schema, depth+1))
		}
		return o
	}
	return nil
}

func sampleString(format string) string {
	switch format {
	case "email":
		return "user@example.com"
	case "uuid":
		return "00000000-0000-0000-0000-000000000000"
	case "date-time":
		return "2024-01-01T00:00:00Z"
	case "date":
		return "2024-01-01"
	case "time":
		return "00:00:00"
	case "uri", "url":
		return "https://example.com"
	case "hostname":
		return "example.com"
	case "ipv4":
		return "192.0.2.1"
	case "ipv6":
		return "2001:db8::1"
	case "byte":
		return "c3RyaW5n"
	case "password":
		return "********"
	}
	return "string"
}

// ---- text of values ----

// jsonText writes a value as indented JSON, objects in their own order.
func jsonText(v any) string {
	var sb strings.Builder
	writeJSON(&sb, v, 0)
	return sb.String()
}

func jsonString(s string) string {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimRight(b.String(), "\n")
}

func writeJSON(sb *strings.Builder, v any, depth int) {
	ind := strings.Repeat("  ", depth+1)
	switch x := v.(type) {
	case nil:
		sb.WriteString("null")
	case bool:
		sb.WriteString(strconv.FormatBool(x))
	case raw:
		sb.WriteString(string(x))
	case string:
		sb.WriteString(jsonString(x))
	case int:
		sb.WriteString(strconv.Itoa(x))
	case float64:
		sb.WriteString(strconv.FormatFloat(x, 'g', -1, 64))
	case []any:
		if len(x) == 0 {
			sb.WriteString("[]")
			return
		}
		sb.WriteString("[\n")
		for i, e := range x {
			sb.WriteString(ind)
			writeJSON(sb, e, depth+1)
			if i < len(x)-1 {
				sb.WriteByte(',')
			}
			sb.WriteByte('\n')
		}
		sb.WriteString(strings.Repeat("  ", depth) + "]")
	case *Obj:
		if len(x.Keys) == 0 {
			sb.WriteString("{}")
			return
		}
		sb.WriteString("{\n")
		for i, k := range x.Keys {
			sb.WriteString(ind + jsonString(k) + ": ")
			writeJSON(sb, x.Vals[k], depth+1)
			if i < len(x.Keys)-1 {
				sb.WriteByte(',')
			}
			sb.WriteByte('\n')
		}
		sb.WriteString(strings.Repeat("  ", depth) + "}")
	default:
		sb.WriteString(jsonString(fmt.Sprint(x)))
	}
}

// yamlText writes a value as YAML, objects in their own order.
func yamlText(v any) string {
	n := toNode(v)
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if enc.Encode(n) != nil {
		return jsonText(v)
	}
	_ = enc.Close()
	return strings.TrimRight(b.String(), "\n")
}

func toNode(v any) *yaml.Node {
	switch x := v.(type) {
	case nil:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"}
	case bool:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(x)}
	case raw:
		tag := "!!int"
		if strings.ContainsAny(string(x), ".eE") {
			tag = "!!float"
		}
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: string(x)}
	case []any:
		n := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		for _, e := range x {
			n.Content = append(n.Content, toNode(e))
		}
		return n
	case *Obj:
		n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		for _, k := range x.Keys {
			n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k}, toNode(x.Vals[k]))
		}
		return n
	}
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: fmt.Sprint(v)}
}
