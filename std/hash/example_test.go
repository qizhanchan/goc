package hash_test

import (
	"fmt"
	"hash"
	"hash/crc32"
	"hash/fnv"
)

type sum8 struct {
	s uint32
}

func (h *sum8) Write(p []byte) (int, error) {
	for _, c := range p {
		h.s = h.s*31 + uint32(c)
	}
	return len(p), nil
}

func (h *sum8) Sum(b []byte) []byte {
	b = append(b, byte(h.s))
	return b
}

func (h *sum8) Reset()         { h.s = 0 }
func (h *sum8) Size() int      { return 1 }
func (h *sum8) BlockSize() int { return 1 }
func (h *sum8) Sum32() uint32  { return h.s }

func (h *sum8) Clone() (hash.Cloner, error) {
	return &sum8{s: h.s}, nil
}

type counter struct {
	state byte
}

func (x *counter) Write(p []byte) (int, error) {
	for _, c := range p {
		x.state ^= c
	}
	return len(p), nil
}

func (x *counter) Read(p []byte) (int, error) {
	for i := range p {
		x.state = x.state*5 + 1
		p[i] = x.state
	}
	return len(p), nil
}

func (x *counter) Reset()         { x.state = 0 }
func (x *counter) BlockSize() int { return 8 }

func useHash(name string, h hash.Hash) {
	h.Write([]byte("abc"))
	fmt.Println(name, h.Size(), h.BlockSize(), h.Sum([]byte{}))
	h.Reset()
	fmt.Println(name, "reset", h.Sum([]byte{}))
}

func use32(h hash.Hash32) {
	h.Write([]byte("xyz"))
	fmt.Println("sum32", h.Sum32())
}

func use64(h hash.Hash64) {
	h.Write([]byte("xyz"))
	fmt.Println("sum64", h.Sum64())
}

func useCloner(c hash.Cloner) {
	c.Write([]byte("part one"))
	d, err := c.Clone()
	fmt.Println(err)
	c.Write([]byte(" and two"))
	d.Write([]byte(" and two"))
	fmt.Println(c.Sum([]byte{}), d.Sum([]byte{}), d.Size(), d.BlockSize())
	d.Reset()
	fmt.Println(d.Sum([]byte{}))
}

func useXOF(x hash.XOF) {
	x.Write([]byte("seed"))
	out := make([]byte, 6)
	n, err := x.Read(out[:])
	fmt.Println("xof", n, err, out, x.BlockSize())
	x.Reset()
	x.Read(out[:])
	fmt.Println("xof reset", out)
}

func Example() {
	var t sum8
	useHash("sum8", &t)
	f128 := fnv.New128()
	useHash("fnv128", f128)
	c := crc32.NewIEEE()
	use32(c)
	f := fnv.New64a()
	use64(f)
	var s sum8
	useCloner(&s)
	var x counter
	useXOF(&x)
	// Output:
	// sum8 1 1 [98]
	// sum8 reset [0]
	// fnv128 16 1 [166 139 178 164 52 139 88 34 131 109 188 120 198 174 231 59]
	// fnv128 reset [108 98 39 46 7 187 1 66 98 184 33 117 98 149 197 141]
	// sum32 3951999591
	// sum64 13831867382062576672
	// <nil>
	// [28] [28] 1 1
	// [0]
	// xof 6 <nil> [116 69 90 195 208 17] 8
	// xof reset [1 6 31 156 13 66]
}
