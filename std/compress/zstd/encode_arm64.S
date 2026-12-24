// FSE sequence bitstream packing for arm64.
//
// func encodeSeqBitsAsm(out []byte, seqs []const encSeq,
//   llTT []const symbolTransform, llST []const uint16,
//   ofTT []const symbolTransform, ofST []const uint16,
//   mlTT []const symbolTransform, mlST []const uint16,
//   logs uint64) int
//
// x0/x1 out, x2/x3 seqs, x4/x5 llTT, x6/x7 llST.
// Stack: ofTT.ptr +0, ofTT.len +8, ofST.ptr +16, ofST.len +24,
//        mlTT.ptr +32, mlTT.len +40, mlST.ptr +48, mlST.len +56,
//        logs +64.
#include "goc_asm.h"

GOC_FUNC(encodeSeqBitsAsm)
	sub	sp, sp, #128
	stp	x19, x20, [sp, #0]
	stp	x21, x22, [sp, #16]
	stp	x23, x24, [sp, #32]
	stp	x25, x26, [sp, #48]
	stp	x27, x28, [sp, #64]
	str	x29, [sp, #80]
	mov	x5, x6			// llST pointer (x6/x7 are stack args next)
	ldr	x6, [sp, #128]		// ofTT
	ldr	x7, [sp, #144]		// ofST
	ldr	x8, [sp, #160]		// mlTT
	ldr	x9, [sp, #176]		// mlST
	ldr	x19, [sp, #192]		// logs
	str	x19, [sp, #88]
	cbz	x3, GOC_LOCAL(ret_zero)
	// x16 = &seqs[n-1]
	sub	x17, x3, #1
	lsl	x17, x17, #4
	add	x16, x2, x17
	mov	x10, #0			// container
	mov	x11, #0			// nbits
	mov	x12, #0			// outPos

	// Initial LL state and litLen extra bits.
	ldrb	w17, [x16, #12]
	add	x21, x4, x17, lsl #3
	add	x21, x21, x17, lsl #2
	ldr	w22, [x21, #0]
	ldr	w23, [x21, #4]
	ldrb	w24, [x21, #8]
	mov	w20, #32768
	add	w20, w20, w22
	lsr	w20, w20, #16
	lsl	w21, w20, #16
	sub	w21, w21, w22
	asr	w21, w21, w20
	add	w21, w21, w23
	sxtw	x21, w21
	ldrh	w15, [x5, x21, lsl #1]
	ldr	w17, [x16, #0]
	mov	w21, #1
	lsl	w21, w21, w24
	sub	w21, w21, #1
	and	x17, x17, x21
	lsl	x17, x17, x11
	orr	x10, x10, x17
	add	x11, x11, x24

	// Initial ML state and matchLen extra bits.
	ldrb	w17, [x16, #13]
	add	x21, x8, x17, lsl #3
	add	x21, x21, x17, lsl #2
	ldr	w22, [x21, #0]
	ldr	w23, [x21, #4]
	ldrb	w24, [x21, #8]
	mov	w20, #32768
	add	w20, w20, w22
	lsr	w20, w20, #16
	lsl	w21, w20, #16
	sub	w21, w21, w22
	asr	w21, w21, w20
	add	w21, w21, w23
	sxtw	x21, w21
	ldrh	w14, [x9, x21, lsl #1]
	ldr	w17, [x16, #4]
	mov	w21, #1
	lsl	w21, w21, w24
	sub	w21, w21, #1
	and	x17, x17, x21
	lsl	x17, x17, x11
	orr	x10, x10, x17
	add	x11, x11, x24

	cmp	x11, #32
	b.lo	GOC_LOCAL(init_noflush)
	str	w10, [x0, x12]
	add	x12, x12, #4
	sub	x11, x11, #32
	lsr	x10, x10, #32
GOC_LOCAL(init_noflush):
	// Initial OF state and offset extra bits.
	ldrb	w17, [x16, #14]
	add	x21, x6, x17, lsl #3
	add	x21, x21, x17, lsl #2
	ldr	w22, [x21, #0]
	ldr	w23, [x21, #4]
	ldrb	w24, [x21, #8]
	mov	w20, #32768
	add	w20, w20, w22
	lsr	w20, w20, #16
	lsl	w21, w20, #16
	sub	w21, w21, w22
	asr	w21, w21, w20
	add	w21, w21, w23
	sxtw	x21, w21
	ldrh	w13, [x7, x21, lsl #1]
	ldr	w17, [x16, #8]
	mov	w21, #1
	lsl	w21, w21, w24
	sub	w21, w21, #1
	and	x17, x17, x21
	lsl	x17, x17, x11
	orr	x10, x10, x17
	add	x11, x11, x24

	sub	x16, x16, #16
	sub	x3, x3, #1
	cbz	x3, GOC_LOCAL(finish)

GOC_LOCAL(loop):
	// Flush before state transitions if needed.
	cmp	x11, #32
	b.lo	GOC_LOCAL(nofl0)
	str	w10, [x0, x12]
	add	x12, x12, #4
	sub	x11, x11, #32
	lsr	x10, x10, #32
GOC_LOCAL(nofl0):
	// OF state transition + offset extras.
	ldrb	w17, [x16, #14]
	add	x21, x6, x17, lsl #3
	add	x21, x21, x17, lsl #2
	ldr	w22, [x21, #0]
	ldr	w23, [x21, #4]
	ldrb	w24, [x21, #8]
	add	w20, w13, w22
	lsr	w20, w20, #16
	and	w21, w20, #15
	lsr	w25, w13, w21
	add	w25, w25, w23
	mov	w21, #1
	lsl	w21, w21, w20
	sub	w21, w21, #1
	and	x21, x13, x21
	lsl	x21, x21, x11
	orr	x10, x10, x21
	add	x11, x11, x20
	sxtw	x25, w25
	ldrh	w13, [x7, x25, lsl #1]
	ldr	w17, [x16, #8]
	mov	w21, #1
	lsl	w21, w21, w24
	sub	w21, w21, #1
	and	x25, x17, x21
	mov	x26, x24

	// ML state transition + matchLen extras.
	ldrb	w17, [x16, #13]
	add	x21, x8, x17, lsl #3
	add	x21, x21, x17, lsl #2
	ldr	w22, [x21, #0]
	ldr	w23, [x21, #4]
	ldrb	w24, [x21, #8]
	add	w20, w14, w22
	lsr	w20, w20, #16
	and	w21, w20, #15
	lsr	x27, x14, x21
	add	w27, w27, w23
	mov	w21, #1
	lsl	w21, w21, w20
	sub	w21, w21, #1
	and	x21, x14, x21
	lsl	x21, x21, x11
	orr	x10, x10, x21
	add	x11, x11, x20
	sxtw	x27, w27
	ldrh	w14, [x9, x27, lsl #1]
	ldr	w17, [x16, #4]
	mov	w21, #1
	lsl	w21, w21, w24
	sub	w21, w21, #1
	and	x17, x17, x21
	lsl	x25, x25, x24
	orr	x25, x25, x17
	add	x26, x26, x24

	// LL state transition + litLen extras.
	ldrb	w17, [x16, #12]
	add	x21, x4, x17, lsl #3
	add	x21, x21, x17, lsl #2
	ldr	w22, [x21, #0]
	ldr	w23, [x21, #4]
	ldrb	w24, [x21, #8]
	add	w20, w15, w22
	lsr	w20, w20, #16
	and	w21, w20, #15
	lsr	x27, x15, x21
	add	w27, w27, w23
	mov	w21, #1
	lsl	w21, w21, w20
	sub	w21, w21, #1
	and	x21, x15, x21
	lsl	x21, x21, x11
	orr	x10, x10, x21
	add	x11, x11, x20
	sxtw	x28, w27
	ldrh	w15, [x5, x28, lsl #1]
	ldr	w17, [x16, #0]
	mov	w21, #1
	lsl	w21, w21, w24
	sub	w21, w21, #1
	and	x17, x17, x21
	lsl	x25, x25, x24
	orr	x25, x25, x17
	add	x26, x26, x24

	// Flush before extra bits.
	cmp	x11, #32
	b.lo	GOC_LOCAL(nofl1)
	str	w10, [x0, x12]
	add	x12, x12, #4
	sub	x11, x11, #32
	lsr	x10, x10, #32
GOC_LOCAL(nofl1):
	cmp	x26, #31
	b.gt	GOC_LOCAL(bigextra)
	mov	w21, #1
	lsl	w21, w21, w26
	sub	w21, w21, #1
	and	x25, x25, x21
	lsl	x25, x25, x11
	orr	x10, x10, x25
	add	x11, x11, x26
	b	GOC_LOCAL(loop_next)
GOC_LOCAL(bigextra):
	mov	w21, w25
	lsl	x21, x21, x11
	orr	x10, x10, x21
	add	x11, x11, #32
	str	w10, [x0, x12]
	add	x12, x12, #4
	sub	x11, x11, #32
	lsr	x10, x10, #32
	sub	w26, w26, #32
	cbz	w26, GOC_LOCAL(loop_next)
	lsr	x25, x25, #32
	mov	w21, #1
	lsl	w21, w21, w26
	sub	w21, w21, #1
	and	x25, x25, x21
	lsl	x25, x25, x11
	orr	x10, x10, x25
	add	x11, x11, x26
GOC_LOCAL(loop_next):
	sub	x16, x16, #16
	sub	x3, x3, #1
	cbnz	x3, GOC_LOCAL(loop)

GOC_LOCAL(finish):
	// Flush and write the three final states (ml, of, ll).
	ldr	x19, [sp, #88]		// logs: ll | of<<8 | ml<<16
	cmp	x11, #32
	b.lo	GOC_LOCAL(fin_nofl0)
	str	w10, [x0, x12]
	add	x12, x12, #4
	sub	x11, x11, #32
	lsr	x10, x10, #32
GOC_LOCAL(fin_nofl0):
	lsr	w24, w19, #16
	and	w24, w24, #255		// mlLog
	mov	w21, #1
	lsl	w21, w21, w24
	sub	w21, w21, #1
	and	x14, x14, x21
	lsl	x14, x14, x11
	orr	x10, x10, x14
	add	x11, x11, x24
	cmp	x11, #32
	b.lo	GOC_LOCAL(fin_nofl1)
	str	w10, [x0, x12]
	add	x12, x12, #4
	sub	x11, x11, #32
	lsr	x10, x10, #32
GOC_LOCAL(fin_nofl1):
	lsr	w24, w19, #8
	and	w24, w24, #255		// ofLog
	mov	w21, #1
	lsl	w21, w21, w24
	sub	w21, w21, #1
	and	x13, x13, x21
	lsl	x13, x13, x11
	orr	x10, x10, x13
	add	x11, x11, x24
	cmp	x11, #32
	b.lo	GOC_LOCAL(fin_nofl2)
	str	w10, [x0, x12]
	add	x12, x12, #4
	sub	x11, x11, #32
	lsr	x10, x10, #32
GOC_LOCAL(fin_nofl2):
	and	w24, w19, #255		// llLog
	mov	w21, #1
	lsl	w21, w21, w24
	sub	w21, w21, #1
	and	x15, x15, x21
	lsl	x15, x15, x11
	orr	x10, x10, x15
	add	x11, x11, x24
	// End mark and align.
	mov	x21, #1
	lsl	x21, x21, x11
	orr	x10, x10, x21
	add	x11, x11, #1
	add	x21, x11, #7
	lsr	x21, x21, #3
GOC_LOCAL(wr_loop):
	cbz	x21, GOC_LOCAL(wr_done)
	strb	w10, [x0, x12]
	add	x12, x12, #1
	lsr	x10, x10, #8
	sub	x21, x21, #1
	b	GOC_LOCAL(wr_loop)
GOC_LOCAL(wr_done):
	mov	x0, x12
	b	GOC_LOCAL(return)
GOC_LOCAL(ret_zero):
	mov	x0, #0
GOC_LOCAL(return):
	ldr	x29, [sp, #80]
	ldp	x27, x28, [sp, #64]
	ldp	x25, x26, [sp, #48]
	ldp	x23, x24, [sp, #32]
	ldp	x21, x22, [sp, #16]
	ldp	x19, x20, [sp, #0]
	add	sp, sp, #128
	ret
GOC_END(encodeSeqBitsAsm)

// func matchLenAtAsm(buf []const byte, a int, b int, limit int) int
// x0 = buf.ptr, x1 = buf.len, x2 = a, x3 = b, x4 = limit; result in x0.
GOC_FUNC(matchLenAtAsm)
	mov	x5, x0
	mov	x6, #0
GOC_LOCAL(ml_loop):
	add	x7, x2, x6
	sub	x8, x4, x7
	cmp	x8, #8
	b.lo	GOC_LOCAL(ml_tail)
	ldr	x9, [x5, x7]
	add	x10, x3, x6
	ldr	x10, [x5, x10]
	eor	x9, x9, x10
	cbnz	x9, GOC_LOCAL(ml_diff)
	add	x6, x6, #8
	b	GOC_LOCAL(ml_loop)
GOC_LOCAL(ml_diff):
	rbit	x9, x9
	clz	x9, x9
	lsr	x9, x9, #3
	add	x0, x6, x9
	ret
GOC_LOCAL(ml_tail):
	add	x7, x2, x6
	cmp	x7, x4
	b.hs	GOC_LOCAL(ml_done)
	ldrb	w9, [x5, x7]
	add	x10, x3, x6
	ldrb	w10, [x5, x10]
	cmp	w9, w10
	b.ne	GOC_LOCAL(ml_done)
	add	x6, x6, #1
	b	GOC_LOCAL(ml_tail)
GOC_LOCAL(ml_done):
	mov	x0, x6
	ret
GOC_END(matchLenAtAsm)
