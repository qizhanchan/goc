// The C version of dot_test.goc, built with clang -O2.
#include "../../cbench.h"

enum { SIZE = 1 << 20 };
static double *x, *y;

static double dot(const double* a, const double* b, long n) {
  double s = 0;
  for (long i = 0; i < n; i++) s += a[i] * b[i];
  return s;
}

static void axpy(double alpha, const double* restrict xs, double* restrict ys,
                 long n) {
  for (long i = 0; i < n; i++) ys[i] += alpha * xs[i];
}

static void setup(void) {
  x = malloc(SIZE * sizeof(double));
  y = malloc(SIZE * sizeof(double));
  for (long i = 0; i < SIZE; i++) x[i] = y[i] = (double)(i % 7) * 0.5;
}

static void BenchmarkDot(long n) {
  double s = 0;
  for (long i = 0; i < n; i++) s += dot(x, y, SIZE);
  bench_sink = s;
}

static void BenchmarkAxpy(long n) {
  for (long i = 0; i < n; i++) axpy(1e-9, x, y, SIZE);
  bench_sink = y[3];
}

int main(int argc, char** argv) {
  bench_t benches[] = {{"BenchmarkDot", BenchmarkDot},
                       {"BenchmarkAxpy", BenchmarkAxpy}};
  return bench_main(argc, argv, benches, 2, setup);
}
