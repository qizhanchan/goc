// Splits a program's LLVM IR text into partitions that are optimized and
// compiled on their own, for parallel and incremental builds: partition.cpp.
#ifndef GOC_LLVM_PARTITION_H
#define GOC_LLVM_PARTITION_H

#include <functional>
#include <string>
#include <vector>

#include "llvm/ADT/StringRef.h"

namespace goc_part {

struct Partition {
  std::string name;  // the source file, directory or helper bucket it holds
  size_t size = 0;   // about how long its text is
};

// Plan is a program split up. The text of a partition is a module of its own,
// the same for the same code; it is made when asked for, from any thread, since
// all of them together are larger than the program.
struct Plan {
  std::vector<Partition> parts;
  std::function<std::string(size_t)> text;  // of parts[i]; reads the ir split was given
};

// kWhole: one partition, still without what nothing reaches. kAuto: the same
// for a small program, else kSplit.
enum class Mode { kAuto, kSplit, kWhole };

// Splits ir into partitions that depend on nothing but their own text. false when ir has a form
// split does not know; the caller then compiles it as it is.
bool split(llvm::StringRef ir, Mode mode, Plan* out);

}  // namespace goc_part

#endif
