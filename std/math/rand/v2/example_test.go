package rand_test

import (
	"fmt"
	"math"
	v2 "math/rand/v2" // named v2 so tools/stdcov counts the uses
	"strings"
	"testing"
)

// finite and fields keep math and strings imported for every example.
func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

func fields(s string) []string { return strings.Fields(s) }

func chachaSeed() [32]byte {
	var seed [32]byte
	copy(seed[:], "chacha8 seed for goc testing!")
	return seed
}

// duration is a named integer type, for N's ~int64 constraint.
type duration int64

const second duration = 1000000000

// Seeded generators: every value must match Go's.

func Example_rand() {
	r := v2.New(v2.NewPCG(1, 2))
	fmt.Println("Float32", r.Float32(), r.Float32(), r.Float32())
	fmt.Println("Float64", r.Float64(), r.Float64(), r.Float64())
	fmt.Println("ExpFloat64", r.ExpFloat64(), r.ExpFloat64(), r.ExpFloat64())
	fmt.Println("NormFloat64", r.NormFloat64(), r.NormFloat64(), r.NormFloat64())
	fmt.Println("Int32", r.Int32(), r.Int32(), r.Int32())
	fmt.Println("Int64", r.Int64(), r.Int64(), r.Int64())
	fmt.Println("Uint32", r.Uint32(), r.Uint32(), r.Uint32())
	fmt.Println("Uint64", r.Uint64(), r.Uint64())
	fmt.Println("Int", r.Int(), r.Int())
	fmt.Println("Uint", r.Uint(), r.Uint())
	fmt.Println("IntN(10)", r.IntN(10), r.IntN(10), r.IntN(10))
	fmt.Println("Int32N(10)", r.Int32N(10), r.Int32N(10), r.Int32N(10))
	fmt.Println("Int64N(10)", r.Int64N(10), r.Int64N(10), r.Int64N(10))
	fmt.Println("Uint32N(10)", r.Uint32N(10), r.Uint32N(10), r.Uint32N(10))
	fmt.Println("Uint64N(10)", r.Uint64N(10), r.Uint64N(10), r.Uint64N(10))
	fmt.Println("UintN(10)", r.UintN(10), r.UintN(10), r.UintN(10))
	fmt.Println("Perm", r.Perm(5), r.Perm(5), r.Perm(5))
	// Output:
	// Float32 0.95955694 0.8076733 0.8135684
	// Float64 0.4297927436037299 0.797802349388613 0.3883664855410056
	// ExpFloat64 0.43463410545541104 0.5513632046504593 0.7426404617374481
	// NormFloat64 -0.9303318111676635 -0.04750789419852852 0.22248301107582735
	// Int32 2020777787 260808523 851126509
	// Int64 5231057920893523323 4257872588489500903 158397175702351138
	// Uint32 314478343 1418758728 208955345
	// Uint64 11814882063598695543 3824056318896229933
	// Int 398870565032109638 6158782141916471494
	// Uint 13037077871211764336 13617661536098221011
	// IntN(10) 8 9 4
	// Int32N(10) 5 6 5
	// Int64N(10) 0 6 9
	// Uint32N(10) 6 1 3
	// Uint64N(10) 9 8 3
	// UintN(10) 6 0 6
	// Perm [4 0 3 1 2] [0 1 3 2 4] [0 2 3 4 1]
}

func ExampleRand_IntN() {
	r := v2.New(v2.NewPCG(3, 4))
	// Powers of two mask; other bounds use Lemire's method.
	fmt.Println(r.IntN(1), r.IntN(1<<10), r.IntN(1000), r.IntN(1<<31-1))
	fmt.Println(r.Int64N(1<<62), r.Int64N(1e18), r.Int64N(math.MaxInt64))
	fmt.Println(r.Uint64N(1<<63), r.Uint64N(1<<63+5), r.Uint64N(math.MaxUint64))
	fmt.Println(r.Uint32N(1<<31), r.Uint32N(3), r.Uint32N(math.MaxUint32))
	fmt.Println(r.Int32N(1<<30), r.Int32N(math.MaxInt32))
	// Output:
	// 0 391 465 1312429385
	// 3414198740092025268 783457060829583896 4946660798422654659
	// 353380615205641355 4812702818528607222 16212456316837607269
	// 1285223352 1 1661443701
	// 775872367 1191323254
}

func ExampleRand_N() {
	r := v2.New(v2.NewPCG(5, 6))
	fmt.Println(r.N(int8(100)), r.N(uint16(1000)), r.N(int64(1)<<50), r.N(uint64(3)))
	d := r.N(10 * second)
	fmt.Println(d < 10*second, int64(d))
	// Output:
	// 29 324 163859938256050 1
	// true 3348582386
}

func ExampleRand_Shuffle() {
	r := v2.New(v2.NewPCG(7, 8))
	words := fields("ink runs from the corners of my mouth")
	r.Shuffle(len(words), func(i, j int) {
		words[i], words[j] = words[j], words[i]
	})
	fmt.Println(words)
	// Output:
	// [the my of ink runs from mouth corners]
}

func ExampleRand_NormFloat64() {
	r := v2.New(v2.NewPCG(2024, 1))
	sum, sumSq := 0.0, 0.0
	esum := 0.0
	const n = 20000
	for i := 0; i < n; i++ {
		x := r.NormFloat64()
		sum += x
		sumSq += x * x
		esum += r.ExpFloat64()
	}
	fmt.Printf("normal mean %.4f var %.4f; exponential mean %.4f\n", sum/n, sumSq/n, esum/n)
	fmt.Println(r.NormFloat64()*2+10, r.ExpFloat64()/3)
	// Output:
	// normal mean 0.0038 var 0.9863; exponential mean 0.9933
	// 11.171586580171017 0.14320276781531496
}

func ExamplePCG() {
	p := v2.NewPCG(1, 2)
	fmt.Println(p.Uint64(), p.Uint64(), p.Uint64())
	p.Seed(1, 2)
	fmt.Println(p.Uint64())
	var zero v2.PCG
	fmt.Println(zero.Uint64())
	// Output:
	// 14192431797130687760 11371241257079532652 14470142590855381128
	// 14192431797130687760
	// 4107282207882862730
}

func ExamplePCG_MarshalBinary() {
	p := v2.NewPCG(0x0102030405060708, 0x1112131415161718)
	p.Uint64()
	b, err := p.MarshalBinary()
	fmt.Println(b, err)
	b2, _ := p.AppendBinary([]byte("x"))
	fmt.Println(string(b2[:5]), len(b2))
	var q v2.PCG
	fmt.Println(q.UnmarshalBinary(b), q.Uint64() == p.Uint64())
	fmt.Println(q.UnmarshalBinary(b[:10]))
	fmt.Println(q.UnmarshalBinary([]byte("pcx:0123456789abcdef")))
	// Output:
	// [112 99 103 58 235 160 235 137 240 187 43 29 123 138 95 126 47 172 202 199] <nil>
	// xpcg: 21
	// <nil> true
	// invalid PCG encoding
	// invalid PCG encoding
}

func ExampleChaCha8() {
	c := v2.NewChaCha8(chachaSeed())
	fmt.Println(c.Uint64(), c.Uint64(), c.Uint64())
	// Past the first block, the counter and the reseeding.
	sum := uint64(0)
	for i := 0; i < 1000; i++ {
		sum += c.Uint64()
	}
	fmt.Println(sum, c.Uint64())
	c.Seed(chachaSeed())
	fmt.Println(c.Uint64())
	var seed [32]byte
	z := v2.NewChaCha8(seed)
	fmt.Println(z.Uint64())
	// Output:
	// 6890192426930348898 1428765441365988475 412370887448629175
	// 2287478896509377832 2324165373954326461
	// 6890192426930348898
	// 12432809566553409497
}

func ExampleChaCha8_Read() {
	c := v2.NewChaCha8(chachaSeed())
	b := make([]byte, 13)
	n, err := c.Read(b[:5])
	fmt.Println(n, err, b[:5])
	// The next Read starts with the three bytes left over.
	n, err = c.Read(b)
	fmt.Println(n, err, b)
	n, _ = c.Read(b[:3])
	fmt.Println(n, b[:3])
	// Output:
	// 5 <nil> [98 35 69 169 129]
	// 13 <nil> [225 158 95 123 84 249 87 153 254 211 19 183 143]
	// 3 [22 38 35]
}

func ExampleChaCha8_MarshalBinary() {
	c := v2.NewChaCha8(chachaSeed())
	for i := 0; i < 100; i++ {
		c.Uint64()
	}
	b, err := c.MarshalBinary()
	fmt.Println(len(b), err, string(b[:8]), b[8:16])
	var d v2.ChaCha8
	fmt.Println(d.UnmarshalBinary(b), c.Uint64() == d.Uint64())
	// A partially consumed Read buffer is saved too.
	p := make([]byte, 3)
	c.Read(p)
	b, _ = c.MarshalBinary()
	fmt.Println(len(b), string(b[:8]), b[8])
	b2, _ := c.AppendBinary([]byte("pre"))
	fmt.Println(len(b2), string(b2[:3]))
	fmt.Println(d.UnmarshalBinary(b))
	q := make([]byte, 5)
	r := make([]byte, 5)
	c.Read(q)
	d.Read(r)
	fmt.Println(q, r)
	fmt.Println(d.UnmarshalBinary(b[:20]))
	// Output:
	// 48 <nil> chacha8: [0 0 0 0 0 0 0 100]
	// <nil> true
	// 62 readbuf: 5
	// 65 pre
	// <nil>
	// [85 187 161 53 46] [85 187 161 53 46]
	// invalid ChaCha8 encoding
}

func ExampleNew() {
	r := v2.New(v2.NewChaCha8(chachaSeed()))
	fmt.Println(r.Uint64(), r.IntN(100), r.Float64())
	// Output:
	// 6890192426930348898 7 0.7823653930577085
}

func ExampleNewZipf() {
	r := v2.New(v2.NewPCG(42, 42))
	fmt.Println(v2.NewZipf(r, 1, 1, 10) == nil, v2.NewZipf(r, 2, 0.5, 10) == nil)
	z := v2.NewZipf(r, 1.5, 2, 100)
	for i := 0; i < 20; i++ {
		fmt.Print(z.Uint64(), ",")
	}
	fmt.Println("end")
	// Output:
	// true true
	// 8,5,0,4,10,49,1,10,0,0,1,0,0,3,81,4,1,9,1,2,end
}

// countSource is a user Source.
type countSource struct{ n uint64 }

func (c *countSource) Uint64() uint64 {
	c.n += 0x9e3779b97f4a7c15
	return c.n
}

func ExampleSource() {
	r := v2.New(&countSource{})
	fmt.Println(r.Uint64(), r.Int64(), r.IntN(1000), r.Float64())
	// Output:
	// 11400714819323198485 4354685564936845354 854 0.9344358391385961
}

// draw takes the package's types as parameters.
func draw(z *v2.Zipf, s v2.Source) (uint64, uint64) {
	return z.Uint64(), s.Uint64()
}

func ExampleZipf() {
	var r *v2.Rand = v2.New(v2.NewPCG(8, 9))
	a := r.Uint64()
	z := v2.NewZipf(r, 3, 1, 5)
	var src v2.Source = v2.NewPCG(8, 9)
	b, c := draw(z, src)
	fmt.Println(a, b, c)
	// Output:
	// 870196909588701722 0 870196909588701722
}

// The top-level functions are seeded randomly: print properties only.

func ExampleIntN() {
	ok := true
	seen := make([]bool, 10)
	for i := 0; i < 1000; i++ {
		v := v2.IntN(10)
		if v < 0 || v >= 10 {
			ok = false
		} else {
			seen[v] = true
		}
		if x := v2.Int32N(7); x < 0 || x >= 7 {
			ok = false
		}
		if x := v2.Int64N(1 << 40); x < 0 || x >= 1<<40 {
			ok = false
		}
		if v2.Uint32N(5) >= 5 || v2.Uint64N(3) >= 3 || v2.UintN(9) >= 9 {
			ok = false
		}
		if v2.N(int16(300)) >= 300 || v2.N(60*second) >= 60*second {
			ok = false
		}
		if v2.Int64() < 0 || v2.Int32() < 0 || v2.Int() < 0 {
			ok = false
		}
	}
	all := true
	for _, s := range seen {
		all = all && s
	}
	fmt.Println(ok, all)
	// Output:
	// true true
}

func ExampleFloat64() {
	ok := true
	for i := 0; i < 1000; i++ {
		f := v2.Float64()
		g := v2.Float32()
		if f < 0 || f >= 1 || g < 0 || g >= 1 {
			ok = false
		}
		if e := v2.ExpFloat64(); e <= 0 || !finite(e) {
			ok = false
		}
		if x := v2.NormFloat64(); !finite(x) {
			ok = false
		}
	}
	distinct := v2.Uint64() != v2.Uint64() || v2.Uint32() != v2.Uint32() || v2.Uint() != v2.Uint()
	fmt.Println(ok, distinct)
	// Output:
	// true true
}

func ExamplePerm() {
	p := v2.Perm(10)
	seen := make([]bool, 10)
	for _, v := range p {
		seen[v] = true
	}
	all := true
	for _, s := range seen {
		all = all && s
	}
	fmt.Println(len(p), all)
	// Output:
	// 10 true
}

func ExampleShuffle() {
	numbers := []byte("12345")
	letters := []byte("ABCDE")
	v2.Shuffle(len(numbers), func(i, j int) {
		numbers[i], numbers[j] = numbers[j], numbers[i]
		letters[i], letters[j] = letters[j], letters[i]
	})
	// The pairs stay together.
	ok := true
	for i := range numbers {
		ok = ok && letters[i]-'A' == numbers[i]-'1'
	}
	fmt.Println(ok)
	// Output:
	// true
}

var sink uint64

func BenchmarkPCG(b *testing.B) {
	p := v2.NewPCG(1, 2)
	for i := 0; i < b.N; i++ {
		sink += p.Uint64()
	}
}

func BenchmarkChaCha8(b *testing.B) {
	c := v2.NewChaCha8(chachaSeed())
	for i := 0; i < b.N; i++ {
		sink += c.Uint64()
	}
}

func BenchmarkRandIntN1000(b *testing.B) {
	r := v2.New(v2.NewPCG(1, 2))
	for i := 0; i < b.N; i++ {
		sink += uint64(r.IntN(1000))
	}
}

func BenchmarkRandFloat64(b *testing.B) {
	r := v2.New(v2.NewPCG(1, 2))
	for i := 0; i < b.N; i++ {
		sink += uint64(r.Float64() * 1000)
	}
}

func BenchmarkChaCha8Read1K(b *testing.B) {
	c := v2.NewChaCha8(chachaSeed())
	buf := make([]byte, 1024)
	for i := 0; i < b.N; i++ {
		c.Read(buf)
		sink += uint64(buf[0])
	}
}

func BenchmarkGlobalIntN1000(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sink += uint64(v2.IntN(1000))
	}
}

func BenchmarkGlobalUint64(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sink += v2.Uint64()
	}
}
