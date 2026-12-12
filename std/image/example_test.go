package image_test

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
)

var _ = bytes.NewReader
var _ = errors.New
var _ = io.ReadFull

// rgba prints a color's RGBA values.
func rgba(name string, c color.Color) {
	r, g, b, a := c.RGBA()
	fmt.Println(name, r, g, b, a)
}

// show prints every pixel of m through the Image interface.
func show(name string, m image.Image) {
	b := m.Bounds()
	fmt.Println(name, b.String())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		line := ""
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bb, a := m.At(x, y).RGBA()
			line += fmt.Sprint(" ", r>>8, ",", g>>8, ",", bb>>8, ",", a>>8)
		}
		fmt.Println(line)
	}
	rgba(" model", m.ColorModel().Convert(color.RGBA{0x40, 0x80, 0xc0, 0xe0}))
}

// show64 prints RGBA64At of every pixel.
func show64(m image.RGBA64Image) {
	b := m.Bounds()
	line := ""
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := m.RGBA64At(x, y)
			line += fmt.Sprint(" ", c.R, ",", c.G, ",", c.B, ",", c.A)
		}
	}
	fmt.Println("RGBA64At", line)
}

func showIndex(m image.PalettedImage) {
	b := m.Bounds()
	line := ""
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			line += fmt.Sprint(" ", m.ColorIndexAt(x, y))
		}
	}
	fmt.Println("ColorIndexAt", line)
}

func ExamplePoint() {
	p := image.Pt(3, -4)
	q := image.Point{X: 1, Y: 2}
	fmt.Println(p.String(), q.String(), p.X, p.Y, image.ZP.String())
	fmt.Println(p.Add(q).String(), p.Sub(q).String(), p.Mul(3).String(), p.Div(2).String())
	r := image.Rect(0, 0, 5, 5)
	fmt.Println(p.In(r), q.In(r), p.Mod(r).String(), image.Pt(-7, 12).Mod(image.Rect(1, 1, 4, 6)).String())
	fmt.Println(p.Eq(image.Pt(3, -4)), p.Eq(q))
	// Output:
	// (3,-4) (1,2) 3 -4 (0,0)
	// (4,-2) (2,-6) (9,-12) (1,-2)
	// false true (3,1) (2,2)
	// true false
}

func ExampleRectangle() {
	r := image.Rect(5, 6, 1, 2)
	s := image.Rectangle{Min: image.Pt(3, 3), Max: image.Pt(8, 9)}
	fmt.Println(r.String(), r.Min.String(), r.Max.String(), r.Dx(), r.Dy(), r.Size().String())
	fmt.Println(r.Add(image.Pt(1, 1)).String(), r.Sub(image.Pt(1, 1)).String())
	fmt.Println(r.Inset(1).String(), r.Inset(3).String(), s.Inset(2).String())
	fmt.Println(r.Intersect(s).String(), r.Union(s).String(), r.Intersect(image.Rect(9, 9, 10, 10)).String())
	fmt.Println(r.Empty(), image.ZR.Empty(), image.ZR.String(), r.Eq(r), image.Rect(1, 1, 1, 5).Eq(image.Rect(2, 2, 2, 2)))
	fmt.Println(r.Overlaps(s), r.Overlaps(image.Rect(5, 0, 9, 9)), r.In(image.Rect(0, 0, 9, 9)), s.In(r))
	fmt.Println(image.Rectangle{image.Pt(4, 4), image.Pt(1, 2)}.Canon().String())
	fmt.Println(image.Rectangle{image.Pt(4, 4), image.Pt(1, 2)}.Union(r).String())
	show("Rectangle", image.Rect(0, 0, 2, 1))
	show64(image.Rect(0, 0, 2, 1))
	rgba("At", r.At(2, 3))
	rgba("At", r.At(0, 0))
	fmt.Println(r.Bounds().String())
	// Output:
	// (1,2)-(5,6) (1,2) (5,6) 4 4 (4,4)
	// (2,3)-(6,7) (0,1)-(4,5)
	// (2,3)-(4,5) (3,4)-(3,4) (5,5)-(6,7)
	// (3,3)-(5,6) (1,2)-(8,9) (0,0)-(0,0)
	// false true (0,0)-(0,0) true true
	// true false true false
	// (1,2)-(4,4)
	// (1,2)-(5,6)
	// Rectangle (0,0)-(2,1)
	//  255,255,255,255 255,255,255,255
	//  model 57568 57568 57568 57568
	// RGBA64At  65535,65535,65535,65535 65535,65535,65535,65535
	// At 65535 65535 65535 65535
	// At 0 0 0 0
	// (1,2)-(5,6)
}

func ExampleRGBA() {
	m := image.NewRGBA(image.Rect(0, 0, 3, 2))
	m.Set(0, 0, color.RGBA{1, 2, 3, 4})
	m.Set(1, 0, color.NRGBA{0xff, 0x80, 0x40, 0x80})
	m.SetRGBA(2, 0, color.RGBA{9, 8, 7, 255})
	m.SetRGBA64(0, 1, color.RGBA64{0x1234, 0x5678, 0x9abc, 0xffff})
	m.Set(5, 5, color.White)
	fmt.Println(m.Pix, m.Stride, m.Rect.String(), m.PixOffset(2, 1))
	c := m.RGBAAt(1, 0)
	fmt.Println(c.R, c.G, c.B, c.A, m.Opaque())
	show("RGBA", m)
	show64(m)
	sub := m.SubImage(image.Rect(1, 0, 3, 2))
	show("sub", sub)
	fmt.Println(m.Bounds().String(), m.SubImage(image.Rect(7, 7, 9, 9)).Bounds().String())
	o := image.NewRGBA(image.Rect(0, 0, 1, 1))
	o.SetRGBA(0, 0, color.RGBA{0, 0, 0, 255})
	fmt.Println(o.Opaque())
	// Output:
	// [1 2 3 4 128 64 32 128 9 8 7 255 18 86 154 255 0 0 0 0 0 0 0 0] 12 (0,0)-(3,2) 20
	// 128 64 32 128 false
	// RGBA (0,0)-(3,2)
	//  1,2,3,4 128,64,32,128 9,8,7,255
	//  18,86,154,255 0,0,0,0 0,0,0,0
	//  model 16448 32896 49344 57568
	// RGBA64At  257,514,771,1028 32896,16448,8224,32896 2313,2056,1799,65535 4626,22102,39578,65535 0,0,0,0 0,0,0,0
	// sub (1,0)-(3,2)
	//  128,64,32,128 9,8,7,255
	//  0,0,0,0 0,0,0,0
	//  model 16448 32896 49344 57568
	// (0,0)-(3,2) (0,0)-(0,0)
	// true
}

func ExampleRGBA64() {
	m := image.NewRGBA64(image.Rect(1, 1, 3, 2))
	m.Set(1, 1, color.RGBA{1, 2, 3, 4})
	m.SetRGBA64(2, 1, color.RGBA64{0x1234, 0x5678, 0x9abc, 0xdef0})
	fmt.Println(m.Pix, m.Stride, m.Rect.String(), m.PixOffset(2, 1), m.Opaque())
	c := m.RGBA64At(2, 1)
	fmt.Println(c.R, c.G, c.B, c.A)
	show("RGBA64", m)
	show("sub", m.SubImage(image.Rect(2, 0, 5, 5)))
	// Output:
	// [1 1 2 2 3 3 4 4 18 52 86 120 154 188 222 240] 16 (1,1)-(3,2) 8 false
	// 4660 22136 39612 57072
	// RGBA64 (1,1)-(3,2)
	//  1,2,3,4 18,86,154,222
	//  model 16448 32896 49344 57568
	// sub (2,1)-(3,2)
	//  18,86,154,222
	//  model 16448 32896 49344 57568
}

func ExampleNRGBA() {
	m := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	m.Set(0, 0, color.RGBA{0x40, 0x20, 0x10, 0x80})
	m.Set(1, 0, color.NRGBA{0xff, 0x80, 0x40, 0x80})
	m.SetNRGBA(2, 0, color.NRGBA{1, 2, 3, 255})
	fmt.Println(m.Pix, m.Stride, m.Rect.String(), m.PixOffset(1, 0), m.Opaque())
	m.SetRGBA64(2, 0, color.RGBA64{0x1000, 0x2000, 0x3000, 0x8000})
	c := m.NRGBAAt(2, 0)
	fmt.Println(c.R, c.G, c.B, c.A)
	show("NRGBA", m)
	show64(m)
	show("sub", m.SubImage(image.Rect(1, 0, 2, 1)))
	// Output:
	// [127 63 31 128 255 128 64 128 1 2 3 255] 12 (0,0)-(3,1) 4 false
	// 31 63 95 128
	// NRGBA (0,0)-(3,1)
	//  63,31,15,128 128,64,32,128 15,31,47,128
	//  model 16480 32960 49440 57568
	// RGBA64At  16383,8127,3999,32896 32896,16512,8256,32896 3999,8127,12255,32896
	// sub (1,0)-(2,1)
	//  128,64,32,128
	//  model 16480 32960 49440 57568
}

func ExampleNRGBA64() {
	m := image.NewNRGBA64(image.Rect(0, 0, 2, 1))
	m.Set(0, 0, color.RGBA{0x40, 0x20, 0x10, 0x80})
	m.SetNRGBA64(1, 0, color.NRGBA64{0xffff, 0x8000, 0x4000, 0xffff})
	fmt.Println(m.Pix, m.Stride, m.Rect.String(), m.PixOffset(1, 0), m.Opaque())
	m.SetRGBA64(0, 0, color.RGBA64{0x1000, 0x2000, 0x3000, 0x8000})
	c := m.NRGBA64At(0, 0)
	fmt.Println(c.R, c.G, c.B, c.A)
	show("NRGBA64", m)
	show64(m)
	show("sub", m.SubImage(image.Rect(1, 0, 2, 1)))
	// Output:
	// [127 255 63 255 31 255 128 128 255 255 128 0 64 0 255 255] 16 (0,0)-(2,1) 8 false
	// 8191 16383 24575 32768
	// NRGBA64 (0,0)-(2,1)
	//  15,31,47,128 255,128,64,255
	//  model 16447 32895 49343 57568
	// RGBA64At  4095,8191,12287,32768 65535,32768,16384,65535
	// sub (1,0)-(2,1)
	//  255,128,64,255
	//  model 16447 32895 49343 57568
}

func ExampleAlpha() {
	m := image.NewAlpha(image.Rect(0, 0, 3, 1))
	m.Set(0, 0, color.RGBA{1, 2, 3, 0x80})
	m.SetAlpha(1, 0, color.Alpha{0xff})
	m.SetRGBA64(2, 0, color.RGBA64{0, 0, 0, 0x1234})
	fmt.Println(m.Pix, m.Stride, m.PixOffset(2, 0), m.Opaque(), m.AlphaAt(0, 0).A)
	show("Alpha", m)
	show64(m)
	show("sub", m.SubImage(image.Rect(1, 0, 2, 1)))
	fmt.Println(m.Rect.String())

	n := image.NewAlpha16(image.Rect(0, 0, 2, 1))
	n.Set(0, 0, color.RGBA{1, 2, 3, 0x80})
	n.SetAlpha16(1, 0, color.Alpha16{0xffff})
	fmt.Println(n.Pix, n.Stride, n.PixOffset(1, 0), n.Opaque(), n.Alpha16At(0, 0).A, n.Rect.String())
	n.SetRGBA64(0, 0, color.RGBA64{0, 0, 0, 0xffff})
	fmt.Println(n.Opaque())
	show("Alpha16", n)
	show64(n)
	show("sub", n.SubImage(image.Rect(1, 0, 2, 1)))
	// Output:
	// [128 255 18] 3 2 false 128
	// Alpha (0,0)-(3,1)
	//  128,128,128,128 255,255,255,255 18,18,18,18
	//  model 57568 57568 57568 57568
	// RGBA64At  32896,32896,32896,32896 65535,65535,65535,65535 4626,4626,4626,4626
	// sub (1,0)-(2,1)
	//  255,255,255,255
	//  model 57568 57568 57568 57568
	// (0,0)-(3,1)
	// [128 128 255 255] 4 2 false 32896 (0,0)-(2,1)
	// true
	// Alpha16 (0,0)-(2,1)
	//  255,255,255,255 255,255,255,255
	//  model 57568 57568 57568 57568
	// RGBA64At  65535,65535,65535,65535 65535,65535,65535,65535
	// sub (1,0)-(2,1)
	//  255,255,255,255
	//  model 57568 57568 57568 57568
}

func ExampleGray() {
	m := image.NewGray(image.Rect(0, 0, 3, 1))
	m.Set(0, 0, color.RGBA{0x10, 0x80, 0xf0, 0xff})
	m.SetGray(1, 0, color.Gray{0x42})
	m.SetRGBA64(2, 0, color.RGBA64{0x1234, 0x5678, 0x9abc, 0xffff})
	fmt.Println(m.Pix, m.Stride, m.Rect.String(), m.PixOffset(2, 0), m.Opaque(), m.GrayAt(0, 0).Y)
	show("Gray", m)
	show64(m)
	show("sub", m.SubImage(image.Rect(1, 0, 2, 1)))

	n := image.NewGray16(image.Rect(0, 0, 2, 1))
	n.Set(0, 0, color.RGBA{0x10, 0x80, 0xf0, 0xff})
	n.SetGray16(1, 0, color.Gray16{0x4243})
	fmt.Println(n.Pix, n.Stride, n.Rect.String(), n.PixOffset(1, 0), n.Opaque(), n.Gray16At(0, 0).Y)
	n.SetRGBA64(1, 0, color.RGBA64{0x1234, 0x5678, 0x9abc, 0xffff})
	show("Gray16", n)
	show64(n)
	show("sub", n.SubImage(image.Rect(1, 0, 2, 1)))
	// Output:
	// [107 66 73] 3 (0,0)-(3,1) 2 true 107
	// Gray (0,0)-(3,1)
	//  107,107,107,255 66,66,66,255 73,73,73,255
	//  model 29812 29812 29812 65535
	// RGBA64At  27499,27499,27499,65535 16962,16962,16962,65535 18761,18761,18761,65535
	// sub (1,0)-(2,1)
	//  66,66,66,255
	//  model 29812 29812 29812 65535
	// [107 179 66 67] 4 (0,0)-(2,1) 2 true 27571
	// Gray16 (0,0)-(2,1)
	//  107,107,107,255 73,73,73,255
	//  model 29853 29853 29853 65535
	// RGBA64At  27571,27571,27571,65535 18903,18903,18903,65535
	// sub (1,0)-(2,1)
	//  73,73,73,255
	//  model 29853 29853 29853 65535
}

func ExampleCMYK() {
	m := image.NewCMYK(image.Rect(0, 0, 3, 1))
	m.Set(0, 0, color.RGBA{0x10, 0x80, 0xf0, 0xff})
	m.Set(1, 0, color.CMYK{1, 2, 3, 4})
	m.SetCMYK(2, 0, color.CMYK{0x80, 0x40, 0x20, 0x10})
	fmt.Println(m.Pix, m.Stride, m.Rect.String(), m.PixOffset(2, 0), m.Opaque())
	m.SetRGBA64(0, 0, color.RGBA64{0x1234, 0x5678, 0x9abc, 0xffff})
	c := m.CMYKAt(0, 0)
	fmt.Println(c.C, c.M, c.Y, c.K)
	show("CMYK", m)
	show64(m)
	show("sub", m.SubImage(image.Rect(1, 0, 2, 1)))
	// Output:
	// [238 119 0 15 1 2 3 4 128 64 32 16] 12 (0,0)-(3,1) 8 true
	// 225 112 0 101
	// CMYK (0,0)-(3,1)
	//  18,86,154,255 250,250,249,255 119,179,209,255
	//  model 16448 32896 49344 65535
	// RGBA64At  4656,22194,39578,65535 64254,64001,63748,65535 30591,46007,53715,65535
	// sub (1,0)-(2,1)
	//  250,250,249,255
	//  model 16448 32896 49344 65535
}

func ExamplePaletted() {
	m := image.NewPaletted(image.Rect(0, 0, 3, 2), color.Palette{color.Black, color.White,
		color.RGBA{0xff, 0, 0, 0xff}, color.NRGBA{0, 0xff, 0, 0x80}})
	m.Set(0, 0, color.RGBA{0xf0, 0x10, 0x10, 0xff})
	m.Set(1, 0, color.Gray{0xc0})
	m.SetColorIndex(2, 0, 3)
	m.SetRGBA64(0, 1, color.RGBA64{0, 0x7fff, 0, 0x7fff})
	m.SetColorIndex(9, 9, 1)
	fmt.Println(m.Pix, m.Stride, m.Rect.String(), m.PixOffset(2, 1), len(m.Palette), m.Opaque())
	fmt.Println(m.ColorIndexAt(0, 0), m.ColorIndexAt(2, 0), m.ColorIndexAt(7, 7))
	show("Paletted", m)
	show64(m)
	showIndex(m)
	rgba("outside", m.At(-1, 0))
	sub := m.SubImage(image.Rect(0, 1, 3, 2))
	show("sub", sub)
	fmt.Println(sub.(image.PalettedImage).ColorIndexAt(0, 1), m.SubImage(image.Rect(5, 5, 6, 6)).Bounds().Empty())
	m.SetColorIndex(2, 0, 1)
	m.SetColorIndex(0, 1, 1)
	fmt.Println(m.Opaque())
	// Output:
	// [2 1 3 3 0 0] 3 (0,0)-(3,2) 5 4 false
	// 2 3 0
	// Paletted (0,0)-(3,2)
	//  255,0,0,255 255,255,255,255 0,128,0,128
	//  0,128,0,128 0,0,0,255 0,0,0,255
	//  model 0 32896 0 32896
	// RGBA64At  65535,0,0,65535 65535,65535,65535,65535 0,32896,0,32896 0,32896,0,32896 0,0,0,65535 0,0,0,65535
	// ColorIndexAt  2 1 3 3 0 0
	// outside 0 0 0 65535
	// sub (0,1)-(3,2)
	//  0,128,0,128 0,0,0,255 0,0,0,255
	//  model 0 32896 0 32896
	// 3 true
	// true
}

func ExampleYCbCr() {
	for _, ratio := range []image.YCbCrSubsampleRatio{image.YCbCrSubsampleRatio444, image.YCbCrSubsampleRatio422,
		image.YCbCrSubsampleRatio420, image.YCbCrSubsampleRatio440, image.YCbCrSubsampleRatio411,
		image.YCbCrSubsampleRatio410, image.YCbCrSubsampleRatio(9)} {
		m := image.NewYCbCr(image.Rect(1, 1, 6, 4), ratio)
		for i := range m.Y {
			m.Y[i] = uint8(40 + i*9)
		}
		for i := range m.Cb {
			m.Cb[i] = uint8(100 + i*7)
			m.Cr[i] = uint8(200 - i*5)
		}
		fmt.Println(ratio.String(), len(m.Y), len(m.Cb), len(m.Cr), m.YStride, m.CStride, m.SubsampleRatio.String(),
			m.Rect.String(), m.YOffset(4, 3), m.COffset(4, 3), m.Opaque())
		c := m.YCbCrAt(5, 3)
		fmt.Println(c.Y, c.Cb, c.Cr)
		show64(m)
		if ratio == image.YCbCrSubsampleRatio420 {
			show("YCbCr", m)
			sub := m.SubImage(image.Rect(2, 2, 4, 4))
			show("sub", sub)
			fmt.Println(m.SubImage(image.Rect(0, 0, 1, 1)).Bounds().String())
		}
	}
	// Output:
	// YCbCrSubsampleRatio444 15 15 15 5 5 YCbCrSubsampleRatio444 (1,1)-(6,4) 13 13 true
	// 166 198 130
	// RGBA64At  36121,0,0,65535 36640,2194,3066,65535 37158,4804,8555,65535 37677,7415,14043,65535 38195,10025,19532,65535 38714,12636,25020,65535 39232,15246,30509,65535 39751,17856,35997,65535 40269,20467,41486,65535 40788,23077,46974,65535 41306,25688,52463,65535 41825,28298,57951,65535 42343,30909,63440,65535 42861,33519,65535,65535 43380,36129,65535,65535
	// YCbCrSubsampleRatio422 15 9 9 5 3 YCbCrSubsampleRatio422 (1,1)-(6,4) 13 8 true
	// 166 156 160
	// RGBA64At  36121,0,0,65535 36640,2194,3066,65535 38953,4507,5379,65535 39471,7117,10868,65535 41784,9430,13181,65535 42303,12041,18669,65535 42821,14651,24158,65535 45134,16964,26471,65535 45653,19575,31959,65535 47966,21888,34272,65535 48484,24498,39761,65535 49003,27109,45249,65535 51316,29422,47562,65535 51834,32032,53051,65535 54147,34345,55364,65535
	// YCbCrSubsampleRatio420 15 6 6 5 3 YCbCrSubsampleRatio420 (1,1)-(6,4) 13 5 true
	// 166 135 175
	// RGBA64At  36121,0,0,65535 36640,2194,3066,65535 38953,4507,5379,65535 39471,7117,10868,65535 41784,9430,13181,65535 42303,12041,18669,65535 42821,14651,24158,65535 45134,16964,26471,65535 45653,19575,31959,65535 47966,21888,34272,65535 53868,23606,30235,65535 54386,26216,35723,65535 56699,28529,38036,65535 57218,31140,43525,65535 59531,33453,45838,65535
	// YCbCr (1,1)-(6,4)
	//  141,0,0,255 143,8,11,255 152,17,21,255 154,27,42,255 163,36,51,255
	//  165,47,72,255 167,57,94,255 176,66,103,255 178,76,124,255 187,85,133,255
	//  210,92,118,255 212,102,139,255 221,111,148,255 223,121,170,255 232,130,179,255
	//  model 16532 32788 49318 65535
	// sub (2,2)-(4,4)
	//  167,57,94,255 176,66,103,255
	//  212,102,139,255 221,111,148,255
	//  model 16532 32788 49318 65535
	// (0,0)-(0,0)
	// YCbCrSubsampleRatio440 15 10 10 5 5 YCbCrSubsampleRatio440 (1,1)-(6,4) 13 8 true
	// 166 163 155
	// RGBA64At  36121,0,0,65535 36640,2194,3066,65535 37158,4804,8555,65535 37677,7415,14043,65535 38195,10025,19532,65535 38714,12636,25020,65535 39232,15246,30509,65535 39751,17856,35997,65535 40269,20467,41486,65535 40788,23077,46974,65535 50279,24201,36585,65535 50797,26811,42074,65535 51316,29422,47562,65535 51834,32032,53051,65535 52353,34642,58539,65535
	// YCbCrSubsampleRatio411 15 6 6 5 2 YCbCrSubsampleRatio411 (1,1)-(6,4) 13 5 true
	// 166 135 175
	// RGBA64At  36121,0,0,65535 38434,1896,0,65535 40747,4210,2204,65535 41266,6820,7692,65535 43579,9133,10006,65535 44097,11743,15494,65535 46410,14056,17807,65535 48723,16369,20120,65535 49242,18980,25609,65535 51555,21293,27922,65535 52073,23903,33410,65535 54386,26216,35723,65535 56699,28529,38036,65535 57218,31140,43525,65535 59531,33453,45838,65535
	// YCbCrSubsampleRatio410 15 4 4 5 2 YCbCrSubsampleRatio410 (1,1)-(6,4) 13 3 true
	// 166 121 185
	// RGBA64At  36121,0,0,65535 38434,1896,0,65535 40747,4210,2204,65535 41266,6820,7692,65535 43579,9133,10006,65535 44097,11743,15494,65535 46410,14056,17807,65535 48723,16369,20120,65535 49242,18980,25609,65535 51555,21293,27922,65535 55662,23309,27059,65535 57975,25622,29372,65535 60289,27935,31685,65535 60807,30545,37174,65535 63120,32858,39487,65535
	// YCbCrSubsampleRatioUnknown 15 15 15 5 5 YCbCrSubsampleRatioUnknown (1,1)-(6,4) 13 13 true
	// 166 198 130
	// RGBA64At  36121,0,0,65535 36640,2194,3066,65535 37158,4804,8555,65535 37677,7415,14043,65535 38195,10025,19532,65535 38714,12636,25020,65535 39232,15246,30509,65535 39751,17856,35997,65535 40269,20467,41486,65535 40788,23077,46974,65535 41306,25688,52463,65535 41825,28298,57951,65535 42343,30909,63440,65535 42861,33519,65535,65535 43380,36129,65535,65535
}

func ExampleNYCbCrA() {
	m := image.NewNYCbCrA(image.Rect(0, 0, 4, 2), image.YCbCrSubsampleRatio422)
	for i := range m.Y {
		m.Y[i] = uint8(40 + i*20)
		m.A[i] = uint8(255 - i*30)
	}
	for i := range m.Cb {
		m.Cb[i] = uint8(100 + i*7)
		m.Cr[i] = uint8(200 - i*5)
	}
	fmt.Println(len(m.Y), len(m.Cb), len(m.A), m.AStride, m.YCbCr.YStride, m.CStride, m.Bounds().String())
	fmt.Println(m.YOffset(3, 1), m.COffset(3, 1), m.AOffset(3, 1), m.Opaque())
	c := m.NYCbCrAAt(3, 1)
	fmt.Println(c.Y, c.Cb, c.Cr, c.A)
	d := m.YCbCrAt(3, 1)
	fmt.Println(d.Y, d.Cb, d.Cr)
	show("NYCbCrA", m)
	show64(m)
	show("sub", m.SubImage(image.Rect(1, 0, 3, 2)))
	for i := range m.A {
		m.A[i] = 255
	}
	fmt.Println(m.Opaque())
	// Output:
	// 8 4 8 4 4 2 (0,0)-(4,2)
	// 7 3 7 false
	// 180 121 185 45
	// 180 121 185
	// NYCbCrA (0,0)-(4,2)
	//  141,0,0,255 142,16,9,225 133,30,32,195 125,38,40,165
	//  109,42,50,135 93,41,47,105 70,35,43,75 45,25,29,45
	//  model 16558 32752 49325 57568
	// RGBA64At  36121,0,0,65535 36406,4168,2398,57825 34111,7770,8437,50115 32189,9900,10465,42405 28107,10979,12964,34695 23977,10656,12200,26985 18111,9210,11160,19275 11565,6433,7603,11565
	// sub (1,0)-(3,2)
	//  142,16,9,225 133,30,32,195
	//  93,41,47,105 70,35,43,75
	//  model 16558 32752 49325 57568
	// true
}

func ExampleUniform() {
	u := image.NewUniform(color.NRGBA{0xff, 0x80, 0x40, 0x80})
	rgba("C", u.C)
	rgba("Uniform", u)
	rgba("At", u.At(5, -7))
	rgba("Convert", u.Convert(color.White))
	rgba("Model", u.ColorModel().Convert(color.Black))
	c := u.RGBA64At(1, 2)
	fmt.Println(c.R, c.G, c.B, c.A, u.Opaque(), u.Bounds().String())
	for _, v := range []*image.Uniform{image.Black, image.White, image.Transparent, image.Opaque} {
		r, g, b, a := v.RGBA()
		fmt.Println(r, g, b, a, v.Opaque())
	}
	// Output:
	// C 32896 16512 8256 32896
	// Uniform 32896 16512 8256 32896
	// At 32896 16512 8256 32896
	// Convert 32896 16512 8256 32896
	// Model 32896 16512 8256 32896
	// 32896 16512 8256 32896 false (-1000000000,-1000000000)-(1000000000,1000000000)
	// 0 0 0 65535 true
	// 65535 65535 65535 65535 true
	// 0 0 0 0 false
	// 65535 65535 65535 65535 true
}

// The "tiny" format: "TINY", width, height, then width*height gray bytes.
func decodeTinyConfig(r io.Reader) (image.Config, error) {
	var h [6]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return image.Config{}, err
	}
	return image.Config{ColorModel: color.GrayModel, Width: int(h[4]), Height: int(h[5])}, nil
}

func decodeTiny(r io.Reader) (image.Image, error) {
	var h [6]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return nil, err
	}
	m := image.NewGray(image.Rect(0, 0, int(h[4]), int(h[5])))
	if _, err := io.ReadFull(r, m.Pix); err != nil {
		return nil, errors.New("tiny: short pixel data")
	}
	return m, nil
}

func ExampleDecode() {
	image.RegisterFormat("tiny", "TI?Y", decodeTiny, decodeTinyConfig)
	data := []byte("TINY\x03\x02\x00\x40\x80\xc0\xe0\xff")
	cfg, name, err := image.DecodeConfig(bytes.NewReader(data))
	fmt.Println(cfg.Width, cfg.Height, name, err)
	rgba("model", cfg.ColorModel.Convert(color.RGBA{0x10, 0x80, 0xf0, 0xff}))
	m, name, err := image.Decode(bytes.NewReader(data))
	fmt.Println(name, err)
	show("decoded", m)
	_, name, err = image.Decode(bytes.NewReader([]byte("TINY\x03\x02\x00")))
	fmt.Println(name, err)
	_, name, err = image.Decode(bytes.NewReader([]byte("GIF89a")))
	fmt.Println(name, err, err == image.ErrFormat)
	_, name, err = image.DecodeConfig(bytes.NewReader([]byte("xx")))
	fmt.Println(name, err)
	// Output:
	// 3 2 tiny <nil>
	// model 27499 27499 27499 65535
	// tiny <nil>
	// decoded (0,0)-(3,2)
	//  0,0,0,255 64,64,64,255 128,128,128,255
	//  192,192,192,255 224,224,224,255 255,255,255,255
	//  model 29812 29812 29812 65535
	// tiny tiny: short pixel data
	//  image: unknown format true
	//  image: unknown format
}

func ExampleImage_types() {
	var rgba *image.RGBA = image.NewRGBA(image.Rect(0, 0, 2, 1))
	var rgba64 *image.RGBA64 = image.NewRGBA64(image.Rect(0, 0, 2, 1))
	var nrgba *image.NRGBA = image.NewNRGBA(image.Rect(0, 0, 2, 1))
	var nrgba64 *image.NRGBA64 = image.NewNRGBA64(image.Rect(0, 0, 2, 1))
	var alpha *image.Alpha = image.NewAlpha(image.Rect(0, 0, 2, 1))
	var alpha16 *image.Alpha16 = image.NewAlpha16(image.Rect(0, 0, 2, 1))
	var gray *image.Gray = image.NewGray(image.Rect(0, 0, 2, 1))
	var gray16 *image.Gray16 = image.NewGray16(image.Rect(0, 0, 2, 1))
	var cmyk *image.CMYK = image.NewCMYK(image.Rect(0, 0, 2, 1))
	var ycc *image.YCbCr = image.NewYCbCr(image.Rect(0, 0, 2, 1), image.YCbCrSubsampleRatio420)
	var nycc *image.NYCbCrA = image.NewNYCbCrA(image.Rect(0, 0, 2, 1), image.YCbCrSubsampleRatio420)
	var pal *image.Paletted = image.NewPaletted(image.Rect(0, 0, 2, 1), color.Palette{color.White})
	fmt.Println(len(rgba.Pix), len(rgba64.Pix), len(nrgba.Pix), len(nrgba64.Pix), len(alpha.Pix), len(alpha16.Pix), len(gray.Pix), len(gray16.Pix), len(cmyk.Pix), len(ycc.Y), len(nycc.A), len(pal.Pix))
	fmt.Println(rgba.Opaque(), rgba64.Opaque(), nrgba.Opaque(), nrgba64.Opaque(), alpha.Opaque(), alpha16.Opaque(), gray.Opaque(), gray16.Opaque(), cmyk.Opaque(), ycc.Opaque(), nycc.Opaque(), pal.Opaque())
	// Output:
	// 8 16 8 16 2 4 2 4 8 2 2 2
	// false false false false false false true true true true false true
}
