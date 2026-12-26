// One AES block with AES-NI.
// rdi = rounds (10, 12 or 14), rsi = the expanded key (rounds+1 round keys
// of four uint32 words, each word holding four key bytes big-endian, as the
// generic code keeps them), rdx = dst, rcx = src (16 bytes each). PSHUFB
// turns a round key into the byte order the instructions take. Decryption
// uses the generic code's schedule, that of the equivalent inverse cipher,
// which is what AESDEC expects.
#include "goc_asm.h"

#define BLOCK(name, round, last) \
GOC_FUNC(name) ; \
	movdqa	GOC_LOCAL(words)(%rip), %xmm3 ; \
	movdqu	(%rcx), %xmm0 ; \
	movdqu	(%rsi), %xmm1 ; \
	pshufb	%xmm3, %xmm1 ; \
	pxor	%xmm1, %xmm0 ; \
	decq	%rdi ; \
1:	addq	$16, %rsi ; \
	movdqu	(%rsi), %xmm1 ; \
	pshufb	%xmm3, %xmm1 ; \
	round	%xmm1, %xmm0 ; \
	decq	%rdi ; \
	jnz	1b ; \
	movdqu	16(%rsi), %xmm1 ; \
	pshufb	%xmm3, %xmm1 ; \
	last	%xmm1, %xmm0 ; \
	movdqu	%xmm0, (%rdx) ; \
	ret ; \
GOC_END(name)

BLOCK(encryptBlockAES, aesenc, aesenclast)
BLOCK(decryptBlockAES, aesdec, aesdeclast)

	.section .rodata
	.p2align 4
GOC_LOCAL(words):
	.byte 3,2,1,0, 7,6,5,4, 11,10,9,8, 15,14,13,12
