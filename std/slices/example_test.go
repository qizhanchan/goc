package slices_test

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
)

type person struct {
	Name string
	Age  int
}

func Example() {
	a := []int{3, 1, 4, 1, 5, 9, 2, 6, 5, 3, 5}
	b := slices.Clone(a)
	fmt.Println(slices.Equal(a, b), slices.Index(a, 5), slices.Index(a, 7), slices.Contains(a, 9), slices.Contains(a, 8))
	fmt.Println(slices.IndexFunc(a, func(x int) bool { return x > 4 }), slices.ContainsFunc(a, func(x int) bool { return x < 0 }))
	fmt.Println(slices.Min(a), slices.Max(a), slices.IsSorted(a))
	slices.Sort(b)
	fmt.Println(b, slices.IsSorted(b), slices.Compare(a, b), slices.Compare(b, a), slices.Compare(a, a))
	i, found := slices.BinarySearch(b, 5)
	fmt.Println(i, found)
	i, found = slices.BinarySearch(b, 7)
	fmt.Println(i, found)
	b = slices.Compact(b)
	fmt.Println(b, len(b))
	b = slices.Insert(b, 2, 100, 200)
	fmt.Println(b)
	n := len(b)
	b = slices.Insert(b, n, 7)
	fmt.Println(b)
	b = slices.Delete(b, 1, 3)
	fmt.Println(b)
	b = slices.Replace(b, 0, 2, 11, 12, 13)
	fmt.Println(b)
	b = slices.Replace(b, 1, 4, 99)
	fmt.Println(b)
	b = slices.DeleteFunc(b, func(x int) bool { return x%2 == 1 })
	fmt.Println(b)
	slices.Reverse(a)
	fmt.Println(a)
	fmt.Println(slices.Concat([]int{1, 2}, []int{}, []int{3}), slices.Repeat([]int{7, 8}, 3), len(slices.Repeat([]int{1}, 0)))
	g := slices.Grow([]int{1, 2}, 10)
	fmt.Println(g, cap(g) >= 12)
	g = slices.Clip(g)
	fmt.Println(g, cap(g))

	words := []string{"banana", "Apple", "cherry", "apple", "date", "Banana"}
	slices.SortFunc(words, func(x, y string) int { return cmp.Compare(strings.ToLower(x), strings.ToLower(y)) })
	fmt.Println(words)
	slices.SortStableFunc(words, func(x, y string) int { return cmp.Compare(len(x), len(y)) })
	fmt.Println(words)
	fmt.Println(slices.IsSortedFunc(words, func(x, y string) int { return cmp.Compare(len(x), len(y)) }))
	fmt.Println(slices.MinFunc(words, func(x, y string) int { return cmp.Compare(len(x), len(y)) }),
		slices.MaxFunc(words, func(x, y string) int { return cmp.Compare(len(x), len(y)) }))
	ws := slices.CompactFunc(slices.Clone(words), func(x, y string) bool { return strings.EqualFold(x, y) })
	fmt.Println(ws)
	fmt.Println(slices.EqualFunc(words, ws, func(x, y string) bool { return x == y }))
	fmt.Println(slices.CompareFunc([]int{1, 2, 3}, []string{"1", "2", "4"}, func(x int, s string) int { return cmp.Compare(fmt.Sprint(x), s) }))

	people := []person{{"Alice", 30}, {"Bob", 25}, {"Carol", 30}, {"Dave", 20}, {"Eve", 25}}
	slices.SortStableFunc(people, func(x, y person) int { return cmp.Compare(x.Age, y.Age) })
	fmt.Println(people)
	j, ok := slices.BinarySearchFunc(people, 25, func(p person, t int) int { return cmp.Compare(p.Age, t) })
	fmt.Println(j, ok)
	j, ok = slices.BinarySearchFunc(people, 26, func(p person, t int) int { return cmp.Compare(p.Age, t) })
	fmt.Println(j, ok)

	fl := []float64{3.5, math.NaN(), -1, 2, math.Inf(1), 0}
	slices.Sort(fl)
	fmt.Println(fl, slices.IsSorted(fl))
	fmt.Println(slices.Min([]float64{1, 2, -3}), slices.Max([]float64{1, math.NaN(), 3}))
	k, ok2 := slices.BinarySearch(fl, math.NaN())
	fmt.Println(k, ok2)

	// larger sorts exercise pdqsort and the stable merge
	big := make([]int, 2000)
	x := uint32(12345)
	for i := range big {
		x = x*1664525 + 1013904223
		big[i] = int(x >> 20)
	}
	big2 := slices.Clone(big)
	slices.Sort(big)
	fmt.Println(slices.IsSorted(big), big[0], big[999], big[1999])
	slices.SortFunc(big2, func(p, q int) int { return cmp.Compare(q, p) })
	fmt.Println(big2[0], big2[1999])
	pairs := make([]person, 1000)
	for i := range pairs {
		x = x*1664525 + 1013904223
		pairs[i] = person{fmt.Sprint(i), int(x>>24) % 10}
	}
	slices.SortStableFunc(pairs, func(p, q person) int { return cmp.Compare(p.Age, q.Age) })
	fmt.Println(pairs[0], pairs[1], pairs[500], pairs[999])
	strs := make([]string, 500)
	for i := range strs {
		x = x*1664525 + 1013904223
		strs[i] = fmt.Sprint(x % 1000)
	}
	slices.Sort(strs)
	fmt.Println(strs[0], strs[250], strs[499])
	desc := make([]int, 300)
	for i := range desc {
		desc[i] = 300 - i
	}
	slices.Sort(desc)
	fmt.Println(desc[0], desc[299], slices.IsSorted(desc))
	// Output:
	// true 4 -1 true false
	// 4 false
	// 1 9 false
	// [1 1 2 3 3 4 5 5 5 6 9] true 1 -1 0
	// 6 true
	// 10 false
	// [1 2 3 4 5 6 9] 7
	// [1 2 100 200 3 4 5 6 9]
	// [1 2 100 200 3 4 5 6 9 7]
	// [1 200 3 4 5 6 9 7]
	// [11 12 13 3 4 5 6 9 7]
	// [11 99 4 5 6 9 7]
	// [4 6]
	// [5 3 5 6 2 9 5 1 4 1 3]
	// [1 2 3] [7 8 7 8 7 8] 0
	// [1 2] true
	// [1 2] 2
	// [Apple apple banana Banana cherry date]
	// [date Apple apple banana Banana cherry]
	// true
	// date banana
	// [date Apple banana cherry]
	// false
	// -1
	// [{Dave 20} {Bob 25} {Eve 25} {Alice 30} {Carol 30}]
	// 1 true
	// 3 false
	// [NaN -1 0 2 3.5 +Inf] true
	// -3 NaN
	// 0 true
	// true 0 2048 4095
	// 4095 0
	// {12 0} {21 0} {991 4} {993 9}
	// 1 564 998
	// 1 300 true
}
