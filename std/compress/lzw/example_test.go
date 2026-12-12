package lzw_test

import (
	"bytes"
	"compress/lzw"
	"fmt"
	"hash/crc32"
	"io"
	"testing"
)

var _ = crc32.ChecksumIEEE

func genText(n int, seed uint32) []byte {
	words := []string{"the ", "quick ", "brown ", "fox ", "jumps ", "over ", "lazy ", "dog ", "goc ", "lzw\n", "0123456789", "zz"}
	out := make([]byte, 0, n+16)
	x := seed
	for len(out) < n {
		x = x*1664525 + 1013904223
		if (x>>20)%11 == 0 {
			out = append(out, byte(x>>8))
		} else {
			out = append(out, words[int(x>>24)%len(words)]...)
		}
	}
	return out[:n]
}

func Example() {
	fmt.Println(lzw.LSB, lzw.MSB)
	text := []byte("TOBEORNOTTOBEORTOBEORNOT TOBEORNOTTOBEORTOBEORNOT")
	for _, order := range []lzw.Order{lzw.LSB, lzw.MSB} {
		var b bytes.Buffer
		w := lzw.NewWriter(&b, order, 8)
		n, err := w.Write(text[:10])
		fmt.Println(n, err)
		w.Write(text[10:])
		fmt.Println(w.Close(), w.Close())
		fmt.Printf("%x\n", b.Bytes())
		r := lzw.NewReader(bytes.NewReader(b.Bytes()), order, 8)
		out, err := io.ReadAll(r)
		fmt.Println(string(out), err, r.Close())
	}
	// Output:
	// 0 1
	// 10 <nil>
	// <nil> <nil>
	// 00a93c1152e48914274fa80824687061c183094138348850e1c0871321520908
	// TOBEORNOTTOBEORTOBEORNOT TOBEORNOTTOBEORTOBEORNOT <nil> <nil>
	// 10 <nil>
	// <nil> <nil>
	// 801509e422293ca44e2795205048342e0b07848821d068442a070f89c40a9010
	// TOBEORNOTTOBEORTOBEORNOT TOBEORNOTTOBEORTOBEORNOT <nil> <nil>
}

func Example_litWidth() {
	pix := []byte{0, 1, 2, 3, 3, 3, 3, 2, 1, 0, 0, 1, 2, 3, 3, 3, 3, 3, 3, 3, 1, 1, 1, 1}
	for lw := 2; lw <= 8; lw += 3 {
		var b bytes.Buffer
		w := lzw.NewWriter(&b, lzw.LSB, lw)
		w.Write(pix)
		w.Close()
		fmt.Printf("%d %x\n", lw, b.Bytes())
		r := lzw.NewReader(bytes.NewReader(b.Bytes()), lzw.LSB, lw)
		out, err := io.ReadAll(r)
		fmt.Println(bytes.Equal(out, pix), err)
	}
	// Output:
	// 2 4434391260a85498a100
	// true <nil>
	// 5 201008433908012092a619bc4108
	// true <nil>
	// 8 0001041030a0e000010100082468d0608087010202
	// true <nil>
}

func Example_large() {
	data := genText(200000, 11)
	for _, order := range []lzw.Order{lzw.LSB, lzw.MSB} {
		var b bytes.Buffer
		w := lzw.NewWriter(&b, order, 8)
		w.Write(data)
		w.Close()
		r := lzw.NewReader(bytes.NewReader(b.Bytes()), order, 8)
		out, err := io.ReadAll(r)
		fmt.Println(b.Len(), crc32.ChecksumIEEE(b.Bytes()), bytes.Equal(out, data), err)
	}
	// Output:
	// 48988 3399489419 true <nil>
	// 48988 785946165 true <nil>
}

func Example_reset() {
	var b1, b2 bytes.Buffer
	w := lzw.NewWriter(&b1, lzw.LSB, 8)
	w.Write([]byte("first first first"))
	w.Close()
	w.(*lzw.Writer).Reset(&b2, lzw.MSB, 7)
	w.Write([]byte("second second"))
	w.Close()
	fmt.Printf("%x\n%x\n", b1.Bytes(), b2.Bytes())

	r1 := bytes.NewReader(b1.Bytes())
	r2 := bytes.NewReader(b2.Bytes())
	r := lzw.NewReader(r1, lzw.LSB, 8)
	out, err := io.ReadAll(r)
	fmt.Println(string(out), err)
	r.(*lzw.Reader).Reset(r2, lzw.MSB, 7)
	out, err = io.ReadAll(r)
	fmt.Println(string(out), err)
	// Output:
	// 00cda49133870e0881040d222c1810
	// 807365636f6e642082848681
	// first first first <nil>
	// second second <nil>
}

func Example_errors() {
	var b bytes.Buffer
	w := lzw.NewWriter(&b, lzw.LSB, 9)
	_, err := w.Write([]byte("x"))
	fmt.Println(err)
	w = lzw.NewWriter(&b, lzw.Order(5), 8)
	_, err = w.Write([]byte("x"))
	fmt.Println(err, w.Close())
	w = lzw.NewWriter(&b, lzw.LSB, 4)
	_, err = w.Write([]byte{1, 2, 200})
	fmt.Println(err)
	w = lzw.NewWriter(&b, lzw.LSB, 8)
	w.Close()
	_, err = w.Write([]byte("x"))
	fmt.Println(err)

	r := lzw.NewReader(bytes.NewReader(nil), lzw.LSB, 1)
	_, err = io.ReadAll(r)
	fmt.Println(err)
	r = lzw.NewReader(bytes.NewReader(nil), lzw.Order(3), 8)
	_, err = io.ReadAll(r)
	fmt.Println(err)
	r = lzw.NewReader(bytes.NewReader([]byte{0x00, 0x41, 0x08}), lzw.LSB, 8)
	_, err = io.ReadAll(r)
	fmt.Println(err)
	r = lzw.NewReader(bytes.NewReader([]byte{0x00, 0xff, 0xff, 0x0f}), lzw.LSB, 8)
	_, err = io.ReadAll(r)
	fmt.Println(err)
	r = lzw.NewReader(bytes.NewReader([]byte{0x00, 0x41}), lzw.LSB, 8)
	r.Close()
	_, err = io.ReadAll(r)
	fmt.Println(err)
	// Output:
	// lzw: litWidth 9 out of range
	// lzw: unknown order lzw: unknown order
	// lzw: input byte too large for the litWidth
	// lzw: reader/writer is closed
	// lzw: litWidth 1 out of range
	// lzw: unknown order
	// unexpected EOF
	// lzw: invalid code
	// lzw: reader/writer is closed
}

func readVia(r *lzw.Reader, w *lzw.Writer) {
	w.Write([]byte("via pointers"))
	w.Close()
	buf := make([]byte, 3)
	n, err := r.Read(buf)
	fmt.Printf("%d %v %q\n", n, err, buf[:n])
}

func Example_types() {
	var b bytes.Buffer
	w := lzw.NewWriter(&b, lzw.LSB, 8)
	src := bytes.NewReader([]byte{0x00, 0x41, 0x08, 0x02, 0x10, 0x10, 0x10})
	r := lzw.NewReader(src, lzw.LSB, 7)
	readVia(r.(*lzw.Reader), w.(*lzw.Writer))
	fmt.Printf("%x\n", b.Bytes())
	// Output:
	// 3 <nil> "\x00A\b"
	// 00eda4090302ce9b346ee89491332720
}

var sink int

func BenchmarkCompress(b *testing.B) {
	data := genText(100000, 3)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var buf bytes.Buffer
		w := lzw.NewWriter(&buf, lzw.LSB, 8)
		w.Write(data)
		w.Close()
		sink += buf.Len()
	}
}

func BenchmarkDecompress(b *testing.B) {
	data := genText(100000, 3)
	var buf bytes.Buffer
	w := lzw.NewWriter(&buf, lzw.LSB, 8)
	w.Write(data)
	w.Close()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r := lzw.NewReader(bytes.NewReader(buf.Bytes()), lzw.LSB, 8)
		out, _ := io.ReadAll(r)
		sink += len(out)
	}
}
