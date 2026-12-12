package utf16_test

import (
	"fmt"
	"unicode/utf16"
)

func Example() {
	runes := []rune{0x41, 0xe9, 0x4e2d, 0xfffd, 0x10000, 0x1f600, 0x10ffff, 0xd800, 0xdfff, 0x110000, -1}
	for _, r := range runes {
		r1, r2 := utf16.EncodeRune(r)
		fmt.Println(r, utf16.IsSurrogate(r), utf16.RuneLen(r), r1, r2, utf16.DecodeRune(r1, r2))
	}
	enc := utf16.Encode(runes)
	fmt.Println(len(enc), enc)
	dec := utf16.Decode(enc)
	fmt.Println(len(dec), dec)
	bad := []uint16{0x41, 0xd800, 0x42, 0xdc00, 0xd83d, 0xde00, 0xd800}
	fmt.Println(utf16.Decode(bad))
	var a []uint16
	for _, r := range runes {
		a = utf16.AppendRune(a, r)
	}
	fmt.Println(len(a), a)
	fmt.Println(utf16.DecodeRune(0xd83d, 0x41), utf16.DecodeRune(0x41, 0xde00))
	// exhaustive round trip checksum
	sum := 0
	for r := rune(0); r <= 0x10ffff; r += 7 {
		n := utf16.RuneLen(r)
		if n == 2 {
			r1, r2 := utf16.EncodeRune(r)
			if utf16.DecodeRune(r1, r2) != r {
				fmt.Println("mismatch", r)
			}
			sum += int(r1) ^ int(r2)
		} else {
			sum += n
		}
		if utf16.IsSurrogate(r) {
			sum += 3
		}
	}
	fmt.Println(sum)
	// Output:
	// 65 false 1 65533 65533 65533
	// 233 false 1 65533 65533 65533
	// 20013 false 1 65533 65533 65533
	// 65533 false 1 65533 65533 65533
	// 65536 false 2 55296 56320 65536
	// 128512 false 2 55357 56832 128512
	// 1114111 false 2 56319 57343 1114111
	// 55296 true -1 65533 65533 65533
	// 57343 true -1 65533 65533 65533
	// 1114112 false -1 65533 65533 65533
	// -1 false -1 65533 65533 65533
	// 14 [65 233 20013 65533 55296 56320 55357 56832 56319 57343 65533 65533 65533 65533]
	// 11 [65 233 20013 65533 65536 128512 1114111 65533 65533 65533 65533]
	// [65 65533 66 65533 128512 65533]
	// 14 [65 233 20013 65533 55296 56320 55357 56832 56319 57343 65533 65533 65533 65533]
	// 65533 65533
	// 230021705
}
