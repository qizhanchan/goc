package context_test

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var _ = errors.New // (each example also runs alone)
var _ = time.Now

type ctxKey string

type otherKey int

func ExampleWithCancel() {
	ctx, cancel := context.WithCancel(context.Background())
	child, cancelChild := context.WithCancel(ctx)
	defer cancelChild()
	fmt.Println(ctx.Err(), child.Err(), context.Cause(child))
	cancel()
	<-child.Done()
	fmt.Println(ctx.Err(), child.Err(), context.Cause(child))
	cancel()
	late, cancelLate := context.WithCancel(ctx)
	fmt.Println(late.Err())
	cancelLate()
	select {
	case <-context.Background().Done():
		fmt.Println("background done?")
	default:
		fmt.Println("background never done", context.Background().Err(), context.TODO().Err())
	}
	_, ok := context.Background().Deadline()
	fmt.Println(ok)
	var c3 context.Context = context.Background()
	c4, f := context.WithCancel(c3)
	var ff context.CancelFunc = f
	c5, g := context.WithCancelCause(c4)
	var gg context.CancelCauseFunc = g
	gg(nil)
	ff()
	fmt.Println(errors.Is(c4.Err(), context.Canceled), errors.Is(c5.Err(), context.Canceled))
	// Output:
	// <nil> <nil> <nil>
	// context canceled context canceled context canceled
	// context canceled
	// background never done <nil> <nil>
	// false
	// true true
}

func ExampleWithCancelCause() {
	errBoom := errors.New("boom")
	ctx, cancel := context.WithCancelCause(context.Background())
	child, stop := context.WithCancel(ctx)
	defer stop()
	cancel(errBoom)
	cancel(errors.New("second"))
	fmt.Println(ctx.Err(), context.Cause(ctx), context.Cause(child), child.Err())
	c2, cancel2 := context.WithCancelCause(context.Background())
	cancel2(nil)
	fmt.Println(c2.Err(), context.Cause(c2), context.Cause(context.Background()))
	// Output:
	// context canceled boom boom context canceled
	// context canceled context canceled <nil>
}

func ExampleWithDeadline() {
	d := time.Now().Add(20 * time.Millisecond)
	ctx, cancel := context.WithDeadline(context.Background(), d)
	defer cancel()
	dl, ok := ctx.Deadline()
	fmt.Println(dl.Equal(d), ok, ctx.Err())
	<-ctx.Done()
	fmt.Println(ctx.Err(), context.Cause(ctx), errors.Is(ctx.Err(), context.DeadlineExceeded))

	past, cancel2 := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	fmt.Println(past.Err())
	cancel2()

	later, cancel3 := context.WithDeadline(ctx, time.Now().Add(time.Hour))
	dl2, _ := later.Deadline()
	fmt.Println(dl2.Equal(d), later.Err())
	cancel3()

	errSlow := errors.New("too slow")
	tc, cancel4 := context.WithTimeoutCause(context.Background(), time.Millisecond, errSlow)
	<-tc.Done()
	fmt.Println(tc.Err(), context.Cause(tc))
	cancel4()
	dc, cancel5 := context.WithDeadlineCause(context.Background(), time.Now().Add(time.Millisecond), errSlow)
	<-dc.Done()
	fmt.Println(dc.Err(), context.Cause(dc))
	cancel5()
	// Output:
	// true true <nil>
	// context deadline exceeded context deadline exceeded true
	// context deadline exceeded
	// true context deadline exceeded
	// context deadline exceeded too slow
	// context deadline exceeded too slow
}

func ExampleWithTimeout() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Hour)
	_, ok := ctx.Deadline()
	fmt.Println(ok, ctx.Err())
	cancel()
	fmt.Println(ctx.Err())
	// Output:
	// true <nil>
	// context canceled
}

func ExampleWithValue() {
	ctx := context.WithValue(context.Background(), ctxKey("user"), "gopher")
	ctx = context.WithValue(ctx, ctxKey("lang"), "go")
	ctx = context.WithValue(ctx, otherKey(1), "other")
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	for _, k := range []ctxKey{"user", "lang", "missing"} {
		if v := child.Value(k); v != nil {
			fmt.Println(k, "=", v.(string))
		} else {
			fmt.Println(k, "not found")
		}
	}
	fmt.Println(child.Value(otherKey(1)).(string), child.Value(otherKey(2)) == nil, child.Value("user") == nil)
	// Output:
	// user = gopher
	// lang = go
	// missing not found
	// other true true
}

func ExampleWithoutCancel() {
	parent, cancel := context.WithCancel(context.WithValue(context.Background(), ctxKey("k"), "v"))
	free := context.WithoutCancel(parent)
	cancel()
	_, ok := free.Deadline()
	fmt.Println(parent.Err(), free.Err(), context.Cause(free), ok, free.Value(ctxKey("k")).(string))
	child, c2 := context.WithCancel(free)
	fmt.Println(child.Err())
	c2()
	fmt.Println(child.Err())
	// Output:
	// context canceled <nil> <nil> false v
	// <nil>
	// context canceled
}

func ExampleAfterFunc() {
	ctx, cancel := context.WithCancel(context.Background())
	ran := make(chan string, 2)
	context.AfterFunc(ctx, func() { ran <- "after cancel" })
	stop := context.AfterFunc(ctx, func() { ran <- "stopped one" })
	fmt.Println(stop(), stop())
	cancel()
	fmt.Println(<-ran)
	stop2 := context.AfterFunc(ctx, func() { ran <- "already canceled" })
	fmt.Println(<-ran, stop2())
	fmt.Println(context.AfterFunc(context.Background(), func() {})())
	// Output:
	// true false
	// after cancel
	// already canceled false
	// true
}
