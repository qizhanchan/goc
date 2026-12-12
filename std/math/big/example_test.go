package big_test

import (
	"fmt"
	"io"
	"math"
	"math/big"
	"math/rand"
	"strings"
	"testing"
	"unicode/utf8"
)

// testState is a fmt.State with fixed flags, width and precision.
type testState struct {
	flags string
	wid   int
	prec  int
	out   strings.Builder
}

func (s *testState) Write(b []byte) (int, error) {
	s.out.WriteString(string(b))
	return len(b), nil
}

func (s *testState) Width() (int, bool) { return s.wid, s.wid > 0 }

func (s *testState) Precision() (int, bool) { return s.prec, s.prec >= 0 }

func (s *testState) Flag(c int) bool { return strings.ContainsRune(s.flags, rune(c)) }

// strState is a minimal fmt.ScanState over a string.
type strState struct {
	s string
	i int
}

func (st *strState) ReadRune() (rune, int, error) {
	if st.i >= len(st.s) {
		return 0, 0, io.EOF
	}
	r, n := utf8.DecodeRuneInString(st.s[st.i:])
	st.i += n
	return r, n, nil
}

func (st *strState) UnreadRune() error {
	_, n := utf8.DecodeLastRuneInString(st.s[:st.i])
	st.i -= n
	return nil
}

func (st *strState) SkipSpace() {
	for st.i < len(st.s) && st.s[st.i] == ' ' {
		st.i++
	}
}

func (st *strState) Token(skipSpace bool, f func(rune) bool) ([]byte, error) {
	if skipSpace {
		st.SkipSpace()
	}
	start := st.i
	for st.i < len(st.s) {
		r, n := utf8.DecodeRuneInString(st.s[st.i:])
		if !f(r) {
			break
		}
		st.i += n
	}
	return []byte(st.s[start:st.i]), nil
}

func (st *strState) Width() (int, bool) { return 0, false }

func (st *strState) Read(buf []byte) (int, error) { return 0, io.EOF }

type fs struct {
	flags string
	wid   int
	prec  int
	verb  rune
}

var formats = []fs{{"", 0, -1, 'd'}, {"+", 0, -1, 'd'}, {" ", 0, -1, 'd'}, {"", 8, -1, 'd'}, {"-", 8, -1, 'd'}, {"0", 8, -1, 'x'},
	{"#", 0, -1, 'x'}, {"#", 0, -1, 'X'}, {"#", 0, -1, 'o'}, {"", 0, -1, 'O'}, {"#", 0, -1, 'b'}, {"", 0, 6, 'd'}, {"", 10, 6, 'x'}, {"", 0, -1, 'v'}, {"", 0, -1, 'q'}}

var ffmts = []fs{{"", 0, -1, 'v'}, {"", 0, 3, 'f'}, {"", 12, 3, 'e'}, {"-", 12, 2, 'E'}, {"0", 12, 2, 'f'}, {"+", 0, -1, 'g'}, {" ", 0, 4, 'G'}, {"", 0, -1, 'F'},
	{"", 0, -1, 'b'}, {"", 0, -1, 'p'}, {"", 0, 3, 'x'}, {"", 0, -1, 'd'}}

func ExampleInt_arith() {
	a := big.NewInt(1234567890123)
	b := big.NewInt(-987654321)
	z := new(big.Int)
	fmt.Println(z.Add(a, b).String(), z.Sub(a, b).String(), z.Mul(a, b).String())
	fmt.Println(z.Quo(a, b).String(), z.Rem(a, b).String(), z.Div(a, b).String(), z.Mod(a, b).String())
	q, r := new(big.Int), new(big.Int)
	q.QuoRem(a, b, r)
	fmt.Println(q.String(), r.String())
	q.DivMod(a, b, r)
	fmt.Println(q.String(), r.String())
	fmt.Println(z.Neg(a).String(), z.Abs(b).String(), a.Sign(), b.Sign(), z.SetInt64(0).Sign())
	fmt.Println(a.Cmp(b), b.Cmp(a), a.Cmp(a), a.CmpAbs(b), z.Set(a).String())
	fmt.Println(z.SetUint64(18446744073709551615).String(), z.IsUint64(), z.IsInt64())
	fmt.Println(a.Int64(), a.Uint64(), b.Int64(), a.IsInt64(), b.IsUint64())
	// aliasing: the receiver may be an operand
	f := big.NewInt(1)
	g := big.NewInt(1)
	for i := 0; i < 100; i++ {
		f.Add(f, g)
		f, g = g, f
	}
	fmt.Println(g.String())
	x := big.NewInt(7)
	x.Mul(x, x)
	x.Sub(x, big.NewInt(1))
	fmt.Println(x.String())
	// Output:
	// 1233580235802 1235555544444 -1219326311247834171483
	// -1249 987643194 -1249 987643194
	// -1249 987643194
	// -1249 987643194
	// -1234567890123 987654321 1 -1 0
	// 1 -1 0 1 1234567890123
	// 18446744073709551615 true false
	// 1234567890123 1234567890123 -987654321 true false
	// 927372692193078999176
	// 48
}

func ExampleInt_divide() {
	for _, c := range [][2]int64{{7, 2}, {-7, 2}, {7, -2}, {-7, -2}, {5, 2}, {-5, 2}, {6, 4}, {6, 3}} {
		x, y := big.NewInt(c[0]), big.NewInt(c[1])
		for _, m := range []big.RoundingMode{big.Trunc, big.Floor, big.Round, big.Ceil} {
			q, r := new(big.Int), new(big.Int)
			q.Divide(x, y, r, m)
			fmt.Printf("%s/%s %s: q=%s r=%s\n", x.String(), y.String(), m.String(), q.String(), r.String())
		}
	}
	// Output:
	// 7/2 ToZero: q=3 r=1
	// 7/2 ToNegativeInf: q=3 r=1
	// 7/2 ToNearestEven: q=4 r=-1
	// 7/2 ToPositiveInf: q=4 r=-1
	// -7/2 ToZero: q=-3 r=-1
	// -7/2 ToNegativeInf: q=-4 r=1
	// -7/2 ToNearestEven: q=-4 r=1
	// -7/2 ToPositiveInf: q=-3 r=-1
	// 7/-2 ToZero: q=-3 r=1
	// 7/-2 ToNegativeInf: q=-4 r=-1
	// 7/-2 ToNearestEven: q=-4 r=-1
	// 7/-2 ToPositiveInf: q=-3 r=1
	// -7/-2 ToZero: q=3 r=-1
	// -7/-2 ToNegativeInf: q=3 r=-1
	// -7/-2 ToNearestEven: q=4 r=1
	// -7/-2 ToPositiveInf: q=4 r=1
	// 5/2 ToZero: q=2 r=1
	// 5/2 ToNegativeInf: q=2 r=1
	// 5/2 ToNearestEven: q=2 r=1
	// 5/2 ToPositiveInf: q=3 r=-1
	// -5/2 ToZero: q=-2 r=-1
	// -5/2 ToNegativeInf: q=-3 r=1
	// -5/2 ToNearestEven: q=-2 r=-1
	// -5/2 ToPositiveInf: q=-2 r=-1
	// 6/4 ToZero: q=1 r=2
	// 6/4 ToNegativeInf: q=1 r=2
	// 6/4 ToNearestEven: q=2 r=-2
	// 6/4 ToPositiveInf: q=2 r=-2
	// 6/3 ToZero: q=2 r=0
	// 6/3 ToNegativeInf: q=2 r=0
	// 6/3 ToNearestEven: q=2 r=0
	// 6/3 ToPositiveInf: q=2 r=0
}

func ExampleInt_SetString() {
	z := new(big.Int)
	for _, c := range []struct {
		s    string
		base int
	}{{"123456789012345678901234567890", 10}, {"-0x1f", 0}, {"0b1011", 0}, {"0o17", 0}, {"017", 0}, {"1_000_000", 0}, {"zz", 36}, {"ZZ", 62}, {"12a", 10}, {"", 10}, {"_1", 0}, {"1__2", 0}, {"+42", 10}} {
		if _, ok := z.SetString(c.s, c.base); ok {
			fmt.Println(c.s, "->", z.String())
		} else {
			fmt.Println(c.s, "-> error")
		}
	}
	z.SetString("-255", 10)
	for _, base := range []int{2, 8, 10, 16, 36, 62} {
		fmt.Println(base, z.Text(base))
	}
	fmt.Println(string(z.Append([]byte("x="), 16)))
	// Output:
	// 123456789012345678901234567890 -> 123456789012345678901234567890
	// -0x1f -> -31
	// 0b1011 -> 11
	// 0o17 -> 15
	// 017 -> 15
	// 1_000_000 -> 1000000
	// zz -> 1295
	// ZZ -> 3843
	// 12a -> error
	//  -> error
	// _1 -> error
	// 1__2 -> error
	// +42 -> 42
	// 2 -11111111
	// 8 -377
	// 10 -255
	// 16 -ff
	// 36 -73
	// 62 -47
	// x=-ff
}

func ExampleInt_Exp() {
	z := new(big.Int)
	fmt.Println(z.Exp(big.NewInt(2), big.NewInt(100), nil).String())
	fmt.Println(z.Exp(big.NewInt(3), big.NewInt(1000), big.NewInt(1000000007)).String())
	m := new(big.Int)
	m.SetString("170141183460469231731687303715884105727", 10) // 2^127-1, odd
	fmt.Println(z.Exp(big.NewInt(12345), m, m).String())
	e := new(big.Int)
	e.SetString("123456789012345678901234567890", 10)
	m2 := new(big.Int).Lsh(big.NewInt(1), 200) // power of two
	fmt.Println(z.Exp(big.NewInt(3), e, m2).String())
	m3 := new(big.Int).Mul(m, big.NewInt(1024)) // even
	fmt.Println(z.Exp(big.NewInt(7), e, m3).String())
	fmt.Println(z.Exp(big.NewInt(3), big.NewInt(-1), big.NewInt(7)).String())
	fmt.Println(z.Exp(big.NewInt(2), big.NewInt(-1), big.NewInt(4)) == nil)
	fmt.Println(z.Exp(big.NewInt(-2), big.NewInt(3), big.NewInt(5)).String())
	// Output:
	// 1267650600228229401496703205376
	// 56888193
	// 12345
	// 1041793630003431475452926558499539302509416332734178650032201
	// 42872754011966052420627268831978860945329
	// 5
	// true
	// 2
}

func ExampleInt_GCD() {
	a, b := big.NewInt(240), big.NewInt(46)
	x, y := new(big.Int), new(big.Int)
	z := new(big.Int)
	z.GCD(x, y, a, b)
	fmt.Println(z.String(), x.String(), y.String())
	p := new(big.Int)
	p.SetString("1234567890123456789012345678901234567890", 10)
	q := new(big.Int)
	q.SetString("9876543210987654321098765432109876543210", 10)
	z.GCD(x, y, p, q)
	fmt.Println(z.String(), x.String(), y.String())
	z.GCD(nil, nil, big.NewInt(-12), big.NewInt(0))
	fmt.Println(z.String())
	fmt.Println(z.ModInverse(big.NewInt(3), big.NewInt(11)).String())
	fmt.Println(z.ModInverse(big.NewInt(4), big.NewInt(8)) == nil)
	fmt.Println(big.Jacobi(big.NewInt(2), big.NewInt(7)), big.Jacobi(big.NewInt(3), big.NewInt(7)), big.Jacobi(big.NewInt(14), big.NewInt(7)))
	for _, c := range [][2]int64{{2, 7}, {5, 11}, {3, 13}, {10, 13}, {2, 17}, {3, 17}} {
		r := new(big.Int)
		if r.ModSqrt(big.NewInt(c[0]), big.NewInt(c[1])) != nil {
			fmt.Println("sqrt", c[0], "mod", c[1], "=", r.String())
		} else {
			fmt.Println("no sqrt", c[0], "mod", c[1])
		}
	}
	// Output:
	// 2 -9 47
	// 90000000009000000000900000000090 -8 1
	// 12
	// 4
	// true
	// 1 -1 0
	// sqrt 2 mod 7 = 4
	// sqrt 5 mod 11 = 4
	// sqrt 3 mod 13 = 9
	// sqrt 10 mod 13 = 7
	// sqrt 2 mod 17 = 6
	// no sqrt 3 mod 17
}

func ExampleInt_bits() {
	a := big.NewInt(0b101100)
	b := big.NewInt(-0b11010)
	z := new(big.Int)
	fmt.Println(z.And(a, b).String(), z.Or(a, b).String(), z.Xor(a, b).String(), z.AndNot(a, b).String(), z.Not(a).String(), z.Not(b).String())
	fmt.Println(z.And(b, b).String(), z.Or(b, big.NewInt(-3)).String(), z.AndNot(b, big.NewInt(-3)).String(), z.AndNot(big.NewInt(-3), a).String(), z.Xor(b, big.NewInt(-3)).String())
	fmt.Println(z.Lsh(a, 70).String(), z.Rsh(z, 68).String(), z.Rsh(b, 2).String())
	fmt.Println(a.Bit(2), a.Bit(4), b.Bit(1), b.Bit(100), a.BitLen(), z.Lsh(a, 70).BitLen(), a.TrailingZeroBits())
	fmt.Println(z.SetBit(a, 100, 1).String(), z.SetBit(z, 100, 0).String(), z.SetBit(b, 0, 1).String())
	fmt.Println(len(z.SetInt64(1).Lsh(z, 130).Bits()), z.SetBits([]big.Word{1, 2}).String())
	// Output:
	// 36 -18 -54 8 -45 25
	// -26 -1 2 -47 27
	// 51946031311566097350656 176 -7
	// 1 0 1 1 6 76 2
	// 1267650600228229401496703205420 44 -25
	// 3 36893488147419103233
}

func ExampleInt_bytes() {
	z := new(big.Int)
	z.SetString("0x0102030405060708090a0b", 0)
	fmt.Println(z.Bytes())
	buf := make([]byte, 16)
	fmt.Println(z.FillBytes(buf))
	fmt.Println(new(big.Int).SetBytes([]byte{1, 0, 0, 0, 0, 0, 0, 0, 0}).String())
	g, _ := big.NewInt(-1000).GobEncode()
	fmt.Println(g)
	var d big.Int
	d.GobDecode(g)
	fmt.Println(d.String())
	t, _ := big.NewInt(-77).MarshalText()
	j, _ := big.NewInt(99).MarshalJSON()
	at, _ := big.NewInt(5).AppendText([]byte("n="))
	fmt.Println(string(t), string(j), string(at))
	fmt.Println(d.UnmarshalText([]byte("0x10")), d.String(), d.UnmarshalJSON([]byte("12")), d.String(), d.UnmarshalJSON([]byte("null")), d.String())
	fmt.Println(d.UnmarshalText([]byte("1.5")))
	// Output:
	// [1 2 3 4 5 6 7 8 9 10 11]
	// [0 0 0 0 0 1 2 3 4 5 6 7 8 9 10 11]
	// 18446744073709551616
	// [3 3 232]
	// -1000
	// -77 99 n=5
	// <nil> 16 <nil> 12 <nil> 12
	// math/big: cannot unmarshal "1.5" into a *big.Int
}

func ExampleInt_misc() {
	z := new(big.Int)
	fmt.Println(z.MulRange(1, 30).String(), z.MulRange(-5, -1).String(), z.MulRange(-3, 3).String(), z.MulRange(5, 4).String())
	fmt.Println(z.Binomial(100, 50).String(), z.Binomial(10, 3).String(), z.Binomial(3, 10).String())
	z.SetString("123456789012345678901234567890", 10)
	fmt.Println(new(big.Int).Sqrt(z).String())
	f, acc := z.Float64()
	fmt.Println(f, acc.String(), big.NewInt(1<<40).String())
	for _, s := range []string{"2", "97", "561", "1000000007", "170141183460469231731687303715884105727", "170141183460469231731687303715884105729"} {
		p, _ := new(big.Int).SetString(s, 10)
		fmt.Println(s, p.ProbablyPrime(20))
	}
	// Output:
	// 265252859812191058636308480000000 -120 0 1
	// 100891344545564193334812497256 120 0
	// 351364182882014
	// 1.2345678901234568e+29 Below 1099511627776
	// 2 true
	// 97 true
	// 561 false
	// 1000000007 true
	// 170141183460469231731687303715884105727 true
	// 170141183460469231731687303715884105729 false
}

func ExampleInt_Rand() {
	rnd := rand.New(rand.NewSource(42))
	n := new(big.Int)
	n.SetString("1000000000000000000000000000000", 10)
	z := new(big.Int)
	for i := 0; i < 4; i++ {
		fmt.Println(z.Rand(rnd, n).String())
	}
	fmt.Println(z.Rand(rnd, big.NewInt(0)).String(), z.Rand(rnd, big.NewInt(1000)).String())
	var e big.ErrNaN
	fmt.Println(e.Error() == "")
	// Output:
	// 998599196014611629532025637219
	// 64402761827704620728230326206
	// 844889992410222661269225684431
	// 74606880033160596311957675017
	// 0 852
	// true
}

func ExampleInt_Format() {
	for _, x := range []*big.Int{big.NewInt(-255), big.NewInt(0), big.NewInt(4096)} {
		for _, f := range formats {
			st := testState{flags: f.flags, wid: f.wid, prec: f.prec}
			x.Format(&st, f.verb)
			fmt.Printf("%q ", st.out.String())
		}
		fmt.Println("|")
	}
	for _, x := range []*big.Float{big.NewFloat(-3.25), big.NewFloat(1e10), new(big.Float).SetInf(false)} {
		for _, f := range ffmts {
			st := testState{flags: f.flags, wid: f.wid, prec: f.prec}
			x.Format(&st, f.verb)
			fmt.Printf("%q ", st.out.String())
		}
		fmt.Println("|")
	}
	z := new(big.Int)
	for _, c := range []struct {
		s    string
		verb rune
	}{{"  12345678901234567890 rest", 'd'}, {"0x1f", 'v'}, {"ff", 'x'}, {"777", 'o'}, {"101", 'b'}, {"12", 'q'}, {"-", 'd'}} {
		st := strState{s: c.s}
		err := z.Scan(&st, c.verb)
		fmt.Printf("%q %v %s %q\n", c.s, err, z.String(), st.s[st.i:])
	}
	f := new(big.Float)
	st := strState{s: " 1.5e3x"}
	err := f.Scan(&st, 'g')
	fmt.Println(err, f.String(), st.s[st.i:])
	r := new(big.Rat)
	st = strState{s: " -3/12 next"}
	err = r.Scan(&st, 'v')
	fmt.Println(err, r.String(), st.s[st.i:])
	st = strState{s: "1/2"}
	fmt.Println(r.Scan(&st, 'd'))
	st = strState{s: "1/0"}
	fmt.Println(r.Scan(&st, 'v'))
	// Output:
	// "-255" "-255" "-255" "    -255" "-255    " "-00000ff" "-0xff" "-0XFF" "-0377" "-0o377" "-0b11111111" "-000255" "   -0000ff" "-255" "%!q(big.Int=-255)" |
	// "0" "+0" " 0" "       0" "0       " "00000000" "0x0" "0X0" "00" "0o0" "0b0" "000000" "    000000" "0" "%!q(big.Int=0)" |
	// "4096" "+4096" " 4096" "    4096" "4096    " "00001000" "0x1000" "0X1000" "010000" "0o10000" "0b1000000000000" "004096" "    001000" "4096" "%!q(big.Int=4096)" |
	// "-3.25" "-3.250" "  -3.250e+00" "-3.25E+00   " "-00000003.25" "-3.25" "-3.25" "-3.250000" "-7318349394477056p-51" "-0x.dp+2" "-0x1.a00p+01" "%!d(*big.Float=-3.25)" |
	// "1e+10" "10000000000.000" "   1.000e+10" "1.00E+10    " "10000000000.00" "+1e+10" " 1E+10" "10000000000.000000" "5242880000000000p-19" "0x.9502f9p+34" "0x1.2a0p+33" "%!d(*big.Float=1e+10)" |
	// "+Inf" "+Inf" "        +Inf" "+Inf        " "        +Inf" "+Inf" " Inf" "+Inf" "+Inf" "+Inf" "+Inf" "%!d(*big.Float=+Inf)" |
	// "  12345678901234567890 rest" <nil> 12345678901234567890 " rest"
	// "0x1f" <nil> 31 ""
	// "ff" <nil> 255 ""
	// "777" <nil> 511 ""
	// "101" <nil> 5 ""
	// "12" Int.Scan: invalid verb 5 "12"
	// "-" number has no digits 0 ""
	// <nil> 1500 x
	// <nil> -1/4  next
	// Rat.Scan: invalid verb
	// Rat.Scan: invalid syntax
}

func ExampleInt_bigmul() {
	x := new(big.Int).MulRange(1, 600)
	y := new(big.Int).MulRange(300, 1000)
	z := new(big.Int).Mul(x, y)
	fmt.Println(len(z.String()), z.String()[:40], z.Text(16)[:40])
	q, r := new(big.Int).QuoRem(z, new(big.Int).Add(y, big.NewInt(12345)), new(big.Int))
	fmt.Println(len(q.String()), q.String()[:30], r.String()[:30])
	s := new(big.Int).Mul(z, z)
	fmt.Println(len(s.String()), new(big.Int).Sqrt(s).Cmp(z))
	// Output:
	// 3364 4991710607598836111139635185129975205970 3e69180df1f384a4b8abedc76458e95868f6a410
	// 1409 126557231622543074254186782451 394423182587195989350011362801
	// 6728 0
}

func ExampleRat() {
	a := big.NewRat(3, -4)
	b := big.NewRat(5, 6)
	z := new(big.Rat)
	fmt.Println(z.Add(a, b).String(), z.Sub(a, b).String(), z.Mul(a, b).String(), z.Quo(a, b).String())
	fmt.Println(z.Neg(a).String(), z.Abs(a).String(), z.Inv(a).String(), a.Sign(), a.Cmp(b), a.IsInt(), z.SetInt64(4).IsInt())
	fmt.Println(a.Num().String(), a.Denom().String(), a.RatString(), z.SetFrac64(10, 4).RatString(), z.SetInt64(7).RatString())
	fmt.Println(z.SetFrac(big.NewInt(-6), big.NewInt(-9)).String(), z.SetInt(big.NewInt(3)).String(), z.SetUint64(8).String(), z.Set(b).String())
	fmt.Println(a.FloatString(3), b.FloatString(0), b.FloatString(5), big.NewRat(-1, 3).FloatString(2), big.NewRat(2, 3).FloatString(0))
	f, exact := b.Float64()
	f32, exact32 := b.Float32()
	fmt.Println(f, exact, f32, exact32)
	fmt.Println(z.SetFloat64(0.1).String(), z.SetFloat64(-2.5).String(), z.SetFloat64(math.Inf(1)) == nil)
	for _, s := range []string{"3/4", "-12/16", "1.25", "1e-3", "0x1p-2", "0b101.1", "1/0", "abc", "1.5e3", "-.5", "2/3/4"} {
		if _, ok := z.SetString(s); ok {
			fmt.Println(s, "->", z.String())
		} else {
			fmt.Println(s, "-> error")
		}
	}
	for _, r := range []*big.Rat{big.NewRat(0, 1), big.NewRat(1, 2), big.NewRat(1, 3), big.NewRat(1, 4), big.NewRat(1, 6), big.NewRat(7, 1250)} {
		n, ex := r.FloatPrec()
		fmt.Println(r.String(), n, ex)
	}
	g, _ := a.GobEncode()
	var d big.Rat
	d.GobDecode(g)
	t, _ := a.MarshalText()
	at, _ := big.NewRat(4, 2).AppendText([]byte("r="))
	fmt.Println(d.String(), string(t), string(at), d.UnmarshalText([]byte("5/10")), d.String())
	// Output:
	// 1/12 -19/12 -5/8 -9/10
	// 3/4 3/4 -4/3 -1 -1 false true
	// -3 4 -3/4 5/2 7
	// 2/3 3/1 8/1 5/6
	// -0.750 1 0.83333 -0.33 1
	// 0.8333333333333334 false 0.8333333 false
	// 3602879701896397/36028797018963968 -5/2 true
	// 3/4 -> 3/4
	// -12/16 -> -3/4
	// 1.25 -> 5/4
	// 1e-3 -> 1/1000
	// 0x1p-2 -> 1/4
	// 0b101.1 -> 11/2
	// 1/0 -> error
	// abc -> error
	// 1.5e3 -> 1500/1
	// -.5 -> -1/2
	// 2/3/4 -> error
	// 0/1 0 true
	// 1/2 1 true
	// 1/3 0 false
	// 1/4 2 true
	// 1/6 1 false
	// 7/1250 4 true
	// -3/4 -3/4 r=2 <nil> 1/2
}

func ExampleFloat_arith() {
	x := big.NewFloat(1.5)
	y := big.NewFloat(-0.25)
	z := new(big.Float)
	fmt.Println(z.Add(x, y).String(), z.Sub(x, y).String(), z.Mul(x, y).String(), z.Quo(x, y).String())
	fmt.Println(z.Neg(x).String(), z.Abs(y).String(), x.Cmp(y), y.Cmp(x), x.Sign(), y.Signbit(), x.Prec(), x.Mode().String(), x.Acc().String())
	p := new(big.Float).SetPrec(200)
	p.SetInt64(1)
	p.Quo(p, big.NewFloat(3))
	fmt.Println(p.Text('g', 50), p.Acc().String(), p.MinPrec())
	q := new(big.Float).SetPrec(100).SetMode(big.ToZero)
	q.Quo(big.NewFloat(2), big.NewFloat(3))
	fmt.Println(q.Text('f', 30), q.Acc().String(), q.Mode().String())
	s := new(big.Float).SetPrec(300)
	s.Sqrt(big.NewFloat(2))
	fmt.Println(s.Text('f', 80))
	inf := new(big.Float).SetInf(true)
	fmt.Println(inf.String(), inf.IsInf(), x.IsInf(), x.IsInt(), big.NewFloat(42).IsInt())
	mant := new(big.Float)
	e := big.NewFloat(12.5).MantExp(mant)
	fmt.Println(e, mant.String(), new(big.Float).SetMantExp(mant, 10).String())
	c := new(big.Float).Copy(p)
	fmt.Println(c.Prec(), c.Text('e', 5))
	// Output:
	// 1.25 1.75 -0.375 -6
	// -1.5 0.25 1 -1 1 true 53 ToNearestEven Exact
	// 0.33333333333333333333333333333333333333333333333333 Above 200
	// 0.666666666666666666666666666666 Below ToZero
	// 1.41421356237309504880168872420969807856967187537694807317667973799073247846210704
	// -Inf true false false true
	// 4 0.78125 800
	// 200 3.33333e-01
}

func ExampleFloat_rounding() {
	modes := []big.RoundingMode{big.ToNearestEven, big.ToNearestAway, big.ToZero, big.AwayFromZero, big.ToNegativeInf, big.ToPositiveInf}
	for _, v := range []float64{2.6, 2.5, 2.1, -2.1, -2.5, -2.6} {
		fmt.Print(v)
		for _, m := range modes {
			f := new(big.Float).SetMode(m).SetFloat64(v)
			f.SetPrec(2)
			fmt.Print(" ", f.Text('g', 10), f.Acc().String())
		}
		fmt.Println()
	}
	for _, m := range modes {
		fmt.Print(m.String(), " ")
	}
	fmt.Println(big.RoundingMode(9).String(), big.Accuracy(3).String())
	// Output:
	// 2.6 3Above 3Above 2Below 3Above 2Below 3Above
	// 2.5 2Below 3Above 2Below 3Above 2Below 3Above
	// 2.1 2Below 2Below 2Below 3Above 2Below 3Above
	// -2.1 -2Above -2Above -2Above -3Below -3Below -2Above
	// -2.5 -2Above -3Below -2Above -3Below -3Below -2Above
	// -2.6 -3Below -3Below -2Above -3Below -3Below -2Above
	// ToNearestEven ToNearestAway ToZero AwayFromZero ToNegativeInf ToPositiveInf RoundingMode(9) Accuracy(3)
}

func ExampleFloat_Text() {
	x := new(big.Float).SetPrec(64)
	x.SetString("12345.6789e-3")
	for _, f := range []byte{'e', 'E', 'f', 'g', 'G', 'b', 'p', 'x'} {
		fmt.Println(string(f), x.Text(f, 6), x.Text(f, -1), x.Text(f, 0))
	}
	fmt.Println(x.Text('q', 3), new(big.Float).Text('x', 2), new(big.Float).Text('p', 0), new(big.Float).Text('b', 0))
	for _, v := range []float64{0, 1, -1, 0.5, 1e100, 1e-100, 123456789, 3.14159, math.MaxFloat64, math.SmallestNonzeroFloat64} {
		f := big.NewFloat(v)
		fmt.Println(f.String(), f.Text('g', -1), f.Text('e', 3), f.Text('x', -1))
	}
	fmt.Println(string(big.NewFloat(2.5).Append([]byte("v="), 'f', 2)))
	// Output:
	// e 1.234568e+01 1.23456789e+01 1e+01
	// E 1.234568E+01 1.23456789E+01 1E+01
	// f 12.345679 12.3456789 12
	// g 12.3457 12.3456789 1e+01
	// G 12.3457 12.3456789 1E+01
	// b 14233598692781003507p-60 14233598692781003507p-60 14233598692781003507p-60
	// p 0x.c587e69926ad12f3p+4 0x.c587e69926ad12f3p+4 0x.c587e69926ad12f3p+4
	// x 0x1.8b0fcdp+03 0x1.8b0fcd324d5a25e6p+03 0x1p+04
	// %q 0x0.00p+00 0 0
	// 0 0 0.000e+00 0x0p+00
	// 1 1 1.000e+00 0x1p+00
	// -1 -1 -1.000e+00 -0x1p+00
	// 0.5 0.5 5.000e-01 0x1p-01
	// 1e+100 1e+100 1.000e+100 0x1.249ad2594c37dp+332
	// 1e-100 1e-100 1.000e-100 0x1.bff2ee48e053p-333
	// 123456789 1.23456789e+08 1.235e+08 0x1.d6f3454p+26
	// 3.14159 3.14159 3.142e+00 0x1.921f9f01b866ep+01
	// 1.797693135e+308 1.7976931348623157e+308 1.798e+308 0x1.fffffffffffffp+1023
	// 4.940656458e-324 4.940656458412465e-324 4.941e-324 0x1p-1074
	// v=2.50
}

func ExampleFloat_Parse() {
	for _, s := range []string{"1.5", "-0x1.8p3", "1e400", "0b1.01", "0o17", "1_000.5", "Inf", "-inf", "abc", "1.5x", "0x1p-1074", ".25e+2"} {
		f, b, err := new(big.Float).SetPrec(80).Parse(s, 0)
		if err != nil {
			fmt.Println(s, "error:", err)
			continue
		}
		fmt.Println(s, b, f.Text('g', 20))
	}
	g, b, err := big.ParseFloat("3.14159265358979323846264338327950288419716939937510", 10, 200, big.ToNearestEven)
	fmt.Println(g.Text('f', 45), b, err)
	z := new(big.Float)
	_, ok := z.SetString("1e-5")
	fmt.Println(z.String(), ok)
	_, ok = z.SetString("1e")
	fmt.Println(ok)
	// Output:
	// 1.5 10 1.5
	// -0x1.8p3 16 -12
	// 1e400 10 1e+400
	// 0b1.01 2 1.25
	// 0o17 8 15
	// 1_000.5 10 1000.5
	// Inf 0 +Inf
	// -inf 0 -Inf
	// abc error: number has no digits
	// 1.5x error: expected end of string, found 'x'
	// 0x1p-1074 16 4.9406564584124654418e-324
	// .25e+2 10 25
	// 3.141592653589793238462643383279502884197169399 10 <nil>
	// 1e-05 true
	// false
}

func ExampleFloat_convert() {
	x := new(big.Float).SetPrec(100)
	x.SetString("-12345678901234567890.75")
	i := new(big.Int)
	_, acc := x.Int(i)
	fmt.Println(i.String(), acc.String())
	r := new(big.Rat)
	x.Rat(r)
	fmt.Println(r.String())
	i64, acc := x.Int64()
	u64, acc2 := x.Uint64()
	fmt.Println(i64, acc.String(), u64, acc2.String())
	i64, acc = big.NewFloat(-42.5).Int64()
	u64, acc2 = big.NewFloat(42.5).Uint64()
	fmt.Println(i64, acc.String(), u64, acc2.String())
	f64, acc := x.Float64()
	f32, acc3 := x.Float32()
	fmt.Println(f64, acc.String(), f32, acc3.String())
	f64, acc = big.NewFloat(1e300).SetMantExp(big.NewFloat(1), 5000).Float64()
	fmt.Println(f64, acc.String())
	z := new(big.Float)
	fmt.Println(z.SetInt(i).String(), z.SetRat(big.NewRat(1, 3)).String(), z.SetUint64(1<<63).String(), z.SetInt64(-7).String(), z.Set(x).String())
	fmt.Println(new(big.Float).SetPrec(10).SetRat(big.NewRat(2, 3)).Text('b', 0), new(big.Float).SetInt(new(big.Int).Lsh(big.NewInt(3), 100)).Text('p', 0))
	var inf big.Float
	inf.SetInf(false)
	ri, racc := inf.Int(i)
	fmt.Println(ri == nil, racc.String())
	g, _ := x.GobEncode()
	var d big.Float
	d.GobDecode(g)
	t, _ := x.MarshalText()
	at, _ := big.NewFloat(0.5).AppendText([]byte("f="))
	fmt.Println(d.String(), d.Prec(), string(t), string(at), d.UnmarshalText([]byte("2.25")), d.String())
	err := d.UnmarshalText([]byte("x"))
	fmt.Println(err)
	fmt.Println(big.MaxBase, big.MaxExp, big.MinExp, uint64(big.MaxPrec), big.Below.String(), big.Exact.String(), big.Above.String())
	// Output:
	// -12345678901234567890 Above
	// -49382715604938271563/4
	// -9223372036854775808 Above 0 Above
	// -42 Above 42 Exact
	// -1.2345678901234567e+19 Above -1.2345679e+19 Below
	// +Inf Above
	// -1.23456789e+19 0.3333333333 9.223372037e+18 -7 -1.23456789e+19
	// 683p-10 0x.cp+102
	// true Below
	// -1.23456789e+19 100 -1.234567890123456789075e+19 f=0.5 <nil> 2.25
	// math/big: cannot unmarshal "x" into a *big.Float (number has no digits)
	// 62 2147483647 -2147483648 4294967295 Below Exact Above
}

var sink int

var _ = math.Pi // math and rand are used by some examples only

var _ = rand.Int

var _ = io.EOF

func BenchmarkMul1000Digits(b *testing.B) {
	x := new(big.Int).Exp(big.NewInt(7), big.NewInt(1180), nil) // ~1000 digits
	y := new(big.Int).Exp(big.NewInt(3), big.NewInt(2100), nil)
	z := new(big.Int)
	for i := 0; i < b.N; i++ {
		z.Mul(x, y)
	}
	sink += z.BitLen()
}

func BenchmarkQuoRem(b *testing.B) {
	x := new(big.Int).Exp(big.NewInt(7), big.NewInt(2360), nil) // ~2000 digits
	y := new(big.Int).Exp(big.NewInt(3), big.NewInt(2100), nil) // ~1000 digits
	q, r := new(big.Int), new(big.Int)
	for i := 0; i < b.N; i++ {
		q.QuoRem(x, y, r)
	}
	sink += r.BitLen()
}

func BenchmarkExpMod(b *testing.B) {
	m := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 1279), big.NewInt(1)) // Mersenne prime
	x := big.NewInt(3)
	z := new(big.Int)
	for i := 0; i < b.N; i++ {
		z.Exp(x, m, m)
	}
	sink += z.BitLen()
}

func BenchmarkString1000Digits(b *testing.B) {
	x := new(big.Int).Exp(big.NewInt(7), big.NewInt(1180), nil)
	for i := 0; i < b.N; i++ {
		sink += len(x.String())
	}
}

func BenchmarkFloatSqrt(b *testing.B) {
	z := new(big.Float).SetPrec(1000)
	x := big.NewFloat(2)
	for i := 0; i < b.N; i++ {
		z.Sqrt(x)
	}
	sink += int(z.MinPrec())
}
