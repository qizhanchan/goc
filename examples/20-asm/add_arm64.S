// add and popcount for arm64 (AAPCS64: arguments in x0, x1).
#include "goc_asm.h"

GOC_FUNC(add)
	add	x0, x0, x1
	ret
GOC_END(add)

GOC_FUNC(popcount)
	fmov	d0, x0
	cnt	v0.8b, v0.8b
	addv	b0, v0.8b
	fmov	x0, d0
	ret
GOC_END(popcount)
