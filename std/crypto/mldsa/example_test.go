package mldsa_test

import (
	"crypto"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
)

var _ crypto.Hash
var _ = sha256.Sum256
var _ = hex.EncodeToString

func testSeed() []byte {
	seed := make([]byte, mldsa.PrivateKeySize)
	for i := range seed {
		seed[i] = byte(i)
	}
	return seed
}

func digest(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:8])
}

func Example() {
	sk, err := mldsa.GenerateKey(mldsa.MLDSA44())
	fmt.Println(err)
	msg := []byte("hello, world")
	sig, err := sk.Sign(nil, msg, &mldsa.Options{})
	fmt.Println(len(sig), err)
	pk := sk.PublicKey()
	fmt.Println(mldsa.Verify(pk, msg, sig, nil))
	fmt.Println(mldsa.Verify(pk, []byte("hello, World"), sig, nil))
	// Output:
	// <nil>
	// 2420 <nil>
	// <nil>
	// mldsa: invalid signature
}

func ExampleNewPrivateKey() {
	for _, params := range []mldsa.Parameters{mldsa.MLDSA44(), mldsa.MLDSA65(), mldsa.MLDSA87()} {
		sk, err := mldsa.NewPrivateKey(params, testSeed())
		pk := sk.PublicKey()
		fmt.Println(params.String(), err, params.PublicKeySize(), params.SignatureSize(), len(pk.Bytes()), digest(pk.Bytes()))
		sig, err := sk.SignDeterministic([]byte("message"), nil)
		fmt.Println(len(sig), err, digest(sig))
		fmt.Println(mldsa.Verify(pk, []byte("message"), sig, nil), pk.Parameters().String())
	}
	_, err := mldsa.NewPrivateKey(mldsa.MLDSA44(), testSeed()[:31])
	fmt.Println(err)
	_, err = mldsa.NewPrivateKey(mldsa.Parameters{}, testSeed())
	fmt.Println(err)
	_, err = mldsa.GenerateKey(mldsa.Parameters{})
	fmt.Println(err)
	fmt.Println(mldsa.PrivateKeySize, mldsa.MLDSA44PublicKeySize, mldsa.MLDSA65PublicKeySize, mldsa.MLDSA87PublicKeySize)
	fmt.Println(mldsa.MLDSA44SignatureSize, mldsa.MLDSA65SignatureSize, mldsa.MLDSA87SignatureSize)
	// Output:
	// ML-DSA-44 <nil> 1312 2420 1312 9f107644c1084526
	// 2420 <nil> d764b00526ae8e81
	// <nil> ML-DSA-44
	// ML-DSA-65 <nil> 1952 3309 1952 d666806e11cee19a
	// 3309 <nil> 528fbdd2627565d4
	// <nil> ML-DSA-65
	// ML-DSA-87 <nil> 2592 4627 2592 91dc389cfaa01470
	// 4627 <nil> b20f48bbdf5ddaef
	// <nil> ML-DSA-87
	// mldsa: invalid seed length
	// mldsa: invalid parameters
	// mldsa: invalid parameters
	// 32 1312 1952 2592
	// 2420 3309 4627
}

func ExamplePrivateKey_SignDeterministic() {
	sk, _ := mldsa.NewPrivateKey(mldsa.MLDSA65(), testSeed())
	pk := sk.PublicKey()
	msg := []byte("message")
	sig, err := sk.SignDeterministic(msg, &mldsa.Options{Context: "context"})
	fmt.Println(digest(sig), err)
	fmt.Println(hex.EncodeToString(sig[:32]))
	fmt.Println(mldsa.Verify(pk, msg, sig, &mldsa.Options{Context: "context"}))
	fmt.Println(mldsa.Verify(pk, msg, sig, nil))
	fmt.Println(mldsa.Verify(pk, msg, sig[:100], nil))
	sig[len(sig)-1] = 0xff
	fmt.Println(mldsa.Verify(pk, msg, sig, &mldsa.Options{Context: "context"}))

	long := string(make([]byte, 256))
	_, err = sk.SignDeterministic(msg, &mldsa.Options{Context: long})
	fmt.Println(err)
	fmt.Println(mldsa.Verify(pk, msg, sig, &mldsa.Options{Context: long}))

	// A pre-hashed μ message representative.
	mu := make([]byte, 64)
	sig, err = sk.SignDeterministic(mu, crypto.MLDSAMu)
	fmt.Println(digest(sig), err)
	_, err = sk.SignDeterministic(mu[:10], crypto.MLDSAMu)
	fmt.Println(err)
	_, err = sk.SignDeterministic(msg, crypto.SHA256)
	fmt.Println(err)
	opts := mldsa.Options{Context: "x"}
	fmt.Println(opts.HashFunc().String(), opts.Context)
	// Output:
	// 99ed95a700b778e4 <nil>
	// ead1c90d45a8344cec94407f4a8f23a2d8f10d0f5272b68096a3e43332243bcc
	// <nil>
	// mldsa: invalid signature
	// mldsa: invalid signature length
	// mldsa: invalid signature encoding
	// mldsa: context too long
	// mldsa: context too long
	// a79f6a13018f5463 <nil>
	// mldsa: invalid message hash length
	// mldsa: invalid SignerOpts
	// unknown hash value 0 x
}

func ExamplePrivateKey_Sign() {
	sk, _ := mldsa.NewPrivateKey(mldsa.MLDSA87(), testSeed())
	var signer crypto.Signer = sk
	msg := []byte("message")
	sig, err := signer.Sign(nil, msg, &mldsa.Options{Context: "ctx"})
	fmt.Println(len(sig), err)
	fmt.Println(mldsa.Verify(sk.PublicKey(), msg, sig, &mldsa.Options{Context: "ctx"}))
	sig2, _ := sk.Sign(nil, msg, &mldsa.Options{Context: "ctx"})
	fmt.Println(hex.EncodeToString(sig) != hex.EncodeToString(sig2))
	_, err = sk.Sign(nil, msg, crypto.SHA256)
	fmt.Println(err)
	// Output:
	// 4627 <nil>
	// <nil>
	// true
	// mldsa: invalid SignerOpts
}

func pkSize(pk *mldsa.PublicKey) int  { return len(pk.Bytes()) }
func skSize(sk *mldsa.PrivateKey) int { return len(sk.Bytes()) }

func ExamplePublicKey() {
	sk, _ := mldsa.NewPrivateKey(mldsa.MLDSA44(), testSeed())
	sk2, _ := mldsa.NewPrivateKey(mldsa.MLDSA44(), testSeed())
	other, _ := mldsa.NewPrivateKey(mldsa.MLDSA65(), testSeed())
	fmt.Println(sk.Equal(sk2), sk.Equal(other), digest(sk.Bytes()))

	pk, err := mldsa.NewPublicKey(mldsa.MLDSA44(), sk.PublicKey().Bytes())
	fmt.Println(err, pk.Equal(sk.Public()), pk.Equal(other.Public()), pk.Parameters().String())
	pk2 := sk2.PublicKey()
	fmt.Println(pk.Equal(pk2))
	_, err = mldsa.NewPublicKey(mldsa.MLDSA65(), sk.PublicKey().Bytes())
	fmt.Println(err)
	_, err = mldsa.NewPublicKey(mldsa.Parameters{}, sk.PublicKey().Bytes())
	fmt.Println(err)
	fmt.Println(pkSize(pk2), skSize(sk))
	// Output:
	// true false 630dcd2966c43366
	// <nil> true false ML-DSA-44
	// true
	// mldsa: invalid public key length
	// mldsa: invalid parameters
	// 1312 32
}

var sink byte

func BenchmarkSignVerify44(b *testing.B) {
	sk, _ := mldsa.NewPrivateKey(mldsa.MLDSA44(), testSeed())
	pk := sk.PublicKey()
	msg := []byte("message")
	for i := 0; i < b.N; i++ {
		sig, _ := sk.SignDeterministic(append(msg, byte(i)), nil)
		if mldsa.Verify(pk, append(msg, byte(i)), sig, nil) == nil {
			sink += sig[0]
		}
	}
}
