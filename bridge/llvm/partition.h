// Splits a program's LLVM IR text into partitions that are optimized and
// compiled on their own, for parallel and incremental builds: partition.cpp.
#ifndef GOC_LLVM_PARTITION_H
#define GOC_LLVM_PARTITION_H

#include <string>
#include <vector>

#include "llvm/ADT/StringRef.h"

namespace goc_part {

struct Partition {
  std::string name;  // the source file, directory or helper bucket it holds
  std::string text;  // a module of its own; the same for the same code
};

// kWhole: one partition, still without what nothing reaches. kAuto: the same
// for a small program, else kSplit.
enum class Mode { kAuto, kSplit, kWhole };

// Splits ir into partitions that depend on nothing but their own text. false when ir has a form
// split does not know; the caller then compiles it as it is.
bool split(llvm::StringRef ir, Mode mode, std::vector<Partition>* out);

}  // namespace goc_part

#endif
