package cliset

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/zenmark-org/zenmd/internal/cli"
)

// zenmd blueprint show prints the "Made of" rows and "Needs", and --json the same tree.
func TestBlueprintShow(t *testing.T) {
	fakeHome(t)
	var out, errOut bytes.Buffer
	if err := InitSite(cli.Init{Show: true, Template: "techdocs", Values: map[string]string{}}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{"techdocs", "Made of", "Getting started", "tutorial", "section-index", "landing", "Glossary", "glossary-index", "releases-index", "Needs", "Layouts:", "Plugins:", "codeblock", "openapi"} {
		if !strings.Contains(text, want) {
			t.Errorf("blueprint show lacks %q:\n%s", want, text)
		}
	}
	if strings.Index(text, "Getting started") > strings.Index(text, "Glossary") || strings.Index(text, "Home") > strings.Index(text, "Getting started") {
		t.Errorf("rows are in sidebar order, home first:\n%s", text)
	}

	out.Reset()
	if err := InitSite(cli.Init{Show: true, JSON: true, Template: "techdocs", Values: map[string]string{}}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	var tree struct {
		Nodes []struct {
			Role, Template, Layout string
			Children               []struct{ Role, Template string }
		}
		Needs struct{ Layouts, Plugins []string }
	}
	if err := json.Unmarshal(out.Bytes(), &tree); err != nil || len(tree.Nodes) < 8 || len(tree.Needs.Layouts) == 0 {
		t.Fatalf("json: %v\n%s", err, out.String())
	}
	if tree.Nodes[0].Role != "home" || tree.Nodes[0].Template != "overview" {
		t.Errorf("first node: %+v", tree.Nodes[0])
	}
	if err := InitSite(cli.Init{Show: true, Template: "nope", Values: map[string]string{}}, &out, &errOut); err == nil {
		t.Error("an unknown blueprint should fail")
	}
}

// zenmd templates show prints Layout, Plugins and Used by; --json has plugins and usedBy.
func TestTemplatesShowChain(t *testing.T) {
	fakeHome(t)
	var out, errOut bytes.Buffer
	if err := InitSite(cli.Init{Pages: true, Show: true, Template: "reference", Values: map[string]string{}}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, want := range []string{"Layout: docs", "Plugins: codeblock", "Used by: "} {
		if !strings.Contains(text, want) {
			t.Errorf("templates show lacks %q:\n%s", want, text)
		}
	}
	if !strings.Contains(text, "techdocs") {
		t.Errorf("reference is used by techdocs:\n%s", text)
	}
	out.Reset()
	if err := InitSite(cli.Init{Pages: true, Show: true, JSON: true, Template: "reference", Values: map[string]string{}}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	var p struct {
		ID      string
		Plugins []string
		UsedBy  []string
	}
	if err := json.Unmarshal(out.Bytes(), &p); err != nil || p.ID != "reference" || len(p.Plugins) == 0 || len(p.UsedBy) == 0 {
		t.Errorf("json: %v %+v\n%s", err, p, out.String())
	}
	// The list gets the same fields.
	out.Reset()
	if err := InitSite(cli.Init{Pages: true, List: true, JSON: true, Values: map[string]string{}}, &out, &errOut); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"usedBy"`) || !strings.Contains(out.String(), `"plugins"`) {
		t.Errorf("list json lacks plugins/usedBy")
	}
}
