// C++ objects held in structs, arrays and globals.
#pragma once
#include <cstdio>
namespace xq {
struct Cfg {
  const int limit = 7;
  int used = 0;
};
struct Ctor {
  int v;
  Ctor() : v(42) {}
  int get() const { return v; }
};
struct alignas(64) Wide {
  int x = 1;
  unsigned long long addr() const { return (unsigned long long)(void*)this; }
};
}
