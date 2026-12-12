package cmp_test

import (
	"cmp"
	"fmt"
	"math"
)

type Celsius float64

func largest[T cmp.Ordered](a, b T) T {
	if cmp.Less(a, b) {
		return b
	}
	return a
}

func Example() {
	nan := math.NaN()
	fmt.Println(cmp.Compare(1, 2), cmp.Compare(2, 1), cmp.Compare(3, 3))
	fmt.Println(cmp.Compare("a", "b"), cmp.Compare("b", "a"), cmp.Compare("x", "x"))
	fmt.Println(cmp.Compare(nan, 1.0), cmp.Compare(1.0, nan), cmp.Compare(nan, nan), cmp.Compare(-0.0, 0.0))
	fmt.Println(cmp.Less(1, 2), cmp.Less(2, 1), cmp.Less(nan, 1.0), cmp.Less(1.0, nan), cmp.Less(nan, nan))
	fmt.Println(cmp.Less(Celsius(1.5), Celsius(2.5)), cmp.Compare(uint8(200), uint8(100)), cmp.Compare(int64(-5), int64(5)))
	fmt.Println(cmp.Or[int](0, 0, 3, 4), cmp.Or[string]("", "def", "x"), cmp.Or[int](0, 0), "["+cmp.Or[string]()+"]")
	fmt.Println(largest(3, 9), largest("pear", "apple"), largest(2.5, -1.0))
	fmt.Println(cmp.Less(float32(1), float32(2)), cmp.Compare(uintptr(1), uintptr(1)))
	// Output:
	// -1 1 0
	// -1 1 0
	// -1 1 0 0
	// true false true false false
	// true 1 -1
	// 3 def 0 []
	// 9 pear 2.5
	// true 0
}
