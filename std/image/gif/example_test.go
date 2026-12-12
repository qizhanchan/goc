package gif_test

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"testing"
)

var _ = bytes.NewReader
var _ = hex.DecodeString
var _ = crc32.ChecksumIEEE
var _ = color.Black
var _ = draw.Src
var _ = image.Rect
var _ = gif.DisposalNone

type testFile struct {
	name string
	hex  string
}

var testGIFs = []testFile{
	{"a", "" +
		"47494638396109000700f300000f300be3282da12061c66761ecdc32c2b9576960a92154e3432cb49568875aa5aa5aeda0209bd828dec886ad8804f8" +
		"1b21f90400000000002c0000000009000700000425f04864521a431e53f1608ca2384e5110a0589e44d32c4b4910cfbb08781000488f0b3a4004003b"},
	{"inter", "" +
		"47494638396109000700f20000c13851cbc04f4446be95688740c1b986ad880b721000000021f90400000000002c000000000900070040031a28aa33" +
		"00249612aa8964d2badc03c6223443854d95197d8f9100003b"},
	{"anim", "" +
		"47494638396109000700f300000f300be3282da12061c66761cbc04f6960a9353cc79568875aeda037b1c386ad8804f81b0000000000000000000000" +
		"0021ff0b4e45545343415045322e30030102000021f90408070000002c0000000009000700000420d04853ce1963968a47fa4a488c5f228ec487200a" +
		"baac882007012015b24003110021f90409070000002c0000000009000700830000009e8572cc5849396fccaecd634b9ab75e4e5fd05d4848cd8babd2" +
		"653a1db05bec9e00000000000000000000000004201080308c395256936498858178425014c83209c480aa1381bce461280a7919110021f904080700" +
		"00002c000000000900070083cc1b41ab4866dddc3dbdb85c5459ba2336a23fa9be40cab82b8bd238f3918ea882000000000000000000000000000000" +
		"041fb01442830d085165c7c886a128de178e8aa01e2caa26479258402d49971d01003b"},
	{"trans", "" +
		"47494638396109000700f200000000008f887f58667ad05d485bbd9100000000000000000021f90401000000002c0000000009000700000317081a22" +
		"a3ab9105029bd55e1cc65e8c40705d2340dd2024003b"},
	{"g87", "" +
		"47494638376109000700f100004446be40c1b9af7f510000002c0000000009000700000210842f7996191f9a8352c0d82e906bcb02003b"},
	{"local", "" +
		"47494638396109000700f300000f300be3282da12061c66761ecdc32c2b9576960a92154e3432cb49568875aa5aa5aeda0209bd828dec886ad8804f8" +
		"1b21ff0b4e45545343415045322e30030100000021f90400000000002c0000000009000700000425f04864521a431e53f1608ca2384e5110a0589e44" +
		"d32c4b4910cfbb08781000488f0b3a40040021f90401000000002c0000000009000700820000008f887f58667ad05d485bbd91000000000000000000" +
		"0317081a22a3ab9105029bd55e1cc65e8c40705d2340dd2024003b"},
}

// summary prints an image's bounds, model and a checksum of its pixels.
func summary(m image.Image) {
	b := m.Bounds()
	s := uint32(0)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bb, a := m.At(x, y).RGBA()
			s = s*31 + r*3 + g*5 + bb*7 + a
		}
	}
	cr, cg, cb, ca := m.ColorModel().Convert(color.RGBA{0x10, 0x80, 0xf0, 0xff}).RGBA()
	fmt.Println(" ", b.String(), "model", cr, cg, cb, ca, "sum", s)
}

func showGIF(g *gif.GIF) {
	fmt.Println(" frames", len(g.Image), "loop", g.LoopCount, "bg", g.BackgroundIndex, "config", g.Config.Width, g.Config.Height, g.Config.ColorModel != nil)
	for i := range g.Image {
		m := g.Image[i]
		d := byte(0)
		if len(g.Disposal) > 0 {
			d = g.Disposal[i]
		}
		fmt.Println(" frame", i, "delay", g.Delay[i], "disposal", d, "palette", len(m.Palette), "stride", m.Stride, "pix", hex.EncodeToString(m.Pix))
		summary(m)
	}
}

func fill(m draw.Image) {
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			m.Set(x, y, color.RGBA{uint8(x * 23), uint8(y * 31), uint8(200 - x*5 - y*7), 255})
		}
	}
}

func pal(n int) color.Palette {
	p := color.Palette{}
	for i := 0; i < n; i++ {
		a := uint8(255)
		if i == 2 {
			a = 0
		}
		p = append(p, color.RGBA{uint8(i * 37 * int(a) / 255), uint8((255 - i*11) * int(a) / 255), uint8(i * 5 * int(a) / 255), a})
	}
	return p
}

func ExampleDecodeAll() {
	for _, f := range testGIFs {
		data, _ := hex.DecodeString(f.hex)
		cfg, err := gif.DecodeConfig(bytes.NewReader(data))
		fmt.Println(f.name, len(data), cfg.Width, cfg.Height, err)
		g, err := gif.DecodeAll(bytes.NewReader(data))
		fmt.Println(" decodeAll", err)
		if err == nil {
			showGIF(g)
		}
		m, err := gif.Decode(bytes.NewReader(data))
		fmt.Println(" decode", err)
		if m != nil {
			summary(m)
		}
		_, name, err := image.Decode(bytes.NewReader(data))
		fmt.Println(" image.Decode", name, err)
	}
	// Output:
	// a 120 9 7 <nil>
	//  decodeAll <nil>
	//  frames 1 loop -1 bg 0 config 9 7 true
	//  frame 0 delay 0 disposal 0 palette 16 stride 9 pix 0707070806090903030707070606090303030c0c0a0a0e0e0505040c0c0a0a0e050504040d0d0b0b0e0504040f0d0b0b020202010100080808020202010100
	//   (0,0)-(9,7) model 8224 39835 55512 65535 sum 3712452954
	//  decode <nil>
	//   (0,0)-(9,7) model 8224 39835 55512 65535 sum 3712452954
	//  image.Decode gif <nil>
	// inter 85 9 7 <nil>
	//  decodeAll <nil>
	//  frames 1 loop -1 bg 0 config 9 7 true
	//  frame 0 delay 0 disposal 0 palette 8 stride 9 pix 020202020203030000020202020303030101040404050505010101040404050501010101040404050501010106040404000000000006020202030000000006
	//   (0,0)-(9,7) model 17476 17990 48830 65535 sum 1638396729
	//  decode <nil>
	//   (0,0)-(9,7) model 17476 17990 48830 65535 sum 1638396729
	//  image.Decode gif <nil>
	// anim 335 9 7 <nil>
	//  decodeAll <nil>
	//  frames 3 loop 2 bg 0 config 9 7 true
	//  frame 0 delay 7 disposal 2 palette 16 stride 9 pix 0606060605070703030606060505070303030909090a0a0a0404040909090a0a04040404090908080a0404040b080808020202010100060605020202010100
	//   (0,0)-(9,7) model 14135 45489 50115 65535 sum 866212005
	//  frame 1 delay 7 disposal 2 palette 16 stride 9 pix 000001030606070000000003060609000001000105060800000102010505080b000102040305080b000001040805080b0000010207060a0a00000102060706
	//   (0,0)-(9,7) model 14649 28527 52428 65535 sum 375996314
	//  frame 2 delay 7 disposal 2 palette 16 stride 9 pix 050504040401010101080804040a01010303080806060a0a0303030806060a0a0a0202020707070a0a0a020209070909010100000005050505010101000005
	//   (0,0)-(9,7) model 11051 35723 53970 65535 sum 1908022047
	//  decode <nil>
	//   (0,0)-(9,7) model 14135 45489 50115 65535 sum 866212005
	//  image.Decode gif <nil>
	// trans 82 9 7 <nil>
	//  decodeAll <nil>
	//  frames 1 loop -1 bg 0 config 9 7 true
	//  frame 0 delay 0 disposal 0 palette 8 stride 9 pix 000000010202030000000001020204000001000101020400000101010102040400000103010204040000010102020404000001010302020200000001030302
	//   (0,0)-(9,7) model 23387 48573 37265 65535 sum 3175799965
	//  decode <nil>
	//   (0,0)-(9,7) model 23387 48573 37265 65535 sum 3175799965
	//  image.Decode gif <nil>
	// g87 55 9 7 <nil>
	//  decodeAll <nil>
	//  frames 1 loop -1 bg 0 config 9 7 true
	//  frame 0 delay 0 disposal 0 palette 4 stride 9 pix 000000000000020202000000000002020202010101010202020202010101010202020202010101010202020201010101000202020200000000000202020202
	//   (0,0)-(9,7) model 17476 17990 48830 65535 sum 59628033
	//  decode <nil>
	//   (0,0)-(9,7) model 17476 17990 48830 65535 sum 59628033
	//  image.Decode gif <nil>
	// local 207 9 7 <nil>
	//  decodeAll <nil>
	//  frames 2 loop 0 bg 0 config 9 7 true
	//  frame 0 delay 0 disposal 0 palette 16 stride 9 pix 0707070806090903030707070606090303030c0c0a0a0e0e0505040c0c0a0a0e050504040d0d0b0b0e0504040f0d0b0b020202010100080808020202010100
	//   (0,0)-(9,7) model 8224 39835 55512 65535 sum 3712452954
	//  frame 1 delay 0 disposal 0 palette 8 stride 9 pix 000000010202030000000001020204000001000101020400000101010102040400000103010204040000010102020404000001010302020200000001030302
	//   (0,0)-(9,7) model 23387 48573 37265 65535 sum 3175799965
	//  decode <nil>
	//   (0,0)-(9,7) model 8224 39835 55512 65535 sum 3712452954
	//  image.Decode gif <nil>
}

type gray4 struct{}

func (gray4) Quantize(p color.Palette, m image.Image) color.Palette {
	for i := 0; i < 4; i++ {
		p = append(p, color.Gray{uint8(i * 85)})
	}
	return p
}

func encode(name string, m image.Image, o *gif.Options) {
	var buf bytes.Buffer
	err := gif.Encode(&buf, m, o)
	fmt.Println(name, buf.Len(), crc32.ChecksumIEEE(buf.Bytes()), err)
	if err != nil {
		return
	}
	g, err := gif.DecodeAll(bytes.NewReader(buf.Bytes()))
	if err == nil {
		showGIF(g)
	} else {
		fmt.Println(" decode error", err)
	}
}

func ExampleEncode() {
	p := image.NewPaletted(image.Rect(0, 0, 7, 5), pal(5))
	for i := range p.Pix {
		p.Pix[i] = uint8(i % 5)
	}
	encode("paletted", p, nil)
	off := image.NewPaletted(image.Rect(3, 2, 8, 6), pal(3))
	for i := range off.Pix {
		off.Pix[i] = uint8(i % 3)
	}
	encode("offset", off, nil)
	rgba := image.NewRGBA(image.Rect(0, 0, 6, 4))
	fill(rgba)
	encode("rgba", rgba, nil)
	o16 := gif.Options{NumColors: 16}
	encode("rgba 16", rgba, &o16)
	fmt.Println(o16.NumColors)
	osrc := gif.Options{NumColors: 300, Drawer: draw.Src}
	encode("rgba src", rgba, &osrc)
	oq := gif.Options{NumColors: 4, Quantizer: gray4{}}
	encode("rgba quantized", rgba, &oq)
	o3 := gif.Options{NumColors: 3}
	encode("paletted 3", p, &o3)
	encode("huge", image.Rect(0, 0, 70000, 1), nil)
	// Output:
	// paletted 70 1538593431 <nil>
	//  frames 1 loop -1 bg 0 config 7 5 true
	//  frame 0 delay 0 disposal 0 palette 8 stride 7 pix 0001020304000102030400010203040001020304000102030400010203040001020304
	//   (0,0)-(7,5) model 28527 57054 3855 65535 sum 2591031360
	// offset 53 2478121176 <nil>
	//  frames 1 loop -1 bg 0 config 5 4 true
	//  frame 0 delay 0 disposal 0 palette 4 stride 5 pix 0001020001020001020001020001020001020001
	//   (0,0)-(5,4) model 9509 62708 1285 65535 sum 3319686203
	// rgba 825 3115776579 <nil>
	//  frames 1 loop -1 bg 0 config 6 4 true
	//  frame 0 delay 0 disposal 0 palette 256 stride 6 pix 033542637474350742457484071746564684282856566767
	//   (0,0)-(6,4) model 0 37779 56797 65535 sum 226297135
	// rgba 16 87 2555987173 <nil>
	//  frames 1 loop -1 bg 0 config 6 4 true
	//  frame 0 delay 0 disposal 0 palette 16 stride 6 pix 030303030203030702070207070607060706070607060606
	//   (0,0)-(6,4) model 0 34952 52428 65535 sum 415745988
	// 16
	// rgba src 822 3487938867 <nil>
	//  frames 1 loop -1 bg 0 config 6 4 true
	//  frame 0 delay 0 disposal 0 palette 256 stride 6 pix 033542427474353542636374070746566784392856676767
	//   (0,0)-(6,4) model 0 37779 56797 65535 sum 1291819598
	// rgba quantized 44 3978488255 <nil>
	//  frames 1 loop -1 bg 0 config 6 4 true
	//  frame 0 delay 0 disposal 0 palette 4 stride 6 pix 010101010101010101010101010101010101010101010102
	//   (0,0)-(6,4) model 43690 43690 43690 65535 sum 4110112507
	// paletted 3 46 4078928416 <nil>
	//  frames 1 loop -1 bg 0 config 7 5 true
	//  frame 0 delay 0 disposal 0 palette 4 stride 7 pix 0000000000000000000000000000000000000100000000010000000000000000000001
	//   (0,0)-(7,5) model 0 0 34952 65535 sum 3890815611
	// huge 0 0 gif: image is too large to encode
}

func ExampleEncodeAll() {
	g := &gif.GIF{LoopCount: 5, BackgroundIndex: 1}
	for i := 0; i < 3; i++ {
		m := image.NewPaletted(image.Rect(i, i, 6, 5), pal(4+i*2))
		for j := range m.Pix {
			m.Pix[j] = uint8((j + i) % (4 + i*2))
		}
		g.Image = append(g.Image, m)
		g.Delay = append(g.Delay, 10*i)
		g.Disposal = append(g.Disposal, byte(i))
	}
	g.Config = image.Config{ColorModel: pal(4), Width: 6, Height: 5}
	var buf bytes.Buffer
	err := gif.EncodeAll(&buf, g)
	fmt.Println(buf.Len(), crc32.ChecksumIEEE(buf.Bytes()), err)
	fmt.Println(hex.EncodeToString(buf.Bytes()))
	g2, err := gif.DecodeAll(bytes.NewReader(buf.Bytes()))
	fmt.Println(err)
	if err == nil {
		showGIF(g2)
	}
	fmt.Println(gif.DisposalNone, gif.DisposalBackground, gif.DisposalPrevious)

	var b2 bytes.Buffer
	fmt.Println(gif.EncodeAll(&b2, &gif.GIF{}))
	g.Delay = g.Delay[:2]
	fmt.Println(gif.EncodeAll(&b2, g))
	g.Delay = append(g.Delay, 0)
	g.Disposal = g.Disposal[:1]
	fmt.Println(gif.EncodeAll(&b2, g))
	g.Disposal = nil
	g.Config.ColorModel = color.RGBAModel
	fmt.Println(gif.EncodeAll(&b2, g))
	g.Config = image.Config{Width: 3, Height: 3}
	fmt.Println(gif.EncodeAll(&b2, g))
	g3 := &gif.GIF{Delay: []int{0}}
	g3.Image = append(g3.Image, image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{}))
	fmt.Println(gif.EncodeAll(&b2, g3))
	_, err = gif.Decode(bytes.NewReader([]byte("GIF89a\x01\x00\x01\x00\x00\x00\x00\x3b")))
	fmt.Println(err)
	_, err = gif.Decode(bytes.NewReader([]byte("GIF88a")))
	fmt.Println(err)
	_, err = gif.Decode(bytes.NewReader([]byte("GIF89a\x01\x00\x01\x00\x00\x00\x00\x99")))
	fmt.Println(err)
	_, err = gif.Decode(bytes.NewReader([]byte("GIF89a\x01\x00\x01\x00\x00\x00\x00\x2c\x00\x00\x00\x00\x01\x00\x01\x00\x00")))
	fmt.Println(err)
	// Output:
	// 180 1190276864 <nil>
	// 4749463839610600050081010000ff0025f4050000006fde0f21ff0b4e45545343415045322e30030105000021f90401000002002c00000000060005000002084434869ad7eb98290021f904050a0002002c01000100050004008200ff0025f4050000006fde0f94d314b9c8190000000000000309183254a0ccc1f644020021f90409140002002c02000200040003008200ff0025f4050000006fde0f94d314b9c819debd1e03b22303072843650741b104003b
	// <nil>
	//  frames 3 loop 5 bg 1 config 6 5 true
	//  frame 0 delay 0 disposal 0 palette 4 stride 6 pix 000102030001020300010203000102030001020300010203000102030001
	//   (0,0)-(6,5) model 28527 57054 3855 65535 sum 2643045989
	//  frame 1 delay 10 disposal 1 palette 8 stride 5 pix 0102030405000102030405000102030405000102
	//   (1,1)-(6,5) model 28527 57054 3855 65535 sum 859055016
	//  frame 2 delay 20 disposal 2 palette 8 stride 4 pix 020304050607000102030405
	//   (2,2)-(6,5) model 771 45746 8995 65535 sum 3258229122
	// 1 2 3
	// gif: must provide at least one image
	// gif: mismatched image and delay lengths
	// gif: mismatched image and disposal lengths
	// gif: GIF color model must be a color.Palette
	// gif: image block is out of bounds
	// gif: cannot encode image block with empty palette
	// gif: missing image data
	// gif: reading header: unexpected EOF
	// gif: unknown block type: 0x99
	// gif: no color table
}

var sink int

func BenchmarkEncode(b *testing.B) {
	m := image.NewRGBA(image.Rect(0, 0, 64, 48))
	fill(m)
	for i := 0; i < b.N; i++ {
		var buf bytes.Buffer
		gif.Encode(&buf, m, nil)
		sink += buf.Len()
	}
}
