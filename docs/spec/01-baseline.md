# Spec1. Baseline and Evaluation Order

This specification refers to the Go language in many places. This document fixes the referenced Go specification version and fills in the expression evaluation order left unspecified by Go—because this language has types with interior mutability, it cannot adopt Go's omission of evaluation order for non-call operands.

## 1. Rules

### 1.1 Baseline

- Where not otherwise specified in this specification, the language follows the **Go 1.22 specification**. References to "same as Go" throughout this specification always refer to this version.
- Already aligned with Go 1.22: loop variables declared with `:=` are distinct per iteration; `range` over integers (`Spec21.2.2`).
- Explicitly excluded: range-over-func introduced in Go 1.23 (rejected in `Spec21`); `any` as an ordinary type (`Spec18.3.2`); runtime reflection (`Spec25.2.6`); `go` statements, channel types, `select` statements, `<-`, along with everything in the Go specification regarding goroutines (`Spec26.1.1`).
- Features added by this specification that do not exist in Go (such as `async` and `await`, see `Spec27`) are governed solely by this specification.
- Wherever this specification differs from Go 1.22, this specification governs.

### 1.2 Evaluation Order

The Go specification only specifies the order among function calls, method calls, channel receives (which do not exist in this language), and logical operations, leaving other operands (indices, the other side of binary operations, elements of composite literals) and their relative order unspecified: in `a[i] + f()` where `f` modifies `i`, the result depends on the implementation. Because this language has types with interior mutability (`cell.Cell`, etc.) through which mutations are not prevented by borrow checking, nothing is left unspecified:

1. **All operands of an expression are evaluated strictly left-to-right, each evaluated once.** This includes: both sides of a binary operation; the operand and index of an index expression; the parts of a slice expression; the receiver and arguments of a method call (`Spec15.2.3`, `Spec12.2.6`); elements and keys of a composite literal in written order; and the operand of `move` at its syntactic position (`Spec15.2.3`: `f(len(v), move v)`).
2. `&&`, `||`, and `??` short-circuit as usual: the right-hand side is evaluated only when needed (`Spec6.2.6`).
3. **Assignments proceed in two phases**, as in Go: first evaluate all index expressions and pointer operands on the left-hand side from left to right, then evaluate all operands on the right-hand side from left to right, and finally write from left to right (`Spec14.1.3` and `Spec7.1.7` are special cases of this rule).
4. Floating-point operations are evaluated according to source associativity, with no reassociation and no automatic fusion (`Spec4.1.5`).
5. The compiler may generate code in a different order provided no difference is observable.

## 2. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Leave the Go version unspecified, or define the baseline as "the latest Go specification" | The baseline would shift with Go releases, silently changing the meaning of settled rules |
| Set the baseline to Go 1.23 or newer | Go 1.23's main change is range-over-func, which this language rejects; newer versions offer nothing this language needs |
| Adopt Go's omission of order for non-call operands | Through types with interior mutability, the same program could produce two different results; this language's checker does not track such mutations |
| Defer evaluation order to a future version | It changes program results rather than syntax; implementations must pick one order now |

## 3. Forward Compatibility

Fixed upon release: the baseline version in `1.1`; the left-to-right evaluation order and two-phase assignment in `1.2`.

## 4. Implementation Gaps

There are currently no known implementation gaps. Left-to-right evaluation in `1.2` (binary operations, indexing, slicing, call receivers and arguments, composite literals in written order) and two-phase assignment (evaluating left-hand index and pointer operands first, then the right-hand side, then writing) are all implemented and verified by `tests/goc/spec/S1_eval_order.goc`.
