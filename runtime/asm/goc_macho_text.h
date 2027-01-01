/* goc_macho_text.h: gives every Mach-O object some code. goc includes it
 * (-include) before a package's .c, .m and .S files on macOS; nobody else
 * should. pcln.cpp does the same for the object of the location table.
 *
 * Background. ld64.lld has a bug (seen in 20.1.7 to 23.1.8, the latest release
 * on 2027-01-01) with an object whose __TEXT,__text is empty, as that of a C
 * file which has only data, or whose code is all inside an #if for another
 * processor. The assembler still puts a local symbol, ltmp0, in the section,
 * and the linker writes a "no unwind info" entry (encoding 0) for it into
 * __unwind_info. The section has no bytes, so the entry has the address of
 * whatever function comes next, which has an entry of its own. The unwinder
 * takes the last entry at or below the pc; the order of the two is left to the
 * sort. If it finds the empty one, it stops there: a panic in or through that
 * function, which may be in any package, is not caught by runtime.Catch and
 * ends the program with
 *
 *	libc++abi: terminating due to uncaught exception of type ...GocPanicException
 *
 * Apple's ld is not affected. With a few bytes of code here the entry has an
 * address of its own.
 *
 * Reports: https://github.com/llvm/llvm-project/issues/224949 (also 216154,
 * 226786). Fix, not merged: https://github.com/llvm/llvm-project/pull/225055.
 * PR 252999 (on LLVM's main since 2026-12-22) sorts the empty entry first, which
 * should hide the effect, but leaves both entries.
 *
 * TODO(lld-empty-text): remove this file and all that carries this mark once
 * the oldest ld64.lld goc supports has the fix. tests/modules/emptytext tells:
 * without the workaround it must still pass.
 *
 * Not covered: .s files, which are not preprocessed, and objects and archives
 * a package links with //goc:ldflags.
 */
#ifdef __ASSEMBLER__
.text
.p2align 2
.long 0
.p2align 4
#else
__attribute__((used)) static void goc_macho_text(void) {}
#endif
