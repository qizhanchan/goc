// GHASH with the carry-less multiply (PCLMULQDQ, VEX forms).
// The macros are also in ../aes/gcm_amd64.S; keep the two alike.
// rdi = y (*[4]uint32), rsi = H, H^2, ..., H^4 (*[16]uint32), rdx = p,
// rcx = len(p), a multiple of 16.
#include "goc_asm.h"

// GHASH with VPCLMULQDQ. y and the powers of H are 128-bit integers stored
// least significant word first, as the generic code (ghashBlock) keeps them;
// a block is the big-endian integer of its bytes. n blocks at a time:
// y = (y^X1)H^n + ... + Xn H, with one shift and one reduction, which are
// those of ghashBlock. hp points at H, H^2, ...; kp at (%rsp) holds the sum
// of the halves of each power, for Karatsuba's middle product.
//
// xmm8 = y, xmm9/10/11 = low, high and middle products, xmm12-14 scratch,
// xmm15 = the byte reversal mask.

// KSUM(i) stores the sum of the halves of H^(i+1) at 16*i(%rsp).
#define KSUM(i, hp) \
	vmovdqu	16*i(hp), %xmm12 ; \
	vpshufd	$0x4e, %xmm12, %xmm13 ; \
	vpxor	%xmm12, %xmm13, %xmm13 ; \
	vmovdqa	%xmm13, 16*i(%rsp)

// FIRST(off, base, p, hp) starts a group: (y ^ block) * H^(p+1).
#define FIRST(off, base, p, hp) \
	vmovdqu	off(base), %xmm12 ; \
	vpshufb	%xmm15, %xmm12, %xmm12 ; \
	vpxor	%xmm8, %xmm12, %xmm12 ; \
	vmovdqu	16*p(hp), %xmm13 ; \
	vpclmulqdq	$0x00, %xmm13, %xmm12, %xmm9 ; \
	vpclmulqdq	$0x11, %xmm13, %xmm12, %xmm10 ; \
	vpshufd	$0x4e, %xmm12, %xmm14 ; \
	vpxor	%xmm12, %xmm14, %xmm14 ; \
	vpclmulqdq	$0x00, 16*p(%rsp), %xmm14, %xmm11

// NEXT(off, base, p, hp) adds block * H^(p+1).
#define NEXT(off, base, p, hp) \
	vmovdqu	off(base), %xmm12 ; \
	vpshufb	%xmm15, %xmm12, %xmm12 ; \
	vmovdqu	16*p(hp), %xmm13 ; \
	vpclmulqdq	$0x00, %xmm13, %xmm12, %xmm14 ; \
	vpxor	%xmm14, %xmm9, %xmm9 ; \
	vpclmulqdq	$0x11, %xmm13, %xmm12, %xmm14 ; \
	vpxor	%xmm14, %xmm10, %xmm10 ; \
	vpshufd	$0x4e, %xmm12, %xmm14 ; \
	vpxor	%xmm12, %xmm14, %xmm14 ; \
	vpclmulqdq	$0x00, 16*p(%rsp), %xmm14, %xmm14 ; \
	vpxor	%xmm14, %xmm11, %xmm11

// REDUCE leaves the reduced sum of the group in y.
#define REDUCE \
	vpxor	%xmm9, %xmm11, %xmm11 ; \
	vpxor	%xmm10, %xmm11, %xmm11 ; \
	vpslldq	$8, %xmm11, %xmm12 ; \
	vpsrldq	$8, %xmm11, %xmm11 ; \
	vpxor	%xmm12, %xmm9, %xmm9 ; \
	vpxor	%xmm11, %xmm10, %xmm10 ; \
	/* Shift the 256-bit product left one bit (bit-reflected). */ \
	vpsrlq	$63, %xmm9, %xmm12 ; \
	vpsrlq	$63, %xmm10, %xmm13 ; \
	vpsllq	$1, %xmm9, %xmm9 ; \
	vpsllq	$1, %xmm10, %xmm10 ; \
	vpslldq	$8, %xmm12, %xmm14 ; \
	vpxor	%xmm14, %xmm9, %xmm9 ; \
	vpslldq	$8, %xmm13, %xmm13 ; \
	vpxor	%xmm13, %xmm10, %xmm10 ; \
	vpsrldq	$8, %xmm12, %xmm12 ; \
	vpxor	%xmm12, %xmm10, %xmm10 ; \
	/* Fold z0, then z1, each times x^64 + 0xC200000000000000. */ \
	vmovdqa	GOC_LOCAL(poly)(%rip), %xmm13 ; \
	vpclmulqdq	$0x00, %xmm13, %xmm9, %xmm12 ; \
	vpslldq	$8, %xmm9, %xmm14 ; \
	vpxor	%xmm14, %xmm12, %xmm12 ; \
	vpslldq	$8, %xmm12, %xmm14 ; \
	vpxor	%xmm14, %xmm9, %xmm9 ; \
	vpsrldq	$8, %xmm12, %xmm14 ; \
	vpxor	%xmm14, %xmm10, %xmm10 ; \
	vpclmulqdq	$0x01, %xmm13, %xmm9, %xmm12 ; \
	vpsrldq	$8, %xmm9, %xmm14 ; \
	vpslldq	$8, %xmm14, %xmm14 ; \
	vpxor	%xmm14, %xmm12, %xmm12 ; \
	vpxor	%xmm12, %xmm10, %xmm8

#define GHASH4(base, hp) \
	FIRST(0, base, 3, hp) ; \
	NEXT(16, base, 2, hp) ; \
	NEXT(32, base, 1, hp) ; \
	NEXT(48, base, 0, hp) ; \
	REDUCE

#define GHASH8(base, hp) \
	FIRST(0, base, 7, hp) ; \
	NEXT(16, base, 6, hp) ; \
	NEXT(32, base, 5, hp) ; \
	NEXT(48, base, 4, hp) ; \
	NEXT(64, base, 3, hp) ; \
	NEXT(80, base, 2, hp) ; \
	NEXT(96, base, 1, hp) ; \
	NEXT(112, base, 0, hp) ; \
	REDUCE

GOC_FUNC(ghashCLMUL)
	pushq	%rbp
	movq	%rsp, %rbp
	andq	$-16, %rsp
	subq	$64, %rsp
	vmovdqa	GOC_LOCAL(reverse)(%rip), %xmm15
	vmovdqu	(%rdi), %xmm8
	KSUM(0, %rsi)
	KSUM(1, %rsi)
	KSUM(2, %rsi)
	KSUM(3, %rsi)
	cmpq	$64, %rcx
	jb	2f
1:	GHASH4(%rdx, %rsi)
	addq	$64, %rdx
	subq	$64, %rcx
	cmpq	$64, %rcx
	jae	1b
2:	testq	%rcx, %rcx
	jz	4f
3:	FIRST(0, %rdx, 0, %rsi)
	REDUCE
	addq	$16, %rdx
	subq	$16, %rcx
	jnz	3b
4:	vmovdqu	%xmm8, (%rdi)
	movq	%rbp, %rsp
	popq	%rbp
	ret
GOC_END(ghashCLMUL)

	.section .rodata
	.p2align 4
GOC_LOCAL(poly):
	.quad 0xc200000000000000, 0
GOC_LOCAL(reverse):
	.byte 15,14,13,12,11,10,9,8,7,6,5,4,3,2,1,0
