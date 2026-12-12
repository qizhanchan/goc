package cipher_test

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/hex"
	"fmt"
	"testing"
)

var _ = bytes.Equal

func unhex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// NIST SP 800-38A test vectors.
const (
	key128 = "2b7e151628aed2a6abf7158809cf4f3c"
	key256 = "603deb1015ca71be2b73aef0857d77811f352c073b6108d72d9810a30914dff4"
	iv0    = "000102030405060708090a0b0c0d0e0f"
	ctrIV  = "f0f1f2f3f4f5f6f7f8f9fafbfcfdfeff"
	plain  = "6bc1bee22e409f96e93d7e117393172aae2d8a571e03ac9c9eb76fac45af8e5130c81c46a35ce411e5fbc1191a0a52eff69f2445df4f9b17ad2b417be66c3710"
)

func overhead(a cipher.AEAD) int { return a.Overhead() }

func modeBlockSize(m cipher.BlockMode) int { return m.BlockSize() }

func xorStream(s cipher.Stream, dst, src []byte) { s.XORKeyStream(dst, src) }

func ExampleNewGCM_decrypt() {
	key := unhex("6368616e676520746869732070617373776f726420746f206120736563726574")
	ciphertext := unhex("c3aaa29f002ca75870806e44086700f62ce4d43e902b3888e23ceff797a7a471")
	nonce := unhex("64a9433eae7ccceee2fc0eda")

	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err.Error())
	}
	aesgcm, err := cipher.NewGCM(block)
	if err != nil {
		panic(err.Error())
	}
	plaintext, err := aesgcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		panic(err.Error())
	}
	fmt.Printf("%s\n", plaintext)
	// Output:
	// exampleplaintext
}

func ExampleNewGCM() {
	// GCM spec test case 4 (AES-128, 60-byte plaintext, 20-byte AAD).
	key := unhex("feffe9928665731c6d6a8f9467308308")
	pt := unhex("d9313225f88406e5a55909c5aff5269a86a7a9531534f7da2e4c303d8a318a721c3c0c95956809532fcf0e2449a6b525b16aedf5aa0de657ba637b39")
	aad := unhex("feedfacedeadbeeffeedfacedeadbeefabaddad2")
	nonce := unhex("cafebabefacedbaddecaf888")
	block, _ := aes.NewCipher(key)
	g, err := cipher.NewGCM(block)
	fmt.Println(err, g.NonceSize(), g.Overhead(), overhead(g))
	ct := g.Seal(nil, nonce, pt, aad)
	fmt.Printf("%x\n", ct)
	ct2 := g.Seal([]byte("prefix"), nonce, pt[:17], nil)
	fmt.Printf("%x\n", ct2)
	out, err := g.Open(nil, nonce, ct, aad)
	fmt.Println(bytes.Equal(out, pt), err)
	out, err = g.Open([]byte("pre"), nonce, ct2[6:], nil)
	fmt.Printf("%q %v\n", out, err)
	// Tampering with the ciphertext, the tag or the AAD is detected.
	bad := bytes.Clone(ct)
	bad[0] ^= 1
	out, err = g.Open(nil, nonce, bad, aad)
	fmt.Println(len(out), err)
	_, err = g.Open(nil, nonce, ct, aad[1:])
	fmt.Println(err)
	_, err = g.Open(nil, nonce, ct[:10], aad)
	fmt.Println(err)
	// Empty plaintext: only the tag.
	fmt.Printf("%x\n", g.Seal(nil, nonce, nil, nil))
	// AES-256 (test case 16).
	block256, _ := aes.NewCipher(unhex("feffe9928665731c6d6a8f9467308308feffe9928665731c6d6a8f9467308308"))
	g256, _ := cipher.NewGCM(block256)
	fmt.Printf("%x\n", g256.Seal(nil, nonce, pt, aad))
	// Output:
	// <nil> 12 16 16
	// 42831ec2217774244b7221b784d0d49ce3aa212f2c02a4e035c17e2329aca12e21d514b25466931c7d8f6a5aac84aa051ba30b396a0aac973d58e0915bc94fbc3221a5db94fae95ae7121a47
	// 70726566697842831ec2217774244b7221b784d0d49ce33003fafd6f83f2f806accaf450867d71
	// true <nil>
	// "pre\xd912%\xf8\x84\x06\xe5\xa5Y\tů\xf5&\x9a\x86" <nil>
	// 0 cipher: message authentication failed
	// cipher: message authentication failed
	// cipher: message authentication failed
	// 3247184b3c4f69a44dbcd22887bbb418
	// 522dc1f099567d07f47f37a32a84427d643a8cdcbfe5c0c97598a2bd2555d1aa8cb08e48590dbb3da7b08b1056828838c5f61e6393ba7a0abcc9f66276fc6ece0f4e1768cddf8853bb2d551b
}

func ExampleNewGCMWithNonceSize() {
	key := unhex("feffe9928665731c6d6a8f9467308308")
	pt := unhex("d9313225f88406e5a55909c5aff5269a86a7a9531534f7da2e4c303d8a318a721c3c0c95956809532fcf0e2449a6b525b16aedf5aa0de657ba637b39")
	aad := unhex("feedfacedeadbeeffeedfacedeadbeefabaddad2")
	block, _ := aes.NewCipher(key)
	// Test case 5: 8-byte nonce.
	g8, err := cipher.NewGCMWithNonceSize(block, 8)
	fmt.Println(err, g8.NonceSize(), g8.Overhead())
	ct := g8.Seal(nil, unhex("cafebabefacedbad"), pt, aad)
	fmt.Printf("%x\n", ct)
	out, err := g8.Open(nil, unhex("cafebabefacedbad"), ct, aad)
	fmt.Println(bytes.Equal(out, pt), err)
	// Test case 6: 60-byte nonce.
	n60 := unhex("9313225df88406e555909c5aff5269aa6a7a9538534f7da1e4c303d2a318a728c3c0c95156809539fcf0e2429a6b525416aedbf5a0de6a57a637b39b")
	g60, _ := cipher.NewGCMWithNonceSize(block, 60)
	fmt.Printf("%x\n", g60.Seal(nil, n60, pt, aad))
	_, err = cipher.NewGCMWithNonceSize(block, 0)
	fmt.Println(err)
	// Output:
	// <nil> 8 16
	// 61353b4c2806934a777ff51fa22a4755699b2a714fcdc6f83766e5f97b6c742373806900e49f24b22b097544d4896b424989b5e1ebac0f07c23f45983612d2e79e3b0785561be14aaca2fccb
	// true <nil>
	// 8ce24998625615b603a033aca13fb894be9112a5c3a211a8ba262a3cca7e2ca701e4a9a4fba43c90ccdcb281d48c7c6fd62875d2aca417034c34aee5619cc5aefffe0bfa462af43c1699d050
	// cipher: the nonce can't have zero length
}

func ExampleNewGCMWithTagSize() {
	key := unhex("feffe9928665731c6d6a8f9467308308")
	nonce := unhex("cafebabefacedbaddecaf888")
	block, _ := aes.NewCipher(key)
	g, err := cipher.NewGCMWithTagSize(block, 12)
	fmt.Println(err, g.NonceSize(), g.Overhead())
	ct := g.Seal(nil, nonce, []byte("hello, gcm"), []byte("ad"))
	fmt.Printf("%x\n", ct)
	out, err := g.Open(nil, nonce, ct, []byte("ad"))
	fmt.Printf("%s %v\n", out, err)
	for _, n := range []int{11, 17} {
		_, err = cipher.NewGCMWithTagSize(block, n)
		fmt.Println(n, err)
	}
	// Output:
	// <nil> 12 12
	// f3d7408bb6df52a68d463d82d1a0be071d935fbd1896
	// hello, gcm <nil>
	// 11 cipher: incorrect tag size given to GCM
	// 17 cipher: incorrect tag size given to GCM
}

func ExampleNewGCMWithRandomNonce() {
	block, _ := aes.NewCipher(unhex(key128))
	g, err := cipher.NewGCMWithRandomNonce(block)
	fmt.Println(err, g.NonceSize(), g.Overhead())
	msg := []byte("random nonces are prepended")
	ct1 := g.Seal(nil, nil, msg, []byte("ad"))
	ct2 := g.Seal([]byte("xy"), nil, msg, []byte("ad"))
	fmt.Println(len(ct1), len(ct2), bytes.Equal(ct1, ct2[2:]))
	out, err := g.Open(nil, nil, ct1, []byte("ad"))
	fmt.Printf("%s %v\n", out, err)
	out, err = g.Open([]byte(">"), nil, ct2[2:], []byte("ad"))
	fmt.Printf("%s %v\n", out, err)
	_, err = g.Open(nil, nil, ct1, nil)
	fmt.Println(err)
	_, err = g.Open(nil, nil, ct1[:27], nil)
	fmt.Println(err)
	// Output:
	// <nil> 0 28
	// 55 57 false
	// random nonces are prepended <nil>
	// >random nonces are prepended <nil>
	// cipher: message authentication failed
	// cipher: message authentication failed
}

func ExampleNewCBCEncrypter() {
	block, _ := aes.NewCipher(unhex(key128))
	mode := cipher.NewCBCEncrypter(block, unhex(iv0))
	fmt.Println(mode.BlockSize(), modeBlockSize(mode))
	pt := unhex(plain)
	ct := make([]byte, len(pt))
	mode.CryptBlocks(ct, pt)
	fmt.Printf("%x\n", ct)
	// Chained calls continue where the previous one stopped.
	mode2 := cipher.NewCBCEncrypter(block, unhex(iv0))
	ct2 := make([]byte, len(pt))
	mode2.CryptBlocks(ct2[:16], pt[:16])
	mode2.CryptBlocks(ct2[16:], pt[16:])
	fmt.Println(bytes.Equal(ct, ct2))
	block256, _ := aes.NewCipher(unhex(key256))
	mode3 := cipher.NewCBCEncrypter(block256, unhex(iv0))
	mode3.CryptBlocks(ct, pt)
	fmt.Printf("%x\n", ct)
	// Output:
	// 16 16
	// 7649abac8119b246cee98e9b12e9197d5086cb9b507219ee95db113a917678b273bed6b8e3c1743b7116e69e222295163ff1caa1681fac09120eca307586e1a7
	// true
	// f58c4c04d6e5f1ba779eabfb5f7bfbd69cfc4e967edb808d679f777bc6702c7d39f23369a9d9bacfa530e26304231461b2eb05e2c39be9fcda6c19078c6a9d1b
}

func ExampleNewCBCDecrypter() {
	block, _ := aes.NewCipher(unhex(key128))
	ct := unhex("7649abac8119b246cee98e9b12e9197d5086cb9b507219ee95db113a917678b273bed6b8e3c1743b7116e69e222295163ff1caa1681fac09120eca307586e1a7")
	mode := cipher.NewCBCDecrypter(block, unhex(iv0))
	fmt.Println(mode.BlockSize())
	pt := make([]byte, len(ct))
	mode.CryptBlocks(pt[:32], ct[:32])
	mode.CryptBlocks(pt[32:], ct[32:])
	fmt.Printf("%x\n", pt)
	fmt.Println(hex.EncodeToString(pt) == plain)
	// Output:
	// 16
	// 6bc1bee22e409f96e93d7e117393172aae2d8a571e03ac9c9eb76fac45af8e5130c81c46a35ce411e5fbc1191a0a52eff69f2445df4f9b17ad2b417be66c3710
	// true
}

func ExampleNewCTR() {
	block, _ := aes.NewCipher(unhex(key128))
	stream := cipher.NewCTR(block, unhex(ctrIV))
	pt := unhex(plain)
	ct := make([]byte, len(pt))
	stream.XORKeyStream(ct, pt)
	fmt.Printf("%x\n", ct)
	// Uneven pieces give the same key stream.
	stream = cipher.NewCTR(block, unhex(ctrIV))
	out := make([]byte, len(ct))
	stream.XORKeyStream(out[:5], ct[:5])
	stream.XORKeyStream(out[5:21], ct[5:21])
	stream.XORKeyStream(out[21:], ct[21:])
	fmt.Println(bytes.Equal(out, pt))
	// The counter carries across bytes.
	stream = cipher.NewCTR(block, unhex("00000000000000000000ffffffffffff"))
	ks := make([]byte, 48)
	xorStream(stream, ks, make([]byte, 48))
	fmt.Printf("%x\n", ks)
	// Output:
	// 874d6191b620e3261bef6864990db6ce9806f66b7970fdff8617187bb9fffdff5ae4df3edbd5d35e5b4f09020db03eab1e031dda2fbe03d1792170a0f3009cee
	// true
	// b44aa18d2259b534bee0411220fb9cdfc6de42525f1066b665037f54f70109616d44481d7e23175f647d78a100bc3a16
}

func ExampleNewCFBEncrypter() {
	block, _ := aes.NewCipher(unhex(key128))
	stream := cipher.NewCFBEncrypter(block, unhex(iv0))
	pt := unhex(plain)
	ct := make([]byte, len(pt))
	stream.XORKeyStream(ct[:7], pt[:7])
	stream.XORKeyStream(ct[7:], pt[7:])
	fmt.Printf("%x\n", ct)
	// Output:
	// 3b3fd92eb72dad20333449f8e83cfb4ac8a64537a0b3a93fcde3cdad9f1ce58b26751f67a3cbb140b1808cf187a4f4dfc04b05357c5d1c0eeac4c66f9ff7f2e6
}

func ExampleNewCFBDecrypter() {
	block, _ := aes.NewCipher(unhex(key128))
	ct := unhex("3b3fd92eb72dad20333449f8e83cfb4ac8a64537a0b3a93fcde3cdad9f1ce58b26751f67a3cbb140b1808cf187a4f4dfc04b05357c5d1c0eeac4c66f9ff7f2e6")
	stream := cipher.NewCFBDecrypter(block, unhex(iv0))
	pt := make([]byte, len(ct))
	stream.XORKeyStream(pt[:20], ct[:20])
	stream.XORKeyStream(pt[20:], ct[20:])
	fmt.Println(hex.EncodeToString(pt) == plain)
	// Output:
	// true
}

func ExampleNewOFB() {
	block, _ := aes.NewCipher(unhex(key128))
	stream := cipher.NewOFB(block, unhex(iv0))
	pt := unhex(plain)
	ct := make([]byte, len(pt))
	stream.XORKeyStream(ct, pt)
	fmt.Printf("%x\n", ct)
	stream = cipher.NewOFB(block, unhex(iv0))
	out := make([]byte, len(ct))
	stream.XORKeyStream(out[:33], ct[:33])
	stream.XORKeyStream(out[33:], ct[33:])
	fmt.Println(bytes.Equal(out, pt))
	// Output:
	// 3b3fd92eb72dad20333449f8e83cfb4a7789508d16918f03f53c52dac54ed8259740051e9c5fecf64344f7a82260edcc304c6528f659c77866a510d9c1d6ae5e
	// true
}

func ExampleStreamReader() {
	block, _ := aes.NewCipher(unhex(key128))
	ct := unhex("874d6191b620e3261bef6864990db6ce9806f66b7970fdff8617187bb9fffdff5ae4df3edbd5d35e5b4f09020db03eab1e031dda2fbe03d1792170a0f3009cee")
	stream := cipher.NewCTR(block, unhex(ctrIV))
	src := bytes.NewReader(ct)
	reader := &cipher.StreamReader{S: stream, R: src}
	buf := make([]byte, 24)
	for {
		n, err := reader.Read(buf)
		if n > 0 {
			fmt.Printf("%d %x\n", n, buf[:n])
		}
		if err != nil {
			fmt.Println(err)
			break
		}
	}
	n, err := reader.R.Read(buf)
	fmt.Println(n, err)
	reader.S.XORKeyStream(buf[:4], []byte{0, 0, 0, 0})
	fmt.Printf("%x\n", buf[:4])
	// Output:
	// 24 6bc1bee22e409f96e93d7e117393172aae2d8a571e03ac9c
	// 24 9eb76fac45af8e5130c81c46a35ce411e5fbc1191a0a52ef
	// 16 f69f2445df4f9b17ad2b417be66c3710
	// EOF
	// 0 EOF
	// b00d47f8
}

func ExampleStreamWriter() {
	block, _ := aes.NewCipher(unhex(key128))
	stream := cipher.NewOFB(block, unhex(iv0))
	var out bytes.Buffer
	writer := &cipher.StreamWriter{S: stream, W: &out}
	n, err := writer.Write(unhex(plain)[:40])
	fmt.Println(n, err)
	n, err = writer.Write(unhex(plain)[40:])
	fmt.Println(n, err)
	fmt.Println(writer.Close(), writer.Err)
	ks := make([]byte, 4)
	writer.S.XORKeyStream(ks, []byte{1, 2, 3, 4})
	writer.W.Write(ks)
	fmt.Printf("%x\n", out.Bytes())
	// Output:
	// 40 <nil>
	// 24 <nil>
	// <nil> <nil>
	// 3b3fd92eb72dad20333449f8e83cfb4a7789508d16918f03f53c52dac54ed8259740051e9c5fecf64344f7a82260edcc304c6528f659c77866a510d9c1d6ae5e6b9899e6
}

var sink byte

func BenchmarkAESGCMSeal1K(b *testing.B) {
	key := make([]byte, 16)
	nonce := make([]byte, 12)
	msg := make([]byte, 1024)
	block, _ := aes.NewCipher(key)
	g, _ := cipher.NewGCM(block)
	b.SetBytes(1024)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out := g.Seal(nil, nonce, msg, nil)
		sink += out[0]
	}
}

func BenchmarkAESGCMOpen1K(b *testing.B) {
	key := make([]byte, 16)
	nonce := make([]byte, 12)
	msg := make([]byte, 1024)
	block, _ := aes.NewCipher(key)
	g, _ := cipher.NewGCM(block)
	ct := g.Seal(nil, nonce, msg, nil)
	b.SetBytes(1024)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		out, _ := g.Open(nil, nonce, ct, nil)
		sink += out[0]
	}
}

func BenchmarkAESCTR1K(b *testing.B) {
	key := make([]byte, 16)
	iv := make([]byte, 16)
	msg := make([]byte, 1024)
	out := make([]byte, 1024)
	block, _ := aes.NewCipher(key)
	s := cipher.NewCTR(block, iv)
	b.SetBytes(1024)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.XORKeyStream(out, msg)
		sink += out[0]
	}
}

func BenchmarkAESCBCEncrypt1K(b *testing.B) {
	key := make([]byte, 16)
	iv := make([]byte, 16)
	msg := make([]byte, 1024)
	out := make([]byte, 1024)
	block, _ := aes.NewCipher(key)
	m := cipher.NewCBCEncrypter(block, iv)
	b.SetBytes(1024)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.CryptBlocks(out, msg)
		sink += out[0]
	}
}
