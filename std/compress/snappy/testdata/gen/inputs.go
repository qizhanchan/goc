package main

// The test inputs, generated (not stored): inputs_test.goc in the package's
// tests builds the same bytes. Keep the two in step.

type rng uint64

func (r *rng) next() uint64 {
	x := uint64(*r)
	x ^= x << 13
	x ^= x >> 7
	x ^= x << 17
	*r = rng(x)
	return x
}

var words = []string{"select", "from", "where", "group", "by", "order", "limit", "join",
	"table", "column", "index", "part", "granule", "snappy", "parquet", "goc"}

func text(seed uint64, n int) []byte {
	r := rng(seed)
	var b []byte
	for i := 1; len(b) < n; i++ {
		b = append(b, words[r.next()%16]...)
		if i%12 == 0 {
			b = append(b, '\n')
		} else {
			b = append(b, ' ')
		}
	}
	return b[:n]
}

func random(seed uint64, n int) []byte {
	r := rng(seed)
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.next() >> 56)
	}
	return b
}

func ints(seed uint64, count int) []byte {
	r := rng(seed)
	v := uint64(1000000)
	var b []byte
	for i := 0; i < count; i++ {
		v += 3 + r.next()%8
		for k := 0; k < 8; k++ {
			b = append(b, byte(v>>(8*k)))
		}
	}
	return b
}

type input struct {
	name string
	data []byte
}

func inputs() []input {
	var mixed []byte
	mixed = append(mixed, text(4, 20000)...)
	mixed = append(mixed, random(5, 5000)...)
	mixed = append(mixed, make([]byte, 100000)...)
	mixed = append(mixed, text(6, 3000)...)
	var long []byte
	for i := 0; i < 70000; i++ {
		long = append(long, byte(i%251))
	}
	return []input{
		{"empty", nil},
		{"one", []byte("a")},
		{"short", []byte("hello, snappy and parquet from goc!\n")},
		{"text64k", text(1, 65536)},
		{"text200k", text(7, 200000)},
		{"random4k", random(2, 4096)},
		{"random20k", random(8, 20000)},
		{"ints64k", ints(3, 8192)},
		{"mixed", mixed},
		{"period251", long},
	}
}

func inputByName(name string) []byte {
	for _, in := range inputs() {
		if in.name == name {
			return in.data
		}
	}
	panic("no input " + name)
}
