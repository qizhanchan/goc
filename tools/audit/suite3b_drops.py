#!/usr/bin/env python3
"""
Suite 3B: Expanded Brute-force Runtime Memory Safety / Drop / Leak / Double-Free / UAF Oracle!
Covers:
  - Enum switches (temp, local, pointer, move-only payload, Box[I], Box[Fn], struct payload)
  - Interface type switches (temp Box[I], local Box[I], *const I, *I)
  - All control-flow temporary slots (if/else-if/for-init/for-cond/for-post/switch-tag/switch-case/tagless-switch/return/parallel-assign)
  - All panic-mid-evaluation slots (binary ops, multi-return, parallel assign/define, map/vec/arr index, compound assign, defer, slice, type-assert, coalesce, opt-chain)
  - Optional chaining `?.` on move-only, copyable, Box, Vec, nested structs, temporaries, locals, pointers
  - Type assertions on rvalues, locals, Box[I], *const I, *I
  - Closures & Box[Fn] in every call/capture/panic/defer/unsafe/container context
  - Map read-no-insert + map temp key drop + map overwrite/delete/take
  - Defer + panic + named returns + multiple defers
  - Loops with break/continue/return/goto + temps + extended borrows
"""
import concurrent.futures
import os
import subprocess
import tempfile

GOC = os.environ.get(
    "GOC",
    os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", "bin", "goc")),
)

HARNESS_HEADER = r'''package main

import (
	"cell"
	"fmt"
	"mem"
	"runtime"
	"shared"
)

var nextID = 1
var live = map[int]bool{}
var totalCreated = 0
var totalDropped = 0
var failCount = 0

func resetTracker() {
	unsafe(live) = map[int]bool{}
	unsafe(totalCreated) = 0
	unsafe(totalDropped) = 0
}

func assertAlive(tag string, id int) {
	if id <= 0 || !live[id] {
		fmt.Println("BUG_UAF:", tag, "id=", id)
		unsafe(failCount)++
	}
}

func checkClean(name string) {
	if totalCreated != totalDropped || len(live) != 0 {
		fmt.Println("BUG_LEAK_OR_MISMATCH:", name, "created=", totalCreated, "dropped=", totalDropped, "still_live=", len(live))
		unsafe(failCount)++
	}
}

type D struct {
	id int
}

drop (d *D) {
	if d.id == 0 {
		fmt.Println("BUG_ZERO_DROP: id=0")
		unsafe(failCount)++
		return
	}
	if !live[d.id] {
		fmt.Println("BUG_DOUBLE_DROP: id=", d.id)
		unsafe(failCount)++
		return
	}
	delete(unsafe(live), d.id)
	d.id = -999
	unsafe(totalDropped)++
}

func mk() D {
	id := nextID
	unsafe(nextID)++
	unsafe(live)[id] = true
	unsafe(totalCreated)++
	return D{id: id}
}

func (d *const D) Get() int {
	assertAlive("D.Get", d.id)
	return d.id
}

func (d *D) Mut() int {
	assertAlive("D.Mut", d.id)
	return d.id
}

func (d *const D) Add(x int) int {
	assertAlive("D.Add", d.id)
	return d.id + x
}

func (d D) Val() int {
	assertAlive("D.Val", d.id)
	return d.id
}

func (move d D) Consume() int {
	assertAlive("D.Consume", d.id)
	return d.id
}

func (d *const D) Self() *const D {
	assertAlive("D.Self", d.id)
	return d
}

type I interface {
	Get() int
	Add(int) int
	*Mut() int
}

type Fn func() int
type FnArg func(int) int

type Inner struct {
	d D
	n int
	b Box[D]
}

type Outer struct {
	in  Inner
	oin ?Inner
	d   D
	b   Box[D]
	o   ?D
	v   Vec[D]
	a   [2]D
	bf  Box[Fn]
	bi  Box[I]
}

type E enum {
	default None
	One  D
	Two  Box[D]
	BFn  Box[Fn]
	Ifc  Box[I]
	Pair struct {
		a D
		b Box[D]
	}
}

func mkb() Box[D] { return Box(mk()) }
func mkbi() Box[I] { return Box(mk()) }
func mkInner() Inner { return Inner{d: mk(), n: 7, b: mkb()} }
func mkOuter() Outer {
	return Outer{
		in:  mkInner(),
		oin: mkInner(),
		d:   mk(),
		b:   mkb(),
		o:   mk(),
		v:   Vec[D]{mk(), mk()},
		a:   [2]D{mk(), mk()},
		bf:  mkbfn(),
		bi:  mkbi(),
	}
}
func mkOptOuter(some bool) ?Outer {
	if some {
		return mkOuter()
	}
	return nil
}
func mkbfn() Box[Fn] {
	d := mk()
	return Box(move func() int { return d.Get() })
}
func mkbfnArg() Box[FnArg] {
	d := mk()
	return Box(move func(x int) int { return d.Get() + x })
}
func mkv() Vec[D] { return Vec[D]{mk(), mk()} }
func mka() [2]D { return [2]D{mk(), mk()} }
func mkm() map[int]D { return map[int]D{1: mk(), 2: mk()} }
func mke(k int) E {
	if k == 0 {
		return E.None
	}
	if k == 1 {
		return E.One(mk())
	}
	if k == 2 {
		return E.Two(mkb())
	}
	if k == 3 {
		return E.BFn(mkbfn())
	}
	if k == 4 {
		return E.Ifc(mkbi())
	}
	return E.Pair{a: mk(), b: mkb()}
}

func boom() int { panic("boom") }
func boomD() D { panic("boomD") }
func boomBool() bool { panic("boomBool") }
func boomStr() string { panic("boomStr") }
func eatD(move d D) int { return d.Get() }
func twoRet() (D, D) { return mk(), mk() }
func twoRetPanic() (D, D) { return mk(), boomD() }
func mkKey() string { d := mk(); return fmt.Sprint(d.Get()) }
'''

CASES = [
    # --- Enum switches ---
    ("enum_sw_temp_one", "switch v := mke(1).(type) { case One: _ = v.Get(); default: }"),
    ("enum_sw_temp_two", "switch v := mke(2).(type) { case Two: _ = v.Get(); default: }"),
    ("enum_sw_temp_bfn", "switch v := mke(3).(type) { case BFn: _ = (*v)(); default: }"),
    ("enum_sw_temp_ifc", "switch v := mke(4).(type) { case Ifc: _ = v.Get(); default: }"),
    ("enum_sw_temp_pair", "switch v := mke(5).(type) { case Pair: _ = v.a.Get() + v.b.Get(); default: }"),
    ("enum_sw_temp_default", "switch v := mke(1).(type) { case None: default: _ = v }"),
    ("enum_sw_temp_panic_in_case", "_ = runtime.Catch(func() { switch v := mke(1).(type) { case One: _ = v.Get() + boom(); default: } })"),
    ("enum_sw_var_one", "e := mke(1); switch v := e.(type) { case One: _ = v.Get(); default: }"),
    ("enum_sw_var_pair", "e := mke(5); switch v := e.(type) { case Pair: _ = v.a.Get() + v.b.Get(); default: }"),
    ("enum_sw_var_init_temp", "switch x := mk(); v := mke(1).(type) { case One: _ = x.Get() + v.Get(); default: }"),
    ("enum_sw_ptr_one", "e := mke(1); p := &e; switch v := p.(type) { case One: _ = v.Get(); default: }"),
    ("enum_sw_return_from_case", "f := func() int { switch v := mke(1).(type) { case One: return v.Get(); default: return 0 } }; _ = f()"),
    ("enum_sw_break_from_loop", "for i := 0; i < 2; i++ { switch v := mke(1).(type) { case One: _ = v.Get(); break; default: } }"),

    # --- Interface type switches & type assertions ---
    ("iface_sw_temp_boxi", "switch v := mkbi().(type) { case *const D: _ = v.Get(); default: }"),
    ("iface_sw_var_boxi", "b := mkbi(); switch v := b.(type) { case *const D: _ = v.Get(); default: }"),
    ("iface_sw_temp_panic", "_ = runtime.Catch(func() { switch v := mkbi().(type) { case *const D: _ = v.Get() + boom(); default: } })"),
    ("iface_assert_temp_cptr", "if p := mkbi().(?*const D); p != nil { _ = p.Get() }"),
    ("iface_assert_temp_cptr_let", "p := mkbi().(?*const D); if p != nil { _ = p.Get() }"),
    ("iface_assert_temp_cptr_inline", "_ = mkbi().(?*const D)?.id ?? 0"),
    ("iface_assert_temp_copy_d", "if x := mkbi().(?D); x != nil { _ = x.Get() }"),
    ("iface_assert_var_copy_d", "b := mkbi(); if x := b.(?D); x != nil { _ = x.Get() }"),
    ("iface_assert_var_cptr", "b := mkbi(); if p := b.(?*const D); p != nil { _ = p.Get() }"),
    ("iface_assert_var_mptr", "b := mkbi(); if p := b.(?*D); p != nil { _ = p.Mut() }"),
    ("iface_assert_temp_mptr", "if p := mkbi().(?*D); p != nil { _ = p.Mut() }"),

    # --- Optional chaining `?.` ---
    ("opt_chain_temp_copy_field", "x := mkOptOuter(true)?.in.n; _ = x ?? 0"),
    ("opt_chain_temp_move_d", "x := mkOptOuter(true)?.d; if x != nil { _ = x.Get() }"),
    ("opt_chain_temp_move_b", "x := mkOptOuter(true)?.b; if x != nil { _ = x.Get() }"),
    ("opt_chain_temp_move_in", "x := mkOptOuter(true)?.in; if x != nil { _ = x.d.Get() + x.b.Get() }"),
    ("opt_chain_temp_nested_move", "x := mkOptOuter(true)?.oin?.d; if x != nil { _ = x.Get() }"),
    ("opt_chain_temp_nested_copy", "x := mkOptOuter(true)?.oin?.n; _ = x ?? 0"),
    ("opt_chain_temp_none_move", "x := mkOptOuter(false)?.d; if x != nil { _ = x.Get() }"),
    ("opt_chain_var_copy_field", "o := mkOptOuter(true); x := o?.in.n; _ = x ?? 0"),
    ("opt_chain_var_nested_copy", "o := mkOptOuter(true); x := o?.oin?.n; _ = x ?? 0"),
    ("opt_chain_temp_bfn", "x := mkOptOuter(true)?.bf; if x != nil { _ = (*x)() }"),
    ("opt_chain_temp_bi", "x := mkOptOuter(true)?.bi; if x != nil { _ = x.Get() }"),
    ("opt_chain_temp_vec", "x := mkOptOuter(true)?.v; if x != nil { _ = len(x) }"),

    # --- Control flow temporary drops ---
    ("cf_if_cond_temp", "if mk().Get() > 0 { _ = 1 }"),
    ("cf_if_cond_false_temp", "if mk().Get() < 0 { _ = 1 } else { _ = 2 }"),
    ("cf_elseif_cond_temp", "if mk().Get() < 0 { _ = 1 } else if mk().Get() > 0 { _ = 2 } else { _ = 3 }"),
    ("cf_elseif_chain_panic", "_ = runtime.Catch(func() { if mk().Get() < 0 { _ = 1 } else if mk().Get() + boom() > 0 { _ = 2 } })"),
    ("cf_for_cond_temp", "i := 0; for i < 2 && mk().Get() > 0 { i++ }"),
    ("cf_for_cond_panic", "_ = runtime.Catch(func() { for mk().Get() + boom() > 0 { break } })"),
    ("cf_for_post_temp", "for i := 0; i < 2; i += (func() int { _ = mk().Get(); return 1 }()) { _ = i }"),
    ("cf_for_post_direct_temp", "for i := 0; i < 2; i += (mk().Get() * 0 + 1) { _ = i }"),
    ("cf_for_post_panic", "_ = runtime.Catch(func() { for i := 0; i < 2; i += mk().Get() + boom() { _ = i } })"),
    ("cf_switch_tag_temp", "switch mk().Get() { case 1: default: }"),
    ("cf_switch_tag_panic", "_ = runtime.Catch(func() { switch mk().Get() + boom() { default: } })"),
    ("cf_switch_case_temp", "switch 999 { case mk().Get(): default: }"),
    ("cf_switch_case_multi_temp", "switch 999 { case mk().Get(), mk().Get(): case mk().Get(): default: }"),
    ("cf_switch_case_match_skips_rest", "switch 1 { case mk().Get(): default: }"),
    ("cf_switch_case_panic", "_ = runtime.Catch(func() { switch 999 { case mk().Get() + boom(): default: } })"),
    ("cf_switch_tagless_temp", "switch { case mk().Get() < 0: case mk().Get() > 0: default: }"),
    ("cf_switch_tagless_panic", "_ = runtime.Catch(func() { switch { case mk().Get() < 0: case mk().Get() + boom() > 0: default: } })"),
    ("cf_return_temp_panic", "_ = runtime.Catch(func() { _ = func() (D, D) { return mk(), boomD() }() })"),
    ("cf_return_temp_field", "_ = func() int { return mk().Get() }()"),
    ("cf_return_named_defer_panic", "_ = runtime.Catch(func() { f := func() (r D) { r = mk(); defer func() { _ = r.Get() }(); _ = boom(); return }; _ = f() })"),

    # --- Panic mid-expression / mid-statement ---
    ("panic_parallel_define", "_ = runtime.Catch(func() { a, b := mk(), boomD(); _ = a.Get() + b.Get() })"),
    ("panic_parallel_assign", "_ = runtime.Catch(func() { a, b := mk(), mk(); a, b = mk(), boomD(); _ = a.Get() + b.Get() })"),
    ("panic_vec_idx_oob_rhs_temp", "_ = runtime.Catch(func() { v := mkv(); v[99] = mk() })"),
    ("panic_vec_idx_eval_rhs_temp", "_ = runtime.Catch(func() { v := mkv(); v[boom()] = mk() })"),
    ("panic_vec_idx_lhs_temp_rhs_panic", "_ = runtime.Catch(func() { v := mkv(); v[mk().Get() - 1] = boomD() })"),
    ("panic_arr_idx_oob_rhs_temp", "_ = runtime.Catch(func() { a := mka(); i := 99; a[i] = mk() })"),
    ("panic_arr_idx_eval_rhs_temp", "_ = runtime.Catch(func() { a := mka(); a[boom()] = mk() })"),
    ("panic_map_idx_key_panic_rhs_temp", "_ = runtime.Catch(func() { m := mkm(); m[boom()] = mk() })"),
    ("panic_map_idx_key_temp_rhs_panic", "_ = runtime.Catch(func() { m := map[string]D{}; m[mkKey()] = boomD() })"),
    ("panic_binary_lhs_temp_rhs_panic", "_ = runtime.Catch(func() { _ = mk().Get() + boom() })"),
    ("panic_binary_and_lhs_temp_rhs_panic", "_ = runtime.Catch(func() { _ = (mk().Get() > 0) && boomBool() })"),
    ("panic_binary_or_lhs_temp_rhs_panic", "_ = runtime.Catch(func() { _ = (mk().Get() < 0) || boomBool() })"),
    ("panic_coalesce_lhs_temp_rhs_panic", "_ = runtime.Catch(func() { var o ?D = nil; _ = o ?? boomD() })"),
    ("panic_coalesce_lhs_panic", '_ = runtime.Catch(func() { _ = (func() ?D { _ = mk().Get(); panic("p") }()) ?? mk() })'),
    ("panic_iface_method_arg", "_ = runtime.Catch(func() { _ = mkbi().Add(boom()) })"),
    ("panic_direct_method_arg", "_ = runtime.Catch(func() { _ = mk().Add(boom()) })"),
    ("panic_box_method_arg", "_ = runtime.Catch(func() { _ = mkb().Add(boom()) })"),
    ("panic_closure_box_arg", "_ = runtime.Catch(func() { _ = (*mkbfnArg())(boom()) })"),
    ("panic_closure_lit_arg", "_ = runtime.Catch(func() { d := mk(); _ = (move func(x int) int { return d.Get() + x })(boom()) })"),
    ("panic_closure_var_arg", "_ = runtime.Catch(func() { d := mk(); f := move func(x int) int { return d.Get() + x }; _ = f(boom()) })"),
    ("panic_slice_bounds_on_temp_vec", "_ = runtime.Catch(func() { _ = mkv()[5:10] })"),
    ("panic_slice_bounds_with_temp_idx", "_ = runtime.Catch(func() { v := mkv(); _ = v[mk().Get() + 99 : mk().Get() + 100] })"),
    ("panic_compound_assign_idx", "_ = runtime.Catch(func() { v := Vec[int]{1}; v[99] += mk().Get() })"),
    ("panic_compound_assign_rhs", "_ = runtime.Catch(func() { v := Vec[int]{1}; v[mk().Get() - 1] += boom() })"),
    ("panic_append_temp_vec_and_elem", "_ = runtime.Catch(func() { _ = append(mkv(), mk(), boomD()) })"),
    ("panic_delete_temp_map_key", "_ = runtime.Catch(func() { m := map[string]D{}; delete(m, mkKey() + boomStr()) })"),
    ("panic_enum_ctor_arg", "_ = runtime.Catch(func() { _ = E.Pair{a: mk(), b: Box(boomD())} })"),
    ("panic_nested_box_ctor", "_ = runtime.Catch(func() { _ = Box(Outer{in: mkInner(), oin: nil, d: boomD(), b: mkb(), o: nil, v: mkv(), a: mka(), bf: mkbfn(), bi: mkbi()}) })"),
    ("panic_var_decl_rhs", "_ = runtime.Catch(func() { var x int = mk().Get() + boom(); _ = x })"),
    ("panic_short_decl_rhs", "_ = runtime.Catch(func() { x := mk().Get() + boom(); _ = x })"),
    ("panic_discard_rhs", "_ = runtime.Catch(func() { _ = mk().Get() + boom() })"),
    ("panic_defer_arg_eval", "_ = runtime.Catch(func() { defer func(a D, b int) { _ = a.Get() + b }(mk(), boom()) })"),
    ("panic_in_defer_itself", '_ = runtime.Catch(func() { d := mk(); defer func() { _ = mk().Get(); panic("dpanic") }(); _ = d.Get() })'),
    ("panic_in_defer_while_unwinding", '_ = runtime.Catch(func() { d := mk(); defer func() { _ = mk().Get() }(); defer func() { _ = mk().Get(); panic("d2") }(); _ = d.Get(); _ = boom() })'),

    # --- Unsafe & built-ins with temporaries ---
    ("builtin_unsafe_closureof_temp", "c := unsafe.ClosureOf(mkbfn()); _ = unsafe.Of(&c).Addr()"),
    ("builtin_unsafe_closureof_lit", "d := mk(); c := unsafe.ClosureOf(move func() int { return d.Get() }); _ = unsafe.Of(&c).Addr()"),
    ("builtin_unsafe_of_temp_box", "p := unsafe.Of(&mkb()); _ = p.Addr()"),
    ("builtin_len_temp_vec", "_ = len(mkv())"),
    ("builtin_cap_temp_vec", "_ = cap(mkv())"),
    ("builtin_len_temp_map", "_ = len(mkm())"),
    ("builtin_delete_temp_key", "m := map[string]int{}; delete(m, mkKey())"),
    ("builtin_map_read_temp_key", "m := map[string]int{}; _ = m[mkKey()]"),
    ("builtin_map_write_temp_key", "m := map[string]int{}; m[mkKey()] = 1"),

    # --- Loops, break, continue, goto ---
    ("loop_range_temp_vec_continue", "for _, d := range mkv() { if d.Get() > 0 { continue } }"),
    ("loop_range_temp_vec_return", "f := func() int { for _, d := range mkv() { return d.Get() }; return 0 }; _ = f()"),
    ("loop_range_temp_vec_panic", "_ = runtime.Catch(func() { for _, d := range mkv() { _ = d.Get() + boom() } })"),
    ("loop_range_temp_map_return", "f := func() int { for _, d := range mkm() { return d.Get() }; return 0 }; _ = f()"),
    ("loop_range_temp_map_panic", "_ = runtime.Catch(func() { for _, d := range mkm() { _ = d.Get() + boom() } })"),
    ("loop_labeled_break_drops_inner", "OUT: for i := 0; i < 2; i++ { a := mk(); for j := 0; j < 2; j++ { b := mk(); _ = a.Get() + b.Get(); break OUT } }"),
    ("loop_labeled_continue_drops_inner", "OUT: for i := 0; i < 2; i++ { a := mk(); for j := 0; j < 2; j++ { b := mk(); _ = a.Get() + b.Get(); continue OUT } }"),
    ("loop_goto_out_drops_locals", "a := mk(); { b := mk(); _ = a.Get() + b.Get(); goto DONE }; DONE:"),
    ("loop_goto_back_drops_locals", "i := 0; AGAIN: a := mk(); _ = a.Get(); i++; if i < 3 { goto AGAIN }"),
    ("loop_if_init_break", "for i := 0; i < 2; i++ { if d := mk(); d.Get() > 0 { break } }"),
    ("loop_switch_init_break", "for i := 0; i < 2; i++ { switch d := mk(); d.Get() { default: break } }"),
]

def run_one(case):
    name, body = case
    code = f'''{HARNESS_HEADER}
func run_{name}() {{
\t{body}
}}

func main() {{
\tresetTracker()
\trun_{name}()
\tcheckClean("{name}")
\tif failCount > 0 {{
\t\tfmt.Println("FAIL:", "{name}")
\t}} else {{
\t\tfmt.Println("PASS:", "{name}")
\t}}
}}
'''
    with tempfile.TemporaryDirectory(prefix="goc_s3b_") as d:
        fp = os.path.join(d, "main.goc")
        with open(fp, "w") as f:
            f.write(code)
        binp = os.path.join(d, "prog")
        p = subprocess.run([GOC, "build", "-O", "0", "-o", binp, d], capture_output=True, text=True, timeout=30)
        if p.returncode != 0:
            return (name, "BUILD_ERR", p.returncode, (p.stdout + p.stderr).strip())
        try:
            r = subprocess.run([binp], capture_output=True, text=True, timeout=3)
        except subprocess.TimeoutExpired:
            return (name, "TIMEOUT", -1, "binary hung > 3s")
        out = (r.stdout + r.stderr).strip()
        if r.returncode != 0:
            return (name, "RUN_CRASH", r.returncode, out)
        if "BUG_" in out or "FAIL:" in out or f"PASS: {name}" not in out:
            return (name, "ORACLE_FAIL", r.returncode, out)
        return (name, "PASS", 0, "")

def main():
    _, st, rc, out = run_one(("__sanity__", "_ = mk().Get()"))
    assert st == "PASS", f"Sanity check failed! {st} rc={rc}\n{out}"
    print(f"Sanity PASS! Running {len(CASES)} Suite 3B cases...")
    issues = []
    passed = 0
    with concurrent.futures.ProcessPoolExecutor(max_workers=8) as ex:
        for res in ex.map(run_one, CASES):
            name, status, rc, out = res
            if status == "PASS":
                passed += 1
            else:
                issues.append(res)
    print(f"Passed: {passed}/{len(CASES)}, Issues: {len(issues)}")
    for status_grp in ["ORACLE_FAIL", "RUN_CRASH", "TIMEOUT", "BUILD_ERR"]:
        grp = [x for x in issues if x[1] == status_grp]
        print(f"\n=== {status_grp} ({len(grp)}) ===")
        for name, status, rc, out in grp:
            first = out.replace("\n", " | ")[:260]
            print(f"  [{status} rc={rc}] {name}: {first}")

if __name__ == "__main__":
    main()
