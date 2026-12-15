package agents

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func gp(id string, blocks ...string) GuidePlugin {
	return GuidePlugin{ID: id, Blocks: blocks, Summary: "Summary of " + id + ".",
		Snippets: []GuideSnippet{{Title: "First " + id, Markdown: ":::" + id + "\nFIRST-" + id + "\n:::\n"}, {Title: "Second " + id, Markdown: "SECOND-" + id + "\n"}}}
}

// Behaviour 75: the guide lists the plugins it is given (the page's own), each with its name, blocks, summary and first
// snippet; ends with the rule; no plugins, no guide.
func TestGuide(t *testing.T) {
	if g := Guide(nil, "anything", ""); g != "" {
		t.Errorf("a guide without plugins: %q", g)
	}
	g := Guide([]GuidePlugin{gp("lini", "lini"), gp("steps", "steps")}, "", "")
	for _, want := range []string{"lini", "steps", "Summary of lini.", "FIRST-lini", "First lini", "Summary of steps.", "FIRST-steps",
		"use these blocks as shown", "do not use Mermaid, HTML or another syntax unless the page already does"} {
		if !strings.Contains(g, want) {
			t.Errorf("the guide lacks %q:\n%s", want, g)
		}
	}
	if strings.Contains(g, "SECOND-") {
		t.Errorf("only the first snippet is in the guide:\n%s", g)
	}
	if !strings.HasSuffix(strings.TrimSpace(g), "unless the page already does.") {
		t.Errorf("the guide does not end with the rule:\n%s", g)
	}
	if again := Guide([]GuidePlugin{gp("lini", "lini"), gp("steps", "steps")}, "", ""); again != g {
		t.Error("the same plugins give two guides")
	}
}

// Behaviour 75: the order. The plugins the instruction names (by id or block name), then those the target already
// uses, then the rest in the order given.
func TestGuideOrder(t *testing.T) {
	ps := []GuidePlugin{gp("alpha", "alpha"), gp("beta", "beta"), gp("gamma", "gamma"), gp("delta", "dlt")}
	order := func(g string) []string {
		var out []string
		for _, id := range []string{"alpha", "beta", "gamma", "delta"} {
			if i := strings.Index(g, "FIRST-"+id); i >= 0 {
				out = append(out, id)
				_ = i
			}
		}
		// by position
		for i := 0; i < len(out); i++ {
			for j := i + 1; j < len(out); j++ {
				if strings.Index(g, "FIRST-"+out[j]) < strings.Index(g, "FIRST-"+out[i]) {
					out[i], out[j] = out[j], out[i]
				}
			}
		}
		return out
	}
	join := func(s []string) string { return strings.Join(s, ",") }
	if got := join(order(Guide(ps, "", ""))); got != "alpha,beta,gamma,delta" {
		t.Errorf("the default order: %s", got)
	}
	// The instruction names gamma, and delta by a block name.
	if got := join(order(Guide(ps, "Create a gamma figure and a DLT thing", ""))); got != "gamma,delta,alpha,beta" {
		t.Errorf("named by the instruction: %s", got)
	}
	// The target uses beta as a container and delta as a fence; the instruction names gamma first.
	target := "text\n:::beta\nx\n:::\n\n```dlt\ny\n```\n"
	if got := join(order(Guide(ps, "", target))); got != "beta,delta,alpha,gamma" {
		t.Errorf("used by the target: %s", got)
	}
	if got := join(order(Guide(ps, "make a gamma", target))); got != "gamma,beta,delta,alpha" {
		t.Errorf("named, then used, then the rest: %s", got)
	}
	// A name inside a longer word does not count.
	if got := join(order(Guide(ps, "alphabet soup", ""))); got != "alpha,beta,gamma,delta" {
		t.Errorf("a word that only contains a name: %s", got)
	}
}

// Behaviour 75: at most 12,000 characters; a plugin that does not fit is listed by name only; the names are never lost.
func TestGuideLimit(t *testing.T) {
	big := func(id string) GuidePlugin {
		p := gp(id, id)
		p.Snippets = []GuideSnippet{{Title: "Big", Markdown: strings.Repeat("x", 3000) + "\nEND-" + id}}
		return p
	}
	ps := []GuidePlugin{big("p1"), big("p2"), big("p3"), big("p4"), big("p5"), big("p6")}
	g := Guide(ps, "", "")
	if n := utf8.RuneCountInString(g); n > MaxGuide {
		t.Errorf("the guide has %d characters", n)
	}
	for _, id := range []string{"p1", "p2", "p3", "p4", "p5", "p6"} {
		if !strings.Contains(g, id) {
			t.Errorf("the name %s is lost:\n%s", id, g)
		}
	}
	if !strings.Contains(g, "END-p1") || !strings.Contains(g, "END-p2") || strings.Contains(g, "END-p6") {
		t.Errorf("the first plugins are in full and the last by name only:\n%s", g[:200])
	}
	if !strings.Contains(g, "use these blocks as shown") {
		t.Error("the rule is lost past the limit")
	}
	// What the instruction names stays in full, even when it is last.
	g = Guide(ps, "use p6", "")
	if !strings.Contains(g, "END-p6") || strings.Contains(g, "END-p5") {
		t.Errorf("p6 is named, so it comes first:\n%s", g[:200])
	}
	// The same guide, asked for a smaller size, has no snippets (the prompt's limit cuts them).
	small := GuideWithin(ps[:2], "", "", false)
	if strings.Contains(small, "END-p1") || !strings.Contains(small, "Summary of p1.") {
		t.Errorf("without snippets:\n%s", small)
	}
}
