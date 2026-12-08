package render

import (
	"strings"
	"testing"
)

// The one class an input may carry is zen-tick, matched exactly.
func TestSanitiseTick(t *testing.T) {
	got := scopedSanitise(`<input type="checkbox" class="zen-tick" disabled checked>`, nil)
	for _, w := range []string{`type="checkbox"`, `class="zen-tick"`, `disabled`, `checked`} {
		if !strings.Contains(got, w) {
			t.Errorf("missing %s in %s", w, got)
		}
	}
	for _, in := range []string{
		`<input type="checkbox" class="zen-tick other" disabled>`,
		`<input type="checkbox" class="other" disabled>`,
		`<input type="checkbox" class="zen-tick-x" disabled>`,
		`<input type="checkbox" class="ZEN-TICK" disabled>`,
		`<input type="checkbox" class=" zen-tick" disabled>`,
	} {
		if got := scopedSanitise(in, nil); strings.Contains(got, "class=") {
			t.Errorf("class kept: %s -> %s", in, got)
		}
	}
	// a div with the class is no more allowed than before
	if got := scopedSanitise(`<div class="zen-tick">x</div>`, nil); strings.Contains(got, "zen-tick") {
		t.Errorf("div class: %s", got)
	}
	// other input types: not a kind of input this adds
	if got := scopedSanitise(`<input type="text" class="zen-tick" onfocus="x()" name="a">`, nil); strings.Contains(got, "onfocus") || strings.Contains(got, "name=") {
		t.Errorf("input: %s", got)
	}
}
