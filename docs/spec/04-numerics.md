# Spec4. Numeric Semantics

Numeric operations follow the Go specification, with one place pinned down more strictly than Go: when float-to-integer conversion overflows, Go says "the result is implementation-defined", whereas here it is defined to saturate. Every operation has a deterministic result or deterministically panics; there is no undefined behavior.

## 1. Rules

### 1.1 Types

- Integers: `int8`…`int64`, `uint8`…`uint64`, in two's complement representation. `int` and `uint` are 64-bit on hosts and WebAssembly, and pointer-width on 32-bit bare-metal targets; `uintptr` is pointer-width (`Spec0.5.5`, `Spec33.1.1`).
- Floating-point: `float32`, `float64`, IEEE 754 binary32 and binary64.
- `byte` is an alias for `uint8`, and `rune` is an alias for `int32`.
- There are no complex types (`Spec2.1.3`).
- Numeric types are pairwise distinct. Operands of different types cannot be directly operated on or compared (`int32 + int64` is a compile error), and there are no implicit numeric conversions; the only exception is untyped constants (`1.7`).

### 1.2 Integer Addition, Subtraction, Multiplication, and Negation

Results wrap modulo $2^n$ according to the type's bit width, for both signed and unsigned integers. They do not panic.

### 1.3 Integer Division and Remainder

- Quotient truncates toward zero; the sign of the remainder follows the dividend: `-7 / 2 == -3`, `-7 % 3 == -1`, `7 % -3 == 1`.
- Divisor is 0: panic (`"integer divide by zero"`).
- Most negative signed integer divided by -1: quotient wraps to itself, remainder is 0.

### 1.4 Shifts

`x << n`, `x >> n`, where the result type is the type of `x`:

- `n` is a value of any integer type or an untyped constant.
- `n` is negative: panic (`"negative shift amount"`); compile error if `n` is constant.
- `n` is greater than or equal to the bit width of `x`: `<<` yields 0; `>>` yields 0 for unsigned integers, and 0 or -1 for signed integers (sign-extended).
- `>>` is arithmetic shift for signed integers and logical shift for unsigned integers.
- When `x` is an untyped constant and `n` is not constant, `x` first takes the type it would have in this context (same as Go).

### 1.5 Floating-Point Operations

- Follows IEEE 754, round-to-nearest-even. Evaluated in source order, with no reassociation and no automatic fused multiply-add (`Spec1.1.2`, `Spec0.5.2`).
- Division by 0 yields ±Inf or NaN, without panicking.
- Comparing NaN with any value (including itself): `==`, `<`, `<=`, `>`, `>=` are false; `!=` is true.
- `%` cannot be used on floating-point numbers.
- Variables and intermediate results of `float32` have exact binary32 precision, not computed at a wider precision.

### 1.6 Conversions Between Numeric Types `T(x)`

| From | To | Result |
|---|---|---|
| Integer | Integer | Truncates high bits when narrowing; sign-extends according to source type when widening; does not panic |
| Integer | Float | Nearest representable value, ties rounded to even |
| Float | Integer | Truncates fractional part toward zero; out-of-range values saturate to the target type's maximum or minimum; NaN yields 0 |
| `float64` | `float32` | Round to nearest; out-of-range yields ±Inf |
| `float32` | `float64` | Exact |

When `x` is a constant, the result must be representable by `T`, otherwise it is a compile error: `int8(200)`, `uint(-1)`, `int(2.5)`.

### 1.7 Constants

- Untyped constants include integer, rune, floating-point (as well as boolean and string) constants, with default types `int`, `rune`, and `float64` respectively.
- Constant expressions are evaluated with exact arithmetic at compile time, with precision requirements matching the Go specification: integer constants at least 256 bits; floating-point constants with at least a 256-bit mantissa and 16-bit exponent, rounded to the nearest representable value when not exact. Typed floating-point constants are rounded to their type per Go rules (e.g., a `float32` constant has a binary32 value); untyped floating-point constants such as `1e999` are valid on their own and only report overflow when used in a typed context such as `float64`.
- Implementation limits may only manifest as a compile error (`"constant overflow"`), never silently producing a different value. In the exact rational implementation, numerator and denominator are each supported up to 4096 bits, reporting a compile error if exceeded.
- Assigning a constant to a typed position requires it to be representable by that type: `var b uint8 = 1 << 9` is a compile error.
- Constant division by 0 and negative constant shifts are compile errors.
- Operations between two untyped constants of incompatible kinds are compile errors (`3 + "a"`); mixing integer and floating-point yields a floating-point constant.

### 1.8 Indexing

- An index may be a value of any integer type or an untyped constant. At runtime, `0 <= i < len` is checked; failure panics.
- Negative constant indices, or out-of-bounds constant indices on arrays (whose length is constant), are compile errors.

### 1.9 Literals

Same as Go: decimal, `0x`, `0o` (and legacy leading `0`), `0b`, digits separable by `_`, hexadecimal floats (`0x1p-2`), and rune literals. There are no imaginary literals.

## 2. Differences from Go

| Case | Go | goc |
|---|---|---|
| Float-to-integer overflow, NaN-to-integer | Implementation-defined (does not panic) | Saturates; NaN yields 0 (`1.6`) |
| Complex numbers | Present | Absent |
| Everything else | | Identical |

Saturation is one of the results permitted by Go, so this does not violate "same form, same meaning".

## 3. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Panic on integer overflow | Same form, different meaning from Go; code relying on wrapping such as hashes, checksums, and PRNGs would have to be rewritten. Memory safety does not depend on it: indexing has separate bounds checks |
| Panic on float-to-integer overflow | Go does not panic; conversion expressions would become fallible operations, and conversions inside loops could not be vectorized |
| Use hardware instruction results directly for float-to-integer | Out-of-range results would be arbitrary values, differing between arm64 and x86-64 for the same program, and optimizers could treat overflow as impossible |
| Fold constants using 64-bit integers and `float64` | After `const s = 0.1 + 0.2`, `s == 0.3` is true in Go but would be false here without any warning |

## 4. Forward Compatibility

Not in v0.1, can be added later without breaking existing code: complex numbers; checked and saturating arithmetic (currently provided by library functions); 128-bit integers.

Fixed upon release: integer wrapping; division and shift rules; saturating float-to-integer conversions; exact constant arithmetic.

## 5. Implementation Gaps

No known gaps at present.
