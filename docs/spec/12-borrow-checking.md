# Spec12. Borrow Checking: When Borrows Begin and End, What They Borrow From, and `from`

Borrow checking answers three questions: how long a borrow lives (2.3); what it borrows from (2.4); and which parameters a function's result borrows from (2.7).
There are no lifetime parameters: the first two questions are computed along the control-flow graph within a function body, and the third is answered by the signature.

## 1. Syntax

```
Signature  = Parameters [ Result ] [ FromClause ] .
FromClause = "from" FromItem { "," FromItem } .
FromItem   = identifier | "*" identifier .
```

`from` is a contextual keyword (`Spec2.1.2`). The identifier is a parameter name or receiver name; `*p` can only be used on pointer parameters and pointer receivers (2.7). `from` cannot be written in function types (`Spec19`), though it can be written on interface methods.

## 2. Rules

### 2.1 Two Kinds of Borrows

- A borrow is a pointer or view pointing to a place. Read-only borrows: `*const T`, `[]const T`; writable borrows: `*T`, `[]T`.
- At any point in time, a place has either one live writable borrow, or any number of live read-only borrows.
  - While a writable borrow is alive, the place cannot be read, written, moved out of, or borrowed again except through that borrow.
  - While a read-only borrow is alive, the place cannot be written, moved out of, or writably borrowed.
- Read-only is deep: everything reached through `*const T` is read-only, including contents of owned `Box`es and `Vec`s.
  The only exception is internally mutable types (`Spec10.1.5`, `Spec10.1.7`).
- A borrow cannot outlive the place it borrows from: there must be no live borrows pointing to a place when it leaves scope, is moved away, is overwritten by assignment, or when its containing container changes structure.

### 2.2 Places and What Counts as Overlapping

A place expression is formed from variable names, field selections `x.f`, dereferences `*p` (including auto-dereferences), and indexing `x[i]`, `m[k]`.

- Two places are **disjoint** if and only if they are visibly distinct syntactically: they are different local variables, or different field paths of the same struct (`x.a` and `x.b.c`).
  Borrowing `x.a` does not prevent using `x.b`.
- Indices are not distinguished: `v[i]` and `v[j]` are treated as overlapping. While a writable borrow of `v[i]` is alive, all elements of `v` are considered writably borrowed.
  To writably borrow two elements at once, use the library (`slices.SplitAt`).
- Borrowing an element of a container (`&v[i]`, `v[lo:hi]`, `&m[k]`, or the element variable of `range`) also read-only borrows the container's **structure**:
  while the borrow is alive, you cannot `append` and assign back, call length-changing methods, or assign to the container as a whole (`Spec21.2.4` is a special case of this).
- A place reached through a pointer or `Box` (`p.f`) borrows that field of the pointed-to object; the pointer variable `p` itself cannot be reassigned during this time.

### 2.3 Lifetime of a Borrow

- A borrow begins when the expression that produces it is evaluated and ends at **its last use**, not at the end of the enclosing block.
- "Using it" includes: reading or writing through it; passing it to a call; using a borrow reborrowed from it; or using a variable, field, or container that stores it (2.9).
- For a variable storing a borrow whose type has a `drop` declaration, the moment it is destroyed also counts as a use (the body of `drop` can see the borrow).
  For types without a `drop` declaration, destruction does not count as a use.
- When a borrow is used again in a later iteration of a loop, it stays alive across the back-edge.
- A borrow of a temporary value lives until the end of the enclosing full statement (`Spec13.1.5`). Taking the address of a temporary (`&T{…}`, `&mk()`) borrows a temporary slot in the current function that becomes invalid when the function ends, so it cannot be returned or stored somewhere longer-lived (heap-allocated objects are written `new(T{…})`).
- **Reborrowing**: obtaining another borrow from a writable borrow `p` (using `p` without `move`: `q := p`, passing `p` to a `*T` parameter; `&p.f`, `p[lo:hi]`) makes `p` unusable while the new borrow is alive, and restores `p` once it ends. Read-only borrows can be copied freely, with all copies usable concurrently.

### 2.4 Origins of a Borrow

The checker tracks an **origin set** for every borrow (and every borrow-carrying value, 2.9): the places it borrows from.

- There are two kinds of origins. **Visible origins**: local variables of the current function, `move` parameters, temporary slots, and their owned parts; for function literals, also those of enclosing functions.
  **Origins brought in by parameters**: objects pointed to by pointer parameters, and borrows carried in parameter values. Locations of the latter kind belong to the caller; the current function only knows they remain valid for the entire call.
- How origins propagate:

  | Expression | Origins of the result |
  |---|---|
  | `&x`, `&x.f`, `x[lo:hi]` (`x` is an owned place or temporary) | `x` (with its path) |
  | `p` (without `move`), `&p.f`, `p[lo:hi]` (`p` is a borrow) | Origins of `p` |
  | Result of calling `f(a, b)` | Union of the origins of the arguments corresponding to the result's declared origin parameters (2.7) |
  | Copying or moving a borrow-carrying value | Travels with the value |
  | Reading a borrow-carrying value through a borrow `b` (copy of `*b`, `b.f`, `b[i]`, or extracted via `Spec14.1.3`, `Spec14.1.4`) | Union of the origin sets **carried** by each origin of `b` |
  | Storing a borrow-carrying value into a variable, field, or container | When the path goes through no borrow, merged into the root variable's origin set (2.9); when through a borrow, see "Writing through a borrow" below |

- **Transitivity.** Using a borrow also uses the borrows carried by the place it borrows. Thus "being alive" is transitive: a value's origins, its origins' origins, and so on
  must all satisfy the rule below. Reading `h.ref` through `p` after `p := &h` requires both `h` and whatever `h.ref` borrows to still be alive.
  `Spec23.2.5` (converting `*T` to `*I` does not require `Owned`) relies on this.
- **Writing through a borrow.** When writing a borrow-carrying value `v` through a borrow `b` (`*b = v`, `b.f = v`, `b[i] = v`, swap assignment, `*b = append(*b, v)`),
  the origins of `v` are merged into the origin set of **every** origin of `b` (following borrows to the end); `b`'s own origin set is unchanged.
  - Where those places are visible in the current function: checked per 2.9, including "a value cannot borrow itself". If `p` may point to `longH` or `shortH` on different paths,
    `p.ref = &x` causes both to borrow `x`.
  - Where those places are brought in by parameters: governed by `Spec15.2.4`. Writing a borrow-carrying value through a writable borrow stored inside a parameter is a compile error there.
- Every origin of a value must outlive the value's last use, and remain borrowed in the original mode (read-only or writable) throughout.
  Otherwise it is a compile error, with a diagnostic identifying which origin, where it ends, and which field or call brought the borrow along.
- Results of `return` may only have origins brought in by the signature's declared origin parameters (2.7). Any visible place in the origins (including borrows of local variables and addresses of `&T{…}` temporaries) is a "borrow does not live long enough" compile error.

### 2.5 Whether a Place Is Writable

Whether `&x` produces a writable or read-only borrow is given in `Spec13.1.6`. Whether a place is writable:

| Writable | Read-only |
|---|---|
| Local variables, `move` parameters, value parameters of copyable types (they are copies) | Value parameters and value receivers of move-only types, and their parts |
| Places reached through `*T`, `[]T`, or `Box` in a writable place | Places reached through `*const T`, `[]const T`, or `Box` in a read-only place |
| Enclosing variables captured by reference and modified in the body | Captures of `move func` (`Spec19.2.4`); loop variables borrowing elements in `range` |

A place currently under a read-only borrow is temporarily read-only; a place currently under a writable borrow is temporarily unusable.

### 2.6 When Borrows in a Call Take Effect

The receiver and arguments of a call (including method calls) are evaluated left to right (`Spec15.2.3`). Borrows produced by these operands—explicit `&x` and `x[:]`,
implicit read-only borrows in argument position (`Spec13.1.5`), and implicit receiver borrows (`Spec13.1.8`)—proceed in two steps:

1. **Reserve**: the place is computed when the operand is evaluated. From then until the call begins, the place may be read and read-only borrowed, but not written, moved out of, or writably borrowed.
2. **Activate**: at the moment all operands have been evaluated and the callee is entered, the borrows take effect. At activation, all borrows within the same call are checked against 2.1
   (`g(v, &v)` is an error, `Spec13.1.4`), including borrows carried inside argument values.

Thus `s.Add(s.Count())` and `v.Insert(len(v), move x)` are valid: the writable borrow of `s` or `v` is reserved first,
`s.Count()` and `len(v)` only read and return values without borrows, and then the writable borrow activates. `b.Write(b.Pending())` (where `Pending` returns a view borrowing from `b`) is invalid:
that read-only view is still alive at activation.

This rule applies only to call operands. A borrow in `p := &x` takes effect immediately.

### 2.7 Which Parameters a Result Borrows From: Elision Rules and `from`

When a function's result carries borrows (its result type does not satisfy `Owned`), the signature must specify which parameters those borrows come from. This set of parameters is the result's **borrow origins**.

- Written explicitly: `func pick(a, b []const byte) Request from a`. Each name after `from` must be a borrow-carrying parameter or receiver
  (its type is a pointer, a view, a borrow-carrying type, or a type parameter without an `Owned` constraint); it cannot be a type pack (`Spec18.3.5`),
  nor a parameter written in interface shorthand (`s Shape`, `Spec23.2.3`; it must be written `s *const Shape` to serve as an origin).
  An `error` parameter may also appear after `from`: the result points to its error object (`errors.As`, `Spec5.1.3`), and the caller's argument remains read-only borrowed while the result is alive.
  `error` satisfies `Owned` and is not a candidate for the elision rules, so a result borrowing from it must write `from`.
- Meaning: for pointer and view parameters, the result borrows from the object they point to (reborrowing); for value parameters and value receivers, the result borrows from the borrows they **carry**,
  and cannot borrow from their own storage (`Spec13.1.3`).
- **`from *p`** (`p` is a pointer parameter or pointer receiver): the result carries the borrows **carried** by `*p`, without borrowing `*p`'s storage—equivalent to `from a` on a value parameter.
  As soon as the call finishes, `p` is released. `func (v *Vec[T]) Pop() ?T from *v`: the popped element carries whatever borrows it originally carried, and `v` is no longer borrowed.
  - On the function-body side, anything in the result whose origin is `*p` can only be:
    1. A value **moved out** of `*p`'s own storage (`Spec15.2.4`), together with all borrows it carries: `move`, swap assignment (`Spec14.1.3`), take-and-write-back (`Spec14.1.4`),
       or `mem.Take(&p.cur)`. This requires `p` to be `*T`.
    2. A copy of a **read-only** borrow carried by `*p`, or a read-only borrow reborrowed through it: `n := it.cur; return &n.val` (`cur` is `?*const node`).
  - Anything reborrowed through a writable borrow that **remains stored** inside `*p` has origin `p`, not `*p`: that writable borrow still resides in the caller's object,
    so the caller could write through it on the next call, leaving two writable borrows alive at once. Reading a writable borrow along a read-only path and reborrowing it as read-only likewise counts as `p`.
  - On the caller side, the result's origins are the origin set **carried** by the place the argument points to ("reading through a borrow" in 2.4); the pointed-to place itself is no longer borrowed.
    This is safe because writable borrows are move-only and cannot be copied, so a moved-out value and anything remaining in `*p` cannot be the same borrow.
- When `from` is omitted, the elision rules apply, taking the first rule that fits:
  1. The result type satisfies `Owned`: no borrow origins.
  2. It is a method, and the receiver carries borrows (a pointer receiver, or a value receiver whose type carries borrows): borrows from the receiver.
  3. There is exactly one borrow-carrying parameter: borrows from it. Callback parameters (parameters of function type, `Spec19.2.2`) cannot be retained and are not candidates. Interface shorthand parameters (`Spec23.2.3`) count among "borrow-carrying parameters" but cannot be selected as an origin:
     if it is the only one, it is a compile error suggesting `*const I`; if it coexists with other borrow-carrying parameters, it triggers "multiple candidates" requiring `from`.
  4. Multiple candidates exist: compile error requiring `from`.
  5. No borrow-carrying parameters exist: the result can only carry borrows that live until process exit—read-only borrows of package-level variables and static tables (`Spec17.2.1`, `Spec17.2.3`).
     Every `return` in the function body is checked accordingly (borrowing anything else is a borrow escape). An `@extern` with such a result has no body to check and is written with `unsafe.Ptr[T]` (`Spec30.3.4`).
- Multiple results share a single set of borrow origins. An `error` result carries no borrows.
- **Function-body side**: the origins of every `return` result must lie within the declared borrow origins (2.4).
- **Caller side**: the result's origins are the origins of the arguments corresponding to those parameters. While the result is alive, the places borrowed by those arguments remain borrowed in the same mode:
  after `p := t.RowMut(i)` (`*Table` receiver), `t` remains writably borrowed for as long as `p` is alive.
- **Borrow origins are part of the signature** (`Spec15.2.5`): function type identity, a method satisfying an interface method (`Spec23.2.4`), and a named function used as a callback (`Spec19.2.2`)
  all require identical borrow origins, with one exception: where `from p` is expected, a function or method with `from *p` may be used (its origins are narrower, so the caller's check under `from p` is strictly more conservative).
  `from` cannot be written in a function type, so its borrow origins can only be those determined by the elision rules;
  a function type whose origins cannot be determined by the elision rules is a compile error.
- Not expressible in v0.1: different results borrowing from different parameters; `from *` in interface methods or function types (receivers have no name in interfaces, and function types cannot write `from`).

```go
func (t *const Table) Row(i int) *const Row         // Rule 2: borrows from t
func parse(b []const byte) (Request, error)         // Rule 3: borrows from b
func (p Parser) Next(b []const byte) Token          // Parser carries no borrows: Rule 3, borrows from b
func longer(a, b []const byte) []const byte         // Error: two candidates, write from a, b
func longer(a, b []const byte) []const byte from a, b
func count(a, b []const byte) int                   // Rule 1: result carries no borrows
func (v *Vec[T]) Pop() ?T from *v                  // Carries borrows carried by v; v is released after the call
func (it *ListIter[T]) Next() ?*const T from *it   // Non-lending iterator (Spec21.2.6)
```

### 2.8 Function Literals

- A literal that captures by reference (`Spec19.2.4`) creates a borrow for each captured path at the point where the literal is evaluated: a read-only borrow if the body only reads it, or a writable borrow if it modifies it.
  These borrows live until the closure's last use: the last use of the variable bound to it; the end of the call when passed directly as a callback argument;
  or the end of the object that retains it when passed to a `move` callback parameter (`Spec15.2.4`).
- The literal's body is checked together with the enclosing function. Captured places belong to the enclosing function, so their lifetimes are visible (2.4).
- Storing a borrow into a captured variable inside the literal's body: if the origin is an outer place, checked per 2.4; if the origin is the literal's own parameter, compile error (`Spec15.2.4`);
  if the origin is the literal's own local variable, "does not live long enough".
- The enclosing function does not know how many times or when the closure will be called, so it computes everything once at the point where the literal is evaluated:
  any borrow that the body may store into a captured variable has its origins merged into that variable's origin set right there.
- `move func` copies or moves captured values into the closure, and the closure value carries whatever borrows those values carried (2.9).
- Exception: for a literal capturing by reference used as the operand of `defer`, the captured borrows are not created at evaluation, but at each return point, where the body is checked as if executed there (`Spec20.2.5`).

### 2.9 Borrow-Carrying Values

- A type carries borrows if: it is a pointer or view; it is a struct, array, container, enum, or `?T` whose field, element, or payload type carries borrows;
  it is a closure type capturing by reference; or it is a type parameter without an `Owned` constraint.
- A borrow-carrying value has only **one** origin set, not tracked per field: after `r := Request{Body: buf[:n], Peer: &conn}`, `r` borrows from both `buf` and `conn`,
  and both remain borrowed as long as `r` is alive.
- Writing a borrow-carrying value into a field or element only grows the origin set; reassigning the entire value replaces it with the new value's origin set.
- A value cannot borrow from itself: storing a borrow of part of `x` into `x` (`s.cur = &s.buf[0]`) is a compile error; use an index instead.
- No annotations are written at type declarations. Diagnostics identify which field brought the borrow: "`req` still borrows `buf` because `Request.Body` is a borrow".

### 2.10 Control Flow

- Borrow checking runs on the function's control-flow graph. Once a borrow is no longer used along a path, the place becomes available again after that point on that path.
- At control-flow joins, a borrow is considered alive if it is alive on any incoming path.
- `await f(args)` in an `async` function is checked as an ordinary call (2.6), with borrows ending when the call completes; suspension points neither end any borrow early nor invalidate narrowing (`Spec27.3.5`).
  Cancellation turns each suspension point into a potential return point where deferred calls are checked per `Spec20.2.5` (`Spec27.3.7`).
- **Path-sensitivity** includes `return`:

  ```go
  func getOrAdd(m *map[string]Node, k string) *Node {
  	if p := &m[k]; p != nil {
  		return p             // on this path the borrow lives past return
  	}
  	m[k] = Node{}            // on this path p is nil, so the borrow has ended: writable
  	return &m[k] ?? panic("unreachable")
  }
  ```

- Deferred calls are checked as if written at each return point (`Spec20.2.5`): deferred borrows take effect there; snapshots taken at `defer` are hidden variables living until the return point, and any borrows they carry stay alive until then.
- Narrowing of optionals (`Spec6`), confirmation of conditional results (`Spec7.1.10`), unavailability after move (`Spec14.1.1`), and borrow checking are computed on the same control-flow graph, without one substituting for another.

### 2.11 Type Parameters

- For a type parameter `T` without an `Owned` constraint, values of `T` are treated as borrow-carrying values (2.9); parameters whose types contain `T` (`x T`, `xs []const T`, `v *Vec[T]`)
  all count as "borrow-carrying parameters" under the elision rules. Thus `func Or[T any](a ?T, d T) T` has two candidates and must write `from a, d` or constrain `[T Owned]`.
- When calling a constraint method in a generic function body, the result's origins are determined by that method's signature in the constraint (`Spec24.2.5`).
- Borrow checking is performed once at the definition site and is not re-run at instantiation. `const` regions that depend on type parameters follow `Spec25.2.2`: viewed conservatively/abstractly at the definition site,
  with their effects on outer variables checked at instantiation.
- On the caller side, the instantiated type is used: if the instantiated result type satisfies `Owned`, the result carries no borrows regardless of the signature's borrow origins.
  After `x := First(nums)` (where `nums` is `Vec[int]`), `x` has no borrow relation to `nums`.

### 2.12 Borrow Flow of Built-in Operations

| Operation | Flow |
|---|---|
| `x = y`, composite literal, `v = append(v, y…)`, `m[k] = y` | Borrows carried by `y` are merged into the LHS place: merged into the root variable if the path goes through no borrow, or per "Writing through a borrow" in 2.4 if it does |
| Swap assignment (`Spec14.1.3`) | Each side merges into the other |
| `copy(dst, src)` | Borrows carried by `src`'s elements are merged into the object pointed to by `dst`. When `dst` and `src` are two distinct parameters of the current function, the element type must satisfy `Owned` (`Spec15.2.4`) |
| `v.Insert(i, y)` and `move` parameters of other methods | Merged into the receiver (`Spec15.2.4`) |
| `range` | Loop variables borrowing elements borrow from the container; iterator loop variables borrow from the iterator (`Spec21.2.6`) |

## 3. Rejected Alternatives

| Alternative | Reason for rejection |
|---|---|
| Lifetime parameters (Rust's `'a`) | Annotations spread from functions into structs, interfaces, and generic constraints, violating the goal of a simpler mental model |
| Borrows live until the end of the enclosing block (lexical lifetimes) | Even the most ordinary sequence `p := &v[0]; use(p); v = append(v, x)` could not be written |
| Track origins per field in borrow-carrying structs | Would require either much more complex inference rules or annotations on declarations |
| Borrows of call arguments take effect immediately upon evaluation | `s.Add(s.Count())` and `v.Insert(len(v), x)` are ubiquitous in Go code and would all have to be split into two statements |
| Defer only the receiver's implicit borrow, making explicit `&x` take effect immediately | Adds a fork in the rules; `add(&s, s.Count())` would have to be split into two statements |
| Have `&x` always take a writable borrow first and downgrade to read-only based on target type | False conflict on `Pair{a: &x, b: &x}` (`Spec13.1.6`) |
| Exclude borrow origins from signatures | Calling through an interface or callback could have the caller check one set of origins while the callee returns another, causing dangling results |
| Merge only into the variable on the LHS on write | `p.ref = &x` stores the borrow into the object `p` points to; recording it on `p` would lose track of the borrow as soon as `p` ends |
| When a value holds multiple writable borrows and the borrowed places carry borrows, merge their origin sets at construction and keep them equal thereafter (invariance, like Rust's `&mut T<'a>`) | Allows more programs (such as the `Ctx.Emit` example in `Spec15.2.4`), but bookkeeping requires merging, diagnostics are hard to read, and merging the borrowed place itself needs extra checks to avoid false "borrows itself" errors. v0.1 uses the stricter rule in `Spec15.2.4`, which can be relaxed later without breaking code |
| Defer checking borrow relationships of type parameters to instantiation | A library function body passes checking, then fails inside the library when a downstream caller passes a different type argument (`Spec24.2.5`) |
| Reject conditional return of borrows in v0.1 (like `getOrAdd`) | Would require adding a dedicated rule just to reject valid code |
| Forbid types with `drop` declarations from containing borrows | Guard/RAII objects with borrows (such as a buffered writer that flushes on destruction) could not be written |
| Always borrow methods from the receiver (requiring `from` if the receiver carries no borrows) | When a value receiver carries no borrows, falling through to the sole borrow-carrying parameter is more natural |
| Default to borrowing from all candidates when multiple exist | Forgetting `from` to narrow it wouldn't error, silently giving callers extra borrow conflicts |
| Special-case only `Pop`/`Remove`/`Take`, default pointer receivers to borrow from `*p`, or invent a keyword (like `from p.carried`) | Special-casing excludes user containers and iterators; defaulting to `*p` would force reborrowing methods (like `RowMut`) to write `from`; `*p` is already clear enough |
| Forbid function literals from storing any borrows into captured variables in v0.1 | Short rule, but common patterns like "remembering the best element while iterating" would have to use indices instead |

## 4. Forward Compatibility

Disallowed in v0.1, can be opened later without breaking existing code:

- Separate origins per result; writing "borrows from what the receiver carries" in interface methods
- Indices the compiler can prove disjoint (constant indices, `i` and `i+1`)
- Tracking origins per field in borrow-carrying values
- Writing `from` in function types
- Annotations for borrow flow between parameters (`Spec15`)
- Invariance: writing borrow-carrying values through a second level of writable borrow (`Spec15.2.4`), checked with the merging rule in Rejected Alternatives above

Fixed at release: the exclusivity rules in 2.1; borrows living until last use; call operand borrows taking effect at call start; the meaning of `from` and the elision rules;
borrow origins being part of signatures; the meaning of `from *p`; transitivity of origins through borrows; merging into the pointed-to place when writing through a borrow.

## 5. Implementation Gaps

There are currently no known implementation gaps. Ending borrows at last use (2.3), ending local variables when leaving blocks, preventing address-of-temporary from escaping (2.3, 2.4), distinguishing slot borrows from pointed-to object borrows (2.1), transitivity of read-only borrows carried by parameters (2.4), reserving call operands and checking aliases by signature (2.6), inner-variable escape checking for function literals (2.8), conditional return of borrows (2.10), elision rules (2.7: requiring `from` for multiple candidates, disallowing interface shorthand parameters as origins, allowing only process-lifetime borrows when no candidates exist, requiring `from` for `error` parameters), `from *p` on user functions and iterators (caller side carries only borrows carried by `*p`; body side may only return what `*p` carries via read-only borrows), definition-site generic borrow checking (2.11), borrow origins on function types (erroring when elision cannot determine them, requiring matching origins when named functions are used as function values), origin matching in interface satisfaction (`Spec23.2.4`), and lifetime checking when inserting borrows into containers through pointers (`push`, `Insert`, `append`, map assignment) are all implemented.
