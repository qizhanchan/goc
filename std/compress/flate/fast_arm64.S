// Match length helpers for arm64 (fast.goc).
//
// func matchLenLimited(s, t int, src []const byte) int32
// func matchLenLong(s, t int, src []const byte) int32
// func matchLenPtrArm(pa, pb unsafe.Ptr[byte], limit int) int
// x0 = s, x1 = t, x2 = src.ptr, x3 = src.len; result in w0.
// The caller guarantees 0 <= t < s < src.len.
#include "goc_asm.h"

GOC_FUNC(matchLenPtrArm)
	mov	x4, x2			// limit
	mov	x8, x0			// a
	mov	x9, x1			// b
	mov	x0, #0
	cmp	x4, #8
	b.lt	GOC_LOCAL(mlp_tail)
	ldr	x11, [x8]
	ldr	x13, [x9]
	cmp	x11, x13
	b.ne	GOC_LOCAL(mlp_diff0)
	mov	x0, #8
GOC_LOCAL(mlp_loop16):
	add	x10, x0, #16
	cmp	x10, x4
	b.gt	GOC_LOCAL(mlp_loop8)
	add	x16, x8, x0
	add	x17, x9, x0
	ldp	x11, x12, [x16]
	ldp	x13, x14, [x17]
	eor	x11, x11, x13
	eor	x12, x12, x14
	orr	x15, x11, x12
	cbnz	x15, GOC_LOCAL(mlp_diff16)
	mov	x0, x10
	b	GOC_LOCAL(mlp_loop16)
GOC_LOCAL(mlp_diff0):
	eor	x11, x11, x13
	b	GOC_LOCAL(mlp_diff_x11)
GOC_LOCAL(mlp_diff16):
	cbz	x11, GOC_LOCAL(mlp_diff_hi)
GOC_LOCAL(mlp_diff_x11):
	rbit	x11, x11
	clz	x11, x11
	add	x0, x0, x11, lsr #3
	ret
GOC_LOCAL(mlp_diff_hi):
	rbit	x12, x12
	clz	x12, x12
	add	x0, x0, #8
	add	x0, x0, x12, lsr #3
	ret
GOC_LOCAL(mlp_loop8):
	add	x10, x0, #8
	cmp	x10, x4
	b.gt	GOC_LOCAL(mlp_tail)
	ldr	x11, [x8, x0]
	ldr	x13, [x9, x0]
	cmp	x11, x13
	b.eq	GOC_LOCAL(mlp_advance8)
	eor	x11, x11, x13
	rbit	x11, x11
	clz	x11, x11
	add	x0, x0, x11, lsr #3
	ret
GOC_LOCAL(mlp_advance8):
	mov	x0, x10
GOC_LOCAL(mlp_tail):
	cmp	x0, x4
	b.ge	GOC_LOCAL(mlp_done)
GOC_LOCAL(mlp_tail_loop):
	ldrb	w11, [x8, x0]
	ldrb	w13, [x9, x0]
	cmp	w11, w13
	b.ne	GOC_LOCAL(mlp_done)
	add	x0, x0, #1
	cmp	x0, x4
	b.lt	GOC_LOCAL(mlp_tail_loop)
GOC_LOCAL(mlp_done):
	ret
GOC_END(matchLenPtrArm)

GOC_FUNC(matchLenLimited)
	add	x4, x0, #254
	cmp	x4, x3
	csel	x4, x4, x3, lt		// limit = min(s+254, len) - s
	sub	x4, x4, x0
	add	x8, x2, x0		// a = src + s
	add	x9, x2, x1		// b = src + t
	mov	x0, #0
	cmp	x4, #8
	b.lt	GOC_LOCAL(mll_tail)
	ldr	x11, [x8]
	ldr	x13, [x9]
	cmp	x11, x13
	b.ne	GOC_LOCAL(mll_diff0)
	mov	x0, #8
GOC_LOCAL(mll_loop16):
	add	x10, x0, #16
	cmp	x10, x4
	b.gt	GOC_LOCAL(mll_loop8)
	add	x16, x8, x0
	add	x17, x9, x0
	ldp	x11, x12, [x16]
	ldp	x13, x14, [x17]
	eor	x11, x11, x13
	eor	x12, x12, x14
	orr	x15, x11, x12
	cbnz	x15, GOC_LOCAL(mll_diff16)
	mov	x0, x10
	b	GOC_LOCAL(mll_loop16)
GOC_LOCAL(mll_diff0):
	eor	x11, x11, x13
	b	GOC_LOCAL(mll_diff_x11)
GOC_LOCAL(mll_diff16):
	cbz	x11, GOC_LOCAL(mll_diff_hi)
GOC_LOCAL(mll_diff_x11):
	rbit	x11, x11
	clz	x11, x11
	add	x0, x0, x11, lsr #3
	ret
GOC_LOCAL(mll_diff_hi):
	rbit	x12, x12
	clz	x12, x12
	add	x0, x0, #8
	add	x0, x0, x12, lsr #3
	ret
GOC_LOCAL(mll_loop8):
	add	x10, x0, #8
	cmp	x10, x4
	b.gt	GOC_LOCAL(mll_tail)
	ldr	x11, [x8, x0]
	ldr	x13, [x9, x0]
	cmp	x11, x13
	b.eq	GOC_LOCAL(mll_advance8)
	eor	x11, x11, x13
	rbit	x11, x11
	clz	x11, x11
	add	x0, x0, x11, lsr #3
	ret
GOC_LOCAL(mll_advance8):
	mov	x0, x10
GOC_LOCAL(mll_tail):
	cmp	x0, x4
	b.ge	GOC_LOCAL(mll_done)
GOC_LOCAL(mll_tail_loop):
	ldrb	w11, [x8, x0]
	ldrb	w13, [x9, x0]
	cmp	w11, w13
	b.ne	GOC_LOCAL(mll_done)
	add	x0, x0, #1
	cmp	x0, x4
	b.lt	GOC_LOCAL(mll_tail_loop)
GOC_LOCAL(mll_done):
	ret
GOC_END(matchLenLimited)

GOC_FUNC(matchLenLong)
	sub	x4, x3, x0		// limit = len(src) - s
	add	x8, x2, x0
	add	x9, x2, x1
	mov	x0, #0
	cmp	x4, #8
	b.lt	GOC_LOCAL(mln_tail)
	ldr	x11, [x8]
	ldr	x13, [x9]
	cmp	x11, x13
	b.ne	GOC_LOCAL(mln_diff0)
	mov	x0, #8
GOC_LOCAL(mln_loop16):
	add	x10, x0, #16
	cmp	x10, x4
	b.gt	GOC_LOCAL(mln_loop8)
	add	x16, x8, x0
	add	x17, x9, x0
	ldp	x11, x12, [x16]
	ldp	x13, x14, [x17]
	eor	x11, x11, x13
	eor	x12, x12, x14
	orr	x15, x11, x12
	cbnz	x15, GOC_LOCAL(mln_diff16)
	mov	x0, x10
	b	GOC_LOCAL(mln_loop16)
GOC_LOCAL(mln_diff0):
	eor	x11, x11, x13
	b	GOC_LOCAL(mln_diff_x11)
GOC_LOCAL(mln_diff16):
	cbz	x11, GOC_LOCAL(mln_diff_hi)
GOC_LOCAL(mln_diff_x11):
	rbit	x11, x11
	clz	x11, x11
	add	x0, x0, x11, lsr #3
	ret
GOC_LOCAL(mln_diff_hi):
	rbit	x12, x12
	clz	x12, x12
	add	x0, x0, #8
	add	x0, x0, x12, lsr #3
	ret
GOC_LOCAL(mln_loop8):
	add	x10, x0, #8
	cmp	x10, x4
	b.gt	GOC_LOCAL(mln_tail)
	ldr	x11, [x8, x0]
	ldr	x13, [x9, x0]
	cmp	x11, x13
	b.eq	GOC_LOCAL(mln_advance8)
	eor	x11, x11, x13
	rbit	x11, x11
	clz	x11, x11
	add	x0, x0, x11, lsr #3
	ret
GOC_LOCAL(mln_advance8):
	mov	x0, x10
GOC_LOCAL(mln_tail):
	cmp	x0, x4
	b.ge	GOC_LOCAL(mln_done)
GOC_LOCAL(mln_tail_loop):
	ldrb	w11, [x8, x0]
	ldrb	w13, [x9, x0]
	cmp	w11, w13
	b.ne	GOC_LOCAL(mln_done)
	add	x0, x0, #1
	cmp	x0, x4
	b.lt	GOC_LOCAL(mln_tail_loop)
GOC_LOCAL(mln_done):
	ret
GOC_END(matchLenLong)
