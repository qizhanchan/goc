# Design philosophy

goc is a systems language that reads like Go, links with the C and C++
ecosystem as if it were part of it, and is memory-safe without a garbage
collector. The name is Go + C. This document says why the language looks the
way it does: which goals it serves, which goal gives way when they collide,
and how a short list of principles settled the hard decisions. The rules
themselves are in [`docs/spec/`](../spec/00-overview.md); `SpecN.X.Y`
references below point there.

## 1. Three goals, in a fixed order

1. **Go's productivity.** Syntax, reading experience and number of concepts
   stay as close to Go as the other two goals allow.
2. **The C/C++ ecosystem, directly.** Embedded firmware, databases, numerical
   libraries and model inference are written in C and C++. goc programs call
   them without a binding generator or a hand-written shim layer (`Spec32`):
   the examples call SQLite, RocksDB, ONNX Runtime and llama.cpp this way.
3. **Rust-level memory safety, without garbage collection.** Programs that
   do not write `unsafe` have no memory errors and no data races.

When the goals collide, the order is fixed (`Spec0.1.1`):

> **memory safety never gives way > C/C++ interoperability > looking like Go**

Most of goc's design decisions follow from this order. Go's syntax is kept
until it conflicts with safety or with C/C++; then the syntax changes, and the
change is written where the reader can see it. The order also says what goc is
*not* trying to be:

- **Not source-compatible with Go.** goc keeps Go's style. It does not promise
  that Go code compiles unchanged, and it gives up Go features that cannot be
  made safe without a garbage collector or a built-in scheduler.
- **Not a C++ successor.** goc does not aim to migrate C++ code automatically.
  It uses C++ libraries as they are; it does not replace them.
- **No growable stacks and no built-in preemptive scheduler.** Code runs on
  the platform's thread stacks, as C does.

## 2. Where the new syntax comes from

Memory safety divides into five kinds. Go already provides three; goc's new
syntax and type rules exist almost entirely to add the other two
(`Spec0.1.2`):

| Kind | Go | goc |
|---|---|---|
| Type safety | Mostly | Kept; the `unsafe` boundary, unnarrowed nulls and torn concurrent reads are closed too |
| Initialization safety | Zero values | Kept; types with no zero value get definite-assignment checks |
| Spatial safety | Bounds checks, no pointer arithmetic | Kept; raw pointer arithmetic only inside `unsafe` |
| **Temporal safety** | The garbage collector | Ownership, exclusive borrows, deterministic destruction (`Spec12`–`Spec16`) |
| **Data-race safety** | None at the language level | Inferred type properties `Owned`, `Sendable`, `Shareable` plus a thread model (`Spec11`, `Spec17`, `Spec26`) |

So a new construct has to close a gap in temporal or data-race safety, or
reach C/C++. A construct that only makes something shorter to write has to
argue much harder.

## 3. The core model in one page

- **Values own, pointers borrow.** A `*T` is only ever a borrow: `*const T`
  reads, `*T` writes exclusively. Ownership lives in values and in library
  types: `Box[T]` (heap), `Vec[T]` (growable array), `map[K]V`, `string`
  (immutable, reference-counted), `shared.Ptr[T]`. A `[]T` is a view into someone
  else's storage, not an owner (`Spec5`, `Spec10`).
- **Borrows are checked without lifetime variables.** The checker works on the
  compiler's control-flow graph with non-lexical lifetimes. A function's result
  borrows from its parameters by elision rules, or by an explicit
  `from a, b` clause when the rules cannot tell (`Spec12.2.7`). There is no `'a`
  syntax to learn.
- **Value parameters are read-only borrows.** Passing a value does not copy or
  move it unless the code says `move`. The callee cannot change the caller's
  value through a value parameter (`Spec13`).
- **Absence is a type.** `?T` is separate from `T`'s zero value. It is
  narrowed by data flow (`if p != nil`), and has `??` and `?.` (`Spec6`).
  `nil` exists only where a type can be absent (`Spec7`).
- **Sum types.** `enum` variants carry payloads, and switches over them must be
  exhaustive (`Spec8`).
- **Interfaces are used in three ways:** as generic constraints
  (`[T I]`, static dispatch), borrowed (`*const I`, `*I`) or owned
  (`Box[I]`). A bare `I` is not a value type (`Spec23`).
- **Reflection happens at compile time.** `meta.Fields[T]()`, `const for` and
  `const if` expand code per type; there is no run-time reflection
  (`Spec25`). `fmt` and `encoding/json` are written this way.
- **Destruction is deterministic.** Values are destroyed at the end of their
  scope, in reverse order. User types take part with `drop` (`Spec16`).
- **Panics end the process.** There is no `recover` (`Spec22`).

## 4. Six principles

The spec ranks six principles for settling design questions (`Spec0.2`). Each
is listed with the kind of decision it has settled.

### 4.1 Memory safety never gives way

If code without `unsafe` can have a memory error or a data race, that is a
bug in the language, and it is fixed before anything about convenience.

In practice the unsafe surface is small, explicit and auditable. Every unsafe
operation is written inside `unsafe(...)` at the place it happens (`Spec28`).
A function that is unsafe to call can be called only from there. C and C++
functions are graded by their signatures: some are imported as safe, and the
rest need a contract or an explicit `unsafe @trust` (`Spec32.2.2`,
`Spec32.2.13`). `goc audit` lists every one of these sites in a package.
Code that leaves the safe language takes on written obligations (`Spec29`).

### 4.2 Strict subset first

After v0.1 the syntax should not break. So when a construct is in doubt, it is
**forbidden and reserved**, not allowed and hoped for. Relaxing a rule later
only lets more programs compile. Tightening one later breaks code that already
works. For example, v0.1 does not evaluate ordinary function calls at compile
time (`Spec25`). It can add that later without changing what any accepted
program means.

### 4.3 Same form, same meaning

Code that is written the way Go writes it either means what it means in Go
or does not compile. It never silently means something else. Integer division
and shifts, Go 1.22's per-iteration loop variables, and string and map
behaviour follow Go. Evaluation order is fixed strictly left to right where Go
leaves it open (`Spec1`).

The converse matters as much. If goc cannot give a Go construct Go's meaning,
it does not reuse Go's syntax for it. `go`, `chan` and `select` are reserved
words with no syntax at all (`Spec26.1.1`). Without a scheduler in the
language they could not mean what they mean in Go, and a lookalike with
different semantics would be worse than nothing (see 5).

### 4.4 Ownership events are visible where they happen

A reader should see, on the line where it happens, that a value moved or that
an object was emptied. They should not have to look up the callee's signature
or the variable's type. So a move is written `move x` at the use site, and a
parameter that keeps a borrow or takes ownership is a `move` parameter in the
signature (`Spec14`, `Spec15`). Taking a value out leaves its zero value behind
and is written with `mem.Take`.

This principle replaced an earlier one. Until 2026-12-07 the design marked a
consuming parameter in the signature (reusing `var`), and moves at call sites
were implicit, as in Rust. That stayed closer to Go's look. A review of the
v0.1 draft reversed it: keywords that show ownership beat syntax that looks
like Go but hides it. The cost is a few more keywords. In return, the reader
of a call site knows what the call does to its arguments.

### 4.5 The runtime matches C/C++; the language is only the base layer

goc uses the platform's C calling convention, the platform's thread stacks
and a replaceable allocator. It has no garbage collector and no mandatory
scheduler. Every implicit heap allocation shows in a type (`Box`, `Vec`,
`map`, string concatenation, a call through a boxed function value). A goc
function can be called from C, and a C function from goc, at the cost of an
ordinary call; no thread has to be attached to a runtime first.

Concurrency models and executors are libraries, not language (`Spec26`,
`Spec27`): a user picks the one the problem needs.

### 4.6 The spec outranks the standard library

The standard library is the first large user of the rules, so it tests them
and reports problems back ([`docs/std/03-spec-feedback.md`](../std/03-spec-feedback.md)).
It does not get to loosen a safety rule because its current code would be
easier that way.

## 5. A case study: concurrency, decided three times

Concurrency is where the principles were tested hardest, and the decision
changed twice before it settled.

1. **Go's model, as a library (2026-12-03).** The first prototype had a
   stackful task scheduler, channels, `select` and scoped cancellation:
   Go's model, with a fixed-size stack per task.
2. **Threads only (2026-12-08).** That model needed a scheduler in the
   runtime (against 4.5). Without one, `go` and `chan` could not keep their Go
   meaning (against 4.3). So the language dropped `go`, `chan`, `select`,
   `<-` and the task runtime. The only unit of execution the language knows
   is the OS thread. Thread boundaries are written in signatures through the
   `Sendable`, `Shareable` and `Owned` properties, which the compiler infers
   for every type (`Spec11`, `Spec26`).
3. **`async`/`await` as stackless coroutines (the same day).** Prototypes of a
   key-value web service compared a callback design, a hand-lowered state
   machine and compiler-lowered coroutines (they are kept in `bench/kvproto`).
   The comparison put `async`/`await` into v0.1. The compiler lowers an
   `async` function to a stackless coroutine whose frame holds the locals and
   borrows that live across a suspension point. There are no future values
   in the language. Executors are ordinary libraries: `std/future` defines the
   protocol, `std/eventloop` wraps kqueue and epoll, and `std/exec` runs one
   event loop per core (`Spec27`, [`docs/std/02-concurrency-and-async.md`](../std/02-concurrency-and-async.md)).

The final design is less like Go than the first one. It is the one the
principles allow: no scheduler in the language, no Go syntax with a
different meaning, and borrows across `await` checked like any other borrow.

## 6. How the work is run

The language principles have engineering counterparts. They were written into
the first roadmap and are still followed.

- **Measure, then optimize.** Profiling (pprof-format CPU, heap, blocking
  and task profiles) existed from the second day. Benchmarks compare goc with
  Go and with C/C++ versions of the same program (`bench/`,
  `scripts/stdlib_check.sh`), and a phase is done only when its result can be
  measured.
- **Less is more.** A feature needs a demo or a profile that shows it is
  needed. Features nobody uses are removed, and a construct that cannot be
  given an equivalent meaning is not kept (see 5).
- **Use it yourself.** Tools are written in goc as soon as goc can express
  them: the command-line driver, `fmt`, `vet`, the language server and the
  compiler itself (see [02](02-from-llvm-to-self-hosting.md)). The compiler is
  the largest goc program and, through LLVM and Clang, the largest user of
  goc's C/C++ interop.
- **Design and implementation move together.** A design change found during
  implementation goes into the spec first. Each spec document ends with an
  "implementation gaps" section that lists what the compiler does not yet do.
- **Reuse what costs nothing to reuse.** goc writes its own front end and
  middle end. It does not write its own back end or C++ parser: LLVM and Clang
  are already the best at both, and the C/C++ interop goal needs Clang anyway.
