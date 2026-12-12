package fnv_test

import (
	"fmt"
	"hash"
	"hash/fnv"
)

func show(name string, h hash.Hash) {
	fmt.Println(name, h.Size(), h.BlockSize(), h.Sum([]byte{}))
}

func Example() {
	data := []byte("hello, gopher")
	h32 := fnv.New32()
	h32a := fnv.New32a()
	h64 := fnv.New64()
	h64a := fnv.New64a()
	h128 := fnv.New128()
	h128a := fnv.New128a()
	h32.Write(data)
	h32a.Write(data)
	h64.Write(data)
	h64a.Write(data)
	h128.Write(data[:5])
	h128.Write(data[5:])
	h128a.Write(data)
	fmt.Println(h32.Sum32(), h32a.Sum32(), h64.Sum64(), h64a.Sum64())
	show("32", h32)
	show("32a", h32a)
	show("64", h64)
	show("64a", h64a)
	show("128", h128)
	show("128a", h128a)
	h32.Reset()
	h32a.Reset()
	h64.Reset()
	h64a.Reset()
	h128.Reset()
	h128a.Reset()
	fmt.Println(h32.Sum32(), h32a.Sum32(), h64.Sum64(), h64a.Sum64(), h128.Sum([]byte{1}), h128a.Sum([]byte{}))

	big := make([]byte, 1<<20)
	for i := 0; i < len(big); i++ {
		big[i] = byte(i*131 + i>>8)
	}
	var s uint64
	for r := 0; r < 4; r++ {
		a := fnv.New64a()
		a.Write(big[:])
		s ^= a.Sum64()
		b := fnv.New32a()
		b.Write(big[:])
		s ^= uint64(b.Sum32())
	}
	c := fnv.New128a()
	c.Write(big[:])
	fmt.Println("big", s, c.Sum([]byte{}))
	// Output:
	// 1738852836 1302103542 9977931902130787396 15782497365376396790
	// 32 4 1 [103 164 201 228]
	// 32a 4 1 [77 156 133 246]
	// 64 8 1 [138 120 188 51 27 139 20 68]
	// 64a 8 1 [219 6 177 188 11 204 109 246]
	// 128 16 1 [198 251 221 107 228 46 114 61 53 185 116 196 31 153 84 124]
	// 128a 16 1 [226 125 238 145 78 10 23 157 87 228 53 103 34 227 33 214]
	// 2166136261 2166136261 14695981039346656037 14695981039346656037 [1 108 98 39 46 7 187 1 66 98 184 33 117 98 149 197 141] [108 98 39 46 7 187 1 66 98 184 33 117 98 149 197 141]
	// big 0 [118 246 155 186 99 166 149 172 109 216 16 146 195 70 197 141]
}
