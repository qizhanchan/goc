// C++ for tests/goc/cxx2: data members, classes by value,
// std::string, default arguments, overloads of the same arity, a
// std::unique_ptr result, a C++ object that keeps a goc implementation,
// and an exception.
#pragma once
#include <cctype>
#include <cstdint>
#include <memory>
#include <stdexcept>
#include <string>

namespace lib {

struct Point {
  int64_t x = 0;
  int64_t y = 0;
  double scale = 1.0;
};

class Name {
 public:
  Name(const char* d, size_t n) : s_(d, n) {}
  std::string Upper() const {
    std::string r = s_;
    for (auto& c : r) c = static_cast<char>(std::toupper(static_cast<unsigned char>(c)));
    return r;
  }
  size_t Len() const { return s_.size(); }

 private:
  std::string s_;
};

inline Point Make(int64_t x, int64_t y) { return Point{x, y, 2.0}; }
inline int64_t Sum(const Point& p) { return p.x + p.y; }
inline std::string Join(const std::string& a, const std::string& b, char sep = '-') {
  return a + sep + b;
}
inline int64_t Kind(int64_t) { return 1; }
inline int64_t Kind(const Name&) { return 2; }

class Base {
 public:
  virtual ~Base() = default;
  virtual int64_t Id() const = 0;
};

// Keeps a pointer to a Base: the goc object must outlive it.
class Holder {
 public:
  explicit Holder(const Base* b) : b_(b) {}
  int64_t Id() const { return b_->Id(); }

 private:
  const Base* b_;
};

inline std::unique_ptr<Point> NewPoint(int64_t x) {
  return std::make_unique<Point>(Point{x, 0, 1.0});
}

inline void Fail(const std::string& why) { throw std::runtime_error(why); }

// A virtual taking `const char*`: the goc override gets a string.
class Logger {
 public:
  virtual ~Logger() = default;
  virtual int64_t Log(const char* msg) = 0;
};
inline int64_t LogTwice(Logger& l) { return l.Log("hello") + l.Log(nullptr) + l.Log("ab"); }

// Over-aligned: each element of a goc array must be 64-byte aligned.
struct alignas(64) Wide {
  int64_t v;
};
inline int64_t Aligned(const Wide& w) {
  // Through a volatile: the compiler may assume a Wide& is aligned.
  volatile uintptr_t a = reinterpret_cast<uintptr_t>(&w);
  return a % 64 == 0 ? w.v : -1;
}

inline int64_t StrLen(const std::string& s) { return static_cast<int64_t>(s.size()); }

}  // namespace lib
