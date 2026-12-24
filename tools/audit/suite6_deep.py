#!/usr/bin/env python3
"""
Suite 6: Targeted deep-dive around every bug class found so far + parser/codegen crash fuzzer.
"""
import concurrent.futures
import os
import subprocess
import tempfile

GOC = os.environ.get(
    "GOC",
    os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", "bin", "goc")),
)

HARNESS = r'''package main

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

type D struct { id int }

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

func (d *const D) Get() int { assertAlive("D.Get", d.id); return d.id }
func (d *D) Mut() int { assertAlive("D.Mut", d.id); return d.id }
func (d *const D) Add(x int) int { assertAlive("D.Add", d.id); return d.id + x }
func (move d D) Consume() int { assertAlive("D.Consume", d.id); return d.id }
func (move d D) ConsumeArg(x int) int { assertAlive("D.ConsumeArg", d.id); return d.id + x }

type I interface {
	Get() int
	Add(int) int
	*Mut() int
}

type E enum {
	default None
	One D
	Two Box[D]
}

type W struct {
	d D
	b Box[D]
	n int
}

func mkb() Box[D] { return Box(mk()) }
func mkbi() Box[I] { return Box(mk()) }
func mkw() W { return W{d: mk(), b: mkb(), n: 42} }
func mkv() Vec[D] { return Vec[D]{mk(), mk()} }
func mkm() map[int]D { return map[int]D{1: mk(), 2: mk()} }
func mke(k int) E { if k == 1 { return E.One(mk()) }; if k == 2 { return E.Two(mkb()) }; return E.None }
func boom() int { panic("boom") }
func boomD() D { panic("boomD") }
func boomIdx() int { panic("boomIdx") }
'''

RUNTIME_CASES = [
    # Switch without bind var on temp enum / temp Box[I]
    ("sw_enum_nobind_temp", "switch mke(1).(type) { case One: _ = 1; default: }"),
    ("sw_iface_nobind_temp", "switch mkbi().(type) { case *const D: _ = 1; default: }"),
    ("sw_enum_tag_panic_init", "_ = runtime.Catch(func() { switch x := mk(); mke(boom()).(type) { default: _ = x.Get() } })"),
    ("sw_iface_init_temp_panic", "_ = runtime.Catch(func() { switch x := mk(); (func() Box[I] { panic(\"p\") }()).(type) { default: _ = x.Get() } })"),
    # Move-receiver method where arg panics!
    ("move_recv_temp_arg_panic", "_ = runtime.Catch(func() { _ = mk().ConsumeArg(boom()) })"),
    ("move_recv_var_arg_panic", "_ = runtime.Catch(func() { d := mk(); _ = (move d).ConsumeArg(boom()) })"),
    # Parallel assign with LHS OOB panic + temp RHS!
    ("parallel_assign_vec_oob_panic", "_ = runtime.Catch(func() { v := mkv(); x := mk(); x, v[99] = mk(), mk(); _ = x.Get() })"),
    ("parallel_assign_vec_oob_first_panic", "_ = runtime.Catch(func() { v := mkv(); x := mk(); v[99], x = mk(), mk(); _ = x.Get() })"),
    # Compound assign where LHS idx panics and RHS has temp
    ("compound_assign_arr_oob_temp", "_ = runtime.Catch(func() { a := [2]int{1, 2}; i := 99; a[i] += mk().Get() })"),
    ("compound_assign_slice_oob_temp", "_ = runtime.Catch(func() { v := Vec[int]{1, 2}; s := v[:]; s[99] += mk().Get() })"),
    # Defer with panic in various positions
    ("defer_direct_method_arg_panic", "_ = runtime.Catch(func() { d := mk(); defer d.Add(boom()) })"),
    ("defer_iface_method_arg_panic", "_ = runtime.Catch(func() { b := mkbi(); defer b.Add(boom()) })"),
    ("defer_box_func_var_arg_panic", "_ = runtime.Catch(func() { d := mk(); f := Box(move func(x int) int { return d.Get() + x }); defer (*f)(boom()) })"),
    ("defer_box_func_temp_arg_panic", "_ = runtime.Catch(func() { d := mk(); defer (*Box(move func(x int) int { return d.Get() + x }))(boom()) })"),
    ("defer_lit_func_arg_panic", "_ = runtime.Catch(func() { d := mk(); defer (move func(x int) int { return d.Get() + x })(boom()) })"),
    # Type assertion on Box[I] in more contexts
    ("assert_boxi_var_cptr_ok", "b := mkbi(); p := b.(?*const D); if p != nil { _ = p.Get() }"),
    ("assert_boxi_temp_wrong_type", "type Other struct { k int }; func (o *const Other) Get() int { return o.k }; func (o *const Other) Add(x int) int { return x }; func (o *Other) Mut() int { return 0 }; _ = mkbi().Get()"),
    ("assert_boxi_temp_nil_check", "_ = mkbi().(?*const D) != nil"),
    ("assert_boxi_var_to_iface", "type I2 interface { Get() int }; b := mkbi(); if p := b.(?*const I2); p != nil { _ = p.Get() }"),
    ("assert_boxi_temp_to_iface", "type I2 interface { Get() int }; if p := mkbi().(?*const I2); p != nil { _ = p.Get() }"),
    # Opt chain on local / temp / pointer / struct
    ("opt_chain_temp_n_int", "var f = func() ?W { return mkw() }; x := f()?.n; _ = x ?? 0"),
    ("opt_chain_temp_n_int_none", "var f = func() ?W { return nil }; x := f()?.n; _ = x ?? 0"),
    ("opt_chain_temp_d_none", "var f = func() ?W { return nil }; x := f()?.d; if x != nil { _ = x.Get() }"),
    ("opt_chain_temp_b_none", "var f = func() ?W { return nil }; x := f()?.b; if x != nil { _ = x.Get() }"),
    ("opt_chain_box_temp_d", "var f = func() ?Box[W] { return Box(mkw()) }; x := f()?.d; if x != nil { _ = x.Get() }"),
    ("opt_chain_box_temp_n", "var f = func() ?Box[W] { return Box(mkw()) }; x := f()?.n; _ = x ?? 0"),
    ("opt_chain_ptr_var_n", "w := mkw(); var o ?*const W = &w; x := o?.n; _ = x ?? 0"),
    # Map index write with temp value and temp key when key panics vs value panics
    ("map_write_key_temp_val_temp_key_panics", "_ = runtime.Catch(func() { m := mkm(); m[mk().Get() + boom()] = mk() })"),
    ("map_write_val_temp_key_panics", "_ = runtime.Catch(func() { m := mkm(); m[boom()] = mk() })"),
    # Struct field assign through pointer/index panic
    ("vec_field_assign_oob_rhs_temp", "_ = runtime.Catch(func() { v := Vec[W]{mkw()}; v[99].d = mk() })"),
    ("vec_field_assign_oob_box_rhs_temp", "_ = runtime.Catch(func() { v := Vec[W]{mkw()}; v[99].b = mkb() })"),
    # Box(x) / move x in various places when another expr panics
    ("box_temp_passed_to_func_arg2_panic", "_ = runtime.Catch(func() { f := func(move b Box[D], x int) int { return b.Get() + x }; _ = f(Box(mk()), boom()) })"),
    ("box_iface_passed_to_func_arg2_panic", "_ = runtime.Catch(func() { f := func(move b Box[I], x int) int { return b.Get() + x }; _ = f(Box(mk()), boom()) })"),
    # Temp in slice expression low/high
    ("slice_temp_vec_low_panic", "_ = runtime.Catch(func() { _ = mkv()[boom():] })"),
    ("slice_temp_vec_high_panic", "_ = runtime.Catch(func() { _ = mkv()[0:boom()] })"),
    # Temp in unsafe.Of / unsafe.ClosureOf
    ("unsafe_of_temp_d", "p := unsafe.Of(&mk()); _ = p.Addr()"),
    ("unsafe_of_temp_boxi", "p := unsafe.Of(&mkbi()); _ = p.Addr()"),
    # Nested short-circuit with temps on both sides
    ("short_circuit_nested_and_or", "_ = (mk().Get() > 0 && mk().Get() < 0) || (mk().Get() > 0 && mk().Get() > 0)"),
    ("short_circuit_and_panic_after_temp", "_ = runtime.Catch(func() { _ = (mk().Get() > 0) && (mk().Get() + boom() > 0) })"),
    # Temp in return statement with defer
    ("return_temp_with_defer_panic", "_ = runtime.Catch(func() { f := func() int { defer func() { _ = mk().Get() }(); return mk().Get() + boom() }; _ = f() })"),
    # For range over map with Box[D] / D and panic in body
    ("range_map_d_panic", "_ = runtime.Catch(func() { for _, d := range mkm() { _ = d.Get() + boom() } })"),
    # Enum switch where temp enum is Box[E]?
    ("enum_box_temp_switch", "b := Box(mke(1)); switch v := (*b).(type) { case One: _ = v.Get(); default: }"),
    # Coalesce with Box[I] / Box[D] / D and panic
    ("coalesce_box_some_rhs_not_eval", "var o ?Box[D] = mkb(); b := move o ?? mkb(); _ = b.Get()"),
    ("coalesce_box_none_rhs_eval", "var o ?Box[D] = nil; b := move o ?? mkb(); _ = b.Get()"),
    ("coalesce_temp_opt_box_some", "f := func() ?Box[D] { return mkb() }; b := f() ?? mkb(); _ = b.Get()"),
    ("coalesce_temp_opt_box_none", "f := func() ?Box[D] { return nil }; b := f() ?? mkb(); _ = b.Get()"),
    # Multiple statement temps in one switch case with OR / AND
    ("switch_case_short_circuit_temp", "switch { case mk().Get() > 0 && mk().Get() < 0: case mk().Get() > 0 || mk().Get() > 0: default: }"),
]

# Also test codegen / LLVM crashes on weird syntax combos
CRASH_CASES = [
    ("crash_addr_str_idx", 'package main\nfunc main() { s := "hi"; p := &s[0]; _ = p }'),
    ("crash_addr_str_lit_idx", 'package main\nfunc main() { p := &"hi"[0]; _ = p }'),
    ("crash_goto_into_if", 'package main\nfunc main() { var o ?int = nil; goto IN; if o != nil { IN: _ = o } }'),
    ("crash_goto_into_for", 'package main\nfunc main() { goto IN; for i := 0; i < 1; i++ { IN: _ = i } }'),
    ("crash_goto_into_switch", 'package main\nfunc main() { goto IN; switch 1 { case 1: IN: _ = 1 } }'),
    ("crash_goto_into_block_decl", 'package main\nfunc main() { goto IN; { x := 1; IN: _ = x } }'),
    ("crash_goto_over_box", 'package main\nfunc main() { goto L; b := Box(1); _ = *b; L: }'),
    ("crash_goto_over_vec", 'package main\nfunc main() { goto L; v := Vec[int]{1}; _ = len(v); L: }'),
    ("crash_variadic_func_lit", 'package main\nfunc main() { f := func(xs ...int) int { return len(xs) }; _ = f(1, 2) }'),
    ("crash_variadic_func_var", 'package main\nfunc g(xs ...int) int { return len(xs) }\nfunc main() { f := g; _ = f(1, 2) }'),
    ("crash_type_assert_non_iface", 'package main\nfunc main() { x := 1; _ = x.(?int) }'),
    ("crash_empty_enum_switch", 'package main\ntype E enum { A; B }\nfunc main() { e := E.A; switch e.(type) {} }'),
    ("crash_nil_deref_opt", 'package main\nfunc main() { var x *int = nil; _ = x }'),
    ("crash_self_ref_const", 'package main\nconst a = a + 1\nfunc main() {}'),
    ("crash_mutual_const", 'package main\nconst a = b + 1\nconst b = a + 1\nfunc main() {}'),
    ("crash_div_zero_const", 'package main\nconst a = 1 / 0\nfunc main() {}'),
    ("crash_mod_zero_const", 'package main\nconst a = 1 % 0\nfunc main() {}'),
    ("crash_neg_shift_const", 'package main\nconst a = 1 << -1\nfunc main() {}'),
    ("crash_huge_array", 'package main\nfunc main() { var a [-1]int; _ = a }'),
    ("crash_zero_array_idx", 'package main\nfunc main() { var a [0]int; _ = a[0] }'),
    ("crash_dup_method", 'package main\ntype T struct{}\nfunc (t T) M() {}\nfunc (t T) M() {}\nfunc main() {}'),
    ("crash_dup_drop", 'package main\ntype T struct{}\ndrop (t *T) {}\ndrop (t *T) {}\nfunc main() {}'),
    ("crash_drop_on_alias", 'package main\ntype T int\ndrop (t *T) {}\nfunc main() {}'),
    ("crash_range_func_lit_temp", 'package main\nfunc main() { for _, x := range Vec[int]{1, 2} { _ = x } }'),
    ("crash_range_comp_lit_generic", 'package main\nfunc main() { for _, x := range Vec[Box[int]]{Box(1)} { _ = *x } }'),
]

def run_rt(case):
    name, body = case
    code = f'''{HARNESS}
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
    with tempfile.TemporaryDirectory(prefix="goc_s6_") as d:
        with open(os.path.join(d, "main.goc"), "w") as f: f.write(code)
        binp = os.path.join(d, "prog")
        p = subprocess.run([GOC, "build", "-O", "0", "-o", binp, d], capture_output=True, text=True, timeout=30)
        if p.returncode != 0:
            if "llvm compile failed" in (p.stdout + p.stderr) or p.returncode not in (0, 1):
                return (name, "LLVM_OR_CRASH", p.returncode, (p.stdout + p.stderr).strip())
            return (name, "BUILD_ERR", p.returncode, (p.stdout + p.stderr).strip())
        try:
            r = subprocess.run([binp], capture_output=True, text=True, timeout=3)
        except subprocess.TimeoutExpired:
            return (name, "TIMEOUT", -1, "hung")
        out = (r.stdout + r.stderr).strip()
        if r.returncode != 0:
            return (name, "RUN_CRASH", r.returncode, out)
        if "BUG_" in out or "FAIL:" in out or f"PASS: {name}" not in out:
            return (name, "ORACLE_FAIL", r.returncode, out)
        return (name, "PASS", 0, "")

def run_crash(case):
    name, code = case
    with tempfile.TemporaryDirectory(prefix="goc_s6c_") as d:
        with open(os.path.join(d, "main.goc"), "w") as f: f.write(code)
        binp = os.path.join(d, "prog")
        p = subprocess.run([GOC, "build", "-O", "0", "-o", binp, d], capture_output=True, text=True, timeout=30)
        out = (p.stdout + p.stderr).strip()
        if p.returncode not in (0, 1):
            return (name, "COMPILER_CRASH", p.returncode, out)
        if "llvm compile failed" in out:
            return (name, "LLVM_FAIL", p.returncode, out)
        if p.returncode == 0:
            return (name, "ACCEPTED", 0, out)
        return (name, "REJECTED", 1, out)

def main():
    print(f"Running {len(RUNTIME_CASES)} Suite 6 runtime cases + {len(CRASH_CASES)} crash cases...")
    with concurrent.futures.ProcessPoolExecutor(max_workers=8) as ex:
        rt_res = list(ex.map(run_rt, RUNTIME_CASES))
        cr_res = list(ex.map(run_crash, CRASH_CASES))
    for grp in ["LLVM_OR_CRASH", "RUN_CRASH", "ORACLE_FAIL", "TIMEOUT", "BUILD_ERR"]:
        items = [x for x in rt_res if x[1] == grp]
        print(f"\n=== RT {grp} ({len(items)}) ===")
        for name, st, rc, out in items:
            print(f"  [{st} rc={rc}] {name}: {out.replace(chr(10), ' | ')[:240]}")
    print(f"\nRT PASS: {sum(1 for x in rt_res if x[1]=='PASS')}/{len(RUNTIME_CASES)}")

    for grp in ["COMPILER_CRASH", "LLVM_FAIL", "ACCEPTED"]:
        items = [x for x in cr_res if x[1] == grp]
        print(f"\n=== CRASH_TEST {grp} ({len(items)}) ===")
        for name, st, rc, out in items:
            print(f"  [{st} rc={rc}] {name}: {out.replace(chr(10), ' | ')[:240]}")

if __name__ == "__main__":
    main()
