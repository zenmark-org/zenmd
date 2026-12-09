package specs

import "testing"

func TestOverlap(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"engine/index/meta.go", "engine/index/meta.go", true},
		{"engine/index/**", "engine/index/**", true},
		{"engine/index/**", "engine/index/meta.go", true},
		{"engine/index/meta.go", "engine/index/**", true},
		{"engine/index/**", "engine/index/sub/**", true},
		{"engine/**", "engine/index/meta.go", true},
		{"engine/index", "engine/index/a.go", true},
		{"engine/index/", "engine/index/a.go", true},
		{"/engine/index/**", "./engine/index/a.go", true},
		{"engine/index/**", "engine/nav/**", false},
		{"engine/index/a.go", "engine/index/b.go", false},
		{"engine/index/**", "engine/indexer/a.go", false},
		{"engine/index/**", "Engine/index/a.go", false},
		{"docs/a.md", "docs/a.md.bak", false},
		{"builtins/plugins/specs/**", "builtins/plugins/spec-layout/**", false},
		{"**", "anything/at/all.go", true},
		{"engine/*.go", "engine/a.go", true},
		{"engine/[ab].go", "engine/a.go", true},
		{"engine/{a,b}.go", "engine/c.go", true},
	}
	for _, c := range cases {
		if got := Overlap(c.a, c.b); got != c.want {
			t.Errorf("Overlap(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
		if got := Overlap(c.b, c.a); got != c.want {
			t.Errorf("Overlap(%q, %q) = %v, want %v (swapped)", c.b, c.a, got, c.want)
		}
	}
}
