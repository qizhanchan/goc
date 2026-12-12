package base32_test

import (
	"encoding/base32"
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
	for n < len(p) && n < 6 && r.pos < len(r.s) {
		p[n] = r.s[r.pos]
		n++
		r.pos++
	}
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

func show(name string, enc *base32.Encoding) {
	for _, s := range []string{"", "f", "fo", "foo", "foob", "fooba", "foobar", "\xfb\xff\xfe\x00\x01\x02\x03"} {
		e := enc.EncodeToString([]byte(s))
		d, err := enc.DecodeString(e)
		fmt.Println(name, len(s), e, enc.EncodedLen(len(s)), enc.DecodedLen(len(e)), string(d) == s, err)
	}
}

func decodeStream(enc *base32.Encoding, s string) {
	r := strReader{s: s}
	d := base32.NewDecoder(enc, &r)
	out, err := io.ReadAll(d)
	fmt.Printf("stream %q -> %q %v\n", s, string(out), err)
}

func Example() {
	std := base32.StdEncoding
	hex := base32.HexEncoding
	raw := std.WithPadding(base32.NoPadding)
	show("std", std)
	show("hex", hex)
	show("raw", raw)
	show("star", hex.WithPadding('*'))
	custom := base32.NewEncoding("zyxwvutsrqponmlkjihgfedcba765432")
	show("custom", custom)
	fmt.Println(base32.StdPadding, base32.NoPadding)

	for _, in := range []string{"MZXW6YTBOI======", "MZXW6\nYTBOI==\r\n====", "MZXW6YQ=", "MZXW6YQ", "MZXW6YTB", "MZXW6YT", "MZ!W6YTB", "MZXW6Y=Q", "MZ======", "M=======", "MZXW6YTBOI=====", "MZXQ====MZXQ===="} {
		b, err := std.DecodeString(in)
		fmt.Printf("%q -> %q %v\n", in, string(b), err)
		var e base32.CorruptInputError
		if errors.As(err, &e) {
			fmt.Println("  at", int64(e), e.Error())
		}
	}
	for _, in := range []string{"MZXW6YQ", "MZXW6YTBOI", "MZXW6Y"} {
		b, err := raw.DecodeString(in)
		fmt.Printf("raw %q -> %q %v\n", in, string(b), err)
	}
	dst := make([]byte, std.EncodedLen(5))
	std.Encode(dst[:], []byte("hello"))
	fmt.Println(string(dst))
	dec := make([]byte, std.DecodedLen(len(dst)))
	n, err := std.Decode(dec[:], dst[:])
	fmt.Println(n, err, string(dec[:n]))
	ae := hex.AppendEncode([]byte("data:"), []byte("\xff\xfe?"))
	fmt.Println(string(ae))
	ad, err := hex.AppendDecode([]byte("got:"), ae[5:])
	fmt.Println(ad, err)
	ad2, err := std.AppendDecode([]byte("got:"), []byte("NBUQ$==="))
	fmt.Println(string(ad2), err)

	var w bufW
	{
		e := base32.NewEncoder(std, &w)
		e.Write([]byte("Man is "))
		e.Write([]byte("distinguished"))
		k, err := e.Write([]byte(", not only by his reason"))
		fmt.Println(k, err)
		fmt.Println(e.Close())
	}
	fmt.Println(string(w.b))
	decodeStream(std, string(w.b))
	decodeStream(std, "NBSW\nY3DPEB3W\r\n64TMMQ======")
	decodeStream(raw, "NBSWY3DPEB3W64TMMQ")
	decodeStream(std, "NBSWY3DPEB3W64TMMQ")
	decodeStream(std, "NBSWY3DP*B3W64TMMQ======")
	decodeStream(std, "NBSWY3DPEB3W64TMMQ======NBSW")

	big := make([]byte, 1<<20)
	for i := 0; i < len(big); i++ {
		big[i] = byte(i*131 + i>>8)
	}
	sum := 0
	for r := 0; r < 8; r++ {
		enc := std.EncodeToString(big[:])
		back, err := std.DecodeString(enc)
		if err != nil {
			fmt.Println(err)
		}
		for i := 0; i < len(back); i += 4093 {
			sum += int(back[i]) + int(enc[i])
		}
	}
	fmt.Println("big", sum)
	// Output:
	// std 0  0 0 true <nil>
	// std 1 MY====== 8 5 true <nil>
	// std 2 MZXQ==== 8 5 true <nil>
	// std 3 MZXW6=== 8 5 true <nil>
	// std 4 MZXW6YQ= 8 5 true <nil>
	// std 5 MZXW6YTB 8 5 true <nil>
	// std 6 MZXW6YTBOI====== 16 10 true <nil>
	// std 7 7P774AABAIBQ==== 16 10 true <nil>
	// hex 0  0 0 true <nil>
	// hex 1 CO====== 8 5 true <nil>
	// hex 2 CPNG==== 8 5 true <nil>
	// hex 3 CPNMU=== 8 5 true <nil>
	// hex 4 CPNMUOG= 8 5 true <nil>
	// hex 5 CPNMUOJ1 8 5 true <nil>
	// hex 6 CPNMUOJ1E8====== 16 10 true <nil>
	// hex 7 VFVVS001081G==== 16 10 true <nil>
	// raw 0  0 0 true <nil>
	// raw 1 MY 2 1 true <nil>
	// raw 2 MZXQ 4 2 true <nil>
	// raw 3 MZXW6 5 3 true <nil>
	// raw 4 MZXW6YQ 7 4 true <nil>
	// raw 5 MZXW6YTB 8 5 true <nil>
	// raw 6 MZXW6YTBOI 10 6 true <nil>
	// raw 7 7P774AABAIBQ 12 7 true <nil>
	// star 0  0 0 true <nil>
	// star 1 CO****** 8 5 true <nil>
	// star 2 CPNG**** 8 5 true <nil>
	// star 3 CPNMU*** 8 5 true <nil>
	// star 4 CPNMUOG* 8 5 true <nil>
	// star 5 CPNMUOJ1 8 5 true <nil>
	// star 6 CPNMUOJ1E8****** 16 10 true <nil>
	// star 7 VFVVS001081G**** 16 10 true <nil>
	// custom 0  0 0 true <nil>
	// custom 1 nb====== 8 5 true <nil>
	// custom 2 nacj==== 8 5 true <nil>
	// custom 3 nacd3=== 8 5 true <nil>
	// custom 4 nacd3bj= 8 5 true <nil>
	// custom 5 nacd3bgy 8 5 true <nil>
	// custom 6 nacd3bgylr====== 16 10 true <nil>
	// custom 7 2k225zzyzryj==== 16 10 true <nil>
	// 61 -1
	// "MZXW6YTBOI======" -> "foobar" <nil>
	// "MZXW6\nYTBOI==\r\n====" -> "foobar" <nil>
	// "MZXW6YQ=" -> "foob" <nil>
	// "MZXW6YQ" -> "" illegal base32 data at input byte 0
	//   at 0 illegal base32 data at input byte 0
	// "MZXW6YTB" -> "fooba" <nil>
	// "MZXW6YT" -> "" illegal base32 data at input byte 0
	//   at 0 illegal base32 data at input byte 0
	// "MZ!W6YTB" -> "" illegal base32 data at input byte 2
	//   at 2 illegal base32 data at input byte 2
	// "MZXW6Y=Q" -> "" illegal base32 data at input byte 6
	//   at 6 illegal base32 data at input byte 6
	// "MZ======" -> "f" <nil>
	// "M=======" -> "" illegal base32 data at input byte 1
	//   at 1 illegal base32 data at input byte 1
	// "MZXW6YTBOI=====" -> "fooba" illegal base32 data at input byte 15
	//   at 15 illegal base32 data at input byte 15
	// "MZXQ====MZXQ====" -> "" illegal base32 data at input byte 4
	//   at 4 illegal base32 data at input byte 4
	// raw "MZXW6YQ" -> "foob" <nil>
	// raw "MZXW6YTBOI" -> "foobar" <nil>
	// raw "MZXW6Y" -> "" <nil>
	// NBSWY3DP
	// 5 <nil> hello
	// data:VVV3U===
	// [103 111 116 58 255 254 63] <nil>
	// got: illegal base32 data at input byte 4
	// 24 <nil>
	// <nil>
	// JVQW4IDJOMQGI2LTORUW4Z3VNFZWQZLEFQQG433UEBXW43DZEBRHSIDINFZSA4TFMFZW63Q=
	// stream "JVQW4IDJOMQGI2LTORUW4Z3VNFZWQZLEFQQG433UEBXW43DZEBRHSIDINFZSA4TFMFZW63Q=" -> "Man is distinguished, not only by his reason" <nil>
	// stream "NBSW\nY3DPEB3W\r\n64TMMQ======" -> "hello world" <nil>
	// stream "NBSWY3DPEB3W64TMMQ" -> "" illegal base32 data at input byte 0
	// stream "NBSWY3DPEB3W64TMMQ" -> "hello worl" unexpected EOF
	// stream "NBSWY3DP*B3W64TMMQ======" -> "hello" illegal base32 data at input byte 0
	// stream "NBSWY3DPEB3W64TMMQ======NBSW" -> "hello world" unexpected EOF
	// big 408744
}
