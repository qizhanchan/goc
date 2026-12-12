# C and C++ interop

The second of goc's goals is to use C and C++ libraries directly, without
binding generators or hand-written glue. This page shows how a header becomes
goc declarations, how calls are made, and where the safety line falls. The
rules are in `Spec30` (`@extern`), `Spec31` (callbacks and exports) and
`Spec32` (`import Cpp`).

## 1. Three ways in

| You have | Write | Safety |
|---|---|---|
| A C or C++ header | `import Cpp library "x.h"` | Each function is graded by its signature (section 4) |
| A header whose signature says too little | `unsafe @contract func Cpp.f(...)` | The contract replaces the derived signature; the compiler checks that the ABI matches |
| No header (assembly, a symbol from elsewhere) | `unsafe @extern("sym") func f(...)` | You vouch for it |

A small example, from `examples/16-sqlite`:

```go
//goc:ldflags -lsqlite3
package main

unsafe @trust
import Cpp library "sqlite_shim.h"

// sqlite3_open's `sqlite3**` is just a raw pointer to the header; the
// contract says it is an out parameter that receives a nullable handle.
unsafe @contract
func Cpp.sqlite3_open(path string, db *?*Cpp.sqlite3) int32
```

## 2. From header to declarations

```
 import Cpp library "rocksdb/db.h"
        │
        ▼
 bin/goc-clang (bridge/clang, links libclang)
   ├─ parse the header as C, else as C++20
   ├─ print a line manifest:  F|ns.f|ret|params|…   C|ns.T|size|align|flags
   │                          K|ns.T|… (ctor)  D|… (dtor)  X|… (method) …
   ├─ write extern "C" wrappers for C++ entry points and inline functions
   └─ compile them into an archive and LLVM bitcode, cached in $GOCCACHE
        │
        ▼
 compiler/cpp.goc reads the manifest → extern functions and types in the checker
 compiler/codegen_cpp.goc → calls the wrappers; class values with their ctor/dtor
 link: the wrapper bitcode is linked into the goc module, so LLVM inlines it
```

Design choices worth knowing:

- **The compiler never links Clang.** Header parsing happens in a separate
  process, and the result is plain text. The compiler stays a goc program with
  a small C surface. The manifest can be read, diffed and cached.
- **C++ goes through `extern "C"` wrappers.** C++ symbols are mangled and
  C++ calling conventions are not C's. So every constructor, destructor,
  method, overload and template instance gets a small C wrapper, compiled by
  Clang. Templates are instantiated by Clang, which knows how.
- **Wrappers cost nothing at run time.** They are linked into the goc module
  as LLVM bitcode, so LLVM inlines them the way C code inlines a header
  function. Calling a `static inline` C function this way matches C's speed;
  before bitcode linking it was about 20% slower.
- **One C/C++ configuration per build** (`Spec32.2.16`). Every header in a
  build sees the same macros and the same standard library, and a type with
  one name must have one definition. The manifest carries definition hashes to
  enforce this.

## 3. Types across the boundary

- **Scalars, enums and trivially copyable structs without pointers** cross
  by value. A goc struct whose fields are all C-layout types has exactly
  the C layout (`Spec32.2.10`), and `@packed`/`@align(n)` match C's
  attributes.
- **Classes that own data** (`std::string`, `std::vector<T>`,
  `std::unique_ptr<T>`, classes with user-defined copy or destruction) are
  move-only values in goc. Their destructor runs when the goc value is
  dropped. A copy constructor becomes an explicit `Clone()`, because goc never
  copies implicitly what C++ copies implicitly (`Spec32.2.7`).
- **Relocation.** goc moves values by copying bytes. A C++ class whose move
  constructor fixes up pointers into itself (libstdc++'s `std::string`
  points into its own buffer) cannot be moved that way. Such classes are
  marked *not relocatable* and can only be constructed in place: in a
  local, a `Box`, or a field (`Spec32.2.9`, `Spec11.1.6`). `goc-clang`
  detects them conservatively, and `unsafe @relocatable(Cpp.T)` asserts the
  opposite.
- **References are borrows.** A `const T&` parameter is `*const T`, and a
  `T&` parameter is `*T`, borrowed for the call. A reference returned by a
  method borrows from `this`.
- **Strings.** A goc `string` passes to a `const char*` parameter as a
  NUL-terminated copy. `std::string_view` and `std::span<T>` parameters are
  goc views.
- **Exceptions stop at the boundary.** goc frames do not take part in C++
  unwinding. An exception that reaches a goc frame ends the process like a
  panic, with `what()` in the message (`Spec32.2.11`).
- **Subclassing.** `unsafe @implements(Cpp.T)` makes a goc type a C++ subclass with
  a real vtable, so C++ code can call back into goc through virtual methods.

## 4. Where the safety line is

A C function's signature rarely says enough to make a call provably safe.
A `T*` does not say whether it points to one object or an array, or whether
the callee keeps it. So `import Cpp` grades each function by its signature
and takes the strictest grade over its parameters and result
(`Spec32.2.2`):

| C/C++ parameter or result | Imported as | Safe? |
|---|---|---|
| Scalar, enum, pointer-free trivially copyable struct | value | yes |
| Owning class (`std::string`, `std::vector`, …) | move-only value | yes |
| `T&`, `const T&` parameter | `*T`, `*const T`, for the call | yes |
| `std::string_view`, `std::span<T>` parameter | `[]const byte`, `[]T` | yes |
| `T*` with Clang bounds annotations (`__single`, `__counted_by(n)`) | `?*T` / `*T`, or a view combined with `n` | yes |
| A returned reference with `[[clang::lifetimebound]]` | borrows the annotated parameter | yes |
| Any other `T*`, `void*`, `T**` | `unsafe.Ptr[T]` | no |
| Function pointer | `unsafe.Ptr[func(...)]` | no |
| C variadic function | callable with scalars and pointers | no |

A function graded "no" is an `unsafe func`: call it inside `unsafe(...)`, or
write a contract that says what the pointers mean. Even a function graded
"yes" is safe only under two assumptions that a signature cannot express:
its arguments do not escape the call, and it has no preconditions beyond its
types. So a function counts as safe only if **someone vouches for it**:

- for the C standard library, POSIX and the C++ standard library, the
  toolchain's own reviewed list. That list adds run-time checks where the
  standard has preconditions: `vector::operator[]` bounds, `front()` on an
  empty container, dereferencing an empty `optional` or `unique_ptr`;
- for a third-party header, the importer, by writing `unsafe @trust` on the
  import;
- otherwise, a per-function `unsafe @contract`.

`goc audit` lists every `@trust`, `@contract`, `@extern` and `unsafe(...)`
in a package, with what each one lets through. `tools/classify_cpp.py`
applies the grading rules to whole headers to measure how much of a real
library (SQLite, RocksDB, ONNX Runtime) imports as safe.

## 5. The other direction

goc functions can be exported to C (`unsafe @export`) and passed as C
callbacks (`unsafe.FuncOf`, `Spec31`). C may call them on any thread,
including threads goc did not create. Because the language has no scheduler
and no per-thread runtime state, such a thread needs no attaching or setup
(`Spec31`, `Spec26.1.2`). Virtual-method callbacks (comparators, listeners)
use `unsafe @implements`. `tests/goc/spec/AC_c_callbacks.goc` exercises
these.

## 6. The compiler as an interop user

The compiler is itself a C/C++ interop program. It reaches LLVM through
`@runtime`/`@extern` declarations of the C bridge (`compiler/llvm.goc`),
reaches Clang through `goc-clang`, and links both. Stage 0 of the bootstrap
reached the same bridge through `import Cpp`
([02](02-from-llvm-to-self-hosting.md), section 5.1).
