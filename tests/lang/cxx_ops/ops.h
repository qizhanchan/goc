// 32 2.14: C++ operators written as operators.
#pragma once
#include <memory>
namespace op {
class Vec3 {
 public:
  Vec3() {}
  Vec3(int a, int b, int c) { v_[0] = a; v_[1] = b; v_[2] = c; }
  bool operator==(const Vec3& o) const { return v_[0] == o.v_[0] && v_[1] == o.v_[1] && v_[2] == o.v_[2]; }
  int& operator[](int i) { return v_[i]; }
  const int& operator[](int i) const { return v_[i]; }
  int operator()(int k) const { return (v_[0] + v_[1] + v_[2]) * k; }
  Vec3 operator+(const Vec3& o) const { return Vec3(v_[0]+o.v_[0], v_[1]+o.v_[1], v_[2]+o.v_[2]); }
 private:
  int v_[3] = {0, 0, 0};
};
struct Box { int n = 4; };
struct Tag { int id = 0; };
inline bool operator==(const Tag& a, const Tag& b) { return a.id == b.id; }
inline std::unique_ptr<Box> MakeBox() { return std::make_unique<Box>(); }
}
