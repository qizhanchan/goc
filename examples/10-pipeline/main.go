// Channel and select demo, Go version. main.goc is the same program in
// goc, which has no channels: threads joined by queues. Both must print
// the same output, so this program is written to print in one order.
package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

var ErrCanceled = errors.New("task canceled")

func produce(n int, out chan<- int) {
	for i := 1; i <= n; i++ {
		out <- i
	}
	close(out)
}

func square(in <-chan int, out chan<- int) {
	for v := range in {
		out <- v * v
	}
	close(out)
}

func main() {
	nums := make(chan int)
	squares := make(chan int)
	sum := 0
	go produce(5, nums)
	go square(nums, squares)
	for v := range squares {
		fmt.Println("got", v)
		sum += v
	}
	fmt.Println("sum", sum)

	fmt.Println("-- select")
	slow := make(chan int)
	select {
	case v := <-slow:
		fmt.Println("slow", v)
	case <-time.After(20 * time.Millisecond):
		fmt.Println("timed out")
	}
	select {
	case v := <-slow:
		fmt.Println("slow", v)
	default:
		fmt.Println("nothing ready")
	}

	fmt.Println("-- buffered")
	buf := make(chan string, 2)
	buf <- "a"
	buf <- "b"
	fmt.Println("len", len(buf), "cap", cap(buf))
	fmt.Println(<-buf, <-buf)

	fmt.Println("-- cancel")
	// Go passes a context; main.goc closes a queue.
	ctx, cancel := context.WithCancel(context.Background())
	jobs := make(chan int)
	var worker, sleeper sync.WaitGroup
	worker.Add(1)
	sleeper.Add(1)
	go func() {
		defer worker.Done()
		for {
			select {
			case <-ctx.Done():
				fmt.Println("worker stopped")
				return
			case j := <-jobs:
				fmt.Println("job", j)
			}
		}
	}()
	slept := make(chan error)
	go func() {
		defer sleeper.Done()
		select {
		case <-time.After(10 * time.Second):
			slept <- nil
		case <-ctx.Done():
			slept <- ErrCanceled
		}
	}()
	for j := 1; j <= 3; j++ {
		jobs <- j
	}
	cancel()
	worker.Wait()
	fmt.Println("sleep:", <-slept)
	sleeper.Wait()
	fmt.Println("done")
}
