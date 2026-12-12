package des_test

import (
	"crypto/cipher"
	"crypto/des"
	"encoding/hex"
	"fmt"
	"testing"
)

func unhex(s string) []byte {
	b, _ := hex.DecodeString(s)
	return b
}

var _ = cipher.NewCBCEncrypter

func ExampleNewCipher() {
	block, err := des.NewCipher(unhex("133457799bbcdff1"))
	fmt.Println(err, block.BlockSize(), des.BlockSize)
	ct := make([]byte, 8)
	block.Encrypt(ct, unhex("0123456789abcdef"))
	pt := make([]byte, 8)
	block.Decrypt(pt, ct)
	fmt.Printf("%x %x\n", ct, pt)
	for _, k := range []string{"0000000000000000", "ffffffffffffffff", "0123456789abcdef", "fedcba9876543210"} {
		b, _ := des.NewCipher(unhex(k))
		b.Encrypt(ct, unhex("0011223344556677"))
		fmt.Printf("%s %x\n", k, ct)
	}
	// DES in CBC mode through the cipher.Block interface.
	mode := cipher.NewCBCEncrypter(block, unhex("1234567890abcdef"))
	msg := []byte("Now is the time for all ")
	out := make([]byte, len(msg))
	mode.CryptBlocks(out, msg)
	fmt.Printf("%d %x\n", mode.BlockSize(), out)
	// GCM needs a 128-bit block.
	_, err = cipher.NewGCM(block)
	fmt.Println(err)
	// Output:
	// <nil> 8 8
	// 85e813540f0ab405 0123456789abcdef
	// 0000000000000000 74f4ae777aa431e8
	// ffffffffffffffff 8f463c6a97a18276
	// 0123456789abcdef cadb6782ee2b4823
	// fedcba9876543210 0998caaadae55db4
	// 8 c363c8b3565c0e19a531404ecf092c12ca9543be7f2033c4
	// cipher: NewGCM requires 128-bit block cipher
}

func ExampleNewTripleDESCipher() {
	// NewTripleDESCipher can also be used when EDE2 is required by
	// duplicating the first 8 bytes of the 16-byte key.
	ede2Key := []byte("example key 1234")

	var tripleDESKey []byte
	tripleDESKey = append(tripleDESKey, ede2Key[:16]...)
	tripleDESKey = append(tripleDESKey, ede2Key[:8]...)

	block, err := des.NewTripleDESCipher(tripleDESKey)
	fmt.Println(err, block.BlockSize())
	ct := make([]byte, 8)
	block.Encrypt(ct, []byte("plaintxt"))
	pt := make([]byte, 8)
	block.Decrypt(pt, ct)
	fmt.Printf("%x %s\n", ct, pt)
	b3, _ := des.NewTripleDESCipher(unhex("0123456789abcdef23456789abcdef01456789abcdef0123"))
	b3.Encrypt(ct, []byte("The qufc"))
	fmt.Printf("%x\n", ct)
	// Output:
	// <nil> 8
	// 7a5134c09af4c304 plaintxt
	// a826fd8ce53b855f
}

func ExampleKeySizeError() {
	for _, n := range []int{0, 7, 9, 16} {
		_, err := des.NewCipher(make([]byte, n))
		_, err3 := des.NewTripleDESCipher(make([]byte, n))
		fmt.Println(err, "|", err3)
	}
	fmt.Println(des.KeySizeError(3).Error())
	// Output:
	// crypto/des: invalid key size 0 | crypto/des: invalid key size 0
	// crypto/des: invalid key size 7 | crypto/des: invalid key size 7
	// crypto/des: invalid key size 9 | crypto/des: invalid key size 9
	// crypto/des: invalid key size 16 | crypto/des: invalid key size 16
	// crypto/des: invalid key size 3
}

var sink byte

func BenchmarkEncrypt(b *testing.B) {
	block, _ := des.NewCipher(make([]byte, 8))
	src := make([]byte, 8)
	dst := make([]byte, 8)
	b.SetBytes(8)
	for i := 0; i < b.N; i++ {
		block.Encrypt(dst, src)
		sink += dst[0]
	}
}
