# Spec21. `range` and Iteration Protocol

`range` can iterate over integers, strings, arrays, slices, `Vec`, maps, and iterators. There are no channels (`Spec26.1.1`); for a library queue to be iterable with `range`, it provides an iterator.
For a user-defined type to be iterable with `range`, it provides an iterator (a type with a `Next() ?E` method); the language makes no special exceptions for any library type.
There is only one difference from Go, and it is loud: while iterating over a container that owns memory, the loop body cannot alter its structure.

## 1. Syntax

```
RangeClause = [ ExpressionList "=" | IdentifierList ":=" ] "range" Expression .
```

## 2. Rules

### 2.1 General Rules

- The expression after `range` is evaluated once before the loop starts.
- Loop variables declared with `:=` are fresh variables on each iteration (same as Go 1.22); the same applies to variables in a three-clause `for i := 0; …; i++` loop.
- Variables may be omitted (`for range x`), or either one may be discarded with `_`.
- The `=` form assigns each iteration's values to existing places.

### 2.2 Iterable Types

| Operand to `range` | First variable | Second variable |
|---|---|---|
| Integer `n` | `0` to `n-1`, same type as `n` (untyped constants take `int`) | Not allowed |
| `string` | Byte index, `int` | `rune` decoded at that position |
| `[N]T`, `[]T`, `[]const T`, `Vec[T]`, and pointers to them | Index, `int` | Element (see 2.3) |
| `map[K]V`, and pointers to it (`Spec10.1.3`) | Key | Value |
| Iterator (see 2.6) | Value returned by `Next()` | Not allowed |

All other types (interfaces, structs, other library types) are compile-time errors.

- Integers: does not execute when `n <= 0`.
- Strings: decoded as UTF-8; invalid bytes yield U+FFFD and advance by 1 byte (same as Go).
- Maps: iteration order is unspecified and may differ from one iteration to the next.

### 2.3 Element Variable

For arrays, slices, `Vec`, and maps, the nature of the element (or value) variable `x` depends on the element type:

| Element type | What `x` is |
|---|---|
| Copyable | A copy taken from the container's current contents at the start of each iteration; it is that iteration's own variable, can be assigned to, and does not affect the container |
| Move-only | A read-only borrow of that element; the borrow ends at the end of that iteration |

- When iterating over an array **value** (not a pointer or slice) with an element variable and a copyable element type, iteration ranges over a copy of the entire array taken upon entering the loop (same as Go).
- To modify elements, use the index-only form: `for i := range v { v[i].n++ }`.

### 2.4 Container Structure Cannot Be Altered During Iteration

**The index-only form** `for i := range v` (for sequences) is equivalent to taking the length once and counting:

```go
n := len(v)
for i := 0; i < n; i++ { … }
```

It does not borrow `v`, and the loop body is unrestricted; if `v` shrinks, `v[i]` out-of-bounds panics as usual.

**Forms with an element variable** `for i, x := range v`, `for _, x := range v`:

- When `v` is a `Vec`, its structure is read-only borrowed for the entire duration of the loop. Inside the loop body (including closures created and called inside the loop body), you cannot:
  assign back the result of `append`, reassign `v`, move `v`, take a writable borrow `&v`, or pass it to a `*Vec[T]` parameter.
- When the element type is copyable, reading and writing elements via indexing is allowed: `v[i] = x * 2`, `v[j].n++`. `x` is a copy, so no borrow pointing into the buffer remains.
- When the element type is move-only, `x` borrows the element, so the loop body cannot write to any element of `v` (the ordinary rule of `Spec12.2.1`).
- When `v` is a slice (view) variable, iteration ranges over the view as it was at the start of the loop; reassigning that variable in the loop body does not affect iteration (same as Go), as the memory it points to is already kept alive by a borrow elsewhere.

**Maps**: regardless of form, the map is read-only borrowed for the entire duration of the loop. Inserting, deleting, assigning to `m[k]`, or reassigning `m` in the loop body are all compile-time errors.
Diagnostic hint: collect the keys to modify first and modify them after the loop, or use a library function (such as `maps.DeleteFunc`).

### 2.5 Relation to Go

Go allows `append` (iterating over the old array) and `delete` during iteration. The same meaning cannot be achieved here: without garbage collection, the old buffer is freed when `append` reallocates.
Therefore, these forms are compile-time errors rather than silently having a different meaning.

### 2.6 Iterators

An **iterator** is a type with a `Next` method of a fixed shape:

```go
func (it *I) Next() ?E      // pointer receiver, no parameters, optional result
```

Returning `nil` signals the end. `E` is the item yielded on each iteration.

The operand to `range` can be an iterator:

| Operand | Meaning |
|---|---|
| Temporary value of type `I`: `range l.Iter()` | The loop owns this iterator and destroys it when the loop ends |
| `move it`, where `it` is a variable of type `I` | Same as above; `it` is transferred to the loop |
| Value of type `*I`: `range &it` | The loop borrows the iterator; after `break`, `it` remains at its current position and can continue to be used |

- The loop is equivalent to repeatedly calling `Next()`: when `nil` is returned, the loop ends; otherwise the inner value is given to the loop variable and the loop body executes.
  `break`, `continue`, and `return` are ordinary jumps with no extra mechanism.
- There can be at most one loop variable, of type `E`; or no variable (`for range it`). v0.1 has no two-variable form:
  to yield both a key and a value, `E` uses a struct.
- The loop variable follows `E`'s type: copyable types are copies; move-only types are owned by that iteration; when `E` is a borrow (`*const T`, `*T`),
  it borrows from the iterator (`Spec13.1.3`), is valid only for that iteration, and must no longer be in use before the next `Next()`.
  When `E` is `*T`, elements can be modified through it.
- An iterator typically carries a borrow of the container (it is a borrow-containing struct, `Spec12.2.9`), so while it is alive the container is borrowed per `Spec12.2.1`:
  modifying that container inside the loop body is a compile-time error. No separate rule is needed for iteration.
- The standard library provides the constraint `iter.Iterator[E]` (`interface { *Next() ?E }`) for writing generic functions that accept any iterator.

**Without `from`, an iterator is lending.** The result of `Next()` borrows from `*it`'s storage by the elision rules (`Spec12.2.7`), not from the container behind the iterator. Thus, when `E` is a borrow:

- `x` obtained in one iteration cannot be kept to the next iteration: it cannot be stored in a variable outside the loop or collected into a `Vec[*const T]`;
- Two elements cannot be held simultaneously (comparing adjacent elements, sliding windows).

**An iterator with `from *it` is non-lending.** `func (it *I) Next() ?E from *it`: the result carries the borrow **carried by** the iterator (its borrow of the container),
without borrowing the iterator itself (`Spec12.2.7`). Elements obtained this way can be kept to the next iteration, collected into `Vec[*const T]`, and held two at a time for comparison.
The callee-side conditions are in `Spec12.2.7`: what is returned can only be a read-only borrow carried by the iterator (or a read-only borrow reborrowed from it), or a value moved out of the iterator.
Thus, read-only iterators are easily written as non-lending; an iterator yielding `*T` must move the writable borrow out of itself (e.g., `mem.Take(&it.cur)`).

In generic code, `iter.Iterator[E]`'s `Next` is lending by the elision rules, and non-lending iterators also satisfy it (`Spec12.2.7`: an implementation's source may be narrower).
The function body is checked as lending: when `E` lacks an `Owned` constraint, it is treated as "possibly borrowing from the iterator" (`Spec24.2.5`), so collecting functions still need to write `E Owned`.

This is the only way to make user-defined types iterable:

```go
type ListIter[T any] struct{ cur ?*const node[T] }

func (l *const List[T]) Iter() ListIter[T] { return ListIter[T]{cur: l.first()} }

func (it *ListIter[T]) Next() ?*const T from *it {   // non-lending: cur is a read-only borrow, copied out and reborrowed
	n := it.cur
	if n == nil {
		return nil
	}
	it.cur = n.next()
	return &n.val
}

for x := range l.Iter() { … }               // x is *const T, can be kept to the next iteration

func Collect[E Copy & Owned, I iter.Iterator[E]](move it I) Vec[E] {   // Owned: x must survive past the next Next()
	var out Vec[E]
	for x := range &it {
		out = append(out, x)
	}
	return out
}
```

The standard library's own containers take the same route; the compiler recognizes no library container types. Function values cannot be iterated with `range`.

Trade-off: when traversing recursive structures such as trees, an iterator must maintain an explicit stack, which is less direct than callback-based traversal; iterators without `from *it` are lending.

## 3. Examples

```go
for i := range v {            // index only: loop body can freely modify v
	if v[i] < 0 {
		v[i] = 0
	}
}

for i, x := range v {         // with element variable: can write elements, cannot change length
	v[i] = x * 2
	v = append(v, x)          // Error: cannot alter v's structure during iteration
}

for k := range m {
	delete(m, k)              // Error: use maps.DeleteFunc(&m, pred)
}

for e := range maps.IterMut(&m) {     // iterator yields {Key K; Val *V}, values can be modified
	*e.Val += 1
}
```

## 4. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Follow Go: allow `append` and `delete` during iteration (or have the runtime retain the old buffer) | Without garbage collection, after `append` reallocates, the loop would read a freed buffer (heap use-after-free); retaining the old buffer in the runtime would introduce implicit reference-counting overhead |
| Have every form of `range` read-only borrow the whole container, forbidding even `v[i] = x` in the loop body | Shortest rule, but `for i := range v { v[i] = … }` is one of the most common patterns, and the index-only form does not need a borrow at all |
| Callback-based iteration: iterator function calls `yield` (Go 1.23's range-over-func) | High mental overhead—the loop body becomes a closure, `break` and `return` must be translated into `yield`'s return value, and the iterator function must obey "do not call again after `false`". It also requires function values to accept callback parameters; removing it greatly simplifies `Spec19` as well |
| Defer non-lending iterators (`from *it`) until later | Standard library and user containers would solidify around lending iterators, forcing workarounds with indices or handles |
| Have the compiler recognize standard library container types | User-written containers would not benefit; the boundary between language and library would be blurred |
| Allow `E` without `Owned` in generic functions to survive past the next `Next()` | Generic bodies are checked once at definition. Instantiating with an iterator that reuses an internal buffer on each `Next()` and returns a view into it would leave all collected views dangling |

## 5. Forward Compatibility

Forbidden in v0.1, can be relaxed later without breaking existing code:

- Deleting the current key while iterating over a map
- Changing the length of a `Vec` during iteration without reallocating
- Directly using `range` on a user type that implements a conventional method (omitting `.Iter()`)
- Writing "non-lending" in generic constraints (`from *` in interface methods); two-variable iterators

Frozen upon release:

- Fresh loop variables per iteration
- Copyable element variables are copies; move-only ones are read-only borrows
- The index-only form does not borrow the container
- The `Next() ?E` shape of iterators; without `from`, its result borrows from the iterator

## 6. Implementation Gaps

There are currently no known implementation gaps. `container/list`'s `List` is an ordinary library type (`Spec10.1.8`) iterated via its iterator `l.All()` (2.6), and the compiler no longer special-cases it.
