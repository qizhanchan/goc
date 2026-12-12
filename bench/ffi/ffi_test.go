// The Go version of ffi_test.goc, through cgo.
package ffi

import "testing"

const text = "the quick brown fox"

var sink int

func BenchmarkCall(b *testing.B) {
	s := int32(0)
	for i := 0; i < b.N; i++ {
		s += add1(int32(i))
	}
	sink = int(s)
}

func BenchmarkCallString(b *testing.B) {
	n := uint(0)
	for i := 0; i < b.N; i++ {
		n += length(text)
	}
	sink = int(n)
}

func BenchmarkCallSlice(b *testing.B) {
	v := make([]int32, 16)
	for i := range v {
		v[i] = int32(i)
	}
	s := 0
	for i := 0; i < b.N; i++ {
		s += sum(v)
	}
	sink = s
}
