// The C version of matmul_test.goc, built with clang -O2.
#include "../../cbench.h"

enum { N = 256 };
static double *a, *b, *c;

static void matmul_ijk(const double* x, const double* y, double* z) {
  for (int i = 0; i < N; i++)
    for (int j = 0; j < N; j++) {
      double s = 0;
      for (int k = 0; k < N; k++) s += x[i * N + k] * y[k * N + j];
      z[i * N + j] = s;
    }
}

static void matmul_ikj(const double* restrict x, const double* restrict y,
                       double* restrict z) {
  for (int i = 0; i < N * N; i++) z[i] = 0;
  for (int i = 0; i < N; i++)
    for (int k = 0; k < N; k++) {
      double aik = x[i * N + k];
      for (int j = 0; j < N; j++) z[i * N + j] += aik * y[k * N + j];
    }
}

static void axpy_row(double alpha, const double* x, double* y, int len) {
  for (int j = 0; j < len; j++) y[j] += alpha * x[j];
}

static void matmul_rows(const double* x, const double* y, double* z) {
  for (int i = 0; i < N * N; i++) z[i] = 0;
  for (int i = 0; i < N; i++)
    for (int k = 0; k < N; k++) axpy_row(x[i * N + k], y + k * N, z + i * N, N);
}

static void setup(void) {
  a = malloc(N * N * sizeof(double));
  b = malloc(N * N * sizeof(double));
  c = malloc(N * N * sizeof(double));
  for (int i = 0; i < N * N; i++) a[i] = b[i] = (double)(i % 11) * 0.25;
}

static void BenchmarkMatmulIJK(long n) {
  for (long i = 0; i < n; i++) matmul_ijk(a, b, c);
  bench_sink = c[1];
}

static void BenchmarkMatmulIKJ(long n) {
  for (long i = 0; i < n; i++) matmul_ikj(a, b, c);
  bench_sink = c[1];
}

static void BenchmarkMatmulRows(long n) {
  for (long i = 0; i < n; i++) matmul_rows(a, b, c);
  bench_sink = c[1];
}

int main(int argc, char** argv) {
  bench_t benches[] = {{"BenchmarkMatmulIJK", BenchmarkMatmulIJK},
                       {"BenchmarkMatmulIKJ", BenchmarkMatmulIKJ},
                       {"BenchmarkMatmulRows", BenchmarkMatmulRows}};
  return bench_main(argc, argv, benches, 3, setup);
}
