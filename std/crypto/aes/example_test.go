package aes_test

import (
	"crypto/aes"
	"encoding/hex"
	"fmt"
	"testing"
)

func unhex(s string) []byte {
	b, _ := hex.DecodeString(s)
	return b
}

func ExampleNewCipher() {
	// FIPS-197 Appendix C vectors.
	pt := unhex("00112233445566778899aabbccddeeff")
	for _, k := range []string{
		"000102030405060708090a0b0c0d0e0f",
		"000102030405060708090a0b0c0d0e0f1011121314151617",
		"000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f",
	} {
		block, err := aes.NewCipher(unhex(k))
		if err != nil {
			panic(err)
		}
		ct := make([]byte, aes.BlockSize)
		block.Encrypt(ct, pt)
		back := make([]byte, aes.BlockSize)
		block.Decrypt(back, ct)
		fmt.Printf("%d %x %x\n", block.BlockSize(), ct, back)
	}
	// Longer buffers: only the first block is processed.
	block, _ := aes.NewCipher(unhex("2b7e151628aed2a6abf7158809cf4f3c"))
	dst := make([]byte, 20)
	block.Encrypt(dst, unhex("6bc1bee22e409f96e93d7e117393172a00000000"))
	fmt.Printf("%x\n", dst)
	// Output:
	// 16 69c4e0d86a7b0430d8cdb78070b4c55a 00112233445566778899aabbccddeeff
	// 16 dda97ca4864cdfe06eaf70a0ec0d7191 00112233445566778899aabbccddeeff
	// 16 8ea2b7ca516745bfeafc49904b496089 00112233445566778899aabbccddeeff
	// 3ad77bb40d7a3660a89ecaf32466ef9700000000
}

func ExampleKeySizeError() {
	for _, n := range []int{0, 1, 15, 17, 33} {
		_, err := aes.NewCipher(make([]byte, n))
		fmt.Println(err)
	}
	fmt.Println(aes.KeySizeError(7).Error())
	// Output:
	// crypto/aes: invalid key size 0
	// crypto/aes: invalid key size 1
	// crypto/aes: invalid key size 15
	// crypto/aes: invalid key size 17
	// crypto/aes: invalid key size 33
	// crypto/aes: invalid key size 7
}

var sink byte

func BenchmarkEncrypt(b *testing.B) {
	block, _ := aes.NewCipher(make([]byte, 16))
	buf := make([]byte, 16)
	out := make([]byte, 16)
	b.SetBytes(16)
	for i := 0; i < b.N; i++ {
		block.Encrypt(out, buf)
		sink += out[0]
	}
}
