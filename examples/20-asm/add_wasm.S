# add and popcount for wasm32 (LLVM's WebAssembly assembly).
#include "goc_asm.h"

GOC_FUNC(add)
	.functype	GOC_SYM(add) (i64, i64) -> (i64)
	local.get	0
	local.get	1
	i64.add
GOC_END(add)

GOC_FUNC(popcount)
	.functype	GOC_SYM(popcount) (i64) -> (i64)
	local.get	0
	i64.popcnt
GOC_END(popcount)
