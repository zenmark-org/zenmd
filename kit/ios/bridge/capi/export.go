//go:build cgo

package main

/*
#include <stdlib.h>
*/
import "C"

import "unsafe"

// The C interface of the archive, and nothing else: all logic is in bridge.go. Everything returned is C memory, freed
// with ZMFree. No panic crosses into C.

var app = &bridge{}

// text is a JSON answer of fn as a C string.
func text(fn func() []byte) *C.char { return C.CString(string(guardText(fn))) }

//export ZMOpen
func ZMOpen(dir, dataDir *C.char) *C.char {
	return text(func() []byte { return app.Open(C.GoString(dir), C.GoString(dataDir)) })
}

//export ZMCall
func ZMCall(method, params *C.char) *C.char {
	return text(func() []byte { return app.Call(C.GoString(method), C.GoString(params)) })
}

//export ZMServe
func ZMServe(path *C.char, status *C.int, mime **C.char, length *C.longlong) unsafe.Pointer {
	st, ct, body := guardServe(func() (int, string, []byte) { return app.Serve(C.GoString(path)) })
	if status != nil {
		*status = C.int(st)
	}
	if mime != nil {
		*mime = C.CString(ct)
	}
	if length != nil {
		*length = C.longlong(len(body))
	}
	if len(body) == 0 {
		return nil
	}
	return C.CBytes(body)
}

//export ZMFree
func ZMFree(p unsafe.Pointer) { C.free(p) }
