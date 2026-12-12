package errors_test

import (
	"errors"
	"fmt"
)

type NotFound struct {
	Name string
}

func (e *NotFound) Error() string { return "not found: " + e.Name }

type Other struct {
	Code int
}

func (e *Other) Error() string { return fmt.Sprintf("other %d", e.Code) }

var ErrA = errors.New("a failed")
var ErrB = errors.New("b failed")

func Example() {
	fmt.Println(ErrA, errors.ErrUnsupported)
	w := fmt.Errorf("op: %w", ErrA)
	fmt.Println(w, errors.Is(w, ErrA), errors.Is(w, ErrB), errors.Unwrap(w) == ErrA, errors.Unwrap(ErrA) == nil)
	fmt.Println(errors.Is(nil, nil), errors.Is(nil, ErrA), errors.Is(ErrA, nil))
	fmt.Println(errors.Is(fmt.Errorf("x: %w", errors.ErrUnsupported), errors.ErrUnsupported))

	j := errors.Join(ErrA, nil, w)
	fmt.Println(j)
	fmt.Println(errors.Is(j, ErrA), errors.Is(j, ErrB), errors.Unwrap(j) == nil)
	fmt.Println(errors.Join(nil, nil) == nil)
	j2 := fmt.Errorf("outer: %w", errors.Join(ErrB, errors.Join(ErrA)))
	fmt.Println(j2)
	fmt.Println(errors.Is(j2, ErrA), errors.Is(j2, ErrB))

	var nf error = &NotFound{Name: "k"}
	wn := fmt.Errorf("lookup: %w", nf)
	var p *NotFound
	if errors.As(wn, &p) {
		fmt.Println("As:", p.Name)
	}
	var po *Other
	if errors.As(wn, &po) {
		fmt.Println("As other:", po.Code)
	} else {
		fmt.Println("As other: none")
	}
	jn := errors.Join(ErrA, &Other{Code: 3}, nf)
	if o, ok := errors.AsType[*Other](jn); ok {
		fmt.Println("AsType:", o.Code)
	}
	if o, ok := errors.AsType[*NotFound](jn); ok {
		fmt.Println("AsType:", o.Name)
	}
	if _, ok := errors.AsType[*NotFound](ErrA); !ok {
		fmt.Println("AsType: none")
	}
	// Output:
	// a failed unsupported operation
	// op: a failed true false true true
	// true false false
	// true
	// a failed
	// op: a failed
	// true false true
	// true
	// outer: b failed
	// a failed
	// true true
	// As: k
	// As other: none
	// AsType: 3
	// AsType: k
	// AsType: none
}
