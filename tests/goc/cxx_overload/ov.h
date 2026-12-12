#pragma once
namespace ov {
inline int pick(int a, int b) { return a + b; }
inline int pick(double a, double b) { return (int)(a * b); }
inline int pick(const char* s, int n) { return n * 10; }
}
