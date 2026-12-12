package heap_test

import (
	"container/heap"
	"fmt"
	"strings"
)

// An IntHeap is a min-heap of ints.
type IntHeap struct {
	v []int
}

func (h IntHeap) Len() int           { return len(h.v) }
func (h IntHeap) Less(i, j int) bool { return h.v[i] < h.v[j] }
func (h *IntHeap) Swap(i, j int)     { h.v[i], h.v[j] = h.v[j], h.v[i] }
func (h *IntHeap) Push(x any)        { h.v = append(h.v, x.(int)) }
func (h *IntHeap) Pop() any {
	n := len(h.v)
	x := h.v[n-1]
	h.v = h.v[:n-1]
	return x
}

// An Item is something we manage in a priority queue.
type Item struct {
	value    string
	priority int
	index    int
}

// A PriorityQueue implements heap.Interface and holds Items.
type PriorityQueue struct {
	items []Item
}

func (pq PriorityQueue) Len() int { return len(pq.items) }
func (pq PriorityQueue) Less(i, j int) bool {
	return pq.items[i].priority > pq.items[j].priority
}
func (pq *PriorityQueue) Swap(i, j int) {
	pq.items[i], pq.items[j] = pq.items[j], pq.items[i]
	pq.items[i].index = i
	pq.items[j].index = j
}
func (pq *PriorityQueue) Push(a any) {
	x := a.(Item)
	x.index = len(pq.items)
	pq.items = append(pq.items, x)
}
func (pq *PriorityQueue) Pop() any {
	n := len(pq.items)
	item := pq.items[n-1]
	pq.items = pq.items[:n-1]
	return item
}

func Example() {
	h := IntHeap{[]int{5, 2, 8}}
	heap.Init(&h)
	heap.Push(&h, 3)
	fmt.Printf("minimum: %d\n", h.v[0])
	for h.Len() > 0 {
		fmt.Printf(" %d", heap.Pop(&h))
	}
	fmt.Println()

	x := uint32(99)
	for i := 0; i < 200; i++ {
		x = x*1664525 + 1013904223
		heap.Push(&h, int(x>>16)%1000)
	}
	removed := heap.Remove(&h, 17)
	h.v[5] = -1
	heap.Fix(&h, 5)
	h.v[0] = 5000
	heap.Fix(&h, 0)
	var sb strings.Builder
	last := -100
	ok := true
	for h.Len() > 0 {
		p := heap.Pop(&h).(int)
		if p < last {
			ok = false
		}
		last = p
		sb.WriteByte(' ')
		sb.WriteString(fmt.Sprint(p))
	}
	fmt.Println(removed, ok)
	fmt.Println(sb.String())

	names := []string{"banana", "apple", "pear"}
	prios := []int{3, 2, 4}
	var pq PriorityQueue
	for i := 0; i < len(names); i++ {
		pq.items = append(pq.items, Item{value: names[i], priority: prios[i], index: i})
	}
	heap.Init(&pq)
	heap.Push(&pq, Item{value: "orange", priority: 1})
	idx := 0
	for i := 0; i < pq.Len(); i++ {
		if pq.items[i].value == "orange" {
			idx = i
		}
	}
	pq.items[idx].priority = 5
	heap.Fix(&pq, pq.items[idx].index)
	for pq.Len() > 0 {
		item := heap.Pop(&pq).(Item)
		fmt.Printf(" %d:%s", item.priority, item.value)
	}
	fmt.Println()
	// Output:
	// minimum: 2
	//  2 3 5 8
	// 88 true
	//  6 10 16 20 28 31 48 54 58 63 64 70 74 76 97 99 99 114 115 121 121 125 131 134 135 139 152 152 154 154 159 164 166 171 172 174 192 197 201 203 206 209 212 216 219 220 220 220 222 223 228 233 260 264 282 282 289 290 300 306 310 313 313 317 325 328 343 354 371 374 384 390 391 405 406 415 416 438 446 451 458 459 461 464 469 472 477 478 478 479 490 496 500 502 510 512 520 524 526 540 541 542 543 560 571 586 594 598 598 601 607 607 611 611 618 629 638 638 638 642 650 653 653 654 655 661 666 668 669 680 684 684 685 689 692 694 698 701 704 705 707 711 721 731 734 752 765 770 774 789 795 804 808 813 820 831 833 834 838 839 841 842 846 848 850 850 852 855 856 862 870 875 894 895 896 904 904 906 906 908 918 922 923 943 945 947 950 951 968 969 970 979 982 983 985 992 993 994 5000
	//  5:orange 4:pear 3:banana 2:apple
}
