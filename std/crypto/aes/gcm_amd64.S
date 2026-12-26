// GCM's counter mode (AES-NI) and GHASH (PCLMULQDQ) over whole 64-byte
// groups, eight blocks at a time.
// The GHASH macros are those of ../cipher/ghash_amd64.S; keep them alike.
// rdi = rounds, rsi = the round keys as expandKeyGeneric made them, rdx =
// out, rcx = src, r8 = len (a multiple of 64), r9 = the counter block,
// 8(rsp) = y, 16(rsp) = H, H^2, ..., H^8. out may be src.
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

#define AES8 \
	vmovdqu	(%r9), %xmm9 ; \
	leal	0(%rax), %r10d ; \
	bswapl	%r10d ; \
	vpinsrd	$3, %r10d, %xmm9, %xmm0 ; \
	leal	1(%rax), %r10d ; \
	bswapl	%r10d ; \
	vpinsrd	$3, %r10d, %xmm9, %xmm1 ; \
	leal	2(%rax), %r10d ; \
	bswapl	%r10d ; \
	vpinsrd	$3, %r10d, %xmm9, %xmm2 ; \
	leal	3(%rax), %r10d ; \
	bswapl	%r10d ; \
	vpinsrd	$3, %r10d, %xmm9, %xmm3 ; \
	leal	4(%rax), %r10d ; \
	bswapl	%r10d ; \
	vpinsrd	$3, %r10d, %xmm9, %xmm4 ; \
	leal	5(%rax), %r10d ; \
	bswapl	%r10d ; \
	vpinsrd	$3, %r10d, %xmm9, %xmm5 ; \
	leal	6(%rax), %r10d ; \
	bswapl	%r10d ; \
	vpinsrd	$3, %r10d, %xmm9, %xmm6 ; \
	leal	7(%rax), %r10d ; \
	bswapl	%r10d ; \
	vpinsrd	$3, %r10d, %xmm9, %xmm7 ; \
	vpxor	128(%rsp), %xmm0, %xmm0 ; \
	vpxor	128(%rsp), %xmm1, %xmm1 ; \
	vpxor	128(%rsp), %xmm2, %xmm2 ; \
	vpxor	128(%rsp), %xmm3, %xmm3 ; \
	vpxor	128(%rsp), %xmm4, %xmm4 ; \
	vpxor	128(%rsp), %xmm5, %xmm5 ; \
	vpxor	128(%rsp), %xmm6, %xmm6 ; \
	vpxor	128(%rsp), %xmm7, %xmm7 ; \
	leaq	144(%rsp), %r11 ; \
	leaq	-1(%rdi), %r10 ; \
5:	vmovdqa	(%r11), %xmm9 ; \
	vaesenc	%xmm9, %xmm0, %xmm0 ; \
	vaesenc	%xmm9, %xmm1, %xmm1 ; \
	vaesenc	%xmm9, %xmm2, %xmm2 ; \
	vaesenc	%xmm9, %xmm3, %xmm3 ; \
	vaesenc	%xmm9, %xmm4, %xmm4 ; \
	vaesenc	%xmm9, %xmm5, %xmm5 ; \
	vaesenc	%xmm9, %xmm6, %xmm6 ; \
	vaesenc	%xmm9, %xmm7, %xmm7 ; \
	addq	$16, %r11 ; \
	decq	%r10 ; \
	jnz	5b ; \
	vmovdqa	(%r11), %xmm9 ; \
	vaesenclast	%xmm9, %xmm0, %xmm0 ; \
	vaesenclast	%xmm9, %xmm1, %xmm1 ; \
	vaesenclast	%xmm9, %xmm2, %xmm2 ; \
	vaesenclast	%xmm9, %xmm3, %xmm3 ; \
	vaesenclast	%xmm9, %xmm4, %xmm4 ; \
	vaesenclast	%xmm9, %xmm5, %xmm5 ; \
	vaesenclast	%xmm9, %xmm6, %xmm6 ; \
	vaesenclast	%xmm9, %xmm7, %xmm7 ; \
	vpxor	0(%rcx), %xmm0, %xmm0 ; \
	vpxor	16(%rcx), %xmm1, %xmm1 ; \
	vpxor	32(%rcx), %xmm2, %xmm2 ; \
	vpxor	48(%rcx), %xmm3, %xmm3 ; \
	vpxor	64(%rcx), %xmm4, %xmm4 ; \
	vpxor	80(%rcx), %xmm5, %xmm5 ; \
	vpxor	96(%rcx), %xmm6, %xmm6 ; \
	vpxor	112(%rcx), %xmm7, %xmm7 ; \
	vmovdqu	%xmm0, 0(%rdx) ; \
	vmovdqu	%xmm1, 16(%rdx) ; \
	vmovdqu	%xmm2, 32(%rdx) ; \
	vmovdqu	%xmm3, 48(%rdx) ; \
	vmovdqu	%xmm4, 64(%rdx) ; \
	vmovdqu	%xmm5, 80(%rdx) ; \
	vmovdqu	%xmm6, 96(%rdx) ; \
	vmovdqu	%xmm7, 112(%rdx) ; \
	addl	$8, %eax

#define AES4 \
	vmovdqu	(%r9), %xmm9 ; \
	leal	0(%rax), %r10d ; \
	bswapl	%r10d ; \
	vpinsrd	$3, %r10d, %xmm9, %xmm0 ; \
	leal	1(%rax), %r10d ; \
	bswapl	%r10d ; \
	vpinsrd	$3, %r10d, %xmm9, %xmm1 ; \
	leal	2(%rax), %r10d ; \
	bswapl	%r10d ; \
	vpinsrd	$3, %r10d, %xmm9, %xmm2 ; \
	leal	3(%rax), %r10d ; \
	bswapl	%r10d ; \
	vpinsrd	$3, %r10d, %xmm9, %xmm3 ; \
	vpxor	128(%rsp), %xmm0, %xmm0 ; \
	vpxor	128(%rsp), %xmm1, %xmm1 ; \
	vpxor	128(%rsp), %xmm2, %xmm2 ; \
	vpxor	128(%rsp), %xmm3, %xmm3 ; \
	leaq	144(%rsp), %r11 ; \
	leaq	-1(%rdi), %r10 ; \
5:	vmovdqa	(%r11), %xmm9 ; \
	vaesenc	%xmm9, %xmm0, %xmm0 ; \
	vaesenc	%xmm9, %xmm1, %xmm1 ; \
	vaesenc	%xmm9, %xmm2, %xmm2 ; \
	vaesenc	%xmm9, %xmm3, %xmm3 ; \
	addq	$16, %r11 ; \
	decq	%r10 ; \
	jnz	5b ; \
	vmovdqa	(%r11), %xmm9 ; \
	vaesenclast	%xmm9, %xmm0, %xmm0 ; \
	vaesenclast	%xmm9, %xmm1, %xmm1 ; \
	vaesenclast	%xmm9, %xmm2, %xmm2 ; \
	vaesenclast	%xmm9, %xmm3, %xmm3 ; \
	vpxor	0(%rcx), %xmm0, %xmm0 ; \
	vpxor	16(%rcx), %xmm1, %xmm1 ; \
	vpxor	32(%rcx), %xmm2, %xmm2 ; \
	vpxor	48(%rcx), %xmm3, %xmm3 ; \
	vmovdqu	%xmm0, 0(%rdx) ; \
	vmovdqu	%xmm1, 16(%rdx) ; \
	vmovdqu	%xmm2, 32(%rdx) ; \
	vmovdqu	%xmm3, 48(%rdx) ; \
	addl	$4, %eax

GOC_FUNC(gcmSealAES)
	pushq	%rbp
	movq	%rsp, %rbp
	andq	$-16, %rsp
	subq	$384, %rsp
	// The round keys, in the byte order the instructions take.
	vmovdqa	GOC_LOCAL(words)(%rip), %xmm9
	leaq	128(%rsp), %r11
	movq	%rdi, %r10
1:	vmovdqu	(%rsi), %xmm10
	vpshufb	%xmm9, %xmm10, %xmm10
	vmovdqa	%xmm10, (%r11)
	addq	$16, %rsi
	addq	$16, %r11
	decq	%r10
	jns	1b
	movq	24(%rbp), %rsi
	KSUM(0, %rsi)
	KSUM(1, %rsi)
	KSUM(2, %rsi)
	KSUM(3, %rsi)
	KSUM(4, %rsi)
	KSUM(5, %rsi)
	KSUM(6, %rsi)
	KSUM(7, %rsi)
	vmovdqa	GOC_LOCAL(reverse)(%rip), %xmm15
	movq	16(%rbp), %r10
	vmovdqu	(%r10), %xmm8
	movl	12(%r9), %eax
	bswapl	%eax
	cmpq	$128, %r8
	jb	3f
2:
	AES8
	GHASH8(%rdx, %rsi)
	addq	$128, %rcx
	addq	$128, %rdx
	subq	$128, %r8
	cmpq	$128, %r8
	jae	2b
3:	testq	%r8, %r8
	jz	4f
	AES4
	GHASH4(%rdx, %rsi)
4:	bswapl	%eax
	movl	%eax, 12(%r9)
	movq	16(%rbp), %r10
	vmovdqu	%xmm8, (%r10)
	// Leave no round keys on the stack.
	vpxor	%xmm0, %xmm0, %xmm0
	leaq	128(%rsp), %r11
	movq	$14, %r10
6:	vmovdqa	%xmm0, (%r11)
	addq	$16, %r11
	decq	%r10
	jns	6b
	movq	%rbp, %rsp
	popq	%rbp
	ret
GOC_END(gcmSealAES)

GOC_FUNC(gcmOpenAES)
	pushq	%rbp
	movq	%rsp, %rbp
	andq	$-16, %rsp
	subq	$384, %rsp
	// The round keys, in the byte order the instructions take.
	vmovdqa	GOC_LOCAL(words)(%rip), %xmm9
	leaq	128(%rsp), %r11
	movq	%rdi, %r10
1:	vmovdqu	(%rsi), %xmm10
	vpshufb	%xmm9, %xmm10, %xmm10
	vmovdqa	%xmm10, (%r11)
	addq	$16, %rsi
	addq	$16, %r11
	decq	%r10
	jns	1b
	movq	24(%rbp), %rsi
	KSUM(0, %rsi)
	KSUM(1, %rsi)
	KSUM(2, %rsi)
	KSUM(3, %rsi)
	KSUM(4, %rsi)
	KSUM(5, %rsi)
	KSUM(6, %rsi)
	KSUM(7, %rsi)
	vmovdqa	GOC_LOCAL(reverse)(%rip), %xmm15
	movq	16(%rbp), %r10
	vmovdqu	(%r10), %xmm8
	movl	12(%r9), %eax
	bswapl	%eax
	cmpq	$128, %r8
	jb	3f
2:
	GHASH8(%rcx, %rsi)
	AES8
	addq	$128, %rcx
	addq	$128, %rdx
	subq	$128, %r8
	cmpq	$128, %r8
	jae	2b
3:	testq	%r8, %r8
	jz	4f
	GHASH4(%rcx, %rsi)
	AES4
4:	bswapl	%eax
	movl	%eax, 12(%r9)
	movq	16(%rbp), %r10
	vmovdqu	%xmm8, (%r10)
	// Leave no round keys on the stack.
	vpxor	%xmm0, %xmm0, %xmm0
	leaq	128(%rsp), %r11
	movq	$14, %r10
6:	vmovdqa	%xmm0, (%r11)
	addq	$16, %r11
	decq	%r10
	jns	6b
	movq	%rbp, %rsp
	popq	%rbp
	ret
GOC_END(gcmOpenAES)

	.section .rodata
	.p2align 4
GOC_LOCAL(poly):
	.quad 0xc200000000000000, 0
GOC_LOCAL(reverse):
	.byte 15,14,13,12,11,10,9,8,7,6,5,4,3,2,1,0
GOC_LOCAL(words):
	.byte 3,2,1,0, 7,6,5,4, 11,10,9,8, 15,14,13,12
