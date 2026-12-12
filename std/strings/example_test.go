package strings_test

import (
	"fmt"
	"strings"
	"testing"
)

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

func isVowel(r rune) bool { return strings.ContainsRune("aeiouAEIOUé", r) }

func rot13(r rune) rune {
	if r >= 'a' && r <= 'z' {
		return 'a' + (r-'a'+13)%26
	}
	if r >= 'A' && r <= 'Z' {
		return 'A' + (r-'A'+13)%26
	}
	if r == 'x' {
		return -1
	}
	return r
}

func dropX(r rune) rune {
	if r == 'x' || r == 0xE9 {
		return -1
	}
	return r
}

func show(label string, v []string) {
	fmt.Printf("%s %d %q\n", label, len(v), v)
}

func Example_basics() {
	s := "  Hello, Gopher! Hello again.  "
	fmt.Println(strings.Index(s, "Hello"), strings.LastIndex(s, "Hello"), strings.IndexByte(s, 'G'))
	fmt.Println(strings.HasPrefix(s, "  He"), strings.HasSuffix(s, ".  "), strings.Contains(s, "Gopher"))
	fmt.Printf("%q\n", strings.TrimSpace(s))
	fmt.Println(strings.ToUpper("abcXYZ"), strings.ToLower("ABCxyz"), strings.Repeat("ab", 3))
	fmt.Println(strings.Count("cheese", "e"), strings.Count("five", ""))
	fmt.Println(strings.ReplaceAll("oink oink oink", "k", "ky"))
	fmt.Println(strings.Join([]string{"a", "b", "c"}, "-"))
	for _, f := range strings.Fields("  a b  c ") {
		fmt.Printf("[%s]", f)
	}
	fmt.Println()
	for _, f := range strings.Split("a,b,,c", ",") {
		fmt.Printf("[%s]", f)
	}
	fmt.Println()
	before, after, found := strings.Cut("key=value", "=")
	fmt.Println(before, after, found)
	fmt.Println(strings.EqualFold("Go", "GO"), strings.Trim("xxhixx", "x"), strings.TrimLeft("xxhixx", "x"), strings.TrimRight("xxhixx", "x"))
	var b strings.Builder
	for i := 0; i < 3; i++ {
		b.WriteString("x")
		b.WriteByte('-')
	}
	fmt.Println(b.String(), b.Len())
	// Output:
	// 2 17 9
	// true true true
	// "Hello, Gopher! Hello again."
	// ABCXYZ abcxyz ababab
	// 3 5
	// oinky oinky oinky
	// a-b-c
	// [a][b][c]
	// [a][b][][c]
	// key value true
	// true hi hixx xxhi
	// x-x-x- 6
}

func Example_searching() {
	long := strings.Repeat("ab", 50) + "abc" + strings.Repeat("xy", 20) + "abc"
	fmt.Println(strings.Index(long, "abc"), strings.LastIndex(long, "abc"), strings.Index(long, "abd"), strings.LastIndex(long, "zz"))
	fmt.Println(strings.Index(strings.Repeat("aaaaaaaaab", 30), "aaaaaaaaaaab"), strings.Index(strings.Repeat("a", 200)+"b", strings.Repeat("a", 40)+"b"))
	fmt.Println(strings.Index("", ""), strings.Index("abc", ""), strings.LastIndex("abc", ""), strings.Index("abc", "abc"), strings.Index("ab", "abc"))
	fmt.Println(strings.LastIndexByte("abcabc", 'b'), strings.LastIndexByte("abc", 'z'))
	fmt.Println(strings.IndexRune("chicken", 'k'), strings.IndexRune("chicken", 'd'), strings.IndexRune("héllo, 世界", 0x4E16), strings.IndexRune("a\xffb", 0xFFFD), strings.IndexRune("abc", -1))
	fmt.Println(strings.IndexAny("golang", "ny"), strings.IndexAny("golang", "xyz"), strings.IndexAny("héllo wörld", "öx"), strings.IndexAny("long string here!", "!?"), strings.IndexAny("abc", ""))
	fmt.Println(strings.LastIndexAny("go gopher", "go"), strings.LastIndexAny("go gopher", "rodent"), strings.LastIndexAny("go gopher", "fail"), strings.LastIndexAny("wörld wörld", "ö"), strings.LastIndexAny("x", "x"))
	fmt.Println(strings.IndexFunc("Hello, 世界", func(r rune) bool { return r > 127 }), strings.IndexFunc("abc", isDigit), strings.IndexFunc("ab12", isDigit))
	fmt.Println(strings.LastIndexFunc("go 123", isDigit), strings.LastIndexFunc("123 go", isDigit), strings.LastIndexFunc("go", isDigit))
	fmt.Println(strings.ContainsAny("failure", "ui"), strings.ContainsAny("foo", ""), strings.ContainsRune("aardvark", 97), strings.ContainsRune("timeout", 'z'))
	fmt.Println(strings.ContainsFunc("hello", isVowel), strings.ContainsFunc("rhythm", isVowel))
	fmt.Println(strings.Count("aaaaa", "aa"), strings.Count("héllo", ""), strings.Count("abcabcabc", "bc"))
	fmt.Println(strings.Compare("a", "b"), strings.Compare("b", "a"), strings.Compare("x", "x"), strings.Compare("", "a"))
	fmt.Println(strings.Clone("clone me"), strings.Clone("") == "")
	// Output:
	// 100 143 -1 -1
	// -1 160
	// 0 0 3 0 -1
	// 4 -1
	// 4 -1 8 1 -1
	// 4 -1 8 16 -1
	// 4 8 -1 8 0
	// 7 -1 2
	// 5 2 -1
	// true false true false
	// true false
	// 2 6 3
	// -1 1 0 -1
	// clone me true
}

func Example_folding() {
	fmt.Println(strings.EqualFold("Straße", "STRASSE"), strings.EqualFold("ǅ", "ǆ"), strings.EqualFold("K", "K"), strings.EqualFold("σ", "Σ"), strings.EqualFold("ς", "Σ"))
	fmt.Println(strings.EqualFold("Gopher", "gophers"), strings.EqualFold("héllo", "HÉLLO"), strings.EqualFold("a\xffb", "A\xffB"), strings.EqualFold("ſ", "S"))
	fmt.Println(strings.ToUpper("héllo wörld ǆ ß ſ"), strings.ToLower("HÉLLO ΣΑΣ İ"), strings.ToTitle("loud ǆ noises"))
	fmt.Println(strings.ToUpper("ALREADY"), strings.ToLower("already"), strings.ToUpper("a\xffb"))
	fmt.Println(strings.Title("hello wörld-foo_bar ½x 3d éclair"))
	fmt.Println(strings.Map(rot13, "'Twas brillig and the slithy gopher..."), strings.Map(dropX, "xaxéxb"), strings.Map(dropX, "abc"))
	fmt.Printf("%q %q\n", strings.Map(func(r rune) rune { return r }, "a\xffb"), strings.Map(func(r rune) rune {
		if r == 0xFFFD {
			return '?'
		}
		return r + 1
	}, "a\xffb"))
	fmt.Printf("%q %q %q\n", strings.ToValidUTF8("a\xff\xfeb\xc0", "?"), strings.ToValidUTF8("ok", "?"), strings.ToValidUTF8("\xed\xa0\x80x", "�"))
	// Output:
	// false true true true true
	// false true true true
	// HÉLLO WÖRLD Ǆ ß S héllo σασ i LOUD ǅ NOISES
	// ALREADY already A�B
	// Hello Wörld-Foo_bar ½x 3d Éclair
	// 'Gjnf oevyyvt naq gur fyvgul tbcure... ab abc
	// "a�b" "b?c"
	// "a?b?" "ok" "�x"
}

func Example_trimming() {
	fmt.Printf("%q %q %q\n", strings.TrimSpace(" \t\n Hello, Gophers \n\t\r\n"), strings.TrimSpace("   wide 　"), strings.TrimSpace("   "))
	fmt.Printf("%q %q %q\n", strings.Trim("¡¡¡Hello, Gophers!!!", "!¡"), strings.TrimLeft("¡¡¡Hello, Gophers!!!", "!¡"), strings.TrimRight("¡¡¡Hello, Gophers!!!", "!¡"))
	fmt.Printf("%q %q %q\n", strings.Trim("  abc  ", ""), strings.Trim("aaa", "a"), strings.TrimRight("abc,;;", ",;"))
	fmt.Printf("%q %q %q\n", strings.TrimFunc("123abc456", isDigit), strings.TrimLeftFunc("123abc456", isDigit), strings.TrimRightFunc("123abc456世", func(r rune) bool { return r > 127 || isDigit(r) }))
	fmt.Printf("%q %q\n", strings.TrimPrefix("prefix-body", "prefix-"), strings.TrimSuffix("body.go", ".goc"))
	a, ok := strings.CutPrefix("Gopher", "Go")
	b, ok2 := strings.CutPrefix("Gopher", "ph")
	fmt.Println(a, ok, b, ok2)
	c, ok3 := strings.CutSuffix("Gopher", "er")
	d, ok4 := strings.CutSuffix("Gopher", "Go")
	fmt.Println(c, ok3, d, ok4)
	x, y, f := strings.CutLast("a/b/c", "/")
	fmt.Println(x, y, f)
	x, y, f = strings.CutLast("abc", "/")
	fmt.Println(x, y, f)
	x, y, f = strings.Cut("abc", "/")
	fmt.Println(x, y, f)
	// Output:
	// "Hello, Gophers" "wide" ""
	// "Hello, Gophers" "Hello, Gophers!!!" "¡¡¡Hello, Gophers"
	// "  abc  " "" "abc"
	// "abc" "abc456" "123abc"
	// "body" "body.go"
	// pher true Gopher false
	// Goph true Gopher false
	// a/b c true
	// abc  false
	// abc  false
}

func Example_splitting() {
	show("split", strings.Split("a,b,c", ","))
	show("split-empty-sep", strings.Split("héllo", ""))
	show("split-empty", strings.Split("", ","))
	show("split-none", strings.Split("abc", "x"))
	show("splitn2", strings.SplitN("a,b,c,d", ",", 2))
	show("splitn0", strings.SplitN("a,b,c,d", ",", 0))
	show("splitn-1", strings.SplitN("a,b,c,d", ",", -1))
	show("splitn-runes", strings.SplitN("héllo", "", 3))
	show("splitafter", strings.SplitAfter("a,b,c", ","))
	show("splitaftern", strings.SplitAfterN("a,b,c,d", ",", 3))
	show("fields", strings.Fields("  foo bar  baz   "))
	show("fields-unicode", strings.Fields(" a b c　d\u0085e "))
	show("fields-empty", strings.Fields("   "))
	show("fieldsfunc", strings.FieldsFunc("  foo1;bar2,baz3...", func(c rune) bool { return !(c >= 'a' && c <= 'z') && !isDigit(c) }))
	show("join", []string{strings.Join([]string{}, ","), strings.Join([]string{"solo"}, ","), strings.Join([]string{"a", "b", "c"}, ", ")})
	fmt.Printf("%q %q\n", strings.Repeat("-", 0), strings.Repeat("na", 4))
	fmt.Println(strings.Replace("oink oink oink", "k", "ky", 2), strings.Replace("oink oink oink", "oink", "moo", -1))
	fmt.Println(strings.Replace("héllo", "", "|", -1), strings.Replace("abc", "", "-", 2), strings.Replace("abc", "b", "b", -1), strings.Replace("abc", "z", "y", -1))
	fmt.Println(strings.ReplaceAll("aaaa", "aa", "b"), strings.ReplaceAll("abc", "", "."))
	// Output:
	// split 3 ["a" "b" "c"]
	// split-empty-sep 5 ["h" "é" "l" "l" "o"]
	// split-empty 1 [""]
	// split-none 1 ["abc"]
	// splitn2 2 ["a" "b,c,d"]
	// splitn0 0 []
	// splitn-1 4 ["a" "b" "c" "d"]
	// splitn-runes 3 ["h" "é" "llo"]
	// splitafter 3 ["a," "b," "c"]
	// splitaftern 3 ["a," "b," "c,d"]
	// fields 3 ["foo" "bar" "baz"]
	// fields-unicode 5 ["a" "b" "c" "d" "e"]
	// fields-empty 0 []
	// fieldsfunc 3 ["foo1" "bar2" "baz3"]
	// join 3 ["" "solo" "a, b, c"]
	// "" "nananana"
	// oinky oinky oink moo moo moo
	// |h|é|l|l|o| -a-bc abc abc
	// bb .a.b.c.
}

func Example_iterators() {
	for line := range strings.Lines("one\ntwo\r\nthree") {
		fmt.Printf("line %q\n", line)
	}
	for part := range strings.SplitSeq("a,b,,c", ",") {
		fmt.Printf("[%s]", part)
	}
	fmt.Println()
	for part := range strings.SplitSeq("héy", "") {
		fmt.Printf("[%s]", part)
	}
	fmt.Println()
	for part := range strings.SplitAfterSeq("a,b,c", ",") {
		fmt.Printf("[%s]", part)
	}
	fmt.Println()
	for part := range strings.FieldsSeq("  x  y z ") {
		fmt.Printf("[%s]", part)
	}
	fmt.Println()
	for part := range strings.FieldsFuncSeq("a1b22c333", isDigit) {
		fmt.Printf("[%s]", part)
		if part == "b" {
			break
		}
	}
	fmt.Println()
	// Output:
	// line "one\n"
	// line "two\r\n"
	// line "three"
	// [a][b][][c]
	// [h][é][y]
	// [a,][b,][c]
	// [x][y][z]
	// [a][b]
}

func Example_builder() {
	var b strings.Builder
	fmt.Println(b.Len(), b.Cap(), b.String() == "")
	b.Grow(64)
	fmt.Println(b.Len(), b.Cap() >= 64)
	n, err := b.WriteString("héllo")
	fmt.Println(n, err)
	n, err = b.WriteRune(0x4E16)
	fmt.Println(n, err)
	n, err = b.WriteRune(-5)
	fmt.Println(n, err)
	err = b.WriteByte('!')
	fmt.Println(err)
	n, err = b.Write([]byte(" bytes"))
	fmt.Println(n, err)
	fmt.Printf("%q %d\n", b.String(), b.Len())
	b.Reset()
	fmt.Println(b.Len(), b.String() == "")
	b.WriteString("again")
	fmt.Println(b.String())
	// Output:
	// 0 0 true
	// 0 true
	// 6 <nil>
	// 3 <nil>
	// 3 <nil>
	// <nil>
	// 6 <nil>
	// "héllo世�! bytes" 19
	// 0 true
	// again
}

func Example_reader() {
	r := strings.NewReader("héllo, world")
	fmt.Println(r.Len(), r.Size())
	buf := make([]byte, 4)
	n, err := r.Read(buf)
	fmt.Println(n, err, string(buf[:n]), r.Len())
	c, err := r.ReadByte()
	fmt.Println(c, err)
	fmt.Println(r.UnreadByte(), r.UnreadByte(), r.Len())
	ch, size, err := r.ReadRune()
	fmt.Println(ch, size, err)
	ch, size, err = r.ReadRune()
	fmt.Println(ch, size, err)
	fmt.Println(r.UnreadRune())
	fmt.Println(r.UnreadRune())
	pos, err := r.Seek(-5, 2)
	fmt.Println(pos, err)
	n, err = r.Read(buf)
	fmt.Println(n, err, string(buf[:n]))
	pos, err = r.Seek(2, 1)
	fmt.Println(pos, err)
	pos, err = r.Seek(-1, 0)
	fmt.Println(pos, err)
	pos, err = r.Seek(0, 7)
	fmt.Println(pos, err)
	n, err = r.ReadAt(buf, 7)
	fmt.Println(n, err, string(buf[:n]))
	n, err = r.ReadAt(buf, 11)
	fmt.Println(n, err, string(buf[:n]))
	n, err = r.ReadAt(buf, 100)
	fmt.Println(n, err)
	n, err = r.ReadAt(buf, -1)
	fmt.Println(n, err)
	r.Seek(100, 0)
	n, err = r.Read(buf)
	fmt.Println(n, err, r.Len())
	_, _, err = r.ReadRune()
	fmt.Println(err)
	_, err = r.ReadByte()
	fmt.Println(err)
	r.Reset("new data")
	var sb strings.Builder
	r.ReadByte()
	m, err := r.WriteTo(&sb)
	fmt.Println(m, err, sb.String(), r.Len())
	m, err = r.WriteTo(&sb)
	fmt.Println(m, err)
	r.Reset("")
	fmt.Println(r.UnreadByte())
	fmt.Println(r.UnreadRune())
	// Output:
	// 13 13
	// 4 <nil> hél 9
	// 108 <nil>
	// <nil> <nil> 10
	// 108 1 <nil>
	// 108 1 <nil>
	// <nil>
	// strings.Reader.UnreadRune: previous operation was not ReadRune
	// 8 <nil>
	// 4 <nil> worl
	// 14 <nil>
	// 0 strings.Reader.Seek: negative position
	// 0 strings.Reader.Seek: invalid whence
	// 4 <nil>  wor
	// 2 EOF ld
	// 0 EOF
	// 0 strings.Reader.ReadAt: negative offset
	// 0 EOF 0
	// EOF
	// EOF
	// 7 <nil> ew data 0
	// 0 <nil>
	// strings.Reader.UnreadByte: at beginning of string
	// strings.Reader.UnreadRune: at beginning of string
}

func Example_replacer() {
	r := strings.NewReplacer("<", "&lt;", ">", "&gt;", "&", "&amp;")
	fmt.Println(r.Replace("This is <b>HTML</b> & more!"))
	r2 := strings.NewReplacer("a", "1", "aa", "2", "aaa", "3")
	fmt.Println(r2.Replace("aaaa"), r2.Replace("baaac"))
	r3 := strings.NewReplacer("aaa", "3", "aa", "2", "a", "1")
	fmt.Println(r3.Replace("aaaa"))
	r4 := strings.NewReplacer("", "X")
	fmt.Println(r4.Replace("abc"), r4.Replace(""))
	r5 := strings.NewReplacer("a", "1", "", "-", "b", "2")
	fmt.Println(r5.Replace("abcab"))
	r6 := strings.NewReplacer("hello", "HI")
	fmt.Println(r6.Replace("hello hello hellohello hell"), r6.Replace("nothing"))
	r7 := strings.NewReplacer("a", "b", "b", "a")
	fmt.Println(r7.Replace("abba"))
	r8 := strings.NewReplacer("x", "", "y", "yy")
	fmt.Println(r8.Replace("xyxyz"))
	r9 := strings.NewReplacer("a", "A", "a", "B")
	fmt.Println(r9.Replace("banana"))
	r10 := strings.NewReplacer()
	fmt.Println(r10.Replace("unchanged"))
	var sb strings.Builder
	n, err := r.WriteString(&sb, "1 < 2 & 3 > 2")
	fmt.Println(n, err, sb.String())
	// Output:
	// This is &lt;b&gt;HTML&lt;/b&gt; &amp; more!
	// 1111 b111c
	// 31
	// XaXbXcX X
	// 1-2-c1-2-
	// HI HI HIHI hell nothing
	// baab
	// yyyyz
	// bAnAnA
	// unchanged
	// 23 <nil> 1 &lt; 2 &amp; 3 &gt; 2
}

var sink int

func BenchmarkIndex(b *testing.B) {
	text := strings.Repeat("the quick brown fox jumps over the lazy dog, ", 200)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink += strings.Index(text, "lazy cat")
	}
}

func BenchmarkFields(b *testing.B) {
	text := strings.Repeat("the quick brown fox jumps over the lazy dog, ", 200)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink += len(strings.Fields(text))
	}
}

func BenchmarkReplaceAll(b *testing.B) {
	text := strings.Repeat("the quick brown fox jumps over the lazy dog, ", 200)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink += len(strings.ReplaceAll(text, "fox", "wolf"))
	}
}

func BenchmarkToUpper(b *testing.B) {
	text := strings.Repeat("the quick brown fox jumps over the lazy dog, ", 200)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink += len(strings.ToUpper(text))
	}
}
