package binary_test

import (
	"bytes"
	"encoding/binary"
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

type bytesReader struct {
	s   string
	pos int
}

func (r *bytesReader) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) && r.pos < len(r.s) {
		p[n] = r.s[r.pos]
		n++
		r.pos++
	}
	if n == 0 && len(p) > 0 {
		return 0, io.EOF
	}
	return n, nil
}

func (r *bytesReader) ReadByte() (byte, error) {
	if r.pos >= len(r.s) {
		return 0, io.EOF
	}
	c := r.s[r.pos]
	r.pos++
	return c, nil
}

type Header struct {
	Magic   uint32
	Version int16
	Flags   [3]uint8
	Pad     [2]byte // Go would also write zeros for a blank `_` field; goc drops blank fields
	Ratio   float32
	Scale   float64
	OK      bool
	Off     int64
}

type Bad struct {
	A int32
	B int
}

func orders(o binary.ByteOrder, a binary.AppendByteOrder) {
	b := make([]byte, 8)
	o.PutUint16(b[:], 0x0102)
	fmt.Println(o.String(), b, o.Uint16(b[:]))
	o.PutUint32(b[:], 0x01020304)
	fmt.Println(b, o.Uint32(b[:]))
	o.PutUint64(b[:], 0x0102030405060708)
	fmt.Println(b, o.Uint64(b[:]))
	// Temporaries: moving a local Vec through the interface call
	// double-frees (bugs/binary-1.md, binary-4).
	fmt.Println(a.String(), a.AppendUint16([]byte{0xff}, 0xa1b2), a.AppendUint32([]byte{}, 0xc1c2c3c4),
		a.AppendUint64([]byte{1}, 0x51d2d3d4d5d6d7d8))
}

func Example() {
	orders(binary.LittleEndian, binary.LittleEndian)
	orders(binary.BigEndian, binary.BigEndian)
	orders(binary.NativeEndian, binary.NativeEndian)

	fmt.Println(binary.MaxVarintLen16, binary.MaxVarintLen32, binary.MaxVarintLen64)
	buf := make([]byte, binary.MaxVarintLen64)
	for _, x := range []uint64{0, 1, 127, 128, 255, 300, 16384, 1 << 32, ^uint64(0)} {
		n := binary.PutUvarint(buf[:], x)
		y, m := binary.Uvarint(buf[:n])
		fmt.Println("uvarint", x, buf[:n], y, m)
	}
	for _, x := range []int64{0, 1, -1, 63, -64, 64, -65, 1<<62 + (1<<62 - 1), -1 << 62 * 2} {
		n := binary.PutVarint(buf[:], x)
		y, m := binary.Varint(buf[:n])
		fmt.Println("varint", x, buf[:n], y, m)
	}
	av := binary.AppendUvarint([]byte{9}, 1000)
	av = binary.AppendVarint(av, -1000)
	fmt.Println(av)
	u1, n1 := binary.Uvarint([]byte{0x80, 0x80})
	fmt.Println(u1, n1)
	u2, n2 := binary.Uvarint([]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x02})
	fmt.Println(u2, n2)
	u3, n3 := binary.Uvarint([]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0x01})
	fmt.Println(u3, n3)
	v4, n4 := binary.Varint([]byte{})
	fmt.Println(v4, n4)

	r := bytesReader{s: "\xac\x02\x01\xff\xff\x03\x80"}
	for i := 0; i < 5; i++ {
		x, err := binary.ReadUvarint(&r)
		fmt.Println("read uvarint", x, err)
	}
	r2 := bytesReader{s: "\x03\x04\xff\xff\xff\xff\xff\xff\xff\xff\xff\x7f"}
	for i := 0; i < 4; i++ {
		x, err := binary.ReadVarint(&r2)
		fmt.Println("read varint", x, err)
	}

	h := Header{Magic: 0xCAFEBABE, Version: -2, Flags: [3]uint8{1, 2, 3}, Ratio: 1.5, Scale: -0.25, OK: true, Off: -77}
	fmt.Println("sizes", binary.Size(h), binary.Size(&h), binary.Size(uint16(1)), binary.Size(true), binary.Size(1.0),
		binary.Size(float32(1)), binary.Size(5), binary.Size(Bad{}), binary.Size("x"))
	fmt.Println(binary.Size([]uint32{1, 2, 3}), binary.Size([]int16{1, 2}), binary.Size([4]int64{}), binary.Size([]int{1}))
	var w bufW
	fmt.Println(binary.Write(&w, binary.BigEndian, h))
	fmt.Println(len(w.b), w.b)
	fmt.Println(binary.Write(&w, binary.LittleEndian, []int16{-1, 2, -3}))
	fmt.Println(binary.Write(&w, binary.LittleEndian, Bad{}) != nil)
	fmt.Println(w.b[32:])

	var h2 Header
	rd := bytesReader{s: string(w.b)}
	fmt.Println(binary.Read(&rd, binary.BigEndian, &h2))
	fmt.Println(h2.Magic, h2.Version, h2.Flags, h2.Ratio, h2.Scale, h2.OK, h2.Off)
	s3 := make([]int16, 3)
	fmt.Println(binary.Read(&rd, binary.LittleEndian, s3[:]), s3)
	var x32 uint32
	fmt.Println(binary.Read(&rd, binary.LittleEndian, &x32), x32)
	rd2 := bytesReader{s: "\x01\x02"}
	fmt.Println(binary.Read(&rd2, binary.LittleEndian, &x32), x32)
	var b8 bool
	fmt.Println(binary.Read(&rd2, binary.LittleEndian, &b8), b8)
	var bad Bad
	fmt.Println(binary.Read(&rd2, binary.LittleEndian, &bad) != nil)

	ab, err := binary.Append([]byte{0xee}, binary.LittleEndian, [2]float64{1, -2})
	fmt.Println(ab, err)
	ab2, err := binary.Append([]byte{}, binary.BigEndian, Bad{})
	fmt.Println(len(ab2), err != nil)
	eb := make([]byte, 6)
	n, err := binary.Encode(eb[:], binary.BigEndian, uint32(0xdeadbeef))
	fmt.Println(n, err, eb)
	n, err = binary.Encode(eb[:], binary.BigEndian, uint64(1))
	fmt.Println(n, err)
	n, err = binary.Encode(eb[:], binary.BigEndian, 1)
	fmt.Println(n, err != nil)
	var u16 uint16
	n, err = binary.Decode(eb[:], binary.LittleEndian, &u16)
	fmt.Println(n, err, u16)
	var i64 int64
	n, err = binary.Decode(eb[:], binary.LittleEndian, &i64)
	fmt.Println(n, err, i64)
	ds := make([]int8, 4)
	n, err = binary.Decode(eb[:4], binary.LittleEndian, ds[:])
	fmt.Println(n, err, ds)

	nums := make([]uint32, 1<<18)
	for i := 0; i < len(nums); i++ {
		nums[i] = uint32(i) * 2654435761
	}
	sum := uint64(0)
	back := make([]uint32, len(nums))
	for k := 0; k < 4; k++ {
		var bw bufW
		binary.Write(&bw, binary.LittleEndian, nums[:])
		br := bytesReader{s: string(bw.b)}
		binary.Read(&br, binary.LittleEndian, back[:])
		for i := 0; i < len(back); i += 1009 {
			sum += uint64(back[i]) + uint64(bw.b[i])
		}
	}
	fmt.Println("big", sum)
	_ = bytes.MinRead
	// Output:
	// LittleEndian [2 1 0 0 0 0 0 0] 258
	// [4 3 2 1 0 0 0 0] 16909060
	// [8 7 6 5 4 3 2 1] 72623859790382856
	// LittleEndian [255 178 161] [196 195 194 193] [1 216 215 214 213 212 211 210 81]
	// BigEndian [1 2 0 0 0 0 0 0] 258
	// [1 2 3 4 0 0 0 0] 16909060
	// [1 2 3 4 5 6 7 8] 72623859790382856
	// BigEndian [255 161 178] [193 194 195 196] [1 81 210 211 212 213 214 215 216]
	// NativeEndian [2 1 0 0 0 0 0 0] 258
	// [4 3 2 1 0 0 0 0] 16909060
	// [8 7 6 5 4 3 2 1] 72623859790382856
	// NativeEndian [255 178 161] [196 195 194 193] [1 216 215 214 213 212 211 210 81]
	// 3 5 10
	// uvarint 0 [0] 0 1
	// uvarint 1 [1] 1 1
	// uvarint 127 [127] 127 1
	// uvarint 128 [128 1] 128 2
	// uvarint 255 [255 1] 255 2
	// uvarint 300 [172 2] 300 2
	// uvarint 16384 [128 128 1] 16384 3
	// uvarint 4294967296 [128 128 128 128 16] 4294967296 5
	// uvarint 18446744073709551615 [255 255 255 255 255 255 255 255 255 1] 18446744073709551615 10
	// varint 0 [0] 0 1
	// varint 1 [2] 1 1
	// varint -1 [1] -1 1
	// varint 63 [126] 63 1
	// varint -64 [127] -64 1
	// varint 64 [128 1] 64 2
	// varint -65 [129 1] -65 2
	// varint 9223372036854775807 [254 255 255 255 255 255 255 255 255 1] 9223372036854775807 10
	// varint -9223372036854775808 [255 255 255 255 255 255 255 255 255 1] -9223372036854775808 10
	// [9 232 7 207 15]
	// 0 0
	// 0 -10
	// 0 -11
	// 0 0
	// read uvarint 300 <nil>
	// read uvarint 1 <nil>
	// read uvarint 65535 <nil>
	// read uvarint 0 unexpected EOF
	// read uvarint 0 EOF
	// read varint -2 <nil>
	// read varint 2 <nil>
	// read varint -4611686018427387904 binary: varint overflows a 64-bit integer
	// read varint 0 EOF
	// sizes 32 32 2 1 8 4 -1 -1 -1
	// 12 4 32 -1
	// <nil>
	// 32 [202 254 186 190 255 254 1 2 3 0 0 63 192 0 0 191 208 0 0 0 0 0 0 1 255 255 255 255 255 255 255 179]
	// <nil>
	// true
	// [255 255 2 0 253 255]
	// <nil>
	// 3405691582 -2 [1 2 3] 1.5 -0.25 true -77
	// <nil> [-1 2 -3]
	// EOF 0
	// unexpected EOF 0
	// EOF false
	// true
	// [238 0 0 0 0 0 0 240 63 0 0 0 0 0 0 0 192] <nil>
	// 0 true
	// 4 <nil> [222 173 190 239 0 0]
	// 0 buffer too small
	// 0 true
	// 2 <nil> 44510
	// 0 buffer too small 0
	// 4 <nil> [-34 -83 -66 -17]
	// big 2236365671660
}
