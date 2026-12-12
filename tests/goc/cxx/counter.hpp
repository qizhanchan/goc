// C++ classes for tests/goc/cxx: namespaces, overloads,
// const and non-const methods, constructors, a destructor that must run
// exactly once, a template, and a virtual interface implemented in goc.
#pragma once
#include <cstdint>
#include <cstdio>

namespace demo {

inline int64_t g_live = 0;    // objects constructed and not yet destroyed
inline int64_t g_dtors = 0;   // destructor calls

class Counter {
 public:
  Counter() : n_(0) { g_live++; }
  explicit Counter(int64_t start) : n_(start) { g_live++; }
  Counter(int64_t a, int64_t b) : n_(a * b) { g_live++; }
  Counter(const Counter&) = delete;
  Counter(Counter&&) = default;
  ~Counter() {
    g_live--;
    g_dtors++;
  }
  void Add(int64_t d) { n_ += d; }
  int64_t Get() const { return n_; }
  bool IsZero() const { return n_ == 0; }
  static int64_t Live() { return g_live; }
  static int64_t Dtors() { return g_dtors; }

 private:
  int64_t n_;
};

inline int64_t Twice(const Counter& c) { return 2 * c.Get(); }
inline void Bump(Counter& c) { c.Add(100); }
inline int64_t Pick(int64_t a) { return a; }
inline int64_t Pick(int64_t a, int64_t b) { return a + b; }

template <typename T>
T Max3(T a, T b, T c) {
  T m = a > b ? a : b;
  return m > c ? m : c;
}

class Visitor {
 public:
  virtual ~Visitor() = default;
  virtual int64_t Visit(int64_t x) = 0;
  virtual bool Done() const { return false; }
};

// Calls back into the goc implementation until it says it is done.
inline int64_t Drive(Visitor& v, int64_t steps) {
  int64_t sum = 0;
  for (int64_t i = 1; i <= steps && !v.Done(); i++) sum += v.Visit(i);
  return sum;
}


// A virtual the class inherits (pure in its base) and a noexcept one: the
// @implements subclass overrides both.
class Shape {
 public:
  virtual ~Shape() = default;
  virtual int64_t Area() const = 0;
};
class Polygon : public Shape {
 public:
  virtual int64_t Sides() const noexcept = 0;
};
inline int64_t Describe(const Polygon& p) { return p.Area() * 10 + p.Sides(); }

}  // namespace demo
