// 32 2.6-2.8: what an imported C++ type is.
#pragma once
#include <string>

namespace props {

struct Point { int x; int y; };  // trivially copyable: copies bit by bit

union Num { int i; float f; };  // a union: a member is read in unsafe

struct Reg {  // a volatile member: read and written in unsafe, volatile
  volatile int status;
  int plain;
};

class Named {  // a copy constructor that is not trivial: move-only, Clone
 public:
  Named() : s_("n") {}
  explicit Named(int n) : s_(std::to_string(n)) {}
  int Len() const { return static_cast<int>(s_.size()); }
  void Append(int n) { s_ += std::to_string(n); }

 private:
  std::string s_;
};

struct View { const int* p; int n; };  // a pointer member: not Owned

class Cache {  // a mutable member: not Shareable
 public:
  int Get() const { return ++hits_; }

 private:
  mutable int hits_ = 0;
};

inline int Sum(const Point& p) { return p.x + p.y; }

}  // namespace props
