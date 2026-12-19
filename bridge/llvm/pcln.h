// The location table goc.pcln (Spec34.2): see pcln.cpp.
#ifndef GOC_LLVM_PCLN_H
#define GOC_LLVM_PCLN_H

#include <string>
#include <vector>

#include "llvm/ADT/StringRef.h"

namespace llvm {
class Module;
class TargetMachine;
}  // namespace llvm

namespace goc_pcln {

// Gives every defined function with debug info hidden external linkage, so
// pcln.o can point at it; returns their names. Call after optimization.
std::vector<std::string> externalize_functions(llvm::Module& mod);

// Builds the table from `objects` (mod compiled by tm, in one object or in
// partitions, one object each) and writes pcln.o to out_path. Returns "" or
// an error.
std::string build(llvm::Module& mod, llvm::TargetMachine* tm, const std::vector<llvm::StringRef>& objects,
                  const std::vector<std::string>& func_names, const char* out_path);

}  // namespace goc_pcln

#endif
