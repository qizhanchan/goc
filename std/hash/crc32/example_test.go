package crc32_test

import (
	"fmt"
	"hash"
	"hash/crc32"
)

func useHash(h hash.Hash32) {
	fmt.Println(h.Size(), h.BlockSize(), h.Sum32(), h.Sum([]byte{0xaa}))
}

func Example() {
	data := []byte("The quick brown fox jumps over the lazy dog")
	fmt.Println(crc32.Size, crc32.IEEE, crc32.Castagnoli, crc32.Koopman)
	fmt.Println(crc32.ChecksumIEEE(data), crc32.ChecksumIEEE([]byte{}), crc32.ChecksumIEEE([]byte("a")))
	ieee := crc32.IEEETable
	fmt.Println(ieee[1], ieee[255], crc32.Checksum(data, ieee))
	var cast *crc32.Table = crc32.MakeTable(crc32.Castagnoli)
	koop := crc32.MakeTable(crc32.Koopman)
	ie2 := crc32.MakeTable(crc32.IEEE)
	fmt.Println(crc32.Checksum(data, cast), crc32.Checksum(data, koop), crc32.Checksum(data, ie2))
	c := crc32.Update(0, cast, data[:10])
	c = crc32.Update(c, cast, data[10:])
	fmt.Println(c)

	h := crc32.NewIEEE()
	h.Write(data[:7])
	h.Write(data[7:])
	useHash(h)
	h.Reset()
	fmt.Println(h.Sum32())
	hk := crc32.New(koop)
	hk.Write(data)
	fmt.Println(hk.Sum32(), hk.Sum([]byte{}))

	big := make([]byte, 1<<20)
	for i := 0; i < len(big); i++ {
		big[i] = byte(i*131 + i>>8)
	}
	var s uint32
	for r := 0; r < 8; r++ {
		s ^= crc32.ChecksumIEEE(big[:])
		s ^= crc32.Checksum(big[:], cast)
	}
	s ^= crc32.Checksum(big[:], koop)
	fmt.Println("big", s)
	// Output:
	// 4 3988292384 2197175160 3945912366
	// 1095738169 0 3904355907
	// 1996959894 755167117 1095738169
	// 576848900 3760315280 1095738169
	// 576848900
	// 4 1 1095738169 [170 65 79 163 57]
	// 0
	// 3760315280 [224 33 219 144]
	// big 4264846906
}
