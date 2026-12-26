// CPUID and XGETBV.
#include "goc_asm.h"

// rdi = leaf, rsi = subleaf, rdx = out (*[4]uint32).
GOC_FUNC(cpuid)
	pushq	%rbx
	movq	%rdx, %r8
	movl	%edi, %eax
	movl	%esi, %ecx
	cpuid
	movl	%eax, 0(%r8)
	movl	%ebx, 4(%r8)
	movl	%ecx, 8(%r8)
	movl	%edx, 12(%r8)
	popq	%rbx
	ret
GOC_END(cpuid)

GOC_FUNC(xgetbv0)
	xorl	%ecx, %ecx
	xgetbv
	ret
GOC_END(xgetbv0)
