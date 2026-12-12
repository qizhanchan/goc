package rand_test

import (
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"
)

// finite and fields keep math and strings imported for every example.
func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

func fields(s string) []string { return strings.Fields(s) }

// Seeded generators: every value must match Go's.

func Example_rand() {
	r := rand.New(rand.NewSource(99))
	fmt.Println("Float32", r.Float32(), r.Float32(), r.Float32())
	fmt.Println("Float64", r.Float64(), r.Float64(), r.Float64())
	fmt.Println("ExpFloat64", r.ExpFloat64(), r.ExpFloat64(), r.ExpFloat64())
	fmt.Println("NormFloat64", r.NormFloat64(), r.NormFloat64(), r.NormFloat64())
	fmt.Println("Int31", r.Int31(), r.Int31(), r.Int31())
	fmt.Println("Int63", r.Int63(), r.Int63(), r.Int63())
	fmt.Println("Uint32", r.Uint32(), r.Uint32(), r.Uint32())
	fmt.Println("Intn(10)", r.Intn(10), r.Intn(10), r.Intn(10))
	fmt.Println("Int31n(10)", r.Int31n(10), r.Int31n(10), r.Int31n(10))
	fmt.Println("Int63n(10)", r.Int63n(10), r.Int63n(10), r.Int63n(10))
	fmt.Println("Perm", r.Perm(5), r.Perm(5), r.Perm(5))
	// Output:
	// Float32 0.2635776 0.6358173 0.6718283
	// Float64 0.628605430454327 0.4504798828572669 0.9562755949377957
	// ExpFloat64 0.3362240648200941 1.4256072328483647 0.24354758816173044
	// NormFloat64 0.17233959114940064 1.577014951434847 0.04259129641113857
	// Int31 1501292890 1486668269 182840835
	// Int63 3546343826724305832 5724354148158589552 5239846799706671610
	// Uint32 2760229429 296659907 1922395059
	// Intn(10) 1 2 5
	// Int31n(10) 4 7 8
	// Int63n(10) 7 6 3
	// Perm [1 4 2 3 0] [4 2 1 3 0] [1 2 4 0 3]
}

func ExampleNewSource() {
	s := rand.NewSource(1)
	a := s.Int63()
	b := s.Int63()
	s.Seed(1)
	fmt.Println(a, b, s.Int63() == a, s.Int63() == b)
	// Seeds equal modulo 2³¹-1 give the same sequence; 0 is special.
	s.Seed(5 + (1<<31 - 1))
	x := s.Int63()
	s.Seed(5)
	fmt.Println(x == s.Int63())
	s.Seed(0)
	fmt.Println(s.Int63())
	s.Seed(-7)
	fmt.Println(s.Int63())
	// Output:
	// 5577006791947779410 8674665223082153551 true true
	// true
	// 8717895732742165505
	// 747107023976529931
}

func ExampleRand_Uint64() {
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 4; i++ {
		fmt.Println(r.Uint64(), r.Int(), r.Int31())
	}
	// Output:
	// 5577006791947779410 8674665223082153551 1427131847
	// 13260572831089785859 3916589616287113937 1474941318
	// 9828766684487745566 1443635317331776148 208240456
	// 11998794077335055257 4751997750760398084 1747278511
}

func ExampleRand_Intn() {
	r := rand.New(rand.NewSource(7))
	fmt.Println(r.Intn(1), r.Intn(2), r.Intn(1000), r.Intn(1<<31-1))
	// Above 2³¹-1 Intn switches to Int63n.
	fmt.Println(r.Intn(1<<40), r.Intn(1<<40+3), r.Intn(math.MaxInt64))
	fmt.Println(r.Int31n(1<<20), r.Int31n(3), r.Int31n(math.MaxInt32))
	fmt.Println(r.Int63n(1<<62), r.Int63n(1e18), r.Int63n(5))
	// Output:
	// 0 0 853 1957564863
	// 295219132682 1051403441437 3267053941292884469
	// 852326 1 1420705596
	// 4231909740397749873 587514375585318182 4
}

func ExampleRand_Seed() {
	r := rand.New(rand.NewSource(1))
	fmt.Println(r.Int63(), r.Intn(100))
	r.Seed(42)
	a := []int64{r.Int63(), r.Int63(), r.Int63()}
	r.Seed(42)
	b := []int64{r.Int63(), r.Int63(), r.Int63()}
	fmt.Println(a, b)
	// Output:
	// 5577006791947779410 87
	// [3440579354231278675 608747136543856411 5571782338101878760] [3440579354231278675 608747136543856411 5571782338101878760]
}

func ExampleRand_Read() {
	r := rand.New(rand.NewSource(3))
	p := make([]byte, 5)
	n, err := r.Read(p)
	fmt.Println(n, err, p)
	// The next Read continues with the unused bytes of the last value.
	q := make([]byte, 12)
	n, err = r.Read(q)
	fmt.Println(n, err, q)
	// Seed resets the read position.
	r.Seed(3)
	n, _ = r.Read(q[:5])
	fmt.Println(n, q[:5])
	// Output:
	// 5 <nil> [133 251 231 43 96]
	// 12 <nil> [100 40 144 4 165 49 249 103 137 141 245 49]
	// 5 [133 251 231 43 96]
}

func ExampleRand_Shuffle() {
	r := rand.New(rand.NewSource(11))
	words := fields("ink runs from the corners of my mouth")
	r.Shuffle(len(words), func(i, j int) {
		words[i], words[j] = words[j], words[i]
	})
	fmt.Println(words)
	nums := make([]int, 20)
	for i := range nums {
		nums[i] = i
	}
	r.Shuffle(len(nums), func(i, j int) { nums[i], nums[j] = nums[j], nums[i] })
	fmt.Println(nums)
	// Output:
	// [the runs mouth my from corners of ink]
	// [6 13 0 11 4 15 7 12 2 14 10 16 17 8 19 3 1 5 9 18]
}

func ExampleRand_NormFloat64() {
	r := rand.New(rand.NewSource(2024))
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
	// normal mean 0.0038 var 0.9847; exponential mean 1.0024
	// 9.897039606455257 0.026373584782669924
}

func ExampleRand_Float32() {
	r := rand.New(rand.NewSource(5))
	var f32 float32
	f64 := 0.0
	for i := 0; i < 1000; i++ {
		f32 += r.Float32()
		f64 += r.Float64()
	}
	fmt.Println(f32, f64)
	// Output:
	// 498.9067 509.92120178414126
}

func ExampleNewZipf() {
	r := rand.New(rand.NewSource(42))
	fmt.Println(rand.NewZipf(r, 1, 1, 10) == nil, rand.NewZipf(r, 2, 0.5, 10) == nil)
	z := rand.NewZipf(r, 1.5, 2, 100)
	counts := make([]int, 5)
	for i := 0; i < 20; i++ {
		v := z.Uint64()
		fmt.Print(v, ",")
		if v < 5 {
			counts[v]++
		}
	}
	fmt.Println("end")
	fmt.Println(counts)
	// Output:
	// true true
	// 6,45,2,14,57,5,0,5,5,1,1,14,6,27,1,3,1,1,0,0,end
	// [3 5 1 1 0]
}

// counterSource is a Source without Uint64: Rand.Uint64 combines two Int63s.
type counterSource struct{ n int64 }

func (c *counterSource) Int63() int64 {
	c.n += 0x123456789
	return c.n & (1<<63 - 1)
}

func (c *counterSource) Seed(seed int64) { c.n = seed }

func ExampleNew() {
	r := rand.New(&counterSource{})
	fmt.Println(r.Int63(), r.Uint64(), r.Uint32(), r.Intn(10), r.Float64())
	r.Seed(100)
	fmt.Println(r.Int63())
	// Output:
	// 4886718345 7624654208486080516 9 5 3.1789143875842613e-09
	// 4886718445
}

// xorSource implements Source64: Rand.Uint64 calls its Uint64.
type xorSource struct{ x uint64 }

func (s *xorSource) Uint64() uint64 {
	s.x ^= s.x << 13
	s.x ^= s.x >> 7
	s.x ^= s.x << 17
	return s.x
}

func (s *xorSource) Int63() int64 { return int64(s.Uint64() >> 1) }

func (s *xorSource) Seed(seed int64) { s.x = uint64(seed) | 1 }

// draw takes the package's types as parameters.
func draw(r *rand.Rand, z *rand.Zipf, s rand.Source) (uint64, uint64, int64) {
	return r.Uint64(), z.Uint64(), s.Int63()
}

func ExampleSource64() {
	var s rand.Source64 = &xorSource{x: 88172645463325252}
	r := rand.New(s)
	fmt.Println(r.Uint64(), r.Int63(), r.Uint64())
	r.Seed(9)
	fmt.Println(r.Uint64())
	// Output:
	// 8748534153485358512 1520450496913367757 3453997556048239312
	// 9740427849
}

func ExampleZipf() {
	r := rand.New(rand.NewSource(8))
	z := rand.NewZipf(r, 3, 1, 5)
	src := rand.NewSource(8)
	a, b, c := draw(r, z, src)
	fmt.Println(a, b, c)
	// Output:
	// 4151935814835861840 0 4151935814835861840
}

// The top-level functions are seeded randomly: print properties only.

func ExampleIntn() {
	ok := true
	seen := make([]bool, 10)
	for i := 0; i < 1000; i++ {
		v := rand.Intn(10)
		if v < 0 || v >= 10 {
			ok = false
		} else {
			seen[v] = true
		}
		if x := rand.Int31n(7); x < 0 || x >= 7 {
			ok = false
		}
		if x := rand.Int63n(1 << 40); x < 0 || x >= 1<<40 {
			ok = false
		}
		if rand.Int63() < 0 || rand.Int31() < 0 || rand.Int() < 0 {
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
		f := rand.Float64()
		g := rand.Float32()
		if f < 0 || f >= 1 || g < 0 || g >= 1 {
			ok = false
		}
		if e := rand.ExpFloat64(); e <= 0 || !finite(e) {
			ok = false
		}
		if x := rand.NormFloat64(); !finite(x) {
			ok = false
		}
	}
	distinct := rand.Uint64() != rand.Uint64() || rand.Uint32() != rand.Uint32()
	fmt.Println(ok, distinct)
	// Output:
	// true true
}

func ExamplePerm() {
	p := rand.Perm(10)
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
	rand.Shuffle(len(numbers), func(i, j int) {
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

func ExampleRead() {
	rand.Seed(1) // a no-op since Go 1.24
	p := make([]byte, 64)
	n, err := rand.Read(p)
	nonzero := false
	for _, b := range p {
		nonzero = nonzero || b != 0
	}
	fmt.Println(n, err, nonzero)
	// Output:
	// 64 <nil> true
}

var sink int64

func BenchmarkInt63(b *testing.B) {
	r := rand.New(rand.NewSource(1))
	for i := 0; i < b.N; i++ {
		sink += r.Int63()
	}
}

func BenchmarkFloat64(b *testing.B) {
	r := rand.New(rand.NewSource(1))
	for i := 0; i < b.N; i++ {
		sink += int64(r.Float64() * 1000)
	}
}

func BenchmarkIntn1000(b *testing.B) {
	r := rand.New(rand.NewSource(1))
	for i := 0; i < b.N; i++ {
		sink += int64(r.Intn(1000))
	}
}

func BenchmarkNormFloat64(b *testing.B) {
	r := rand.New(rand.NewSource(1))
	for i := 0; i < b.N; i++ {
		sink += int64(r.NormFloat64() * 1000)
	}
}

func BenchmarkPerm30(b *testing.B) {
	r := rand.New(rand.NewSource(1))
	for i := 0; i < b.N; i++ {
		sink += int64(r.Perm(30)[0])
	}
}

func BenchmarkGlobalIntn1000(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sink += int64(rand.Intn(1000))
	}
}

func BenchmarkNewSource(b *testing.B) {
	for i := 0; i < b.N; i++ {
		sink += rand.NewSource(int64(i)).Int63()
	}
}
