package rsa_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/big"
	"testing"
)

var _ = rand.Reader
var _ = sha1.New
var _ = sha256.New

// The insecure, test-only 2048-bit key of RFC 9500, Section 2.1.
const (
	testN = "b0f9e81943a7ae9892aade17ca7c40f8744fed2f8148e6c8eaa27b7d001548fb5192ab28b56c5060b118ccd131e594874c6ca989b56c27296f09fb93a034df32e97c6ff0998cfd8e6f42dda58acd1fa97986f144f3d154d67650175e6854b3a952003bc06887b8455ac2b19f7b2f76504ebc98ec945571b07892150ddc6a74ca0fbcd35497ce81534daf9418844b13aea31f9d5a6b9557bbdf619efd4e887f2d42b8dd8bc987eae1bf89cab85ee21e356305df6c07a8838e3ef41c595dcce43dafc49123ef4d8abba93d3905e4028d7ba91484a27596e07b4b6ed992f077b524d3dcfe7ddd5549be7cce8da035cfa0b3fb8f9e46f732b2a86b460165c08f5313"
	testD = "41188b20cfdbdbc2cf1ffe752dcbaa723906352e2615d49dce80597fcf0a05403bef00fa065182f72decfb596f4b0ce8ff5970baf07a89a519ecc816b2f4ffac5069af1b06bfef7bf6bcd79e4e81c8c5a3a7d9130dc3cfbadae5f6d288f9aee3f6ff92fae0f81af597bec96ae9fab9402cd5fe41f705bebdb47bb736d3fe6c5a51e0e20732a97b5e46c1cbdb26d74854c6b6604aed463735ff9076046557caf949bf448895c20432c1e09c014ea75660434f1a0f3be294babc5d530e6a10213f53b60375fc84a7573f2af1215584f5b4bda6d4e8f9e17a78d97e77b86da4a1846475318a7a10a561014effa23a81ec56e9e4109def8cb3f797223f7d8d0d4351"
	testP = "dd105702382f232b3681f53791e22617c7bf4e9acb81ed48daf6d6995da3eab642839aff012d2ea628b90af279fd3e6f7c93cd80f072f01ff2443b3ee8f24ed469a79613a41bd24020f92fd11059bd1d0f301b5ba7a9d3637ca8d65c1a9815417d8eab734b0b4f3a2c661d9a1a82f3ac734c40530669ab8e473045a58e65539d"
	testQ = "ccf1e5bb90c8e9781ea75bebf10bc252e11eb023a0260f1887552a56863f4a6421e8c600bf523d6cb1b0adbdd65bfee4a88a037e3d1a415e5bb95648da5a0ca26b54f4a63948522c3d5f89b94a72efff95134d5940ce45758f308980908956588eef575b3e4bc4c368cfe813ee9c252c2b02e0df91f1aa01938d38685d60ba6f"
)

// Ciphertexts made by Go's EncryptPKCS1v15 with the test key.
const (
	pkcs1CT   = "045c29991a72c7f48716ffd86588fb11bf8d3dc21466077d6492ca9f5918c3318b7adac5adf93a506590f01a3882bbe9b7527b1102db53afd7008f8b055e472fe0936f4648b85a51dca1ce1a4e615a726f82bfd4d8c26aaad92b9868176979093a536ca279d5050985bee71f5070a722d3f321eb5c7826eae8d3eafcd5f3dc03c375ef4e26b14d6806811a1098ceb8758279a9e1e2bf76f6b962330b37559d8b0ed63ac9c69152628952d4400edd1b4e83ac0680fa1eac9b9ba58f897a866ccc97ef99764154d90d08521edfe659b99522db5575adcbb670a646ec6809077aebabccda4387f77bd7c5648d4372747803c0bb6911588f1595db3643ea7ff32c14"
	sessionCT = "024918d5d38e8ef61568589dd995d590d839f163584ad6275aeba9af3738d9b6a2cd2cdc2ee48af63cfb99a51a4db1717307f8e8bea0d4ebe5631f8bd8ce373f38ee01b2bd3258c1622b065c7c34a27fa058ab1c0b29e13f36cf2b6908457520963182429aa6b99238f269c300de801439852994c6989a628ceb90e4b1caf4fef5cc53959ed5e85b7d6910a1243c29cd6341aec66d4371dcf395f43bafb4a15dca8426040459f15c95761127281d297ba82eba250c2c6d582b22d9833625a7ead61d9231569069949b332e9351c2e28d3c40f787fa55976fe663161d9e4b1218e0003c5917d6ac0694391cdc6846deaac632d8803aee0202e40a6a562fdb1a8f"
)

func hexInt(s string) *big.Int {
	n, _ := new(big.Int).SetString(s, 16)
	return n
}

func unhex(s string) []byte {
	b, _ := hex.DecodeString(s)
	return b
}

func testKey() *rsa.PrivateKey {
	return &rsa.PrivateKey{
		PublicKey: rsa.PublicKey{N: hexInt(testN), E: 65537},
		D:         hexInt(testD),
		Primes:    []*big.Int{hexInt(testP), hexInt(testQ)},
	}
}

// countingReader is a deterministic "random" source: 0, 1, 2, ...
type countingReader struct{ n byte }

func (r *countingReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = r.n
		r.n++
	}
	return len(p), nil
}

func short(b []byte) string {
	s := hex.EncodeToString(b)
	if len(s) > 64 {
		return s[:32] + "..." + s[len(s)-32:]
	}
	return s
}

func ExampleSignPKCS1v15() {
	key := testKey()
	hashed := sha256.Sum256([]byte("message to be signed"))
	sig, err := rsa.SignPKCS1v15(nil, key, crypto.SHA256, hashed[:])
	fmt.Println(len(sig), err)
	fmt.Println(hex.EncodeToString(sig))

	h1 := sha1.Sum([]byte("message to be signed"))
	sig1, err := rsa.SignPKCS1v15(nil, key, crypto.SHA1, h1[:])
	fmt.Println(short(sig1), err)

	// Hash 0 signs the bytes as they are.
	raw, err := rsa.SignPKCS1v15(nil, key, crypto.Hash(0), []byte("raw"))
	fmt.Println(short(raw), err)

	_, err = rsa.SignPKCS1v15(nil, key, crypto.SHA256, h1[:])
	fmt.Println(err)
	long := make([]byte, 250)
	_, err = rsa.SignPKCS1v15(nil, key, crypto.Hash(0), long)
	fmt.Println(err)
	// Output:
	// 256 <nil>
	// 5d7d4e79ed8768c9b3c3179d597ac339fd4add26b2c96b9dca6bc9b7d16905022dac1408c781ed4335934f78d55a16dca77de9f3dfbdfd17b0160cf0379a86e24bd3463962b81ef698cf06fde138a3f629f3454d8463f6aa4fe7bfd22506125c9147c88203f5af15ada07d9910a86a13893abd1d1d6980a382de44fb8c5d94f43768c9c1169165e70030fb5c27996da72800b9020ba4ba3d6873242c3fb96779eafd52e90ced2a90e9bc61b24777b9594f618064e4c6ad56dc8617d3a55f11abd2f6aa48e818899df31725005c84118288d8180fe5e38150d2d8a5dc140fa38b5259b48e1186b03233071066c38349c8ca1cfe037cf1b386eea2b801df4bab57
	// 791af57475d1556479b38179f2c0d165...2581fcc08433dfae2892672aff7f4368 <nil>
	// 87c479794147a61ac69bebc8662bbbdd...0d24d8cf6e5be3631b8af4742fae3e96 <nil>
	// crypto/rsa: input must be hashed message
	// crypto/rsa: message too long for RSA key size
}

func ExampleVerifyPKCS1v15() {
	key := testKey()
	hashed := sha256.Sum256([]byte("message to be signed"))
	sig, _ := rsa.SignPKCS1v15(nil, key, crypto.SHA256, hashed[:])
	fmt.Println(rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, hashed[:], sig))
	sig[10] ^= 1
	fmt.Println(rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, hashed[:], sig))
	fmt.Println(rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, hashed[:], sig[:100]))
	fmt.Println(rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, hashed[:5], sig))
	raw, _ := rsa.SignPKCS1v15(nil, key, crypto.Hash(0), []byte("raw"))
	fmt.Println(rsa.VerifyPKCS1v15(&key.PublicKey, crypto.Hash(0), []byte("raw"), raw))

	small := rsa.PublicKey{N: big.NewInt(3233), E: 17}
	fmt.Println(rsa.VerifyPKCS1v15(&small, crypto.SHA256, hashed[:], sig))
	fmt.Println(rsa.ErrVerification)
	// Output:
	// <nil>
	// crypto/rsa: verification error
	// crypto/rsa: verification error
	// crypto/rsa: input must be hashed message
	// <nil>
	// crypto/rsa: 12-bit keys are insecure (see https://go.dev/pkg/crypto/rsa#hdr-Minimum_key_size)
	// crypto/rsa: verification error
}

func ExampleEncryptPKCS1v15() {
	key := testKey()
	msg := []byte("hello, world")
	ct, err := rsa.EncryptPKCS1v15(rand.Reader, &key.PublicKey, msg)
	fmt.Println(len(ct), err)
	pt, err := rsa.DecryptPKCS1v15(nil, key, ct)
	fmt.Printf("%q %v\n", pt, err)

	_, err = rsa.EncryptPKCS1v15(rand.Reader, &key.PublicKey, make([]byte, 246))
	fmt.Println(err)
	fmt.Println(rsa.ErrMessageTooLong)
	// Output:
	// 256 <nil>
	// "hello, world" <nil>
	// crypto/rsa: message too long for RSA key size
	// crypto/rsa: message too long for RSA key size
}

func ExampleDecryptPKCS1v15() {
	key := testKey()
	pt, err := rsa.DecryptPKCS1v15(nil, key, unhex(pkcs1CT))
	fmt.Printf("%q %v\n", pt, err)

	bad := unhex(pkcs1CT)
	bad[0] ^= 0x80
	pt, err = rsa.DecryptPKCS1v15(nil, key, bad)
	fmt.Printf("%q %v\n", pt, err)
	_, err = rsa.DecryptPKCS1v15(nil, key, unhex("aabbccddeeff"))
	fmt.Println(err)
	fmt.Println(rsa.ErrDecryption)
	// Output:
	// "pkcs1 v1.5 secret" <nil>
	// "" crypto/rsa: decryption error
	// crypto/rsa: decryption error
	// crypto/rsa: decryption error
}

func ExampleDecryptPKCS1v15SessionKey() {
	key := testKey()
	sessionKey := []byte("################################")
	err := rsa.DecryptPKCS1v15SessionKey(nil, key, unhex(sessionCT), sessionKey)
	fmt.Printf("%s %v\n", sessionKey, err)

	// A badly formed ciphertext leaves the key untouched, without an error.
	sessionKey = []byte("################################")
	err = rsa.DecryptPKCS1v15SessionKey(nil, key, unhex(pkcs1CT), sessionKey)
	fmt.Printf("%s %v\n", sessionKey, err)
	err = rsa.DecryptPKCS1v15SessionKey(nil, key, unhex("aabbccddeeff"), sessionKey)
	fmt.Printf("%s %v\n", sessionKey, err)

	err = rsa.DecryptPKCS1v15SessionKey(nil, key, unhex(sessionCT), make([]byte, 250))
	fmt.Println(err)
	// Output:
	// 0123456789abcdef0123456789abcdef <nil>
	// ################################ <nil>
	// ################################ <nil>
	// crypto/rsa: decryption error
}

func ExampleEncryptOAEP() {
	key := testKey()
	secretMessage := []byte("send reinforcements, we're going to advance")
	label := []byte("orders")

	// A deterministic reader makes the ciphertext reproducible.
	ct, err := rsa.EncryptOAEP(sha256.New(), &countingReader{}, &key.PublicKey, secretMessage, label)
	fmt.Println(len(ct), err)
	fmt.Println(hex.EncodeToString(ct))

	ct1, err := rsa.EncryptOAEP(sha1.New(), &countingReader{n: 7}, &key.PublicKey, []byte("sha1"), nil)
	fmt.Println(short(ct1), err)

	ct2, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, &key.PublicKey, secretMessage, label)
	fmt.Println(len(ct2), err)
	pt, err := rsa.DecryptOAEP(sha256.New(), nil, key, ct2, label)
	fmt.Printf("%s %v\n", pt, err)

	_, err = rsa.EncryptOAEP(sha256.New(), rand.Reader, &key.PublicKey, make([]byte, 191), nil)
	fmt.Println(err)
	// Output:
	// 256 <nil>
	// 116b403f14333dd2a07ea6498882dcb5f51138e7a2efd218608a2d7dbb2e61440766ba363ebcc79dae60a7b396115f738357090a6d6c553c05ef09106899d3e0692a0ab1c1a75953f136ba2c79cb37a633197d1b08de6d721f4534c888f14e68292c43a4308accb5524d289fee7f8519cb3625c378a406f3da10b887a264f9ecccf308ce56e6f99db9315169b5aa410bbd914715915a2627bf9e46074932b3564ab34507c4122de35acaf7795c671fda01cd1c1018b7209c5bd8ad48c198f062890efeefb32a197947f46745a50048ed6112cf071b83596bc4adf2ce4d0096d43d971d9bfa86a9d87ba95944da45d4b6f4d5ac502cf003bd455dcf48d42ea952
	// af13cdd347b8e91bc8bc3505b24f3a05...c1ad5612c4c77e67677ab1f39193171c <nil>
	// 256 <nil>
	// send reinforcements, we're going to advance <nil>
	// crypto/rsa: message too long for RSA key size
}

func ExampleDecryptOAEP() {
	key := testKey()
	label := []byte("orders")
	ct, _ := rsa.EncryptOAEP(sha256.New(), &countingReader{}, &key.PublicKey, []byte("attack at dawn"), label)

	pt, err := rsa.DecryptOAEP(sha256.New(), nil, key, ct, label)
	fmt.Printf("%q %v\n", pt, err)
	pt, err = rsa.DecryptOAEP(sha256.New(), nil, key, ct, []byte("wrong"))
	fmt.Printf("%q %v\n", pt, err)
	pt, err = rsa.DecryptOAEP(sha1.New(), nil, key, ct, label)
	fmt.Printf("%q %v\n", pt, err)
	// Output:
	// "attack at dawn" <nil>
	// "" crypto/rsa: decryption error
	// "" crypto/rsa: decryption error
}

func ExampleEncryptOAEPWithOptions() {
	key := testKey()
	opts := &rsa.OAEPOptions{Hash: crypto.SHA256, MGFHash: crypto.SHA1, Label: []byte("mixed")}
	ct, err := rsa.EncryptOAEPWithOptions(&countingReader{n: 100}, &key.PublicKey, []byte("two hashes"), opts)
	fmt.Println(short(ct), err)
	fmt.Println(opts.Hash.String(), opts.MGFHash.String(), string(opts.Label))

	pt, err := key.Decrypt(nil, ct, opts)
	fmt.Printf("%q %v\n", pt, err)
	// The same options without MGFHash do not decrypt it.
	pt, err = key.Decrypt(nil, ct, &rsa.OAEPOptions{Hash: crypto.SHA256, Label: []byte("mixed")})
	fmt.Printf("%q %v\n", pt, err)

	_, err = rsa.EncryptOAEPWithOptions(rand.Reader, &key.PublicKey, []byte("x"), &rsa.OAEPOptions{Hash: crypto.MD4})
	fmt.Println(err)
	// Output:
	// 7b7aa955c046391e93b1f32a8e97ff32...a68f883a59eeb01c86fe585b7918ae5c <nil>
	// SHA-256 SHA-1 mixed
	// "two hashes" <nil>
	// "" crypto/rsa: decryption error
	// crypto/rsa: requested hash function unavailable: MD4
}

func ExamplePrivateKey_Decrypt() {
	key := testKey()
	pt, err := key.Decrypt(nil, unhex(pkcs1CT), &rsa.PKCS1v15DecryptOptions{})
	fmt.Printf("%q %v\n", pt, err)
	pt, err = key.Decrypt(rand.Reader, unhex(sessionCT), &rsa.PKCS1v15DecryptOptions{SessionKeyLen: 32})
	fmt.Printf("%q %v\n", pt, err)
	pt, err = key.Decrypt(rand.Reader, unhex(pkcs1CT), &rsa.PKCS1v15DecryptOptions{SessionKeyLen: 32})
	fmt.Println(len(pt), err)
	do := &rsa.PKCS1v15DecryptOptions{SessionKeyLen: 16}
	fmt.Println(do.SessionKeyLen)
	po := rsa.PSSOptions{SaltLength: 5}
	fmt.Println(po.SaltLength)
	// Output:
	// "pkcs1 v1.5 secret" <nil>
	// "0123456789abcdef0123456789abcdef" <nil>
	// 32 <nil>
	// 16
	// 5
}

func ExampleSignPSS() {
	key := testKey()
	hashed := sha256.Sum256([]byte("message to be signed"))

	opts := &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash}
	sig, err := rsa.SignPSS(&countingReader{}, key, crypto.SHA256, hashed[:], opts)
	fmt.Println(len(sig), err)
	fmt.Println(hex.EncodeToString(sig))
	fmt.Println(rsa.VerifyPSS(&key.PublicKey, crypto.SHA256, hashed[:], sig, opts))
	fmt.Println(rsa.VerifyPSS(&key.PublicKey, crypto.SHA256, hashed[:], sig, nil))
	fmt.Println(rsa.VerifyPSS(&key.PublicKey, crypto.SHA256, hashed[:], sig, &rsa.PSSOptions{SaltLength: 20}))

	// The default (PSSSaltLengthAuto) uses the longest salt that fits.
	sig, err = rsa.SignPSS(&countingReader{n: 9}, key, crypto.SHA256, hashed[:], nil)
	fmt.Println(short(sig), err)
	fmt.Println(rsa.VerifyPSS(&key.PublicKey, crypto.SHA256, hashed[:], sig, nil))
	fmt.Println(rsa.VerifyPSS(&key.PublicKey, crypto.SHA256, hashed[:], sig, opts))

	sig, err = rsa.SignPSS(&countingReader{}, key, crypto.SHA256, hashed[:], &rsa.PSSOptions{SaltLength: 10, Hash: crypto.SHA1})
	fmt.Println(err)
	h1 := sha1.Sum([]byte("message to be signed"))
	sig, err = rsa.SignPSS(&countingReader{}, key, crypto.SHA256, h1[:], &rsa.PSSOptions{SaltLength: 10, Hash: crypto.SHA1})
	fmt.Println(short(sig), err)
	fmt.Println(rsa.VerifyPSS(&key.PublicKey, crypto.SHA1, h1[:], sig, &rsa.PSSOptions{SaltLength: 10}))

	_, err = rsa.SignPSS(rand.Reader, key, crypto.SHA256, hashed[:], &rsa.PSSOptions{SaltLength: -5})
	fmt.Println(err)
	_, err = rsa.SignPSS(rand.Reader, key, crypto.SHA256, hashed[:], &rsa.PSSOptions{SaltLength: 300})
	fmt.Println(err)
	fmt.Println(rsa.PSSSaltLengthAuto, rsa.PSSSaltLengthEqualsHash, opts.HashFunc().String(), (&rsa.PSSOptions{Hash: crypto.SHA384}).HashFunc().String())
	// Output:
	// 256 <nil>
	// 87967b0c4012b7fa869b7122564519402d55d502c96679f780c156d7562d48e76f80694fad07612c4c879eb376fd4f35767a245d55d5511d0b576f045b6a898b082a1595d2fe966d51307787a9e895c3a062c191513be0fcb823f958251e384d4cbca6b2baf53e4783d97ff6872a238aec62f6dc56fce8bb203e5d293c3f476be8368cbba35751dc9effe348d23c9a58d1398b47108e473c2c6357fe7f2c2f78661edf3fc5ff751ab018eb154c35305e83eb4a5ba5206ec2ceddabe995ced62b4482089022bedd44963628fd4fb57188ab095f676c509a317a1465e08cfc595b25b5bd6d6b0670ffcf75842fb3b3c8fdee3a14589908ae99583c9b9582fddfc7
	// <nil>
	// <nil>
	// crypto/rsa: verification error
	// 43265337cfdb13c4044b17f7fb092174...7a023f4100465319cd2fe8bad8675df2 <nil>
	// <nil>
	// crypto/rsa: verification error
	// crypto/rsa: input must be hashed with given hash
	// 3660e71d5ebccfceefbeb211f64dca4b...fc26fcc50187cf4aef89e2edf3dc1b19 <nil>
	// <nil>
	// crypto/rsa: invalid PSS salt length
	// crypto/rsa: message too long for RSA key size
	// 0 -1 unknown hash value 0 SHA-384
}

func ExamplePrivateKey_Sign() {
	key := testKey()
	hashed := sha256.Sum256([]byte("message to be signed"))
	var signer crypto.Signer = key
	sig, err := signer.Sign(rand.Reader, hashed[:], crypto.SHA256)
	fmt.Println(short(sig), err)
	fmt.Println(rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, hashed[:], sig))

	sig, err = key.Sign(rand.Reader, hashed[:], &rsa.PSSOptions{SaltLength: 32, Hash: crypto.SHA256})
	fmt.Println(len(sig), err)
	fmt.Println(rsa.VerifyPSS(&key.PublicKey, crypto.SHA256, hashed[:], sig, nil))
	// Output:
	// 5d7d4e79ed8768c9b3c3179d597ac339...ca1cfe037cf1b386eea2b801df4bab57 <nil>
	// <nil>
	// 256 <nil>
	// <nil>
}

func ExamplePrivateKey_Validate() {
	key := testKey()
	fmt.Println(key.Validate())
	fmt.Println(key.Precomputed.Dp == nil)
	key.Precompute()
	fmt.Println(key.Precomputed.Dp.Text(16)[:32])
	fmt.Println(key.Precomputed.Dq.Text(16)[:32])
	fmt.Println(key.Precomputed.Qinv.Text(16)[:32])
	fmt.Println(len(key.Precomputed.CRTValues))
	pc := &key.Precomputed
	fmt.Println(pc.Dp.BitLen(), pc.Dq.BitLen(), pc.Qinv.BitLen())
	fmt.Println(key.Validate())

	bad := testKey()
	bad.D = new(big.Int).Add(bad.D, big.NewInt(2))
	fmt.Println(bad.Validate())
	bad = testKey()
	bad.Primes[0] = big.NewInt(7)
	fmt.Println(bad.Validate())
	bad = testKey()
	bad.E = 3
	fmt.Println(bad.Validate())
	bad = testKey()
	bad.E = 65536
	fmt.Println(bad.Validate())
	bad = testKey()
	bad.Primes = []*big.Int{hexInt(testP)}
	fmt.Println(bad.Validate())
	// Output:
	// <nil>
	// true
	// 9ed54eaed98f84c557b4a86bf4f57849
	// 8cb6857a7bd5465f80047e9b87bc0027
	// a81d8a618314a803af61c06711f2c39b
	// 0
	// 1020 1024 1020
	// <nil>
	// crypto/rsa: invalid CRT exponent
	// crypto/rsa: p * q != n
	// crypto/rsa: invalid CRT exponent
	// crypto/rsa: public exponent is even
	// crypto/rsa: missing primes
}

func ExamplePrivateKey_Equal() {
	a, b := testKey(), testKey()
	fmt.Println(a.Equal(b), a.PublicKey.Equal(&b.PublicKey), b.PublicKey.Equal(a.Public()))
	b.D = new(big.Int).Add(b.D, big.NewInt(1))
	fmt.Println(a.Equal(b), a.PublicKey.Equal(&b.PublicKey))
	b.E = 3
	fmt.Println(a.PublicKey.Equal(&b.PublicKey))
	fmt.Println(a.Size(), a.PublicKey.Size(), a.N.BitLen())
	// Output:
	// true true true
	// false true
	// false
	// 256 256 2048
}

func ExampleGenerateKey() {
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	fmt.Println(err, key.N.BitLen(), key.E, len(key.Primes), key.Size())
	fmt.Println(key.Validate())
	fmt.Println(key.Precomputed.Dp != nil, key.Precomputed.Qinv != nil)
	hashed := sha256.Sum256([]byte("message"))
	sig, _ := rsa.SignPKCS1v15(nil, key, crypto.SHA256, hashed[:])
	fmt.Println(rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, hashed[:], sig))

	_, err = rsa.GenerateKey(rand.Reader, 512)
	fmt.Println(err)
	// Output:
	// <nil> 1024 65537 2 128
	// <nil>
	// true true
	// <nil>
	// crypto/rsa: 512-bit keys are insecure (see https://go.dev/pkg/crypto/rsa#hdr-Minimum_key_size)
}

func ExampleGenerateMultiPrimeKey() {
	key, err := rsa.GenerateMultiPrimeKey(rand.Reader, 3, 1024)
	fmt.Println(err, key.N.BitLen(), len(key.Primes), len(key.Precomputed.CRTValues))
	fmt.Println(key.Validate())
	v := &key.Precomputed.CRTValues[0]
	r := new(big.Int).Mul(key.Primes[0], key.Primes[1])
	fmt.Println(v.R.Cmp(r) == 0)
	t := new(big.Int).Mul(v.R, v.Coeff)
	t2 := new(big.Int).Mod(t, key.Primes[2])
	fmt.Println(t2.String())
	pm1 := new(big.Int).Sub(key.Primes[2], big.NewInt(1))
	t3 := new(big.Int).Mod(key.D, pm1)
	fmt.Println(t3.Cmp(v.Exp) == 0)

	ct, _ := rsa.EncryptPKCS1v15(rand.Reader, &key.PublicKey, []byte("three primes"))
	pt, err := rsa.DecryptPKCS1v15(nil, key, ct)
	fmt.Printf("%s %v\n", pt, err)

	_, err = rsa.GenerateMultiPrimeKey(rand.Reader, 1, 1024)
	fmt.Println(err)
	// Output:
	// <nil> 1024 3 1
	// <nil>
	// true
	// 1
	// true
	// three primes <nil>
	// crypto/rsa: GenerateMultiPrimeKey: nprimes must be >= 2
}

var sink int

func BenchmarkSignPKCS1v15(b *testing.B) {
	key := testKey()
	key.Precompute()
	hashed := sha256.Sum256([]byte("message to be signed"))
	for i := 0; i < b.N; i++ {
		sig, _ := rsa.SignPKCS1v15(nil, key, crypto.SHA256, hashed[:])
		sink += int(sig[0])
	}
}

func BenchmarkVerifyPKCS1v15(b *testing.B) {
	key := testKey()
	hashed := sha256.Sum256([]byte("message to be signed"))
	sig, _ := rsa.SignPKCS1v15(nil, key, crypto.SHA256, hashed[:])
	for i := 0; i < b.N; i++ {
		if rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, hashed[:], sig) == nil {
			sink++
		}
	}
}
