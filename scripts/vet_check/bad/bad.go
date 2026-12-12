package main

import (
	"fmt"
	"log"
	"os"
)

type T struct{ a, b int }

func f(x int, t T, xs []int) int {
	fmt.Printf("%d %s\n", x)
	fmt.Printf("%d\n", x, x)
	fmt.Fprintf(os.Stderr, "%v %v\n", x, t,
		x)
	_ = fmt.Sprintf("%*d", 3, x)
	_ = fmt.Sprintf("%-8.*f|%%", 2, 1.5)
	log.Printf("%q", "a", "b")
	_ = fmt.Errorf("x %d", x)
	_ = fmt.Sprintf("%[1]d %[1]d", x)
	x = x
	t.a = t.a
	x, t.b = t.b, x
	if x > 1 || x > 1 {
		return 0
	}
	if t.a == 1 && xs != nil && t.a == 1 {
		panic("no")
	}
	for {
		if x > 2 {
			break
			x++
		}
		x++
		if x > 9 {
			return x
		}
	}
	return x
	fmt.Println("never")
	return 0
}

func g() int {
	panic("unreachable after this")
	return 1
}

func main() { f(1, T{}, nil); g() }
