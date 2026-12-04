package plugins

import (
	"reflect"
	"testing"
)

func TestWarnUnknownOptions(t *testing.T) {
	var got []string
	ctx := Context{Warn: func(m string) { got = append(got, m) }}
	WarnUnknownOptions(ctx, map[string]string{"zeta": "secret", "id": "a", "alpha": "1"}, map[string]bool{"id": true})
	want := []string{"option :alpha: is not supported and was ignored", "option :zeta: is not supported and was ignored"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	WarnUnknownOptions(Context{}, map[string]string{"x": "1"}, nil) // no Warn: no panic
}
