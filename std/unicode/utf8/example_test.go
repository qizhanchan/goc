package utf8_test

import (
	"fmt"
	"unicode/utf8"
)

// hex spells s's bytes in hex (fmt's %q / %x don't escape invalid UTF-8 in goc yet).
func hex(s string) string {
	const digits = "0123456789abcdef"
	out := ""
	for i := 0; i < len(s); i++ {
		out += digits[s[i]>>4:s[i]>>4+1] + digits[s[i]&15:s[i]&15+1]
	}
	return out
}

func show(s string) {
	b := []byte(s)
	fmt.Printf("%s len=%d count=%d/%d valid=%v/%v full=%v/%v\n", hex(s), len(s),
		utf8.RuneCountInString(s), utf8.RuneCount(b), utf8.ValidString(s), utf8.Valid(b),
		utf8.FullRuneInString(s), utf8.FullRune(b))
	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])
		r2, n2 := utf8.DecodeRune(b[i:])
		fmt.Print(" ", r, ":", n, ":", r2 == r && n2 == n, ":", utf8.RuneStart(s[i]))
		i += n
	}
	fmt.Println(" |")
	for j := len(s); j > 0; {
		r, n := utf8.DecodeLastRuneInString(s[:j])
		r2, n2 := utf8.DecodeLastRune(b[:j])
		fmt.Print(" ", r, ":", n, ":", r2 == r && n2 == n)
		j -= n
	}
	fmt.Println()
}

func Example() {
	fmt.Println(utf8.RuneError, utf8.RuneSelf, utf8.MaxRune, utf8.UTFMax)
	show("")
	show("hello, world")
	show("héllo, 世界 😀")
	show("a\xffb\xc0\xafc\xed\xa0\x80d\xf4\x90\x80\x80e")
	show("\xe4\xb8")
	show("\xf0\x9f\x98")
	show("\xe0\x80\x80\xef\xbf\xbd")
	r0, n0 := utf8.DecodeRuneInString("")
	r1, n1 := utf8.DecodeLastRuneInString("")
	fmt.Println(r0, n0, r1, n1)
	runes := []rune{0, 0x41, 0x7f, 0x80, 0x7ff, 0x800, 0xd7ff, 0xd800, 0xdfff, 0xe000, 0xfffd, 0xffff, 0x10000, 0x10ffff, 0x110000, -1}
	buf := make([]byte, 4)
	var app []byte
	for _, r := range runes {
		n := utf8.EncodeRune(buf[:], r)
		fmt.Println(r, utf8.RuneLen(r), utf8.ValidRune(r), n, buf[:n])
		app = utf8.AppendRune(app, r)
	}
	fmt.Println(len(app), app, utf8.Valid(app))
	// exhaustive round trip checksum over all code points
	sum := 0
	for r := rune(0); r <= 0x10ffff+2; r++ {
		n := utf8.EncodeRune(buf[:], r)
		d, m := utf8.DecodeRune(buf[:n])
		if utf8.ValidRune(r) && (d != r || m != n || utf8.RuneLen(r) != n) {
			fmt.Println("mismatch", r)
		}
		if !utf8.FullRune(buf[:n]) {
			fmt.Println("not full", r)
		}
		sum += n + int(buf[n-1])
	}
	fmt.Println(sum)
	// every 2-byte sequence
	cnt := 0
	for i := 0; i < 256; i++ {
		for j := 0; j < 256; j++ {
			p := []byte{byte(i), byte(j)}
			if utf8.Valid(p) {
				cnt++
			}
			if utf8.FullRune(p[:1]) {
				cnt += 2
			}
			r, n := utf8.DecodeRune(p)
			cnt += int(r)%7 + n
		}
	}
	fmt.Println(cnt)
	// Output:
	// 65533 128 1114111 4
	//  len=0 count=0/0 valid=true/true full=false/false
	//  |
	//
	// 68656c6c6f2c20776f726c64 len=12 count=12/12 valid=true/true full=true/true
	//  104:1:true:true 101:1:true:true 108:1:true:true 108:1:true:true 111:1:true:true 44:1:true:true 32:1:true:true 119:1:true:true 111:1:true:true 114:1:true:true 108:1:true:true 100:1:true:true |
	//  100:1:true 108:1:true 114:1:true 111:1:true 119:1:true 32:1:true 44:1:true 111:1:true 108:1:true 108:1:true 101:1:true 104:1:true
	// 68c3a96c6c6f2c20e4b896e7958c20f09f9880 len=19 count=11/11 valid=true/true full=true/true
	//  104:1:true:true 233:2:true:true 108:1:true:true 108:1:true:true 111:1:true:true 44:1:true:true 32:1:true:true 19990:3:true:true 30028:3:true:true 32:1:true:true 128512:4:true:true |
	//  128512:4:true 32:1:true 30028:3:true 19990:3:true 32:1:true 44:1:true 111:1:true 108:1:true 108:1:true 233:2:true 104:1:true
	// 61ff62c0af63eda08064f490808065 len=15 count=15/15 valid=false/false full=true/true
	//  97:1:true:true 65533:1:true:true 98:1:true:true 65533:1:true:true 65533:1:true:false 99:1:true:true 65533:1:true:true 65533:1:true:false 65533:1:true:false 100:1:true:true 65533:1:true:true 65533:1:true:false 65533:1:true:false 65533:1:true:false 101:1:true:true |
	//  101:1:true 65533:1:true 65533:1:true 65533:1:true 65533:1:true 100:1:true 65533:1:true 65533:1:true 65533:1:true 99:1:true 65533:1:true 65533:1:true 98:1:true 65533:1:true 97:1:true
	// e4b8 len=2 count=2/2 valid=false/false full=false/false
	//  65533:1:true:true 65533:1:true:false |
	//  65533:1:true 65533:1:true
	// f09f98 len=3 count=3/3 valid=false/false full=false/false
	//  65533:1:true:true 65533:1:true:false 65533:1:true:false |
	//  65533:1:true 65533:1:true 65533:1:true
	// e08080efbfbd len=6 count=4/4 valid=false/false full=true/true
	//  65533:1:true:true 65533:1:true:false 65533:1:true:false 65533:3:true:true |
	//  65533:3:true 65533:1:true 65533:1:true 65533:1:true
	// 65533 0 65533 0
	// 0 1 true 1 [0]
	// 65 1 true 1 [65]
	// 127 1 true 1 [127]
	// 128 2 true 2 [194 128]
	// 2047 2 true 2 [223 191]
	// 2048 3 true 3 [224 160 128]
	// 55295 3 true 3 [237 159 191]
	// 55296 -1 false 3 [239 191 189]
	// 57343 -1 false 3 [239 191 189]
	// 57344 3 true 3 [238 128 128]
	// 65533 3 true 3 [239 191 189]
	// 65535 3 true 3 [239 191 191]
	// 65536 4 true 4 [240 144 128 128]
	// 1114111 4 true 4 [244 143 191 191]
	// 1114112 -1 false 3 [239 191 189]
	// -1 -1 false 3 [239 191 189]
	// 42 [0 65 127 194 128 223 191 224 160 128 237 159 191 239 191 189 239 191 189 238 128 128 239 191 189 239 191 191 240 144 128 128 244 143 191 191 239 191 189 239 191 189] true
	// 182138112
	// 478591
}
