package crc64_test

import (
	"fmt"
	"hash"
	"hash/crc64"
)

func useHash(h hash.Hash64) {
	fmt.Println(h.Size(), h.BlockSize(), h.Sum64(), h.Sum([]byte{0xaa}))
}

func Example() {
	data := []byte("The quick brown fox jumps over the lazy dog, again and again and again!")
	fmt.Println(crc64.Size, uint64(crc64.ISO), uint64(crc64.ECMA))
	var iso *crc64.Table = crc64.MakeTable(crc64.ISO)
	ecma := crc64.MakeTable(crc64.ECMA)
	other := crc64.MakeTable(0x95AC9329AC4BC9B5)
	fmt.Println(iso[1], ecma[255], other[7])
	fmt.Println(crc64.Checksum(data, iso), crc64.Checksum(data, ecma), crc64.Checksum(data, other), crc64.Checksum([]byte{}, ecma))
	c := crc64.Update(0, ecma, data[:10])
	c = crc64.Update(c, ecma, data[10:])
	fmt.Println(c)

	h := crc64.New(ecma)
	h.Write(data[:7])
	h.Write(data[7:])
	useHash(h)
	h.Reset()
	fmt.Println(h.Sum64())
	ho := crc64.New(other)
	ho.Write(data)
	fmt.Println(ho.Sum64(), ho.Sum([]byte{}))

	big := make([]byte, 1<<20)
	for i := 0; i < len(big); i++ {
		big[i] = byte(i*131 + i>>8)
	}
	var s uint64
	for r := 0; r < 8; r++ {
		s ^= crc64.Checksum(big[:], ecma)
		s ^= crc64.Checksum(big[:], iso)
	}
	s ^= crc64.Checksum(big[:], other)
	fmt.Println("big", s)
	// Output:
	// 8 15564440312192434176 14514072000185962306
	// 121597189939003392 16189773752444600153 5715195658523061508
	// 10379542792486906112 4074520915632394572 7516223292918551693 0
	// 4074520915632394572
	// 8 1 4074520915632394572 [170 56 139 155 47 94 43 17 76]
	// 0
	// 7516223292918551693 [104 78 253 67 34 237 84 141]
	// big 7718020989114373945
}
