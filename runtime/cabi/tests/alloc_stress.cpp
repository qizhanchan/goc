// Stress tests for goc_alloc / goc_free / goc_realloc and the small-object
// allocator behind them (rt_alloc.inc). scripts/rt_stress.sh builds this
// one three ways: against the ASan runtime (malloc underneath), the plain
// runtime and the TSan runtime (the small-object allocator underneath).
//
// Every object is filled with its own tag and checked before it is freed,
// so two live objects sharing memory, or an object handed out while still
// live, show up as a wrong tag.
//
//   local    one thread: random sizes, random frees, a live set
//   remote   producers allocate, consumers on other threads free (each
//            object's page gets its frees from a thread that does not own it)
//   churn    short-lived threads allocate and exit; the main thread frees
//            their objects later, and new threads take their heaps over
//   realloc  grow and shrink through size classes, content kept
//   release  threads give their memory back while others allocate and free;
//            then what is given back once everything is freed, by this
//            thread and by exited ones whose objects it frees
//   idle     threads that sleep: their empty pages are the system's, objects
//            others hold or free meanwhile are untouched, and they go on
//   holes    memory given back out of pages that hold live objects: those are
//            untouched, the rest is the system's, and it is handed out again
//   live     the live count is back to where it started
#include "goc_rt.h"

#include <atomic>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <deque>
#include <mutex>
#include <set>
#include <thread>
#include <vector>

#include <sys/mman.h>
#include <unistd.h>

extern "C" int64_t goc_alloc_stats_live(void);
extern "C" int64_t goc_release_memory(void);

#if defined(__has_feature)
#if __has_feature(address_sanitizer)
#define ALLOC_IS_MALLOC 1
#endif
#endif

namespace {

int iters(int dflt) {
  const char* s = std::getenv("RT_STRESS_ITERS");
  return s ? std::atoi(s) : dflt;
}

int failures = 0;

void fail(const char* what, uint64_t tag) {
  if (failures++ < 10) std::fprintf(stderr, "alloc_stress: %s (tag %llu)\n", what, (unsigned long long)tag);
}

struct Obj {
  uint8_t* p;
  int64_t n;
  uint64_t tag;
};

uint64_t rng_next(uint64_t& s) {
  s ^= s << 13;
  s ^= s >> 7;
  s ^= s << 17;
  return s;
}

// Sizes weighted to small ones, some past the small-object limit.
int64_t pick_size(uint64_t& s) {
  uint64_t r = rng_next(s);
  switch (r % 8) {
    case 0: return static_cast<int64_t>(r >> 8) % 16 + 1;
    case 1:
    case 2: return static_cast<int64_t>(r >> 8) % 256 + 1;
    case 3:
    case 4: return static_cast<int64_t>(r >> 8) % 1024 + 1;
    case 5: return static_cast<int64_t>(r >> 8) % 4096 + 1;
    case 6: return static_cast<int64_t>(r >> 8) % 20000 + 1;
    default: return 24;
  }
}

void fill(const Obj& o) {
  for (int64_t i = 0; i < o.n; i++) o.p[i] = static_cast<uint8_t>(o.tag * 131 + static_cast<uint64_t>(i));
}

bool check(const Obj& o) {
  for (int64_t i = 0; i < o.n; i++) {
    if (o.p[i] != static_cast<uint8_t>(o.tag * 131 + static_cast<uint64_t>(i))) return false;
  }
  return true;
}

Obj make(uint64_t& s, uint64_t tag) {
  Obj o;
  o.n = pick_size(s);
  o.tag = tag;
  int64_t align = (rng_next(s) % 16 == 0) ? 32 : 8;
  o.p = static_cast<uint8_t*>(goc_alloc(o.n, align));
  if (reinterpret_cast<uintptr_t>(o.p) % static_cast<uintptr_t>(align) != 0) fail("misaligned", tag);
  fill(o);
  return o;
}

void drop(const Obj& o) {
  if (!check(o)) fail("object changed while live", o.tag);
  goc_free(o.p);
}

void test_local() {
  uint64_t s = 0x9e3779b97f4a7c15ULL;
  std::vector<Obj> live;
  int n = iters(1000) * 200;
  uint64_t tag = 1;
  for (int i = 0; i < n; i++) {
    if (live.size() < 2000 && (live.empty() || rng_next(s) % 3 != 0)) {
      live.push_back(make(s, tag++));
    } else {
      size_t k = rng_next(s) % live.size();
      drop(live[k]);
      live[k] = live.back();
      live.pop_back();
    }
  }
  for (const Obj& o : live) drop(o);
  std::printf("alloc_stress local: %s\n", failures ? "FAILED" : "ok");
}

struct Queue {
  std::mutex mu;
  std::deque<Obj> q;
  bool done = false;
};

void test_remote() {
  const int kProducers = 4, kConsumers = 4;
  int per = iters(1000) * 50;
  Queue qs[kConsumers];
  std::vector<std::thread> ts;
  std::atomic<int> producers_left{kProducers};
  for (int p = 0; p < kProducers; p++) {
    ts.emplace_back([&, p] {
      uint64_t s = 0x1234567ULL * static_cast<uint64_t>(p + 1);
      std::vector<Obj> mine;
      for (int i = 0; i < per; i++) {
        Obj o = make(s, (static_cast<uint64_t>(p) << 40) | static_cast<uint64_t>(i));
        // Some stay local (freed here, mixing local and remote frees on
        // the same pages), the rest go to a consumer.
        if (rng_next(s) % 4 == 0) {
          mine.push_back(o);
          if (mine.size() > 64) {
            drop(mine.front());
            mine.erase(mine.begin());
          }
          continue;
        }
        Queue& q = qs[rng_next(s) % kConsumers];
        std::lock_guard<std::mutex> lk(q.mu);
        q.q.push_back(o);
      }
      for (const Obj& o : mine) drop(o);
      if (producers_left.fetch_sub(1) == 1) {
        for (Queue& q : qs) {
          std::lock_guard<std::mutex> lk(q.mu);
          q.done = true;
        }
      }
    });
  }
  for (int c = 0; c < kConsumers; c++) {
    ts.emplace_back([&, c] {
      Queue& q = qs[c];
      uint64_t s = 0xabcdefULL * static_cast<uint64_t>(c + 1);
      for (;;) {
        Obj o;
        {
          std::lock_guard<std::mutex> lk(q.mu);
          if (q.q.empty()) {
            if (q.done) break;
            o.p = nullptr;
          } else {
            o = q.q.front();
            q.q.pop_front();
          }
        }
        if (!o.p) {
          std::this_thread::yield();
          continue;
        }
        drop(o);
        // Consumers allocate too, so their own pages see remote frees
        // from no one and local frees interleaved with draining.
        Obj x = make(s, 0xffff000000000000ULL | static_cast<uint64_t>(c));
        drop(x);
      }
    });
  }
  for (auto& t : ts) t.join();
  std::printf("alloc_stress remote: %s\n", failures ? "FAILED" : "ok");
}

void test_churn() {
  int rounds = iters(1000) / 5 + 10;
  std::vector<Obj> keep;
  for (int r = 0; r < rounds; r++) {
    std::mutex mu;
    std::vector<std::thread> ts;
    for (int t = 0; t < 4; t++) {
      ts.emplace_back([&, r, t] {
        uint64_t s = static_cast<uint64_t>(r * 7 + t + 1) * 0x2545F4914F6CDD1DULL;
        std::vector<Obj> local;
        for (int i = 0; i < 300; i++) {
          Obj o = make(s, (static_cast<uint64_t>(r) << 32) | static_cast<uint64_t>(t * 1000 + i));
          if (i % 3 == 0) {
            std::lock_guard<std::mutex> lk(mu);
            keep.push_back(o);  // freed by another thread, after this one exits
          } else {
            local.push_back(o);
          }
        }
        for (size_t i = 0; i < local.size(); i += 2) drop(local[i]);
        // The odd ones go to the main thread too.
        std::lock_guard<std::mutex> lk(mu);
        for (size_t i = 1; i < local.size(); i += 2) keep.push_back(local[i]);
      });
    }
    for (auto& t : ts) t.join();
    // Free half now, half next round (after more threads took heaps over).
    size_t half = keep.size() / 2;
    for (size_t i = 0; i < half; i++) drop(keep[i]);
    keep.erase(keep.begin(), keep.begin() + static_cast<long>(half));
  }
  for (const Obj& o : keep) drop(o);
  std::printf("alloc_stress churn: %s\n", failures ? "FAILED" : "ok");
}

void test_realloc() {
  uint64_t s = 42;
  int n = iters(1000) * 5;
  for (int i = 0; i < n; i++) {
    int64_t sz = 1 + static_cast<int64_t>(rng_next(s) % 64);
    auto* p = static_cast<uint8_t*>(goc_alloc(sz, 8));
    for (int64_t k = 0; k < sz; k++) p[k] = static_cast<uint8_t>(k * 7 + i);
    for (int step = 0; step < 6; step++) {
      int64_t ns = (rng_next(s) % 3 == 0) ? sz / 2 + 1 : sz * 3;
      p = static_cast<uint8_t*>(goc_realloc(p, sz, ns, 8));
      int64_t keep = sz < ns ? sz : ns;
      for (int64_t k = 0; k < keep; k++) {
        if (p[k] != static_cast<uint8_t>(k * 7 + i)) {
          fail("realloc lost content", static_cast<uint64_t>(i));
          break;
        }
      }
      for (int64_t k = keep; k < ns; k++) p[k] = static_cast<uint8_t>(k * 7 + i);
      sz = ns;
    }
    goc_free(p);
  }
  std::printf("alloc_stress realloc: %s\n", failures ? "FAILED" : "ok");
}

void test_release() {
  // The objects of each thread are freed by the next, so pages empty on
  // their owner, on its release and after its exit.
  constexpr int kThreads = 4;
  std::mutex mu[kThreads];
  std::vector<Obj> box[kThreads];
  std::vector<std::thread> ts;
  int n = iters(1000) * 20;
  for (int t = 0; t < kThreads; t++) {
    ts.emplace_back([&, t] {
      uint64_t s = static_cast<uint64_t>(t + 1) * 0x9e3779b97f4a7c15ULL;
      std::vector<Obj> local;
      for (int i = 0; i < n; i++) {
        Obj o = make(s, (static_cast<uint64_t>(t) << 40) | static_cast<uint64_t>(i));
        if (i % 2 == 0) {
          std::lock_guard<std::mutex> lk(mu[t]);
          box[t].push_back(o);
        } else {
          local.push_back(o);
        }
        if (i % 500 == 499) {
          std::vector<Obj> got;
          {
            std::lock_guard<std::mutex> lk(mu[(t + 1) % kThreads]);
            got.swap(box[(t + 1) % kThreads]);
          }
          for (const Obj& g : got) drop(g);
          for (const Obj& l : local) drop(l);
          local.clear();
          goc_release_memory();
        }
      }
      for (const Obj& l : local) drop(l);
    });
  }
  for (auto& t : ts) t.join();
  for (auto& b : box) {
    for (const Obj& o : b) drop(o);
  }
  goc_release_memory();

  // 16 MB from this thread and 16 MB from one that has exited: under what is
  // kept, so nothing goes back before it is asked for.
  constexpr int kCount = 16384;
  constexpr int64_t kSize = 1024;
  std::vector<void*> mine, gone;
  std::thread([&] {
    for (int i = 0; i < kCount; i++) gone.push_back(goc_alloc(kSize, 8));
  }).join();
  for (int i = 0; i < kCount; i++) mine.push_back(goc_alloc(kSize, 8));
  int64_t early = goc_release_memory();
  for (void* p : mine) goc_free(p);
  for (void* p : gone) goc_free(p);
  int64_t got = goc_release_memory(), again = goc_release_memory();
#if defined(ALLOC_IS_MALLOC)
  int64_t want = 0;
#else
  int64_t want = 2 * kCount * kSize;
#endif
  if (early > (4 << 20) || got < want || again != 0) {
    std::fprintf(stderr, "alloc_stress release: %lld, %lld, %lld bytes given back, want about 0, at least %lld, 0\n",
                 (long long)early, (long long)got, (long long)again, (long long)want);
    failures++;
  }
  std::printf("alloc_stress release: %s\n", failures ? "FAILED" : "ok");
}

// Whether the system page of a is in memory.
bool resident(uintptr_t a) {
  uintptr_t os = static_cast<uintptr_t>(::sysconf(_SC_PAGESIZE));
#if defined(__APPLE__)
  char v = 0;
#else
  unsigned char v = 0;
#endif
  return ::mincore(reinterpret_cast<void*>(a & ~(os - 1)), 1, &v) == 0 && (v & 1) != 0;
}

void test_idle() {
  constexpr int kThreads = 16, kRounds = 2;
  static int32_t word;
  word = 0;
  std::atomic<int> asleep{0};
  std::vector<Obj> kept[kThreads];
  std::vector<uintptr_t> empty[kThreads];
  std::vector<std::thread> ts;
  for (int t = 0; t < kThreads; t++) {
    ts.emplace_back([&, t] {
      uint64_t s = static_cast<uint64_t>(t + 1) * 0x9e3779b97f4a7c15ULL;
      for (int r = 0; r < kRounds; r++) {
        // One size whose objects all go, another of which others get some.
        std::vector<void*> gone;
        for (int i = 0; i < 100; i++) gone.push_back(goc_alloc(3000, 8));
        empty[t].clear();
        for (void* p : gone) {
          std::memset(p, 7, 3000);
          empty[t].push_back(reinterpret_cast<uintptr_t>(p));
        }
        for (int i = 0; i < 200; i++) {
          Obj o;
          o.n = 100;
          o.tag = rng_next(s);
          o.p = static_cast<uint8_t*>(goc_alloc(o.n, 8));
          fill(o);
          if (i % 4 == 0) {
            kept[t].push_back(o);
          } else {
            drop(o);
          }
        }
        for (void* p : gone) goc_free(p);
        asleep++;
        while (__atomic_load_n(&word, __ATOMIC_SEQ_CST) == r) goc_futex_wait(&word, r, -1);
      }
    });
  }
  for (int r = 0; r < kRounds; r++) {
    while (asleep < kThreads * (r + 1)) std::this_thread::yield();
    // Freed while their threads give pages back, or sleep.
    for (int k = 0; k < 25; k++) {
      for (auto& v : kept) {
        drop(v.back());
        v.pop_back();
      }
      ::usleep(44000);
    }
    ::usleep(200000);
#if !defined(ALLOC_IS_MALLOC)
    int in = 0, all = 0;
    for (auto& v : empty) {
      for (uintptr_t a : v) {
        in += resident(a);
        all++;
      }
    }
    // The heap profiler's samples lie elsewhere, and full pages went to the
    // pool, 32 MB of which stay; a thread's current page is one of five here.
    if (in == all) {
      std::fprintf(stderr, "alloc_stress idle: %d of %d objects' memory still resident\n", in, all);
      failures++;
    }
#endif
    __atomic_store_n(&word, r + 1, __ATOMIC_SEQ_CST);
    goc_futex_wake(&word);
  }
  for (auto& t : ts) t.join();
  for (auto& v : kept) {
    for (const Obj& o : v) drop(o);
  }
  std::printf("alloc_stress idle: %s\n", failures ? "FAILED" : "ok");
}

// How many bytes of the system pages that objects lie on are resident.
size_t resident_bytes(const std::vector<uintptr_t>& objs, size_t size) {
  const uintptr_t span = static_cast<uintptr_t>(::sysconf(_SC_PAGESIZE));
  std::set<uintptr_t> pages;
  for (uintptr_t a : objs) {
    pages.insert(a / span);
    pages.insert((a + size - 1) / span);
  }
  size_t n = 0;
  for (uintptr_t p : pages) n += resident(p * span) ? span : 0;
  return n;
}

void test_holes() {
  uint64_t s = 77;
  // Few live objects of every size: most of their pages' memory goes back.
  for (int64_t size : {16, 48, 208, 1024, 1792, 4096}) {
    std::vector<Obj> live;
    std::vector<uintptr_t> all;
    std::vector<Obj> objs;
    for (int64_t i = 0; i < (int64_t{8} << 20) / size; i++) {
      Obj o{static_cast<uint8_t*>(goc_alloc(size, 8)), size, rng_next(s)};
      fill(o);
      // Objects lie at 128 + i * size of a 64 KB page. What does not is no
      // page's: every so often the profiler's countdown runs out, and that
      // object comes from the sampled range or from malloc.
      uintptr_t at = reinterpret_cast<uintptr_t>(o.p) & 0xffff;
      if (at >= 128 && (at - 128) % static_cast<uintptr_t>(size) == 0) all.push_back(reinterpret_cast<uintptr_t>(o.p));
      objs.push_back(o);
    }
#if !defined(ALLOC_IS_MALLOC)
    if (all.size() < objs.size() / 10 * 9) {
      std::fprintf(stderr, "alloc_stress holes: size %lld: %zu of %zu objects on pages\n", (long long)size, all.size(),
                   objs.size());
      failures++;
    }
#endif
    size_t before = resident_bytes(all, static_cast<size_t>(size));
    // One in each 256 KB or so: a page in four has one.
    for (size_t i = 0; i < objs.size(); i++) {
      if (i % static_cast<size_t>((256 << 10) / size) == 7) {
        live.push_back(objs[i]);
      } else {
        drop(objs[i]);
      }
    }
    goc_release_memory();
    size_t after = resident_bytes(all, static_cast<size_t>(size));
#if !defined(ALLOC_IS_MALLOC)
    // At most the header's span and the object's (two, if it lies across).
    size_t most = live.size() * 3 * static_cast<size_t>(::sysconf(_SC_PAGESIZE));
    if (after > most) {
      std::fprintf(stderr, "alloc_stress holes: size %lld: %zu bytes resident, then %zu; want at most %zu\n",
                   (long long)size, before, after, most);
      failures++;
    }
#endif
    (void)before;
    (void)after;
    for (const Obj& o : live) drop(o);
  }
  // Pages in every state: allocate, free at random, give back, go on.
  std::vector<Obj> live;
  for (int r = 0, n = iters(1000) / 5 + 20; r < n; r++) {
    size_t want = rng_next(s) % 6000;
    while (live.size() < want) {
      Obj o{nullptr, r % 3 ? pick_size(s) : int64_t{16} << (rng_next(s) % 9), rng_next(s)};
      o.p = static_cast<uint8_t*>(goc_alloc(o.n, 8));
      fill(o);
      live.push_back(o);
    }
    size_t keep = rng_next(s) % 4 ? rng_next(s) % (live.size() + 1) : live.size() / 50;
    while (live.size() > keep) {
      size_t i = rng_next(s) % live.size();
      drop(live[i]);
      live[i] = live.back();
      live.pop_back();
    }
    if (rng_next(s) % 8 == 0 && !live.empty()) {
      // Freed by another thread, before or after the memory goes back.
      std::vector<Obj> some(live.end() - static_cast<std::ptrdiff_t>(live.size() / 2), live.end());
      live.resize(live.size() - some.size());
      std::thread t([&] {
        for (const Obj& o : some) drop(o);
      });
      if (rng_next(s) % 2) goc_release_memory();
      t.join();
    }
    goc_release_memory();
  }
  for (const Obj& o : live) drop(o);
  std::printf("alloc_stress holes: %s\n", failures ? "FAILED" : "ok");
}

}  // namespace

int main(int argc, char** argv) {
  const char* only = argc > 1 ? argv[1] : nullptr;
  int64_t live0 = goc_alloc_stats_live();
  if (!only || !std::strcmp(only, "local")) test_local();
  if (!only || !std::strcmp(only, "remote")) test_remote();
  if (!only || !std::strcmp(only, "churn")) test_churn();
  if (!only || !std::strcmp(only, "realloc")) test_realloc();
  if (!only || !std::strcmp(only, "release")) test_release();
  if (!only || !std::strcmp(only, "idle")) test_idle();
  if (!only || !std::strcmp(only, "holes")) test_holes();
  int64_t live1 = goc_alloc_stats_live();
  if (live1 != live0) {
    std::fprintf(stderr, "alloc_stress live: %lld before, %lld after\n", (long long)live0, (long long)live1);
    failures++;
  } else {
    std::printf("alloc_stress live: ok\n");
  }
  return failures ? 1 : 0;
}
