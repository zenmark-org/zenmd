// Package capi is the C interface of the engine of an iPhone or iPad app (specs/kit/ios), and nothing else: all logic
// is in package bridge. An app's main package calls Register in an init and is built as a C archive, which then has
// the functions of export.go. Without cgo the package builds, with nothing to call from C.
package capi

import (
	"sync/atomic"

	"github.com/zenmark-org/zenmd/kit/ios/bridge"
)

var registered atomic.Pointer[bridge.Bridge]

const notRegistered = "the engine is not set up"

// Register says what the app is made of. It is called once, before any C function; a later call changes nothing, so
// that a session number is never used again.
func Register(c bridge.Config) { registered.CompareAndSwap(nil, bridge.New(c)) }

func notSetUp() []byte { return []byte(`{"error":"` + notRegistered + `"}`) }

func info() []byte {
	if b := registered.Load(); b != nil {
		return b.Info()
	}
	return notSetUp()
}

func open(dir, dataDir string) []byte {
	if b := registered.Load(); b != nil {
		return b.Open(dir, dataDir)
	}
	return notSetUp()
}

func call(session int64, method, params string) []byte {
	if b := registered.Load(); b != nil {
		return b.Call(session, method, params)
	}
	return notSetUp()
}

func serve(session int64, path string) (status int, mime string, body []byte) {
	if b := registered.Load(); b != nil {
		return b.Serve(session, path)
	}
	return 404, "text/plain; charset=utf-8", []byte(notRegistered)
}

func closeSession(session int64) {
	if b := registered.Load(); b != nil {
		b.CloseSession(session)
	}
}
