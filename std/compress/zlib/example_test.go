package zlib_test

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"hash/crc32"
	"io"
	"testing"
)

var _ = crc32.ChecksumIEEE

func genText(n int, seed uint32) []byte {
	words := []string{"the ", "quick ", "brown ", "fox ", "jumps ", "over ", "lazy ", "dog ", "goc ", "zlib\n", "0123456789", "zz"}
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

func ExampleNewWriter() {
	var b bytes.Buffer

	w := zlib.NewWriter(&b)
	w.Write([]byte("hello, world\n"))
	w.Close()
	fmt.Println(b.Bytes())
	// Output:
	// [120 156 0 13 0 242 255 104 101 108 108 111 44 32 119 111 114 108 100 10 3 0 33 231 4 147]
}

func ExampleNewReader() {
	buff := []byte{120, 156, 0, 13, 0, 242, 255, 104, 101, 108, 108, 111,
		44, 32, 119, 111, 114, 108, 100, 10, 3, 0, 33, 231, 4, 147}
	b := bytes.NewReader(buff)

	r, err := zlib.NewReader(b)
	if err != nil {
		panic(err)
	}
	out, err := io.ReadAll(r)
	fmt.Print(string(out))
	fmt.Println(err, r.Close())
	// Output:
	// hello, world
	// <nil> <nil>
}

func flushVia(w *zlib.Writer) error { return w.Flush() }

func ExampleNewWriterLevel() {
	fmt.Println(zlib.NoCompression, zlib.BestSpeed, zlib.BestCompression, zlib.DefaultCompression, zlib.HuffmanOnly)
	data := genText(400, 5)
	for level := -2; level <= 9; level++ {
		var b bytes.Buffer
		w, err := zlib.NewWriterLevel(&b, level)
		w.Write(data[:200])
		flushVia(w)
		w.Write(data[200:])
		fmt.Println(err, w.Close())
		fmt.Printf("%d %x\n", level, b.Bytes())
		r, err := zlib.NewReader(bytes.NewReader(b.Bytes()))
		out, err2 := io.ReadAll(r)
		fmt.Println(err, err2, bytes.Equal(out, data))
	}
	var b bytes.Buffer
	_, err := zlib.NewWriterLevel(&b, 11)
	fmt.Println(err)
	_, err = zlib.NewWriterLevelDict(&b, -5, []byte("d"))
	fmt.Println(err)
	// Output:
	// 0 1 9 -1 -2
	// <nil> <nil>
	// -2 780104c0e961c2300c05e0ff4cf146e00e6cd035b062643bc7cb6135443375ba4ec05753444b4558b88d080bb7116f7ea014b4542805b365e9d0bf7c47b1615ac1dfb8a0a54229982d4b879a2266cbd2e1cd0f9402a5e0a7a5a2a60877ef7338cc96a5c3f174be5c6ff7e6f1ec5fbee34f29706fdc9582e3e97cb9deeecde3f95f53444d113545141ba615eec5866945b1615ae17d0e87b0701b51be000000ffff04c0cb51c4300c06e03b572e1cff12f6fde88306b25ac5761c8fec586212b5420f34c20c9550c47e566a47108246461042b34419cd1265f89c1e6fa3ac78d7c8186585ce836f689628e3f72708a159a20c77778d8c79f00ddfff9395da31ca8aa70404214c566a87bb46c6dfa7fb282b9e12a091b1db1f8ea7f3e57abb374b94e1ae91f1a1913159a91dbbfde1783a5faeb7fb64a576cc836f902f5ed02c51c66391d700d6018e9e
	// <nil> <nil> true
	// <nil> <nil>
	// -1 789c2ac9485548c94f57482aca2fcf839269f9150ae9f9c96071105d589a999cad90935855a990559a5b50ac905f965a84260b3207a20ea61b843d408a40525555553999495c1015068646c626a666e616966033d780545655995755811808c94f208d300cb1b8aa0a4243793999495c4945f9e5790a5900000000ffff020b80f48314239c0521c10a41ee1206c9821825609b21b2a7d721d45755555581d480a567bf81d803d200f32dcc1d2045e742aaaa6072203ec2e930c340a21208e7231440f8605bc08159589a999cad9054940f1800d6018e9e
	// <nil> <nil> true
	// <nil> <nil>
	// 0 780100c80037ff74686520646f672062726f776e2062726f776e20666f7820676f6320646f6720676f6320717569636b206c617a79206a756d7073206f76657220646f6720676f6320717569636b2074686520717569636b20666f7820676f6320676f632048646f6720746865207a7a7a6c69620a717569636b20303132333435363738396c617a7920ac676f63207a7a377a7a676f632030313233343536373839f27468652074686520746865206a756d7073207a7a6a756d7073206a756d7073207a6c69620a62726f776e206a000000ffff00c80037ff756d707320676f632074686520676f6320717569636b20717569636b207a6c69620a666f78201374686520666f7820746c617a7920717569636b20cbae676f6320717569636b207a7a7a7a746865206c617a79209bec6a756d707320666f7820646f6720676f63206a756d7073207a7a74686520ce547a7a666f7820646f67207468652030313233343536373839717569636b207a7a7468652018746865206a756d707320303132333435363738396a756d7073206c617a79206f76657220717569636b2062726f0300d6018e9e
	// <nil> <nil> true
	// <nil> <nil>
	// 1 78015c8edd0dc2300c84df3bc58dc07f6103d668dce0a40d352d09a59e89e9980089a612e2c196ecef4e77d159d4c230838c5dde17798285be7f16429f3cb508954e68d2f576873cecf047a3b359b7b85908e75a18d159a86af0a6e893a716abf566bbdb1fcae329543ae1c542502d5559e807bea3b358660e569d0be42b78539841c60ecd070000ffff2acd2d285648cf4f066b40381ae274b0dd69f9150ac22519a90a69f9150a253989559550d9d3eb109eacaaaaaa2ac948857876f61b88b169f91570df426d062b3a17525505932bc94845723ac460882a0984f3111e8718030e52706016966626672b2415e5030600d6018e9e
	// <nil> <nil> true
	// <nil> <nil>
	// 2 785e5c8edbb182400c86dfa9e22fe11c6f6807b6c186985d5889e022929aacce0a9cc175c6f12533c997ff923ca356811b74eaf23ce91da2b4dc4509fd18a845ac6c46339e2f57e88d871f9a3ce7bf8f5a9470ac55903cc3cc6270453f066af1f7bf5a6fb6bb727f8895cd788812cc4a3351fa82cfe479f14d9e73b0d9bb40de6270851b74ead0bc000000ffff020ba7e7278315231c0d21c176a7e55728089764a42aa4e5572894e424565542654faf4378b2aaaaaaaa242315e2d9d96f20c6a6e557c07d0bb519ace85c4855154cae242315c9e930c34a3252152410ce472880f0c1410a0eccc2d2cce46c85a4a27cc000d6018e9e
	// <nil> <nil> true
	// <nil> <nil>
	// 3 785e5c8edd0dc2300c84df99c223f05fd88035881b9c96d2839052f04c4cc704484e90505f4e963fdd67a7e0a986908b18fb92273c49c0b61730dd8686cfd41df545ed70b9de090f1f2734055fa65f5bc074a8218654b56bdc2c9be68be56abdd956bbbd39df0226d54a55c07ff09382b7720abe1c56cd0fe434a58b187b6abf000000ffff02bb2b3d3f19ac18e1688885608569f9150ac22519a9600796806d86c89e5e87505f5555555592910af1ecec37107bd2f22be0be858840149d0ba9aa82c99564a422391d6230449504c2f9088f438c013b021c9885a599c9d90a4945f9800100d6018e9e
	// <nil> <nil> true
	// <nil> <nil>
	// 4 785e2ac9485548c94f57482aca2fcf839269f9150ae9f9c96071105d589a999cad90935855a990559a5b50ac905f965a84260b3207a20ea61b24e701321a24555555959399c40551616068646c626a666e610936730d48655595795515888190fc04d208c3108babaa203494979399c49554945f9ea79005000000ffff02bb0ba41fa401e12c888560bb41ee1206c9821825609b21b2a7d721d45755555581d480a567bf81d803d200f32dd466b0a2732155553039902684d3618681442510ce4728801803b6051c9885a599c9d90a4945f9800100d6018e9e
	// <nil> <nil> true
	// <nil> <nil>
	// 5 785e2ac9485548c94f57482aca2fcf839269f9150ae9f9c96071105d589a999cad90935855a990559a5b50ac905f965a84260b3207c282e906e9f400290249555555e5642671415418181a199b989a995b5882cd5c03525955655e55056220243f8134c230c4e2aa2a080de5e56426712515e597e7296401000000ffff020b80f48334209c05b1106c37c85dc2205910a3046c3344f6f43a84faaaaaaa2a901ab0f4ec37107b401a60be85b903a4e85c4855154c0ec447381d6a2d589504c2f908051063c0b68003b3b03433395b21a9281f3000d6018e9e
	// <nil> <nil> true
	// <nil> <nil>
	// 6 789c2ac9485548c94f57482aca2fcf839269f9150ae9f9c96071105d589a999cad90935855a990559a5b50ac905f965a84260b3207a20ea61b843d408a40525555553999495c1015068646c626a666e616966033d780545655995755811808c94f208d300cb1b8aa0a4243793999495c4945f9e5790a5900000000ffff020b80f48314239c0521c10a41ee1206c9821825609b21b2a7d721d45755555581d480a567bf81d803d200f32dcc1d2045e742aaaa6072203ec2e930c340a21208e7231440f8605bc08159589a999cad9054940f1800d6018e9e
	// <nil> <nil> true
	// <nil> <nil>
	// 7 78da2ac9485548c94f57482aca2fcf839269f9150ae9f9c96071105d589a999cad90935855a990559a5b50ac905f965a84260b3207c282e906610f902290545555554e661217448581a191b189a999b98525d8cc3520955555e65555200642f21348230c432caeaa82d0501ec8488893b300000000ffff020b80f48314239c0521c10a41ee1206c9821825609b21b2a7d721d45755555581d480a567bf81d803d200f32dcc1d2045e742aaaa6072203ec2e930c340a21208e7231440f8605bc08109d19054940f1800d6018e9e
	// <nil> <nil> true
	// <nil> <nil>
	// 8 78da2ac9485548c94f57482aca2fcf839269f9150ae9f9c96071105d589a999cad90935855a990559a5b50ac905f965a84260b3207c282e906610f902290545555554e661217448581a191b189a999b98525d8cc3520955555e65555200642f21348230c432caeaa82d0501ec8488893b300000000ffff020b80f48314239c0521c10a41ee1206c9821825609b21b2a7d721d45755555581d480a567bf81d803d200f32dcc1d2045e742aaaa6072203ec2e930c340a21208e7231440f8605bc08109d19054940f1800d6018e9e
	// <nil> <nil> true
	// <nil> <nil>
	// 9 78da2ac9485548c94f57482aca2fcf839269f9150ae9f9c96071105d589a999cad90935855a990559a5b50ac905f965a84260b3207c282e906610f902290545555554e661217448581a191b189a999b98525d8cc3520955555e65555200642f21348230c432caeaa82d0501ec8488893b300000000ffff020b80f48314239c0521c10a41ee1206c9821825609b21b2a7d721d45755555581d480a567bf81d803d200f32dcc1d2045e742aaaa6072203ec2e930c340a21208e7231440f8605bc08109d19054940f1800d6018e9e
	// <nil> <nil> true
	// zlib: invalid compression level: 11
	// zlib: invalid compression level: -5
}

func ExampleNewWriterLevelDict() {
	dict := []byte("hello gopher hello goc ")
	var b bytes.Buffer
	w, _ := zlib.NewWriterLevelDict(&b, zlib.BestCompression, dict)
	w.Write([]byte("hello goc, hello gopher, hello goc, hello gopher"))
	w.Close()
	fmt.Printf("%x\n", b.Bytes())

	r, err := zlib.NewReaderDict(bytes.NewReader(b.Bytes()), dict)
	out, err2 := io.ReadAll(r)
	fmt.Println(string(out), err, err2)

	_, err = zlib.NewReader(bytes.NewReader(b.Bytes()))
	fmt.Println(err)
	_, err = zlib.NewReaderDict(bytes.NewReader(b.Bytes()), []byte("other"))
	fmt.Println(err == zlib.ErrDictionary, err)
	// Output:
	// 78f968c0086782b374149055e8e09028020c00a23b1131
	// hello goc, hello gopher, hello goc, hello gopher <nil> <nil>
	// zlib: invalid dictionary
	// true zlib: invalid dictionary
}

func ExampleWriter_Reset() {
	var b1, b2 bytes.Buffer
	w := zlib.NewWriter(&b1)
	w.Write([]byte("first stream, first stream"))
	w.Close()
	w.Reset(&b2)
	w.Write([]byte("second stream"))
	w.Close()
	fmt.Printf("%x\n%x\n", b1.Bytes(), b2.Bytes())

	r1 := bytes.NewReader(b1.Bytes())
	r2 := bytes.NewReader(b2.Bytes())
	zr, _ := zlib.NewReader(r1)
	out, err := io.ReadAll(zr)
	fmt.Println(string(out), err)
	var rs zlib.Resetter = zr.(zlib.Resetter)
	fmt.Println(rs.Reset(r2, nil))
	out, err = io.ReadAll(zr)
	fmt.Println(string(out), err, zr.Close())
	// Output:
	// 789c001a00e5ff66697273742073747265616d2c2066697273742073747265616d0300868609f5
	// 789c000d00f2ff7365636f6e642073747265616d030024310529
	// first stream, first stream <nil>
	// <nil>
	// second stream <nil> <nil>
}

func Example_errors() {
	good := []byte{120, 156, 0, 13, 0, 242, 255, 104, 101, 108, 108, 111,
		44, 32, 119, 111, 114, 108, 100, 10, 3, 0, 33, 231, 4, 147}
	_, err := zlib.NewReader(bytes.NewReader([]byte{0x78}))
	fmt.Println(err)
	_, err = zlib.NewReader(bytes.NewReader([]byte{0x77, 0x9c}))
	fmt.Println(err == zlib.ErrHeader, err)
	bad := append([]byte{}, good...)
	bad[len(bad)-1] ^= 1
	r, _ := zlib.NewReader(bytes.NewReader(bad))
	out, err := io.ReadAll(r)
	fmt.Println(string(out), err == zlib.ErrChecksum, err, r.Close())
	r, _ = zlib.NewReader(bytes.NewReader(good[:len(good)-2]))
	_, err = io.ReadAll(r)
	fmt.Println(err)
	// Output:
	// unexpected EOF
	// true zlib: invalid header
	// hello, world
	//  true zlib: invalid checksum zlib: invalid checksum
	// unexpected EOF
}

func Example_large() {
	data := genText(120000, 9)
	for _, level := range []int{1, 6, 9} {
		var b bytes.Buffer
		w, _ := zlib.NewWriterLevel(&b, level)
		w.Write(data)
		w.Close()
		r, _ := zlib.NewReader(bytes.NewReader(b.Bytes()))
		out, err := io.ReadAll(r)
		fmt.Println(level, b.Len(), crc32.ChecksumIEEE(b.Bytes()), bytes.Equal(out, data), err)
	}
	// Output:
	// 1 31447 3048283902 true <nil>
	// 6 25193 3656520491 true <nil>
	// 9 22671 1950306560 true <nil>
}

var sink int

func BenchmarkCompress(b *testing.B) {
	data := genText(100000, 3)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var buf bytes.Buffer
		w := zlib.NewWriter(&buf)
		w.Write(data)
		w.Close()
		sink += buf.Len()
	}
}

func BenchmarkDecompress(b *testing.B) {
	data := genText(100000, 3)
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	w.Write(data)
	w.Close()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		r, _ := zlib.NewReader(bytes.NewReader(buf.Bytes()))
		out, _ := io.ReadAll(r)
		sink += len(out)
	}
}
