// One AES block with the AES instructions (FEAT_AES).
// x0 = rounds (10, 12 or 14), x1 = the expanded key (rounds+1 round keys
// of four uint32 words, each word holding four key bytes big-endian, as
// the generic code keeps them), x2 = dst, x3 = src (16 bytes each).
// rev32 turns a round key into the byte order AESE and AESD take.
// Decryption uses the generic code's decryption schedule, which is that of
// the equivalent inverse cipher (InvMixColumns applied to the middle round
// keys), so AESD and AESIMC run in the same shape as AESE and AESMC.
#include "goc_asm.h"

	.arch_extension aes

GOC_FUNC(encryptBlockAES)
	ld1	{v0.16b}, [x3]
	ld1	{v1.16b}, [x1], #16
	rev32	v1.16b, v1.16b
	sub	x0, x0, #1
1:	ld1	{v2.16b}, [x1], #16
	aese	v0.16b, v1.16b
	aesmc	v0.16b, v0.16b
	rev32	v1.16b, v2.16b
	subs	x0, x0, #1
	b.ne	1b
	ld1	{v2.16b}, [x1]
	aese	v0.16b, v1.16b
	rev32	v2.16b, v2.16b
	eor	v0.16b, v0.16b, v2.16b
	st1	{v0.16b}, [x2]
	ret
GOC_END(encryptBlockAES)

GOC_FUNC(decryptBlockAES)
	ld1	{v0.16b}, [x3]
	ld1	{v1.16b}, [x1], #16
	rev32	v1.16b, v1.16b
	sub	x0, x0, #1
1:	ld1	{v2.16b}, [x1], #16
	aesd	v0.16b, v1.16b
	aesimc	v0.16b, v0.16b
	rev32	v1.16b, v2.16b
	subs	x0, x0, #1
	b.ne	1b
	ld1	{v2.16b}, [x1]
	aesd	v0.16b, v1.16b
	rev32	v2.16b, v2.16b
	eor	v0.16b, v0.16b, v2.16b
	st1	{v0.16b}, [x2]
	ret
GOC_END(decryptBlockAES)
