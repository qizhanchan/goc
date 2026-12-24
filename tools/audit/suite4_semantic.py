#!/usr/bin/env python3
"""
Suite 4: Semantic / Syntax / Corner-Case Matrix:
  4A: Enum switch & Interface type switch mutability + move soundness
  4B: Map read-vs-write runtime oracle (ensures reads NEVER insert keys!)
  4C: Duplicate names / keys / cases / fields / unused values / const eval
  4D: Optional narrowing invalidation & alias escapes
  4E: Deep readonly & closure capture & defer corner cases
"""
import concurrent.futures
import os
import subprocess
import tempfile

GOC = os.environ.get(
    "GOC",
    os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", "bin", "goc")),
)

# --- 4A & 4C & 4D & 4E: Compile-time -check cases that SHOULD BE REJECTED ---
PREAMBLE_CHECK = r'''package main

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

func (m *const M) Get() int { return m.n }
func (m *M) Mut()           { m.n++ }
func (move m M) Consume() int { return m.n }

type C struct {
	n int
	a [2]int
}

func (c *const C) Get() int { return c.n }
func (c *C) Mut()           { c.n++ }

type I interface {
	Get() int
	*Mut()
}

type E enum {
	default None
	One M
	Copy C
	Pair struct {
		m M
		n int
	}
}

func eatM(move m M) {}
func mkM() M { return M{n: 1} }
func mkE() E { return E.One(mkM()) }
func takeMutM(p *M) { p.n++ }
func takeMutInt(p *int) { *p++ }
func takeMutC(p *C) { p.n++ }

func main() {}
'''

SHOULD_REJECT = [
    # --- 4A: Enum switch payload mutability & silent moves ---
    ("enum_sw_const_mut_field", "ce *const E", "switch v := ce.(type) { case One: v.n = 1; default: }"),
    ("enum_sw_const_mut_method", "ce *const E", "switch v := ce.(type) { case One: v.Mut(); default: }"),
    ("enum_sw_const_addr_mut", "ce *const E", "switch v := ce.(type) { case One: takeMutM(&v); default: }"),
    ("enum_sw_const_move_out", "ce *const E", "switch v := ce.(type) { case One: eatM(v); default: }"),
    ("enum_sw_const_explicit_move", "ce *const E", "switch v := ce.(type) { case One: eatM(move v); default: }"),
    ("enum_sw_const_move_method", "ce *const E", "switch v := ce.(type) { case One: _ = v.Consume(); default: }"),
    ("enum_sw_const_vec_write", "ce *const E", "switch v := ce.(type) { case One: v.v[0] = 1; default: }"),
    ("enum_sw_const_pair_mut", "ce *const E", "switch v := ce.(type) { case Pair: v.n = 1; default: }"),
    ("enum_sw_const_pair_move", "ce *const E", "switch v := ce.(type) { case Pair: eatM(v.m); default: }"),
    ("enum_sw_var_mut_field", "e *E", "switch v := e.(type) { case One: v.n = 1; default: }"),
    ("enum_sw_var_move_out", "e *E", "switch v := e.(type) { case One: eatM(v); default: }"),
    ("enum_sw_var_explicit_move", "e *E", "switch v := e.(type) { case One: eatM(move v); default: }"),
    ("enum_sw_var_move_method", "e *E", "switch v := e.(type) { case One: _ = v.Consume(); default: }"),
    ("enum_sw_local_borrow_inval", "", "e := mkE(); switch v := e.(type) { case One: e = E.None; _ = v.n; default: }"),
    ("enum_sw_local_ptr_inval", "", "e := mkE(); switch v := e.(type) { case One: p := &v.n; e = E.None; _ = *p; default: }"),
    ("enum_sw_local_move_out_then_use", "", "e := mkE(); switch v := e.(type) { case One: eatM(move v); _ = e; default: }"),
    ("enum_sw_dup_case", "e E", "switch e.(type) { case One: case One: default: }"),
    ("enum_sw_dup_default", "e E", "switch e.(type) { default: default: }"),
    # --- Interface type switch ---
    ("iface_sw_const_to_mut", "i *const I", "switch v := i.(type) { case *M: v.n = 1; default: }"),
    ("iface_sw_const_to_mut_c", "i *const I", "switch v := i.(type) { case *C: v.n = 1; default: }"),
    ("iface_sw_dup_case", "i *const I", "switch i.(type) { case *const M: case *const M: default: }"),
    ("iface_sw_move_payload", "i *const I", "switch v := i.(type) { case M: eatM(v); default: }"),
    ("iface_sw_box_inval", "", "var b Box[I] = Box(mkM()); switch v := b.(type) { case *const M: b = Box(mkM()); _ = v.n; default: }"),
    ("iface_sw_box_mut_inval", "", "var b Box[I] = Box(mkM()); switch v := b.(type) { case *M: b = Box(mkM()); v.n = 1; default: }"),
    # --- 4C: Duplicates & Unused values ---
    ("dup_struct_field", "", "type S struct { a int; a int }; _ = S{}"),
    ("dup_struct_field_embedded", "", "type A struct { x int }; type B struct { A; x int }; _ = B{}"),
    ("dup_enum_variant", "", "type E2 enum { A; A }; _ = E2.A"),
    ("dup_iface_method", "", "type I2 interface { F(); F() }; var _ ?*const I2 = nil"),
    ("dup_param_name", "a int, a int", "_ = a"),
    ("dup_result_name", "", "f := func() (a int, a int) { return 1, 2 }; _, _ = f()"),
    ("dup_type_param", "", "type G[T any, T any] struct { x T }; _ = G[int]{}"),
    ("dup_label", "", "L: _ = 1; L: _ = 2; goto L"),
    ("dup_map_key_const", "", "const k = 1; m := map[int]int{1: 1, k: 2}; _ = m"),
    ("dup_map_key_expr", "", "m := map[int]int{1 + 1: 1, 2: 2}; _ = m"),
    ("dup_map_key_str", "", 'm := map[string]int{"a": 1, "a": 2}; _ = m'),
    ("dup_arr_key", "", "a := [3]int{0: 1, 0: 2}; _ = a"),
    ("dup_switch_case_const", "x int", "const k = 2; switch x { case 2: case k: }"),
    ("dup_switch_case_float", "x float64", "switch x { case 1.5: case 1.5: }"),
    ("dup_switch_case_rune", "x rune", "switch x { case 'a': case 'a': }"),
    ("dup_switch_case_multi", "x int", "switch x { case 1, 1: }"),
    ("dup_switch_case_neg", "x int", "switch x { case -1: case -1: }"),
    ("dup_short_decl_same", "", "x, x := 1, 2; _ = x"),
    ("dup_var_same", "", "var x, x int = 1, 2; _ = x"),
    ("dup_const_same", "", "const x = 1; const x = 2; _ = x"),
    ("dup_range_kv_same", "", "for x, x := range [2]int{1, 2} { _ = x }"),
    ("unused_int_lit", "", "1"),
    ("unused_ident", "x int", "x"),
    ("unused_binary", "x int", "x + 1"),
    ("unused_cmp", "x int", "x == 1"),
    ("unused_unary", "x int", "-x"),
    ("unused_addr", "x int", "&x"),
    ("unused_deref", "p *int", "*p"),
    ("unused_index", "a [2]int", "a[0]"),
    ("unused_slice", "a [2]int", "a[:]"),
    ("unused_field", "c C", "c.n"),
    ("unused_comp_lit", "", "C{n: 1}"),
    ("unused_func_lit", "", "func() {}"),
    ("unused_type_assert", "i *const I", "i.(?*const C)"),
    ("unused_coalesce", "o ?int", "o ?? 1"),
    ("unused_opt_chain", "o ?C", "o?.n"),
    ("unused_cap_builtin", "v Vec[int]", "cap(v)"),
    ("unused_new_builtin", "", "new(int)"),
    ("unused_unsafe_of", "x int", "unsafe.Of(&x)"),
    ("unused_unsafe_closureof", "f func()", "unsafe.ClosureOf(f)"),
    ("unused_shared_newptr", "", "shared.NewPtr(1)"),
    ("unused_move_expr", "", "m := mkM(); move m"),
    ("unused_const_conv", "", "int(1)"),
    ("unused_enum_ctor", "", "E.One(mkM())"),
    ("unused_if_stmt_unused_expr", "x int", "if true { x + 1 }"),
    ("unused_for_post_expr", "x int", "for i := 0; i < 1; x + 1 { i++ }"),
    # --- 4D: Optional narrowing & alias & goto ---
    ("opt_narrow_or_wrong", "o ?C", "if o != nil || true { _ = o.n }"),
    ("opt_narrow_eq_nil_then", "o ?C", "if o == nil { _ = o.n }"),
    ("opt_narrow_and_reassign", "", "var o ?C = C{n: 1}; if o != nil && (func() bool { o = nil; return true }()) { _ = o.n }"),
    ("opt_narrow_mut_method_invalidates", "", "type H struct { o ?C }; h := H{o: C{n: 1}}; f := func(p *H) { p.o = nil }; if h.o != nil { f(&h); _ = h.o.n }"),
    ("opt_narrow_defer_use_after_nil", "", "var o ?C = C{n: 1}; if o != nil { defer func() { _ = o.n }(); o = nil }"),
    ("opt_narrow_closure_escape_after_nil", "", "var o ?C = C{n: 1}; var f func() int; if o != nil { f = func() int { return o.n } }; o = nil; _ = f()"),
    ("opt_narrow_mem_swap", "", "var a ?C = C{n: 1}; var b ?C = nil; if a != nil { mem.Swap(&a, &b); _ = a.n }"),
    ("opt_narrow_mem_replace", "", "var a ?C = C{n: 1}; if a != nil { _ = mem.Replace(&a, nil); _ = a.n }"),
    ("opt_narrow_goto_into_if", "", "var o ?C = nil; goto IN; if o != nil { IN: _ = o.n }"),
    ("goto_over_decl", "", "goto L; x := 1; L: _ = x"),
    ("goto_over_move_decl", "", "goto L; m := mkM(); L: _ = m.n"),
    ("goto_into_block", "", "goto L; { x := 1; L: _ = x }"),
    # --- 4E: Deep readonly, closures, defer, generics ---
    ("const_slice_from_mut_via_append", "s []const int", "s = append(s, 1)"),
    ("const_slice_copy_dst", "dst []const int, src []const int", "copy(dst, src)"),
    ("const_vec_clear", "v *const Vec[int]", "clear(*v)"),
    ("const_map_delete", "m *const map[int]int", "delete(*m, 1)"),
    ("const_map_clear", "m *const map[int]int", "clear(*m)"),
    ("const_cell_borrow_mut_via_rc", "r shared.Ptr[cell.Var[int]]", "_ = r.BorrowMut()"), # note: cell.Var IS interior mutability so might be valid!
    ("closure_escape_ref_in_box", "", "x := 1; b := Box(func() int { return x }); _ = b"),
    ("closure_mut_capture_const_param", "c C", "f := func() { c.n = 2 }; f()"),
    ("closure_mut_capture_const_ptr_elem", "cp *const C", "f := func() { cp.n = 2 }; f()"),
    ("closure_capture_move_then_use", "", "m := mkM(); f := move func() int { return m.n }; _ = m.n; _ = f()"),
    ("closure_move_capture_borrowed", "", "m := mkM(); p := &m.n; f := move func() int { return m.n }; _ = *p; _ = f()"),
    ("defer_mut_while_borrowed", "", "x := 1; p := &x; defer func() { x = 2 }(); _ = *p"),
    ("defer_move_while_borrowed", "", "m := mkM(); p := &m.n; defer eatM(move m); _ = *p"),
    ("defer_use_moved_var", "", "m := mkM(); defer func() { _ = m.n }(); eatM(move m)"),
    ("defer_alias_mut_call", "", "x := 1; f := func(a *int, b *int) { *a = 1; *b = 2 }; defer f(&x, &x)"),
    ("alias_vec_elem_and_vec_mut", "", "v := Vec[int]{1}; f := func(a *Vec[int], b *int) { *a = append(*a, 2); *b = 3 }; f(&v, &v[0])"),
    ("alias_box_and_box_deref", "", "b := Box(1); f := func(a *Box[int], c *int) { *a = Box(2); *c = 3 }; f(&b, &*b)"),
    ("alias_opt_and_narrowed", "", "var o ?C = C{n: 1}; f := func(a *?C, b *C) { *a = nil; b.n = 2 }; if o != nil { f(&o, &o) }"),
    ("alias_struct_and_field", "", "c := C{n: 1}; f := func(a *C, b *int) { *a = C{}; *b = 2 }; f(&c, &c.n)"),
    ("alias_slice_overlap_call", "", "v := Vec[int]{1, 2}; f := func(a []int, b []int) { a[0] = 1; b[0] = 2 }; f(v[:], v[:])"),
    ("alias_two_mut_methods_same_recv", "", "c := C{n: 1}; f := func(a int, b int) {}; g := func(p *C) int { p.n++; return p.n }; f(g(&c), g(&c))"),
    ("alias_mut_recv_and_arg_same", "", "type Q struct { n int }; q := Q{n: 1}; f := func(a *Q, b *const Q) { a.n = 2; _ = b.n }; f(&q, &q)"),
    ("mem_swap_same_var", "", "x := 1; mem.Swap(&x, &x)"),
    ("mem_swap_parent_and_field", "", "c := C{n: 1}; p := &c; q := &c.n; _ = p; _ = q"),
    ("vec_idx_write_read_same_stmt_alias", "", "v := Vec[int]{1}; f := func(p *Vec[int]) int { *p = append(*p, 2); return 0 }; v[f(&v)] = 3"),
    ("string_slice_mut", "s string", "var b []byte = []byte(s); _ = b"),
    ("string_convert_mut_ptr", "s string", "p := &s[0]; *p = 'x'"),
]

# --- 4B: Map read-vs-write runtime test ---
MAP_RUNTIME_TEST = r'''package main

import "fmt"

type Inner struct {
	n int
	a [2]int
	v Vec[int]
	s string
	o ?int
	m map[int]int
}

func (in *const Inner) Get() int { return in.n }
func (in Inner) Val() int { return in.n }
func (in *Inner) Mut() { in.n++ }
func takeC(c *const Inner) int { return c.n }
func takeInt(c *const int) int { return *c }

func check(name string, m *const map[int]Inner, want int) {
	if len(*m) != want {
		fmt.Println("BUG_MAP_INSERT:", name, "len=", len(*m), "want=", want)
	}
}

func main() {
	m := map[int]Inner{}
	_ = m[1]; check("m[1]", &m, 0)
	_ = m[1].n; check("m[1].n", &m, 0)
	_ = m[1].a[0]; check("m[1].a[0]", &m, 0)
	_ = len(m[1].v); check("len(m[1].v)", &m, 0)
	_ = len(m[1].s); check("len(m[1].s)", &m, 0)
	_ = m[1].o ?? 5; check("m[1].o??5", &m, 0)
	_ = m[1].m[2]; check("m[1].m[2]", &m, 0)
	_ = m[1].Get(); check("m[1].Get()", &m, 0)
	_ = m[1].Val(); check("m[1].Val()", &m, 0)
	if p := &m[1]; p != nil { _ = p.n }; check("&m[1]", &m, 0)
	for _, x := range m[1].a { _ = x }; check("range m[1].a", &m, 0)
	for _, x := range m[1].v { _ = x }; check("range m[1].v", &m, 0)
	for _, x := range m[1].m { _ = x }; check("range m[1].m", &m, 0)
	_ = m[1].a[:]; check("m[1].a[:]", &m, 0)
	_ = m[1].v[:]; check("m[1].v[:]", &m, 0)
	switch m[1].n { case 0: default: }; check("switch m[1].n", &m, 0)
	if m[1].n == 0 {}; check("if m[1].n", &m, 0)
	func() { defer func(x int) { _ = x }(m[1].n) }(); check("defer arg m[1].n", &m, 0)
	// Nested map
	m2 := map[int]map[int]Inner{}
	_ = m2[1][2].n; if len(m2) != 0 { fmt.Println("BUG_MAP_INSERT: m2[1][2].n len=", len(m2)) }
	_ = m2[1][2].Get(); if len(m2) != 0 { fmt.Println("BUG_MAP_INSERT: m2[1][2].Get() len=", len(m2)) }
	_ = len(m2[1]); if len(m2) != 0 { fmt.Println("BUG_MAP_INSERT: len(m2[1]) len=", len(m2)) }
	fmt.Println("MAP_TEST_DONE")
}
'''

def run_check(item):
    name, sig, body = item
    code = f"{PREAMBLE_CHECK}\nfunc test({sig}) {{\n\t{body}\n}}\n"
    with tempfile.TemporaryDirectory(prefix="goc_s4_") as d:
        with open(os.path.join(d, "main.goc"), "w") as f:
            f.write(code)
        p = subprocess.run([GOC, "-check", d], capture_output=True, text=True, timeout=15)
        return (name, p.returncode, (p.stdout + p.stderr).strip())

def main():
    # Sanity check preamble
    _, rc, out = run_check(("__PREAMBLE__", "", "_ = 1"))
    assert rc == 0, f"Preamble failed! rc={rc}\n{out}"
    print(f"Running {len(SHOULD_REJECT)} Suite 4 check cases...")
    accepted = []
    crashed = []
    with concurrent.futures.ProcessPoolExecutor(max_workers=8) as ex:
        for name, rc, out in ex.map(run_check, SHOULD_REJECT):
            if rc == 0:
                accepted.append((name, out))
            elif rc != 1:
                crashed.append((name, rc, out))

    print(f"\n=== CRASHED ({len(crashed)}) ===")
    for name, rc, out in crashed:
        print(f"  [CRASH rc={rc}] {name}: {out[:200]}")

    print(f"\n=== ACCEPTED ({len(accepted)}) ===")
    for name, out in accepted:
        print(f"  [ACCEPTED] {name}")

    # Run 4B map read-vs-write runtime test
    print("\n=== 4B: MAP READ-VS-WRITE RUNTIME TEST ===")
    with tempfile.TemporaryDirectory(prefix="goc_s4_map_") as d:
        with open(os.path.join(d, "main.goc"), "w") as f:
            f.write(MAP_RUNTIME_TEST)
        binp = os.path.join(d, "prog")
        p = subprocess.run([GOC, "build", "-O", "0", "-o", binp, d], capture_output=True, text=True, timeout=30)
        if p.returncode != 0:
            print("MAP BUILD FAILED:", p.stdout, p.stderr)
        else:
            r = subprocess.run([binp], capture_output=True, text=True, timeout=15)
            print("MAP RUN rc=", r.returncode)
            print(r.stdout, r.stderr)

if __name__ == "__main__":
    main()
