// Examples for index/suffixarray, run against Go's package
// (example_test.go) and goc's (example_test.goc).
package suffixarray_test

import (
	"bytes"
	"fmt"
	"index/suffixarray"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func ExampleIndex_Lookup() {
	index := suffixarray.New([]byte("banana"))
	offsets := index.Lookup([]byte("ana"), -1)
	for _, off := range offsets {
		fmt.Println(off)
	}

	// Output:
	// 3
	// 1
}

// randText returns n pseudo-random bytes from alphabet.
func randText(n int, alphabet string, seed uint32) string {
	var b strings.Builder
	x := seed
	for i := 0; i < n; i++ {
		x = x*1664525 + 1013904223
		b.WriteByte(alphabet[int(x>>16)%len(alphabet)])
	}
	return b.String()
}

// count returns the occurrences of sub in s, overlapping ones included.
func count(s, sub string) int {
	n := 0
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			n++
		}
	}
	return n
}

// sorted returns Lookup's (unordered) result sorted.
func sorted(ix *suffixarray.Index, s string, n int) []int {
	r := ix.Lookup([]byte(s), n)
	slices.Sort(r)
	return r
}

func compile(p string) *regexp.Regexp { return regexp.MustCompile(p) }

func bufLen(b *bytes.Buffer) int { return b.Len() }

func Example_lookup() {
	texts := []string{"", "a", "aaaaaaaa", "banana bandana banana", "mississippi", "abracadabra abracadabra",
		randText(3000, "ab", 1), randText(5000, "acgt", 2), randText(4000, "abcdefghijklmnopqrstuvwxyz ", 3),
		strings.Repeat("abc", 1000) + "x" + strings.Repeat("ab", 500), randText(2000, "\x00\xff\x80a", 4)}
	for ti, t := range texts {
		ix := suffixarray.New([]byte(t))
		fmt.Println(ti, len(ix.Bytes()), string(ix.Bytes()) == t)
		subs := []string{"a", "an", "ana", "ab", "abc", "ba", "aaa", "issi", "s", "abra", "gattaca", "cgt", "the", "x", "ab\x00", "\xff\x80", "zzz", "bcab"}
		for _, s := range subs {
			c := count(t, s)
			r := sorted(ix, s, -1)
			ok := len(r) == c
			for _, off := range r {
				if t[off:off+len(s)] != s {
					ok = false
				}
			}
			if c > 0 || len(r) > 0 {
				first := r[:]
				if len(first) > 5 {
					first = first[:5]
				}
				fmt.Printf("  %q %d %v %v %d %d\n", s, c, ok, first, len(ix.Lookup([]byte(s), 3)), len(ix.Lookup([]byte(s), 0)))
			}
		}
		fmt.Println(" ", len(ix.Lookup([]byte(""), -1)))
	}
	// Output:
	// 0 0 true
	//   0
	// 1 1 true
	//   "a" 1 true [0] 1 0
	//   0
	// 2 8 true
	//   "a" 8 true [0 1 2 3 4] 3 0
	//   "aaa" 6 true [0 1 2 3 4] 3 0
	//   0
	// 3 21 true
	//   "a" 9 true [1 3 5 8 11] 3 0
	//   "an" 6 true [1 3 8 11 16] 3 0
	//   "ana" 5 true [1 3 11 16 18] 3 0
	//   "ba" 3 true [0 7 15] 3 0
	//   0
	// 4 11 true
	//   "issi" 2 true [1 4] 2 0
	//   "s" 4 true [2 3 5 6] 3 0
	//   0
	// 5 23 true
	//   "a" 10 true [0 3 5 7 10] 3 0
	//   "ab" 4 true [0 7 12 19] 3 0
	//   "abra" 4 true [0 7 12 19] 3 0
	//   0
	// 6 3000 true
	//   "a" 1505 true [0 1 2 4 5] 3 0
	//   "ab" 762 true [2 8 11 15 17] 3 0
	//   "ba" 761 true [3 10 14 16 20] 3 0
	//   "aaa" 386 true [0 4 5 6 25] 3 0
	//   0
	// 7 5000 true
	//   "a" 1210 true [1 8 10 11 16] 3 0
	//   "aaa" 71 true [171 329 361 378 466] 3 0
	//   "gattaca" 1 true [2592] 1 0
	//   "cgt" 91 true [4 95 160 167 223] 3 0
	//   0
	// 8 4000 true
	//   "a" 133 true [14 24 26 79 82] 3 0
	//   "an" 6 true [626 1217 1305 1381 1507] 3 0
	//   "ab" 7 true [1033 1726 2725 3077 3129] 3 0
	//   "ba" 4 true [518 1438 2190 2531] 3 0
	//   "s" 129 true [162 213 255 291 302] 3 0
	//   "cgt" 1 true [90] 1 0
	//   "the" 1 true [1598] 1 0
	//   "x" 154 true [98 145 175 190 215] 3 0
	//   "zzz" 1 true [3888] 1 0
	//   0
	// 9 4001 true
	//   "a" 1500 true [0 3 6 9 12] 3 0
	//   "ab" 1500 true [0 3 6 9 12] 3 0
	//   "abc" 1000 true [0 3 6 9 12] 3 0
	//   "ba" 499 true [3002 3004 3006 3008 3010] 3 0
	//   "x" 1 true [3000] 1 0
	//   "bcab" 999 true [1 4 7 10 13] 3 0
	//   0
	// 10 2000 true
	//   "a" 505 true [10 18 21 27 29] 3 0
	//   "aaa" 33 true [74 75 76 131 145] 3 0
	//   "\xff\x80" 113 true [4 7 41 60 81] 3 0
	//   0
}

func Example_findAllIndex() {
	text := "banana bandana banana: abracadabra, abracadabra! 2026-12-06 x=1 y=22 z=333"
	ix := suffixarray.New([]byte(text))
	pats := []string{`ban(an|dan)a`, `an`, `ana`, `abra`, `a.`, `[0-9]+`, `\w=\d+`, `zzz`, `b`, `(?i)BAN`, `^ban`, `a$`, ``}
	for _, p := range pats {
		re := compile(p)
		fmt.Printf("%q %v %v %v\n", p, ix.FindAllIndex(re, -1), ix.FindAllIndex(re, 2), ix.FindAllIndex(re, 0))
	}
	big := randText(20000, "abcd", 9)
	ix2 := suffixarray.New([]byte(big))
	for _, p := range []string{`abcd`, `abc+d`, `dd(a|b)`, `a{3,}`, `[cd]ab`} {
		re := compile(p)
		all := ix2.FindAllIndex(re, -1)
		want := re.FindAllStringIndex(big, -1)
		same := len(all) == len(want)
		for i := 0; same && i < len(all); i++ {
			same = all[i][0] == want[i][0] && all[i][1] == want[i][1]
		}
		fmt.Println(p, len(all), same, len(ix2.FindAllIndex(re, 10)))
	}
	// Output:
	// "ban(an|dan)a" [[0 6] [7 14] [15 21]] [[0 6] [15 21]] []
	// "an" [[1 3] [3 5] [8 10] [11 13] [16 18] [18 20]] [[3 5] [11 13]] []
	// "ana" [[1 4] [11 14] [16 19]] [[3 6] [11 14]] []
	// "abra" [[23 27] [30 34] [36 40] [43 47]] [[30 34] [43 47]] []
	// "a." [[1 3] [3 5] [5 7] [8 10] [11 13] [13 15] [16 18] [18 20] [20 22] [23 25] [26 28] [28 30] [30 32] [33 35] [36 38] [39 41] [41 43] [43 45] [46 48]] [[5 7] [13 15]] []
	// "[0-9]+" [[49 53] [54 56] [57 59] [62 63] [66 68] [71 74]] [[49 53] [54 56]] []
	// "\\w=\\d+" [[60 63] [64 68] [69 74]] [[60 63] [64 68]] []
	// "zzz" [] [] []
	// "b" [[0 1] [7 8] [15 16] [24 25] [31 32] [37 38] [44 45]] [[0 1] [15 16]] []
	// "(?i)BAN" [[0 3] [7 10] [15 18]] [[0 3] [7 10]] []
	// "^ban" [[0 3] [7 10] [15 18]] [[0 3] [15 18]] []
	// "a$" [] [] []
	// "" [[0 0] [1 1] [2 2] [3 3] [4 4] [5 5] [6 6] [7 7] [8 8] [9 9] [10 10] [11 11] [12 12] [13 13] [14 14] [15 15] [16 16] [17 17] [18 18] [19 19] [20 20] [21 21] [22 22] [23 23] [24 24] [25 25] [26 26] [27 27] [28 28] [29 29] [30 30] [31 31] [32 32] [33 33] [34 34] [35 35] [36 36] [37 37] [38 38] [39 39] [40 40] [41 41] [42 42] [43 43] [44 44] [45 45] [46 46] [47 47] [48 48] [49 49] [50 50] [51 51] [52 52] [53 53] [54 54] [55 55] [56 56] [57 57] [58 58] [59 59] [60 60] [61 61] [62 62] [63 63] [64 64] [65 65] [66 66] [67 67] [68 68] [69 69] [70 70] [71 71] [72 72] [73 73] [74 74]] [[0 0] [1 1]] []
	// abcd 70 true 10
	// abc+d 103 true 10
	// dd(a|b) 631 true 10
	// a{3,} 216 true 10
	// [cd]ab 638 true 10
}

func Example_readWrite() {
	text := randText(40000, "abcdefgh", 5)
	ix := suffixarray.New([]byte(text))
	var buf bytes.Buffer
	fmt.Println(ix.Write(&buf), bufLen(&buf))
	var ix2 suffixarray.Index
	fmt.Println(ix2.Read(&buf), len(ix2.Bytes()), string(ix2.Bytes()) == text)
	fmt.Println(sorted(&ix2, "abcd", -1)[:3], len(sorted(&ix2, "hhh", -1)))
	var empty bytes.Buffer
	fmt.Println(ix2.Read(&empty))
	var bad bytes.Buffer
	bad.Write([]byte{4, 0, 0, 0, 0, 0, 0, 0, 0, 0, 'a', 'b', 'c', 'd', 30, 0, 0, 0, 0, 0, 0, 0, 0, 0, 9, 9, 9, 9})
	fmt.Println(ix2.Read(&bad))
	// Output:
	// <nil> 143568
	// <nil> 40000 true
	// [1756 3844 8969] 83
	// EOF
	// suffixarray: data corrupted
}

// ---- Benchmarks ----

var benchSink int

func BenchmarkNew(b *testing.B) {
	text := []byte(randText(100000, "abcdefghijklmnopqrstuvwxyz ", 7))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ix := suffixarray.New(text)
		benchSink += len(ix.Bytes())
	}
}

func BenchmarkLookup(b *testing.B) {
	text := []byte(randText(100000, "abcdefghijklmnopqrstuvwxyz ", 7))
	ix := suffixarray.New(text)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchSink += len(ix.Lookup([]byte("the"), -1)) + len(ix.Lookup([]byte("quick"), -1))
	}
}
