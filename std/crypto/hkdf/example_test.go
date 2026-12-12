package hkdf_test

import (
	"crypto/hkdf"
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

func unhex(s string) []byte {
	//goc: func unhex(s string) Vec[byte] {
	out := make([]byte, len(s)/2)
	for i := 0; i < len(out); i++ {
		out[i] = digit(s[2*i])<<4 | digit(s[2*i+1])
	}
	return out
}

func digit(c byte) byte {
	if c >= 'a' {
		return c - 'a' + 10
	}
	return c - '0'
}

// RFC 5869 test cases 1-3.
func ExampleKey() {
	ikm := unhex("0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b0b")
	salt := unhex("000102030405060708090a0b0c")
	info := string(unhex("f0f1f2f3f4f5f6f7f8f9"))
	//goc: info := string(unhex("f0f1f2f3f4f5f6f7f8f9")[:])
	key, err := hkdf.Key(sha256.New, ikm[:], salt[:], info, 42)
	fmt.Printf("%x %v\n", key, err)

	prk, err := hkdf.Extract(sha256.New, ikm[:], salt[:])
	fmt.Printf("%x %v\n", prk, err)
	okm, err := hkdf.Expand(sha256.New, prk[:], info, 42)
	fmt.Printf("%x %v\n", okm, err)

	// Test case 3: no salt, no info.
	key, err = hkdf.Key(sha256.New, ikm[:], nil, "", 42)
	//goc: key, err = hkdf.Key(sha256.New, ikm[:], []const byte{}, "", 42)
	fmt.Printf("%x %v\n", key, err)

	long := make([]byte, 80)
	for i := 0; i < len(long); i++ {
		long[i] = byte(i)
	}
	key, err = hkdf.Key(sha256.New, long[:], long[:40], "context", 82)
	fmt.Printf("%x %v\n", key, err)
	key, err = hkdf.Key(sha1.New, long[:], long[:40], "context", 50)
	fmt.Printf("%x %v\n", key, err)
	key, err = hkdf.Key(sha512.New, long[:], long[:40], "context", 100)
	fmt.Printf("%x %v\n", key, err)
	key, err = hkdf.Key(newSHA3, long[:], long[:40], "context", 33)
	fmt.Printf("%x %v\n", key, err)
	fmt.Println(len(key))

	key, err = hkdf.Key(sha256.New, long[:], nil, "", 255*32)
	//goc: key, err = hkdf.Key(sha256.New, long[:], []const byte{}, "", 255*32)
	fmt.Println(len(key), err, key[255*32-4:])
	key, err = hkdf.Key(sha256.New, long[:], nil, "", 255*32+1)
	//goc: key, err = hkdf.Key(sha256.New, long[:], []const byte{}, "", 255*32+1)
	fmt.Println(len(key), err)
	okm, err = hkdf.Expand(sha256.New, prk[:], "", 255*32+1)
	fmt.Println(len(okm), err)
	// Output:
	// 3cb25f25faacd57a90434f64d0362f2a2d2d0a90cf1a5a4c5db02d56ecc4c5bf34007208d5b887185865 <nil>
	// 077709362c2e32df0ddc3f0dc47bba6390b6c73bb50f9c3122ec844ad7c2b3e5 <nil>
	// 3cb25f25faacd57a90434f64d0362f2a2d2d0a90cf1a5a4c5db02d56ecc4c5bf34007208d5b887185865 <nil>
	// 8da4e775a563c18f715f802a063c5a31b8a11f5c5ee1879ec3454e5f3c738d2d9d201395faa4b61a96c8 <nil>
	// 2cfc896ed460a91f3606a5016127d7ae9deb0f4c502adda95bd0b0f0b5a13efbbe72ffd13b2604669ce8a88f3f76eed9b6146a66959df37cda5cd902fad11d9cc9c167317ae12b13f83b8b07bbd38bcfec86 <nil>
	// 11bf5193a2e199095446e4be2942226b74a989e61b9d3a5297253f1d715b8a52b49dad20866c04a8f68d034b1fde13ad7808 <nil>
	// fccc23a493fcd62b53a8c0e9f8ca206e75330e5f1616776259da05773d2e025bc27cfc8456ce6bee3b0b8b8a8885abcf5b128deb646f6585847dc49beeb021b9fc5cb58d5635f525d65abeeea37b641610ddb6048b914c14fa1707997ba26d3a2d2ceffe <nil>
	// 59cbf133b8a290a2e021f556bea2c6c7241ad6b08b295561b4e80f5abb8c4172cf <nil>
	// 33
	// 8160 <nil> [103 180 36 37]
	// 0 hkdf: requested key length too large
	// 0 hkdf: requested key length too large
}

var sink byte

func BenchmarkKeySHA256(b *testing.B) {
	secret := make([]byte, 32)
	salt := make([]byte, 16)
	for i := 0; i < b.N; i++ {
		k, _ := hkdf.Key(sha256.New, secret[:], salt[:], "bench", 64)
		sink += k[0]
	}
}
