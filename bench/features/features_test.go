// The Go version of features_test.goc.
package features

import (
	"errors"
	"testing"
)

const size = 4096

func fill(n int) []int {
	v := make([]int, n)
	for i := range v {
		v[i] = (i * 7) % 101
	}
	return v
}

type Number interface {
	~int | ~int64 | ~float64
}

func SumGeneric[T Number](xs []T) T {
	var s T
	for i := 0; i < len(xs); i++ {
		s += xs[i]
	}
	return s
}

func sumInts(xs []int) int {
	s := 0
	for i := 0; i < len(xs); i++ {
		s += xs[i]
	}
	return s
}

var sinkI int
var sinkF float64

func BenchmarkSumPlain(b *testing.B) {
	xs := fill(size)
	t := 0
	for i := 0; i < b.N; i++ {
		t += sumInts(xs)
	}
	sinkI = t
}

func BenchmarkSumGeneric(b *testing.B) {
	xs := fill(size)
	t := 0
	for i := 0; i < b.N; i++ {
		t += SumGeneric(xs)
	}
	sinkI = t
}

// Go writes "maybe an index" as (int, bool).
func find(xs []int, want int) (int, bool) {
	for i := 0; i < len(xs); i++ {
		if xs[i] == want {
			return i, true
		}
	}
	return 0, false
}

func BenchmarkOptional(b *testing.B) {
	xs := fill(size)
	t := 0
	for i := 0; i < b.N; i++ {
		r, ok := find(xs, 100+i%2)
		if !ok {
			r = -1
		}
		t += r
	}
	sinkI = t
}

type Shape interface {
	Area() float64
}

type Rect struct {
	W, H float64
}

func (r *Rect) Area() float64 { return r.W * r.H }

func totalArea(s Shape, n int) float64 {
	t := 0.0
	for i := 0; i < n; i++ {
		t += s.Area()
	}
	return t
}

func BenchmarkInterfaceCall(b *testing.B) {
	r := Rect{W: 2, H: 3}
	t := 0.0
	for i := 0; i < b.N; i++ {
		t += totalArea(&r, 100)
	}
	sinkF = t
}

type Circle struct {
	R float64
}

func (c *Circle) Area() float64 { return 3 * c.R * c.R }

func mixedArea(shapes []Shape) float64 {
	t := 0.0
	for i := 0; i < len(shapes); i++ {
		t += shapes[i].Area()
	}
	return t
}

func BenchmarkInterfaceMixed(b *testing.B) {
	shapes := []Shape{}
	for i := 0; i < 100; i++ {
		if i%2 == 0 {
			shapes = append(shapes, &Rect{W: float64(i), H: 2})
		} else {
			shapes = append(shapes, &Circle{R: float64(i)})
		}
	}
	t := 0.0
	for i := 0; i < b.N; i++ {
		t += mixedArea(shapes)
	}
	sinkF = t
}

func pickLongest(names []string) string {
	best := ""
	for i := 0; i < len(names); i++ {
		if len(names[i]) > len(best) {
			best = names[i]
		}
	}
	return best
}

func BenchmarkStringCopy(b *testing.B) {
	names := []string{}
	for i := 0; i < 64; i++ {
		names = append(names, "name-"+"abcdefgh"[0:i%8])
	}
	t := 0
	for i := 0; i < b.N; i++ {
		t += len(pickLongest(names))
	}
	sinkI = t
}

type Point struct {
	X, Y, Z float64
}

func dist2(a Point, b Point) float64 {
	dx := a.X - b.X
	dy := a.Y - b.Y
	dz := a.Z - b.Z
	return dx*dx + dy*dy + dz*dz
}

func BenchmarkValueParams(b *testing.B) {
	p := Point{X: 1, Y: 2, Z: 3}
	t := 0.0
	for i := 0; i < b.N; i++ {
		q := Point{X: float64(i), Y: 0.5, Z: -1}
		t += dist2(p, q)
	}
	sinkF = t
}

func BenchmarkArrayLiteral(b *testing.B) {
	t := 0
	for i := 0; i < b.N; i++ {
		w := []int{i, i + 1, i + 2, i + 3}
		t += sumInts(w)
	}
	sinkI = t
}

func sumRange(xs []int) int {
	s := 0
	for _, x := range xs {
		s += x
	}
	return s
}

func BenchmarkSumRange(b *testing.B) {
	xs := fill(size)
	t := 0
	for i := 0; i < b.N; i++ {
		t += sumRange(xs)
	}
	if t == -1 {
		b.Logf("impossible")
	}
}

var ErrOdd = errors.New("odd")

func halve(n int) (int, error) {
	if n%2 == 1 {
		return 0, ErrOdd
	}
	return n / 2, nil
}

func BenchmarkSentinelError(b *testing.B) {
	t := 0
	for i := 0; i < b.N; i++ {
		v, err := halve(i)
		if err == ErrOdd {
			t++
		}
		t += v
	}
	if t == -1 {
		b.Logf("impossible")
	}
}
