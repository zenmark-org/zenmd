package session

import "testing"

// A section index has no first paragraph; its card shows the tagline instead.
func TestTaglineSummary(t *testing.T) {
	if got := taglineSummary([]byte("---\ntagline: Everything we cook\n---\n# Recipes\n")); got != "Everything we cook" {
		t.Errorf("got %q", got)
	}
	if got := taglineSummary([]byte("# Recipes\n")); got != "" {
		t.Errorf("no tagline: got %q", got)
	}
}
