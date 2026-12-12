// 32 2.6-2.8: what an imported C++ type is.
#pragma once
#include <string>
#include <vector>

namespace props {

struct Point { int x; int y; };  // trivially copyable: copies bit by bit

union Num { int i; float f; };  // a union: a member is read in unsafe

struct Reg {  // a volatile member: read and written in unsafe, volatile
  volatile int status;
  int plain;
};

// A copy constructor that is not trivial: move-only, Clone. The member is a
// std::vector, not a std::string: libstdc++'s std::string points into itself,
// so goc would not hold Named by value on Linux (tests/goc/cxx2 covers that).
class Named {
 public:
  Named() : s_{'n'} {}
  explicit Named(int n) { Append(n); }
  int Len() const { return static_cast<int>(s_.size()); }
  void Append(int n) {
    std::string d = std::to_string(n);
    s_.insert(s_.end(), d.begin(), d.end());
  }

 private:
  std::vector<char> s_;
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
