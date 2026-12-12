// sum(rdi = pointer, rsi = length) and add(edi, esi) for x86-64.
#include "goc_asm.h"

GOC_FUNC(sum)
	xorl	%eax, %eax
1:	testq	%rsi, %rsi
	je	2f
	addq	(%rdi), %rax
	addq	$8, %rdi
	decq	%rsi
	jmp	1b
2:	ret
GOC_END(sum)

GOC_FUNC(add)
	leal	(%rdi,%rsi), %eax
	ret
GOC_END(add)
