package ecdh_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"testing"
)

func unhex(s string) []byte {
	b, _ := hex.DecodeString(s)
	return b
}

var _ = rand.Reader

func pubHex(k *ecdh.PublicKey) string { return hex.EncodeToString(k.Bytes()) }

func privHex(k *ecdh.PrivateKey) string { return hex.EncodeToString(k.Bytes()) }

func ExampleX25519() {
	// RFC 7748, Section 6.1.
	c := ecdh.X25519()
	fmt.Println(c)
	alice, err := c.NewPrivateKey(unhex("77076d0a7318a57d3c16c17251b26645df4c2f87ebc0992ab177fba51db92c2a"))
	fmt.Println(err)
	fmt.Printf("%x\n", alice.PublicKey().Bytes())
	bob, _ := c.NewPrivateKey(unhex("5dab087e624a8a4b79e17f8b83800ee66f3bb1292618b6fd1c2f8b27ff88e0eb"))
	fmt.Printf("%x\n", bob.PublicKey().Bytes())
	s1, err1 := alice.ECDH(bob.PublicKey())
	s2, err2 := bob.ECDH(alice.PublicKey())
	fmt.Printf("%x %v\n%x %v\n", s1, err1, s2, err2)
	fmt.Printf("%x\n", alice.Bytes())
	fmt.Println(pubHex(bob.PublicKey()), privHex(bob))
	fmt.Println(alice.Curve() == ecdh.X25519(), alice.PublicKey().Curve() == ecdh.P256())
	// Errors.
	_, err = c.NewPrivateKey(make([]byte, 31))
	fmt.Println(err)
	_, err = c.NewPublicKey(make([]byte, 33))
	fmt.Println(err)
	zero, err := c.NewPublicKey(make([]byte, 32))
	fmt.Println(err)
	_, err = alice.ECDH(zero)
	fmt.Println(err)
	// Output:
	// X25519
	// <nil>
	// 8520f0098930a754748b7ddcb43ef75a0dbf3a0d26381af4eba4a98eaa9b4e6a
	// de9edb7d7b7dc1b4d35b61c2ece435373f8343c85b78674dadfc7e146f882b4f
	// 4a5d9d5ba4ce2de1728e3bf480350f25e07e21c947d19e3376f09b3c1e161742 <nil>
	// 4a5d9d5ba4ce2de1728e3bf480350f25e07e21c947d19e3376f09b3c1e161742 <nil>
	// 77076d0a7318a57d3c16c17251b26645df4c2f87ebc0992ab177fba51db92c2a
	// de9edb7d7b7dc1b4d35b61c2ece435373f8343c85b78674dadfc7e146f882b4f 5dab087e624a8a4b79e17f8b83800ee66f3bb1292618b6fd1c2f8b27ff88e0eb
	// true false
	// crypto/ecdh: invalid private key size
	// crypto/ecdh: invalid public key
	// <nil>
	// crypto/ecdh: bad X25519 remote ECDH input: low order point
}

func ExampleP256() {
	for _, c := range []ecdh.Curve{ecdh.P256(), ecdh.P384(), ecdh.P521()} {
		fmt.Println(c)
		n := 32
		if c == ecdh.P384() {
			n = 48
		} else if c == ecdh.P521() {
			n = 66
		}
		a := make([]byte, n)
		b := make([]byte, n)
		for i := range a {
			a[i] = byte(i + 1)
			b[i] = byte(3 * i)
		}
		alice, err := c.NewPrivateKey(a)
		fmt.Println(err)
		bob, _ := c.NewPrivateKey(b)
		fmt.Printf("%x\n", alice.PublicKey().Bytes())
		s1, err1 := alice.ECDH(bob.PublicKey())
		s2, _ := bob.ECDH(alice.PublicKey())
		fmt.Printf("%x %v %v\n", s1, err1, hex.EncodeToString(s1) == hex.EncodeToString(s2))
		pub, err := c.NewPublicKey(bob.PublicKey().Bytes())
		fmt.Println(err, pub.Equal(bob.PublicKey()), pub.Equal(alice.PublicKey()))
		// Invalid keys.
		_, err = c.NewPrivateKey(make([]byte, n))
		fmt.Println(err)
		_, err = c.NewPrivateKey(make([]byte, n+1))
		fmt.Println(err)
		ff := make([]byte, n)
		for i := range ff {
			ff[i] = 0xff
		}
		_, err = c.NewPrivateKey(ff)
		fmt.Println(err)
		bad := bob.PublicKey().Bytes()
		bad[5] ^= 1
		_, err = c.NewPublicKey(bad)
		fmt.Println(err)
		_, err = c.NewPublicKey([]byte{0})
		fmt.Println(err)
	}
	// Output:
	// P-256
	// <nil>
	// 04515c3d6eb9e396b904d3feca7f54fdcd0cc1e997bf375dca515ad0a6c3b4035f4536be3a50f318fbf9a5475902a221502bef0d57e08c53b2cc0a56f17d9f9354
	// f52833d9174e6739b0fe781548b0eaa05dbb1e1854067f435c7e811fc070a6e9 <nil> true
	// <nil> true false
	// crypto/ecdh: invalid private key
	// crypto/ecdh: invalid private key
	// crypto/ecdh: invalid private key
	// P256 point not on curve
	// crypto/ecdh: invalid public key
	// P-384
	// <nil>
	// 04c76f2283dda95cd49b0ed9e733d2904474e37216f124e13d2c9ab4cf01021c49ad9cabb3d0b97499aef2f0ab313fa02826bc1f83451b5c8962a75caff73588d4400a6296436154fb343c393e91048a6c7bcbadc83cd8a5f26feae883156f92a1
	// ff18cc03581f26c39f5dc365964913950b4d4011dae3f91de681b23760e48ffc41146fae0b4e39ed40fae17248fb2d35 <nil> true
	// <nil> true false
	// crypto/ecdh: invalid private key
	// crypto/ecdh: invalid private key
	// crypto/ecdh: invalid private key
	// P384 point not on curve
	// crypto/ecdh: invalid public key
	// P-521
	// <nil>
	// 04000366c8c3b22dfb87d0922163cd4b53cd43a24a29f79292fa4ef1288d69ed139a7fc0552120ea1bdb4f88ca0da4eb91de9b077018d5885dbff0e91a66639a9b72a500bd5e44e3a526e1051a4371c9bae5c7611ed489582ecdcc1ea277fe2379286a3a1c0c7224c7b1ebb0a8b6e5fbda5cead23f47c300917d4f98f2d2d4dc79d0109826
	// 01f0ac5b0c8518646126d1acf6e6d9983992528b7c74b17d84a116494c4c5000b6d75adce67e7a7305cdc8dce7369d5c529e8e5cbe7caf60e70f8d0651a47369afd9 <nil> true
	// <nil> true false
	// crypto/ecdh: invalid private key
	// crypto/ecdh: invalid private key
	// crypto/ecdh: invalid private key
	// P521 point not on curve
	// crypto/ecdh: invalid public key
}

func ExamplePrivateKey_ECDH() {
	a, _ := ecdh.P256().NewPrivateKey(unhex("7d7dc5f71eb29ddaf80d6214632eeae03d9058af1fb6d22ed80badb62bc1a534"))
	b, _ := ecdh.X25519().NewPrivateKey(unhex("77076d0a7318a57d3c16c17251b26645df4c2f87ebc0992ab177fba51db92c2a"))
	_, err := a.ECDH(b.PublicKey())
	fmt.Println(err)
	a2, _ := ecdh.P256().NewPrivateKey(unhex("7d7dc5f71eb29ddaf80d6214632eeae03d9058af1fb6d22ed80badb62bc1a534"))
	fmt.Println(a.Equal(a2), a.Equal(b), a.PublicKey().Equal(a2.Public()), a.PublicKey().Equal(b.PublicKey()))
	var kx ecdh.KeyExchanger = a
	fmt.Printf("%v %x\n", kx.Curve(), kx.PublicKey().Bytes()[:8])
	// Output:
	// crypto/ecdh: private key and public key curves do not match
	// true false true false
	// P-256 04ead218590119e8
}

func ExampleCurve_GenerateKey() {
	for _, c := range []ecdh.Curve{ecdh.X25519(), ecdh.P256(), ecdh.P384(), ecdh.P521()} {
		alice, err := c.GenerateKey(rand.Reader)
		if err != nil {
			panic(err)
		}
		bob, _ := c.GenerateKey(nil)
		s1, _ := alice.ECDH(bob.PublicKey())
		s2, _ := bob.ECDH(alice.PublicKey())
		fmt.Println(c, len(alice.Bytes()), len(alice.PublicKey().Bytes()), len(s1), hex.EncodeToString(s1) == hex.EncodeToString(s2), alice.Equal(bob))
	}
	// Output:
	// X25519 32 32 32 true false
	// P-256 32 65 32 true false
	// P-384 48 97 48 true false
	// P-521 66 133 66 true false
}

var sink byte

func BenchmarkX25519(b *testing.B) {
	alice, _ := ecdh.X25519().NewPrivateKey(make([]byte, 32))
	k := make([]byte, 32)
	k[0] = 9
	bob, _ := ecdh.X25519().NewPrivateKey(k)
	for i := 0; i < b.N; i++ {
		s, _ := alice.ECDH(bob.PublicKey())
		sink += s[0]
	}
}

func BenchmarkP256ECDH(b *testing.B) {
	k := make([]byte, 32)
	k[31] = 7
	alice, _ := ecdh.P256().NewPrivateKey(k)
	k[31] = 9
	bob, _ := ecdh.P256().NewPrivateKey(k)
	for i := 0; i < b.N; i++ {
		s, _ := alice.ECDH(bob.PublicKey())
		sink += s[0]
	}
}
