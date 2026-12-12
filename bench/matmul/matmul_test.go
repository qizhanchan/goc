// The Go version of matmul_test.goc.
package matmul

import "testing"

const n = 256

func fill(k int) []float64 {
	v := make([]float64, k)
	for i := 0; i < k; i++ {
		v[i] = float64(i%11) * 0.25
	}
	return v
}

func matmulIJK(a, b, c []float64) {
	for i := 0; i < n; i++ {
		for j := 0; j < n; j++ {
			var s float64
			for k := 0; k < n; k++ {
				s += a[i*n+k] * b[k*n+j]
			}
			c[i*n+j] = s
		}
	}
}

func matmulIKJ(a, b, c []float64) {
	for i := 0; i < n*n; i++ {
		c[i] = 0
	}
	for i := 0; i < n; i++ {
		for k := 0; k < n; k++ {
			aik := a[i*n+k]
			for j := 0; j < n; j++ {
				c[i*n+j] += aik * b[k*n+j]
			}
		}
	}
}

func axpyRow(alpha float64, x, y []float64) {
	for j := 0; j < len(y); j++ {
		y[j] += alpha * x[j]
	}
}

func matmulRows(a, b, c []float64) {
	for i := 0; i < n*n; i++ {
		c[i] = 0
	}
	for i := 0; i < n; i++ {
		for k := 0; k < n; k++ {
			axpyRow(a[i*n+k], b[k*n:(k+1)*n], c[i*n:(i+1)*n])
		}
	}
}

var sink float64

func BenchmarkMatmulRows(b *testing.B) {
	x, y, z := fill(n*n), fill(n*n), make([]float64, n*n)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		matmulRows(x, y, z)
	}
	sink = z[1]
}

func BenchmarkMatmulIJK(b *testing.B) {
	x, y, z := fill(n*n), fill(n*n), make([]float64, n*n)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		matmulIJK(x, y, z)
	}
	sink = z[1]
}

func BenchmarkMatmulIKJ(b *testing.B) {
	x, y, z := fill(n*n), fill(n*n), make([]float64, n*n)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		matmulIKJ(x, y, z)
	}
	sink = z[1]
}
