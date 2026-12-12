#include "goc_asm.h"
GOC_FUNC(defined)
	movq	%rdi, %rax
	ret
GOC_END(defined)
GOC_FUNC(typo)
	ret
GOC_END(typo)
