#!/usr/bin/env python3
"""
Suite 3: Brute-force Runtime Memory Safety / Drop / Leak / Double-Free / UAF Oracle!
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
	*Mut() int
}

type Fn func() int

type W struct {
	d  D
	b  Box[D]
	o  ?D
	v  Vec[D]
	a  [2]D
	m  map[int]D
	bf Box[Fn]
	bi Box[I]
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
func mksp() shared.Ptr[D] { return shared.NewPtr(mk()) }
func mko(some bool) ?D {
	if some {
		return mk()
	}
	return nil
}
func mkob(some bool) ?Box[D] {
	if some {
		return mkb()
	}
	return nil
}
func mkobi(some bool) ?Box[I] {
	if some {
		return mkbi()
	}
	return nil
}
func mkbfn() Box[Fn] {
	d := mk()
	return Box(move func() int { return d.Get() })
}
func mkobfn(some bool) ?Box[Fn] {
	if some {
		return mkbfn()
	}
	return nil
}
func mkv() Vec[D] { return Vec[D]{mk(), mk()} }
func mka() [2]D { return [2]D{mk(), mk()} }
func mkm() map[int]D { return map[int]D{1: mk(), 2: mk()} }
func mkw() W {
	return W{
		d:  mk(),
		b:  mkb(),
		o:  mk(),
		v:  mkv(),
		a:  mka(),
		m:  mkm(),
		bf: mkbfn(),
		bi: mkbi(),
	}
}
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

func useD(d D) int { return d.Get() }
func useB(b Box[D]) int { return b.Get() }
func useBI(b Box[I]) int { return b.Get() }
func useFn(f Fn) int { return f() }
func useBFn(b Box[Fn]) int { return (*b)() }
func usePtr(p *const D) int { return p.Get() }
func eatD(move d D) int { return d.Get() }
func eatB(move b Box[D]) int { return b.Get() }
func eatBI(move b Box[I]) int { return b.Get() }
func eatBFn(move f Box[Fn]) int { return (*f)() }
func twoD(a D, b D) int { return a.Get() + b.Get() }
func twoInt(a int, b int) int { return a + b }
func boom() int { panic("boom") }
func boomD() D { panic("boomD") }
func boomB() Box[D] { panic("boomB") }
func boomBFn() Box[Fn] { panic("boomBFn") }
func idG[T any](move x T) T { return move x }
'''

CASES = [
    # 1. Closures capturing D in every possible call / copy / deref / container / defer / panic context
    ("closure_local_move_call", "d := mk(); f := move func() int { return d.Get() }; _ = f(); _ = f()"),
    ("closure_local_copy_call", "d := mk(); f := move func() int { return d.Get() }; g := f; _ = f() + g()"),
    ("closure_local_overwrite", "d1 := mk(); f := move func() int { return d1.Get() }; d2 := mk(); f = move func() int { return d2.Get() }; _ = f()"),
    ("closure_local_self_assign", "d := mk(); f := move func() int { return d.Get() }; f = f; _ = f()"),
    ("closure_local_ptr_deref_call", "d := mk(); f := move func() int { return d.Get() }; p := &f; _ = (*p)()"),
    ("closure_local_cptr_deref_call", "d := mk(); f := move func() int { return d.Get() }; var p *const func() int = &f; _ = (*p)()"),
    ("closure_local_ptr_deref_copy", "d := mk(); f := move func() int { return d.Get() }; p := &f; g := *p; _ = g() + f()"),
    ("closure_local_inline_iife", "d := mk(); _ = (move func() int { return d.Get() })()"),
    ("closure_local_passed_callback", "d := mk(); _ = useFn(move func() int { return d.Get() })"),
    ("closure_local_deferred_iife", "d := mk(); defer (move func() int { return d.Get() })()"),
    ("closure_local_deferred_var", "d := mk(); f := move func() int { return d.Get() }; defer f()"),
    ("closure_local_deferred_ptr_deref", "d := mk(); f := move func() int { return d.Get() }; p := &f; defer (*p)()"),
    ("closure_box_temp_deref_call", "_ = (*mkbfn())()"),
    ("closure_box_var_deref_call", "f := mkbfn(); _ = (*f)(); _ = (*f)()"),
    ("closure_box_var_deref_copy", "f := mkbfn(); g := *f; _ = g() + (*f)()"),
    ("closure_box_var_overwrite", "f := mkbfn(); f = mkbfn(); _ = (*f)()"),
    ("closure_box_var_self_assign", "f := mkbfn(); f = f; _ = (*f)()"),
    ("closure_box_ptr_deref_call", "f := mkbfn(); p := &f; _ = (*p)()"),
    ("closure_box_cptr_deref_call", "f := mkbfn(); var p *const Box[Fn] = &f; _ = (*p)()"),
    ("closure_box_opt_call", "o := mkobfn(true); if o != nil { _ = (*o)() }"),
    ("closure_box_opt_coalesce_some", "_ = (*(mkobfn(true) ?? mkbfn()))()"),
    ("closure_box_opt_coalesce_none", "_ = (*(mkobfn(false) ?? mkbfn()))()"),
    ("closure_box_vec_call", "v := Vec[Box[Fn]]{mkbfn(), mkbfn()}; _ = (*v[0])() + (*v[1])()"),
    ("closure_box_vec_overwrite", "v := Vec[Box[Fn]]{mkbfn()}; v[0] = mkbfn(); _ = (*v[0])()"),
    ("closure_box_map_call", "m := map[int]Box[Fn]{1: mkbfn()}; _ = (*m[1])()"),
    ("closure_box_map_overwrite", "m := map[int]Box[Fn]{1: mkbfn()}; m[1] = mkbfn(); _ = (*m[1])()"),
    ("closure_box_map_delete", "m := map[int]Box[Fn]{1: mkbfn()}; delete(m, 1)"),
    ("closure_box_struct_field_call", "w := mkw(); _ = (*w.bf)()"),
    ("closure_box_temp_struct_field_call", "_ = (*mkw().bf)()"),
    ("closure_box_enum_call", "e := mke(3); switch e { case E.BFn(f): _ = (*f)(); default: }"),
    ("closure_box_temp_enum_switch", "switch mke(3) { case E.BFn(f): _ = (*f)(); default: }"),
    ("closure_box_defer_temp", "defer (*mkbfn())()"),
    ("closure_box_defer_var", "f := mkbfn(); defer (*f)()"),
    ("closure_box_defer_arg_temp", "defer useBFn(mkbfn())"),
    ("closure_box_defer_eat_temp", "defer eatBFn(mkbfn())"),
    ("closure_box_defer_deref_arg", "f := mkbfn(); defer useFn(*f)"),
    ("closure_box_panic_in_arg", "_ = runtime.Catch(func() { _ = twoInt((*mkbfn())(), boom()) })"),
    ("closure_box_panic_in_call_arg", "_ = runtime.Catch(func() { d := mk(); g := move func(x int) int { return d.Get() + x }; _ = g(boom()) })"),
    ("closure_box_panic_temp_call_arg", "_ = runtime.Catch(func() { d := mk(); _ = (move func(x int) int { return d.Get() + x })(boom()) })"),
    ("closure_capture_box", "b := mkb(); f := move func() int { return b.Get() }; _ = f(); _ = f()"),
    ("closure_capture_box_fn", "f1 := mkbfn(); f2 := move func() int { return (*f1)() }; _ = f2(); _ = f2()"),
    ("closure_capture_box_iface", "bi := mkbi(); f := move func() int { return bi.Get() }; _ = f(); _ = f()"),
    ("closure_capture_rc", "r := mksp(); f := move func() int { return r.Get() }; _ = f(); _ = f()"),
    ("closure_in_cell_var", "cv := cell.NewVar(mkbfn()); g := cv.Borrow(); _ = (*(*g))()"),
    ("closure_in_shared_var", "sv := shared.NewVar(mkbfn()); g := sv.Borrow(); _ = (*(*g))()"),
    ("closure_in_shared_ptr", "sp := shared.NewPtr(mkbfn()); _ = (*(*sp))()"),
    ("closure_short_circuit_and_false", "_ = false && ((*mkbfn())() > 0)"),
    ("closure_short_circuit_or_true", "_ = true || ((*mkbfn())() > 0)"),
    ("closure_box_generic_id", "_ = (*idG(mkbfn()))()"),
    ("closure_box_swap_vars", "a := mkbfn(); b := mkbfn(); a, b = b, a; _ = (*a)() + (*b)()"),
    ("closure_box_range_vec", "v := Vec[Box[Fn]]{mkbfn(), mkbfn()}; for _, f := range v { _ = (*f)() }"),
    ("closure_box_range_map", "m := map[int]Box[Fn]{1: mkbfn(), 2: mkbfn()}; for _, f := range m { _ = (*f)() }"),
    ("closure_box_slice_call", "v := Vec[Box[Fn]]{mkbfn(), mkbfn()}; s := v[:]; _ = (*s[0])() + (*s[1])()"),
    ("closure_box_deref_copy_temp", "f := *mkbfn(); _ = f(); _ = f()"),
    ("closure_box_deref_pass_arg_temp", "_ = useFn(*mkbfn())"),
    ("closure_box_deref_unsafe_closureof_temp", "c := unsafe.ClosureOf(mkbfn()); _ = unsafe.Of(&c).Addr()"),
    ("closure_box_deref_unsafe_closureof_deref", "f := mkbfn(); c := unsafe.ClosureOf(*f); _ = unsafe.Of(&c).Addr()"),
    ("closure_nested_box_func", "bb := Box(mkbfn()); _ = (*(*bb))()"),
    ("closure_opt_chain_temp", "o := mkobfn(true); if o != nil { _ = useFn(*o) }"),

    # 2. Box[I] (interface boxes) in every context
    ("boxi_temp_get", "_ = mkbi().Get()"),
    ("boxi_temp_mut", "_ = mkbi().Mut()"),
    ("boxi_temp_discard", "_ = mkbi()"),
    ("boxi_temp_opt_chain_some", "_ = mkobi(true)?.Get() ?? 0"),
    ("boxi_temp_opt_chain_none", "_ = mkobi(false)?.Get() ?? 0"),
    ("boxi_temp_coalesce_some", "_ = (mkobi(true) ?? mkbi()).Get()"),
    ("boxi_temp_coalesce_none", "_ = (mkobi(false) ?? mkbi()).Get()"),
    ("boxi_temp_struct_field", "_ = mkw().bi.Get()"),
    ("boxi_temp_enum", "switch mke(4) { case E.Ifc(b): _ = b.Get(); default: }"),
    ("boxi_var_overwrite", "b := mkbi(); b = mkbi(); _ = b.Get()"),
    ("boxi_vec_overwrite", "v := Vec[Box[I]]{mkbi()}; v[0] = mkbi(); _ = v[0].Get()"),
    ("boxi_map_overwrite", "m := map[int]Box[I]{1: mkbi()}; m[1] = mkbi(); _ = m[1].Get()"),
    ("boxi_defer_method", "defer mkbi().Get()"),
    ("boxi_defer_var_method", "b := mkbi(); defer b.Get()"),
    ("boxi_defer_eat", "defer eatBI(mkbi())"),
    ("boxi_panic_arg", "_ = runtime.Catch(func() { _ = twoInt(mkbi().Get(), boom()) })"),
    ("boxi_panic_iface_arg", "_ = runtime.Catch(func() { type I2 interface { Add(int) int }; _ = mkbi().Get() + boom() })"),
    ("boxi_type_assert_temp", "b := mkbi(); if p := b.(?*const D); p != nil { _ = p.Get() }"),
    ("boxi_type_assert_on_rvalue", "if p := mkbi().(?*const D); p != nil { _ = p.Get() }"),
    ("boxi_short_circuit", "_ = false && (mkbi().Get() > 0)"),
    ("boxi_generic_id", "_ = idG(mkbi()).Get()"),
    ("boxi_inline_box_iface", "var b Box[I] = Box(mk()); _ = b.Get()"),
    ("boxi_inline_box_iface_temp_call", "var b Box[I] = Box(mk()); _ = b.Get(); _ = (Box[I](Box(mk()))).Get()"),
    ("boxi_vec_temp_call", "_ = Vec[Box[I]]{mkbi()}[0].Get()"),
    ("boxi_arr_temp_call", "_ = [1]Box[I]{mkbi()}[0].Get()"),
    ("boxi_map_temp_call", "_ = map[int]Box[I]{1: mkbi()}[1].Get()"),
    ("boxi_box_iface_in_rc", "r := shared.NewPtr(mkbi()); _ = r.Get()"),
    ("boxi_box_iface_in_cell", "c := cell.NewVar(mkbi()); _ = c.Borrow().Get()"),
    ("boxi_unsafe_temp_call", "_ = unsafe(mkbi()).Get()"),

    # 3. Direct D / Box[D] / Vec[D] / [2]D / map[int]D / ?D / Enum(D) / W in tricky contexts
    ("d_temp_discard", "_ = mk()"),
    ("d_temp_val_method", "_ = mk().Val()"),
    ("d_temp_get_method", "_ = mk().Get()"),
    ("d_temp_consume_method", "_ = mk().Consume()"),
    ("d_temp_box_consume", "_ = (*mkb()).Consume()"),
    ("d_temp_w_field_consume", "_ = mkw().d.Consume()"),
    ("d_var_consume", "d := mk(); _ = d.Consume()"),
    ("d_var_overwrite", "d := mk(); d = mk(); _ = d.Get()"),
    ("d_var_self_assign", "d := mk(); d = d; _ = d.Get()"),
    ("d_var_self_move_assign", "d := mk(); d = move d; _ = d.Get()"),
    ("d_swap_vars", "a := mk(); b := mk(); a, b = b, a; _ = a.Get() + b.Get()"),
    ("d_swap_vec_same_idx", "v := mkv(); i := 0; v[i], v[i] = v[i], v[i]; _ = v[0].Get()"),
    ("d_swap_vec_diff_idx", "v := mkv(); v[0], v[1] = v[1], v[0]; _ = v[0].Get() + v[1].Get()"),
    ("d_swap_struct_fields", "type P struct { a D; b D }; p := P{a: mk(), b: mk()}; p.a, p.b = p.b, p.a; _ = p.a.Get() + p.b.Get()"),
    ("d_vec_overwrite", "v := mkv(); v[0] = mk(); _ = v[0].Get()"),
    ("d_arr_overwrite", "a := mka(); a[0] = mk(); _ = a[0].Get()"),
    ("d_map_overwrite", "m := mkm(); m[1] = mk(); _ = m[1].Get()"),
    ("d_map_delete", "m := mkm(); delete(m, 1); _ = m[2].Get()"),
    ("d_map_take", "m := mkm(); if x := m.Take(1); x != nil { _ = x.Get() }"),
    ("d_opt_overwrite_some_to_some", "o := mko(true); o = mk(); if o != nil { _ = o.Get() }"),
    ("d_opt_overwrite_some_to_nil", "o := mko(true); o = nil; _ = o == nil"),
    ("d_opt_overwrite_nil_to_some", "o := mko(false); o = mk(); if o != nil { _ = o.Get() }"),
    ("d_opt_coalesce_var_some", "o := mko(true); d := o ?? mk(); _ = d.Get()"),
    ("d_opt_coalesce_var_none", "o := mko(false); d := o ?? mk(); _ = d.Get()"),
    ("d_opt_coalesce_temp_some", "d := mko(true) ?? mk(); _ = d.Get()"),
    ("d_opt_coalesce_temp_none", "d := mko(false) ?? mk(); _ = d.Get()"),
    ("d_opt_chain_temp_some", "_ = mko(true)?.Get() ?? 0"),
    ("d_opt_chain_temp_none", "_ = mko(false)?.Get() ?? 0"),
    ("d_opt_chain_box_some", "_ = mkob(true)?.Get() ?? 0"),
    ("d_opt_chain_box_none", "_ = mkob(false)?.Get() ?? 0"),
    ("d_opt_chain_temp_w_field", "x := (func() ?W { return mkw() }())?.d; if x != nil { _ = x.Get() }"),
    ("d_opt_chain_temp_w_field_none", "x := (func() ?W { return nil }())?.d; if x != nil { _ = x.Get() }"),
    ("d_enum_overwrite_one_to_two", "e := mke(1); e = mke(2); _ = e"),
    ("d_enum_overwrite_two_to_none", "e := mke(2); e = E.None; _ = e"),
    ("d_enum_overwrite_pair_to_one", "e := mke(5); e = mke(1); _ = e"),
    ("d_enum_temp_switch_one", "switch mke(1) { case E.One(d): _ = d.Get(); default: }"),
    ("d_enum_temp_switch_pair", "switch mke(5) { case E.Pair(p): _ = p.a.Get() + p.b.Get(); default: }"),
    ("d_enum_var_switch_move", "e := mke(1); switch move e { case E.One(d): _ = d.Get(); default: }"),
    ("d_enum_var_switch_borrow", "e := mke(1); switch e { case E.One(d): _ = d.Get(); default: }"),
    ("d_for_range_temp_vec", "for _, d := range mkv() { _ = d.Get() }"),
    ("d_for_range_temp_vec_break", "for _, d := range mkv() { _ = d.Get(); break }"),
    ("d_for_range_temp_arr", "for _, d := range mka() { _ = d.Get() }"),
    ("d_for_range_temp_map", "for _, d := range mkm() { _ = d.Get() }"),
    ("d_for_range_temp_map_break", "for _, d := range mkm() { _ = d.Get(); break }"),
    ("d_for_init_cond_post_temps", "for i := mk().Get(); i < mk().Get() + 1 && i < 2; i += mk().Get() { _ = mk().Get() }"),
    ("d_if_init_temp_and_cond_temp", "if x := mk(); mk().Get() > 0 { _ = x.Get() }"),
    ("d_if_else_init_temp", "if x := mk(); false { _ = x.Get() } else { _ = x.Get() }"),
    ("d_switch_init_temp", "switch x := mk(); mk().Get() { default: _ = x.Get() }"),
    ("d_switch_case_temp", "switch 1 { case mk().Get(): default: }"),
    ("d_switch_tagless_temp", "switch { case mk().Get() < 0: case mk().Get() > 0: default: }"),
    ("d_short_circuit_and_rhs_temp", "_ = true && (mk().Get() > 0)"),
    ("d_short_circuit_and_skip_temp", "_ = false && (mk().Get() > 0)"),
    ("d_short_circuit_or_rhs_temp", "_ = false || (mk().Get() > 0)"),
    ("d_short_circuit_or_skip_temp", "_ = true || (mk().Get() > 0)"),
    ("d_temp_in_vec_lit_panic", "_ = runtime.Catch(func() { _ = Vec[D]{mk(), boomD()} })"),
    ("d_temp_in_arr_lit_panic", "_ = runtime.Catch(func() { _ = [2]D{mk(), boomD()} })"),
    ("d_temp_in_struct_lit_panic", "_ = runtime.Catch(func() { type P struct { a D; b D }; _ = P{a: mk(), b: boomD()} })"),
    ("d_temp_in_map_lit_panic", "_ = runtime.Catch(func() { _ = map[int]D{1: mk(), 2: boomD()} })"),
    ("d_temp_in_box_panic", "_ = runtime.Catch(func() { _ = Box(boomD()) })"),
    ("d_temp_in_call_arg2_panic", "_ = runtime.Catch(func() { _ = twoD(mk(), boomD()) })"),
    ("d_temp_in_call_eat_arg2_panic", "_ = runtime.Catch(func() { f := func(move a D, b int) int { return a.Get() + b }; _ = f(mk(), boom()) })"),
    ("d_temp_in_append_panic", "_ = runtime.Catch(func() { v := mkv(); v = append(v, mk(), boomD()); _ = len(v) })"),
    ("d_temp_in_assign_rhs_panic", "_ = runtime.Catch(func() { d := mk(); d = boomD(); _ = d.Get() })"),
    ("d_temp_in_idx_panic", "_ = runtime.Catch(func() { v := mkv(); _ = v[99].Get() })"),
    ("d_temp_in_temp_vec_idx_panic", "_ = runtime.Catch(func() { _ = mkv()[99].Get() })"),
    ("d_temp_in_temp_vec_assign_panic", "_ = runtime.Catch(func() { v := mkv(); v[99] = mk() })"),
    ("d_defer_in_loop", "for i := 0; i < 3; i++ { d := mk(); defer func(x int) { _ = x }(d.Get()) }"),
    ("d_defer_move_in_loop", "for i := 0; i < 3; i++ { d := mk(); defer eatD(move d) }"),
    ("d_defer_temp_in_loop", "for i := 0; i < 3; i++ { defer eatD(mk()) }"),
    ("d_defer_and_panic", "_ = runtime.Catch(func() { d := mk(); defer func() { _ = d.Get() }(); _ = boom() })"),
    ("d_defer_eat_and_panic", "_ = runtime.Catch(func() { defer eatD(mk()); _ = boom() })"),
    ("d_defer_temp_method_and_panic", "_ = runtime.Catch(func() { defer mk().Get(); _ = boom() })"),
    ("d_defer_temp_box_method_and_panic", "_ = runtime.Catch(func() { defer mkb().Get(); _ = boom() })"),
    ("d_unsafe_temp_expr", "_ = unsafe(mk()).Get()"),
    ("d_unsafe_temp_box", "_ = unsafe(mkb()).Get()"),
    ("d_unsafe_temp_box_deref", "_ = (*unsafe(mkb())).Get()"),
    ("d_mem_take_opt", "o := mko(true); x := mem.Take(&o); if x != nil { _ = x.Get() }"),
    ("d_mem_replace_d", "d := mk(); old := mem.Replace(&d, mk()); _ = d.Get() + old.Get()"),
    ("d_mem_swap_d", "a := mk(); b := mk(); mem.Swap(&a, &b); _ = a.Get() + b.Get()"),
    ("d_shared_ptr_clone_drop", "p1 := mksp(); p2 := p1; _ = p1.Get() + p2.Get()"),
    ("d_shared_ptr_overwrite", "p := mksp(); p = mksp(); _ = p.Get()"),
    ("d_shared_ptr_self_assign", "p := mksp(); p = p; _ = p.Get()"),
    ("d_shared_ptr_temp_call", "_ = mksp().Get()"),
    ("d_shared_ptr_temp_deref", "_ = (*mksp()).Get()"),
    ("d_shared_var_temp", "_ = shared.NewVar(mk()).Borrow().Get()"),
    ("d_cell_var_temp", "_ = cell.NewVar(mk()).Borrow().Get()"),
    ("d_return_field_of_temp_struct", "f := func() D { return mkw().d }; d := f(); _ = d.Get()"),
    ("d_return_box_deref_of_temp", "f := func() D { return *mkb() }; d := f(); _ = d.Get()"),
    ("d_nested_box_deref", "bb := Box(mkb()); _ = (*(*bb)).Get()"),
    ("d_nested_box_temp_deref", "_ = (*(*Box(mkb()))).Get()"),
    ("d_nested_box_temp_method", "_ = Box(mkb()).Get()"),
    ("d_goto_skips_past_local", "d := mk(); _ = d.Get(); goto END; END:"),
    ("d_goto_loop_recreates_local", "i := 0; L: d := mk(); _ = d.Get(); i++; if i < 3 { goto L }"),
    ("d_borrow_temp_extended_in_var", "p := mk().Self(); _ = p.Get()"),
    ("d_borrow_temp_box_extended_in_var", "p := mkb().Self(); _ = p.Get()"),
    ("d_borrow_temp_w_field_extended", "p := &mkw().d; _ = p.Get()"),
    ("d_borrow_temp_in_loop_extended", "for i := 0; i < 3; i++ { p := mk().Self(); _ = p.Get() }"),
    ("d_borrow_temp_in_if_extended", "if p := mk().Self(); p.Get() > 0 { _ = p.Get() }"),
    ("d_opt_narrow_move_out", "o := mko(true); if o != nil { d := move o; _ = d.Get() }"),
    ("d_opt_narrow_implicit_move_out", "o := mko(true); if o != nil { d := o; _ = d.Get() }"),
    ("d_opt_narrow_return", "f := func() D { o := mko(true); if o != nil { return o }; return mk() }; d := f(); _ = d.Get()"),
    ("d_opt_narrow_struct_field_move", "w := mkw(); if w.o != nil { d := move w.o; _ = d.Get() }"),
    ("d_opt_narrow_box_move", "o := mkob(true); if o != nil { b := move o; _ = b.Get() }"),
    ("d_opt_narrow_box_deref_move", "o := mkob(true); if o != nil { d := *o; _ = d.Get() }"),
    ("d_vec_append_temp_vec", "v := append(mkv(), mk()); _ = len(v)"),
    ("d_vec_append_spread_temp", "v := mkv(); v = append(v, mk()); _ = len(v)"),
    ("d_map_read_missing_box_len", "type M2 struct { v Vec[D]; n int }; m := map[int]M2{}; _ = len(m[1].v)"),
    ("d_box_func_moved_and_called", "b := mkbfn(); f := *b; _ = f()"),
    ("d_box_func_copied_twice", "b := mkbfn(); f1 := *b; f2 := *b; _ = f1() + f2()"),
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
    with tempfile.TemporaryDirectory(prefix="goc_s3_") as d:
        fp = os.path.join(d, "main.goc")
        with open(fp, "w") as f:
            f.write(code)
        binp = os.path.join(d, "prog")
        p = subprocess.run([GOC, "build", "-O", "0", "-o", binp, d], capture_output=True, text=True, timeout=30)
        if p.returncode != 0:
            return (name, "BUILD_ERR", p.returncode, (p.stdout + p.stderr).strip())
        r = subprocess.run([binp], capture_output=True, text=True, timeout=15)
        out = (r.stdout + r.stderr).strip()
        if r.returncode != 0:
            return (name, "RUN_CRASH", r.returncode, out)
        if "BUG_" in out or "FAIL:" in out or f"PASS: {name}" not in out:
            return (name, "ORACLE_FAIL", r.returncode, out)
        return (name, "PASS", 0, "")

def main():
    # Sanity check empty test
    _, st, rc, out = run_one(("__sanity__", "_ = mk().Get()"))
    assert st == "PASS", f"Sanity check failed! {st} rc={rc}\n{out}"
    print(f"Sanity PASS! Running {len(CASES)} Suite 3 (runtime drop/leak/double-free/UAF) cases...")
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
    for status_grp in ["ORACLE_FAIL", "RUN_CRASH", "BUILD_ERR"]:
        grp = [x for x in issues if x[1] == status_grp]
        print(f"\n=== {status_grp} ({len(grp)}) ===")
        for name, status, rc, out in grp:
            first = out.replace("\n", " | ")[:260]
            print(f"  [{status} rc={rc}] {name}: {first}")

if __name__ == "__main__":
    main()
