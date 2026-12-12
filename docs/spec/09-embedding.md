# Spec9. Struct Embedding

Embedding is syntactic sugar: an unnamed field, together with "fields and methods selectable through it can be selected directly on the outer struct".
It is not inheritance, creates no subtype relationship, and introduces no dynamic dispatch. The rules follow Go; forms Go supports that are unsupported here are compile errors.

## 1. Syntax

```
FieldDecl     = ( IdentifierList Type | EmbeddedField ) [ Tag ] .
EmbeddedField = TypeName [ TypeArgs ] .
```

## 2. Rules

### 2.1 What Can Be Embedded

- The embedded type must be a named type declared with `type` (in the current package or imported), and may be an instantiation of a generic type (`Base[int]`).
- Cannot embed: interface types (`Spec23.2.2`: bare interfaces cannot be fields), type parameters, predeclared types (`int`, `string`, `Vec[T]`, `Box[T]`, `map[K]V`, etc.), pointers (`*T`, `*const T`), `Box[T]`, `?T`.
- The name of the embedded field is the type name without package qualifier or type arguments: the field name of `pkg.Base[int]` is `Base`.
- Field names (including embedded field names) must be unique within a struct: embedding both `a.Config` and `b.Config` is a compile error.
- Whether an embedded field is exported depends on whether its name starts with an uppercase letter.
- An embedded field may carry a tag.

### 2.2 It Is Just a Field

Aside from promotion in 2.3, an embedded field is no different from an ordinary field:

- Layout: stored inline at its declaration position.
- Derivation of copy category, zero value, borrow-containment, and `Owned`/`Sendable`/`Shareable` counts it as a field as usual.
- Accessed by field name: `u.Base`, `u.Base.ID`.
- In composite literals, it must be initialized by its field name: `User{Base: Base{ID: 1}, Name: "n"}`. Promoted field names cannot appear in literals (same as Go).
- There is no conversion from the outer struct to the embedded type: if a parameter expects `Base`, write `f(u.Base)`; `f(u)` is a type error.

### 2.3 Promotion

Resolution of selector `x.f` matches Go:

- Look up `f` in `x`'s type: first check fields and methods declared directly on it (depth 0), then fields and methods of embedded fields (depth 1), and so on.
- Take the shallowest depth. If there is exactly one `f` at that depth, `x.f` refers to it; if there are multiple, `x.f` is a compile error (ambiguous), and the full path must be written.
- A field or method declared on the outer struct shadows one of the same name on an embedded type; this is valid and is the sole meaning of "overriding": calls made through the embedded type's own methods still call the embedded type's method, never dispatching back to the outer type.
- Ambiguity is reported only when the name is used, not at declaration time (same as Go).

Once `x.f` resolves via promotion to `x.E1.E2.f`, all rules apply to the expanded form:

- Borrow checking borrows only the field on the path: calling `u.Touch()` (from `Base`) borrows only `u.Base`, without interfering with borrowing `u.Name` at the same time.
- Receiver handling per `Spec13.1.8` applies to `u.Base`: a `*Base`-receiver method requires `u` to be a writable place.
- Method expressions `User.Touch` are allowed. Method values `u.Touch` do not exist in v0.1 (`Spec19.2.6`), including for promoted methods.

### 2.4 Interface Satisfaction

Promoted methods count as methods of the outer type and participate in `Spec23.2.4`:
An outer type `S` satisfies method `m` of interface `I` when `S` has a unique method of that name (either declared directly or via promotion) with the same signature and compatible read-onlyness.

- Read-onlyness is determined by the method's receiver on the embedded type, regardless of whether it was promoted.
- An ambiguous name does not count as having the method.

### 2.5 Compile-Time Reflection

`meta.Fields[S]()` lists an embedded field as a single field with the `Embedded` flag; promoted fields are not listed separately.
Flattening an embedded struct's fields into the outer level in JSON (the behavior of Go's `encoding/json`) is implemented by the library using this flag, not a language rule.

## 3. Examples

```go
type Base struct {
	ID      int
	Created time.Time
}

func (b Base) Age() time.Duration { return time.Since(b.Created) }
func (b *Base) Touch()            { b.Created = time.Now() }

type User struct {
	Base
	Name string
}

func (u User) String() string { return u.Name }

u := User{Base: Base{ID: 1}, Name: "n"}
u.ID = 2            // u.Base.ID
u.Touch()           // (&u.Base).Touch()
_ = u.Age()         // u.Base.Age()
show(u.Base)        // Write out Base explicitly when needed
```

## 4. Differences from Go

There is no difference in semantics. The following forms are valid in Go and compile errors here:

| Go Form | How to Write Here |
|---|---|
| Embedding a pointer `struct{ *Base }` | Named field `base *Base` (or `Box[Base]`), with manual forwarding for needed methods |
| Embedding an interface `struct{ io.Reader }` | Named field `r Box[io.Reader]` or `r *io.Reader`, with manual forwarding |
| Embedding a predeclared type `struct{ int }` | Named field |

## 5. Rejected Alternatives

| Alternative | Reason for Rejection |
|---|---|
| Omit embedding in v0.1 | The rules are completely determined by Go with no design risk; it is ubiquitous when porting Go code. Several places in `std` had previously diverged from Go APIs due to lacking embedding (`bufio.ReadWriter`, `ecdsa.PrivateKey`, `gzip`'s `Header`, `textproto.Conn`) |
| Also support embedding `*T`, `Box[T]`, and pointers to dynamic interfaces in v0.1 | Real demand exists (`bufio.ReadWriter`, `struct{ io.Reader }`), but requires extra auto-dereferencing and dynamic-forwarding rules; can be added later without breaking existing code |
| Treat embedding as inheritance: outer type implicitly converts to embedded type | Introduces subtyping, requiring reworking borrowing, ownership, and layout derivation; Go does not do this either |
| Report any name conflict as an error at declaration time without depth rules | Having an outer method shadow an embedded type's method of the same name is a common intentional idiom in Go (redefining `String()` on the outer type) |

## 6. Forward Compatibility

Prohibited in v0.1, can be relaxed later without breaking existing code:

- Embedding `*T`, `*const T`, `Box[T]` (field name taken from `T`, promoted via auto-dereferencing)
- Embedding pointers or `Box` of dynamic interfaces (promoted methods become dynamically dispatched forwarders)
- Embedding predeclared types
- Using embedding to represent C++ base class subobjects (and interaction with `@implements`)

Fixed upon release:

- Naming rule for embedded fields
- Promotion by shallowest depth, with multiple matches at the same depth being ambiguous
- No conversion from outer type to embedded type

## 7. Implementation Gaps

There are currently no known implementation gaps. Embedded field declarations (2.1), depth-based promotion and ambiguity checks (2.3), method expressions `T.M` (including promoted methods, 2.3), satisfying interfaces via forwarding methods (including instantiations of generic structs, generating forwarding methods on first conversion to an interface, 2.4), the `Embedded` flag in `meta.Fields` and `encoding/json` flattening embedded struct fields into the outer level using it (shallower fields of the same name take precedence, same as Go, 2.5) are all implemented; in the standard library, `gzip.Reader` and `gzip.Writer` embed `Header`, and `ecdsa.PrivateKey` embeds `PublicKey`. `bufio.ReadWriter` (Go embeds `*Reader` and `*Writer`; 2.1 disallows embedding pointers) and `textproto.Conn` (read/write state cannot be owned in the same struct as the connection) keep named fields with forwarding methods, with reasons documented in their respective doc comments.
