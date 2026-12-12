// What goc_alloc and goc_free add to malloc and free, measured alone: a ring
// of live objects of mixed small sizes, one freed and one allocated per
// step, through malloc/free or through goc_alloc/goc_free at a given heap
// profile rate. bench/heapsample/hooks.sh builds it against a runtime.
//
//   hooks MODE RATE THREADS
//
// MODE is malloc or goc; RATE is passed to goc_prof_set_heap_rate (-1 keeps
// the default). Prints the best of 5 runs in ns per alloc+free pair.
#include <pthread.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

extern "C" {
void* goc_alloc(int64_t size, int64_t align);
void goc_free(void* ptr);
void goc_prof_set_heap_rate(int64_t bytes);
int64_t goc_alloc_stats_live(void);
}

namespace {

constexpr int kRing = 256;
constexpr long kSteps = 20000000;
bool g_goc = false;

double now_ns() {
  struct timespec ts;
  clock_gettime(CLOCK_MONOTONIC, &ts);
  return ts.tv_sec * 1e9 + ts.tv_nsec;
}

void* run(void*) {
  void* ring[kRing] = {};
  uint32_t x = 12345;
  for (long i = 0; i < kSteps; i++) {
    x = x * 1664525u + 1013904223u;
    size_t sz = 16 + ((x >> 24) & 0xf0);  // 16..256
    int k = static_cast<int>(i & (kRing - 1));
    if (g_goc) {
      goc_free(ring[k]);
      ring[k] = goc_alloc(static_cast<int64_t>(sz), 8);
    } else {
      free(ring[k]);
      ring[k] = malloc(sz);
    }
    static_cast<char*>(ring[k])[0] = static_cast<char>(i);
  }
  for (int k = 0; k < kRing; k++) {
    if (g_goc) {
      goc_free(ring[k]);
    } else {
      free(ring[k]);
    }
  }
  return nullptr;
}

}  // namespace

int main(int argc, char** argv) {
  if (argc < 4) {
    fprintf(stderr, "usage: hooks malloc|goc RATE THREADS\n");
    return 2;
  }
  g_goc = strcmp(argv[1], "goc") == 0;
  long rate = atol(argv[2]);
  int threads = atoi(argv[3]);
  if (threads < 1) threads = 1;
  if (g_goc && rate >= 0) goc_prof_set_heap_rate(rate);
  double best = 1e300;
  for (int rep = 0; rep < 5; rep++) {
    double t0 = now_ns();
    pthread_t th[64];
    int n = threads > 64 ? 64 : threads;
    for (int i = 1; i < n; i++) pthread_create(&th[i], nullptr, run, nullptr);
    run(nullptr);
    for (int i = 1; i < n; i++) pthread_join(th[i], nullptr);
    double ns = (now_ns() - t0) / kSteps;
    if (ns < best) best = ns;
  }
  printf("%s rate=%s threads=%d: %.2f ns per alloc+free", argv[1], argv[2], threads, best);
  if (g_goc) printf(" (live %lld)", static_cast<long long>(goc_alloc_stats_live()));
  printf("\n");
  return 0;
}
