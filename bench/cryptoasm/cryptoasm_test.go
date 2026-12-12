package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"hash/crc32"
	"testing"
)

func buf(n int) []byte {
	b := make([]byte, n)
	for i := 0; i < n; i++ {
		b[i] = byte(i*131 + 7)
	}
	return b
}

var sink uint32

func BenchmarkSHA256_1K(b *testing.B) {
	data := buf(1024)
	b.SetBytes(1024)
	for i := 0; i < b.N; i++ {
		s := sha256.Sum256(data)
		sink += uint32(s[0])
	}
}

func BenchmarkSHA256_8K(b *testing.B) {
	data := buf(8192)
	b.SetBytes(8192)
	for i := 0; i < b.N; i++ {
		s := sha256.Sum256(data)
		sink += uint32(s[0])
	}
}

func BenchmarkCRC32IEEE_8K(b *testing.B) {
	data := buf(8192)
	b.SetBytes(8192)
	for i := 0; i < b.N; i++ {
		sink += crc32.ChecksumIEEE(data)
	}
}

func BenchmarkCRC32C_8K(b *testing.B) {
	data := buf(8192)
	tab := crc32.MakeTable(crc32.Castagnoli)
	b.SetBytes(8192)
	for i := 0; i < b.N; i++ {
		sink += crc32.Update(0, tab, data)
	}
}

func BenchmarkAES128Block(b *testing.B) {
	c, _ := aes.NewCipher(buf(16))
	src := buf(16)
	dst := buf(16)
	b.SetBytes(16)
	for i := 0; i < b.N; i++ {
		c.Encrypt(dst, src)
	}
	sink += uint32(dst[0])
}

func BenchmarkAES128GCMSeal_8K(b *testing.B) {
	c, _ := aes.NewCipher(buf(16))
	g, _ := cipher.NewGCM(c)
	nonce := buf(12)
	data := buf(8192)
	b.SetBytes(8192)
	for i := 0; i < b.N; i++ {
		out := g.Seal(nil, nonce, data, nil)
		sink += uint32(out[0])
	}
}

func BenchmarkAES128GCMOpen_8K(b *testing.B) {
	c, _ := aes.NewCipher(buf(16))
	g, _ := cipher.NewGCM(c)
	nonce := buf(12)
	sealed := g.Seal(nil, nonce, buf(8192), nil)
	b.SetBytes(8192)
	for i := 0; i < b.N; i++ {
		out, err := g.Open(nil, nonce, sealed, nil)
		if err != nil {
			panic(err)
		}
		sink += uint32(out[0])
	}
}
