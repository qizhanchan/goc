package draw_test

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"testing"
)

var _ = color.Black
var _ = draw.Src

// show prints every pixel of m (8-bit premultiplied RGBA).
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
}

// gradient fills m with a pattern through the RGBA64Image interface.
func gradient(m draw.RGBA64Image) {
	b := m.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			v := uint16((x*37 + y*91) * 97 % 0x10000)
			a := uint16(0xffff - (x*y*5000)%0x8000)
			c := color.RGBA64{v / 2, uint16(0xffff-int(v)) / 3, v / 5, a}
			if c.R > a {
				c.R = a
			}
			if c.G > a {
				c.G = a
			}
			if c.B > a {
				c.B = a
			}
			m.SetRGBA64(x, y, c)
		}
	}
	c := m.RGBA64At(b.Min.X, b.Min.Y)
	fmt.Println("gradient", c.R, c.G, c.B, c.A)
}

// sumImage prints a checksum of every pixel of m.
func sumImage(name string, m image.Image) {
	b := m.Bounds()
	s := uint64(0)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bb, a := m.At(x, y).RGBA()
			s = s*31 + uint64(r)*7 + uint64(g)*11 + uint64(bb)*13 + uint64(a)*17
		}
	}
	fmt.Println(name, s)
}

// ExampleDraw_rGBA draws different sources onto an RGBA image.
func ExampleDraw_rGBA() {
	dst := image.NewRGBA(image.Rect(0, 0, 4, 3))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.RGBA{0x20, 0x40, 0x60, 0xff}), image.Point{}, draw.Src)
	show("uniform src", dst)
	draw.Draw(dst, image.Rect(1, 1, 9, 9), image.NewUniform(color.RGBA{0x80, 0, 0, 0x80}), image.Point{}, draw.Over)
	show("uniform over", dst)

	src := image.NewRGBA(image.Rect(0, 0, 3, 3))
	gradient(src)
	draw.Draw(dst, dst.Bounds(), src, image.Pt(1, 0), draw.Over)
	show("rgba over", dst)
	draw.Draw(dst, image.Rect(-1, -1, 2, 2), src, image.Pt(0, 0), draw.Src)
	show("rgba src", dst)

	n := image.NewNRGBA(image.Rect(0, 0, 4, 3))
	for i := range n.Pix {
		n.Pix[i] = uint8(i * 23)
	}
	draw.Draw(dst, dst.Bounds(), n, image.Point{}, draw.Over)
	show("nrgba over", dst)
	draw.Draw(dst, dst.Bounds(), n, image.Point{}, draw.Src)
	show("nrgba src", dst)

	g := image.NewGray(image.Rect(0, 0, 2, 2))
	copy(g.Pix, []uint8{10, 80, 160, 240})
	draw.Draw(dst, dst.Bounds(), g, image.Point{}, draw.Over)
	show("gray", dst)

	c := image.NewCMYK(image.Rect(0, 0, 2, 1))
	copy(c.Pix, []uint8{10, 80, 160, 40, 200, 0, 100, 0})
	draw.Draw(dst, dst.Bounds(), c, image.Point{}, draw.Src)
	show("cmyk", dst)

	y := image.NewYCbCr(image.Rect(0, 0, 4, 3), image.YCbCrSubsampleRatio420)
	for i := range y.Y {
		y.Y[i] = uint8(30 + i*17)
	}
	for i := range y.Cb {
		y.Cb[i] = uint8(90 + i*30)
		y.Cr[i] = uint8(200 - i*25)
	}
	draw.Draw(dst, dst.Bounds(), y, image.Point{}, draw.Src)
	show("ycbcr", dst)
	y2 := image.NewYCbCr(image.Rect(0, 0, 4, 3), image.YCbCrSubsampleRatio411)
	for i := range y2.Y {
		y2.Y[i] = uint8(30 + i*17)
	}
	draw.Draw(dst, dst.Bounds(), y2, image.Point{}, draw.Over)
	show("ycbcr411", dst)

	p := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.RGBA{0xff, 0, 0, 0xff}, color.RGBA{0, 0, 0x40, 0x40}})
	p.Pix[1] = 1
	p.Pix[2] = 1
	draw.Draw(dst, dst.Bounds(), p, image.Point{}, draw.Over)
	show("paletted over", dst)
	draw.Src.Draw(dst, dst.Bounds(), p, image.Point{})
	show("paletted src", dst)
	// Output:
	// uniform src (0,0)-(4,3)
	//  32,64,96,255 32,64,96,255 32,64,96,255 32,64,96,255
	//  32,64,96,255 32,64,96,255 32,64,96,255 32,64,96,255
	//  32,64,96,255 32,64,96,255 32,64,96,255 32,64,96,255
	// uniform over (0,0)-(4,3)
	//  32,64,96,255 32,64,96,255 32,64,96,255 32,64,96,255
	//  32,64,96,255 144,31,47,255 144,31,47,255 144,31,47,255
	//  32,64,96,255 144,31,47,255 144,31,47,255 144,31,47,255
	// gradient 0 21845 0 65535
	// rgba over (0,0)-(4,3)
	//  7,80,2,255 14,75,5,255 32,64,96,255 32,64,96,255
	//  26,74,16,255 53,69,19,255 144,31,47,255 144,31,47,255
	//  46,67,30,255 92,61,33,255 144,31,47,255 144,31,47,255
	// rgba src (0,0)-(4,3)
	//  24,69,9,236 31,64,12,216 32,64,96,255 32,64,96,255
	//  41,57,16,216 48,52,19,177 144,31,47,255 144,31,47,255
	//  46,67,30,255 92,61,33,255 144,31,47,255 144,31,47,255
	// nrgba over (0,0)-(4,3)
	//  17,56,19,242 69,96,91,241 183,206,229,255 27,56,85,255
	//  91,112,117,244 58,63,34,182 99,44,63,255 135,129,150,255
	//  72,93,27,255 76,72,70,255 151,156,178,255 167,26,44,255
	// nrgba src (0,0)-(4,3)
	//  0,6,12,69 58,72,87,161 183,206,229,253 7,15,23,89
	//  79,96,112,181 13,15,16,17 17,27,36,109 104,122,140,201
	//  32,35,2,37 30,42,53,129 132,152,172,221 54,2,7,57
	// gray (0,0)-(4,3)
	//  10,10,10,255 80,80,80,255 183,206,229,253 7,15,23,89
	//  160,160,160,255 240,240,240,255 17,27,36,109 104,122,140,201
	//  32,35,2,37 30,42,53,129 132,152,172,221 54,2,7,57
	// cmyk (0,0)-(4,3)
	//  207,148,80,255 55,255,155,255 183,206,229,253 7,15,23,89
	//  160,160,160,255 240,240,240,255 17,27,36,109 104,122,140,201
	//  32,35,2,37 30,42,53,129 132,152,172,221 54,2,7,57
	// ycbcr (0,0)-(4,3)
	//  131,0,0,255 148,8,0,255 130,33,50,255 147,50,67,255
	//  199,60,31,255 216,77,48,255 198,101,118,255 215,118,135,255
	//  197,143,205,255 214,160,222,255 196,185,255,255 213,202,255,255
	// ycbcr411 (0,0)-(4,3)
	//  0,165,0,255 0,182,0,255 0,199,0,255 0,216,0,255
	//  0,233,0,255 0,250,0,255 0,255,0,255 0,255,0,255
	//  0,255,0,255 4,255,0,255 21,255,0,255 38,255,0,255
	// paletted over (0,0)-(4,3)
	//  255,0,0,255 0,136,64,255 0,199,0,255 0,216,0,255
	//  0,175,64,255 255,0,0,255 0,255,0,255 0,255,0,255
	//  0,255,0,255 4,255,0,255 21,255,0,255 38,255,0,255
	// paletted src (0,0)-(4,3)
	//  255,0,0,255 0,0,64,64 0,199,0,255 0,216,0,255
	//  0,0,64,64 255,0,0,255 0,255,0,255 0,255,0,255
	//  0,255,0,255 4,255,0,255 21,255,0,255 38,255,0,255
}

// ExampleDrawMask draws through masks.
func ExampleDrawMask() {
	dst := image.NewRGBA(image.Rect(0, 0, 3, 3))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.RGBA{0x20, 0x40, 0x60, 0xff}), image.Point{}, draw.Src)
	mask := image.NewAlpha(image.Rect(0, 0, 3, 3))
	for i := range mask.Pix {
		mask.Pix[i] = uint8(i * 30)
	}
	draw.DrawMask(dst, dst.Bounds(), image.NewUniform(color.RGBA{0xff, 0x80, 0, 0xff}), image.Point{}, mask, image.Point{}, draw.Over)
	show("glyph", dst)

	src := image.NewRGBA(image.Rect(0, 0, 3, 3))
	gradient(src)
	draw.DrawMask(dst, dst.Bounds(), src, image.Point{}, mask, image.Pt(1, 1), draw.Over)
	show("rgba mask over", dst)

	g := image.NewGray(image.Rect(0, 0, 3, 3))
	for i := range g.Pix {
		g.Pix[i] = uint8(250 - i*20)
	}
	draw.DrawMask(dst, dst.Bounds(), g, image.Point{}, mask, image.Point{}, draw.Over)
	show("gray mask over", dst)

	n := image.NewNRGBA(image.Rect(0, 0, 3, 3))
	for i := range n.Pix {
		n.Pix[i] = uint8(255 - i*7)
	}
	draw.DrawMask(dst, dst.Bounds(), n, image.Point{}, mask, image.Point{}, draw.Over)
	show("nrgba mask over", dst)
	draw.DrawMask(dst, dst.Bounds(), n, image.Point{}, mask, image.Point{}, draw.Src)
	show("nrgba mask src", dst)

	m16 := image.NewAlpha16(image.Rect(0, 0, 3, 3))
	for i := range m16.Pix {
		m16.Pix[i] = uint8(i * 13)
	}
	draw.DrawMask(dst, dst.Bounds(), src, image.Point{}, m16, image.Point{}, draw.Over)
	show("alpha16 mask over", dst)

	gd := image.NewGray(image.Rect(0, 0, 3, 3))
	draw.DrawMask(gd, gd.Bounds(), src, image.Point{}, mask, image.Point{}, draw.Src)
	show("gray dst src", gd)
	draw.DrawMask(gd, gd.Bounds(), image.White, image.Point{}, mask, image.Point{}, draw.Over)
	show("gray dst over", gd)
	// Output:
	// glyph (0,0)-(3,3)
	//  32,64,96,255 58,71,85,255 84,79,73,255
	//  111,86,62,255 137,94,51,255 163,102,39,255
	//  190,109,28,255 216,117,17,255 242,124,5,255
	// gradient 0 21845 0 65535
	// rgba mask over (0,0)-(3,3)
	//  17,74,51,255 28,76,36,255 84,79,73,255
	//  33,75,15,255 40,77,15,255 163,102,39,255
	//  190,109,28,255 216,117,17,255 242,124,5,255
	// gray mask over (0,0)-(3,3)
	//  17,74,51,255 51,94,59,255 114,110,105,255
	//  88,116,77,255 101,121,88,255 155,130,104,255
	//  148,124,100,255 129,111,93,255 99,92,85,255
	// nrgba mask over (0,0)-(3,3)
	//  17,74,51,255 67,106,73,255 128,123,118,255
	//  105,126,93,255 110,124,97,255 146,125,103,255
	//  137,116,95,255 120,104,87,255 96,89,82,255
	// nrgba mask src (0,0)-(3,3)
	//  0,0,0,0 21,20,20,24 32,31,30,42
	//  35,34,32,53 32,30,29,57 25,23,21,55
	//  15,14,13,46 7,6,5,31 1,0,0,9
	// alpha16 mask over (0,0)-(3,3)
	//  0,0,0,0 19,26,18,47 28,40,24,85
	//  29,46,24,115 29,47,21,132 30,45,18,141
	//  26,43,13,174 32,43,13,167 39,42,15,148
	// gray dst src (0,0)-(3,3)
	//  0,0,0,255 5,5,5,255 11,11,11,255
	//  17,17,17,255 23,23,23,255 28,28,28,255
	//  34,34,34,255 39,39,39,255 44,44,44,255
	// gray dst over (0,0)-(3,3)
	//  0,0,0,255 34,34,34,255 68,68,68,255
	//  101,101,101,255 132,132,132,255 162,162,162,255
	//  190,190,190,255 217,217,217,255 243,243,243,255
}

// ExampleDraw_others draws onto non-RGBA images.
func ExampleDraw_others() {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	for i := range src.Pix {
		src.Pix[i] = uint8(255 - i*9)
	}
	dst := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Src)
	fmt.Println(dst.Pix)
	draw.Draw(dst, dst.Bounds(), image.NewUniform(color.RGBA{0x40, 0x20, 0x10, 0x80}), image.Point{}, draw.Over)
	fmt.Println(dst.Pix)

	s64 := image.NewNRGBA64(image.Rect(0, 0, 2, 1))
	for i := range s64.Pix {
		s64.Pix[i] = uint8(255 - i*19)
	}
	d64 := image.NewNRGBA64(image.Rect(0, 0, 2, 1))
	draw.Draw(d64, d64.Bounds(), s64, image.Point{}, draw.Src)
	fmt.Println(d64.Pix)
	draw.Draw(dst, dst.Bounds(), s64, image.Point{}, draw.Src)
	fmt.Println(dst.Pix)

	c := image.NewCMYK(image.Rect(0, 0, 2, 2))
	draw.Draw(c, c.Bounds(), src, image.Point{}, draw.Over)
	fmt.Println(c.Pix)
	a := image.NewAlpha(image.Rect(0, 0, 2, 2))
	draw.Draw(a, a.Bounds(), src, image.Point{}, draw.Src)
	fmt.Println(a.Pix)
	r64 := image.NewRGBA64(image.Rect(0, 0, 2, 1))
	draw.Draw(r64, r64.Bounds(), image.Opaque, image.Point{}, draw.Src)
	draw.Draw(r64, r64.Bounds(), src, image.Point{}, draw.Over)
	fmt.Println(r64.Pix)
	// Output:
	// [255 246 237 228 219 210 201 192 183 174 165 156 147 138 129 120 111 102 93 84 75 66 57 48]
	// [188 150 128 242 167 126 104 224 149 105 82 206 134 87 63 188 123 73 47 170 119 64 35 152]
	// [255 236 217 198 179 160 141 122 103 84 65 46 27 8 245 226]
	// [255 217 179 141 103 65 27 245 149 105 82 206 134 87 63 188 123 73 47 170 119 64 35 152]
	// [0 8 16 0 0 7 14 27 0 5 10 51 0 3 7 47]
	// [228 192 120 84]
	// [255 255 247 234 239 214 255 255 228 200 221 251 215 45 255 255]
}

// ExampleDraw_paletted draws onto a paletted image.
func ExampleDraw_paletted() {
	pal := color.Palette{color.Black, color.White, color.RGBA{0xff, 0, 0, 0xff}, color.RGBA{0, 0xff, 0, 0xff},
		color.RGBA{0, 0, 0xff, 0xff}, color.RGBA{0x80, 0x80, 0x80, 0xff}}
	p := image.NewPaletted(image.Rect(0, 0, 6, 4), pal)
	draw.Draw(p, p.Bounds(), image.NewUniform(color.RGBA{0xe0, 0x10, 0x10, 0xff}), image.Point{}, draw.Src)
	fmt.Println(p.Pix)
	src := image.NewRGBA(image.Rect(0, 0, 6, 4))
	gradient(src)
	draw.Draw(p, p.Bounds(), src, image.Point{}, draw.Src)
	fmt.Println(p.Pix)
	draw.FloydSteinberg.Draw(p, p.Bounds(), src, image.Point{})
	fmt.Println(p.Pix)
	draw.Draw(p, image.Rect(0, 0, 3, 2), image.NewUniform(color.RGBA{0, 0, 0x80, 0x80}), image.Point{}, draw.Over)
	fmt.Println(p.Pix)
	var d draw.Drawer = draw.FloydSteinberg
	var op draw.Op = draw.Over
	fmt.Println(op, draw.Src)
	g := image.NewGray(image.Rect(0, 0, 6, 4))
	d.Draw(g, g.Bounds(), src, image.Point{})
	fmt.Println(g.Pix)
	draw.Over.Draw(g, g.Bounds(), src, image.Point{})
	fmt.Println(g.Pix)
	// Output:
	// [2 2 2 2 2 2 2 2 2 2 2 2 2 2 2 2 2 2 2 2 2 2 2 2]
	// gradient 0 21845 0 65535
	// [0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0]
	// [0 0 0 0 0 0 0 3 0 5 3 0 0 5 0 0 5 0 0 0 5 0 2 0]
	// [4 4 4 0 0 0 4 5 4 5 3 0 0 5 0 0 5 0 0 0 5 0 2 0]
	// 0 1
	// [50 56 54 51 50 48 53 63 61 57 53 50 50 56 55 51 50 47 47 50 49 48 48 46]
	// [50 49 48 49 48 48 48 53 57 60 64 66 48 56 64 70 52 58 47 58 69 55 66 52]
}

// counter is a user-defined draw.Image (it takes the slow, generic path).
type counter struct {
	n   int
	pix [4]color.RGBA64
}

func (c *counter) ColorModel() color.Model { return color.RGBA64Model }
func (c *counter) Bounds() image.Rectangle { return image.Rect(0, 0, 2, 2) }
func (c *counter) At(x, y int) color.Color { return c.pix[y*2+x] }
func (c *counter) Set(x, y int, col color.Color) {
	c.n++
	r, g, b, a := col.RGBA()
	c.pix[y*2+x] = color.RGBA64{uint16(r), uint16(g), uint16(b), uint16(a)}
}

// gray4 is a user-defined draw.Quantizer.
type gray4 struct{}

func (gray4) Quantize(p color.Palette, m image.Image) color.Palette {
	for i := 0; i < 4; i++ {
		p = append(p, color.Gray{uint8(i * 85)})
	}
	return p
}

func ExampleImage() {
	c := &counter{}
	src := image.NewRGBA(image.Rect(0, 0, 2, 2))
	gradient(src)
	draw.Draw(c, c.Bounds(), src, image.Point{}, draw.Src)
	draw.Draw(c, c.Bounds(), image.NewUniform(color.RGBA{0, 0, 0x40, 0x40}), image.Point{}, draw.Over)
	mask := image.NewAlpha(image.Rect(0, 0, 2, 2))
	mask.Pix[1] = 0x80
	mask.Pix[3] = 0xff
	draw.DrawMask(c, c.Bounds(), src, image.Point{}, mask, image.Point{}, draw.Src)
	fmt.Println(c.n)
	show("counter", c)
	cr, cg, cb, ca := c.ColorModel().Convert(color.Gray{9}).RGBA()
	fmt.Println(cr, cg, cb, ca)
	draw.FloydSteinberg.Draw(c, c.Bounds(), src, image.Point{})
	sumImage("fs", c)

	var q draw.Quantizer = gray4{}
	pal := q.Quantize(color.Palette{color.White}, src)
	fmt.Println(len(pal))
	p := image.NewPaletted(src.Bounds(), pal)
	draw.Draw(p, p.Bounds(), src, image.Point{}, draw.Src)
	fmt.Println(p.Pix)
	// Output:
	// gradient 0 21845 0 65535
	// 12
	// counter (0,0)-(2,2)
	//  0,0,0,0 3,40,1,128
	//  0,0,0,0 24,69,9,236
	// 2313 2313 2313 65535
	// fs 41698944157
	// 5
	// [1 1 1 1]
}

var sink int

func BenchmarkDrawOver(b *testing.B) {
	dst := image.NewRGBA(image.Rect(0, 0, 128, 96))
	src := image.NewNRGBA(image.Rect(0, 0, 128, 96))
	for i := range src.Pix {
		src.Pix[i] = uint8(i * 7)
	}
	for i := 0; i < b.N; i++ {
		draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Over)
		draw.Draw(dst, dst.Bounds(), image.NewUniform(color.RGBA{1, 2, 3, 0x80}), image.Point{}, draw.Over)
		sink += int(dst.Pix[5])
	}
}

func BenchmarkDrawGeneric(b *testing.B) {
	dst := image.NewGray16(image.Rect(0, 0, 64, 48))
	src := image.NewNRGBA(image.Rect(0, 0, 64, 48))
	for i := range src.Pix {
		src.Pix[i] = uint8(i * 7)
	}
	for i := 0; i < b.N; i++ {
		draw.Draw(dst, dst.Bounds(), src, image.Point{}, draw.Over)
		sink += int(dst.Pix[5])
	}
}
