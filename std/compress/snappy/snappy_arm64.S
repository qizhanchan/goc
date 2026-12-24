// Snappy block decoder for arm64.
//
// func decodeBlock(dst []byte, src []const byte) int
// x0 = dst.ptr, x1 = dst.len, x2 = src.ptr, x3 = src.len; result in x0.
//
// The fast loop processes up to 16 tags per bounds-check batch. The batch
// guard requires 16*64 = 1024 bytes of src and 16*80 = 1280 bytes of dst:
// one fast tag reads at most 65 src bytes and writes at most 74 dst bytes
// (a 60-byte literal read in 16-byte chunks, or a 64-byte overlapping
// copy plus at most 10 bytes of overrun). While inside the batch there are
// no source/destination remaining checks per tag; near either end, or for
// a literal other than the one-byte tag 0, a legacy copy4, or a copy2 that
// needs the exact slow path, the slow loop handles one tag with full bounds
// checks and exact copies, then tries the fast loop again. Tag 0 (one-byte
// literal) and copy1 (the common cases) are specialized; copy1 lengths of
// 4..8 use a single 8-byte copy.
#include "goc_asm.h"

// Register use (all caller-saved):
//	x4  op (current dst write pointer)
//	x5  ip (current src read pointer)
//	x6  dst_base
//	x7  dst_end
//	x8  src_base
//	x9  src_end
//	x10 fast src batch limit = src_end - 1024
//	x11 fast dst batch limit = dst_end - 1280
//	w14 tags left in the current fast batch
//	x12 tag byte
//	x13..x17 scratch (length, offset, header end, prev, etc.)
//	q0..q3 vector scratch for 16-byte copies
GOC_FUNC(decodeBlock)
	mov	x6, x0
	add	x7, x0, x1
	mov	x8, x2
	add	x9, x2, x3
	mov	x4, x0
	mov	x5, x2
	// Limits below any address: fast_outer never enters the fast loop.
	mov	x10, #0
	mov	x11, #0
	cmp	x3, #1024
	b.lo	GOC_LOCAL(slow_loop)
	cmp	x1, #1280
	b.lo	GOC_LOCAL(slow_loop)
	sub	x10, x9, #1024
	sub	x11, x7, #1280

GOC_LOCAL(fast_outer):
	cmp	x5, x10
	b.hi	GOC_LOCAL(slow_loop)
	cmp	x4, x11
	b.hi	GOC_LOCAL(slow_loop)
	mov	w14, #16

	.p2align 4
GOC_LOCAL(fast_tag):
	// Load tag + next byte at once (post-increment 2 = tag+one payload
	// byte, the advance for tag-0 literal1 and copy1).
	ldrh	w12, [x5], #2
	// tag byte 0 is a one-byte literal (x = 0), the most common literal.
	tst	w12, #0xff
	b.eq	GOC_LOCAL(fast_lit1)
	// Dispatch on tag & 3: 1 copy1 is the common case and falls through.
	and	w13, w12, #3
	cmp	w13, #1
	b.ne	GOC_LOCAL(fast_not_copy1)

GOC_LOCAL(fast_copy1):
	lsr	w15, w12, #8		// next byte
	ubfx	w17, w12, #5, #3	// tag bits 7..5 -> offset bits 10..8
	orr	w15, w15, w17, lsl #8
	ubfx	w16, w12, #2, #3	// length = 4 + ((tag >> 2) & 7)
	add	w16, w16, #4
	sub	x17, x4, x15		// prev = &dst[d-offset]
	// Valid fast copy iff offset >= 8 and prev >= dst_base.
	cmp	x15, #8
	ccmp	x17, x6, #0, hs
	b.lo	GOC_LOCAL(fast_copy_small)
	// copy1 lengths are 4..11; lengths 4..8 need only one 8-byte copy.
	cmp	w16, #8
	b.hi	GOC_LOCAL(copy1_9_16)
	ldr	x0, [x17]
	str	x0, [x4]
	add	x4, x4, x16
	// fallthrough to fast_next

GOC_LOCAL(fast_next):
	sub	w14, w14, #1
	b.ne	GOC_LOCAL(fast_tag)
	b	GOC_LOCAL(fast_outer)

GOC_LOCAL(copy1_9_16):
	ldr	x0, [x17]
	str	x0, [x4]
	ldr	x1, [x17, #8]
	str	x1, [x4, #8]
	add	x4, x4, x16
	b	GOC_LOCAL(fast_next)

GOC_LOCAL(fast_copy_small):
	// Valid copy with offset < 8, or corrupt offset 0 / offset > d.
	// x17 = prev.
	cmp	x17, x6
	b.lo	GOC_LOCAL(err_corrupt)
	cmp	x17, x4
	b.hs	GOC_LOCAL(err_corrupt)
	b	GOC_LOCAL(copy_expand)

GOC_LOCAL(fast_lit1):
	lsr	w0, w12, #8
	strb	w0, [x4], #1
	b	GOC_LOCAL(fast_next)

GOC_LOCAL(fast_not_copy1):
	cbz	w13, GOC_LOCAL(fast_slow)	// other literal lengths: exact path
	cmp	w13, #2
	b.ne	GOC_LOCAL(fast_slow)		// copy4 (legacy, rare): exact path
	// tagCopy2: b2 is still unread; x5 currently points at b2.
	ldrb	w0, [x5], #1
	lsr	w15, w12, #8
	orr	w15, w15, w0, lsl #8
	ubfx	w16, w12, #2, #6	// length = 1 + (tag >> 2)
	add	w16, w16, #1
	sub	x17, x4, x15
	cmp	x15, #8
	ccmp	x17, x6, #0, hs
	b.lo	GOC_LOCAL(fast_copy_small)
	cmp	x16, #16
	b.hi	GOC_LOCAL(fast_copy_slow)
	// Short non-overlapping copy: two 8-byte copies.
	ldr	x0, [x17]
	str	x0, [x4]
	ldr	x1, [x17, #8]
	str	x1, [x4, #8]
	add	x4, x4, x16
	b	GOC_LOCAL(fast_next)

GOC_LOCAL(fast_slow):
	// x5 was advanced by 2 as tag+next byte; slow_loop expects it at the
	// tag.
	sub	x5, x5, #2
	b	GOC_LOCAL(slow_loop)

GOC_LOCAL(fast_copy_slow):
	// offset >= 8 and length > 16 (copy2); dst has at least 80 bytes
	// left, so the rounded-up copy overrun is overwritten later.
	cmp	x15, #16
	b.lo	GOC_LOCAL(copy_8_chunks)

	// offset >= 16: sequential 16-byte chunks are safe (each chunk's
	// source ends before or at the previous chunk's destination).
	add	x0, x4, x16		// final op
	ldr	q0, [x17]
	str	q0, [x4]
	cmp	x16, #16
	b.le	GOC_LOCAL(copy_done)
	ldr	q0, [x17, #16]
	str	q0, [x4, #16]
	cmp	x16, #32
	b.le	GOC_LOCAL(copy_done)
	ldr	q0, [x17, #32]
	str	q0, [x4, #32]
	cmp	x16, #48
	b.le	GOC_LOCAL(copy_done)
	ldr	q0, [x17, #48]
	str	q0, [x4, #48]
GOC_LOCAL(copy_done):
	mov	x4, x0
	b	GOC_LOCAL(fast_next)

GOC_LOCAL(copy_8_chunks):
	// 8 <= offset < 16, length <= 64: sequential 8-byte chunks.
	add	x0, x4, x16		// final op
	mov	x1, x17		// source cursor
	mov	x2, x4		// destination cursor
GOC_LOCAL(copy_8_loop):
	ldr	x3, [x1]
	str	x3, [x2]
	add	x1, x1, #8
	add	x2, x2, #8
	sub	x16, x16, #8
	cmp	x16, #0
	b.gt	GOC_LOCAL(copy_8_loop)
	mov	x4, x0
	b	GOC_LOCAL(fast_next)

GOC_LOCAL(copy_expand):
	// offset < 8: expand the pattern to at least 8 bytes by repeated
	// 8-byte copies while advancing op by the old offset (doubling it).
	// prev (x17) stays fixed during expansion.
GOC_LOCAL(expand_loop):
	ldr	x1, [x17]
	str	x1, [x4]
	sub	x16, x16, x15
	add	x4, x4, x15
	add	x15, x15, x15
	cmp	x15, #8
	b.lo	GOC_LOCAL(expand_loop)
	// After expansion op + remaining length is the invariant final op.
	// Copy remaining 8-byte chunks from prev (advancing both cursors).
	add	x0, x4, x16		// final op
GOC_LOCAL(expand_finish):
	cmp	x16, #0
	b.le	GOC_LOCAL(expand_done)
	ldr	x1, [x17]
	str	x1, [x4]
	add	x17, x17, #8
	add	x4, x4, #8
	sub	x16, x16, #8
	b	GOC_LOCAL(expand_finish)
GOC_LOCAL(expand_done):
	mov	x4, x0
	b	GOC_LOCAL(fast_next)

// Slow loop: exact bounds-checked decoding. Used for the last bytes of the
// buffers, small inputs, literals >= 60 bytes and slow copy cases; each tag
// returns to the fast loop outer guard when enough room remains.
GOC_LOCAL(slow_loop):
	cmp	x5, x9
	b.eq	GOC_LOCAL(slow_end)
	ldrb	w12, [x5]
	and	w13, w12, #3
	cbz	w13, GOC_LOCAL(slow_lit)
	cmp	w13, #2
	b.eq	GOC_LOCAL(slow_copy2)
	b.hi	GOC_LOCAL(slow_copy4)
	// tagCopy1
	sub	x0, x9, x5
	cmp	x0, #2
	b.lo	GOC_LOCAL(err_corrupt)
	ldrb	w15, [x5, #1]
	lsr	w17, w12, #5
	orr	w15, w15, w17, lsl #8
	ubfx	w16, w12, #2, #3
	add	w16, w16, #4
	add	x14, x5, #2
	b	GOC_LOCAL(slow_do_copy)

GOC_LOCAL(slow_copy2):
	sub	x0, x9, x5
	cmp	x0, #3
	b.lo	GOC_LOCAL(err_corrupt)
	ldrh	w15, [x5, #1]
	lsr	w16, w12, #2
	add	w16, w16, #1
	add	x14, x5, #3
	b	GOC_LOCAL(slow_do_copy)

GOC_LOCAL(slow_copy4):
	sub	x0, x9, x5
	cmp	x0, #5
	b.lo	GOC_LOCAL(err_corrupt)
	ldr	w15, [x5, #1]
	lsr	w16, w12, #2
	add	w16, w16, #1
	add	x14, x5, #5
	// fallthrough

GOC_LOCAL(slow_do_copy):
	cbz	x15, GOC_LOCAL(err_corrupt)
	sub	x17, x4, x6		// d
	cmp	x15, x17
	b.hi	GOC_LOCAL(err_corrupt)
	sub	x17, x4, x15		// source
	sub	x0, x7, x4		// dst remaining
	cmp	x16, x0
	b.hi	GOC_LOCAL(err_corrupt)
	mov	x5, x14
	mov	x1, x17
	mov	x2, x4
	mov	x3, x16
GOC_LOCAL(slow_copy_byte_loop):
	cbz	x3, GOC_LOCAL(slow_copy_done)
	ldrb	w0, [x1], #1
	strb	w0, [x2], #1
	sub	x3, x3, #1
	b	GOC_LOCAL(slow_copy_byte_loop)
GOC_LOCAL(slow_copy_done):
	add	x4, x4, x16
	b	GOC_LOCAL(fast_outer)

GOC_LOCAL(slow_lit):
	lsr	w13, w12, #2
	cmp	w13, #60
	b.hs	GOC_LOCAL(slow_lit_ext)
	add	x16, x13, #1
	add	x14, x5, #1
	b	GOC_LOCAL(slow_lit_do)

GOC_LOCAL(slow_lit_ext):
	// x is 60..63: header is x-58 bytes total (tag + x-59 payload bytes).
	sub	x0, x9, x5
	sub	x1, x13, #58
	cmp	x0, x1
	b.lo	GOC_LOCAL(err_corrupt)
	cmp	w13, #60
	b.eq	GOC_LOCAL(slow_lit60)
	cmp	w13, #61
	b.eq	GOC_LOCAL(slow_lit61)
	cmp	w13, #62
	b.eq	GOC_LOCAL(slow_lit62)
	ldr	w16, [x5, #1]
	add	x16, x16, #1
	add	x14, x5, #5
	b	GOC_LOCAL(slow_lit_do)
GOC_LOCAL(slow_lit60):
	ldrb	w16, [x5, #1]
	add	x16, x16, #1
	add	x14, x5, #2
	b	GOC_LOCAL(slow_lit_do)
GOC_LOCAL(slow_lit61):
	ldrh	w16, [x5, #1]
	add	x16, x16, #1
	add	x14, x5, #3
	b	GOC_LOCAL(slow_lit_do)
GOC_LOCAL(slow_lit62):
	ldrh	w16, [x5, #1]
	ldrb	w0, [x5, #3]
	orr	x16, x16, x0, lsl #16
	add	x16, x16, #1
	add	x14, x5, #4
	// fallthrough

GOC_LOCAL(slow_lit_do):
	sub	x0, x7, x4		// dst remaining
	cmp	x16, x0
	b.hi	GOC_LOCAL(err_corrupt)
	sub	x0, x9, x14		// src remaining after header
	cmp	x16, x0
	b.hi	GOC_LOCAL(err_corrupt)
	mov	x1, x14
	mov	x2, x4
	mov	x3, x16
GOC_LOCAL(slow_lit_byte_loop):
	cbz	x3, GOC_LOCAL(slow_lit_done)
	ldrb	w0, [x1], #1
	strb	w0, [x2], #1
	sub	x3, x3, #1
	b	GOC_LOCAL(slow_lit_byte_loop)
GOC_LOCAL(slow_lit_done):
	add	x4, x4, x16
	add	x5, x14, x16
	b	GOC_LOCAL(fast_outer)

GOC_LOCAL(slow_end):
	cmp	x4, x7
	b.ne	GOC_LOCAL(err_corrupt)
	mov	x0, #0
	ret

GOC_LOCAL(err_corrupt):
	mov	x0, #1
	ret
GOC_END(decodeBlock)
