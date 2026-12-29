// The runtime's threads, time, sync.Mutex, os/exec and networking
// (docs/spec 23 AN2): the language knows OS threads only. Every wait here
// blocks the calling thread; there is no scheduler, no task and no yield
// point.
#include "rt_internal.h"

#include <arpa/inet.h>
#include <atomic>
#include <cerrno>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <ctime>
#include <fcntl.h>
#include <mutex>
#include <netinet/in.h>
#include <poll.h>
#include <pthread.h>
#include <string>
#include <sys/socket.h>
#include <sys/stat.h>
#if !defined(__wasi__)
#include <sys/wait.h>
#endif
#include <unistd.h>
#include <vector>

#if defined(__APPLE__)
#include <os/lock.h>
#include <sys/event.h>
#elif defined(__linux__)
#include <sys/epoll.h>
#endif

extern char** environ;

// ---- Threads the runtime knows, for the CPU profiler ------------------------

namespace {

static thread_local const char* g_thread_stack_lo = nullptr;
static thread_local const char* g_thread_stack_hi = nullptr;

static void record_thread_stack_bounds() {
  if (g_thread_stack_hi != nullptr) return;
#if defined(__APPLE__)
  pthread_t self = pthread_self();
  const char* hi = static_cast<const char*>(pthread_get_stackaddr_np(self));
  size_t sz = pthread_get_stacksize_np(self);
  if (hi && sz > 0) {
    g_thread_stack_hi = hi;
    g_thread_stack_lo = hi - sz;
  }
#elif defined(__linux__)
  pthread_attr_t attr;
  if (pthread_getattr_np(pthread_self(), &attr) == 0) {
    void* addr = nullptr;
    size_t sz = 0;
    if (pthread_attr_getstack(&attr, &addr, &sz) == 0 && addr && sz > 0) {
      g_thread_stack_lo = static_cast<const char*>(addr);
      g_thread_stack_hi = static_cast<const char*>(addr) + sz;
    }
    pthread_attr_destroy(&attr);
  }
#endif
}

// Threads the runtime knows (the main thread and the threads it started):
// their thread_locals exist. macOS creates a thread's thread_locals lazily,
// possibly with malloc, on first use, so the SIGPROF handler (which
// setitimer may deliver to any thread, a library's included) must not
// touch them on another thread. A pthread key is read without allocating.
static pthread_key_t g_known_key;
static std::atomic<bool> g_known_key_ok{false};

static void known_key_init() {
  static std::once_flag once;
  std::call_once(once, []() {
    if (::pthread_key_create(&g_known_key, nullptr) == 0) {
      g_known_key_ok.store(true, std::memory_order_release);
    }
  });
}

static void mark_thread_known() {
  known_key_init();
  if (g_known_key_ok.load(std::memory_order_acquire)) {
    ::pthread_setspecific(g_known_key, reinterpret_cast<void*>(1));
  }
}

// Everything the SIGPROF handler reads on this thread, made up front.
static void touch_tls() {
  mark_thread_known();
  record_thread_stack_bounds();
  goc_rt::prof_thread_started();
  goc_rt::trace_thread_started();
}

__attribute__((constructor)) static void mark_main_thread_known() {
  mark_thread_known();
  record_thread_stack_bounds();
}

[[noreturn]] static void panic_msg(const char* msg) {
  goc_panic(reinterpret_cast<const uint8_t*>(msg),
           static_cast<int64_t>(std::strlen(msg)));
}

[[noreturn]] static void panic_errno(const char* what, int e) {
  std::string msg = std::string("runtime error: ") + what + ": " + std::strerror(e);
  goc_panic(reinterpret_cast<const uint8_t*>(msg.data()),
           static_cast<int64_t>(msg.size()));
}

static int64_t mono_now_ns() {
  struct timespec ts;
  ::clock_gettime(CLOCK_MONOTONIC, &ts);
  return static_cast<int64_t>(ts.tv_sec) * 1000000000 + ts.tv_nsec;
}

}  // namespace

namespace goc_rt {

void thread_touch_tls() { touch_tls(); }

bool thread_known() {
#if defined(__APPLE__)
  return g_known_key_ok.load(std::memory_order_acquire) &&
         ::pthread_getspecific(g_known_key) != nullptr;
#else
  // Linux delivers SIGPROF only to the threads whose timers the profiler
  // armed (prof_thread_started), and initial-exec TLS needs no allocation.
  return true;
#endif
}

bool thread_stack_bounds(const char** out_lo, const char** out_hi) {
  if (out_lo) *out_lo = g_thread_stack_lo;
  if (out_hi) *out_hi = g_thread_stack_hi;
  return g_thread_stack_lo != nullptr && g_thread_stack_hi != nullptr;
}

}  // namespace goc_rt

extern "C" {

// ---- Time -------------------------------------------------------------------

GocError goc_time_sleep(int64_t ns) {
  GOC_TRACE_SYSCALL("sleep");
  if (ns <= 0) return 0;
  int64_t deadline = mono_now_ns();
  deadline = ns > INT64_MAX - deadline ? INT64_MAX : deadline + ns;
  for (;;) {
    int64_t left = deadline - mono_now_ns();
    if (left <= 0) return 0;
    struct timespec ts;
    ts.tv_sec = static_cast<time_t>(left / 1000000000);
    ts.tv_nsec = static_cast<long>(left % 1000000000);
    ::nanosleep(&ts, nullptr);  // EINTR: sleep the rest
  }
}

int64_t goc_time_now_ns(void) { return mono_now_ns(); }

// Wall-clock time: nanoseconds since the Unix epoch (CLOCK_REALTIME).
int64_t goc_time_unix_ns(void) {
  struct timespec ts;
  ::clock_gettime(CLOCK_REALTIME, &ts);
  return static_cast<int64_t>(ts.tv_sec) * 1000000000 + ts.tv_nsec;
}

}  // extern "C"

// ---- OS threads and waiting on an address -----------------------------------

namespace {

// Set by goc_os_thread_spawn_at around its call of goc_os_thread_spawn.
thread_local const goc_caller_loc* t_next_spawn_site = nullptr;

struct OsThreadStart {
  void (*start)(void*);
  void* arg;
  const goc_caller_loc* site;  // where thread.Spawn was called, or null
};

void* os_thread_main(void* p) {
  auto* s = static_cast<OsThreadStart*>(p);
  void (*start)(void*) = s->start;
  void* arg = s->arg;
  const goc_caller_loc* site = s->site;
  delete s;
  touch_tls();
  goc_rt::trace_set_spawn_site(site);
  start(arg);
  goc_rt::trace_thread_exiting();
  return nullptr;
}

// Buckets of mutex + condition variable, hashed by the waited-on address
// (a "parking lot"): no per-address object to allocate or free, so a waiter
// needs nothing but the word it waits on.
struct WaitBucket {
  pthread_mutex_t mu;
  pthread_cond_t cv;
};

constexpr size_t kWaitBuckets = 256;

WaitBucket* wait_bucket(const void* addr) {
  static WaitBucket* buckets = []() {
    auto* b = new WaitBucket[kWaitBuckets];  // never freed: threads outlive main
    for (size_t i = 0; i < kWaitBuckets; i++) {
      ::pthread_mutex_init(&b[i].mu, nullptr);
#if defined(__APPLE__)
      ::pthread_cond_init(&b[i].cv, nullptr);
#else
      pthread_condattr_t a;
      ::pthread_condattr_init(&a);
      ::pthread_condattr_setclock(&a, CLOCK_MONOTONIC);
      ::pthread_cond_init(&b[i].cv, &a);
      ::pthread_condattr_destroy(&a);
#endif
    }
    return b;
  }();
  uint64_t h = static_cast<uint64_t>(reinterpret_cast<uintptr_t>(addr));
  h ^= h >> 17;
  h *= 0x9E3779B97F4A7C15ull;
  return &buckets[(h >> 40) % kWaitBuckets];
}

}  // namespace

extern "C" {

// goc_thread_stack_scale multiplies the stack of every thread the runtime
// starts. goc defines it as 2 in a -O0 build (compiler/link.goc,
// withStackScale): unoptimized frames are about twice as large, and a stack
// sized for the program's recursion depth (thread.OnStack) gets the same
// headroom, as under ASan below. This weak 1 is the optimized builds'.
__attribute__((weak)) extern const int32_t goc_thread_stack_scale = 1;

uintptr_t goc_os_thread_spawn(void (*start)(void* arg), void* arg,
                             int64_t stack_bytes) {
  if (stack_bytes <= 0) stack_bytes = int64_t{8} << 20;
  if (stack_bytes < int64_t{64} << 10) stack_bytes = int64_t{64} << 10;
#if defined(__has_feature)
#if __has_feature(address_sanitizer)
  // ASan's redzones make frames several times larger: a stack sized for
  // the program's recursion depth (thread.OnStack) gets the same headroom.
  stack_bytes *= 4;
#endif
#endif
  if (goc_thread_stack_scale > 1 && goc_thread_stack_scale <= 8) {
    stack_bytes *= goc_thread_stack_scale;
  }
#if defined(__wasi__)
  // A module has one thread (docs/spec 33 2.5).
  (void)start;
  (void)arg;
  panic_msg("thread: a wasm32 program has no other threads (docs/spec 33 2.5)");
#endif
  pthread_attr_t attr;
  ::pthread_attr_init(&attr);
  ::pthread_attr_setstacksize(&attr, static_cast<size_t>(stack_bytes));
  auto* s = new OsThreadStart{start, arg, t_next_spawn_site};
  pthread_t th;
  int rc = ::pthread_create(&th, &attr, &os_thread_main, s);
  ::pthread_attr_destroy(&attr);
  if (rc != 0) {
    delete s;
    panic_errno("cannot create thread", rc);
  }
  return reinterpret_cast<uintptr_t>(new pthread_t(th));
}

// thread.Spawn's: the same, remembering where Spawn was called so the
// thread's reports say who created it (Spec34.4.3).
uintptr_t goc_os_thread_spawn_at(void (*start)(void* arg), void* arg, int64_t stack_bytes,
                                const goc_caller_loc* site) {
  t_next_spawn_site = site;
  uintptr_t h = goc_os_thread_spawn(start, arg, stack_bytes);
  t_next_spawn_site = nullptr;
  return h;
}

void goc_os_thread_join(uintptr_t h) {
  if (h == 0) return;
  auto* th = reinterpret_cast<pthread_t*>(h);
  bool tr = goc_rt::exectrace_on();
  int64_t t0 = goc_rt::prof_block_on() || tr ? mono_now_ns() : 0;
  ::pthread_join(*th, nullptr);
  if (t0 != 0) {
    int64_t t1 = mono_now_ns();
    if (goc_rt::prof_block_on()) goc_rt::prof_block_record(t1 - t0);
    if (tr) goc_rt::exectrace_event(5, t0, t1, 0, 0, nullptr, nullptr);
  }
  delete th;
}

void goc_os_thread_detach(uintptr_t h) {
  if (h == 0) return;
  auto* th = reinterpret_cast<pthread_t*>(h);
  ::pthread_detach(*th);
  delete th;
}

// ---- Idle threads kept for reuse (thread.Parallel, thread.Both, thread.Go) --
//
// Fork-join code starts threads for work of a few milliseconds; creating
// and joining an OS thread costs tens of microseconds each (thread.Parallel
// of 8: ~57us on an M-series Mac). A finished pooled thread waits up to
// kPoolIdleNs for the next job instead of exiting. A job still gets a
// thread of its own: an idle one, else a new one -- there is no bound, so
// jobs that wait for each other cannot deadlock on the pool.

}  // extern "C"

namespace {

struct PoolJob {
  void (*start)(void*);
  void* arg;
  const goc_caller_loc* site;
  // Joined jobs: 0 running, 2 joiner asleep on it, 1 start has returned.
  // The worker swaps in 1 and wakes only when it took out 2; once the
  // joiner sees 1 it frees the job, so the worker never reads it after.
  int32_t done;
  bool detached;    // nobody joins: the worker frees it
};

struct PoolWorker {
  pthread_mutex_t mu;  // guards the sleep on cv only
  pthread_cond_t cv;
  std::atomic<PoolJob*> job{nullptr};  // stored by the submitter that took w off the idle list
  std::atomic<bool> sleeping{false};   // set under mu before w sleeps on cv
};

// PoolLock guards the idle list. It is held for a push or a pop only, so
// an adaptive lock (os_unfair_lock spins before it parks) serves fork-join
// bursts better than a pthread mutex, which parks at once on macOS.
struct PoolLock {
#if defined(__APPLE__)
  os_unfair_lock l = OS_UNFAIR_LOCK_INIT;
  void lock() { os_unfair_lock_lock(&l); }
  void unlock() { os_unfair_lock_unlock(&l); }
#else
  pthread_mutex_t m = PTHREAD_MUTEX_INITIALIZER;
  void lock() { ::pthread_mutex_lock(&m); }
  void unlock() { ::pthread_mutex_unlock(&m); }
#endif
};

struct Pool {
  PoolLock mu;
  std::vector<PoolWorker*> idle;
};

Pool& pool() {
  static Pool* p = new Pool();  // never freed: workers outlive main
  return *p;
}

constexpr size_t kPoolMaxIdle = 64;
constexpr int64_t kPoolIdleNs = int64_t{10} * 1000000000;
// Fork-join code hands out jobs in quick succession (a decoder's per-band
// Parallel calls), so a worker that finishes one spins this long for the
// next before it sleeps, and a joiner spins before it sleeps on done: a
// job handed to a spinning worker costs a store, not a kernel wakeup
// (Go's idle Ms spin the same way). MV11.
constexpr int64_t kPoolSpinNs = 50000;
constexpr int64_t kJoinSpinNs = 20000;

inline void cpu_relax() {
#if defined(__aarch64__)
  __asm__ __volatile__("yield");
#elif defined(__x86_64__) || defined(__i386__)
  __asm__ __volatile__("pause");
#endif
}

// pool_run_job runs j and returns whether w went back on the idle list.
// It goes back before the joiner is told the job is done: a fork-join
// caller's next Parallel then finds every worker idle instead of
// spawning threads for the ones still on their way back.
bool pool_run_job(PoolWorker* w, PoolJob* j) {
  // As a new thread would: its spawn site, no profiler labels.
  goc_rt::trace_set_spawn_site(j->site);
  goc_prof_labels_swap(nullptr);
  j->start(j->arg);
  goc_prof_labels_swap(nullptr);
  Pool& pl = pool();
  pl.mu.lock();
  bool idle = pl.idle.size() < kPoolMaxIdle;
  if (idle) pl.idle.push_back(w);
  pl.mu.unlock();
  if (j->detached) {
    delete j;
  } else {
    int32_t* done = &j->done;
    if (__atomic_exchange_n(done, 1, __ATOMIC_ACQ_REL) == 2) {
      goc_futex_wake(done);  // only hashes the address: j may be gone
    }
  }
  return idle;
}

// pool_wait_job waits for the next job on w (already on the idle list):
// spinning first, then sleeping on w->cv; nullptr when it timed out and
// left the idle list.
PoolJob* pool_wait_job(PoolWorker* w) {
  int64_t t0 = goc_rt::trace_now_ns();
  for (int k = 0;; k++) {
    if (PoolJob* j = w->job.exchange(nullptr, std::memory_order_acquire)) return j;
    cpu_relax();
    if ((k & 63) == 63 && goc_rt::trace_now_ns() - t0 > kPoolSpinNs) break;
  }
  struct timespec ts;
#if defined(__APPLE__)
  ::clock_gettime(CLOCK_REALTIME, &ts);
#else
  ::clock_gettime(CLOCK_MONOTONIC, &ts);
#endif
  // Until the worker is idle (rt_internal.h, alloc_idle), then until it ends.
  struct timespec end = ts;
  end.tv_sec += static_cast<time_t>(kPoolIdleNs / 1000000000);
  int64_t ns = ts.tv_nsec + goc_rt::kIdleNs;
  ts.tv_sec += static_cast<time_t>(ns / 1000000000);
  ts.tv_nsec = static_cast<long>(ns % 1000000000);
  bool idle = false;
  ::pthread_mutex_lock(&w->mu);
  // Dekker with pool_submit: it stores job then loads sleeping, w stores
  // sleeping then loads job (all seq_cst), so one of them sees the other.
  w->sleeping.store(true, std::memory_order_seq_cst);
  PoolJob* j = nullptr;
  for (;;) {
    j = w->job.exchange(nullptr, std::memory_order_seq_cst);
    if (j != nullptr) break;
    if (::pthread_cond_timedwait(&w->cv, &w->mu, idle ? &end : &ts) == ETIMEDOUT) {
      j = w->job.exchange(nullptr, std::memory_order_seq_cst);
      if (j != nullptr || idle) break;
      idle = true;
      goc_rt::alloc_idle();
    }
  }
  w->sleeping.store(false, std::memory_order_relaxed);
  ::pthread_mutex_unlock(&w->mu);
  if (j != nullptr) return j;
  // Timed out: leave the idle list and end, unless a submitter took w off
  // it meanwhile (it stored the job under the pool lock, so it is there now).
  Pool& pl = pool();
  pl.mu.lock();
  bool listed = false;
  for (size_t i = 0; i < pl.idle.size(); i++) {
    if (pl.idle[i] == w) {
      pl.idle[i] = pl.idle.back();
      pl.idle.pop_back();
      listed = true;
      break;
    }
  }
  pl.mu.unlock();
  if (listed) return nullptr;
  return w->job.exchange(nullptr, std::memory_order_acquire);
}

void pool_worker_main(void* p) {
  auto* w = static_cast<PoolWorker*>(p);
  PoolJob* j = w->job.exchange(nullptr, std::memory_order_acquire);  // the first job, set before the thread started
  for (;;) {
    if (!pool_run_job(w, j)) break;
    j = pool_wait_job(w);
    if (j == nullptr) break;
  }
  ::pthread_cond_destroy(&w->cv);
  ::pthread_mutex_destroy(&w->mu);
  delete w;
}

void pool_submit(PoolJob* j) {
  Pool& pl = pool();
  pl.mu.lock();
  if (!pl.idle.empty()) {
    PoolWorker* w = pl.idle.back();
    pl.idle.pop_back();
    w->job.store(j, std::memory_order_seq_cst);
    pl.mu.unlock();
    if (w->sleeping.load(std::memory_order_seq_cst)) {
      ::pthread_mutex_lock(&w->mu);
      ::pthread_cond_signal(&w->cv);
      ::pthread_mutex_unlock(&w->mu);
    }
    return;
  }
  pl.mu.unlock();
  auto* w = new PoolWorker();
  ::pthread_mutex_init(&w->mu, nullptr);
#if defined(__APPLE__)
  ::pthread_cond_init(&w->cv, nullptr);
#else
  pthread_condattr_t a;
  ::pthread_condattr_init(&a);
  ::pthread_condattr_setclock(&a, CLOCK_MONOTONIC);
  ::pthread_cond_init(&w->cv, &a);
  ::pthread_condattr_destroy(&a);
#endif
  w->job.store(j, std::memory_order_release);
  goc_os_thread_detach(goc_os_thread_spawn(&pool_worker_main, w, 0));
}

}  // namespace

extern "C" {

uintptr_t goc_os_pool_run(void (*start)(void* arg), void* arg) {
  auto* j = new PoolJob{start, arg, t_next_spawn_site, 0, false};
  pool_submit(j);
  return reinterpret_cast<uintptr_t>(j);
}

void goc_os_pool_go(void (*start)(void* arg), void* arg) {
  pool_submit(new PoolJob{start, arg, t_next_spawn_site, 0, true});
}

void goc_os_pool_go_at(void (*start)(void* arg), void* arg, const goc_caller_loc* site) {
  t_next_spawn_site = site;
  goc_os_pool_go(start, arg);
  t_next_spawn_site = nullptr;
}

void goc_os_pool_join(uintptr_t h) {
  if (h == 0) return;
  auto* j = reinterpret_cast<PoolJob*>(h);
  if (__atomic_load_n(&j->done, __ATOMIC_ACQUIRE) == 0) {
    int64_t t0 = goc_rt::trace_now_ns();
    for (int k = 0; __atomic_load_n(&j->done, __ATOMIC_ACQUIRE) == 0; k++) {
      cpu_relax();
      if ((k & 63) == 63 && goc_rt::trace_now_ns() - t0 > kJoinSpinNs) break;
    }
  }
  int32_t zero = 0;
  if (__atomic_compare_exchange_n(&j->done, &zero, 2, false, __ATOMIC_ACQ_REL, __ATOMIC_ACQUIRE)) {
    while (__atomic_load_n(&j->done, __ATOMIC_ACQUIRE) != 1) {
      goc_futex_wait(&j->done, 2, -1);
    }
  }
  delete j;
}

int64_t goc_os_num_cpu(void) {
  long n = ::sysconf(_SC_NPROCESSORS_ONLN);
  return n < 1 ? 1 : static_cast<int64_t>(n);
}

#if !defined(__wasi__)
// Waits on b while *addr is expected; false after timeout_ns (< 0: none).
static bool bucket_wait(WaitBucket& b, const int32_t* addr, int32_t expected, int64_t timeout_ns) {
  ::pthread_mutex_lock(&b.mu);
  bool woken = true;
  if (__atomic_load_n(addr, __ATOMIC_SEQ_CST) == expected) {
    if (timeout_ns < 0) {
      ::pthread_cond_wait(&b.cv, &b.mu);
    } else {
      struct timespec ts;
#if defined(__APPLE__)
      ts.tv_sec = static_cast<time_t>(timeout_ns / 1000000000);
      ts.tv_nsec = static_cast<long>(timeout_ns % 1000000000);
      int rc = ::pthread_cond_timedwait_relative_np(&b.cv, &b.mu, &ts);
#else
      ::clock_gettime(CLOCK_MONOTONIC, &ts);
      int64_t ns = static_cast<int64_t>(ts.tv_nsec) + timeout_ns % 1000000000;
      ts.tv_sec += static_cast<time_t>(timeout_ns / 1000000000 + ns / 1000000000);
      ts.tv_nsec = static_cast<long>(ns % 1000000000);
      int rc = ::pthread_cond_timedwait(&b.cv, &b.mu, &ts);
#endif
      woken = rc != ETIMEDOUT;
    }
  }
  ::pthread_mutex_unlock(&b.mu);
  return woken;
}
#endif

bool goc_futex_wait(const int32_t* addr, int32_t expected, int64_t timeout_ns) {
#if defined(__wasi__)
  // The only thread: nothing else can change *addr or wake the wait.
  if (__atomic_load_n(addr, __ATOMIC_SEQ_CST) != expected) return true;
  if (timeout_ns < 0) {
    panic_msg("all threads are asleep - deadlock! (a wasm32 program has one thread, docs/spec 33 2.5)");
  }
  struct timespec ts;
  ts.tv_sec = static_cast<time_t>(timeout_ns / 1000000000);
  ts.tv_nsec = static_cast<long>(timeout_ns % 1000000000);
  while (::nanosleep(&ts, &ts) < 0 && errno == EINTR) {
  }
  return false;
#else
  // The block profile (Spec34.9.3) times the wait, at the waiter's stack.
  bool tr = goc_rt::exectrace_on();
  int64_t t0 = goc_rt::prof_block_on() || tr ? mono_now_ns() : 0;
  struct BlockTimer {
    int64_t t0;
    bool tr;
    ~BlockTimer() {
      if (t0 == 0) return;
      int64_t t1 = mono_now_ns();
      if (goc_rt::prof_block_on()) goc_rt::prof_block_record(t1 - t0);
      if (tr) goc_rt::exectrace_event(5, t0, t1, 0, 0, nullptr, nullptr);
    }
  } block_timer{t0, tr};
  WaitBucket& b = *wait_bucket(addr);
  // A long wait starts with a short one, after which the thread is idle.
  int64_t busy_ns = goc_rt::alloc_idle_in(mono_now_ns());
  if (busy_ns >= 0 && (timeout_ns < 0 || timeout_ns > busy_ns)) {
    if (busy_ns > 0 && bucket_wait(b, addr, expected, busy_ns)) return true;
    goc_rt::alloc_idle();
    if (timeout_ns > 0) timeout_ns -= busy_ns;
  }
  return bucket_wait(b, addr, expected, timeout_ns);
#endif
}

void goc_futex_wake(const int32_t* addr) {
  WaitBucket& b = *wait_bucket(addr);
  ::pthread_mutex_lock(&b.mu);
  ::pthread_cond_broadcast(&b.cv);
  ::pthread_mutex_unlock(&b.mu);
}

}  // extern "C"

// ---- sync.Mutex (14 W3) -----------------------------------------------------
//
// A platform lock. The thread waits; locking it again on the thread that
// holds it panics ("recursive lock"): the lock records its holder.

namespace {
// One byte per thread: its address names the thread while it runs.
static thread_local char tls_self;
}  // namespace

struct GocMutex {
  std::atomic<int64_t> refs{1};
  pthread_mutex_t mu;
  std::atomic<const char*> holder{nullptr};
  std::atomic<uint64_t> holder_num{0};  // its thread number (Spec34.8.3)
  std::atomic<int64_t> waited_ns{0};    // waits not yet charged (9.3 mutex)
  const goc_caller_loc* site = nullptr;  // where sync.NewMutex was called
  void* data = nullptr;
  void (*drop_val)(void*) = nullptr;
};

namespace goc_rt {
uint64_t mutex_holder_num(const void* mu) {
  return mu ? static_cast<const GocMutex*>(mu)->holder_num.load(std::memory_order_relaxed) : 0;
}
const goc_caller_loc* mutex_site(const void* mu) {
  return mu ? static_cast<const GocMutex*>(mu)->site : nullptr;
}
}  // namespace goc_rt

extern "C" {

GocMutex* goc_mutex_new(const void* init_val, goc_int val_size,
                      void (*drop_val)(void*)) {
  auto* m = new GocMutex();
  ::pthread_mutex_init(&m->mu, nullptr);
  m->drop_val = drop_val;
  m->data = goc_zalloc(val_size > 0 ? val_size : 1, 16);
  if (init_val && val_size > 0) {
    std::memcpy(m->data, init_val, static_cast<size_t>(val_size));
  }
  return m;
}

void goc_mutex_set_site(GocMutex* m, const goc_caller_loc* site) {
  if (m) m->site = site;
}

void goc_mutex_retain(GocMutex* m) {
  if (m) m->refs.fetch_add(1, std::memory_order_relaxed);
}

void goc_mutex_release(GocMutex* m) {
  if (!m) return;
  if (m->refs.fetch_sub(1, std::memory_order_acq_rel) == 1) {
    if (m->data) {
      if (m->drop_val) m->drop_val(m->data);
      goc_free(m->data);
    }
    ::pthread_mutex_destroy(&m->mu);
    delete m;
  }
}

void* goc_mutex_lock(GocMutex* m) {
  if (!m) panic_msg("lock of nil Mutex");
  // Only this thread stores its own address, so reading it back here is
  // exact; another thread's address (or none) means it is not held here.
  if (m->holder.load(std::memory_order_relaxed) == &tls_self) {
    panic_msg("sync: recursive lock of a Mutex held by this thread");
  }
  if (::pthread_mutex_trylock(&m->mu) != 0) {
    // The slow path: a snapshot shows who waits and for how long (8.3).
    goc_rt::trace_wait_begin(m);
    bool tr = goc_rt::exectrace_on();
    int64_t t0 = goc_rt::prof_mutex_on() || tr ? mono_now_ns() : 0;
    ::pthread_mutex_lock(&m->mu);
    goc_rt::trace_wait_end();
    if (t0 != 0) {
      int64_t t1 = mono_now_ns();
      if (goc_rt::prof_mutex_on()) m->waited_ns.fetch_add(t1 - t0, std::memory_order_relaxed);
      if (tr) goc_rt::exectrace_event(4, t0, t1, 0, 0, m->site, nullptr);
    }
  }
  m->holder.store(&tls_self, std::memory_order_relaxed);
  m->holder_num.store(goc_rt::trace_thread_num(), std::memory_order_relaxed);
  return m->data;
}

void* goc_mutex_data(GocMutex* m) { return m->data; }

void goc_mutex_unlock(GocMutex* m) {
  if (!m) panic_msg("unlock of nil Mutex");
  m->holder.store(nullptr, std::memory_order_relaxed);
  m->holder_num.store(0, std::memory_order_relaxed);
  int64_t w = m->waited_ns.load(std::memory_order_relaxed) != 0
                  ? m->waited_ns.exchange(0, std::memory_order_relaxed)
                  : 0;
  ::pthread_mutex_unlock(&m->mu);
  // The waits this lock caused, charged to the unlocking stack (9.3).
  if (w > 0) goc_rt::prof_mutex_record(w);
}

}  // extern "C"

// ---- os/exec ----------------------------------------------------------------


namespace {

struct ExecResult {
  int code = -1;         // exit status, -1 if signaled or not started
  int start_errno = 0;   // why the program could not start
  int signal = 0;
  std::string output;
};

static std::string gs_to_std(const GocString* s) {
  if (!s || !s->data || s->len <= 0) return {};
  return std::string(reinterpret_cast<const char*>(s->data),
                     static_cast<size_t>(s->len));
}

// LookPath: a name without a slash is searched for in $PATH.
#if !defined(__wasi__)
static std::string look_path(const std::string& name) {
  if (name.find('/') != std::string::npos) return name;
  // Under the environ lock: os.Setenv on another thread may be changing it.
  bool found = false;
  std::string ps = goc_rt::getenv_copy("PATH", &found);
  if (!found) ps = "/usr/bin:/bin";
  size_t start = 0;
  while (start <= ps.size()) {
    size_t end = ps.find(':', start);
    if (end == std::string::npos) end = ps.size();
    std::string dir = ps.substr(start, end - start);
    if (dir.empty()) dir = ".";
    std::string cand = dir + "/" + name;
    struct stat st;
    // A directory with its x bit is not a program.
    if (::stat(cand.c_str(), &st) == 0 && !S_ISDIR(st.st_mode) &&
        ::access(cand.c_str(), X_OK) == 0) {
      return cand;
    }
    start = end + 1;
  }
  return "";
}

static std::mutex& exec_fork_mu() {
  static auto* m = new std::mutex();  // never destroyed
  return *m;
}

static bool cloexec_pipe(int fds[2]) {
#if defined(__linux__)
  return ::pipe2(fds, O_CLOEXEC) == 0;
#else
  if (::pipe(fds) != 0) return false;
  ::fcntl(fds[0], F_SETFD, FD_CLOEXEC);
  ::fcntl(fds[1], F_SETFD, FD_CLOEXEC);
  return true;
#endif
}

// Runs the child to completion on the calling (helper) thread. Everything
// the child needs is prepared before fork, which then only calls
// async-signal-safe functions until exec.
static void exec_child(const std::vector<std::string>& args,
                       const std::vector<std::string>& envs,
                       const std::string& dir, int64_t mode, ExecResult& res) {
  GOC_TRACE_SYSCALL("run a child process");
  std::string exe = look_path(args[0]);
  if (exe.empty()) {
    res.start_errno = ENOENT;
    return;
  }
  std::vector<std::string> envv;
  {
    std::lock_guard<std::mutex> lk(goc_rt::environ_mutex());
    for (char** e = environ; e && *e; ++e) {
      std::string kv(*e);
      std::string k = kv.substr(0, kv.find('='));
      bool overridden = false;
      for (const auto& o : envs) {
        if (o.substr(0, o.find('=')) == k) overridden = true;
      }
      if (!overridden) envv.push_back(kv);
    }
  }
  for (const auto& o : envs) envv.push_back(o);
  std::vector<char*> argp, envp;
  for (const auto& a : args) argp.push_back(const_cast<char*>(a.c_str()));
  argp.push_back(nullptr);
  for (const auto& e : envv) envp.push_back(const_cast<char*>(e.c_str()));
  envp.push_back(nullptr);

  int outp[2] = {-1, -1};
  int errp[2] = {-1, -1};  // the child's exec errno; closed by a successful exec
  // Pipes are close-on-exec from birth (pipe2) where the system has it.
  // Elsewhere (macOS) pipe + fcntl is not atomic: concurrent goc_exec_run
  // calls hold exec_fork_mu() from the pipe to the fork, so no child is forked
  // while another call's pipe is still inheritable.
  std::unique_lock<std::mutex> fork_lk(exec_fork_mu());
  if (mode != 0) {
    if (!cloexec_pipe(outp)) {
      res.start_errno = errno;
      return;
    }
  }
  if (!cloexec_pipe(errp)) {
    res.start_errno = errno;
    if (outp[0] >= 0) ::close(outp[0]);
    if (outp[1] >= 0) ::close(outp[1]);
    return;
  }
  pid_t pid = ::fork();
  fork_lk.unlock();
  if (pid < 0) {
    res.start_errno = errno;
    if (outp[0] >= 0) ::close(outp[0]);
    if (outp[1] >= 0) ::close(outp[1]);
    ::close(errp[0]);
    ::close(errp[1]);
    return;
  }
  if (pid == 0) {
    if (mode != 0) {
      if (errp[1] == 1 || (mode == 2 && errp[1] == 2)) {
        int nfd = ::fcntl(errp[1], F_DUPFD_CLOEXEC, 3);
        if (nfd >= 0) {
          ::close(errp[1]);
          errp[1] = nfd;
        }
      }
      // dup2 clears FD_CLOEXEC on its target; a pipe end that already is
      // fd 1 or 2 (the parent had them closed) keeps it unless cleared
      // here, and the exec would then close the child's stdout/stderr.
      if (outp[1] != 1) {
        ::dup2(outp[1], 1);
      } else {
        ::fcntl(1, F_SETFD, 0);
      }
      if (mode == 2) {
        if (outp[1] != 2) {
          ::dup2(outp[1], 2);
        } else {
          ::fcntl(2, F_SETFD, 0);
        }
      }
      if (outp[0] != 1 && (mode != 2 || outp[0] != 2)) ::close(outp[0]);
      if (outp[1] != 1 && (mode != 2 || outp[1] != 2)) ::close(outp[1]);
    }
    ::close(errp[0]);
    if (!dir.empty() && ::chdir(dir.c_str()) != 0) {
      int e = errno;
      ssize_t ignored = ::write(errp[1], &e, sizeof(e));
      (void)ignored;
      ::_exit(127);
    }
    ::execve(exe.c_str(), argp.data(), envp.data());
    int e = errno;
    ssize_t ignored = ::write(errp[1], &e, sizeof(e));
    (void)ignored;
    ::_exit(127);
  }
  ::close(errp[1]);
  if (mode != 0) {
    ::close(outp[1]);
    char buf[65536];
    for (;;) {
      ssize_t n = ::read(outp[0], buf, sizeof(buf));
      if (n > 0) {
        res.output.append(buf, static_cast<size_t>(n));
      } else if (n < 0 && errno == EINTR) {
        continue;
      } else {
        break;
      }
    }
    ::close(outp[0]);
  }
  int child_errno = 0;
  ssize_t got;
  do {
    got = ::read(errp[0], &child_errno, sizeof(child_errno));
  } while (got < 0 && errno == EINTR);
  ::close(errp[0]);
  int status = 0;
  while (::waitpid(pid, &status, 0) < 0 && errno == EINTR) {
  }
  if (got == static_cast<ssize_t>(sizeof(child_errno))) {
    res.start_errno = child_errno;
    return;
  }
  if (WIFEXITED(status)) {
    res.code = WEXITSTATUS(status);
  } else if (WIFSIGNALED(status)) {
    res.signal = WTERMSIG(status);
  }
}
#endif  // !__wasi__

static GocError exec_error(const std::string& msg) {
  GocString gs;
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(msg.data()),
                    static_cast<int64_t>(msg.size()), &gs);
  GocError err = goc_err_new_basic(&gs);
  goc_str_release(&gs);
  return err;
}

}  // namespace

extern "C" {

#if defined(__wasi__)
// WASI has no processes (docs/spec 33 2.5).
GocError goc_exec_run(const GocString* argv, goc_int argc, const GocString* env,
                    goc_int envc, const GocString* dir, goc_int mode,
                    GocString* out, int64_t* exit_code) {
  (void)env;
  (void)envc;
  (void)dir;
  (void)mode;
  if (out) *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
  if (exit_code) *exit_code = -1;
  if (argc <= 0) return exec_error("exec: no command");
  return exec_error("fork/exec " + gs_to_std(&argv[0]) + ": not supported on WASI (docs/spec 33 2.5)");
}
#else
GocError goc_exec_run(const GocString* argv, int64_t argc, const GocString* env,
                    int64_t envc, const GocString* dir, int64_t mode,
                    GocString* out, int64_t* exit_code) {
  if (out) *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
  if (exit_code) *exit_code = -1;
  if (argc <= 0) return exec_error("exec: no command");
  std::vector<std::string> args, envs;
  for (int64_t i = 0; i < argc; ++i) args.push_back(gs_to_std(&argv[i]));
  for (int64_t i = 0; i < envc; ++i) envs.push_back(gs_to_std(&env[i]));
  std::string wd = gs_to_std(dir);

  // The calling thread runs the child to completion.
  ExecResult res;
  exec_child(args, envs, wd, mode, res);

  if (out && !res.output.empty()) {
    goc_str_from_bytes(reinterpret_cast<const uint8_t*>(res.output.data()),
                      static_cast<int64_t>(res.output.size()), out);
  }
  if (res.start_errno != 0) {
    if (res.start_errno == ENOENT && args[0].find('/') == std::string::npos) {
      return exec_error("exec: \"" + args[0] + "\": executable file not found in $PATH");
    }
    return exec_error("fork/exec " + args[0] + ": " + std::strerror(res.start_errno));
  }
  if (exit_code) *exit_code = res.code;
  if (res.signal != 0) {
    return exec_error(std::string("signal: ") + strsignal(res.signal));
  }
  if (res.code != 0) {
    return exec_error("exit status " + std::to_string(res.code));
  }
  return 0;
}
#endif  // __wasi__

}  // extern "C"

// ---- Networking -------------------------------------------------------------
//
// Sockets are non-blocking; an operation that would block waits for the
// descriptor in poll(2), blocking the calling thread. A socket belongs to
// one thread at a time (net.Conn's methods take *Conn): no other thread
// closes it while this one waits.

namespace {

// A write to a socket the peer closed returns EPIPE instead of raising
// SIGPIPE (which would kill the process). Linux uses MSG_NOSIGNAL per send.
[[maybe_unused]] static void set_nosigpipe(int fd) {
#if defined(SO_NOSIGPIPE)
  int one = 1;
  ::setsockopt(fd, SOL_SOCKET, SO_NOSIGPIPE, &one, sizeof(one));
#else
  (void)fd;
#endif
}

#if defined(MSG_NOSIGNAL) && !defined(__wasi__)
// (WASI has no signals, and wasi-libc refuses a datagram send with flags.)
constexpr int kSendFlags = MSG_NOSIGNAL;
#else
constexpr int kSendFlags = 0;
#endif

[[maybe_unused]] static bool set_nonblock(int fd) {
  int flags = ::fcntl(fd, F_GETFL, 0);
  if (flags < 0) return false;
  return ::fcntl(fd, F_SETFL, flags | O_NONBLOCK) == 0;
}

[[maybe_unused]] static bool parse_host_port(const GocString* addr, std::string& host,
                            uint16_t& port) {
  if (!addr || !addr->data || addr->len <= 0) return false;
  std::string s(reinterpret_cast<const char*>(addr->data),
                static_cast<size_t>(addr->len));
  auto pos = s.rfind(':');
  if (pos == std::string::npos) return false;
  host = s.substr(0, pos);
  // "[::1]" style brackets around a host (only IPv4 hosts are dialed).
  if (host.size() >= 2 && host.front() == '[' && host.back() == ']') {
    host = host.substr(1, host.size() - 2);
  }
  if (host == "localhost") host = "127.0.0.1";
  // A port is 1-5 decimal digits, at most 65535 (atoi took "x" as 0).
  std::string ps = s.substr(pos + 1);
  if (ps.empty() || ps.size() > 5) return false;
  int p = 0;
  for (char ch : ps) {
    if (ch < '0' || ch > '9') return false;
    p = p * 10 + (ch - '0');
  }
  if (p > 65535) return false;
  port = static_cast<uint16_t>(p);
  return true;
}

#if !defined(GOC_RT_NO_SOCKETS)
// A socket that is not inherited by the programs os/exec starts.
static int cloexec_socket() {
#if defined(SOCK_CLOEXEC)
  return ::socket(AF_INET, SOCK_STREAM | SOCK_CLOEXEC, 0);
#else
  int fd = ::socket(AF_INET, SOCK_STREAM, 0);
  if (fd >= 0) ::fcntl(fd, F_SETFD, FD_CLOEXEC);
  return fd;
#endif
}

static int cloexec_accept(int fd) {
  GOC_TRACE_SYSCALL("accept");
#if defined(__linux__)
  return ::accept4(fd, nullptr, nullptr, SOCK_CLOEXEC);
#else
  int cfd = ::accept(fd, nullptr, nullptr);
  if (cfd >= 0) ::fcntl(cfd, F_SETFD, FD_CLOEXEC);
  return cfd;
#endif
}

#endif  // !GOC_RT_NO_SOCKETS

static GocError net_errno_err(const char* op, int e) {
  std::string msg = std::string(op) + ": " + std::strerror(e);
  GocString gs;
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(msg.data()),
                    static_cast<int64_t>(msg.size()), &gs);
  GocError err = goc_err_new_basic(&gs);
  goc_str_release(&gs);
  return err;
}


// Waits until fd is readable (write: writable), or has an error or hangup
// that the next call reports.
static void wait_fd(int fd, bool write) {
  struct pollfd p;
  p.fd = fd;
  p.events = static_cast<short>(write ? POLLOUT : POLLIN);
  p.revents = 0;
  while (::poll(&p, 1, -1) < 0 && errno == EINTR) {
  }
}

}  // namespace

extern "C" {

#if defined(GOC_RT_NO_SOCKETS)
// WASI 0.1 has no sockets: listening and dialing fail (docs/spec 33 2.3).
int64_t goc_net_listen(const GocString* addr, GocError* out_err) {
  (void)addr;
  if (out_err) *out_err = net_errno_err("listen", ENOTSUP);
  return -1;
}

void goc_net_listener_addr(int64_t fd, GocString* out) {
  (void)fd;
  if (out) *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
}

int64_t goc_net_listener_accept(int64_t fd, GocError* out_err) {
  (void)fd;
  if (out_err) *out_err = net_errno_err("accept", ENOTSUP);
  return -1;
}

int64_t goc_net_listener_try_accept(int64_t fd, GocError* out_err) {
  (void)fd;
  if (out_err) *out_err = net_errno_err("accept", ENOTSUP);
  return -1;
}

int64_t goc_net_dial(const GocString* addr, GocError* out_err) {
  GOC_TRACE_SYSCALL("connect");
  (void)addr;
  if (out_err) *out_err = net_errno_err("dial", ENOTSUP);
  return -1;
}
#else
int64_t goc_net_listen(const GocString* addr, GocError* out_err) {
  if (out_err) *out_err = 0;
  std::string host;
  uint16_t port = 0;
  if (!parse_host_port(addr, host, port)) {
    if (out_err) *out_err = net_errno_err("listen", EINVAL);
    return -1;
  }
  int fd = cloexec_socket();
  if (fd < 0) {
    if (out_err) *out_err = net_errno_err("socket", errno);
    return -1;
  }
  int one = 1;
  ::setsockopt(fd, SOL_SOCKET, SO_REUSEADDR, &one, sizeof(one));
  struct sockaddr_in sa{};
  sa.sin_family = AF_INET;
  sa.sin_port = htons(port);
  if (host.empty() || host == "0.0.0.0") {
    sa.sin_addr.s_addr = htonl(INADDR_ANY);
  } else if (::inet_pton(AF_INET, host.c_str(), &sa.sin_addr) != 1) {
    ::close(fd);
    if (out_err) *out_err = net_errno_err("listen", EINVAL);
    return -1;
  }
  if (::bind(fd, reinterpret_cast<struct sockaddr*>(&sa), sizeof(sa)) != 0) {
    int e = errno;
    ::close(fd);
    if (out_err) *out_err = net_errno_err("bind", e);
    return -1;
  }
  if (::listen(fd, 128) != 0) {
    int e = errno;
    ::close(fd);
    if (out_err) *out_err = net_errno_err("listen", e);
    return -1;
  }
  set_nonblock(fd);
  return fd;
}

void goc_net_listener_addr(int64_t fd, GocString* out) {
  if (!out) return;
  struct sockaddr_in sa{};
  socklen_t len = sizeof(sa);
  if (::getsockname(static_cast<int>(fd),
                    reinterpret_cast<struct sockaddr*>(&sa), &len) != 0) {
    *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
    return;
  }
  char ip[INET_ADDRSTRLEN] = {};
  ::inet_ntop(AF_INET, &sa.sin_addr, ip, sizeof(ip));
  char buf[64];
  int n = std::snprintf(buf, sizeof(buf), "%s:%u", ip,
                        static_cast<unsigned>(ntohs(sa.sin_port)));
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(buf), n, out);
}

int64_t goc_net_listener_accept(int64_t fd, GocError* out_err) {
  if (out_err) *out_err = 0;
  for (;;) {
    int cfd = cloexec_accept(static_cast<int>(fd));
    if (cfd >= 0) {
      set_nonblock(cfd);
      set_nosigpipe(cfd);
      return cfd;
    }
    if (errno == EINTR) continue;
    if (errno == EAGAIN || errno == EWOULDBLOCK) {
      wait_fd(static_cast<int>(fd), false);
      continue;
    }
    if (out_err) *out_err = net_errno_err("accept", errno);
    return -1;
  }
}

// Accepts a connection only if one is pending: -1 with no error when none
// is (the one a poll reported may be gone again, reset by its peer).
int64_t goc_net_listener_try_accept(int64_t fd, GocError* out_err) {
  if (out_err) *out_err = 0;
  set_nonblock(static_cast<int>(fd));
  for (;;) {
    int cfd = cloexec_accept(static_cast<int>(fd));
    if (cfd >= 0) {
      set_nonblock(cfd);
      set_nosigpipe(cfd);
      return cfd;
    }
    if (errno == EINTR) continue;
    if (errno == EAGAIN || errno == EWOULDBLOCK || errno == ECONNABORTED) return -1;
    if (out_err) *out_err = net_errno_err("accept", errno);
    return -1;
  }
}

int64_t goc_net_dial(const GocString* addr, GocError* out_err) {
  GOC_TRACE_SYSCALL("connect");
  if (out_err) *out_err = 0;
  std::string host;
  uint16_t port = 0;
  if (!parse_host_port(addr, host, port)) {
    if (out_err) *out_err = net_errno_err("dial", EINVAL);
    return -1;
  }
  int fd = cloexec_socket();
  if (fd < 0) {
    if (out_err) *out_err = net_errno_err("socket", errno);
    return -1;
  }
  set_nonblock(fd);
  set_nosigpipe(fd);
  struct sockaddr_in sa{};
  sa.sin_family = AF_INET;
  sa.sin_port = htons(port);
  if (host.empty()) host = "127.0.0.1";
  if (::inet_pton(AF_INET, host.c_str(), &sa.sin_addr) != 1) {
    ::close(fd);
    if (out_err) *out_err = net_errno_err("dial", EINVAL);
    return -1;
  }
  int rc = ::connect(fd, reinterpret_cast<struct sockaddr*>(&sa), sizeof(sa));
  if (rc != 0) {
    if (errno != EINPROGRESS && errno != EINTR) {
      int e = errno;
      ::close(fd);
      if (out_err) *out_err = net_errno_err("connect", e);
      return -1;
    }
    wait_fd(fd, true);
    int so_err = 0;
    socklen_t slen = sizeof(so_err);
    if (::getsockopt(fd, SOL_SOCKET, SO_ERROR, &so_err, &slen) != 0) so_err = errno;
    if (so_err != 0) {
      ::close(fd);
      if (out_err) *out_err = net_errno_err("connect", so_err);
      return -1;
    }
  }
  return fd;
}

#endif  // GOC_RT_NO_SOCKETS

goc_int goc_net_read(int64_t fd, uint8_t* buf, goc_int len, GocError* out_err) {
  GOC_TRACE_SYSCALL("recv");
  if (out_err) *out_err = 0;
  if (len <= 0) return 0;
  for (;;) {
    ssize_t n = ::recv(static_cast<int>(fd), buf, static_cast<size_t>(len), 0);
    if (n >= 0) return n;
    if (errno == EINTR) continue;
    if (errno == EAGAIN || errno == EWOULDBLOCK) {
      wait_fd(static_cast<int>(fd), false);
      continue;
    }
    if (out_err) *out_err = net_errno_err("read", errno);
    return 0;
  }
}

goc_int goc_net_write(int64_t fd, const uint8_t* buf, goc_int len,
                     GocError* out_err) {
  GOC_TRACE_SYSCALL("send");
  if (out_err) *out_err = 0;
  int64_t total = 0;
  while (total < len) {
    ssize_t n = ::send(static_cast<int>(fd), buf + total,
                       static_cast<size_t>(len - total), kSendFlags);
    if (n > 0) {
      total += n;
      continue;
    }
    if (n < 0 && errno == EINTR) continue;
    if (n < 0 && (errno == EAGAIN || errno == EWOULDBLOCK)) {
      wait_fd(static_cast<int>(fd), true);
      continue;
    }
    if (out_err) *out_err = net_errno_err("write", n < 0 ? errno : EIO);
    return total;
  }
  return total;
}

void goc_net_close(int64_t fd) {
  if (fd < 0) return;
  ::close(static_cast<int>(fd));
}

// ---- Readiness poller, for std only (G-an-poller) ---------------------------
//
// A kqueue (macOS) or epoll (Linux) instance that reports descriptors ready
// for reading. Each arm is one-shot: a reported descriptor is disarmed until
// it is armed again, so the thread a connection was handed to owns it alone.
// Not a public interface (23: the poller is std-internal in v0.1).

#if defined(__wasi__)
// WASI has neither kqueue nor epoll (docs/spec 33 2.3): a poller is the set
// of descriptors armed on it, which poll(2) waits on; a reported descriptor
// leaves the set (one-shot, as above).
}  // extern "C"

namespace {
std::vector<std::vector<int>*>& wasi_pollers() {
  static auto* ps = new std::vector<std::vector<int>*>();  // never freed
  return *ps;
}
std::vector<int>* wasi_poller(int64_t p) {
  auto& ps = wasi_pollers();
  if (p < 0 || static_cast<size_t>(p) >= ps.size()) return nullptr;
  return ps[static_cast<size_t>(p)];
}
}  // namespace

extern "C" {

int64_t goc_poller_new(void) {
  auto& ps = wasi_pollers();
  ps.push_back(new std::vector<int>());
  return static_cast<int64_t>(ps.size() - 1);
}

int64_t goc_poller_arm(int64_t p, int64_t fd) {
  std::vector<int>* set = wasi_poller(p);
  if (set == nullptr) return EBADF;
  for (int f : *set) {
    if (f == fd) return 0;
  }
  set->push_back(static_cast<int>(fd));
  return 0;
}

void goc_poller_disarm(int64_t p, int64_t fd) {
  std::vector<int>* set = wasi_poller(p);
  if (set == nullptr) return;
  for (size_t i = 0; i < set->size(); i++) {
    if ((*set)[i] == fd) {
      set->erase(set->begin() + static_cast<std::ptrdiff_t>(i));
      return;
    }
  }
}

int64_t goc_poller_wait(int64_t p, int64_t* fds, int64_t n, int64_t timeout_ms) {
  GOC_TRACE_SYSCALL("poll");
  std::vector<int>* set = wasi_poller(p);
  if (n <= 0 || set == nullptr) return 0;
  if (set->empty()) {
    if (timeout_ms < 0) {
      panic_msg("all threads are asleep - deadlock! (a poller waits with nothing armed, docs/spec 33 2.5)");
    }
    struct timespec ts;
    ts.tv_sec = static_cast<time_t>(timeout_ms / 1000);
    ts.tv_nsec = static_cast<long>(timeout_ms % 1000) * 1000000;
    ::nanosleep(&ts, nullptr);
    return 0;
  }
  std::vector<struct pollfd> pfds;
  for (int f : *set) {
    struct pollfd pf;
    pf.fd = f;
    pf.events = POLLIN;
    pf.revents = 0;
    pfds.push_back(pf);
  }
  int to = timeout_ms < 0 ? -1 : (timeout_ms > INT32_MAX ? INT32_MAX : static_cast<int>(timeout_ms));
  if (::poll(pfds.data(), static_cast<nfds_t>(pfds.size()), to) <= 0) return 0;
  int64_t got = 0;
  for (const struct pollfd& pf : pfds) {
    if (got < n && pf.revents != 0) {
      fds[got++] = pf.fd;
      goc_poller_disarm(p, pf.fd);
    }
  }
  return got;
}

void goc_poller_close(int64_t p) {
  std::vector<int>* set = wasi_poller(p);
  if (set == nullptr) return;
  delete set;
  wasi_pollers()[static_cast<size_t>(p)] = nullptr;
}
#else  // !__wasi__
int64_t goc_poller_new(void) {
#if defined(__APPLE__)
  int p = ::kqueue();
  if (p >= 0) ::fcntl(p, F_SETFD, FD_CLOEXEC);
  return p;
#elif defined(__linux__)
  return ::epoll_create1(EPOLL_CLOEXEC);
#else
  errno = ENOSYS;
  return -1;
#endif
}

// Arms fd for one report of read readiness. Returns 0, or an errno.
int64_t goc_poller_arm(int64_t p, int64_t fd) {
#if defined(__APPLE__)
  struct kevent kev;
  EV_SET(&kev, static_cast<uintptr_t>(fd), EVFILT_READ, EV_ADD | EV_ONESHOT,
         0, 0, nullptr);
  if (::kevent(static_cast<int>(p), &kev, 1, nullptr, 0, nullptr) < 0) return errno;
  return 0;
#elif defined(__linux__)
  struct epoll_event ev{};
  ev.events = EPOLLIN | EPOLLRDHUP | EPOLLONESHOT;
  ev.data.u64 = static_cast<uint64_t>(fd);
  if (::epoll_ctl(static_cast<int>(p), EPOLL_CTL_MOD, static_cast<int>(fd), &ev) == 0) return 0;
  if (errno != ENOENT) return errno;
  if (::epoll_ctl(static_cast<int>(p), EPOLL_CTL_ADD, static_cast<int>(fd), &ev) == 0) return 0;
  return errno;
#else
  (void)p;
  (void)fd;
  return ENOSYS;
#endif
}

// Disarms fd (armed or not). Closing fd also removes it.
void goc_poller_disarm(int64_t p, int64_t fd) {
#if defined(__APPLE__)
  struct kevent kev;
  EV_SET(&kev, static_cast<uintptr_t>(fd), EVFILT_READ, EV_DELETE, 0, 0, nullptr);
  ::kevent(static_cast<int>(p), &kev, 1, nullptr, 0, nullptr);
#elif defined(__linux__)
  struct epoll_event ev{};
  ::epoll_ctl(static_cast<int>(p), EPOLL_CTL_DEL, static_cast<int>(fd), &ev);
#else
  (void)p;
  (void)fd;
#endif
}

// Waits up to timeout_ms (< 0: no limit) for armed descriptors to become
// readable and stores up to n of them in fds. Returns how many it stored
// (0: the time is over, or a signal interrupted the wait).
int64_t goc_poller_wait(int64_t p, int64_t* fds, int64_t n, int64_t timeout_ms) {
  GOC_TRACE_SYSCALL("poll");
  if (n <= 0) return 0;
  if (n > 256) n = 256;
#if defined(__APPLE__)
  struct kevent evs[256];
  struct timespec ts;
  struct timespec* tp = nullptr;
  if (timeout_ms >= 0) {
    ts.tv_sec = static_cast<time_t>(timeout_ms / 1000);
    ts.tv_nsec = static_cast<long>(timeout_ms % 1000) * 1000000;
    tp = &ts;
  }
  int got = ::kevent(static_cast<int>(p), nullptr, 0, evs, static_cast<int>(n), tp);
  if (got < 0) return 0;
  for (int i = 0; i < got; i++) fds[i] = static_cast<int64_t>(evs[i].ident);
  return got;
#elif defined(__linux__)
  struct epoll_event evs[256];
  int to = timeout_ms < 0 ? -1 : (timeout_ms > INT32_MAX ? INT32_MAX : static_cast<int>(timeout_ms));
  int got = ::epoll_wait(static_cast<int>(p), evs, static_cast<int>(n), to);
  if (got < 0) return 0;
  for (int i = 0; i < got; i++) fds[i] = static_cast<int64_t>(evs[i].data.u64);
  return got;
#else
  (void)p;
  (void)fds;
  (void)timeout_ms;
  return 0;
#endif
}

void goc_poller_close(int64_t p) {
  if (p >= 0) ::close(static_cast<int>(p));
}

#endif  // __wasi__

}  // extern "C"
