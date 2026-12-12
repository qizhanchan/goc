# sum(pointer, length) and add for wasm32: a slice is a pointer and a
# 32-bit size_t (docs/spec 30 3.2, 33 3.4).
#include "goc_asm.h"

GOC_FUNC(sum)
	.functype	GOC_SYM(sum) (i32, i32) -> (i64)
	.local	i64
	block
	loop
	local.get	1
	i32.eqz
	br_if	1
	local.get	2
	local.get	0
	i64.load	0
	i64.add
	local.set	2
	local.get	0
	i32.const	8
	i32.add
	local.set	0
	local.get	1
	i32.const	1
	i32.sub
	local.set	1
	br	0
	end_loop
	end_block
	local.get	2
GOC_END(sum)

GOC_FUNC(add)
	.functype	GOC_SYM(add) (i32, i32) -> (i32)
	local.get	0
	local.get	1
	i32.add
GOC_END(add)
