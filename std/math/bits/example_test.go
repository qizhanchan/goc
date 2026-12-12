package bits_test

import (
	"fmt"
	"math/bits"
)

func Example() {
	fmt.Println(bits.UintSize)
	v8 := []uint8{0, 1, 2, 0x80, 0xff, 0x5a}
	for _, x := range v8 {
		fmt.Println(x, bits.LeadingZeros8(x), bits.TrailingZeros8(x), bits.OnesCount8(x), bits.Len8(x),
			bits.Reverse8(x), bits.RotateLeft8(x, 3), bits.RotateLeft8(x, -3))
	}
	v16 := []uint16{0, 1, 0x8000, 0xffff, 0x1234}
	for _, x := range v16 {
		fmt.Println(x, bits.LeadingZeros16(x), bits.TrailingZeros16(x), bits.OnesCount16(x), bits.Len16(x),
			bits.Reverse16(x), bits.ReverseBytes16(x), bits.RotateLeft16(x, 5), bits.RotateLeft16(x, -5))
	}
	v32 := []uint32{0, 1, 0x80000000, 0xffffffff, 0x12345678, 0xdeadbeef}
	for _, x := range v32 {
		fmt.Println(x, bits.LeadingZeros32(x), bits.TrailingZeros32(x), bits.OnesCount32(x), bits.Len32(x),
			bits.Reverse32(x), bits.ReverseBytes32(x), bits.RotateLeft32(x, 7), bits.RotateLeft32(x, -7))
	}
	v64 := []uint64{0, 1, uint64(1) << 63, ^uint64(0), 0x123456789abcdef0, uint64(0xdeadbeef)<<32 | 0xcafebabe}
	for _, x := range v64 {
		fmt.Println(x, bits.LeadingZeros64(x), bits.TrailingZeros64(x), bits.OnesCount64(x), bits.Len64(x),
			bits.Reverse64(x), bits.ReverseBytes64(x), bits.RotateLeft64(x, 13), bits.RotateLeft64(x, -13))
	}
	vu := []uint{0, 1, uint(1) << 63, uint(0xfedcba98)<<32 | 0x76543210, 12345}
	for _, x := range vu {
		fmt.Println(x, bits.LeadingZeros(x), bits.TrailingZeros(x), bits.OnesCount(x), bits.Len(x),
			bits.Reverse(x), bits.ReverseBytes(x), bits.RotateLeft(x, 9), bits.RotateLeft(x, -9))
	}

	s, c := bits.Add(^uint(0), 1, 0)
	fmt.Println(s, c)
	s, c = bits.Add(5, 6, 1)
	fmt.Println(s, c)
	s32, c32 := bits.Add32(0xffffffff, 0xffffffff, 1)
	fmt.Println(s32, c32)
	s64, c64 := bits.Add64(uint64(1)<<63, uint64(1)<<63, 0)
	fmt.Println(s64, c64)
	d, b := bits.Sub(0, 1, 0)
	fmt.Println(d, b)
	d32, b32 := bits.Sub32(10, 3, 1)
	fmt.Println(d32, b32)
	d64, b64 := bits.Sub64(3, 10, 1)
	fmt.Println(d64, b64)

	hi, lo := bits.Mul(^uint(0), ^uint(0))
	fmt.Println(hi, lo)
	hi32, lo32 := bits.Mul32(0xdeadbeef, 0xcafebabe)
	fmt.Println(hi32, lo32)
	hi64, lo64 := bits.Mul64(0x123456789abcdef0, uint64(0xfedcba98)<<32|0x76543210)
	fmt.Println(hi64, lo64)

	q, r := bits.Div(1, 12345, 1<<62)
	fmt.Println(q, r)
	q32, r32 := bits.Div32(7, 0x89abcdef, 0x12345678)
	fmt.Println(q32, r32)
	q64, r64 := bits.Div64(0x12345, 0x6789abcdef012345, uint64(0xfedcba98)<<32|0x76543210)
	fmt.Println(q64, r64)
	q64, r64 = bits.Div64(0, 1000, 7)
	fmt.Println(q64, r64)
	fmt.Println(bits.Rem(5, 17, 3), bits.Rem32(9, 17, 5), bits.Rem64(1<<40, 77, 1000003))

	// a mini multi-precision multiply to exercise carries
	a := []uint64{^uint64(0), ^uint64(0), 3}
	var carry uint64
	out := make([]uint64, 4)
	for i, x := range a {
		h, l := bits.Mul64(x, uint64(0xffffffff)<<32|1)
		var cc uint64
		out[i], cc = bits.Add64(l, carry, 0)
		carry = h + cc
	}
	out[3] = carry
	fmt.Println(out)
	// Output:
	// 64
	// 0 8 8 0 0 0 0 0
	// 1 7 0 1 1 128 8 32
	// 2 6 1 1 2 64 16 64
	// 128 0 7 1 8 1 4 16
	// 255 0 0 8 8 255 255 255
	// 90 1 1 4 7 90 210 75
	// 0 16 16 0 0 0 0 0 0
	// 1 15 0 1 1 32768 256 32 2048
	// 32768 0 15 1 16 1 128 16 1024
	// 65535 0 0 16 16 65535 65535 65535 65535
	// 4660 3 2 5 13 11336 13330 18050 41105
	// 0 32 32 0 0 0 0 0 0
	// 1 31 0 1 1 2147483648 16777216 128 33554432
	// 2147483648 0 31 1 32 1 128 64 16777216
	// 4294967295 0 0 32 32 4294967295 4294967295 4294967295 4294967295
	// 305419896 3 3 13 29 510274632 2018915346 439041033 4028917932
	// 3735928559 0 0 24 32 4152210811 4022250974 1457485807 3753728893
	// 0 64 64 0 0 0 0 0 0
	// 1 63 0 1 1 9223372036854775808 72057594037927936 8192 2251799813685248
	// 9223372036854775808 0 63 1 64 1 128 4096 1125899906842624
	// 18446744073709551615 0 0 64 64 18446744073709551615 18446744073709551615 18446744073709551615 18446744073709551615
	// 1311768467463790320 3 4 32 61 1115552785675988040 17356517385562371090 10002234564411261510 17834414652373915110
	// 16045690984503098046 0 1 46 64 9033516426186306939 13743577360433589726 13249019868823935957 15417780227001964533
	// 0 64 64 0 0 0 0 0 0
	// 1 63 0 1 1 9223372036854775808 72057594037927936 512 36028797018963968
	// 9223372036854775808 0 63 1 64 1 128 256 18014398509481984
	// 18364758544493064720 0 4 32 64 597899502893742975 1167088121787636990 13363641262287364605 612329421335636505
	// 12345 50 0 6 14 11244362369637285888 4120793659044003840 6320640 2053641430080946200
	// 0 1
	// 12 0
	// 4294967295 1
	// 0 1
	// 18446744073709551615 1
	// 6 0
	// 18446744073709551608 1
	// 18446744073709551614 1
	// 2962402171 2295290722
	// 1305938385386173474 2552847189736476416
	// 4 12345
	// 106 63
	// 74898 5247073869837260325
	// 142 6
	// 1 1 49809
	// [4294967295 18446744073709551615 18446744056529682435 3]
}
