// CRC-32 updates for arm64 with the CRC32 instructions (FEAT_CRC32).
// w0 = crc, x1 = p, x2 = len(p); the result in w0. As Go's ieeeUpdate and
// castagnoliUpdate, the crc is inverted on the way in and out.
#include "goc_asm.h"

	.arch_extension crc

// IEEE polynomial.
GOC_FUNC(ieeeCRC32)
	mvn	w0, w0
	cmp	x2, #16
	b.lo	2f
1:	ldp	x3, x4, [x1], #16
	crc32x	w0, w0, x3
	crc32x	w0, w0, x4
	sub	x2, x2, #16
	cmp	x2, #16
	b.hs	1b
2:	tbz	x2, #3, 3f
	ldr	x3, [x1], #8
	crc32x	w0, w0, x3
3:	tbz	x2, #2, 4f
	ldr	w3, [x1], #4
	crc32w	w0, w0, w3
4:	tbz	x2, #1, 5f
	ldrh	w3, [x1], #2
	crc32h	w0, w0, w3
5:	tbz	x2, #0, 6f
	ldrb	w3, [x1]
	crc32b	w0, w0, w3
6:	mvn	w0, w0
	ret
GOC_END(ieeeCRC32)

// Castagnoli polynomial.
GOC_FUNC(castagnoliCRC32)
	mvn	w0, w0
	cmp	x2, #16
	b.lo	2f
1:	ldp	x3, x4, [x1], #16
	crc32cx	w0, w0, x3
	crc32cx	w0, w0, x4
	sub	x2, x2, #16
	cmp	x2, #16
	b.hs	1b
2:	tbz	x2, #3, 3f
	ldr	x3, [x1], #8
	crc32cx	w0, w0, x3
3:	tbz	x2, #2, 4f
	ldr	w3, [x1], #4
	crc32cw	w0, w0, w3
4:	tbz	x2, #1, 5f
	ldrh	w3, [x1], #2
	crc32ch	w0, w0, w3
5:	tbz	x2, #0, 6f
	ldrb	w3, [x1]
	crc32cb	w0, w0, w3
6:	mvn	w0, w0
	ret
GOC_END(castagnoliCRC32)
