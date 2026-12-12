package maps_test

import (
	"fmt"
	"maps"
	"strings"
)

func Example() {
	m := map[string]int{"a": 1, "b": 2, "c": 3}
	c := maps.Clone(m)
	fmt.Println(c, len(c), maps.Equal(m, c))
	c["d"] = 4
	fmt.Println(maps.Equal(m, c), c)
	delete(c, "d")
	c["a"] = 10
	fmt.Println(maps.Equal(m, c))
	dst := map[string]int{"a": 0, "z": 26}
	maps.Copy(dst, m)
	fmt.Println(dst)
	maps.DeleteFunc(dst, func(k string, v int) bool { return v%2 == 0 })
	fmt.Println(dst)
	up := map[string]string{"a": "X", "b": "Y", "c": "Z"}
	low := map[string]string{"a": "x", "b": "y", "c": "z"}
	fmt.Println(maps.EqualFunc(up, low, func(p, q string) bool { return strings.ToLower(p) == q }))
	low["c"] = "w"
	fmt.Println(maps.EqualFunc(up, low, func(p, q string) bool { return strings.ToLower(p) == q }))
	delete(low, "c")
	low["e"] = "z"
	fmt.Println(maps.EqualFunc(up, low, func(p, q string) bool { return strings.ToLower(p) == q }))
	var empty map[int]bool
	fmt.Println(maps.Equal(empty, map[int]bool{}), len(maps.Clone(empty)))
	ints := map[int]float64{1: 1.5, 2: 2.5}
	maps.DeleteFunc(ints, func(k int, v float64) bool { return k == 1 })
	fmt.Println(ints)
	// Output:
	// map[a:1 b:2 c:3] 3 true
	// false map[a:1 b:2 c:3 d:4]
	// false
	// map[a:1 b:2 c:3 z:26]
	// map[a:1 c:3]
	// true
	// false
	// false
	// true 0
	// map[2:2.5]
}
