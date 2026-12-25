#!/usr/bin/env python3
"""
Suite 8: operand k of a construct holds a borrow x a later operand changes what
it borrows x every construct with several operands (Spec12.2.6).

The operands are evaluated left to right, so the borrow is alive (in the value
being made) when the later operand runs: refused. With an operand that only
reads, or with the changing one first, the same construct is legal and must
run clean.
"""
from borrow_oracle import main

PRE = r'''package main

import (
	"cell"
	"fmt"
	"slices"
	"sync/atomic"
)

var sum atomic.Int64
func add(n int) { sum.Add(int64(n)) }

type P struct{ p *const int; n int }
type NP struct{ n int; p *const int }
type PS struct{ s []const int; n int }
type PH struct{ h H; n int }
type PF struct{ p P; n int }
type PW struct{ w *int; n int }
type PO struct{ o ?*const int; n int }
type H struct{ p *const int }
type E enum { A PF; B int }
type C cell.Var[int]
type Op interface { Do(p *const int, n int) int }
type Imp struct{ k int }
func (i *const Imp) Do(p *const int, n int) int { return *p + n + i.k }
type T struct{ vs Vec[Vec[int]]; big Vec[Big]; n int }
type Big struct{ a, b, c, d int }
func (b *const Big) sum(n int) int { return b.a + b.d + n }
func (b *Big) inc(n int) { b.a += n; b.d += n }

func id(p *const int) *const int { return p }
func mkh(p *const int) H { return H{p: p} }
func (h H) get(n int) int { return *h.p + n }
func (h *const H) pget(n int) int { return *h.p + n }
func fp(p *const int, n int) int { return *p + n }
func fs(s []const int, n int) int { return s[0] + n }
func fh(h H, n int) int { return *h.p + n }
func fo(p ?*const int, n int) int { if p != nil { return *p + n }; return n }
func fw(p *int, n int) { *p += n }
func fv(v Vec[int], n int) int { return v[0] + n }
func fvar(p *const int, ns ...int) int { return *p + ns[0] }
func f3(n int, p *const int, m int) int { return *p + n + m }
func fpp(p *const int, q *const int) int from p { return *p + *q }
func fnp(n int, p *const int) int { return *p + n }
func (v2 *const Imp) rec(p *const int, n int) int { return *p + n }

func grow(v *Vec[int]) int { for i := 0; i < 1000; i++ { v.push(i) }; return 0 }
func reset(v *Vec[int]) int { *v = Vec[int]{5}; return 0 }
func eatv(move v Vec[int]) int { return len(v) }
func tail(w *const Vec[int], n int) []const int { return w[n:] }
func run(f func() int) int { return f() }
func ro(v *const Vec[int]) int { return len(v) }
func growvv(v *Vec[Vec[int]]) int { for i := 0; i < 1000; i++ { v.push(Vec[int]{i}) }; return 0 }
func growb(v *Vec[Big]) int { for i := 0; i < 1000; i++ { v.push(Big{}) }; return 0 }
func (t *T) grow() int { return growvv(&t.vs) + growb(&t.big) }
func (t *T) bump() int { t.n++; return t.n }
func (t *const T) len() int { return len(t.vs) }
func two(p *const int, n int) (*const int, int) { return p, n }
'''.replace("type C cell.Var[int]\n", "").replace('	"cell"\n', "").replace(" int from p { return *p + *q }", " int { return *p + *q }")

# Constructs: {R} an operand of type *const int into v, {M} an int operand.
CONSTRUCTS = {
    "struct":        "x := P{{p: {R}, n: {M}}}; add(*x.p)",
    "struct_pos":    "x := P{{{R}, {M}}}; add(*x.p)",
    "struct_nested": "x := PF{{p: P{{p: {R}, n: 1}}, n: {M}}}; add(*x.p.p)",
    "struct_inner":  "x := PF{{p: P{{p: {R}, n: {M}}}, n: 1}}; add(*x.p.p)",
    "struct_h":      "x := PH{{h: mkh({R}), n: {M}}}; add(*x.h.p)",
    "struct_opt":    "x := PO{{o: {R}, n: {M}}}; if x.o != nil {{ add(*x.o) }}",
    "struct_fn":     "x := P{{p: id({R}), n: 1 + {M}}}; add(*x.p)",
    "struct_vec":    "x := PS{{s: v[:], n: {M}}}; add(x.s[0])",
    "array":         "x := [2]*const int{{{R}, &w[{M}]}}; add(*x[0])",
    "vec":           "x := Vec[*const int]{{{R}, &w[{M}]}}; add(*x[0])",
    "vec_struct":    "x := Vec[P]{{P{{p: {R}, n: 1}}, P{{p: &w[0], n: {M}}}}}; add(*x[0].p)",
    "view":          "x := []const *const int{{{R}, &w[{M}]}}; add(*x[0])",
    "map":           "x := map[int]*const int{{1: {R}, 2: &w[{M}]}}; if q := &x[1]; q != nil {{ add(**q) }}",
    "map_key":       "x := map[int]*const int{{1: {R}, 2 + {M}: &w[0]}}; if q := &x[1]; q != nil {{ add(**q) }}",
    "enum":          "x := E.A(PF{{p: P{{p: {R}, n: 1}}, n: {M}}}); switch y := x.(type) {{ case E.A: add(*y.p.p); case E.B: }}",
    "box":           "x := Box(P{{p: {R}, n: {M}}}); add(*x.p)",
    "call":          "add(fp({R}, {M}))",
    "call_mid":      "add(f3(1, {R}, {M}))",
    "call_h":        "add(fh(mkh({R}), {M}))",
    "call_opt":      "add(fo({R}, {M}))",
    "call_view":     "add(fs(v[:], {M}))",
    "call_implicit": "add(fs(v, {M}))",
    "call_byval":    "add(fv(v, {M}))",
    "call_nested":   "add(fp(id({R}), 1 + {M}))",
    "call_arg":      "add(fpp({R}, &w[{M}]))",
    "call_lit":      "add(fh(H{{p: {R}}}, {M}))",
    "variadic":      "add(fvar({R}, {M}, 2))",
    "println":       "fmt.Println(*{R}, {M}); x, _ := two({R}, {M}); add(*x)",
    "funcvalue":     "f := func(p *const int, n int) int {{ return *p + n }}; add(f({R}, {M}))",
    "boxfunc":       "var f Box[func(*const int, int) int] = Box(func(p *const int, n int) int {{ return *p + n }}); add(f({R}, {M}))",
    "iface":         "i := Imp{{}}; var o *const Op = &i; add(o.Do({R}, {M}))",
    "method":        "i := Imp{{}}; add(i.Do({R}, {M}))",
    "recv_val":      "add(mkh({R}).get({M}))",
    "recv_ptr":      "add(mkh({R}).pget({M}))",
    "recv_var":      "h := mkh({R}); add(h.get({M}))",
    "recv_varptr":   "h := mkh({R}); add(h.pget({M}))",
    "append":        "x := Vec[P]{{}}; x = append(x, P{{p: {R}, n: 1}}, P{{p: &w[0], n: {M}}}); add(*x[0].p)",
    "append_ptr":    "x := Vec[*const int]{{}}; x = append(x, {R}, &w[{M}]); add(*x[0])",
    "assign":        "var x *const int = &w[0]; n := 0; x, n = {R}, {M}; add(*x + n)",
    "define":        "x, n := id({R}), {M}; add(*x + n)",
    "define_h":      "x, n := mkh({R}), {M}; add(*x.p + n)",
    "ret":           "f := func(v *Vec[int]) (*const int, int) {{ return {PR}, {PM} }}; x, n := f(&v); add(*x + n)",
    "ret_struct":    "f := func(v *Vec[int]) P {{ return P{{p: {PR}, n: {PM}}} }}; x := f(&v); add(*x.p)",
    "ret_named":     "f := func(v *Vec[int]) (x *const int, n int) {{ return {PR}, {PM} }}; x, n := f(&v); add(*x + n)",
    "equal":         "add(*id({R})); if id({R}) == &w[{M}] {{ add(1) }}",
    "closure":       "f := func(f func() int, n int) int {{ return f() + n }}; add(f(func() int {{ return *{R} }}, {M}))",
    "closure_lit":   "f := func(f func() int, p P) int {{ return f() + *p.p }}; add(f(func() int {{ return v[0] }}, P{{p: &w[0], n: {M}}}))",
    "index":         "f := func(s []const int) []const int {{ return s }}; add(f(v[:])[{M} * 0])",
    "defer":         "defer fp(id({R}), {M})",
}
# "ret*" are written in a function that has v through a pointer.
READS = {
    "addr":   ("", "&v[0]", "&v[0]"),
    "call":   ("", "id(&v[0])", "id(&v[0])"),
    "var":    ("pv := id(&v[0])", "pv", None),
    "moved":  ("var pv *const int = &v[0]", "pv", None),
    "field":  ("hv := mkh(&v[0])", "hv.p", None),
    "method": ("", "id(&v[len(v) - 1])", "id(&v[len(v) - 1])"),
}
CHANGE = {
    "grow":    ("grow(&v)", "grow(v)"),
    "reset":   ("reset(&v)", "reset(v)"),
    "move":    ("eatv(move v)", None),
    "closure": ("run(func() int { v = Vec[int]{5}; return 0 })", None),
    "nested":  ("(0 + ro(&w) * grow(&v))", "(0 + ro(w) * grow(v))"),
    "arg":     ("fnp(grow(&v), &w[0]) * 0", "fnp(grow(v), &w[0]) * 0"),
}
KEEP = {
    "len":   ("len(v) * 0", "len(v) * 0"),
    "read":  ("ro(&v) * 0", "ro(v) * 0"),
    "elem":  ("v[0] * 0", "(*v)[0] * 0"),
    "other": ("grow(&w)", None),
}

# (name, legal?, statements) over a T t, a Vec v, and w.
EXTRA = [
    # Receivers and values inside containers, changed under the call.
    ("recv_elem",       False, "add(t.big[0].sum(growb(&t.big)))"),
    ("recv_elem_t",     False, "add(t.big[0].sum(t.grow()))"),
    ("recv_elem_mut",   False, "t.big[0].inc(growb(&t.big))"),
    ("recv_box",        False, "b := Box(Big{a: 1}); f := func(b *Box[Big]) int { *b = Box(Big{}); return 0 }; add(b.sum(f(&b)))"),
    ("recv_field",      True,  "add(t.len() + t.big[0].sum(t.len()))"),
    ("recv_self",       True,  "f := func(t *const T, n int) int { return n }; n := t.bump(); add(f(&t, n))"),
    ("recv_const_mut",  True,  "x := Imp{k: 1}; f := func(x *Imp) int { x.k++; return x.k }; add(x.rec(&w[0], f(&x)))"),
    ("byval_elem",      False, "add(fv(t.vs[0], growvv(&t.vs)))"),
    ("byval_other",     True,  "add(fv(t.vs[0], growb(&t.big)))"),
    ("push_elem",       False, "t.vs[0].push(growvv(&t.vs))"),
    ("push_elem_ok",    True,  "t.vs[0].push(growb(&t.big)); t.vs[0].push(len(t.vs))"),
    ("push_ok",         True,  "v.push(grow(&v)); q := &v; q.push(grow(q)); q.Insert(0, grow(q)); add(len(v))"),
    ("push_boxed_ptr",  False, "b := Box(T{}); q := &b.vs; q.push(func() Vec[int] { b = Box(T{}); return Vec[int]{} }())"),
    ("iface_reads",     True,  "f := func(s []const int) int { return len(s) }; var p *const int = &v[0]; add(f(v[:]) + *p)"),
    ("copied_elems",    True,  "x := Vec[*const int]{&w[0]}; c := slices.Clone(x[:]); x = Vec[*const int]{}; add(*c[0])"),
    ("viewed_elems",    False, "x := Vec[*const int]{&w[0]}; c := x[:]; x = Vec[*const int]{}; add(*c[0])"),
    ("viewed_grown",    False, "x := Vec[*const int]{&w[0]}; c := x[:]; x.push(&w[0]); add(*c[0])"),
    ("viewed_nested",   False, "x := Vec[Vec[*const int]]{Vec[*const int]{&w[0]}}; c := x[0][:]; x.Clear(); add(*c[0])"),
    ("viewed_ok",       True,  "x := Vec[*const int]{&w[0]}; c := x[:]; p := c[0]; x = Vec[*const int]{}; add(*p)"),
    ("vec_as_view",     False, "x := Vec[*const int]{&w[0]}; f := func(s []const *const int, n int) int { return *s[0] + n }; g := func(x *Vec[*const int]) int { *x = Vec[*const int]{}; return 0 }; add(f(x, g(&x)))"),
    ("insert_elem",     False, "t.vs[0].Insert(growvv(&t.vs), 1)"),
    ("remove_elem",     False, "add(t.vs[0].Remove(growvv(&t.vs)))"),
    ("trunc_elem",      False, "t.vs[0].Truncate(growvv(&t.vs))"),
    ("copy_dst",        False, "copy(v[:], tail(&w, grow(&v)))"),
    ("copy_overlap",    True,  "v.push(2); copy(v[:], v[1:])"),
    ("op_assign",       False, "v[0] += grow(&v)"),
    ("op_assign_field", False, "t.big[0].a += t.grow()"),
    ("op_assign_box",   False, "b := Box(Big{a: 1}); f := func(b *Box[Big]) int { *b = Box(Big{}); return 0 }; b.a += f(&b)"),
    ("op_assign_ok",    True,  "v[0] += ro(&v); v[0] += v[0] + len(v); t.n += t.bump()"),
    ("set_elem",        True,  "v[0] = grow(&v); add(v[0])"),
    ("set_pair",        True,  "n := 0; v[0], n = 5, grow(&v); add(v[0] + n)"),
    ("index_place",     True,  "add(v[grow(&v)])"),
    # Writable borrows.
    ("writable_then_change", False, "x := PW{w: &v[0], n: grow(&v)}; *x.w = 1"),
    ("writable_then_read",   True,  "x := PW{w: &v[0], n: len(v) + v[0]}; *x.w = 1"),
    ("writable_twice",       False, "x := [2]*int{&v[0], &v[0]}; *x[0] = 1"),
    ("readonly_twice",       True,  "x := [2]*const int{&v[0], &v[0]}; add(*x[0] + *x[1])"),
    ("writable_call",        False, "fw(&v[0], grow(&v))"),
    ("writable_call_read",   True,  "fw(&v[0], len(v))"),
    ("pointer_var",          True,  "p := &t; f := func(p *T, n int) int { return p.n + n }; add(f(p, p.bump()))"),
    ("pointer_var_lit",      True,  "p := &t; x := struct{ t *T; n int }{t: p, n: p.bump()}; add(x.t.n + x.n)"),
    ("pointer_var_end",      False, "p := &t.vs[0]; f := func(p *Vec[int], n int) int { return len(p) + n }; add(f(p, t.grow()))"),
    ("pointer_moved",        False, "p := &t.vs[0]; f := func(p *Vec[int], n int) int { return len(p) + n }; add(f(move p, t.grow()))"),
    # Left alone by what runs before them, or between.
    ("three",           False, "x := struct{ a, b *const int; n int }{a: &v[0], b: &w[0], n: grow(&v)}; add(*x.a)"),
    ("three_mid",       False, "x := struct{ a *const int; n int; b *const int }{a: &v[0], n: reset(&v), b: &w[0]}; add(*x.a)"),
    ("three_ok",        True,  "x := struct{ a *const int; n int; b *const int }{a: &w[0], n: reset(&v), b: &v[0]}; add(*x.a + *x.b)"),
    ("coalesce",        True,  "var o ?*const int; x := P{p: o ?? &v[0], n: 1}; add(*x.p)"),
    ("coalesce_bad",    False, "var o ?*const int; x := P{p: o ?? &v[0], n: grow(&v)}; add(*x.p)"),
    ("swap",            True,  "a := &v[0]; b := &w[0]; a, b = b, a; add(*a + *b); v[0], w[0] = w[0], v[0]"),
    ("holds_end",       True,  "x := P{p: &v[0], n: 1}; add(*x.p); grow(&v); y := P{p: &v[0], n: len(v)}; add(*y.p); reset(&v)"),
]


HEAD = """
	v := Vec[int]{41}
	w := Vec[int]{7}
	t := T{vs: Vec[Vec[int]]{Vec[int]{3}}, big: Vec[Big]{Big{a: 1, d: 2}}}
	_ = v[0] + w[0] + t.n
"""


def program(bodies):
    fns = "".join(f"func test{i}() {{{HEAD}\t{b}\n}}\n" for i, b in enumerate(bodies))
    calls = "".join(f"\ttest{i}()\n" for i in range(len(bodies)))
    return PRE + fns + "func main() {\n" + calls + "\tfmt.Println(sum.Load())\n}\n"


def build():
    cases = []
    for cn, tmpl in CONSTRUCTS.items():
        ret = cn.startswith("ret")
        fixed = "{R}" not in tmpl and not ret
        for rn, (pre, r, pr) in READS.items():
            if ret and pr is None or fixed and rn != "addr":
                continue
            if rn == "moved":
                r = "move pv"
            # (An argument that borrows through a call or a literal is read again
            # when the outer call starts: a moved one is refused there.)
            if rn == "moved" and cn in ("closure", "println", "equal", "call_h", "call_nested", "call_lit", "defer"):
                continue
            for group, want in ((CHANGE, "reject"), (KEEP, "accept")):
                for mn, (m, pm) in group.items():
                    if ret and pm is None:
                        continue
                    if want == "accept" and mn == "other" and "w[" in tmpl:
                        continue
                    if ret and mn in ("nested", "arg"):
                        pm = "(0 + 1 * grow(v))"
                    p2 = pr.replace("&v[", "&(*v)[") if pr else None
                    body = pre + "; " + tmpl.format(R=r, M=m, PR=p2, PM=pm) if pre else tmpl.format(R=r, M=m, PR=p2, PM=pm)
                    cases.append((f"{cn}__{rn}__{mn}", want, body))
    # The changing operand first.
    for cn, code in {
        "struct":   "x := NP{{n: {M}, p: &v[0]}}; add(*x.p)",
        "call":     "add(fnp({M}, &v[0]))",
        "array":    "x := [2]*const int{{&w[{M}], &v[0]}}; add(*x[1])",
        "assign":   "var x *const int = &w[0]; n := 0; n, x = {M}, &v[0]; add(*x + n)",
        "append":   "x := Vec[*const int]{{}}; x = append(x, &w[{M}], &v[0]); add(*x[1])",
        "nested":   "x := PF{{n: {M}, p: P{{p: &v[0], n: 1}}}}; add(*x.p.p)",
        "binary":   "add({M} + *id(&v[0]))",
    }.items():
        for mn in ("grow", "reset"):
            cases.append((f"first_{cn}__{mn}", "accept", code.format(M=CHANGE[mn][0])))
    for n, ok, body in EXTRA:
        cases.append(("x_" + n, "accept" if ok else "reject", body))
    return cases


if __name__ == "__main__":
    main("Suite 8 (operands that borrow)", build(), program)
