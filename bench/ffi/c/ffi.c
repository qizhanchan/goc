// The C version of ffi_test.goc, built with clang -O2.
#include "../../cbench.h"
#include "../ffi.h"

static const char text[] = "the quick brown fox";
static int v[16];

static void setup(void) {
  for (int i = 0; i < 16; i++) v[i] = i;
}

static void BenchmarkCall(long n) {
  int s = 0;
  for (long i = 0; i < n; i++) s += ffi_add1((int)i);
  bench_sink = s;
}

static void BenchmarkCallString(long n) {
  const char* volatile tp = text;
  const char* t = tp;
  size_t s = 0;
  for (long i = 0; i < n; i++) s += ffi_len(t);
  bench_sink = (double)s;
}

static void BenchmarkCallSlice(long n) {
  // Read through volatiles, so the buffer and its length are run-time
  // values, as the goc and Go versions' are, rather than constants clang
  // folds into ffi_sum.
  int* volatile vp = v;
  volatile size_t vn = 16;
  const int* p = vp;
  size_t len = vn;
  long s = 0;
  for (long i = 0; i < n; i++) s += ffi_sum(p, len);
  bench_sink = (double)s;
}

int main(int argc, char** argv) {
  bench_t benches[] = {{"BenchmarkCall", BenchmarkCall},
                       {"BenchmarkCallString", BenchmarkCallString},
                       {"BenchmarkCallSlice", BenchmarkCallSlice}};
  return bench_main(argc, argv, benches, 3, setup);
}
