// The Go side of the ffi benchmarks: cgo can't be used in test files, so
// the calls are wrapped here.
package ffi

// #include "ffi.h"
// #include <stdlib.h>
import "C"

import "unsafe"

func add1(x int32) int32 { return int32(C.ffi_add1(C.int(x))) }

// Go's way to pass a string to `const char*`: copy it into C memory.
func length(s string) uint {
	cs := C.CString(s)
	n := uint(C.ffi_len(cs))
	C.free(unsafe.Pointer(cs))
	return n
}

func sum(v []int32) int {
	return int(C.ffi_sum((*C.int)(unsafe.Pointer(&v[0])), C.size_t(len(v))))
}
