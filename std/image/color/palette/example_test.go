package palette_test

import (
	"fmt"
	"image/color"
	"image/color/palette"
)

func sum(p color.Palette) uint32 {
	t := uint32(0)
	for i, c := range p {
		r, g, b, a := c.RGBA()
		t += uint32(i+1) * (r + 3*g + 7*b + a)
	}
	return t
}

func Example() {
	plan9 := color.Palette(palette.Plan9)
	websafe := color.Palette(palette.WebSafe)
	fmt.Println(len(plan9), len(websafe), len(palette.Plan9), len(palette.WebSafe))
	fmt.Println(sum(plan9), sum(websafe))
	for _, i := range []int{0, 1, 17, 100, 255} {
		r, g, b, a := plan9[i].RGBA()
		fmt.Println("plan9", i, r>>8, g>>8, b>>8, a>>8)
	}
	for _, i := range []int{0, 1, 43, 215} {
		r, g, b, a := websafe[i].RGBA()
		fmt.Println("websafe", i, r>>8, g>>8, b>>8, a>>8)
	}
	for _, c := range []color.RGBA{{0x12, 0x34, 0x56, 0xff}, {0xfe, 0x01, 0x80, 0xff}, {0x80, 0x80, 0x80, 0xff}} {
		r, g, b, a := plan9.Convert(c).RGBA()
		r2, g2, b2, a2 := websafe.Convert(c).RGBA()
		r3, g3, b3, _ := plan9.Convert(c).RGBA()
		fmt.Println(plan9.Index(c), r3>>8, g3>>8, b3>>8, palette.Plan9[plan9.Index(c)])
		fmt.Println(plan9.Index(c), r>>8, g>>8, b>>8, a>>8, websafe.Index(c), r2>>8, g2>>8, b2>>8, a2>>8)
	}
	// Output:
	// 256 216 256 216
	// 711196354 1896976108
	// plan9 0 0 0 0 255
	// plan9 1 0 0 68 255
	// plan9 17 17 17 17 255
	// plan9 100 79 0 238 255
	// plan9 255 255 255 255 255
	// websafe 0 0 0 0 255
	// websafe 1 0 0 51 255
	// websafe 43 51 51 51 255
	// websafe 215 255 255 255 255
	// 5 0 68 68 {0 68 68 255}
	// 5 0 68 68 255 8 0 51 102 255
	// 225 238 0 158 {238 0 158 255}
	// 225 238 0 158 255 183 255 0 153 255
	// 136 136 136 136 {136 136 136 255}
	// 136 136 136 136 255 129 153 153 153 255
}
