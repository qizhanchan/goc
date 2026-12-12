package fmt_test

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

type point struct {
	X int
	Y string
}

var errDisk = errors.New("disk full")

type celsius struct {
	deg float64
}

func (c celsius) String() string { return fmt.Sprintf("%.1f°C", c.deg) }

func (c celsius) GoString() string { return "celsius(" + fmt.Sprint(c.deg) + ")" }

// testState is a fmt.State with fixed flags, for FormatString and Format.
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

type money struct {
	cents int
}

func (m money) Format(f fmt.State, verb rune) {
	f.Write([]byte(fmt.Sprintf("$%d via %s", m.cents, fmt.FormatString(f, verb))))
}

// oneByteReader hands out one byte per Read, like a pipe.
type oneByteReader struct {
	s string
	i int
}

func (r *oneByteReader) Read(p []byte) (int, error) {
	if r.i >= len(r.s) {
		return 0, io.EOF
	}
	p[0] = r.s[r.i]
	r.i++
	return 1, nil
}

// showf formats a through Appendf, whose format is parsed at run time.
// strState is a minimal fmt.ScanState over a string, to drive a
// fmt.Scanner by hand.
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

// word is a fmt.Scanner reading one upper-cased word.
type word struct {
	text string
}

func (w *word) Scan(state fmt.ScanState, verb rune) error {
	state.SkipSpace()
	r, _, err := state.ReadRune()
	if err != nil {
		return err
	}
	state.UnreadRune()
	tok, err := state.Token(true, unicode.IsLetter)
	w.text = strings.ToUpper(string(tok)) + fmt.Sprintf("(%c %c)", r, verb)
	return err
}

func showf(format string, a any) {
	fmt.Println(format, "=>", string(fmt.Appendf(nil, format, a)))
}

func Example_verbs() {
	fmt.Printf("%d %b %o %O %x %X %c %q %U\n", 42, 5, 8, 8, 255, 255, 'G', 'G', 0x1F600)
	fmt.Printf("%.3d|%.0d|%.2s|%.1f|%.3e|%.4g\n", 7, 0, "hello", 2.25, 1234.5678, 3.14159265)
	fmt.Printf("%t %v %s %q %x %X\n", true, "str", "str", "str", "str", "str")
	fmt.Printf("%q\n", "tab\there\x00\xffé ")
	fmt.Printf("%v %e %E %f %g %G %x %b\n", 1e21, 1e-7, 1e-7, 2.5, 1e-7, 1e-7, 1.0, 1.0)
	fmt.Printf("%v %v %v\n", float32(0.1), 100000000.0, -0.0)
	fmt.Printf("%d %v %x\n", int8(-128), uint8(200), uint64(18446744073709551615))
	// Output:
	// 42 101 10 0o10 ff FF G 'G' U+1F600
	// 007||he|2.2|1.235e+03|3.142
	// true str str "str" 737472 737472
	// "tab\there\x00\xffé\u2028"
	// 1e+21 1.000000e-07 1.000000E-07 2.500000 1e-07 1E-07 0x1p+00 4503599627370496p-52
	// 0.1 1e+08 0
	// -128 200 ffffffffffffffff
}

func Example_composite() {
	fmt.Println(point{1, "a"}, []int{1, 2, 3}, [2]string{"x", "y"})
	fmt.Println(map[string]int{"z": 1, "a": 2}, map[int]bool{3: true, 1: false})
	b := []byte("hi")
	fmt.Printf("%v %s %q %x %X %d\n", b, b, b, b, b, b)
	fmt.Printf("%q %x\n", []string{"a", "b"}, []int{10, 11})
	showf("%d", point{1, "a"})
	var err error
	fmt.Println(err, errors.New("boom"))
	fmt.Printf("%q %x %s\n", errors.New("boom"), errors.New("hi"), errors.New("e"))
	// Output:
	// {1 a} [1 2 3] [x y]
	// map[a:2 z:1] map[1:false 3:true]
	// [104 105] hi "hi" 6869 6869 [104 105]
	// ["a" "b"] [a b]
	// %d => {1 %!d(string=a)}
	// <nil> boom
	// "boom" 6869 e
}

func Example_badVerbs() {
	showf("%d", true)
	showf("%s", 5)
	showf("%t", "x")
	showf("%z", 1.5)
	showf("%!", 1)
	showf("%T", 1)
	showf("%T", "s")
	showf("%T", 1.5)
	showf("%T", uint8(1))
	showf("%T", 'x')
	// Output:
	// %d => %!d(bool=true)
	// %s => %!s(int=5)
	// %t => %!t(string=x)
	// %z => %!z(float64=1.5)
	// %! => %!!(int=1)
	// %T => int
	// %T => string
	// %T => float64
	// %T => uint8
	// %T => int32
}

func ExampleErrorf() {
	base := errDisk
	err := fmt.Errorf("write %s: %w", "log.txt", base)
	fmt.Println(err)
	fmt.Println(errors.Is(err, base), errors.Unwrap(err) == base)
	plain := fmt.Errorf("code %d", 7)
	fmt.Println(plain, errors.Unwrap(plain) == nil)
	// Output:
	// write log.txt: disk full
	// true true
	// code 7 true
}

func ExampleSprintln() {
	s := fmt.Sprintln("line")
	fmt.Printf("%q %q\n", s, fmt.Sprintln(42))
	// Output:
	// "line\n" "42\n"
}

func ExampleAppend() {
	b := []byte("x=")
	b = fmt.Append(b, 42)
	b = fmt.Appendln(b, true)
	b = fmt.Append(b, "end")
	fmt.Printf("%q\n", b)
	// Output:
	// "x=42true\nend"
}

func ExampleAppendf() {
	showf("%-6d|", 42)
	showf("%06x", 255)
	showf("%+d", 5)
	showf("% d", 5)
	showf("%#x", 255)
	showf("%#o", 8)
	showf("%#b", 5)
	showf("%8.3d|", 7)
	showf("%#U", 0x4E16)
	showf("%-10U|", 0x41)
	showf("%-16s|", "left")
	showf("%16s|", "right")
	showf("%5.2s|", "日本語")
	showf("%010s", "abc")
	showf("%+q", "é日")
	showf("%#q", "plain")
	showf("% x", "hello")
	showf("%# X", "hi")
	showf("%12x|", "hi")
	showf("%08.3f", -3.14159)
	showf("%+.2e", 12345.678)
	showf("%#g", 1.0)
	showf("%#.0f", 1.0)
	showf("%8.2f|", 3.14159)
	showf("%-8.2f|", 3.14159)
	showf("%3d", []int{1, 2, 3})
	showf("%5s|", []byte("hi"))
	showf("%+v", point{1, "a"})
	showf("%*d|", 3)
	showf("%[1]d %[1]x", 10)
	showf("%d %d", 1)
	showf("%[2]d", 1)
	showf("none", 1)
	showf("%", 1)
	showf("%w", 1)
	// Output:
	// %-6d| => 42    |
	// %06x => 0000ff
	// %+d => +5
	// % d =>  5
	// %#x => 0xff
	// %#o => 010
	// %#b => 0b101
	// %8.3d| =>      007|
	// %#U => U+4E16 '世'
	// %-10U| => U+0041    |
	// %-16s| => left            |
	// %16s| =>            right|
	// %5.2s| =>    日本|
	// %010s => 0000000abc
	// %+q => "\u00e9\u65e5"
	// %#q => `plain`
	// % x => 68 65 6c 6c 6f
	// %# X => 0X68 0X69
	// %12x| =>         6869|
	// %08.3f => -003.142
	// %+.2e => +1.23e+04
	// %#g => 1.00000
	// %#.0f => 1.
	// %8.2f| =>     3.14|
	// %-8.2f| => 3.14    |
	// %3d => [  1   2   3]
	// %5s| =>    hi|
	// %+v => {X:1 Y:a}
	// %*d| => %!d(MISSING)|
	// %[1]d %[1]x => 10 a
	// %d %d => 1 %!d(MISSING)
	// %[2]d => %!d(BADINDEX)
	// none => none%!(EXTRA int=1)
	// % => %!(NOVERB)%!(EXTRA int=1)
	// %w => %!w(int=1)
}

func ExampleSscan() {
	var n int
	var s string
	var f float64
	var b bool
	var u8 uint8
	c, err := fmt.Sscan("  42 rest", &n)
	fmt.Println(c, err, n)
	c, err = fmt.Sscan("abc", &n)
	fmt.Println(c, err, n)
	c, err = fmt.Sscan("", &n)
	fmt.Println(c, err)
	c, err = fmt.Sscan("\n\n hello world", &s)
	fmt.Println(c, err, s)
	c, err = fmt.Sscan("3.25e2", &f)
	fmt.Println(c, err, f)
	c, err = fmt.Sscan("TRUE", &b)
	fmt.Println(c, err, b)
	c, err = fmt.Sscan("300", &u8)
	fmt.Println(c, err, u8)
	c, err = fmt.Sscan("0x1F", &n)
	fmt.Println(c, err, n)
	c, err = fmt.Sscan("99999999999999999999", &n)
	fmt.Println(c, err)
	// Output:
	// 1 <nil> 42
	// 0 expected integer 42
	// 0 EOF
	// 1 <nil> hello
	// 1 <nil> 325
	// 1 <nil> true
	// 0 unsigned integer overflow on token 300 0
	// 1 <nil> 31
	// 0 strconv.ParseInt: parsing "99999999999999999999": value out of range
}

func ExampleSscan_operands() {
	var name string
	var age int
	var ok bool
	c, err := fmt.Sscan("ada 36 true", &name, &age, &ok)
	fmt.Println(c, err, name, age, ok)
	c, err = fmt.Sscan("bob x", &name, &age)
	fmt.Println(c, err, name, age)
	c, err = fmt.Sscanf("7-8", "%d-%d", &age, &c)
	fmt.Println(c, err, age)
	var a, b int
	c, err = fmt.Sscanf("1 2", "%d %d %d", &a, &b)
	fmt.Println(c, err, a, b)
	c, err = fmt.Sscanf("1 2 3", "%d %d", &a, &b, &age)
	fmt.Println(c, err, a, b)
	// Output:
	// 3 <nil> ada 36 true
	// 1 expected integer bob 36
	// 2 <nil> 7
	// 2 too few operands for format '%d' 1 2
	// 2 too many operands 1 2
}

func ExampleSscanln() {
	var n int
	c, err := fmt.Sscanln("7 \n", &n)
	fmt.Println(c, err, n)
	c, err = fmt.Sscanln("8 9", &n)
	fmt.Println(c, err, n)
	c, err = fmt.Sscanln("\n10", &n)
	fmt.Println(c, err, n)
	// Output:
	// 1 <nil> 7
	// 1 expected newline 8
	// 0 unexpected newline 8
}

func ExampleSscanf() {
	var n int
	var s string
	c, err := fmt.Sscanf("age: 31", "age: %d", &n)
	fmt.Println(c, err, n)
	c, err = fmt.Sscanf("12345", "%3d", &n)
	fmt.Println(c, err, n)
	c, err = fmt.Sscanf("ff", "%x", &n)
	fmt.Println(c, err, n)
	c, err = fmt.Sscanf("U+1F600", "%U", &n)
	fmt.Println(c, err, n)
	c, err = fmt.Sscanf(`"a\tb" tail`, "%q", &s)
	fmt.Printf("%d %v %q\n", c, err, s)
	c, err = fmt.Sscanf("68656c6c6f", "%x", &s)
	fmt.Println(c, err, s)
	c, err = fmt.Sscanf("5%", "%d%%", &n)
	fmt.Println(c, err, n)
	c, err = fmt.Sscanf("5 6", "%d %d", &n)
	fmt.Println(c, err)
	c, err = fmt.Sscanf("5", "five", &n)
	fmt.Println(c, err)
	c, err = fmt.Sscanf("abcdef", "%3s", &s)
	fmt.Println(c, err, s)
	// Output:
	// 1 <nil> 31
	// 1 <nil> 123
	// 1 <nil> 255
	// 1 <nil> 128512
	// 1 <nil> "a\tb"
	// 1 <nil> hello
	// 1 <nil> 5
	// 1 too few operands for format '%d'
	// 0 input does not match format
	// 1 <nil> abc
}

func ExampleFscan() {
	r := &oneByteReader{s: "  17 next\n1\n2\n"}
	var n int
	var s string
	c, err := fmt.Fscan(r, &n)
	fmt.Println(c, err, n)
	c, err = fmt.Fscan(r, &s)
	fmt.Println(c, err, s)
	c, err = fmt.Fscanln(r, &n)
	fmt.Println(c, err, n)
	c, err = fmt.Fscanf(r, "%d\n", &n)
	fmt.Println(c, err, n)
	c, err = fmt.Fscan(r, &s)
	fmt.Println(c, err)
	// Output:
	// 1 <nil> 17
	// 1 <nil> next
	// 1 <nil> 1
	// 1 <nil> 2
	// 0 EOF
}

func ExampleStringer() {
	var s fmt.Stringer = celsius{21.5}
	var g fmt.GoStringer = celsius{21.5}
	fmt.Println(s.String(), g.GoString())
	// Output:
	// 21.5°C celsius(21.5)
}

func ExampleFormatString() {
	st := &testState{flags: "-+", wid: 8, prec: 2}
	fmt.Println(fmt.FormatString(st, 'f'))
	st2 := &testState{flags: "# 0", prec: -1}
	fmt.Println(fmt.FormatString(st2, 'x'))
	var f fmt.Formatter = money{5}
	f.Format(st, 'd')
	fmt.Println(st.out.String())
	w, wok := st.Width()
	p, pok := st.Precision()
	fmt.Println(w, wok, p, pok, st.Flag('+'), st.Flag('#'))
	// Output:
	// %+-8.2f
	// % #0x
	// $5 via %+-8.2d
	// 8 true 2 true true false
}

func ExampleScanner() {
	st := &strState{s: "  hello world"}
	wd := &word{}
	var sc fmt.Scanner = wd
	err := sc.Scan(st, 'v')
	w, ok := st.Width()
	fmt.Println(err, w, ok, st.i, wd.text)
	// Output:
	// <nil> 0 false 7 HELLO(h v)
}

func BenchmarkSprintf(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = fmt.Sprintf("%d %s %v %x", i, "abc", 3.5, i)
	}
}

func BenchmarkAppendf(b *testing.B) {
	buf := []byte{}
	for i := 0; i < b.N; i++ {
		buf = fmt.Appendf(buf[:0], "%08.3f|", float64(i))
	}
}

func BenchmarkSscan(b *testing.B) {
	n := 0
	for i := 0; i < b.N; i++ {
		fmt.Sscan("12345", &n)
	}
}
