#!/usr/bin/env python3
"""
Suite 7: a value whose type has a `drop` and holds a borrow x every way what it
borrows can go away before that drop runs (Spec12.2.3).

Each holder is crossed with each invalidation (must be refused), and with
"end the holder first, then invalidate" (must be accepted and run clean).
"""
from borrow_oracle import main

PRE = r'''package main

import (
	"fmt"
	"future"
	"mem"
	"runtime"
	"sync/atomic"
)

var sum atomic.Int64
func add(n int) { sum.Add(int64(n)) }

type G struct{ p *const int }
drop (g *G) { add(*g.p) }

type GG[T any] struct{ p T; q *const int }
drop (g *GG[T]) { add(*g.q) }

type E enum { A G; B int }
type EB enum { A *const int; B int }
drop (e *EB) {
	switch p := e.(type) {
	case EB.A: add(**p)
	case EB.B:
	}
}

type S struct{ n int; g G }
type SS struct{ s S; k string }
type W[T any] struct{ x T; n int }

func mk(p *const int) G { return G{p: p} }
func mk2(p *const int) (G, error) { return G{p: p}, nil }
func eat(move g G) int { return *g.p }
func look(g G) int { return *g.p }
func (g G) val() int { return *g.p }
func (g *const G) ptr() int { return *g.p }
func (g *const G) self() *const G { return g }
func grow(v *Vec[int]) int { for i := 0; i < 1000; i++ { v.push(i) }; return 0 }
func eatv(move v Vec[int]) int { return len(v) }
func ro(v *const Vec[int]) int { return len(v) }
func yes() bool { return true }
func call(f func()) { f() }
async func amk(p *const int) G { return G{p: p} }
async func amk2(p *const int) (G, error) { return G{p: p}, nil }
async func tick() int { return 1 }
func drive(move t future.Task[int]) {
	cx := future.NewContext(future.NewWaker(Box(move func() {})))
	fr := (move t).Start()
	for !fr.Done() { _ = fr.Poll(&cx) }
}
func (g *const G) view() []const int { return []const int{} }
func (g *const G) name() string { return fmt.Sprint(*g.p) }
func looks(gs ...G) int { return *gs[0].p }
func lookv(gs []const G) int { return *gs[0].p }
func lookany[T any](x *const T, n int) int { return n }
func ptrof(g G) *const int from g { return g.p }
type Named interface { name() string }
func iname(n *const Named) string { return n.name() }
type N struct{ n int; s string }
func lookp(g *const G) int { return *g.p }
'''

# name: (declaration over v, the variable that holds everything the statement
# made, or None: what is left in a Vec popped from still borrows, Spec12.2.9)
HOLD = {
    "lit":          ("h := G{p: &v[0]}", "h"),
    "ctor":         ("h := mk(&v[0])", "h"),
    "var":          ("var h G = mk(&v[0])", "h"),
    "view_arg":     ("h := mk(&v[:][0])", "h"),
    "copied_ptr":   ("q := &v[0]; var c *const int = q; h := mk(c)", "h"),
    "tuple":        ("h, err := mk2(&v[0]); if err != nil { return }", "h"),
    "field":        ("h := S{n: 1, g: mk(&v[0])}", "h"),
    "field2":       ("h := SS{s: S{g: G{p: &v[0]}}}", "h"),
    "field_set":    ("h := S{n: 1, g: mk(&w[0])}; h.g = mk(&v[0])", "h"),
    "array":        ("h := [2]G{mk(&w[0]), mk(&v[0])}", "h"),
    "array_set":    ("h := [2]G{mk(&w[0]), mk(&w[0])}; h[1] = mk(&v[0])", "h"),
    "vec":          ("h := Vec[G]{mk(&v[0])}", "h"),
    "vec_push":     ("h := Vec[G]{}; h.push(mk(&v[0]))", "h"),
    "vec_append":   ("h := Vec[G]{}; h = append(h, mk(&v[0]))", "h"),
    "vec_insert":   ("h := Vec[G]{}; h.Insert(0, mk(&v[0]))", "h"),
    "vec_field":    ("h := Vec[S]{S{g: mk(&v[0])}}", "h"),
    "map":          ("h := map[int]G{1: mk(&v[0])}", "h"),
    "map_set":      ("h := map[int]G{}; h[1] = mk(&v[0])", "h"),
    "opt":          ("var h ?G = mk(&v[0])", "h"),
    "opt_set":      ("var h ?G; h = mk(&v[0])", "h"),
    "opt_cond":     ("var h ?G; if yes() { h = mk(&v[0]) }", "h"),
    "enum":         ("h := E.A(mk(&v[0]))", "h"),
    "enum_drop":    ("h := EB.A(&v[0])", "h"),
    "box":          ("h := Box(mk(&v[0]))", "h"),
    "box_struct":   ("h := Box(S{g: mk(&v[0])})", "h"),
    "generic":      ("h := W[G]{x: mk(&v[0])}", "h"),
    "generic_drop": ("h := GG[int]{p: 1, q: &v[0]}", "h"),
    "generic_ref":  ("h := GG[*const int]{p: &v[0], q: &w[0]}", "h"),
    "closure":      ("g := mk(&v[0]); h := move func() { add(*g.p) }", None),
    "moved":        ("g := mk(&v[0]); h := move g", "h"),
    "moved_field":  ("s := S{g: mk(&v[0])}; h := move s.g", "h"),
    "moved_field2": ("s := SS{s: S{g: mk(&v[0])}}; h := move s.s.g", "h"),
    "moved_box":    ("b := Box(mk(&v[0])); h := move *b", "h"),
    "moved_vecfld": ("s := W[Vec[G]]{x: Vec[G]{mk(&v[0])}}; h := move s.x", "h"),
    "popped":       ("s := Vec[G]{mk(&v[0])}; h := s.Pop()", None),
    "removed":      ("s := Vec[G]{mk(&v[0])}; h := s.Remove(0)", None),
    "taken":        ("s := map[int]G{1: mk(&v[0])}; h := s.Take(1)", None),
    "swapped":      ("h := mk(&w[0]); g := mk(&v[0]); h, g = g, h", None),
    "swapped_elem": ("h := mk(&w[0]); s := Vec[G]{mk(&v[0])}; h, s[0] = s[0], h", None),
    "enum_taken":   ("e := E.A(mk(&v[0])); var h ?G; switch x := (move e).(type) { case E.A: h = move x; case E.B: }", None),
    "frame_temp":   ("h := &mk(&v[0]); add(*h.p)", None),
    "frame_temp2":  ("h := mk(&v[0]).self(); add(*h.p)", None),
    "frame_view":   ("h := []const G{mk(&v[0])}; add(len(h))", None),
    "deferred":     ("defer look(mk(&v[0]))", None),
    "deferred_mv":  ("h := mk(&v[0]); defer eat(move h)", None),
    "part_moved":   ("a := [1]S{S{g: mk(&v[0])}}; s := W[S]{x: S{g: mk(&v[0])}}; g := move s.x; _ = g.n; h := move a", None),
}

GONE = {
    "assign":      "v = Vec[int]{}",
    "grow":        "grow(&v)",
    "push":        "v.push(1)",
    "clear":       "v.Clear()",
    "move":        "eatv(move v)",
    "take":        "_ = mem.Take(&v)",
    "swap":        "x := Vec[int]{}; v, x = x, v; mem.Drop(move x)",
    "elem":        "v[0] = 2",
    "closure":     "call(func() { v = Vec[int]{} })",
    "branch":      "if yes() { v = Vec[int]{} }",
    "loop":        "for i := 0; i < 2; i++ { v = Vec[int]{} }",
    "return":      "if yes() { v = Vec[int]{}; return }",
    "panic":       "if yes() { v = Vec[int]{}; panic(\"x\") }",
    "forever":     "for { v = Vec[int]{}; if yes() { panic(\"x\") } }",
}


def program(bodies):
    # "@body" is the body of a task.
    tasks = "".join(f"async func task{i}() int {{\n\t{b[1:]}\n\treturn 1\n}}\n" for i, b in enumerate(bodies) if b.startswith("@"))
    bodies = [f"drive(future.New(task{i}()))" if b.startswith("@") else b for i, b in enumerate(bodies)]
    fns = "".join(f"func test{i}() {{\n\tw := Vec[int]{{7}}\n\t_ = w[0]\n\t{b}\n}}\n" for i, b in enumerate(bodies))
    calls = "".join(f"\t_ = runtime.Catch(func() {{ test{i}() }})\n" for i in range(len(bodies)))
    return PRE + tasks + fns + "func main() {\n" + calls + "\tfmt.Println(sum.Load())\n}\n"


def build():
    cases = []
    for hn, (decl, whole) in HOLD.items():
        for gn, gone in GONE.items():
            # Writing through v while only a read-only borrow of it is held is
            # refused for every holder; the drop then reads the new value.
            cases.append((f"{hn}__{gn}", "reject", f"v := Vec[int]{{41}}\n\t{decl}\n\t{gone}"))
        # Legal: the holder's block ends first.
        if not hn.startswith("frame") and not hn.startswith("deferred"):
            cases.append((f"{hn}__ok_block", "accept", f"v := Vec[int]{{41}}\n\t{{\n\t\t{decl}\n\t}}\n\tv = Vec[int]{{}}\n\tgrow(&v)"))
            cases.append((f"{hn}__ok_loop", "accept", f"v := Vec[int]{{41}}\n\tfor i := 0; i < 2; i++ {{\n\t\t{{\n\t\t\t{decl}\n\t\t}}\n\t\tv = Vec[int]{{i}}\n\t}}"))
        # The slot of a temporary whose address is kept is dropped when the
        # function returns, after v: never legal with a borrow of a local that
        # is itself destroyed.
        cases.append((f"{hn}__reads", "reject" if hn.startswith("frame") else "accept", f"v := Vec[int]{{41}}\n\t{decl}\n\tadd(ro(&v) + v[0] + len(v))"))
        if whole:
            cases.append((f"{hn}__ok_drop", "accept", f"v := Vec[int]{{41}}\n\t{decl}\n\tmem.Drop(move {whole})\n\tv = Vec[int]{{}}\n\tgrow(&v)"))
            cases.append((f"{hn}__ok_forget", "accept", f"v := Vec[int]{{41}}\n\t{decl}\n\tmem.Forget(move {whole})\n\tv = Vec[int]{{}}"))
            # Moved on one path only: the other still drops it.
            cases.append((f"{hn}__half_moved", "reject", f"v := Vec[int]{{41}}\n\t{decl}\n\tif !yes() {{ mem.Drop(move {whole}) }}\n\tv = Vec[int]{{}}"))
            cases.append((f"{hn}__ok_early", "accept", f"v := Vec[int]{{41}}\n\t{decl}\n\tif yes() {{ mem.Drop(move {whole}); v = Vec[int]{{}}; return }}"))

    # A temporary in every place an expression can be, then v goes away: refused
    # or, when the temporary has ended, clean.
    M = "mk(&v[0])"
    TEMPS = [
        f"add(*{M}.p)", f"add({M}.val() + {M}.ptr())", f"add(*{M}.self().self().p)", f"x := *{M}.self().p; add(x)",
        f"add(look({M}))", f"add(lookp(&{M}))", f"add(looks({M}, {M}))", f"add(lookv([]const G{{{M}}}))", f"add(lookv(Vec[G]{{{M}}}))",
        f"add(lookv(Vec[G]{{{M}}}[:]))", f"add(len(Vec[G]{{{M}}}[:]))", f"add(*Vec[G]{{{M}}}[0].p)", f"add(Vec[G]{{{M}}}[0].val())",
        f"add(*Box({M}).p)", f"add(Box({M}).val())", f"add(S{{g: {M}}}.g.val())", f"add(*S{{g: {M}}}.g.p)", f"add(lookany(&{M}, 1))",
        f"f := func(g G) int {{ return *g.p }}; add(f({M}))", f"f := func(g *const G) int {{ return *g.p }}; add(f(&{M}))",
        f"f := func(p *const int) int {{ return *p }}; add(f({M}.p))", f"add(*ptrof({M}))", f"x := *ptrof({M}); add(x)",
        f"s := {M}.name(); add(len(s))", f"add(len({M}.name()[1:]))", f"s := \"a\" + {M}.name() + \"b\"; add(len(s))", f"fmt.Sprint({M}.name(), *{M}.p)",
        f"add(len(iname(&{M})))", f"for i, x := range {M}.view() {{ add(i + x) }}", f"for i, c := range {M}.name() {{ add(i + int(c)) }}",
        f"s := Vec[int]{{1, 2}}; add(s[*{M}.p - 41])", f"s := Vec[string]{{\"a\"}}; fmt.Sprint(s[*{M}.p - 41])", f"s := Vec[string]{{\"a\"}}; t := s[{M}.val() - 41]; add(len(t))",
        f"s := Vec[Vec[int]]{{Vec[int]{{1}}}}; add(len(s[*{M}.p - 41]))", f"s := Vec[Vec[int]]{{Vec[int]{{1}}}}; s[{M}.val() - 41].push(1)",
        f"s := map[string]int{{\"41\": 1}}; add(s[{M}.name()])", f"s := map[int]string{{41: \"x\"}}; t := s[*{M}.p]; add(len(t))", f"s := map[int]string{{}}; s[*{M}.p] = {M}.name()",
        f"s := Vec[int]{{1}}; s = append(s, *{M}.p, {M}.val()); add(len(s))", f"s := Vec[string]{{}}; s.push({M}.name()); add(len(s))", f"n := N{{n: *{M}.p, s: {M}.name()}}; add(n.n)",
        f"n := Vec[N]{{N{{n: {M}.val()}}}}; add(n[0].n)", f"n := 1; n += *{M}.p; add(n)", f"n := 1; n, m := *{M}.p, {M}.val(); add(n + m)",
        f"var o ?int; add(o ?? *{M}.p)", f"var o ?*const int; add(*(o ?? {M}.p))", f"b := yes() && *{M}.p > 0; if b {{ add(1) }}", f"b := {M}.val() == 1 || {M}.ptr() > 2; if b {{ add(1) }}",
        f"if {M}.val() > 0 && *{M}.p > 1 {{ v = Vec[int]{{}} }} else if {M}.val() > 2 {{ add(2) }}", f"if x := {M}.val(); x > 0 {{ v = Vec[int]{{}} }}",
        f"for i := 0; i < 2 && len(v) > 0 && *{M}.p > 0; i++ {{ v = Vec[int]{{}} }}", f"for i := {M}.val(); i > 40; i-- {{ v = Vec[int]{{}} }}",
        f"switch {M}.name() {{ case \"41\": v = Vec[int]{{}} }}", f"switch x := {M}.val(); x {{ case 41: v = Vec[int]{{}} }}", f"switch 41 {{ case {M}.val(): v = Vec[int]{{}} }}",
        f"defer add(*{M}.p)", f"defer add({M}.val())", f"defer func(n int) {{ add(n) }}({M}.val())", f"f := func() int {{ return *{M}.p }}; add(f())",
        f"f := func() string {{ return {M}.name() }}; add(len(f()))", f"f := func() (int, string) {{ return *{M}.p, {M}.name() }}; n, _ := f(); add(n)",
        f"{M}.val()", f"{M}", f"_ = {M}", f"_ = {M}.p", f"_, n := {M}, 1; add(n)", f"n := 0; if g, err := mk2(&v[0]); err == nil {{ n = *g.p }}; add(n)",
        f"add(*Vec[G]{{{M}}}[*{M}.p - 41].p)", f"g := Vec[G]{{{M}}}; add(*g[0].p); mem.Drop(move g)", f"for i := 0; i < 2; i++ {{ add(*{M}.p + i) }}",
        f"for i := 0; i < 2; i++ {{ p := &{M}; add(*p.p) }}", f"for i := 0; i < 2; i++ {{ v = Vec[int]{{i}}; p := {M}.self(); add(*p.p) }}",
        f"runtime.Catch(func() {{ add(*{M}.p); panic(\"x\") }})", f"runtime.Catch(func() {{ g := {M}; v2 := Vec[int]{{}}; add(v2[*g.p]) }})",
        f"h := move func() {{ add(1) }}; h(); add({M}.val())", f"b := Box({M}); add(b.val()); mem.Drop(move b)", f"n := unsafe(*{M}.p); add(n)",
    ]
    for i, use in enumerate(TEMPS):
        cases.append((f"temp{i}", "either", f"v := Vec[int]{{41}}\n\t{use}\n\tv = Vec[int]{{}}\n\tgrow(&v)"))
        cases.append((f"temp{i}_end", "either", f"v := Vec[int]{{41}}\n\t{use}"))
        cases.append((f"temp{i}_in", "either", f"{{\n\t\tv := Vec[int]{{41}}\n\t\t{use}\n\t}}\n\tx := Vec[int]{{}}; grow(&x)"))

    # The origin's own block or declaration order ends it first.
    EXTRA_BAD = {
        "scope_order":   "var h ?G; v := Vec[int]{41}; h = mk(&v[0])",
        "scope_inner":   "var h ?G; { v := Vec[int]{41}; h = mk(&v[0]) }",
        "scope_loop":    "h := Vec[G]{}; for i := 0; i < 2; i++ { v := Vec[int]{i}; h.push(mk(&v[0])) }",
        "overwrite":     "v := Vec[int]{41}; h := mk(&v[0]); v = Vec[int]{}; h = mk(&w[0])",
        "overwrite_arg": "v := Vec[int]{41}; h := mk(&v[0]); h = mk(&w[grow(&v)])",
        "overwrite_fld": "v := Vec[int]{41}; h := S{g: mk(&v[0])}; v = Vec[int]{}; h.g = mk(&w[0])",
        "overwrite_opt": "v := Vec[int]{41}; var h ?G = mk(&v[0]); v = Vec[int]{}; h = nil",
        "shrink":        "v := Vec[int]{41}; h := Vec[G]{mk(&v[0])}; v = Vec[int]{}; h.Truncate(0)",
        "shrink_map":    "v := Vec[int]{41}; h := map[int]G{1: mk(&v[0])}; v = Vec[int]{}; delete(h, 1)",
        "late_drop":     "v := Vec[int]{41}; h := mk(&v[0]); v = Vec[int]{}; mem.Drop(move h)",
        "backedge":      "v := Vec[int]{41}; var h ?G; for i := 0; i < 2; i++ { v = Vec[int]{i}; h = mk(&v[0]) }",
        "goto":          "v := Vec[int]{41}; h := mk(&v[0]); i := 0; again: v = Vec[int]{}; i++; if i < 2 { goto again }; _ = h.val()",
        "temp_field":    "v := Vec[int]{41}; add(*mk(&v[0]).p + grow(&v))",
        "temp_arg":      "v := Vec[int]{41}; add(look(mk(&v[0])) + grow(&v))",
        "temp_moved":    "v := Vec[int]{41}; h := mk(&v[0]); add(look(move h) + grow(&v))",
        "temp_recv":     "v := Vec[int]{41}; add(mk(&v[0]).val() + grow(&v))",
        "temp_recvptr":  "v := Vec[int]{41}; add(mk(&v[0]).ptr() + grow(&v))",
        "temp_lit":      "v := Vec[int]{41}; add(look(G{p: &v[0]}) + grow(&v))",
        "temp_struct":   "v := Vec[int]{41}; add(S{n: 1, g: mk(&v[0])}.n + grow(&v))",
        "temp_vec":      "v := Vec[int]{41}; add(len(Vec[G]{mk(&v[0])}) + grow(&v))",
        "temp_closure":  "v := Vec[int]{41}; g := mk(&v[0]); f := func(f func(), n int) {}; f(move func() { add(*g.p) }, grow(&v))",
        "temp_assign":   "v := Vec[int]{41}; mkv := func(g *const G) Vec[int] { return Vec[int]{1} }; v = mkv(&mk(&v[0]))",
        "temp_cond":     "v := Vec[int]{41}; if *mk(&v[0]).p > 0 && grow(&v) == 0 { add(1) }; if *mk(&v[0]).p + grow(&v) > 0 { add(1) }",
        "temp_return":   "v := Vec[int]{41}; f := func() int { return *mk(&v[0]).p + grow(&v) }; add(f())",
        "temp_index":    "v := Vec[int]{0}; s := Vec[string]{\"a\"}; fmt.Println(s[*mk(&v[0]).p]); fmt.Println(s[*mk(&v[0]).p + grow(&v)])",
        "range_tmp":     "v := Vec[int]{41}; for i, g := range (Vec[G]{mk(&v[0])}) { add(i + *g.p); v = Vec[int]{}; break }",
        "switch_tmp":    "v := Vec[int]{41}; switch x := E.A(mk(&v[0])).(type) { case E.A: _ = x.p; v = Vec[int]{}; case E.B: }",
        "discard":       "v := Vec[int]{41}; n := 0; _, n = mk(&v[0]), grow(&v); add(n)",
        "chain":         "v := Vec[int]{41}; var p *const int = &v[0]; h := GG[*const *const int]{p: &p, q: &w[0]}; v = Vec[int]{}",
        "field_other":   "v := Vec[int]{41}; h := S{g: mk(&v[0])}; h.n = 2; v = Vec[int]{}",
        "moved_loop":    "v := Vec[int]{41}; h := mk(&v[0]); for i := 0; i < 2; i++ { v = Vec[int]{i}; if i == 0 { continue }; mem.Drop(move h); break }",
        "part_back":     "v := Vec[int]{41}; s := S{g: mk(&v[0])}; mem.Drop(move s.g); s.g = mk(&v[0]); v = Vec[int]{}",
    }
    EXTRA_OK = {
        "scope_right":   "v := Vec[int]{41}; h := mk(&v[0]); _ = h.val()",
        "overwrite":     "v := Vec[int]{41}; h := mk(&v[0]); h = mk(&w[0]); v = Vec[int]{}",
        "overwrite_opt": "v := Vec[int]{41}; var h ?G = mk(&v[0]); h = nil; v = Vec[int]{}",
        "eaten":         "v := Vec[int]{41}; h := mk(&v[0]); add(eat(move h)); v = Vec[int]{}",
        "eaten_assign":  "v := Vec[int]{41}; v = Vec[int]{eat(mk(&v[0]))}",
        "temp_field":    "v := Vec[int]{41}; add(*mk(&v[0]).p); v = Vec[int]{}",
        "temp_arg":      "v := Vec[int]{41}; add(look(mk(&v[0]))); v = Vec[int]{}",
        "temp_recv":     "v := Vec[int]{41}; add(mk(&v[0]).val() + mk(&v[0]).ptr()); v = Vec[int]{}",
        "temp_addr":     "v := Vec[int]{41}; f := func(g *const G) int { return *g.p }; _ = f; add(lookp(&mk(&v[0]))); v = Vec[int]{}",
        "temp_cond":     "v := Vec[int]{41}; if *mk(&v[0]).p > 0 { v = Vec[int]{} }; for len(v) > 0 && *mk(&v[0]).p > 0 { v = Vec[int]{} }",
        "temp_switch":   "v := Vec[int]{41}; switch *mk(&v[0]).p { case 41: v = Vec[int]{} }",
        "temp_stmt":     "v := Vec[int]{41}; mk(&v[0]).val(); _ = mk(&v[0]); v = Vec[int]{}",
        "range_tmp":     "v := Vec[int]{41}; for i, g := range (Vec[G]{mk(&v[0])}) { add(i + *g.p) }; v = Vec[int]{}",
        "no_drop":       "v := Vec[int]{41}; h := W[*const int]{x: &v[0]}; add(*h.x); v = Vec[int]{}",
        "no_borrow":     "v := Vec[int]{41}; h := GG[int]{p: v[0], q: &w[0]}; v = Vec[int]{}; add(h.p)",
        "part_moved":    "v := Vec[int]{41}; s := S{g: mk(&v[0])}; mem.Drop(move s.g); v = Vec[int]{}; s.g = mk(&w[0])",
        "part_moved2":   "v := Vec[int]{41}; s := SS{s: S{g: mk(&v[0])}, k: \"k\"}; mem.Drop(move s.s.g); v = Vec[int]{}; fmt.Println(s.k)",
        "loop_reset":    "v := Vec[int]{41}; var h ?G; for i := 0; i < 2; i++ { h = nil; v = Vec[int]{i}; h = mk(&v[0]) }; h = nil",
        "moved_loop":    "v := Vec[int]{41}; h := mk(&v[0]); mem.Drop(move h); s := S{g: mk(&v[0])}; mem.Drop(move s.g); for i := 0; i < 2; i++ { if i == 1 { continue }; v = Vec[int]{i} }",
        "plain_int":     "n := 1; h := mk(&n); _ = h.val(); { k := 2; g := mk(&k); _ = g.val() }",
        "param_order":   "v := Vec[int]{41}; h := mk(&v[0]); g := mk(h.p); _ = g.val()",
    }
    # In a task: the drop also runs when it is cancelled at an await.
    def task(b):
        return "@" + b
    for an, decl in {"await": "h := await amk(&v[0])", "await2": "h, err := await amk2(&v[0]); if err != nil { return 0 }",
                     "across": "h := mk(&v[0]); add(await tick())", "field": "h := S{g: await amk(&v[0])}"}.items():
        for gn, gone in {"assign": "v = Vec[int]{}", "grow": "grow(&v)", "later": "add(await tick()); v = Vec[int]{}"}.items():
            cases.append((f"task_{an}__{gn}", "reject", task(f"v := Vec[int]{{41}}; {decl}; {gone}")))
        cases.append((f"task_{an}__ok_end", "accept", task(f"v := Vec[int]{{41}}; {decl}; add(await tick())")))
        cases.append((f"task_{an}__ok_block", "accept", task(f"v := Vec[int]{{41}}; {{ {decl}; add(await tick()) }}; v = Vec[int]{{}}")))
        cases.append((f"task_{an}__ok_drop", "accept", task(f"v := Vec[int]{{41}}; {decl}; mem.Drop(move h); add(await tick()); v = Vec[int]{{}}")))
    cases.append(("task_cancel_old", "reject", task("x := Vec[int]{7}; var h ?G; v := Vec[int]{41}; h = mk(&v[0]); h = await amk(&x[0])")))
    for n, b in EXTRA_BAD.items():
        cases.append(("x_" + n, "reject", b))
    for n, b in EXTRA_OK.items():
        cases.append(("ok_" + n, "accept", b))
    return cases


if __name__ == "__main__":
    main("Suite 7 (drops that see a borrow)", build(), program)
