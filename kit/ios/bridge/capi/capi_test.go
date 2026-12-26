package capi

import (
	"encoding/json"
	"testing"

	"github.com/zenmark-org/zenmd/engine/session"
	"github.com/zenmark-org/zenmd/kit/ios/bridge"
)

func errorOf(out []byte) string {
	var e struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(out, &e)
	return e.Error
}

// A call before Register answers an error, never a crash; only the first Register counts, so numbers are never reused.
func TestBeforeRegister(t *testing.T) {
	for name, out := range map[string][]byte{"info": info(), "open": open(t.TempDir(), t.TempDir()), "call": call(1, "tree", "{}")} {
		if errorOf(out) != notRegistered {
			t.Errorf("%s: %s", name, out)
		}
	}
	if st, mime, body := serve(1, "/page/a.md"); st != 404 || mime == "" || len(body) == 0 {
		t.Errorf("serve: %d %q %q", st, mime, body)
	}
	closeSession(1)

	Register(bridge.Config{Info: session.BuildInfo{App: "first"}})
	Register(bridge.Config{Info: session.BuildInfo{App: "second"}})
	var b session.BuildInfo
	if err := json.Unmarshal(info(), &b); err != nil || b.App != "first" {
		t.Errorf("info %s", info())
	}
}
