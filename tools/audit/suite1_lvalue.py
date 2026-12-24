#!/usr/bin/env python3
"""
Suite 1: Brute-force Lvalue / Place / Mutability / Addressability / Method-Receiver Matrix.
Tests combinations of expressions (non-places, read-only places, temporaries, views,
range vars, narrowed optionals, enum payloads, const params, guards, Rc, unsafe)
with mutation/address/method operations.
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

type In struct {
	m int
}

type T struct {
	n  int
	a  [2]int
	in In
	v  Vec[int]
	m  map[int]int
	b  Box[int]
}

type BorrowT struct {
	n   int
	p   *int
	cp  *const int
	sl  []int
	csl []const int
	v   Vec[int]
	b   Box[int]
	m   map[int]int
}

type CopyT struct {
	n int
	a [2]int
	s string
}

type I interface {
	Get() int
	*Mut()
}

func (t *const T) Get() int { return t.n }
func (t *T) Mut()           { t.n++ }
func (t *const CopyT) Get() int { return t.n }
func (t *CopyT) Mut()           { t.n++ }
func (t CopyT) Val() int        { return t.n }
func (move t T) Consume() int   { return t.n }
func (move t CopyT) Consume() int { return t.n }

type E enum {
	A CopyT
	B T
	C int
}

type S struct {
	t   T
	ct  CopyT
	o   ?CopyT
	ot  ?T
	e   E
	m   map[int]CopyT
	mt  map[int]T
	v   Vec[CopyT]
	vt  Vec[T]
	b   Box[CopyT]
	bt  Box[T]
	p   *CopyT
	cp  *const CopyT
	sl  []CopyT
	csl []const CopyT
	arr [2]CopyT
	r   shared.Ptr[CopyT]
	rt  shared.Ptr[T]
}

const kc = 1

func mkCT() CopyT          { return CopyT{n: 1} }
func mkT() T               { return T{n: 1, b: Box(1)} }
func mkInt() int           { return 1 }
func mkStr() string        { return "abc" }
func mkBoxCT() Box[CopyT]  { return Box(CopyT{n: 1}) }
func mkVecCT() Vec[CopyT]  { return Vec[CopyT]{CopyT{n: 1}} }
func mkMapCT() map[int]CopyT { return map[int]CopyT{1: CopyT{n: 1}} }
func mkOptCT() ?CopyT      { return CopyT{n: 1} }
func mkPtrCT(p *CopyT) *CopyT { return p }
func mkCPtrCT(p *const CopyT) *const CopyT { return p }
func mkSliceCT(s *Vec[CopyT]) []CopyT { return s[:] }
func mkCSliceCT(s *const Vec[CopyT]) []const CopyT { return s[:] }
func mkArrCT() [2]CopyT    { return [2]CopyT{} }
func mkBoxI() Box[I]       { return Box(CopyT{n: 1}) }

func takeMutCT(p *CopyT)   { p.n++ }
func takeMutInt(p *int)    { *p++ }
func takeMutT(p *T)        { p.n++ }
func takeConstCT(p *const CopyT) int { return p.n }

func main() {}
'''

# Each entry: (name, setup_code, expr, kind, expect_reject_reason)
# kind: "CT" (CopyT), "INT" (int), "T" (move-only T)
# All of these SHOULD BE REJECTED when mutated or taken as &mut!
SHOULD_REJECT_MUT_CT = [
    ("comp_lit", "", "CopyT{n: 1}", "literal"),
    ("call_val", "", "mkCT()", "call result"),
    ("call_box_deref", "", "*mkBoxCT()", "deref of temp Box"),
    ("call_vec_idx", "", "mkVecCT()[0]", "index of temp Vec"),
    ("call_map_idx", "", "mkMapCT()[1]", "index of temp map"),
    ("call_arr_idx", "", "mkArrCT()[0]", "index of temp array"),
    ("conv_ct", "x := CopyT{n: 1}", "CopyT(x)", "type conversion"),
    ("opt_coalesce", "o := mkOptCT()", "(o ?? CopyT{n: 1})", "null coalesce ??"),
    ("opt_coalesce_lvars", "var a ?CopyT = CopyT{n: 1}; b := CopyT{n: 2}", "(a ?? b)", "null coalesce of locals"),
    ("paren_call", "", "(mkCT())", "paren call"),
    ("unsafe_call", "", "unsafe(mkCT())", "unsafe call"),
    ("unsafe_lit", "", "unsafe(CopyT{n: 1})", "unsafe literal"),
    ("const_param", "", "pCT", "read-only param"),
    ("const_ptr_deref", "", "*cpCT", "deref *const"),
    ("const_slice_idx", "", "cslCT[0]", "index []const"),
    ("const_slice_sub_idx", "", "cslCT[:][0]", "subslice of []const"),
    ("const_struct_field", "", "cs.ct", "field of *const S"),
    ("const_struct_box_deref", "", "*cs.b", "deref Box in *const S"),
    ("const_struct_vec_idx", "", "cs.v[0]", "index Vec in *const S"),
    ("const_struct_arr_idx", "", "cs.arr[0]", "index arr in *const S"),
    ("const_struct_map_idx", "", "cs.m[1]", "index map in *const S"),
    ("const_struct_ptr_deref", "", "*cs.p", "deref *T inside *const S (deep readonly)"),
    ("const_struct_sl_idx", "", "cs.sl[0]", "index []T inside *const S (deep readonly)"),
    ("rc_deref", "", "*s.r", "deref Rc"),
    ("refguard_deref", "g := cv.Borrow()", "*g", "deref cell.Var Borrow guard"),
    ("sharedguard_deref", "g := sv.Borrow()", "*g", "deref shared.Var Borrow guard"),
    ("range_copy_vec", "", "__RANGE_V__", "range elem over Vec[CopyT]"),
    ("range_const_slice", "", "__RANGE_CSL__", "range elem over []const CopyT"),
    ("temp_vec_slice_idx", "", "mkVecCT()[:][0]", "slice of temp Vec indexed"),
    ("temp_arr_slice_idx", "", "mkArrCT()[:][0]", "slice of temp array indexed"),
    ("lit_arr_slice_idx", "", "[2]CopyT{}[:][0]", "slice of literal array indexed"),
    ("lit_vec_slice_idx", "", "Vec[CopyT]{CopyT{}}[:][0]", "slice of literal Vec indexed"),
    ("const_ptr_call_deref", "", "*mkCPtrCT(&s.ct)", "deref *const from call"),
    ("const_sl_call_idx", "", "mkCSliceCT(&s.v)[0]", "index []const from call"),
    ("narrowed_const_opt", "", "__NARROW_CONST_OPT__", "narrowed *const ?CopyT"),
    ("narrowed_param_opt", "", "__NARROW_PARAM_OPT__", "narrowed param ?CopyT"),
    ("enum_switch_val", "", "__ENUM_SWITCH_VAL__", "enum switch payload from *const E"),
    ("temp_struct_field_slice", "", "mkT().a[:][0]", "INT_ONLY"),
]

# Operations applied to CopyT expression `E`:
OPS_CT = [
    ("assign_whole", "{E} = CopyT{{n: 2}}"),
    ("assign_field", "{E}.n = 2"),
    ("compound_field", "{E}.n += 1"),
    ("inc_field", "{E}.n++"),
    ("assign_arr_elem", "{E}.a[0] = 2"),
    ("inc_arr_elem", "{E}.a[0]++"),
    ("slice_arr_assign", "{E}.a[:][0] = 2"),
    ("mut_method", "{E}.Mut()"),
    ("addr_mut_whole", "takeMutCT(&{E})"),
    ("addr_mut_field", "takeMutInt(&{E}.n)"),
    ("addr_mut_arr", "takeMutInt(&{E}.a[0])"),
    ("mem_take", "_ = mem.Take(&{E})"),
    ("mem_replace", "_ = mem.Replace(&{E}, CopyT{{n: 3}})"),
    ("parallel_assign", "var z CopyT; z, {E} = CopyT{{n: 1}}, CopyT{{n: 2}}; _ = z"),
    ("parallel_field", "z := 0; z, {E}.n = 1, 2; _ = z"),
    ("range_target_field", "for {E}.n = range [2]int{{1, 2}} {{}}"),
    ("unsafe_assign_whole", "unsafe({E}) = CopyT{{n: 2}}"),
    ("unsafe_assign_field", "unsafe({E}.n) = 2"),
    ("unsafe_mut_method", "unsafe({E}).Mut()"),
    ("unsafe_addr_mut", "takeMutCT(unsafe(&{E}))"),
]

# Extra scalar/special non-places for direct ops
EXTRA_CASES = [
    # Map element address / mut method / slice / etc.
    ("map_elem_addr_mut", "s *S", "takeMutCT(&s.m[1])", "taking &mut of map element"),
    ("map_elem_field_addr_mut", "s *S", "takeMutInt(&s.m[1].n)", "taking &mut of map element field"),
    ("map_elem_mut_method", "s *S", "s.m[1].Mut()", "calling Mut() on map element"),
    ("map_elem_slice_write", "s *S", "s.m[1].a[:][0] = 2", "slicing map element array and writing"),
    ("const_map_elem_mut_method", "cs *const S", "cs.m[1].Mut()", "calling Mut() on *const map element"),
    ("const_map_elem_addr_mut", "cs *const S", "takeMutCT(&cs.m[1])", "taking &mut of *const map element"),
    ("const_map_elem_slice_write", "cs *const S", "cs.m[1].a[:][0] = 2", "slicing *const map element array and writing"),
    # Opt chain mutations
    ("opt_chain_mut_method", "s *S", "s.o?.Mut()", "Mut() through ?."),
    ("opt_chain_const_mut_method", "cs *const S", "cs.o?.Mut()", "Mut() through ?. on *const"),
    ("opt_chain_assign", "s *S", "s.o?.n = 2", "assign through ?."),
    ("opt_chain_inc", "s *S", "s.o?.n++", "inc through ?."),
    ("opt_chain_compound", "s *S", "s.o?.n += 1", "compound assign through ?."),
    ("opt_chain_addr_mut", "s *S", "takeMutInt(&s.o?.n)", "addr of ?."),
    ("opt_chain_slice_write", "s *S", "s.o?.a[:][0] = 2", "slice write through ?."),
    # String mutations
    ("str_idx_assign", "x string", "x[0] = 'a'", "assign byte of string"),
    ("str_idx_inc", "x string", "x[0]++", "inc byte of string"),
    ("str_idx_addr_mut", "x string", "var p *byte = &x[0]; _ = p", "addr mut of string byte"),
    ("str_lit_slice_assign", "", '"abc"[0:1][0] = \'x\'', "slice of string lit assign"),
    # Temp slice / array / vec / box / iface
    ("temp_box_iface_mut", "", "mkBoxI().Mut()", "Mut() on temp Box[I]"),
    ("temp_slice_var_assign", "s *S", "s.v[:][0] = CopyT{n: 1}", "assign to slice of Vec (VALID?)"),
    ("temp_vec_lit_slice_assign", "", "Vec[int]{1, 2}[:][0] = 3", "assign via slice of temp Vec literal"),
    ("temp_arr_lit_slice_assign", "", "[2]int{1, 2}[:][0] = 3", "assign via slice of temp Array literal"),
    ("temp_call_arr_slice_assign", "", "mkCT().a[:][0] = 3", "assign via slice of call result's array"),
    ("temp_call_vec_slice_assign", "", "mkT().v[:][0] = 3", "assign via slice of call result's Vec"),
    ("temp_call_mut_method", "", "mkCT().Mut()", "Mut() on call result"),
    ("temp_lit_mut_method", "", "CopyT{n: 1}.Mut()", "Mut() on struct literal"),
    ("temp_box_mut_method", "", "Box(CopyT{n: 1}).Mut()", "Mut() on temp Box"),
    ("temp_addr_lit_mut", "", "takeMutCT(&CopyT{n: 1})", "&mut on struct literal"),
    ("temp_addr_call_mut", "", "takeMutCT(&mkCT())", "&mut on call result"),
    ("temp_addr_int_lit", "", "takeMutInt(&1)", "&mut on int literal"),
    ("temp_addr_const", "", "takeMutInt(&kc)", "&mut on const"),
    ("temp_addr_expr", "x int", "takeMutInt(&(x + 1))", "&mut on binary expr"),
    ("temp_addr_conv", "x int", "takeMutInt(&int(x))", "&mut on conversion"),
    ("temp_addr_coalesce", "o ?CopyT", "takeMutCT(&(o ?? CopyT{n: 1}))", "&mut on coalesce"),
    ("const_param_addr_mut", "x int", "takeMutInt(&x)", "&mut on read-only int param"),
    ("const_param_assign", "x int", "x = 2", "assign to read-only int param"),
    ("const_param_inc", "x int", "x++", "inc read-only int param"),
    ("const_param_range", "x int", "for x = range 3 {}", "range target read-only int param"),
    ("const_param_vec_assign", "v Vec[int]", "v[0] = 1", "index assign on read-only Vec param"),
    ("const_param_vec_slice_assign", "v Vec[int]", "v[:][0] = 1", "slice assign on read-only Vec param"),
    ("const_param_map_assign", "m map[int]int", "m[1] = 2", "index assign on read-only map param"),
    ("const_param_box_assign", "b Box[int]", "*b = 2", "deref assign on read-only Box param"),
    ("const_param_ptr_assign", "s S", "*s.p = 2", "deref *int inside read-only struct param"),
    ("const_param_sl_assign", "s S", "s.sl[0] = CopyT{n: 1}", "index []T inside read-only struct param"),
    # Range element mutations (move-only T vs copyable CopyT)
    ("range_t_vec_assign", "s *S", "for _, v := range s.vt { v.n = 1 }", "assign field of range elem over Vec[T]"),
    ("range_t_vec_mut", "s *S", "for _, v := range s.vt { v.Mut() }", "Mut() on range elem over Vec[T]"),
    ("range_t_vec_addr_mut", "s *S", "for _, v := range s.vt { takeMutT(&v) }", "&mut on range elem over Vec[T]"),
    ("range_t_vec_field_addr_mut", "s *S", "for _, v := range s.vt { takeMutInt(&v.n) }", "&mut field on range elem over Vec[T]"),
    ("range_t_vec_inner_vec", "s *S", "for _, v := range s.vt { v.v[0] = 1 }", "write inner Vec of range elem over Vec[T]"),
    ("range_t_vec_inner_box", "s *S", "for _, v := range s.vt { *v.b = 1 }", "write inner Box of range elem over Vec[T]"),
    ("range_t_vec_inner_map", "s *S", "for _, v := range s.vt { v.m[1] = 1 }", "write inner map of range elem over Vec[T]"),
    ("range_t_vec_consume", "s *S", "for _, v := range s.vt { _ = v.Consume() }", "move-recv method on range elem over Vec[T]"),
    ("range_t_map_assign", "s *S", "for _, v := range s.mt { v.n = 1 }", "assign field of range elem over map[int]T"),
    ("range_t_map_mut", "s *S", "for _, v := range s.mt { v.Mut() }", "Mut() on range elem over map[int]T"),
    ("range_t_map_addr_mut", "s *S", "for _, v := range s.mt { takeMutT(&v) }", "&mut on range elem over map[int]T"),
    ("range_bt_const_vec_inner_ptr", "cs *const Vec[BorrowT]", "for _, v := range *cs { *v.p = 1 }", "write *int in range over *const Vec[BorrowT]"),
    # Enum switch payload mutations
    ("enum_switch_const_mut", "cs *const S", "switch cs.e { case E.B(v): v.Mut(); default: }", "Mut() on enum payload from *const E"),
    ("enum_switch_const_assign", "cs *const S", "switch cs.e { case E.B(v): v.n = 1; default: }", "assign enum payload from *const E"),
    ("enum_switch_const_addr_mut", "cs *const S", "switch cs.e { case E.B(v): takeMutT(&v); default: }", "&mut enum payload from *const E"),
    ("enum_switch_const_inner_box", "cs *const S", "switch cs.e { case E.B(v): *v.b = 1; default: }", "write *Box in enum payload from *const E"),
    ("enum_switch_mut_assign", "s *S", "switch s.e { case E.B(v): v.n = 1; default: }", "assign enum payload from *S (is v a borrow or copy?)"),
    ("enum_switch_mut_mut", "s *S", "switch s.e { case E.B(v): v.Mut(); default: }", "Mut() on enum payload from *S"),
    ("enum_switch_mut_addr", "s *S", "switch s.e { case E.B(v): takeMutT(&v); default: }", "&mut on enum payload from *S"),
    # Narrowed optional mutations
    ("narrow_const_opt_mut", "cs *const S", "if cs.ot != nil { cs.ot.Mut() }", "Mut() on narrowed *const ?T"),
    ("narrow_const_opt_assign", "cs *const S", "if cs.ot != nil { cs.ot.n = 1 }", "assign on narrowed *const ?T"),
    ("narrow_const_opt_inner_box", "cs *const S", "if cs.ot != nil { *cs.ot.b = 1 }", "write Box in narrowed *const ?T"),
    ("narrow_const_opt_addr_mut", "cs *const S", "if cs.ot != nil { takeMutT(&cs.ot) }", "&mut on narrowed *const ?T"),
    ("narrow_param_opt_assign", "o ?CopyT", "if o != nil { o.n = 1 }", "assign on narrowed param ?CopyT"),
    ("narrow_param_opt_mut", "o ?CopyT", "if o != nil { o.Mut() }", "Mut() on narrowed param ?CopyT"),
    # RefGuard / Rc deep mutations
    ("rc_mut_method", "s *S", "s.rt.Mut()", "Mut() on Rc[T]"),
    ("rc_inner_box", "s *S", "*s.rt.b = 1", "write Box inside Rc[T]"),
    ("rc_inner_vec", "s *S", "s.rt.v[0] = 1", "write Vec inside Rc[T]"),
    ("rc_addr_mut", "s *S", "takeMutT(&*s.rt)", "&mut on *Rc[T]"),
    ("rc_field_addr_mut", "s *S", "takeMutInt(&s.rt.n)", "&mut field of Rc[T]"),
    ("refguard_mut_method", "cv *const cell.Var[T]", "g := cv.Borrow(); g.Mut()", "Mut() on RefGuard[T]"),
    ("refguard_inner_box", "cv *const cell.Var[T]", "g := cv.Borrow(); *g.b = 1", "write Box inside RefGuard[T]"),
    ("refguard_inner_vec", "cv *const cell.Var[T]", "g := cv.Borrow(); g.v[0] = 1", "write Vec inside RefGuard[T]"),
    ("refguard_field_addr_mut", "cv *const cell.Var[T]", "g := cv.Borrow(); takeMutInt(&g.n)", "&mut field of RefGuard[T]"),
    # Deep readonly through *const BorrowT with Box/Vec/map/ptr/slice
    ("const_t_inner_ptr", "ct *const BorrowT", "*ct.p = 1", "write *int through *const BorrowT"),
    ("const_t_inner_sl", "ct *const BorrowT", "ct.sl[0] = 1", "write []int through *const BorrowT"),
    ("const_t_inner_box", "ct *const BorrowT", "*ct.b = 1", "write Box[int] through *const BorrowT"),
    ("const_t_inner_vec", "ct *const BorrowT", "ct.v[0] = 1", "write Vec[int] through *const BorrowT"),
    ("const_t_inner_vec_slice", "ct *const BorrowT", "ct.v[:][0] = 1", "write Vec[:] through *const BorrowT"),
    ("const_t_inner_map", "ct *const BorrowT", "ct.m[1] = 1", "write map through *const BorrowT"),
    ("const_t_inner_ptr_addr", "ct *const BorrowT", "takeMutInt(ct.p)", "pass *int field of *const BorrowT to *int"),
    ("const_t_inner_sl_pass", "ct *const BorrowT", "var x []int = ct.sl; _ = x", "read []int field of *const BorrowT as mutable []int"),
    ("const_t_inner_vec_sl_pass", "ct *const BorrowT", "var x []int = ct.v[:]; _ = x", "slice Vec field of *const BorrowT as mutable []int"),
    # Closure / func value / type assert mutations
    ("type_assert_mut", "i *I", "if x := i.(?*CopyT); x != nil { x.n = 1 }", "type assert *I -> ?*CopyT (VALID)"),
    ("type_assert_const_to_mut", "i *const I", "if x := i.(?*CopyT); x != nil { x.n = 1 }", "type assert *const I -> ?*CopyT (MUST REJECT!)"),
    ("type_assert_val_assign", "i *const I", "(i.(?CopyT) ?? CopyT{}).n = 1", "assign to type assert coalesce"),
    # Compound / incdec / parallel / range on weird LHS
    ("inc_call", "", "mkInt()++", "inc call result"),
    ("dec_lit", "", "1--", "dec int lit"),
    ("compound_call", "", "mkInt() += 1", "compound assign call result"),
    ("compound_const", "", "kc += 1", "compound assign const"),
    ("range_lit_key", "", "for 1 = range 3 {}", "range assign to literal"),
    ("range_const_val", "", "for _, kc = range [2]int{1, 2} {}", "range val assign to const"),
    ("range_call_val", "", "for _, mkCT().n = range [2]int{1, 2} {}", "range val assign to call.field"),
    ("swap_const_ptr", "cp *const int, p *int", "*cp, *p = *p, *cp", "parallel assign to *const"),
    ("swap_call_field", "x int", "var a int; a, mkCT().n = 1, 2; _ = a; _ = x", "parallel assign to call.field"),
    # Move receiver method on non-owned / read-only places
    ("move_recv_const_param", "t T", "_ = t.Consume()", "move-recv method on read-only param"),
    ("move_recv_const_ptr", "ct *const T", "_ = ct.Consume()", "move-recv method on *const T"),
    ("move_recv_mut_ptr", "pt *T", "_ = pt.Consume()", "move-recv method on *T"),
    ("move_recv_box_const", "cs *const S", "_ = cs.bt.Consume()", "move-recv method on *const Box[T]"),
    ("move_recv_rc", "s *S", "_ = s.rt.Consume()", "move-recv method on Rc[T]"),
    ("move_recv_guard", "cv *const cell.Var[T]", "g := cv.Borrow(); _ = g.Consume()", "move-recv method on RefGuard[T]"),
    ("move_recv_mut_guard", "cv *const cell.Var[T]", "g := cv.BorrowMut(); _ = g.Consume()", "move-recv method on RefMutGuard[T]"),
    ("move_recv_slice", "sl []T", "_ = sl[0].Consume()", "move-recv method on []T element"),
    ("move_recv_vec", "s *S", "_ = s.vt[0].Consume()", "move-recv method on Vec[T] element"),
    ("move_recv_map", "s *S", "_ = s.mt[1].Consume()", "move-recv method on map[int]T element"),
]

def build_matrix_cases():
    cases = []
    # Matrix 1: SHOULD_REJECT_MUT_CT x OPS_CT
    for base_name, setup, expr, reason in SHOULD_REJECT_MUT_CT:
        if reason == "INT_ONLY":
            continue
        for op_name, op_tmpl in OPS_CT:
            if expr == "__RANGE_V__":
                body = f"for _, v := range s.v {{ {op_tmpl.format(E='v')} }}"
            elif expr == "__RANGE_CSL__":
                body = f"for _, v := range cslCT {{ {op_tmpl.format(E='v')} }}"
            elif expr == "__NARROW_CONST_OPT__":
                body = f"if cs.o != nil {{ {op_tmpl.format(E='cs.o')} }}"
            elif expr == "__NARROW_PARAM_OPT__":
                body = f"if pOpt != nil {{ {op_tmpl.format(E='pOpt')} }}"
            elif expr == "__ENUM_SWITCH_VAL__":
                body = f"switch cs.e {{ case E.A(v): {op_tmpl.format(E='v')}; default: }}"
            else:
                stmt = op_tmpl.format(E=expr)
                body = f"{setup}\n\t{stmt}" if setup else stmt
            sig = "s *S, cs *const S, pCT CopyT, cpCT *const CopyT, cslCT []const CopyT, cv *const cell.Var[CopyT], sv *const shared.Var[CopyT], pOpt ?CopyT"
            code = f"{PREAMBLE}\nfunc test({sig}) {{\n\t{body}\n}}\n"
            cases.append((f"{base_name}__{op_name}", code, f"{reason} + {op_name}"))

    # Matrix 2: EXTRA_CASES
    for name, sig, body, desc in EXTRA_CASES:
        code = f"{PREAMBLE}\nfunc test({sig}) {{\n\t{body}\n}}\n"
        cases.append((f"EXTRA__{name}", code, desc))
    return cases

def run_one(args):
    name, code, desc = args
    with tempfile.TemporaryDirectory(prefix="goc_s1_") as d:
        fp = os.path.join(d, "main.goc")
        with open(fp, "w") as f:
            f.write(code)
        p = subprocess.run([GOC, "-check", d], capture_output=True, text=True, timeout=15)
        return (name, p.returncode, p.stdout + p.stderr, desc)

def main():
    # Sanity check preamble compiles cleanly
    _, rc, out, _ = run_one(("__PREAMBLE__", PREAMBLE, "preamble"))
    assert rc == 0, f"Preamble failed to compile! rc={rc}\n{out}"
    cases = build_matrix_cases()
    print(f"Running {len(cases)} Suite 1 (lvalue/mutability/addressability) cases...")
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
