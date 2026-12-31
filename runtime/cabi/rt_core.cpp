#include "rt_internal.h"

#include <algorithm>
#include <atomic>
#include <cerrno>
#include <climits>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <dirent.h>
#include <fcntl.h>
#include <limits>
#include <random>
#include <regex.h>
#include <string>
#include <sys/stat.h>
#if !defined(__wasi__)
#include <sys/mman.h>
#endif
#include <unistd.h>
#include <sys/random.h>

#include <chrono>
#include <vector>

#if defined(__APPLE__)
#include <mach-o/dyld.h>
#endif

#include "rt_alloc.inc"

namespace goc_rt {
std::mutex& environ_mutex() {
  static auto* mu = new std::mutex();  // never destroyed: threads may outlive main
  return *mu;
}

std::string getenv_copy(const char* key, bool* found) {
  std::lock_guard<std::mutex> lk(environ_mutex());
  const char* v = std::getenv(key);
  if (found) *found = v != nullptr;
  return v ? std::string(v) : std::string();
}

std::atomic<int64_t> g_heap_rate{512 * 1024};
thread_local AllocTls tls_alloc;
SampRange g_samp;

// ---- Per-thread allocation counts ------------------------------------------
//
// Each thread counts its own allocations (AllocTls, rt_internal.h); a reader
// sums the listed threads and the totals of the threads that have exited.

namespace {
struct AllocRegistry {
  std::mutex mu;
  AllocTls* head = nullptr;  // listed threads
  // Counts of exited threads, and the sums at the last reset.
  int64_t gone_allocs = 0, gone_frees = 0, gone_bytes = 0;
  int64_t base_allocs = 0, base_frees = 0, base_bytes = 0;
};
// Never destroyed: threads may exit, and free, after main.
AllocRegistry& alloc_registry() {
  static auto* r = new AllocRegistry();
  return *r;
}

int64_t ld(const std::atomic<int64_t>& a) { return a.load(std::memory_order_relaxed); }
void st(std::atomic<int64_t>& a, int64_t v) { a.store(v, std::memory_order_relaxed); }

// Moves t's counts to the exited threads' totals. Under the registry's mutex.
void fold_locked(AllocRegistry& r, AllocTls& t) {
  r.gone_allocs += ld(t.allocs);
  r.gone_frees += ld(t.frees);
  r.gone_bytes += ld(t.bytes) + (ld(t.span) - ld(t.left));
  st(t.allocs, 0);
  st(t.frees, 0);
  st(t.bytes, 0);
  st(t.span, 0);
  st(t.left, 0);
}

}  // namespace

// The thread is exiting (rt_prof.cpp, alloc_watch_thread_exit): out of the
// registry, its counts to the totals.
void alloc_thread_exit() {
  AllocTls& t = tls_alloc;
  if (t.state != kAllocListed) return;
  auto& r = alloc_registry();
  std::lock_guard<std::mutex> lk(r.mu);
  for (AllocTls** pp = &r.head; *pp; pp = &(*pp)->next) {
    if (*pp == &t) {
      *pp = t.next;
      break;
    }
  }
  fold_locked(r, t);
  // Allocations and frees from here on (later thread_local destructors)
  // take the slow paths, which add them to the totals, and malloc: the
  // heap waits for the next thread (its objects' frees from here on are
  // remote ones).
  t.state = kAllocGone;
  t.sampling = false;
  small::Heap* h = t.heap;
  t.heap = nullptr;
  small::heap_release(h);
}

namespace {
struct AllocSums {
  int64_t allocs, frees, bytes;
};
AllocSums alloc_sums_locked(AllocRegistry& r) {
  AllocSums s{r.gone_allocs, r.gone_frees, r.gone_bytes};
  for (AllocTls* t = r.head; t; t = t->next) {
    s.allocs += ld(t->allocs);
    s.frees += ld(t->frees);
    s.bytes += ld(t->bytes) + (ld(t->span) - ld(t->left));
  }
  return s;
}
}  // namespace

void alloc_list_thread(AllocTls& t) {
  if (t.state != kAllocNew) return;
  alloc_watch_thread_exit();
  // A different sample sequence per thread.
  uint64_t seed = reinterpret_cast<uintptr_t>(&t) * 0x9e3779b97f4a7c15ULL ^
                  static_cast<uint64_t>(std::chrono::steady_clock::now().time_since_epoch().count());
  t.rng = seed ? seed : 0x123456789abcdef0ULL;
  auto& r = alloc_registry();
  std::lock_guard<std::mutex> lk(r.mu);
  t.next = r.head;
  r.head = &t;
  t.state = kAllocListed;
  t.heap = small::heap_acquire();
}

namespace {
struct IdleTls {
  int64_t ops;    // allocs + frees when it was last seen to sleep
  int64_t since;  // when that was
  bool given;     // its pages went back since
};
thread_local IdleTls tls_idle;
}  // namespace

int64_t alloc_idle_in(int64_t now) {
  AllocTls& t = tls_alloc;
  if (t.heap == nullptr) return -1;
  IdleTls& i = tls_idle;
  int64_t ops = ld(t.allocs) + ld(t.frees);
  if (ops != i.ops || i.since == 0) {
    i = IdleTls{ops, now, false};
    return kIdleNs;
  }
  if (i.given) return -1;
  int64_t left = i.since + kIdleNs - now;
  return left > 0 ? left : 0;
}

void alloc_idle() {
  tls_idle.given = true;
  if (small::Heap* h = tls_alloc.heap) small::idle(h);
}

void alloc_set_countdown(AllocTls& t, int64_t next) {
  if (t.state == kAllocNew) alloc_list_thread(t);
  // Under the readers' mutex: bytes, span and left change together, so a
  // reader never counts the finished countdown twice or not at all.
  auto& r = alloc_registry();
  std::lock_guard<std::mutex> lk(r.mu);
  st(t.bytes, ld(t.bytes) + (ld(t.span) - ld(t.left)));
  if (t.state == kAllocGone) {
    fold_locked(r, t);  // and the countdown stays 0: every goc_alloc comes back
    return;
  }
  st(t.span, next);
  st(t.left, next);
}

void alloc_count_slow(AllocTls& t) {
  if (t.state == kAllocNew) {
    alloc_list_thread(t);
  } else {
    auto& r = alloc_registry();
    std::lock_guard<std::mutex> lk(r.mu);
    fold_locked(r, t);
  }
}

void alloc_restart_countdown() {
  AllocTls& t = tls_alloc;
  alloc_set_countdown(t, 0);
  t.sampling = false;
}
}  // namespace goc_rt

namespace {

struct GocStrOwner {
  std::atomic<int64_t> refs;
  int64_t len;  // kStrMapped: a GocStrMapped (os.MapFileString)
  uint8_t bytes[1];
};

// A string whose bytes are a read-only file mapping: the owner is a
// GocStrOwner prefix (refs, len == kStrMapped) and the last release unmaps.
constexpr int64_t kStrMapped = -1;
struct GocStrMapped {
  std::atomic<int64_t> refs;
  int64_t len;
  void* addr;
  size_t size;
};

struct GocHeapError {
  std::atomic<int64_t> refs;
  int64_t type_id;
  GocString msg;
  GocError wrapped;
  // also: the errors this one wraps besides `wrapped` (fmt.Errorf with
  // several %w, Go's Unwrap() []error), as a list of holder errors: each
  // holder (type_id kErrAlsoHolder) wraps one of them and its own `also`
  // is the next holder. Is and As search them; the message and the
  // locations follow `wrapped` alone.
  GocError also;
  void* payload;
  void (*drop_fn)(void*);
  const goc_caller_loc* loc;  // where it was made, or null (Spec34.7.4)
};

// kErrAlsoHolder is the type id of a holder in an `also` list; no goc
// type has it, so As never stops at one.
static const int64_t kErrAlsoHolder = -1;

static int g_argc = 0;
static char** g_argv = nullptr;

// Go's system error text is lower case ("no such file or directory").
static std::string errno_text(int errnum) {
  std::string m = std::strerror(errnum);
  if (!m.empty() && m[0] >= 'A' && m[0] <= 'Z' && !(m.size() > 1 && m[1] >= 'A' && m[1] <= 'Z')) {
    m[0] = static_cast<char>(m[0] - 'A' + 'a');
  }
  return m;
}

static GocError make_errno_error(const char* prefix, int errnum) {
  std::string s = prefix;
  s += ": ";
  s += errno_text(errnum);
  GocString gs;
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(s.data()),
                    static_cast<int64_t>(s.size()), &gs);
  GocError err = goc_err_new_basic(&gs);
  goc_str_release(&gs);
  return err;
}

// Go's *PathError text: "op path: err".
static GocError make_path_error(const char* op, const std::string& path, int errnum) {
  std::string s = std::string(op) + " " + path;
  return make_errno_error(s.c_str(), errnum);
}

[[noreturn]] static void panic_cstr(const char* m) {
  goc_panic(reinterpret_cast<const uint8_t*>(m), static_cast<int64_t>(std::strlen(m)));
}

// Allocation-size arithmetic: a result past int (goc_int: 32 bits on
// wasm32) is a panic, not signed overflow (UB) and a too-small buffer.
static goc_int size_add(int64_t a, int64_t b) {
  goc_int r = 0;
  if (a < 0 || b < 0 || __builtin_add_overflow(a, b, &r)) {
    panic_cstr("runtime error: allocation size out of range");
  }
  return r;
}

static goc_int size_mul(int64_t a, int64_t b) {
  goc_int r = 0;
  if (a < 0 || b < 0 || __builtin_mul_overflow(a, b, &r)) {
    panic_cstr("runtime error: allocation size out of range");
  }
  return r;
}

// open(2) that is not inherited by programs os/exec starts and retries
// EINTR.
static int open_cloexec(const char* path, int flags, mode_t mode = 0) {
  int fd;
  do {
    fd = ::open(path, flags | O_CLOEXEC, mode);
  } while (fd < 0 && errno == EINTR);
  return fd;
}

// getenv under the lock os.Setenv takes: setenv may reallocate environ or
// replace the string a bare getenv returned. The value is
// copied before the lock is dropped; `found` tells "" from unset.
static std::string getenv_locked(const char* key, bool* found = nullptr) {
  return goc_rt::getenv_copy(key, found);
}

static std::string to_cstr(const GocString* s) {
  if (!s || !s->data || s->len <= 0) return {};
  return std::string(reinterpret_cast<const char*>(s->data),
                     static_cast<size_t>(s->len));
}

}  // namespace

namespace {

// Shortest decimal digits that read back as `v` (as a float when bits is 32):
// digits without the point, and the decimal exponent `dp` such that
// v = 0.d1d2... * 10^dp (strconv's decimal form).
static void shortest_digits(double v, int bits, std::string& digits, int& dp) {
  char buf[64];
  for (int p = 1; p <= 17; ++p) {
    std::snprintf(buf, sizeof(buf), "%.*e", p - 1, v);
    bool same = bits == 32 ? std::strtof(buf, nullptr) == static_cast<float>(v)
                           : std::strtod(buf, nullptr) == v;
    if (same || p == 17) break;
  }
  // buf is "[-]d.ddde[+-]XX"
  const char* q = buf;
  if (*q == '-') ++q;
  digits.clear();
  while (*q && *q != 'e') {
    if (*q != '.') digits.push_back(*q);
    ++q;
  }
  int exp10 = *q == 'e' ? std::atoi(q + 1) : 0;
  while (digits.size() > 1 && digits.back() == '0') digits.pop_back();
  dp = exp10 + 1;
  if (digits == "0") dp = 1;
}

static std::string fmt_e(bool neg, const std::string& d, int dp, char e) {
  std::string out = neg ? "-" : "";
  out.push_back(d[0]);
  if (d.size() > 1) {
    out.push_back('.');
    out.append(d, 1, std::string::npos);
  }
  int x = d == "0" ? 0 : dp - 1;
  out.push_back(e);
  out.push_back(x < 0 ? '-' : '+');
  if (x < 0) x = -x;
  if (x < 10) out.push_back('0');
  out += std::to_string(x);
  return out;
}

static std::string fmt_f(bool neg, const std::string& d, int dp) {
  std::string out = neg ? "-" : "";
  if (dp <= 0) {
    out += "0.";
    out.append(static_cast<size_t>(-dp), '0');
    out += d;
  } else if (static_cast<size_t>(dp) >= d.size()) {
    out += d;
    out.append(static_cast<size_t>(dp) - d.size(), '0');
  } else {
    out.append(d, 0, static_cast<size_t>(dp));
    out.push_back('.');
    out.append(d, static_cast<size_t>(dp), std::string::npos);
  }
  return out;
}

}  // namespace

// Go's float formatting (strconv.FormatFloat, fmt %v/%g/%e/%f): with
// prec < 0 the shortest digits that read back as the same value.
std::string goc_rt::format_float(double v, char verb, int prec, int bits) {
  if (std::isnan(v)) return "NaN";
  if (std::isinf(v)) return v < 0 ? "-Inf" : "+Inf";
  // Only float verbs reach snprintf's format string: anything else (%s,
  // %n, %p, ...) would make it read or write through a pointer argument
  // that is not there. Others format as %g.
  switch (verb) {
    case 'e': case 'E': case 'f': case 'F': case 'g': case 'G':
      break;
    default:
      verb = 'g';
  }
  if (prec >= 0) {
    // Go has no precision limit; a cap keeps the buffer bounded.
    constexpr int kMaxPrec = 4096;
    if (prec > kMaxPrec) prec = kMaxPrec;
    char fmt[16];
    std::snprintf(fmt, sizeof(fmt), "%%.%d%c", prec, verb);
    char small[512];
    int n = std::snprintf(small, sizeof(small), fmt, v);
    if (n < 0) return std::string();
    if (n < static_cast<int>(sizeof(small))) return std::string(small, static_cast<size_t>(n));
    // %.250f of 1e308 and the like: no truncation at 511 bytes.
    std::string big(static_cast<size_t>(n) + 1, '\0');
    std::snprintf(&big[0], big.size(), fmt, v);
    big.resize(static_cast<size_t>(n));
    return big;
  }
  bool neg = std::signbit(v);
  std::string d;
  int dp = 0;
  shortest_digits(std::fabs(v), bits, d, dp);
  switch (verb) {
    case 'e':
    case 'E':
      return fmt_e(neg, d, dp, verb);
    case 'f':
    case 'F':
      return fmt_f(neg, d, dp);
    default: {
      // %g: exponent form when the exponent is < -4 or >= 6 (shortest).
      int x = d == "0" ? 0 : dp - 1;
      if (x < -4 || x >= 6) return fmt_e(neg, d, dp, verb == 'G' ? 'E' : 'e');
      return fmt_f(neg, d, dp);
    }
  }
}

extern "C" {

// ---- Allocation & panic -----------------------------------------------------

void* goc_alloc(goc_int size, goc_int align) {
  if (size < 0) {
    const char* m = "runtime error: negative allocation size";
    goc_panic(reinterpret_cast<const uint8_t*>(m), static_cast<int64_t>(std::strlen(m)));
  }
  if constexpr (sizeof(size_t) < sizeof(goc_int)) {
    // wasm32: an int size need not fit size_t (docs/spec 33 1.1).
    if (static_cast<uint64_t>(size) > SIZE_MAX) {
      const char* m = "runtime error: allocation size out of range";
      goc_panic(reinterpret_cast<const uint8_t*>(m), static_cast<int64_t>(std::strlen(m)));
    }
  }
  size_t sz = size > 0 ? static_cast<size_t>(size) : 1;
  // Counting and the sampling countdown (rt_internal.h, AllocTls): plain
  // loads and stores on this thread's own state; alloc_slow once per
  // countdown.
  goc_rt::AllocTls& t = goc_rt::tls_alloc;
  t.allocs.store(t.allocs.load(std::memory_order_relaxed) + 1, std::memory_order_relaxed);
  int64_t left = t.left.load(std::memory_order_relaxed) - static_cast<int64_t>(sz);
  t.left.store(left, std::memory_order_relaxed);
  void* p = nullptr;
  if (__builtin_expect(left <= 0, 0)) {
    p = goc_rt::alloc_slow(sz, static_cast<size_t>(align), __builtin_frame_address(0));
  } else if (goc_rt::small::Heap* h = t.heap; h != nullptr && sz <= goc_rt::small::kSmallMax && align <= 16) {
    // Small objects (rt_alloc.inc): the current page's free list, else
    // its unused rest, else the slow path.
    namespace sm = goc_rt::small;
    int c = sm::size_class(sz);
    sm::Page* pg = h->cur[c];
    if (void* b = pg->free) {
      pg->free = *static_cast<void**>(b);
      pg->used++;
      return b;
    }
    if (pg->bump != pg->end) {
      p = pg->bump;
      pg->bump += pg->size;
      pg->used++;
      return p;
    }
    p = sm::alloc_slow(h, c);
    if (!p) p = std::malloc(sz);  // the range is full
  } else if (align > static_cast<int64_t>(sizeof(void*))) {
    size_t a = static_cast<size_t>(align);
    if (posix_memalign(&p, a, sz) != 0) p = nullptr;
  } else {
    p = std::malloc(sz);
  }
  if (!p) {
    const char* m = "runtime error: out of memory";
    goc_panic(reinterpret_cast<const uint8_t*>(m), static_cast<int64_t>(std::strlen(m)));
  }
  return p;
}

void* goc_zalloc(goc_int size, goc_int align) {
  if (size < 0) {
    const char* m = "runtime error: allocation size negative";
    goc_panic(reinterpret_cast<const uint8_t*>(m), static_cast<int64_t>(std::strlen(m)));
  }
  size_t sz = size > 0 ? static_cast<size_t>(size) : 1;
  void* p = goc_alloc(static_cast<int64_t>(sz), align);
  std::memset(p, 0, sz);
  return p;
}

void* goc_realloc(void* ptr, int64_t old_size, int64_t new_size, int64_t align) {
  if (!ptr) return goc_alloc(new_size, align);
  // The allocator's own realloc where nothing else needs the block to
  // move: it can grow a block in place, or remap a large one's pages,
  // rather than copy every byte into fresh memory that then faults in page
  // by page. A Vec doubling to millions of elements (an aggregate's group
  // keys) spent more time in that copy and those faults than in the
  // aggregation. It is counted as goc_alloc and goc_free would count it;
  // a block the heap profiler may have sampled, an over-aligned one, or one
  // whose countdown ends here takes the copying path below, so sampling
  // and the profiler's address checks see what they always did.
  {
    goc_rt::AllocTls& t = goc_rt::tls_alloc;
    uintptr_t a = reinterpret_cast<uintptr_t>(ptr);
    bool maybe_sampled = a - goc_rt::g_samp.lo.load(std::memory_order_relaxed) <
                             goc_rt::g_samp.len.load(std::memory_order_relaxed) ||
                         goc_rt::g_samp.outside.load(std::memory_order_relaxed) != 0;
    int64_t left = t.left.load(std::memory_order_relaxed) - new_size;
    if (goc_rt::small::contains(ptr)) {
      // Room in its slot already: the block stays where it is.
      if (new_size > 0 && align <= 16 && static_cast<uint64_t>(new_size) <= goc_rt::small::page_of(ptr)->size) {
        t.allocs.store(t.allocs.load(std::memory_order_relaxed) + 1, std::memory_order_relaxed);
        t.frees.store(t.frees.load(std::memory_order_relaxed) + 1, std::memory_order_relaxed);
        return ptr;
      }
    } else if (new_size > 0 && align <= static_cast<int64_t>(sizeof(void*)) && left > 0 &&
        t.state == goc_rt::kAllocListed && !maybe_sampled) {
      if (void* rp = std::realloc(ptr, static_cast<size_t>(new_size))) {
        t.allocs.store(t.allocs.load(std::memory_order_relaxed) + 1, std::memory_order_relaxed);
        t.frees.store(t.frees.load(std::memory_order_relaxed) + 1, std::memory_order_relaxed);
        t.left.store(left, std::memory_order_relaxed);
        return rp;
      }
    }
  }
  void* np = goc_alloc(new_size, align);
  int64_t cp = old_size < new_size ? old_size : new_size;
  if (cp > 0) {
    std::memcpy(np, ptr, static_cast<size_t>(cp));
  }
  goc_free(ptr);
  return np;
}

void goc_free(void* ptr) {
  if (!ptr) return;
  goc_rt::AllocTls& t = goc_rt::tls_alloc;
  t.frees.store(t.frees.load(std::memory_order_relaxed) + 1, std::memory_order_relaxed);
  if (__builtin_expect(t.state != goc_rt::kAllocListed, 0)) goc_rt::alloc_count_slow(t);
  if (goc_rt::small::contains(ptr)) {
    // A small object (rt_alloc.inc): back on its page's free list if this
    // thread owns the page, else on the page's list for remote frees.
    namespace sm = goc_rt::small;
    sm::Page* pg = sm::page_of(ptr);
    sm::Heap* h = t.heap;
    if (h != nullptr && pg->heap.load(std::memory_order_relaxed) == h) {
      *static_cast<void**>(ptr) = pg->free;
      pg->free = ptr;
      pg->used--;
      if (__builtin_expect(pg->state != sm::kPageCur, 0)) sm::free_slow(h, pg);
    } else {
      sm::free_remote(pg, ptr);
    }
    return;
  }
  // A sampled object is known by its address (rt_internal.h, SampRange).
  uintptr_t a = reinterpret_cast<uintptr_t>(ptr);
  if (__builtin_expect(a - goc_rt::g_samp.lo.load(std::memory_order_relaxed) <
                               goc_rt::g_samp.len.load(std::memory_order_relaxed) ||
                           goc_rt::g_samp.outside.load(std::memory_order_relaxed) != 0,
                       0)) {
    if (goc_rt::prof_free_sampled(ptr)) return;
  }
  std::free(ptr);
}

// ---- Closure environments ---------------------------------------------------
//
// A function value is { env, fn }. A closure's env is reference counted: a
// header in front of it holds the count and the function that drops the
// captured values. env is null for a plain function.

namespace {
struct GocEnvHeader {
  std::atomic<int64_t> refs;
  void (*drop)(void* env);
  void* base;  // what goc_free takes
};
constexpr int64_t kEnvHeader = 32;  // a multiple of 16, holds GocEnvHeader
static_assert(sizeof(GocEnvHeader) <= kEnvHeader, "env header");

GocEnvHeader* env_header(void* env) {
  return reinterpret_cast<GocEnvHeader*>(static_cast<uint8_t*>(env) - kEnvHeader);
}
}  // namespace

void* goc_closure_new(goc_int size, goc_int align, void (*drop)(void* env)) {
  if (align < 16) align = 16;
  int64_t pad = (kEnvHeader + align - 1) / align * align;
  auto* base = static_cast<uint8_t*>(goc_zalloc(size_add(pad, size), align));
  void* env = base + pad;
  GocEnvHeader* h = env_header(env);
  h->refs.store(1, std::memory_order_relaxed);
  h->drop = drop;
  h->base = base;
  return env;
}

void goc_closure_retain(void* env) {
  if (!env) return;
  env_header(env)->refs.fetch_add(1, std::memory_order_relaxed);
}

void goc_closure_release(void* env) {
  if (!env) return;
  GocEnvHeader* h = env_header(env);
  if (h->refs.fetch_sub(1, std::memory_order_acq_rel) != 1) return;
  if (h->drop) h->drop(env);
  goc_free(h->base);
}

void goc_vec_grow(GocVec* v, goc_int elem_size, goc_int elem_align,
                 goc_int min_cap) {
  if (min_cap < 0) {
    const char* m = "runtime error: makeslice: len out of range";
    goc_panic(reinterpret_cast<const uint8_t*>(m), static_cast<int64_t>(std::strlen(m)));
  }
  if (v->cap >= min_cap) return;
  int64_t esz = elem_size > 0 ? elem_size : 1;
  // Twice the room each time. The first time, 4 elements, but no more than
  // 128 bytes for elements not asked for: many a list keeps one or two.
  int64_t new_cap = v->cap;
  if (new_cap == 0) new_cap = esz <= 32 ? 4 : 128 / esz;
  if (v->cap != 0 && __builtin_mul_overflow(v->cap, int64_t{2}, &new_cap)) {
    new_cap = min_cap;
  }
  if (new_cap < min_cap) new_cap = min_cap;
  int64_t bytes = 0;
  if (__builtin_mul_overflow(new_cap, esz, &bytes)) {
    const char* m = "runtime error: makeslice: len out of range";
    goc_panic(reinterpret_cast<const uint8_t*>(m), static_cast<int64_t>(std::strlen(m)));
  }
  void* nd = goc_realloc(v->data, v->len * esz, bytes, elem_align);
  v->data = nd;
  v->cap = new_cap;
}

// 14 W1a: Vec's predeclared methods. Elements move as bytes; the compiler
// passes the element's drop function where elements are destroyed.
static void vec_panic(const char* m) {
  goc_panic(reinterpret_cast<const uint8_t*>(m), static_cast<int64_t>(std::strlen(m)));
}

// Opens a gap at i (0 <= i <= len): len grows by one, elements from i on
// move up; the caller stores the new element at i.
void* goc_vec_insert_gap(GocVec* v, goc_int elem_size, goc_int elem_align, goc_int i) {
  if (i < 0 || i > v->len) vec_panic("runtime error: Vec.Insert: index out of range");
  goc_vec_grow(v, elem_size, elem_align, v->len + 1);
  uint8_t* d = static_cast<uint8_t*>(v->data);
  if (elem_size > 0 && i < v->len) {
    std::memmove(d + (i + 1) * elem_size, d + i * elem_size, static_cast<size_t>((v->len - i) * elem_size));
  }
  v->len++;
  return d + i * elem_size;
}

// Moves element i into out and closes the gap.
void goc_vec_remove_at(GocVec* v, goc_int elem_size, goc_int i, void* out) {
  if (i < 0 || i >= v->len) vec_panic("runtime error: Vec.Remove: index out of range");
  uint8_t* d = static_cast<uint8_t*>(v->data);
  if (elem_size > 0) {
    std::memcpy(out, d + i * elem_size, static_cast<size_t>(elem_size));
    if (i + 1 < v->len) {
      std::memmove(d + i * elem_size, d + (i + 1) * elem_size, static_cast<size_t>((v->len - i - 1) * elem_size));
    }
  }
  v->len--;
}

// Moves the last element into out; 0 when v is empty.
int8_t goc_vec_pop(GocVec* v, goc_int elem_size, void* out) {
  if (v->len == 0) return 0;
  v->len--;
  if (elem_size > 0) {
    std::memcpy(out, static_cast<uint8_t*>(v->data) + v->len * elem_size, static_cast<size_t>(elem_size));
  }
  return 1;
}

// Keeps the first n elements, destroying the rest (drop may be null).
void goc_vec_truncate(GocVec* v, goc_int elem_size, goc_int n, void (*drop)(void*)) {
  if (n < 0 || n > v->len) vec_panic("runtime error: Vec.Truncate: length out of range");
  int64_t old = v->len;
  v->len = n;
  if (drop && elem_size > 0) {
    uint8_t* d = static_cast<uint8_t*>(v->data);
    for (int64_t i = n; i < old; i++) drop(d + i * elem_size);
  }
}

// Appends n elements copied from src, which may point into v's own buffer:
// a grown buffer gets both copies before the old one is freed.
void goc_vec_append_n(GocVec* v, goc_int elem_size, goc_int elem_align,
                     const void* src, goc_int n) {
  if (n <= 0) return;
  int64_t need = 0;
  if (__builtin_add_overflow(v->len, n, &need)) {
    const char* m = "runtime error: makeslice: len out of range";
    goc_panic(reinterpret_cast<const uint8_t*>(m), static_cast<int64_t>(std::strlen(m)));
  }
  if (elem_size <= 0) {
    // Zero-size elements ([]struct{}): nothing to copy, and src may be
    // null or point at nothing.
    v->len = need;
    if (v->cap < need) v->cap = need;
    return;
  }
  int64_t esz = elem_size;
  if (v->cap >= need) {
    std::memmove(static_cast<uint8_t*>(v->data) + v->len * esz, src,
                 static_cast<size_t>(n * esz));
    v->len = need;
    return;
  }
  GocVec nv{nullptr, v->len, 0};
  int64_t new_cap = 4;
  if (v->cap != 0 && __builtin_mul_overflow(v->cap, int64_t{2}, &new_cap)) {
    new_cap = need;
  }
  if (new_cap < need) new_cap = need;
  int64_t bytes = 0;
  if (__builtin_mul_overflow(new_cap, esz, &bytes)) {
    const char* m = "runtime error: makeslice: len out of range";
    goc_panic(reinterpret_cast<const uint8_t*>(m), static_cast<int64_t>(std::strlen(m)));
  }
  nv.data = goc_alloc(bytes, elem_align);
  nv.cap = new_cap;
  if (v->len > 0) std::memcpy(nv.data, v->data, static_cast<size_t>(v->len * esz));
  std::memcpy(static_cast<uint8_t*>(nv.data) + v->len * esz, src, static_cast<size_t>(n * esz));
  goc_free(v->data);
  v->data = nv.data;
  v->cap = nv.cap;
  v->len = need;
}

// Decodes the UTF-8 rune at s[i] (i < n) for `range` over a string, as Go
// does: an invalid or truncated sequence is U+FFFD with width 1.
int32_t goc_utf8_decode(const uint8_t* s, goc_int n, goc_int i, goc_int* width) {
  uint8_t b0 = s[i];
  *width = 1;
  if (b0 < 0x80) return b0;
  int64_t rem = n - i;
  auto cont = [&](int64_t k) { return k < rem && (s[i + k] & 0xC0) == 0x80; };
  if (b0 >= 0xC2 && b0 <= 0xDF && cont(1)) {
    *width = 2;
    return ((b0 & 0x1F) << 6) | (s[i + 1] & 0x3F);
  }
  if (b0 >= 0xE0 && b0 <= 0xEF && cont(1) && cont(2)) {
    uint8_t b1 = s[i + 1];
    if ((b0 == 0xE0 && b1 < 0xA0) || (b0 == 0xED && b1 > 0x9F)) return 0xFFFD;
    *width = 3;
    return ((b0 & 0x0F) << 12) | ((b1 & 0x3F) << 6) | (s[i + 2] & 0x3F);
  }
  if (b0 >= 0xF0 && b0 <= 0xF4 && cont(1) && cont(2) && cont(3)) {
    uint8_t b1 = s[i + 1];
    if ((b0 == 0xF0 && b1 < 0x90) || (b0 == 0xF4 && b1 > 0x8F)) return 0xFFFD;
    *width = 4;
    return ((b0 & 0x07) << 18) | ((b1 & 0x3F) << 12) | ((s[i + 2] & 0x3F) << 6) | (s[i + 3] & 0x3F);
  }
  return 0xFFFD;
}

void goc_vec_make(GocVec* out, goc_int elem_size, goc_int elem_align,
                 goc_int len, goc_int cap) {
  int64_t esz = elem_size > 0 ? elem_size : 1;
  int64_t bytes = 0;
  if (len < 0 || cap < 0 || len > cap || __builtin_mul_overflow(cap, esz, &bytes)) {
    const char* m = "runtime error: makeslice: len out of range";
    goc_panic(reinterpret_cast<const uint8_t*>(m), static_cast<int64_t>(std::strlen(m)));
  }
  void* dp = nullptr;
  if (cap > 0 && len == cap) {
    dp = goc_zalloc(bytes, elem_align);
  } else if (cap > 0) {
    // The rest is written before it is read, as after goc_vec_grow.
    dp = goc_alloc(bytes, elem_align);
    if (len > 0) std::memset(dp, 0, static_cast<size_t>(len * esz));
  }
  out->data = dp;
  out->len = len;
  out->cap = cap;
}

// goc_panic ends the process (spec 22 1.2; rt_trace.cpp): standard
// output's buffer first, then the message and the stack on standard error,
// then _exit(2), with no atexit handlers or static destructors.
__attribute__((noreturn)) void goc_panic(const uint8_t* msg, goc_int len) {
  goc_rt::unwind_try_raise(msg, static_cast<int64_t>(len), 0,
                           reinterpret_cast<uintptr_t>(__builtin_frame_address(0)));
  goc_rt::die_panic(msg, static_cast<int64_t>(len));
}

// A cell.Var or shared.Var borrow conflict (Spec34.4.6): the message names the cell, then
// one line for this call and one for the borrow that holds the cell. The
// holder is exact for a mutable borrow and for a single shared one; after
// a second shared borrow the compiler stops recording sites (1), and the
// line says so instead of naming a borrow that may have ended.
__attribute__((noreturn, cold)) void goc_refcell_fail(const goc_borrow_site* here, const void* cell) {
  static const char* const kKind[] = {"Get", "Set", "With", "Borrow", "BorrowMut", "WithRO"};
  auto kind = [](const goc_borrow_site* s) {
    return s->kind >= 0 && s->kind < 6 ? kKind[s->kind] : "?";
  };
  int64_t state;
  const void* holder;
  std::memcpy(&state, cell, sizeof state);
  std::memcpy(&holder, static_cast<const char*>(cell) + 8, sizeof holder);
  const auto* held = static_cast<const goc_borrow_site*>(holder);
  bool known = holder != nullptr && reinterpret_cast<uintptr_t>(holder) != 1;

  char loc_here[320], loc_held[320];
  std::snprintf(loc_here, sizeof loc_here, "%s:%d:%d", here->file, here->line, here->col);
  loc_held[0] = 0;
  if (known) std::snprintf(loc_held, sizeof loc_held, "%s:%d:%d", held->file, held->line, held->col);
  int w = static_cast<int>(std::strlen(loc_here));
  if (static_cast<int>(std::strlen(loc_held)) > w) w = static_cast<int>(std::strlen(loc_held));

  // Never freed: the process ends in goc_panic, which does not return.
  char buf[1536];
  int n = std::snprintf(buf, sizeof buf, "Var: %s%s%s\n  this:  %-9s  %-*s  in %s",
                        state < 0 ? "already mutably borrowed" : "already borrowed",
                        here->path[0] ? ": " : "", here->path, kind(here), w, loc_here, here->func);
  if (n < 0) n = 0;
  if (n > static_cast<int>(sizeof buf) - 1) n = sizeof buf - 1;
  int m;
  if (known) {
    m = std::snprintf(buf + n, sizeof buf - n, "\n  held:  %-9s  %-*s  in %s", kind(held), w, loc_held,
                      held->func);
  } else if (state > 0) {
    m = std::snprintf(buf + n, sizeof buf - n,
                      "\n  held:  %lld shared borrow%s (sites not recorded: more than one was taken)",
                      static_cast<long long>(state), state == 1 ? "" : "s");
  } else {
    m = std::snprintf(buf + n, sizeof buf - n, "\n  held:  (site not recorded)");
  }
  if (m > 0) n += m;
  if (n > static_cast<int>(sizeof buf) - 1) n = sizeof buf - 1;
  goc_panic(reinterpret_cast<const uint8_t*>(buf), n);
}

// A C++ exception caught by a goc-clang wrapper: it never crosses into
// goc frames; it panics with the exception's message.
__attribute__((noreturn, cold)) void goc_cxx_panic(const char* what) {
  char buf[512];
  int n = std::snprintf(buf, sizeof(buf), "C++ exception: %s", what ? what : "(unknown)");
  if (n < 0) n = 0;
  if (n >= static_cast<int>(sizeof(buf))) n = static_cast<int>(sizeof(buf)) - 1;
  goc_panic(reinterpret_cast<const uint8_t*>(buf), n);
}

__attribute__((noreturn, cold, noinline)) void goc_bounds_fail(goc_int idx,
                                                              goc_int len) {
  char buf[128];
  int n = std::snprintf(
      buf, sizeof(buf),
      "runtime error: index out of range [%lld] with length %lld",
      static_cast<long long>(idx), static_cast<long long>(len));
  goc_panic(reinterpret_cast<const uint8_t*>(buf), n);
}

__attribute__((noreturn, cold, noinline)) void goc_slice_fail(goc_int lo,
                                                             goc_int hi,
                                                             goc_int cap) {
  // Go's wording: the bound that fails, then what it was checked against.
  char buf[128];
  int n;
  if (hi < 0 || hi > cap) {
    n = std::snprintf(buf, sizeof(buf),
                      "runtime error: slice bounds out of range [:%lld] with "
                      "length %lld",
                      static_cast<long long>(hi), static_cast<long long>(cap));
  } else {
    n = std::snprintf(buf, sizeof(buf),
                      "runtime error: slice bounds out of range [%lld:%lld]",
                      static_cast<long long>(lo), static_cast<long long>(hi));
  }
  goc_panic(reinterpret_cast<const uint8_t*>(buf), n);
}

__attribute__((noreturn, cold, noinline)) void goc_divzero_fail(void) {
  const char* msg = "runtime error: integer divide by zero";
  goc_panic(reinterpret_cast<const uint8_t*>(msg),
           static_cast<int64_t>(std::strlen(msg)));
}

__attribute__((noreturn, cold, noinline)) void goc_shift_fail(void) {
  const char* msg = "runtime error: negative shift amount";
  goc_panic(reinterpret_cast<const uint8_t*>(msg),
           static_cast<int64_t>(std::strlen(msg)));
}

// The same checks with the values the compiler saw (Spec34.4.5): a record
// { n, n x { source text, unsigned } } and the n values, as i64. The
// values go on a line of their own under the message.
namespace {
struct CheckValText {
  const char* text;
  int64_t is_unsigned;
};
struct CheckVals {
  int64_t n;
  CheckValText v[1];  // n of them
};

__attribute__((noreturn)) void goc_fail_with_values(char* buf, size_t cap, int n, const void* rec,
                                                const int64_t* vals) {
  const auto* r = static_cast<const CheckVals*>(rec);
  if (n < 0) n = 0;
  if (r != nullptr && vals != nullptr && r->n > 0) {
    for (int64_t i = 0; i < r->n && static_cast<size_t>(n) + 1 < cap; ++i) {
      int m = r->v[i].is_unsigned
                  ? std::snprintf(buf + n, cap - n, "%s%s = %llu", i == 0 ? "\n  " : ", ", r->v[i].text,
                                  static_cast<unsigned long long>(vals[i]))
                  : std::snprintf(buf + n, cap - n, "%s%s = %lld", i == 0 ? "\n  " : ", ", r->v[i].text,
                                  static_cast<long long>(vals[i]));
      if (m < 0) break;
      n += m;
    }
  }
  if (static_cast<size_t>(n) >= cap) n = static_cast<int>(cap) - 1;
  goc_panic(reinterpret_cast<const uint8_t*>(buf), n);
}
}  // namespace

__attribute__((noreturn, cold, noinline)) void goc_bounds_fail_v(goc_int idx, goc_int len, const void* rec,
                                                                const int64_t* vals) {
  char buf[640];
  int n = std::snprintf(buf, sizeof(buf), "runtime error: index out of range [%lld] with length %lld",
                        static_cast<long long>(idx), static_cast<long long>(len));
  goc_fail_with_values(buf, sizeof buf, n, rec, vals);
}

__attribute__((noreturn, cold, noinline)) void goc_slice_fail_v(goc_int lo, goc_int hi, goc_int cap,
                                                               const void* rec, const int64_t* vals) {
  char buf[640];
  int n;
  if (hi < 0 || hi > cap) {
    n = std::snprintf(buf, sizeof(buf), "runtime error: slice bounds out of range [:%lld] with length %lld",
                      static_cast<long long>(hi), static_cast<long long>(cap));
  } else {
    n = std::snprintf(buf, sizeof(buf), "runtime error: slice bounds out of range [%lld:%lld]",
                      static_cast<long long>(lo), static_cast<long long>(hi));
  }
  goc_fail_with_values(buf, sizeof buf, n, rec, vals);
}

__attribute__((noreturn, cold, noinline)) void goc_divzero_fail_v(const void* rec, const int64_t* vals) {
  char buf[640];
  int n = std::snprintf(buf, sizeof(buf), "runtime error: integer divide by zero");
  goc_fail_with_values(buf, sizeof buf, n, rec, vals);
}

__attribute__((noreturn, cold, noinline)) void goc_shift_fail_v(const void* rec, const int64_t* vals) {
  char buf[640];
  int n = std::snprintf(buf, sizeof(buf), "runtime error: negative shift amount");
  goc_fail_with_values(buf, sizeof buf, n, rec, vals);
}

__attribute__((noreturn, cold, noinline)) void goc_nil_unwrap_fail(void) {
  const char* msg = "runtime error: use of a nil ?T value";
  goc_panic(reinterpret_cast<const uint8_t*>(msg),
           static_cast<int64_t>(std::strlen(msg)));
}

// ---- Strings ----------------------------------------------------------

namespace {
// String literals already live in static storage with a trailing NUL.  Borrow
// those directly instead of allocating a copy for every C call; dynamic
// strings still get the copy the C call requires.  `goc_cstr_free` recognizes
// borrowed pointers so the generated wrapper can keep calling it uniformly.
thread_local char* g_borrowed[64];
thread_local int g_borrowed_n = 0;
}  // namespace

namespace {
[[noreturn]] void goc_panic_cstr(const char* m) {
  goc_panic(reinterpret_cast<const uint8_t*>(m), static_cast<int64_t>(std::strlen(m)));
}
}  // namespace

const char* const* goc_cstrs(const GocString* names, goc_int n) {
  if (n < 0 || (n > 0 && !names)) goc_panic_cstr("runtime error: cstrs: bad slice");
  size_t count = static_cast<size_t>(n);
  size_t bytes = 0;
  if (__builtin_mul_overflow(count + 1, sizeof(char*), &bytes))
    goc_panic_cstr("runtime error: cstrs: too many strings");
  for (size_t i = 0; i < count; i++) {
    int64_t len = names[i].len > 0 ? names[i].len : 0;
    if (__builtin_add_overflow(bytes, static_cast<size_t>(len) + 1, &bytes))
      goc_panic_cstr("runtime error: cstrs: too large");
  }
  char* block = static_cast<char*>(std::malloc(bytes));
  if (!block) goc_panic_cstr("runtime error: out of memory");
  const char** arr = reinterpret_cast<const char**>(block);
  char* text = block + (count + 1) * sizeof(char*);
  for (size_t i = 0; i < count; i++) {
    size_t len = names[i].len > 0 ? static_cast<size_t>(names[i].len) : 0;
    if (len > 0 && names[i].data) std::memcpy(text, names[i].data, len);
    text[len] = 0;
    arr[i] = text;
    text += len + 1;
  }
  arr[count] = nullptr;
  return arr;
}

void goc_cstrs_free(const char* const* a) { std::free(const_cast<const char**>(a)); }

// goc_cstr_check: a string passed to C `const char*` must not contain NUL
// (docs/spec 32 2.12): C would see a shorter string than goc did.
void goc_cstr_check(const uint8_t* data, goc_int n) {
  if (data && n > 0 && std::memchr(data, 0, static_cast<size_t>(n)) != nullptr) {
    goc_panic_cstr("string passed to C contains NUL");
  }
}

// goc_cctype_check: the <ctype.h> functions take EOF or an unsigned char
// (docs/spec 32 2.4, a checked entry of the toolchain's list).
void goc_cctype_check(int64_t v) {
  if (v < -1 || v > 255) goc_panic_cstr("runtime error: <ctype.h> argument out of range (EOF or 0..255)");
}

char* goc_cstr_from_str(const GocString* s) {
  int64_t n = s ? s->len : 0;
  if (s) goc_cstr_check(s->data, n);
  if (s && s->data && n >= 0 && s->data[n] == 0) {
    char* p = const_cast<char*>(reinterpret_cast<const char*>(s->data));
    if (g_borrowed_n < 64) {
      g_borrowed[g_borrowed_n++] = p;
      return p;
    }
  }
  if (n < 0) n = 0;
  char* p = static_cast<char*>(goc_alloc(size_add(n, 1), 1));
  if (n > 0 && s->data) std::memcpy(p, s->data, static_cast<size_t>(n));
  p[n] = 0;
  return p;
}

void goc_cstr_free(char* p) {
  for (int i = 0; i < g_borrowed_n; i++) {
    if (g_borrowed[i] == p) {
      for (int j = i + 1; j < g_borrowed_n; j++) g_borrowed[j - 1] = g_borrowed[j];
      g_borrowed_n--;
      return;
    }
  }
  goc_free(p);
}

void goc_str_from_cstr(const char* p, GocString* out) {
  if (!p) { goc_str_from_bytes(nullptr, 0, out); return; }
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(p),
                    static_cast<int64_t>(std::strlen(p)), out);
}

void goc_str_from_bytes(const uint8_t* data, goc_int len, GocString* out) {
  if (!out) return;
  if (len <= 0) {
    *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
    return;
  }
  int64_t total = size_add(static_cast<int64_t>(offsetof(GocStrOwner, bytes)), size_add(len, 1));
  auto* o = static_cast<GocStrOwner*>(goc_alloc(total, alignof(GocStrOwner)));
  o->refs.store(1, std::memory_order_relaxed);
  o->len = len;
  if (data) {
    std::memcpy(o->bytes, data, static_cast<size_t>(len));
  }
  o->bytes[len] = 0;
  *out = GocString{o, o->bytes, len};
}

void goc_str_retain(const GocString* s) {
  if (!s || !s->owner) return;
  auto* o = static_cast<GocStrOwner*>(s->owner);
  o->refs.fetch_add(1, std::memory_order_relaxed);
}

void goc_str_release(const GocString* s) {
  if (!s || !s->owner) return;
  auto* o = static_cast<GocStrOwner*>(s->owner);
  if (o->refs.fetch_sub(1, std::memory_order_acq_rel) == 1) {
#if !defined(__wasi__)
    if (o->len == kStrMapped) {
      auto* m = reinterpret_cast<GocStrMapped*>(o);
      ::munmap(m->addr, m->size);
    }
#endif
    goc_free(o);
  }
}

void goc_str_concat(const GocString* a, const GocString* b, GocString* out) {
  if (!out) return;
  if (!a || a->len <= 0) {
    if (b) {
      goc_str_retain(b);
      *out = *b;
    } else {
      *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
    }
    return;
  }
  if (!b || b->len <= 0) {
    goc_str_retain(a);
    *out = *a;
    return;
  }
  int64_t len = size_add(a->len, b->len);
  int64_t total = size_add(static_cast<int64_t>(offsetof(GocStrOwner, bytes)), size_add(len, 1));
  auto* o = static_cast<GocStrOwner*>(goc_alloc(total, alignof(GocStrOwner)));
  o->refs.store(1, std::memory_order_relaxed);
  o->len = len;
  std::memcpy(o->bytes, a->data, static_cast<size_t>(a->len));
  std::memcpy(o->bytes + a->len, b->data, static_cast<size_t>(b->len));
  o->bytes[len] = 0;
  *out = GocString{o, o->bytes, static_cast<goc_int>(len)};
}

// string(rune(r)): r encoded as UTF-8, or U+FFFD if it is not a valid code
// point (Go).
void goc_str_from_rune(int64_t r, GocString* out) {
  uint8_t b[4];
  int n;
  if (r < 0 || r > 0x10FFFF || (r >= 0xD800 && r <= 0xDFFF)) r = 0xFFFD;
  if (r < 0x80) {
    b[0] = static_cast<uint8_t>(r);
    n = 1;
  } else if (r < 0x800) {
    b[0] = static_cast<uint8_t>(0xC0 | (r >> 6));
    b[1] = static_cast<uint8_t>(0x80 | (r & 0x3F));
    n = 2;
  } else if (r < 0x10000) {
    b[0] = static_cast<uint8_t>(0xE0 | (r >> 12));
    b[1] = static_cast<uint8_t>(0x80 | ((r >> 6) & 0x3F));
    b[2] = static_cast<uint8_t>(0x80 | (r & 0x3F));
    n = 3;
  } else {
    b[0] = static_cast<uint8_t>(0xF0 | (r >> 18));
    b[1] = static_cast<uint8_t>(0x80 | ((r >> 12) & 0x3F));
    b[2] = static_cast<uint8_t>(0x80 | ((r >> 6) & 0x3F));
    b[3] = static_cast<uint8_t>(0x80 | (r & 0x3F));
    n = 4;
  }
  goc_str_from_bytes(b, n, out);
}

// string(rs) for a []const rune view: each rune encoded as UTF-8 (U+FFFD
// for one that is not a valid code point), as Go.
void goc_str_from_runes(const int32_t* rs, goc_int n, GocString* out) {
  goc_int total = 0;
  for (goc_int i = 0; i < n; i++) {
    int64_t r = rs[i];
    if (r < 0 || r > 0x10FFFF || (r >= 0xD800 && r <= 0xDFFF)) r = 0xFFFD;
    total += r < 0x80 ? 1 : r < 0x800 ? 2 : r < 0x10000 ? 3 : 4;
  }
  uint8_t* buf = static_cast<uint8_t*>(std::malloc(total > 0 ? static_cast<size_t>(total) : 1));
  if (!buf) goc_panic(reinterpret_cast<const uint8_t*>("out of memory"), 13);
  goc_int k = 0;
  for (goc_int i = 0; i < n; i++) {
    int64_t r = rs[i];
    if (r < 0 || r > 0x10FFFF || (r >= 0xD800 && r <= 0xDFFF)) r = 0xFFFD;
    if (r < 0x80) {
      buf[k++] = static_cast<uint8_t>(r);
    } else if (r < 0x800) {
      buf[k++] = static_cast<uint8_t>(0xC0 | (r >> 6));
      buf[k++] = static_cast<uint8_t>(0x80 | (r & 0x3F));
    } else if (r < 0x10000) {
      buf[k++] = static_cast<uint8_t>(0xE0 | (r >> 12));
      buf[k++] = static_cast<uint8_t>(0x80 | ((r >> 6) & 0x3F));
      buf[k++] = static_cast<uint8_t>(0x80 | (r & 0x3F));
    } else {
      buf[k++] = static_cast<uint8_t>(0xF0 | (r >> 18));
      buf[k++] = static_cast<uint8_t>(0x80 | ((r >> 12) & 0x3F));
      buf[k++] = static_cast<uint8_t>(0x80 | ((r >> 6) & 0x3F));
      buf[k++] = static_cast<uint8_t>(0x80 | (r & 0x3F));
    }
  }
  goc_str_from_bytes(buf, total, out);
  std::free(buf);
}

// Vec[rune](s): s decoded as UTF-8, an invalid byte as U+FFFD (Go).
void goc_runes_from_str(const uint8_t* s, goc_int n, GocVec* out) {
  goc_int count = 0;
  goc_int w = 0;
  for (goc_int i = 0; i < n; i += w) {
    goc_utf8_decode(s, n, i, &w);
    count++;
  }
  goc_vec_make(out, 4, 4, count, count);
  int32_t* rs = static_cast<int32_t*>(out->data);
  goc_int j = 0;
  for (goc_int i = 0; i < n; i += w) {
    rs[j++] = goc_utf8_decode(s, n, i, &w);
  }
}

bool goc_str_eq(const GocString* a, const GocString* b) {
  if (a->len != b->len) return false;
  if (a->len == 0 || a->data == b->data) return true;
  return std::memcmp(a->data, b->data, static_cast<size_t>(a->len)) == 0;
}

int64_t goc_str_cmp(const GocString* a, const GocString* b) {
  int64_t n = a->len < b->len ? a->len : b->len;
  if (n > 0) {
    int c = std::memcmp(a->data, b->data, static_cast<size_t>(n));
    if (c != 0) return c < 0 ? -1 : 1;
  }
  if (a->len < b->len) return -1;
  if (a->len > b->len) return 1;
  return 0;
}

void goc_str_slice(const GocString* s, goc_int lo, goc_int hi, GocString* out) {
  if (lo < 0 || hi < lo || hi > s->len) {
    goc_slice_fail(lo, hi, s->len);
  }
  if (lo == hi) {
    *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
    return;
  }
  goc_str_retain(s);
  *out = GocString{s->owner, s->data + lo, hi - lo};
}

// ---- Errors -----------------------------------------------------------

GocError goc_err_new_static(const GocStaticError* st) {
  return reinterpret_cast<uintptr_t>(st) | static_cast<uintptr_t>(1);
}

GocError goc_err_new_basic(const GocString* msg) {
  return goc_err_new_wrapped(msg, 0);
}

GocError goc_err_new_wrapped(const GocString* msg, GocError wrapped) {
  auto* e = static_cast<GocHeapError*>(
      goc_alloc(sizeof(GocHeapError), alignof(GocHeapError)));
  e->refs.store(1, std::memory_order_relaxed);
  e->type_id = 0;
  if (msg) {
    goc_str_retain(msg);
    e->msg = *msg;
  } else {
    e->msg = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
  }
  goc_err_retain(wrapped);
  e->wrapped = wrapped;
  e->also = 0;
  e->payload = nullptr;
  e->drop_fn = nullptr;
  e->loc = nullptr;
  return reinterpret_cast<GocError>(e);
}

GocError goc_err_new_basic_at(const GocString* msg, const goc_caller_loc* loc) {
  GocError e = goc_err_new_wrapped(msg, 0);
  goc_err_set_loc(e, loc);
  return e;
}

GocError goc_err_new_wrapped_at(const GocString* msg, GocError wrapped, const goc_caller_loc* loc) {
  GocError e = goc_err_new_wrapped(msg, wrapped);
  goc_err_set_loc(e, loc);
  return e;
}

// goc_err_set_wrapped: e (just made from a Box[E]) wraps w, what E's
// Unwrap() returned: errors.Is / As follow it (Spec5 1.3). e takes w's
// reference. Errors are immutable, so asking once at creation is enough.
void goc_err_set_wrapped(GocError e, GocError w) {
  if (e == 0 || (e & 1) != 0) {
    goc_err_release(w);
    return;
  }
  auto* h = reinterpret_cast<GocHeapError*>(e);
  goc_err_release(h->wrapped);
  h->wrapped = w;
}

// goc_err_add_also: e (just made, not yet shared) also wraps w, after the
// errors it already does (fmt.Errorf's second and later %w). e takes a
// reference of w.
void goc_err_add_also(GocError e, GocError w) {
  if (w == 0) return;
  if (e == 0 || (e & 1) != 0) return;
  auto* h = reinterpret_cast<GocHeapError*>(e);
  GocError holder = goc_err_new_wrapped(nullptr, w);
  reinterpret_cast<GocHeapError*>(holder)->type_id = kErrAlsoHolder;
  GocError* tail = &h->also;
  while (*tail != 0) tail = &reinterpret_cast<GocHeapError*>(*tail)->also;
  *tail = holder;
}

// goc_err_also: the first holder of e's `also` list (it wraps the error;
// its own also is the next holder), or 0; a new reference.
GocError goc_err_also(GocError e) {
  if (e == 0 || (e & 1) != 0) return 0;
  auto* h = reinterpret_cast<GocHeapError*>(e);
  goc_err_retain(h->also);
  return h->also;
}

void goc_err_set_loc(GocError e, const goc_caller_loc* loc) {
  if (e == 0 || (e & 1) != 0) return;
  reinterpret_cast<GocHeapError*>(e)->loc = loc;
}

// %+v and panic(err): one line per error in the chain, innermost (where
// it was made) first, then each wrapping outward.
void goc_err_locations(GocError e, GocString* out) {
  const goc_caller_loc* locs[64];
  int n = 0;
  for (GocError c = e; c != 0 && n < 64;) {
    if ((c & 1) != 0) {
      locs[n++] = nullptr;  // a static error: made by the runtime
      break;
    }
    auto* h = reinterpret_cast<GocHeapError*>(c);
    locs[n++] = h->loc;
    c = h->wrapped;
  }
  std::string text;
  int w = 0;
  char where[64][300];
  for (int i = 0; i < n; ++i) {
    const goc_caller_loc* l = locs[i];
    if (l) {
      std::snprintf(where[i], sizeof where[i], "%s:%d:%d", l->file, l->line, l->col);
    } else {
      std::snprintf(where[i], sizeof where[i], "(location unknown)");
    }
    int len = static_cast<int>(std::strlen(where[i]));
    if (len > w) w = len;
  }
  for (int i = n - 1; i >= 0; --i) {
    char line[400];
    const goc_caller_loc* l = locs[i];
    int m = std::snprintf(line, sizeof line, "%s  %s  %-*s%s%s", text.empty() ? "" : "\n",
                          i == n - 1 ? "created at" : "wrapped at", w, where[i], l && l->func[0] ? "  in " : "",
                          l ? l->func : "");
    // Trailing blanks of the padding when there is no function name.
    while (m > 0 && line[m - 1] == ' ') line[--m] = 0;
    text += line;
  }
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(text.data()), static_cast<int64_t>(text.size()), out);
}

// std/debug's Caller (Spec34.7.3): the fields of the call site passed.
void goc_debug_caller_file(const goc_caller_loc* l, GocString* out) { goc_str_from_cstr(l ? l->file : "", out); }
void goc_debug_caller_func(const goc_caller_loc* l, GocString* out) { goc_str_from_cstr(l ? l->func : "", out); }
goc_int goc_debug_caller_line(const goc_caller_loc* l) { return l ? l->line : 0; }
goc_int goc_debug_caller_col(const goc_caller_loc* l) { return l ? l->col : 0; }

__attribute__((noreturn)) void goc_panic_err(GocError e) {
  GocString msg{}, locs{};
  goc_err_message(e, &msg);
  goc_err_locations(e, &locs);
  std::string text(reinterpret_cast<const char*>(msg.data), static_cast<size_t>(msg.len));
  if (locs.len > 0) {
    text += "\n";
    text.append(reinterpret_cast<const char*>(locs.data), static_cast<size_t>(locs.len));
  }
  goc_str_release(&msg);
  goc_str_release(&locs);
  goc_rt::unwind_try_raise(reinterpret_cast<const uint8_t*>(text.data()),
                           static_cast<int64_t>(text.size()), e,
                           reinterpret_cast<uintptr_t>(__builtin_frame_address(0)));
  goc_rt::die_panic(reinterpret_cast<const uint8_t*>(text.data()),
                    static_cast<int64_t>(text.size()));
}

GocError goc_err_new_custom(int64_t type_id, const GocString* msg, void* payload,
                          int64_t payload_size, void (*drop_fn)(void*)) {
  return goc_err_new_custom_aligned(type_id, msg, payload, payload_size, 16, drop_fn);
}

GocError goc_err_new_custom_aligned(int64_t type_id, const GocString* msg, void* payload,
                                  int64_t payload_size, int64_t payload_align,
                                  void (*drop_fn)(void*)) {
  auto* e = static_cast<GocHeapError*>(
      goc_alloc(sizeof(GocHeapError), alignof(GocHeapError)));
  e->refs.store(1, std::memory_order_relaxed);
  e->type_id = type_id;
  if (msg) {
    goc_str_retain(msg);
    e->msg = *msg;
  } else {
    e->msg = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
  }
  e->wrapped = 0;
  e->also = 0;
  if (payload && payload_size > 0) {
    e->payload = goc_alloc(payload_size, payload_align > 16 ? payload_align : 16);
    std::memcpy(e->payload, payload, static_cast<size_t>(payload_size));
  } else {
    e->payload = nullptr;
  }
  e->drop_fn = drop_fn;
  e->loc = nullptr;
  return reinterpret_cast<GocError>(e);
}

void goc_err_retain(GocError e) {
  if (e == 0 || (e & 1) != 0) return;
  auto* h = reinterpret_cast<GocHeapError*>(e);
  h->refs.fetch_add(1, std::memory_order_relaxed);
}

// Iterative down a chain of wrapped errors: a deep chain must not overflow
// a task's 256 KB stack.
void goc_err_release(GocError e) {
  while (e != 0 && (e & 1) == 0) {
    auto* h = reinterpret_cast<GocHeapError*>(e);
    if (h->refs.fetch_sub(1, std::memory_order_acq_rel) != 1) return;
    goc_str_release(&h->msg);
    GocError next = h->wrapped;
    // An also list is short (one holder per extra %w): recursion is fine.
    goc_err_release(h->also);
    if (h->payload) {
      if (h->drop_fn) h->drop_fn(h->payload);
      goc_free(h->payload);
    }
    goc_free(h);
    e = next;
  }
}

void goc_err_message(GocError e, GocString* out) {
  if (!out) return;
  if (e == 0) {
    *out = GocString{nullptr, reinterpret_cast<const uint8_t*>("<nil>"), 5};
    return;
  }
  if ((e & 1) != 0) {
    const auto* st = reinterpret_cast<const GocStaticError*>(e & ~uintptr_t(1));
    *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(st->msg),
                    st->msg_len};
    return;
  }
  auto* h = reinterpret_cast<GocHeapError*>(e);
  goc_str_retain(&h->msg);
  *out = h->msg;
}

GocError goc_err_unwrap(GocError e) {
  if (e == 0 || (e & 1) != 0) return 0;
  auto* h = reinterpret_cast<GocHeapError*>(e);
  goc_err_retain(h->wrapped);
  return h->wrapped;
}

// Is and As search the tree depth first, as Go: each error, then (in
// order) the errors it wraps -- `wrapped`, then its also list.
bool goc_err_is(GocError e, GocError target) {
  if (target == 0) return e == 0;
  while (e != 0) {
    if (e == target) return true;
    if ((e & 1) != 0) break;
    auto* h = reinterpret_cast<GocHeapError*>(e);
    if (h->also != 0 && goc_err_is(h->also, target)) return true;
    e = h->wrapped;
  }
  return false;
}

const void* goc_err_as(GocError e, int64_t type_id) {
  while (e != 0) {
    if ((e & 1) != 0) break;
    auto* h = reinterpret_cast<GocHeapError*>(e);
    if (h->type_id == type_id) {
      // A zero-size error type has no payload; any non-null pointer will do.
      return h->payload != nullptr ? h->payload : static_cast<const void*>(h);
    }
    if (h->also != 0) {
      // Searched before `wrapped`: Go visits the first %w, then the
      // next; `wrapped` is the first %w here, so look there first.
      if (const void* p = goc_err_as(h->wrapped, type_id)) return p;
      return goc_err_as(h->also, type_id);
    }
    e = h->wrapped;
  }
  return nullptr;
}

const void* goc_err_as_iface(GocError e, const void* (*find)(int64_t type_id),
                             const void** vtable) {
  *vtable = nullptr;
  while (e != 0) {
    if ((e & 1) != 0) break;
    auto* h = reinterpret_cast<GocHeapError*>(e);
    if (const void* vt = find(h->type_id)) {
      *vtable = vt;
      return h->payload != nullptr ? h->payload : static_cast<const void*>(h);
    }
    if (h->also != 0) {
      // The order goc_err_as searches in.
      if (const void* p = goc_err_as_iface(h->wrapped, find, vtable)) return p;
      return goc_err_as_iface(h->also, find, vtable);
    }
    e = h->wrapped;
  }
  return nullptr;
}

// ---- Generic Map -------------------------------------------------------

// (Read by tools/jsonsimd/simd.c and goc_lldb.py too.)
struct GocMap {
  int64_t len;
  int64_t used;
  int64_t cap;
  int64_t val_offset;
  int64_t slot_stride;
  uint32_t* tags;  // kTagEmpty, kTagDeleted, or kTagUsed | low bits of the hash
  uint8_t* slots;  // after the tags, in the same block
};

// The tag of a slot in use keeps the hash of its key, so a probe compares keys
// only where the hashes agree, and growing hashes no key again.
constexpr uint32_t kTagEmpty = 0;
constexpr uint32_t kTagDeleted = 1;
constexpr uint32_t kTagUsed = 0x80000000u;

static inline uint32_t map_tag(uint64_t h) { return static_cast<uint32_t>(h) | kTagUsed; }

static int64_t align_up(int64_t v, int64_t a) {
  if (a <= 1) return v;
  return (v + a - 1) & ~(a - 1);
}

// Gives m empty arrays of cap slots (a power of two).
static void map_arrays(GocMap* m, const GocMapDesc* d, int64_t cap) {
  m->len = 0;
  m->used = 0;
  m->cap = cap;
  int64_t ka = d->key_align > 0 ? d->key_align : 1;
  int64_t va = d->val_align > 0 ? d->val_align : 1;
  int64_t ma = ka > va ? ka : va;
  m->val_offset = align_up(d->key_size, va);
  m->slot_stride = align_up(m->val_offset + d->val_size, ma);
  if (m->slot_stride < 1) m->slot_stride = 1;
  if (ma < 16) ma = 16;
  int64_t head = align_up(size_mul(cap, 4), ma);
  m->tags = static_cast<uint32_t*>(goc_alloc(size_add(head, size_mul(cap, m->slot_stride)), ma));
  std::memset(m->tags, 0, static_cast<size_t>(cap) * 4);
  m->slots = reinterpret_cast<uint8_t*>(m->tags) + head;
}

// Rebuilds the table at new_cap. The GocMap header itself is kept (only its
// arrays are replaced): a `for range` over the map holds the header pointer
// across its body, which may insert and so grow the map (a
// new header used to be allocated and the old one freed under the loop).
// Entries may then be met again, or not, later in that same loop.
static void map_rehash(GocMap** mp, const GocMapDesc* d, int64_t new_cap) {
  if (!*mp) {
    auto* m = static_cast<GocMap*>(goc_alloc(sizeof(GocMap), alignof(GocMap)));
    map_arrays(m, d, new_cap);
    *mp = m;
    return;
  }
  GocMap old = **mp;
  GocMap* m = *mp;
  map_arrays(m, d, new_cap);
  uint64_t mask = static_cast<uint64_t>(new_cap - 1);
  for (int64_t i = 0; i < old.cap; ++i) {
    uint32_t tag = old.tags[i];
    if (tag < kTagUsed) continue;
    uint8_t* oslot = old.slots + i * old.slot_stride;
    // Up to 2**31 slots, the tag holds all the bits an index takes.
    uint64_t h = new_cap <= int64_t{1} << 31 ? tag & ~kTagUsed : d->hash_key(oslot);
    uint64_t idx = h & mask;
    while (m->tags[idx] != kTagEmpty) idx = (idx + 1) & mask;
    m->tags[idx] = tag;
    std::memcpy(m->slots + idx * m->slot_stride, oslot, static_cast<size_t>(old.slot_stride));
  }
  m->len = old.len;
  m->used = old.len;
  goc_free(old.tags);
}

// The slot of key in m, whose hash is h, or -1.
static int64_t map_find(const GocMap* m, const GocMapDesc* desc, const void* key, uint64_t h) {
  uint64_t mask = static_cast<uint64_t>(m->cap - 1);
  uint32_t want = map_tag(h);
  uint64_t idx = h & mask;
  for (int64_t probes = 0; probes < m->cap; ++probes) {
    uint32_t tag = m->tags[idx];
    if (tag == kTagEmpty) return -1;
    if (tag == want && desc->eq_key(m->slots + idx * m->slot_stride, key)) {
      return static_cast<int64_t>(idx);
    }
    idx = (idx + 1) & mask;
  }
  return -1;
}

void* goc_map_get(GocMap* m, const GocMapDesc* desc, const void* key) {
  if (!m || m->len == 0) return nullptr;
  int64_t idx = map_find(m, desc, key, desc->hash_key(key));
  return idx < 0 ? nullptr : m->slots + idx * m->slot_stride + m->val_offset;
}

// The value of key in *mp, zero for a new one. moved: key is the map's now.
static inline __attribute__((always_inline)) void* map_insert(GocMap** mp, const GocMapDesc* desc,
                                                              void* key, bool moved) {
  if (!*mp) {
    map_rehash(mp, desc, 8);
  } else if (size_mul(size_add((*mp)->used, 1), 10) >= size_mul((*mp)->cap, 7)) {
    int64_t next_cap = (*mp)->len >= (*mp)->cap / 2 ? size_mul((*mp)->cap, 2) : (*mp)->cap;
    map_rehash(mp, desc, next_cap);
  }
  GocMap* m = *mp;
  uint64_t mask = static_cast<uint64_t>(m->cap - 1);
  uint64_t h = desc->hash_key(key);
  uint32_t want = map_tag(h);
  uint64_t idx = h & mask;
  int64_t first_tomb = -1;
  // The table is never full: the probe ends at an empty slot.
  for (;;) {
    uint32_t tag = m->tags[idx];
    if (tag == kTagEmpty) {
      uint64_t dst_idx = first_tomb >= 0 ? static_cast<uint64_t>(first_tomb) : idx;
      if (first_tomb < 0) m->used++;
      uint8_t* slot = m->slots + dst_idx * m->slot_stride;
      if (desc->copy_key && !moved) {
        desc->copy_key(slot, key);
      } else if (desc->key_size > 0) {
        std::memcpy(slot, key, static_cast<size_t>(desc->key_size));
      }
      m->tags[dst_idx] = want;
      m->len++;
      if (desc->val_size > 0) {
        std::memset(slot + m->val_offset, 0, static_cast<size_t>(desc->val_size));
      }
      return slot + m->val_offset;
    }
    if (tag == want) {
      uint8_t* slot = m->slots + idx * m->slot_stride;
      if (desc->eq_key(slot, key)) {
        if (moved && desc->drop_key) desc->drop_key(key);
        return slot + m->val_offset;
      }
    } else if (tag == kTagDeleted && first_tomb < 0) {
      first_tomb = static_cast<int64_t>(idx);
    }
    idx = (idx + 1) & mask;
  }
}

void* goc_map_get_or_insert(GocMap** mp, const GocMapDesc* desc, const void* key) {
  return map_insert(mp, desc, const_cast<void*>(key), false);
}

// goc_map_get_or_insert that takes the key: the caller does not drop it.
void* goc_map_put(GocMap** mp, const GocMapDesc* desc, void* key) {
  return map_insert(mp, desc, key, true);
}

// A new map with string keys of the n entries at slots, which are as in a map's
// slots: the key and at once the value, of val_size bytes (a multiple of 8). A
// later entry replaces an earlier one with its key; the result is how many
// were, which are now at the start of slots. The rest is the map's.
// (encoding/json builds its objects with it: tools/jsonsimd/simd.c.)
int64_t goc_map_from_slots(GocMap** out, uint8_t* slots, int64_t n, int64_t val_size) {
  GocMapDesc d{};
  d.key_size = sizeof(GocString);
  d.key_align = 8;
  d.val_size = val_size;
  d.val_align = 8;
  int64_t cap = 8;
  while (n * 10 >= cap * 7) cap *= 2;
  auto* m = static_cast<GocMap*>(goc_alloc(sizeof(GocMap), alignof(GocMap)));
  map_arrays(m, &d, cap);
  uint64_t mask = static_cast<uint64_t>(cap - 1);
  int64_t replaced = 0;
  size_t stride = static_cast<size_t>(m->slot_stride);
  for (int64_t i = 0; i < n; ++i) {
    uint8_t* from = slots + i * m->slot_stride;
    auto* key = reinterpret_cast<const GocString*>(from);
    uint64_t h = goc_hash_bytes(key->data, key->len);
    uint32_t want = map_tag(h);
    uint64_t idx = h & mask;
    for (;; idx = (idx + 1) & mask) {
      uint8_t* to = m->slots + idx * stride;
      if (m->tags[idx] == kTagEmpty) {
        m->tags[idx] = want;
        std::memcpy(to, from, stride);
        m->len++;
        break;
      }
      auto* old = reinterpret_cast<const GocString*>(to);
      if (m->tags[idx] == want && old->len == key->len &&
          std::memcmp(old->data, key->data, static_cast<size_t>(key->len)) == 0) {
        uint8_t* back = slots + replaced++ * m->slot_stride;
        for (size_t k = 0; k < stride; k += 8) {
          uint64_t a, b;
          std::memcpy(&a, to + k, 8);
          std::memcpy(&b, from + k, 8);
          std::memcpy(to + k, &b, 8);
          std::memcpy(back + k, &a, 8);
        }
        break;
      }
    }
  }
  m->used = m->len;
  *out = m;
  return replaced;
}

void goc_map_delete(GocMap* m, const GocMapDesc* desc, const void* key) {
  if (!m || m->len == 0) return;
  int64_t idx = map_find(m, desc, key, desc->hash_key(key));
  if (idx < 0) return;
  uint8_t* slot = m->slots + idx * m->slot_stride;
  if (desc->drop_key) desc->drop_key(slot);
  if (desc->drop_val) desc->drop_val(slot + m->val_offset);
  m->tags[idx] = kTagDeleted;
  m->len--;
}

goc_int goc_map_len(GocMap* m) { return m ? m->len : 0; }

// 14 W1a: m.Take(k) moves the value out into out and deletes the key.
int8_t goc_map_take(GocMap* m, const GocMapDesc* desc, const void* key, void* out) {
  if (!m || m->len == 0) return 0;
  int64_t idx = map_find(m, desc, key, desc->hash_key(key));
  if (idx < 0) return 0;
  uint8_t* slot = m->slots + idx * m->slot_stride;
  if (desc->drop_key) desc->drop_key(slot);
  if (desc->val_size > 0) std::memcpy(out, slot + m->val_offset, static_cast<size_t>(desc->val_size));
  m->tags[idx] = kTagDeleted;
  m->len--;
  return 1;
}

// 14 W1a: m.Clear() deletes every key, keeping the table.
void goc_map_clear(GocMap* m, const GocMapDesc* desc) {
  if (!m) return;
  for (int64_t i = 0; i < m->cap; ++i) {
    if (m->tags[i] >= kTagUsed) {
      uint8_t* slot = m->slots + i * m->slot_stride;
      if (desc->drop_key) desc->drop_key(slot);
      if (desc->drop_val) desc->drop_val(slot + m->val_offset);
    }
    m->tags[i] = kTagEmpty;
  }
  m->len = 0;
  m->used = 0;
}

void goc_map_drop(GocMap* m, const GocMapDesc* desc) {
  if (!m) return;
  if (desc->drop_key || desc->drop_val) {
    for (int64_t i = 0; i < m->cap; ++i) {
      if (m->tags[i] < kTagUsed) continue;
      uint8_t* slot = m->slots + i * m->slot_stride;
      if (desc->drop_key) desc->drop_key(slot);
      if (desc->drop_val) desc->drop_val(slot + m->val_offset);
    }
  }
  goc_free(m->tags);
  goc_free(m);
}

bool goc_map_iter_next(GocMap* m, int64_t* cursor, void** out_key,
                      void** out_val) {
  if (!m) return false;
  while (*cursor < m->cap) {
    int64_t i = (*cursor)++;
    if (m->tags[i] >= kTagUsed) {
      uint8_t* slot = m->slots + i * m->slot_stride;
      if (out_key) *out_key = slot;
      if (out_val) *out_val = slot + m->val_offset;
      return true;
    }
  }
  return false;
}

// A per-process seed for map hashing (06 P2): keys chosen
// to collide in one process do not collide in another, and iteration order
// is not something a program can rely on (as in Go).
static uint64_t hash_seed() {
  static const uint64_t seed = [] {
    uint64_t v = 0;
    if (::getentropy(&v, sizeof(v)) != 0) {
      v = static_cast<uint64_t>(reinterpret_cast<uintptr_t>(&v)) ^
          static_cast<uint64_t>(std::chrono::steady_clock::now().time_since_epoch().count());
    }
    return v;
  }();
  return seed;
}

static inline uint64_t hash_mum(uint64_t a, uint64_t b) {
  __uint128_t r = static_cast<__uint128_t>(a) * b;
  return static_cast<uint64_t>(r) ^ static_cast<uint64_t>(r >> 64);
}

static inline uint64_t hash_load4(const uint8_t* p) {
  uint32_t v;
  std::memcpy(&v, p, sizeof(v));
  return v;
}

static inline uint64_t hash_load8(const uint8_t* p) {
  uint64_t v;
  std::memcpy(&v, p, sizeof(v));
  return v;
}

// wyhash's construction (public domain, Wang Yi): products of the text's
// words, 16 bytes at a time.
uint64_t goc_hash_bytes(const uint8_t* p, goc_int len) {
  const uint64_t k0 = 0xa0761d6478bd642fULL, k1 = 0xe7037ed1a0b428dbULL;
  uint64_t seed = hash_seed() ^ k0;
  uint64_t a = 0, b = 0;
  if (len <= 16) {
    if (len >= 4) {
      goc_int mid = (len >> 3) << 2;
      a = hash_load4(p) << 32 | hash_load4(p + mid);
      b = hash_load4(p + len - 4) << 32 | hash_load4(p + len - 4 - mid);
    } else if (len > 0) {
      a = static_cast<uint64_t>(p[0]) << 16 | static_cast<uint64_t>(p[len >> 1]) << 8 | p[len - 1];
    }
  } else {
    goc_int i = len;
    const uint8_t* q = p;
    for (; i > 16; i -= 16, q += 16) {
      seed = hash_mum(hash_load8(q) ^ k1, hash_load8(q + 8) ^ seed);
    }
    a = hash_load8(p + len - 16);
    b = hash_load8(p + len - 8);
  }
  return hash_mum(k1 ^ static_cast<uint64_t>(len), hash_mum(a ^ k1, b ^ seed));
}

static uint64_t mix_u64(uint64_t x) {
  x ^= hash_seed();
  x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9ULL;
  x = (x ^ (x >> 27)) * 0x94d049bb133111ebULL;
  return x ^ (x >> 31);
}

uint64_t goc_hash_i8(const void* p) {
  uint8_t x = 0;
  std::memcpy(&x, p, sizeof(x));
  return mix_u64(x);
}

bool goc_eq_i8(const void* a, const void* b) {
  uint8_t x = 0, y = 0;
  std::memcpy(&x, a, sizeof(x));
  std::memcpy(&y, b, sizeof(y));
  return x == y;
}

uint64_t goc_hash_i16(const void* p) {
  uint16_t x = 0;
  std::memcpy(&x, p, sizeof(x));
  return mix_u64(x);
}

bool goc_eq_i16(const void* a, const void* b) {
  uint16_t x = 0, y = 0;
  std::memcpy(&x, a, sizeof(x));
  std::memcpy(&y, b, sizeof(y));
  return x == y;
}

uint64_t goc_hash_i32(const void* p) {
  uint32_t x = 0;
  std::memcpy(&x, p, sizeof(x));
  return mix_u64(x);
}

bool goc_eq_i32(const void* a, const void* b) {
  uint32_t x = 0, y = 0;
  std::memcpy(&x, a, sizeof(x));
  std::memcpy(&y, b, sizeof(y));
  return x == y;
}

uint64_t goc_hash_i64(const void* p) {
  uint64_t x = 0;
  std::memcpy(&x, p, sizeof(x));
  return mix_u64(x);
}

bool goc_eq_i64(const void* a, const void* b) {
  int64_t x = 0, y = 0;
  std::memcpy(&x, a, sizeof(x));
  std::memcpy(&y, b, sizeof(y));
  return x == y;
}

uint64_t goc_hash_str(const void* p) {
  const auto* s = static_cast<const GocString*>(p);
  return goc_hash_bytes(s->data, s->len);
}

bool goc_eq_str(const void* a, const void* b) {
  return goc_str_eq(static_cast<const GocString*>(a),
                   static_cast<const GocString*>(b));
}

void goc_copy_str(void* dst, const void* src) {
  const auto* s = static_cast<const GocString*>(src);
  goc_str_retain(s);
  *static_cast<GocString*>(dst) = *s;
}

void goc_drop_str(void* p) { goc_str_release(static_cast<const GocString*>(p)); }

// ---- Formatting & parsing primitives ----------------------------------------

#if defined(__wasi__)
// WASI has no dup2 to point fd 1 at a file, so a capture (`goc test`
// examples) collects what fmt (goc_write_stdout) and package os
// (goc_sys_write, std/os/sys.goc) write to standard output in a buffer
// instead (docs/spec 33 2.3).
namespace {
std::mutex* const g_wasi_capture_mu = new std::mutex();  // never destroyed
std::string* g_wasi_capture = nullptr;

bool wasi_capture_append(const uint8_t* data, int64_t len) {
  std::lock_guard<std::mutex> lk(*g_wasi_capture_mu);
  if (g_wasi_capture == nullptr) return false;
  if (len > 0 && data) g_wasi_capture->append(reinterpret_cast<const char*>(data), static_cast<size_t>(len));
  return true;
}
}  // namespace

void goc_write_stdout(const uint8_t* data, goc_int len) {
  if (wasi_capture_append(data, len)) return;
  if (len > 0 && data) {
    std::fwrite(data, 1, static_cast<size_t>(len), stdout);
  }
}

// write(2) for package os: fd 1 goes to an active capture.
goc_int goc_sys_write(int32_t fd, const uint8_t* data, goc_int len) {
  GOC_TRACE_SYSCALL("write");
  if (fd == 1) {
    std::fflush(stdout);
    if (wasi_capture_append(data, len)) return len;
  }
  return static_cast<int64_t>(::write(fd, data, static_cast<size_t>(len)));
}

void goc_stdout_capture_begin(void) {
  std::fflush(stdout);
  std::lock_guard<std::mutex> lk(*g_wasi_capture_mu);
  if (g_wasi_capture != nullptr) return;  // not nested, as below
  g_wasi_capture = new std::string();
}

void goc_stdout_capture_end(GocString* out) {
  std::fflush(stdout);
  std::string got;
  {
    std::lock_guard<std::mutex> lk(*g_wasi_capture_mu);
    if (g_wasi_capture != nullptr) {
      got.swap(*g_wasi_capture);
      delete g_wasi_capture;
      g_wasi_capture = nullptr;
    }
  }
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(got.data()), static_cast<int64_t>(got.size()), out);
}
#else
// write(2) for package os on WASI only (std/os/sys.goc); the same here.
goc_int goc_sys_write(int32_t fd, const uint8_t* data, goc_int len) {
  GOC_TRACE_SYSCALL("write");
  return static_cast<goc_int>(::write(fd, data, static_cast<size_t>(len)));
}

void goc_write_stdout(const uint8_t* data, goc_int len) {
  if (len > 0 && data) {
    std::fwrite(data, 1, static_cast<size_t>(len), stdout);
  }
}

// Captures standard output (fd 1) into a temporary file for `goc test`
// examples; goc_stdout_capture_end restores it and returns what was written.
namespace {
int g_capture_saved = -1;
int g_capture_fd = -1;

// Not nested: a begin while a capture is active is ignored (the outer one
// keeps collecting), and a capture whose dup of fd 1 failed never touches
// fd 1, so stdout cannot be lost. Guarded by a mutex.
std::mutex* const g_capture_mu = new std::mutex();  // never destroyed
}  // namespace

void goc_stdout_capture_begin(void) {
  std::lock_guard<std::mutex> lk(*g_capture_mu);
  if (g_capture_fd >= 0) return;
  std::fflush(stdout);
  std::string dir = getenv_locked("TMPDIR");
  if (dir.empty()) dir = "/tmp";
  std::string tmpl = dir + "/goc-example-XXXXXX";
  std::vector<char> path(tmpl.begin(), tmpl.end());
  path.push_back('\0');
  int fd = ::mkstemp(path.data());
  if (fd < 0) return;
  ::unlink(path.data());
  int saved = ::fcntl(1, F_DUPFD_CLOEXEC, 3);
  if (saved < 0) {
    ::close(fd);
    return;
  }
  int r;
  do {
    r = ::dup2(fd, 1);
  } while (r < 0 && errno == EINTR);
  if (r < 0) {
    ::close(saved);
    ::close(fd);
    return;
  }
  g_capture_saved = saved;
  g_capture_fd = fd;
}

void goc_stdout_capture_end(GocString* out) {
  std::lock_guard<std::mutex> lk(*g_capture_mu);
  std::fflush(stdout);
  std::string got;
  if (g_capture_fd >= 0) {
    ::lseek(g_capture_fd, 0, SEEK_SET);
    char buf[4096];
    for (;;) {
      ssize_t n = ::read(g_capture_fd, buf, sizeof(buf));
      if (n < 0 && errno == EINTR) continue;
      if (n <= 0) break;
      got.append(buf, static_cast<size_t>(n));
    }
    while (::dup2(g_capture_saved, 1) < 0 && errno == EINTR) {
    }
    ::close(g_capture_saved);
    ::close(g_capture_fd);
    g_capture_fd = g_capture_saved = -1;
  }
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(got.data()), static_cast<int64_t>(got.size()), out);
}
#endif  // __wasi__

void goc_write_stderr(const uint8_t* data, goc_int len) {
  if (len > 0 && data) {
    std::fwrite(data, 1, static_cast<size_t>(len), stderr);
  }
}

bool goc_regex_match(const GocString* pattern, const GocString* text) {
  if (!pattern || !text) return false;
  std::string p = (pattern->data && pattern->len > 0)
                      ? std::string(reinterpret_cast<const char*>(pattern->data),
                                    static_cast<size_t>(pattern->len))
                      : std::string();
  std::string t = (text->data && text->len > 0)
                      ? std::string(reinterpret_cast<const char*>(text->data),
                                    static_cast<size_t>(text->len))
                      : std::string();
  regex_t re;
  if (regcomp(&re, p.c_str(), REG_EXTENDED | REG_NOSUB) != 0) {
    return false;
  }
  int rc = regexec(&re, t.c_str(), 0, nullptr, 0);
  regfree(&re);
  return rc == 0;
}

void goc_fmt_int(int64_t v, int32_t base, bool upper, GocString* out) {
  if (base < 2 || base > 36) base = 10;
  char buf[72];
  int pos = 72;
  bool neg = v < 0;
  uint64_t u = neg ? (0ULL - static_cast<uint64_t>(v))
                   : static_cast<uint64_t>(v);
  const char* digits = upper ? "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
                             : "0123456789abcdefghijklmnopqrstuvwxyz";
  if (u == 0) {
    buf[--pos] = '0';
  } else {
    while (u > 0) {
      buf[--pos] = digits[u % static_cast<uint64_t>(base)];
      u /= static_cast<uint64_t>(base);
    }
  }
  if (neg) buf[--pos] = '-';
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(buf + pos), 72 - pos, out);
}

void goc_fmt_uint(uint64_t u, int32_t base, bool upper, GocString* out) {
  if (base < 2 || base > 36) base = 10;
  char buf[72];
  int pos = 72;
  const char* digits = upper ? "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ"
                             : "0123456789abcdefghijklmnopqrstuvwxyz";
  if (u == 0) {
    buf[--pos] = '0';
  } else {
    while (u > 0) {
      buf[--pos] = digits[u % static_cast<uint64_t>(base)];
      u /= static_cast<uint64_t>(base);
    }
  }
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(buf + pos), 72 - pos, out);
}

// The verb is checked as the full int32 (0x173 is not 's').
static char float_verb(int32_t verb) {
  return verb > 0 && verb < 128 ? static_cast<char>(verb) : 'g';
}

void goc_fmt_float(double v, int32_t verb, int32_t prec, GocString* out) {
  std::string s = goc_rt::format_float(v, float_verb(verb), prec, 64);
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(s.data()),
                    static_cast<int64_t>(s.size()), out);
}

void goc_fmt_float32(double v, int32_t verb, int32_t prec, GocString* out) {
  std::string s = goc_rt::format_float(v, float_verb(verb), prec, 32);
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(s.data()),
                    static_cast<int64_t>(s.size()), out);
}

bool goc_parse_float(const uint8_t* data, int64_t len, double* out) {
  if (!data || len <= 0 || !out) return false;
  // strtod skips leading space (any isspace: \v and \f too), which Go's
  // ParseFloat does not accept.
  if (std::isspace(data[0])) return false;
  std::string s(reinterpret_cast<const char*>(data), static_cast<size_t>(len));
  char* end = nullptr;
  errno = 0;
  double v = std::strtod(s.c_str(), &end);
  if (end != s.c_str() + s.size()) return false;
  if (errno == ERANGE && std::isinf(v)) return false;  // overflow; underflow is fine
  *out = v;
  return true;
}

bool goc_parse_int(const uint8_t* data, int64_t len, int32_t base,
                  int64_t* out) {
  if (!data || len <= 0 || !out) return false;
  if (std::isspace(data[0])) return false;
  std::string s(reinterpret_cast<const char*>(data), static_cast<size_t>(len));
  char* end = nullptr;
  errno = 0;
  long long v = std::strtoll(s.c_str(), &end, base);
  if (errno == ERANGE || end != s.c_str() + s.size()) return false;
  *out = static_cast<int64_t>(v);
  return true;
}

// ---- Math primitives --------------------------------------------------------

double goc_math_sqrt(double x) { return std::sqrt(x); }
double goc_math_abs(double x) { return std::fabs(x); }
double goc_math_floor(double x) { return std::floor(x); }
double goc_math_ceil(double x) { return std::ceil(x); }
double goc_math_sin(double x) { return std::sin(x); }
double goc_math_cos(double x) { return std::cos(x); }
double goc_math_exp(double x) { return std::exp(x); }
double goc_math_log(double x) { return std::log(x); }
double goc_math_pow(double x, double y) { return std::pow(x, y); }
double goc_math_trunc(double x) { return std::trunc(x); }
double goc_math_round(double x) { return std::round(x); }
double goc_math_fma(double a, double b, double c) { return std::fma(a, b, c); }
// The compiler has instructions for these; a seed calls them.
uint64_t goc_bits_clz64(uint64_t x) { return x ? static_cast<uint64_t>(__builtin_clzll(x)) : 64; }
uint32_t goc_bits_clz32(uint32_t x) { return x ? static_cast<uint32_t>(__builtin_clz(x)) : 32; }
uint64_t goc_bits_ones64(uint64_t x) { return static_cast<uint64_t>(__builtin_popcountll(x)); }
uint32_t goc_bits_ones32(uint32_t x) { return static_cast<uint32_t>(__builtin_popcount(x)); }
bool goc_math_isnan(double x) { return std::isnan(x); }
bool goc_math_isinf(double x, int64_t sign) {
  if (!std::isinf(x)) return false;
  if (sign > 0) return x > 0;
  if (sign < 0) return x < 0;
  return true;
}

// ---- OS primitives ----------------------------------------------------------

void goc_os_init_args(int argc, char** argv) {
  g_argc = argc;
  g_argv = argv;
  goc_rt::gocprof_start();
}

int64_t goc_os_argc(void) { return g_argc; }

// Fixed-arity entries for C's variadic open, openat and fcntl: goc does
// not call C variadic functions (30 3.1), whose optional argument some ABIs
// (Darwin arm64) pass on the stack rather than in a register.
int32_t goc_sys_open(const uint8_t* path, int32_t flags, int64_t mode) {
  GOC_TRACE_SYSCALL("open");
  return ::open(reinterpret_cast<const char*>(path), flags, static_cast<mode_t>(mode));
}
int32_t goc_sys_openat(int32_t dirfd, const uint8_t* path, int32_t flags, int64_t mode) {
  GOC_TRACE_SYSCALL("openat");
  return ::openat(dirfd, reinterpret_cast<const char*>(path), flags, static_cast<mode_t>(mode));
}
// read, pread, pwrite and fsync for package os (std/os/sys.goc): through
// the runtime so the execution trace sees them (Spec34.9.8).
goc_int goc_sys_read(int32_t fd, uint8_t* data, goc_int len) {
  GOC_TRACE_SYSCALL("read");
  return static_cast<goc_int>(::read(fd, data, static_cast<size_t>(len)));
}
goc_int goc_sys_pread(int32_t fd, uint8_t* data, goc_int len, int64_t off) {
  GOC_TRACE_SYSCALL("pread");
  return static_cast<goc_int>(::pread(fd, data, static_cast<size_t>(len), static_cast<off_t>(off)));
}
goc_int goc_sys_pwrite(int32_t fd, const uint8_t* data, goc_int len, int64_t off) {
  GOC_TRACE_SYSCALL("pwrite");
  return static_cast<goc_int>(::pwrite(fd, data, static_cast<size_t>(len), static_cast<off_t>(off)));
}
int32_t goc_sys_fsync(int32_t fd) {
  GOC_TRACE_SYSCALL("fsync");
  return ::fsync(fd);
}
int32_t goc_sys_fcntl(int32_t fd, int32_t cmd, int64_t arg) {
  return ::fcntl(fd, cmd, static_cast<int>(arg));
}

void goc_os_argv(int64_t index, GocString* out) {
  if (!out) return;
  if (index < 0 || index >= g_argc || !g_argv) {
    *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
    return;
  }
  const char* s = g_argv[index];
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(s),
                    static_cast<int64_t>(std::strlen(s)), out);
}

void goc_os_getenv(const GocString* key, GocString* out) {
  if (!out) return;
  std::string k = to_cstr(key);
  std::string v = getenv_locked(k.c_str());
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(v.data()),
                    static_cast<int64_t>(v.size()), out);
}

// goc_os_exit ends the process (32 AL7), also when main returns: every C
// stdio stream is flushed (waiting for its lock is fine here), then
// _exit(code): no atexit handlers, no C++ static or thread_local destructors.
void goc_os_exit(goc_int code) {
  // The program's own output first, then what GOCPROF and GOCDEBUG write.
  std::fflush(nullptr);
  goc_rt::gocprof_finish();
  std::fflush(nullptr);
  std::_Exit(static_cast<int>(code));
}

void goc_os_read_file(const GocString* path, GocString* out, GocError* out_err) {
  GOC_TRACE_SYSCALL("read (whole file)");
  if (out_err) *out_err = 0;
  if (out) *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
  std::string p = to_cstr(path);
  int fd = open_cloexec(p.c_str(), O_RDONLY);
  if (fd < 0) {
    if (out_err) *out_err = make_errno_error("open", errno);
    return;
  }
  std::vector<uint8_t> buf;
  uint8_t tmp[4096];
  for (;;) {
    ssize_t n = ::read(fd, tmp, sizeof(tmp));
    if (n < 0 && errno == EINTR) continue;
    if (n < 0) {
      int e = errno;
      ::close(fd);
      if (out_err) *out_err = make_errno_error("read", e);
      return;
    }
    if (n == 0) break;
    buf.insert(buf.end(), tmp, tmp + n);
  }
  ::close(fd);
  goc_str_from_bytes(buf.data(), static_cast<int64_t>(buf.size()), out);
}

// goc_os_map_file is os.MapFileString: the file's bytes as a string backed by
// a private read-only mapping (unmapped with the last reference); an empty
// file is "", and WASI (no mmap) reads the file instead.
void goc_os_map_file(const GocString* path, GocString* out, GocError* out_err) {
#if defined(__wasi__)
  goc_os_read_file(path, out, out_err);
#else
  GOC_TRACE_SYSCALL("mmap (whole file)");
  if (out_err) *out_err = 0;
  if (out) *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
  std::string p = to_cstr(path);
  int fd = open_cloexec(p.c_str(), O_RDONLY);
  if (fd < 0) {
    if (out_err) *out_err = make_errno_error("open", errno);
    return;
  }
  struct stat st;
  if (::fstat(fd, &st) != 0) {
    int e = errno;
    ::close(fd);
    if (out_err) *out_err = make_errno_error("fstat", e);
    return;
  }
  if (!S_ISREG(st.st_mode)) {
    // Not a regular file (a pipe, a device): read it.
    ::close(fd);
    goc_os_read_file(path, out, out_err);
    return;
  }
  if (st.st_size <= 0) {
    ::close(fd);
    return;
  }
  // Strings end in a NUL byte that is not theirs (goc_cstr_from_str reads
  // data[len]): reserve the file's pages plus at least one zero byte
  // after them, then map the file over the start of the reservation.
  size_t size = static_cast<size_t>(st.st_size);
  size_t page = static_cast<size_t>(::sysconf(_SC_PAGESIZE));
  size_t total = (size + 1 + page - 1) / page * page;
  void* addr = ::mmap(nullptr, total, PROT_READ, MAP_PRIVATE | MAP_ANON, -1, 0);
  if (addr == MAP_FAILED) {
    int e = errno;
    ::close(fd);
    if (out_err) *out_err = make_errno_error("mmap", e);
    return;
  }
  void* fm = ::mmap(addr, size, PROT_READ, MAP_PRIVATE | MAP_FIXED, fd, 0);
  int e = errno;
  ::close(fd);
  if (fm == MAP_FAILED) {
    ::munmap(addr, total);
    if (out_err) *out_err = make_errno_error("mmap", e);
    return;
  }
  auto* m = static_cast<GocStrMapped*>(goc_alloc(sizeof(GocStrMapped), alignof(GocStrMapped)));
  m->refs.store(1, std::memory_order_relaxed);
  m->len = kStrMapped;
  m->addr = addr;
  m->size = total;
  if (out) *out = GocString{m, static_cast<const uint8_t*>(addr), static_cast<goc_int>(size)};
#endif
}

GocError goc_os_write_file(const GocString* path, const uint8_t* data, goc_int len,
                         int64_t perm) {
  GOC_TRACE_SYSCALL("write (whole file)");
  std::string p = to_cstr(path);
  int fd = open_cloexec(p.c_str(), O_WRONLY | O_CREAT | O_TRUNC,
                        static_cast<mode_t>(perm));
  if (fd < 0) return make_errno_error("open", errno);
  int64_t written = 0;
  while (written < len) {
    ssize_t n = ::write(fd, data + written, static_cast<size_t>(len - written));
    if (n < 0 && errno == EINTR) continue;
    if (n < 0) {
      int e = errno;
      ::close(fd);
      return make_errno_error("write", e);
    }
    written += n;
  }
  ::close(fd);
  return 0;
}

int64_t goc_os_create(const GocString* path, GocError* out_err) {
  if (out_err) *out_err = 0;
  std::string p = to_cstr(path);
  int fd = open_cloexec(p.c_str(), O_RDWR | O_CREAT | O_TRUNC, 0666);
  if (fd < 0) {
    if (out_err) *out_err = make_errno_error("create", errno);
    return -1;
  }
  return fd;
}

#if defined(__wasi__)
// WASI has no /dev/urandom: the packages that seed from it through
// goc_os_open (math/rand, mime/multipart) get a descriptor of their own
// whose reads are getentropy's (WASI's random_get, docs/spec 33 2.3).
constexpr int64_t kWasiUrandomFd = 0x7fffff00;
#endif

int64_t goc_os_open(const GocString* path, GocError* out_err) {
  if (out_err) *out_err = 0;
  std::string p = to_cstr(path);
#if defined(__wasi__)
  if (p == "/dev/urandom") return kWasiUrandomFd;
#endif
  int fd = open_cloexec(p.c_str(), O_RDONLY);
  if (fd < 0) {
    if (out_err) *out_err = make_errno_error("open", errno);
    return -1;
  }
  return fd;
}

goc_int goc_os_file_read(int64_t fd, uint8_t* buf, goc_int len,
                        GocError* out_err) {
  GOC_TRACE_SYSCALL("read");
  if (out_err) *out_err = 0;
  // A negative length must not become a read of SIZE_MAX bytes; an
  // empty buffer reads nothing, as in Go.
  if (len <= 0 || !buf) return 0;
#if defined(__wasi__)
  if (fd == kWasiUrandomFd) {
    goc_int done = 0;
    while (done < len) {
      size_t k = std::min<size_t>(256, static_cast<size_t>(len - done));
      if (getentropy(buf + done, k) != 0) {
        if (out_err) *out_err = make_errno_error("read", errno);
        return done;
      }
      done += static_cast<goc_int>(k);
    }
    return len;
  }
#endif
  ssize_t n;
  do {
    n = ::read(static_cast<int>(fd), buf, static_cast<size_t>(len));
  } while (n < 0 && errno == EINTR);
  if (n < 0) {
    if (out_err) *out_err = make_errno_error("read", errno);
    return 0;
  }
  return n;
}

goc_int goc_os_file_write(int64_t fd, const uint8_t* buf, goc_int len,
                         GocError* out_err) {
  GOC_TRACE_SYSCALL("write");
  if (out_err) *out_err = 0;
  // fmt's output goes through stdio's buffer: flush it first, so writes to
  // os.Stdout()/os.Stderr() and fmt.Print* keep their order.
  if (fd == 1) std::fflush(stdout);
  if (fd == 2) std::fflush(stderr);
#if defined(__wasi__)
  if (fd == 1 && wasi_capture_append(buf, len)) return len;  // an active capture
#endif
  int64_t written = 0;
  while (written < len) {
    ssize_t n = ::write(static_cast<int>(fd), buf + written,
                        static_cast<size_t>(len - written));
    if (n < 0 && errno == EINTR) continue;
    if (n < 0) {
      if (out_err) *out_err = make_errno_error("write", errno);
      return written;
    }
    written += n;
  }
  return written;
}

void goc_os_file_close(int64_t fd) {
#if defined(__wasi__)
  if (fd == kWasiUrandomFd) return;
#endif
  if (fd > 2) ::close(static_cast<int>(fd));
}

int64_t goc_os_stdout_fd(void) { return 1; }
int64_t goc_os_stderr_fd(void) { return 2; }

bool goc_os_stat(const GocString* path, bool* out_is_dir, int64_t* out_size,
                GocError* out_err) {
  if (out_err) *out_err = 0;
  std::string p = to_cstr(path);
  struct stat st;
  if (::stat(p.c_str(), &st) != 0) {
    if (out_err) *out_err = make_path_error("stat", p, errno);
    return false;
  }
  if (out_is_dir) *out_is_dir = S_ISDIR(st.st_mode);
  if (out_size) *out_size = static_cast<int64_t>(st.st_size);
  return true;
}

GocError goc_os_mkdir_all(const GocString* path, int64_t perm) {
  std::string p = to_cstr(path);
  if (p.empty()) return 0;
  for (size_t i = 1; i <= p.size(); ++i) {
    if (i == p.size() || p[i] == '/') {
      std::string sub = p.substr(0, i);
      if (sub.empty()) continue;
      if (::mkdir(sub.c_str(), static_cast<mode_t>(perm)) != 0) {
        if (errno != EEXIST) return make_path_error("mkdir", sub, errno);
        // An existing component must be a directory (Go: ENOTDIR).
        struct stat st;
        if (::stat(sub.c_str(), &st) == 0 && !S_ISDIR(st.st_mode)) {
          return make_path_error("mkdir", sub, ENOTDIR);
        }
      }
    }
  }
  return 0;
}

GocError goc_os_remove(const GocString* path) {
  std::string p = to_cstr(path);
  if (::unlink(p.c_str()) == 0) return 0;
  int unlink_err = errno;
  if (::rmdir(p.c_str()) == 0) return 0;
  int rmdir_err = errno;
  // rmdir of a file gives ENOTDIR on every system; then unlink's error is
  // the real one (as Go's os.Remove decides).
  return make_path_error("remove", p, rmdir_err == ENOTDIR ? unlink_err : rmdir_err);
}

static GocError remove_all_impl(const std::string& p) {
  struct stat st;
  if (::lstat(p.c_str(), &st) != 0) {
    return errno == ENOENT ? 0 : make_errno_error("lstat", errno);
  }
  if (!S_ISDIR(st.st_mode)) {
    return ::unlink(p.c_str()) == 0 ? 0 : make_errno_error("unlink", errno);
  }
  DIR* d = ::opendir(p.c_str());
  if (!d) return make_errno_error("opendir", errno);
  while (struct dirent* ent = ::readdir(d)) {
    if (std::strcmp(ent->d_name, ".") == 0 ||
        std::strcmp(ent->d_name, "..") == 0) {
      continue;
    }
    GocError err = remove_all_impl(p + "/" + ent->d_name);
    if (err != 0) {
      ::closedir(d);
      return err;
    }
  }
  ::closedir(d);
  return ::rmdir(p.c_str()) == 0 ? 0 : make_errno_error("rmdir", errno);
}

GocError goc_os_remove_all(const GocString* path) {
  return remove_all_impl(to_cstr(path));
}

GocError goc_os_rename(const GocString* old_path, const GocString* new_path) {
  std::string a = to_cstr(old_path);
  std::string b = to_cstr(new_path);
  if (::rename(a.c_str(), b.c_str()) == 0) return 0;
  return make_errno_error("rename", errno);
}

GocError goc_os_setenv(const GocString* key, const GocString* value) {
  std::string k = to_cstr(key);
  if (k.empty() || k.find('=') != std::string::npos) {
    return make_errno_error("setenv", EINVAL);
  }
  std::string v = to_cstr(value);
  std::lock_guard<std::mutex> lk(goc_rt::environ_mutex());
  if (::setenv(k.c_str(), v.c_str(), 1) != 0) {
    return make_errno_error("setenv", errno);
  }
  return 0;
}

// os.MkdirTemp: a new directory in `dir` (the system temp dir when empty)
// named by `pattern`, whose last "*" (or end) is replaced by random text.
void goc_os_mkdir_temp(const GocString* dir, const GocString* pattern,
                      GocString* out, GocError* out_err) {
  if (out_err) *out_err = 0;
  if (!out) return;
  *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
  std::string d = to_cstr(dir);
  if (d.empty()) {
    d = getenv_locked("TMPDIR");
    if (d.empty()) d = "/tmp";
  }
  while (d.size() > 1 && d.back() == '/') d.pop_back();
  std::string pat = to_cstr(pattern);
  if (pat.find('/') != std::string::npos) {
    if (out_err) *out_err = make_path_error("mkdirtemp", pat, EINVAL);
    return;
  }
  std::string prefix = pat, suffix;
  size_t star = pat.rfind('*');
  if (star != std::string::npos) {
    prefix = pat.substr(0, star);
    suffix = pat.substr(star + 1);
  }
  // The random part goes between prefix and suffix and the directory is
  // created under its final name by mkdir, which fails on any existing
  // entry: no rename that could replace an empty directory someone else
  // made in between.
  static const char kChars[] = "0123456789abcdefghijklmnopqrstuvwxyz";
  std::random_device rd;
  std::string made;
  int last_err = EEXIST;
  for (int attempt = 0; attempt < 10000; ++attempt) {
    std::string rnd;
    for (int i = 0; i < 10; ++i) rnd.push_back(kChars[rd() % 36]);
    std::string cand = d + "/" + prefix + rnd + suffix;
    if (::mkdir(cand.c_str(), 0700) == 0) {
      made = cand;
      break;
    }
    last_err = errno;
    if (last_err != EEXIST) break;
  }
  if (made.empty()) {
    if (out_err) *out_err = make_path_error("mkdirtemp", d + "/" + pat, last_err);
    return;
  }
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(made.data()),
                    static_cast<int64_t>(made.size()), out);
}

// os.ReadDir: the entries of `path` sorted by name, one per line, each
// "d name" for a directory or "f name" otherwise.
void goc_os_read_dir(const GocString* path, GocString* out, GocError* out_err) {
  if (out_err) *out_err = 0;
  if (!out) return;
  *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
  std::string p = to_cstr(path);
  DIR* d = ::opendir(p.c_str());
  if (!d) {
    if (out_err) *out_err = make_path_error("open", p, errno);
    return;
  }
  std::vector<std::pair<std::string, bool>> ents;
  while (struct dirent* ent = ::readdir(d)) {
    if (std::strcmp(ent->d_name, ".") == 0 || std::strcmp(ent->d_name, "..") == 0) {
      continue;
    }
    bool is_dir = false;
    struct stat st;
    std::string full = p + "/" + ent->d_name;
    // lstat: a symbolic link to a directory is not a directory entry (Go's
    // DirEntry.IsDir reports the link itself).
    if (::lstat(full.c_str(), &st) == 0) is_dir = S_ISDIR(st.st_mode);
    ents.emplace_back(ent->d_name, is_dir);
  }
  ::closedir(d);
  std::sort(ents.begin(), ents.end());
  std::string all;
  for (const auto& e : ents) {
    all += e.second ? "d " : "f ";
    all += e.first;
    all.push_back('\n');
  }
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(all.data()),
                    static_cast<int64_t>(all.size()), out);
}

// filepath.EvalSymlinks: the path with every symbolic link resolved.
void goc_os_realpath(const GocString* path, GocString* out, GocError* out_err) {
  if (out_err) *out_err = 0;
  if (!out) return;
  *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
  std::string p = to_cstr(path);
  char buf[PATH_MAX];
  if (!::realpath(p.c_str(), buf)) {
    if (out_err) *out_err = make_path_error("lstat", p, errno);
    return;
  }
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(buf),
                    static_cast<int64_t>(std::strlen(buf)), out);
}

// exec.LookPath: `file` if it contains a slash, else the first executable
// of that name in $PATH.
void goc_exec_look_path(const GocString* file, GocString* out, GocError* out_err) {
  if (out_err) *out_err = 0;
  if (!out) return;
  *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
  std::string f = to_cstr(file);
  std::string found;
  if (f.find('/') != std::string::npos) {
    // A directory is not an executable, even with its x bit.
    struct stat st;
    if (::stat(f.c_str(), &st) == 0 && !S_ISDIR(st.st_mode) &&
        ::access(f.c_str(), X_OK) == 0) {
      found = f;
    }
  } else {
    std::string ps = getenv_locked("PATH");
    size_t start = 0;
    while (start <= ps.size() && found.empty()) {
      size_t end = ps.find(':', start);
      if (end == std::string::npos) end = ps.size();
      std::string dir = ps.substr(start, end - start);
      if (dir.empty()) dir = ".";
      std::string cand = dir + "/" + f;
      struct stat st;
      if (::stat(cand.c_str(), &st) == 0 && !S_ISDIR(st.st_mode) &&
          ::access(cand.c_str(), X_OK) == 0) {
        found = cand;
      }
      start = end + 1;
    }
  }
  if (found.empty()) {
    std::string m = "exec: \"" + f + "\": executable file not found in $PATH";
    GocString gs;
    goc_str_from_bytes(reinterpret_cast<const uint8_t*>(m.data()),
                      static_cast<int64_t>(m.size()), &gs);
    if (out_err) *out_err = goc_err_new_basic(&gs);
    goc_str_release(&gs);
    return;
  }
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(found.data()),
                    static_cast<int64_t>(found.size()), out);
}

void goc_os_getwd(GocString* out, GocError* out_err) {
  if (out_err) *out_err = 0;
  if (out) *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
  char buf[4096];
  if (!::getcwd(buf, sizeof(buf))) {
    if (out_err) *out_err = make_errno_error("getwd", errno);
    return;
  }
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(buf),
                    static_cast<int64_t>(std::strlen(buf)), out);
}

void goc_os_executable(GocString* out, GocError* out_err) {
  if (out_err) *out_err = 0;
  if (out) *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
#if defined(__APPLE__)
  uint32_t sz = 0;
  _NSGetExecutablePath(nullptr, &sz);
  std::string buf(sz, '\0');
  if (_NSGetExecutablePath(buf.data(), &sz) != 0) {
    if (out_err) *out_err = make_errno_error("executable", EINVAL);
    return;
  }
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(buf.c_str()),
                    static_cast<int64_t>(std::strlen(buf.c_str())), out);
#else
  // readlink truncates silently: grow until the name fits.
  std::vector<char> buf(4096);
  for (;;) {
    ssize_t n = ::readlink("/proc/self/exe", buf.data(), buf.size());
    if (n < 0) {
      if (out_err) *out_err = make_errno_error("executable", errno);
      return;
    }
    if (static_cast<size_t>(n) < buf.size()) {
      if (out) goc_str_from_bytes(reinterpret_cast<const uint8_t*>(buf.data()), n, out);
      return;
    }
    buf.resize(buf.size() * 2);
  }
#endif
}

// The counts are per thread (goc_alloc, goc_free): these sum them. A count
// still being written by another thread may be read just before or after
// its latest allocation.
void goc_alloc_stats_reset(void) {
  auto& r = goc_rt::alloc_registry();
  std::lock_guard<std::mutex> lk(r.mu);
  goc_rt::AllocSums s = goc_rt::alloc_sums_locked(r);
  r.base_allocs = s.allocs;
  r.base_frees = s.frees;
  r.base_bytes = s.bytes;
}

int64_t goc_alloc_stats_count(void) {
  auto& r = goc_rt::alloc_registry();
  std::lock_guard<std::mutex> lk(r.mu);
  return goc_rt::alloc_sums_locked(r).allocs - r.base_allocs;
}

int64_t goc_alloc_stats_bytes(void) {
  auto& r = goc_rt::alloc_registry();
  std::lock_guard<std::mutex> lk(r.mu);
  return goc_rt::alloc_sums_locked(r).bytes - r.base_bytes;
}

// runtime.ReleaseMemory: small::release (rt_alloc.inc) for this thread.
int64_t goc_release_memory(void) {
  return static_cast<int64_t>(goc_rt::small::release(goc_rt::tls_alloc.heap));
}

// Allocations not yet freed: a leak raises it, a double free lowers it.
int64_t goc_alloc_stats_live(void) {
  auto& r = goc_rt::alloc_registry();
  std::lock_guard<std::mutex> lk(r.mu);
  goc_rt::AllocSums s = goc_rt::alloc_sums_locked(r);
  return (s.allocs - r.base_allocs) - (s.frees - r.base_frees);
}

// ---- Atomic i64 primitives --------------------------------------------------

int64_t goc_atomic_i64_load(const int64_t* p) {
  return __atomic_load_n(p, __ATOMIC_SEQ_CST);
}

void goc_atomic_i64_store(int64_t* p, int64_t v) {
  __atomic_store_n(p, v, __ATOMIC_SEQ_CST);
}

int64_t goc_atomic_i64_add(int64_t* p, int64_t delta) {
  return __atomic_add_fetch(p, delta, __ATOMIC_SEQ_CST);
}

int64_t goc_atomic_i64_swap(int64_t* p, int64_t v) {
  return __atomic_exchange_n(p, v, __ATOMIC_SEQ_CST);
}

bool goc_atomic_i64_cas(int64_t* p, int64_t expected, int64_t desired) {
  return __atomic_compare_exchange_n(p, &expected, desired, false,
                                     __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST);
}

// ---- Atomic u32 primitives ----------------------------------
//
// The 32-bit counterparts of goc_atomic_i64_*, for code that wants them from
// the runtime rather than from the compiler's atomic library.

uint32_t goc_atomic_u32_load(const uint32_t* p) {
  return __atomic_load_n(p, __ATOMIC_SEQ_CST);
}

void goc_atomic_u32_store(uint32_t* p, uint32_t v) {
  __atomic_store_n(p, v, __ATOMIC_SEQ_CST);
}

uint32_t goc_atomic_u32_add(uint32_t* p, uint32_t delta) {
  return __atomic_add_fetch(p, delta, __ATOMIC_SEQ_CST);
}

uint32_t goc_atomic_u32_swap(uint32_t* p, uint32_t v) {
  return __atomic_exchange_n(p, v, __ATOMIC_SEQ_CST);
}

bool goc_atomic_u32_cas(uint32_t* p, uint32_t expected, uint32_t desired) {
  return __atomic_compare_exchange_n(p, &expected, desired, false,
                                     __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST);
}

#if defined(__linux__)
// std/sync/atomic calls the compiler's atomic library (__atomic_*_4) for
// 32-bit atomics on 64-bit hosts. On Linux those live in libatomic, which
// goc's link line does not name, so the runtime provides them (weak: a real
// libatomic, if linked, is just as good). 4-byte atomics are lock-free on
// every 64-bit target, so these compile to instructions, not to calls back
// into themselves. The asm labels keep the C++ names apart from the
// builtins'.
uint32_t goc_la_load_4(const volatile void* p, int order) __asm__("__atomic_load_4");
void goc_la_store_4(volatile void* p, uint32_t v, int order) __asm__("__atomic_store_4");
uint32_t goc_la_fetch_add_4(volatile void* p, uint32_t v, int order) __asm__("__atomic_fetch_add_4");
uint32_t goc_la_exchange_4(volatile void* p, uint32_t v, int order) __asm__("__atomic_exchange_4");
bool goc_la_compare_exchange_4(volatile void* p, void* expected, uint32_t desired, int success,
                              int failure) __asm__("__atomic_compare_exchange_4");

__attribute__((weak)) uint32_t goc_la_load_4(const volatile void* p, int) {
  return __atomic_load_n(static_cast<const volatile uint32_t*>(p), __ATOMIC_SEQ_CST);
}
__attribute__((weak)) void goc_la_store_4(volatile void* p, uint32_t v, int) {
  __atomic_store_n(static_cast<volatile uint32_t*>(p), v, __ATOMIC_SEQ_CST);
}
__attribute__((weak)) uint32_t goc_la_fetch_add_4(volatile void* p, uint32_t v, int) {
  return __atomic_fetch_add(static_cast<volatile uint32_t*>(p), v, __ATOMIC_SEQ_CST);
}
__attribute__((weak)) uint32_t goc_la_exchange_4(volatile void* p, uint32_t v, int) {
  return __atomic_exchange_n(static_cast<volatile uint32_t*>(p), v, __ATOMIC_SEQ_CST);
}
__attribute__((weak)) bool goc_la_compare_exchange_4(volatile void* p, void* expected,
                                                    uint32_t desired, int, int) {
  return __atomic_compare_exchange_n(static_cast<volatile uint32_t*>(p),
                                     static_cast<uint32_t*>(expected), desired, false,
                                     __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST);
}
#endif

// ---- Generic List[T] deque --------------------------------------------

struct GocList {
  uint8_t* data = nullptr;
  int64_t head = 0;
  int64_t len = 0;
  int64_t cap = 0;
};

static void list_grow(GocList* l, int64_t elem_size) {
  int64_t ncap = l->cap == 0 ? 8 : size_mul(l->cap, 2);
  auto* nd = static_cast<uint8_t*>(goc_zalloc(size_mul(ncap, elem_size), 16));
  for (int64_t i = 0; i < l->len; ++i) {
    int64_t src_idx = (l->head + i) % l->cap;
    std::memcpy(nd + i * elem_size, l->data + src_idx * elem_size,
                static_cast<size_t>(elem_size));
  }
  if (l->data) goc_free(l->data);
  l->data = nd;
  l->head = 0;
  l->cap = ncap;
}

void goc_list_push_back(GocList** lp, const void* elem, goc_int elem_size) {
  if (!*lp) *lp = new GocList();
  GocList* l = *lp;
  if (l->len == l->cap) list_grow(l, elem_size);
  int64_t idx = (l->head + l->len) % l->cap;
  std::memcpy(l->data + idx * elem_size, elem, static_cast<size_t>(elem_size));
  l->len++;
}

void goc_list_push_front(GocList** lp, const void* elem, goc_int elem_size) {
  if (!*lp) *lp = new GocList();
  GocList* l = *lp;
  if (l->len == l->cap) list_grow(l, elem_size);
  l->head = (l->head - 1 + l->cap) % l->cap;
  std::memcpy(l->data + l->head * elem_size, elem,
              static_cast<size_t>(elem_size));
  l->len++;
}

bool goc_list_pop_front(GocList* l, void* out_elem, goc_int elem_size) {
  if (!l || l->len == 0) return false;
  std::memcpy(out_elem, l->data + l->head * elem_size,
              static_cast<size_t>(elem_size));
  l->head = (l->head + 1) % l->cap;
  l->len--;
  return true;
}

bool goc_list_pop_back(GocList* l, void* out_elem, goc_int elem_size) {
  if (!l || l->len == 0) return false;
  int64_t idx = (l->head + l->len - 1) % l->cap;
  std::memcpy(out_elem, l->data + idx * elem_size,
              static_cast<size_t>(elem_size));
  l->len--;
  return true;
}

void* goc_list_at(GocList* l, goc_int idx, goc_int elem_size) {
  if (!l || idx < 0 || idx >= l->len) {
    const char* msg = "runtime error: list index out of range";
    goc_panic(reinterpret_cast<const uint8_t*>(msg),
             static_cast<int64_t>(std::strlen(msg)));
  }
  int64_t pos = (l->head + idx) % l->cap;
  return l->data + pos * elem_size;
}

goc_int goc_list_len(GocList* l) { return l ? l->len : 0; }

void goc_list_drop(GocList* l, goc_int elem_size, void (*drop_elem)(void*)) {
  if (!l) return;
  if (drop_elem && l->data) {
    for (int64_t i = 0; i < l->len; ++i) {
      int64_t pos = (l->head + i) % l->cap;
      drop_elem(l->data + pos * elem_size);
    }
  }
  if (l->data) goc_free(l->data);
  delete l;
}

// ---- Generic Generation-Checked Arena[T] ------------------------------

struct GocHandle {
  int64_t index;
  int64_t gen;
};

struct GocArena {
  uint8_t* data = nullptr;
  std::vector<int64_t> gens;
  std::vector<uint8_t> alive;
  std::vector<int64_t> free_list;
  int64_t cap = 0;
  int64_t len = 0;
};

void goc_arena_insert(GocArena** ap, const void* elem, int64_t elem_size,
                     GocHandle* out_handle) {
  if (!*ap) *ap = new GocArena();
  GocArena* a = *ap;
  int64_t idx = -1;
  if (!a->free_list.empty()) {
    idx = a->free_list.back();
    a->free_list.pop_back();
  } else {
    idx = static_cast<int64_t>(a->gens.size());
    if (idx >= a->cap) {
      int64_t ncap = a->cap == 0 ? 8 : size_mul(a->cap, 2);
      auto* nd = static_cast<uint8_t*>(goc_zalloc(size_mul(ncap, elem_size), 16));
      if (a->data) {
        std::memcpy(nd, a->data, static_cast<size_t>(a->cap * elem_size));
        goc_free(a->data);
      }
      a->data = nd;
      a->cap = ncap;
    }
    a->gens.push_back(1);
    a->alive.push_back(0);
  }
  std::memcpy(a->data + idx * elem_size, elem, static_cast<size_t>(elem_size));
  a->alive[static_cast<size_t>(idx)] = 1;
  a->len++;
  if (out_handle) {
    out_handle->index = idx;
    out_handle->gen = a->gens[static_cast<size_t>(idx)];
  }
}

void* goc_arena_get(GocArena* a, int64_t index, int64_t gen, int64_t elem_size) {
  if (!a || index < 0 || index >= static_cast<int64_t>(a->gens.size())) {
    return nullptr;
  }
  if (!a->alive[static_cast<size_t>(index)] ||
      a->gens[static_cast<size_t>(index)] != gen) {
    return nullptr;
  }
  return a->data + index * elem_size;
}

void* goc_arena_at(GocArena* a, int64_t index, int64_t gen, int64_t elem_size) {
  void* p = goc_arena_get(a, index, gen, elem_size);
  if (!p) {
    const char* msg = "arena: stale or invalid handle";
    goc_panic(reinterpret_cast<const uint8_t*>(msg),
             static_cast<int64_t>(std::strlen(msg)));
  }
  return p;
}

bool goc_arena_contains(GocArena* a, int64_t index, int64_t gen) {
  if (!a || index < 0 || index >= static_cast<int64_t>(a->gens.size())) {
    return false;
  }
  return a->alive[static_cast<size_t>(index)] != 0 &&
         a->gens[static_cast<size_t>(index)] == gen;
}

bool goc_arena_remove(GocArena* a, int64_t index, int64_t gen, int64_t elem_size,
                     void (*drop_elem)(void*)) {
  if (!goc_arena_contains(a, index, gen)) return false;
  if (drop_elem) drop_elem(a->data + index * elem_size);
  std::memset(a->data + index * elem_size, 0, static_cast<size_t>(elem_size));
  a->alive[static_cast<size_t>(index)] = 0;
  a->gens[static_cast<size_t>(index)]++;
  a->free_list.push_back(index);
  a->len--;
  return true;
}

int64_t goc_arena_len(GocArena* a) { return a ? a->len : 0; }

void goc_arena_drop(GocArena* a, int64_t elem_size, void (*drop_elem)(void*)) {
  if (!a) return;
  if (drop_elem && a->data) {
    for (size_t i = 0; i < a->alive.size(); ++i) {
      if (a->alive[i]) drop_elem(a->data + static_cast<int64_t>(i) * elem_size);
    }
  }
  if (a->data) goc_free(a->data);
  delete a;
}

// ---- Generic Rc[T] / Weak[T] ------------------------------------------

struct GocRcBlock {
  int64_t strong;
  int64_t weak;  // strong refs collectively hold +1 weak ref
  void (*drop_val)(void*);
  alignas(16) uint8_t payload[];
};

extern "C++" {
namespace goc_rt {
// GOCDEBUG=rccycles: whether shared.Weak references to the block exist (a
// word holding its address may then be weak).
bool rc_has_weak(const void* block) { return static_cast<const GocRcBlock*>(block)->weak > 1; }
}  // namespace goc_rt
}

GocRcBlock* goc_rc_new(const void* val, goc_int val_size,
                     void (*drop_val)(void*)) {
  int64_t total = size_add(static_cast<int64_t>(sizeof(GocRcBlock)), val_size > 0 ? val_size : 1);
  auto* b = static_cast<GocRcBlock*>(goc_zalloc(total, 16));
  b->strong = 1;
  b->weak = 1;
  b->drop_val = drop_val;
  if (val && val_size > 0) {
    std::memcpy(b->payload, val, static_cast<size_t>(val_size));
  }
  // GOCDEBUG=rccycles (Spec34.9.9): remember it and where it was made.
  if (goc_rt::g_rc_track.load(std::memory_order_relaxed)) {
    goc_rt::rc_track_new(b, b->payload, val_size, __builtin_frame_address(0));
  }
  return b;
}

void goc_rc_retain(GocRcBlock* b) {
  if (b) b->strong++;
}

void goc_rc_release(GocRcBlock* b) {
  if (!b) return;
  b->strong--;
  if (b->strong == 0) {
    if (goc_rt::g_rc_track.load(std::memory_order_relaxed)) goc_rt::rc_track_free(b);
    if (b->drop_val) b->drop_val(b->payload);
    b->weak--;
    if (b->weak == 0) goc_free(b);
  }
}

// ---- Deep drops (Spec16.2.3) -----------------------------------------------
// The drop helper of a type whose value can hold another of itself (and of a
// Box of an interface) calls goc_drop_enter first. Its depth on this thread is
// counted; once the stack is nearly used up, the value's bytes move to a queue
// (the value is moved out: whatever held it frees its own memory as usual)
// and the outermost drop of the thread drops the queue's values after its
// own, last in first out. A list or tree of any depth is dropped in bounded
// stack; shallower values are dropped exactly as before.
namespace {
struct DeferredDrop {
  DeferredDrop* next;
  void (*fn)(void*);
  // the value's bytes follow, 16-aligned
};
constexpr int kDropCheckDepth = 64;            // below this, no stack check
constexpr int kDropMaxDepthUnbounded = 1000;   // stack bounds unknown
// Whatever the stack: ThreadSanitizer's shadow call stack holds 64K frames,
// and a level of a deep drop is a few of them.
constexpr int kDropMaxDepth = 4096;
constexpr uintptr_t kDropStackReserve = 256 << 10;
thread_local int g_drop_depth = 0;
thread_local DeferredDrop* g_drop_queue = nullptr;

bool drop_stack_low() {
#if defined(__wasm__)
  return g_drop_depth >= kDropMaxDepthUnbounded;
#else
  const char* lo = nullptr;
  const char* hi = nullptr;
  if (!goc_rt::thread_stack_bounds(&lo, &hi)) return g_drop_depth >= kDropMaxDepthUnbounded;
  const char* sp = static_cast<const char*>(__builtin_frame_address(0));
  if (sp < lo || sp > hi) return g_drop_depth >= kDropMaxDepthUnbounded;
  return static_cast<uintptr_t>(sp - lo) < kDropStackReserve;
#endif
}
}  // namespace

extern "C" bool goc_drop_enter(void* p, int64_t size, void (*fn)(void*)) {
  if (g_drop_depth < kDropCheckDepth || (g_drop_depth < kDropMaxDepth && !drop_stack_low())) {
    g_drop_depth++;
    return false;
  }
  auto* d = static_cast<DeferredDrop*>(goc_alloc(static_cast<goc_int>(sizeof(DeferredDrop) + 16 + size), 16));
  d->fn = fn;
  std::memcpy(reinterpret_cast<char*>(d) + ((sizeof(DeferredDrop) + 15) & ~size_t{15}), p, static_cast<size_t>(size));
  d->next = g_drop_queue;
  g_drop_queue = d;
  return true;
}

extern "C" void goc_drop_leave() {
  if (--g_drop_depth != 0) return;
  while (DeferredDrop* d = g_drop_queue) {
    g_drop_queue = d->next;
    g_drop_depth = 1;
    d->fn(reinterpret_cast<char*>(d) + ((sizeof(DeferredDrop) + 15) & ~size_t{15}));
    g_drop_depth = 0;
    goc_free(d);
  }
}

int goc_drop_depth(void) { return g_drop_depth; }

void goc_drop_depth_restore(int d) {
  g_drop_depth = d + 1;
  goc_drop_leave();
}

void* goc_rc_data(GocRcBlock* b) { return b ? b->payload : nullptr; }

goc_int goc_rc_strong_count(GocRcBlock* b) { return b ? b->strong : 0; }

GocRcBlock* goc_rc_downgrade(GocRcBlock* b) {
  if (b) b->weak++;
  return b;
}

void goc_weak_retain(GocRcBlock* b) {
  if (b) b->weak++;
}

void goc_weak_release(GocRcBlock* b) {
  if (!b) return;
  b->weak--;
  if (b->weak == 0) goc_free(b);
}

GocRcBlock* goc_weak_upgrade(GocRcBlock* b) {
  if (!b || b->strong == 0) return nullptr;
  b->strong++;
  return b;
}

}  // extern "C"
