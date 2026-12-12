package hex_test

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

type bufW struct {
	b []byte
}

func (w *bufW) Write(p []byte) (int, error) {
	for _, c := range p {
		w.b = append(w.b, c)
	}
	return len(p), nil
}

type strReader struct {
	s   string
	pos int
}

func (r *strReader) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) && n < 7 && r.pos < len(r.s) {
		p[n] = r.s[r.pos]
		n++
		r.pos++
	}
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

func decodeStream(s string) {
	r := strReader{s: s}
	d := hex.NewDecoder(&r)
	out, err := io.ReadAll(d)
	fmt.Printf("stream %q -> %q %v\n", s, string(out), err)
}

func Example() {
	src := []byte("Hello Gopher!\x00\xff")
	fmt.Println(hex.EncodedLen(len(src)), hex.DecodedLen(10))
	dst := make([]byte, hex.EncodedLen(len(src)))
	n := hex.Encode(dst[:], src)
	fmt.Println(n, string(dst))
	s := hex.EncodeToString(src)
	fmt.Println(s)
	ap := hex.AppendEncode([]byte("x="), []byte("ab"))
	fmt.Println(string(ap))

	dec := make([]byte, hex.DecodedLen(len(s)))
	m, err := hex.Decode(dec[:], []byte(s))
	fmt.Println(m, dec, err)
	for _, in := range []string{"48656c6c6f", "48656C6C6F", "4865g6", "486", "48z", "zz", ""} {
		b, err := hex.DecodeString(in)
		fmt.Printf("%q -> %q err=%v len=%d\n", in, string(b), err, len(b))
		var e hex.InvalidByteError
		if errors.As(err, &e) {
			fmt.Println("  invalid byte", byte(e))
		}
		fmt.Println("  ErrLength:", errors.Is(err, hex.ErrLength))
	}
	b2, err := hex.AppendDecode([]byte("p:"), []byte("414243"))
	fmt.Printf("%q %v\n", string(b2), err)
	b3, err := hex.AppendDecode([]byte("p:"), []byte("4142x3"))
	fmt.Printf("%q %v\n", string(b3), err)
	var ib error = hex.InvalidByteError(0xe9)
	fmt.Println(ib.Error())
	var ib2 error = hex.InvalidByteError(0x07)
	fmt.Println(ib2.Error())

	data := []byte{}
	for i := 0; i < 40; i++ {
		data = append(data, byte(i*7+30))
	}
	fmt.Print(hex.Dump(data[:]))
	fmt.Printf("%q\n", hex.Dump([]byte{}[:]))
	var w bufW
	{
		d := hex.Dumper(&w)
		d.Write([]byte("short"))
		d.Write([]byte(" and longer line"))
		fmt.Println(d.Close(), d.Close())
		_, err := d.Write([]byte("x"))
		fmt.Println(err)
	}
	fmt.Print(string(w.b))

	var ew bufW
	{
		e := hex.NewEncoder(&ew)
		k, err := e.Write([]byte("stream me"))
		fmt.Println(k, err)
	}
	fmt.Println(string(ew.b))
	decodeStream("68656c6c6f2c20776f726c6421")
	decodeStream("68656c6c6f2")
	decodeStream("68656c6c6fzz")
	decodeStream("68656c6c6f2z")

	big := make([]byte, 1<<20)
	for i := 0; i < len(big); i++ {
		big[i] = byte(i*131 + i>>8)
	}
	sum := 0
	for r := 0; r < 16; r++ {
		enc := hex.EncodeToString(big[:])
		back, err := hex.DecodeString(enc)
		if err != nil {
			fmt.Println(err)
		}
		for i := 0; i < len(back); i += 4093 {
			sum += int(back[i]) + int(enc[i])
		}
	}
	fmt.Println("big", sum)
	// Output:
	// 30 5
	// 30 48656c6c6f20476f706865722100ff
	// 48656c6c6f20476f706865722100ff
	// x=6162
	// 15 [72 101 108 108 111 32 71 111 112 104 101 114 33 0 255] <nil>
	// "48656c6c6f" -> "Hello" err=<nil> len=5
	//   ErrLength: false
	// "48656C6C6F" -> "Hello" err=<nil> len=5
	//   ErrLength: false
	// "4865g6" -> "He" err=encoding/hex: invalid byte: U+0067 'g' len=2
	//   invalid byte 103
	//   ErrLength: false
	// "486" -> "H" err=encoding/hex: odd length hex string len=1
	//   ErrLength: true
	// "48z" -> "H" err=encoding/hex: invalid byte: U+007A 'z' len=1
	//   invalid byte 122
	//   ErrLength: false
	// "zz" -> "" err=encoding/hex: invalid byte: U+007A 'z' len=0
	//   invalid byte 122
	//   ErrLength: false
	// "" -> "" err=<nil> len=0
	//   ErrLength: false
	// "p:ABC" <nil>
	// "p:AB" encoding/hex: invalid byte: U+0078 'x'
	// encoding/hex: invalid byte: U+00E9 'é'
	// encoding/hex: invalid byte: U+0007
	// 00000000  1e 25 2c 33 3a 41 48 4f  56 5d 64 6b 72 79 80 87  |.%,3:AHOV]dkry..|
	// 00000010  8e 95 9c a3 aa b1 b8 bf  c6 cd d4 db e2 e9 f0 f7  |................|
	// 00000020  fe 05 0c 13 1a 21 28 2f                           |.....!(/|
	// ""
	// <nil> <nil>
	// encoding/hex: dumper closed
	// 00000000  73 68 6f 72 74 20 61 6e  64 20 6c 6f 6e 67 65 72  |short and longer|
	// 00000010  20 6c 69 6e 65                                    | line|
	// 9 <nil>
	// 73747265616d206d65
	// stream "68656c6c6f2c20776f726c6421" -> "hello, world!" <nil>
	// stream "68656c6c6f2" -> "hello" unexpected EOF
	// stream "68656c6c6fzz" -> "hello" encoding/hex: invalid byte: U+007A 'z'
	// stream "68656c6c6f2z" -> "hello" encoding/hex: invalid byte: U+007A 'z'
	// big 805408
}
