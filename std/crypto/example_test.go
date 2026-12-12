package crypto_test

import (
	"crypto"
	_ "crypto/md5"    // go-only
	_ "crypto/sha1"   // go-only
	"crypto/sha256"
	_ "crypto/sha3"   // go-only
	_ "crypto/sha512" // go-only
	"crypto/rand"
	"fmt"
	"io"
)

func ExampleHash() {
	hs := []crypto.Hash{crypto.MD4, crypto.MD5, crypto.SHA1, crypto.SHA224, crypto.SHA256, crypto.SHA384,
		crypto.SHA512, crypto.MD5SHA1, crypto.RIPEMD160, crypto.SHA3_224, crypto.SHA3_256, crypto.SHA3_384,
		crypto.SHA3_512, crypto.SHA512_224, crypto.SHA512_256, crypto.BLAKE2s_256, crypto.BLAKE2b_256,
		crypto.BLAKE2b_384, crypto.BLAKE2b_512, crypto.MLDSAMu}
	for _, h := range hs {
		fmt.Println(uint(h), h.String(), h.Size(), h.Available(), h.HashFunc() == h)
	}
	fmt.Println(crypto.Hash(0).String(), crypto.Hash(99).String(), crypto.Hash(0).Available())
	// Output:
	// 1 MD4 16 false true
	// 2 MD5 16 true true
	// 3 SHA-1 20 true true
	// 4 SHA-224 28 true true
	// 5 SHA-256 32 true true
	// 6 SHA-384 48 true true
	// 7 SHA-512 64 true true
	// 8 MD5+SHA1 36 false true
	// 9 RIPEMD-160 20 false true
	// 10 SHA3-224 28 true true
	// 11 SHA3-256 32 true true
	// 12 SHA3-384 48 true true
	// 13 SHA3-512 64 true true
	// 14 SHA-512/224 28 true true
	// 15 SHA-512/256 32 true true
	// 16 BLAKE2s-256 32 false true
	// 17 BLAKE2b-256 32 false true
	// 18 BLAKE2b-384 48 false true
	// 19 BLAKE2b-512 64 false true
	// 20 ML-DSA μ message representative 64 false true
	// unknown hash value 0 unknown hash value 99 false
}

func ExampleHash_New() {
	hs := []crypto.Hash{crypto.MD5, crypto.SHA1, crypto.SHA224, crypto.SHA256, crypto.SHA384,
		crypto.SHA512, crypto.SHA3_224, crypto.SHA3_256, crypto.SHA3_384,
		crypto.SHA3_512, crypto.SHA512_224, crypto.SHA512_256}
	for _, h := range hs {
		d := h.New()
		d.Write([]byte("abc"))
		fmt.Printf("%s %d %d %x\n", h.String(), d.Size(), d.BlockSize(), d.Sum(nil))
	}
	// Output:
	// MD5 16 64 900150983cd24fb0d6963f7d28e17f72
	// SHA-1 20 64 a9993e364706816aba3e25717850c26c9cd0d89d
	// SHA-224 28 64 23097d223405d8228642a477bda255b32aadbce4bda0b3f7e36c9da7
	// SHA-256 32 64 ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad
	// SHA-384 48 128 cb00753f45a35e8bb5a03d699ac65007272c32ab0eded1631a8b605a43ff5bed8086072ba1e7cc2358baeca134c825a7
	// SHA-512 64 128 ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f
	// SHA3-224 28 144 e642824c3f8cf24ad09234ee7d3c766fc9a3a5168d0c94ad73b46fdf
	// SHA3-256 32 136 3a985da74fe225b2045c172d6bd390bd855f086e3e9d525b46bfe24511431532
	// SHA3-384 48 104 ec01498288516fc926459f58e2c6ad8df9b473cb0fc08c2596da7cf0e49be4b298d88cea927ac7f539f1edf228376d25
	// SHA3-512 64 72 b751850b1a57168a5693cd924b6b096e08f621827444f70d884f5d0240d2712e10e116e9192af3c91a7ec57647e3934057340b4cf408d5a56592f8274eec53f0
	// SHA-512/224 28 128 4634270f707b6a54daae7530460842e20e37ed265ceee9a43e8924aa
	// SHA-512/256 32 128 53048e2681941ef99b2e29b76b4c7dabe4c2d0c634fc6d46e0e2f13107e7af23
}

func sha256Size() int { return sha256.Size }

func ExampleRegisterHash() {
	// Re-registering a standard hash keeps it working.
	crypto.RegisterHash(crypto.SHA256, sha256.New)
	fmt.Println(crypto.SHA256.Available(), crypto.SHA256.Size() == sha256Size())
	// Output:
	// true true
}

type toyPub struct{ n int }

type toyKey struct {
	seed byte
	pub  crypto.PublicKey
	//goc: pub  Box[crypto.PublicKey]
}

func (k *toyKey) Public() crypto.PublicKey { return k.pub }
//goc: func (k *toyKey) Public() *crypto.PublicKey { return &*k.pub }

func (k *toyKey) Sign(rand io.Reader, digest []byte, opts crypto.SignerOpts) ([]byte, error) {
	//goc: func (k *toyKey) Sign(rand *io.Reader, digest []const byte, opts *crypto.SignerOpts) (Vec[byte], error) {
	out := []byte{byte(opts.HashFunc())}
	//goc: out := Vec[byte]{byte(opts.HashFunc())}
	for _, b := range digest {
		out = append(out, b^k.seed)
	}
	return out, nil
}

func (k *toyKey) Decrypt(rand io.Reader, msg []byte, opts crypto.DecrypterOpts) ([]byte, error) {
	//goc: func (k *toyKey) Decrypt(rand *io.Reader, msg []const byte, opts *crypto.DecrypterOpts) (Vec[byte], error) {
	out := []byte{}
	//goc: out := Vec[byte]{}
	for i := len(msg) - 1; i >= 0; i-- {
		out = append(out, msg[i]^k.seed)
	}
	return out, nil
}

// toyMsgSigner hashes nothing itself: SignMessage is Sign with a marker.
type toyMsgSigner struct {
	k toyKey
}

func (m *toyMsgSigner) Public() crypto.PublicKey { return m.k.Public() }
//goc: func (m *toyMsgSigner) Public() *crypto.PublicKey { return m.k.Public() }

func (m *toyMsgSigner) Sign(rand io.Reader, digest []byte, opts crypto.SignerOpts) ([]byte, error) {
	//goc: func (m *toyMsgSigner) Sign(rand *io.Reader, digest []const byte, opts *crypto.SignerOpts) (Vec[byte], error) {
	return m.k.Sign(rand, digest, opts)
}

func (k *toyMsgSigner) SignMessage(rand io.Reader, msg []byte, opts crypto.SignerOpts) ([]byte, error) {
	//goc: func (k *toyMsgSigner) SignMessage(rand *io.Reader, msg []const byte, opts *crypto.SignerOpts) (Vec[byte], error) {
	out := []byte{0xee}
	//goc: out := Vec[byte]{0xee}
	out = append(out, msg...)
	return out, nil
}

func pubN(s crypto.Signer) int {
	//goc: func pubN(s *crypto.Signer) int {
	switch p := s.Public().(type) {
	case *toyPub:
		return p.n
	}
	return -1
}

func decrypt(d crypto.Decrypter, msg []byte) []byte {
	//goc: func decrypt(d *crypto.Decrypter, msg []const byte) Vec[byte] {
	var opts crypto.DecrypterOpts = &toyPub{n: 1}
	//goc: var opts Box[crypto.DecrypterOpts] = new(toyPub{n: 1})
	out, _ := d.Decrypt(rand.Reader, msg, opts)
	//goc: out, _ := d.Decrypt(&rand.Reader, msg, opts)
	switch d.Public().(type) {
	case *toyPub:
		out = append(out, '!')
	}
	return out
}

func ExampleSignMessage() {
	k := &toyKey{seed: 0x0f, pub: &toyPub{n: 42}}
	//goc: k := toyKey{seed: 0x0f, pub: new(toyPub{n: 42})}
	var opts crypto.SignerOpts = crypto.SHA256
	//goc: var opts crypto.Hash = crypto.SHA256
	sig, err := crypto.SignMessage(k, rand.Reader, []byte("message"), opts)
	//goc: sig, err := crypto.SignMessage(&k, &rand.Reader, []const byte("message"), &opts)
	fmt.Println(sig, err)
	var none crypto.SignerOpts = crypto.Hash(0)
	//goc: var none crypto.Hash = crypto.Hash(0)
	sig, err = crypto.SignMessage(k, rand.Reader, []byte("raw"), none)
	//goc: sig, err = crypto.SignMessage(&k, &rand.Reader, []const byte("raw"), &none)
	fmt.Println(sig, err)
	var md4 crypto.SignerOpts = crypto.MD4
	//goc: var md4 crypto.Hash = crypto.MD4
	sig, err = crypto.SignMessage(k, rand.Reader, []byte("raw"), md4)
	//goc: sig, err = crypto.SignMessage(&k, &rand.Reader, []const byte("raw"), &md4)
	fmt.Println(len(sig), err)
	fmt.Println(pubN(k))
	//goc: fmt.Println(pubN(&k))
	fmt.Println(decrypt(k, []byte("olleh")))
	//goc: fmt.Println(decrypt(&k, []const byte("olleh")))

	m := &toyMsgSigner{toyKey{seed: 1, pub: &toyPub{n: 7}}}
	//goc: m := toyMsgSigner{toyKey{seed: 1, pub: new(toyPub{n: 7})}}
	var ms crypto.MessageSigner = m
	//goc: var ms *crypto.MessageSigner = &m
	out, _ := ms.SignMessage(rand.Reader, []byte("hi"), opts)
	//goc: out, _ := ms.SignMessage(&rand.Reader, []const byte("hi"), &opts)
	fmt.Println(out)
	out, _ = ms.Sign(rand.Reader, []byte("hi"), opts)
	//goc: out, _ = ms.Sign(&rand.Reader, []const byte("hi"), &opts)
	fmt.Println(out, pubN(ms))
	//goc: fmt.Println(out, pubN(ms))
	var pk crypto.PrivateKey = k
	//goc: var pk Box[crypto.PrivateKey] = new(toyPub{n: 3})
	_ = pk
	// Output:
	// [5 164 92 5 28 235 86 27 151 36 118 246 184 236 244 166 155 192 222 252 244 45 248 19 229 21 244 255 36 73 3 98 18] <nil>
	// [0 125 110 120] <nil>
	// 0 crypto: requested hash function unavailable: MD4
	// 42
	// [103 106 99 99 96 33]
	// [238 104 105]
	// [5 105 104] 7
}

type toyEncap struct{ key byte }

func (e *toyEncap) Bytes() []byte { return []byte{e.key, 1, 2} }
//goc: func (e *toyEncap) Bytes() Vec[byte] { return Vec[byte]{e.key, 1, 2} }

func (e *toyEncap) Encapsulate() ([]byte, []byte) {
	//goc: func (e *toyEncap) Encapsulate() (Vec[byte], Vec[byte]) {
	return []byte{e.key ^ 0x55}, []byte{0x55}
	//goc: return Vec[byte]{e.key ^ 0x55}, Vec[byte]{0x55}
}

type toyDecap struct{ key byte }

func (d *toyDecap) Encapsulator() crypto.Encapsulator { return &toyEncap{key: d.key} }
//goc: func (d *toyDecap) Encapsulator() Box[crypto.Encapsulator] { return new(toyEncap{key: d.key}) }

func (d *toyDecap) Decapsulate(ct []byte) ([]byte, error) {
	//goc: func (d *toyDecap) Decapsulate(ct []const byte) (Vec[byte], error) {
	return []byte{d.key ^ ct[0]}, nil
	//goc: return Vec[byte]{d.key ^ ct[0]}, nil
}

func roundTrip(d crypto.Decapsulator) {
	//goc: func roundTrip(d *crypto.Decapsulator) {
	e := d.Encapsulator()
	shared, ct := e.Encapsulate()
	got, err := d.Decapsulate(ct)
	//goc: got, err := d.Decapsulate(ct[:])
	fmt.Println(e.Bytes(), shared, ct, got, err)
}

func ExampleDecapsulator() {
	d := &toyDecap{key: 0x21}
	//goc: d := toyDecap{key: 0x21}
	roundTrip(d)
	//goc: roundTrip(&d)
	// Output:
	// [33 1 2] [116] [85] [116] <nil>
}
