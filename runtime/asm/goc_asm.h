/* goc_asm.h: macros for a package's .S files (docs/spec 33 3.3.4).
 *
 * goc assembles every .S file with -DGOC_PKG=<the package's encoded path>
 * and this directory on the include path. An `unsafe @asm func f` of the
 * package is written
 *
 *	#include "goc_asm.h"
 *
 *	GOC_FUNC(f)
 *		...
 *	GOC_END(f)
 *
 * GOC_SYM(f) is its symbol (goc_asm_<path>__f, docs/spec 33 3.3.2), with
 * Mach-O's leading underscore: use it to call another @asm function of the
 * package, or in a WebAssembly .functype after GOC_FUNC.
 */
#ifndef GOC_ASM_H
#define GOC_ASM_H

#ifndef GOC_PKG
#error "goc_asm.h: GOC_PKG is not defined (goc defines it for a package's .S files)"
#endif

#define GOC_ASM_CAT_(a, b) a##b
#define GOC_ASM_CAT(a, b) GOC_ASM_CAT_(a, b)
#define GOC_ASM_NAME(f) GOC_ASM_CAT(GOC_ASM_CAT(goc_asm_, GOC_PKG), GOC_ASM_CAT(__, f))

/* The statement separator: `;` begins a comment on Darwin arm64. */
#if defined(__APPLE__) && defined(__aarch64__)
#define GOC_ASM_SEP %%
#else
#define GOC_ASM_SEP ;
#endif

/* GOC_LOCAL(x): a label the assembler keeps to itself (a constant table
 * beside a function, reached with adr): L… on Mach-O, .L… elsewhere. */
#if defined(__APPLE__)
#define GOC_LOCAL(x) GOC_ASM_CAT(L, x)
#else
#define GOC_LOCAL(x) GOC_ASM_CAT(.L, x)
#endif

#if defined(__APPLE__)
#define GOC_SYM(f) GOC_ASM_CAT(_, GOC_ASM_NAME(f))
#define GOC_FUNC(f) \
	.text GOC_ASM_SEP \
	.p2align 4 GOC_ASM_SEP \
	.globl GOC_SYM(f) GOC_ASM_SEP \
	GOC_SYM(f):
#define GOC_END(f)
#elif defined(__wasm__)
#define GOC_SYM(f) GOC_ASM_NAME(f)
#define GOC_FUNC(f) \
	.text; \
	.globl GOC_SYM(f); \
	.type GOC_SYM(f),@function; \
	GOC_SYM(f):
#define GOC_END(f) end_function
#else
/* ELF: a file symbol. Without one GNU ld names the object by its path, which
 * is the build cache's or a temporary one: builds would differ. */
.file "goc_asm"
/* ELF: the stack is not executable (without this note, ld warns and makes
 * it so). Assembled once, where the .S file includes this header. */
#if defined(__ELF__)
	.section .note.GNU-stack,"",%progbits
#endif
#define GOC_SYM(f) GOC_ASM_NAME(f)
#define GOC_FUNC(f) \
	.text; \
	.p2align 4; \
	.globl GOC_SYM(f); \
	.type GOC_SYM(f),%function; \
	GOC_SYM(f):
#define GOC_END(f) .size GOC_SYM(f), .-GOC_SYM(f)
#endif

#endif
