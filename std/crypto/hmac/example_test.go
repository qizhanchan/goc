package hmac_test

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
	"fmt"
	"hash"
	"testing"
)

func newSHA3() hash.Hash {
	//goc: func newSHA3() Box[hash.Hash] {
	return sha3.New256()
	//goc: var b Box[hash.Hash] = sha3.New256()
	//goc-add: return b
}

func mac(h func() hash.Hash, key []byte, msg []byte) []byte {
	//goc: func mac(h func() Box[hash.Hash], key []const byte, msg []const byte) Vec[byte] {
	m := hmac.New(h, key)
	m.Write(msg)
	return m.Sum(nil)
}

func ExampleNew() {
	key := []byte("key")
	msg := []byte("The quick brown fox jumps over the lazy dog")
	fmt.Printf("%x\n", mac(md5.New, key, msg))
	fmt.Printf("%x\n", mac(sha1.New, key, msg))
	fmt.Printf("%x\n", mac(sha256.New, key, msg))
	fmt.Printf("%x\n", mac(sha256.New224, key, msg))
	fmt.Printf("%x\n", mac(sha512.New, key, msg))
	fmt.Printf("%x\n", mac(sha512.New384, key, msg))
	fmt.Printf("%x\n", mac(newSHA3, key, msg))
	fmt.Printf("%x\n", mac(sha256.New, []byte{}, []byte{}))

	// Keys longer than the block size are hashed first.
	long := make([]byte, 200)
	for i := 0; i < len(long); i++ {
		long[i] = byte(i)
	}
	fmt.Printf("%x\n", mac(sha256.New, long[:64], msg))
	fmt.Printf("%x\n", mac(sha256.New, long[:65], msg))
	fmt.Printf("%x\n", mac(sha512.New, long[:200], msg))
	fmt.Printf("%x\n", mac(newSHA3, long[:137], msg))

	m := hmac.New(sha256.New, key)
	fmt.Println(m.Size(), m.BlockSize())
	m.Write(msg[:10])
	m.Write(msg[10:])
	fmt.Printf("%x\n", m.Sum([]byte{1, 2}))
	// Sum does not change the state.
	m.Write([]byte("!"))
	fmt.Printf("%x\n", m.Sum(nil))
	m.Reset()
	m.Write(msg)
	fmt.Printf("%x\n", m.Sum(nil))
	// Output:
	// 80070713463e7749b90c2dc24911e275
	// de7c9b85b8b78aa6bc8a7a36f70a90701c9db4d9
	// f7bc83f430538424b13298e6aa6fb143ef4d59a14946175997479dbc2d1a3cd8
	// 88ff8b54675d39b8f72322e65ff945c52d96379988ada25639747e69
	// b42af09057bac1e2d41708e48a902e09b5ff7f12ab428a4fe86653c73dd248fb82f948a549f7b791a5b41915ee4d1ec3935357e4e2317250d0372afa2ebeeb3a
	// d7f4727e2c0b39ae0f1e40cc96f60242d5b7801841cea6fc592c5d3e1ae50700582a96cf35e1e554995fe4e03381c237
	// 8c6e0683409427f8931711b10ca92a506eb1fafa48fadd66d76126f47ac2c333
	// b613679a0814d9ec772f95d778c35fc5ff1697c493715653c6c712144292c5ad
	// 4903b1fc9f41bc1abe3ff7119c4e523b91288b11c03dab1e975816150df38144
	// 8e94e45cd66c660f34f8600065afcf80fe2ef70df6c16b95101753a6e1aab94a
	// 35c1cc9d221994b5f6fef4cb786d1b2fa9ce383560fa6ee7080ad0801400bf1e49201749ec16c8dd454458a46e62ef609b2602ebf35b9ff37c00867b9bbea0ed
	// 099942dec174b865cbfb594879c03c4f25d8e8af774e6bd28e211b42e7645a89
	// 32 64
	// 0102f7bc83f430538424b13298e6aa6fb143ef4d59a14946175997479dbc2d1a3cd8
	// 9b7caf9558a83c679a3925651f1cbac973aee3daa45dac6248240b8581d48fa3
	// f7bc83f430538424b13298e6aa6fb143ef4d59a14946175997479dbc2d1a3cd8
}

func ExampleEqual() {
	key := []byte("secret")
	a := mac(sha256.New, key, []byte("message"))
	b := mac(sha256.New, key, []byte("message"))
	c := mac(sha256.New, key, []byte("messagf"))
	fmt.Println(hmac.Equal(a[:], b[:]), hmac.Equal(a[:], c[:]), hmac.Equal(a[:], a[:16]))
	d := mac(sha1.New, key, []byte("message"))
	e := mac(sha512.New512_256, key, []byte("message"))
	f := mac(md5.New, key, []byte("message"))
	fmt.Println(hmac.Equal(a[:], d[:]), hmac.Equal(a[:], e[:]), hmac.Equal(e[:], e[:]), hmac.Equal(f[:], f[:]))
	// Output:
	// true false false
	// false false true true
}

var sink byte

func BenchmarkHMACSHA256_1K(b *testing.B) {
	key := make([]byte, 32)
	msg := make([]byte, 1024)
	m := hmac.New(sha256.New, key[:])
	b.SetBytes(1024)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.Reset()
		m.Write(msg[:])
		s := m.Sum(nil)
		sink += s[0]
	}
}
