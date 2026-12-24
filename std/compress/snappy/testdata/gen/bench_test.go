package main

import (
	"testing"

	"github.com/golang/snappy"
)

// benchInput matches benchInput in the goc package's bench test: 32 KiB of
// text followed by 4096 ints (64 KiB).
func benchInput() []byte {
	return append(text(1, 32768), ints(3, 4096)...)
}

func BenchmarkEncode64K(b *testing.B) {
	in := benchInput()
	dst := make([]byte, snappy.MaxEncodedLen(len(in)))
	b.SetBytes(int64(len(in)))
	for i := 0; i < b.N; i++ {
		dst = snappy.Encode(dst, in)
	}
}

func BenchmarkDecode64K(b *testing.B) {
	in := benchInput()
	comp := snappy.Encode(nil, in)
	dst := make([]byte, len(in))
	b.SetBytes(int64(len(in)))
	for i := 0; i < b.N; i++ {
		var err error
		dst, err = snappy.Decode(dst, comp)
		if err != nil {
			b.Fatal(err)
		}
	}
}
