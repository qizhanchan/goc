// For tests/goc/fail_contract_const.goc: C functions that write through
// their pointers, read through const ones, and take a callback.
#pragma once
#include <stddef.h>
static inline void scale(long *p, size_t n) {
  for (size_t i = 0; i < n; i++) p[i] *= 2;
}
static inline long total(const long *p, size_t n) {
  long t = 0;
  for (size_t i = 0; i < n; i++) t += p[i];
  return t;
}
static inline void bump(long *p) { *p += 1; }
static inline long peek(const long *p) { return *p; }
static inline int run(void *cb, void *arg) { return cb != arg; }
static inline int runp(void *cb) { return cb != 0; }
