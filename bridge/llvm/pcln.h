// The location table goc.pcln (Spec34.2): see pcln.cpp.
#ifndef GOC_LLVM_PCLN_H
#define GOC_LLVM_PCLN_H

#include <string>
#include <utility>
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

// build in two steps, for objects compiled at different times: extract reads
// what one object (compiled from mod) adds to the table, merge writes the
// table of all of them. display: absolute source path -> the path shown.
std::string extract(llvm::Module& mod, llvm::TargetMachine* tm, llvm::StringRef object,
                    const std::vector<std::string>& func_names, std::string* table);
// The operands of mod's !goc.pcln.files.
std::vector<std::pair<std::string, std::string>> display_files(llvm::Module& mod);
std::string merge(llvm::Module& mod, llvm::TargetMachine* tm, const std::vector<llvm::StringRef>& tables,
                  const std::vector<std::pair<std::string, std::string>>& display, const char* out_path);

}  // namespace goc_pcln

#endif
