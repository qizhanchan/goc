// Zstandard FSE sequence decoder for arm64.
//
// func decodeSeqAsm(dst []byte, lits []const byte, in []const byte,
//                   llDT []const uint64, ofDT []const uint64,
//                   mlDT []const uint64, p *seqAsmParams) int
//
// x0 = dst.ptr, x1 = dst.len, x2 = lits.ptr, x3 = lits.len,
// x4 = in.ptr, x5 = in.len, x6 = llDT.ptr, x7 = llDT.len,
// [sp+0] = ofDT.ptr, [sp+16] = mlDT.ptr, [sp+32] = p.
// Result in x0: decoded length, -1 corrupt, -2 window/block overflow.
#include "goc_asm.h"

GOC_FUNC(decodeSeqAsm)
	sub	sp, sp, #160
	stp	x19, x20, [sp, #0]
	stp	x21, x22, [sp, #16]
	stp	x23, x24, [sp, #32]
	stp	x25, x26, [sp, #48]
	stp	x27, x28, [sp, #64]
	str	x29, [sp, #80]
	mov	x8, x6
	ldr	x9, [sp, #160]
	ldr	x10, [sp, #176]
	ldr	x19, [sp, #192]
	cmp	x5, #8
	b.lo	GOC_LOCAL(err)
	// Load metadata.
	ldr	x15, [x19, #0]
	ldr	x20, [x19, #56]
	ldr	x21, [x19, #64]
	ldr	x22, [x19, #72]
	ldr	x1, [x19, #80]		// real maxOut (x1 held padded slice len)
	ldr	x3, [x19, #88]		// real literals length
	// Bit reader init (in.len >= 8).
	sub	x17, x5, #1
	ldrb	w11, [x4, x17]
	cbz	w11, GOC_LOCAL(err)
	sub	x17, x5, #8
	ldr	x6, [x4, x17]
	mov	x5, x17
	clz	w11, w11
	sub	w7, w11, #23
	// LL table init.
	ldr	w11, [x19, #24]
	cbz	w11, GOC_LOCAL(init_ll0)
	lsl	x12, x6, x7
	add	x7, x7, x11
	neg	w11, w11
	lsr	x12, x12, x11
	ldr	x12, [x8, x12, lsl #3]
	b	GOC_LOCAL(init_ll_done)
GOC_LOCAL(init_ll0):
	mov	x12, #0
	ldr	x12, [x8]
GOC_LOCAL(init_ll_done):
	// OF table init.
	ldr	w11, [x19, #32]
	cbz	w11, GOC_LOCAL(init_of0)
	lsl	x13, x6, x7
	add	x7, x7, x11
	neg	w11, w11
	lsr	x13, x13, x11
	ldr	x13, [x9, x13, lsl #3]
	b	GOC_LOCAL(init_of_done)
GOC_LOCAL(init_of0):
	mov	x13, #0
	ldr	x13, [x9]
GOC_LOCAL(init_of_done):
	// ML table init.
	ldr	w11, [x19, #40]
	cbz	w11, GOC_LOCAL(init_ml0)
	lsl	x14, x6, x7
	add	x7, x7, x11
	neg	w11, w11
	lsr	x14, x14, x11
	ldr	x14, [x10, x14, lsl #3]
	b	GOC_LOCAL(init_ml_done)
GOC_LOCAL(init_ml0):
	mov	x14, #0
	ldr	x14, [x10]
GOC_LOCAL(init_ml_done):
	str	x19, [sp, #88]
	adr	x27, GOC_LOCAL(masktab)
	mov	x16, #0

GOC_LOCAL(loop):
	cbz	x15, GOC_LOCAL(done)
GOC_LOCAL(loop_body):
	// Fill: ensure at least 32 bits are loaded.
	cmp	x7, #32
	b.lo	GOC_LOCAL(fill1_done)
	cmp	x5, #4
	b.lo	GOC_LOCAL(fill1_slow)
	sub	x5, x5, #4
	ldr	w11, [x4, x5]
	lsl	x6, x6, #32
	orr	x6, x6, x11
	sub	x7, x7, #32
	b	GOC_LOCAL(fill1_done)
GOC_LOCAL(fill1_slow):
	lsl	w11, w5, #3
	sub	x7, x7, x11
GOC_LOCAL(fill1_loop):
	cbz	x5, GOC_LOCAL(fill1_done)
	sub	x5, x5, #1
	lsl	x6, x6, #8
	ldrb	w11, [x4, x5]
	orr	x6, x6, x11
	b	GOC_LOCAL(fill1_loop)
GOC_LOCAL(fill1_done):
	// Read offset extra bits (branchless: extra width is often >0 or 0).
	lsr	x19, x13, #32
	ubfx	x11, x13, #8, #8
	cmp	x11, #1
	cset	x26, hi
	lsl	x29, x6, x7
	add	x7, x7, x11
	neg	w24, w11
	lsr	x29, x29, x24
	mov	w24, #1
	lsl	w24, w24, w11
	sub	w24, w24, #1
	and	x29, x29, x24
	add	x19, x19, x29
	// Read match-length extra bits.
	lsr	x17, x14, #32
	ubfx	x11, x14, #8, #8
	cbz	w11, GOC_LOCAL(ml_done)
	lsl	x29, x6, x7
	add	x7, x7, x11
	neg	w11, w11
	lsr	x29, x29, x11
	add	x17, x17, x29
GOC_LOCAL(ml_done):
	// Read literal-length extra bits.
	lsr	x24, x12, #32
	ubfx	x11, x12, #8, #8
	cbz	w11, GOC_LOCAL(ll_done)
	lsl	x29, x6, x7
	add	x7, x7, x11
	neg	w11, w11
	lsr	x29, x29, x11
	add	x24, x24, x29
GOC_LOCAL(ll_done):
	mov	x11, x24
	// Repeat offset adjustment: branchless for the common raw codes 0/1,
	// rare slow path for raw 2/3 and corruption.
	cmp	x11, #0
	csinc	x23, x19, x19, ne	// ll == 0 shifts repeat code by one
	// Slow path only when repeat code >= 2.
	cmp	x26, #0
	ccmp	x23, #2, #0, eq
	b.hs	GOC_LOCAL(repeat_slow)
	cmp	x23, #0
	csel	x25, x20, x21, eq	// repeat offset / rep0
	csel	x29, x21, x20, eq	// repeat rep1
	mov	x23, x22		// repeat rep2 unchanged
	cmp	x26, #0
	csel	x23, x21, x23, ne	// final rep2
	csel	x29, x20, x29, ne	// final rep1
	csel	x25, x19, x25, ne	// final rep0 / offset
	mov	x20, x25
	mov	x21, x29
	mov	x22, x23
	mov	x19, x25
GOC_LOCAL(off_done):
	// Validate ll and destination room. Match baselines are >=3 and the
	// room check also caps match length at maxBlockOut <= maxMatchLen.
	cmp	x11, x3
	b.hi	GOC_LOCAL(err)
	add	x29, x16, x11
	add	x29, x29, x17
	cmp	x29, x1
	b.hi	GOC_LOCAL(err_win1)
	// Copy literals. Fast path: 16-byte over-copy works for ll <= 16 when
	// the literal slice and destination both have 16 bytes of headroom.
	cmp	x11, #16
	b.hi	GOC_LOCAL(lit_long)
	ldr	q0, [x2]
	str	q0, [x0, x16]
	add	x2, x2, x11
	sub	x3, x3, x11
	add	x16, x16, x11
GOC_LOCAL(lit_done):
	// Validate offset: mo <= dpos (dpos <= maxBlockOut <= window).
	sub	x11, x19, #1
	cmp	x11, x16
	b.hs	GOC_LOCAL(err)
	sub	x11, x16, x19
	// Fast short match copy: most matches have ml <= 16 and mo >= 8.
	cmp	x17, #16
	b.hi	GOC_LOCAL(m_other)
	cmp	x19, #8
	b.lo	GOC_LOCAL(m_other)
	cmp	x17, #8
	b.hi	GOC_LOCAL(m_9_16)
	ldr	q0, [x0, x11]
	str	q0, [x0, x16]
	add	x16, x16, x17
GOC_LOCAL(m_done):
	sub	x15, x15, #1
	cbz	x15, GOC_LOCAL(done)
	// Fill again: the extra bits may have used up the first 32, and the
	// state transitions take up to 26 more.
	cmp	x7, #32
	b.lo	GOC_LOCAL(fill2_done)
	cmp	x5, #4
	b.lo	GOC_LOCAL(fill2_slow)
	sub	x5, x5, #4
	ldr	w11, [x4, x5]
	lsl	x6, x6, #32
	orr	x6, x6, x11
	sub	x7, x7, #32
	b	GOC_LOCAL(fill2_done)
GOC_LOCAL(fill2_slow):
	lsl	w11, w5, #3
	sub	x7, x7, x11
GOC_LOCAL(fill2_loop):
	cbz	x5, GOC_LOCAL(fill2_done)
	sub	x5, x5, #1
	lsl	x6, x6, #8
	ldrb	w11, [x4, x5]
	orr	x6, x6, x11
	b	GOC_LOCAL(fill2_loop)
GOC_LOCAL(fill2_done):
	ubfx	x17, x14, #0, #8
	ubfx	x19, x13, #0, #8
	ubfx	x11, x12, #0, #8
	add	x29, x11, x17
	add	x29, x29, x19
	cbz	x29, GOC_LOCAL(tr_zero)
	lsl	x11, x6, x7
	add	x7, x7, x29
	neg	w29, w29
	add	w29, w29, #64
	lsr	x11, x11, x29
	// LL transition.
	add	x29, x19, x17
	lsr	x29, x11, x29
	ubfx	x24, x12, #16, #16
	add	x24, x24, x29
	ldr	x12, [x8, x24, lsl #3]
	// ML transition.
	lsr	x29, x11, x19
	ldrh	w24, [x27, x17, lsl #1]
	and	x29, x29, x24
	ubfx	x24, x14, #16, #16
	add	x24, x24, x29
	ldr	x14, [x10, x24, lsl #3]
	// OF transition.
	ldrh	w24, [x27, x19, lsl #1]
	and	x29, x11, x24
	ubfx	x24, x13, #16, #16
	add	x24, x24, x29
	ldr	x13, [x9, x24, lsl #3]
	b	GOC_LOCAL(loop)
GOC_LOCAL(tr_zero):
	ubfx	x29, x12, #16, #16
	ldr	x12, [x8, x29, lsl #3]
	ubfx	x29, x14, #16, #16
	ldr	x14, [x10, x29, lsl #3]
	ubfx	x29, x13, #16, #16
	ldr	x13, [x9, x29, lsl #3]
	b	GOC_LOCAL(loop_body)

GOC_LOCAL(done):
	cbnz	x5, GOC_LOCAL(err)
	cmp	x7, #64
	b.ne	GOC_LOCAL(err)
	add	x29, x16, x3
	cmp	x29, x1
	b.hi	GOC_LOCAL(err_win)
	mov	x11, x3
GOC_LOCAL(tr_lit_16):
	cmp	x11, #16
	b.lo	GOC_LOCAL(tr_lit_8)
	ldr	q0, [x2]
	str	q0, [x0, x16]
	add	x2, x2, #16
	add	x16, x16, #16
	sub	x11, x11, #16
	b	GOC_LOCAL(tr_lit_16)
GOC_LOCAL(tr_lit_8):
	cmp	x11, #8
	b.lo	GOC_LOCAL(tr_lit_1)
	ldr	x29, [x2]
	str	x29, [x0, x16]
	add	x2, x2, #8
	add	x16, x16, #8
	sub	x11, x11, #8
GOC_LOCAL(tr_lit_1):
	cbz	x11, GOC_LOCAL(tr_lit_done)
GOC_LOCAL(tr_lit_1_loop):
	ldrb	w29, [x2]
	strb	w29, [x0, x16]
	add	x2, x2, #1
	add	x16, x16, #1
	sub	x11, x11, #1
	cbnz	x11, GOC_LOCAL(tr_lit_1_loop)
GOC_LOCAL(tr_lit_done):
	ldr	x19, [sp, #88]
	str	x20, [x19, #56]
	str	x21, [x19, #64]
	str	x22, [x19, #72]
	mov	x0, x16
	b	GOC_LOCAL(return)
GOC_LOCAL(lit_no_fast):
	cbz	x11, GOC_LOCAL(lit_done)
	cmp	x11, #1
	b.ne	GOC_LOCAL(lit_exact)
	ldrb	w29, [x2]
	strb	w29, [x0, x16]
	add	x2, x2, #1
	sub	x3, x3, #1
	add	x16, x16, #1
	b	GOC_LOCAL(lit_done)
GOC_LOCAL(lit_exact):
	str	x17, [sp, #104]
	mov	x17, x11
GOC_LOCAL(lit_exact_loop):
	cbz	x17, GOC_LOCAL(lit_exact_done)
	ldrb	w29, [x2]
	strb	w29, [x0, x16]
	add	x2, x2, #1
	add	x16, x16, #1
	sub	x17, x17, #1
	b	GOC_LOCAL(lit_exact_loop)
GOC_LOCAL(lit_exact_done):
	ldr	x17, [sp, #104]
	sub	x3, x3, x11
	b	GOC_LOCAL(lit_done)
GOC_LOCAL(lit_long):
	str	x17, [sp, #104]
	mov	x17, x11
GOC_LOCAL(lit_long_loop):
	cmp	x17, #16
	b.lo	GOC_LOCAL(lit_long_tail)
	ldr	q0, [x2]
	str	q0, [x0, x16]
	add	x2, x2, #16
	add	x16, x16, #16
	sub	x17, x17, #16
	b	GOC_LOCAL(lit_long_loop)
GOC_LOCAL(lit_long_tail):
	cbz	x17, GOC_LOCAL(lit_long_done)
	ldrb	w29, [x2]
	strb	w29, [x0, x16]
	add	x2, x2, #1
	add	x16, x16, #1
	sub	x17, x17, #1
	b	GOC_LOCAL(lit_long_tail)
GOC_LOCAL(lit_long_done):
	ldr	x17, [sp, #104]
	sub	x3, x3, x11
	b	GOC_LOCAL(lit_done)
GOC_LOCAL(m_9_16):
	cmp	x19, #16
	b.hs	GOC_LOCAL(m_q16)
	ldr	x29, [x0, x11]
	str	x29, [x0, x16]
	add	x11, x11, #8
	ldr	x29, [x0, x11]
	add	x11, x16, #8
	str	x29, [x0, x11]
	add	x16, x16, x17
	b	GOC_LOCAL(m_done)
GOC_LOCAL(m_q16):
	ldr	q0, [x0, x11]
	str	q0, [x0, x16]
	add	x16, x16, x17
	b	GOC_LOCAL(m_done)
GOC_LOCAL(m_other):
	cmp	x19, x17
	b.hs	GOC_LOCAL(m_nonoverlap)
	// Overlapping match: remember end and use fast expansion when room.
	add	x29, x16, x17
	str	x29, [sp, #112]
	mov	x11, x16
	cmp	x19, #8
	b.hs	GOC_LOCAL(m_exp_loop)
	sub	x29, x11, x19
	ldr	d0, [x0, x29]
	str	d0, [x0, x11]
	add	x11, x11, x19
	sub	x17, x17, x19
	add	x19, x19, x19
	cmp	x19, #8
	b.hs	GOC_LOCAL(m_exp_loop)
	cmp	x17, #1
	b.lt	GOC_LOCAL(m_exp_done)
	sub	x29, x11, x19
	ldr	d0, [x0, x29]
	str	d0, [x0, x11]
	add	x11, x11, x19
	sub	x17, x17, x19
	add	x19, x19, x19
	cmp	x19, #8
	b.hs	GOC_LOCAL(m_exp_loop)
	cmp	x17, #1
	b.lt	GOC_LOCAL(m_exp_done)
	sub	x29, x11, x19
	ldr	d0, [x0, x29]
	str	d0, [x0, x11]
	add	x11, x11, x19
	sub	x17, x17, x19
	add	x19, x19, x19
GOC_LOCAL(m_exp_loop):
	cmp	x17, #1
	b.lt	GOC_LOCAL(m_exp_done)
	sub	x29, x11, x19
	ldr	d0, [x0, x29]
	str	d0, [x0, x11]
	add	x11, x11, #8
	sub	x17, x17, #8
	b	GOC_LOCAL(m_exp_loop)
GOC_LOCAL(m_exp_done):
	ldr	x16, [sp, #112]
	b	GOC_LOCAL(m_done)
GOC_LOCAL(m_nonoverlap):
	// Exact non-overlapping copy in 16/8/1 byte chunks.
GOC_LOCAL(m_no_16):
	cmp	x17, #16
	b.lo	GOC_LOCAL(m_no_8)
	ldr	q0, [x0, x11]
	str	q0, [x0, x16]
	add	x11, x11, #16
	add	x16, x16, #16
	sub	x17, x17, #16
	b	GOC_LOCAL(m_no_16)
GOC_LOCAL(m_no_8):
	cmp	x17, #8
	b.lo	GOC_LOCAL(m_no_1)
	ldr	x29, [x0, x11]
	str	x29, [x0, x16]
	add	x11, x11, #8
	add	x16, x16, #8
	sub	x17, x17, #8
GOC_LOCAL(m_no_1):
	cbz	x17, GOC_LOCAL(m_done)
GOC_LOCAL(m_no_1_loop):
	ldrb	w29, [x0, x11]
	strb	w29, [x0, x16]
	add	x11, x11, #1
	add	x16, x16, #1
	sub	x17, x17, #1
	cbnz	x17, GOC_LOCAL(m_no_1_loop)
	b	GOC_LOCAL(m_done)
GOC_LOCAL(repeat_slow):
	cmp	x23, #2
	b.ne	GOC_LOCAL(repeat_raw3)
	mov	x25, x22
	b	GOC_LOCAL(repeat_apply)
GOC_LOCAL(repeat_raw3):
	cmp	x23, #3
	b.ne	GOC_LOCAL(err)
	sub	x25, x20, #1
GOC_LOCAL(repeat_apply):
	cmp	x25, #1
	b.lt	GOC_LOCAL(err)
	mov	x22, x21
	mov	x21, x20
	mov	x20, x25
	mov	x19, x25
	b	GOC_LOCAL(off_done)
GOC_LOCAL(err):
	mov	x0, #-1
	b	GOC_LOCAL(return)
GOC_LOCAL(err_win1):
	mov	x0, #-2
	b	GOC_LOCAL(return)
GOC_LOCAL(err_win):
	mov	x0, #-2
GOC_LOCAL(return):
	ldr	x29, [sp, #80]
	ldp	x27, x28, [sp, #64]
	ldp	x25, x26, [sp, #48]
	ldp	x23, x24, [sp, #32]
	ldp	x21, x22, [sp, #16]
	ldp	x19, x20, [sp, #0]
	add	sp, sp, #160
	ret
GOC_END(decodeSeqAsm)

	.p2align 1
GOC_LOCAL(masktab):
	.hword	0, 1, 3, 7, 15, 31, 63, 127, 255, 511, 1023, 2047, 4095, 8191, 16383, 32767
