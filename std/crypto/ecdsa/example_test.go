package ecdsa_test

import (
	"crypto"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"math/big"
	"testing"
)

func unhex(s string) []byte {
	b, _ := hex.DecodeString(s)
	return b
}

var _ = rand.Reader
var _ = sha512.Sum512
var _ = sha256.Sum256
var _ = big.NewInt
var _ = ecdh.P256
var _ = crypto.SHA256

// RFC 6979, Appendix A.2 private keys.
const (
	d224 = "f220266e1105bfe3083e03ec7a3a654651f45e37167e88600bf257c1"
	d256 = "c9afa9d845ba75166b5c215767b1d6934e50c3db36e89b127b8a622b120f6721"
	d384 = "6b9d3dad2e1b8c1c05b19875b6659f4de23c3b667bf297ba9aa47740787137d896d5724e4c70a825f872c9ea60d2edf5"
	d521 = "00fad06daa62ba3b25d2fb40133da757205de67f5bb0018fee8c86e1b68c7e75caa896eb32f1f47c70855836a6d16fcc1466f6d8fbec67db89ec0c08b0e996b83538"
)

func keyFor(c elliptic.Curve) *ecdsa.PrivateKey {
	var d string
	switch c.Params().Name {
	case "P-224":
		d = d224
	case "P-256":
		d = d256
	case "P-384":
		d = d384
	default:
		d = d521
	}
	k, err := ecdsa.ParseRawPrivateKey(c, unhex(d))
	if err != nil {
		panic(err)
	}
	return k
}

func xHex(pub *ecdsa.PublicKey) string { return pub.X.Text(16) }

func ExampleParseRawPrivateKey() {
	for _, c := range []elliptic.Curve{elliptic.P224(), elliptic.P256(), elliptic.P384(), elliptic.P521()} {
		k := keyFor(c)
		fmt.Println(c.Params().Name)
		fmt.Println(k.PublicKey.X.Text(16))
		fmt.Println(k.PublicKey.Y.Text(16))
		b, err := k.Bytes()
		fmt.Printf("%x %v\n", b, err)
		pb, err := k.PublicKey.Bytes()
		fmt.Printf("%x %v\n", pb, err)
		n := (c.Params().N.BitLen() + 7) / 8
		_, err = ecdsa.ParseRawPrivateKey(c, make([]byte, n))
		fmt.Println(err)
		_, err = ecdsa.ParseRawPrivateKey(c, make([]byte, n+1))
		fmt.Println(err)
		_, err = ecdsa.ParseRawPrivateKey(c, c.Params().N.FillBytes(make([]byte, n)))
		fmt.Println(err)
	}
	// Output:
	// P-224
	// cf08da5ad719e42707fa431292dea11244d64fc51610d94b130d6c
	// eeab6f3debe455e3dbf85416f7030cbd94f34f2d6f232c69f3c1385a
	// f220266e1105bfe3083e03ec7a3a654651f45e37167e88600bf257c1 <nil>
	// 0400cf08da5ad719e42707fa431292dea11244d64fc51610d94b130d6ceeab6f3debe455e3dbf85416f7030cbd94f34f2d6f232c69f3c1385a <nil>
	// ecdsa: invalid public key encoding
	// invalid scalar length
	// ecdsa: invalid public key encoding
	// P-256
	// 60fed4ba255a9d31c961eb74c6356d68c049b8923b61fa6ce669622e60f29fb6
	// 7903fe1008b8bc99a41ae9e95628bc64f2f1b20c2d7e9f5177a3c294d4462299
	// c9afa9d845ba75166b5c215767b1d6934e50c3db36e89b127b8a622b120f6721 <nil>
	// 0460fed4ba255a9d31c961eb74c6356d68c049b8923b61fa6ce669622e60f29fb67903fe1008b8bc99a41ae9e95628bc64f2f1b20c2d7e9f5177a3c294d4462299 <nil>
	// ecdsa: invalid public key encoding
	// invalid scalar length
	// ecdsa: invalid public key encoding
	// P-384
	// ec3a4e415b4e19a4568618029f427fa5da9a8bc4ae92e02e06aae5286b300c64def8f0ea9055866064a254515480bc13
	// 8015d9b72d7d57244ea8ef9ac0c621896708a59367f9dfb9f54ca84b3f1c9db1288b231c3ae0d4fe7344fd2533264720
	// 6b9d3dad2e1b8c1c05b19875b6659f4de23c3b667bf297ba9aa47740787137d896d5724e4c70a825f872c9ea60d2edf5 <nil>
	// 04ec3a4e415b4e19a4568618029f427fa5da9a8bc4ae92e02e06aae5286b300c64def8f0ea9055866064a254515480bc138015d9b72d7d57244ea8ef9ac0c621896708a59367f9dfb9f54ca84b3f1c9db1288b231c3ae0d4fe7344fd2533264720 <nil>
	// ecdsa: invalid public key encoding
	// invalid scalar length
	// ecdsa: invalid public key encoding
	// P-521
	// 1894550d0785932e00eaa23b694f213f8c3121f86dc97a04e5a7167db4e5bcd371123d46e45db6b5d5370a7f20fb633155d38ffa16d2bd761dcac474b9a2f5023a4
	// 493101c962cd4d2fddf782285e64584139c2f91b47f87ff82354d6630f746a28a0db25741b5b34a828008b22acc23f924faafbd4d33f81ea66956dfeaa2bfdfcf5
	// 00fad06daa62ba3b25d2fb40133da757205de67f5bb0018fee8c86e1b68c7e75caa896eb32f1f47c70855836a6d16fcc1466f6d8fbec67db89ec0c08b0e996b83538 <nil>
	// 0401894550d0785932e00eaa23b694f213f8c3121f86dc97a04e5a7167db4e5bcd371123d46e45db6b5d5370a7f20fb633155d38ffa16d2bd761dcac474b9a2f5023a400493101c962cd4d2fddf782285e64584139c2f91b47f87ff82354d6630f746a28a0db25741b5b34a828008b22acc23f924faafbd4d33f81ea66956dfeaa2bfdfcf5 <nil>
	// ecdsa: invalid public key encoding
	// invalid scalar length
	// ecdsa: invalid public key encoding
}

func ExamplePrivateKey_Sign() {
	// Deterministic RFC 6979 signatures (nil random).
	msg := []byte("sample")
	h224 := sha256.Sum224(msg)
	h256 := sha256.Sum256(msg)
	h384 := sha512.Sum384(msg)
	h512 := sha512.Sum512(msg)
	sig, err := keyFor(elliptic.P224()).Sign(nil, h224[:], crypto.SHA224)
	fmt.Printf("%x %v\n", sig, err)
	sig, err = keyFor(elliptic.P256()).Sign(nil, h256[:], crypto.SHA256)
	fmt.Printf("%x %v\n", sig, err)
	sig, err = keyFor(elliptic.P384()).Sign(nil, h384[:], crypto.SHA384)
	fmt.Printf("%x %v\n", sig, err)
	sig, err = keyFor(elliptic.P521()).Sign(nil, h512[:], crypto.SHA512)
	fmt.Printf("%x %v\n", sig, err)
	// A longer hash than the order is truncated.
	sig, err = keyFor(elliptic.P256()).Sign(nil, h512[:], crypto.SHA512)
	fmt.Printf("%x %v\n", sig, err)
	_, err = keyFor(elliptic.P256()).Sign(nil, h256[:], crypto.SHA512)
	fmt.Println(err)
	_, err = keyFor(elliptic.P256()).Sign(nil, h256[:], crypto.Hash(0))
	fmt.Println(err)
	// With a random source the signature is randomized but valid.
	k := keyFor(elliptic.P384())
	sig, err = k.Sign(rand.Reader, h384[:], crypto.SHA384)
	fmt.Println(err, ecdsa.VerifyASN1(&k.PublicKey, h384[:], sig))
	// Output:
	// 303d021c1cdfe6662dde1e4a1ec4cdedf6a1f5a2fb7fbd9145c12113e6abfd3e021d00a6694fd7718a21053f225d3f46197ca699d45006c06f871808f43ebc <nil>
	// 3046022100efd48b2aacb6a8fd1140dd9cd45e81d69d2c877b56aaf991c34d0ea84eaf3716022100f7cb1c942d657c41d436c7a1b6e29f65f3e900dbb9aff4064dc4ab2f843acda8 <nil>
	// 306602310094edbb92a5ecb8aad4736e56c691916b3f88140666ce9fa73d64c4ea95ad133c81a648152e44acf96e36dd1e80fabe4602310099ef4aeb15f178cea1fe40db2603138f130e740a19624526203b6351d0a3a94fa329c145786e679e7b82c71a38628ac8 <nil>
	// 308187024200c328fafcbd79dd77850370c46325d987cb525569fb63c5d3bc53950e6d4c5f174e25a1ee9017b5d450606add152b534931d7d4e8455cc91f9b15bf05ec36e377fa0241617cce7cf5064806c467f678d3b4080d6f1cc50af26ca209417308281b68af282623eaa63e5b5c0723d8b8c37ff0777b1a20f8ccb1dccc43997f1ee0e44da4a67a <nil>
	// 30450221008496a60b5e9b47c825488827e0495b0e3fa109ec4568fd3f8d1097678eb97f0002202362ab1adbe2b8adf9cb9edab740ea6049c028114f2460f96554f61fae3302fe <nil>
	// ecdsa: hash length does not match hash function
	// ecdsa: Sign must be called with a hash, not with crypto.Hash(0)
	// <nil> true
}

func ExampleVerifyASN1() {
	k := keyFor(elliptic.P256())
	h := sha256.Sum256([]byte("sample"))
	sig := unhex("3046022100efd48b2aacb6a8fd1140dd9cd45e81d69d2c877b56aaf991c34d0ea84eaf3716022100f7cb1c942d657c41d436c7a1b6e29f65f3e900dbb9aff4064dc4ab2f843acda8")
	fmt.Println(ecdsa.VerifyASN1(&k.PublicKey, h[:], sig))
	bad := append([]byte{}, sig...)
	bad[10] ^= 1
	fmt.Println(ecdsa.VerifyASN1(&k.PublicKey, h[:], bad))
	fmt.Println(ecdsa.VerifyASN1(&k.PublicKey, h[:5], sig))
	fmt.Println(ecdsa.VerifyASN1(&k.PublicKey, h[:], sig[:20]))
	fmt.Println(ecdsa.VerifyASN1(&k.PublicKey, nil, sig))
	fmt.Println(ecdsa.VerifyASN1(&k.PublicKey, h[:], append(sig, 0)))
	other := keyFor(elliptic.P384())
	fmt.Println(ecdsa.VerifyASN1(&other.PublicKey, h[:], sig))
	// Output:
	// true
	// false
	// false
	// false
	// false
	// false
	// false
}

func ExampleSignASN1() {
	for _, c := range []elliptic.Curve{elliptic.P224(), elliptic.P256(), elliptic.P384(), elliptic.P521()} {
		k := keyFor(c)
		h := sha512.Sum512([]byte("hello, world"))
		sig, err := ecdsa.SignASN1(rand.Reader, k, h[:])
		fmt.Println(c.Params().Name, err, ecdsa.VerifyASN1(&k.PublicKey, h[:], sig), ecdsa.VerifyASN1(&k.PublicKey, h[1:], sig))
		_, err = ecdsa.SignASN1(rand.Reader, k, nil)
		fmt.Println(err)
	}
	// Output:
	// P-224 <nil> true false
	// ecdsa: hash cannot be empty
	// P-256 <nil> true false
	// ecdsa: hash cannot be empty
	// P-384 <nil> true false
	// ecdsa: hash cannot be empty
	// P-521 <nil> true false
	// ecdsa: hash cannot be empty
}

func ExampleSign() {
	k := keyFor(elliptic.P256())
	h := sha256.Sum256([]byte("legacy API"))
	r, s, err := ecdsa.Sign(rand.Reader, k, h[:])
	fmt.Println(err, r.Sign() > 0, s.Sign() > 0)
	fmt.Println(ecdsa.Verify(&k.PublicKey, h[:], r, s))
	fmt.Println(ecdsa.Verify(&k.PublicKey, h[:], s, r))
	fmt.Println(ecdsa.Verify(&k.PublicKey, h[:], big.NewInt(0), s))
	rr, _ := new(big.Int).SetString("efd48b2aacb6a8fd1140dd9cd45e81d69d2c877b56aaf991c34d0ea84eaf3716", 16)
	ss, _ := new(big.Int).SetString("f7cb1c942d657c41d436c7a1b6e29f65f3e900dbb9aff4064dc4ab2f843acda8", 16)
	h2 := sha256.Sum256([]byte("sample"))
	fmt.Println(ecdsa.Verify(&k.PublicKey, h2[:], rr, ss))
	// Output:
	// <nil> true true
	// true
	// false
	// false
	// true
}

func ExampleGenerateKey() {
	for _, c := range []elliptic.Curve{elliptic.P224(), elliptic.P256(), elliptic.P384(), elliptic.P521()} {
		k, err := ecdsa.GenerateKey(c, rand.Reader)
		if err != nil {
			panic(err)
		}
		b, _ := k.Bytes()
		pb, _ := k.PublicKey.Bytes()
		fmt.Println(c.Params().Name, len(b), len(pb), k.IsOnCurve(k.PublicKey.X, k.PublicKey.Y), k.D.Cmp(c.Params().N) < 0)
		x, y := k.ScalarBaseMult(b)
		fmt.Println(x.Cmp(k.PublicKey.X) == 0, y.Cmp(k.PublicKey.Y) == 0)
	}
	// Output:
	// P-224 28 57 true true
	// true true
	// P-256 32 65 true true
	// true true
	// P-384 48 97 true true
	// true true
	// P-521 66 133 true true
	// true true
}

func ExamplePublicKey_Equal() {
	k := keyFor(elliptic.P256())
	k2 := keyFor(elliptic.P256())
	k3 := keyFor(elliptic.P384())
	fmt.Println(k.PublicKey.Equal(&k2.PublicKey), k.PublicKey.Equal(&k3.PublicKey), k.PublicKey.Equal(k2))
	fmt.Println(k.Equal(k2), k.Equal(k3), k.Equal(&k2.PublicKey))
	fmt.Println(k.PublicKey.Equal(k2.Public()))
	// Forwarded curve methods.
	p := k.PublicKey.Params()
	fmt.Println(p.Name, k.Params().BitSize, k.PublicKey.IsOnCurve(p.Gx, p.Gy))
	x2, y2 := k.PublicKey.Double(p.Gx, p.Gy)
	x3, y3 := k.PublicKey.Add(x2, y2, p.Gx, p.Gy)
	x4, y4 := k.PublicKey.ScalarMult(p.Gx, p.Gy, []byte{3})
	x5, y5 := k.PublicKey.ScalarBaseMult([]byte{3})
	fmt.Println(x3.Cmp(x4) == 0, y3.Cmp(y4) == 0, x4.Cmp(x5) == 0, y4.Cmp(y5) == 0)
	x6, y6 := k.Add(x2, y2, x2, y2)
	x7, y7 := k.Double(x2, y2)
	x8, y8 := k.ScalarMult(p.Gx, p.Gy, []byte{4})
	fmt.Println(x6.Cmp(x7) == 0, y6.Cmp(y7) == 0, x7.Cmp(x8) == 0, y7.Cmp(y8) == 0)
	// Output:
	// true false false
	// true false false
	// true
	// P-256 256 true
	// true true true true
	// true true true true
}

func ExampleParseUncompressedPublicKey() {
	k := keyFor(elliptic.P384())
	pb, _ := k.PublicKey.Bytes()
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P384(), pb)
	fmt.Println(err, pub.Equal(&k.PublicKey), xHex(pub))
	_, err = ecdsa.ParseUncompressedPublicKey(elliptic.P256(), pb)
	fmt.Println(err)
	pb[0] = 2
	_, err = ecdsa.ParseUncompressedPublicKey(elliptic.P384(), pb)
	fmt.Println(err)
	pb[0] = 4
	pb[10] ^= 1
	_, err = ecdsa.ParseUncompressedPublicKey(elliptic.P384(), pb)
	fmt.Println(err)
	// Output:
	// <nil> true ec3a4e415b4e19a4568618029f427fa5da9a8bc4ae92e02e06aae5286b300c64def8f0ea9055866064a254515480bc13
	// invalid P256 point encoding
	// ecdsa: invalid uncompressed public key
	// P384 point not on curve
}

func ExamplePrivateKey_ECDH() {
	k := keyFor(elliptic.P256())
	ek, err := k.ECDH()
	fmt.Printf("%x %v\n", ek.Bytes(), err)
	epub, err := k.PublicKey.ECDH()
	fmt.Printf("%x %v\n", epub.Bytes(), err)
	peer, _ := ecdh.P256().NewPrivateKey(unhex(d256))
	s, err := ek.ECDH(peer.PublicKey())
	fmt.Printf("%x %v\n", s, err)
	_, err = keyFor(elliptic.P224()).ECDH()
	fmt.Println(err)
	_, err = keyFor(elliptic.P224()).PublicKey.ECDH()
	fmt.Println(err)
	// Output:
	// c9afa9d845ba75166b5c215767b1d6934e50c3db36e89b127b8a622b120f6721 <nil>
	// 0460fed4ba255a9d31c961eb74c6356d68c049b8923b61fa6ce669622e60f29fb67903fe1008b8bc99a41ae9e95628bc64f2f1b20c2d7e9f5177a3c294d4462299 <nil>
	// 2388ee990c93c4bb757203225b7786d69950d2f0de43cdf23dc71f5efaa169c8 <nil>
	// ecdsa: unsupported curve by crypto/ecdh
	// ecdsa: unsupported curve by crypto/ecdh
}

func ExamplePrivateKey_custom() {
	// A curve with the P-256 parameters under another name is a custom curve:
	// it uses the generic legacy code paths.
	p := elliptic.P256().Params()
	params := &elliptic.CurveParams{Name: "custom", BitSize: p.BitSize}
	params.P = new(big.Int).Set(p.P)
	params.N = new(big.Int).Set(p.N)
	params.B = new(big.Int).Set(p.B)
	params.Gx = new(big.Int).Set(p.Gx)
	params.Gy = new(big.Int).Set(p.Gy)
	k, err := ecdsa.GenerateKey(params, rand.Reader)
	fmt.Println(err, k.IsOnCurve(k.PublicKey.X, k.PublicKey.Y))
	h := sha256.Sum256([]byte("custom"))
	sig, err := ecdsa.SignASN1(rand.Reader, k, h[:])
	fmt.Println(err, ecdsa.VerifyASN1(&k.PublicKey, h[:], sig), ecdsa.VerifyASN1(&k.PublicKey, h[:4], sig))
	_, err = k.Bytes()
	fmt.Println(err)
	_, err = k.PublicKey.Bytes()
	fmt.Println(err)
	_, err = ecdsa.ParseRawPrivateKey(params, unhex(d256))
	fmt.Println(err)
	_, err = k.Sign(nil, h[:], crypto.SHA256)
	fmt.Println(err)
	// Output:
	// <nil> true
	// <nil> true false
	// ecdsa: curve not supported by PrivateKey.Bytes
	// ecdsa: curve not supported by PublicKey.Bytes
	// ecdsa: curve not supported by ParseRawPrivateKey
	// ecdsa: curve not supported by deterministic signatures
}

var sink int

func BenchmarkSignP256(b *testing.B) {
	k := keyFor(elliptic.P256())
	h := sha256.Sum256([]byte("benchmark"))
	for i := 0; i < b.N; i++ {
		sig, _ := ecdsa.SignASN1(rand.Reader, k, h[:])
		sink += len(sig)
	}
}

func BenchmarkVerifyP256(b *testing.B) {
	k := keyFor(elliptic.P256())
	h := sha256.Sum256([]byte("sample"))
	sig := unhex("3046022100efd48b2aacb6a8fd1140dd9cd45e81d69d2c877b56aaf991c34d0ea84eaf3716022100f7cb1c942d657c41d436c7a1b6e29f65f3e900dbb9aff4064dc4ab2f843acda8")
	for i := 0; i < b.N; i++ {
		if ecdsa.VerifyASN1(&k.PublicKey, h[:], sig) {
			sink++
		}
	}
}
