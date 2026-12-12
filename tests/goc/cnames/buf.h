#pragma once
#include <stdint.h>
#include <string.h>

// A C API with an untyped buffer, as C libraries have.
static inline int64_t fill(void* buf, int64_t n, int64_t value) {
  int64_t* p = (int64_t*)buf;
  for (int64_t i = 0; i < n; ++i) p[i] = value;
  return n;
}
static inline int64_t raw_len(const void* buf) { return buf ? 1 : 0; }
