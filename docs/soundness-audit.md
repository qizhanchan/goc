# Combinatorial Soundness & Syntax Audit Methodology

This document describes the brute-force combinatorial testing methodology used to uncover semantic, borrow-checking, memory-safety, and codegen bugs in `goc`, together with the reusable test generators stored under `tools/audit/`.

## 1. Core Idea: Orthogonal Grammar × Semantics Matrices

Rather than random text fuzzing (which rarely gets past parsing and type checking), we extract orthogonal axes directly from the compiler's own AST and type definitions (`compiler/ast.goc`: `Ex*`, `St*`; `compiler/types.goc`: `TK*`) and cross-multiply them into small, self-contained `.goc` programs run in parallel against `bin/goc`:

1. **Sanity-check the preamble first**: Every script verifies that its shared type/helper preamble compiles cleanly (`bin/goc -check` exits `0`) before running the matrix, preventing false negatives caused by broken test fixtures.
2. **Parallel execution**: Each cell is compiled in an isolated temporary directory via `ProcessPoolExecutor`. Because `bin/goc -check` takes ~50 ms per file, a 1,000-case matrix finishes in ~10–15 seconds.
3. **Exploit-verify every suspicious accept**: When a compile-time matrix unexpectedly accepts a case, promote it into a runnable binary under the runtime memory-safety oracle to distinguish real memory corruption / LLVM IR crashes from intended language behavior.

## 2. Three-Tier Automated Oracles

### Tier 1: Compile-Time Negative Oracle (`bin/goc -check`)
For matrices whose cells should all be rejected (e.g. writing to non-places, moving out of borrowed storage, invalid `goto`, duplicate declarations):
- Exit `1` -> expected diagnostic.
- Exit `0` -> **silent-accept / soundness candidate** (inspect against `docs/spec/` and test at runtime).
- Exit `∉ {0, 1}` -> **compiler crash**.

### Tier 2: Frontend / Codegen Consistency Oracle (`bin/goc build -O 0`)
For any program that passes `-check`:
- `"llvm compile failed"` or non-`{0, 1}` exit -> **frontend/codegen mismatch** (frontend accepted a form that lowering cannot emit valid LLVM IR for).

### Tier 3: Runtime Instrumented Drop / UAF / Leak Oracle (`D`)
To catch lifetime, drop-ordering, ownership-transfer, and unwind bugs in a single run, generate programs around a move-only tracker type `D`:

- **Construction (`mk()`)**: allocates a monotonically increasing positive `id`, records `live[id] = true`, increments `totalCreated`.
- **Every read/method (`Get`, `Mut`, `Val`, `Consume`, `Self`)**: asserts `id > 0 && live[id]`. Immediately catches **Use-After-Free (UAF)**, zeroed/moved-out reads (`id == 0`), poisoned reads (`id == -999`), and dangling heap garbage.
- **Destructor (`drop (d *D)`)**:
  - Asserts `d.id != 0` -> catches **Zero-Drop** (dropping uninitialized/moved-out storage).
  - Asserts `live[d.id] == true` -> catches **Double-Drop**.
  - Deletes `d.id` from `live`, overwrites `d.id = -999` (poison), increments `totalDropped`.
- **Post-case check (`checkClean`)**: after the test function returns (including after `runtime.Catch`), asserts `totalCreated == totalDropped && len(live) == 0` -> catches **any Memory Leak**.
- Wrap `D` inside every owning container/wrapper (`Box[D]`, `Box[I]`, `shared.Ptr[D]`, `Box[func()]`, local `move func()`, `Vec[D]`, `[2]D`, `map[int]D`, `?D`, `?Box[D]`, `?Box[I]`, `struct`, `enum`, `cell.Var[D]`, `shared.Var[D]`) and combine with every control-flow and panic site.

### Auxiliary Runtime Oracle: Map Read-No-Insert
Execute every read form (`m[k]`, `m[k].f`, `m[k].a[i]`, `m[k].Get()`, `m[k].a[:]`, `range m[k].v`, `&m[k]`, nested `m2[k1][k2].f`, `switch`/`if`/`defer` args) on an empty map and assert `len(m) == 0` after every statement.

## 3. Reusable Audit Suites (`tools/audit/`)

Run all suites (or specific ones by name):

```sh
python3 tools/audit/run_all.py
python3 tools/audit/run_all.py suite3_drops suite3b_drops suite6_deep
# Override compiler binary if desired:
GOC=/path/to/goc python3 tools/audit/run_all.py
```

| Script | Matrix & Target Bug Classes |
|---|---|
| `tools/audit/suite1_lvalue.py` | **Lvalue / Place / Mutability Matrix (~850 cases)**: Non-place & read-only base expressions (`T{}`, `f()`, `*mkBox()`, `mkVec()[0]`, `T(x)`, `a ?? b`, `unsafe(...)`, `*const`, `[]const`, `shared.Ptr`, `RefGuard`, `range` elems, narrowed `?T`, sliced temporaries) **×** mutating/addressing ops (`=`, `+=`, `++`, `.Mut()`, `&x`, `mem.Take`/`Replace`, parallel assign, `for ... = range`, `unsafe(...) =`, `.a[:][0] =`) + `string`, `?.`, `move` receiver, and deep read-only edge cases. |
| `tools/audit/suite2_moves.py` | **Silent-Move & Borrow Soundness Matrix (~980 cases)**: Non-movable / borrowed sources of move-only `M` (`*M`, `*const M`, `[]M`, `[]const M`, `v[0]`, `m[k]`, `shared.Ptr`, `RefGuard`/`RefMutGuard`, `*pt(p)`, `vw(v)[0]`, globals, read-only params, `range` elems, narrowed `?M`, enum switch) **×** ownership-taking consumers (`:=`, `=`, `return`, `eat`, `Box`, composite literals, `append`, `??`, `?.`, `.Consume()`, `defer`, `move func`, `unsafe(...)`) + double-move & borrow-invalidation cases. |
| `tools/audit/suite3_drops.py` | **Runtime Drop / Leak / Double-Drop / UAF Matrix (~200 cases)**: Owning types (`D`, `Box[D]`, `Box[I]`, `shared.Ptr[D]`, `Box[func]`, local `move func`, `Vec`, `[2]D`, `map`, `?T`, `struct`, `enum`) **×** calls, derefs, overwrites, self-assigns, swaps, short-circuit ops, `defer`, `runtime.Catch`, `unsafe.ClosureOf`, `mem.*`, `for range`, `if`/`switch`/`for`, `goto`, and extended temporary borrows. |
| `tools/audit/suite3b_drops.py` | **Control-Flow & Panic-Mid-Eval Drop Matrix (~110 cases)**: Enum & interface `switch v := x.(type)`, every control-flow expression slot (`if`/`else if`/`for` init-cond-post/`switch` tag & cases/tagless `switch`/multi-return), mid-expression panic sites (parallel assign, `v[99]`, `a[i]`, `m[boom()]`, `defer`, `append`, binary ops), and nested `?.` chains (`?.oin?.d`, `?.b`, `?.bf`, `?.bi`). |
| `tools/audit/suite4_semantic.py` | **Semantic / Syntax / Map Matrix (~110 cases + runtime)**: Enum/interface type switches, duplicate names/fields/keys/cases/labels, unused values, `?T` narrowing invalidation, `goto` scope/declaration rules, deep read-only checks, plus the Map Read-No-Insert runtime oracle. |
| `tools/audit/suite5_exploits.py` | **Runtime Exploit Harness (~50 cases)**: Compiles and executes candidate holes (borrowed `move` receivers, enum switch invalidation, string `&s[0]`, `goto` into narrowed blocks, slice OOB RHS temps, variadic/closure/defer edge cases) under the `D` oracle. |
| `tools/audit/suite6_deep.py` | **Sibling-Path & LLVM Crash Probes (~70 cases)**: Targeted follow-ups around `switch`, `defer`, parallel assignment panics, `Box[I]`-to-interface assertions, `?Box[W]?.d`, `unsafe.Of`, and `goto`/const-eval/type-system crash inputs. |
| `tools/audit/suite7_drop_borrows.py` | **Drop Sees a Borrow (~1,200 cases)**: every way to hold a value whose type has a `drop` and a borrow (variable, field, array, `Vec`, `map`, `?T`, enum, `Box`, generic instance, closure capture, moved, swapped, deferred, temporary) **×** every way its origin can go away first (assignment, growth, move, `mem.Take`, swap, inner scope, back edge, early return, caught panic, overwrite of the holder). Each holder's legal twin (destroyed or moved away first) must run clean, and so must every accepted use of a temporary. |
| `tools/audit/suite8_operands.py` | **Operand *k* Borrows, Operand *k*+1 Changes (~2,400 cases)**: every construct with several operands (literals, calls through functions, methods, closures and interfaces, receivers, `append`, multi-assignment, `return`, operators, indexing, `defer`, `x op= y`) **×** the ways an operand can hold the borrow **×** the ways a later one can change its origin; and the same with an operand that only reads, or with the changing one first, which are legal. |
| `tools/audit/suite9_moved_parts.py` | **Parts of a Moved Place (~400 cases)**: every way a variable, field, element or `Box` can be moved away **×** every use or assignment of a part of it; the legal twins (assigned again as a whole, other fields) count drops, so that each value is destroyed exactly once. |

Suites 7–9 state what each case must do (`tools/audit/borrow_oracle.py`) and exit non-zero when one does otherwise; the others print what was accepted, to be read.

## 4. Ideas for Continuing Iteration

When adding new language features or auditing deeper layers, extend `tools/audit/` along these additional axes:

- **Generics & Monomorphization**: Instantiate every matrix above with generic type parameters `[T any]`, `[T Copy]`, `[T Owned]`, `[T Sendable]`, type packs `...any`, and `const if` / `const switch` branches.
- **`async` / `await` Cancellation**: Pair the `D` drop tracker with `future.New(...)` + `fr.Cancel()` at every suspension point (temporaries in arguments, receivers, `switch` cases, `?.`, `??`, `for range`, `defer`).
- **Differential `-O 0` vs `-O 2` + Sanitizers**: Compile passing runtime oracle programs at both `-O 0` and `-O 2` and under `-sanitize=address` / `-sanitize=thread` to catch optimization-sensitive UB, missing `noalias` exclusions (`HasIntMut`), and stack-slot reuse bugs.
- **Closure & Capture Matrix**: Cross-multiply capture modes (read-only borrow, mutable borrow, `move` capture, `Box[func]`, stack-env callback, frame-env closure, escaping closure) × call patterns (`f()`, `(*f)()`, `defer`, panic in arg, same-call alias with `&x`, recursive self-capture).
- **C / C++ Interop (`import Cpp`)**: Cross-multiply non-trivial C++ classes held by value with `Vec`, `map`, `?T`, `enum`, `Box`, `?.`, `??`, `defer`, `switch`, and caught panics using a C++ destructor counter oracle analogous to `D`.
