package rand_test

import (
	"crypto/rand"
	"fmt"
	"io"
	"math/big"
	"strings"
	"testing"
)

// counter is a deterministic io.Reader.
type counter struct {
	n byte
}

func (c *counter) Read(p []byte) (int, error) {
	for i := 0; i < len(p); i++ {
		p[i] = c.n
		c.n += 37
	}
	return len(p), nil
}

func nonZero(b []byte) bool {
	//goc: func nonZero(b []const byte) bool {
	for i := 0; i < len(b); i++ {
		if b[i] != 0 {
			return true
		}
	}
	return false
}

func inAlphabet(s string) bool {
	return strings.Contains("ABCDEFGHIJKLMNOPQRSTUVWXYZ234567", s)
}

func readAll(r io.Reader, b []byte) int {
	//goc: func readAll(r *io.Reader, b []byte) int {
	n, _ := io.ReadFull(r, b)
	return n
}

func ten() int64 {
	return big.NewInt(10).Int64()
}

func ExampleRead() {
	b := make([]byte, 32)
	n, err := rand.Read(b[:])
	fmt.Println(n, err, nonZero(b[:]))
	c := make([]byte, 32)
	n, err = rand.Read(c[:])
	fmt.Println(n, err, string(b[:]) != string(c[:]))
	n, err = rand.Read(c[:0])
	fmt.Println(n, err)
	big := make([]byte, 100000)
	n, err = rand.Read(big[:])
	fmt.Println(n, err, nonZero(big[99000:]))
	// Output:
	// 32 <nil> true
	// 32 <nil> true
	// 0 <nil>
	// 100000 <nil> true
}

func ExampleReader() {
	b := make([]byte, 24)
	n, err := io.ReadFull(rand.Reader, b[:])
	//goc: n, err := io.ReadFull(&rand.Reader, b[:])
	fmt.Println(n, err, nonZero(b[:]))
	n, err = rand.Reader.Read(b[:])
	fmt.Println(n, err)
	// Output:
	// 24 <nil> true
	// 24 <nil>
}

func ExampleText() {
	for i := 0; i < 3; i++ {
		t := rand.Text()
		ok := true
		for j := 0; j < len(t); j++ {
			if !inAlphabet(t[j : j+1]) {
				ok = false
			}
		}
		fmt.Println(len(t), ok, t != rand.Text())
	}
	// Output:
	// 26 true true
	// 26 true true
	// 26 true true
}

func ExampleInt() {
	var c counter
	for i := 0; i < 6; i++ {
		v, err := rand.Int(&c, big.NewInt(1000))
		fmt.Println(v.String(), err)
	}
	v, err := rand.Int(&c, big.NewInt(1))
	fmt.Println(v.String(), err)
	v, err = rand.Int(&c, big.NewInt(256))
	fmt.Println(v.String(), err)
	v, err = rand.Int(&c, big.NewInt(257))
	fmt.Println(v.String(), err)
	var m big.Int
	m.SetString("123456789012345678901234567890123456789", 10)
	for i := 0; i < 3; i++ {
		v, err = rand.Int(&c, &m)
		//goc: v, err = rand.Int(&c, m)
		fmt.Println(v.String(), err, v.Cmp(&m) < 0)
		//goc: fmt.Println(v.String(), err, v.Cmp(m) < 0)
	}
	// System randomness: only properties.
	ok := true
	for i := 0; i < 100; i++ {
		v, err = rand.Int(rand.Reader, big.NewInt(10))
		//goc: v, err = rand.Int(&rand.Reader, big.NewInt(10))
		if err != nil || v.Sign() < 0 || v.Cmp(big.NewInt(ten())) >= 0 {
			ok = false
		}
	}
	fmt.Println(ok)
	// Output:
	// 37 <nil>
	// 623 <nil>
	// 185 <nil>
	// 515 <nil>
	// 77 <nil>
	// 663 <nil>
	// 0 <nil>
	// 188 <nil>
	// 256 <nil>
	// 49567928942330645247944326622069795664 <nil> true
	// 92932037557762114391780191467056057328 <nil> true
	// 28216878468861205485865926667307195200 <nil> true
	// true
}

func ExamplePrime() {
	for _, bits := range []int{2, 3, 8, 9, 64, 129, 256} {
		p, err := rand.Prime(rand.Reader, bits)
		//goc: p, err := rand.Prime(&rand.Reader, bits)
		fmt.Println(bits, p.BitLen(), p.ProbablyPrime(20), err)
	}
	_, err := rand.Prime(rand.Reader, 1)
	//goc: _, err := rand.Prime(&rand.Reader, 1)
	fmt.Println(err)
	// Output:
	// 2 2 true <nil>
	// 3 3 true <nil>
	// 8 8 true <nil>
	// 9 9 true <nil>
	// 64 64 true <nil>
	// 129 129 true <nil>
	// 256 256 true <nil>
	// crypto/rand: prime size must be at least 2-bit
}

var sink byte

func BenchmarkRead1K(b *testing.B) {
	buf := make([]byte, 1024)
	b.SetBytes(1024)
	for i := 0; i < b.N; i++ {
		rand.Read(buf[:])
		sink += buf[0]
	}
}

func BenchmarkRead32(b *testing.B) {
	buf := make([]byte, 32)
	b.SetBytes(32)
	for i := 0; i < b.N; i++ {
		rand.Read(buf[:])
		sink += buf[0]
	}
}
