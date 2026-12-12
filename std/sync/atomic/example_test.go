package atomic_test

import (
	"fmt"
	"sync/atomic"
	"unsafe"
)

var _ unsafe.Pointer // used by ExamplePointer only

func ExampleAddInt32() {
	var i32 int32 = 10
	var i64 int64 = -5
	var u32 uint32 = 7
	var u64 uint64 = 1 << 40
	var up uintptr = 100
	fmt.Println(atomic.AddInt32(&i32, 5), atomic.AddInt64(&i64, -10), atomic.AddUint32(&u32, ^uint32(0)), atomic.AddUint64(&u64, 1), atomic.AddUintptr(&up, 23))
	fmt.Println(atomic.LoadInt32(&i32), atomic.LoadInt64(&i64), atomic.LoadUint32(&u32), atomic.LoadUint64(&u64), atomic.LoadUintptr(&up))
	atomic.StoreInt32(&i32, -1)
	atomic.StoreInt64(&i64, 1<<50)
	atomic.StoreUint32(&u32, 0xffff0000)
	atomic.StoreUint64(&u64, 3)
	atomic.StoreUintptr(&up, 9)
	fmt.Println(i32, i64, u32, u64, up)
	fmt.Println(atomic.SwapInt32(&i32, 2), atomic.SwapInt64(&i64, 3), atomic.SwapUint32(&u32, 4), atomic.SwapUint64(&u64, 5), atomic.SwapUintptr(&up, 6))
	fmt.Println(atomic.CompareAndSwapInt32(&i32, 2, 20), atomic.CompareAndSwapInt32(&i32, 2, 30), i32)
	fmt.Println(atomic.CompareAndSwapInt64(&i64, 3, 30), atomic.CompareAndSwapUint32(&u32, 5, 40), atomic.CompareAndSwapUint64(&u64, 5, 50), atomic.CompareAndSwapUintptr(&up, 6, 60))
	fmt.Println(i64, u32, u64, up)
	fmt.Println(atomic.AndInt32(&i32, 4), atomic.OrInt32(&i32, 3), i32)
	fmt.Println(atomic.AndInt64(&i64, 6), atomic.OrInt64(&i64, 1), i64)
	fmt.Println(atomic.AndUint32(&u32, 0xf), atomic.OrUint32(&u32, 0x10), u32)
	fmt.Println(atomic.AndUint64(&u64, 0x30), atomic.OrUint64(&u64, 0x101), u64)
	fmt.Println(atomic.AndUintptr(&up, 0xc), atomic.OrUintptr(&up, 1), up)
	// Output:
	// 15 -15 6 1099511627777 123
	// 15 -15 6 1099511627777 123
	// -1 1125899906842624 4294901760 3 9
	// -1 1125899906842624 4294901760 3 9
	// true false 20
	// true false true true
	// 30 4 50 60
	// 20 4 7
	// 30 6 7
	// 4 4 20
	// 50 48 305
	// 60 12 13
}

func ExampleInt32() {
	var a atomic.Int32
	var b atomic.Int64
	var c atomic.Uint32
	var d atomic.Uint64
	var e atomic.Uintptr
	a.Store(5)
	b.Store(-6)
	c.Store(7)
	d.Store(8)
	e.Store(9)
	fmt.Println(a.Add(1), b.Add(-1), c.Add(1), d.Add(1), e.Add(1))
	fmt.Println(a.Load(), b.Load(), c.Load(), d.Load(), e.Load())
	fmt.Println(a.Swap(1), b.Swap(2), c.Swap(3), d.Swap(4), e.Swap(5))
	fmt.Println(a.CompareAndSwap(1, 11), b.CompareAndSwap(0, 12), c.CompareAndSwap(3, 13), d.CompareAndSwap(4, 14), e.CompareAndSwap(5, 15))
	fmt.Println(a.And(3), b.And(3), c.And(3), d.And(3), e.And(3))
	fmt.Println(a.Or(8), b.Or(8), c.Or(8), d.Or(8), e.Or(8))
	fmt.Println(a.Load(), b.Load(), c.Load(), d.Load(), e.Load())
	// Output:
	// 6 -7 8 9 10
	// 6 -7 8 9 10
	// 6 -7 8 9 10
	// true false true true true
	// 11 2 13 14 15
	// 3 2 1 2 3
	// 11 10 9 10 11
}

func ExampleBool() {
	var f atomic.Bool
	fmt.Println(f.Load())
	f.Store(true)
	fmt.Println(f.Load(), f.Swap(false), f.Load())
	fmt.Println(f.CompareAndSwap(true, true), f.CompareAndSwap(false, true), f.Load())
	// Output:
	// false
	// true true false
	// false true true
}

func ExamplePointer() {
	x, y := 1, 2
	var p atomic.Pointer[int]
	fmt.Println(p.Load() == nil)
	p.Store(&x)
	fmt.Println(*p.Load())
	old := p.Swap(&y)
	fmt.Println(*old, *p.Load())
	fmt.Println(p.CompareAndSwap(&x, &x), p.CompareAndSwap(&y, &x), *p.Load())

	var raw unsafe.Pointer
	atomic.StorePointer(&raw, unsafe.Pointer(&y))
	fmt.Println(*(*int)(atomic.LoadPointer(&raw)))
	fmt.Println(*(*int)(atomic.SwapPointer(&raw, unsafe.Pointer(&x))))
	fmt.Println(atomic.CompareAndSwapPointer(&raw, unsafe.Pointer(&x), unsafe.Pointer(&y)), *(*int)(raw))
	// Output:
	// true
	// 1
	// 1 2
	// false true 1
	// 2
	// 2
	// true 2
}

func ExampleValue() {
	var v atomic.Value
	fmt.Println(v.Load() == nil)
	v.Store("first")
	fmt.Println(v.Load())
	fmt.Println(v.Swap("second"), v.Load())
	fmt.Println(v.CompareAndSwap("first", "x"), v.CompareAndSwap("second", "third"), v.Load())
	// Output:
	// true
	// first
	// first second
	// false true third
}
