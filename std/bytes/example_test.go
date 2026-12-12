package bytes_test

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

// B and S convert between strings and byte slices; the goc version uses
// read-only views.
func B(s string) []byte { return []byte(s) }

func S(b []byte) string { return fmt.Sprintf("%q", string(b)) }

func show(label string, v [][]byte) {
	fmt.Printf("%s %d [", label, len(v))
	for i, e := range v {
		if i > 0 {
			fmt.Print(" ")
		}
		fmt.Print(S(e))
	}
	fmt.Println("]")
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

func upperOrDrop(r rune) rune {
	if r == 'x' {
		return -1
	}
	if r >= 'a' && r <= 'z' {
		return r - 32
	}
	return r
}

func Example_searching() {
	s := B("chicken kitchen")
	fmt.Println(bytes.Index(s, B("ken")), bytes.LastIndex(s, B("chen")), bytes.Index(s, B("dmr")), bytes.Index(s, B("")), bytes.LastIndex(s, B("")))
	long := append(bytes.Repeat(B("ab"), 50), B("abc")...)
	fmt.Println(bytes.Index(long, B("abc")) > 0, bytes.Index(bytes.Repeat(B("aaaaaaaaab"), 30), B("aaaaaaaaaaab")), bytes.Index(append(bytes.Repeat(B("a"), 200), 'b'), append(bytes.Repeat(B("a"), 40), 'b')))
	fmt.Println(bytes.LastIndex(append(bytes.Repeat(B("xyz"), 30), B("xyzq")...), B("xyzxyz")))
	fmt.Println(bytes.IndexByte(s, 'k'), bytes.LastIndexByte(s, 'k'), bytes.IndexByte(s, 'z'), bytes.LastIndexByte(s, 'z'))
	fmt.Println(bytes.IndexRune(B("héllo, 世界"), 0x4E16), bytes.IndexRune(B("a\xffb"), 0xFFFD), bytes.IndexRune(B("abc"), 'c'), bytes.IndexRune(B("abc"), -1))
	fmt.Println(bytes.IndexAny(B("golang"), "ny"), bytes.IndexAny(B("héllo wörld"), "öx"), bytes.IndexAny(B("\xff"), "\xff"), bytes.IndexAny(B("long string here!"), "!?"), bytes.IndexAny(B("x"), ""))
	fmt.Println(bytes.LastIndexAny(B("go gopher"), "go"), bytes.LastIndexAny(B("go gopher"), "rodent"), bytes.LastIndexAny(B("wörld wörld"), "ö"), bytes.LastIndexAny(B("a\xffb\xff"), "�"), bytes.LastIndexAny(B("q"), "q"))
	fmt.Println(bytes.IndexFunc(B("Hello, 世界"), func(r rune) bool { return r > 127 }), bytes.IndexFunc(B("abc"), isDigit), bytes.LastIndexFunc(B("go 123 x"), isDigit))
	fmt.Println(bytes.Contains(s, B("kit")), bytes.Contains(s, B("cat")), bytes.ContainsAny(s, "xyz"), bytes.ContainsAny(s, "zk"), bytes.ContainsRune(s, 'k'), bytes.ContainsFunc(s, isDigit))
	fmt.Println(bytes.Count(B("cheese"), B("e")), bytes.Count(B("five"), B("")), bytes.Count(B("aaaa"), B("aa")))
	fmt.Println(bytes.HasPrefix(s, B("chi")), bytes.HasPrefix(s, B("kit")), bytes.HasSuffix(s, B("chen")), bytes.HasSuffix(s, B("x")))
	fmt.Println(bytes.Equal(B("a"), B("a")), bytes.Equal(B("a"), B("b")), bytes.Equal(B(""), B("")))
	fmt.Println(bytes.Compare(B("a"), B("b")), bytes.Compare(B("b"), B("a")), bytes.Compare(B("ab"), B("ab")), bytes.Compare(B("ab"), B("abc")), bytes.Compare(B("abc"), B("ab")))
	fmt.Println(bytes.EqualFold(B("Go"), B("GO")), bytes.EqualFold(B("ǅ"), B("ǆ")), bytes.EqualFold(B("K"), B("K")), bytes.EqualFold(B("Straße"), B("STRASSE")), bytes.EqualFold(B("a"), B("ab")))
	// Output:
	// 4 11 -1 0 15
	// true -1 160
	// 87
	// 4 8 -1 -1
	// 8 1 2 -1
	// 4 8 0 16 -1
	// 4 8 8 3 0
	// 7 -1 5
	// true false false true true false
	// 3 5 2
	// true false true false
	// true false true
	// -1 1 0 -1 1
	// true true true false false
}

func Example_trimming() {
	fmt.Println(S(bytes.TrimSpace(B(" \t\n Hello  \n"))), S(bytes.TrimSpace(B(" x　"))), S(bytes.TrimSpace(B("  "))))
	fmt.Println(S(bytes.Trim(B("¡¡¡Hello!!!"), "!¡")), S(bytes.TrimLeft(B("xxhixx"), "x")), S(bytes.TrimRight(B("xxhixx"), "x")), S(bytes.Trim(B("abc"), "")), S(bytes.TrimRight(B("a;,"), ";,")))
	fmt.Println(S(bytes.TrimFunc(B("123abc456"), isDigit)), S(bytes.TrimLeftFunc(B("123abc456"), isDigit)), S(bytes.TrimRightFunc(B("123abc456"), isDigit)), S(bytes.TrimLeftFunc(B("123"), isDigit)))
	fmt.Println(S(bytes.TrimPrefix(B("prefix-body"), B("prefix-"))), S(bytes.TrimSuffix(B("body.go"), B(".go"))), S(bytes.TrimSuffix(B("body.go"), B(".goc"))))
	a, b, f := bytes.Cut(B("key=value"), B("="))
	fmt.Println(S(a), S(b), f)
	a, b, f = bytes.Cut(B("novalue"), B("="))
	fmt.Println(S(a), S(b), f)
	a, b, f = bytes.CutLast(B("a=b=c"), B("="))
	fmt.Println(S(a), S(b), f)
	c, ok := bytes.CutPrefix(B("Gopher"), B("Go"))
	fmt.Println(S(c), ok)
	c, ok = bytes.CutSuffix(B("Gopher"), B("Go"))
	fmt.Println(S(c), ok)
	// Output:
	// "Hello" "x" ""
	// "Hello" "hixx" "xxhi" "abc" "a"
	// "abc" "abc456" "123abc" ""
	// "body" "body" "body.go"
	// "key" "value" true
	// "novalue" "" false
	// "a=b" "c" true
	// "pher" true
	// "Gopher" false
}

func Example_splitting() {
	show("split", bytes.Split(B("a,b,c"), B(",")))
	show("split-empty", bytes.Split(B("héllo"), B("")))
	show("splitn", bytes.SplitN(B("a,b,c,d"), B(","), 2))
	show("splitn0", bytes.SplitN(B("a,b,c,d"), B(","), 0))
	show("splitn-runes", bytes.SplitN(B("héllo"), B(""), 3))
	show("splitafter", bytes.SplitAfter(B("a,b,c"), B(",")))
	show("splitaftern", bytes.SplitAfterN(B("a,b,c,d"), B(","), 3))
	show("fields", bytes.Fields(B("  foo bar  baz   ")))
	show("fields-unicode", bytes.Fields(B(" a b c ")))
	show("fieldsfunc", bytes.FieldsFunc(B("a1b22c333d"), isDigit))
	parts := bytes.Split(B("x y z"), B(" "))
	fmt.Println(S(bytes.Join(parts, B(", "))), S(bytes.Join(parts[:0], B(","))), S(bytes.Join(parts[:1], B(","))))
	fmt.Println(S(bytes.Repeat(B("na"), 3)), S(bytes.Repeat(B("x"), 0)))
	fmt.Println(S(bytes.Replace(B("oink oink oink"), B("k"), B("ky"), 2)), S(bytes.Replace(B("oink oink"), B("oink"), B("moo"), -1)), S(bytes.Replace(B("abc"), B(""), B("-"), -1)), S(bytes.Replace(B("abc"), B(""), B("-"), 2)), S(bytes.Replace(B("abc"), B("b"), B("x"), 0)))
	fmt.Println(S(bytes.ReplaceAll(B("aaaa"), B("aa"), B("b"))))
	fmt.Println(bytes.Runes(B("héllo\xff")))
	fmt.Println(S(bytes.Clone(B("clone"))))
	// Output:
	// split 3 ["a" "b" "c"]
	// split-empty 5 ["h" "é" "l" "l" "o"]
	// splitn 2 ["a" "b,c,d"]
	// splitn0 0 []
	// splitn-runes 3 ["h" "é" "llo"]
	// splitafter 3 ["a," "b," "c"]
	// splitaftern 3 ["a," "b," "c,d"]
	// fields 3 ["foo" "bar" "baz"]
	// fields-unicode 3 ["a" "b" "c"]
	// fieldsfunc 4 ["a" "b" "c" "d"]
	// "x, y, z" "" "x"
	// "nanana" ""
	// "oinky oinky oink" "moo moo" "-a-b-c-" "-a-bc" "abc"
	// "bb"
	// [104 233 108 108 111 65533]
	// "clone"
}

func Example_mapping() {
	fmt.Println(S(bytes.ToUpper(B("héllo wörld ǆ"))), S(bytes.ToLower(B("HÉLLO ΣΑΣ"))), S(bytes.ToTitle(B("loud ǆ"))), S(bytes.ToUpper(B("abc"))), S(bytes.ToLower(B("ABC"))))
	fmt.Println(S(bytes.Title(B("hello wörld-foo_bar éclair"))))
	fmt.Println(S(bytes.Map(upperOrDrop, B("axbxc\xff"))))
	fmt.Println(S(bytes.ToValidUTF8(B("a\xff\xfeb\xc0"), B("?"))), S(bytes.ToValidUTF8(B("ok"), B("?"))))
	// Output:
	// "HÉLLO WÖRLD Ǆ" "héllo σασ" "LOUD ǅ" "ABC" "abc"
	// "Hello Wörld-Foo_bar Éclair"
	// "ABC�"
	// "a?b?" "ok"
}

func Example_iterators() {
	for line := range bytes.Lines(B("one\ntwo\nthree")) {
		fmt.Print(S(line), ";")
	}
	fmt.Println()
	for part := range bytes.SplitSeq(B("a,b,,c"), B(",")) {
		fmt.Print(S(part), ";")
	}
	fmt.Println()
	for part := range bytes.SplitAfterSeq(B("a,b,c"), B(",")) {
		fmt.Print(S(part), ";")
	}
	fmt.Println()
	for part := range bytes.FieldsSeq(B("  x  y z ")) {
		fmt.Print(S(part), ";")
	}
	fmt.Println()
	for part := range bytes.FieldsFuncSeq(B("a1b22c333"), isDigit) {
		fmt.Print(S(part), ";")
	}
	fmt.Println()
	// Output:
	// "one\n";"two\n";"three";
	// "a";"b";"";"c";
	// "a,";"b,";"c";
	// "x";"y";"z";
	// "a";"b";"c";
}

func Example_buffer() {
	var b bytes.Buffer
	fmt.Println(b.Len(), b.Cap(), b.Available(), b.String() == "", len(b.Bytes()))
	b.Grow(10)
	fmt.Println(b.Len(), b.Cap() >= 10, b.Available() >= 10, len(b.AvailableBuffer()))
	n, err := b.Write(B("hello "))
	fmt.Println(n, err)
	n, err = b.WriteString("wörld")
	fmt.Println(n, err)
	fmt.Println(b.WriteByte('!'))
	n, err = b.WriteRune(0x4E16)
	fmt.Println(n, err)
	n, err = b.WriteRune('\n')
	fmt.Println(n, err)
	fmt.Println(S(b.Bytes()), b.Len(), b.String())
	p, err := b.Peek(5)
	fmt.Println(S(p), err)
	p, err = b.Peek(100)
	fmt.Println(len(p), err)
	buf := make([]byte, 3)
	n, err = b.Read(buf)
	fmt.Println(n, err, S(buf[:n]))
	fmt.Println(b.UnreadByte(), b.UnreadByte())
	c, err := b.ReadByte()
	fmt.Println(c, err)
	fmt.Println(S(b.Next(4)), b.Len())
	r, size, err := b.ReadRune()
	fmt.Println(r, size, err)
	r, size, err = b.ReadRune()
	fmt.Println(r, size, err)
	fmt.Println(b.UnreadRune(), b.UnreadRune())
	line, err := b.ReadString('d')
	fmt.Println(S(B(line)), err)
	lb, err := b.ReadBytes('\n')
	fmt.Println(S(lb), err)
	lb, err = b.ReadBytes('\n')
	fmt.Println(S(lb), err)
	n, err = b.Read(buf)
	fmt.Println(n, err)
	n, err = b.Read(buf[:0])
	fmt.Println(n, err)
	_, err = b.ReadByte()
	fmt.Println(err)
	_, _, err = b.ReadRune()
	fmt.Println(err)
	s, err := b.ReadString('x')
	fmt.Println(S(B(s)), err)
	b.WriteString("truncate me")
	b.Truncate(8)
	fmt.Println(b.String())
	b.Truncate(0)
	fmt.Println(b.Len(), b.String() == "")
	for i := 0; i < 100; i++ {
		b.WriteString("0123456789")
	}
	b.Next(995)
	fmt.Println(b.Len(), b.String())
	b.Reset()
	b.WriteString("abc")
	fmt.Println(b.String())

	b2 := bytes.NewBufferString("from string")
	var sink bytes.Buffer
	m, err := b2.WriteTo(&sink)
	fmt.Println(m, err, sink.String(), b2.Len())
	data := bytes.Repeat(B("0123456789"), 120)
	rd := bytes.NewReader(data)
	m, err = sink.ReadFrom(rd)
	fmt.Println(m, err, sink.Len())
	b3 := bytes.NewBuffer(B("initial"))
	b3.WriteString("+more")
	fmt.Println(b3.String(), b3.Len())
	fmt.Println(bytes.MinRead, bytes.ErrTooLarge)
	// Output:
	// 0 0 0 true 0
	// 0 true true 0
	// 6 <nil>
	// 6 <nil>
	// <nil>
	// 3 <nil>
	// 1 <nil>
	// "hello wörld!世\n" 17 hello wörld!世
	//
	// "hello" <nil>
	// 17 EOF
	// 3 <nil> "hel"
	// <nil> bytes.Buffer: UnreadByte: previous operation was not a successful read
	// 108 <nil>
	// "lo w" 10
	// 246 2 <nil>
	// 114 1 <nil>
	// <nil> bytes.Buffer: UnreadRune: previous operation was not a successful ReadRune
	// "rld" <nil>
	// "!世\n" <nil>
	// "" EOF
	// 0 EOF
	// 0 <nil>
	// EOF
	// EOF
	// "" EOF
	// truncate
	// 0 true
	// 5 56789
	// abc
	// 11 <nil> from string 0
	// 1200 <nil> 1211
	// initial+more 12
	// 512 bytes.Buffer: too large
}

func Example_reader() {
	r := bytes.NewReader(B("héllo, world"))
	fmt.Println(r.Len(), r.Size())
	buf := make([]byte, 4)
	n, err := r.Read(buf)
	fmt.Println(n, err, S(buf[:n]), r.Len())
	c, err := r.ReadByte()
	fmt.Println(c, err)
	fmt.Println(r.UnreadByte(), r.Len())
	ch, size, err := r.ReadRune()
	fmt.Println(ch, size, err)
	fmt.Println(r.UnreadRune())
	fmt.Println(r.UnreadRune())
	pos, err := r.Seek(-5, 2)
	fmt.Println(pos, err)
	n, err = r.Read(buf)
	fmt.Println(n, err, S(buf[:n]))
	pos, err = r.Seek(1, 1)
	fmt.Println(pos, err)
	pos, err = r.Seek(-1, 0)
	fmt.Println(pos, err)
	pos, err = r.Seek(0, 9)
	fmt.Println(pos, err)
	n, err = r.ReadAt(buf, 7)
	fmt.Println(n, err, S(buf[:n]))
	n, err = r.ReadAt(buf, 11)
	fmt.Println(n, err, S(buf[:n]))
	n, err = r.ReadAt(buf, 50)
	fmt.Println(n, err)
	n, err = r.ReadAt(buf, -2)
	fmt.Println(n, err)
	r.Seek(50, 0)
	n, err = r.Read(buf)
	fmt.Println(n, err)
	_, _, err = r.ReadRune()
	fmt.Println(err)
	_, err = r.ReadByte()
	fmt.Println(err)
	r.Reset(B("reset data"))
	var sink bytes.Buffer
	r.ReadByte()
	m, err := r.WriteTo(&sink)
	fmt.Println(m, err, sink.String(), r.Len())
	m, err = r.WriteTo(&sink)
	fmt.Println(m, err)
	r.Reset(B(""))
	fmt.Println(r.UnreadByte())
	fmt.Println(r.UnreadRune())
	// Output:
	// 13 13
	// 4 <nil> "hél" 9
	// 108 <nil>
	// <nil> 9
	// 108 1 <nil>
	// <nil>
	// bytes.Reader.UnreadRune: previous operation was not ReadRune
	// 8 <nil>
	// 4 <nil> "worl"
	// 13 <nil>
	// 0 bytes.Reader.Seek: negative position
	// 0 bytes.Reader.Seek: invalid whence
	// 4 <nil> " wor"
	// 2 EOF "ld"
	// 0 EOF
	// 0 bytes.Reader.ReadAt: negative offset
	// 0 EOF
	// EOF
	// EOF
	// 9 <nil> eset data 0
	// 0 <nil>
	// bytes.Reader.UnreadByte: at beginning of slice
	// bytes.Reader.UnreadRune: at beginning of slice
}

var sink int

func BenchmarkBufferWrite(b *testing.B) {
	for i := 0; i < b.N; i++ {
		var buf bytes.Buffer
		for j := 0; j < 100; j++ {
			buf.WriteString("hello, ")
			buf.WriteByte('w')
		}
		sink += buf.Len()
	}
}

func BenchmarkIndexFields(b *testing.B) {
	src := strings.Repeat("the quick brown fox jumps over the lazy dog, ", 200)
	text := B(src)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink += bytes.Index(text, B("lazy cat")) + len(bytes.Fields(text))
	}
}
