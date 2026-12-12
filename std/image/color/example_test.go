package color_test

import (
	"fmt"
	"image/color"
	"testing"
)

func show(name string, c color.Color) {
	r, g, b, a := c.RGBA()
	fmt.Println(name, r, g, b, a)
}

func Example() {
	show("RGBA", color.RGBA{R: 0x12, G: 0x34, B: 0x56, A: 0x78})
	show("RGBA64", color.RGBA64{R: 0x1234, G: 0x2345, B: 0x3456, A: 0x4567})
	show("NRGBA", color.NRGBA{R: 0xff, G: 0x80, B: 0x01, A: 0x80})
	show("NRGBA64", color.NRGBA64{R: 0xffff, G: 0x8000, B: 0x0100, A: 0x8000})
	show("Alpha", color.Alpha{A: 0x9a})
	show("Alpha16", color.Alpha16{A: 0x9abc})
	show("Gray", color.Gray{Y: 0x42})
	show("Gray16", color.Gray16{Y: 0x4243})
	show("YCbCr", color.YCbCr{Y: 0x80, Cb: 0x40, Cr: 0xc0})
	show("YCbCr2", color.YCbCr{Y: 0xff, Cb: 0x00, Cr: 0xff})
	show("NYCbCrA", color.NYCbCrA{color.YCbCr{0x80, 0x40, 0xc0}, 0x80})
	show("CMYK", color.CMYK{C: 0x10, M: 0x20, Y: 0x30, K: 0x40})
	show("Black", color.Black)
	show("White", color.White)
	show("Transparent", color.Transparent)
	show("Opaque", color.Opaque)
	n := color.NYCbCrA{color.YCbCr{1, 2, 3}, 4}
	rgba := color.RGBA{1, 2, 3, 4}
	rgba64 := color.RGBA64{1, 2, 3, 4}
	nrgba := color.NRGBA{1, 2, 3, 4}
	nrgba64 := color.NRGBA64{1, 2, 3, 4}
	cmyk := color.CMYK{1, 2, 3, 4}
	fmt.Println(n.YCbCr.Y, n.YCbCr.Cb, n.YCbCr.Cr, n.A, color.Alpha{5}.A, color.Alpha16{6}.A,
		color.Gray{7}.Y, color.Gray16{8}.Y, cmyk.C, cmyk.M, cmyk.Y, cmyk.K)
	fmt.Println(rgba.R, rgba.G, rgba.B, rgba.A, rgba64.R, rgba64.G, rgba64.B, rgba64.A)
	fmt.Println(nrgba.R, nrgba.G, nrgba.B, nrgba.A, nrgba64.R, nrgba64.G, nrgba64.B, nrgba64.A)
	// Output:
	// RGBA 4626 13364 22102 30840
	// RGBA64 4660 9029 13398 17767
	// NRGBA 32896 16512 129 32896
	// NRGBA64 32768 16384 128 32768
	// Alpha 39578 39578 39578 39578
	// Alpha16 39612 39612 39612 39612
	// Gray 16962 16962 16962 65535
	// Gray16 16963 16963 16963 65535
	// YCbCr 55866 26834 3864 65535
	// YCbCr2 65535 53594 7470 65535
	// NYCbCrA 28042 13469 1939 32896
	// CMYK 46007 42927 39847 65535
	// Black 0 0 0 65535
	// White 65535 65535 65535 65535
	// Transparent 0 0 0 0
	// Opaque 65535 65535 65535 65535
	// 1 2 3 4 5 6 7 8 1 2 3 4
	// 1 2 3 4 1 2 3 4
	// 1 2 3 4 1 2 3 4
}

func ExampleRGBToYCbCr() {
	for _, c := range []color.RGBA{{0, 0, 0, 255}, {255, 255, 255, 255}, {255, 0, 0, 255},
		{0, 255, 0, 255}, {0, 0, 255, 255}, {12, 200, 99, 255}, {250, 3, 128, 255}} {
		y, cb, cr := color.RGBToYCbCr(c.R, c.G, c.B)
		r, g, b := color.YCbCrToRGB(y, cb, cr)
		cc, m, yy, k := color.RGBToCMYK(c.R, c.G, c.B)
		r2, g2, b2 := color.CMYKToRGB(cc, m, yy, k)
		fmt.Println(c.R, c.G, c.B, "->", y, cb, cr, "->", r, g, b, "|", cc, m, yy, k, "->", r2, g2, b2)
	}
	sum := 0
	for i := 0; i < 256; i += 3 {
		for j := 0; j < 256; j += 5 {
			y, cb, cr := color.RGBToYCbCr(uint8(i), uint8(j), uint8(255-i))
			r, g, b := color.YCbCrToRGB(uint8(j), uint8(i), uint8(255-j))
			sum += int(y) + int(cb)*3 + int(cr)*7 + int(r)*11 + int(g)*13 + int(b)*17
		}
	}
	fmt.Println(sum)
	// Output:
	// 0 0 0 -> 0 128 128 -> 0 0 0 | 0 0 0 255 -> 0 0 0
	// 255 255 255 -> 255 128 128 -> 255 255 255 | 0 0 0 0 -> 255 255 255
	// 255 0 0 -> 76 85 255 -> 254 0 0 | 0 255 255 0 -> 255 0 0
	// 0 255 0 -> 150 44 21 -> 0 255 1 | 255 0 255 0 -> 0 255 0
	// 0 0 255 -> 29 255 107 -> 0 0 254 | 255 255 0 0 -> 0 0 255
	// 12 200 99 -> 132 109 42 -> 11 200 98 | 239 0 128 55 -> 12 200 99
	// 250 3 128 -> 91 149 241 -> 249 3 128 | 0 251 124 5 -> 250 3 128
	// 29627720
}

func ExampleModel() {
	src := []color.NRGBA{{0xff, 0x80, 0x01, 0x80}, {0x10, 0x20, 0x30, 0xff}, {0x10, 0x20, 0x30, 0}}
	for _, c := range src {
		show("RGBAModel", color.RGBAModel.Convert(c))
		show("RGBA64Model", color.RGBA64Model.Convert(c))
		show("NRGBA64Model", color.NRGBA64Model.Convert(c))
		show("AlphaModel", color.AlphaModel.Convert(c))
		show("Alpha16Model", color.Alpha16Model.Convert(c))
		show("GrayModel", color.GrayModel.Convert(c))
		show("Gray16Model", color.Gray16Model.Convert(c))
		show("YCbCrModel", color.YCbCrModel.Convert(c))
		show("NYCbCrAModel", color.NYCbCrAModel.Convert(c))
		show("CMYKModel", color.CMYKModel.Convert(c))
	}
	show("NRGBAModel", color.NRGBAModel.Convert(color.RGBA{0x40, 0x20, 0x10, 0x80}))
	show("NRGBAModel", color.NRGBAModel.Convert(color.RGBA{0x40, 0x20, 0x10, 0xff}))
	show("NRGBAModel", color.NRGBAModel.Convert(color.RGBA{0x40, 0x20, 0x10, 0}))
	show("NRGBA64Model", color.NRGBA64Model.Convert(color.RGBA64{0x4000, 0x2000, 0x1000, 0x8000}))
	show("NYCbCrAModel", color.NYCbCrAModel.Convert(color.YCbCr{0x80, 0x40, 0xc0}))
	show("NYCbCrAModel", color.NYCbCrAModel.Convert(color.RGBA{0x40, 0x20, 0x10, 0x80}))
	show("YCbCrModel", color.YCbCrModel.Convert(color.CMYK{0x10, 0x20, 0x30, 0x40}))
	show("CMYKModel", color.CMYKModel.Convert(color.Gray{0}))
	show("CMYKModel", color.CMYKModel.Convert(color.YCbCr{0x80, 0x40, 0xc0}))
	var m color.Model = color.GrayModel
	show("Model", m.Convert(color.RGBA{0x10, 0x80, 0xf0, 0xff}))
	// Output:
	// RGBAModel 32896 16448 0 32896
	// RGBA64Model 32896 16512 129 32896
	// NRGBA64Model 32896 16512 128 32896
	// AlphaModel 32896 32896 32896 32896
	// Alpha16Model 32896 32896 32896 32896
	// GrayModel 19532 19532 19532 65535
	// Gray16Model 19543 19543 19543 65535
	// YCbCrModel 32811 16556 26 65535
	// NYCbCrAModel 32811 16447 124 32896
	// CMYKModel 32896 16512 0 65535
	// RGBAModel 4112 8224 12336 65535
	// RGBA64Model 4112 8224 12336 65535
	// NRGBA64Model 4112 8224 12336 65535
	// AlphaModel 65535 65535 65535 65535
	// Alpha16Model 65535 65535 65535 65535
	// GrayModel 7453 7453 7453 65535
	// Gray16Model 7463 7463 7463 65535
	// YCbCrModel 4222 8129 12443 65535
	// NYCbCrAModel 4222 8129 12443 65535
	// CMYKModel 4112 8224 12336 65535
	// RGBAModel 0 0 0 0
	// RGBA64Model 0 0 0 0
	// NRGBA64Model 0 0 0 0
	// AlphaModel 0 0 0 0
	// Alpha16Model 0 0 0 0
	// GrayModel 0 0 0 65535
	// Gray16Model 0 0 0 65535
	// YCbCrModel 0 0 0 65535
	// NYCbCrAModel 0 0 0 0
	// CMYKModel 0 0 0 65535
	// NRGBAModel 16383 8127 3999 32896
	// NRGBAModel 16448 8224 4112 65535
	// NRGBAModel 0 0 0 0
	// NRGBA64Model 16383 8191 4095 32768
	// NYCbCrAModel 55866 26834 3864 65535
	// NYCbCrAModel 16367 8044 3914 32896
	// YCbCrModel 45946 42858 39804 65535
	// CMYKModel 0 0 0 65535
	// CMYKModel 56026 26804 3954 65535
	// Model 27499 27499 27499 65535
}

func ExampleModelFunc() {
	invert := color.ModelFunc(func(c color.Color) color.Color {
		r, g, b, a := c.RGBA()
		return color.RGBA64{uint16(a - r), uint16(a - g), uint16(a - b), uint16(a)}
	})
	show("invert", invert.Convert(color.RGBA{0x10, 0x20, 0x30, 0xff}))
	show("invert", invert.Convert(color.Gray{0x80}))
	// Output:
	// invert 61423 57311 53199 65535
	// invert 32639 32639 32639 65535
}

func ExamplePalette() {
	p := color.Palette{
		color.RGBA{0, 0, 0, 0xff},
		color.RGBA{0xff, 0, 0, 0xff},
		color.Gray{0x80},
		color.RGBA{0xff, 0xff, 0xff, 0xff},
		color.Alpha{0},
	}
	for _, c := range []color.RGBA{{1, 2, 3, 0xff}, {0xf0, 0x10, 0x10, 0xff}, {0x70, 0x90, 0x80, 0xff},
		{0xff, 0xff, 0xff, 0xff}, {0, 0, 0, 0}, {0xff, 0, 0, 0xff}} {
		fmt.Print(p.Index(c), " ")
		show("Convert", p.Convert(c))
	}
	// Output:
	// 0 Convert 0 0 0 65535
	// 1 Convert 65535 0 0 65535
	// 2 Convert 32896 32896 32896 65535
	// 3 Convert 65535 65535 65535 65535
	// 4 Convert 0 0 0 0
	// 1 Convert 65535 0 0 65535
}

var sink int

func BenchmarkRGBToYCbCr(b *testing.B) {
	for i := 0; i < b.N; i++ {
		y, cb, cr := color.RGBToYCbCr(uint8(i), uint8(i>>8), uint8(i>>16))
		sink += int(y) + int(cb) + int(cr)
	}
}
