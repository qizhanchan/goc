package sha1_test

import (
	"crypto/sha1"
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
	fmt.Printf("%x\n", sha1.Sum([]byte("These pretzels are making me thirsty.")))
	fmt.Printf("%x\n", sha1.Sum([]byte{}))
	fmt.Printf("%x\n", sha1.Sum([]byte("The quick brown fox jumps over the lazy dog")))
	var long [1000]byte
	for i := 0; i < len(long); i++ {
		long[i] = 'a' + byte(i%26)
	}
	for _, n := range []int{0, 1, 55, 56, 63, 64, 65, 119, 120, 1000} {
		fmt.Printf("%d %x\n", n, sha1.Sum(long[:n]))
	}
	big := bigData()
	fmt.Printf("big %x\n", sha1.Sum(big[:]))
	// Output:
	// 7a0f82aac45ddc67ac3652f01fb5f731ec8f64a6
	// da39a3ee5e6b4b0d3255bfef95601890afd80709
	// 2fd4e1c67a2d28fced849ee1bb76e7391b93eb12
	// 0 da39a3ee5e6b4b0d3255bfef95601890afd80709
	// 1 86f7e437faa5a7fce15d1ddcb9eaeaea377667b8
	// 55 a617d006d1ca12671785098a19a87fe58443bde9
	// 56 4ad5bb7ae3c4024768d364b77c52128ea3cffebe
	// 63 fc8a5ab77259625085ead3ec96515b3b8d933fad
	// 64 93249d4c2f8903ebf41ac358473148ae6ddd7042
	// 65 cf2a63cc308225cf07b498d2309a01dd0df52f67
	// 119 edd0f1133d0e4ca5f3e98bb7e0295f31d20d2cdb
	// 120 23a58eee587aa1f50d19a969ab36a3fe3e88c393
	// 1000 0c1e754ad8a0130e18bf2d3b0a57e29ad95e75cd
	// big 851fdf3d8887a685105659ca04852f6a07c82348
}

func ExampleNew() {
	h := sha1.New()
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
	// 23a0460e7502b89530b0e96340322f933b143f91
	// 01020323a0460e7502b89530b0e96340322f933b143f91
	// 20 64
	// da39a3ee5e6b4b0d3255bfef95601890afd80709
	// 1 82fee1b432ee0fe2c01e65f6abc0952e532761d5
	// 7 82fee1b432ee0fe2c01e65f6abc0952e532761d5
	// 64 82fee1b432ee0fe2c01e65f6abc0952e532761d5
	// 100 82fee1b432ee0fe2c01e65f6abc0952e532761d5
	// 4096 82fee1b432ee0fe2c01e65f6abc0952e532761d5
}

func Example_constants() {
	fmt.Println(sha1.Size, sha1.BlockSize)
	// Output:
	// 20 64
}

var sink byte

func BenchmarkSum1M(b *testing.B) {
	big := bigData()
	b.SetBytes(1 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := sha1.Sum(big[:])
		sink += s[0]
	}
}
