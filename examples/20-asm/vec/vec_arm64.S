// sum(x0 = pointer, x1 = length) and add(w0, w1) for arm64.
#include "goc_asm.h"

GOC_FUNC(sum)
	mov	x2, #0
1:	cbz	x1, 2f
	ldr	x3, [x0], #8
	add	x2, x2, x3
	sub	x1, x1, #1
	b	1b
2:	mov	x0, x2
	ret
GOC_END(sum)

GOC_FUNC(add)
	add	w0, w0, w1
	ret
GOC_END(add)
