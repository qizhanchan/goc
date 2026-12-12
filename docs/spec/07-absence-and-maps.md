# Spec7. Expressing Absence, Zero Values, and Map Access

There is only one general way to express "absent": `?T`. Among Go's built-in constructs that "return an extra `bool`", only map indexing is retained, and only when the value type is copyable and has a zero value—where its meaning is identical to Go's. Zero values no longer exist for every type; this document lists which types have zero values, and specifies the full rules for map indexing split by syntactic position into read, write, lookup, comma-ok, and error-path results.

## 1. Rules

### 1.1 Ways to Express Absence

| Situation | Idiom | Reference |
|---|---|---|
| A value may be absent | `?T`, with `nil` when absent | `Spec6` |
| An operation may fail and needs to explain why | Include `error` in results (`nil` on success); write `_` for other results on failure | `Spec5.1`, `1.10` |
| A key may be absent in a map | `&m[k]` yields `?*V`; `v, ok := m[k]`; direct read yields zero value | `1.4`–`1.8` |
| A type assertion may fail | `x.(?P)` | `Spec23.2.8` |
| A container is empty | Zero value of `Vec`, `map`, `string`, or view is empty; check with `len(x) == 0` | `1.2` |
| Program bug (index out of bounds, failed `x.(P)`, divide by zero) | Panic | `Spec22` |

- `nil` belongs solely to `?T` and `error`. Writing `x == nil`, `x != nil`, or `x = nil` on any other type is a compile error, including pointers, `Box`, `Vec`, views, maps, function values, and dynamic interfaces.
- Fate of Go's built-in forms whose second result is `bool`:

  | Go Form | Here |
  |---|---|
  | `v, ok := m[k]` | Retained, with conditions (`1.8`) |
  | `v, ok := x.(T)` | Compile error; write `x.(?T)` |
  | `v, ok := <-c` | Compile error: no channels (`Spec26.1.1`) |
  | `for v, ok := range …` | Does not exist in Go either |

### 1.2 Zero Values

A type has a zero value if `var x T` can be used without an initializer. Not every type has one:

| Type | Zero Value |
|---|---|
| `bool`, integers, floats, `string` | Yes: `false`, `0`, `""` |
| `?T` (any `T`) | Yes: `nil` |
| `error` | Yes: `nil` |
| `Vec[T]`, `map[K]V` (any `T`, `K`, `V`) | Yes: empty, no allocation, directly writable |
| `[]T`, `[]const T` | Yes: empty view |
| `[N]T` | Yes iff `T` has one |
| Struct | Yes iff all fields (including embedded) have one |
| Type with a `drop` declaration (`Spec16.2.5`) | No |
| `enum` | Yes iff it has a `default` variant whose payload has a zero value (`Spec8.2.2`) |
| `*T`, `*const T`, `Box[T]` | No |
| `*I`, `*const I`, `Box[I]` | No |
| Function types | No |
| `unsafe.Ptr[T]` | Yes: null pointer |
| `cell.Cell[T]`, `cell.RefCell[T]`, `unsafe.Cell[T]` | Yes iff `T` has one |
| Types in `sync/atomic` | Yes |
| `sync.Mutex[T]`, `rc.Rc[T]`, `rc.Weak[T]` | No (`Spec10.1.5`) |
| Named type `type N U` | Follows `U` |
| Type parameter `T` | Yes iff constrained by `Zero` (`Spec24.2.3`) |

Types satisfying this table satisfy the `Zero` constraint. Places in the language that require a zero value:

- Reading `var x T` without an initializer (declaring without an initializer, assigning first, and then reading is allowed, checked by definite assignment);
- Omitted fields in struct literals and omitted elements in array literals;
- Elements of `make(Vec[T], n)` when `n > 0`;
- Named results returned without assignment (not required when the result list ends in `error`; see `1.10`);
- Take-and-write-back (`Spec14.1.4`);
- Map reads, mutating writes, and value-binding comma-ok (`1.5`, `1.7`, `1.8`).

### 1.3 `map` Types

- `map[K]V` owns its keys and values and is move-only. Its zero value is an empty map that can be written to directly; there is no `nil` map.
- `K` must satisfy `comparable` and `Copy`. `V` may be any type, including move-only types and types without zero values.
- Creation: `map[K]V{}`, `map[K]V{k1: v1, …}`, `make(map[K]V)`, `make(map[K]V, n)` (`n` is a capacity hint). Duplicate constant keys in a literal are a compile error (same as Go).
- `len(m)` is the number of keys.
- `delete(m, k)` removes key `k` and its value (the value is destroyed); does nothing if the key is absent. Requires `m` to be writable. To take the value out instead of destroying it, use the predeclared method `m.Take(k)`, which returns `?V` (`Spec10.1.2`).
- Floating-point NaN as key: each insertion creates a new entry, cannot be looked up, and cannot be deleted (same as Go).
- For iteration, see `Spec21.2.2`, `Spec21.2.4`.

### 1.4 Three Positions of Map Index Expressions

The meaning of `m[k]` (`m` is a map) is determined by its syntactic position. Checked in the following order, taking the first match:

| Position | Criterion | Rule |
|---|---|---|
| **comma-ok** | Right-hand side of one of the forms listed in `1.8` | `1.8` |
| **lookup** | Direct operand of unary `&` with nothing in between: `&m[k]` | `1.6` |
| **write** | Root of a place expression on the left-hand side of assignment, compound assignment, `++`, or `--`: `m[k] = v`, `m[k].f = v`, `m[k][i] += 1` | `1.7` |
| **read** | All other positions | `1.5` |

"Root" means the `m[k]` remaining after stripping all trailing `.f` and `[i]` from a place expression. If the path passes through a pointer, `Box`, or another method call along the way, it does not count: in that case what is modified is not the map element itself, so `m[k]` is a read.

In all three positions, `k` is evaluated once and is not consumed.

Using `m[k]` as the root of a receiver for a pointer-receiver (`*T`) method call (`m[k].Inc()`, `m[k].f.Reset()`) is a compile error; diagnostics suggest looking up first: `if p := &m[k]; p != nil { p.Inc() }`. Value-receiver and `*const T`-receiver methods remain reads as usual.

### 1.5 Read

- Requires `V` to have a zero value. Yields the element if the key exists, or the zero value of `V` if absent; does not insert, and the map is unchanged.
- `V` is copyable: yields a copy.
- `V` is move-only: `m[k]` is a place that cannot be moved out of (`Spec14.1.1`) and may only appear where borrowed—passed to a value or `*const` parameter, reading its fields, as operand of `len` or `range`, or calling a value-receiver or `*const`-receiver method. When the key is absent, the borrow refers to a temporary zero value that lives until the end of the statement. `x := m[k]` is a move-out and is a compile error.
- `V` has no zero value: compile error; diagnostics suggest `&m[k]`.
- Requires only that `m` be readable: works through `*const map[K]V` and value parameters.

### 1.6 Lookup: `&m[k]`

- Result is a nullable borrow: `?*V` when `m` is a writable place, and `?*const V` when reachable only through a read-only path (`*const map`, value parameter, read-only borrow).
- Points to the element if the key exists, or `nil` if absent; does not insert.
- Available for any `V`, serving as the way to access move-only values or values without zero values.
- While the borrow exists, the map is borrowed (`Spec12.2.1`): while `?*V` exists, the map can be neither read nor written; while `?*const V` exists, it cannot be written.
- When the operand of `&` is longer than `m[k]` (`&m[k].f`, `&m[k][i]`), it is a compile error: first do `p := &m[k]`, narrow it, and then take `&p.f`.

### 1.7 Write

Requires `m` to be a writable place (a map passed as a value parameter is a read-only borrow and cannot be written; `Spec13.1.2`).

| Form | When Key Is Absent | Requirement on `V` |
|---|---|---|
| `m[k] = v` (whole-element assignment) | Inserts | None |
| `m[k] op= x`, `m[k]++`, `m[k]--` | Inserts zero value first, then modifies | Has zero value |
| `m[k].f = x`, `m[k][i] = x`, and their compound assignment forms | Inserts zero value first, then modifies | Has zero value |
| Take-and-write-back `m[k] = f(m[k])` (`Spec14.1.4`) | Inserts zero value first, then modifies | Has zero value |

- Using the latter three forms when `V` has no zero value is a compile error. Diagnostics suggest whole-element assignment or looking up with `&m[k]` before modifying.
- When whole-element assignment overwrites an existing value, the old value is destroyed.
- Evaluation order: `k` and the right-hand operands are evaluated first; then lookup or insertion occurs; finally the modification happens. Thus, if the right-hand side panics, the map is unchanged (same as Go).
- Map elements cannot be places in swap assignments (`Spec14.1.3`).

### 1.8 comma-ok

There are only these three forms, with exactly one map index expression on the right and exactly two operands on the left:

```
v, ok := m[k]
v, ok  = m[k]
var v, ok = m[k]
```

They may serve as the simple statement of `if`, `switch`, or `for` (`if v, ok := m[k]; ok { … }`).

- `ok` has type `bool`: `true` if the key exists. Does not insert; requires only that `m` be readable.
- When `v`'s position is not `_`, `V` must be copyable and have a zero value: `v` receives a copy of the element if present, or the zero value if absent.
- When `V` is move-only or has no zero value, the first position may only be `_`: `_, ok := m[k]` works for any `V`. Otherwise it is a compile error, with diagnostics suggesting `&m[k]`.
- Cannot appear elsewhere: `return m[k]` (two results) or `f(m[k])` (two arguments) is a compile error (same as Go).
- Having another expression on the right (array, slice, or `Vec` indexing, or type assertion) with two operands on the left is a compile error.
- This form does not establish narrowing (`Spec6`): `ok` being true does not change any variable's type.

### 1.9 Library Conventions

This is not a language rule, but a convention followed by the standard library and `goc vet`:

- When a function's result "may be absent", return `?T`, not `(T, bool)`.
- When failure needs a reason, return `(T, error)`.
- `(T, bool)` is reserved for cases where the second result is not presence/absence (such as `(sum, carry)`).
- Existing Go-derived APIs that use a sentinel value for absence (`strings.Index` returning `-1`) may keep that convention.

### 1.10 Results on the Error Path

Go's `(T, error)` fills the error path with zero values: `return nil, err`. Here `Box[T]`, pointers, and types with `drop` have no zero value (`1.2`), leaving no value to supply on error. Rule: **omit the value on the error path, and the caller cannot use it until confirming no error occurred.**

```
ReturnStmt    = "return" [ ReturnOperand { "," ReturnOperand } ] .
ReturnOperand = Expression | "_" .
```

Below, "error-bearing result list" means a result list whose last result has type `error` and which has at least one preceding result.

**Callee side.**

- In an error-bearing result list, operands of `return` other than the last may be written `_`, meaning that result is omitted: `return _, err`, `return _, _, err`. Writing `_` in `return` elsewhere is a compile error.
- For a result whose type has a zero value, `_` means the zero value: for `(int, error)`, `return _, err` equals `return 0, err`. For a result whose type has no zero value, `_` means it **has no value**. A type parameter without a `Zero` constraint is checked as having no zero value; when instantiated with a type that has a zero value, it yields the zero value.
- When any result has no value, the `error` result must not be `nil`. This is checked when the function actually returns (after deferred calls finish, as they may modify a named `error` result, `Spec20.2.6`), panicking if violated (`"result omitted but error is nil"`). The compiler omits the check when it can prove it is non-nil, as in the most common `if err != nil { return _, err }`.
- Named results: an operandless `return` treats any named result not assigned on the path as if `_` had been written.
- A named result without a value cannot be read, borrowed, or moved by deferred calls: deferred calls are checked at every return point (`Spec20.2.5`), and at `return _, err` it is unassigned. Whole-value assignment to it is allowed.

**Caller side.** In an error-bearing result list, any result whose type has no zero value is called a **conditional result** (based on the type seen at the call site; type parameters without a `Zero` constraint also count). It has a value only when the `error` result is `nil`.

- Conditional results can only be received by:
  1. Binding to local variables or `_` via `:=`, `=`, or `var … =`, with the same statement binding the `error` result to a local variable. When a conditional result is bound to a variable, the `error` result cannot be `_`.
  2. Forwarding as `return f(…)`, where the enclosing function has the same result list types.
  3. Using the entire call as an expression statement or `defer` operand: the results are discarded (present values are destroyed as usual).

  All other uses are compile errors: assigning directly to fields, indices, or package-level variables, or passing as multi-value arguments (`g(f())`).
- After binding, the conditional result variable `v` is **unconfirmed**, and the `error` variable `err` bound in the same statement is its witness. An unconfirmed `v` cannot be used: it cannot be read, borrowed, moved, have fields selected, or have methods called. It may be whole-value assigned, after which it becomes an ordinary variable.
- **Confirmation.** At a program point, `v` is confirmed if and only if every path reaching that point since the binding, and before `err` is reassigned or mutably borrowed, has passed through a place where `err == nil` holds. What counts as holding uses the condition table of `Spec6.2.4`: `err == nil` true, `err != nil` false, and combinations via `!`, `&&`, `||`; early exits need no separate rule. Storing the comparison result into a variable before testing does not count.
- Once confirmed, `v` is an ordinary assigned variable, and subsequent assignments to `err` do not affect it. If `err` is reassigned before `v` is confirmed, `v` can never be confirmed.
- Destruction: whether `v` holds a value is recorded as a flag upon call return, and upon leaving scope it is destroyed according to the flag (`Spec16.2.2`), regardless of later values of `err`.

```go
func Open(name string) (File, error) {
	fd, e := openRaw(name)
	if e != 0 {
		return _, pathErr("open", name, e)   // File has no zero value: omitted
	}
	return File{fd: fd}, nil
}

f, err := os.Open(path)
n := f.Fd()               // Error: f is not yet confirmed; check err first
if err != nil {
	return _, err
}
defer f.Close()           // Only paths with err == nil reach here: f is confirmed

g, _ := os.Open(path)     // Error: error for a conditional result cannot be discarded
```

Code written identically to Go (`v, err := f()` followed by `if err != nil { return … }`) has the exact same meaning; the additions are two compile errors: using before checking, and discarding the error. Functions whose result types have zero values (`(int, error)`, `(string, error)`, `(Vec[byte], error)`) are unaffected by the caller-side rules; after `n, err := r.Read(buf)`, `n` can be used regardless of `err`.

## 2. Examples

```go
counts := map[string]int{}
counts[w]++                         // Write: inserts 0 if absent
if n, ok := counts[w]; ok { … }     // comma-ok: int is copyable and has zero value
total := counts["a"] + counts["b"]  // Read: 0 if absent, does not insert

groups := map[string]Vec[int]{}
groups[k] = append(groups[k], x)    // Take-and-write-back: Vec has zero value
n := len(groups[k])                 // Read: borrows, or borrows temporary empty Vec if absent
g := groups[k]                      // Error: moving out of map element; use &groups[k]

nodes := map[string]Box[Node]{}
nodes[k] = new(Node{})              // Whole-element assignment: any V
if n := &nodes[k]; n != nil {       // Lookup: ?*Box[Node], mutable after narrowing
	n.visits++
}
_, seen := nodes[k]                 // Presence check only: any V
x := nodes[k].visits                // Error: Box[Node] has no zero value; use &nodes[k]
nodes[k].visits++                   // Error: same as above

func lookup(m *const map[string]int, k string) ?int {
	if p := &m[k]; p != nil {       // Auto-dereference through pointer (Spec10.1.3); ?*const int
		return *p
	}
	return nil
}
```

## 3. Differences from Go

| Form | Go | Here |
|---|---|---|
| `v, ok := m[k]` | Any `V` | Same meaning when `V` is copyable and has a zero value; otherwise compile error (`1.8`) |
| `v := m[k]`, `m[k]++`, `m[k] = append(m[k], x)` | Zero value if absent | Same meaning; compile error when `V` has no zero value (`1.5`, `1.7`) |
| `m[k].f = x` | Compile error (unaddressable) | Allowed; inserts zero value first if absent (`1.7`) |
| `m[k].M()`, `M` has pointer receiver | Compile error (unaddressable) | Compile error (`1.4`) |
| `return nil, err` (result is pointer) | Allowed | `nil` belongs only to `?T` and `error`: write `return _, err` (`1.10`) |
| Using `v` after `v, err := f()` without checking `err` (`v` is pointer) | Allowed, may dereference null | Compile error (`1.10`) |
| `v, _ := f()` (`v` is pointer) | Allowed | Compile error (`1.10`) |
| `&m[k]` | Compile error | Lookup, yielding `?*V` (`1.6`) |
| `var m map[K]V; m[k] = v` | Panics (writing to `nil` map) | Allowed; zero value is empty map (`1.3`) |
| `m == nil` | Allowed | Compile error; write `len(m) == 0` (`1.1`) |
| `v, ok := x.(T)` | Allowed | Compile error (`1.1`) |
| `var p *T`, `var f func()` used without assignment | Yields `nil` | Compile error: no zero value (`1.2`) |

Every difference is either a compile error, or a case that panics in Go and runs here; there is no case where the same syntax produces different results.

## 4. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Have all `m[k]` reads yield `?V` (Swift's approach) | `m[k]++`, `m[k] = append(m[k], x)`, and using `map[K]bool` as a set (`if seen[k]`) are Go's most common map idioms and would all break |
| Remove map comma-ok to match type assertions | Type-assertion comma-ok was removed because `v` has no value on failure; map comma-ok has no such problem when `V` is copyable with a zero value, has identical semantics to Go, and is one of the most common idioms in ported Go code |
| Allow comma-ok for any `V`, using an "invalid value" when `V` has no zero value | `v, ok := m[k]` (with `V = Box[int]`) would yield a null `Box` when absent, segfaulting on dereference |
| Panic on reading an absent key when `V` has no zero value (Rust indexing) | Defers a compile-time-catchable bug to runtime; prohibiting it now allows relaxing it later without breaking existing code |
| Treat `&m[k].f` as a write: insert zero value first, yielding `*F` | `&m[k]` does not insert and yields a nullable borrow; adding `.f` would flip it to inserting and yielding a non-nullable borrow—opposite semantics differing by one field |
| Panic instead of inserting when writing to an absent key | Same form, different meaning from Go's `m[k]++` and `m[k] = v` |
| Treat `m[k].M()` (`M` has pointer receiver) as a write that inserts a zero value | `Spec13.1.8` defines such calls as implicit `&`, whereas explicit `&m[k]` is a non-inserting lookup: one would insert and the other wouldn't, differing only by an implicit sigil, and the call site wouldn't show `len(m)` changing. Go already disallows this, so prohibiting it has zero porting cost |
| Require only `comparable` on map keys, not `Copy` | With move-only keys, routine lookup and iteration patterns frequently trigger move conflicts |
| Fabricate a dummy value on the error path: `return File{fd: -1}, err` | `Spec16.2.5` denies zero values to types with `drop` specifically so "unconstructed values" cannot exist; dummy values would bring them back and force `drop` to recognize them |
| Write all results without zero values as `(?T, error)` | Callers would have to narrow `v` after already checking `err`, checking the exact same condition twice |
| Replace `(T, error)` with an enum like `Result[T]` | See `Spec8.4` |
| Allow using conditional results without checking the error, panicking if absent | Defers a compile-time-catchable bug to runtime and adds a runtime check to every use |

## 5. Forward Compatibility

Prohibited in v0.1, can be relaxed later without breaking existing code:

- Longer address-of forms like `&m[k].f` (deciding whether they insert if relaxed)
- Maps with move-only key types
- Reading and mutating writes when `V` has no zero value (e.g., defined to panic)
- comma-ok for move-only `V` or `V` without a zero value (e.g., making `v` a borrow)
- Type assertion comma-ok form
- Passing conditional results directly as multi-value arguments (`must(os.Open(p))`) or storing into fields; additional confirming conditions (`errors.Is`, etc.)
- Calling pointer-receiver methods on map elements

Fixed upon release:

- `nil` belongs only to `?T` and `error`
- Which types in `1.2` have zero values (future changes can only change "no" to "yes")
- Reads do not insert, writes insert; `&m[k]` does not insert and yields a nullable borrow
- Meaning of `v, ok := m[k]` when `V` is copyable and has a zero value
- Meaning of `_` in `return`; conditional results cannot be used before confirmation

## 6. Implementation Gaps

There are currently no known implementation gaps. `var v, ok = m[k]` and `var v, err = f()` (any number of names) declaring all-new variables and erroring on redeclaration (1.8), operandless `return` treating uninitialized zero-less named results across all paths as `_` and checking `error != nil` on return while erroring on partial-path initialization (1.10), prohibiting deferred calls from using named results left empty by `return _, err` or reading unconfirmed conditional results at return points (1.10, `Spec20.2.5`), prohibiting closures from capturing unconfirmed conditional results, confirmation facts from `switch` branches and `for` conditions, and checking conditional results in generic functions at definition site for type parameters without a `Zero` constraint are all implemented. Imported C/C++ pointers are `unsafe.Ptr` (`Spec32.2.2`), only `?T` and `error` can be compared with `nil` (1.1), and raw pointers use `p.IsNil()`.
