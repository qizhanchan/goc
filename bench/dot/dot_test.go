// The Go version of dot_test.goc.
package dot

import "testing"

const size = 1 << 20

func dot(a, b []float64) float64 {
	var s float64
	for i := 0; i < len(a); i++ {
		s += a[i] * b[i]
	}
	return s
}

func axpy(alpha float64, x []float64, y []float64) {
	for i := 0; i < len(x); i++ {
		y[i] += alpha * x[i]
	}
}

func fill(n int) []float64 {
	v := make([]float64, n)
	for i := 0; i < n; i++ {
		v[i] = float64(i%7) * 0.5
	}
	return v
}

var sink float64

func BenchmarkDot(b *testing.B) {
	x := fill(size)
	y := fill(size)
	b.SetBytes(2 * 8 * size)
	b.ResetTimer()
	s := 0.0
	for i := 0; i < b.N; i++ {
		s += dot(x, y)
	}
	sink = s
}

func BenchmarkAxpy(b *testing.B) {
	x := fill(size)
	y := fill(size)
	b.SetBytes(3 * 8 * size)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		axpy(1e-9, x, y)
	}
	sink = y[3]
}
