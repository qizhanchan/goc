package ed25519_test

import (
	"crypto"
	"crypto/ed25519"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	"testing"
)

func unhex(s string) []byte {
	b, _ := hex.DecodeString(s)
	return b
}

var _ = sha512.Sum512
var _ = crypto.SHA512

// countingReader is a deterministic "random" source: 0, 1, 2, ...
type countingReader struct {
	n byte
}

func (r *countingReader) Read(p []byte) (int, error) {
	for i := 0; i < len(p); i++ {
		p[i] = r.n
		r.n++
	}
	return len(p), nil
}

func ExampleNewKeyFromSeed() {
	// RFC 8032, section 7.1, tests 1-3.
	tests := [][2]string{
		{"9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60", ""},
		{"4ccd089b28ff96da9db6c346ec114e0f5b8a319f35aba624da8cf6ed4fb8a6fb", "72"},
		{"c5aa8df43f9f837bedb7442f31dcb7b166d38535076f094b85ce3a2e0b4458f7", "af82"},
	}
	for _, tt := range tests {
		priv := ed25519.NewKeyFromSeed(unhex(tt[0]))
		pub := priv.Public().(ed25519.PublicKey)
		fmt.Printf("%x\n", pub)
		sig := ed25519.Sign(priv, unhex(tt[1]))
		fmt.Printf("%x\n", sig)
		fmt.Println(ed25519.Verify(pub, unhex(tt[1]), sig), len(priv), len(sig))
	}
	fmt.Println(ed25519.PublicKeySize, ed25519.PrivateKeySize, ed25519.SignatureSize, ed25519.SeedSize)
	// Output:
	// d75a980182b10ab7d54bfed3c964073a0ee172f3daa62325af021a68f707511a
	// e5564300c360ac729086e2cc806e828a84877f1eb8e5d974d873e065224901555fb8821590a33bacc61e39701cf9b46bd25bf5f0595bbe24655141438e7a100b
	// true 64 64
	// 3d4017c3e843895a92b70aa74d1b7ebc9c982ccf2ec4968cc0cd55f12af4660c
	// 92a009a9f0d4cab8720e820b5f642540a2b27b5416503f8fb3762223ebdb69da085ac1e43e15996e458f3613d0f11d8c387b2eaeb4302aeeb00d291612bb0c00
	// true 64 64
	// fc51cd8e6218a1a38da47ed00230f0580816ed13ba3303ac5deb911548908025
	// 6291d657deec24024827e69c3abe01a30ce548a284743a445e3680d7db5ac3ac18ff9b538d16f290ae67f760984dc6594a7c15e9716ed28dc027beceea1ec40a
	// true 64 64
	// 32 64 64 32
}

func ExampleSign() {
	priv := ed25519.NewKeyFromSeed(unhex("c5aa8df43f9f837bedb7442f31dcb7b166d38535076f094b85ce3a2e0b4458f7"))
	msg := []byte("The quick brown fox jumps over the lazy dog")
	sig := ed25519.Sign(priv, msg)
	fmt.Printf("%x\n", sig)
	// Signatures are deterministic.
	fmt.Println(hex.EncodeToString(ed25519.Sign(priv, msg)) == hex.EncodeToString(sig))
	long := make([]byte, 1000)
	for i := range long {
		long[i] = byte(i * 7)
	}
	fmt.Printf("%x\n", ed25519.Sign(priv, long))
	// Output:
	// 5be4d500bb415c0095a7988d18f5a4dc84078ff64257a914255e153b63dd5cbbc13e2b6881bff075bddf5a88e4e8923281efd1e23f580faeba44265f194b490c
	// true
	// 56af3b8960781d941a339d44fa853be306a69917cc9e9939f2a70b6e5f456c737dfb55fcf6eafaa6daa3f0ae414f66d29c88949873f92fb9bfc0b14b8b4b1402
}

func ExampleVerify() {
	priv := ed25519.NewKeyFromSeed(unhex("4ccd089b28ff96da9db6c346ec114e0f5b8a319f35aba624da8cf6ed4fb8a6fb"))
	pub := priv.Public().(ed25519.PublicKey)
	msg := []byte("hello")
	sig := ed25519.Sign(priv, msg)
	fmt.Println(ed25519.Verify(pub, msg, sig))
	fmt.Println(ed25519.Verify(pub, []byte("hellp"), sig))
	bad := append([]byte{}, sig...)
	bad[10] ^= 0x40
	fmt.Println(ed25519.Verify(pub, msg, bad))
	bad = append([]byte{}, sig...)
	bad[63] |= 0x80
	fmt.Println(ed25519.Verify(pub, msg, bad))
	fmt.Println(ed25519.Verify(pub, msg, sig[:63]))
	other := ed25519.NewKeyFromSeed(make([]byte, 32))
	fmt.Println(ed25519.Verify(other.Public().(ed25519.PublicKey), msg, sig))
	// Output:
	// true
	// false
	// false
	// false
	// false
	// false
}

func ExampleVerifyWithOptions() {
	priv := ed25519.NewKeyFromSeed(unhex("833fe62409237b9d62ec77587520911e9a759cec1d19755b7da901b96dca3d42"))
	pub := priv.Public().(ed25519.PublicKey)
	// RFC 8032 Ed25519ph test vector: the message "abc", pre-hashed.
	digest := sha512.Sum512([]byte("abc"))
	sig, err := priv.Sign(nil, digest[:], crypto.SHA512)
	fmt.Printf("%x %v\n", sig, err)
	fmt.Println(ed25519.VerifyWithOptions(pub, digest[:], sig, &ed25519.Options{Hash: crypto.SHA512}))
	fmt.Println(ed25519.VerifyWithOptions(pub, digest[:], sig, &ed25519.Options{Hash: crypto.SHA512, Context: "x"}))
	fmt.Println(ed25519.VerifyWithOptions(pub, digest[:10], sig, &ed25519.Options{Hash: crypto.SHA512}))
	fmt.Println(ed25519.VerifyWithOptions(pub, digest[:], sig, &ed25519.Options{Hash: crypto.SHA256}))
	fmt.Println(ed25519.VerifyWithOptions(pub, digest[:], sig[:10], &ed25519.Options{}))
	fmt.Println(ed25519.VerifyWithOptions(pub, digest[:], sig, &ed25519.Options{}))
	badPub := make([]byte, 32)
	badPub[0] = 2
	fmt.Println(ed25519.VerifyWithOptions(ed25519.PublicKey(badPub), digest[:], sig, &ed25519.Options{}))
	// Output:
	// 98a70222f0b8121aa9d30f813d683f809e462b469c7ff87639499bb94e6dae4131f85042463c2a355a2003d062adf5aaa10b8c61e636062aaad11c2a26083406 <nil>
	// <nil>
	// ed25519: invalid signature
	// ed25519: bad Ed25519ph message hash length: 10
	// ed25519: expected opts.Hash zero (unhashed message, for standard Ed25519) or SHA-512 (for Ed25519ph)
	// ed25519: bad signature length: 10
	// ed25519: invalid signature
	// ed25519: bad public key
}

func ExamplePrivateKey_Sign() {
	// RFC 8032 Ed25519ctx test vector (context "foo").
	priv := ed25519.NewKeyFromSeed(unhex("0305334e381af78f141cb666f6199f57bc3495335a256a95bd2a55bf546663f6"))
	pub := priv.Public().(ed25519.PublicKey)
	msg := unhex("f726936d19c800494e3fdaf8b3f76e4ec6ce1f3c2f5cefdcd1e3f6ea1dbad3c2")
	opts := ed25519.Options{Context: "foo"}
	fmt.Println(opts.Context, int(opts.HashFunc()))
	sig, err := priv.Sign(nil, msg, &ed25519.Options{Context: "foo"})
	fmt.Printf("%x %v\n", sig, err)
	fmt.Println(ed25519.VerifyWithOptions(pub, msg, sig, &ed25519.Options{Context: "foo"}))
	fmt.Println(ed25519.VerifyWithOptions(pub, msg, sig, &ed25519.Options{Context: "bar"}))
	fmt.Println(ed25519.Verify(pub, msg, sig))
	// Plain Ed25519 through Sign equals ed25519.Sign.
	sig2, err := priv.Sign(nil, msg, crypto.Hash(0))
	fmt.Println(hex.EncodeToString(sig2) == hex.EncodeToString(ed25519.Sign(priv, msg)), err)
	_, err = priv.Sign(nil, msg, crypto.SHA256)
	fmt.Println(err)
	_, err = priv.Sign(nil, msg, crypto.SHA512)
	fmt.Println(err)
	// Output:
	// foo 0
	// d5db52e67bba19c1f3485fa19c8c643899659fb167c386dd1ac5646dbad6a3a0a1e5bca1d2fbfe8337fec924ce971dc7fdb9791ad7585aad703114996ddbc80e <nil>
	// <nil>
	// ed25519: invalid signature
	// false
	// true <nil>
	// ed25519: expected opts.HashFunc() zero (unhashed message, for standard Ed25519) or SHA-512 (for Ed25519ph)
	// ed25519: bad Ed25519ph message hash length: 32
}

func ExampleGenerateKey() {
	var r countingReader
	pub, priv, err := ed25519.GenerateKey(&r)
	fmt.Printf("%x\n%x\n%v\n", pub, priv, err)
	pub2, _, _ := ed25519.GenerateKey(&r)
	fmt.Printf("%x\n", pub2)
	// The default source gives a working random key pair.
	pub3, priv3, err := ed25519.GenerateKey(nil)
	sig := ed25519.Sign(priv3, []byte("random"))
	fmt.Println(len(pub3), len(priv3), ed25519.Verify(pub3, []byte("random"), sig), err)
	// Output:
	// 03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8
	// 000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8
	// <nil>
	// 29acbae141bccaf0b22e1a94d34d0bc7361e526d0bfe12c89794bc9322966dd7
	// 32 64 true <nil>
}

func ExamplePrivateKey_Seed() {
	seed := unhex("9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60")
	var priv ed25519.PrivateKey = ed25519.NewKeyFromSeed(seed)
	fmt.Printf("%x\n", priv.Seed())
	priv2 := ed25519.NewKeyFromSeed(priv.Seed())
	fmt.Println(priv.Equal(priv2), priv2.Equal(ed25519.NewKeyFromSeed(make([]byte, 32))))
	pub := priv.Public().(ed25519.PublicKey)
	fmt.Println(pub.Equal(priv2.Public()), pub.Equal(ed25519.PublicKey(make([]byte, 32))))
	fmt.Println(pub.Equal(priv), priv.Equal(pub))
	// Output:
	// 9d61b19deffd5a60ba844af492ec2cc44449c5697b326919703bac031cae7f60
	// true false
	// true false
	// false false
}

var sink byte

func BenchmarkKeyFromSeed(b *testing.B) {
	seed := make([]byte, 32)
	for i := 0; i < b.N; i++ {
		seed[0] = byte(i)
		k := ed25519.NewKeyFromSeed(seed)
		sink += k[40]
	}
}

func BenchmarkSign(b *testing.B) {
	priv := ed25519.NewKeyFromSeed(make([]byte, 32))
	msg := []byte("Hello, world!")
	for i := 0; i < b.N; i++ {
		sig := ed25519.Sign(priv, msg)
		sink += sig[0]
	}
}

func BenchmarkVerify(b *testing.B) {
	priv := ed25519.NewKeyFromSeed(make([]byte, 32))
	pub := priv.Public().(ed25519.PublicKey)
	msg := []byte("Hello, world!")
	sig := ed25519.Sign(priv, msg)
	for i := 0; i < b.N; i++ {
		if ed25519.Verify(pub, msg, sig) {
			sink++
		}
	}
}
