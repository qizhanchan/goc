// The Go version of kernels_test.goc.
package kernels

import (
	"math"
	"slices"
	"testing"
)

const grid = 512

func stencil(src, dst []float64) {
	for i := 1; i < grid-1; i++ {
		up := src[(i-1)*grid : i*grid]
		mid := src[i*grid : (i+1)*grid]
		down := src[(i+1)*grid : (i+2)*grid]
		out := dst[i*grid : (i+1)*grid]
		for j := 1; j < grid-1; j++ {
			out[j] = 0.25 * (up[j] + down[j] + mid[j-1] + mid[j+1])
		}
	}
}

var sink float64

func BenchmarkStencil(b *testing.B) {
	src := make([]float64, grid*grid)
	dst := make([]float64, grid*grid)
	for i := range src {
		src[i] = float64(i%13) * 0.5
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		stencil(src, dst)
	}
	sink = dst[grid+1]
}

const reduceSize = 1 << 20

func sum(xs []float64) float64 {
	var s float64
	for i := 0; i < len(xs); i++ {
		s += xs[i]
	}
	return s
}

func maxOf(xs []float64) float64 {
	m := xs[0]
	for i := 1; i < len(xs); i++ {
		if xs[i] > m {
			m = xs[i]
		}
	}
	return m
}

func BenchmarkSum(b *testing.B) {
	xs := make([]float64, reduceSize)
	for i := range xs {
		xs[i] = float64(i%17) * 0.125
	}
	b.ResetTimer()
	s := 0.0
	for i := 0; i < b.N; i++ {
		s += sum(xs)
	}
	sink = s
}

func BenchmarkMax(b *testing.B) {
	xs := make([]float64, reduceSize)
	for i := range xs {
		xs[i] = float64((i*7919)%10007) * 0.5
	}
	b.ResetTimer()
	s := 0.0
	for i := 0; i < b.N; i++ {
		s += maxOf(xs)
	}
	sink = s
}

type Rand struct{ state uint64 }

func (r *Rand) Next() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 2685821657736338717
}

func (r *Rand) Float() float64 {
	return float64(r.Next()>>11) * (1.0 / 9007199254740992.0)
}

func monteCarloPi(r *Rand, n int) float64 {
	inside := 0
	for i := 0; i < n; i++ {
		x := r.Float()
		y := r.Float()
		if x*x+y*y < 1 {
			inside++
		}
	}
	return 4 * float64(inside) / float64(n)
}

func BenchmarkMonteCarlo(b *testing.B) {
	r := Rand{state: 88172645463325252}
	s := 0.0
	for i := 0; i < b.N; i++ {
		s += monteCarloPi(&r, 100000)
	}
	sink = s
}

const sortSize = 100000

func BenchmarkSort(b *testing.B) {
	src := make([]int64, sortSize)
	r := Rand{state: 88172645463325252}
	for i := range src {
		src[i] = int64(r.Next() >> 1)
	}
	work := make([]int64, sortSize)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		copy(work, src)
		b.StartTimer()
		slices.Sort(work)
	}
	sink = float64(work[0])
}

const fftSize = 4096

func fft(re, im []float64) {
	n := len(re)
	j := 0
	for i := 1; i < n; i++ {
		bit := n >> 1
		for j&bit != 0 {
			j ^= bit
			bit >>= 1
		}
		j ^= bit
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		ang := -2 * math.Pi / float64(size)
		wr := math.Cos(ang)
		wi := math.Sin(ang)
		half := size >> 1
		for start := 0; start < n; start += size {
			cr := 1.0
			ci := 0.0
			for k := 0; k < half; k++ {
				a := start + k
				c := a + half
				tr := re[c]*cr - im[c]*ci
				ti := re[c]*ci + im[c]*cr
				re[c] = re[a] - tr
				im[c] = im[a] - ti
				re[a] += tr
				im[a] += ti
				nr := cr*wr - ci*wi
				ci = cr*wi + ci*wr
				cr = nr
			}
		}
	}
}

func BenchmarkFFT(b *testing.B) {
	re := make([]float64, fftSize)
	im := make([]float64, fftSize)
	for i := 0; i < b.N; i++ {
		for k := 0; k < fftSize; k++ {
			re[k] = float64(k%7) - 3
			im[k] = 0
		}
		fft(re, im)
	}
	sink = re[1]
}
