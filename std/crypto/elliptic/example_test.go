package elliptic_test

import (
	"crypto/elliptic"
	"fmt"
	"math/big"
	"testing"
)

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

var _ = big.NewInt

func showParams(c elliptic.Curve) {
	p := c.Params()
	fmt.Println(p.Name, p.BitSize, p.N.BitLen(), p.P.BitLen())
	fmt.Println(p.B.Text(16))
	fmt.Println(p.Gx.Text(16), p.Gy.Text(16))
}

func ExampleP256() {
	showParams(elliptic.P224())
	showParams(elliptic.P256())
	showParams(elliptic.P384())
	showParams(elliptic.P521())
	fmt.Println(elliptic.P256() == elliptic.P256(), elliptic.P256() == elliptic.P384())
	// Output:
	// P-224 224 224 224
	// b4050a850c04b3abf54132565044b0b7d7bfd8ba270b39432355ffb4
	// b70e0cbd6bb4bf7f321390b94a03c1d356c21122343280d6115c1d21 bd376388b5f723fb4c22dfe6cd4375a05a07476444d5819985007e34
	// P-256 256 256 256
	// 5ac635d8aa3a93e7b3ebbd55769886bc651d06b0cc53b0f63bce3c3e27d2604b
	// 6b17d1f2e12c4247f8bce6e563a440f277037d812deb33a0f4a13945d898c296 4fe342e2fe1a7f9b8ee7eb4a7c0f9e162bce33576b315ececbb6406837bf51f5
	// P-384 384 384 384
	// b3312fa7e23ee7e4988e056be3f82d19181d9c6efe8141120314088f5013875ac656398d8a2ed19d2a85c8edd3ec2aef
	// aa87ca22be8b05378eb1c71ef320ad746e1d3b628ba79b9859f741e082542a385502f25dbf55296c3a545e3872760ab7 3617de4a96262c6f5d9e98bf9292dc29f8f41dbd289a147ce9da3113b5f0b8c00a60b1ce1d7e819d7a431d7c90ea0e5f
	// P-521 521 521 521
	// 51953eb9618e1c9a1f929a21a0b68540eea2da725b99b315f3b8b489918ef109e156193951ec7e937b1652c0bd3bb1bf073573df883d2c34f1ef451fd46b503f00
	// c6858e06b70404e9cd9e3ecb662395b4429c648139053fb521f828af606b4d3dbaa14b5e77efe75928fe1dc127a2ffa8de3348b3c1856a429bf97e7e31c2e5bd66 11839296a789a3bc0045c8a5fb42c7d1bd998f54449579b446817afbd17273e662c97ee72995ef42640c550b9013fad0761353c7086a272c24088be94769fd16650
	// true false
}

func ExampleMarshal() {
	for _, c := range []elliptic.Curve{elliptic.P224(), elliptic.P256(), elliptic.P384(), elliptic.P521()} {
		k := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9}
		x, y := c.ScalarBaseMult(k)
		m := elliptic.Marshal(c, x, y)
		mc := elliptic.MarshalCompressed(c, x, y)
		fmt.Printf("%s %x\n%x\n", c.Params().Name, m, mc)
		x2, y2 := elliptic.Unmarshal(c, m)
		fmt.Println(x2.Cmp(x) == 0, y2.Cmp(y) == 0)
		x3, y3 := elliptic.UnmarshalCompressed(c, mc)
		fmt.Println(x3.Cmp(x) == 0, y3.Cmp(y) == 0)
		m[len(m)-1] ^= 1
		x4, y4 := elliptic.Unmarshal(c, m)
		fmt.Println(x4 == nil, y4 == nil)
		x5, _ := elliptic.Unmarshal(c, mc)
		x6, _ := elliptic.UnmarshalCompressed(c, m)
		fmt.Println(x5 == nil, x6 == nil)
	}
	// Output:
	// P-224 0406fb534b637afa28dc10b167aad10e9c88f1cbbb5f624abd8e4af9b473773ccdfeaad4364574a212cb9241afdccf9edb36655124cd69302d
	// 0306fb534b637afa28dc10b167aad10e9c88f1cbbb5f624abd8e4af9b4
	// true true
	// true true
	// true true
	// true true
	// P-256 04015a78d95ad41cf8e157dba31ed34784e6dcf08dedf3a21a2daf496acbbb07c7b3eea115e4031db77355fb1be04682066e5d1d65e5fd7b83359978926c2b9cb6
	// 02015a78d95ad41cf8e157dba31ed34784e6dcf08dedf3a21a2daf496acbbb07c7
	// true true
	// true true
	// true true
	// true true
	// P-384 040eeef512aa901260cdb5035f38c1610d26a497d88f7ff9bde8e358d4b1872c90fa10c6d856e011c059d2c1a6740e9d1290668949d8f66a0dea9217b1e3e47c2568ee36c0b4ab543f2432ac9f26db37e6060d107940b80c4ba0a449f7e8edaf33
	// 030eeef512aa901260cdb5035f38c1610d26a497d88f7ff9bde8e358d4b1872c90fa10c6d856e011c059d2c1a6740e9d12
	// true true
	// true true
	// true true
	// true true
	// P-521 0400b7239f963cfaf018211d77cdcf2fcdea6a33ccc97526e4bd88a807739bc5697ac0757d497444e0a68b797f4c90d78cfa0f0a0399cc5def32e6c195a4f2a2ba202c000a9ecb8174f253529d9a3b1ac4dc36115b772cfde429275aa7cf429652c85d396f09521bdb2af2682c907118bbde70756ee44438cdf803eb4a4135763589d49793
	// 0300b7239f963cfaf018211d77cdcf2fcdea6a33ccc97526e4bd88a807739bc5697ac0757d497444e0a68b797f4c90d78cfa0f0a0399cc5def32e6c195a4f2a2ba202c
	// true true
	// true true
	// true true
	// true true
}

func ExampleCurve() {
	c := elliptic.P256()
	p := c.Params()
	fmt.Println(c.IsOnCurve(p.Gx, p.Gy), c.IsOnCurve(p.Gx, p.Gx), c.IsOnCurve(new(big.Int), new(big.Int)))
	x2, y2 := c.Double(p.Gx, p.Gy)
	fmt.Println(x2.Text(16), y2.Text(16))
	x3, y3 := c.Add(x2, y2, p.Gx, p.Gy)
	fmt.Println(x3.Text(16), y3.Text(16))
	x4, y4 := c.ScalarMult(p.Gx, p.Gy, []byte{3})
	fmt.Println(x4.Cmp(x3) == 0, y4.Cmp(y3) == 0)
	// Long scalars are reduced modulo N.
	long := append([]byte{1}, p.N.Bytes()...)
	x5, y5 := c.ScalarBaseMult(long)
	fmt.Println(x5.Text(16), y5.Text(16))
	// The point at infinity is (0, 0).
	x6, y6 := c.ScalarBaseMult(p.N.Bytes())
	fmt.Println(x6.Sign(), y6.Sign())
	x7, y7 := c.Add(x6, y6, p.Gx, p.Gy)
	fmt.Println(x7.Cmp(p.Gx) == 0, y7.Cmp(p.Gy) == 0)
	// Output:
	// true false false
	// 7cf27b188d034f7e8a52380304b51ac3c08969e277f21b35a60b48fc47669978 7775510db8ed040293d9ac69f7430dbba7dade63ce982299e04b79d227873d1
	// 5ecbe4d1a6330a44c8f7ef951d4bf165e6c6b721efada985fb41661bc6e7fd6c 8734640c4998ff7e374b06ce1a64a2ecd82ab036384fb83d9a79b127a27d5032
	// true true
	// b197a2e1e67a44b5afb62de48adde6400b60867487cab5739912513c420924a a4a03b30f39453e2566f385d67c641fc0f5f54efb8bfb340b9e53b38d1045a5f
	// 0 0
	// true true
}

func ExampleCurveParams() {
	// A copy of the P-256 parameters under another name takes the generic
	// (math/big) implementation, with the same results.
	p := elliptic.P256().Params()
	params := &elliptic.CurveParams{Name: "custom", BitSize: p.BitSize}
	params.P = new(big.Int).Set(p.P)
	params.N = new(big.Int).Set(p.N)
	params.B = new(big.Int).Set(p.B)
	params.Gx = new(big.Int).Set(p.Gx)
	params.Gy = new(big.Int).Set(p.Gy)
	fmt.Println(params.Params().Name, params.IsOnCurve(p.Gx, p.Gy), params.IsOnCurve(p.Gy, p.Gx))
	x, y := params.ScalarBaseMult([]byte{0x12, 0x34, 0x56})
	fmt.Println(x.Text(16), y.Text(16))
	ex, ey := elliptic.P256().ScalarBaseMult([]byte{0x12, 0x34, 0x56})
	fmt.Println(ex.Cmp(x) == 0, ey.Cmp(y) == 0)
	dx, dy := params.Double(x, y)
	ax, ay := params.Add(x, y, x, y)
	fmt.Println(dx.Cmp(ax) == 0, dy.Cmp(ay) == 0, dx.Text(16))
	sx, sy := params.ScalarMult(x, y, []byte{2})
	fmt.Println(sx.Cmp(dx) == 0, sy.Cmp(dy) == 0)
	ix, iy := params.Add(x, y, new(big.Int), new(big.Int))
	fmt.Println(ix.Cmp(x) == 0, iy.Cmp(y) == 0)
	mc := elliptic.MarshalCompressed(params, x, y)
	ux, uy := elliptic.UnmarshalCompressed(params, mc)
	fmt.Println(ux.Cmp(x) == 0, uy.Cmp(y) == 0)
	ux, uy = elliptic.Unmarshal(params, elliptic.Marshal(params, x, y))
	fmt.Println(ux.Cmp(x) == 0, uy.Cmp(y) == 0)
	// Output:
	// custom true false
	// 51971549cd294eda403e084a7d919b43845bd798d5d424143b265077b995db11 7fadb1340d3e187a11da3a806b4f09130f656e8c17116e030426b5e591562ba0
	// true true
	// true true d039a02e29c7aa9217ce4478c24af42c3f7fe7000f827fd2154bd09534bd44ca
	// true true
	// true true
	// true true
	// true true
}

func ExampleGenerateKey() {
	var r countingReader
	for _, c := range []elliptic.Curve{elliptic.P224(), elliptic.P256(), elliptic.P384(), elliptic.P521()} {
		priv, x, y, err := elliptic.GenerateKey(c, &r)
		fmt.Printf("%x %v\n%s\n%s\n", priv, err, x.Text(16), y.Text(16))
	}
	// Output:
	// 004302030405060708090a0b0c0d0e0f101112131415161718191a1b <nil>
	// 1199802fb16947804099160844659275175ca568eaebb3e8d42e1c89
	// 66450d9cb1f4bf1d7542d48fc1108805a49f3f78352f02ed4c353af9
	// 1c5f1e1f202122232425262728292a2b2c2d2e2f303132333435363738393a3b <nil>
	// ed5d77ac06a5c9a02b9a0ac78b8e6b6703a94d175b879627f65b09daff178762
	// dcc58bbead8535f6afc14f378d05c3f08882f82d3fd6353142e058b67244c380
	// 3c7f3e3f404142434445464748494a4b4c4d4e4f505152535455565758595a5b5c5d5e5f606162636465666768696a6b <nil>
	// 3817b698ce842dbb619201aa14aa0270c002eb7ef9b50f516124f0d5b67f4394695e437441e1722639bd07963d4714b5
	// b98424d65f4ddee31bdc07530f8645a792ba118c49d9f138106abc2ccde514b4b337772d1bc26a815fa378d659d3818d
	// 002f6e6f707172737475767778797a7b7c7d7e7f808182838485868788898a8b8c8d8e8f909192939495969798999a9b9c9d9e9fa0a1a2a3a4a5a6a7a8a9aaabacad <nil>
	// 103c10ecfcd70b32f416c26c0ea60f2782e6590faad4e9facf20a4e25e8687dd0e3c5ecd3a4819d5cfa3c3e02b660afb9d3af1af837ded0e68f7ab4a79f7d8ce6f5
	// 1d4ea002009d7237a535cd0a70c3b2a4d609bdbbaa1c56e5fcd471e7d6bfd9540f5aa78605f637791186a6baccb684193edda29fddae7808f7ca3b98c51c6bd98c0
}

var sink int

func BenchmarkScalarBaseMultP256(b *testing.B) {
	c := elliptic.P256()
	k := []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 26, 27, 28, 29, 30, 31, 32}
	for i := 0; i < b.N; i++ {
		x, _ := c.ScalarBaseMult(k)
		sink += int(x.Bit(0))
	}
}
