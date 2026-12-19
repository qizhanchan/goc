# Spec3. Attributes, Build Directives, and Tags

There are three kinds of annotations in source code, each serving a distinct purpose:

| Annotation | Syntax | Audience | What It Changes |
|---|---|---|---|
| Attribute | `@name(args)`, written before a declaration | Compiler | Semantics or layout of that declaration |
| Build directive | `//goc:name args`, written in the file header | Build tool | How the package is compiled, linked, and run, and which files participate |
| Tag | String literal after a field | Libraries (via `meta`) | Changes nothing; stored by the compiler without reading |

Attributes do not use Go-style comment directives; build configuration still uses comment directives because it does not belong to any single declaration. Every **obligation** (an assertion affecting memory safety) must be an attribute with `unsafe`, never hidden inside a comment.

## 1. Attributes

### 1.1 Syntax and Placement

```
Attribute = [ "unsafe" ] "@" identifier [ "(" [ AttrArg { "," AttrArg } ] ")" ] .
AttrArg   = Expression | Type .
```

- Attributes are written before the declaration they modify; multiple attributes may be stacked, each on its own line or together.
- Declarations that can be annotated: package-level functions, methods, types, variables; struct fields; `import Cpp` imports.
- The set of attributes is closed (`1.2`). Unknown attribute names, invalid placement, wrong argument count or kind, and duplicate attributes are all compile errors.
- Whether each attribute carries `unsafe` is fixed (table in `1.2`). Omitting `unsafe` on an attribute that requires it, or writing `unsafe` on one that does not, is a compile error (same as `Spec28.2.2`: extraneous `unsafe` dilutes audits). Exception: if an attribute is later relaxed to not require `unsafe`, the old form with `unsafe` only emits a warning.
- Users cannot define custom attributes.

### 1.2 Attributes in v0.1

| Attribute | Annotates | Arguments | Meaning | Reference |
|---|---|---|---|---|
| `unsafe @extern("sym")` | Package-level function without body | Symbol name | Binds to a C linkage symbol | `Spec30` |
| `unsafe @asm` | Same as above | None | Function body is in an assembly file of this package; symbol is determined by package and function name and checked to be defined before linking | `Spec33.3.3` |
| `@runtime("sym")` | Same as above, standard library only | Symbol name | Binds to an internal runtime entry point | `Spec30.3.8` |
| `unsafe @export("sym")` | Package-level function with body | Symbol name | Exports this symbol using the C calling convention | `Spec31.1.4` |
| `unsafe @contract` | `func Cpp.Name(…)` declaration | None | Supplies a safe signature for a function in a header | `Spec32.2.13` |
| `unsafe @assume(P, …)` | Type declaration | `Sendable`, `Shareable` | Asserts that this type satisfies these property constraints | `1.3`, `Spec11` |
| `@assert(P, …)` | Type declaration | `Copy`, `Zero`, `comparable`, `Owned`, `Sendable`, `Shareable`, `CLayout` | Reports an error at the declaration if derived properties do not satisfy `P`; does not alter derivation | `1.5` |
| `unsafe @trust` | `import Cpp` import | None | Guarantees that functions seen through this import conform to the assumptions of automatic signature-based classification | `Spec32.2.3` |
| `unsafe @relocatable` | `import Cpp` import | One or more C++ types | Asserts that these C++ classes are bitwise relocatable | `1.6` |
| `unsafe @implements(Cpp.X)` | Struct type | A C++ class | Lays out as a subclass of `X` and checks that its pure virtual functions are overridden; obligations in `1.4` | `1.4`, `Spec31.1.6` |
| `@packed` | Struct type | None | No padding between fields, alignment 1; fields cannot be borrowed (`1.4`) | `1.4` |
| `@align(n)` | Struct type, field, package-level variable | Constant, power of 2 | Alignment is at least `n`; can only increase alignment, not decrease it | This section |
| `unsafe @section("name")` | Package-level function, package-level variable | Section name | Places into the specified linker section; obligations in `1.4` | `1.4` |
| `unsafe @interrupt`, `unsafe @interrupt(Name)` | Package-level function | Optional exception name | Exports as an interrupt handler; obligations in `1.4` | `1.4`, `Spec0.5.5` |
| `@blocking` | Function, method | None | May block the calling thread; calling it directly inside an `async` function body is a compile error | `Spec27.3.11` |
| `@noreturn` | Function, method | None | Code after calling it is unreachable: a call statement terminates the path just like `panic` (handled the same for missing-`return` checks and `Spec7.1.10`). It has no results; if it has a body, the body cannot `return` or reach the end (must end in `panic`, a `@noreturn` call, or an infinite loop), checked by the compiler; bodyless ones (`@runtime`, `unsafe @extern`, `unsafe @asm`) are guaranteed by the bound symbol | This section |
| `@track_caller` | Function/method with body; `@runtime` functions in std | None | Caller passes the call site; panics and check failures in the body report that call site; cannot be used as a function value | `Spec34.7` |

Not in v0.1: `@bits` (bitfields), inlining control (`@inline`, `@noinline`), user-defined attributes.

### 1.3 Meaning of `@assume`

`unsafe @assume(P, …)` is written before a type declaration, where `P` is `Sendable` or `Shareable`. It replaces the result derived from fields (`Spec11.1.2`):

- On a non-generic type: asserts that the type satisfies `P`.
- On a generic type: asserts that **when all type arguments satisfy `P`**, this instantiation satisfies `P`. Under `unsafe @assume(Sendable) type List[T any] struct{…}`, `List[int]` satisfies `Sendable`, whereas `List[rc.Rc[X]]` does not.
- When the required condition does not have this shape (for example, `sync.Mutex[T]` is "`Shareable` when `T` is `Sendable`"), it cannot be written in v0.1; such types are listed in `Spec10.1.5`.
- It cannot assert `Owned`, `Copy`, `Zero`, or `comparable`: getting those properties wrong causes memory errors even without multithreading, so they are always derived from fields.

### 1.4 Obligations and Restrictions of Selected Attributes

- **`unsafe @section("name")`** guarantees that placing the declaration in this section does not alter program semantics, only its location in the image. Counterexample: a function pointer in `.init_array` (Mach-O `__mod_init_func`) is invoked before the runtime and package initialization, reading uninitialized package-level variables that have no zero value (`Spec17.2.2`); placing a writable variable in a read-only section or a function in a non-executable section is a memory error.
- **`unsafe @interrupt`** guarantees that the handler (together with everything it calls) does not enter non-reentrant code that the interrupted code might be executing: the allocator, runtime, non-reentrant library parts (such as a concurrency framework's scheduler), or data structures shared with interrupted code without synchronization. It may interrupt any code at any instruction; the compiler does not check this in v0.1.
- **`unsafe @implements(Cpp.X)`** guarantees on the C++ side:
  1. When calling overridden methods, arguments match the types and borrow assumptions mapped per `Spec32.2.2`;
  2. Calls occur only while the object is alive and has not been moved;
  3. Concurrent calls occur only when the type satisfies `Shareable`, and calls from other threads occur only when the type satisfies `Sendable`;
  4. The object is not freed via a virtual destructor unless it was allocated by C++.

  The rationale is the same as `@export` in `Spec31.1.4`: C++ calls it via a virtual function, equivalent to C calling an exported function by name. Any way C++ retains the object's address is already checked: writing raw pointer fields requires `unsafe` (`Spec28.2.1`), and handing it out via `lifetime_capture_by` keeps the borrow alive so the object cannot be moved.
- **`@packed`**: Any place whose path passes through a field of a `@packed` struct and whose field type has an alignment requirement greater than 1 **cannot be borrowed**: explicit `&`, implicit borrows at argument positions (`Spec13.1.5`), pointer-receiver methods, `range` by reference, and taking a view are all compile errors. A pointer obtained that way would not be aligned for its type, and accessing through it is undefined behavior (`Spec29.1.1`). Whole-value reads/writes and pass-by-value are allowed; when destroying such a field, the compiler first bitwise-moves it to an aligned temporary location (`Spec16.2.3`) before destroying it.

### 1.5 `@assert`: Checking Derived Properties

`@assert(P, …)` is written before a type declaration, where `P` is taken from the closed list: `Copy`, `Zero`, `comparable`, `Owned`, `Sendable`, `Shareable`, `CLayout` (`CLayout` is the "C layout" of `Spec32.2.10`).

```go
@assert(Copy, Zero, CLayout)
type Header struct { magic uint32; len uint32 }
```

- It **does not participate in derivation**, only checks: if the result derived by `Spec11.1.2` (and `Spec32.2.10`) does not satisfy `P`, an error is reported at this declaration, pinpointing which field (or payload or element) breaks it. When adding a field to a type changes its properties, the error appears at the type author's declaration rather than at distant downstream call sites.
- It guarantees nothing, so it does not carry `unsafe` (`1.1`).
- Generic types: checked under the type parameter constraints; every instantiation permitted by the constraints must satisfy `P`. `@assert(Copy) type Pair[T Copy] struct{ a, b T }` holds; `@assert(Copy) type Box2[T any] struct{ v T }` is a compile error.
- When written alongside `unsafe @assume`, `@assume` replaces the derived result first (`1.3`), and `@assert` checks the replaced result.
- Writing `@assert(Zero)` on an enum without a `default` variant (`Spec8.2.2`) is a compile error.

### 1.6 `@relocatable` Replaces `//goc:relocatable`

Because asserting that "a C++ class can be moved with `memcpy`" causes memory errors if wrong, it is not a comment directive, but an `unsafe` attribute on the import:

```go
unsafe @relocatable(Cpp.ns.T, Cpp.ns.U)
import Cpp library "x.h"
```

`goc audit` lists it alongside other `unsafe` attributes.

## 2. Build Directives

### 2.1 Syntax and Placement

- A single-line comment starting with `//goc:` (no space between `//` and `goc:`), starting at the beginning of the line.
- May only appear in the file header: before the `package` clause. `//goc:` comments appearing elsewhere are compile errors.
- The set of directives is closed (`2.2`). Unknown directive names are compile errors.
- Except for `build`, directives apply to the entire package: directives across all files in a package are merged.

### 2.2 Directives in v0.1

| Directive | Meaning |
|---|---|
| `//goc:build expr` | This file participates in compilation only when `expr` evaluates to true (`2.3`) |
| `//goc:cflags [OS] flags…` | Options for C/C++ imports: `-I` applies only to header lookup for this package; `-D`, `-U`, `-std=` are merged across the entire build (`Spec32.2.16`) |
| `//goc:ldflags [OS] flags…` | Linker flags |
| `//goc:libpath file` | Library or object file to link |
| `//goc:pkg-config names…` | Compile and link flags queried via pkg-config |
| `//goc:cxxstdlib system` | Use the platform's own C++ standard library (`Spec0.5.3`); applies to the entire build (`Spec32.2.16`) |
| `//goc:target triple` | Target platform, valid only in the main package; must match command-line `-target` (`Spec33.1.2`) |
| `//goc:runner cmd` | Command used by `goc run` and `goc test` to execute the program, valid only in the main package (`Spec33.4`) |

- `[OS]` is an optional OS name, with multiple OS names joined by `|`: `//goc:ldflags darwin -framework Accelerate`.
- **Restrictions on dependency packages**: For packages outside the main module and the standard library, `ldflags`, `libpath`, and `pkg-config` may only name libraries to link (`-lname`, `-Ldir`, `-framework Name`, `-Wl,-rpath,dir`, library files); `cflags` may only be `-D`, `-I`, `-U`, `-std=`. Other options could execute arbitrary code on the build machine and are compile errors.
- **Restrictions on all packages**: `-D` and `-U` may not name macros starting with `_LIBCPP_`, `_GLIBCXX_`, or `__`; conflicts in `-D`, `-U`, `-std=`, or `cxxstdlib` across packages are compile errors (`Spec32.2.16`).

### 2.3 Conditional Compilation

A `//goc:build` expression consists of tags combined with `&&`, `||`, `!`, and parentheses (same as Go's `//go:build`).

- Predefined tags: operating systems (`darwin`, `linux`, `windows`, `none`, `wasip1`, `wasip2`), architectures (`arm64`, `amd64`, `arm`, `riscv64`, `wasm`, etc.), `unix` (`darwin || linux`), `wasi` (`wasip1 || wasip2`). Tags are selected according to the target (`Spec33.1.3`).
- Custom tags can be added at build time with `-tags`.
- At most one `//goc:build` per file.
- **Filename suffixes** are also constraints, following Go's rules: after stripping `.goc` and any `_test`, if the filename ends with `_OS`, `_ARCH`, or `_OS_ARCH` (where `OS` and `ARCH` are predefined OS and architecture names above), the file participates in compilation only on the matching platform. `net_linux.goc` is only for Linux, `asm_arm64.goc` is only for arm64, and `sys_darwin_arm64.goc` requires both.
  - There must be a name and an underscore before the suffix: `linux.goc` does not count.
  - `unix` and `wasi` are not filename suffixes; use `//goc:build unix` and `//goc:build wasi`.
  - Assembly files in a package (`.s`, `.S`) are also selected by filename suffix (`Spec33.3.2`).
  - When both a filename suffix and `//goc:build` are present, both must hold.
- Files ending in `_test.goc` participate only during testing.
- Platform branching inside function bodies uses `const if` with the string constants `meta.OS` and `meta.Arch`:

  ```go
  const if meta.OS == "linux" {
  	return epollWait(fd)
  }
  ```

## 3. Tags

### 3.1 Tags

- A struct field declaration or enum variant declaration may be followed by a string literal (interpreted or raw).
- The compiler does not interpret it; it only passes it to `meta` (`f.Tag(key)`, `Spec25.2.5`). It does not affect type identity.
- The conventional format matches Go: `` `key:"value" key2:"value2"` ``. `meta`'s `Tag(key)` extracts values according to this convention.
- `goc vet` reports tags that do not conform to the convention. Because v0.1 cannot call functions at compile time (`Spec25.2.3`), libraries parse tags at runtime; making "malformed tag is a compile error" awaits compile-time function calls entering the language.

## 4. Comments Outside These Three Categories

- `//line file:line`: Used by the compiler to translate positions in diagnostics and debug info (`Spec0.5.4`). Generated by tools, not handwritten.
- `//go:embed patterns…`: as in Go, placed directly before a package variable declared with a type and no initializer (blank lines and `//` comments may sit between). The variable's type is `string`, `[]const byte` (Go's `[]byte`: a package variable is read-only, and the bytes are a static view, `Spec27 AG1`) or `embed.FS`; the compiler gives it an initializer holding the files' contents. Patterns follow Go's `cmd/go`: relative to the source file's directory, `path.Match` globs, a directory embeds its tree except names starting with `.` or `_` unless the pattern starts with `all:`; a pattern that matches nothing, `.`/`..` elements and a `string`/`[]const byte` naming other than one file are compile errors. `embed.FS` has an exported field `Files` that the compiler fills (Go's is unexported).
- Doc comments and `// Output:` in tests: toolchain conventions, not part of the language.

## 5. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Write build configuration as attributes too | It does not annotate any declaration; writing attributes on `package` would let any file alter the whole package's build without an obvious source |
| Put all build configuration in `goc.mod` | Which C library to link belongs to the package that uses it, best kept as close to `import Cpp` as possible (like cgo's `#cgo`) |
| Ignore unknown attributes and directives | A single typo would silently do nothing: `@pakced` would not apply, `//goc:ldflag` would not link |
| Allow extraneous `unsafe` before attributes without error | Extraneous `unsafe` dilutes audits |
| Omit `unsafe` on `@section`, `@interrupt`, `@implements` | All three are obligations: `@section(".init_array")` runs functions before package initialization; interrupt handlers can reenter the allocator; arguments, threads, and lifetimes for C++ virtual calls are controlled by the C++ side |
| Have the compiler check along the call graph that interrupt handlers only use the core layer (in v0.1) | Requires tracking indirect calls, interfaces, and callbacks; start with `unsafe`, and add a checked version without `unsafe` later |
| Allow borrowing `@packed` fields as usual (C's approach) | Unaligned pointers are undefined behavior, a notorious pitfall in C |
| Make `@assume` on generic types apply unconditionally | Would make `List[rc.Rc[X]]` `Sendable` |
| Omit `@assert` and instead use layout-determining attributes like `@repr(C)` | Silent loss of C layout directly affects `unsafe` code and needs verification; adding a separate layout-determining attribute would state the same thing twice (`Spec32.3`) |
| Keep `//goc:relocatable` as a comment directive | A wrong assertion causes memory errors; all obligations must be `unsafe` attributes |
| Ignore filename suffixes and use only explicit `//goc:build` | Porting Go code would require adding directives to every file |
| Do not restrict compile and link flags of dependency packages | Non-whitelisted flags can execute arbitrary code on the build machine |
| Include `@bits` bitfields in v0.1 | Bit ordering, spanning storage units, and C compatibility require a whole separate set of rules; use shifts and masks for now |

## 6. Forward Compatibility

Not in v0.1, can be added later without breaking existing code: `@bits`, inlining control, user-defined attributes, additional predefined tags and directives, conditional forms of `@assume` (like `Shareable if T Sendable`); compiler-checked `@interrupt` without `unsafe` (handler uses only the core layer, does not allocate, and does not touch `rc` or `cell.RefCell`), coexisting with `unsafe @interrupt`; raw pointer syntax for reading/writing `@packed` fields (like Rust's `&raw`).

Fixed upon release: the division of labor among the three annotation kinds; obligations must be `unsafe` attributes; `@packed` fields cannot be borrowed; unknown attributes and directives are errors; meanings of filename suffixes `_OS`, `_ARCH`, `_OS_ARCH`, `_test`.

## 7. Implementation Gaps

There are currently no known implementation gaps. `@align` on struct fields (1.1, 1.2), `@assume` on generic types holding per type arguments (1.3), prohibiting borrowing `@packed` fields (1.4), `@assert` on generic types checked against constraints (1.5), at most one `//goc:build` per file and selecting tags by target during cross-compilation (2.3), `goc` filtering files by build constraints and `goc vet` checking tag format (3.1), `unsafe @trust` controlling imported function classification per package (1.2, `Spec32.2.3`), and whole-build merging of `-D`/`-U` in `cflags`, reserved macros, and cross-package conflict checks (2.2, `Spec32.2.16`) are all implemented.
