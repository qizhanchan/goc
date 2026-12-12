package sort_test

import (
	"fmt"
	"math"
	"sort"
)

type Person struct {
	Name string
	Age  int
}

type ByAge struct {
	P []Person
}

func (a ByAge) Len() int           { return len(a.P) }
func (a ByAge) Less(i, j int) bool { return a.P[i].Age < a.P[j].Age }
func (a *ByAge) Swap(i, j int)     { a.P[i], a.P[j] = a.P[j], a.P[i] }

func Example() {
	people := []Person{{"Alice", 30}, {"Bob", 25}, {"Carol", 30}, {"Dave", 20}, {"Eve", 25}, {"Frank", 20}}
	by := ByAge{people}
	fmt.Println(sort.IsSorted(&by))
	sort.Stable(&by)
	fmt.Println(by.P, sort.IsSorted(&by))
	rv := sort.Reverse(&by)
	sort.Stable(rv)
	fmt.Println(sort.IsSorted(rv))
	fmt.Println(by.P)
	sort.Sort(&by)
	fmt.Println(sort.IsSorted(&by), by.P[0].Age, by.P[5].Age)

	ints := []int{5, 2, 6, 3, 1, 4}
	fmt.Println(sort.IntsAreSorted(ints))
	sort.Ints(ints)
	fmt.Println(ints, sort.IntsAreSorted(ints), sort.SearchInts(ints, 4), sort.SearchInts(ints, 10))
	fl := []float64{2.5, math.NaN(), -1, math.Inf(-1), 3}
	sort.Float64s(fl)
	fmt.Println(fl, sort.Float64sAreSorted(fl), sort.SearchFloat64s(fl, 2.6))
	strs := []string{"pear", "apple", "fig", "banana"}
	fmt.Println(sort.StringsAreSorted(strs))
	sort.Strings(strs)
	fmt.Println(strs, sort.StringsAreSorted(strs), sort.SearchStrings(strs, "cherry"))

	is := sort.IntSlice([]int{9, 7, 8})
	fmt.Println(is.Len(), is.Less(0, 1))
	is.Swap(0, 1)
	is.Sort()
	fmt.Println(is, is.Search(8), sort.IsSorted(is))
	ri := sort.Reverse(is)
	sort.Sort(ri)
	fmt.Println(ri.Len(), ri.Less(0, 1))
	fmt.Println(is)
	fs := sort.Float64Slice([]float64{1.5, math.NaN(), 0.5})
	fmt.Println(fs.Len(), fs.Less(1, 0), fs.Less(0, 1))
	fs.Swap(0, 2)
	fs.Sort()
	fmt.Println(fs, fs.Search(1.0))
	ss := sort.StringSlice([]string{"b", "c", "a"})
	fmt.Println(ss.Len(), ss.Less(0, 1))
	ss.Swap(0, 1)
	ss.Sort()
	fmt.Println(ss, ss.Search("bb"))

	data := []int{10, 20, 30, 40, 50}
	fmt.Println(sort.Search(len(data), func(i int) bool { return data[i] >= 23 }))
	fmt.Println(sort.Search(len(data), func(i int) bool { return data[i] >= 99 }))
	i, found := sort.Find(len(data), func(i int) int { return 30 - data[i] })
	fmt.Println(i, found)
	i, found = sort.Find(len(data), func(i int) int { return 31 - data[i] })
	fmt.Println(i, found)

	ps := []Person{{"a", 3}, {"b", 1}, {"c", 2}, {"d", 1}, {"e", 3}}
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].Age < ps[j].Age })
	fmt.Println(ps, sort.SliceIsSorted(ps, func(i, j int) bool { return ps[i].Age < ps[j].Age }))
	sort.Slice(ps, func(i, j int) bool { return ps[i].Name > ps[j].Name })
	fmt.Println(ps)

	// bigger inputs: pdqsort, heapsort fallback paths, stable merge
	n := 3000
	big := make([]int, n)
	x := uint32(7)
	for i := range big {
		x = x*1664525 + 1013904223
		big[i] = int(x >> 22)
	}
	bs := sort.IntSlice(big)
	sort.Sort(bs)
	fmt.Println(sort.IntsAreSorted(big), big[0], big[n/2], big[n-1])
	recs := make([]Person, n)
	for i := range recs {
		x = x*1664525 + 1013904223
		recs[i] = Person{fmt.Sprint(i), int(x>>24) % 7}
	}
	br := ByAge{recs}
	sort.Stable(&br)
	fmt.Println(recs[0], recs[1], recs[n/2], recs[n-1])
	sort.Slice(recs, func(i, j int) bool { return recs[i].Name < recs[j].Name })
	fmt.Println(recs[0], recs[n-1])
	sort.SliceStable(recs, func(i, j int) bool { return recs[i].Age > recs[j].Age })
	fmt.Println(recs[0], recs[1], recs[n-1])
	// Output:
	// false
	// [{Dave 20} {Frank 20} {Bob 25} {Eve 25} {Alice 30} {Carol 30}] true
	// true
	// [{Alice 30} {Carol 30} {Bob 25} {Eve 25} {Dave 20} {Frank 20}]
	// true 20 30
	// false
	// [1 2 3 4 5 6] true 3 6
	// [NaN -Inf -1 2.5 3] true 4
	// false
	// [apple banana fig pear] true 2
	// 3 false
	// [7 8 9] 1 true
	// 3 true
	// [9 8 7]
	// 3 true false
	// [NaN 0.5 1.5] 2
	// 3 true
	// [a b c] 2
	// 2
	// 5
	// 2 true
	// 3 false
	// [{b 1} {d 1} {c 2} {a 3} {e 3}] true
	// [{e 3} {d 1} {c 2} {b 1} {a 3}]
	// true 0 502 1023
	// {22 0} {25 0} {1440 3} {2998 6}
	// {0 2} {999 2}
	// {1002 6} {1009 6} {990 0}
}
