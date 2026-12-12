package maphash_test

import (
	"fmt"
	"hash/maphash"
)

type Key struct {
	Name string
	ID   int32
	F    float64
	On   bool
	Arr  [2]uint8
}

// maphash.Hasher is not used through the interface (see main.goc).
//
// Hash values are random per process; print only the relations Go
// guarantees.
func Example() {
	var s1 maphash.Seed = maphash.MakeSeed()
	s2 := maphash.MakeSeed()
	fmt.Println("seeds differ", maphash.String(s1, "z") != maphash.String(s2, "z"))
	msg := "The quick brown fox jumps over the lazy dog, then naps for a while in the sun."
	long := ""
	for i := 0; i < 20; i++ {
		long += msg
	}
	for _, s := range []string{"", "a", "abcd", "abcdefgh", "0123456789abcdef0", msg, long} {
		b := []byte(s)
		var h maphash.Hash
		h.SetSeed(s1)
		// Write in uneven pieces.
		i := 0
		for step := 1; i < len(b); step = step*2 + 1 {
			j := i + step
			if j > len(b) {
				j = len(b)
			}
			if step%3 == 0 {
				h.WriteString(s[i:j])
			} else {
				h.Write(b[i:j])
			}
			i = j
		}
		one := maphash.Bytes(s1, b)
		fmt.Println(len(s), h.Sum64() == one, maphash.String(s1, s) == one, maphash.String(s2, s) != one || len(s) == 0)
		var g maphash.Hash
		g.SetSeed(s1)
		for k := 0; k < len(b); k++ {
			g.WriteByte(b[k])
		}
		sum := g.Sum([]byte{})
		x := g.Sum64()
		fmt.Println("  bytewise", x == one, len(sum), sum[0] == byte(x), sum[7] == byte(x>>56))
	}
	var h maphash.Hash
	seed := h.Seed()
	h.WriteString("hello")
	a := h.Sum64()
	fmt.Println(a == maphash.String(seed, "hello"), h.Size(), h.BlockSize())
	cs := []byte{}
	{
		c, err := h.Clone()
		fmt.Println(err)
		c.Write([]byte(" world"))
		cs = c.Sum([]byte{})
	}
	h.WriteString(" world")
	hs := h.Sum([]byte{})
	fmt.Println("clone same", string(cs) == string(hs))
	h.Reset()
	fmt.Println(h.Sum64() == maphash.Bytes(seed, []byte{}), maphash.String(h.Seed(), "z") == maphash.String(seed, "z"))

	k1 := Key{Name: "x", ID: 7, F: 0.0, On: true, Arr: [2]uint8{1, 2}}
	k2 := Key{Name: "x", ID: 7, F: -0.0, On: true, Arr: [2]uint8{1, 2}}
	k3 := Key{Name: "y", ID: 7, F: 0.0, On: true, Arr: [2]uint8{1, 2}}
	fmt.Println(maphash.Comparable(s1, k1) == maphash.Comparable(s1, k2), maphash.Comparable(s1, k1) != maphash.Comparable(s1, k3))
	fmt.Println(maphash.Comparable(s1, 42) == maphash.Comparable(s1, 42), maphash.Comparable(s1, "go") == maphash.Comparable(s1, "go"),
		maphash.Comparable(s1, "go") != maphash.Comparable(s2, "go"))
	var w1 maphash.Hash
	var w2 maphash.Hash
	w1.SetSeed(s1)
	w2.SetSeed(s1)
	maphash.WriteComparable(&w1, k1)
	maphash.WriteComparable(&w2, k2)
	fmt.Println("write comparable", w1.Sum64() == w2.Sum64())
	var ch maphash.ComparableHasher[string]
	var x1 maphash.Hash
	var x2 maphash.Hash
	x1.SetSeed(s2)
	x2.SetSeed(s2)
	ch.Hash(&x1, "key")
	ch.Hash(&x2, "key")
	fmt.Println("hasher", x1.Sum64() == x2.Sum64(), ch.Equal("a", "a"), ch.Equal("a", "b"))

	// 1 MB of input, a few times.
	big := make([]byte, 1<<20)
	for i := 0; i < len(big); i++ {
		big[i] = byte(i*131 + i>>8)
	}
	same := true
	for r := 0; r < 16; r++ {
		if maphash.Bytes(s1, big[:]) != maphash.Bytes(s1, big[:]) {
			same = false
		}
	}
	fmt.Println("big", same)
	// Output:
	// seeds differ true
	// 0 true true true
	//   bytewise true 8 true true
	// 1 true true true
	//   bytewise true 8 true true
	// 4 true true true
	//   bytewise true 8 true true
	// 8 true true true
	//   bytewise true 8 true true
	// 17 true true true
	//   bytewise true 8 true true
	// 78 true true true
	//   bytewise true 8 true true
	// 1560 true true true
	//   bytewise true 8 true true
	// true 8 128
	// <nil>
	// clone same true
	// true true
	// true true
	// true true true
	// write comparable true
	// hasher true true false
	// big true
}
