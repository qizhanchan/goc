# Spec14. Moving Out, Swapping, and Take-and-Write-Back

A move-only value can be moved out of a variable one owns by writing `move x`: the move is visible on the line where it happens.
Places behind borrows and elements of containers cannot be left empty, so they cannot be moved out of directly;
however, two forms refill them in the same statement: **swap assignment** (Go's `a, b = b, a`) and **take-and-write-back** (1.4).
`mem.Swap`, `mem.Replace`, and `mem.Take` are ordinary library functions written using swap assignment; the language adds no built-ins for them.
Length-changing removals (popping, deleting) are predeclared methods on `Vec` and `map`.

## 1. Rules

### 1.1 Moving Out Requires `move`

```
MoveExpr = "move" UnaryExpr .
```

When using a place expression as a value (assigning to a variable, passing to a `move` parameter, putting into a literal):

- Copyable type: copies; the original place remains usable. You may also write `move x` on a copyable type: the value is copied out, and `x` likewise becomes unusable from then on
  (the meaning of `move` does not vary with the type: this place is being handed over). `goc vet` warns that this `move` is redundant.
  It is not a compile error because whether a type is copyable is derived from its fields (`Spec11.1.2`): if an upstream package relaxes a type from move-only to copyable,
  downstream code that wrote `move x` should still compile with the same meaning.
- Move-only type: must be written `move place`; this is **moving out**. Omitting it is a compile error whose diagnostic offers two options: write `move`, or borrow it.
- A type parameter without a `Copy` constraint is treated as move-only: `move` must be written, and when instantiated with a copyable type it simply copies.
- A variable of an exclusive borrow type (`*T`, `[]T`) is treated as move-only: write `move p` when storing it elsewhere or passing it to a `move` parameter.
  Using `p` without `move` (`q := p`, passing it to an ordinary `*T` parameter) is a reborrow: `p` is usable again once the new borrow ends; `s[:]` is a slice's explicit reborrow (`Spec10.1.9`).
- After `move x`, `x` is unusable regardless of whether the receiving side actually consumes it; reassigning it restores usability.
  Assigning to a part of a place that was moved out, or through it (`x.f = e`, `x[i] = e`, `*x = e`), does not restore it and is a compile error: only assigning the place itself, or one that contains it, does.
  A variable `move`d on one branch is considered moved out after the branches join.
- A `move`d value can be given to any position that takes a value. When given to a value parameter (not a `move` parameter), it becomes a temporary living until the end of the statement and is then destructed.

There are only four cases where `move` is not written, none of which leaves a named place empty where it could still be observed:

| Case | Example |
|---|---|
| Temporaries: call results, literals, conversion results | `st.Push(mkItem())`, `b := Vec[int]{1}` |
| Movable places anywhere in the operands of `return` | `return v`, `return keep(v), nil`: the function ends here |
| Swap assignment (1.3) | `a, b = b, a`: both places are full at the end of the statement |
| Take-and-write-back (1.4) | `c.items = append(c.items, e)`: same as above |

**In a `return` statement, `move` may be left out wherever `move x` could be written** (the value positions of 1.2 rule 2, and the receiver of a method with a `move` receiver, `Spec15.2.6`), at any depth of its operands, when `x` has a move-only type:

```go
return v                       // return move v
return keep(append(v, 1)), nil // arguments of `move` parameters, append's Vec and elements
return S{f: v, g: Box(w)}      // elements and keys of literals, Box(x)
return a ?? b                  // both sides of ??
return tx.Commit()             // return (move tx).Commit()
```

The reason is the same for all of them: the function ends here and every local variable with it, so no later line can take `x` for still usable, and the missing word hides nothing. Everything else is as if `move x` were written:

- `x` must be a movable place (the table below): not a container element or a part of one, not a field of a type with a `drop`, not a place behind a borrow, not a package-level variable.
- `x` must not be borrowed at that point nor moved before. Operands are evaluated left to right: `return v, v` and `return keep(v), len(v)` are errors, `return len(v), keep(v)` is not.
- `x` must not be used by a deferred call, which runs afterwards (`Spec20.2.5`).
- It is one `return` statement of one function. A literal does not own the variables it captures, so its `return` cannot move them; the other statements of a literal that is called inside a `return` write `move` as usual.
- Where leaving `move` out already means something else, it keeps that meaning: a copyable value is copied; a variable of an exclusive borrow type is reborrowed; a callback `f` is lent, and handing it on is still written `Box(move f)` (`Spec19.2.2`). The operand of a type assertion is still written `(move e).(T)`: without `move` it reads `e`.
- Writing the `move` stays valid and means the same; `goc vet` does not report it.

The operand of `move` (and a place moved under the second row above) must be a movable place:

| Place | Can it be moved out of? |
|---|---|
| Local variables owned by the current function, `move` parameters | Yes. After moving out, the variable is unusable until reassigned |
| Their field paths `x.f.g` (without going through pointers, `Box`, or indexing) | Yes (**partial move**). Afterward `x` as a whole is unusable, while the remaining fields remain usable; reassigning that field restores `x`. Not allowed if any type along the path has a `drop` declaration (`Spec16.2.5`) |
| `*b`, where `b` is a movable `Box[T]` | Yes: `v := move *b`. Extracts the inner value, consuming `b` |
| Places reached through borrows: `*p`, `p.f` (`p` is a pointer), value parameters of move-only types and their fields | No |
| Container elements: `v[i]`, `m[k]` | No |

Writing `move` on a non-movable place is a compile error. The diagnostic suggests: borrow it (`&v[i]`), or use `mem.Take` or `mem.Replace`.
The two statement forms in 1.3 and 1.4 can take values from non-movable places because they refill them within the same statement.

### 1.2 Where `move` Can Be Written

```
ValueExpr = Expression | MoveExpr .
MoveExpr  = "move" UnaryExpr .        // operand must be a movable place (1.1)
Operand   = … | "(" MoveExpr ")" .    // only for rule 3 below
```

1. **`move func` is a function literal.** When the token `move` is immediately followed by `func`, it is always the capture modifier of a function literal (`FunctionLit` in `Spec19.1`),
   not a `MoveExpr`. `move func() { … }()` means "immediately call a by-value-capturing literal". This loses no expressiveness: the operand of `move` must be a place,
   and a call result is never a place.
2. **`MoveExpr` appears only as a whole in value positions**; it is not a `UnaryExpr` and cannot be an operand of ordinary operators. Value positions are:
   - Initializers of variables and right-hand sides of assignments (including items of multi-assignments);
   - Arguments of calls, including calls in `defer`;
   - Elements and keys of composite literals;
   - Operands of `return`;
   - Both sides of the null-coalescing operator `??` (an explicit exception: both `move a ?? b` and `a ?? move b` are valid, see `Spec6.2.6`, because both sides hand over a value; `?*T` and `?[]T` as reborrows do not require `move`).

   Thus `move move x` (operand is not a place), `*move b`, `-move x`, `!move ok` (`MoveExpr` is not an operand of unary operators),
   and `move a + b` (grammatically invalid) are all compile errors. To extract the value from a `Box`, write `move *b` (see the table in 1.1).
3. **Parenthesized `(move x)`** may appear in only three places: as-is in a value position (same as `move x`); as the receiver of a method call `(move f).Close()` (`Spec15.2.6`);
   or as the operand of a type assertion or type switch `(move e).(type)` (`Spec8.2.9`, `Spec23.2.8`).
   In a type switch `switch v := (move x).(type)`, evaluating the switch target itself only reads `x`, and `x` is actually moved out only in branches that take ownership (such as `case Box[T]` or branches that extract an enum payload by value).
   All other uses—`(move x).f`, `(move x)[i]`, `(move f)()`—are compile errors: they move away an entire value, use one part, and silently discard the rest.
4. **`move (x)`** is valid and equivalent to `move x`: a parenthesized place is still a place.

### 1.3 Swap Assignment

In a multi-assignment `l1, l2, …, ln = r1, r2, …, rn`, a move-only RHS operand `ri` may omit `move`, and is valid even if it is a non-movable place, provided that:

- The same place (syntactically identical token-for-token place expression) also appears on the LHS of the same statement, and
- It appears on the RHS only this once, and not inside a function literal, and
- The place expression is **repeatable**: built from variable names, field selections, `*` dereferences, and indexing where index expressions themselves consist only of variable names, constants,
  field selections, and arithmetic among them—no calls, receives, or `++`. `v[next()], x = x, v[next()]` is a compile error:
  evaluating both sides calls `next()` twice, so what is taken and what is put back are not the same place.
- Variables used in those indices do not appear on the LHS of the same statement (`v[i], i = x, v[i]` is a compile error).
- The LHS places are pairwise disjoint: one cannot be a prefix of another, nor can one refer to the whole and another to a part through the same pointer
  (`p.a, *p = x, *p` is a compile error: writing `p.a` first would destroy the old `p.a` that was already taken as part of `*p`).
  Syntactically different indices that may coincide at runtime (`v[i]` and `v[j]`) do not count as overlapping; see the `i == j` rule below.

In other words: this statement takes a value from it and puts a value back into it. The most common form is swapping:

```go
p.a, p.b = p.b, p.a
v[i], v[j] = v[j], v[i]
*p, x = x, *p
```

- Evaluation order is the same as Go's assignment: index expressions and pointer operands on the LHS and all operands on the RHS are each evaluated once first, then all writes happen together.
  At no point during execution can any other code observe a place left empty.
- `v[i], v[j] = v[j], v[i]` changes nothing when `i == j`.
- Holds for any type; does not require a zero value.
- Map elements cannot participate in swap positions (writing `m[k]` inserts, `Spec7.1.7`).

### 1.4 Take-and-Write-Back

In a single assignment `place = expr`, `expr` may use `place` as a value once without writing `move`, even if it is non-movable:

```go
c.entries = append(c.entries, e)
c.items = keep(c.items)
m[k] = append(m[k], x)
```

Conditions:

- `place` on the LHS and RHS are syntactically identical place expressions.
- `place` appears only once in `expr`, and not inside a function literal; after it is taken out, it is considered moved out for the remainder of `expr`'s evaluation.
- `place` is a repeatable place expression (same as 1.3).
- `place`'s type has a zero value (`Zero`). Taking it out has the meaning of `mem.Take`: a zero value is left behind. Thus it is safe even when `place` appears in a conditionally evaluated position
  (the RHS of `&&`, `||`, or `??`): if not taken, the assignment destroys the old value as usual; if taken, it destroys the zero value left behind.
- Disallowed if the RHS uses another index of the same container that may overlap (`a[i].v = f(a[i].v, a[j].v)`).

### 1.5 The `mem` Package

Three functions written in safe goc, defined by their own bodies (see `Spec16.2.6` for `mem.Drop` and `mem.Forget`):

```go
package mem

// Swap exchanges the values of two places.
func Swap[T Owned](a, b *T) { *a, *b = *b, *a }

// Replace puts v into *p and returns the previous value.
func Replace[T Owned](p *T, move v T) T {
	*p, v = v, *p
	return v
}

// Take removes the value from *p, leaving the zero value behind.
func Take[T Zero & Owned](p *T) T {
	var z T
	*p, z = z, *p
	return z
}
```

The `Owned` in the constraints: all three functions store a value into the location pointed to by a parameter, and ordinary functions cannot store borrows into parameters (`Spec15.2.4`),
so `T` cannot carry borrows. To swap or replace two borrow-carrying places, write a swap assignment directly (1.3) without going through a function: `a.p, b.p = b.p, a.p`.

Common idioms:

| Need | Idiom |
|---|---|
| Take the value from an optional field, leaving `nil` | `old := mem.Take(&n.Next)`; where `n.Next` is narrowed, `mem.Take[?Box[Node]](&n.Next)` (`Spec10.1.9`) |
| Take a `Vec`, `map`, or `string` field, leaving it empty | `buf := mem.Take(&c.buf)` |
| Replace a field without a zero value (`Box[T]`) | `old := mem.Replace(&t.root, move newRoot)` |
| Extract an enum payload (`Spec8.2.9`) | When the whole enum is movable, use a consuming switch `switch v := (move e).(type)`; behind a borrow, switch on `*E` and then `mem.Take(v)` or `mem.Replace(v, …)` |

### 1.6 Length-Changing Operations Are Methods on `Vec` and `map`

Popping, removing, truncating, or inserting into the middle of a `Vec`, or taking an entry from a `map`, all change the container's length and cannot be expressed by swap assignment.
They are predeclared methods on `Vec` and `map` (signatures in `Spec10.1.2`), with no built-in syntax added to the language:

- `Vec`: `v.Pop()` pops the last element yielding `?T`; `v.Remove(i)` removes the element at index `i`; `v.Insert(i, move x)` inserts;
  `v.Truncate(n)` truncates to `n` elements (destroying the excess); `v.Clear()` clears all elements.
- `map`: `m.Take(k)` removes the value for key `k` yielding `?V`; `m.Clear()`.

Why they are methods rather than library functions (`slices.Insert(&v, i, x)`): an ordinary function cannot store a borrow carried by one parameter into another parameter (`Spec15.2.4`),
so a library function would only work for `T Owned`; methods take the "kept in the receiver" path and work for borrow-carrying elements as well.
`v = v[:n]` is not truncation: the RHS is a view and cannot be assigned to a `Vec` (`Spec5.3.2`, `Spec10.1.1`).

## 2. Rejected Alternatives

See the section for Spec14 in [Spec35](35-rationale.md).

## 3. Forward Compatibility

Disallowed in v0.1, can be opened later without breaking existing code:

- Keeping the zero-value requirement in 1.4 (leaving a zero value in place) ensures take-and-write-back remains unwind-safe under `Catch` (`Spec22.1.6`); fields without a zero value continue to use `mem.Replace`.
- More general indices in place expressions of 1.3 and 1.4 (those the compiler can prove evaluate identically twice).
- Cross-statement take-and-write-back.
- Map elements participating in swaps.
- Omitting `move` at use sites outside `return` (e.g., when a variable is never used afterward).
- Forms like `(move x).f`: partially moving out and discarding the rest (1.2 rule 3).

Fixed at release: the move-out rules and meaning of `move` in 1.1 (including "`x` is unusable after `move x` regardless of type"); 1.2 rule 1 (`move func` is always a function literal); evaluation order of swap assignments; meanings of the three `mem` functions.

## 4. Implementation Gaps

- **`move` on a copyable value parameter** (1.1): `t := move s` with `s string` a value parameter is refused ("cannot move out of `s`, which is borrowed"); the table in 1.1 excludes only value parameters of move-only types. Write `t := s`. `tests/goc/open/value_param_move.goc`.
- **A field path through a `Box`** (`move b.f` with `b` a movable `Box[S]`, 1.1): the table in 1.1 excludes it, but the compiler accepts it, inside a `return` and elsewhere, and treats it as a partial move out of `*b`. Nothing unsafe follows from it.
