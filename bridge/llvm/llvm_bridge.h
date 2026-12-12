// Thin C ABI bridge to LLVM 22 for the self-hosted goc compiler.
// Kept intentionally minimal and pure C so goc code can declare it directly
// without parsing LLVM's C++ headers.
#ifndef GOC_LLVM_BRIDGE_H
#define GOC_LLVM_BRIDGE_H

#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

// Compiles textual LLVM IR into a native object file at `out_obj_path`.
//
// `opt_level`: 0 = O0 (debug), 1 = O1, 2 = O2 (+ IRCE), 3 = O3 (+ IRCE).
// `target_triple`: "" or NULL for the host default triple.
// Returns "" on success, or a NUL-terminated error message (thread-local).
const char* goc_llvm_compile_ir(const char* ir_text, int32_t opt_level,
                               const char* target_triple,
                               const char* out_obj_path);

// Like `goc_llvm_compile_ir`, and also writes the location table goc.pcln
// (Spec34.2), built from the object's line tables, as an object of
// its own at `out_pcln_path`.
const char* goc_llvm_compile_ir_pcln(const char* ir_text, int32_t opt_level,
                                    const char* target_triple,
                                    const char* out_obj_path,
                                    const char* out_pcln_path);

// Like `goc_llvm_compile_ir`, but writes the target's assembly text (LLVM MC
// syntax) to `out_asm_path` (`goc build -S`).
const char* goc_llvm_emit_asm(const char* ir_text, int32_t opt_level,
                             const char* target_triple,
                             const char* out_asm_path);

// Like `goc_llvm_compile_ir`, but writes the optimized LLVM IR text to
// `out_ir_path` instead of an object file (useful for inspection and Stage 2/3
// determinism diffs).
const char* goc_llvm_optimize_ir(const char* ir_text, int32_t opt_level,
                                const char* target_triple,
                                const char* out_ir_path);

// Returns the default host target triple (e.g. "arm64-apple-darwin...").
const char* goc_llvm_default_triple(void);

// Returns the data layout string for `target_triple` ("" for host default).
const char* goc_llvm_datalayout(const char* target_triple);

#ifdef __cplusplus
}
#endif

#endif  // GOC_LLVM_BRIDGE_H
