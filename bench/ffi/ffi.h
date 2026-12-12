// C functions the ffi benchmarks call.
// Each is kept out of line and opaque, so every call is a real call in the
// goc, Go (cgo) and C versions alike.
#ifndef GOC_BENCH_FFI_H_
#define GOC_BENCH_FFI_H_

#include <stddef.h>

#define FFI_OPAQUE __attribute__((noinline)) static

// The smallest call: an int in, an int out.
FFI_OPAQUE int ffi_add1(int x) {
  __asm__ volatile("" : "+r"(x));
  return x + 1;
}

// A NUL-terminated string in.
FFI_OPAQUE size_t ffi_len(const char* s) {
  __asm__ volatile("" : "+r"(s));
  size_t n = 0;
  while (s[n]) n++;
  return n;
}

// A buffer as pointer and length.
FFI_OPAQUE long ffi_sum(const int* p, size_t n) {
  __asm__ volatile("" : "+r"(p));
  long s = 0;
  for (size_t i = 0; i < n; i++) s += p[i];
  return s;
}

#endif  // GOC_BENCH_FFI_H_
