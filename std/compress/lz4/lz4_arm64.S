// LZ4 raw block decoder for arm64.
//
// func decodeBlockArm(dst []byte, src []const byte) int
// x0 = dst.ptr, x1 = dst.len, x2 = src.ptr, x3 = src.len; result in x0.
// Returns the decoded length, -1 for corrupt input, or -2 when dst is too
// small (the frame decoder grows and retries on -2).
//
// The fast loop handles simple sequences (both token nibbles < 15) while
// src has 32 and dst has 48 bytes of headroom. The 16-byte literal and match
// copies overrun into that headroom; later output overwrites the tail.
// Everything else (length extension bytes, long matches/literals, buffer
// ends) goes through the exact bounds-checked slow loop, which returns to
// the fast loop whenever enough headroom remains.
#include "goc_asm.h"

// Register use (caller-saved only):
//	x4  op (current dst write pointer)
//	x5  ip (current src read pointer)
//	x6  dst_base
//	x7  dst_end
//	x8  src_base
//	x9  src_end
//	x10 literal length / scratch
//	x11 match length nibble/length / scratch
//	x12 token byte
//	x13 offset
//	x14 scratch byte
//	x15/x16/x17 end pointer / source pointer / scratch
//	q0, q1 16-byte copy scratch
GOC_FUNC(decodeBlockArm)
	mov	x6, x0
	add	x7, x0, x1
	mov	x4, x0
	mov	x8, x2
	add	x9, x2, x3
	mov	x5, x2

GOC_LOCAL(fast_outer):
	sub	x0, x9, x5
	cmp	x0, #68			// 16 tokens * 4 src bytes + 4 lookahead
	b.lo	GOC_LOCAL(slow_loop)
	sub	x0, x7, x4
	cmp	x0, #320			// 15 * 19 + 26 bytes of dst writes/overrun
	b.lo	GOC_LOCAL(slow_loop)
	mov	w14, #16
	ldrb	w12, [x5]

// Common tokens have literal length 0 or 1 (98% in text/int pages) and a
// match length of 4..8 (95%). x12 already holds the token at [x5]; the two
// possible next tokens (lit 0 or 1) are loaded speculatively here, breaking
// the load -> token -> next-address dependency chain across iterations.
GOC_LOCAL(fast_tag):
	add	x15, x5, #3		// base for next token (independent of token)
	ldrb	w8, [x15]		// candidate next token if lit == 0
	ldrb	w3, [x5, #4]		// candidate next token if lit == 1
	ldrb	w0, [x5, #1]		// literal byte (or offset low when lit == 0)
	lsr	x10, x12, #4
	and	x11, x12, #15
	cmp	x10, #1
	b.hi	GOC_LOCAL(slow_loop)
	cmp	x11, #15
	b.eq	GOC_LOCAL(slow_loop)
	add	x11, x11, #4
	strb	w0, [x4]
	add	x5, x15, x10		// next token pointer (one add after lsr)
	add	x4, x4, x10
	ldrh	w13, [x5, #-2]
	sub	x0, x4, x6
	sub	x1, x13, #1
	cmp	x1, x0
	b.hs	GOC_LOCAL(err_corrupt)	// offset == 0 or offset > output so far
	sub	x17, x4, x13
	cmp	x13, #8
	b.lo	GOC_LOCAL(fast_off_lt8)
	ldr	x0, [x17]
	str	x0, [x4]
	cmp	x11, #8
	b.hi	GOC_LOCAL(fast_match_gt8)
GOC_LOCAL(fast_seq_advance):
	add	x4, x4, x11
GOC_LOCAL(fast_seq_done):
	cmp	x10, #1
	csel	w12, w3, w8, eq	// lit == 1 -> token at +4, lit == 0 -> +3
	sub	w14, w14, #1
	cbnz	w14, GOC_LOCAL(fast_tag)
	b	GOC_LOCAL(fast_outer)
GOC_LOCAL(fast_match_gt8):
	ldr	x1, [x17, #8]
	str	x1, [x4, #8]
	cmp	x11, #16
	b.hi	GOC_LOCAL(fast_match_gt16)
	b	GOC_LOCAL(fast_seq_advance)
GOC_LOCAL(fast_match_gt16):
	ldr	x2, [x17, #16]
	str	x2, [x4, #16]
	b	GOC_LOCAL(fast_seq_advance)
GOC_LOCAL(fast_off_lt8):
	add	x16, x4, x11
GOC_LOCAL(fast_off_loop):
	sub	x17, x4, x13
	ldr	x0, [x17]
	str	x0, [x4]
	add	x4, x4, x13
	lsl	x13, x13, #1
	cmp	x13, #8
	b.hs	GOC_LOCAL(fast_chunks)
	cmp	x4, x16
	b.lo	GOC_LOCAL(fast_off_loop)
	b	GOC_LOCAL(fast_off_done)
GOC_LOCAL(fast_chunks):
	cmp	x4, x16
	b.hs	GOC_LOCAL(fast_off_done)
	sub	x17, x4, x13
	ldr	x0, [x17]
	str	x0, [x4]
	add	x4, x4, #8
	b	GOC_LOCAL(fast_chunks)
GOC_LOCAL(fast_off_done):
	mov	x4, x16
	b	GOC_LOCAL(fast_seq_done)

// Slow loop: exact bounds-checked decoding.
GOC_LOCAL(slow_loop):
	cmp	x5, x9
	b.hs	GOC_LOCAL(done)
	ldrb	w12, [x5], #1
	lsr	x10, x12, #4
	and	x11, x12, #15

	cmp	x10, #15
	b.ne	GOC_LOCAL(slow_lit_ready)
GOC_LOCAL(slow_lit_ext):
	cmp	x5, x9
	b.hs	GOC_LOCAL(err_corrupt)
	ldrb	w13, [x5], #1
	add	x10, x10, x13
	cmp	w13, #255
	b.eq	GOC_LOCAL(slow_lit_ext)
GOC_LOCAL(slow_lit_ready):
	sub	x0, x7, x4
	cmp	x10, x0
	b.hi	GOC_LOCAL(err_shortdst)
	sub	x0, x9, x5
	cmp	x10, x0
	b.hi	GOC_LOCAL(err_corrupt)
	cmp	x10, #16
	b.lo	GOC_LOCAL(slow_lit_tail)
GOC_LOCAL(slow_lit_chunks):
	ldr	q0, [x5], #16
	str	q0, [x4], #16
	sub	x10, x10, #16
	cmp	x10, #16
	b.hs	GOC_LOCAL(slow_lit_chunks)
GOC_LOCAL(slow_lit_tail):
	cbz	x10, GOC_LOCAL(slow_after_lit)
GOC_LOCAL(slow_lit_byte):
	ldrb	w13, [x5], #1
	strb	w13, [x4], #1
	sub	x10, x10, #1
	cbnz	x10, GOC_LOCAL(slow_lit_byte)
GOC_LOCAL(slow_after_lit):
	cmp	x5, x9
	b.eq	GOC_LOCAL(slow_at_end)
	sub	x0, x9, x5
	cmp	x0, #2
	b.lo	GOC_LOCAL(err_corrupt)
	ldrh	w13, [x5], #2
	cbz	w13, GOC_LOCAL(err_corrupt)
	add	x11, x11, #4
	cmp	x11, #19
	b.ne	GOC_LOCAL(slow_ml_ready)
GOC_LOCAL(slow_ml_ext):
	cmp	x5, x9
	b.hs	GOC_LOCAL(err_corrupt)
	ldrb	w14, [x5], #1
	add	x11, x11, x14
	cmp	w14, #255
	b.eq	GOC_LOCAL(slow_ml_ext)
GOC_LOCAL(slow_ml_ready):
	sub	x0, x4, x6
	cmp	x13, x0
	b.hi	GOC_LOCAL(err_corrupt)
	sub	x0, x7, x4
	cmp	x11, x0
	b.hi	GOC_LOCAL(err_shortdst)
	add	x16, x4, x11
	sub	x17, x4, x13
	add	x2, x11, #16
	cmp	x0, x2
	b.hs	GOC_LOCAL(slow_match_overcopy)

// Exact match copy (no overrun): used near the end of dst and when there is
// no 16-byte headroom.
GOC_LOCAL(slow_exact_expand):
	cmp	x13, #8
	b.hs	GOC_LOCAL(slow_exact_chunks)
	sub	x0, x16, x4
	cmp	x0, #8
	b.lo	GOC_LOCAL(slow_exact_bytes)
	sub	x17, x4, x13
	ldr	x0, [x17]
	str	x0, [x4]
	add	x4, x4, x13
	lsl	x13, x13, #1
	b	GOC_LOCAL(slow_exact_expand)
GOC_LOCAL(slow_exact_chunks):
	sub	x0, x16, x4
	cmp	x0, #8
	b.lo	GOC_LOCAL(slow_exact_bytes)
	sub	x17, x4, x13
	ldr	x0, [x17]
	str	x0, [x4]
	add	x4, x4, #8
	b	GOC_LOCAL(slow_exact_chunks)
GOC_LOCAL(slow_exact_bytes):
	cmp	x4, x16
	b.hs	GOC_LOCAL(slow_match_done)
	sub	x17, x4, x13
	ldrb	w0, [x17]
	strb	w0, [x4]
	add	x4, x4, #1
	b	GOC_LOCAL(slow_exact_bytes)

// Overcopy match path: at least 16 bytes of dst headroom remain, so the
// final chunk may overrun into unused capacity; the output is clamped to
// x16 when done.
GOC_LOCAL(slow_match_overcopy):
	cmp	x13, #8
	b.lo	GOC_LOCAL(slow_ov_expand)
	cmp	x13, #16
	b.lo	GOC_LOCAL(slow_ov_8)
GOC_LOCAL(slow_ov_16):
	sub	x17, x4, x13
	ldr	q0, [x17]
	str	q0, [x4]
	add	x4, x4, #16
	cmp	x4, x16
	b.lo	GOC_LOCAL(slow_ov_16)
	b	GOC_LOCAL(slow_match_done)
GOC_LOCAL(slow_ov_expand):
	cmp	x4, x16
	b.hs	GOC_LOCAL(slow_match_done)
	sub	x17, x4, x13
	ldr	x0, [x17]
	str	x0, [x4]
	add	x4, x4, x13
	lsl	x13, x13, #1
	cmp	x13, #8
	b.lo	GOC_LOCAL(slow_ov_expand)
GOC_LOCAL(slow_ov_8):
	cmp	x4, x16
	b.hs	GOC_LOCAL(slow_match_done)
	sub	x17, x4, x13
	ldr	x0, [x17]
	str	x0, [x4]
	add	x4, x4, #8
	b	GOC_LOCAL(slow_ov_8)
GOC_LOCAL(slow_match_done):
	mov	x4, x16
	b	GOC_LOCAL(fast_outer)

GOC_LOCAL(slow_at_end):
	cbnz	x11, GOC_LOCAL(err_corrupt)
	b	GOC_LOCAL(done)

GOC_LOCAL(done):
	sub	x0, x4, x6
	ret
GOC_LOCAL(err_corrupt):
	movn	x0, #0
	ret
GOC_LOCAL(err_shortdst):
	movn	x0, #1
	ret
GOC_END(decodeBlockArm)
