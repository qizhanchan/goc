package list_test

import (
	"container/list"
	"fmt"
)

func dump(l *list.List) {
	fmt.Print(l.Len(), ":")
	for e := l.Front(); e != nil; e = e.Next() {
		fmt.Print(" ", e.Value)
	}
	fmt.Print(" |")
	for e := l.Back(); e != nil; e = e.Prev() {
		fmt.Print(" ", e.Value)
	}
	fmt.Println()
}

func Example() {
	// Create a new list and put some numbers in it.
	l := list.New()
	e4 := l.PushBack(4)
	e1 := l.PushFront(1)
	l.InsertBefore(3, e4)
	l.InsertAfter(2, e1)

	// Iterate through list and print its contents.
	for e := l.Front(); e != nil; e = e.Next() {
		fmt.Println(e.Value)
	}

	// Output:
	// 1
	// 2
	// 3
	// 4
}

func ExampleList() {
	l := &list.List{}
	dump(l)
	fmt.Println(l.Front() == nil, l.Back() == nil)
	e1 := l.PushBack(1)
	e2 := l.PushBack(2)
	e3 := l.PushBack(3)
	e0 := l.PushFront(0)
	dump(l)
	l.MoveToFront(e3)
	dump(l)
	l.MoveToBack(e3)
	l.MoveToBack(e3)
	l.MoveToFront(e3)
	l.MoveToFront(e3)
	dump(l)
	l.MoveBefore(e3, e2)
	dump(l)
	l.MoveAfter(e0, e2)
	dump(l)
	l.MoveBefore(e1, e1)
	l.MoveAfter(e1, e1)
	dump(l)
	fmt.Println(l.Remove(e2))
	dump(l)
	l.Remove(e2)
	fmt.Println(l.Len(), l.InsertBefore(9, e2) == nil, l.InsertAfter(9, e2) == nil)
	l.MoveToFront(e2)
	l.MoveBefore(e2, e1)
	l.MoveAfter(e1, e2)
	dump(l)
	e1.Value = 10
	front := l.Front()
	fmt.Println(front.Value, front.Next().Value)

	other := list.New()
	other.PushBack(7)
	other.PushBack(8)
	l.PushBackList(other)
	l.PushFrontList(other)
	dump(l)
	other.Remove(e1)
	fmt.Println(l.Len(), other.Len())
	other.MoveToFront(e1)
	dump(other)
	l.Init()
	dump(l)
	l.PushBackList(other)
	dump(l)
	back := l.Back()
	fmt.Println(back.Value, back.Next() == nil, l.Front().Prev() == nil)
	// Output:
	// 0: |
	// true true
	// 4: 0 1 2 3 | 3 2 1 0
	// 4: 3 0 1 2 | 2 1 0 3
	// 4: 3 0 1 2 | 2 1 0 3
	// 4: 0 1 3 2 | 2 3 1 0
	// 4: 1 3 2 0 | 0 2 3 1
	// 4: 1 3 2 0 | 0 2 3 1
	// 2
	// 3: 1 3 0 | 0 3 1
	// 3 true true
	// 3: 1 3 0 | 0 3 1
	// 10 3
	// 7: 7 8 10 3 0 7 8 | 8 7 0 3 10 8 7
	// 7 2
	// 2: 7 8 | 8 7
	// 0: |
	// 2: 7 8 | 8 7
	// 8 true true
}
