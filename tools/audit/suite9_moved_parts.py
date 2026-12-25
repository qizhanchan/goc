#!/usr/bin/env python3
"""
Suite 9: a place moved away x every way to use or set a part of it afterwards
(Spec14.1.1): refused until the place itself is assigned again. The legal twins
count drops: every value is destroyed exactly once.
"""
from borrow_oracle import main

PRE = r'''package main

import (
	"fmt"
	"mem"
	"os"
	"sync/atomic"
)

var made, dropped atomic.Int64

type D struct{ id int }
drop (d *D) {
	if d.id != 77 { fmt.Println("bad drop", d.id); os.Exit(3) }
	d.id = -1
	dropped.Add(1)
}
func mkd() D { made.Add(1); return D{id: 77} }

type In struct{ n int; v Vec[int]; d D }
type L struct{ n int; v Vec[int]; a [2]int; in In; b Box[In]; d D; o ?D; vd Vec[D]; m map[int]int }
type LD struct{ n int; v Vec[int]; d D }
drop (l *LD) { if l.d.id != 77 { fmt.Println("bad LD"); os.Exit(3) } }

func mki() In { return In{n: 1, v: Vec[int]{1}, d: mkd()} }
func mkl() L { return L{n: 1, v: Vec[int]{1, 2}, in: mki(), b: Box(mki()), d: mkd(), o: mkd(), vd: Vec[D]{mkd()}, m: map[int]int{1: 1}} }
func mkld() LD { return LD{n: 1, v: Vec[int]{1}, d: mkd()} }
func (l *L) set() { l.n = 1 }
func (i *In) set() { i.n = 1 }
func setn(p *int) { *p = 1 }
func yes() bool { return true }
func eat[T any](move x T) {}
func clean(i int) {
	if made.Load() != dropped.Load() { fmt.Println("leak", i, made.Load(), dropped.Load()); os.Exit(4) }
}
'''


def program(bodies):
    fns = "".join(f"func test{i}() {{\n\t{b}\n}}\n" for i, b in enumerate(bodies))
    calls = "".join(f"\ttest{i}()\n\tclean({i})\n" for i in range(len(bodies)))
    return PRE + fns + "func main() {\n" + calls + "}\n"


# Uses of a part of X (an L).
PART = {
    "field":       "X.n = 1",
    "field_vec":   "X.v = Vec[int]{3}",
    "field_drop":  "X.d = mkd()",
    "nested":      "X.in.n = 1",
    "nested_drop": "X.in.d = mkd()",
    "array":       "X.a[0] = 1",
    "elem":        "X.v[0] = 1",
    "map":         "X.m[2] = 1",
    "box":         "X.b.n = 1",
    "box_star":    "*X.b = mki()",
    "opt":         "X.o = nil",
    "incdec":      "X.n++",
    "opassign":    "X.n += 1",
    "append":      "X.v = append(X.v, 1)",
    "push":        "X.v.push(1)",
    "addr":        "p := &X.n; *p = 1",
    "addr_arg":    "setn(&X.n)",
    "method":      "X.set()",
    "method_in":   "X.in.set()",
    "multi":       "k := 0; X.n, k = 1, 2; _ = k",
    "multi_def":   "X.n, X.a[1] = 1, 2",
    "swap":        "k := 5; X.n, k = k, X.n",
    "closure":     "ff := func() { X.n = 1 }; ff()",
    "defer":       "defer func() { X.n = 1 }()",
    "range":       "for X.n = 0; X.n < 1; X.n++ { }",
    "read":        "fmt.Println(X.n)",
}
# How x (or the part X of it) goes away.
AWAY = {
    "eat":      ("x := mkl()", "eat(move x)", "x"),
    "assign":   ("x := mkl()", "y := move x; _ = y.n", "x"),
    "drop":     ("x := mkl()", "mem.Drop(move x)", "x"),
    "branch":   ("x := mkl()", "if yes() { eat(move x) }", "x"),
    "closure":  ("x := mkl()", "f := move func() { _ = x.n }; f()", "x"),
    "loop":     ("x := mkl()", "for i := 0; i < 1; i++ { eat(move x); break }", "x"),
    "field":    ("x := struct{ l L; k int }{l: mkl()}", "eat(move x.l)", "x.l"),
    "whole_of": ("x := struct{ l L; k int }{l: mkl()}", "eat(move x)", "x.l"),
    "array":    ("x := [1]L{mkl()}", "eat(move x)", "x[0]"),
    "boxed":    ("x := Box(mkl())", "eat(move x)", "x"),
    "unboxed":  ("x := Box(mkl())", "y := move *x; _ = y.n", "x"),
}

EXTRA = [
    ("drop_type",       False, "x := mkld(); eat(move x); x.n = 1"),
    ("drop_type_vec",   False, "x := mkld(); eat(move x); x.v = Vec[int]{1}"),
    ("box_star",        False, "x := Box(1); y := move x; *x = 2; _ = *y"),
    ("box_star_again",  False, "x := Box(mki()); y := move *x; *x = mki(); _ = y.n"),
    ("pointer",         False, "n := 1; p := &n; q := move p; _ = *q; *p = 2"),
    ("part_of_part",    False, "x := mkl(); eat(move x.in); x.in.n = 1"),
    ("part_of_part_v",  False, "x := mkl(); eat(move x.in); x.in.v = Vec[int]{1}"),
    ("all_fields",      False, "x := mki(); eat(move x); x.n = 1; x.v = Vec[int]{1}; x.d = mkd()"),
    ("param",           False, "f := func(move x In) { eat(move x); x.n = 1 }; f(mki())"),
    ("back_edge",       False, "x := mki(); for i := 0; i < 2; i++ { x.n = 1; if i == 0 { continue }; eat(move x) }; for i := 0; i < 2; i++ { x.n = i }"),
    ("ok_whole",        True,  "x := mki(); eat(move x); x = mki(); x.n = 1; x.v[0] = 2"),
    ("ok_whole_drop",   True,  "x := mkld(); eat(move x); x = mkld(); x.n = 1"),
    ("ok_whole_branch", True,  "x := mki(); if yes() { eat(move x); x = mki() }; x.n = 1"),
    ("ok_field_back",   True,  "x := mkl(); eat(move x.in); x.in = mki(); x.in.n = 2; eat(move x)"),
    ("ok_vec_back",     True,  "x := mkl(); eat(move x.v); x.v = Vec[int]{9}; x.v[0] = 1; x.v = append(x.v, 2)"),
    ("ok_drop_back",    True,  "x := mkl(); eat(move x.d); x.d = mkd()"),
    ("ok_other_field",  True,  "x := mkl(); eat(move x.in); x.n = 2; x.v.push(3); x.d = mkd(); x.b.n = 3"),
    ("ok_deep_back",    True,  "x := mkl(); eat(move x.in.d); x.in.n = 1; x.in.d = mkd(); eat(move x)"),
    ("ok_deep_whole",   True,  "x := mkl(); eat(move x.in.d); x.in = mki(); x.in.n = 1"),
    ("ok_left_empty",   True,  "x := mkl(); eat(move x.in.d); eat(move x.d); eat(move x.vd)"),
    ("ok_box",          True,  "x := Box(mki()); y := move *x; x = Box(mki()); x.n = y.n; *x = mki()"),
    ("ok_writeback",    True,  "x := mkl(); x.v = append(x.v, 1); keep := func(move v Vec[int]) Vec[int] { return move v }; x.v = keep(x.v); x.v[0] = 1"),
    ("ok_star_back",    True,  "x := Box(Vec[int]{1}); *x = append(*x, 2); (*x)[0] = 3"),
    ("ok_swap",         True,  "x := mkl(); y := mkl(); x.in, y.in = y.in, x.in; x.in.n = 1; x, y = y, x; y.n = 2"),
    ("ok_copy",         True,  "n := 1; k := move n; n = 2; _ = n + k"),
    ("ok_loop",         True,  "x := mki(); for i := 0; i < 3; i++ { x.n = i; eat(move x); x = mki() }"),
]


def build():
    cases = []
    for an, (decl, gone, X) in AWAY.items():
        for pn, use in PART.items():
            cases.append((f"{an}__{pn}", "reject", f"{decl}\n\t{gone}\n\t{use.replace('X', X)}"))
        if an not in ("unboxed",):
            again = {"field": "x.l = mkl()", "whole_of": "x = struct{ l L; k int }{l: mkl()}",
                     "array": "x = [1]L{mkl()}", "boxed": "x = Box(mkl())"}.get(an, "x = mkl()")
            for pn in ("field", "field_vec", "field_drop", "nested_drop", "elem", "append", "method", "swap"):
                cases.append((f"{an}__again__{pn}", "accept", f"{decl}\n\t{gone}\n\t{again}\n\t{PART[pn].replace('X', X)}"))
    for n, ok, body in EXTRA:
        cases.append(("x_" + n, "accept" if ok else "reject", body))
    return cases


if __name__ == "__main__":
    main("Suite 9 (parts of a moved place)", build(), program)
