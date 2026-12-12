package rc4_test

import (
	"crypto/rc4"
	"fmt"
	"testing"
)

func ExampleNewCipher() {
	// Test vectors from Wikipedia.
	for _, kv := range [][2]string{{"Key", "Plaintext"}, {"Wiki", "pedia"}, {"Secret", "Attack at dawn"}} {
		c, err := rc4.NewCipher([]byte(kv[0]))
		if err != nil {
			panic(err)
		}
		out := make([]byte, len(kv[1]))
		c.XORKeyStream(out, []byte(kv[1]))
		fmt.Printf("%x\n", out)
	}
	// The key stream continues across calls; decryption is the same operation.
	c, _ := rc4.NewCipher([]byte("Secret"))
	ct := make([]byte, 14)
	c.XORKeyStream(ct[:5], []byte("Attac"))
	c.XORKeyStream(ct[5:], []byte("k at dawn"))
	d, _ := rc4.NewCipher([]byte("Secret"))
	pt := make([]byte, 14)
	d.XORKeyStream(pt, ct)
	fmt.Printf("%x %s\n", ct, pt)
	c.XORKeyStream(ct, []byte{})
	long := make([]byte, 256)
	for i := range long {
		long[i] = byte(i)
	}
	e, _ := rc4.NewCipher(long)
	ks := make([]byte, 16)
	e.XORKeyStream(ks, make([]byte, 16))
	fmt.Printf("%x\n", ks)
	for _, n := range []int{0, 257} {
		_, err := rc4.NewCipher(make([]byte, n))
		fmt.Println(err)
	}
	fmt.Println(rc4.KeySizeError(300).Error())
	// Output:
	// bbf316e8d940af0ad3
	// 1021bf0420
	// 45a01f645fc35b383552544b9bf5
	// 45a01f645fc35b383552544b9bf5 Attack at dawn
	// 5e2eb7b20d86864f73d39dd95c5a1525
	// crypto/rc4: invalid key size 0
	// crypto/rc4: invalid key size 257
	// crypto/rc4: invalid key size 300
}

func ExampleCipher_Reset() {
	var c *rc4.Cipher
	c, _ = rc4.NewCipher([]byte("Key"))
	c.Reset()
	out := make([]byte, 8)
	c.XORKeyStream(out, []byte("abcdefgh"))
	fmt.Printf("%x\n", out)
	// Output:
	// 6162636465666768
}

var sink byte

func BenchmarkRC4_1K(b *testing.B) {
	c, _ := rc4.NewCipher([]byte("benchmark key"))
	src := make([]byte, 1024)
	dst := make([]byte, 1024)
	b.SetBytes(1024)
	for i := 0; i < b.N; i++ {
		c.XORKeyStream(dst, src)
		sink += dst[0]
	}
}
