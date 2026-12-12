package subtle_test

import (
	"crypto/subtle"
	"fmt"
	"testing"
)

func ExampleConstantTimeCompare() {
	fmt.Println(subtle.ConstantTimeCompare([]byte("abc"), []byte("abc")))
	fmt.Println(subtle.ConstantTimeCompare([]byte("abc"), []byte("abd")))
	fmt.Println(subtle.ConstantTimeCompare([]byte("abc"), []byte("ab")))
	fmt.Println(subtle.ConstantTimeCompare([]byte{}, []byte{}))
	// Output:
	// 1
	// 0
	// 0
	// 1
}

func ExampleConstantTimeSelect() {
	fmt.Println(subtle.ConstantTimeSelect(1, 10, 20), subtle.ConstantTimeSelect(0, 10, 20))
	fmt.Println(subtle.ConstantTimeSelect(1, -5, 7), subtle.ConstantTimeSelect(0, -5, 7))
	// Output:
	// 10 20
	// -5 7
}

func ExampleConstantTimeByteEq() {
	for _, x := range []int{0, 1, 127, 128, 255} {
		for _, y := range []int{0, 1, 127, 128, 255} {
			fmt.Print(subtle.ConstantTimeByteEq(uint8(x), uint8(y)))
		}
	}
	fmt.Println()
	// Output:
	// 1000001000001000001000001
}

func ExampleConstantTimeEq() {
	vals := []int{0, 1, -1, 2147483647, -2147483648, 12345}
	for _, x := range vals {
		for _, y := range vals {
			fmt.Print(subtle.ConstantTimeEq(int32(x), int32(y)))
		}
	}
	fmt.Println()
	// Output:
	// 100000010000001000000100000010000001
}

func ExampleConstantTimeLessOrEq() {
	vals := []int{0, 1, 2, 100, 1000, 2147483647}
	for _, x := range vals {
		for _, y := range vals {
			fmt.Print(subtle.ConstantTimeLessOrEq(x, y))
		}
	}
	fmt.Println()
	// Output:
	// 111111011111001111000111000011000001
}

func ExampleConstantTimeCopy() {
	x := []byte{1, 2, 3, 4}
	//goc: x := Vec[byte]{1, 2, 3, 4}
	y := []byte{9, 8, 7, 6}
	subtle.ConstantTimeCopy(0, x[:], y)
	fmt.Println(x)
	subtle.ConstantTimeCopy(1, x[:], y)
	fmt.Println(x)
	// Output:
	// [1 2 3 4]
	// [9 8 7 6]
}

func ExampleXORBytes() {
	dst := make([]byte, 8)
	n := subtle.XORBytes(dst[:], []byte{1, 2, 3, 0xff, 5}, []byte{0xf0, 0x0f, 3, 0xff, 5, 6, 7})
	fmt.Println(n, dst)
	fmt.Println(subtle.XORBytes(dst[:], []byte{}, []byte{1}))
	big := make([]byte, 1000)
	a := make([]byte, 1000)
	b := make([]byte, 1000)
	for i := 0; i < 1000; i++ {
		a[i] = byte(i)
		b[i] = byte(i * 7)
	}
	fmt.Println(subtle.XORBytes(big[:], a[:], b[:]), big[990:])
	// Output:
	// 5 [241 13 0 0 0 0 0 0]
	// 0
	// 1000 [204 198 192 198 204 214 216 166 172 182]
}

func ExampleWithDataIndependentTiming() {
	r := 0
	subtle.WithDataIndependentTiming(func() {
		r = subtle.ConstantTimeCompare([]byte("secret"), []byte("secret"))
	})
	fmt.Println(r)
	// Output:
	// 1
}

var sink int

func BenchmarkConstantTimeCompare1K(b *testing.B) {
	x := make([]byte, 1024)
	y := make([]byte, 1024)
	b.SetBytes(1024)
	for i := 0; i < b.N; i++ {
		sink += subtle.ConstantTimeCompare(x[:], y[:])
	}
}

func BenchmarkXORBytes1K(b *testing.B) {
	x := make([]byte, 1024)
	y := make([]byte, 1024)
	d := make([]byte, 1024)
	b.SetBytes(1024)
	for i := 0; i < b.N; i++ {
		sink += subtle.XORBytes(d[:], x[:], y[:])
	}
}
