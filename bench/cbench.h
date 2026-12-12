// The C side of goc's benchmarks: every benchmark has a
// goc, a Go and a C version, and `goc bench -compare` runs all three.
//
// A benchmark is a function `void BenchmarkX(long n)` that does its work `n`
// times; `bench_main` sizes `n` the way Go's testing package does and prints
// lines in `go test -bench` format. Flags: -bench=regexp (substring match),
// -benchtime=1s or =Nx, -count=n. Setup that shouldn't be timed goes in
// `bench_setup`, called once before any benchmark runs.
#ifndef GOC_BENCH_CBENCH_H_
#define GOC_BENCH_CBENCH_H_

#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <unistd.h>

typedef struct {
  const char* name;
  void (*fn)(long n);
} bench_t;

// Results written here can't be optimized away.
static volatile double bench_sink;

static long long bench_now_ns(void) {
  struct timespec ts;
  clock_gettime(CLOCK_MONOTONIC, &ts);
  return (long long)ts.tv_sec * 1000000000LL + ts.tv_nsec;
}

static long long bench_run(void (*fn)(long), long n) {
  long long t0 = bench_now_ns();
  fn(n);
  return bench_now_ns() - t0;
}

static void bench_print(const char* name, long n, double ns) {
  long procs = sysconf(_SC_NPROCESSORS_ONLN);
  char label[256];
  if (procs > 1) {
    snprintf(label, sizeof label, "%s-%ld", name, procs);
  } else {
    snprintf(label, sizeof label, "%s", name);
  }
  double y = ns < 0 ? -ns : ns;
  const char* fmt = y == 0 || y >= 999.95 ? "%10.0f ns/op"
                    : y >= 99.995         ? "%12.1f ns/op"
                    : y >= 9.9995         ? "%13.2f ns/op"
                    : y >= 0.99995        ? "%14.3f ns/op"
                                          : "%15.4f ns/op";
  printf("%-24s\t%8ld\t", label, n);
  printf(fmt, ns);
  printf("\n");
  fflush(stdout);
}

static int bench_main(int argc, char** argv, const bench_t* benches, int count,
                      void (*setup)(void)) {
  const char* filter = "";
  double benchtime_ns = 1e9;
  long fixed_n = 0;
  int repeat = 1;
  for (int i = 1; i < argc; i++) {
    const char* a = argv[i];
    while (*a == '-') a++;
    if (strncmp(a, "test.", 5) == 0) a += 5;
    if (strncmp(a, "bench=", 6) == 0) {
      filter = a + 6;
      if (strcmp(filter, ".") == 0) filter = "";
    } else if (strncmp(a, "benchtime=", 10) == 0) {
      const char* v = a + 10;
      size_t len = strlen(v);
      if (len && v[len - 1] == 'x') {
        fixed_n = atol(v);
      } else if (len > 2 && strcmp(v + len - 2, "ms") == 0) {
        benchtime_ns = atof(v) * 1e6;
      } else {
        benchtime_ns = atof(v) * 1e9;
      }
    } else if (strncmp(a, "count=", 6) == 0) {
      repeat = atoi(a + 6);
    }
  }
  if (setup) setup();
  printf("goos: %s\ngoarch: %s\n",
#if defined(__APPLE__)
         "darwin",
#else
         "linux",
#endif
#if defined(__aarch64__)
         "arm64"
#else
         "amd64"
#endif
  );
  for (int b = 0; b < count; b++) {
    if (*filter && !strstr(benches[b].name, filter)) continue;
    for (int r = 0; r < repeat; r++) {
      long n = 1;
      long long t = bench_run(benches[b].fn, n);
      if (fixed_n > 0) {
        n = fixed_n;
        t = bench_run(benches[b].fn, n);
      } else {
        while (t < benchtime_ns && n < 1000000000) {
          long long prev = t > 0 ? t : 1;
          long long pred = (long long)(benchtime_ns * 1.2 * n / prev);
          if (pred > n * 100LL) pred = n * 100LL;
          if (pred < n + 1) pred = n + 1;
          if (pred > 1000000000) pred = 1000000000;
          n = (long)pred;
          t = bench_run(benches[b].fn, n);
        }
      }
      bench_print(benches[b].name, n, (double)t / n);
    }
  }
  printf("PASS\n");
  return 0;
}

#endif  // GOC_BENCH_CBENCH_H_
