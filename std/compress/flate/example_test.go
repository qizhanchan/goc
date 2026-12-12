package flate_test

import (
	"bufio"
	"bytes"
	"compress/flate"
	"fmt"
	"hash/crc32"
	"io"
	"strings"
	"testing"
)

var _ = bufio.NewReader
var _ = strings.NewReader
var _ = crc32.ChecksumIEEE

// genText returns n bytes of deterministic, compressible text.
func genText(n int, seed uint32) []byte {
	words := []string{"the ", "quick ", "brown ", "fox ", "jumps ", "over ", "lazy ", "dog ", "goc ", "deflate\n", "0123456789", "zz"}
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

func compress(data []byte, level int) []byte {
	var b bytes.Buffer
	zw, err := flate.NewWriter(&b, level)
	if err != nil {
		fmt.Println(err)
		return nil
	}
	zw.Write(data)
	zw.Close()
	return b.Bytes()
}

func Example_levels() {
	fmt.Println(flate.NoCompression, flate.BestSpeed, flate.BestCompression, flate.DefaultCompression, flate.HuffmanOnly)
	text := genText(300, 1)
	for level := -2; level <= 9; level++ {
		c := compress(text, level)
		zr := flate.NewReader(bytes.NewReader(c))
		out, err := io.ReadAll(zr)
		fmt.Printf("%d %x %v %v %v\n", level, c, bytes.Equal(out, text), err, zr.Close())
	}
	// Output:
	// 0 1 9 -1 -2
	// -2 04c0c961ae201007f0bb05bc77fd97e0be949223c2800b3a2af0a9534d5aca21fde4f795176555376dd70f86ac5791b23811e244c88bb2aa9bb6eb07afe4455e9455ddb45d3f2c693b02be97b41d0171221876c88bb2aa9bb6eb8738114496b41d01225ec98b256d47806187f1e27b8757f2c290f52a5266c87a15293bd3ac57fc3bd3ac5718768813212fcaaa6edaae1f7ecf34eb1522961ffc888c17df3b1c6b8c17df3bf84317fe5b7e2062d8813f74c12b79e158c3b0836187381196b41d01961f8838d6f04a5e8c17df3b4496b41d0186ac579132cb0f1c6b9c69d6ebdf00 true <nil> <nil>
	// -1 548ecb1182401044ef06a0d709c1ff27148fb82c88a023087e3a1a53f2603e56efb8251eb6a6a6fb6d4f6fc793e96cbe58aed69bd46755d2fa41bbf7c2f773aa048fde7ae88ee78b3c6d904c35efd954007381f0d71662bb466f270962bc1767dd15ae94a10db2ff25de660099dee5055852aeee9ba957dfc88826c0df610f87c8508999d6c6487a01b290d83b762294ab93ba2b5cf91900 true <nil> <nil>
	// 0 002c01d3fe59303132333435363738396465666c6174650a7468652074686520303132333435363738396c617a7920303132333435363738396a756d707320a06a756d70732074686520646f672030313233343536373839746865207a7a6a756d7073207a7a6c617a79206a756d707320646f672062726f776e206c617a79206465666c6174650a6465666c6174650a717569636b2016717569636b20646f67207468652030313233343536373839d5717569636b207a7a666f7820d17a7a62726f776e20676f632062726f776e206f7665722017666f78207a7a646f67206f766572206c617a7920676f6320646f6720646f6720746865206a756d707320666f78207a7a676f63206c617a792062726f776e207a7a6a756d7073206465666c6174650a666f7820676f6320717569636b0300 true <nil> <nil>
	// 1 5c8e494ec5301044f71c00b67504e6e1282cfd3db49338e90c3649fa345c8905f7414acb10b12ab5aaf4fabddfdedd3f3c3e3dbfbcbe391f92c9fe2a478f1c3dfe9a64643f9d6de9c7059f1a397a38a6539da38788b622c9c88eb6f4e372cc2e33af030e60fd57732a8ded70ade198fe497c6b211278c3978892882d2e33af03f8c3cfb809bc41c431e99d8cec20b6704cbf4cb5d125b1d59142aa77750abc81d8622a8ded7e0600 true <nil> <nil>
	// 2 4c8ec9b1c2400c44ef3f80cfb543605f42e16866d1181b84cd186c45434a1cc887aa1153f6a9abab554fef385f2c57ebcd76b73f58e7eb22babf181c62701897ba906152cfdde576c74b230607cb3499637010d155a42e648016cb8453cbcf2b1230ffcbd974a5a9f0af6199127a94f8e820e2b9c75b4449c4e6c7e4876b31f3dc43c432694f8f884de265a6dae825b1d123c565efece4b907b141d395a6fa0e00 true <nil> <nil>
	// 3 5c8ecb11c2301043ef1400d72d81ffa7148ec19f754840243810b61a5ae2403fcc78f190e1a491b57ed27e3a9b2f96abf566bbb3ced74574a3181cc5e0e897d4853c06f6d89d2e577aaac4e0c88207710c8e443415497fd558301d5adccf941e735fd6a62b4d4563150bfe1bf1d640c4a3a797889218e6cbc4cdb534f1e849c482d5a7228649bcccd4357ac9307aa4b8bc3b6ff2e88961a8e94a537d0600 true <nil> <nil>
	// 4 548ecb1182401044ef06a0d709c1ff27148fb82c88a023087e3a1a53f2603e56efb8251eb6a6a6fb6d4f6fc793e96cbe58aed69bd46755d2fa41bbf7c2f773aa048fde7ae88ee78b3c6d904c35efd954007381f0d71662bb466f270962bc1767dd15ae94a10db2ff25de660099dee5055852aeee9ba957dfc88826c0df610f87c8508999d6c6487a01b2b8d83b762294ab93ba2b5cf91900 true <nil> <nil>
	// 5 548ecb1182401044ef06a0d709c1ff27148fb82c88a023087e3a1a53f2603e56efb8251eb6a6a6fb6d4f6fc793e96cbe58aed69bd46755d2fa41bbf7c2f773aa048fde7ae88ee78b3c6d904c35efd954007381f0d71662bb466f270962bc1767dd15ae94a10db2ff25de660099dee5055852aeee9ba957dfc88826c0df610f87c8508999d6c6487a01b290d83b762294ab93ba2b5cf91900 true <nil> <nil>
	// 6 548ecb1182401044ef06a0d709c1ff27148fb82c88a023087e3a1a53f2603e56efb8251eb6a6a6fb6d4f6fc793e96cbe58aed69bd46755d2fa41bbf7c2f773aa048fde7ae88ee78b3c6d904c35efd954007381f0d71662bb466f270962bc1767dd15ae94a10db2ff25de660099dee5055852aeee9ba957dfc88826c0df610f87c8508999d6c6487a01b290d83b762294ab93ba2b5cf91900 true <nil> <nil>
	// 7 548ec915c2400c43ef14005797c0be94c2312493b0040642c2a26a688903fdf064e3477298e767eb8fa4f570349e4c67f3c5729585bc4cead0abb741f8fe4a99e0d95af7cdf17c95970d92592c5a322f80a980feb585d8a68af793e8d1f37c5e9a5d7a90be0db2dd121f13803c3ee40d985311d39f67bc854a061401fed65d83c8f0e29ed6c6486a0a9989f7f64e848868f67700 true <nil> <nil>
	// 8 548ec915c2400c43ef14005797c0be94c2312493b0040642c2a26a688903fdf064e3477298e767eb8fa4f570349e4c67f3c5729585bc4cead0abb741f8fe4a99e0d95af7cdf17c95970d92592c5a322f80a980feb585d8a68af793e8d1f37c5e9a5d7a90be0db2dd121f13803c3ee40d985311d39f67bc854a061401fed65d83c8f0e29ed6c6486a0a9989f7f64e848868f67700 true <nil> <nil>
	// 9 548ec915c2400c43ef14005797c0be94c2312493b0040642c2a26a688903fdf064e3477298e767eb8fa4f570349e4c67f3c5729585bc4cead0abb741f8fe4a99e0d95af7cdf17c95970d92592c5a322f80a980feb585d8a68af793e8d1f37c5e9a5d7a90be0db2dd121f13803c3ee40d985311d39f67bc854a061401fed65d83c8f0e29ed6c6486a0a9989f7f64e848868f67700 true <nil> <nil>
}

func Example_large() {
	data := genText(150000, 7)
	for level := -2; level <= 9; level++ {
		c := compress(data, level)
		zr := flate.NewReader(bytes.NewReader(c))
		out, err := io.ReadAll(zr)
		fmt.Println(level, len(c), crc32.ChecksumIEEE(c), bytes.Equal(out, data), err)
	}
	// Output:
	// -2 95197 3858492603 true <nil>
	// -1 30682 3259195370 true <nil>
	// 0 150017 4253192785 true <nil>
	// 1 37577 2337000245 true <nil>
	// 2 36442 3724601899 true <nil>
	// 3 36814 3135345904 true <nil>
	// 4 32226 1376972785 true <nil>
	// 5 31701 4247359353 true <nil>
	// 6 30682 3259195370 true <nil>
	// 7 31102 2382144933 true <nil>
	// 8 29743 3368920669 true <nil>
	// 9 26925 888381157 true <nil>
}

// logWriter prints every Write it gets.
type logWriter struct {
	n int
}

func (w *logWriter) Write(p []byte) (int, error) {
	w.n += len(p)
	fmt.Printf("write %d: %x\n", len(p), p)
	return len(p), nil
}

func flushVia(zw *flate.Writer) error { return zw.Flush() }

func Example_writer() {
	var lw logWriter
	var b2 bytes.Buffer
	zw, _ := flate.NewWriter(&lw, flate.BestSpeed)
	n, err := zw.Write([]byte("A long time ago in a galaxy far, far away..."))
	fmt.Println(n, err)
	fmt.Println(zw.Flush())
	fmt.Println(flushVia(zw))
	fmt.Println(zw.Close())
	fmt.Println(zw.Close())
	n, err = zw.Write([]byte("x"))
	fmt.Println(n, err)

	zw.Reset(&b2)
	zw.Write([]byte("reset writer, reset writer, reset writer, reset writer"))
	zw.Close()
	fmt.Println(lw.n)
	fmt.Printf("%x\n", b2.Bytes())

	_, err = flate.NewWriter(&b2, 10)
	fmt.Println(err)
	_, err = flate.NewWriterDict(&b2, -3, nil)
	fmt.Println(err)
	// Output:
	// 44 <nil>
	// write 1: 00
	// write 4: 2c00d3ff
	// write 44: 41206c6f6e672074696d652061676f20696e20612067616c617879206661722c2066617220617761792e2e2e
	// write 1: 00
	// write 4: 0000ffff
	// <nil>
	// write 1: 00
	// write 4: 0000ffff
	// <nil>
	// write 2: 0300
	// <nil>
	// <nil>
	// 0 flate: closed writer
	// 61
	// 003600c9ff7265736574207772697465722c207265736574207772697465722c207265736574207772697465722c207265736574207772697465720300
	// flate: invalid compression level 10: want value in range [-2, 9]
	// flate: invalid compression level -3: want value in range [-2, 9]
}

func Example_dictionary() {
	const dict = `<?xml version="1.0"?>` + `<book>` + `<data>` + `<meta name="` + `" content="`
	const data = `<?xml version="1.0"?>
<book>
	<meta name="title" content="The Go Programming Language"/>
	<meta name="authors" content="Alan Donovan and Brian Kernighan"/>
	<meta name="published" content="2015-10-26"/>
	<data>...</data>
</book>
`
	var b bytes.Buffer
	zw, err := flate.NewWriterDict(&b, flate.DefaultCompression, []byte(dict))
	if err != nil {
		fmt.Println(err)
		return
	}
	zw.Write([]byte(data))
	zw.Close()
	fmt.Printf("%d %x\n", b.Len(), b.Bytes())

	fmt.Println("Decompressed output using the dictionary:")
	zr := flate.NewReaderDict(bytes.NewReader(b.Bytes()), []byte(dict))
	out, err := io.ReadAll(zr)
	fmt.Print(string(out))
	fmt.Println(err, zr.Close())

	fmt.Println("Substrings matched by the dictionary are marked with #:")
	hashDict := []byte(dict)
	for i := range hashDict {
		hashDict[i] = '#'
	}
	zr = flate.NewReaderDict(bytes.NewReader(b.Bytes()), hashDict)
	out, _ = io.ReadAll(zr)
	fmt.Print(string(out))
	// Output:
	// 141 6ccfb1eac23010c7f1f99fa738ba37690b7fa72a2882830e0ebec0d51e4930bd9334f1f9857609ea76c37dbef0fbe9d40ad55f89924f812ab80b27e2b4ad6e8ee024708d62234e93670b17649bd152653e2ce6e424ce85de0764380acb0b19904738448f0c678aecad43fe4a3cf310fcec682c225dd3fed76d53779bf57d19aab5eecd72a9de0c228f9d7a0f00
	// Decompressed output using the dictionary:
	// <?xml version="1.0"?>
	// <book>
	// 	<meta name="title" content="The Go Programming Language"/>
	// 	<meta name="authors" content="Alan Donovan and Brian Kernighan"/>
	// 	<meta name="published" content="2015-10-26"/>
	// 	<data>...</data>
	// </book>
	// <nil> <nil>
	// Substrings matched by the dictionary are marked with #:
	// #####################
	// ######
	// 	############title" content="The Go Programming Language"/#
	// 	############authors" content="Alan Donovan and Brian Kernighan"/#
	// 	############published" content="2015-10-26"/#
	// 	######...</#####
	// </book>
}

func Example_reset() {
	proverbs := []string{
		"Don't communicate by sharing memory, share memory by communicating.\n",
		"Concurrency is not parallelism.\n",
		"The bigger the interface, the weaker the abstraction.\n",
		"Documentation is for users.\n",
	}
	var b0, b1, b2, b3 bytes.Buffer
	zw, _ := flate.NewWriter(&b0, flate.DefaultCompression)
	zw.Write([]byte(proverbs[0]))
	zw.Close()
	zw.Reset(&b1)
	zw.Write([]byte(proverbs[1]))
	zw.Close()
	zw.Reset(&b2)
	zw.Write([]byte(proverbs[2]))
	zw.Close()
	zw.Reset(&b3)
	zw.Write([]byte(proverbs[3]))
	zw.Close()
	fmt.Printf("%x\n%x\n%x\n%x\n", b0.Bytes(), b1.Bytes(), b2.Bytes(), b3.Bytes())

	r0 := bytes.NewReader(b0.Bytes())
	r1 := bytes.NewReader(b1.Bytes())
	r2 := bytes.NewReader(b2.Bytes())
	r3 := bytes.NewReader(b3.Bytes())
	zr := flate.NewReader(r0)
	out, err := io.ReadAll(zr)
	fmt.Print(string(out))
	fmt.Println(err, zr.Close())
	var rs flate.Resetter = zr.(flate.Resetter)
	fmt.Println(rs.Reset(r1, nil))
	out, err = io.ReadAll(zr)
	fmt.Print(string(out))
	fmt.Println(err, zr.Close())
	zr.(flate.Resetter).Reset(r2, nil)
	out, err = io.ReadAll(zr)
	fmt.Print(string(out))
	zr.(flate.Resetter).Reset(r3, nil)
	out, err = io.ReadAll(zr)
	fmt.Print(string(out))
	fmt.Println(err, zr.Close())
	// Output:
	// 004400bbff446f6e277420636f6d6d756e69636174652062792073686172696e67206d656d6f72792c207368617265206d656d6f727920627920636f6d6d756e69636174696e672e0a0300
	// 002000dfff436f6e63757272656e6379206973206e6f7420706172616c6c656c69736d2e0a0300
	// 003600c9ff546865206269676765722074686520696e746572666163652c20746865207765616b657220746865206162737472616374696f6e2e0a0300
	// 001c00e3ff446f63756d656e746174696f6e20697320666f722075736572732e0a0300
	// Don't communicate by sharing memory, share memory by communicating.
	// <nil> <nil>
	// <nil>
	// Concurrency is not parallelism.
	// <nil> <nil>
	// The bigger the interface, the weaker the abstraction.
	// Documentation is for users.
	// <nil> <nil>
}

func Example_errors() {
	c := compress([]byte("some data that will be cut short, some data that will be cut short"), 6)
	zr := flate.NewReader(bytes.NewReader(c[:len(c)/2]))
	_, err := io.ReadAll(zr)
	fmt.Println(err, zr.Close())

	bad := []byte{0xff, 0xff, 0xff, 0xff}
	zr = flate.NewReader(bytes.NewReader(bad))
	_, err = io.ReadAll(zr)
	fmt.Println(err)
	if ce, ok := err.(flate.CorruptInputError); ok {
		fmt.Println(int64(ce), ce.Error())
	}
	stored := []byte{0x01, 0x05, 0x00, 0x00, 0x00}
	zr = flate.NewReader(bytes.NewReader(stored))
	_, err = io.ReadAll(zr)
	fmt.Println(err)

	fmt.Println(flate.InternalError("bad state").Error())
	re := &flate.ReadError{Offset: 12, Err: io.EOF}
	fmt.Println(re.Error(), re.Offset, re.Err)
	we := &flate.WriteError{Offset: 34, Err: io.ErrShortWrite}
	fmt.Println(we.Error(), we.Offset, we.Err)
	// Output:
	// unexpected EOF unexpected EOF
	// flate: corrupt input before offset 1
	// 1 flate: corrupt input before offset 1
	// flate: corrupt input before offset 5
	// flate: internal error: bad state
	// flate: read error at offset 12: EOF 12 EOF
	// flate: write error at offset 34: short write 34 short write
}

func readVia(r flate.Reader) {
	c, err := r.ReadByte()
	fmt.Println(c, err)
	buf := make([]byte, 4)
	n, err := r.Read(buf)
	fmt.Println(n, err, string(buf[:n]))
}

func Example_reader() {
	readVia(bufio.NewReader(strings.NewReader("xyzzy")))
	// Streams produced by Go: stored blocks, then a fixed Huffman block.
	streams := [][]byte{
		{0x0, 0x7, 0x0, 0xf8, 0xff, 0x73, 0x74, 0x6f, 0x72, 0x65, 0x64, 0x20, 0x0, 0x0, 0x0, 0xff, 0xff, 0x3, 0x0},
		{0x4a, 0xa9, 0xcc, 0x4b, 0xcc, 0xcd, 0x4c, 0x56, 0xc8, 0x28, 0x4d, 0x4b, 0xcb, 0x4d, 0xcc, 0x53, 0x48, 0xca, 0xc9, 0x4f, 0xce, 0xd6, 0x51, 0x20, 0x4d, 0x38, 0x31, 0x29, 0x39, 0x25, 0x35, 0x2d, 0x3d, 0x23, 0x33, 0x2b, 0x3b, 0x27, 0x37, 0x2f, 0xbf, 0xa0, 0xb0, 0xa8, 0xb8, 0xa4, 0xb4, 0xac, 0xbc, 0xa2, 0xb2, 0x4a, 0xc1, 0xd1, 0xc9, 0xd9, 0xc5, 0xd5, 0xcd, 0xdd, 0xc3, 0xd3, 0xcb, 0xdb, 0xc7, 0xd7, 0xcf, 0x3f, 0x20, 0x30, 0x28, 0x38, 0x24, 0x34, 0x2c, 0x3c, 0x22, 0x32, 0x4a, 0xc1, 0xc0, 0xd0, 0xc8, 0xd8, 0xc4, 0xd4, 0xcc, 0xdc, 0xc2, 0x12, 0x30, 0x0},
	}
	for _, st := range streams {
		zr := flate.NewReader(bytes.NewReader(st))
		out, err := io.ReadAll(zr)
		fmt.Printf("%q %v\n", out, err)
	}
	// Output:
	// 120 <nil>
	// 4 <nil> yzzy
	// "stored " <nil>
	// "dynamic huffman block, dynamic huffman block, dynamic huffman block, abcdefghijklmnopqrstuvwxyz ABCDEFGHIJKLMNOPQRSTUVWXYZ 0123456789" <nil>
}

var sink int

func BenchmarkCompress(b *testing.B) {
	benchData := genText(100000, 3)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink += len(compress(benchData, flate.DefaultCompression))
	}
}

func BenchmarkCompressBest(b *testing.B) {
	benchData := genText(100000, 3)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sink += len(compress(benchData, flate.BestCompression))
	}
}

func BenchmarkDecompress(b *testing.B) {
	benchData := genText(100000, 3)
	c := compress(benchData, flate.DefaultCompression)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		zr := flate.NewReader(bytes.NewReader(c))
		out, _ := io.ReadAll(zr)
		sink += len(out)
	}
}
