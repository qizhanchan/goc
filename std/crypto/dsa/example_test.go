package dsa_test

import (
	"crypto/dsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/big"
)

var _ = rand.Reader

const (
	testP = "A9B5B793FB4785793D246BAE77E8FF63CA52F442DA763C440259919FE1BC1D6065A9350637A04F75A2F039401D49F08E066C4D275A5A65DA5684BC563C14289D7AB8A67163BFBF79D85972619AD2CFF55AB0EE77A9002B0EF96293BDD0F42685EBB2C66C327079F6C98000FBCB79AACDE1BC6F9D5C7B1A97E3D9D54ED7951FEF"
	testQ = "E1D3391245933D68A0714ED34BBCB7A1F422B9C1"
	testG = "634364FC25248933D01D1993ECABD0657CC0CB2CEED7ED2E3E8AECDFCDC4A25C3B15E9E3B163ACA2984B5539181F3EFF1A5E8903D71D5B95DA4F27202B77D2C44B430BB53741A8D59A8F86887525C9F2A6A5980A195EAA7F2FF910064301DEF89D3AA213E1FAC7768D89365318E370AF54A112EFBA9246D9158386BA1B4EEFDA"
	testY = "32969E5780CFE1C849A1C276D7AEB4F38A23B591739AA2FE197349AEEBD31366AEE5EB7E6C6DDB7C57D02432B30DB5AA66D9884299FAA72568944E4EEDC92EA3FBC6F39F53412FBCC563208F7C15B737AC8910DBC2D9C9B8C001E72FDC40EB694AB1F06A5A2DBD18D9E36C66F31F566742F11EC0A52E9F7B89355C02FB5D32D2"
	testX = "5078D4D29795CBE76D3AACFE48C9AF0BCDBEE91A"
	// A signature of "testing" made by Go with the test key.
	sigR = "dcddf88a142ba854d13e7ee15007137397e81cc6"
	sigS = "2c0b24014137f7ed4105699a30897fbe78e7ab34"
)

func fromHex(s string) *big.Int {
	r, _ := new(big.Int).SetString(s, 16)
	return r
}

func testKey() dsa.PrivateKey {
	return dsa.PrivateKey{
		PublicKey: dsa.PublicKey{
			Parameters: dsa.Parameters{P: fromHex(testP), Q: fromHex(testQ), G: fromHex(testG)},
			Y:          fromHex(testY),
		},
		X: fromHex(testX),
	}
}

// shaReader is a deterministic "random" source: SHA-256 of a counter.
type shaReader struct {
	ctr uint64
	buf []byte
}

func (r *shaReader) Read(p []byte) (int, error) {
	for i := range p {
		if len(r.buf) == 0 {
			var c [8]byte
			binary.BigEndian.PutUint64(c[:], r.ctr)
			r.ctr++
			s := sha256.Sum256(c[:])
			r.buf = s[:]
		}
		p[i] = r.buf[0]
		r.buf = r.buf[1:]
	}
	return len(p), nil
}

func prefix(x *big.Int) string {
	s := x.Text(16)
	if len(s) > 24 {
		s = s[:24] + "..."
	}
	return s
}

func ExampleVerify() {
	priv := testKey()
	hashed := []byte("testing")
	fmt.Println(dsa.Verify(&priv.PublicKey, hashed, fromHex(sigR), fromHex(sigS)))
	fmt.Println(dsa.Verify(&priv.PublicKey, []byte("Testing"), fromHex(sigR), fromHex(sigS)))
	fmt.Println(dsa.Verify(&priv.PublicKey, hashed, fromHex(sigS), fromHex(sigR)))
	fmt.Println(dsa.Verify(&priv.PublicKey, hashed, big.NewInt(0), fromHex(sigS)))

	// A Q that has no inverse for s.
	bad := testKey()
	bad.PublicKey.Q = fromHex("FA")
	fmt.Println(dsa.Verify(&bad.PublicKey, hashed, fromHex("2"), fromHex("4")))
	// Output:
	// true
	// false
	// false
	// false
	// false
}

func ExampleSign() {
	priv := testKey()
	hashed := []byte("testing")
	r, s, err := dsa.Sign(rand.Reader, &priv, hashed)
	fmt.Println(err, r.Sign() > 0, s.Sign() > 0, r.Cmp(priv.Q) < 0)
	fmt.Println(dsa.Verify(&priv.PublicKey, hashed, r, s))

	// Degenerate keys fail instead of looping.
	for _, k := range [][5]string{{"00", "01", "00", "00", "00"}, {"01", "ff", "00", "00", "00"}} {
		bad := dsa.PrivateKey{
			PublicKey: dsa.PublicKey{
				Parameters: dsa.Parameters{P: fromHex(k[0]), Q: fromHex(k[1]), G: fromHex(k[2])},
				Y:          fromHex(k[3]),
			},
			X: fromHex(k[4]),
		}
		_, _, err := dsa.Sign(rand.Reader, &bad, hashed)
		fmt.Println(err)
	}
	fmt.Println(dsa.ErrInvalidPublicKey)
	// Output:
	// <nil> true true true
	// true
	// crypto/dsa: invalid public key
	// crypto/dsa: invalid public key
	// crypto/dsa: invalid public key
}

func ExampleGenerateKey() {
	var priv dsa.PrivateKey
	fmt.Println(dsa.GenerateKey(&priv, &shaReader{}))
	priv.Parameters = dsa.Parameters{P: fromHex(testP), Q: fromHex(testQ), G: fromHex(testG)}
	fmt.Println(dsa.GenerateKey(&priv, &shaReader{}))
	fmt.Println(priv.X.Text(16))
	fmt.Println(prefix(priv.Y))
	r, s, _ := dsa.Sign(rand.Reader, &priv, []byte("hello"))
	fmt.Println(dsa.Verify(&priv.PublicKey, []byte("hello"), r, s))
	// Output:
	// crypto/dsa: parameters not set up before generating key
	// <nil>
	// af5570f5a1810b7af78caf4bc70a660f0df51e42
	// 497c6203eaa221949c2623cd...
	// true
}

func ExampleGenerateParameters() {
	var params dsa.Parameters
	err := dsa.GenerateParameters(&params, &shaReader{}, dsa.L1024N160)
	fmt.Println(err, params.P.BitLen(), params.Q.BitLen())
	fmt.Println(prefix(params.P))
	fmt.Println(params.Q.Text(16))
	fmt.Println(prefix(params.G))
	// q divides p-1.
	pm1 := new(big.Int).Sub(params.P, big.NewInt(1))
	fmt.Println(new(big.Int).Mod(pm1, params.Q))

	fmt.Println(dsa.GenerateParameters(&params, &shaReader{}, dsa.ParameterSizes(7)))
	fmt.Println(dsa.L1024N160, dsa.L2048N224, dsa.L2048N256, dsa.L3072N256)
	// Output:
	// <nil> 1024 160
	// eac12905d4ed02fff7dc89de...
	// e666e74a02b0498aedd8632a5306bd251a606639
	// 7bed3ee836876ef4db1669dd...
	// 0
	// crypto/dsa: invalid ParameterSizes
	// 0 1 2 3
}
