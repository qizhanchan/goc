// 32 2.5: a const method returning a reference, and a const method that
// changes what that reference points to (a cache behind a pointer).
#pragma once
#include <memory>
#include <string>

namespace ref {

class Named {
 public:
  Named() : cache_(new std::string("a")) {}
  const std::string& Name() const { return *cache_; }
  void Refresh() const { cache_->assign("rebuilt"); }
  int Len() const { return static_cast<int>(cache_->size()); }

 private:
  std::unique_ptr<std::string> cache_;
};

}  // namespace ref
