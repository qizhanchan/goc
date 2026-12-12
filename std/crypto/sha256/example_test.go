package sha256_test

import (
	"crypto/sha256"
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

func ExampleSum256() {
	fmt.Printf("%x\n", sha256.Sum256([]byte("These pretzels are making me thirsty.")))
	fmt.Printf("%x\n", sha256.Sum256([]byte{}))
	fmt.Printf("%x\n", sha256.Sum256([]byte("The quick brown fox jumps over the lazy dog")))
	var long [1000]byte
	for i := 0; i < len(long); i++ {
		long[i] = 'a' + byte(i%26)
	}
	for _, n := range []int{0, 1, 55, 56, 63, 64, 65, 119, 120, 1000} {
		fmt.Printf("%d %x\n", n, sha256.Sum256(long[:n]))
	}
	big := bigData()
	fmt.Printf("big %x\n", sha256.Sum256(big[:]))
	// Output:
	// 86bda720f645a43e64f123e885577ab415d7146bf8fc7da3285ee5b99f52766f
	// e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855
	// d7a8fbb307d7809469ca9abcb0082e4f8d5651e46d3cdb762d02d0bf37c9e592
	// 0 e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855
	// 1 ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb
	// 55 595615dbe4f0f407ae397d08b4c2cb870cb9b0e11937416f950c5160acf9c005
	// 56 784f623b787495078e93ff28a25b581df0584055a7e71d8cd90c454716b92f51
	// 63 5ca3e1ef5207490eac01a795e5cc94d59582a5118bf9534665c8668d87aa647c
	// 64 2fcd5a0d60e4c941381fcc4e00a4bf8be422c3ddfafb93c809e8d1e2bfffae8e
	// 65 1b3cd1877ab2f2f19f7be001722554f336cb799df0329de0bb4c118dc6abc06d
	// 119 faef67da856d6fd9c8d12f9ed0a4fefd3cf0ce085ab43e2907418d457e3c354b
	// 120 c9512b08619c19fbb503c7da6b46ef20301e5f7a7a5f43989182398536f5c5c8
	// 1000 915e53a44c18b19bb06ba5b3f5fcaf1dc4651e8404c63425cfc6174e74659d87
	// big c5a21e51df649a4dac048e947d52ab1164616932732d122c8fc75e5955f0b589
}

func ExampleSum224() {
	fmt.Printf("%x\n", sha256.Sum224([]byte("These pretzels are making me thirsty.")))
	fmt.Printf("%x\n", sha256.Sum224([]byte{}))
	fmt.Printf("%x\n", sha256.Sum224([]byte("The quick brown fox jumps over the lazy dog")))
	var long [1000]byte
	for i := 0; i < len(long); i++ {
		long[i] = 'a' + byte(i%26)
	}
	for _, n := range []int{0, 1, 55, 56, 63, 64, 65, 119, 120, 1000} {
		fmt.Printf("%d %x\n", n, sha256.Sum224(long[:n]))
	}
	big := bigData()
	fmt.Printf("big %x\n", sha256.Sum224(big[:]))
	// Output:
	// f37ba2701f3dee0267d068e2a86b164a03c6a7d7c498fdb32b04f09b
	// d14a028c2a3a2bc9476102bb288234c415a2b01f828ea62ac5b3e42f
	// 730e109bd7a8a32b1cb9d9a09aa2325d2430587ddbc0c38bad911525
	// 0 d14a028c2a3a2bc9476102bb288234c415a2b01f828ea62ac5b3e42f
	// 1 abd37534c7d9a2efb9465de931cd7055ffdb8879563ae98078d6d6d5
	// 55 d8bc3e3c8ab46479dc7f07ae49ed03437f2ecbd68b6e108775630955
	// 56 23b7a31d360cab9330ff5e5ceff32b7969aa0344e4ce6a395ecd818e
	// 63 79d7cc0d4cf565768f8a9142b6ea0a6580f6e3bbe16b4a077fb3cc7c
	// 64 7c38c34076c3663c3641ebb2c0344882c30a90dfb66d1adfa4e91c7b
	// 65 24a8fc14cd9a86cbce9544526fa99fefb65b7d80e88756978c4c4e07
	// 119 247a58de1e26e439664fe9f09242bf1c70062dcdd7bbdc2e785d3e78
	// 120 e823adf1d9a492810a4e5762f3afcd2f0ffbb4a40cd0ea40f122984b
	// 1000 df5e539be56d25211942cad7cfad891996fbf363670a9de5ad6bae53
	// big 6f5383685db8ff18d9b48e02c4e0919ec5851989c21b717205ce3ca1
}

func ExampleNew() {
	h := sha256.New()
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
	// 903511ee2f32ce6f149bf29fb8fc07609571151e0a1d1c960d3f1f00ebee73b4
	// 010203903511ee2f32ce6f149bf29fb8fc07609571151e0a1d1c960d3f1f00ebee73b4
	// 32 64
	// e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855
	// 1 aca850e8f0cb41841cb8239336c12c96418420f5df17770097c94a3d612f9be4
	// 7 aca850e8f0cb41841cb8239336c12c96418420f5df17770097c94a3d612f9be4
	// 64 aca850e8f0cb41841cb8239336c12c96418420f5df17770097c94a3d612f9be4
	// 100 aca850e8f0cb41841cb8239336c12c96418420f5df17770097c94a3d612f9be4
	// 4096 aca850e8f0cb41841cb8239336c12c96418420f5df17770097c94a3d612f9be4
}

func ExampleNew224() {
	h := sha256.New224()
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
	// 69c990d1df6f0a5895cbdb73da21d639ee151966b1530f04b3b56e1d
	// 01020369c990d1df6f0a5895cbdb73da21d639ee151966b1530f04b3b56e1d
	// 28 64
	// d14a028c2a3a2bc9476102bb288234c415a2b01f828ea62ac5b3e42f
	// 1 8d261b4b2d8ae1ba6a50f46f0f0dd82439b0a95ac668a5d6e284caf7
	// 7 8d261b4b2d8ae1ba6a50f46f0f0dd82439b0a95ac668a5d6e284caf7
	// 64 8d261b4b2d8ae1ba6a50f46f0f0dd82439b0a95ac668a5d6e284caf7
	// 100 8d261b4b2d8ae1ba6a50f46f0f0dd82439b0a95ac668a5d6e284caf7
	// 4096 8d261b4b2d8ae1ba6a50f46f0f0dd82439b0a95ac668a5d6e284caf7
}

func Example_constants() {
	fmt.Println(sha256.Size, sha256.Size224, sha256.BlockSize)
	// Output:
	// 32 28 64
}

var sink byte

func BenchmarkSum2561M(b *testing.B) {
	big := bigData()
	b.SetBytes(1 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := sha256.Sum256(big[:])
		sink += s[0]
	}
}

func BenchmarkSum2241M(b *testing.B) {
	big := bigData()
	b.SetBytes(1 << 20)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := sha256.Sum224(big[:])
		sink += s[0]
	}
}
