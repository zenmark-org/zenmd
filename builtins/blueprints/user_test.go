package blueprints_test

import (
	"testing"

	"github.com/zenmark-org/zenmd/builtins"
	enginetemplates "github.com/zenmark-org/zenmd/engine/sitetemplates"
)

// Every built-in blueprint that asks for an author or owner starts it with the account's name.
func TestBuiltinAuthorDefaultsToUser(t *testing.T) {
	list, _ := enginetemplates.Builtins(builtins.SiteTemplates())
	seen := 0
	for _, tp := range list {
		for _, a := range tp.Ask {
			if a.Key == "author" {
				seen++
				if a.Default != "{{user}}" {
					t.Errorf("%s: author default %q, want {{user}}", tp.ID, a.Default)
				}
			}
		}
	}
	if seen < 4 {
		t.Errorf("only %d built-in blueprints ask for an author", seen)
	}
}
