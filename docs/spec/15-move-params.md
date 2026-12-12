# Spec15. `move` Parameters and Where Borrows Can Flow Through Parameters

`move x T` has a single meaning: **this argument is handed over to the callee and will not be returned.** For move-only types, this is a move; for borrow-carrying types,
this allows a method to retain the borrow inside its receiver (2.4). For types that are both copyable and borrow-free (`int`, `string`, plain structs),
a value parameter is already the function's own copy (`Spec13.1.2`), so `move` changes nothing and has no effect, and `goc vet` warns that it is redundant.
This specification also lists everywhere a borrow entering through a parameter can go, since `move` parameters are the sole exit for retaining them.

## 1. Syntax

```
ParameterDecl = [ "move" ] [ IdentifierList ] Type
              | [ IdentifierList ] "..." Type .
Receiver      = "(" [ "move" ] [ identifier ] Type ")" .
```

- `move` applies to all names in its group: `move a, b Vec[int]` makes both `move`.
- Names may be omitted in function types and interface methods: `func(move Vec[int])`.
- Cannot be combined with `...` (`Spec18.2.6`). Cannot be used on results. For use on receivers, see 2.6.
- `var` can no longer appear in parameter lists.

## 2. Rules

### 2.1 A `move` Parameter Is the Function's Own Variable

`x` in `move x T` is a local variable of the function initialized to the argument: it can be assigned to, mutated, writably borrowed, moved out of, and partially moved out of (`Spec14.1.1`);
if it has not been moved away when the function ends, it is destructed there.

### 2.2 Meaning by Parameter Type

| Parameter type | `x T` (`Spec13.1.2`) | `move x T` |
|---|---|---|
| Copyable, borrow-free (satisfies `Copy` and `Owned`): numbers, `bool`, `string`, `error`, structs and arrays composed of them | Copy | Copy, same as a value parameter; `goc vet` warns about redundant `move` |
| Copyable, borrow-carrying: `*const T`, `[]const T`, structs containing them | Copy; borrows it carries are released when the call ends | Copy; borrows it carries may be retained (2.4); allowed only on methods |
| Exclusive borrow: `*T`, `[]T`, structs containing them | Reborrowed for the duration of the call, released when the call ends | Hands over the borrow, allowing it to be retained (2.4); allowed only on methods |
| Move-only: `Vec[T]`, `Box[T]`, `map`, structs containing them | Read-only borrow | **Moved** in; invalidates the caller's variable |
| Type parameter `T` | By constraints (`Spec24.2.4`) | Allowed; redundant when constraints guarantee both `Copy` and `Owned`, warned by `goc vet` |

- Rows 2 and 3 say "allowed only on methods": only methods have a receiver in which to store borrows (2.4). Writing `move` on these two categories in ordinary functions, function literals, or function types
  is redundant and a compile error.
- When a generic function is instantiated with a copyable, borrow-free type, a `move` parameter behaves identically to a value parameter.
- Why row 1 is not a compile error: whether a type is copyable is derived from its fields (`Spec11.1.2`). An upstream package changing a move-only type to copyable
  is a relaxation; downstream declarations writing `move x T` should not fail to compile because of it. Rows 2 and 3 are unaffected: whether a type carries borrows
  and whether a declaration is a method or an ordinary function are decided by the declaration's author.

### 2.3 Call Sites

Arguments follow the rules of `Spec14.1.1`:

| Argument | Syntax | Afterward |
|---|---|---|
| Move-only named place | `f(move x)`; `x` must be a movable place | `x` is unusable until reassigned |
| Variable of exclusive borrow type (`*T`, `[]T`) | `r.M(move p)` | `p` is unusable; the place it borrows remains writably borrowed for the duration in 2.4 |
| Temporary | `f(mkItem())`, `r.M(&buf)` | — |
| Copyable value | `r.M(p)` | Caller's variable remains usable |
| Callback parameter, or local variable bound to a function literal (`Spec19.2.2`) | `r.M(move f)` | `f` is unusable: function values are exclusive and cannot be called after handing them over |

- Passing a move-only named place to a `move` parameter without writing `move`: compile error with diagnostic "`f` takes ownership of `x`: write `move x`".
- Moving out happens when that argument is evaluated, and arguments are evaluated left to right: `f(len(v), move v)` is valid, while `f(move v, len(v))` is a use of a moved value.
- After the call, the `move`d variable is unusable regardless of whether the function actually consumes it.

### 2.4 Where Borrows Entering Through Parameters Can Go

**A parameter's own storage**: the object `*p` pointed to by parameter `p` (for a value parameter, the parameter itself), together with its owned parts: fields, array elements, objects inside `Box`, and container elements.
It does not follow pointers or views stored inside it: if `p.a` has type `*Holder`, the field `p.a` belongs to `p`'s own storage, while `*p.a` does not.

A borrow received by a function (either the parameter itself is a pointer or view, or the parameter's value carries pointers or views) can go to only five destinations:

1. **Used during the call**, and released when the call ends.
2. **Into the result**: which parameters the result borrows from is determined by the signature (`Spec12.2.7`: elision rules or `from`).
3. **Kept in the receiver**: only methods can do this, only for borrows carried by `move` parameters, and only stored into the receiver's own storage.
4. **Passed to another call**, where the same five destinations apply.
5. **Stored back into the same parameter it came from**: a value read out of the object pointed to by parameter `p` (along with the borrows it carries) may be written back into another location in `p`'s own storage.
   `s[i], s[j] = s[j], s[i]` (`s` is a `[]T` parameter) and `p.a = p.b` both belong to this case: the borrow never leaves the object it originally resided in.
   This rule applies to borrows **carried** by the object; a borrow pointing to `*p`'s own storage cannot be stored back into it (`Spec12.2.9`: a field cannot borrow another field of the same struct).

Anything else is a compile error, reported in the callee's body:

- Storing a borrow carried by a non-`move` parameter into the receiver;
- Storing a borrow carried by one parameter into the object pointed to by **another** parameter (including `*p = x`, `*v = append(*v, x)`, and swap assignment);
- Storing a borrow carried by a parameter into a variable captured by a function literal or into a package-level variable;
- **Writing any borrow-carrying value through a writable borrow stored inside a parameter**, regardless of where the value comes from. The written location resides in another object of the caller's,
  and the caller only tracks "the object pointed to by the parameter" without seeing this write:

  ```go
  type Holder struct{ ref *const int }
  type Pair struct{ a, b *Holder }

  func poison(p *Pair) {
  	p.a.ref = p.b.ref        // Error: writes through p.a into *p.a, which is another object of the caller's
  }

  type Ctx struct{ out *Vec[[]const byte] }

  func (c *Ctx) Emit(move s []const byte) {
  	*c.out = append(*c.out, s)   // Error: s is stored into *c.out, not c's own storage
  }
  ```

  Calling `poison(&pair)` (`pair := Pair{a: &longH, b: &shortH}`) would put `shortH`'s short-lived borrow into `longH`;
  after `ctx.Emit(x[:])`, `ctx` may end while `x`'s borrow remains in the longer-lived `out`.
  A swap assignment through a second-level borrow (`p.a.self, p.a = p.a, p.a.self`) could even create a self-borrowing object.
  Writing borrow-free values (bytes, integers) is unrestricted; swapping pointers themselves within a parameter's own storage (`s[i], s[j] = s[j], s[i]`, `p.a, p.b = p.b, p.a`) remains valid.

Variables captured by reference by a function literal are not parameters: they are local variables of the enclosing function, and the literal's body is checked together with the enclosing function,
where relative lifetimes are visible (`Spec12.2.8`).

Type parameters: a type parameter `T` without `Owned` in its constraint is checked in the function body as "may carry borrows".
Thus `func Push[T any](v *Vec[T], move x T) { *v = append(*v, move x) }` is a compile error; add the constraint `[T Owned]`, or make it a method.

**On the caller side**, for a method call `r.M(…, a, …)` (where `a` is passed to a `move` parameter and `a`'s type carries borrows):

- After the call, the object pointed to by `r` is considered to hold all borrows carried by `a` until that object's lifetime ends.
  "That object" is the entire **root variable** reached by following `r`'s borrows (`Spec12.2.9`: a value has a single origin set), not a slot such as `v[0]`:
  otherwise, after `v[0].Keep(&x)`, `y := v.Remove(0)` would take the element along with its borrow away while the checker still thought the borrow remained in `v`.
  The places borrowed by these borrows must outlive that object and remain borrowed in their original mode (read-only or writable) throughout.
- This is conservative: even if the method does not actually store it, the caller checks as if it did.
- **If the lifetime of the object pointed to by `r` is unknown, the call is a compile error.** Following borrows to the end (`Spec12.2.4`), the lifetime of the object pointed to by `r` is known when it is
  a local variable of the current function, a `move` parameter, an owned part of them (fields, objects in `Box`, container elements), or—for a function literal—those of an enclosing function.
  When following leads to a borrow brought in by a parameter (a pointer parameter, a pointer field inside a parameter, or a pointer received by a callback), that object belongs to someone else;
  the current function does not know how long it lives and therefore cannot check "outlives it". There is only one exception:
  the current function is itself a method, `a` comes from its own `move` parameter, and `r` is its own receiver or an owned part of its receiver—this is merely forwarding
  "what was handed to me" into "a part of me", which the caller one level up has already checked under destination 3.

  No exceptions are made for any library types. A callback receiving a scoped object and handing it a borrow-carrying closure (a scoped concurrency entry point) therefore fails this check;
  the library must either take a callback parameter and finish using it before returning (fork-join), or declare that method `unsafe func` (`Spec26.1.3`).
- Flows only to the receiver, not to other arguments: after `func (s *Server) Handle(ctx *Context, move h *const Handler)`, `ctx` is unaffected.
- Borrows carried by arguments to non-`move` parameters are released when the call ends and do not affect `r`.

### 2.5 Function Types and Interfaces

- `move` is part of a function type: `func(move Vec[int])` and `func(Vec[int])` are distinct types and cannot be assigned or converted to each other.
- When a type satisfies an interface, whether each parameter of a method has `move` must match the interface (`Spec23.2.4`).
- The result's borrow origins (the set of parameters given by the elision rules or `from`, `Spec12.2.7`) are likewise part of the signature: two function types being identical,
  a method satisfying an interface method, and a named function being used as a callback type all require identical borrow origins. Otherwise the caller would check one set of origins
  while the callee returns another, causing a dangling result. The sole exception is narrower origins: where `from p` is expected, `from *p` may be used (`Spec12.2.7`).
- After instantiation, when `move` falls on a copyable, borrow-free type, it is dropped from the function type: `func(move int)` is `func(int)`.
- Method values do not exist in v0.1 (`Spec19.2.6`), so methods with "borrow-carrying `move` parameters" can only be called directly or through an interface.

### 2.6 `move` Receivers

`func (move x T) M(…) R` declares a method with a **consuming receiver**: after the call, the caller's value is no longer usable.

- The receiver `x` is the function's own variable (same as 2.1): it can be mutated, writably borrowed, or moved out of; if not moved away when the function ends, it is destructed there.
- `T` is a named type (or an instance of a generic type) and cannot be a pointer type.
- When `T` is copyable and borrow-free, `move` has no effect, the receiver is a copy, and `goc vet` warns that it is redundant (same as row 1 of 2.2).
- When `T` has a `drop` declaration, partial moves are disallowed as usual (`Spec16.2.5`). If the method wants to finish cleanup itself without `drop` running again,
  copy out the needed fields first and then call `mem.Forget(move x)`.

**Call sites** depend on the receiver expression:

| Receiver expression | Syntax | Afterward |
|---|---|---|
| Move-only named place | `(move f).Close()`; `f` must be a movable place (`Spec14.1.1`) | `f` is unusable until reassigned |
| `Box[T]` variable `b` | `(move *b).Close()` | `b` is consumed (`Spec14.1.1`) |
| Temporary | `open(p).Close()` | — |
| Copyable value | `x.M()` | `x` remains usable |
| Place reached through a borrow (`p.Close()`, `p` is `*T`), container element | Compile error: cannot move out from behind a borrow | |

- Calling on a move-only named place without `move` is a compile error with diagnostic "`Close` takes ownership of `f`: write `(move f).Close()`".
- The parentheses come from `move`'s precedence (`Spec14.1.1`: `MoveExpr = "move" UnaryExpr`): `move f.Close()` would mean "move the result of `f.Close()`", which is not a place and is a compile error.
  Where `(move x)` may be used is in `Spec14.1.2`.
- `defer (move f).Close()` is valid; `f` is moved away at the `defer` statement (`Spec20.2.3`) and cannot be used afterward.
  Thus Go's idiom of "`defer f.Close()` and keep using `f`" does not hold for `Close` with a `move` receiver; such types rely on destruction for automatic cleanup (`Spec16`),
  and are called explicitly only when you need to know whether cleanup succeeded.

**In types**:

- The type of the method expression `T.M` is `func(move T, …) R`. Method values do not exist (`Spec19.2.6`).
- In v0.1, methods with `move` receivers **do not participate in interface satisfaction**, and interfaces cannot declare such methods (same as generic methods, `Spec24.2.10`).

```go
type Tx struct{ conn *Conn; done bool }

func (move t Tx) Commit() error   { return t.conn.exec("COMMIT") }
func (move t Tx) Rollback() error { return t.conn.exec("ROLLBACK") }

tx := db.Begin()
…
err := (move tx).Commit()
tx.Exec(q)                 // Error: tx has already been handed over and cannot be used after commit
```

## 3. Examples

```go
func (s *Stack) Push(move item Item)        // Item is move-only: takes ownership
func (b *Reader) Reset(move r *io.Reader)   // borrow: b may keep r; what r points to must outlive b
func (w *Writer) Write(p []const byte)      // not kept: p is released when the call ends; p = p[n:] in the body is still allowed

func scale(move n int) int                  // redundant move: no effect, goc vet warns
func open(move name string) File            // same as above
func find(move xs []const int, k int) int   // Error: an ordinary function cannot retain borrows

func (s *Set) Add(p *const Item) { s.items = append(s.items, p) }
                                            // Error: p is not a move parameter and cannot be kept in s
func attach(s *Set, move p *const Item)     // Error: ordinary function; write as a method on Set
func relay(s *Set, p *const Item) { s.Add(p) }
                                            // Error: lifetime of the object s points to is unknown, so it cannot retain p
func (r *Registry) Add(move p *const Item) { r.set.Add(p) }
                                            // OK: own move parameter forwarded to a part of the receiver
func reverse[T any](s []T) { for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 { s[i], s[j] = s[j], s[i] } }
                                            // OK: stored back into the same parameter (destination 5); T may carry borrows

item := mkItem()
st.Push(move item)                          // call site visibly shows item is taken
st.Push(mkItem())                           // temporary, no move written
st.Push(item)                               // Error: Push takes ownership of item, write move item

var buf Reader
{
	f := os.Open(name)
	buf.Reset(&f)                           // Error: f does not outlive buf
}
```

## 4. Differences from Go

Go has no `move`. Code ported from Go starts without it, and the compiler asks for it in three situations:
a function body moves or mutates a move-only parameter (add `move` at the declaration); a move-only variable is handed over (add `move` at the use site);
or a method stores a borrow carried by a parameter into its receiver (add `move` at the declaration). All three are compile errors and never silently change meaning.

## 5. Rejected Alternatives

| Alternative | Reason for rejection |
|---|---|
| Reuse `var` as the consumption marker and omit any marker at call sites | `var` means declaring a variable and reads poorly on parameters; on borrow types it would mean "the receiver may retain it", which is even harder to guess. Using `move` uses the same word at declaration and call site |
| Make `move` on copyable, borrow-free types a compile error | Whether a type is copyable is derived. If an upstream package relaxes a type from move-only to copyable, every downstream `move x T` declaration and `move x` use would fail to compile, turning a relaxation into a breaking change. Downgraded to a `goc vet` warning |
| Allow `move` on borrow-carrying copyable types in any function, with no effect in ordinary functions | It isn't always a no-op: in `func (w *Writer) Write(move p []const byte)` the author only wanted `p = p[n:]`, yet under 2.4 it means "`w` may retain `p`", forcing the caller's buffer to outlive `w`. Thus it has meaning on methods and is an error on ordinary functions |
| Disallow storing a borrow back into the same parameter it came from (destination 5) | `slices.Reverse`, sorting, and other in-place operations on borrow-carrying elements could not be written |
| Allow calls on the caller side when the receiver's pointed-to object has unknown lifetime, or carve out an exception for specific scoped concurrency libraries | Allowing it is unsound: `h.Run(func(s *Set) { s.Add(&x) })` would store a borrow of inner-block `x` into the longer-lived `h`; letting users own scope values would rely on `drop` always running, contradicting `Spec16.2.2`; and the language knows no specific concurrency library (`Spec26`) |
| Track per-slot rather than whole root variable on the caller side | After `v[0].Keep(&x)`, `v.Remove(0)` would take the element and its borrow away while the checker still thought the borrow stayed in `v` |
| Repurpose the marker on copyable types: value parameters are unassignable unless marked | Differs from Go (Go parameters are assignable) |
| Estimate borrow destinations conservatively on the caller side: borrows from `move` arguments flow to the receiver and all `*T` arguments | Calling a function with two pointer parameters would tie their lifetimes together, causing many false positives |
| Allow destinations 3 and 5 to write into objects pointed to by writable borrows stored inside a parameter | Unsound: see the `poison` and `Ctx.Emit` examples in 2.4 |
| Allow writing through a second-level writable borrow by having the caller merge origin sets of borrowed places when constructing the borrow-holding value (invariance) | Complex bookkeeping and hard-to-read diagnostics (see `Spec12.3`); left to be opened later |
| Add inter-parameter annotations (`move h Handler into s`) | Can be considered later when relaxing "can only be kept in the receiver", without breaking existing code |
| Keep `[T any]` without checking as "may carry borrows", relying on conservative caller estimates | Generic libraries could not guarantee memory safety at their definition sites; constraints should explicitly state whether `Owned` is required |
| Omit consumption markers from function types, or allow borrowing-only functions where consuming ones are expected by generating wrappers | Omitting consumption markers would corrupt argument state or read garbage after the call; borrow origins must also be part of the signature or calling through interfaces/callbacks could return dangling borrows |
| Omit `move` receivers, or allow `move` receivers in interfaces in v0.1 | Consuming receivers prevent use-after-close via the type system without a runtime `closed` flag; `move` receivers in interfaces are left to be opened later |

## 6. Forward Compatibility

Disallowed in v0.1, can be opened later without breaking existing code:

- Ordinary functions storing borrows into another parameter (requires inter-parameter annotations)
- Writing borrow-carrying values through writable borrows stored inside parameters (checked using the invariance scheme in `Spec12`)
- Function literals storing borrows carried by parameters into captured variables
- Using a `func(Vec[int])` function value where `func(move Vec[int])` is expected
- Declaring methods with `move` receivers in interfaces (callable only through `Box[I]`, consuming the `Box`)
- Shorter syntax when calling methods with `move` receivers
- Annotating a parameter to state "the object pointed to by this pointer parameter ends before the call returns", allowing scoped objects received by callbacks to safely retain borrow-carrying closures (`Spec26.1.3`)

Fixed at release: `move` parameters move on move-only types with `move` written at call sites; `move` is part of function types and interface method signatures;
borrows may only be kept in the receiver's own storage via `move` parameters; methods with `move` receivers consume the receiver with `(move x).M()` at call sites.

## 7. Implementation Gaps

There are currently no known implementation gaps. The syntax and ownership semantics of `move` parameters and `move` receivers (1, 2.1, 2.3, 2.6), disallowing `move p ...T`, erroring on `move` with borrow-carrying copyable types or exclusive borrows in ordinary functions, function literals, and function types (2.2), unnamed `func(move Vec[int])` and `move` as part of function types and interface satisfaction (2.5), result borrow origins participating in function type and interface comparison (2.5, `Spec12.2.7`), definition-site generic checking (2.4), and callee-side borrow destination checking together with caller-side lifetime checking when calling `move`-parameter methods through pointers as storing into the pointed-to object (2.4) are all implemented.
