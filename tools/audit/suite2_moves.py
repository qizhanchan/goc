#!/usr/bin/env python3
"""
Suite 2: Brute-force Silent Move / Double Move / Borrow Soundness Matrix.
Tests combinations of move-only sources with consumers, aliasing, invalidation,
and escaping borrows.
"""
import concurrent.futures
import os
import subprocess
import tempfile

GOC = os.environ.get(
    "GOC",
    os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", "bin", "goc")),
)

PREAMBLE = r'''package main

import (
	"cell"
	"mem"
	"shared"
)

type M struct {
	n int
	v Vec[int]
}

drop (m *M) { m.n = -1 }

type I interface {
	Get() int
}

func (m *const M) Get() int { return m.n }
func (move m M) Consume() int { return m.n }

type Wrap struct {
	m M
	o ?M
	b Box[M]
	v Vec[M]
	a [2]M
	mp map[int]M
	r shared.Ptr[M]
}

type E enum {
	A M
	B int
}

var gm = M{n: 1}
var gw = Wrap{m: M{n: 1}, b: Box(M{n: 1}), a: [2]M{M{n: 1}, M{n: 2}}, r: shared.NewPtr(M{n: 1})}

func eat(move m M) {}
func eat2(move a M, move b M) {}
func eatOpt(move o ?M) {}
func eatVar(xs ...M) {}
func pt(m *M) *M { return m }
func cpt(m *const M) *const M { return m }
func vw(v *Vec[M]) []M { return v[:] }
func cvw(v *const Vec[M]) []const M { return v[:] }
func mkM() M { return M{n: 1} }
func mkOptM() ?M { return M{n: 1} }
func mkWrap() Wrap { return Wrap{m: M{n: 1}, b: Box(M{n: 1}), a: [2]M{M{n: 1}, M{n: 2}}, r: shared.NewPtr(M{n: 1})} }
func retPtr(p *M) *M { return p }
func takeBox(move b Box[M]) {}
func takeBoxI(move b Box[I]) {}
func mkPtrOpt(p *?M) *?M { return p }

func main() {}
'''

# Sources of move-only M that CANNOT be silently moved out!
BAD_MOVE_SOURCES = [
    ("mut_ptr_deref", "p *M", "*p"),
    ("const_ptr_deref", "cp *const M", "*cp"),
    ("mut_slice_idx", "sl []M", "sl[0]"),
    ("const_slice_idx", "csl []const M", "csl[0]"),
    ("vec_idx_local", "w *Wrap", "w.v[0]"),
    ("map_idx_local", "w *Wrap", "w.mp[1]"),
    ("rc_deref", "r shared.Ptr[M]", "*r"),
    ("rc_field", "w *Wrap", "*w.r"),
    ("refguard_deref", "cv *const cell.Var[M]", "*cv.Borrow()"),
    ("refmutguard_deref", "cv *const cell.Var[M]", "*cv.BorrowMut()"),
    ("sharedguard_deref", "sv *const shared.Var[M]", "*sv.Borrow()"),
    ("sharedmutguard_deref", "sv *const shared.Var[M]", "*sv.BorrowMut()"),
    ("call_ptr_deref", "p *M", "*pt(p)"),
    ("call_cptr_deref", "cp *const M", "*cpt(cp)"),
    ("call_slice_idx", "v *Vec[M]", "vw(v)[0]"),
    ("call_cslice_idx", "v *const Vec[M]", "cvw(v)[0]"),
    ("global_var", "", "gm"),
    ("global_field", "", "gw.m"),
    ("const_param", "m M", "m"),
    ("const_struct_field", "cw *const Wrap", "cw.m"),
    ("const_struct_box", "cw *const Wrap", "*cw.b"),
    ("const_struct_arr", "cw *const Wrap", "cw.a[0]"),
    ("mut_struct_ptr_field", "w *Wrap", "w.m"),
    ("mut_struct_box_field", "w *Wrap", "*w.b"),
    ("mut_struct_arr_field", "w *Wrap", "w.a[0]"),
    ("range_vec_elem", "w *Wrap", "__RANGE_VEC__"),
    ("range_map_elem", "w *Wrap", "__RANGE_MAP__"),
    ("range_arr_elem", "w *Wrap", "__RANGE_ARR__"),
    ("narrowed_ptr_opt", "p *?M", "__NARROW_PTR_OPT__"),
    ("narrowed_cptr_opt", "cp *const ?M", "__NARROW_CPTR_OPT__"),
    ("narrowed_global_opt", "", "__NARROW_GLOBAL_OPT__"),
    ("narrowed_param_opt", "o ?M", "__NARROW_PARAM_OPT__"),
    ("enum_switch_const", "e *const E", "__ENUM_CONST__"),
    ("enum_switch_mut", "e *E", "__ENUM_MUT__"),
    ("opt_coalesce_ptr", "p *?M", "(*p ?? mkM())"),
    ("opt_coalesce_guard", "cv *const cell.Var[?M]", "(*cv.Borrow() ?? mkM())"),
    ("opt_coalesce_field", "w *Wrap", "(w.o ?? mkM())"),
    ("opt_coalesce_global", "", "(gw.o ?? mkM())"),
    ("opt_chain_field", "p *?Wrap", "__OPT_CHAIN_WRAP__"),
]

# Consumers that take ownership of M!
CONSUMERS = [
    ("let_bind", "x := {S}; _ = x.n"),
    ("assign_var", "var x M; x = {S}; _ = x.n"),
    ("return_val", "return {S}"),
    ("call_move_arg", "eat({S})"),
    ("call_explicit_move", "eat(move {S})"),
    ("box_ctor", "b := Box({S}); _ = b.n"),
    ("box_explicit_move", "b := Box(move {S}); _ = b.n"),
    ("box_iface", "var b Box[I] = Box({S}); _ = b.Get()"),
    ("struct_lit", "x := Wrap{{m: {S}, b: Box(mkM()), a: [2]M{{mkM(), mkM()}}, r: shared.NewPtr(mkM())}}; _ = x.m.n"),
    ("array_lit", "x := [1]M{{{S}}}; _ = x[0].n"),
    ("vec_lit", "x := Vec[M]{{{S}}}; _ = len(x)"),
    ("map_lit", "x := map[int]M{{1: {S}}}; _ = len(x)"),
    ("enum_lit", "x := E.A({S}); _ = x"),
    ("append_arg", "v := Vec[M]{{}}; v = append(v, {S}); _ = len(v)"),
    ("opt_wrap", "var o ?M = {S}; _ = o != nil"),
    ("coalesce_rhs", "var o ?M = nil; x := o ?? {S}; _ = x.n"),
    ("move_method", "_ = ({S}).Consume()"),
    ("defer_eat", "defer eat({S})"),
    ("defer_consume", "defer ({S}).Consume()"),
    ("move_closure", "f := move func() int {{ return ({S}).n }}; _ = f()"),
    ("closure_return", "f := func() M {{ return {S} }}; _ = f()"),
    ("variadic_move", "eatVar({S})"),
    ("unsafe_wrap", "eat(unsafe({S}))"),
    ("paren_wrap", "eat(({S}))"),
]

# Extra tricky borrow / move / double-move / alias scenarios
EXTRA_BORROW = [
    # Double move of same local in one expression/stmt
    ("double_move_call", "", "m := mkM(); eat2(m, m)"),
    ("double_move_explicit", "", "m := mkM(); eat2(move m, move m)"),
    ("double_move_vec", "", "m := mkM(); v := Vec[M]{m, m}; _ = len(v)"),
    ("double_move_arr", "", "m := mkM(); a := [2]M{m, m}; _ = len(a)"),
    ("double_move_map", "", "m := mkM(); mp := map[int]M{1: m, 2: m}; _ = len(mp)"),
    ("double_move_parallel", "", "m := mkM(); var a, b M; a, b = m, m; _ = a.n + b.n"),
    ("double_move_variadic", "", "m := mkM(); eatVar(m, m)"),
    ("double_move_closure_cap", "", "m := mkM(); f1 := move func() int { return m.n }; f2 := move func() int { return m.n }; _ = f1() + f2()"),
    ("move_in_closure_call_twice", "", "m := mkM(); f := func() { eat(m) }; f(); f()"),
    ("move_in_closure_return_twice", "", "m := mkM(); f := func() M { return m }; _ = f(); _ = f()"),
    ("move_in_closure_box_twice", "", "m := mkM(); f := func() Box[M] { return Box(move m) }; _ = f(); _ = f()"),
    ("move_in_loop", "", "m := mkM(); for i := 0; i < 2; i++ { eat(m) }"),
    ("move_in_loop_explicit", "", "m := mkM(); for i := 0; i < 2; i++ { eat(move m) }"),
    ("move_in_loop_cond_branch", "", "m := mkM(); for i := 0; i < 2; i++ { if i == 0 { eat(m) } else { _ = m.n } }"),
    ("move_in_short_circuit_and", "", "m := mkM(); b := true && (func() bool { eat(m); return true }()); _ = b; _ = m.n"),
    ("move_then_defer_read", "", "m := mkM(); defer func() { _ = m.n }(); eat(m)"),
    ("defer_move_then_use", "", "m := mkM(); defer eat(m); eat(m)"),
    ("defer_move_twice", "", "m := mkM(); defer eat(m); defer eat(m)"),
    ("move_field_then_use_whole", "", "w := mkWrap(); eat(w.m); _ = w.m.n"),
    ("move_field_then_move_whole", "", "w := mkWrap(); eat(w.m); _ = w"),
    ("move_box_deref_then_use", "", "b := Box(mkM()); x := *b; _ = x.n; _ = b.n"),
    ("move_opt_narrow_then_use", "", "o := mkOptM(); if o != nil { eat(o); _ = o.n }"),
    ("move_opt_narrow_then_use_after", "", "o := mkOptM(); if o != nil { eat(o) }; if o != nil { _ = o.n }"),
    ("move_opt_coalesce_then_use", "", "o := mkOptM(); x := o ?? mkM(); _ = x.n; if o != nil { _ = o.n }"),
    ("move_in_if_then_use_after", "", "m := mkM(); if true { eat(m) }; _ = m.n"),
    ("move_with_goto_loop", "", "m := mkM(); i := 0; L: eat(m); i++; if i < 2 { goto L }"),
    ("move_behind_unsafe_ptr", "p *M", "eat(unsafe(*p))"),
    ("move_behind_box_in_struct_ptr", "w *Wrap", "x := *w.b; _ = x.n"),
    ("move_out_of_narrowed_opt_in_struct", "w *Wrap", "if w.o != nil { eat(w.o) }"),
    ("move_out_of_narrowed_opt_in_local_struct_then_use", "", "w := mkWrap(); w.o = mkM(); if w.o != nil { eat(w.o) }; if w.o != nil { _ = w.o.n }"),
    # Borrow invalidation cases
    ("borrow_vec_elem_then_push", "", "v := Vec[int]{1}; p := &v[0]; v = append(v, 2); _ = *p"),
    ("borrow_vec_slice_then_push", "", "v := Vec[int]{1}; s := v[:]; v = append(v, 2); _ = s[0]"),
    ("borrow_vec_elem_then_clear", "", "v := Vec[int]{1}; p := &v[0]; v = Vec[int]{}; _ = *p"),
    ("borrow_box_then_reassign", "", "b := Box(1); p := &*b; b = Box(2); _ = *p"),
    ("borrow_box_field_then_reassign", "", "b := Box(mkM()); p := &b.n; b = Box(mkM()); _ = *p"),
    ("borrow_opt_then_nil", "", "var o ?M = mkM(); var p *const M; if o != nil { p = &o; o = nil; _ = p.n }"),
    ("borrow_opt_field_then_nil", "", "var o ?M = mkM(); if o != nil { p := &o.n; o = nil; _ = *p }"),
    ("borrow_opt_then_mem_take", "", "var o ?M = mkM(); if o != nil { p := &o.n; _ = mem.Take(&o); _ = *p }"),
    ("borrow_enum_then_reassign", "", "e := E.A(mkM()); switch e { case E.A(v): p := &v.n; e = E.B(1); _ = *p; default: }"),
    ("borrow_local_return_ptr", "", "x := 1; return &x"),
    ("borrow_local_escape_via_closure", "", "x := 1; return func() int { return x }"),
    ("borrow_temp_escape_return", "", "return &mkM().n"),
    ("borrow_mut_alias_two_ptrs", "", "x := 1; p1 := &x; p2 := &x; *p1 = 2; *p2 = 3"),
    ("borrow_mut_and_const_alias", "", "x := 1; var cp *const int = &x; p := &x; *p = 2; _ = *cp"),
    ("borrow_vec_mut_alias_in_call", "", "v := Vec[int]{1, 2}; f := func(a *int, b *int) { *a = 1; *b = 2 }; f(&v[0], &v[0])"),
    ("borrow_struct_self_alias_call", "", "x := 1; f := func(a *int, b *int) { *a = 1; *b = 2 }; f(&x, &x)"),
    ("borrow_closure_capture_alias", "", "x := 1; f := func(p *int) { *p = 2; _ = x }; f(&x)"),
    ("borrow_range_mut_vec_inside", "", "v := Vec[int]{1, 2}; for _, x := range v { v = append(v, x) }"),
    ("borrow_range_mut_map_inside", "", "m := map[int]int{1: 2}; for k := range m { m[k+1] = 3 }"),
    ("borrow_range_delete_map_inside", "", "m := map[int]int{1: 2}; for k := range m { delete(m, k) }"),
    ("borrow_map_elem_ptr_then_insert", "", "m := map[int]M{1: mkM()}; p := &m[1]; m[2] = mkM(); _ = p.n"),
    ("borrow_map_elem_field_then_delete", "", "m := map[int]M{1: mkM()}; p := &m[1].n; delete(m, 1); _ = *p"),
    ("borrow_guard_drop_then_use_ptr", "cv *const cell.Var[M]", "var p *const int; { g := cv.Borrow(); p = &g.n }; _ = *p"),
    ("borrow_guard_mut_and_read_same_cell", "cv *const cell.Var[M]", "g1 := cv.BorrowMut(); g2 := cv.Borrow(); _ = g1.n + g2.n"),
    ("borrow_opt_narrow_invalidated_by_reassign", "", "var o ?M = mkM(); if o != nil { o = nil; _ = o.n }"),
    ("borrow_opt_narrow_invalidated_by_take", "", "var o ?M = mkM(); if o != nil { _ = mem.Take(&o); _ = o.n }"),
    ("borrow_opt_narrow_invalidated_by_closure", "", "var o ?M = mkM(); if o != nil { f := func() { o = nil }; f(); _ = o.n }"),
    ("borrow_opt_narrow_invalidated_by_ptr", "", "var o ?M = mkM(); if o != nil { p := &o; *p = nil; _ = o.n }"),
    ("borrow_opt_narrow_struct_invalidated_by_parent", "", "w := mkWrap(); w.o = mkM(); if w.o != nil { w = mkWrap(); _ = w.o.n }"),
    ("borrow_opt_narrow_in_loop_set_nil", "", "var o ?M = mkM(); if o != nil { for i := 0; i < 2; i++ { _ = o.n; o = nil } }"),
    ("borrow_rc_deref_then_drop_rc", "", "r := shared.NewPtr(mkM()); p := &r.n; r = shared.NewPtr(mkM()); _ = *p"),
    ("borrow_vec_move_while_borrowed", "", "v := Vec[int]{1}; p := &v[0]; v2 := move v; _ = len(v2); _ = *p"),
    ("borrow_local_move_while_borrowed", "", "m := mkM(); p := &m.n; eat(m); _ = *p"),
    ("borrow_local_move_while_iface_borrowed", "", "m := mkM(); var i *const I = &m; eat(m); _ = i.Get()"),
    ("borrow_local_move_while_closure_borrowed", "", "m := mkM(); f := func() int { return m.n }; eat(m); _ = f()"),
    ("borrow_field_mut_while_parent_borrowed", "", "w := mkWrap(); p := &w; w.m.n = 2; _ = p.m.n"),
    ("borrow_slice_elem_move_parent", "", "v := Vec[M]{mkM()}; s := v[:]; v2 := move v; _ = len(v2); _ = s[0].n"),
    ("borrow_through_box_move_box", "", "b := Box(mkM()); p := &b.n; takeBox(move b); _ = *p"),
    ("borrow_through_box_mut_while_const", "", "b := Box(mkM()); cp := &b.n; b.n = 2; _ = *cp"),
]

def build_cases():
    cases = []
    # Matrix: BAD_MOVE_SOURCES x CONSUMERS
    for src_name, sig, expr in BAD_MOVE_SOURCES:
        for cons_name, cons_tmpl in CONSUMERS:
            ret_sig = " M" if cons_name == "return_val" else ""
            if expr == "__RANGE_VEC__":
                body = f"for _, v := range w.v {{ {cons_tmpl.format(S='v')} }}"
                if cons_name == "return_val":
                    body += "\n\treturn mkM()"
            elif expr == "__RANGE_MAP__":
                body = f"for _, v := range w.mp {{ {cons_tmpl.format(S='v')} }}"
                if cons_name == "return_val":
                    body += "\n\treturn mkM()"
            elif expr == "__RANGE_ARR__":
                body = f"for _, v := range w.a {{ {cons_tmpl.format(S='v')} }}"
                if cons_name == "return_val":
                    body += "\n\treturn mkM()"
            elif expr == "__NARROW_PTR_OPT__":
                body = f"if *p != nil {{ {cons_tmpl.format(S='*p')} }}"
                if cons_name == "return_val":
                    body += "\n\treturn mkM()"
            elif expr == "__NARROW_CPTR_OPT__":
                body = f"if *cp != nil {{ {cons_tmpl.format(S='*cp')} }}"
                if cons_name == "return_val":
                    body += "\n\treturn mkM()"
            elif expr == "__NARROW_GLOBAL_OPT__":
                body = f"if gw.o != nil {{ {cons_tmpl.format(S='gw.o')} }}"
                if cons_name == "return_val":
                    body += "\n\treturn mkM()"
            elif expr == "__NARROW_PARAM_OPT__":
                body = f"if o != nil {{ {cons_tmpl.format(S='o')} }}"
                if cons_name == "return_val":
                    body += "\n\treturn mkM()"
            elif expr == "__ENUM_CONST__":
                body = f"switch *e {{ case E.A(v): {cons_tmpl.format(S='v')}; default: }}"
                if cons_name == "return_val":
                    body += "\n\treturn mkM()"
            elif expr == "__ENUM_MUT__":
                body = f"switch *e {{ case E.A(v): {cons_tmpl.format(S='v')}; default: }}"
                if cons_name == "return_val":
                    body += "\n\treturn mkM()"
            elif expr == "__OPT_CHAIN_WRAP__":
                if cons_name != "opt_wrap":
                    continue
                body = "var o ?M = (*p)?.m; _ = o != nil"
            else:
                body = cons_tmpl.format(S=expr)
            code = f"{PREAMBLE}\nfunc test({sig}){ret_sig} {{\n\t{body}\n}}\n"
            cases.append((f"{src_name}__{cons_name}", code, f"{src_name} -> {cons_name}"))

    for name, sig, body in EXTRA_BORROW:
        ret_sig = ""
        if "return &x" in body or "return &mkM().n" in body:
            ret_sig = " *const int"
        elif "return func()" in body:
            ret_sig = " func() int"
        code = f"{PREAMBLE}\nfunc test({sig}){ret_sig} {{\n\t{body}\n}}\n"
        cases.append((f"EXTRA__{name}", code, name))
    return cases

def run_one(args):
    name, code, desc = args
    with tempfile.TemporaryDirectory(prefix="goc_s2_") as d:
        fp = os.path.join(d, "main.goc")
        with open(fp, "w") as f:
            f.write(code)
        p = subprocess.run([GOC, "-check", d], capture_output=True, text=True, timeout=15)
        return (name, p.returncode, p.stdout + p.stderr, desc)

def main():
    _, rc, out, _ = run_one(("__PREAMBLE__", PREAMBLE, "preamble"))
    assert rc == 0, f"Preamble failed to compile! rc={rc}\n{out}"
    cases = build_cases()
    print(f"Running {len(cases)} Suite 2 (move/borrow soundness) cases...")
    accepted = []
    crashed = []
    with concurrent.futures.ProcessPoolExecutor(max_workers=8) as ex:
        for name, rc, out, desc in ex.map(run_one, cases):
            if rc == 0:
                accepted.append((name, desc, out.strip()))
            elif rc != 1:
                crashed.append((name, rc, desc, out.strip()))

    print(f"\n=== CRASHED ({len(crashed)}) ===")
    for name, rc, desc, out in crashed:
        print(f"  [CRASH rc={rc}] {name} ({desc}): {out[:200]}")

    print(f"\n=== ACCEPTED ({len(accepted)}) ===")
    for name, desc, out in accepted:
        warn = f" [warn: {out.splitlines()[0][:100]}]" if out else ""
        print(f"  [ACCEPTED] {name} ({desc}){warn}")

if __name__ == "__main__":
    main()
