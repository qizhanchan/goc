package adler32_test

import (
	"fmt"
	"hash/adler32"
)

func Example() {
	fmt.Println(adler32.Size)
	for _, s := range []string{"", "a", "abc", "Wikipedia", "The quick brown fox jumps over the lazy dog"} {
		fmt.Println(s, adler32.Checksum([]byte(s)))
	}
	h := adler32.New()
	h.Write([]byte("Wiki"))
	h.Write([]byte("pedia"))
	fmt.Println(h.Sum32(), h.Size(), h.BlockSize(), h.Sum([]byte{7}))
	h.Reset()
	fmt.Println(h.Sum32())

	big := make([]byte, 1<<20)
	for i := 0; i < len(big); i++ {
		big[i] = byte(i*131 + i>>8)
	}
	var s uint32
	for r := 0; r < 8; r++ {
		s ^= adler32.Checksum(big[r:])
	}
	ff := make([]byte, 100000)
	for i := 0; i < len(ff); i++ {
		ff[i] = 0xff
	}
	fmt.Println("big", s, adler32.Checksum(ff[:]))
	// Output:
	// 4
	//  1
	// a 6422626
	// abc 38600999
	// Wikipedia 300286872
	// The quick brown fox jumps over the lazy dog 1541148634
	// 300286872 4 4 [7 17 230 3 152]
	// 1
	// big 1863581708 345649196
}
