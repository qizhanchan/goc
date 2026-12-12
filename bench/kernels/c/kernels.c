// The C version of kernels_test.goc, built with clang -O2.
#include <math.h>
#include <stdint.h>

#include "../../cbench.h"

enum { GRID = 512, REDUCE = 1 << 20, SORTN = 100000, FFTN = 4096 };

static double *src, *dst, *xs_sum, *xs_max, *re, *im;
static int64_t *sort_src, *sort_work;

static void stencil(const double* s, double* d) {
  for (int i = 1; i < GRID - 1; i++) {
    const double* up = s + (i - 1) * GRID;
    const double* mid = s + i * GRID;
    const double* down = s + (i + 1) * GRID;
    double* out = d + i * GRID;
    for (int j = 1; j < GRID - 1; j++)
      out[j] = 0.25 * (up[j] + down[j] + mid[j - 1] + mid[j + 1]);
  }
}

static double sum(const double* xs, long n) {
  double s = 0;
  for (long i = 0; i < n; i++) s += xs[i];
  return s;
}

static double max_of(const double* xs, long n) {
  double m = xs[0];
  for (long i = 1; i < n; i++)
    if (xs[i] > m) m = xs[i];
  return m;
}

static uint64_t rng_next(uint64_t* state) {
  uint64_t x = *state;
  x ^= x >> 12;
  x ^= x << 25;
  x ^= x >> 27;
  *state = x;
  return x * 2685821657736338717ULL;
}

static double rng_float(uint64_t* state) {
  return (double)(rng_next(state) >> 11) * (1.0 / 9007199254740992.0);
}

static double monte_carlo_pi(uint64_t* state, long n) {
  long inside = 0;
  for (long i = 0; i < n; i++) {
    double x = rng_float(state);
    double y = rng_float(state);
    if (x * x + y * y < 1) inside++;
  }
  return 4 * (double)inside / (double)n;
}

static int cmp_i64(const void* a, const void* b) {
  int64_t x = *(const int64_t*)a, y = *(const int64_t*)b;
  return (x > y) - (x < y);
}

static void fft(double* r, double* m, int n) {
  int j = 0;
  for (int i = 1; i < n; i++) {
    int bit = n >> 1;
    for (; j & bit; bit >>= 1) j ^= bit;
    j ^= bit;
    if (i < j) {
      double t = r[i]; r[i] = r[j]; r[j] = t;
      t = m[i]; m[i] = m[j]; m[j] = t;
    }
  }
  for (int size = 2; size <= n; size <<= 1) {
    double ang = -2 * M_PI / size;
    double wr = cos(ang), wi = sin(ang);
    int half = size >> 1;
    for (int start = 0; start < n; start += size) {
      double cr = 1, ci = 0;
      for (int k = 0; k < half; k++) {
        int a = start + k, c = a + half;
        double tr = r[c] * cr - m[c] * ci;
        double ti = r[c] * ci + m[c] * cr;
        r[c] = r[a] - tr;
        m[c] = m[a] - ti;
        r[a] += tr;
        m[a] += ti;
        double nr = cr * wr - ci * wi;
        ci = cr * wi + ci * wr;
        cr = nr;
      }
    }
  }
}

static void setup(void) {
  src = malloc(GRID * GRID * sizeof(double));
  dst = calloc(GRID * GRID, sizeof(double));
  for (int i = 0; i < GRID * GRID; i++) src[i] = (double)(i % 13) * 0.5;
  xs_sum = malloc(REDUCE * sizeof(double));
  xs_max = malloc(REDUCE * sizeof(double));
  for (long i = 0; i < REDUCE; i++) {
    xs_sum[i] = (double)(i % 17) * 0.125;
    xs_max[i] = (double)((i * 7919) % 10007) * 0.5;
  }
  sort_src = malloc(SORTN * sizeof(int64_t));
  sort_work = malloc(SORTN * sizeof(int64_t));
  uint64_t state = 88172645463325252ULL;
  for (int i = 0; i < SORTN; i++) sort_src[i] = (int64_t)(rng_next(&state) >> 1);
  re = malloc(FFTN * sizeof(double));
  im = malloc(FFTN * sizeof(double));
}

static void BenchmarkStencil(long n) {
  for (long i = 0; i < n; i++) stencil(src, dst);
  bench_sink = dst[GRID + 1];
}
static void BenchmarkSum(long n) {
  double s = 0;
  for (long i = 0; i < n; i++) s += sum(xs_sum, REDUCE);
  bench_sink = s;
}
static void BenchmarkMax(long n) {
  double s = 0;
  for (long i = 0; i < n; i++) s += max_of(xs_max, REDUCE);
  bench_sink = s;
}
static void BenchmarkMonteCarlo(long n) {
  uint64_t state = 88172645463325252ULL;
  double s = 0;
  for (long i = 0; i < n; i++) s += monte_carlo_pi(&state, 100000);
  bench_sink = s;
}
// The copy is timed too here (C has no StopTimer); it's ~1% of the sort.
static void BenchmarkSort(long n) {
  for (long i = 0; i < n; i++) {
    memcpy(sort_work, sort_src, SORTN * sizeof(int64_t));
    qsort(sort_work, SORTN, sizeof(int64_t), cmp_i64);
  }
  bench_sink = (double)sort_work[0];
}
static void BenchmarkFFT(long n) {
  for (long i = 0; i < n; i++) {
    for (int k = 0; k < FFTN; k++) {
      re[k] = (double)(k % 7) - 3;
      im[k] = 0;
    }
    fft(re, im, FFTN);
  }
  bench_sink = re[1];
}

int main(int argc, char** argv) {
  bench_t benches[] = {{"BenchmarkStencil", BenchmarkStencil},
                       {"BenchmarkSum", BenchmarkSum},
                       {"BenchmarkMax", BenchmarkMax},
                       {"BenchmarkMonteCarlo", BenchmarkMonteCarlo},
                       {"BenchmarkSort", BenchmarkSort},
                       {"BenchmarkFFT", BenchmarkFFT}};
  return bench_main(argc, argv, benches, 6, setup);
}
