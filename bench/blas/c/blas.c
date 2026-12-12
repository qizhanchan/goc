// The C version of blas_test.goc. Built with clang -O2; links the system
// CBLAS.
#include "../../cbench.h"
#include "../cblas_shim.h"

enum { SIZE = 1 << 20 };
static double *x, *y, *xs, *ys;

static void setup(void) {
  x = malloc(SIZE * sizeof(double));
  y = malloc(SIZE * sizeof(double));
  xs = malloc(16 * sizeof(double));
  ys = malloc(16 * sizeof(double));
  for (long i = 0; i < SIZE; i++) x[i] = y[i] = (double)(i % 7) * 0.5;
  for (long i = 0; i < 16; i++) xs[i] = ys[i] = (double)(i % 7) * 0.5;
}

static void BenchmarkDotBLAS(long n) {
  double s = 0;
  for (long i = 0; i < n; i++) s += cblas_ddot(SIZE, x, 1, y, 1);
  bench_sink = s;
}
static void BenchmarkAxpyBLAS(long n) {
  for (long i = 0; i < n; i++) cblas_daxpy(SIZE, 1e-9, x, 1, y, 1);
  bench_sink = y[3];
}
static void BenchmarkDotBLASSmall(long n) {
  double s = 0;
  for (long i = 0; i < n; i++) s += cblas_ddot(16, xs, 1, ys, 1);
  bench_sink = s;
}

int main(int argc, char** argv) {
  bench_t benches[] = {{"BenchmarkDotBLAS", BenchmarkDotBLAS},
                       {"BenchmarkAxpyBLAS", BenchmarkAxpyBLAS},
                       {"BenchmarkDotBLASSmall", BenchmarkDotBLASSmall}};
  return bench_main(argc, argv, benches, 3, setup);
}
