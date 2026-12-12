package png_test

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"
)

var _ = bytes.NewReader
var _ = hex.DecodeString
var _ = crc32.ChecksumIEEE
var _ = color.Black
var _ = draw.Src
var _ = image.Rect

type testFile struct {
	name string
	hex  string
}

var testPNGs = []testFile{
	{"g1", "" +
		"89504e470d0a1a0a0000000d4948445200000009000000070100000000f2e05acd0000001a49444154789c6310656071d0660a6560dacac0f01a4c8a" +
		"31000020ad034bf21fedca0000000049454e44ae426082"},
	{"g2", "" +
		"89504e470d0a1a0a0000000d4948445200000009000000070200000000b540201d000000224944415408d763080d6d6008cd6a60085bd5c0b00a8457" +
		"3730ac0c6560080d750000890e097b068bfe1c0000000049454e44ae426082"},
	{"g4", "" +
		"89504e470d0a1a0a0000000d49484452000000090000000704000000003a00d5bd000000354944415408d7012a00d5ff004455667780005667788990" +
		"00677899aab0008899aabbc0009aabbccd9000abb34455100033445667307175112694cd91820000000049454e44ae426082"},
	{"g4i", "" +
		"89504e470d0a1a0a0000000d49484452000000090000000704000000014d07e52b0000003c4944415408d7013100ceff00480060009b90005700ac00" +
		"679ab00034563000456700789a00abcd003467005667788990008899aabbc000abb34455106f5e10aeb8783be30000000049454e44ae426082"},
	{"g8", "" +
		"89504e470d0a1a0a0000000d4948445200000009000000070800000000fff038bc0000002449444154789c6374e084021671384b0c8b9838270798b1" +
		"17245b0c62ed6134844aee0500898a0575152623980000000049454e44ae426082"},
	{"g8t", "" +
		"89504e470d0a1a0a0000000d4948445200000009000000070800000000fff038bc0000000274524e5300643c4c68790000002449444154789c6374e0" +
		"84021671384b0c8b9838270798b117245b0c62ed6134844aee0500898a0575152623980000000049454e44ae426082"},
	{"g16", "" +
		"89504e470d0a1a0a0000000d4948445200000009000000071000000000af60e4ff000000304944415408d7637470e044032ce2e218426262c4a81217" +
		"e7e4e4e04008ecdd0bd5585c0c13dab387d1d01055dbdebd00029f0ad35eda4b3f0000000049454e44ae426082"},
	{"ga8", "" +
		"89504e470d0a1a0a0000000d49484452000000090000000708040000007092afeb0000003949444154789c637460e0d440852ce2729cc85083538e45" +
		"0c4d80530e5d154c880349cd5e98c662a800a7dc1e39960630430c2ac029272e0700150a0cf4d1b019c90000000049454e44ae426082"},
	{"ga16", "" +
		"89504e470d0a1a0a0000000d4948445200000009000000071004000000200273a8000000504944415418d3858db10dc02010c48844c12df0dfb9fe31" +
		"d88905180c764b19811252b83959beabd694a48813d91da42f2224c8666741829fd22695f25e9973bb6b6d1524180372efcf60b60a12b8c30df23f19" +
		"ce28aede9d0000000049454e44ae426082"},
	{"rgb8n", "" +
		"89504e470d0a1a0a0000000d494844520000000900000007080200000055f9f0370000001d49444154789c6364b0f92fcbfa122b626157fdcace8a1d" +
		"0da01c862200b72740c3487747a10000000049454e44ae426082"},
	{"rgb8i", "" +
		"89504e470d0a1a0a0000000d494844520000000900000007080200000122fec0a10000005e4944415408d76364b0f9ff42c383a124603183cc85cb13" +
		"9e94b3fc9066b672bb38d19c974566ca1519912b8c7c6d2fadb82ec1118bcc942b325c08c428ebf80221c9e7f58a8f0b8a707318d913bfc8b2bec48a" +
		"58f8bc5ef1b16247f8e4008f36463607816b2d0000000049454e44ae426082"},
	{"rgb8t", "" +
		"89504e470d0a1a0a0000000d494844520000000900000007080200000055f9f0370000000674524e53000200020002f9ece1b30000001d4944415478" +
		"9c6364b0f92fcbfa122b626157fdcace8a1d0da01c862200b72740c3487747a10000000049454e44ae426082"},
	{"rgb16", "" +
		"89504e470d0a1a0a0000000d494844520000000900000007100200000005692c740000002a4944415418d3636460b0b1f9ff5f569695f5e54be24916" +
		"767655d5af5fd9d959594921479c36c2060100007e816cec01e5030000000049454e44ae426082"},
	{"rgba8", "" +
		"89504e470d0a1a0a0000000d4948445200000009000000070806000000da9b67600000003649444154789c6364b0f9cf20cbfa52031f666157fd2ac7" +
		"ce8a136b80687c8ac00a082982635c8ae0a6e05284a20053912aa602903800cd2b48893ef034dd0000000049454e44ae426082"},
	{"rgba8i", "" +
		"89504e470d0a1a0a0000000d4948445200000009000000070806000001ad9c57f6000000804944415418d36364b0f9cff042c3c381a12460f1020699" +
		"0b972b263c299760f921bd83d9caed62c04473de132c3253ae54c8885ca960e46b7b6963c5752900194364b9ae04c8705d3921c3056133ca3abed040" +
		"51c5e7f5ca868f0b8e31046c900502f8b85ed930b2277e9193657da9810f4374b1bed2c082e1e2b814a1880100d38056c8ad21cac90000000049454e" +
		"44ae426082"},
	{"rgba16", "" +
		"89504e470d0a1a0a0000000d49484452000000090000000710060000008a0bbb23000000494944415418d3636460b0b1f9ff9f8141569695f5e54b0d" +
		"0d726916767655d5af5fe5e4d8d9595949a73534607c320d421840a1419834890661ba844483701b408441aaaac41800a3011a5090f8ee230bce0000" +
		"000049454e44ae426082"},
	{"p1", "" +
		"89504e470d0a1a0a0000000d4948445200000009000000070103000000e055f52300000006504c544580c1837a4181baf555dd000000164944415478" +
		"9c63fcdfc8f087010e18e513991e300000325003e1a52c29580000000049454e44ae426082"},
	{"p2", "" +
		"89504e470d0a1a0a0000000d4948445200000009000000070203000000a7f58ff30000000c504c5445bec05939c2b2b7425c3940a9918b467c000000" +
		"0274524e53ff00e5b7304a0000002149444154789c63fcff7a1ac3ff170c0ca10c0c4c0c60ecc0c2b84a8c69050303007bd20671610dba1700000000" +
		"49454e44ae426082"},
	{"p4", "" +
		"89504e470d0a1a0a0000000d494844520000000900000007040300000028b57a5300000030504c5445dddc3d96dc74dc9b488ea88238f39140cab83f" +
		"a9be2b8bd2b2706ec34954cc1b4192206c5459ba14589d54189d0d33a88641c3c00000003549444154789c012a00d5ff01ffcdfcc10702780070f990" +
		"02009afba00004fffdfede0004dffce0004004fffaa9f02601feedcef126cbbe16a42fde6cc70000000049454e44ae426082"},
	{"p8", "" +
		"89504e470d0a1a0a0000000d4948445200000009000000070803000000ed45975200000078504c5445d9f13efdd326d2cc499fe76c73df8ea6c46be8" +
		"ac3dbca45fe1874894af7c829a8d4ffda656daa514f77253c8ab1cd0d34da9b415abde3a8ec70e86e9cf7259cb5f5e8a788de73b28ae5a7591558cd3" +
		"1f3ab40e55902c6d97096c506ebb7450a34949c61664e912420556229b7a04832a1abd0f3ff40b1d10dbbed1dd0000000474524e530080ff075fe615" +
		"cb0000004849444154789c05c1090240200004c02552a2928824e5fcff0fcde07d533ad665b2c839c679b68c613446b7bca11483d692d7655940c9ae" +
		"2204e8a184b8f7cdfb0fcf7585e09d3b7fa7e504bc2db17a7d0000000049454e44ae426082"},
	{"p8i", "" +
		"89504e470d0a1a0a0000000d49484452000000090000000708030000019a42a7c400000075504c5445ffffff0f3ff44949c67450a391558cae5a75cb" +
		"5f5ecf72591664e9506ebb8a788de187480e86e93a8ec74da9b4829a8d94af7cbca45fe8ac3d15abde53c8aba6c46bd2cc49fdd3261cd0d356daa573" +
		"df8e14f7724ffda67a048397096cb40e55d31f3a0b1d102a1abd56229b902c6de73b28124205b30c8d5e0000000174524e530040e6d8660000004949" +
		"44415408d705c1090240200000c175474aee2b84f2ff279a212a4858d8893356a855d3763caf0f1f519ce6286d3a860d78bd0b08519655554849aff5" +
		"60c6699a59ac3dcecbb9fb078beb046b234fda400000000049454e44ae426082"},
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
	cr, cg, cb, ca := m.ColorModel().Convert(color.RGBA{0x10, 0x80, 0xf0, 0xc0}).RGBA()
	r0, g0, b0, a0 := m.At(b.Min.X, b.Min.Y).RGBA()
	r1, g1, b1, a1 := m.At(b.Max.X-1, b.Max.Y-1).RGBA()
	fmt.Println(" ", b.String(), "model", cr, cg, cb, ca, "first", r0, g0, b0, a0, "last", r1, g1, b1, a1, "sum", s)
}

// fill paints a pattern with some translucent pixels.
func fill(m draw.Image, alpha bool) {
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			a := uint8(255)
			if alpha {
				a = uint8(255 - (x*y*13)%200)
			}
			m.Set(x, y, color.NRGBA{uint8(x * 23), uint8(y * 31), uint8(200 - x*5 - y*7), a})
		}
	}
}

func pal(n int) color.Palette {
	p := color.Palette{}
	for i := 0; i < n; i++ {
		a := uint8(255)
		if i == 1 {
			a = 0x80
		}
		p = append(p, color.NRGBA{uint8(i * 37), uint8(255 - i*11), uint8(i * 5), a})
	}
	return p
}

func encode(name string, m image.Image) {
	var buf bytes.Buffer
	err := png.Encode(&buf, m)
	fmt.Println(name, buf.Len(), crc32.ChecksumIEEE(buf.Bytes()), err)
	if err != nil {
		return
	}
	d, err := png.Decode(bytes.NewReader(buf.Bytes()))
	if d != nil {
		summary(d)
	} else {
		fmt.Println("  decode error", err)
	}
}

func ExampleDecode() {
	for _, f := range testPNGs {
		data, _ := hex.DecodeString(f.hex)
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		fmt.Println(f.name, len(data), cfg.Width, cfg.Height, err)
		if err == nil {
			r, g, b, a := cfg.ColorModel.Convert(color.RGBA{0x10, 0x80, 0xf0, 0xc0}).RGBA()
			fmt.Println("  config model", r, g, b, a)
		}
		m, err := png.Decode(bytes.NewReader(data))
		fmt.Println("  decode", err)
		if m != nil {
			summary(m)
		}
		_, name, err := image.Decode(bytes.NewReader(data))
		fmt.Println("  image.Decode", name, err)
	}
	// Output:
	// g1 83 9 7 <nil>
	//   config model 27499 27499 27499 65535
	//   decode <nil>
	//   (0,0)-(9,7) model 27499 27499 27499 65535 first 0 0 0 65535 last 0 0 0 65535 sum 3148054836
	//   image.Decode png <nil>
	// g2 91 9 7 <nil>
	//   config model 27499 27499 27499 65535
	//   decode <nil>
	//   (0,0)-(9,7) model 27499 27499 27499 65535 first 21845 21845 21845 65535 last 21845 21845 21845 65535 sum 2111028858
	//   image.Decode png <nil>
	// g4 110 9 7 <nil>
	//   config model 27499 27499 27499 65535
	//   decode <nil>
	//   (0,0)-(9,7) model 27499 27499 27499 65535 first 17476 17476 17476 65535 last 13107 13107 13107 65535 sum 3942452321
	//   image.Decode png <nil>
	// g4i 117 9 7 <nil>
	//   config model 27499 27499 27499 65535
	//   decode <nil>
	//   (0,0)-(9,7) model 27499 27499 27499 65535 first 17476 17476 17476 65535 last 13107 13107 13107 65535 sum 3942452321
	//   image.Decode png <nil>
	// g8 93 9 7 <nil>
	//   config model 27499 27499 27499 65535
	//   decode <nil>
	//   (0,0)-(9,7) model 27499 27499 27499 65535 first 16448 16448 16448 65535 last 11565 11565 11565 65535 sum 397641962
	//   image.Decode png <nil>
	// g8t 107 9 7 <nil>
	//   config model 27499 27499 27499 65535
	//   decode <nil>
	//   (0,0)-(9,7) model 4063 32896 12190 49344 first 16448 16448 16448 65535 last 11565 11565 11565 65535 sum 917618383
	//   image.Decode png <nil>
	// g16 105 9 7 <nil>
	//   config model 27571 27571 27571 65535
	//   decode <nil>
	//   (0,0)-(9,7) model 27571 27571 27571 65535 first 16448 16448 16448 65535 last 11565 11565 11565 65535 sum 397641962
	//   image.Decode png <nil>
	// ga8 114 9 7 <nil>
	//   config model 4063 32896 12190 49344
	//   decode <nil>
	//   (0,0)-(9,7) model 4063 32896 12190 49344 first 0 0 0 0 last 11066 11066 11066 62708 sum 278819434
	//   image.Decode png <nil>
	// ga16 137 9 7 <nil>
	//   config model 4111 32896 12334 49344
	//   decode <nil>
	//   (0,0)-(9,7) model 4111 32896 12334 49344 first 0 0 0 0 last 11066 11066 11066 62708 sum 278819434
	//   image.Decode png <nil>
	// rgb8n 86 9 7 <nil>
	//   config model 4112 32896 61680 49344
	//   decode <nil>
	//   (0,0)-(9,7) model 4112 32896 61680 49344 first 0 15420 65535 65535 last 4626 16962 1285 65535 sum 485401667
	//   image.Decode png <nil>
	// rgb8i 151 9 7 <nil>
	//   config model 4112 32896 61680 49344
	//   decode <nil>
	//   (0,0)-(9,7) model 4112 32896 61680 49344 first 0 15420 65535 65535 last 4626 16962 1285 65535 sum 485401667
	//   image.Decode png <nil>
	// rgb8t 104 9 7 <nil>
	//   config model 4112 32896 61680 49344
	//   decode <nil>
	//   (0,0)-(9,7) model 4063 32896 12190 49344 first 0 15420 65535 65535 last 4626 16962 1285 65535 sum 485401667
	//   image.Decode png <nil>
	// rgb16 99 9 7 <nil>
	//   config model 4112 32896 61680 49344
	//   decode <nil>
	//   (0,0)-(9,7) model 4112 32896 61680 49344 first 0 15420 65535 65535 last 4626 16962 1285 65535 sum 485401667
	//   image.Decode png <nil>
	// rgba8 111 9 7 <nil>
	//   config model 4063 32896 12190 49344
	//   decode <nil>
	//   (0,0)-(9,7) model 4063 32896 12190 49344 first 0 0 0 0 last 4426 16230 1229 62708 sum 1090882299
	//   image.Decode png <nil>
	// rgba8i 185 9 7 <nil>
	//   config model 4063 32896 12190 49344
	//   decode <nil>
	//   (0,0)-(9,7) model 4063 32896 12190 49344 first 0 0 0 0 last 4426 16230 1229 62708 sum 1090882299
	//   image.Decode png <nil>
	// rgba16 130 9 7 <nil>
	//   config model 4111 32896 12334 49344
	//   decode <nil>
	//   (0,0)-(9,7) model 4111 32896 12334 49344 first 0 0 0 0 last 4426 16230 1229 62708 sum 1090882299
	//   image.Decode png <nil>
	// p1 97 9 7 <nil>
	//   config model 31354 16705 33153 65535
	//   decode <nil>
	//   (0,0)-(9,7) model 31354 16705 33153 65535 first 31354 16705 33153 65535 last 31354 16705 33153 65535 sum 496488633
	//   image.Decode png <nil>
	// p2 128 9 7 <nil>
	//   config model 14649 16448 43433 65535
	//   decode <nil>
	//   (0,0)-(9,7) model 14649 16448 43433 65535 first 14649 16448 43433 65535 last 14649 16448 43433 65535 sum 378465961
	//   image.Decode png <nil>
	// p4 170 9 7 <nil>
	//   config model 11051 35723 53970 65535
	//   decode <nil>
	//   (0,0)-(9,7) model 11051 35723 53970 65535 first 3341 13107 43176 65535 last 5140 22616 40349 65535 sum 1684514377
	//   image.Decode png <nil>
	// p8 277 9 7 <nil>
	//   config model 3598 34438 59881 65535
	//   decode <nil>
	//   (0,0)-(9,7) model 3598 34438 59881 65535 first 3855 16191 62708 65535 last 4626 16962 1285 65535 sum 3861278790
	//   image.Decode png <nil>
	// p8i 272 9 7 <nil>
	//   config model 3598 34438 59881 65535
	//   decode <nil>
	//   (0,0)-(9,7) model 3598 34438 59881 65535 first 3855 16191 62708 65535 last 4626 16962 1285 65535 sum 4264819367
	//   image.Decode png <nil>
}

func ExampleEncode() {
	rgba := image.NewRGBA(image.Rect(0, 0, 11, 7))
	fill(rgba, false)
	encode("rgba opaque", rgba)
	fill(rgba, true)
	encode("rgba alpha", rgba)
	nrgba := image.NewNRGBA(image.Rect(2, 3, 12, 9))
	fill(nrgba, true)
	encode("nrgba", nrgba)
	fill(nrgba, false)
	encode("nrgba opaque", nrgba)
	gray := image.NewGray(image.Rect(0, 0, 13, 5))
	fill(gray, false)
	encode("gray", gray)
	g16 := image.NewGray16(image.Rect(0, 0, 6, 5))
	fill(g16, false)
	encode("gray16", g16)
	for _, n := range []int{2, 3, 4, 9, 16, 17, 40} {
		p := image.NewPaletted(image.Rect(0, 0, 9, 4), pal(n))
		for i := range p.Pix {
			p.Pix[i] = uint8(i % n)
		}
		encode(fmt.Sprint("paletted ", n), p)
	}
	r64 := image.NewRGBA64(image.Rect(0, 0, 5, 4))
	fill(r64, false)
	encode("rgba64 opaque", r64)
	fill(r64, true)
	encode("rgba64 alpha", r64)
	n64 := image.NewNRGBA64(image.Rect(0, 0, 5, 4))
	fill(n64, true)
	encode("nrgba64", n64)
	y := image.NewYCbCr(image.Rect(0, 0, 6, 4), image.YCbCrSubsampleRatio420)
	for i := range y.Y {
		y.Y[i] = uint8(i * 9)
	}
	encode("ycbcr", y)
	a := image.NewAlpha(image.Rect(0, 0, 4, 3))
	for i := range a.Pix {
		a.Pix[i] = uint8(i * 20)
	}
	encode("alpha", a)
	c := image.NewCMYK(image.Rect(0, 0, 4, 3))
	fill(c, false)
	encode("cmyk", c)
	encode("uniform", image.Rect(0, 0, 3, 2))
	encode("empty", image.NewRGBA(image.Rect(0, 0, 0, 3)))
	// Output:
	// rgba opaque 87 3428473543 <nil>
	//   (0,0)-(11,7) model 4112 32896 61680 49344 first 0 0 51400 65535 last 59110 47802 27756 65535 sum 3317960863
	// rgba alpha 254 1761586190 <nil>
	//   (0,0)-(11,7) model 4063 32896 12190 49344 first 0 0 51400 65535 last 17234 13908 7936 19275 sum 2819629553
	// nrgba 185 1996385407 <nil>
	//   (0,0)-(10,6) model 4063 32896 12190 49344 first 8205 16590 30147 45489 last 28303 27743 9956 28527 sum 2944188021
	// nrgba opaque 86 1314913240 <nil>
	//   (0,0)-(10,6) model 4112 32896 61680 49344 first 11822 23901 43433 65535 last 65021 63736 22873 65535 sum 3538695164
	// gray 140 3209102993 <nil>
	//   (0,0)-(13,5) model 27499 27499 27499 65535 first 5654 5654 5654 65535 last 23387 23387 23387 65535 sum 251919469
	// gray16 135 2139493578 <nil>
	//   (0,0)-(6,5) model 27571 27571 27571 65535 first 5860 5860 5860 65535 last 31850 31850 31850 65535 sum 2317163735
	// paletted 2 114 4175401141 <nil>
	//   (0,0)-(9,4) model 4773 31476 645 32896 first 0 65535 0 65535 last 4773 31476 645 32896 sum 808723192
	// paletted 3 121 3369744887 <nil>
	//   (0,0)-(9,4) model 4773 31476 645 32896 first 0 65535 0 65535 last 19018 59881 2570 65535 sum 2866982144
	// paletted 4 124 1074982226 <nil>
	//   (0,0)-(9,4) model 4773 31476 645 32896 first 0 65535 0 65535 last 28527 57054 3855 65535 sum 1578065967
	// paletted 9 147 1549301872 <nil>
	//   (0,0)-(9,4) model 10280 42919 10280 65535 first 0 65535 0 65535 last 10280 42919 10280 65535 sum 3908571968
	// paletted 16 168 3355317097 <nil>
	//   (0,0)-(9,4) model 11051 23130 19275 65535 first 0 65535 0 65535 last 28527 57054 3855 65535 sum 1593430697
	// paletted 17 187 1224179660 <nil>
	//   (0,0)-(9,4) model 11051 23130 19275 65535 first 0 65535 0 65535 last 4773 31476 645 32896 sum 3917090876
	// paletted 40 256 45553200 <nil>
	//   (0,0)-(9,4) model 3855 32382 44975 65535 first 0 65535 0 65535 last 3855 32382 44975 65535 sum 3985557287
	// rgba64 opaque 115 2357660958 <nil>
	//   (0,0)-(5,4) model 4112 32896 61680 49344 first 0 0 51400 65535 last 23644 23901 40863 65535 sum 935516564
	// rgba64 alpha 139 1970991754 <nil>
	//   (0,0)-(5,4) model 4111 32896 12334 49344 first 0 0 51400 65535 last 9178 9278 15863 25443 sum 641802416
	// nrgba64 139 1970991754 <nil>
	//   (0,0)-(5,4) model 4111 32896 12334 49344 first 0 0 51400 65535 last 9178 9278 15863 25443 sum 641802416
	// ycbcr 115 1070731475 <nil>
	//   (0,0)-(6,4) model 4112 32896 61680 49344 first 0 34678 0 65535 last 7259 65535 0 65535 sum 3805774929
	// alpha 121 28479865 <nil>
	//   (0,0)-(4,3) model 4063 32896 12190 49344 first 0 0 0 0 last 56540 56540 56540 56540 sum 1918011264
	// cmyk 145 3238187245 <nil>
	//   (0,0)-(4,3) model 4112 32896 61680 49344 first 0 0 51400 65535 last 17751 16027 43947 65535 sum 3297481788
	// uniform 108 3491745298 <nil>
	//   (0,0)-(3,2) model 4112 32896 61680 49344 first 65535 65535 65535 65535 last 65535 65535 65535 65535 sum 1774811648
	// empty 0 0 png: invalid format: invalid image size: 0x3
}

type countingPool struct {
	gets, puts int
}

func (p *countingPool) Get() *png.EncoderBuffer {
	p.gets++
	fmt.Println("pool get", p.gets)
	return nil
}

func (p *countingPool) Put(b *png.EncoderBuffer) {
	p.puts++
	fmt.Println("pool put", p.puts)
}

func poolCycle(p png.EncoderBufferPool) {
	b := p.Get()
	fmt.Println("got nil", b == nil)
	p.Put(new(png.EncoderBuffer))
}

func ExampleEncoder() {
	m := image.NewNRGBA(image.Rect(0, 0, 17, 9))
	fill(m, true)
	for _, level := range []png.CompressionLevel{png.DefaultCompression, png.NoCompression, png.BestSpeed, png.BestCompression, 5} {
		enc := png.Encoder{CompressionLevel: level}
		var buf bytes.Buffer
		err := enc.Encode(&buf, m)
		fmt.Println(level, buf.Len(), crc32.ChecksumIEEE(buf.Bytes()), err)
	}
	var bp png.EncoderBufferPool = &countingPool{}
	poolCycle(bp)
	enc := png.Encoder{BufferPool: &countingPool{}}
	fmt.Println(enc.BufferPool != nil)
	for i := 0; i < 2; i++ {
		var buf bytes.Buffer
		err := enc.Encode(&buf, m)
		fmt.Println(buf.Len(), crc32.ChecksumIEEE(buf.Bytes()), err)
	}
	// Output:
	// 0 227 2604939082 <nil>
	// -1 691 2723905171 <nil>
	// -2 239 450592074 <nil>
	// -3 226 4102357035 <nil>
	// 5 227 2604939082 <nil>
	// pool get 1
	// got nil true
	// pool put 1
	// true
	// pool get 1
	// pool put 1
	// 227 2604939082 <nil>
	// pool get 2
	// pool put 2
	// 227 2604939082 <nil>
}

func ExampleFormatError() {
	fmt.Println(png.FormatError("bad thing").Error())
	fmt.Println(png.UnsupportedError("odd thing").Error())
	data, _ := hex.DecodeString(testPNGs[4].hex)
	for _, n := range []int{0, 1, 8, 20, 33, 50, len(data) - 13, len(data) - 1} {
		_, err := png.Decode(bytes.NewReader(data[:n]))
		_, err2 := png.DecodeConfig(bytes.NewReader(data[:n]))
		fmt.Println(n, err, "|", err2)
	}
	bad := append([]byte{}, data...)
	bad[40] ^= 0xff
	_, err := png.Decode(bytes.NewReader(bad))
	fmt.Println(err)
	bad = append([]byte{}, data...)
	bad[29] = 7
	_, err = png.Decode(bytes.NewReader(bad))
	fmt.Println(err)
	_, err = png.Decode(bytes.NewReader([]byte("\x89PNG\r\n\x1a\x0a\x00\x00\x00\x00IEND\xaeB`\x82")))
	fmt.Println(err)
	_, err = png.Decode(bytes.NewReader([]byte("GIF89a....")))
	fmt.Println(err)
	// Output:
	// png: invalid format: bad thing
	// png: unsupported feature: odd thing
	// 0 unexpected EOF | unexpected EOF
	// 1 unexpected EOF | unexpected EOF
	// 8 unexpected EOF | unexpected EOF
	// 20 unexpected EOF | unexpected EOF
	// 33 unexpected EOF | <nil>
	// 50 png: invalid format: not enough pixel data | <nil>
	// 80 unexpected EOF | <nil>
	// 92 unexpected EOF | <nil>
	// png: invalid format: invalid checksum
	// png: invalid format: invalid checksum
	// png: invalid format: chunk out of order
	// png: invalid format: not a PNG file
}

var sink int

func BenchmarkEncode(b *testing.B) {
	m := image.NewNRGBA(image.Rect(0, 0, 128, 96))
	fill(m, true)
	for i := 0; i < b.N; i++ {
		var buf bytes.Buffer
		png.Encode(&buf, m)
		sink += buf.Len()
	}
}

func BenchmarkDecode(b *testing.B) {
	m := image.NewNRGBA(image.Rect(0, 0, 128, 96))
	fill(m, true)
	var buf bytes.Buffer
	png.Encode(&buf, m)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d, _ := png.Decode(bytes.NewReader(buf.Bytes()))
		sink += d.Bounds().Dx()
	}
}
