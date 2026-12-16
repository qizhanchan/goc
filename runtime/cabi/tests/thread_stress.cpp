// Stress tests for the runtime's thread primitives (docs/spec 23, 14 W3),
// built against the ASan runtime by scripts/rt_stress.sh.
//
//   mutex   sync.Mutex (goc_mutex_*) under contention from several threads:
//           no increment is lost.
//   futex   goc_futex_wait/wake as a counter handed between two threads:
//           no wake is lost, and a timed wait times out.
//   sleep   goc_time_sleep sleeps at least as long as asked.
//   net     goc_net_read/write on a non-blocking socket pair wait for the
//           peer (poll), across threads, without losing bytes.
//   pool    goc_os_pool_run/join/go (the kept idle threads of
//           thread.Parallel, Both, Go): every job runs once, joins wait for
//           their job, jobs that wait for each other all get a thread, and
//           detached jobs run.
#include "goc_rt.h"

#include <atomic>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <fcntl.h>
#include <sys/socket.h>
#include <unistd.h>
#include <vector>

namespace {

int iters(int dflt) {
  const char* s = std::getenv("RT_STRESS_ITERS");
  return s ? std::atoi(s) : dflt;
}

struct MutexArg {
  GocMutex* m;
  int n;
};

void mutex_worker(void* p) {
  auto* a = static_cast<MutexArg*>(p);
  for (int i = 0; i < a->n; i++) {
    auto* v = static_cast<int64_t*>(goc_mutex_lock(a->m));
    *v += 1;
    goc_mutex_unlock(a->m);
  }
}

bool test_mutex() {
  int64_t zero = 0;
  GocMutex* m = goc_mutex_new(&zero, sizeof(zero), nullptr);
  MutexArg a{m, iters(1000) * 20};
  std::vector<uintptr_t> ts;
  for (int i = 0; i < 4; i++) ts.push_back(goc_os_thread_spawn(&mutex_worker, &a, 0));
  for (uintptr_t t : ts) goc_os_thread_join(t);
  auto* v = static_cast<int64_t*>(goc_mutex_lock(m));
  bool ok = *v == int64_t{4} * a.n;
  if (!ok) std::fprintf(stderr, "mutex: %lld, want %lld\n", (long long)*v, (long long)(int64_t{4} * a.n));
  goc_mutex_unlock(m);
  goc_mutex_release(m);
  return ok;
}

struct FutexArg {
  int32_t word;
  int n;
};

// Two threads take turns: one moves the word from even to odd, the other
// from odd to even, each waiting for its turn.
void futex_odd(void* p) {
  auto* a = static_cast<FutexArg*>(p);
  for (int i = 0; i < a->n; i++) {
    int32_t want = 2 * i;
    // Wait on the value just compared, not a second load: that one may
    // already be `want`, stored and woken for in between, and would sleep
    // with nobody left to wake it.
    for (int32_t cur; (cur = __atomic_load_n(&a->word, __ATOMIC_SEQ_CST)) != want;) goc_futex_wait(&a->word, cur, -1);
    __atomic_store_n(&a->word, want + 1, __ATOMIC_SEQ_CST);
    goc_futex_wake(&a->word);
  }
}

bool test_futex() {
  FutexArg a{0, iters(1000) * 10};
  uintptr_t t = goc_os_thread_spawn(&futex_odd, &a, 0);
  for (int i = 0; i < a.n; i++) {
    int32_t want = 2 * i + 1;
    for (int32_t cur; (cur = __atomic_load_n(&a.word, __ATOMIC_SEQ_CST)) != want;) goc_futex_wait(&a.word, cur, -1);
    __atomic_store_n(&a.word, want + 1, __ATOMIC_SEQ_CST);
    goc_futex_wake(&a.word);
  }
  goc_os_thread_join(t);
  int32_t w = 7;
  bool woken = goc_futex_wait(&w, 7, 2000000);  // 2 ms, nobody wakes it
  if (woken) std::fprintf(stderr, "futex: a timed wait reported a wake\n");
  return __atomic_load_n(&a.word, __ATOMIC_SEQ_CST) == 2 * a.n && !woken;
}

bool test_sleep() {
  int64_t t0 = goc_time_now_ns();
  goc_time_sleep(5000000);
  int64_t d = goc_time_now_ns() - t0;
  if (d < 5000000) std::fprintf(stderr, "sleep: slept %lld ns\n", (long long)d);
  return d >= 5000000;
}

struct NetArg {
  int fd;
  int64_t total;
};

void net_writer(void* p) {
  auto* a = static_cast<NetArg*>(p);
  std::vector<uint8_t> buf(65536);
  int64_t sent = 0;
  while (sent < a->total) {
    for (size_t i = 0; i < buf.size(); i++) buf[i] = static_cast<uint8_t>((sent + static_cast<int64_t>(i)) & 0xff);
    int64_t n = a->total - sent < static_cast<int64_t>(buf.size()) ? a->total - sent : static_cast<int64_t>(buf.size());
    GocError err = 0;
    int64_t w = goc_net_write(a->fd, buf.data(), n, &err);
    if (err) {
      goc_err_release(err);
      break;
    }
    sent += w;
  }
  goc_net_close(a->fd);
}

bool test_net() {
  int sv[2];
  if (::socketpair(AF_UNIX, SOCK_STREAM, 0, sv) != 0) return false;
  for (int fd : sv) ::fcntl(fd, F_SETFL, ::fcntl(fd, F_GETFL, 0) | O_NONBLOCK);
  NetArg a{sv[0], int64_t{iters(1000)} * 16384};
  uintptr_t t = goc_os_thread_spawn(&net_writer, &a, 0);
  std::vector<uint8_t> buf(4096);
  int64_t got = 0;
  bool ok = true;
  for (;;) {
    GocError err = 0;
    int64_t n = goc_net_read(sv[1], buf.data(), static_cast<int64_t>(buf.size()), &err);
    if (err) {
      goc_err_release(err);
      ok = false;
      break;
    }
    if (n == 0) break;
    for (int64_t i = 0; i < n; i++) {
      if (buf[static_cast<size_t>(i)] != static_cast<uint8_t>((got + i) & 0xff)) ok = false;
    }
    got += n;
  }
  goc_os_thread_join(t);
  goc_net_close(sv[1]);
  if (got != a.total) {
    std::fprintf(stderr, "net: read %lld bytes, want %lld\n", (long long)got, (long long)a.total);
    ok = false;
  }
  return ok;
}

}  // namespace

struct PoolArg {
  std::atomic<int>* ran;
  std::atomic<int>* gate;  // jobs wait until it reaches want
  int want;
};

void pool_job(void* p) {
  auto* a = static_cast<PoolArg*>(p);
  a->ran->fetch_add(1);
  if (a->gate) {
    a->gate->fetch_add(1);
    while (a->gate->load() < a->want) {
    }
  }
}

bool test_pool() {
  // Fork-join rounds from several threads at once.
  std::atomic<int> ran{0};
  int rounds = iters(1000) / 4 + 10;
  struct Driver {
    std::atomic<int>* ran;
    int rounds;
  };
  auto drive = [](void* p) {
    auto* d = static_cast<Driver*>(p);
    for (int r = 0; r < d->rounds; r++) {
      PoolArg a{d->ran, nullptr, 0};
      uintptr_t hs[7];
      for (int k = 0; k < 7; k++) hs[k] = goc_os_pool_run(&pool_job, &a);
      for (int k = 0; k < 7; k++) goc_os_pool_join(hs[k]);
    }
  };
  Driver d{&ran, rounds};
  std::vector<uintptr_t> ts;
  for (int i = 0; i < 4; i++) ts.push_back(goc_os_thread_spawn(drive, &d, 0));
  for (uintptr_t t : ts) goc_os_thread_join(t);
  if (ran.load() != 4 * 7 * rounds) {
    std::fprintf(stderr, "pool: %d jobs ran, want %d\n", ran.load(), 4 * 7 * rounds);
    return false;
  }
  // 100 jobs that each wait for all 100 to have started: only a thread per
  // job (no bound on the pool) lets them finish.
  std::atomic<int> ran2{0}, gate{0};
  PoolArg g{&ran2, &gate, 100};
  std::vector<uintptr_t> hs;
  for (int k = 0; k < 100; k++) hs.push_back(goc_os_pool_run(&pool_job, &g));
  for (uintptr_t h : hs) goc_os_pool_join(h);
  if (ran2.load() != 100) {
    std::fprintf(stderr, "pool: %d of 100 waiting jobs ran\n", ran2.load());
    return false;
  }
  // Detached jobs: nobody joins, they still run.
  std::atomic<int> ran3{0};
  PoolArg a3{&ran3, nullptr, 0};
  for (int k = 0; k < 50; k++) goc_os_pool_go(&pool_job, &a3);
  for (int i = 0; i < 2000 && ran3.load() < 50; i++) goc_time_sleep(1000000);
  if (ran3.load() != 50) {
    std::fprintf(stderr, "pool: %d of 50 detached jobs ran\n", ran3.load());
    return false;
  }
  return true;
}

int main(int argc, char** argv) {
  const char* only = argc > 1 ? argv[1] : nullptr;
  struct {
    const char* name;
    bool (*fn)();
  } tests[] = {
      {"mutex", &test_mutex},
      {"futex", &test_futex},
      {"sleep", &test_sleep},
      {"net", &test_net},
      {"pool", &test_pool},
  };
  int failed = 0;
  for (auto& t : tests) {
    if (only && std::strcmp(only, t.name) != 0) continue;
    bool ok = t.fn();
    std::printf("rt_stress thread %s: %s\n", t.name, ok ? "ok" : "FAILED");
    std::fflush(stdout);
    if (!ok) failed++;
  }
  return failed ? 1 : 0;
}
