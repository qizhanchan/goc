# Spec32. `import Cpp`: Importing C/C++ Headers

`import Cpp` is the primary path for importing C/C++ libraries that have headers, forming the external code interop system together with headerless `@extern` (`Spec30`) and C callbacks and exports (`Spec31`). Half of the premise behind "code without `unsafe` has no memory errors" rests on the automatic classification rules at the C/C++ boundary; therefore, automatic classification, trust guarantees, type properties, layout, exceptions, and build configuration are all specified here.

## 1. Syntax

```
CppImport = [ Attribute ] "import" "Cpp" "library" string_lit .
```

- `library` is a contextual keyword (`Spec2.1.2`). The string is the header filename; search paths are provided by `//goc:cflags` and `//goc:pkg-config` (`Spec3.2.2`).
- Imported names all live under `Cpp.`: `Cpp.sqlite3_open`, `Cpp.rocksdb.Slice` (namespaces use `.`).
- The only attributes allowed before an import are `unsafe @trust` (2.3) and `unsafe @relocatable(…)` (`Spec3.1.6`).

## 2. Rules

### 2.1 Division of Labor Among the Three Paths

See the table in `Spec30.1`: use this specification when headers exist; to add a safe signature to a header function or exclude it from trust, use `unsafe @contract` (2.13); use `@extern` only when there are no headers.

### 2.2 Function Classification by Signature

To determine whether an imported function is an `unsafe func`, first check which category it falls into:

- Functions seen through an import with `unsafe @trust` that do not belong to the standard library: classified per the table below (2.3).
- Standard library functions: per the toolchain's allowlist (2.4).
- Functions with an `unsafe @contract`: per the contract (2.13).
- All others: `unsafe func`.

The table below maps each parameter and result by its C/C++ type, taking the strictest classification:

| C/C++ type | Imported as | Safe |
|---|---|---|
| Scalars, enums, trivially copyable structs without pointers | Value | Yes |
| Owning classes (`std::string`, `std::vector<T>`, `unique_ptr<T>`, classes with user-defined copy constructor or destructor) | Move-only value; also gets `Clone()` if copy-constructible (2.7) | Yes |
| Classes with pointer members and no custom copy/destructor (iterators, etc.) | Value containing borrows ("view class") | No, unless annotated |
| `std::string_view`, `std::span<T>` parameter | `[]const byte`, `[]T` | Yes |
| `T&`, `const T&` parameter | `*T`, `*const T`, borrowed only for the call | Yes |
| `T*` parameter with `__single` (Clang bounds-safety annotation: points to a single object) | `?*T`; `*T` if also `_Nonnull` | Yes |
| `T*` parameter with `__counted_by(n)` or `__sized_by(n)`, where `n` is another parameter of the same function | Both parameters combined into a single view `[]T` or `[]const T`, with length converted to `n`'s type (same as 2.13) | Yes |
| `const char*` parameter | NUL-terminated read-only string input (2.12) | Yes |
| `T&`, `const T&` returned by a C++ method | Borrowed from `this`, exclusive (2.5) | Yes |
| Returning `T&`, `string_view`, `span`, or `__single` `T*` with `[[clang::lifetimebound]]` | Borrowed from the annotated parameter or `this` | Yes |
| Same as above, without annotation, not a method | `unsafe.Ptr[T]` | No |
| All other raw pointers, parameters and results alike: unannotated `T*`, `void*`, `T**` | `unsafe.Ptr[T]` | No |
| Function storing a parameter, with `[[clang::lifetime_capture_by(…)]]` | Borrow lasts until the capturing object ends | Yes |
| Constructor of a view class | The new object borrows all reference, pointer, and view parameters | Yes |
| Constructor of any other class where the class or base class has pointer, reference, or view members and a parameter is a reference, pointer, or view | Parameter may be stored | No |
| Function pointer, `std::function`, lambda parameter | Function pointer is `unsafe.Ptr[func(…)]` (`Spec31.1.1`); the latter two are not imported in v0.1 | No |
| C variadic function | Callable; variadic arguments accept only scalars and pointers from `Spec30.3.2` | No |

- What type a parameter/result is imported as (second column above) is independent of trust: in an import without `@trust`, function signatures are mapped the same way, except the whole function is an `unsafe func`.
- Unannotated `T*` is always `unsafe.Ptr[T]`: the signature cannot distinguish whether it points to a single object or an array (`int sum(const int* a, size_t n)`). When you know which it is, write a contract (2.13). Opaque handles (pointers to incomplete types) likewise get a contract written once per type.
- Functions classified as "No" are `unsafe func`: calls must be inside `unsafe(…)`, or add a contract (2.13).
- Raw-pointer data members of a class: both reading and writing are unsafe operations (`Spec28.2.2` item 4).
- `volatile`: `volatile T*` is `unsafe.Ptr[T]` per the table above, accessed via `LoadVolatile` and `StoreVolatile`; for `volatile` members of structs, both reading and writing are unsafe operations, compiled as volatile accesses (`Spec29.2.4`, `Spec28.2.2` item 8).

### 2.3 Trust: `unsafe @trust`

```go
unsafe @trust
import Cpp library "rocksdb/db.h"
```

- This attribute is the importer's guarantee: for every function seen through this import that is classified as safe per the table in 2.2,
  1. **Parameters do not escape**: reference, pointer, and view parameters are used only during the call, not stored, and not handed to other threads. Constructors marked "may be stored" in the table and functions with `lifetime_capture_by` are excluded.
  2. **No preconditions beyond the signature**: for any valid arguments (satisfying type, nullability, read-only, and borrow rules), the function does not trigger undefined behavior. Out-of-bounds indices, empty containers, "two iterators from the same container," and integer parameters with restricted value ranges are all preconditions beyond the signature.

  There is one additional default assumption independent of signature: the function's stack usage does not exceed the calling thread's stack and guard page (`Spec29.1.1` item 10).
- Without `@trust`: functions seen through this import—other than those in the allowlist (2.4) and those with a contract (2.13)—are all `unsafe func`. Imported types remain usable as usual, and the properties in 2.6 and implicitly called special member functions are unaffected (2.15 item 1).
- **The unit is the package.** As long as one import with `unsafe @trust` in a package sees a function, that function is classified per the table in that package. Other packages decide independently.
- **Does not cover the standard library.** Declarations in headers specified by the C standard and POSIX, and declarations in namespace `std`, are governed solely by the allowlist in 2.4 regardless of which import sees them.
- To exclude a function, write an `unsafe @contract` declaring it as `unsafe func` (2.13).
- `@trust` takes no arguments.
- `goc audit` counts each `unsafe @trust` as one `unsafe` site and lists all functions it admits along with the assumptions each relies on.

### 2.4 Toolchain Allowlist

The toolchain maintains an audited allowlist for the C standard library, POSIX, and the C++ standard library. Each entry is one of three kinds:

- **Safe**: imported per the table in 2.2, with the two guarantees in 2.3 backed by the toolchain.
- **Checked**: functions with preconditions beyond the signature, checked on the goc side before calling and panicking if unsatisfied (like out-of-bounds in `Spec4.1.8`). For example:
  - `operator[]` on `vector`, `array`, `string`, `span`: index out of bounds;
  - `front`, `back`, `pop_back`: empty container;
  - `*` and `->` on `optional`, `unique_ptr`, `shared_ptr`: empty/null;
  - C functions with argument domain restrictions such as `toupper`.
- **Physically read-only**: `const` methods that do not mutate any state reachable through references returned by themselves or other methods (`size`, `empty`, `operator[] const`, `data() const`). They are exempt from 2.5.

Outside the allowlist:

- Standard library functions not on the allowlist are `unsafe func`. Iterators, constructing `string_view` from `const char*`, and functions requiring "two arguments from the same container" are not included.
- The allowlist is written against standard-specified interfaces and checks use only standard-specified members (`size()`, `has_value()`, etc.), so it is implementation-independent and applies equally under `//goc:cxxstdlib system`. This differs from 2.9: relocatability depends on the implementation, so those assertions apply only to the bundled libc++.
- The allowlist may grow. When a function moves from `unsafe func` to safe, existing `unsafe(…)` calls produce only a warning (`Spec28.2.2`). Errors in the allowlist itself are treated as compiler bugs; fixing them may cause existing code to stop compiling.

### 2.5 References Returned by C++ Methods

When a method of an imported class returns a reference, the object is treated as **mutably borrowed** for as long as that result is live (`Spec12.2.1`), even if the method is `const`. "Returning a reference" means returning `T&`, `const T&`, `__single` `T*`, `string_view`, `span`, or a view class. During this time, no other method may be called on the object, nor may it be read.

- Rationale: C++ `const` is logical constness. A `const` method can mutate state behind pointer members (pImpl, `unique_ptr` members, caches) without `mutable`, invalidating a reference returned by another `const` method:

  ```go
  a := obj.Name()     // const std::string& Name() const
  obj.Refresh()       // void Refresh() const: rebuilds cache, string pointed to by a is freed. Compile error per this rule
  use(a)
  ```

  Checking only `mutable` members (2.6) cannot catch this case.
- The result's type is unchanged: `const T&` is still `*const T`, allowing only reads through it. What changes is that its borrow of the object is exclusive.
- If the result is read and copied out on the spot, the borrow ends there: `n := obj.Name().size()` is unaffected. Only when holding two references simultaneously must you copy one value out first.
- Methods marked "physically read-only" in the allowlist are exempt from this rule (2.4). To relax this for methods of other libraries, write a contract (2.13).

### 2.6 Properties of Imported Types

| C/C++ type | Copy | Zero value | `Owned` | `Sendable`, `Shareable` |
|---|---|---|---|---|
| Scalars, enums | Bitwise | Yes | Yes | Yes |
| Trivially copyable structs and unions without pointers | Bitwise | Yes (all-zero) | Yes | Yes if no `mutable` members |
| Trivially copyable structs and classes with pointer members (view classes like `iovec`, `rocksdb::Slice`) | Bitwise | Same rule as next row; C structs are all-zero with null pointer members | **No: treated as containing borrows** | No |
| Classes with non-trivial copy constructor (including deleted copy constructor) | Move-only (2.7); and may be non-relocatable (2.9) | Yes if an accessible default constructor exists; zero value is default-constructed | Yes if no pointer or reference members (std containers follow element type) | No, unless `unsafe @assume` |
| Incomplete types (opaque handles with forward declaration only) | Cannot be used by value, only behind pointers | — | — | No |

- **Zero value**: `var x Cpp.T` without an initializer is allowed if and only if `T` has an accessible default constructor (C structs and trivially constructible classes always do, with all-zero value). This zero value may execute C++ code and may allocate: it is `T`'s default constructor. Classes without a default constructor must be constructed explicitly.
- **Types with pointer members do not satisfy `Owned`**: they cannot be stored in package-level variables, shared handles (`rc.Rc`, `sync.Mutex`), or `Box[I]`. View-class constructors (under `@trust`) are safe and the new object borrows its arguments (2.2), so such values cannot escape. Reading and writing their pointer members are unsafe operations (2.2); an all-zero value is valid.
- C++ `const` maps to read-only: `const T&` and `const T*` are `*const T`, and `const` member functions are read-only methods. A class with `mutable` members is interior-mutable (`Spec10.1.7`): it does not satisfy `Shareable`, and the compiler does not assume `*const` pointing to it will not be modified.
- Imported types are not comparable (`Spec11.1.1`); classes with `operator==` invoke it per 2.14.
- Destroying a value of an imported class calls its destructor (`Spec16.2.1`).

### 2.7 Non-Trivial Copies Must Be Explicit

In goc, the only "copy that runs code" is a reference-counted handle (`string`, `error`, `rc.Rc`, `sync.Mutex`, `Spec10.1.5`): no allocation, cannot fail, unobservable except for the count. C++ copy constructors are arbitrary code that can allocate and throw exceptions. For the reasons in `Spec16.2.7` and `Spec0.2.4`, they cannot hide behind `b := a`.

- Imported classes with a non-trivial copy constructor (user-provided, or having a member/base with a non-trivial copy constructor) are **move-only**. Trivially copyable classes continue to be bitwise-copied. goc structs containing such classes become move-only (`Spec13.1.1`: takes the strictest category among fields).
- Consequently: `b := a` is a compile error; write `b := move a` or `b := a.Clone()` (`Spec14.1.1`). Value parameters of goc functions are read-only borrows, not copies (`Spec13.1.2`); `range` borrows elements (`Spec21`). C++ by-value parameters (`void f(std::string s)`) map to `move` parameters, written at call sites as `f(move s)` or `f(s.Clone())`. When the argument is a temporary constructed in place (such as `string` converted to `std::string`, 2.12), `move` is not needed.
- **`Clone`.** A class whose copy constructor is accessible and not deleted gets a synthesized method `func (x *const T) Clone() T` that calls the copy constructor. It is an ordinary method: it can satisfy interfaces and constraints requiring `Clone() T`, matching the convention for user types in `Spec16.2.7`.
  - If the C++ class itself has a member named `Clone` (exact case match), that name belongs to the C++ member and no method is synthesized; in v0.1 that class's copy constructor cannot be called.
  - If the copy constructor throws an exception inside `Clone()`, 2.11 applies: the process terminates (`Spec22.1.4`).
- **Assignment.** `a = move b` destroys `a`'s old value and bitwise-relocates `b` into it (such classes must be relocatable, 2.9). Copy-assignment and move-assignment operators are not called.

### 2.8 Unions

- C/C++ unions are imported as a type whose members are accessed with field syntax.
- **Writing** a member is safe (when the member type is trivially copyable); **reading** a member is an unsafe operation (`Spec28.2.2` item 7): the reader guarantees that the last write was to this member, or that reinterpreting the bytes is also a valid value (`Spec29.1.1`).
- Unions with any member of a non-trivially-copyable type can only be held as opaque values in v0.1; their members are not imported.
- Structs containing unions are imported as usual, and reading union members remains unsafe.
- goc itself has no union type; use `enum` for tagged unions (`Spec8`).

### 2.9 Relocatability

goc assumes all values can be bitwise-relocated to another address (`Spec16.2.3`). For imported classes:

- **Relocatable**: trivially copyable types; classes asserted with `unsafe @relocatable(Cpp.T)` (`Spec3.1.6`); classes for which the toolchain has built-in assertions for its bundled standard library implementation (`std::string`, `std::vector`, `std::unique_ptr`, etc. in the bundled libc++).
- **Non-relocatable**: all other classes with user-provided move constructors, copy constructors, or destructors; classes and goc structs/arrays containing non-relocatable members. Under `//goc:cxxstdlib system`, standard library classes have no built-in assertions: libstdc++'s `std::string` points into its own internal buffer, so bitwise relocation produces a dangling pointer.
- Values of non-relocatable types can only be constructed in place in local variables, `Box[T]`, or struct fields, and used via pointers; they cannot be `move`d, cannot be container elements or type arguments, and cannot be whole-value assigned. Full restrictions are in `Spec11.1.6`, and which expressions/places support in-place construction are in `Spec11.1.7`.
- In v0.1 there is no "run code on move" (imported non-trivial C++ types do not implicitly call move constructors); for future relaxation, see 4.

### 2.10 Layout

- Imported types keep the layout given by Clang; goc does not alter it.
- A goc struct **whose fields are all C-layout types** (`Spec30.3.2`: scalars, pointers, arrays and structs of C-layout types, imported C types, and trivially copyable C++ types) is guaranteed to have the same layout as a C struct with the same field types and order: in declaration order, with target C ABI alignment and padding. Such structs can be passed to C via pointers and reinterpreted with `unsafe.Cast` to/from C structs. C-layout status is inferred from fields, so adding a field can silently lose it; types relying on it should carry `@assert(CLayout)` (`Spec3.1.5`), which errors at the declaration if lost.
- `@packed` and `@align(n)` (`Spec3.1.2`) correspond to C's `__attribute__((packed))` and `alignas(n)`. Fields in a `@packed` struct with alignment requirement > 1 cannot be borrowed (`Spec3.1.4`); the same applies to imported C structs with `__attribute__((packed))`.
- **Layout of all other structs is unspecified**: for structs containing `string`, `Vec`, `?T`, `enum`, `error`, function values, etc., the compiler may reorder fields and use niches to represent `nil` of `?T`. Code must not depend on their field offsets; results of `unsafe.Sizeof` and `unsafe.Alignof` are meaningful only within a single compilation.
- `enum`, `?T` (except `?*T`, `?*const T`), `string`, `error`, views, `Vec`, and `Box[I]` are not C-layout types. Imported classes with non-trivial copy constructors or destructors are not either: C has no such types, and goc tracks whether they are constructed alongside them. `?*T` is guaranteed to have the same representation as a nullable C pointer (null pointer is `nil`); `Box[T]` (for concrete `T`) is guaranteed to be the size of a non-null pointer, though ownership conventions do not belong to C—hand to C with `unsafe.Leak` (`Spec31.1.5`).

### 2.11 Exceptions

- goc stack frames do not participate in C++ stack unwinding. When a C++ exception leaves a C++ function called by goc and reaches a goc stack frame, the process terminates: the effect is the same as panic (`Spec20.2.7`), with `what()` included in the message. It is not converted to `error`, nor does it propagate further to outer C++ frames.
- Exceptions thrown and caught entirely within C++ are unaffected.
- When C++ calls back into a goc function and that function calls a throwing C++ function: same as above, terminating at the innermost boundary.
- Rationale: unwinding across goc stack frames would skip destructors and deferred calls. Skipping destruction itself is not a memory error (`Spec16.2.2`), but invariants upheld by library stack frames such as "wait for other threads to finish before returning" (`Spec26.1.3`) would be skipped; "panic never unwinds" is a language guarantee, and foreign unwinding is likewise not permitted to cross.
- `longjmp` across a goc stack frame is undefined behavior (`Spec29.1.1`).

### 2.12 Strings

- Passing `string` to a `const char*` parameter: the compiler guarantees the C side sees a NUL-terminated buffer. String literals are passed directly; other `string`s may be substrings without a trailing NUL, in which case they are copied to a temporary buffer that lives until the end of the enclosing full statement.
- When a `string` contains a NUL byte: string constants are a compile error; runtime `string`s are checked before the call and panic if they contain NUL (`"string passed to C contains NUL"`). The check and NUL-appending copy are done in a single pass. Silent truncation is a classic C-interface vulnerability where the two sides interpret the same path or parameter differently.
- Passing `string` to a `std::string` parameter copies; passing to a parameter constructible from `std::string_view` borrows without copying.
- A `const char*` returned from C does not automatically become a `string`: it is `?*const byte` or `unsafe.Ptr[byte]`, converted by library code once ownership is known.

### 2.13 Contracts: `unsafe @contract`

```go
unsafe @contract
func Cpp.sqlite3_column_text(stmt *Cpp.sqlite3_stmt, col int32) ?*const byte from stmt
```

- Annotates a bodyless `func Cpp.name(…)` declaration, where `name` must be an already-imported function. It replaces the signature automatically inferred by 2.2.
- The compiler verifies that the contract matches the header prototype's ABI: parameter count, and the size and passing convention of each parameter and result. A contract changes only safety classification, not calling convention.
- `[]T` and `[]const T` parameters in a contract correspond to two C parameters ("pointer immediately followed by length"), with length converted to the C length parameter's integer type.
- Contracts may specify `from`, nullability, and read-onlyness; contracts containing `unsafe.Ptr[T]` must be written `unsafe func` (`Spec30.3.5`).
- Lifetime conventions of opaque handles (who creates, who destroys) cannot be expressed in signatures: wrap the handle in a type with a `drop` declaration (`Spec16`) and write the contracts on that wrapper's methods.
- A contract may be written on any imported function: with or without `@trust`, including standard library functions.
- A contract written as `unsafe func` excludes a function from `@trust` and the allowlist.
- Contracts may turn unannotated `T*` into `*T`, `?*T`, or combine it with a length parameter into a view. The author guarantees it points to a single object or an array of that length.
- Method contracts borrow per the ordinary rules of `Spec12`, exempt from 2.5: writing the receiver as `*const T` guarantees the method is physically read-only (same as "physically read-only" in the allowlist).
- Scope of the guarantee is the same as `Spec30.3.6`.

### 2.14 Templates, Overloads, Operators

Instantiating templates, resolving overloads, and calling operators and conversion functions are performed by embedded Clang according to C++ rules. On the goc side:

- Explicit template arguments are written in square brackets: `Cpp.std.vector[int32]`, `m[T](args)`.
- Overloads are resolved by argument types; goc integer types map to C++ integer types by width and signedness.
- `*p` dereferences `unique_ptr` and `shared_ptr`; C++ `operator==`, `operator[]`, and `operator()` are called using the corresponding operator syntax.
- Function-like macros are not imported.

Details such as implicit conversion ordering, base-class conversions, and default arguments are left to be added later (see `Spec0.5.3`).

### 2.15 Scope of Safety Guarantees

Code without `unsafe` has no memory errors, provided that:

1. Implicit special member functions (default constructor, copy constructor, destructor) of imported types have no preconditions for any valid object. This does not require `@trust`: C++ itself calls them implicitly everywhere at scope exits and in containers, and a class violating this cannot be used safely in C++ either. `goc audit` lists every imported class with non-trivial special members.
2. Every `unsafe @trust` guarantee (2.3) holds for the functions it admits; every `unsafe @contract` and `unsafe @relocatable` holds; stack usage of C/C++ functions does not exceed the guard page (`Spec29.1.1` item 10).
3. All `unsafe(…)`, `unsafe func`, and other `unsafe @…` in the package and its dependencies are correct (`Spec28.2.6`).
4. The toolchain's allowlist (2.4) and built-in relocatability assertions (2.9) are correct: this is the same kind of premise as compiler correctness.
5. Precompiled libraries brought in via link directives match the headers that imported them under the build's configuration (2.16): the layout and signatures described in the headers are what is in the library. Like item 1, this is a premise C/C++ itself has; `goc audit` lists all link directives in the build.

Except for items 1, 4, and 5, every premise corresponds to an explicit `unsafe` written in source code.

### 2.16 One C/C++ Configuration per Build

If two packages import the same header with different macros, the same class could have two layouts (`_FILE_OFFSET_BITS`, `NDEBUG`, and library-specific config macros all alter structs); inline functions and template instantiations in headers would be compiled separately in each package and the linker would pick one arbitrarily. Both are C++ ODR violations, which become undefined behavior in safe code. Therefore:

1. **Configuration is build-wide.** `-D`, `-U`, and `-std=` in `//goc:cflags` across all packages, as well as `//goc:cxxstdlib`, are merged into a single configuration applied to all imports in the build (including `import Cpp inline`). The following are compile errors naming the two packages:
   - the same macro defined to different values (`-DX=1` and `-DX=2`), or defined in one and undefined in another (`-DX` and `-UX`);
   - two different `-std=` values;
   - one package requesting `//goc:cxxstdlib system` while another explicitly requests the toolchain's bundled libc++.

   Packages that omit an item use the unified build-wide setting. Merging is independent of package processing order.
2. **Type identity.** `Cpp.ns.T` (templates together with arguments, e.g. `Cpp.std.vector[int32]`) is the same type across the entire build, regardless of which package imported it.
3. **Same name, same definition.** Search paths from `-I` and `//goc:pkg-config` still apply only to each package's own header lookup. Definitions found for the same qualified name across two packages must be identical: the compiler compares definitions (Clang's ODR hash) for every C++ entity (type, inline function, template) used across packages, and differences are a compile error. Two packages each bundling their own copy of a same-named library is also an error.
4. **Reserved macros.** No package may `-D` or `-U` names starting with `_LIBCPP_`, `_GLIBCXX_`, or `__`: the toolchain's allowlist (2.4) and built-in relocatability assertions (2.9) depend on standard library configuration (hardening mode, etc.), which is controlled by the toolchain. Feature macros like `_GNU_SOURCE`, `_FILE_OFFSET_BITS`, and `NDEBUG` may be written as usual; their layout changes are harmless because the configuration is build-wide.
5. **Precompiled libraries.** Libraries linked via `//goc:ldflags`, `//goc:libpath`, or `//goc:pkg-config` must match the headers importing them under this configuration (2.15 item 5).

## 3. Rejected Alternatives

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
| Treat trivially copyable types with pointer members as `Owned` and their pointer members as raw pointers | Values returned from safe view-class constructors could enter `rc.Rc` or package-level variables, letting borrows escape |
| Do not import union members (opaque only), or make both reading and writing unsafe | Any C API using unions would require `unsafe.Cast`; writing trivially copyable members is inherently safe |
| Bitwise-relocate non-relocatable classes, or call move constructors on every move | Bitwise relocation is UB for libstdc++'s `std::string`, `std::list`, and `std::mutex`; running code on move breaks `Spec16.2.3`, forcing all containers and `mem.Swap` to handle throwing or code-executing moves |
| Maintain a built-in relocatability list for the system standard library too | One mistake is a memory error in safe code, and it varies across system versions and cannot be guaranteed |
| Convert C++ exceptions to `error`, or let them propagate across goc stack frames | Signatures do not say which functions throw or what they throw—exception safety belongs on the C++ side; propagating across goc frames breaks the no-unwinding guarantee |
| Silently truncate when a `string` passed to `const char*` contains NUL, or forbid passing runtime `string`s directly | Silent truncation causes path/argument ambiguity vulnerabilities; forbidding direct passing makes common C string APIs overly tedious |
| Guarantee C layout for all structs, or guarantee it for none and require an attribute (e.g. `@repr(C)`) | Structs containing `?T` or `enum` have no C counterpart anyway, gaining nothing while losing field reordering/packing; a separate attribute duplicates the inference in `Spec30.3.2` and adds boilerplate to every struct passed to C |
| Let different packages import with different preprocessor options as distinct types; allow `//goc:cxxstdlib` only in the main package; allow dependency packages to change stdlib config macros | Distinct types prevent passing `Cpp.std.string` across packages without eliminating linker-merged ODR issues; restricting `cxxstdlib` to the main package leaves binding packages depending on system stdlib with no way to declare it; letting dependencies alter stdlib macros silently disables hardening checks relied upon by the toolchain allowlist |

## 4. Forward Compatibility

Prohibited in v0.1, can be relaxed later without breaking existing code:

- Moving non-relocatable types by value (via move constructor) and using them as container elements
- Importing `std::function` and lambda parameters; function-like macros
- Member access on unions with non-trivially-copyable members
- Adding layout guarantees to structs whose layout is currently unspecified (can only add, never remove)
- Adding arguments to `@trust` to scope what it covers (namespaces, headers)
- Expanding the allowlist; mapping more Clang annotations (`__counted_by_or_null`, `__counted_by` on results) to views
- Allowing selected classes (handle-like classes such as `shared_ptr`) to be implicitly copyable via allowlist entries or an `unsafe` declaration (2.7): move-only variables currently require `move` (`Spec14.1.1`) and `b := a` is a compile error, so relaxing this later leaves code that wrote `move` with the same meaning
- Providing an alternative syntax for classes whose copy constructor cannot be called (those with their own `Clone` member)
- Relaxing "same definition" in 2.16 item 3 to comparing only layout and used members

Fixed upon release:

- Without `@trust`, imported functions outside the allowlist and contracts are `unsafe func`
- `@trust` guarantees exactly the two items in 2.3 and does not cover the standard library
- Unannotated `T*` is `unsafe.Ptr[T]`
- References returned by C++ methods borrow the object exclusively (2.5), not relaxed outside the allowlist and contracts
- Classes with non-trivial copy constructors are move-only by default, copied via `Clone()` (2.7)
- One C/C++ configuration per build; `Cpp.ns.T` is one type across the build (2.16)
- Layout of C-layout structs
- Exceptions terminate the process at the boundary

## 5. Implementation Gaps

`unsafe @trust` controls automatic classification per package (2.3); functions in C standard library and POSIX headers are classified per the toolchain allowlist, with `<ctype.h>` functions and `std::unique_ptr::get` checked (2.4; the only standard classes imported on the goc side are `std::string` and `std::unique_ptr` with a fixed set of members, which is the allowlist); unannotated `T*` and `T**` import as `unsafe.Ptr`, C++ references import as borrows, `[[clang::lifetimebound]]` determines which parameters a reference result borrows from while non-method functions without it return raw pointers, and `[[clang::lifetime_capture_by(this)]]` parameters retain borrows in the object while other captures make the function `unsafe func` (2.2); references returned by C++ methods exclusively borrow the object except for physically read-only methods on standard classes (2.5); trivially copyable classes are bitwise-copied while others are move-only with synthesized `Clone()` (2.7); classes with pointer or reference members do not satisfy `Owned`, and classes with `mutable` members or non-trivial copy constructors do not satisfy `Shareable` or `Sendable` (2.6); `union` member writes are safe and reads are unsafe, unions with non-trivially-copyable members do not import members, and structs and `union`s in headers parsed as C likewise import members (2.8); `volatile` members are read/written only inside `unsafe(…)` and compiled as volatile accesses (2.2); string constants containing NUL passed to `const char*` are a compile error and runtime strings panic (2.12); C++ exceptions terminate the process at the boundary (2.11); trivially copyable classes have no "constructed" byte and are C-layout types (2.10); build-wide `-D`/`-U` merging, `-std=` passed to all imports per language, conflict and reserved-macro checks, `//goc:cxxstdlib` conflict checks, and erroring when a same-named class or inline function has different definitions across two imports (2.16) are all implemented.

C++ `operator==`, `operator!=` (class members, or free functions in the class's namespace whose first operand is the class), `operator[]` (`a[i]` is a place when returning a reference, selecting the non-const overload when the element is written), `operator()`, and `*p` on `unique_ptr` are called with operator syntax per 2.14, with the same checks as the corresponding method calls (2.5, 2.14); other operators are not imported.

The bundled Clang (LLVM 22) does not recognize `__single`, and `__counted_by`/`__sized_by` can only appear on struct fields: those rows in the 2.2 table will not occur under this toolchain, and pointers with `_Nonnull` without `__single` remain `unsafe.Ptr` per the table. There are currently no known implementation gaps.
