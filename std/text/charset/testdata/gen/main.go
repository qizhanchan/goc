// Command gen writes the goc tables of std/text/charset from the
// golang.org/x/text source (-tables) and the golden file that
// golden_test.goc replays against golang.org/x/text's own encoders
// (default).
//
//	GOFLAGS=-mod=mod GOPROXY=off go run . -tables   # ../../tables_*.goc
//	GOFLAGS=-mod=mod GOPROXY=off go run .           # ../golden.txt
//	GOFLAGS=-mod=mod GOPROXY=off go run . -dump GB18030 r1 17
//
// The golden holds, per encoding and input family, one FNV-1a hash per
// block of cases over every case's full result (output bytes, bytes
// consumed, error); the inputs are regenerated identically on the goc side
// (the families and the PRNG are spelled out in this file and in
// golden_test.goc). -dump prints one case for comparing a failing block.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

type enc struct {
	name  string
	e     encoding.Encoding
	heavy bool // runs the exhaustive families
	multi bool // runs d3
}

func encodings() []enc {
	u16 := unicode.UTF16
	list := []enc{
		{"Nop", encoding.Nop, true, true},
		{"Replacement", encoding.Replacement, true, true},
		{"UTF8", unicode.UTF8, true, true},
		{"UTF8BOM", unicode.UTF8BOM, true, true},
		{"UTF16BE", u16(unicode.BigEndian, unicode.IgnoreBOM), true, true},
		{"UTF16LE", u16(unicode.LittleEndian, unicode.IgnoreBOM), true, true},
		{"UTF16BEUseBOM", u16(unicode.BigEndian, unicode.UseBOM), true, true},
		{"UTF16LEUseBOM", u16(unicode.LittleEndian, unicode.UseBOM), true, true},
		{"UTF16BEExpectBOM", u16(unicode.BigEndian, unicode.ExpectBOM), true, true},
		{"UTF16LEExpectBOM", u16(unicode.LittleEndian, unicode.ExpectBOM), true, true},
	}
	cms := []string{"CodePage037", "CodePage437", "CodePage850", "CodePage852", "CodePage855", "CodePage858",
		"CodePage860", "CodePage862", "CodePage863", "CodePage865", "CodePage866", "CodePage1047", "CodePage1140",
		"ISO8859_1", "ISO8859_2", "ISO8859_3", "ISO8859_4", "ISO8859_5", "ISO8859_6", "ISO8859_6E", "ISO8859_6I",
		"ISO8859_7", "ISO8859_8", "ISO8859_8E", "ISO8859_8I", "ISO8859_9", "ISO8859_10", "ISO8859_13", "ISO8859_14",
		"ISO8859_15", "ISO8859_16", "KOI8R", "KOI8U", "Macintosh", "MacintoshCyrillic", "Windows874", "Windows1250",
		"Windows1251", "Windows1252", "Windows1253", "Windows1254", "Windows1255", "Windows1256", "Windows1257",
		"Windows1258", "XUserDefined"}
	if len(cms) != len(charmap.All) {
		panic("charmap list")
	}
	for i, n := range cms {
		alias := strings.HasSuffix(n, "6E") || strings.HasSuffix(n, "6I") || strings.HasSuffix(n, "8E") || strings.HasSuffix(n, "8I")
		list = append(list, enc{n, charmap.All[i], !alias, false})
	}
	list = append(list,
		enc{"GBK", simplifiedchinese.GBK, true, true},
		enc{"GB18030", simplifiedchinese.GB18030, true, true},
		enc{"HZGB2312", simplifiedchinese.HZGB2312, true, true},
		enc{"Big5", traditionalchinese.Big5, true, true},
		enc{"EUCJP", japanese.EUCJP, true, true},
		enc{"ISO2022JP", japanese.ISO2022JP, true, true},
		enc{"ShiftJIS", japanese.ShiftJIS, true, true},
		enc{"EUCKR", korean.EUCKR, true, true},
	)
	return list
}

// ---- deterministic inputs (mirrored in golden_test.goc) ----

type rng struct{ s uint64 }

func (r *rng) next() uint64 {
	r.s += 0x9e3779b97f4a7c15
	z := r.s
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

var interesting = []byte{0x00, 0x0a, 0x1b, '$', '(', ')', '@', 'B', 'D', 'I', 'J', '{', '}', '~',
	0x21, 0x30, 0x39, 0x40, 0x41, 0x7e, 0x7f, 0x80, 0x81, 0x8e, 0x8f, 0x9f, 0xa0, 0xa1, 0xc7, 0xd8,
	0xdc, 0xdf, 0xe0, 0xed, 0xef, 0xf0, 0xf4, 0xfd, 0xfe, 0xff, 0xc2, 0xe3, 0x3a, 0x2f}

const numRandom = 4000
const numStream = 600

func randomBytes(r *rng) []byte {
	n := int(r.next() % 41)
	b := make([]byte, 0, n)
	for i := 0; i < n; i++ {
		x := r.next()
		if x%2 == 0 {
			b = append(b, interesting[(x>>8)%uint64(len(interesting))])
		} else {
			b = append(b, byte(x>>8))
		}
	}
	return b
}

func randomText(r *rng) []byte {
	n := int(r.next() % 16)
	var b []byte
	for i := 0; i < n; i++ {
		x := r.next()
		y := x >> 8
		switch x % 12 {
		case 0, 1:
			b = append(b, byte(y%128))
		case 2:
			b = append(b, "~\x1b$({}B\n"[y%8])
		case 3:
			b = utf8.AppendRune(b, rune(0x80+y%0x780))
		case 4:
			b = utf8.AppendRune(b, rune(0x4e00+y%0x5200))
		case 5:
			b = utf8.AppendRune(b, rune(0x3000+y%0x100))
		case 6:
			b = utf8.AppendRune(b, rune(0xff00+y%0xf0))
		case 7:
			b = utf8.AppendRune(b, rune(0xac00+y%0x2ba4))
		case 8:
			b = utf8.AppendRune(b, rune(0x20000+y%0x10000))
		case 9:
			b = utf8.AppendRune(b, rune(0x10000+y%0x100000))
		case 10:
			if y%2 == 0 {
				b = utf8.AppendRune(b, rune(0x2000+(y>>1)%0x800))
			} else {
				b = utf8.AppendRune(b, rune(0xe000+(y>>1)%0x1900))
			}
		case 11:
			switch y % 3 {
			case 0:
				b = append(b, byte(0x80+(y>>2)%0x80))
			case 1:
				var tmp [4]byte
				n := utf8.EncodeRune(tmp[:], rune(0x800+(y>>2)%0x10f000))
				if n == 3 && tmp[0] == 0xed && tmp[1] >= 0xa0 {
					n = 3 // surrogate code point: EncodeRune already wrote U+FFFD
				}
				k := 1 + int((y>>30)%uint64(n-1))
				b = append(b, tmp[:k]...)
			case 2:
				b = append(b, 0xed, byte(0xa0+(y>>2)%0x20), byte(0x80+(y>>8)%0x40))
			}
		}
	}
	return b
}

var prefix3 = []byte{0x1b, 0x7e, 0x80, 0x81, 0x8e, 0x8f, 0xa1, 0xc7, 0xd8, 0xdc, 0xe0, 0xed, 0xef, 0xf0, 0xfe, 0xff}

// ---- records ----

type hasher struct{ h uint64 }

func newHasher() hasher { return hasher{14695981039346656037} }

func (h *hasher) b(c byte) {
	h.h ^= uint64(c)
	h.h *= 1099511628211
}

func (h *hasher) u32(v int) {
	for i := 0; i < 4; i++ {
		h.b(byte(uint32(v) >> (8 * i)))
	}
}

func (h *hasher) bytes(p []byte) {
	h.u32(len(p))
	for _, c := range p {
		h.b(c)
	}
}

func errCode(err error) (byte, byte) {
	switch {
	case err == nil:
		return 0, 0
	case err == transform.ErrShortDst:
		return 1, 0
	case err == transform.ErrShortSrc:
		return 2, 0
	case err == unicode.ErrMissingBOM:
		return 5, 0
	}
	if r, ok := err.(interface{ Replacement() byte }); ok {
		return 3, r.Replacement()
	}
	return 9, 0
}

func (h *hasher) err(err error) {
	c, r := errCode(err)
	h.b(c)
	h.b(r)
}

// once: Reset, one Transform into a 64-byte buffer.
func once(h *hasher, t transform.Transformer, src []byte, atEOF bool) {
	t.Reset()
	var dst [64]byte
	nDst, nSrc, err := t.Transform(dst[:], src, atEOF)
	h.bytes(dst[:nDst])
	h.u32(nSrc)
	h.err(err)
}

// whole: transform.Bytes.
func whole(h *hasher, t transform.Transformer, src []byte) {
	out, n, err := transform.Bytes(t, src)
	h.bytes(out)
	h.u32(n)
	h.err(err)
}

// stream feeds src in chunks of cs bytes into a dst of ds bytes, growing
// dst when no progress is possible; every call is recorded.
func stream(h *hasher, t transform.Transformer, src []byte, ds, cs int) {
	t.Reset()
	p, end := 0, min(len(src), cs)
	for step := 0; step < 10000; step++ {
		atEOF := end == len(src)
		dst := make([]byte, ds)
		nDst, nSrc, err := t.Transform(dst, src[p:end], atEOF)
		h.u32(ds)
		h.u32(end - p)
		if atEOF {
			h.b(1)
		} else {
			h.b(0)
		}
		h.bytes(dst[:nDst])
		h.u32(nSrc)
		h.err(err)
		p += nSrc
		switch {
		case err == nil:
			if atEOF {
				return
			}
			end = min(len(src), end+cs)
		case err == transform.ErrShortDst:
			if nDst == 0 {
				ds++
			}
		case err == transform.ErrShortSrc:
			if atEOF {
				return
			}
			end = min(len(src), end+cs)
		default:
			return
		}
	}
	h.b(0xee)
}

// ---- families ----

type family struct {
	name  string
	block int
	n     func(e enc) int
	run   func(h *hasher, e enc, i int)
}

func runeInput(i int) []byte {
	r := rune(i)
	if r >= 0xd800 {
		r += 0x800 // skip surrogates
	}
	return utf8.AppendRune(nil, r)
}

const numScalars = 0x110000 - 0x800

func d12Input(i int) []byte {
	if i < 256 {
		return []byte{byte(i)}
	}
	i -= 256
	return []byte{byte(i >> 8), byte(i)}
}

func d3Input(i int) []byte {
	return []byte{prefix3[i>>16], byte(i >> 8), byte(i)}
}

func d4Input(i int) []byte {
	b3 := i % 12
	i /= 12
	b2 := i % 128
	i /= 128
	b1 := i % 12
	i /= 12
	return []byte{byte(0x81 + i), byte(0x2f + b1), byte(0x80 + b2), byte(0x2f + b3)}
}

func randomInputs(seed uint64, gen func(*rng) []byte) [][]byte {
	r := &rng{seed}
	out := make([][]byte, numRandom)
	for i := range out {
		out[i] = gen(r)
	}
	return out
}

var r1 = randomInputs(1, randomBytes)
var r2 = randomInputs(2, randomText)

func families() []family {
	return []family{
		{"d12", 65536, func(e enc) int {
			if !e.heavy {
				return 0
			}
			return 256 + 65536
		}, func(h *hasher, e enc, i int) {
			once(h, e.e.NewDecoder(), d12Input(i), true)
			once(h, e.e.NewDecoder(), d12Input(i), false)
		}},
		{"d3", 65536, func(e enc) int {
			if !e.multi {
				return 0
			}
			return len(prefix3) << 16
		}, func(h *hasher, e enc, i int) {
			once(h, e.e.NewDecoder(), d3Input(i), true)
			once(h, e.e.NewDecoder(), d3Input(i), false)
		}},
		{"d4", 65536, func(e enc) int {
			if e.name != "GBK" && e.name != "GB18030" {
				return 0
			}
			return 126 * 12 * 128 * 12
		}, func(h *hasher, e enc, i int) {
			once(h, e.e.NewDecoder(), d4Input(i), true)
		}},
		{"e1", 65536, func(e enc) int {
			if !e.heavy {
				return 0
			}
			return numScalars
		}, func(h *hasher, e enc, i int) {
			once(h, e.e.NewEncoder(), runeInput(i), true)
		}},
		{"r1", 500, func(enc) int { return numRandom }, func(h *hasher, e enc, i int) {
			whole(h, e.e.NewDecoder(), r1[i])
		}},
		{"r2", 500, func(enc) int { return numRandom }, func(h *hasher, e enc, i int) {
			whole(h, e.e.NewEncoder(), r2[i])
		}},
		{"r2r", 500, func(enc) int { return numRandom }, func(h *hasher, e enc, i int) {
			whole(h, encoding.ReplaceUnsupported(e.e.NewEncoder()), r2[i])
		}},
		{"r2h", 500, func(enc) int { return numRandom }, func(h *hasher, e enc, i int) {
			whole(h, encoding.HTMLEscapeUnsupported(e.e.NewEncoder()), r2[i])
		}},
		{"s1", 300, func(enc) int { return numStream }, func(h *hasher, e enc, i int) {
			stream(h, e.e.NewDecoder(), r1[i], 1+i%6, 1+(i/6)%5)
		}},
		{"s2", 300, func(enc) int { return numStream }, func(h *hasher, e enc, i int) {
			stream(h, e.e.NewEncoder(), r2[i], 1+i%6, 1+(i/6)%5)
		}},
	}
}

func main() {
	tables := flag.Bool("tables", false, "write the goc tables into ../../")
	dump := flag.Bool("dump", false, "dump: NAME FAMILY INDEX")
	flag.Parse()
	if *tables {
		genTables("../..")
		return
	}
	if *dump {
		dumpCase(flag.Arg(0), flag.Arg(1), flag.Arg(2))
		return
	}
	f, err := os.Create("../golden.txt")
	if err != nil {
		panic(err)
	}
	w := bufio.NewWriter(f)
	fmt.Fprintln(w, "# std/text/charset golden, written by testdata/gen from golang.org/x/text", xtextVersion())
	fmt.Fprintln(w, "# name NAME STRING | blk NAME FAMILY BLOCK COUNT FNV64 | lbl LABEL CANONICAL")
	for _, e := range encodings() {
		name := "-"
		if s, ok := e.e.(fmt.Stringer); ok {
			name = strings.ReplaceAll(s.String(), " ", "_")
		}
		fmt.Fprintf(w, "name %s %s\n", e.name, name)
		for _, fam := range families() {
			n := fam.n(e)
			for b := 0; b*fam.block < n; b++ {
				h := newHasher()
				lo, hi := b*fam.block, min(n, (b+1)*fam.block)
				for i := lo; i < hi; i++ {
					fam.run(&h, e, i)
				}
				fmt.Fprintf(w, "blk %s %s %d %d %016x\n", e.name, fam.name, b, hi-lo, h.h)
			}
		}
	}
	for _, l := range labels() {
		c := "-"
		if e, err := htmlindex.Get(l); err == nil {
			if c, err = htmlindex.Name(e); err != nil {
				c = "?"
			}
		}
		fmt.Fprintf(w, "lbl %q %s\n", l, c)
	}
	if err := w.Flush(); err != nil {
		panic(err)
	}
	f.Close()
}

// labels: every WHATWG label, plus case / whitespace variants and misses.
func labels() []string {
	set := map[string]bool{}
	for _, l := range htmlLabels() {
		set[l] = true
		set[strings.ToUpper(l)] = true
		set[" \t"+l+"\n "] = true
		set[l+"x"] = true
	}
	for _, l := range []string{"", " ", "utf8mb4", "binary", "latin-1", "UTF-16", "\fgbk\r", "\vgbk"} {
		set[l] = true
	}
	var out []string
	for l := range set {
		out = append(out, l)
	}
	sort.Strings(out)
	return out
}

func htmlLabels() []string {
	// Every label of htmlindex's (unexported) nameMap, read from its source.
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, filepath.Join(xtextDir(), "encoding", "htmlindex", "tables.go"), nil, 0)
	if err != nil {
		panic(err)
	}
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok || vs.Names[0].Name != "nameMap" {
			return true
		}
		for _, e := range vs.Values[0].(*ast.CompositeLit).Elts {
			l, _ := strconv.Unquote(e.(*ast.KeyValueExpr).Key.(*ast.BasicLit).Value)
			if _, err := htmlindex.Get(l); err != nil {
				panic("unknown label " + l)
			}
			out = append(out, l)
		}
		return false
	})
	return out
}

func dumpCase(name, fam, idx string) {
	var i int
	fmt.Sscan(idx, &i)
	var in []byte
	switch fam {
	case "d12":
		in = d12Input(i)
	case "d3":
		in = d3Input(i)
	case "d4":
		in = d4Input(i)
	case "e1":
		in = runeInput(i)
	case "r1", "s1":
		in = r1[i]
	case "r2", "r2r", "r2h", "s2":
		in = r2[i]
	default:
		panic(errors.New("family"))
	}
	for _, e := range encodings() {
		if e.name != name {
			continue
		}
		fmt.Printf("input % x\n", in)
		var t transform.Transformer
		if fam[0] == 'd' || fam == "r1" || fam == "s1" {
			t = e.e.NewDecoder()
		} else {
			t = e.e.NewEncoder()
			if fam == "r2r" {
				t = encoding.ReplaceUnsupported(e.e.NewEncoder())
			} else if fam == "r2h" {
				t = encoding.HTMLEscapeUnsupported(e.e.NewEncoder())
			}
		}
		out, n, err := transform.Bytes(t, in)
		fmt.Printf("bytes: out % x n %d err %v\n", out, n, err)
		for _, eof := range []bool{true, false} {
			t.Reset()
			var dst [64]byte
			nDst, nSrc, err := t.Transform(dst[:], in, eof)
			fmt.Printf("once atEOF=%v: out % x nSrc %d err %v\n", eof, dst[:nDst], nSrc, err)
		}
	}
}
