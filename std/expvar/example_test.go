package expvar_test

import (
	"expvar"
	"fmt"
)

func ExampleNewInt() {
	hits := expvar.NewInt("hits")
	hits.Add(3)
	hits.Add(-1)
	fmt.Println(hits.Value(), hits.String())
	hits.Set(42)
	g := expvar.Get("hits")
	fmt.Println(g.String(), expvar.Get("nope") == nil)

	f := expvar.NewFloat("ratio")
	f.Add(0.25)
	f.Add(1.5)
	fmt.Println(f.Value(), f.String())
	f.Set(1e21)
	fmt.Println(expvar.Get("ratio").String())

	s := expvar.NewString("motd")
	s.Set("hello <\"world\"> &\n\t\u2028 ü")
	fmt.Println(s.Value())
	fmt.Println(s.String(), expvar.Get("motd").String())

	var fn expvar.Func = func() any { return []int{1, 2} }
	expvar.Publish("fn", fn)
	fmt.Println(fn.Value() != nil, fn.String(), expvar.Get("fn").String())
	// Output:
	// 2 2
	// 42 true
	// 1.75 1.75
	// 1e+21
	// hello <"world"> &
	// 	  ü
	// "hello \u003c\"world\"\u003e \u0026\n\t\u2028 ü" "hello \u003c\"world\"\u003e \u0026\n\t\u2028 ü"
	// true [1,2] [1,2]
}

func ExampleMap() {
	m := expvar.NewMap("requests")
	m.Add("/", 1)
	m.Add("/b", 2)
	m.Add("/", 5)
	m.AddFloat("load", 0.5)
	m.AddFloat("load", 0.25)
	m.Add("load", 1)
	m.AddFloat("/b", 1)
	other := expvar.NewString("str")
	other.Set("x")
	m.Set("a-string", other)
	fmt.Println(m.String())
	fmt.Println(expvar.Get("requests").String())
	fmt.Println(m.Get("/").String(), m.Get("missing") == nil)
	m.Do(func(kv expvar.KeyValue) {
		fmt.Println(kv.Key, kv.Value.String())
	})
	m.Delete("/b")
	m.Delete("nothing")
	fmt.Println(m.String())
	m.Init()
	fmt.Println(m.String())
	var z expvar.Map
	z.Init().Add("k", 7)
	fmt.Println(z.String())
	n := 0
	expvar.Do(func(kv expvar.KeyValue) {
		if kv.Key != "cmdline" && kv.Key != "memstats" {
			n++
		}
	})
	fmt.Println(n >= 1)
	// Output:
	// {"/": 6, "/b": 2, "a-string": "x", "load": 0.75}
	// {"/": 6, "/b": 2, "a-string": "x", "load": 0.75}
	// 6 true
	// / 6
	// /b 2
	// a-string "x"
	// load 0.75
	// {"/": 6, "a-string": "x", "load": 0.75}
	// {}
	// {"k": 7}
	// true
}

func showVar(v expvar.Var) { fmt.Println(v.String()) }

func ExampleVar() {
	var i *expvar.Int = expvar.NewInt("vi")
	var f *expvar.Float = expvar.NewFloat("vf")
	var s *expvar.String = expvar.NewString("vs")
	i.Set(1)
	f.Set(2.5)
	s.Set("3")
	showVar(i)
	showVar(f)
	showVar(s)
	// Output:
	// 1
	// 2.5
	// "3"
}
