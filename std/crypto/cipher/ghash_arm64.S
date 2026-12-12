// GHASH with the 64-bit polynomial multiply (FEAT_PMULL).
// x0 = y (*[4]uint32), x1 = H, H^2, H^3, H^4 (*[16]uint32), x2 = p,
// x3 = len(p), a multiple of 16. y and the powers of H are 128-bit
// integers stored least significant word first, as the generic code
// (ghashBlock) keeps them; a block of p is the big-endian integer of its
// bytes. Four blocks at a time: y = (y^X1)H^4 + X2 H^3 + X3 H^2 + X4 H,
// with one shift and one reduction, which are those of ghashBlock.
#include "goc_asm.h"

	.arch_extension aes

GOC_FUNC(ghashPMULL)
	ld1	{v0.16b}, [x0]
	ld1	{v1.16b, v2.16b, v3.16b, v4.16b}, [x1]
	movi	v31.2d, #0
	movz	x9, #0xc200, lsl #48
	dup	v17.2d, x9
	ext	v5.16b, v1.16b, v1.16b, #8
	eor	v5.16b, v5.16b, v1.16b
	ext	v6.16b, v2.16b, v2.16b, #8
	eor	v6.16b, v6.16b, v2.16b
	ext	v7.16b, v3.16b, v3.16b, #8
	eor	v7.16b, v7.16b, v3.16b
	ext	v16.16b, v4.16b, v4.16b, #8
	eor	v16.16b, v16.16b, v4.16b
	cmp	x3, #64
	b.lo	2f
1:	ld1	{v18.16b, v19.16b, v20.16b, v21.16b}, [x2], #64
	rev64	v18.16b, v18.16b
	ext	v18.16b, v18.16b, v18.16b, #8
	rev64	v19.16b, v19.16b
	ext	v19.16b, v19.16b, v19.16b, #8
	rev64	v20.16b, v20.16b
	ext	v20.16b, v20.16b, v20.16b, #8
	rev64	v21.16b, v21.16b
	ext	v21.16b, v21.16b, v21.16b, #8
	eor	v18.16b, v18.16b, v0.16b
	pmull	v22.1q, v18.1d, v4.1d
	pmull2	v23.1q, v18.2d, v4.2d
	ext	v24.16b, v18.16b, v18.16b, #8
	eor	v24.16b, v24.16b, v18.16b
	pmull	v24.1q, v24.1d, v16.1d
	pmull	v25.1q, v19.1d, v3.1d
	pmull2	v26.1q, v19.2d, v3.2d
	ext	v27.16b, v19.16b, v19.16b, #8
	eor	v27.16b, v27.16b, v19.16b
	pmull	v27.1q, v27.1d, v7.1d
	eor	v22.16b, v22.16b, v25.16b
	eor	v23.16b, v23.16b, v26.16b
	eor	v24.16b, v24.16b, v27.16b
	pmull	v25.1q, v20.1d, v2.1d
	pmull2	v26.1q, v20.2d, v2.2d
	ext	v27.16b, v20.16b, v20.16b, #8
	eor	v27.16b, v27.16b, v20.16b
	pmull	v27.1q, v27.1d, v6.1d
	eor	v22.16b, v22.16b, v25.16b
	eor	v23.16b, v23.16b, v26.16b
	eor	v24.16b, v24.16b, v27.16b
	pmull	v25.1q, v21.1d, v1.1d
	pmull2	v26.1q, v21.2d, v1.2d
	ext	v27.16b, v21.16b, v21.16b, #8
	eor	v27.16b, v27.16b, v21.16b
	pmull	v27.1q, v27.1d, v5.1d
	eor	v22.16b, v22.16b, v25.16b
	eor	v23.16b, v23.16b, v26.16b
	eor	v24.16b, v24.16b, v27.16b
	// Karatsuba: the middle term, then the 256-bit product in v23:v22.
	eor	v24.16b, v24.16b, v22.16b
	eor	v24.16b, v24.16b, v23.16b
	ext	v25.16b, v31.16b, v24.16b, #8
	eor	v22.16b, v22.16b, v25.16b
	ext	v25.16b, v24.16b, v31.16b, #8
	eor	v23.16b, v23.16b, v25.16b
	// Shift the product left one bit (bit-reflected multiplication).
	ushr	v25.2d, v22.2d, #63
	ushr	v26.2d, v23.2d, #63
	shl	v22.2d, v22.2d, #1
	shl	v23.2d, v23.2d, #1
	ext	v27.16b, v31.16b, v25.16b, #8
	eor	v22.16b, v22.16b, v27.16b
	ext	v27.16b, v25.16b, v26.16b, #8
	eor	v23.16b, v23.16b, v27.16b
	// Reduce as the generic code does: z0, then z1, each times
	// x^64 + 0xC200000000000000 folded into the next two words.
	pmull	v25.1q, v22.1d, v17.1d
	ext	v26.16b, v31.16b, v22.16b, #8
	eor	v25.16b, v25.16b, v26.16b
	ext	v26.16b, v31.16b, v25.16b, #8
	eor	v22.16b, v22.16b, v26.16b
	ext	v26.16b, v25.16b, v31.16b, #8
	eor	v23.16b, v23.16b, v26.16b
	pmull2	v25.1q, v22.2d, v17.2d
	ext	v26.16b, v22.16b, v22.16b, #8
	ext	v26.16b, v31.16b, v26.16b, #8
	eor	v25.16b, v25.16b, v26.16b
	eor	v0.16b, v23.16b, v25.16b
	sub	x3, x3, #64
	cmp	x3, #64
	b.hs	1b
2:	cbz	x3, 3f
4:	ld1	{v18.16b}, [x2], #16
	rev64	v18.16b, v18.16b
	ext	v18.16b, v18.16b, v18.16b, #8
	eor	v18.16b, v18.16b, v0.16b
	pmull	v22.1q, v18.1d, v1.1d
	pmull2	v23.1q, v18.2d, v1.2d
	ext	v24.16b, v18.16b, v18.16b, #8
	eor	v24.16b, v24.16b, v18.16b
	pmull	v24.1q, v24.1d, v5.1d
	// Karatsuba: the middle term, then the 256-bit product in v23:v22.
	eor	v24.16b, v24.16b, v22.16b
	eor	v24.16b, v24.16b, v23.16b
	ext	v25.16b, v31.16b, v24.16b, #8
	eor	v22.16b, v22.16b, v25.16b
	ext	v25.16b, v24.16b, v31.16b, #8
	eor	v23.16b, v23.16b, v25.16b
	// Shift the product left one bit (bit-reflected multiplication).
	ushr	v25.2d, v22.2d, #63
	ushr	v26.2d, v23.2d, #63
	shl	v22.2d, v22.2d, #1
	shl	v23.2d, v23.2d, #1
	ext	v27.16b, v31.16b, v25.16b, #8
	eor	v22.16b, v22.16b, v27.16b
	ext	v27.16b, v25.16b, v26.16b, #8
	eor	v23.16b, v23.16b, v27.16b
	// Reduce as the generic code does: z0, then z1, each times
	// x^64 + 0xC200000000000000 folded into the next two words.
	pmull	v25.1q, v22.1d, v17.1d
	ext	v26.16b, v31.16b, v22.16b, #8
	eor	v25.16b, v25.16b, v26.16b
	ext	v26.16b, v31.16b, v25.16b, #8
	eor	v22.16b, v22.16b, v26.16b
	ext	v26.16b, v25.16b, v31.16b, #8
	eor	v23.16b, v23.16b, v26.16b
	pmull2	v25.1q, v22.2d, v17.2d
	ext	v26.16b, v22.16b, v22.16b, #8
	ext	v26.16b, v31.16b, v26.16b, #8
	eor	v25.16b, v25.16b, v26.16b
	eor	v0.16b, v23.16b, v25.16b
	subs	x3, x3, #16
	b.ne	4b
3:	st1	{v0.16b}, [x0]
	ret
GOC_END(ghashPMULL)
