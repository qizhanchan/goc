// For tests/goc/fail_cxx_abi.goc (C++; .h so the fail-test runner copies it):
// C++ members and virtuals whose memory layout or lifetime goc must not
// guess at.
#pragma once
#include <cstdint>
#include <map>

namespace ab {
struct Cfg {
  const char* name;  // 8 bytes: a pointer, not a goc string
  const int64_t& ref;  // a pointer in memory: not mapped
  int64_t n;
};

class Named {
 public:
  virtual ~Named() = default;
  virtual const char* Name() const = 0;  // the caller keeps the pointer
};

struct Index {
  std::map<int, int> m;
};
class Visitor {
 public:
  virtual ~Visitor() = default;
  virtual int64_t See(const Index& i) = 0;
};

class Observer {
 public:
  virtual ~Observer() = default;
  virtual int64_t Id() const = 0;
};
class Subject {
 public:
  explicit Subject(const Observer* o) : o_(o) {}  // keeps it
  int64_t Id() const { return o_->Id(); }

 private:
  const Observer* o_;
};
}  // namespace ab
