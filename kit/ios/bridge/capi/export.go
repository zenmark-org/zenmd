//go:build cgo

package capi

/*
#include <stdlib.h>
*/
import "C"

import "unsafe"

// The C functions (declared for Swift in kit/ios/Sources/ZMBridge). Everything returned is C memory, freed with
// ZMFree. No panic crosses into C: the bridge turns each into an error.

//export ZMInfo
func ZMInfo() *C.char { return C.CString(string(info())) }

//export ZMOpen
func ZMOpen(dir, dataDir *C.char) *C.char {
	return C.CString(string(open(C.GoString(dir), C.GoString(dataDir))))
}

//export ZMCall
func ZMCall(session C.longlong, method, params *C.char) *C.char {
	return C.CString(string(call(int64(session), C.GoString(method), C.GoString(params))))
}

//export ZMServe
func ZMServe(session C.longlong, path *C.char, status *C.int, mime **C.char, length *C.longlong) unsafe.Pointer {
	st, ct, body := serve(int64(session), C.GoString(path))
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

//export ZMClose
func ZMClose(session C.longlong) { closeSession(int64(session)) }

//export ZMFree
func ZMFree(p unsafe.Pointer) { C.free(p) }
