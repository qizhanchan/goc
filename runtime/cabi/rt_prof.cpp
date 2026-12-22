#include "rt_internal.h"

namespace goc_rt {
#if defined(__wasi__)
// No threads (docs/spec 33 2.3), and no __cxa_thread_atexit.
void alloc_watch_thread_exit() {}
#else
namespace {
// Runs alloc_thread_exit when a thread listed for allocation counts exits
// (rt_internal.h, alloc_watch_thread_exit).
struct AllocThreadExit {
  bool watching = false;
  ~AllocThreadExit() {
    if (watching) alloc_thread_exit();
  }
};
thread_local AllocThreadExit tls_alloc_exit;
}  // namespace

void alloc_watch_thread_exit() { tls_alloc_exit.watching = true; }
#endif
}  // namespace goc_rt

#if defined(__wasi__)
// WebAssembly (docs/spec 33 2.5): no signals, no timers that interrupt the
// program and no frame pointers to walk, so no CPU or heap profile; the
// engine's own profiler (wasmtime --profile, a browser's) samples a module.
#include <algorithm>
#include <atomic>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <ctime>
#include <map>
#include <mutex>
#include <string>
#include <unordered_map>
#include <vector>

namespace goc_rt {
// No samples: the countdown only refreshes the byte count.
void* alloc_slow(size_t size, size_t align, void*) {
  AllocTls& t = tls_alloc;
  alloc_set_countdown(t, int64_t{1} << 30);
  void* p = nullptr;
  if (align > sizeof(void*)) {
    if (posix_memalign(&p, align, size) != 0) p = nullptr;
  } else {
    p = std::malloc(size);
  }
  return p;
}
bool prof_free_sampled(void*) { return false; }
void prof_thread_started() {}
}  // namespace goc_rt

namespace {
GocError prof_unsupported(const char* what) {
  std::string m = std::string(what) + ": not supported on WebAssembly (docs/spec 33 2.5)";
  GocString gs;
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(m.data()), static_cast<int64_t>(m.size()), &gs);
  GocError e = goc_err_new_basic(&gs);
  goc_str_release(&gs);
  return e;
}
}  // namespace

extern "C" {
void* goc_prof_start_cpu(GocError* out_err) {
  if (out_err) *out_err = prof_unsupported("cpu profile");
  return nullptr;
}

GocError goc_prof_stop_cpu(void*, GocString* out_bytes) {
  if (out_bytes) *out_bytes = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
  return prof_unsupported("cpu profile");
}

void goc_prof_set_heap_rate(goc_int bytes) {
  goc_rt::g_heap_rate.store(bytes, std::memory_order_relaxed);
  goc_rt::alloc_restart_countdown();
}

void goc_prof_write_heap(GocString* out) {
  if (out) *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
}
}  // extern "C"

namespace goc_rt {
void prof_labels_append(const void*, std::vector<std::pair<std::string, std::string>>*) {}
std::atomic<bool> g_rc_track{false};
void rc_track_new(const void*, const void*, int64_t, void*) {}
void rc_track_free(const void*) {}
bool prof_mutex_on() { return false; }
void prof_mutex_record(int64_t) {}
bool prof_block_on() { return false; }
void prof_block_record(int64_t) {}
}  // namespace goc_rt

extern "C" {
const void* goc_prof_labels(const void*, const GocString*, goc_int) { return nullptr; }
const void* goc_prof_labels_swap(const void*) { return nullptr; }
const void* goc_prof_labels_now() { return nullptr; }
void goc_prof_set_mutex(bool) {}
void goc_prof_set_block(bool) {}
void goc_prof_write_mutex(GocString* out) { *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0}; }
void goc_prof_write_block(GocString* out) { *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0}; }
void goc_prof_write_threads(GocString* out) { *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0}; }
bool goc_prof_start_wall() { return false; }
void goc_prof_stop_wall(GocString* out) { *out = GocString{nullptr, reinterpret_cast<const uint8_t*>(""), 0}; }
}  // extern "C"

// The tasks and await profiles and the execution trace need no signals:
// the same code as on the other targets (one thread here).
namespace {
int64_t realtime_ns() {
  struct timespec ts;
  ::clock_gettime(CLOCK_REALTIME, &ts);
  return static_cast<int64_t>(ts.tv_sec) * 1000000000 + ts.tv_nsec;
}
#include "rt_pprof.inc"
// No symbols to read: a code address is only its number (the tasks and
// await profiles' locations are await records, not addresses).
PcInfo pc_info(uintptr_t pc) {
  PcInfo r;
  char b[32];
  std::snprintf(b, sizeof(b), "0x%llx", static_cast<unsigned long long>(pc));
  r.name = r.system_name = b;
  return r;
}
}  // namespace
#include "rt_tasks_prof.inc"

namespace goc_rt {
void gocprof_start() {
  if (const char* v = std::getenv("GOCPROF"); v && *v)
    std::fprintf(stderr, "GOCPROF: not supported on WebAssembly\n");
}
void gocprof_finish() {}
}  // namespace goc_rt

#else  // !__wasi__


#include <algorithm>
#include <atomic>
#include <cmath>
#include <cerrno>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <ctime>
#include <fcntl.h>
#include <map>
#include <pthread.h>
#include <sched.h>
#include <mutex>
#include <signal.h>
#include <set>
#include <string>
#include <sys/mman.h>
#include <sys/time.h>
#include <unistd.h>
#include <unordered_map>
#include <unordered_set>
#include <vector>

#if defined(__APPLE__)
#include <mach-o/dyld.h>
#include <mach-o/loader.h>
#include <mach-o/nlist.h>
#include <sys/ucontext.h>
#elif defined(__linux__)
#include <dlfcn.h>
#include <elf.h>
#include <link.h>
#include <ucontext.h>
#endif

namespace {

constexpr int kMaxDepth = 64;
constexpr int kHz = 100;

struct CpuSample {
  int32_t depth;
  const void* labels;  // the thread's label set (Spec34.9.6), or null
  // arm64's link register at the interrupt: the caller of a leaf function,
  // which saved no frame of its own, is only here (see stop).
  uintptr_t lr;
  uintptr_t pcs[kMaxDepth];
};

struct CpuState {
  std::atomic<bool> active{false};
  CpuSample* buf = nullptr;
  size_t cap = 0;
  std::atomic<size_t> count{0};
  // Handlers between their `active` check and their last write to `buf`;
  // stop waits for it to drain before reading or unmapping `buf`.
  std::atomic<int> inflight{0};
  int64_t start_ns = 0;
  struct sigaction old_action{};
};

static CpuState g_cpu;

static int64_t realtime_ns() {
  struct timespec ts{};
  clock_gettime(CLOCK_REALTIME, &ts);
  return static_cast<int64_t>(ts.tv_sec) * 1000000000LL + ts.tv_nsec;
}

// The profiler's locks and tables are allocated once and never destroyed:
// detached threads may still run (and exit, which unregisters their timer)
// after main returns and static destructors ran.
static std::mutex& cpu_mu() {
  static auto* m = new std::mutex();
  return *m;
}

// Walks saved frame pointers, reading only inside [lo, hi). Never invents
// an unbounded span when thread stack bounds are unknown.
static void walk_fp(uintptr_t fp, uintptr_t sp, const char* stack_lo,
                    const char* stack_hi, uintptr_t* out, int32_t& depth,
                    int max_depth) {
  uintptr_t lo = reinterpret_cast<uintptr_t>(stack_lo);
  uintptr_t hi = reinterpret_cast<uintptr_t>(stack_hi);
  if (lo == 0 || hi == 0 || lo >= hi) return;
  if (sp != 0) {
    if (sp < lo || sp >= hi) return;
    if (sp > lo) lo = sp;
  }
  while (fp != 0 && depth < max_depth) {
    if ((fp & 7) != 0) break;
    if (fp < lo || fp + 16 > hi) break;
    auto* frame = reinterpret_cast<uintptr_t*>(fp);
    uintptr_t next_fp = frame[0];
    uintptr_t ret_pc = frame[1];
    if (ret_pc == 0) break;
    out[depth++] = ret_pc;
    if (next_fp <= fp) break;
    fp = next_fp;
  }
}

static void on_sigprof(int /*sig*/, siginfo_t* /*info*/, void* uctx) {
  // Dekker with goc_prof_stop_cpu (store `active`, then read `inflight`;
  // here the reverse): both sides seq_cst, or each may miss the other's
  // store and a handler write the sample buffer after stop unmapped it.
  g_cpu.inflight.fetch_add(1, std::memory_order_seq_cst);
  if (!g_cpu.active.load(std::memory_order_seq_cst)) {
    g_cpu.inflight.fetch_sub(1, std::memory_order_release);
    return;
  }
  size_t idx = g_cpu.count.fetch_add(1, std::memory_order_relaxed);
  if (idx >= g_cpu.cap) {
    g_cpu.inflight.fetch_sub(1, std::memory_order_release);
    return;
  }

  uintptr_t pc = 0, fp = 0, sp = 0, lr = 0;
  auto* uc = static_cast<ucontext_t*>(uctx);
#if defined(__APPLE__) && defined(__aarch64__)
  pc = static_cast<uintptr_t>(uc->uc_mcontext->__ss.__pc);
  lr = static_cast<uintptr_t>(__darwin_arm_thread_state64_get_lr(uc->uc_mcontext->__ss));
  fp = static_cast<uintptr_t>(uc->uc_mcontext->__ss.__fp);
  sp = static_cast<uintptr_t>(uc->uc_mcontext->__ss.__sp);
#elif defined(__APPLE__) && defined(__x86_64__)
  pc = static_cast<uintptr_t>(uc->uc_mcontext->__ss.__rip);
  fp = static_cast<uintptr_t>(uc->uc_mcontext->__ss.__rbp);
  sp = static_cast<uintptr_t>(uc->uc_mcontext->__ss.__rsp);
#elif defined(__linux__) && defined(__x86_64__)
  pc = static_cast<uintptr_t>(uc->uc_mcontext.gregs[REG_RIP]);
  fp = static_cast<uintptr_t>(uc->uc_mcontext.gregs[REG_RBP]);
  sp = static_cast<uintptr_t>(uc->uc_mcontext.gregs[REG_RSP]);
#elif defined(__linux__) && defined(__aarch64__)
  pc = static_cast<uintptr_t>(uc->uc_mcontext.pc);
  fp = static_cast<uintptr_t>(uc->uc_mcontext.regs[29]);
  sp = static_cast<uintptr_t>(uc->uc_mcontext.sp);
  lr = static_cast<uintptr_t>(uc->uc_mcontext.regs[30]);
#else
  (void)uc;
#endif

  CpuSample& s = g_cpu.buf[idx];
  s.lr = lr;
  s.labels = goc_rt::thread_known() ? goc_rt::prof_labels_now() : nullptr;
  const char* lo = nullptr;
  const char* hi = nullptr;
  bool can_walk = false;
  if (goc_rt::thread_known()) {
    can_walk = goc_rt::thread_stack_bounds(&lo, &hi);
  }
  // Otherwise a thread the runtime did not start (macOS delivers
  // setitimer's SIGPROF to any thread): its thread_locals may not exist
  // yet, and creating them here would allocate inside a signal handler.
  // Only the interrupted pc is recorded.
  s.depth = 0;
  if (pc != 0) s.pcs[s.depth++] = pc;
  if (can_walk) {
    walk_fp(fp, sp, lo, hi, s.pcs, s.depth, kMaxDepth);
  }
  g_cpu.inflight.fetch_sub(1, std::memory_order_release);
}

#include "rt_pprof.inc"  // Proto, PcInfo, PprofSample, encode_pprof, ContProf

static PcInfo pc_info(uintptr_t pc) {
  PcInfo r;
  goc_rt::SymInfo si{};
  // pc is a return address (or the interrupted pc): pc-1 stays inside the
  // calling function even when the call is its last instruction.
  if (!goc_rt::sym_lookup(pc > 0 ? pc - 1 : pc, &si)) {
#if defined(__linux__)
    // A shared library (the trace symbolizer reads only the executable on
    // Linux). Not a signal handler here, so dladdr1 may be used; its symbol
    // has a size, so a name is given only when pc is inside it.
    Dl_info dl{};
    void* extra = nullptr;
    if (dladdr1(reinterpret_cast<void*>(pc > 0 ? pc - 1 : pc), &dl, &extra, RTLD_DL_SYMENT) != 0 &&
        dl.dli_fname) {
      const auto* sym = static_cast<const ElfW(Sym)*>(extra);
      r.image = dl.dli_fname;
      const char* base = std::strrchr(dl.dli_fname, '/');
      base = base ? base + 1 : dl.dli_fname;
      uintptr_t sa = reinterpret_cast<uintptr_t>(dl.dli_saddr);
      if (dl.dli_sname && sym && sym->st_size > 0 && pc - 1 >= sa && pc - 1 < sa + sym->st_size) {
        r.name = r.system_name = dl.dli_sname;
      } else {
        char buf[64];
        std::snprintf(buf, sizeof(buf), "+0x%llx",
                      static_cast<unsigned long long>(pc - reinterpret_cast<uintptr_t>(dl.dli_fbase)));
        r.name = r.system_name = std::string(base) + buf;
      }
      return r;
    }
#endif
    goc_rt::PclnFrame pf[32];
    int np = goc_rt::pcln_frames(pc > 0 ? pc - 1 : pc, pf, 32, nullptr);
    if (np > 0) {
      for (int i = 0; i < np; ++i) r.frames.push_back(PcInfo::Frame{pf[i].name, pf[i].file, pf[i].line});
      r.name = r.system_name = pf[np - 1].name;
      return r;
    }
    char buf[32];
    std::snprintf(buf, sizeof(buf), "0x%llx", static_cast<unsigned long long>(pc));
    r.name = r.system_name = buf;
    return r;
  }
  r.image = si.image ? si.image : "";
  r.image_lo = si.image_base;
  r.image_hi = si.image_end;
  r.main_image = si.main_image;
  if (!si.name) {
    const char* base = std::strrchr(r.image.c_str(), '/');
    char buf[64];
    std::snprintf(buf, sizeof(buf), "+0x%llx", static_cast<unsigned long long>(pc - si.image_base));
    r.name = r.system_name = std::string(base ? base + 1 : r.image.c_str()) + buf;
    return r;
  }
  r.system_name = si.name;
  goc_rt::PclnFrame pf[32];
  int np = goc_rt::pcln_frames(pc > 0 ? pc - 1 : pc, pf, 32, nullptr);
  for (int i = 0; i < np; ++i) {
    r.frames.push_back(PcInfo::Frame{pf[i].name, pf[i].file, pf[i].line});
  }
  if (np > 0) {
    r.name = pf[np - 1].name;
    return r;
  }
  if (si.main_image && std::strcmp(si.name, "<stub>") == 0) {
    // A PLT or __stubs trampoline: the jump into a shared library.
    r.name = "(stub into a shared library)";
    return r;
  }
  if (si.main_image) {
    char buf[512];
    // Without the table, the C main has goc_main inlined into it from
    // -O1 up; with it, the C main is only the runtime's entry.
    bool user_main = std::strcmp(si.name, "main") == 0 && !goc_rt::pcln_present();
    goc_rt::sym_display_name(user_main ? "goc_main" : si.name, buf, sizeof(buf));
    r.name = buf;
  } else {
    r.name = si.name;
  }
  return r;
}


// The stack of a sampled allocation, from goc_alloc's frame: the first pc is
// the return address into goc_alloc's caller.
static std::vector<uintptr_t> capture_stack_from(void* frame) {
  uintptr_t fp = reinterpret_cast<uintptr_t>(frame);
  const char* lo = nullptr;
  const char* hi = nullptr;
  goc_rt::thread_stack_bounds(&lo, &hi);
  uintptr_t pcs[kMaxDepth];
  int32_t depth = 0;
  walk_fp(fp, fp, lo, hi, pcs, depth, kMaxDepth);
  return std::vector<uintptr_t>(pcs, pcs + depth);
}

// ---- Heap profiler state --------------------------------------------
//
// goc_alloc counts bytes down per thread and calls goc_rt::alloc_slow when
// the count reaches zero (rt_internal.h, AllocTls); the allocation that
// crosses a sample point is sampled, as in Go. A sampled object comes from
// SampHeap's reserved address range, so goc_free tells it from any other
// object by its address, and the frees of unsampled objects, nearly all of
// them, never reach this file.

// Each sampled object stands for 1/(1-exp(-size/rate)) objects of its
// size (a Poisson sample at mean rate bytes catches it with probability
// 1-exp(-size/rate)); the profile reports these estimates, Spec34.9.4.
struct HeapSite {
  std::vector<uintptr_t> pcs;
  double alloc_objects = 0;
  double alloc_bytes = 0;
  double inuse_objects = 0;
  double inuse_bytes = 0;
};

// A live sampled object and where its memory came from.
struct LiveAlloc {
  size_t site_idx = 0;
  int64_t bytes = 0;      // as requested: what the profile reports
  double weight = 1;      // how many objects this sample stands for
  uintptr_t block = 0;    // its slot or run in the range
  size_t block_len = 0;   // the run's length; 0 for a size-class slot
  int32_t cls = -1;       // size class of a slot, -1 for a run
  bool outside = false;   // from malloc, not the range
};

// Sanitizers check the objects malloc returns; the range would hide
// sampled objects from them, so their builds take sampled objects from
// malloc (SampRange.outside).
#if defined(__SANITIZE_ADDRESS__) || defined(__SANITIZE_THREAD__)
#define GOC_SAMP_MALLOC_ONLY 1
#elif defined(__has_feature)
#if __has_feature(address_sanitizer) || __has_feature(thread_sanitizer) || \
    __has_feature(memory_sanitizer)
#define GOC_SAMP_MALLOC_ONLY 1
#endif
#endif

// The allocator of sampled objects: a reserved address range (PROT_NONE
// until used), size classes for small objects and page runs for the rest.
// Guarded by HeapState::mu. At one sample per g_heap_rate bytes it is
// called rarely, so it is simple; what matters is that it adds little
// memory to what the program uses: size classes at most 12.5% apart up to
// 64 KiB (an object of that size is sampled with probability about
// size/rate), page runs above, where malloc rounds to pages too, and at
// most kRetain bytes of freed runs kept resident.
class SampHeap {
 public:
  static constexpr size_t kSmallMax = 64 * 1024;
  static constexpr int kClasses = 80;
  static constexpr size_t kRetain = 4 << 20;

  bool contains(uintptr_t a) const { return a - lo_ < hi_ - lo_; }

  // nullptr when the range cannot hold the object: the caller uses malloc.
  void* alloc(size_t n, size_t align, LiveAlloc* rec) {
    if (lo_ == 0) {
      if (tried_ || !reserve()) return nullptr;
    }
    // Sizes past the range, and alignments malloc would refuse, go to malloc.
    if (n > hi_ - lo_ || (align & (align - 1)) != 0 || align > (size_t{1} << 30)) return nullptr;
    if (n <= kSmallMax && align <= 16) {
      int c = size_class(n);
      uintptr_t a = class_alloc(c);
      if (a == 0) return nullptr;
      rec->block = a;
      rec->block_len = 0;
      rec->cls = c;
      return reinterpret_cast<void*>(a);
    }
    size_t extra = align > page_ ? align : 0;
    size_t len = round_up(n, page_) + extra;
    uintptr_t a = run_alloc(len);
    if (a == 0) return nullptr;
    rec->block = a;
    rec->block_len = len;
    rec->cls = -1;
    return reinterpret_cast<void*>(extra ? round_up(a, align) : a);
  }

  void free(const LiveAlloc& rec) {
    if (rec.cls >= 0) {
      *reinterpret_cast<uintptr_t*>(rec.block) = cls_[rec.cls].free_head;
      cls_[rec.cls].free_head = rec.block;
    } else {
      run_free(rec.block, rec.block_len);
    }
  }

 private:
  struct Class {
    uintptr_t free_head = 0;  // freed slots, linked through their first word
    uintptr_t cur = 0, end = 0;  // the rest of the newest slab
  };

  static size_t round_up(size_t n, size_t to) { return (n + to - 1) & ~(to - 1); }

  // 16-byte steps up to 256, then 8 classes per doubling up to 64 KiB.
  static int size_class(size_t n) {
    if (n <= 256) return static_cast<int>((n + 15) / 16) - 1;
    size_t m = n - 1;
    int e = 63 - __builtin_clzll(static_cast<unsigned long long>(m));
    return 16 + (e - 8) * 8 + static_cast<int>((m - (size_t{1} << e)) >> (e - 3));
  }
  static size_t class_size(int c) {
    if (c < 16) return static_cast<size_t>(c + 1) * 16;
    int e = 8 + (c - 16) / 8;
    int k = (c - 16) % 8;
    return (size_t{1} << e) + static_cast<size_t>(k + 1) * (size_t{1} << (e - 3));
  }

  bool reserve() {
    tried_ = true;
#if defined(GOC_SAMP_MALLOC_ONLY)
    return false;
#else
    long ps = ::sysconf(_SC_PAGESIZE);
    page_ = ps > 0 ? static_cast<size_t>(ps) : 4096;
    // Address space only: nothing is resident until a sampled object is.
    size_t want = sizeof(void*) == 8 ? (size_t{64} << 30) : (size_t{256} << 20);
    for (; want >= (size_t{16} << 20); want /= 4) {
      void* p = ::mmap(nullptr, want, PROT_NONE, MAP_PRIVATE | MAP_ANON | MAP_NORESERVE, -1, 0);
      if (p == MAP_FAILED) continue;
      lo_ = bump_ = committed_ = reinterpret_cast<uintptr_t>(p);
      hi_ = lo_ + want;
      // goc_free reads these without the lock; prof_free_sampled checks
      // again under it, so a stale pair costs only a slow free.
      goc_rt::g_samp.lo.store(lo_, std::memory_order_release);
      goc_rt::g_samp.len.store(want, std::memory_order_release);
      return true;
    }
    return false;
#endif
  }

  // Makes [committed_, upto) readable and writable, 2 MiB at a time.
  bool commit(uintptr_t upto) {
    if (upto <= committed_) return true;
    uintptr_t c = committed_ + round_up(upto - committed_, size_t{2} << 20);
    if (c > hi_ || c < committed_) c = hi_;
    if (::mprotect(reinterpret_cast<void*>(committed_), c - committed_, PROT_READ | PROT_WRITE) != 0) {
      return false;
    }
    committed_ = c;
    return true;
  }

  uintptr_t class_alloc(int c) {
    Class& k = cls_[c];
    if (k.free_head != 0) {
      uintptr_t a = k.free_head;
      k.free_head = *reinterpret_cast<uintptr_t*>(a);
      return a;
    }
    size_t sz = class_size(c);
    if (k.end - k.cur < sz) {
      size_t slab = round_up(std::max(size_t{64} << 10, 8 * sz), page_);
      uintptr_t a = run_alloc(slab);
      if (a == 0) return 0;
      k.cur = a;
      k.end = a + slab;
    }
    uintptr_t a = k.cur;
    k.cur += sz;
    return a;
  }

  // A run of len bytes (a multiple of the page size): the smallest free run
  // that holds it, else new address space; 0 when the range is full.
  uintptr_t run_alloc(size_t len) {
    auto it = free_by_size_.lower_bound({len, 0});
    if (it != free_by_size_.end()) {
      size_t sz = it->first;
      uintptr_t a = it->second;
      free_by_size_.erase(it);
      free_by_addr_.erase(a);
      if (sz > len) insert_free(a + len, sz - len);
      retained_ -= std::min(retained_, len);
      return a;
    }
    if (len > hi_ - bump_) return 0;
    if (!commit(bump_ + len)) return 0;
    uintptr_t a = bump_;
    bump_ += len;
    retained_ -= std::min(retained_, len);  // run_free may have returned it
    return a;
  }

  void run_free(uintptr_t a, size_t len) {
    // Up to kRetain bytes of freed runs stay resident for reuse (malloc
    // keeps freed memory too); past that, a freed run's pages go back to
    // the system and come back zeroed when reused.
    if (retained_ + len <= kRetain) {
      retained_ += len;
    } else {
      release(a, len);
    }
    auto next = free_by_addr_.find(a + len);
    if (next != free_by_addr_.end()) {
      len += next->second;
      free_by_size_.erase({next->second, next->first});
      free_by_addr_.erase(next);
    }
    auto prev = free_by_addr_.lower_bound(a);
    if (prev != free_by_addr_.begin()) {
      --prev;
      if (prev->first + prev->second == a) {
        a = prev->first;
        len += prev->second;
        free_by_size_.erase({prev->second, prev->first});
        free_by_addr_.erase(prev);
      }
    }
    if (a + len == bump_) {
      bump_ = a;  // the top of the used space: give it back to the bump
      return;
    }
    insert_free(a, len);
  }

  void insert_free(uintptr_t a, size_t len) {
    free_by_addr_[a] = len;
    free_by_size_.insert({len, a});
  }

  void release(uintptr_t a, size_t len) {
#if defined(__APPLE__)
    // A fresh mapping in place: the pages are dropped now, not when the
    // system needs memory (MADV_FREE), so resident size stays honest.
    ::mmap(reinterpret_cast<void*>(a), len, PROT_READ | PROT_WRITE,
           MAP_PRIVATE | MAP_ANON | MAP_FIXED, -1, 0);
#else
    // No new mapping (each would split the region, and Linux limits their
    // number); MADV_DONTNEED drops the pages now.
    ::madvise(reinterpret_cast<void*>(a), len, MADV_DONTNEED);
#endif
  }

  uintptr_t lo_ = 0, hi_ = 0;  // the reserved range
  uintptr_t bump_ = 0;         // [lo_, bump_) has been handed out
  uintptr_t committed_ = 0;    // [lo_, committed_) is readable and writable
  size_t page_ = 4096;
  bool tried_ = false;
  size_t retained_ = 0;
  std::map<uintptr_t, size_t> free_by_addr_;
  std::set<std::pair<size_t, uintptr_t>> free_by_size_;
  Class cls_[kClasses];
};

struct HeapState {
  std::mutex mu;
  std::vector<HeapSite> sites;
  std::map<std::vector<uintptr_t>, size_t> site_of;  // pcs -> index in sites
  std::unordered_map<uintptr_t, LiveAlloc> live;
  SampHeap range;
  // GOCDEBUG=peakheap (Spec34.9.9): the estimated bytes in use, and the
  // sites' in-use values when it last passed its peak by 1/16.
  bool track_peak = false;
  double inuse_total = 0, peak_total = 0;
  int64_t peak_ns = 0;
  std::vector<std::pair<size_t, std::pair<double, double>>> peak;  // site, objects, bytes
  // Sampled objects from malloc (LiveAlloc.outside), counted by address
  // hash so goc_free asks the lock only about likely ones. Made with the
  // first such object.
  static constexpr size_t kBloomSize = 1 << 16;
  std::atomic<std::atomic<uint32_t>*> outside_bloom{nullptr};
};

// Never destroyed: objects are freed after main returns and static
// destructors have run (tests/lang/heap_exit.goc).
static HeapState& heap_state() {
  static HeapState* hs = new HeapState();
  return *hs;
}

static size_t bloom_idx(uintptr_t x) {
  x >>= 4;
  return (x ^ (x >> 16)) & (HeapState::kBloomSize - 1);
}

static uint64_t next_rand(goc_rt::AllocTls& t) {
  t.rng ^= t.rng >> 12;
  t.rng ^= t.rng << 25;
  t.rng ^= t.rng >> 27;
  return t.rng * 2685821657736338717ULL;
}

// Uniform in (0, 1].
static double next_uniform(goc_rt::AllocTls& t) {
  double u = static_cast<double>(next_rand(t) >> 11) * (1.0 / 9007199254740992.0);
  return u < 1e-12 ? 1e-12 : u;
}

static int64_t next_poisson_interval(goc_rt::AllocTls& t, int64_t rate) {
  double v = -std::log(next_uniform(t)) * static_cast<double>(rate);
  return v < 4.6e18 ? static_cast<int64_t>(v) : int64_t{4600000000000000000};
}

static void* plain_alloc(size_t n, size_t align) {
  void* p = nullptr;
  if (align > sizeof(void*)) {
    if (posix_memalign(&p, align, n) != 0) p = nullptr;
  } else {
    p = std::malloc(n);
  }
  return p;
}

// A sampled allocation: from the range (else malloc), recorded under its
// stack.
static void* sample_alloc(goc_rt::AllocTls& t, size_t n, size_t align, void* frame) {
  bool was_in_prof = t.in_prof;
  t.in_prof = true;
  std::vector<uintptr_t> pcs = capture_stack_from(frame);
  auto& hs = heap_state();
  void* p = nullptr;
  {
    std::lock_guard<std::mutex> lk(hs.mu);
    LiveAlloc rec;
    rec.bytes = static_cast<int64_t>(n);
    // The rate this sample was drawn at: 1 (or less) samples every object.
    int64_t rate = goc_rt::g_heap_rate.load(std::memory_order_relaxed);
    if (rate > 1) rec.weight = 1.0 / -std::expm1(-static_cast<double>(n) / static_cast<double>(rate));
    p = hs.range.alloc(n, align, &rec);
    if (p == nullptr) {
      p = plain_alloc(n, align);
      if (p != nullptr) {
        rec.outside = true;
        auto* bloom = hs.outside_bloom.load(std::memory_order_relaxed);
        if (bloom == nullptr) {
          bloom = static_cast<std::atomic<uint32_t>*>(
              std::calloc(HeapState::kBloomSize, sizeof(std::atomic<uint32_t>)));
        }
        if (bloom == nullptr) {
          // No memory to track it by: the object goes unrecorded.
          t.in_prof = was_in_prof;
          return p;
        }
        hs.outside_bloom.store(bloom, std::memory_order_release);
        uintptr_t a = reinterpret_cast<uintptr_t>(p);
        auto prev = hs.live.find(a);
        if (prev != hs.live.end()) {
          // Cannot happen (every free of a sampled object comes here
          // first); kept so a record never outlives its object.
          hs.sites[prev->second.site_idx].inuse_objects -= prev->second.weight;
          hs.sites[prev->second.site_idx].inuse_bytes -= prev->second.weight * static_cast<double>(prev->second.bytes);
          hs.inuse_total -= prev->second.weight * static_cast<double>(prev->second.bytes);
          bloom[bloom_idx(a)].fetch_sub(1, std::memory_order_relaxed);
          goc_rt::g_samp.outside.fetch_sub(1, std::memory_order_relaxed);
          hs.live.erase(prev);
        }
        bloom[bloom_idx(a)].fetch_add(1, std::memory_order_relaxed);
        goc_rt::g_samp.outside.fetch_add(1, std::memory_order_relaxed);
      }
    }
    if (p != nullptr) {
      auto it = hs.site_of.find(pcs);
      size_t idx;
      if (it != hs.site_of.end()) {
        idx = it->second;
      } else {
        idx = hs.sites.size();
        hs.site_of.emplace(pcs, idx);
        hs.sites.push_back(HeapSite{std::move(pcs), 0, 0, 0, 0});
      }
      HeapSite& s = hs.sites[idx];
      s.alloc_objects += rec.weight;
      s.alloc_bytes += rec.weight * static_cast<double>(rec.bytes);
      s.inuse_objects += rec.weight;
      s.inuse_bytes += rec.weight * static_cast<double>(rec.bytes);
      rec.site_idx = idx;
      hs.live[reinterpret_cast<uintptr_t>(p)] = rec;
      hs.inuse_total += rec.weight * static_cast<double>(rec.bytes);
      if (hs.track_peak && hs.inuse_total > hs.peak_total * 1.0625) {
        hs.peak_total = hs.inuse_total;
        hs.peak_ns = realtime_ns();
        hs.peak.clear();
        for (size_t i = 0; i < hs.sites.size(); ++i)
          if (hs.sites[i].inuse_bytes > 0.5)
            hs.peak.push_back({i, {hs.sites[i].inuse_objects, hs.sites[i].inuse_bytes}});
      }
    }
  }
  t.in_prof = was_in_prof;
  return p;
}

}  // namespace

namespace goc_rt {

void* alloc_slow(size_t size, size_t align, void* frame) {
  AllocTls& t = tls_alloc;
  if (t.state == kAllocNew) alloc_list_thread(t);  // seeds t.rng
  // The countdown that just ran out was drawn for a sample point.
  bool due = t.sampling;
  int64_t rate = g_heap_rate.load(std::memory_order_relaxed);
  bool sample;
  // With sampling off the countdown still runs, to keep the byte count and
  // to see the rate change.
  int64_t next = int64_t{1} << 20;
  if (t.state == kAllocGone) {
    // The thread is exiting (thread_local destructors): every allocation
    // comes here, and is sampled with the probability its size gives.
    sample = rate > 0 && !t.in_prof &&
             next_uniform(t) <= -std::expm1(-static_cast<double>(size) / static_cast<double>(rate));
  } else {
    sample = due && rate > 0 && !t.in_prof;
    t.sampling = rate > 0;
    if (rate > 0) next = next_poisson_interval(t, rate);
  }
  alloc_set_countdown(t, next);
  if (sample) return sample_alloc(t, size, align, frame);
  return plain_alloc(size, align);
}

bool prof_free_sampled(void* p) {
  uintptr_t a = reinterpret_cast<uintptr_t>(p);
  auto& hs = heap_state();
  if (a - g_samp.lo.load(std::memory_order_acquire) >= g_samp.len.load(std::memory_order_acquire)) {
    auto* bloom = hs.outside_bloom.load(std::memory_order_acquire);
    if (bloom == nullptr || bloom[bloom_idx(a)].load(std::memory_order_relaxed) == 0) return false;
  }
  // The lock is never held around a goc_free: under it only std containers
  // free, and they use the system allocator. So a free from inside the
  // profiler still retires its sample, and a later sample at the same
  // address cannot find a stale record.
  std::lock_guard<std::mutex> lk(hs.mu);
  auto it = hs.live.find(a);
  if (it == hs.live.end()) {
    if (hs.range.contains(a)) {
      static const char kMsg[] = "fatal error: free of a sampled heap object that is not allocated\n";
      ssize_t w = ::write(2, kMsg, sizeof(kMsg) - 1);
      (void)w;
      std::abort();
    }
    return false;
  }
  LiveAlloc rec = it->second;
  hs.live.erase(it);
  hs.sites[rec.site_idx].inuse_objects -= rec.weight;
  hs.sites[rec.site_idx].inuse_bytes -= rec.weight * static_cast<double>(rec.bytes);
  hs.inuse_total -= rec.weight * static_cast<double>(rec.bytes);
  if (rec.outside) {
    hs.outside_bloom.load(std::memory_order_relaxed)[bloom_idx(a)].fetch_sub(1, std::memory_order_relaxed);
    g_samp.outside.fetch_sub(1, std::memory_order_relaxed);
    return false;  // the caller frees it
  }
  hs.range.free(rec);
  return true;
}

// ---- Per-thread CPU timers (Linux) ------------------------------------------
//
// setitimer(ITIMER_PROF) measures the whole process and signals whichever
// thread the kernel picks, so on Linux, as Go does since 1.18, each thread
// the runtime runs goc code on gets its own timer on its own CPU clock,
// delivered to that thread (SIGEV_THREAD_ID). macOS has no such timers and
// keeps setitimer.
#if defined(__linux__)
#ifndef sigev_notify_thread_id
#define sigev_notify_thread_id _sigev_un._tid
#endif
struct ProfThread {
  pthread_t th;
  pid_t tid;
  timer_t timer;
  bool armed;
};
struct ProfThreads {
  std::mutex mu;
  std::vector<ProfThread> list;  // guarded by mu
  bool profiling = false;        // guarded by mu
};
// Never destroyed: a detached worker's ProfThreadExit may run after main.
ProfThreads& prof_threads() {
  static auto* pt = new ProfThreads();
  return *pt;
}

void arm_thread_timer(ProfThread& t) {
  clockid_t clk;
  if (pthread_getcpuclockid(t.th, &clk) != 0) return;
  struct sigevent sev{};
  sev.sigev_notify = SIGEV_THREAD_ID;
  sev.sigev_signo = SIGPROF;
  sev.sigev_notify_thread_id = t.tid;
  if (timer_create(clk, &sev, &t.timer) != 0) return;
  struct itimerspec its{};
  its.it_interval.tv_nsec = 1000000000L / kHz;
  its.it_value = its.it_interval;
  if (timer_settime(t.timer, 0, &its, nullptr) != 0) {
    timer_delete(t.timer);
    return;
  }
  t.armed = true;
}

void disarm_thread_timer(ProfThread& t) {
  if (t.armed) {
    timer_delete(t.timer);
    t.armed = false;
  }
}

struct ProfThreadExit {
  bool registered = false;
  ~ProfThreadExit() {
    if (!registered) return;
    auto& pts = prof_threads();
    std::lock_guard<std::mutex> lk(pts.mu);
    pthread_t self = pthread_self();
    for (size_t i = 0; i < pts.list.size(); i++) {
      if (pthread_equal(pts.list[i].th, self)) {
        disarm_thread_timer(pts.list[i]);
        pts.list.erase(pts.list.begin() + static_cast<ptrdiff_t>(i));
        break;
      }
    }
  }
};
thread_local ProfThreadExit tls_prof_thread;
#endif

#if defined(__linux__)
// The process's main thread, recorded by a constructor before main() runs.
static pthread_t g_main_thread;
static pid_t g_main_tid = 0;
__attribute__((constructor)) static void record_main_thread() {
  g_main_thread = pthread_self();
  g_main_tid = static_cast<pid_t>(::gettid());
}

void prof_register_main_thread() {
  if (g_main_tid == 0) return;
  auto& pts = prof_threads();
  std::lock_guard<std::mutex> lk(pts.mu);
  for (const auto& t : pts.list) {
    if (pthread_equal(t.th, g_main_thread)) return;
  }
  ProfThread t{g_main_thread, g_main_tid, timer_t{}, false};
  if (pts.profiling) arm_thread_timer(t);
  pts.list.push_back(t);
}
#endif

void prof_thread_started() {
#if defined(__linux__)
  if (tls_prof_thread.registered) return;
  tls_prof_thread.registered = true;
  auto& pts = prof_threads();
  std::lock_guard<std::mutex> lk(pts.mu);
  ProfThread t{pthread_self(), static_cast<pid_t>(::gettid()), timer_t{}, false};
  if (pts.profiling) arm_thread_timer(t);
  pts.list.push_back(t);
#endif
}

}  // namespace goc_rt

extern "C" {

void* goc_prof_start_cpu(GocError* out_err) {
  if (out_err) *out_err = 0;
  std::lock_guard<std::mutex> lk(cpu_mu());
  if (g_cpu.active.load(std::memory_order_relaxed)) {
    const char* m = "cpu profile already active";
    if (out_err) {
      GocString gs;
      goc_str_from_bytes(reinterpret_cast<const uint8_t*>(m),
                        static_cast<int64_t>(std::strlen(m)), &gs);
      *out_err = goc_err_new_basic(&gs);
      goc_str_release(&gs);
    }
    return nullptr;
  }
  goc_rt::thread_touch_tls();
  g_cpu.cap = 65536;
  g_cpu.count.store(0, std::memory_order_relaxed);
  g_cpu.buf = static_cast<CpuSample*>(::mmap(
      nullptr, g_cpu.cap * sizeof(CpuSample), PROT_READ | PROT_WRITE,
      MAP_PRIVATE | MAP_ANON, -1, 0));
  if (g_cpu.buf == MAP_FAILED) {
    g_cpu.buf = nullptr;
    const char* m = "cpu profile: cannot allocate sample buffer";
    if (out_err) {
      GocString gs;
      goc_str_from_bytes(reinterpret_cast<const uint8_t*>(m),
                        static_cast<int64_t>(std::strlen(m)), &gs);
      *out_err = goc_err_new_basic(&gs);
      goc_str_release(&gs);
    }
    return nullptr;
  }
  g_cpu.start_ns = realtime_ns();
  // Publish active AFTER buf/cap/count are fully initialized.
  g_cpu.active.store(true, std::memory_order_release);

  struct sigaction sa{};
  sa.sa_sigaction = &on_sigprof;
  sa.sa_flags = SA_SIGINFO | SA_RESTART;
  sigemptyset(&sa.sa_mask);
  ::sigaction(SIGPROF, &sa, &g_cpu.old_action);

#if defined(__linux__)
  {
    // The main thread may not be registered yet (another thread started
    // the profile): register it here so its CPU time is sampled.
    goc_rt::prof_register_main_thread();
    auto& pts = goc_rt::prof_threads();
    std::lock_guard<std::mutex> tl(pts.mu);
    pts.profiling = true;
    for (auto& t : pts.list) goc_rt::arm_thread_timer(t);
  }
#else
  struct itimerval it{};
  it.it_interval.tv_usec = 1000000 / kHz;
  it.it_value = it.it_interval;
  ::setitimer(ITIMER_PROF, &it, nullptr);
#endif
  return &g_cpu;
}

GocError goc_prof_stop_cpu(void* handle, GocString* out_bytes) {
  if (!handle) return 0;
  std::vector<PprofSample> samples;
  int64_t dur = 0;
  int64_t period = 1000000000LL / kHz;
  {
    std::lock_guard<std::mutex> lk(cpu_mu());
    if (!g_cpu.active.exchange(false, std::memory_order_seq_cst)) return 0;
#if defined(__linux__)
    {
      auto& pts = goc_rt::prof_threads();
      std::lock_guard<std::mutex> tl(pts.mu);
      pts.profiling = false;
      for (auto& t : pts.list) goc_rt::disarm_thread_timer(t);
    }
#else
    struct itimerval zero{};
    ::setitimer(ITIMER_PROF, &zero, nullptr);
#endif
    // A SIGPROF already generated by a timer may still be pending. Setting
    // SIG_IGN discards pending SIGPROFs (POSIX); restoring a default
    // action right away instead would let a late one kill the process.
    // The previous handler comes back only if there was
    // one; a default action stays SIG_IGN, so no straggler can terminate us.
    {
      struct sigaction ign{};
      ign.sa_handler = SIG_IGN;
      sigemptyset(&ign.sa_mask);
      ::sigaction(SIGPROF, &ign, nullptr);
      bool had_handler = (g_cpu.old_action.sa_flags & SA_SIGINFO)
                             ? g_cpu.old_action.sa_sigaction != nullptr
                             : (g_cpu.old_action.sa_handler != SIG_DFL &&
                                g_cpu.old_action.sa_handler != SIG_IGN);
      if (had_handler) ::sigaction(SIGPROF, &g_cpu.old_action, nullptr);
    }
    // A handler that saw `active` before the exchange may still be writing.
    while (g_cpu.inflight.load(std::memory_order_seq_cst) != 0) {
      sched_yield();
    }

    dur = realtime_ns() - g_cpu.start_ns;
    size_t n = g_cpu.count.load(std::memory_order_relaxed);
    if (n > g_cpu.cap) n = g_cpu.cap;

    samples.reserve(n);
    // Function start of a pc (0 if unknown), memoized: stop is not a signal
    // handler, but samples repeat the same few pcs.
    std::unordered_map<uintptr_t, uintptr_t> starts;
    auto start_of = [&](uintptr_t q) -> uintptr_t {
      auto it = starts.find(q);
      if (it != starts.end()) return it->second;
      goc_rt::SymInfo si{};
      uintptr_t st = goc_rt::sym_lookup(q, &si) && si.name ? si.start : 0;
      starts[q] = st;
      return st;
    };
    for (size_t i = 0; i < n; ++i) {
      const CpuSample& cs = g_cpu.buf[i];
      PprofSample ps;
      ps.pcs.assign(cs.pcs, cs.pcs + cs.depth);
      // A leaf function (one that calls nothing) keeps its return address
      // in the link register and saves no frame, so the frame-pointer walk
      // goes from it straight to its caller's caller. The link register is
      // its caller when it lies in another function than the pc and is not
      // already the next frame; in a function that has made a call, the
      // link register points back into that same function and is skipped.
      if (cs.lr != 0 && cs.depth >= 1 && (cs.depth < 2 || cs.pcs[1] != cs.lr)) {
        uintptr_t fpc = start_of(cs.pcs[0]);
        uintptr_t flr = start_of(cs.lr - 1);
        if (fpc != 0 && flr != 0 && fpc != flr) ps.pcs.insert(ps.pcs.begin() + 1, cs.lr);
      }
      // Every pc is looked up as pc-1 (a return address points after its
      // call); the interrupted pc is exact, so it goes in as pc+1. Else a
      // sample on a function's first instruction would land before it.
      if (!ps.pcs.empty()) ps.pcs[0] += 1;
      ps.values = {1, period};
      goc_rt::prof_labels_append(cs.labels, &ps.labels);
      samples.push_back(std::move(ps));
    }
    ::munmap(g_cpu.buf, g_cpu.cap * sizeof(CpuSample));
    g_cpu.buf = nullptr;
    g_cpu.cap = 0;
  }

  std::string data = encode_pprof(
      {{"samples", "count"}, {"cpu", "nanoseconds"}}, samples, dur, "cpu",
      "nanoseconds", period);
  if (out_bytes) {
    goc_str_from_bytes(reinterpret_cast<const uint8_t*>(data.data()),
                      static_cast<int64_t>(data.size()), out_bytes);
  }
  return 0;
}

void goc_prof_set_heap_rate(int64_t bytes) {
  goc_rt::g_heap_rate.store(bytes, std::memory_order_relaxed);
  // This thread's next sample point follows the new rate at once; other
  // threads' at the end of their current countdown (as in Go).
  goc_rt::alloc_restart_countdown();
}

void goc_prof_write_heap(GocString* out) {
  goc_rt::AllocTls& t = goc_rt::tls_alloc;
  bool was_in_prof = t.in_prof;
  t.in_prof = true;
  auto& hs = heap_state();
  std::vector<PprofSample> samples;
  {
    std::lock_guard<std::mutex> lk(hs.mu);
    for (const auto& s : hs.sites) {
      PprofSample ps;
      ps.pcs = s.pcs;
      ps.values = {std::llround(s.alloc_objects), std::llround(s.alloc_bytes),
                   std::llround(s.inuse_objects), std::llround(s.inuse_bytes)};
      samples.push_back(std::move(ps));
    }
  }
  std::string data = encode_pprof(
      {{"alloc_objects", "count"},
       {"alloc_space", "bytes"},
       {"inuse_objects", "count"},
       {"inuse_space", "bytes"}},
      samples);
  t.in_prof = was_in_prof;
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(data.data()),
                    static_cast<int64_t>(data.size()), out);
}

}  // extern "C"

// ---- GOCDEBUG=peakheap (Spec34.9.9) -----------------------------------

namespace goc_rt {
void heap_track_peak() {
  auto& hs = heap_state();
  std::lock_guard<std::mutex> lk(hs.mu);
  hs.track_peak = true;
}

// The heap at its sampled peak, as a heap profile (inuse_* values).
std::string heap_peak_profile(double* total, int64_t* when_ns) {
  goc_rt::AllocTls& t = goc_rt::tls_alloc;
  bool was = t.in_prof;
  t.in_prof = true;
  auto& hs = heap_state();
  std::vector<PprofSample> samples;
  {
    std::lock_guard<std::mutex> lk(hs.mu);
    *total = hs.peak_total;
    *when_ns = hs.peak_ns;
    for (const auto& e : hs.peak) {
      PprofSample ps;
      ps.pcs = hs.sites[e.first].pcs;
      ps.values = {std::llround(e.second.first), std::llround(e.second.second)};
      samples.push_back(std::move(ps));
    }
  }
  std::string d = encode_pprof({{"inuse_objects", "count"}, {"inuse_space", "bytes"}}, samples);
  t.in_prof = was;
  return d;
}
}  // namespace goc_rt

// ---- GOCDEBUG=rccycles (Spec34.9.9) ----------------------------------
//
// While on, every shared block is recorded with its payload and the stack
// that made it. At a normal exit the payloads of the live blocks are
// scanned word by word for the addresses of other live blocks (a pointer
// held in a field, conservatively), and the strongly connected groups are
// reported: memory that reference counting cannot free.

namespace {
struct RcRec {
  const void* payload;
  int64_t size;
  std::vector<uintptr_t> pcs;
  uint64_t seq;  // the order it was made in: the report's order
};
std::atomic<uint64_t> g_rc_seq{0};
std::mutex& rc_mu() {
  static auto* m = new std::mutex();
  return *m;
}
std::unordered_map<uintptr_t, RcRec>& rc_live() {
  static auto* m = new std::unordered_map<uintptr_t, RcRec>();
  return *m;
}

// "main.node  main.goc:19:12, called from main.main  main.goc:28:7": the
// first two frames with a location.
std::string rc_site(const std::vector<uintptr_t>& pcs) {
  std::string out;
  int found = 0;
  for (size_t i = 0; i < pcs.size() && found < 2; ++i) {
    goc_rt::PclnFrame pf[8];
    int np = goc_rt::pcln_frames(pcs[i] - 1, pf, 8, nullptr);
    for (int k = 0; k < np && found < 2; ++k) {
      if (!pf[k].file[0]) continue;
      char b[512];
      std::snprintf(b, sizeof b, "%s%s  %s:%u:%u", found ? ", called from " : "", pf[k].name, pf[k].file,
                    pf[k].line, pf[k].col);
      out += b;
      ++found;
    }
  }
  return found ? out : "(location unknown)";
}

void rc_report_cycles() {
  goc_rt::AllocTls& t = goc_rt::tls_alloc;
  bool was = t.in_prof;
  t.in_prof = true;
  std::lock_guard<std::mutex> lk(rc_mu());
  auto& live = rc_live();
  std::vector<uintptr_t> ids;
  std::unordered_map<uintptr_t, int> index;
  for (const auto& kv : live) {
    index[kv.first] = static_cast<int>(ids.size());
    ids.push_back(kv.first);
  }
  int n = static_cast<int>(ids.size());
  // Every live heap block (rccycles samples every allocation: the heap
  // profile's live table has them all, with their sizes).
  std::unordered_map<uintptr_t, int64_t> blocks;
  {
    auto& hs = heap_state();
    std::lock_guard<std::mutex> hl(hs.mu);
    blocks.reserve(hs.live.size());
    for (const auto& kv : hs.live) blocks.emplace(kv.first, kv.second.bytes);
  }
  // A value's references: the words of its payload and, through pointers
  // to heap blocks (a Vec's buffer, a map's slots, a Box), the words of
  // those blocks, until another value. A reference to a value that also
  // has shared.Weak references may be weak: it is not followed (1.1).
  std::vector<std::vector<int>> edges(n);
  int64_t weak_skipped = 0;
  for (int i = 0; i < n; ++i) {
    const RcRec& r = live[ids[i]];
    std::vector<std::pair<const uintptr_t*, int64_t>> todo{{static_cast<const uintptr_t*>(r.payload), r.size}};
    std::unordered_set<uintptr_t> seen;
    int64_t budget = int64_t{1} << 24;  // bytes scanned from one value
    while (!todo.empty()) {
      auto [w, size] = todo.back();
      todo.pop_back();
      for (int64_t k = 0; k + 8 <= size; k += 8) {
        uintptr_t word = w[k / 8];
        if (auto it = index.find(word); it != index.end()) {
          if (goc_rt::rc_has_weak(reinterpret_cast<const void*>(word))) ++weak_skipped;
          else edges[i].push_back(it->second);
          continue;
        }
        auto bt = blocks.find(word);
        if (bt == blocks.end() || bt->second < 8 || budget < bt->second || !seen.insert(word).second) continue;
        budget -= bt->second;
        todo.push_back({reinterpret_cast<const uintptr_t*>(word), bt->second});
      }
    }
  }
  // Tarjan's strongly connected components, iteratively.
  std::vector<int> idx(n, -1), low(n, 0), stack;
  std::vector<bool> on(n, false);
  std::vector<std::vector<int>> comps;
  int counter = 0;
  for (int root = 0; root < n; ++root) {
    if (idx[root] >= 0) continue;
    std::vector<std::pair<int, size_t>> work{{root, 0}};
    idx[root] = low[root] = counter++;
    stack.push_back(root);
    on[root] = true;
    while (!work.empty()) {
      int v = work.back().first;
      size_t& e = work.back().second;
      if (e < edges[v].size()) {
        int w2 = edges[v][e++];
        if (idx[w2] < 0) {
          idx[w2] = low[w2] = counter++;
          stack.push_back(w2);
          on[w2] = true;
          work.push_back({w2, 0});
        } else if (on[w2]) {
          low[v] = std::min(low[v], idx[w2]);
        }
        continue;
      }
      if (low[v] == idx[v]) {
        std::vector<int> c;
        int w2;
        do {
          w2 = stack.back();
          stack.pop_back();
          on[w2] = false;
          c.push_back(w2);
        } while (w2 != v);
        bool self = c.size() == 1 && std::find(edges[v].begin(), edges[v].end(), v) != edges[v].end();
        if (c.size() > 1 || self) comps.push_back(c);
      }
      work.pop_back();
      if (!work.empty()) {
        int u = work.back().first;
        low[u] = std::min(low[u], low[v]);
      }
    }
  }
  // In the order they were made: each cycle by its first value, its values
  // by theirs.
  for (auto& c : comps)
    std::sort(c.begin(), c.end(), [&](int x, int y) { return live[ids[x]].seq < live[ids[y]].seq; });
  std::sort(comps.begin(), comps.end(),
            [&](const std::vector<int>& x, const std::vector<int>& y) { return live[ids[x[0]]].seq < live[ids[y[0]]].seq; });
  const char* weak_note =
      weak_skipped > 0 ? "(references to values that also have shared.Weak references were not followed: a cycle through them is not reported)\n" : "";
  if (comps.empty()) {
    std::fprintf(stderr, "GOCDEBUG=rccycles: no shared cycles among the %d values still alive at exit\n%s", n, weak_note);
  } else {
    std::fprintf(stderr, "GOCDEBUG=rccycles: %zu cycle%s of shared values still alive at exit (never freed):\n",
                 comps.size(), comps.size() == 1 ? "" : "s");
    for (size_t ci = 0; ci < comps.size() && ci < 20; ++ci) {
      int64_t bytes = 0;
      for (int v : comps[ci]) bytes += live[ids[v]].size;
      std::fprintf(stderr, "\ncycle %zu: %zu values, %lld bytes; made at:\n", ci + 1, comps[ci].size(),
                   static_cast<long long>(bytes));
      std::vector<std::pair<std::string, int>> sites;  // first made first
      for (int v : comps[ci]) {
        std::string site = rc_site(live[ids[v]].pcs);
        auto it = std::find_if(sites.begin(), sites.end(), [&](const auto& e) { return e.first == site; });
        if (it != sites.end()) ++it->second;
        else sites.emplace_back(site, 1);
      }
      for (const auto& kv : sites) {
        if (kv.second > 1) std::fprintf(stderr, "  %s   [x %d]\n", kv.first.c_str(), kv.second);
        else std::fprintf(stderr, "  %s\n", kv.first.c_str());
      }
    }
    if (comps.size() > 20) std::fprintf(stderr, "\n... and %zu more\n", comps.size() - 20);
    if (weak_skipped > 0) std::fprintf(stderr, "\n%s", weak_note);
  }
  t.in_prof = was;
}
}  // namespace

namespace goc_rt {
std::atomic<bool> g_rc_track{false};
void rc_track_new(const void* block, const void* payload, int64_t size, void* frame) {
  goc_rt::AllocTls& t = goc_rt::tls_alloc;
  bool was = t.in_prof;
  t.in_prof = true;
  RcRec r{payload, size, capture_stack_from(frame), g_rc_seq.fetch_add(1, std::memory_order_relaxed)};
  {
    std::lock_guard<std::mutex> lk(rc_mu());
    rc_live()[reinterpret_cast<uintptr_t>(block)] = std::move(r);
  }
  t.in_prof = was;
}
void rc_track_free(const void* block) {
  std::lock_guard<std::mutex> lk(rc_mu());
  rc_live().erase(reinterpret_cast<uintptr_t>(block));
}
}  // namespace goc_rt

// ---- Labels (Spec34.9.6) -------------------------------------------
//
// A label set is interned and never freed: a sample keeps a pointer to it.
// Each thread has a current set; a task carries its own across awaits
// (future.Frame.Enter/Leave).

namespace {
struct LabelSet {
  std::vector<std::pair<std::string, std::string>> kv;
};
std::mutex& labels_mu() {
  static auto* m = new std::mutex();
  return *m;
}
std::map<std::vector<std::pair<std::string, std::string>>, LabelSet*>& label_sets() {
  static auto* m = new std::map<std::vector<std::pair<std::string, std::string>>, LabelSet*>();
  return *m;
}
thread_local const void* t_labels = nullptr;
}  // namespace

namespace goc_rt {
const void* prof_labels_now() { return t_labels; }
const void* prof_labels_swap(const void* ls) {
  const void* old = t_labels;
  t_labels = ls;
  return old;
}
void prof_labels_append(const void* ls, std::vector<std::pair<std::string, std::string>>* out) {
  if (ls == nullptr) return;
  for (const auto& kv : static_cast<const LabelSet*>(ls)->kv) out->push_back(kv);
}
}  // namespace goc_rt

extern "C" {
// prof.Labels: kv holds key, value, key, value…; base is the set it adds
// to (a key given again takes the new value). The set is interned.
const void* goc_prof_labels(const void* base, const GocString* kv, goc_int n) {
  std::vector<std::pair<std::string, std::string>> v;
  if (base) v = static_cast<const LabelSet*>(base)->kv;
  for (goc_int i = 0; i + 1 < n; i += 2) {
    std::string k(reinterpret_cast<const char*>(kv[i].data), static_cast<size_t>(kv[i].len));
    std::string val(reinterpret_cast<const char*>(kv[i + 1].data), static_cast<size_t>(kv[i + 1].len));
    bool found = false;
    for (auto& e : v)
      if (e.first == k) {
        e.second = val;
        found = true;
      }
    if (!found) v.emplace_back(k, val);
  }
  std::sort(v.begin(), v.end());
  std::lock_guard<std::mutex> lk(labels_mu());
  auto& m = label_sets();
  auto it = m.find(v);
  if (it != m.end()) return it->second;
  auto* ls = new LabelSet{v};
  m.emplace(v, ls);
  return ls;
}
const void* goc_prof_labels_swap(const void* ls) { return goc_rt::prof_labels_swap(ls); }
const void* goc_prof_labels_now() { return t_labels; }
}  // extern "C"

// ---- Contention, threads and wall profiles (Spec34.9.3) -------------
//
// mutex: the time threads waited for a sync.Mutex, charged to the stack
// that unlocked it; block: the time a thread blocked on a wait word
// (sync.Cond, queues, WaitGroup, RWMutex) or in thread.Join, at its own
// stack. Both record only while switched on. threads: every thread's
// stack now. wall: every thread sampled at 100 Hz, on a CPU or not.

namespace {
ContProf& mutex_prof() {
  static auto* p = new ContProf();
  return *p;
}
ContProf& block_prof() {
  static auto* p = new ContProf();
  return *p;
}

void cont_record(ContProf& p, int64_t ns, void* frame) {
  goc_rt::AllocTls& t = goc_rt::tls_alloc;
  bool was = t.in_prof;
  t.in_prof = true;
  std::vector<uintptr_t> pcs = capture_stack_from(frame);
  {
    std::lock_guard<std::mutex> lk(p.mu);
    auto& v = p.sites[pcs];
    v.first += 1;
    v.second += ns;
  }
  t.in_prof = was;
}


struct StackCount {
  std::map<std::pair<std::vector<uintptr_t>, const void*>, int64_t>* m;
};
void count_stack(void* arg, const uintptr_t* pcs, int n, const void* labels) {
  auto* sc = static_cast<StackCount*>(arg);
  std::vector<uintptr_t> v(pcs, pcs + n);
  if (!v.empty()) v[0] += 1;  // the interrupted pc, exact (see goc_prof_stop_cpu)
  (*sc->m)[{std::move(v), labels}] += 1;
}

struct WallProf {
  std::mutex mu;  // guards stacks
  std::map<std::pair<std::vector<uintptr_t>, const void*>, int64_t> stacks;
  std::atomic<bool> on{false};
  int64_t start_ns = 0;
};
WallProf& wall_prof() {
  static auto* p = new WallProf();
  return *p;
}
constexpr int kWallHz = 100;

void* wall_sampler(void*) {
  WallProf& w = wall_prof();
  while (w.on.load()) {
    struct timespec ts{0, 1000000000L / kWallHz};
    ::nanosleep(&ts, nullptr);
    if (!w.on.load()) break;
    std::lock_guard<std::mutex> lk(w.mu);
    StackCount sc{&w.stacks};
    goc_rt::trace_each_stack(&count_stack, &sc);
  }
  return nullptr;
}
}  // namespace

#include "rt_tasks_prof.inc"  // the tasks and await profiles, the execution trace

namespace goc_rt {
bool prof_mutex_on() { return mutex_prof().on.load(std::memory_order_relaxed); }
void prof_mutex_record(int64_t ns) { cont_record(mutex_prof(), ns, __builtin_frame_address(0)); }
bool prof_block_on() { return block_prof().on.load(std::memory_order_relaxed); }
void prof_block_record(int64_t ns) { cont_record(block_prof(), ns, __builtin_frame_address(0)); }
}  // namespace goc_rt

extern "C" {
void goc_prof_set_mutex(bool on) { mutex_prof().on.store(on); }
void goc_prof_set_block(bool on) { block_prof().on.store(on); }

void goc_prof_write_mutex(GocString* out) {
  std::string d = cont_encode(mutex_prof());
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(d.data()), static_cast<int64_t>(d.size()), out);
}

void goc_prof_write_block(GocString* out) {
  std::string d = cont_encode(block_prof());
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(d.data()), static_cast<int64_t>(d.size()), out);
}

void goc_prof_write_threads(GocString* out) {
  std::map<std::pair<std::vector<uintptr_t>, const void*>, int64_t> m;
  StackCount sc{&m};
  goc_rt::trace_each_stack(&count_stack, &sc);
  std::vector<PprofSample> samples;
  for (const auto& kv : m) {
    PprofSample ps;
    ps.pcs = kv.first.first;
    goc_rt::prof_labels_append(kv.first.second, &ps.labels);
    ps.values = {kv.second};
    samples.push_back(std::move(ps));
  }
  std::string d = encode_pprof({{"threads", "count"}}, samples);
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(d.data()), static_cast<int64_t>(d.size()), out);
}

// false: a wall profile is already running.
bool goc_prof_start_wall() {
  WallProf& w = wall_prof();
  if (w.on.exchange(true)) return false;
  {
    std::lock_guard<std::mutex> lk(w.mu);
    w.stacks.clear();
  }
  w.start_ns = realtime_ns();
  pthread_t th;
  pthread_attr_t at;
  pthread_attr_init(&at);
  pthread_attr_setdetachstate(&at, PTHREAD_CREATE_DETACHED);
  pthread_create(&th, &at, &wall_sampler, nullptr);
  pthread_attr_destroy(&at);
  return true;
}

void goc_prof_stop_wall(GocString* out) {
  WallProf& w = wall_prof();
  w.on.store(false);
  std::vector<PprofSample> samples;
  int64_t period = 1000000000LL / kWallHz;
  {
    std::lock_guard<std::mutex> lk(w.mu);
    for (const auto& kv : w.stacks) {
      PprofSample ps;
      ps.pcs = kv.first.first;
      goc_rt::prof_labels_append(kv.first.second, &ps.labels);
      ps.values = {kv.second, kv.second * period};
      samples.push_back(std::move(ps));
    }
    w.stacks.clear();
  }
  std::string d = encode_pprof({{"samples", "count"}, {"wall", "nanoseconds"}}, samples,
                               realtime_ns() - w.start_ns, "wall", "nanoseconds", period);
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(d.data()), static_cast<int64_t>(d.size()), out);
}
}  // extern "C"

// ---- GOCPROF (Spec34.9.5) -------------------------------------------
//
// GOCPROF=cpu=FILE,heap=FILE,allocs=FILE,duration=30s: profiles without
// changing the program, written when it ends normally (main returns,
// os.Exit) or when duration has passed. Not on a panic (Spec22.1.2).

namespace {
int64_t g_start_ns = realtime_ns();  // for GOCDEBUG=peakheap's time

struct Gocprof {
  std::string cpu, heap, allocs, mutex, block, threads, wall, tasks, await, trace;
  std::string peakheap;  // GOCDEBUG=peakheap=FILE (Spec34.9.9)
  bool rccycles = false;  // GOCDEBUG=rccycles
  int64_t duration_ns = 0;
  void* cpu_handle = nullptr;
  std::atomic<bool> done{false};
};
Gocprof& gocprof() {
  static Gocprof* g = new Gocprof();  // never destroyed: used at exit
  return *g;
}

void gocprof_write(const std::string& path, const GocString& bytes) {
  int fd = ::open(path.c_str(), O_WRONLY | O_CREAT | O_TRUNC | O_CLOEXEC, 0644);
  bool ok = fd >= 0;
  int64_t off = 0;
  while (ok && off < bytes.len) {
    ssize_t w = ::write(fd, bytes.data + off, static_cast<size_t>(bytes.len - off));
    if (w < 0 && errno == EINTR) continue;
    if (w <= 0) ok = false;
    else off += w;
  }
  int e = errno;
  if (fd >= 0 && ::close(fd) != 0 && ok) {
    ok = false;
    e = errno;
  }
  if (!ok) std::fprintf(stderr, "GOCPROF: cannot write %s: %s\n", path.c_str(), std::strerror(e));
}

// "30s", "1500ms", "2m", or plain seconds.
int64_t gocprof_duration(const std::string& v) {
  char* end = nullptr;
  double n = std::strtod(v.c_str(), &end);
  std::string unit = end ? end : "";
  double mul = 1e9;
  if (unit == "ms") mul = 1e6;
  else if (unit == "m") mul = 60e9;
  else if (unit == "h") mul = 3600e9;
  else if (unit != "s" && !unit.empty()) return -1;
  return n > 0 ? static_cast<int64_t>(n * mul) : -1;
}

void* gocprof_timer(void*) {
  int64_t ns = gocprof().duration_ns;
  struct timespec ts{static_cast<time_t>(ns / 1000000000), static_cast<long>(ns % 1000000000)};
  while (::nanosleep(&ts, &ts) != 0 && errno == EINTR) {
  }
  goc_rt::gocprof_finish();
  return nullptr;
}
}  // namespace

namespace goc_rt {

void gocprof_start() {
  if (const char* d = std::getenv("GOCDEBUG"); d && *d) {
    std::string spec = d;
    size_t i = 0;
    while (i <= spec.size()) {
      size_t j = spec.find(',', i);
      if (j == std::string::npos) j = spec.size();
      std::string item = spec.substr(i, j - i);
      i = j + 1;
      if (item == "rccycles") {
        gocprof().rccycles = true;
        g_rc_track.store(true);
        // Every allocation in the heap profile's live table: the scan
        // follows pointers into heap blocks by their sizes.
        goc_prof_set_heap_rate(1);
      } else if (item.rfind("peakheap", 0) == 0) {
        std::string path = item.size() > 9 && item[8] == '=' ? item.substr(9) : "heap-peak.pb";
        gocprof().peakheap = path;
        heap_track_peak();
      } else if (!item.empty()) {
        std::fprintf(stderr, "GOCDEBUG: unknown setting %s (peakheap, rccycles)\n", item.c_str());
      }
    }
  }
  const char* v = std::getenv("GOCPROF");
  if (!v || !*v) return;
  Gocprof& g = gocprof();
  std::string spec = v;
  size_t i = 0;
  while (i <= spec.size()) {
    size_t j = spec.find(',', i);
    if (j == std::string::npos) j = spec.size();
    std::string item = spec.substr(i, j - i);
    i = j + 1;
    if (item.empty()) continue;
    size_t eq = item.find('=');
    std::string k = item.substr(0, eq), val = eq == std::string::npos ? "" : item.substr(eq + 1);
    if (val.empty()) {
      std::fprintf(stderr, "GOCPROF: %s needs a value (%s=FILE)\n", k.c_str(), k.c_str());
    } else if (k == "cpu") {
      g.cpu = val;
    } else if (k == "heap") {
      g.heap = val;
    } else if (k == "allocs") {
      g.allocs = val;
    } else if (k == "mutex") {
      g.mutex = val;
      goc_prof_set_mutex(true);
    } else if (k == "block") {
      g.block = val;
      goc_prof_set_block(true);
    } else if (k == "threads") {
      g.threads = val;
    } else if (k == "wall") {
      g.wall = val;
    } else if (k == "tasks") {
      g.tasks = val;
    } else if (k == "await") {
      g.await = val;
      goc_prof_set_await(true);
    } else if (k == "trace") {
      g.trace = val;
      goc_prof_start_trace();
    } else if (k == "duration") {
      g.duration_ns = gocprof_duration(val);
      if (g.duration_ns < 0) {
        std::fprintf(stderr, "GOCPROF: bad duration %s (30s, 1500ms, 2m)\n", val.c_str());
        g.duration_ns = 0;
      }
    } else {
      std::fprintf(stderr, "GOCPROF: unknown profile %s (cpu, heap, allocs, mutex, block, threads, wall, tasks, await, trace, duration)\n", k.c_str());
    }
  }
  if (!g.cpu.empty()) {
    GocError err = 0;
    g.cpu_handle = goc_prof_start_cpu(&err);
    if (!g.cpu_handle) std::fprintf(stderr, "GOCPROF: cannot start the cpu profile\n");
  }
  if (!g.wall.empty() && !goc_prof_start_wall()) std::fprintf(stderr, "GOCPROF: cannot start the wall profile\n");
  if (g.duration_ns > 0) {
    pthread_t th;
    pthread_attr_t at;
    pthread_attr_init(&at);
    pthread_attr_setdetachstate(&at, PTHREAD_CREATE_DETACHED);
    pthread_create(&th, &at, &gocprof_timer, nullptr);
    pthread_attr_destroy(&at);
  }
}

void gocprof_finish() {
  Gocprof& g = gocprof();
  if (g.cpu.empty() && g.heap.empty() && g.allocs.empty() && g.mutex.empty() && g.block.empty() &&
      g.threads.empty() && g.wall.empty() && g.tasks.empty() && g.await.empty() && g.trace.empty() &&
      g.peakheap.empty() && !g.rccycles)
    return;
  if (g.done.exchange(true)) return;
  if (g.cpu_handle) {
    GocString b{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
    if (goc_prof_stop_cpu(g.cpu_handle, &b) == 0) gocprof_write(g.cpu, b);
    goc_str_release(&b);
  }
  if (!g.heap.empty() || !g.allocs.empty()) {
    // One profile holds both: allocs is the same data read for its
    // alloc_* values (pprof -sample_index).
    GocString b{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
    goc_prof_write_heap(&b);
    if (!g.heap.empty()) gocprof_write(g.heap, b);
    if (!g.allocs.empty()) gocprof_write(g.allocs, b);
    goc_str_release(&b);
  }
  struct Kind {
    const std::string* path;
    void (*write)(GocString*);
  };
  const Kind kinds[] = {{&g.mutex, &goc_prof_write_mutex},
                        {&g.block, &goc_prof_write_block},
                        {&g.threads, &goc_prof_write_threads},
                        {&g.wall, &goc_prof_stop_wall},
                        {&g.tasks, &goc_prof_write_tasks},
                        {&g.await, &goc_prof_write_await},
                        {&g.trace, &goc_prof_stop_trace}};
  for (const Kind& k : kinds) {
    if (k.path->empty()) continue;
    GocString b{nullptr, reinterpret_cast<const uint8_t*>(""), 0};
    k.write(&b);
    gocprof_write(*k.path, b);
    goc_str_release(&b);
  }
  if (g.rccycles) rc_report_cycles();
  if (!g.peakheap.empty()) {
    double total = 0;
    int64_t when = 0;
    std::string d = heap_peak_profile(&total, &when);
    GocString b{nullptr, reinterpret_cast<const uint8_t*>(d.data()), static_cast<goc_int>(d.size())};
    gocprof_write(g.peakheap, b);
    std::fprintf(stderr, "GOCDEBUG=peakheap: about %.1f MiB in use at the peak (sampled), %.3f s after start; written to %s\n",
                 total / (1024.0 * 1024.0), when > 0 ? static_cast<double>(when - g_start_ns) / 1e9 : 0.0,
                 g.peakheap.c_str());
  }
}

}  // namespace goc_rt

#endif  // __wasi__
