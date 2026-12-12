package md5_test

import (
	"crypto/md5"
	"fmt"
	"hash"
	"testing"
)

func bigData() []byte {
	big := make([]byte, 1<<20)
	for i := 0; i < len(big); i++ {
		big[i] = byte(i*131 + i>>8)
	}
	return big
}

func show(h hash.Hash) {
	fmt.Println(h.Size(), h.BlockSize())
}

func ExampleSum() {
	data := []byte("These pretzels are making me thirsty.")
	fmt.Printf("%x\n", md5.Sum(data))
	fmt.Printf("%x\n", md5.Sum([]byte{}))
	fmt.Printf("%x\n", md5.Sum([]byte("The quick brown fox jumps over the lazy dog")))
	var long [1000]byte
	for i := 0; i < len(long); i++ {
		long[i] = 'a'
	}
	for _, n := range []int{55, 56, 63, 64, 65, 119, 120, 1000} {
		fmt.Printf("%d %x\n", n, md5.Sum(long[:n]))
	}
	big := bigData()
	fmt.Printf("big %x\n", md5.Sum(big[:]))
	fmt.Println(md5.Size, md5.BlockSize)
	// Output:
	// b0804ec967f48520697662a204f5fe72
	// d41d8cd98f00b204e9800998ecf8427e
	// 9e107d9d372bb6826bd81d3542a419d6
	// 55 ef1772b6dff9a122358552954ad0df65
	// 56 3b0c8ac703f828b04c6c197006d17218
	// 63 b06521f39153d618550606be297466d5
	// 64 014842d480b571495a4a0363793f7367
	// 65 c743a45e0d2e6a95cb859adae0248435
	// 119 8a7bd0732ed6a28ce75f6dabc90e1613
	// 120 5f61c0ccad4cac44c75ff505e1f1e537
	// 1000 cabe45dcc9ae5b66ba86600cca6b8ba8
	// big 0e80cd21dc2e8ce45aae042048745550
	// 16 64
}

func ExampleNew() {
	h := md5.New()
	h.Write([]byte("The fog is getting thicker!"))
	h.Write([]byte("And Leon's getting laaarger!"))
	fmt.Printf("%x\n", h.Sum(nil))
	fmt.Printf("%x\n", h.Sum([]byte{1, 2, 3}))
	show(h)
	h.Reset()
	fmt.Printf("%x\n", h.Sum(nil))
	// Writes of every size give the same digest as one Write.
	big := bigData()
	for _, step := range []int{1, 7, 64, 100, 4096} {
		h.Reset()
		for i := 0; i < 10000; i += step {
			end := i + step
			if end > 10000 {
				end = 10000
			}
			h.Write(big[i:end])
		}
		fmt.Printf("%d %x\n", step, h.Sum(nil))
	}
	// Output:
	// e2c569be17396eca2a2e3c11578123ed
	// 010203e2c569be17396eca2a2e3c11578123ed
	// 16 64
	// d41d8cd98f00b204e9800998ecf8427e
	// 1 a3a2fd93e51583c77eb36ba3aac20a91
	// 7 a3a2fd93e51583c77eb36ba3aac20a91
	// 64 a3a2fd93e51583c77eb36ba3aac20a91
	// 100 a3a2fd93e51583c77eb36ba3aac20a91
	// 4096 a3a2fd93e51583c77eb36ba3aac20a91
}

var sink byte

func BenchmarkSum1M(b *testing.B) {
	big := bigData()
	b.SetBytes(1 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := md5.Sum(big[:])
		sink += s[0]
	}
}
