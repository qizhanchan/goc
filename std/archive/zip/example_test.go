package zip_test

import (
	"archive/zip"
	"bytes"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"testing"
	"time"
)

var _ = crc32.ChecksumIEEE
var _ = fs.ModeDir
var _ = time.UTC

func genText(n int, seed uint32) []byte {
	words := []string{"the ", "quick ", "brown ", "fox ", "jumps ", "over ", "lazy ", "dog ", "goc ", "zip\n", "0123456789", "zz"}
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

func countFiles(r *zip.Reader) int { return len(r.File) }

func setComment(w *zip.Writer) error { return w.SetComment("three text files") }

func ExampleWriter() {
	// Create a buffer to write our archive to.
	buf := new(bytes.Buffer)

	// Create a new zip archive.
	w := zip.NewWriter(buf)

	// Add some files to the archive.
	var files = []struct {
		Name, Body string
	}{
		{"readme.txt", "This archive contains some text files."},
		{"gopher.txt", "Gopher names:\nGeorge\nGeoffrey\nGonzo"},
		{"todo.txt", "Get animal handling licence.\nWrite more examples."},
	}
	for _, file := range files {
		f, err := w.Create(file.Name)
		if err != nil {
			fmt.Println(err)
		}
		_, err = f.Write([]byte(file.Body))
		if err != nil {
			fmt.Println(err)
		}
	}

	fmt.Println(setComment(w))
	// Make sure to check the error on Close.
	err := w.Close()
	if err != nil {
		fmt.Println(err)
	}
	fmt.Println(buf.Len(), crc32.ChecksumIEEE(buf.Bytes()))
	fmt.Printf("%x\n", buf.Bytes()[:64])
	// Output:
	// <nil>
	// 513 542198521
	// 504b0304140008000800000000000000000000000000000000000a000000726561646d652e747874002600d9ff54686973206172636869766520636f6e746169
}

func ExampleReader() {
	// Written by Go's archive/zip: a deflated file, a stored file and a directory.
	data := []byte{0x50, 0x4b, 0x3, 0x4, 0x14, 0x0, 0x8, 0x0, 0x8, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x9, 0x0, 0x0, 0x0, 0x68, 0x65, 0x6c, 0x6c, 0x6f, 0x2e, 0x74, 0x78, 0x74, 0x0, 0x21, 0x0, 0xde, 0xff, 0x68, 0x65, 0x6c, 0x6c, 0x6f, 0x20, 0x68, 0x65, 0x6c, 0x6c, 0x6f, 0x20, 0x68, 0x65, 0x6c, 0x6c, 0x6f, 0x20, 0x68, 0x65, 0x6c, 0x6c, 0x6f, 0x20, 0x7a, 0x69, 0x70, 0x20, 0x77, 0x6f, 0x72, 0x6c, 0x64, 0x3, 0x0, 0x50, 0x4b, 0x7, 0x8, 0xe7, 0x84, 0x9a, 0x5f, 0x28, 0x0, 0x0, 0x0, 0x21, 0x0, 0x0, 0x0, 0x50, 0x4b, 0x3, 0x4, 0x14, 0x0, 0x0, 0x0, 0x0, 0x0, 0x83, 0x18, 0x22, 0x50, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x4, 0x0, 0x9, 0x0, 0x64, 0x69, 0x72, 0x2f, 0x55, 0x54, 0x5, 0x0, 0x1, 0xa6, 0x5d, 0xd, 0x5e, 0x50, 0x4b, 0x3, 0x4, 0x14, 0x0, 0x8, 0x0, 0x0, 0x0, 0x5, 0x39, 0xa6, 0x52, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0xa, 0x0, 0x9, 0x0, 0x73, 0x74, 0x6f, 0x72, 0x65, 0x64, 0x2e, 0x62, 0x69, 0x6e, 0x55, 0x54, 0x5, 0x0, 0x1, 0xda, 0x95, 0x93, 0x60, 0x72, 0x61, 0x77, 0x20, 0x62, 0x79, 0x74, 0x65, 0x73, 0x50, 0x4b, 0x7, 0x8, 0x98, 0x0, 0xc5, 0x7d, 0x9, 0x0, 0x0, 0x0, 0x9, 0x0, 0x0, 0x0, 0x50, 0x4b, 0x1, 0x2, 0x14, 0x0, 0x14, 0x0, 0x8, 0x0, 0x8, 0x0, 0x0, 0x0, 0x0, 0x0, 0xe7, 0x84, 0x9a, 0x5f, 0x28, 0x0, 0x0, 0x0, 0x21, 0x0, 0x0, 0x0, 0x9, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x68, 0x65, 0x6c, 0x6c, 0x6f, 0x2e, 0x74, 0x78, 0x74, 0x50, 0x4b, 0x1, 0x2, 0x14, 0x0, 0x14, 0x0, 0x0, 0x0, 0x0, 0x0, 0x83, 0x18, 0x22, 0x50, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x4, 0x0, 0x9, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x5f, 0x0, 0x0, 0x0, 0x64, 0x69, 0x72, 0x2f, 0x55, 0x54, 0x5, 0x0, 0x1, 0xa6, 0x5d, 0xd, 0x5e, 0x50, 0x4b, 0x1, 0x2, 0x14, 0x0, 0x14, 0x0, 0x8, 0x0, 0x0, 0x0, 0x5, 0x39, 0xa6, 0x52, 0x98, 0x0, 0xc5, 0x7d, 0x9, 0x0, 0x0, 0x0, 0x9, 0x0, 0x0, 0x0, 0xa, 0x0, 0x9, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x8a, 0x0, 0x0, 0x0, 0x73, 0x74, 0x6f, 0x72, 0x65, 0x64, 0x2e, 0x62, 0x69, 0x6e, 0x55, 0x54, 0x5, 0x0, 0x1, 0xda, 0x95, 0x93, 0x60, 0x50, 0x4b, 0x5, 0x6, 0x0, 0x0, 0x0, 0x0, 0x3, 0x0, 0x3, 0x0, 0xb3, 0x0, 0x0, 0x0, 0xd4, 0x0, 0x0, 0x0, 0xf, 0x0, 0x61, 0x72, 0x63, 0x68, 0x69, 0x76, 0x65, 0x20, 0x63, 0x6f, 0x6d, 0x6d, 0x65, 0x6e, 0x74}
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(len(r.File), r.Comment, countFiles(r))
	for _, f := range r.File {
		fmt.Println(f.Name, f.Method, f.Flags, f.CRC32, f.CompressedSize, f.UncompressedSize, f.CompressedSize64, f.UncompressedSize64)
		fmt.Println(f.Modified.String(), f.ModifiedDate, f.ModifiedTime, f.CreatorVersion, f.ReaderVersion, f.ExternalAttrs, f.Extra, f.NonUTF8, f.Comment+"|")
		off, err := f.DataOffset()
		fmt.Println(off, err, f.Mode().String(), f.ModTime().String(), f.FileInfo().Name())
		rc, err := f.Open()
		if err != nil {
			fmt.Println(err)
			continue
		}
		out, err := io.ReadAll(rc)
		fmt.Printf("%q %v %v\n", out, err, rc.Close())
	}
	// Output:
	// 3 archive comment 3
	// hello.txt 8 8 1603962087 40 33 40 33
	// 1979-11-30 00:00:00 +0000 UTC 0 0 20 20 0 [] false |
	// 39 <nil> -rw-rw-rw- 1979-11-30 00:00:00 +0000 UTC hello.txt
	// "hello hello hello hello zip world" <nil> <nil>
	// dir/ 0 0 0 0 0 0 0
	// 2020-01-02 03:04:06 +0000 +0000 20514 6275 20 20 0 [85 84 5 0 1 166 93 13 94] false |
	// 138 <nil> drw-rw-rw- 2020-01-02 03:04:06 +0000 UTC dir
	// "" <nil> <nil>
	// stored.bin 0 8 2110062744 9 9 9 9
	// 2021-05-06 07:08:10 +0000 +0000 21158 14597 20 20 0 [85 84 5 0 1 218 149 147 96] false |
	// 187 <nil> -rw-rw-rw- 2021-05-06 07:08:10 +0000 UTC stored.bin
	// "raw bytes" <nil> <nil>
}

func Example_fileHeader() {
	fmt.Println(zip.Store, zip.Deflate)
	var h zip.FileHeader
	h.Name = "docs/readme.md"
	h.SetModTime(time.Date(2023, 11, 14, 22, 13, 21, 0, time.UTC))
	fmt.Println(h.Modified.String(), h.ModifiedDate, h.ModifiedTime, h.ModTime().String())
	for _, m := range []fs.FileMode{0644, 0755 | fs.ModeDir, 0444, fs.ModeSymlink | 0777, fs.ModeSetuid | 0700, fs.ModeDevice | fs.ModeCharDevice | 0600, fs.ModeNamedPipe | 0600, fs.ModeSocket | 0600, fs.ModeDevice | 0600, fs.ModeSetgid | fs.ModeSticky | 0600} {
		h.SetMode(m)
		fmt.Println(m.String(), h.CreatorVersion, h.ExternalAttrs, h.Mode().String())
	}
	h.UncompressedSize64 = 1234
	fi := h.FileInfo()
	fmt.Println(fi.Name(), fi.Size(), fi.Mode().String(), fi.ModTime().String(), fi.IsDir())
	_ = fi.Sys()

	h2, err := zip.FileInfoHeader(fi)
	fmt.Println(err, h2.Name, h2.UncompressedSize, h2.UncompressedSize64, h2.Mode().String(), h2.Modified.String())


	var msdos zip.FileHeader
	msdos.Name = "OLD.TXT"
	msdos.CreatorVersion = 0
	msdos.ExternalAttrs = 0x01
	fmt.Println(msdos.Mode().String())
	msdos.ExternalAttrs = 0x10
	fmt.Println(msdos.Mode().String())
	// Output:
	// 0 8
	// 2023-11-14 22:13:21 +0000 UTC 22382 45482 2023-11-14 22:13:20 +0000 UTC
	// -rw-r--r-- 768 2175008768 -rw-r--r--
	// drwxr-xr-x 768 1106051088 drwxr-xr-x
	// -r--r--r-- 768 2166620161 -r--r--r--
	// Lrwxrwxrwx 768 2717843456 Lrwxrwxrwx
	// urwx------ 768 2311061504 urwx------
	// Dcrw------- 768 562036736 Dcrw-------
	// prw------- 768 293601280 prw-------
	// Srw------- 768 3246391296 Srw-------
	// Drw------- 768 1635778560 Drw-------
	// gtrw------- 768 2273312768 gtrw-------
	// readme.md 1234 gtrw------- 2023-11-14 22:13:21 +0000 UTC false
	// <nil> readme.md 1234 1234 gtrw------- 2023-11-14 22:13:21 +0000 UTC
	// -r--r--r--
	// drwxrwxrwx
}

func Example_raw() {
	var src bytes.Buffer
	w := zip.NewWriter(&src)
	w.SetOffset(0)
	fh := &zip.FileHeader{Name: "naïve.txt", Method: zip.Deflate, Comment: "café"}
	fh.Modified = time.Date(2024, 2, 29, 12, 0, 0, 0, time.UTC)
	f, _ := w.CreateHeader(fh)
	f.Write(genText(5000, 4))
	fmt.Println(fh.Flags, fh.CreatorVersion, fh.ReaderVersion, fh.Extra)
	d, _ := w.Create("empty/")
	n, err := d.Write(nil)
	fmt.Println(n, err)
	_, err = d.Write([]byte("x"))
	fmt.Println(err)
	fmt.Println(w.Flush())
	w.Close()
	fmt.Println(src.Len(), crc32.ChecksumIEEE(src.Bytes()))

	r, err := zip.NewReader(bytes.NewReader(src.Bytes()), int64(src.Len()))
	fmt.Println(err, len(r.File), r.File[0].NonUTF8, r.File[0].Comment, r.File[0].Modified.String())

	var dst bytes.Buffer
	w2 := zip.NewWriter(&dst)
	w2.SetOffset(100)
	for _, f := range r.File {
		fmt.Println(w2.Copy(f))
	}
	raw, _ := r.File[0].OpenRaw()
	b, _ := io.ReadAll(raw)
	rh := &zip.FileHeader{Name: "raw.bin", Method: zip.Deflate, CRC32: r.File[0].CRC32, CompressedSize64: uint64(len(b)), UncompressedSize64: 5000}
	rw, _ := w2.CreateRaw(rh)
	rw.Write(b)
	fmt.Println(rh.CompressedSize, rh.UncompressedSize)
	fmt.Println(w2.SetComment("copied"), w2.Close())
	err2 := w2.Close()
	fmt.Println(dst.Len(), crc32.ChecksumIEEE(dst.Bytes()))
	fmt.Println(err2)

	pad := append(make([]byte, 100), dst.Bytes()...)
	r2, err := zip.NewReader(bytes.NewReader(pad), int64(len(pad)))
	fmt.Println(err, r2.Comment)
	for _, f := range r2.File {
		off, _ := f.DataOffset()
		rc, _ := f.Open()
		out, err := io.ReadAll(rc)
		fmt.Println(f.Name, off, len(out), crc32.ChecksumIEEE(out), err)
	}
	zf := r2.File[2]
	zf.SetModTime(time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC))
	zf.SetMode(0600)
	fmt.Println(zf.Mode().String(), zf.ModTime().String())
	// Output:
	// 2056 20 20 [85 84 5 0 1 192 113 224 101]
	// 0 <nil>
	// zip: write to directory
	// <nil>
	// 1501 986449896
	// <nil> 2 false café 2024-02-29 12:00:00 +0000 +0000
	// <nil>
	// <nil>
	// 1256 5000
	// <nil> <nil>
	// 2853 1016383930
	// zip: writer closed twice
	// <nil> copied
	// naïve.txt 149 5000 1334420320 <nil>
	// empty/ 1457 0 0 <nil>
	// raw.bin 1494 5000 1334420320 <nil>
	// -rw------- 2001-02-03 04:05:06 +0000 UTC
}

func Example_errors() {
	_, err := zip.NewReader(bytes.NewReader([]byte("not a zip file")), 14)
	fmt.Println(err == zip.ErrFormat, err)
	_, err = zip.NewReader(bytes.NewReader(nil), -1)
	fmt.Println(err)
	fmt.Println(zip.ErrAlgorithm, zip.ErrChecksum, zip.ErrInsecurePath)

	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	_, err = w.CreateHeader(&zip.FileHeader{Name: "x.lz", Method: 99})
	fmt.Println(err == zip.ErrAlgorithm)
	f, _ := w.Create("data.txt")
	f.Write([]byte("checksummed data, checksummed data"))
	w.Close()
	fmt.Println(w.Close())

	bad := append([]byte{}, buf.Bytes()...)
	// Corrupt the CRC in the data descriptor and central directory.
	for i := 0; i+4 < len(bad); i++ {
		if bad[i] == 'P' && bad[i+1] == 'K' && bad[i+2] == 7 && bad[i+3] == 8 {
			bad[i+4] ^= 1
		}
	}
	r, _ := zip.NewReader(bytes.NewReader(bad), int64(len(bad)))
	rc, _ := r.File[0].Open()
	_, err = io.ReadAll(rc)
	fmt.Println(err)
	// Output:
	// true zip: not a valid zip file
	// zip: size cannot be negative
	// zip: unsupported compression algorithm zip: checksum error zip: insecure file path
	// true
	// zip: writer closed twice
	// zip: checksum error
}

var sink int

func BenchmarkWrite(b *testing.B) {
	data := genText(100000, 3)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		f, _ := w.Create("data.txt")
		f.Write(data)
		w.Close()
		sink += buf.Len()
	}
}

func BenchmarkRead(b *testing.B) {
	data := genText(100000, 3)
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, _ := w.Create("data.txt")
	f.Write(data)
	w.Close()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r, _ := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		rc, _ := r.File[0].Open()
		out, _ := io.ReadAll(rc)
		sink += len(out)
	}
}
