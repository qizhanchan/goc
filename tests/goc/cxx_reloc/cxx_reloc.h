// For tests/goc/fail_cxx_reloc.goc (C++; the header has .h so the fail-test runner copies it): C++ classes
// that cannot be moved with memcpy -- a node container (its sentinel lives
// inside the object), std::function (a small buffer), a mutex, a string
// stream, a class pointing into itself, a user-defined move constructor or
// destructor, a deleted move constructor -- and ones that can.
#pragma once
#include <cstdint>
#include <functional>
#include <map>
#include <memory>
#include <mutex>
#include <sstream>
#include <string>
#include <vector>

namespace rl {
struct Index {
  std::map<int, int> m;
  int Size() const { return static_cast<int>(m.size()); }
};
inline Index MakeIndex() {
  Index i;
  i.m[1] = 2;
  return i;
}
inline std::unique_ptr<Index> NewIndex() {
  auto p = std::make_unique<Index>();
  p->m[1] = 2;
  return p;
}

// Each through a field, as user classes hold them.
struct ConstMap { const std::map<int, int> m; };
struct Fn { std::function<int(int)> f; };
struct Locked { std::mutex mu; int n = 0; };
struct Reader { std::istringstream in; };
struct SelfRef {
  char* p = buf;
  char buf[16] = {};
};
struct Moving {
  Moving() = default;
  Moving(Moving&& o) noexcept : n(o.n) {}
  int n = 0;
};
struct Tracked {
  ~Tracked() {}
  int n = 0;
};
struct Pinned {
  Pinned() = default;
  Pinned(Pinned&&) = delete;
  int n = 0;
};
struct Nested { Fn fs[2]; };  // through an array

inline ConstMap MakeConstMap() { return ConstMap{}; }
inline Fn MakeFn() { return Fn{}; }
inline Locked MakeLocked() { return Locked{}; }
inline Reader MakeReader() { return Reader{}; }
inline SelfRef MakeSelfRef() { return SelfRef{}; }
inline Moving MakeMoving() { return Moving{}; }
inline Tracked MakeTracked() { return Tracked{}; }
inline Pinned MakePinned() { return Pinned{}; }
inline Nested MakeNested() { return Nested{}; }

// Fine: plain data with relocatable std members, and a class that says so.
struct Plain {
  int64_t a = 1;
  std::vector<int> v;
  std::unique_ptr<int> u;
};
struct [[clang::annotate("goc::relocatable")]] Vouched {
  ~Vouched() {}
  int n = 3;
};
inline Plain MakePlain() { return Plain{}; }
inline Vouched MakeVouched() { return Vouched{}; }
}  // namespace rl
