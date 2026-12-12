// C functions taking a pointer and a length, for contracts with slice
// parameters.
#pragma once
#include <stddef.h>
static inline long sum(const long *p, size_t n) {
  long t = 0;
  for (size_t i = 0; i < n; i++) t += p[i];
  return t;
}
static inline void fill(long *out, int count, long v) {
  for (int i = 0; i < count; i++) out[i] = v;
}
static inline int count_byte(const unsigned char *p, unsigned n, unsigned char b) {
  int c = 0;
  for (unsigned i = 0; i < n; i++) c += p[i] == b;
  return c;
}
