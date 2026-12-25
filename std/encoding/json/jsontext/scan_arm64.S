// The NEON part of skipPlain (scan.goc).
#include "goc_asm.h"
// func plainRun(b []const byte) int
// x0 = ptr, x1 = len; returns the index of the first byte that is '"', '\\',
// below 0x20 or above 0x7f, or the length of the 16-byte blocks checked.
GOC_FUNC(plainRun)
	movi	v16.16b, #0x20
	movi	v17.16b, #0x22
	movi	v18.16b, #0x5c
	mov	x2, x0
	add	x3, x0, x1
	sub	x4, x3, #64
	cmp	x1, #64
	b.lo	GOC_LOCAL(tail)
GOC_LOCAL(loop64):
	ldp	q0, q1, [x2]
	ldp	q2, q3, [x2, #32]
	cmgt	v4.16b, v16.16b, v0.16b
	cmeq	v5.16b, v0.16b, v17.16b
	cmeq	v0.16b, v0.16b, v18.16b
	cmgt	v6.16b, v16.16b, v1.16b
	cmeq	v7.16b, v1.16b, v17.16b
	cmeq	v1.16b, v1.16b, v18.16b
	orr	v4.16b, v4.16b, v5.16b
	orr	v6.16b, v6.16b, v7.16b
	orr	v0.16b, v0.16b, v4.16b
	orr	v1.16b, v1.16b, v6.16b
	cmgt	v4.16b, v16.16b, v2.16b
	cmeq	v5.16b, v2.16b, v17.16b
	cmeq	v2.16b, v2.16b, v18.16b
	cmgt	v6.16b, v16.16b, v3.16b
	cmeq	v7.16b, v3.16b, v17.16b
	cmeq	v3.16b, v3.16b, v18.16b
	orr	v4.16b, v4.16b, v5.16b
	orr	v6.16b, v6.16b, v7.16b
	orr	v2.16b, v2.16b, v4.16b
	orr	v3.16b, v3.16b, v6.16b
	orr	v5.16b, v0.16b, v1.16b
	orr	v6.16b, v2.16b, v3.16b
	orr	v5.16b, v5.16b, v6.16b
	umaxv	b5, v5.16b
	fmov	w5, s5
	cbnz	w5, GOC_LOCAL(tail)
	add	x2, x2, #64
	cmp	x2, x4
	b.ls	GOC_LOCAL(loop64)
GOC_LOCAL(tail):
	sub	x5, x3, x2
	cmp	x5, #16
	b.lo	GOC_LOCAL(done)
	ldr	q0, [x2]
	cmgt	v4.16b, v16.16b, v0.16b
	cmeq	v5.16b, v0.16b, v17.16b
	cmeq	v0.16b, v0.16b, v18.16b
	orr	v4.16b, v4.16b, v5.16b
	orr	v0.16b, v0.16b, v4.16b
	shrn	v0.8b, v0.8h, #4
	fmov	x5, d0
	cbnz	x5, GOC_LOCAL(found)
	add	x2, x2, #16
	b	GOC_LOCAL(tail)
GOC_LOCAL(found):
	rbit	x5, x5
	clz	x5, x5
	add	x2, x2, x5, lsr #2
GOC_LOCAL(done):
	sub	x0, x2, x0
	ret
GOC_END(plainRun)
