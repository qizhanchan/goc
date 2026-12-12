#pragma once
#include <cstdint>

namespace geo {
// A C++ interface implemented in goc.
class Shape {
 public:
  virtual ~Shape() = default;
  virtual auto Area() const -> double = 0;
  virtual auto Sides() const -> int64_t { return 0; }
};

// C++ code calling back into the implementation through the vtable.
inline auto TotalArea(const Shape& a, const Shape& b) -> double {
  return a.Area() + b.Area();
}
inline auto SidesOf(const Shape& s) -> int64_t { return s.Sides(); }
}  // namespace geo
