package gzip_test

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"hash/crc32"
	"io"
	"testing"
	"time"
)

var _ = crc32.ChecksumIEEE
var _ = time.UTC

func genText(n int, seed uint32) []byte {
	words := []string{"the ", "quick ", "brown ", "fox ", "jumps ", "over ", "lazy ", "dog ", "goc ", "gzip\n", "0123456789", "zz"}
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

func Example_writerReader() {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)

	// Setting the Header fields is optional.
	zw.Name = "a-new-hope.txt"
	zw.Comment = "an epic space opera by George Lucas"
	zw.ModTime = time.Date(1977, time.May, 25, 0, 0, 0, 0, time.UTC)

	_, err := zw.Write([]byte("A long time ago in a galaxy far, far away..."))
	if err != nil {
		fmt.Println(err)
	}
	if err := zw.Close(); err != nil {
		fmt.Println(err)
	}
	fmt.Printf("%x\n", buf.Bytes())

	zr, err := gzip.NewReader(&buf)
	if err != nil {
		fmt.Println(err)
	}
	fmt.Printf("Name: %s\nComment: %s\nModTime: %s\n\n", zr.Name, zr.Comment, zr.ModTime.UTC().String())
	out, err := io.ReadAll(zr)
	fmt.Println(string(out), err)
	if err := zr.Close(); err != nil {
		fmt.Println(err)
	}
	// Output:
	// 1f8b081880e3e80d00ff612d6e65772d686f70652e74787400616e2065706963207370616365206f706572612062792047656f726765204c7563617300002c00d3ff41206c6f6e672074696d652061676f20696e20612067616c617879206661722c2066617220617761792e2e2e0300108aa3ef2c000000
	// Name: a-new-hope.txt
	// Comment: an epic space opera by George Lucas
	// ModTime: 1977-05-25 00:00:00 +0000 UTC
	//
	// A long time ago in a galaxy far, far away... <nil>
}

func ExampleReader_Multistream() {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)

	var files = []struct {
		name    string
		comment string
		modTime time.Time
		data    string
	}{
		{"file-1.txt", "file-header-1", time.Date(2006, time.February, 1, 3, 4, 5, 0, time.UTC), "Hello Gophers - 1"},
		{"file-2.txt", "file-header-2", time.Date(2007, time.March, 2, 4, 5, 6, 1, time.UTC), "Hello Gophers - 2"},
	}

	for _, file := range files {
		zw.Name = file.name
		zw.Comment = file.comment
		zw.ModTime = file.modTime
		zw.Write([]byte(file.data))
		zw.Close()
		zw.Reset(&buf)
	}
	all := append([]byte{}, buf.Bytes()...)

	zr, err := gzip.NewReader(&buf)
	if err != nil {
		fmt.Println(err)
	}
	for {
		zr.Multistream(false)
		fmt.Printf("Name: %s\nComment: %s\nModTime: %s\n\n", zr.Name, zr.Comment, zr.ModTime.UTC().String())
		out, _ := io.ReadAll(zr)
		fmt.Print(string(out))
		fmt.Print("\n\n")
		err = zr.Reset(&buf)
		if err == io.EOF {
			break
		}
		if err != nil {
			fmt.Println(err)
		}
	}
	fmt.Println(zr.Close())

	// Multistream (the default) reads all members as one stream.
	zr2, _ := gzip.NewReader(bytes.NewReader(all))
	out, err := io.ReadAll(zr2)
	fmt.Println(string(out), err, zr2.Name)
	// Output:
	// Name: file-1.txt
	// Comment: file-header-1
	// ModTime: 2006-02-01 03:04:05 +0000 UTC
	//
	// Hello Gophers - 1
	//
	// Name: file-2.txt
	// Comment: file-header-2
	// ModTime: 2007-03-02 04:05:06 +0000 UTC
	//
	// Hello Gophers - 2
	//
	// <nil>
	// Hello Gophers - 1Hello Gophers - 2 <nil> file-1.txt
}

func Example_header() {
	var buf bytes.Buffer
	zw, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	fmt.Println(err)
	zw.Header = gzip.Header{
		Comment: "café ünïcode",
		Extra:   []byte{1, 2, 3, 4},
		ModTime: time.Unix(1700000000, 0),
		Name:    "naïve.txt",
		OS:      3,
	}
	zw.Write([]byte("header test, header test, header test"))
	fmt.Println(zw.Flush())
	fmt.Println(zw.Close(), zw.Close(), zw.Flush())
	fmt.Printf("%x\n", buf.Bytes())

	zr, err := gzip.NewReader(bytes.NewReader(buf.Bytes()))
	fmt.Println(err, zr.Name, zr.Comment, zr.Extra, zr.ModTime.Unix(), zr.OS)
	out, err := io.ReadAll(zr)
	fmt.Println(string(out), err)
	// Output:
	// <nil>
	// <nil>
	// <nil> <nil> <nil>
	// 1f8b081c00f1536502030400010203046e61ef76652e74787400636166e920fc6eef636f646500ca484d4c492d5228492d2ed151c0c501000000ffff0300e957c5e625000000
	// <nil> naïve.txt café ünïcode [1 2 3 4] 1700000000 3
	// header test, header test, header test <nil>
}

func Example_levels() {
	fmt.Println(gzip.NoCompression, gzip.BestSpeed, gzip.BestCompression, gzip.DefaultCompression, gzip.HuffmanOnly)
	data := genText(1000, 2)
	for level := -2; level <= 9; level++ {
		var buf bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&buf, level)
		zw.Write(data)
		zw.Close()
		zr, _ := gzip.NewReader(bytes.NewReader(buf.Bytes()))
		out, err := io.ReadAll(zr)
		fmt.Println(level, buf.Len(), crc32.ChecksumIEEE(buf.Bytes()), bytes.Equal(out, data), err)
	}
	var buf bytes.Buffer
	_, err := gzip.NewWriterLevel(&buf, 12)
	fmt.Println(err)
	// Output:
	// 0 1 9 -1 -2
	// -2 699 2541723097 true <nil>
	// -1 343 1374315550 true <nil>
	// 0 1025 2565942032 true <nil>
	// 1 406 3057515326 true <nil>
	// 2 398 3937552558 true <nil>
	// 3 380 1380403883 true <nil>
	// 4 346 3792739152 true <nil>
	// 5 344 3451018735 true <nil>
	// 6 343 1374315550 true <nil>
	// 7 338 2197598834 true <nil>
	// 8 338 2197598834 true <nil>
	// 9 335 3264294500 true <nil>
	// gzip: invalid compression level: 12
}

func Example_errors() {
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Name = "日本"
	_, err := zw.Write([]byte("x"))
	fmt.Println(err)

	_, err = gzip.NewReader(bytes.NewReader([]byte("not gzip data")))
	fmt.Println(err == gzip.ErrHeader, err)
	_, err = gzip.NewReader(bytes.NewReader(nil))
	fmt.Println(err)
	_, err = gzip.NewReader(bytes.NewReader([]byte{0x1f, 0x8b, 8}))
	fmt.Println(err)

	var good bytes.Buffer
	zw2 := gzip.NewWriter(&good)
	zw2.Write([]byte("checksum me"))
	zw2.Close()
	bad := append([]byte{}, good.Bytes()...)
	bad[len(bad)-5] ^= 0xff
	zr, _ := gzip.NewReader(bytes.NewReader(bad))
	out, err := io.ReadAll(zr)
	fmt.Println(string(out), err == gzip.ErrChecksum, err)
	zr, _ = gzip.NewReader(bytes.NewReader(good.Bytes()[:good.Len()-3]))
	_, err = io.ReadAll(zr)
	fmt.Println(err)
	// Output:
	// gzip.Write: non-Latin-1 header string
	// true gzip: invalid header
	// EOF
	// unexpected EOF
	// checksum me true gzip: invalid checksum
	// unexpected EOF
}

func nameOf(zr *gzip.Reader, zw *gzip.Writer) string {
	return zr.Header.Name + "|" + zw.Header.Name
}

func Example_decodeGo() {
	// Produced by Go's gzip with header fields and two members.
	stream := []byte{0x1f, 0x8b, 0x8, 0x8, 0x0, 0x9, 0x6e, 0x88, 0x0, 0xff, 0x68, 0x69, 0x2e, 0x74, 0x78, 0x74, 0x0, 0x0, 0xc, 0x0, 0xf3, 0xff, 0x48, 0x65, 0x6c, 0x6c, 0x6f, 0x20, 0x57, 0x6f, 0x72, 0x6c, 0x64, 0x21, 0x3, 0x0, 0xa3, 0x1c, 0x29, 0x1c, 0xc, 0x0, 0x0, 0x0, 0x1f, 0x8b, 0x8, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0xff, 0x0, 0x8, 0x0, 0xf7, 0xff, 0x20, 0x77, 0x6f, 0x72, 0x6c, 0x64, 0x21, 0xa, 0x3, 0x0, 0x0, 0x8a, 0x4f, 0x9d, 0x8, 0x0, 0x0, 0x0}
	zr, err := gzip.NewReader(bytes.NewReader(stream))
	fmt.Println(err, zr.Name, zr.ModTime.UTC().String())
	p := make([]byte, 5)
	n, err := zr.Read(p)
	fmt.Println(n, err, string(p[:n]))
	out, err := io.ReadAll(zr)
	fmt.Printf("%q %v\n", out, err)
	var sb bytes.Buffer
	zw := gzip.NewWriter(&sb)
	zw.Name = "w"
	fmt.Println(nameOf(zr, zw))
	// Output:
	// <nil> hi.txt 2042-07-14 01:04:00 +0000 UTC
	// 5 <nil> Hello
	// " World! world!\n" <nil>
	// hi.txt|w
}

var sink int

func BenchmarkCompress(b *testing.B) {
	data := genText(100000, 3)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		zw.Write(data)
		zw.Close()
		sink += buf.Len()
	}
}

func BenchmarkDecompress(b *testing.B) {
	data := genText(100000, 3)
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write(data)
	zw.Close()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		zr, _ := gzip.NewReader(bytes.NewReader(buf.Bytes()))
		out, _ := io.ReadAll(zr)
		sink += len(out)
	}
}
