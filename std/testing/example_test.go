package testing_test

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

var _ = os.Getenv
var _ = strings.Contains
var _ = time.Second

func ExampleBenchmarkResult() {
	r := testing.BenchmarkResult{N: 1000, T: 1234567 * time.Nanosecond, Bytes: 64, MemAllocs: 3000, MemBytes: 64000,
		Extra: map[string]float64{"widgets/op": 2.5, "zeta/op": 0.0001234, "big/op": 123456}}
	fmt.Printf("%q\n", r.String())
	fmt.Printf("%q\n", r.MemString())
	fmt.Println(r.NsPerOp(), r.AllocsPerOp(), r.AllocedBytesPerOp())
	r2 := testing.BenchmarkResult{N: 10, T: 5 * time.Nanosecond, Extra: map[string]float64{"ns/op": 42, "allocs/op": 7, "B/op": 9, "MB/s": 3.25}}
	fmt.Printf("%q %q %d %d %d\n", r2.String(), r2.MemString(), r2.NsPerOp(), r2.AllocsPerOp(), r2.AllocedBytesPerOp())
	for _, ns := range []int64{0, 5, 50, 500, 5000, 99999} {
		r3 := testing.BenchmarkResult{N: 100, T: time.Duration(ns)}
		fmt.Printf("%q\n", r3.String())
	}
	var zero testing.BenchmarkResult
	fmt.Println(zero.NsPerOp(), zero.AllocsPerOp(), zero.AllocedBytesPerOp(), zero.Bytes, zero.MemAllocs, zero.MemBytes, zero.N, zero.T, len(zero.Extra))
	// Output:
	// "    1000\t      1235 ns/op\t  51.84 MB/s\t    123456 big/op\t         2.500 widgets/op\t         0.0001234 zeta/op"
	// "      64 B/op\t       3 allocs/op"
	// 1234 3 64
	// "      10\t        42.00 ns/op\t   3.25 MB/s" "       9 B/op\t       7 allocs/op" 42 7 9
	// "     100"
	// "     100\t         0.05000 ns/op"
	// "     100\t         0.5000 ns/op"
	// "     100\t         5.000 ns/op"
	// "     100\t        50.00 ns/op"
	// "     100\t      1000 ns/op"
	// 0 0 0 0 0 0 0 0s 0
}

func ExampleTesting() {
	testing.Init()
	fmt.Println(testing.CoverMode() == "", testing.Coverage())
	fmt.Println(testing.AllocsPerRun(10, func() {}))
	it := testing.InternalTest{Name: "TestX", F: nil}
	ib := testing.InternalBenchmark{Name: "BenchmarkX", F: nil}
	ie := testing.InternalExample{Name: "ExampleX", F: nil, Output: "out", Unordered: true}
	ifz := testing.InternalFuzzTarget{Name: "FuzzX", Fn: nil}
	fmt.Println(it.Name, it.F == nil, ib.Name, ib.F == nil, ie.Name, ie.Output, ie.Unordered, ie.F == nil, ifz.Name, ifz.Fn == nil)
	cb := testing.CoverBlock{Line0: 1, Col0: 2, Line1: 3, Col1: 4, Stmts: 5}
	c := testing.Cover{Mode: "set", CoveredPackages: "p"}
	testing.RegisterCover(c)
	fmt.Println(cb.Line0, cb.Col0, cb.Line1, cb.Col1, cb.Stmts, c.Mode, c.CoveredPackages, len(c.Counters), len(c.Blocks))
	// Output:
	// true 0
	// 0
	// TestX true BenchmarkX true ExampleX out true true FuzzX true
	// 1 2 3 4 5 set p 0 0
}

func helper(tb testing.TB) string {
	tb.Helper()
	return tb.Name()
}

func TestSubtests(t *testing.T) {
	t.Parallel()
	if helper(t) != "TestSubtests" {
		t.Fatalf("Name = %q", t.Name())
	}
	var order []string
	t.Cleanup(func() { order = append(order, "never checked") })
	ok := t.Run("first one", func(t *testing.T) {
		if t.Name() != "TestSubtests/first_one" {
			t.Errorf("name %q", t.Name())
		}
		t.Log("inside")
		t.Logf("%d", 1)
	})
	if !ok || t.Failed() {
		t.Fatal("subtest failed")
	}
	t.Run("skipped", func(t *testing.T) {
		t.Skip("not today")
	})
	t.Run("skipf", func(t *testing.T) {
		t.Skipf("not %s", "now")
	})
	t.Run("skipnow", func(t *testing.T) {
		t.SkipNow()
	})
	t.Run("cleanup", func(t *testing.T) {
		n := 0
		t.Cleanup(func() { n++ })
		if n != 0 {
			t.Error("cleanup ran early")
		}
	})
	if t.Skipped() {
		t.Error("parent skipped")
	}
}

func TestEnv(t *testing.T) {
	_ = testing.Verbose()
	if !testing.Testing() || testing.Short() {
		t.Error("Testing() = false")
	}
	t.Setenv("GOC_TESTING_X", "1")
	if os.Getenv("GOC_TESTING_X") != "1" {
		t.Error("Setenv")
	}
	dir := t.TempDir()
	if dir == "" {
		t.Error("TempDir")
	}
	if _, err := os.Stat(dir); err != nil {
		t.Error(err)
	}
	_ = t.Context()
	_, hasDeadline := t.Deadline()
	_ = hasDeadline
	t.Attr("key", "value")
	_ = t.Output()
	var tb testing.TB = t
	if tb.Failed() || tb.Skipped() {
		t.Error("TB state")
	}
}

func TestBenchmarkFunc(t *testing.T) {
	r := testing.Benchmark(func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(8)
		for i := 0; i < b.N; i++ {
		}
		b.ReportMetric(1.5, "things/op")
	})
	if r.N <= 0 || r.Extra["things/op"] != 1.5 {
		t.Errorf("Benchmark: %v", r)
	}
}

func BenchmarkSub(b *testing.B) {
	b.Run("a", func(b *testing.B) {
		b.SetParallelism(2)
		b.RunParallel(func(pb *testing.PB) {
			for pb.Next() {
			}
		})
		_ = b.Elapsed()
		b.ReportMetric(float64(b.N), "n/op")
		if b.Name() == "" || b.Failed() || b.Skipped() {
			b.Fatal("state")
		}
		b.Log("log")
		b.Cleanup(func() {})
		b.Setenv("GOC_TESTING_B", "1")
		_ = b.TempDir()
		_ = b.Context()
	})
}
