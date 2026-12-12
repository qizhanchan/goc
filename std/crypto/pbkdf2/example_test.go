package pbkdf2_test

import (
	"crypto/pbkdf2"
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

// RFC 6070 test vectors (PBKDF2-HMAC-SHA1) and others.
func ExampleKey() {
	k, err := pbkdf2.Key(sha1.New, "password", []byte("salt"), 1, 20)
	fmt.Printf("%x %v\n", k, err)
	k, err = pbkdf2.Key(sha1.New, "password", []byte("salt"), 2, 20)
	fmt.Printf("%x %v\n", k, err)
	k, err = pbkdf2.Key(sha1.New, "password", []byte("salt"), 4096, 20)
	fmt.Printf("%x %v\n", k, err)
	k, err = pbkdf2.Key(sha1.New, "passwordPASSWORDpassword", []byte("saltSALTsaltSALTsaltSALTsaltSALTsalt"), 4096, 25)
	fmt.Printf("%x %v\n", k, err)
	k, err = pbkdf2.Key(sha1.New, "pass\x00word", []byte("sa\x00lt"), 4096, 16)
	fmt.Printf("%x %v\n", k, err)
	k, err = pbkdf2.Key(sha256.New, "password", []byte("salt"), 1000, 64)
	fmt.Printf("%x %v\n", k, err)
	k, err = pbkdf2.Key(sha512.New, "password", []byte("salt"), 10, 100)
	fmt.Printf("%x %v\n", k, err)
	k, err = pbkdf2.Key(newSHA3, "password", []byte("salt"), 3, 33)
	fmt.Printf("%x %v\n", k, err)
	k, err = pbkdf2.Key(sha256.New, "password", []byte("salt"), 1, 0)
	fmt.Println(len(k), err)
	k, err = pbkdf2.Key(sha256.New, "password", []byte("salt"), 1, -1)
	fmt.Println(len(k), err)
	// Output:
	// 0c60c80f961f0e71f3a9b524af6012062fe037a6 <nil>
	// ea6c014dc72d6f8ccd1ed92ace1d41f0d8de8957 <nil>
	// 4b007901b765489abead49d926f721d065a429c1 <nil>
	// 3d2eec4fe41c849b80c8d83662c0e44a8b291a964cf2f07038 <nil>
	// 56fa6aa75548099dcc37d7f03425e0c3 <nil>
	// 632c2812e46d4604102ba7618e9d6d7d2f8128f6266b4a03264d2a0460b7dcb388b3b1131f741bcbeb02541c8c2e97bd8bed62ab6425542e45512b7312f440eb <nil>
	// ded5fd36ace28019108070acb5acc9db892eb04230f71ecda77c0dbf97e38a8dd7cd384c0b3a5a903fa8137516563d12c6666db019ef7781ef996b4fcd6b62caa1f61ea7c9b8a54e67973b30014c3a33d9f7a38c63bd268de6432eebc086b969b7051052 <nil>
	// 6677065466c97fdef1c15ae8d95020ca948334f53eceeafc6115ddf405f6d6a4f7 <nil>
	// 0 pbkdf2: keyLength must be larger than 0
	// 0 pbkdf2: keyLength must be larger than 0
}

var sink byte

func BenchmarkKeySHA256_1000(b *testing.B) {
	salt := make([]byte, 16)
	for i := 0; i < b.N; i++ {
		k, _ := pbkdf2.Key(sha256.New, "password", salt[:], 1000, 32)
		sink += k[0]
	}
}
