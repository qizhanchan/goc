# Spec35. Rationale: Rejected Alternatives

> **Language**: English | [中文](35-rationale.zh.md)

The alternatives each document considered and did not take, with the reasons, collected by document. The rules are in the documents themselves; read this before proposing to change one.

## Spec1. Baseline and Evaluation Order

| Alternative | Reason for Rejection |
|---|---|
| Leave the Go version unspecified, or define the baseline as "the latest Go specification" | The baseline would shift with Go releases, silently changing the meaning of settled rules |
| Set the baseline to Go 1.23 or newer | Go 1.23's main change is range-over-func, which this language rejects; newer versions offer nothing this language needs |
| Adopt Go's omission of order for non-call operands | Through types with interior mutability, the same program could produce two different results; this language's checker does not track such mutations |
| Defer evaluation order to a future version | It changes program results rather than syntax; implementations must pick one order now |

## Spec2. Keywords and Predeclared Identifiers

| Alternative | Reason for Rejection |
|---|---|
| `go`, `chan`, `select`, `<-` as concurrency syntax | Cannot be given semantics equivalent to Go; see `Spec26.4` |
| `go` as a library function, `chan` as a library type, `select` and `<-` as syntax | Syntax semantics would be dictated by a library; `go` and `chan` would be ordinary names, and Go's `go f(x)` / `chan int` would produce baffling syntax errors |
| Return `go`, `chan`, `select` to ordinary identifiers | Adding their syntax back later would break existing code (`Spec0.2.2`) |
| Make `move` a contextual keyword | It appears at the start of expressions (`move x`) and before unnamed parameters (`func(move Vec[int])`), where the latter would be indistinguishable from "a parameter named `move`" |
| Do not reserve `async`/`await`; make them contextual keywords later | `await x` appears at the start of expressions, indistinguishable from "a function or variable named `await`" (same as `move`); reserving them now allows enabling them later without breaking code |
| Reserve `async`/`await` only, deferring syntax to a later version | v0.1's `net`, `net/http`, and `database/sql` would solidify around blocking APIs, forcing a second async API later. Rules are in `Spec27` |
| Lowercase all predeclared constraints | `copy` is already a built-in function name; renaming to `copyable`, `zeroable`, etc. is inconsistent with Go conventions and existing terminology |
| Prohibit shadowing of all predeclared identifiers | `min`, `max`, `len`, `copy` are very common parameter and variable names in Go code |
| Allow shadowing `nil`, `true`, `false`, `iota` (same as Go) | Shadowing them is never intentional; prohibiting it is a stricter subset that can be relaxed later |
| Allow shadowing `Vec`, `Box`, and the five uppercase constraint names as in Go | They are common user type names (`Vec`, `Box` in geometry), and once shadowed there is no other syntax to reach the predeclared ones. Prohibiting it now allows relaxing shadowing or adding a qualified syntax later without breaking existing code |

## Spec3. Attributes, Build Directives, and Tags

| Alternative | Reason for Rejection |
|---|---|
| Write build configuration as attributes too | It does not annotate any declaration; writing attributes on `package` would let any file alter the whole package's build without an obvious source |
| Put all build configuration in `goc.mod` | Which C library to link belongs to the package that uses it, best kept as close to `import Cpp` as possible (like cgo's `#cgo`) |
| Ignore unknown attributes and directives | A single typo would silently do nothing: `@pakced` would not apply, `//goc:ldflag` would not link |
| Allow extraneous `unsafe` before attributes without error | Extraneous `unsafe` dilutes audits |
| Omit `unsafe` on `@section`, `@interrupt`, `@implements` | All three are obligations: `@section(".init_array")` runs functions before package initialization; interrupt handlers can reenter the allocator; arguments, threads, and lifetimes for C++ virtual calls are controlled by the C++ side |
| Have the compiler check along the call graph that interrupt handlers only use the core layer (in v0.1) | Requires tracking indirect calls, interfaces, and callbacks; start with `unsafe`, and add a checked version without `unsafe` later |
| Allow borrowing `@packed` fields as usual (C's approach) | Unaligned pointers are undefined behavior, a notorious pitfall in C |
| Make `@assume` on generic types apply unconditionally | Would make `List[shared.Ptr[X]]` `Sendable` |
| Omit `@assert` and instead use layout-determining attributes like `@repr(C)` | Silent loss of C layout directly affects `unsafe` code and needs verification; adding a separate layout-determining attribute would state the same thing twice (`Spec32.3`) |
| Keep `//goc:relocatable` as a comment directive | A wrong assertion causes memory errors; all obligations must be `unsafe` attributes |
| Ignore filename suffixes and use only explicit `//goc:build` | Porting Go code would require adding directives to every file |
| Do not restrict compile and link flags of dependency packages | Non-whitelisted flags can execute arbitrary code on the build machine |
| Include `@bits` bitfields in v0.1 | Bit ordering, spanning storage units, and C compatibility require a whole separate set of rules; use shifts and masks for now |

## Spec4. Numeric Semantics

| Alternative | Reason for Rejection |
|---|---|
| Panic on integer overflow | Same form, different meaning from Go; code relying on wrapping such as hashes, checksums, and PRNGs would have to be rewritten. Memory safety does not depend on it: indexing has separate bounds checks |
| Panic on float-to-integer overflow | Go does not panic; conversion expressions would become fallible operations, and conversions inside loops could not be vectorized |
| Use hardware instruction results directly for float-to-integer | Out-of-range results would be arbitrary values, differing between arm64 and x86-64 for the same program, and optimizers could treat overflow as impossible |
| Fold constants using 64-bit integers and `float64` | After `const s = 0.1 + 0.2`, `s == 0.3` is true in Go but would be false here without any warning |

## Spec5. `error`, `string`, Views, and Arrays

| Alternative | Reason for Rejection |
|---|---|
| Make `error` an ordinary dynamic interface (`Box[Error]`) | Then it would be move-only and could not be copied, stored as package-level sentinel values, or compared in multiple places like Go; `error` is defined as a built-in single-word type |
| Require only `Owned` when converting to `error` | `Spec11.1.5`: `error` can cross threads; an `shared.Ptr` inside an error object would have its count modified simultaneously by two threads |
| Implicitly box a value `E` into `error` | Allocation would be invisible (`Spec0.2.4`, `Spec0.5.1`) |
| Also make `errors.New` with a constant argument inside function bodies a static object | Would turn `mk() == mk()` from false to true—same form, different meaning from Go |
| Allow type assertions or type switches on `error` | The result would either be a borrow (which is `errors.As`) or take ownership (impossible since error objects are shared); coexisting with `errors.As` would also introduce ambiguity over whether to walk the wrapping chain; one form is enough |
| Allow `string(i)` (integer other than `rune`) to compile and only warn in `goc vet` | Almost always a bug; prohibit outright |
| Make `[]T` both a view and `append`-able (Go's slice) | Without GC, "who owns the backing array" must be visible in the type (`Spec10.1.1`) |
| Set `cap(s)` of a view equal to `len(s)` | Same form, different meaning from Go |
| Keep the array of a view literal alive until the end of the function | A literal inside a loop needs a fresh instance each iteration; living until block end matches local variable rules |
| Prohibit view literals in package-level variable initializers and write read-only tables as arrays | Would require writing `[:]` everywhere when passing to functions taking views |

## Spec6. Nullable Types

| Alternative | Reason for Rejection |
|---|---|
| Narrow purely syntactically without tracking subsequent mutations | After `wipe(&u)`, `u.Next` would still be treated as non-nil and crash at runtime |
| Always have `&π` on narrowed `π` yield `*T` and invalidate narrowing | Worst of both worlds: the pointer cannot change presence, yet narrowing is lost; and `*?T` (for `mem.Take`) would be unobtainable |
| Allow only "bind new variable" narrowing (`if v := e; v != nil`) | Simplest rules, but natural idioms like `if u.Age != nil { … u.Age … }` would be unusable |
| Allow `?T` to compare only with `nil`, requiring narrowing before equality with `T` | Common checks like `if u.Age == 18` would become overly verbose |
| Auto-propagate `nil` on arithmetic over unnarrowed `?T` (`o + 1` yielding `?int`) | Implicit propagation hides where `nil` can occur; `?.` and `??` already provide explicit forms |
| Add a force-unwrap operator `x!` | Carries no failure message; `?? panic(…)` can attach a message |
| Have `a?.b` yield `??B` when `b` is nullable | Chained access only cares whether a value was obtained; two layers of `nil` are useless; Swift, Kotlin, C#, and TypeScript all flatten |
| Narrow `*p` only through a `*const ?T`, since a call may change what a `*?T` points to | An optional field `u.o` reached through a `*U` has the same exposure and is narrowed; the same events end both. Without it programs keep a `hasX bool` beside the optional |
| Have a `*?T` with `*p` narrowed become a `*T` everywhere, as a `*const ?T` does | `mem.Take(p)` would leave a zero `T` instead of `nil` after a test, and `q := p` could no longer set it to `nil` |
| Remove `??` and `?.` from the language in favor of narrowing and library functions `opt.Or(x, d)` / `opt.Must(x, msg)` | Defaulting is very common and multi-level optional structures are ubiquitous in application code; keeping both is worthwhile |

## Spec7. Expressing Absence, Zero Values, and Map Access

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

## Spec8. enum

| Alternative | Reason for Rejection |
|---|---|
| Always take the first variant as the zero value | Reordering variants would silently change `var s E`, omitted fields, `make`, and map reads, contradicting `2.5` ("variant order is not a public contract") |
| `int(e)` gives the ordinal and `<` compares by declaration order | Reordering variants would silently change persisted values and comparison results; ordinals can be provided by a library without language commitment |
| Allow arithmetic on enums (`x++`, `x + 1`, `-x`) | Could produce values not in the declaration, breaking closedness and exhaustiveness checks |
| Explicit discriminants `Paid = 2` | That is the purpose of integer constants, already covered by `const` + `iota`; having both would duplicate functionality |
| Prohibit anonymous struct payloads, requiring `E.V(S{…})` | Creating a separate named struct for a one-off payload is overly verbose |
| Omit generic enums in v0.1 | Common sum types like `Opt[T]` and `Tree[T]` could not be written |
| Allow `==` only on pure enums, not payload-carrying enums | Testing "is this a particular payloadless variant" would require a full `switch` |
| Resolve `case` names using normal lexical scope | Variant names are not in package scope, forcing verbose `case Status.Paid:` |
| Use a single `switch` form for all enums | With payloads, value switch and type switch would have the same meaning—two ways to write one thing |
| Allow only type switches on payload-carrying enums | Adding a payload to one variant would force rewriting every switch that only inspects variants into a type switch. Splitting by "whether payload is needed" and requiring a binding on type switches keeps one form per task |
| Omit consuming switch in v0.1 | When a payload is neither copyable nor has a zero value (`T` in `Result[T]`, `Box`, types with `drop`), `mem.Take` and `mem.Replace` cannot be used and even `Unwrap` could not be written; the syntax already exists in `Spec23.2.8` |
| Add a dedicated "non-exhaustive" marker in v0.1 | An unexported variant already achieves this without new syntax |
| Hardcode a 64-variant limit in the specification | That is an implementation limit; token and opcode enums easily exceed 64 |
| `match`, nested patterns, `case` guards, `Result[T, E]` | Introduces too much new syntax clashing with Go style, and error handling already uses `(T, error)` |

## Spec9. Struct Embedding

| Alternative | Reason for Rejection |
|---|---|
| Omit embedding in v0.1 | The rules are completely determined by Go with no design risk; it is ubiquitous when porting Go code. Several places in `std` had previously diverged from Go APIs due to lacking embedding (`bufio.ReadWriter`, `ecdsa.PrivateKey`, `gzip`'s `Header`, `textproto.Conn`) |
| Also support embedding `*T`, `Box[T]`, and pointers to dynamic interfaces in v0.1 | Real demand exists (`bufio.ReadWriter`, `struct{ io.Reader }`), but requires extra auto-dereferencing and dynamic-forwarding rules; can be added later without breaking existing code |
| Treat embedding as inheritance: outer type implicitly converts to embedded type | Introduces subtyping, requiring reworking borrowing, ownership, and layout derivation; Go does not do this either |
| Report any name conflict as an error at declaration time without depth rules | Having an outer method shadow an embedded type's method of the same name is a common intentional idiom in Go (redefining `String()` on the outer type) |

## Spec10. Predeclared Library Types and the Language–Library Boundary

| Alternative | Reason for rejection |
|---|---|
| `new(x)` or `&T{…}` to allocate | Go's `new(T)` gives a `*T`, here it gave a `Box[T]`: one spelling, two meanings. `Box(x)` names the type it makes |
| `Box[T](x)`, a type argument in the call | `Box[I](x)` allocates while `Box[I](move b)` only changes the type: one spelling, two meanings. The wanted type is enough |
| A handle `Rc` and an interior-mutable `RefCell` for users to nest as `Rc[RefCell[T]]` (Rust) | Three new words and a recipe to say "several places use one variable"; across threads `sync.Mutex[T]` is one layer already |
| Only `shared.Var`, without the in-place `cell.Var` | It has no zero value, so a struct literal cannot omit it (`http.Server{Addr: a}`), and bare metal cannot use it |
| Handle operations as methods (`p.ID()`), found when `T` has no such member | When `T` gains an `ID`, an existing `p.ID()` silently changes meaning |
| `p := &b` as a `*Box[T]`, with `b.Ptr()` for the value inside | `Box`, `shared.Ptr` and narrowed optionals each had a rule, and `b.Ptr()` could clash with a method of `T` |
| In inference, silently take the value inside for an `&x` that has two readings | `x := mem.Take(&h.a)` leaves `nil` in a `?A` that was not tested, but after `if h.a != nil` it would leave a zero `A` there, still not `nil`: a test on an earlier line changes what the call does. Taking the outer value instead would make `&x` mean two things (`p := &x` is the value inside) |
| The types of package `cell` as predeclared identifiers | `Cell` is a very common user type name, and they have no dedicated syntax |
| Also promote `shared.Ptr` and `sync.Mutex` to predeclared identifiers | The fewer predeclared names the better; not every program uses them |
| Put `Vec` and `Box` in packages too (e.g., `vec.Vec[T]`) | They have dedicated syntax (`append`, `Box(x)`, literals all point to them); writing a package prefix everywhere would also be too verbose |
| Have the compiler know more standard library containers (e.g., `list.List`, `arena`) | User-written containers of the same kind wouldn't benefit; see `Spec21.2.6` |
| Keep the list of internally mutable types closed so users cannot define a new root | Standard library types outside the list need it themselves: `sync.RWMutex`, `sync.Once`, queues sending/receiving through `*const`. Without `unsafe.Cell[T]`, their implementations would fall into undefined behavior |
| Make `Vec` insert/pop library functions | Conflicts with `Spec15.2.4`; see 1.2 |
| Do not auto-dereference `Vec`, `map`, and arrays through pointers; always write `(*p)[k]` | `Vec` and `map` are values in this language, so `*Vec[T]` and `*map[K]V` are common, and Go already auto-dereferences pointers to arrays |
| Keep only `With` on `shared.Ptr[T]`, or add an async `With` | Synchronous `With` cannot be used across `await`, forcing every library to write `unsafe`; async `With` would require turning the callback into an `async` function value with more rules, all to express the single idea of "borrowing `r`" |
| Have the language know specific concurrency library types (e.g., task scopes), or make `sync.Mutex` wait by task and yield the thread | The language has no concept of tasks and knows no specific concurrency library (`Spec26`). Concurrency entry points with borrows use callback parameters (fork-join) or `unsafe func` (`Spec26.1.3`) |

## Spec11. Type Properties Summary

| Alternative | Reason for rejection |
|---|---|
| `==` on `Box[T]` compares addresses | Two `Box`es always point to different objects, so the result would always be false and useless; code ported from Go's `*T` would mistakenly think it still compares identity |
| `==` on `Box[T]` compares contents (Rust's approach) | The same syntax compares addresses in Go. Disallowed for now; opening it to compare contents later does not break existing code |
| `==` on `shared.Ptr[T]` compares whether it is the same object | Viable, but there is no consensus on whether `==` should mean "handle equality" or "content equality"; use library function `shared.Same(a, b)` for now; `shared.ID(r)` (a `uintptr`, equal for handles to the same value while one lives) serves as a map key |
| `==` on `error` compares contents, or disallow `==` entirely | The error object's concrete type is not visible in `error`, so field-by-field comparison is impossible; Go idiom already compares package-level error object identity or uses `errors.Is` |
| Allow handle types to hold borrows, tracking each copy in borrow checking | Requires lifetime parameters in types (Rust's `Rc<&'a T>`), which this language explicitly avoids from the start |
| Treat `unsafe.Ptr[T]` as `Owned` for any `T` | Under `Spec10.1.8`, `list.List` and `arena` are ordinary libraries whose fields are raw pointers. Treating all `unsafe.Ptr[T]` as `Owned` would make `list.List[*const X]` appear borrow-free, allowing `mem.Swap(&long, &short)` to swap a short-lived borrow into a long-lived list, and allowing it into `shared.Ptr`, `Box[I]`, and package-level variables |
| Require only `Owned` when converting to `error` | `error` satisfies `Sendable` and `Shareable`. Putting an `shared.Ptr[X]` inside an error type, sending it to another thread, and copying it via `*const E` obtained from `errors.As` would cause a data race on the non-atomic reference count |
| Require only that `I` embeds `Sendable` for `*const I` to be `Sendable` | A read-only pointer can be copied and sent to multiple threads; an object embedding only `Sendable` and not `Shareable` is unsafe for concurrent read-only access from multiple cores |
| Have type authors declare properties explicitly (Rust's `derive(Copy)`) | Every small struct would need an extra line; people coming from Go expect `Point` to be directly assignable. The trade-off is that adding a field can silently change properties, which `@assert` and `goc vet` guard against |
| Move non-relocatable C++ types bitwise, or invoke move constructors on every move | libstdc++'s `std::string` is self-referential, so bitwise moving is UB; invoking move constructors on every move would invalidate `Spec16.2.3` and break `unsafe` containers |
| Allow whole-value assignment or `return x` for non-relocatable types | Destructing before constructing in whole-value assignment lets the RHS read a destructed object, and calling C++'s assignment operator has opaque semantics; `return x` relies on NRVO, which C++ does not guarantee |

## Spec12. Borrow Checking: When Borrows Begin and End, What They Borrow From, and `from`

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

## Spec13. Value Parameters, Read-Only Borrows, and Call-Site Conversions

| Alternative | Reason for rejection |
|---|---|
| Make all value parameters read-only borrows | Copyable parameters couldn't be assigned to inside the function; `f(p, &p)` would become an error, differing from Go |
| Make all value parameters copies or moves, with all borrows explicit (Rust's approach) | Every read-only `Vec` or struct parameter would have to write `*const` and `&` |
| Make writable borrows implicit too (`discount(o, 10)`) | Call sites wouldn't show that `o` can be modified |
| Auto-dereference pointers to values in argument position (`show(p)`) | Go also requires `*p`; implicit dereference plus implicit copy hides copies from the reader |
| Do not allow implicit read-only borrows in argument position, requiring `&x` | "Passing a value to an interface parameter" in `Spec23.2.3` would become an isolated exception |
| Make `Vec[T]` to `[]const T` implicit in all assignable contexts | `Req{body: buf}` would silently leave a long-lived borrow, while `var p *const Vec[byte] = buf` still requires `&buf` |
| Keep internally mutable types copyable | `func bump(n atomic.Int64) { n.Add(1) }` would mutate a copy with no error |
| Do not provide `*Box[T]` -> `*T` unboxing, leaving only `&*b` | Redundant syntax; `&*` is no longer a form of the language (`Spec10.1.9`) |
| Disallow results from borrowing from copyable value parameters while allowing them to borrow from move-only value parameters | Rules would vary by type, and signatures wouldn't show where borrows come from |
| Write consuming parameters as `var x T` with no marker at the call site | `var` is the wrong word, and the call site wouldn't show that the argument is taken away |
| Have `&x` take a writable borrow first and downgrade when the target is `*const T` | False conflict on `Pair{a: &x, b: &x}` |

## Spec14. Moving Out, Swapping, and Take-and-Write-Back

| Alternative | Reason for rejection |
|---|---|
| Make `mem.Swap`, etc. compiler built-ins, or implement them with `unsafe` in the library | Swap assignment is already Go syntax; once defined clearly, all three functions can be written in safe code and the language avoids a set of special cases |
| Constrain the three `mem` functions with `[T any]` | Instantiating with a borrow type would allow swapping a short-lived borrow into a long-lived object |
| Leave a zero value behind on every move | `x := p.a` would silently clear `p.a` |
| Drop the zero-value requirement from take-and-write-back immediately | While sound, keeping the zero-value requirement lets the semantics be stated in one sentence ("taking is `mem.Take`"), and relaxing it later does not break existing code |
| Allow moving out from behind a borrow as long as it is written back later in the same function (across statements) | Every intermediate call and return point would have to prove that the empty slot is never observed; the two single-statement forms already cover common patterns and can be relaxed later |
| Consume the entire container when moving out an element | Having `v` become unusable after `last := v[len(v)-1]` is not what anyone wants |
| Make writing `move` on a copyable type a compile error | If an upstream package relaxes a type from move-only to copyable, all downstream code would fail to compile; in generics `move x` is already a copy on copyable instantiations, yet the same syntax would be an error on concrete types |
| Require only "syntactically identical token-for-token" in 1.3 and 1.4 | Side-effecting indices evaluated twice would refer to two different places; overlapping LHS places would let the first write destroy a value already taken |
| Provide container element removal via library functions or built-in syntax (e.g., `v = v[:n]` for in-place truncation) | Library functions conflict with `Spec15.2.4` (only work for `T Owned`); `v[:n]` is already view slicing |
| Omit markers on moves: let `b := a` and `f(a)` decide between copy and move by type | Looks identical to copying, forcing readers to know `a`'s type and `f`'s signature to tell whether `a` is still usable; use-after-move errors would be reported on a later line while the cause is on this earlier line. Explicit syntax is a strict subset that can be made optional later, whereas the reverse cannot be tightened. The `return` statement is the exception, and a safe one: neither objection applies where no later line can use `x`, and what still runs, the operands to the right and deferred calls, is checked against the move |
| Leave `move` out for the operand of `return` itself only, and write it inside (`return keep(move v)`) | The reason for the exception, that the function ends here, holds for the whole statement; the word would tell the reader nothing more in `return keep(v)` than in `return v`, and whether it is needed would depend on how the result is spelled |
| Parse `move func(){…}()` greedily as "`move` applied to the call result" | Immediately invoked by-value-capturing literals from `Spec19.2.4` could not be written |
| Make `MoveExpr` a kind of `UnaryExpr` | `*move b`, `move move x`, and `(move x).f` would all need separate definitions |

## Spec15. `move` Parameters and Where Borrows Can Flow Through Parameters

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

## Spec16. Destruction: When Values Are Destroyed and How User Types Participate

| Alternative | Reason for rejection |
|---|---|
| No user destructors; always `defer x.Close()` for resources (Go, Zig) | Ownership already knows where every value ends, so forgetting to close can be eliminated; self-managed containers like `list.List` and `arena` would have to be built into the compiler without destructors (`Spec10.1.8`) |
| Use a conventional method name for destruction (e.g., `Drop()`, `Close()`), making any type with that method destructible | Interface satisfaction is structural; a method that happens to share that name would silently change a type's copy and destruction behavior |
| Write as an attribute: `@drop func (f *File) release()` | It would still be a callable method, callable once and then auto-executed again on scope exit |
| Keep zero values for types with `drop` | A zero value is unconstructed, yet `drop` would run on it: a zero `File{fd: 0}` would close standard input. Requiring authors to make all-zeros harmless is an easy-to-forget convention |
| Allow `drop` to return `error` | Destruction happens at scope exit, assignment overwrite, and container shrinkage, where there is nowhere to receive an error |
| Make early destruction and skipping destruction dedicated statements or built-in functions | Ordinary library functions `mem.Drop` and `mem.Forget` are expressive enough without adding keywords |
| Leave destruction timing of statement-header temporaries unspecified | Bound variables in `switch` and `range` may borrow temporaries from the operand, whereas temporaries in conditions must not outlive the branch or loop; this must be pinned down |
| Allow user types to define code to run on copy (C++ copy constructors) | Arbitrary code could hide behind `b := a`; the reference-counting use case is already covered by `shared.Ptr` and `sync.Mutex`. Opening it later does not break existing code |
| Logically "pin" values before destruction, allowing self-referential types | All relocations are bitwise (2.3), which is the basis for container growth, `move`, and return-value optimization |
| Catch panics via `setjmp`/`longjmp` without running destructors | Without a GC, skipping destruction leaks memory, descriptors, and locks; see `Spec22.2` |

## Spec17. Package-Level Variables and Initialization

| Alternative | Reason for rejection |
|---|---|
| Make writing package-level variables in `init` safe | See the example above: `init` passing `&reg` to a function that reads `reg` would be use-after-free in safe code. Spawning threads in `init` would also still race |
| Make package-level variables thread-local by default | Differs from Go's meaning (in Go all threads see the same variable), and single-thread aliasing issues would still exist |
| Forbid mutable package-level variables altogether | Global state on bare metal and global tables exposed to C libraries need them; `unsafe` is their escape hatch |
| Follow Go's dependency analysis without inspecting methods of types converted to interfaces | A variable without a zero value could be read via dynamic dispatch before it is initialized |
| Include methods of all types mentioned in expressions in dependency analysis | Whenever a type's method uses a package-level variable of the same type with an initializer (like `net.IPv4bcast`, `time.UTC`), it would always form a cycle, and zero-value plus `init` assignment would require `unsafe`, leaving no safe way to write it |
| Follow Go's dependency analysis and forbid dynamic dispatch in initializers | Hard to state cleanly and hard to check |
| Allow only constant initializers for variables without zero values | `var m = sync.NewMutex(…)` and `var b Box[T] = Box(…)` could not be written |
| Check "is it initialized?" before every read of a package-level variable without a zero value | Adds runtime overhead to every access just for a case that can be ruled out at compile time |
| Allow package-level variables to hold read-only borrows of other package-level variables | Adds an exception to the meaning of `Owned`, and dependency analysis would also have to track address-taking |
| Run threads spawned during initialization immediately (same as Go) | New threads could run before subsequent package-level variables finish initializing |

## Spec19. Function Values: Callbacks, Boxed Functions, and Captures

| Alternative | Reason for rejection |
|---|---|
| Three function types `func`, `func*`, `move func` corresponding to read-only, exclusive, and once-only calls (Rust's `Fn`/`FnMut`/`FnOnce`) | Designed for "callbacks can be freely passed and stored", whose heaviest use case was callback-based iteration. Once callback-based iteration is removed, function types taking callbacks are no longer needed, reentrancy can be blocked by the simple rules above, and we avoid splitting calling modes into three types, four literal forms, a ten-row conversion table, and extra markers on common code (`func*(x int) { total += x }`) |
| Reference-counted handle function values that can be copied and share captures (like Go's semantics) | Unsound: a closure iterating over `v` could reenter itself via another copy stored in a `Cell`, appending to `v` and leaving the outer call reading freed memory; a capture-consuming closure could be called twice and segfault |
| Allow storing callbacks in fields (`*const func(A) R`) | Anything storable can be passed out, breaking item 1 of 2.5. Algorithms that temporarily carry a callback along pass it as a parameter |
| Allow `move func` to mutate its own captures (even if such closures are forbidden from being boxed) | Boxed functions can be called from multiple places, so mutable captures plus reentrancy would be a memory error; making them safe would require exclusive calling, bringing back the three types |
| Allow method values | `s.handle` hides a borrow of `s`; writing it as a literal makes the capture visible |
| Allow callbacks to be copied and held in multiple places concurrently like `*const T` | `q.Later(f); f()`: `q`'s `f` and the directly called `f` would be two copies of the same writable borrow. While `q` is mid-execution (iterating over `v`), another path could invoke the other copy to append to `v`; if the library runs it on another thread, it is a data race. The argument in 2.5 rests on "callbacks cannot be stored", and `move` callback parameters are the exception to it |
| Capture by reference at whole-variable granularity | Iterating or sorting one field while using another field of the same object in the callback is the most common callback pattern, and whole-variable capture would make them all conflict; `Spec9.2.3` already borrows by field path |

## Spec20. `defer`

| Alternative | Reason for Rejection |
|---|---|
| Execute `defer` at the end of its enclosing block (or only reject `defer` as the last statement of a nested block) | `if err == nil { defer f.Close() }` would close the file at the end of the `if`, causing subsequent reads to fail at runtime; `defer` in loops would also differ from Go. Both silently change semantics |
| Go's function-level semantics, also allowed in nested blocks | A deferred call could outlive block-local variables it borrows; dynamic registration in loops would require implicit allocation (`Spec0.5.1`) |
| Also evaluate borrows at `defer` and hold them until execution | `f` could no longer be used after `defer f.Close()`, breaking the most common idiom |
| Only check borrow conflicts at return points | Other facts relied upon by the deferred call would go unchecked at execution time: closing after move, dangling views in snapshots, calling methods on `nil` after narrowing is invalidated, reading unassigned named results—all would compile |
| Only restrict dereferenced pointer variables and `Box` variables along the path | When a root variable or a value-type field is assigned as a whole, the closed object differs from Go with no diagnostic (see the `f` and `c.conn` examples in 2.4) |
| Forbid calling `*T` methods on prefixes of the deferred place after `defer` to also block internal replacements | Even `defer c.conn.Close()` followed by `c.handle()` could not be written |
| Register on every pass when `goto` crosses `defer` as in Go; or only specifically forbid backward `goto` across `defer` | An unbounded number of registrations requires implicit allocation (`Spec0.5.1`); forbidding cycles in the control-flow graph (2.1) also covers any future control-flow constructs |
| Defer all borrows until execution without restricting places | `defer show(v)` or `defer conns[i].Close()` when `v` or `i` is modified in between would produce different results from Go with no diagnostic |

## Spec21. `range` and Iteration Protocol

| Alternative | Reason for Rejection |
|---|---|
| Follow Go: allow `append` and `delete` during iteration (or have the runtime retain the old buffer) | Without garbage collection, after `append` reallocates, the loop would read a freed buffer (heap use-after-free); retaining the old buffer in the runtime would introduce implicit reference-counting overhead |
| Have every form of `range` read-only borrow the whole container, forbidding even `v[i] = x` in the loop body | Shortest rule, but `for i := range v { v[i] = … }` is one of the most common patterns, and the index-only form does not need a borrow at all |
| Callback-based iteration: iterator function calls `yield` (Go 1.23's range-over-func) | High mental overhead—the loop body becomes a closure, `break` and `return` must be translated into `yield`'s return value, and the iterator function must obey "do not call again after `false`". It also requires function values to accept callback parameters; removing it greatly simplifies `Spec19` as well |
| Defer non-lending iterators (`from *it`) until later | Standard library and user containers would solidify around lending iterators, forcing workarounds with indices or handles |
| Have the compiler recognize standard library container types | User-written containers would not benefit; the boundary between language and library would be blurred |
| Allow `E` without `Owned` in generic functions to survive past the next `Next()` | Generic bodies are checked once at definition. Instantiating with an iterator that reuses an internal buffer on each `Next()` and returns a view into it would leave all collected views dangling |

## Spec22. Panic and Process Termination

| Alternative | Reason for Rejection |
|---|---|
| Go-style built-in `recover()` (only valid directly inside a `defer` function, returning `any`) | `recover()` depends on exact stack-frame depth and silently fails when wrapped in a helper; goc has no `any` reflection boxing; and stackless `async` state machines cannot catch across `await` via a synchronous `defer recover()`. Explicit `runtime.Catch` / `future.Catch` returning `error` is clearer and pitfall-free |
| Run `drop` on unwind, but skip `defer` | When the process stays alive after `Catch`, running `drop` and unlocking mutexes while silently skipping `defer tx.Rollback()` is deeply counter-intuitive and causes subtle leaks |
| Skip intermediate frames with `setjmp`/`longjmp` without running `drop` | Without a GC, skipping destructors leaks heap memory, file descriptors, and refcounts on every caught panic and permanently jams held `cell.Var`/`Mutex` guards—unusable for long-lived servers |
| `sync.Mutex` / `cell.Var` with "poisoning" semantics (Rust's approach) | Forces every `.With` call to handle poisoning boilerplate; application code rarely knows how to recover from a poisoned lock and typically re-panics, turning single-request isolation into cascading failure |
| Allow stack unwinding across C/C++ callback frames | C code may hold locks or uncleaned stack state; unwinding across foreign frames is undefined behavior (`Spec29.1.1` item 9) |
| Unconditionally flush stdout on uncaught panic | Flushing runs library code after a panic and takes the stdout lock: if the panic occurred inside stdout's implementation or another thread is writing, it would deadlock or read a half-modified buffer |
| Write the message first, then try to flush stdout non-blockingly | Program output appears after the panic report in terminals and logs; changed to bounded flush first, then report, noting if dropped |
| Terminate via C's `exit()` (running `atexit` and C++ static destructors) | Running C++ static destructors while other threads are still running is a notorious source of crashes; `atexit` handlers can call back into goc |
| Call `_exit()` directly on normal exit without flushing | Content written to `stdout` by C libraries would be lost |

## Spec23. Dynamic Interface Types

| Alternative | Reason for Rejection |
|---|---|
| Bare `I` means `*const I` in all positions | Borrows would be invisible in field and result types, leaving readers unable to tell when combined with `Spec12.2.9`'s "borrow inferred from fields" |
| Bare `I` means an owned existential type (inline storage) | Size is not fixed; would either allocate (which is `Box[I]`) or cap the size of implementing types |
| Remove parameter shorthand and keep only `*const I` | Go signatures using read-only interfaces (`color.Color`, `image.Image`, `fmt.Stringer`) could not be ported verbatim |
| Shorthand parameters cannot be a result's borrow source | Two spellings of one type would then behave differently, with a special case in `from`, in elision and in the diagnostics |
| Keep comma-ok assertions (`v, ok := x.(P)`) | Pointers have no zero value, leaving nothing to assign to `v` on failure (or forcing extra flow-analysis rules tying `ok` to `v` in the checker) |
| Allow `Box[T]` to `Box[I]` without `Owned` | Borrows inside `T` would escape their lifetime through `Box[I]` |
| Allow `==` on dynamic interfaces (with Go semantics or address-only comparison) | Go semantics are inconsistent with `*T`'s `==` comparing addresses and hard to define for implementations; address-only comparison has the same syntax as Go with different semantics |

## Spec24. Generics and Constraints

| Alternative | Reason for Rejection |
|---|---|
| Check function bodies only at instantiation (C++ templates approach) | Calling nonexistent methods inside an uninstantiated generic body would compile; constraints would be mere comments; changing a library's body could break downstream calls that previously compiled. Moreover, switching to definition-site checking later breaks existing code, whereas the reverse does not |
| Check methods and operators at definition site, but check properties like copyability, zero value, and `Owned` at instantiation | `[T any]` Go code could be ported verbatim, but `any` would no longer mean "assumes nothing" and function signatures would not tell the whole truth; likewise impossible to tighten later |
| Have `any` implicitly include `Copy` and `Zero` (like Go) | The most common type arguments such as `Vec[T]`, `Box[T]`, and `?Box[T]` could not be passed, forcing generic containers everywhere to write "opt-out of default" markers |
| Conjunction of constraints only via interface embedding, no `&` (or keep `&` only after function types) | One-off combinations like `[T Copy & Zero]` or `func() & Sendable` are not worth declaring a separate interface for |
| Allow mixing `\|` and `&` with `\|` binding tighter | Opposite of boolean algebra and other languages (where AND binds tighter than OR), causing readers to misread; mixing is rarely needed, so forbid it for now and decide precedence later if opened up |
| Defer borrow checking until instantiation | Same problem as checking properties at instantiation: a library body passes, and a downstream caller passing a different type argument gets an error inside the library |

## Spec25. Compile-Time Evaluation and Reflection

| Alternative | Reason for Rejection |
|---|---|
| Runtime reflection (Go's `reflect`) | Requires runtime type descriptor tables, unusable on bare metal; writing fields via reflection bypasses move, destruction, and borrow checking |
| Support calling ordinary functions at compile time in v0.1 (with or without a `const func` marker) | Which functions are callable, compile-time allocation, step limits, and matching runtime floating-point results all require a whole separate rule set; omit for now, as adding it later does not break existing code |
| Re-run borrow checking on the entire generic function body at each instantiation when it contains a `T`-dependent region | Code **outside** the region would also fail at instantiation, defeating `Spec24.2.5`'s goal (library bodies pass checking, downstream type arguments never cause errors outside); relaxing later is backwards-compatible, whereas tightening is not |
| Forbid writable borrows of outer variables inside a region | Too strict: `w.Int(…)` in `encode` and `x.Set(dst)` in `decodeVariant` could not be written. What must be blocked are effects outliving the region, not borrowing itself |
| Make a single variable in `const for` the element, or require two variables | Single variable as element has the same syntax as Go and `Spec21.2.2` with different semantics; requiring two variables unnecessarily introduces the element when only the index is needed |
| Type-check unselected branches as well | Functions used in platform branches do not exist on other platforms; type-expanded branches are inherently invalid for other types |
| Use representative types for `meta.Kind` comparison (`meta.Kind[int]()`) | There is no single place listing all kinds; `meta.Kind[struct{}]()` and `meta.Kind[*int]()` would have to be memorized |
| Use `meta.Same[T, U]()` instead of comparing `meta.TypeID` | Cannot be used with `const switch`; stating that `meta.TypeID` is not a runtime type ID suffices |
| Omit `meta.TypeName` in v0.1 and have users register names | `fmt`'s `%T` and debug diagnostics need static type names, and the compiler already has this information |
| Keep only `Set` or only `Make` | Only `Set`: variants whose payload has no zero value could not be constructed reflectively. Only `Make`: decoding "switch first, then fill in" would require an extra local variable, which cannot even be declared if the payload has no zero value |
| Have `v.Payload(p)` panic when the variant does not match | Adds another runtime failure; returning an optional lets one call answer both "is it this variant" and "where is the payload" |
| Expose unexported variants outside the package | Unexported names would leak outside the package via reflection and could be constructed externally |
| Macros or code generation tools | Generated code sits outside type checking and adds an extra build step outside the toolchain |

## Spec26. Concurrency: No `go`, `chan`, or `select` in the Language

| Alternative | Reason for Rejection |
|---|---|
| Keep `go`, `chan`, `select`, `<-` as syntax; single-threaded cooperative tasks, thread-safe `chan T`, implemented in a library | Same syntax as Go, but without preemption, parallelism, or growable task stacks: an infinite loop stalls all tasks on the thread, a blocking C call stalls the thread, and stack-heavy C calls must be offloaded manually—none of which can be caught as errors. Once the syntax belongs to the language, rules for locks, blocking calls, C wrappers, panic, and process exit would all have to revolve around that single task model |
| Run `go` tasks on a multi-threaded preemptive scheduler (matching Go) | Requires growable stacks, preemption points, and scheduler-coordinated allocators and syscall handling, violating `Spec0.5.1`; everything passed to a task would have to satisfy `Sendable`, making thread-bound C libraries unusable |
| Omit `go` and `chan`, but still specify a task runtime in the spec (special-cased scoped entry points with borrows, `sync.Mutex` waiting per task, C-call obligations on task stacks) | Effectively still mandates a concurrency model in the language, just with library syntax; programs that do not use it would still bear its rules |
| Remove only `go`, keeping `chan T` as a built-in type | Blocking send/receive on a channel must suspend the "current task", which requires a scheduler; a channel without a scheduler is just a locked queue, for which a library type suffices |
| Keep `<-` and `select` as syntax operating on types implementing library interfaces | Syntax semantics would be library-defined, yet blocking and waking would still require a scheduler convention recognized by the language |
| Return `go`, `chan`, `select` to ordinary identifiers | Re-introducing syntax later would break code using them as names; ported Go code would get cryptic syntax errors |

## Spec27. `async` and `await`: Compiler-Transformed Stackless Coroutines

| Alternative | Reason for Rejection |
|---|---|
| Defer until v0.2, providing only event loops and callbacks in v0.1 | v0.1's `net`, `net/http`, and `database/sql` would solidify around blocking APIs, and adding an async API in v0.2 would split the ecosystem into two generations of APIs |
| Rust's approach: calling an `async` function returns a future value that can be stored and combined, with `await` as an operation on values | A future value borrows its arguments, so storing it requires stating who it borrows from and how long it lives; without lifetime parameters, `Spec12.2.9` would treat it as a borrow-containing value that is nearly unusable in structs. Future values would also move, requiring `Pin` for self-referential frames |
| Stackful coroutines (a stack per task, `await` switches stacks) | As explained in `Spec26`, stack sizes, C call stack usage on coroutine stacks, and migration cannot be checked by the language; context-switch overhead and per-task memory are also higher than frames |
| Omit the `await` keyword and implicitly await when calling an `async` function inside an `async` function (Kotlin's `suspend`) | Suspension points would be invisible at call sites, violating `Spec0.2.4`: readers must know where the thread can be yielded and where cancellation can occur |
| Allow `await` only at the top level of statements (`x := await f()`, `await f()`) | Natural expressions (`if !await a() \|\| !await b()`, `await` in composite literals) would all have to be split into temporary variables; the complexity of mid-expression suspension is inside the compiler, and the rules (evaluation order, temporary lifetimes) are already fixed |
| Only destroy locals on cancellation without running `defer`; or omit cancellation in v0.1 | Only destroying locals would skip `defer conn.Close()` on timeout cancellation; adding cancellation after v0.1 would silently change the existing semantics of "code after `await` always runs", violating `Spec0.2.2` |
| Make `Var` guards across suspension points a runtime panic only, hinted by `goc vet` | Whether it fails depends on scheduling order—flaky under load and hard to reproduce in unit tests; it can be caught directly at compile time |
| Construct tasks only via `Box[move async func]`, or add prefix syntax `async f(x)` | `move async func`'s captures are read-only (`Spec19.2.4`), so captured variables cannot be moved out, and it would require a "call-once boxed function"; `async f(x)` adds extra syntax so `async` is no longer just a declaration modifier |
| Have the compiler automatically box recursive `async` functions on cycles | Heap allocations would be invisible in source, and changing call graphs could silently move allocations, violating `Spec0.2.4` |
| Support `async` methods in dynamic interfaces as well, or forbid them in both constraints and dynamic interfaces | Forbidding them in both prevents the standard library from expressing static stream abstractions; dynamic interface support requires specifying frame allocation on dynamic calls and interface value transferability, left for later |
| Allow tasks to migrate after starting (`Frame` satisfies `Sendable`) | Every local variable in the frame would have to be sendable, making `shared.Ptr` and `cell.Var` unusable in `async` functions |
| `async func main()` with a default executor built into the language | Would effectively mandate an executor in the language, violating `Spec26.1.5`; calling a library entry point from `main` suffices |
| Only warn on blocking calls in `goc vet` rather than in the language | Calling `time.Sleep` directly in an `async` function and stalling all tasks on the thread is the most common mistake, and promoting it to a compile error later breaks existing code; catch direct calls at compile time and leave transitive checking to `goc vet` |
| Provide safe primitives in v0.1 for users to write their own combinators | Requires separate rules for child frames borrowing callbacks; provide fixed-arity `Join` and `Race` in the standard library first, and leave safe primitives for later |

## Spec28. Meaning of `unsafe(…)`

| Alternative | Reason for Rejection |
|---|---|
| `unsafe(f(…))` waives the aliasing check for that call, for any `f` | The callee is checked and compiled under the assumption that "parameters do not alias one another"; its author never promised to tolerate aliasing. With an ordinary safe function `extend(dst *Vec[string], src Vec[string])`, writing `unsafe(extend(&v, v))` could pass the same `Vec` as both writable and read-only, causing the loop in the body to go out of control; if the callee later changes its implementation, such a call would silently become a memory error |
| Relax aliasing checks only for calls to `unsafe func` | `unsafe` would still have two meanings; whether an `unsafe func` tolerates aliasing would not be visible in its signature. Passing a raw pointer makes it explicit in the signature |
| Keep `unsafe(a[i])` as unchecked indexing | `unsafe` would acquire a second meaning of "altering bounds checks"; unchecked access can simply go through a raw pointer |
| Make the body of `unsafe func` automatically an unsafe context | It would no longer be visible which specific operations inside the body are unsafe |
| Allow redundant `unsafe(…)` (flagged by `goc vet`) | The count of `unsafe` occurrences is the count of places to audit; redundant ones would dilute it |
| Error on redundant `unsafe(…)` wrapping imported function calls too | A minor C/C++ library upgrade adding header annotations, or an expanded toolchain allowlist, would break previously valid goc code |
| Wrap the right-hand side when assignment is an unsafe operation: `opts.comparator = unsafe(&cmp)` | `unsafe` is attached to the safe side, contradicting "error if there is no unsafe operation inside"; `hits++` has no right-hand side and could not be written |
| Add a statement form `unsafe x = y` | Adds another syntactic form; `unsafe(place)` works with existing expression syntax and marks the exact unsafe place |

## Spec29. Obligations of Unsafe Code

| Alternative | Reason for Rejection |
|---|---|
| Omit the list, "the author of unsafe code is responsible" | What one is responsible for is undefined; what assumptions compiler optimizations (noalias, readonly) rely on would also be undefined |
| Add type-based aliasing rules (C's strict aliasing) | Limited optimization gain, and the most commonly triggered UB in C; borrow rules already give the compiler stronger non-aliasing information |
| Reading uninitialized memory byte-by-byte yields an arbitrary but definite value | Designated UB in v0.1, can be relaxed to well-defined later; the reverse is not possible |
| After converting a borrow to a raw pointer, the original borrow is no longer live, or its lifetime extends to the last use of the raw pointer | The former turns `unsafe.Of(&x)` into an off switch for borrow checking and prevents noalias optimizations; the latter requires the checker to track where raw pointers go, which fails once stored in structs or passed to C |
| Allow safe interfaces to depend on `drop` running | Violates `Spec16.2.2` |
| Switch stacks on every C call (Go's approach) | Violates `Spec0.5.1` and multiplies call overhead by dozens of times |
| Unit of auditing is only functions containing `unsafe` | Functions in the same package without `unsafe` can directly corrupt field invariants (`Reset` in 1.4) |
| Safety boundary is the type: only a type's own methods can write its fields | Inconsistent with Go's package-level visibility; same-package helpers and tests would all have to be rewritten |
| Add `unsafe` fields in v0.1 (writing them is an unsafe operation) | Only narrows audit scope without affecting safety; can be added later without breaking existing code |
| Access by name invalidates previously derived raw pointers (Rust's Stacked/Tree Borrows) | Complex rules that `unsafe` authors easily trip over; inconsistent with the C/C++ mental model, making mixed code harder to reason about |
| Pointers created from integers can only access memory not belonging to any object (strict provenance) | Idioms like exchanging pointers with C or hashing by address and recovering the pointer would be undefined; "exposing" once allows them, with cost limited to exposed objects |
| Custom memory model, or following Go's wording alone | Requires translation when sharing memory with C/C++; Go's model does not cover non-`seq_cst` atomics or C synchronization primitives |
| Provide explicit memory orderings (`Relaxed`, `Acquire`, `Release`) in v0.1 | One of the easiest areas to misuse; can be added later without breaking existing code |

## Spec30. `@extern` and Safety Boundaries

| Alternative | Reason for Rejection |
|---|---|
| `@extern` does not require `unsafe` | Any package could bypass the safety classification in `Spec32.2.2` with a single declaration, binding an arbitrary signature to an arbitrary symbol |
| `@extern` allowed only in the standard library; users must always use `import Cpp` | Bare-metal linker-script symbols and assembly routines have no headers; every FFI site would have to pull in Clang |
| Share `@extern` for internal runtime bindings | The type restrictions in 3.2 would need exceptions for hundreds of runtime bindings passing goc-internal types |
| Do not require `unsafe func` on declarations containing `unsafe.Ptr`; implicitly require `unsafe` at call sites | It would not be visible from the signature that calling requires `unsafe` |
| Require `unsafe` at every call to an `@extern` function (Rust 2021 approach) | Inconsistent with `@contract` rules; even well-encapsulated declarations would require `unsafe` at every call site, making `unsafe` lose its distinguishing power |
| Provide only fixed-width integers without the five C integer types such as `unsafe.CInt` | Without headers to check against, C types whose width varies by platform like `long` cannot be written accurately |
| Allow passing `string` and structs by value | Without headers there is no way to check struct passing conventions; whether `string` needs NUL termination and who frees it belong on the Clang-checked path |

## Spec31. C Callbacks and Exports

| Alternative | Reason for Rejection |
|---|---|
| Separate type syntax for C function pointers (e.g., `extern func(A) R`) | `unsafe.Ptr[T]` already means "C's `T*`," which is a C function pointer when `T` is a function type; adding another type syntax adds no capability |
| Require functions callable from C to carry an attribute (e.g., `@cabi`) to take their pointer | At `FuncOf` time the compiler already knows whether a thunk entry is needed; an attribute only forces the author to write an extra declaration |
| Automatically turn closures into C function pointers (runtime codegen trampolines) | Requires writable executable memory, which is impossible on bare-metal and hardened systems; C callback conventions already have a `void*` slot |
| Export using comment directives (`//goc:export`, like cgo), or `@export` without `unsafe` | Exporting is a guarantee affecting memory safety, so per `Spec3.1` it must be an attribute carrying `unsafe` |
| Panic on scheduler-using operations during callbacks on foreign threads | The language has no scheduler; foreign threads are no different from other threads (`Spec26.1.2`) |

## Spec32. `import Cpp`: Importing C/C++ Headers

| Alternative | Reason for Rejection |
|---|---|
| Require `unsafe` on every C/C++ call (Rust's approach) | Makes the C++ ecosystem unusable directly; with signature classification, more than half of C++ APIs can be classified safe automatically |
| Trust all C++ signatures (C++'s own approach) | Safety guarantees silently break down at the boundary |
| Automatically classify by signature without any attribute | Automatic classification itself is a guarantee ("this library does not store parameters and has no preconditions beyond the signature"), so omitting `unsafe` violates `Spec3.1.2`; moreover, the second guarantee is widely false in C++ (`vector::operator[]`, `front()`, `optional::operator*`, `string_view(const char*)`, `toupper(int)`, etc.) |
| Mark functions safe one by one (Rust 2024 `safe fn` inside `unsafe extern` blocks) | C++ libraries easily have thousands of functions; signature classification rules work fine—only the guarantee marker is missing. One marker per import, with exceptions excluded by contract |
| Have `@trust` cover the standard library too, or classify the standard library like ordinary libraries | The standard library has the most narrow contracts and is pulled in transitively by every import: trusting a third-party library should not implicitly trust `std::vector::front` |
| Disallow using classes with non-trivial special members by value in imports without `@trust` | Almost no classes would be usable; "no preconditions on implicit special members" is made an explicit premise (2.15 item 1) |
| Import unannotated `T*` pointing to a complete type as `?*T` (single object) | Pointer-plus-length is pervasive in C: `int sum(const int* a, size_t n)` would be classified safe and passing `&x, 10` would read out of bounds |
| Have references returned by C++ methods borrow the object read-only, or make all `const` methods returning references `unsafe func` | Read-only borrows cannot stop a `const` method from mutating a cache behind a pointer member and invalidating the reference (example in 2.5); making all of them unsafe is too strict, forcing `unsafe` even on immediate uses like `obj.Name().size()` |
| Implicitly copy classes with non-trivial copy constructors (or use a free generic function `cxx.Clone(&x)`) | Implicit copying violates `Spec0.2.4` and `Spec16.2.7` (and copy constructors have observable effects so they cannot be elided per `Spec13.1.4`); a free function is inconsistent with the `Clone` method convention for user types and cannot satisfy constraints |
| Classify classes with `mutable` members solely by whether they are trivially copyable without pointers | `mutable` members can be mutated through `*const`, causing data races when shared across threads |
| Only trivially constructible types have a zero value; all others require explicit construction | Even `var s Cpp.std.string` could not be written |
| Treat trivially copyable types with pointer members as `Owned` and their pointer members as raw pointers | Values returned from safe view-class constructors could enter `shared.Ptr` or package-level variables, letting borrows escape |
| Do not import union members (opaque only), or make both reading and writing unsafe | Any C API using unions would require `unsafe.Cast`; writing trivially copyable members is inherently safe |
| Bitwise-relocate non-relocatable classes, or call move constructors on every move | Bitwise relocation is UB for libstdc++'s `std::string`, `std::list`, and `std::mutex`; running code on move breaks `Spec16.2.3`, forcing all containers and `mem.Swap` to handle throwing or code-executing moves |
| Maintain a built-in relocatability list for the system standard library too | One mistake is a memory error in safe code, and it varies across system versions and cannot be guaranteed |
| Convert C++ exceptions to `error`, or let them propagate across goc stack frames | Signatures do not say which functions throw or what they throw—exception safety belongs on the C++ side; propagating across goc frames breaks the no-unwinding guarantee |
| Silently truncate when a `string` passed to `const char*` contains NUL, or forbid passing runtime `string`s directly | Silent truncation causes path/argument ambiguity vulnerabilities; forbidding direct passing makes common C string APIs overly tedious |
| Guarantee C layout for all structs, or guarantee it for none and require an attribute (e.g. `@repr(C)`) | Structs containing `?T` or `enum` have no C counterpart anyway, gaining nothing while losing field reordering/packing; a separate attribute duplicates the inference in `Spec30.3.2` and adds boilerplate to every struct passed to C |
| Let different packages import with different preprocessor options as distinct types; allow `//goc:cxxstdlib` only in the main package; allow dependency packages to change stdlib config macros | Distinct types prevent passing `Cpp.std.string` across packages without eliminating linker-merged ODR issues; restricting `cxxstdlib` to the main package leaves binding packages depending on system stdlib with no way to declare it; letting dependencies alter stdlib macros silently disables hardening checks relied upon by the toolchain allowlist |

## Spec33. Compilation Targets, WebAssembly, and Assembly

| Alternative | Reason for Rejection |
|---|---|
| Make `int` pointer-width (32-bit) on `wasm32` | Integer arithmetic and constant overflow in the same program would vary by target: assigning `1 << 40` or `math.MaxInt64` to `int` would fail to compile on `wasm32`, requiring Go code and stdlib rewrites and separate expected test outputs. 64-bit `int` matches Go's `wasm` port; the cost is 4 extra bytes per length and conversion at the C boundary (3.4) |
| Default target WASI 0.3 | Not finalized until June 2026 and requires LLVM 23, while the toolchain is pinned to LLVM 22; runtimes (wasmtime 46+) are not yet widespread |
| Support only `wasm32-unknown-unknown` and let non-browser hosts write their own glue | Files, clocks, random numbers, and stdout would have to be reimplemented for every host; WASI is already the common interface for server and edge runtimes |
| Error at compile time for syscalls missing on WASI | Portable packages (`os`, `net`) would have to split files by target even though most programs never call the missing ones; returning errors at runtime matches Go's wasip1 port |
| Use a new attribute `@import("m", "f")` for two-argument imports | Its guarantees, signature rules, and call safety are identical to `@extern`, differing only in symbol naming; one attribute with two forms means `goc audit` only has one place to check |
| Allow arbitrary characters in imported module and function names | Names enter link symbols; restricting characters ensures no C identifier can collide with them and diagnostics need no escaping |
| Include inline assembly in v0.1 | Register constraints, clobber lists, and interaction with borrow checking would require a whole separate rule set; separate assembly files with `@extern` keep the guarantee scoped to that declaration |
| Follow Go: bodyless declarations are assembly-implemented without an attribute | It would not be visible that there is an uncheckable guarantee (the signature), and `unsafe`/auditing could not find it; `@asm`, like `@extern`, carries `unsafe` |
| Have `@asm` use goc's internal calling convention so `string`, slices, and structs pass by value | The internal calling convention is not part of the language and can change (`Spec30.3.8`); the C calling convention already handles slices (pointer plus length) and is familiar to assembly authors on every architecture |
| Require `@asm` functions to have definitions only when called | Missing definitions would go unnoticed until actually called on some target; declarations and assembly files are selected together by target, and checking all of them costs only one symbol-table scan |
| Reuse `@extern` symbol names without `@asm` | Symbols are global: two packages each defining `asm_add` would collide at link time, and the name gives no hint of ownership; the compiler wouldn't know which symbols assembly should define, turning missing ones into link errors |
| Name symbols `goc.asm.P.f` (with dots, like WebAssembly imports) | `.S` macros need `##` token pasting to form symbols, which cannot paste names containing `.` |
| Reuse the compiler's internal package-path encoding (replacing non-alphanumerics with `_`) | Not injective: `a_b/c` and `a/b_c` produce the same name |
| Allow `//goc:build` inside assembly files | Would require parsing directives inside assembly comment syntax, which differs by architecture (`#`, `;`, `//`); filename suffixes are sufficient |
| Let `-target` override `//goc:target` | A target fixed in source (bare-metal linker scripts, host imports) makes little sense on another target; silent overriding would only yield a binary that links but cannot run |
| Report panics on `wasm32-unknown-unknown` by calling a host-imported function | Every module would gain an extra import and fail to instantiate if the host omits it; writing to a buffer and trapping lets the host read it on demand |

## Spec34. Diagnostics: Panic Reports, Fatal Signals, and Profiling

| Alternative | Reason for Rejection |
|---|---|
| Unwind the stack on panic to print the stack trace (`libunwind`, `_Unwind_Backtrace`) | Unwinders allocate and take locks (`dl_iterate_phdr`), violating `Spec22.1.2`; frame pointers are always preserved, so walking frame pointers suffices |
| Parse DWARF in-process on panic | Requires memory allocation, violating 1.3; on macOS DWARF is not in the executable and dSYM is usually absent in deployment |
| Invoke external `llvm-symbolizer` on crash | Absent on users' machines; `fork`/`exec` mid-panic is unsafe |
| Use only the symbol table | Lacks line numbers and inlined frames, and disappears after `strip`; kept only as a fallback when no location table exists (2.6) |
| Pass the location as an argument to the runtime at every check site | Only locates the faulting frame while other frames still lack locations; used only to pass values (4.5) |
| Print hexadecimal arguments like Go | In optimized code arguments are long gone from their original slots, so printed values are often wrong (violating 1.1); needed values are passed explicitly at check sites per 4.5 |
| Print only the faulting function by default, requiring an env var for stack traces (Rust's `RUST_BACKTRACE`) | Usually unset on the first production crash, losing the most needed information until reproduced |
| Write the report first, then non-blockingly try to flush stdout | Program's own output appears after the report, reading as if the program kept running after panic; also drops the whole buffer silently if another thread merely happens to be writing a line (`Spec22.2`) |
| Print source snippets in reports by reading source files from disk | Production machines usually lack source files, or they may have changed; location tables store only display paths, not build-time paths. See 12 |
| Have `Var` record borrow sites only in `-debug` builds | Conflicts often occur only on production paths (reentrancy, interleaving tasks on one thread), so release builds would lose the "still held by" half of the report (4.6) |
| Have `Var` record the locations of all still-held shared borrows | Would require allocating a record per borrow and finding/removing itself on release, making every `Borrow` and release expensive; the most common conflicts are one exclusive or one shared borrow, which are already exact (4.6) |
| Pass call-site location in a thread-local when calling `@track_caller` functions via function values or interfaces | Every indirect call would pay an extra thread-local write, which is a function call on macOS; slows all indirect calls for the sake of a few functions |
| Bundle a custom profile viewer | pprof tooling is already complete; format compatibility is more useful (1.5) |
| Reconstruct suspension locations via a "state number → location" table: record one entry per suspension point and read LLVM's stored suspension index from the coroutine frame | Frame offset of the index and the mapping from indices to suspension points are internal details of LLVM coroutine lowering that vary across LLVM versions and optimizations, giving wrong locations if misread (violating 1.1); nor does the table know the next awaited coroutine. Two stores per suspension are negligible |
| Have the snapshotting thread read other threads' task tables directly | That thread might be freeing the coroutine frame of a just-finished task; reading inside its own signal handler prevents concurrent modification |
| Write execution traces in Perfetto protobuf | Requires shipping TrackEvent encoding just for smaller files; JSON opens in both viewers and is human-readable. Can be added later (12) |
