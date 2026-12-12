// 32 2.2: [[clang::lifetimebound]] and [[clang::lifetime_capture_by]].
#pragma once
namespace lt {
struct Item { int v; };
inline const Item& pick(const Item& a [[clang::lifetimebound]], const Item& b) { return a; }
inline const Item& raw(const Item& a, const Item& b) { return b; }
class Bag {
 public:
  void Keep(const Item& x [[clang::lifetime_capture_by(this)]]) { p_ = &x; }
  int Get() const { return p_ ? p_->v : -1; }
 private:
  const Item* p_ = nullptr;
};
}
