package base64_test

import (
	"encoding/base64"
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
	for n < len(p) && n < 5 && r.pos < len(r.s) {
		p[n] = r.s[r.pos]
		n++
		r.pos++
	}
	if n == 0 {
		return 0, io.EOF
	}
	return n, nil
}

func show(name string, enc *base64.Encoding) {
	for _, s := range []string{"", "f", "fo", "foo", "foob", "fooba", "foobar", "\xfb\xff\xfe"} {
		e := enc.EncodeToString([]byte(s))
		d, err := enc.DecodeString(e)
		fmt.Println(name, len(s), e, enc.EncodedLen(len(s)), enc.DecodedLen(len(e)), string(d) == s, err)
	}
}

func decodeStream(enc *base64.Encoding, s string) {
	r := strReader{s: s}
	d := base64.NewDecoder(enc, &r)
	out, err := io.ReadAll(d)
	fmt.Printf("stream %q -> %q %v\n", s, string(out), err)
}

func Example() {
	show("std", base64.StdEncoding)
	show("url", base64.URLEncoding)
	show("rawstd", base64.RawStdEncoding)
	show("rawurl", base64.RawURLEncoding)
	custom := base64.NewEncoding("ZYXWVUTSRQPONMLKJIHGFEDCBAzyxwvutsrqponmlkjihgfedcba9876543210+/").WithPadding('*')
	show("custom", custom)
	fmt.Println(base64.StdPadding, base64.NoPadding)

	for _, in := range []string{"Zm9vYmFy", "Zm9v\nYmFy\r\n", "Zm9vYg==", "Zm9vYg=", "Zm9vYg", "Zm9v!mFy", "Zm9vYmFy====", "Zm=vYmFy", "Zm9vYh==", "YQ==YQ=="} {
		b, err := base64.StdEncoding.DecodeString(in)
		fmt.Printf("%q -> %q %v\n", in, string(b), err)
		var e base64.CorruptInputError
		if errors.As(err, &e) {
			fmt.Println("  at", int64(e), e.Error())
		}
	}
	strict := base64.StdEncoding.Strict()
	for _, in := range []string{"Zm9vYg==", "Zm9vYh==", "Zm9vYmE=", "Zm9vYmF="} {
		b, err := strict.DecodeString(in)
		fmt.Printf("strict %q -> %q %v\n", in, string(b), err)
	}
	dst := make([]byte, base64.StdEncoding.EncodedLen(5))
	base64.StdEncoding.Encode(dst[:], []byte("hello"))
	fmt.Println(string(dst))
	dec := make([]byte, base64.StdEncoding.DecodedLen(len(dst)))
	n, err := base64.StdEncoding.Decode(dec[:], dst[:])
	fmt.Println(n, err, string(dec[:n]))
	ae := base64.URLEncoding.AppendEncode([]byte("data:"), []byte("\xff\xfe?"))
	fmt.Println(string(ae))
	ad, err := base64.URLEncoding.AppendDecode([]byte("got:"), []byte("__4_"))
	fmt.Println(ad, err)
	ad2, err := base64.RawStdEncoding.AppendDecode([]byte("got:"), []byte("aGk"))
	fmt.Println(string(ad2), err)
	ad3, err := base64.StdEncoding.AppendDecode([]byte("got:"), []byte("aGk$"))
	fmt.Println(string(ad3), err)

	var w bufW
	{
		e := base64.NewEncoder(base64.StdEncoding, &w)
		e.Write([]byte("Man is "))
		e.Write([]byte("distinguished"))
		k, err := e.Write([]byte(", not only by his reason"))
		fmt.Println(k, err)
		fmt.Println(e.Close())
	}
	fmt.Println(string(w.b))
	decodeStream(base64.StdEncoding, string(w.b))
	decodeStream(base64.StdEncoding, "aGVs\nbG8g\r\nd29y\nbGQ=")
	decodeStream(base64.RawStdEncoding, "aGVsbG8gd29ybGQ")
	decodeStream(base64.StdEncoding, "aGVsbG8gd29ybG")
	decodeStream(base64.StdEncoding, "aGVsbG8g*29ybGQ=")

	big := make([]byte, 1<<20)
	for i := 0; i < len(big); i++ {
		big[i] = byte(i*131 + i>>8)
	}
	sum := 0
	for r := 0; r < 16; r++ {
		enc := base64.StdEncoding.EncodeToString(big[:])
		back, err := base64.StdEncoding.DecodeString(enc)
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
	// std 1 Zg== 4 3 true <nil>
	// std 2 Zm8= 4 3 true <nil>
	// std 3 Zm9v 4 3 true <nil>
	// std 4 Zm9vYg== 8 6 true <nil>
	// std 5 Zm9vYmE= 8 6 true <nil>
	// std 6 Zm9vYmFy 8 6 true <nil>
	// std 3 +//+ 4 3 true <nil>
	// url 0  0 0 true <nil>
	// url 1 Zg== 4 3 true <nil>
	// url 2 Zm8= 4 3 true <nil>
	// url 3 Zm9v 4 3 true <nil>
	// url 4 Zm9vYg== 8 6 true <nil>
	// url 5 Zm9vYmE= 8 6 true <nil>
	// url 6 Zm9vYmFy 8 6 true <nil>
	// url 3 -__- 4 3 true <nil>
	// rawstd 0  0 0 true <nil>
	// rawstd 1 Zg 2 1 true <nil>
	// rawstd 2 Zm8 3 2 true <nil>
	// rawstd 3 Zm9v 4 3 true <nil>
	// rawstd 4 Zm9vYg 6 4 true <nil>
	// rawstd 5 Zm9vYmE 7 5 true <nil>
	// rawstd 6 Zm9vYmFy 8 6 true <nil>
	// rawstd 3 +//+ 4 3 true <nil>
	// rawurl 0  0 0 true <nil>
	// rawurl 1 Zg 2 1 true <nil>
	// rawurl 2 Zm8 3 2 true <nil>
	// rawurl 3 Zm9v 4 3 true <nil>
	// rawurl 4 Zm9vYg 6 4 true <nil>
	// rawurl 5 Zm9vYmE 7 5 true <nil>
	// rawurl 6 Zm9vYmFy 8 6 true <nil>
	// rawurl 3 -__- 4 3 true <nil>
	// custom 0  0 0 true <nil>
	// custom 1 At** 4 3 true <nil>
	// custom 2 An1* 4 3 true <nil>
	// custom 3 An0e 4 3 true <nil>
	// custom 4 An0eBt** 8 6 true <nil>
	// custom 5 An0eBnV* 8 6 true <nil>
	// custom 6 An0eBnUb 8 6 true <nil>
	// custom 3 +//+ 4 3 true <nil>
	// 61 -1
	// "Zm9vYmFy" -> "foobar" <nil>
	// "Zm9v\nYmFy\r\n" -> "foobar" <nil>
	// "Zm9vYg==" -> "foob" <nil>
	// "Zm9vYg=" -> "foo" illegal base64 data at input byte 7
	//   at 7 illegal base64 data at input byte 7
	// "Zm9vYg" -> "foo" illegal base64 data at input byte 4
	//   at 4 illegal base64 data at input byte 4
	// "Zm9v!mFy" -> "foo" illegal base64 data at input byte 4
	//   at 4 illegal base64 data at input byte 4
	// "Zm9vYmFy====" -> "foobar" illegal base64 data at input byte 8
	//   at 8 illegal base64 data at input byte 8
	// "Zm=vYmFy" -> "" illegal base64 data at input byte 2
	//   at 2 illegal base64 data at input byte 2
	// "Zm9vYh==" -> "foob" <nil>
	// "YQ==YQ==" -> "a" illegal base64 data at input byte 4
	//   at 4 illegal base64 data at input byte 4
	// strict "Zm9vYg==" -> "foob" <nil>
	// strict "Zm9vYh==" -> "foo" illegal base64 data at input byte 6
	// strict "Zm9vYmE=" -> "fooba" <nil>
	// strict "Zm9vYmF=" -> "foo" illegal base64 data at input byte 7
	// aGVsbG8=
	// 5 <nil> hello
	// data:__4_
	// [103 111 116 58 255 254 63] <nil>
	// got:hi <nil>
	// got: illegal base64 data at input byte 3
	// 24 <nil>
	// <nil>
	// TWFuIGlzIGRpc3Rpbmd1aXNoZWQsIG5vdCBvbmx5IGJ5IGhpcyByZWFzb24=
	// stream "TWFuIGlzIGRpc3Rpbmd1aXNoZWQsIG5vdCBvbmx5IGJ5IGhpcyByZWFzb24=" -> "Man is distinguished, not only by his reason" <nil>
	// stream "aGVs\nbG8g\r\nd29y\nbGQ=" -> "hello world" <nil>
	// stream "aGVsbG8gd29ybGQ" -> "hello world" <nil>
	// stream "aGVsbG8gd29ybG" -> "hello wor" unexpected EOF
	// stream "aGVsbG8g*29ybGQ=" -> "hello " illegal base64 data at input byte 0
	// big 869360
}
