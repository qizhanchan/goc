// add and popcount for x86-64 (System V: arguments in rdi, rsi).
#include "goc_asm.h"

GOC_FUNC(add)
	leaq	(%rdi,%rsi), %rax
	ret
GOC_END(add)

GOC_FUNC(popcount)
	xorl	%eax, %eax
1:
	testq	%rdi, %rdi
	je	2f
	leaq	-1(%rdi), %rcx
	andq	%rcx, %rdi
	incq	%rax
	jmp	1b
2:
	ret
GOC_END(popcount)
