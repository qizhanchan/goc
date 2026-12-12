package sync_test

import (
	"fmt"
	"sort"
	"sync"
)

var _ = sort.Strings // used by ExampleMap only

func ExampleWaitGroup() {
	var wg sync.WaitGroup
	var mu sync.RWMutex
	total := 0
	for i := 1; i <= 10; i++ {
		wg.Go(func() {
			mu.Lock()
			total += i
			mu.Unlock()
		})
	}
	wg.Wait()
	fmt.Println("total", total)
	wg.Add(2)
	wg.Done()
	wg.Done()
	wg.Wait()
	fmt.Println("done")
	// Output:
	// total 55
	// done
}

func ExampleOnce() {
	var once sync.Once
	n := 0
	for i := 0; i < 3; i++ {
		once.Do(func() { n++ })
	}
	fmt.Println(n)
	calls := 0
	f := sync.OnceFunc(func() { calls++ })
	f()
	f()
	fmt.Println(calls)
	v := sync.OnceValue(func() int { calls += 10; return calls })
	fmt.Println(v(), v(), calls)
	vs := sync.OnceValues(func() (string, error) { calls += 100; return "x", nil })
	a, err := vs()
	b, _ := vs()
	fmt.Println(a, b, err, calls)
	// Output:
	// 1
	// 1
	// 11 11 11
	// x x <nil> 111
}

func ExampleRWMutex() {
	var rw sync.RWMutex
	fmt.Println(rw.TryLock(), rw.TryLock(), rw.TryRLock())
	rw.Unlock()
	rw.RLock()
	fmt.Println(rw.TryRLock(), rw.TryLock())
	rw.RUnlock()
	rw.RUnlock()
	fmt.Println(rw.TryLock())
	rw.Unlock()
	rl := rw.RLocker()
	rl.Lock()
	rl.Lock()
	rl.Unlock()
	rl.Unlock()
	fmt.Println(rw.TryLock())
	rw.Unlock()
	lockVia(&rw)
	// Output:
	// true false false
	// true false
	// true
	// true
	// locked
}

func lockVia(l sync.Locker) {
	l.Lock()
	fmt.Println("locked")
	l.Unlock()
}

func ExampleCond() {
	var mu sync.RWMutex
	var c *sync.Cond = sync.NewCond(&mu)
	ready := 0
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Go(func() {
			c.L.Lock()
			for ready == 0 {
				c.Wait()
			}
			ready++
			c.L.Unlock()
		})
	}
	c.L.Lock()
	ready = 1
	c.L.Unlock()
	c.Signal()
	c.Broadcast()
	wg.Wait()
	fmt.Println(ready)
	// Output:
	// 4
}

func ExampleMap() {
	var m sync.Map
	m.Store("a", 1)
	m.Store("b", 2)
	v, ok := m.Load("a")
	fmt.Println(v, ok)
	_, ok = m.Load("z")
	fmt.Println(ok)
	act, loaded := m.LoadOrStore("a", 9)
	fmt.Println(act, loaded)
	act, loaded = m.LoadOrStore("c", 3)
	fmt.Println(act, loaded)
	prev, loaded := m.Swap("b", 20)
	fmt.Println(prev, loaded)
	fmt.Println(m.CompareAndSwap("b", 2, 30), m.CompareAndSwap("b", 20, 30))
	fmt.Println(m.CompareAndDelete("c", 4), m.CompareAndDelete("c", 3))
	old, loaded := m.LoadAndDelete("a")
	fmt.Println(old, loaded)
	m.Store("d", 4)
	m.Delete("d")
	var keys []string
	m.Range(func(k, v any) bool {
		keys = append(keys, fmt.Sprint(k, "=", v))
		return true
	})
	sort.Strings(keys)
	fmt.Println(keys)
	m.Clear()
	n := 0
	m.Range(func(k, v any) bool { n++; return true })
	fmt.Println(n)
	// Output:
	// 1 true
	// false
	// 1 true
	// 3 false
	// 2 true
	// false true
	// false true
	// 1 true
	// [b=30]
	// 0
}

func ExamplePool() {
	p := sync.Pool{New: func() any { return "new" }}
	fmt.Println(p.Get())
	p.Put("x")
	fmt.Println(p.Get(), p.Get())
	var q sync.Pool
	fmt.Println(q.Get() == nil, p.New != nil)
	var mu sync.Mutex
	mu.Lock()
	mu.Unlock()
	fmt.Println("mutex")
	// Output:
	// new
	// x new
	// true true
	// mutex
}
