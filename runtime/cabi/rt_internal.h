#ifndef GOC_CABI_RT_INTERNAL_H
#define GOC_CABI_RT_INTERNAL_H

#include "goc_rt.h"

#include <atomic>
#include <ctime>
#include <cstdint>
#include <mutex>
#include <string>
#include <vector>

// WebAssembly (docs/spec 33 2.3): WASI 0.1 has no sockets (wasi-libc's
// socket API is WASI 0.2's wasi:sockets); neither has processes or threads.
#if defined(__wasi__) && !defined(__wasip2__)
#define GOC_RT_NO_SOCKETS 1
#endif

namespace goc_rt {

// Guards process-wide `environ` against concurrent `os.Setenv` and `os/exec`.
std::mutex& environ_mutex();
// getenv under environ_mutex(), copied out; `found` tells "" from unset.
std::string getenv_copy(const char* key, bool* found = nullptr);

// ---- Allocation accounting and heap sampling ----------------------------
//
// goc_alloc and goc_free run for every heap object, so what they do besides
// malloc and free is kept to one thread-local lookup (a call on macOS), a
// few loads and stores on this thread's own counts, and a compare:
//
//   - Counts are per thread, plain stores (one writer), summed on read.
//   - One countdown of bytes per thread: goc_alloc subtracts the size and
//     calls alloc_slow once it reaches zero. alloc_slow draws the next
//     heap-profile sample point (Poisson, mean g_heap_rate) and adds the
//     finished countdown to the thread's byte count, so the bytes cost
//     nothing per allocation.
//   - A sampled object comes from a reserved address range (g_samp), so
//     goc_free knows a sampled object by its address alone and an unsampled
//     free touches no profiler state.
// Not alignas(64): it is a thread_local, and Darwin's TLV gives each
// thread's variables a malloc'd block (16-byte aligned), so an over-aligned
// type would be bound at an address its alignment forbids (UBSan reports
// it). Each thread's block is its own allocation, apart from the others'.
namespace small {
struct Heap;
}
struct AllocTls {
  small::Heap* heap;            // this thread's small-object heap (rt_alloc.inc), or null
  std::atomic<int64_t> allocs;  // goc_alloc calls; this thread writes
  std::atomic<int64_t> frees;   // goc_free calls; this thread writes
  std::atomic<int64_t> left;    // bytes until alloc_slow
  std::atomic<int64_t> span;    // what `left` counted down from
  std::atomic<int64_t> bytes;   // bytes of finished countdowns
  uint64_t rng;                 // sample draws (seeded when listed)
  AllocTls* next;               // the registry's list (its mutex)
  uint8_t state;                // kAllocNew, kAllocListed or kAllocGone
  bool sampling;                // the countdown ends at a sample point
  bool in_prof;                 // inside the profiler: no samples
};
enum : uint8_t {
  kAllocNew = 0,     // not in the registry yet (the first alloc_slow lists it)
  kAllocListed = 1,  // counted by the readers
  kAllocGone = 2,    // the thread is exiting: counts go to the totals
};
// Constant-initialized and trivially destructible, so an access needs no
// guard; left starts at 0, so a thread's first goc_alloc lists it.
extern thread_local AllocTls tls_alloc;

// The reserved range sampled objects come from (rt_prof.cpp); lo and len
// are set once, before the first object in it exists. `outside` counts
// sampled objects that had to come from malloc (range full or not
// reserved, sanitizer builds): goc_free asks the profiler about every
// pointer while there are any.
struct alignas(64) SampRange {
  std::atomic<uintptr_t> lo;
  std::atomic<uintptr_t> len;
  std::atomic<int64_t> outside;
};
extern SampRange g_samp;

// goc_alloc's countdown reached zero: account, draw the next countdown, and
// allocate (from the sampled range when this allocation is a sample).
// fp is goc_alloc's frame, where a sample's stack starts. nullptr when out
// of memory.
void* alloc_slow(size_t size, size_t align, void* fp);
// goc_free of a pointer in g_samp's range, or of any pointer while
// g_samp.outside > 0: retires the sample. True if the pointer was
// released here (it came from the range), false if the caller frees it.
bool prof_free_sampled(void* p);
// Per-thread counts (rt_core.cpp). alloc_list_thread puts a kAllocNew
// thread in the registry (and seeds its rng). alloc_set_countdown adds the
// finished countdown to t's bytes and starts the next, of `next` bytes;
// for an exiting thread it moves the counts to the totals instead.
void alloc_list_thread(AllocTls& t);
void alloc_set_countdown(AllocTls& t, int64_t next);
// goc_free on a thread that is not kAllocListed.
void alloc_count_slow(AllocTls& t);
// Calls alloc_thread_exit when this thread exits (rt_prof.cpp: a
// thread_local with a destructor makes every thread_local access in its
// file check an initialization guard, which goc_alloc's file must not pay).
void alloc_watch_thread_exit();
void alloc_thread_exit();
// This thread, asleep for kIdleNs, gives its empty pages back to the system
// (rt_alloc.inc). A second, so that a thread between two jobs keeps them:
// with 100 ms, a database asked something every 150 ms spent 3 to 6% more
// instructions on it.
void alloc_idle();
// How long this thread, about to sleep, has to before it is idle; -1 when it
// has given its pages back already. Counted from when it last allocated or
// freed: a wake-up meant for another wait (they share buckets), or one to look
// at a clock, does not start it anew.
int64_t alloc_idle_in(int64_t now);
constexpr int64_t kIdleNs = 1000 * 1000 * 1000;
// Restarts this thread's countdown (the rate changed).
void alloc_restart_countdown();
// A thread the runtime runs goc code on (registered for the per-thread
// CPU profile timers on Linux; idempotent).
void prof_thread_started();

// Thread hooks (rt_thread.cpp) called by rt_prof.cpp.
void thread_touch_tls();
// Whether this thread's thread_locals exist (safe for a signal handler to
// read them). Async-signal-safe.
bool thread_known();
// This thread's stack, if known (the main thread and the threads the
// runtime started).
bool thread_stack_bounds(const char** out_lo, const char** out_hi);

// Tracebacks (rt_trace.cpp, Spec34). All async-signal-safe: no
// allocation, no locks.
struct SymInfo {
  const char* name;      // link name, nullptr if the image has none for pc
  uintptr_t start;       // the symbol's address
  const char* image;     // the image's path
  uintptr_t image_base;  // start of the image's text
  uintptr_t image_end;   // end of the image's text
  bool main_image;       // the executable itself (not a shared library)
};
bool sym_lookup(uintptr_t pc, SymInfo* out);
// The location table goc.pcln (Spec34.2): the frames at code
// address pc (a call's address, not its return address), innermost first,
// at most max; 0 when the table does not cover pc. *func_start: the address
// of the function pc lies in.
struct PclnFrame {
  const char* name;  // goc spelling, as the compiler wrote it
  const char* file;  // display path, "" if unknown
  uint32_t line;     // 0 if unknown
  uint32_t col;
};
int pcln_frames(uintptr_t pc, PclnFrame* out, int max, uintptr_t* func_start);
// Whether the executable carries the table. With it, goc_main is never
// inlined into the C main (codegen marks it noinline), so a pc in the C
// main is the runtime's entry, not the user's main.main.
bool pcln_present();
// Threads (Spec34.8): a runtime thread's end; its number (main is 1);
// the Mutex it waits for (8.3); a Mutex's holder, by thread number (0:
// none); the snapshot to fd; each thread's stack for a profile.
void trace_thread_exiting();
uint64_t trace_thread_num();
void trace_wait_begin(const void* mu);
void trace_wait_end();
uint64_t mutex_holder_num(const void* mu);
const goc_caller_loc* mutex_site(const void* mu);
void trace_write_threads(std::string* out);
void trace_each_stack(void (*f)(void*, const uintptr_t*, int, const void*), void* arg);
// Every task's await chain, innermost first (the tasks profile, 9.3).
void trace_each_task(void (*f)(void*, const goc_caller_loc* const*, int, const void*), void* arg);
// The await profile (9.3): a suspension of ns at the chain of await sites.
bool prof_await_on();
void prof_await_record(const goc_caller_loc* const* chain, int n, int64_t ns);
// The execution trace (9.8). kind: 1 poll, 2 wait, 3 spawn, 4 Mutex wait,
// 5 block, 6 task end, 7 I/O wait, 8 system call; a, b: task and loop
// (7: events); l1, l2: locations (8: l1->func names the call).
extern std::atomic<bool> g_exectrace_on;
inline bool exectrace_on() { return g_exectrace_on.load(std::memory_order_relaxed); }
void exectrace_event(int kind, int64_t t0, int64_t t1, int64_t a, int64_t b, const goc_caller_loc* l1, const goc_caller_loc* l2);
inline int64_t trace_now_ns() {
  struct timespec ts;
  ::clock_gettime(CLOCK_MONOTONIC, &ts);
  return static_cast<int64_t>(ts.tv_sec) * 1000000000 + ts.tv_nsec;
}
// A system call that may block, traced from here to the end of the scope
// (kind 8; l1 names it). Not tracing: one load of the flag.
struct TraceSyscall {
  const goc_caller_loc* what;
  int64_t t0;
  explicit TraceSyscall(const goc_caller_loc* w) : what(w), t0(exectrace_on() ? trace_now_ns() : 0) {}
  ~TraceSyscall() {
    if (t0 != 0) exectrace_event(8, t0, trace_now_ns(), 0, 0, what, nullptr);
  }
  TraceSyscall(const TraceSyscall&) = delete;
  TraceSyscall& operator=(const TraceSyscall&) = delete;
};
// Labels (Spec34.9.6): this thread's set (read in signal handlers: no
// allocation), swapping it, and a set's pairs.
const void* prof_labels_now();
const void* prof_labels_swap(const void* ls);
void prof_labels_append(const void* ls, std::vector<std::pair<std::string, std::string>>* out);
// The mutex profile (Spec34.9.3): whether it records, and a wait of ns
// charged to the calling (unlocking) stack.
bool prof_mutex_on();
void prof_mutex_record(int64_t ns);
// The block profile (9.3): a wait of ns at the calling stack.
bool prof_block_on();
void prof_block_record(int64_t ns);
// GOCDEBUG=rccycles (Spec34.9.9): live shared.Ptr blocks, their payloads and
// where they were made; at exit the ones that reach each other in a cycle.
extern std::atomic<bool> g_rc_track;
void rc_track_new(const void* block, const void* payload, int64_t size, void* frame);
void rc_track_free(const void* block);
bool rc_has_weak(const void* block);
// GOCPROF (Spec34.9.5): started with the program, written when it ends.
void gocprof_start();
void gocprof_finish();
// The goc spelling of a link name (goc_main__Point_at -> main.Point.at).
size_t sym_display_name(const char* link, char* out, size_t cap);
// False when another thread is already reporting a panic or crash.
bool trace_begin_dying();
// The current thread was started by thread.Spawn at site (Spec34.4.3).
void trace_set_spawn_site(const goc_caller_loc* site);
// Ends the process for a panic (spec 22 1.2): standard output, the report
// (message and stack, GOCTRACEBACK), _exit(2).
[[noreturn]] void die_panic(const uint8_t* msg, int64_t len);
// Formats the current thread's stack trace starting from fp into out.
void trace_write_stack(std::string* out, uintptr_t fp);
// If a runtime.Catch boundary is active on this thread, raises a panic
// exception carrying msg, wrapped error, and the stack trace; otherwise
// returns so the caller proceeds to die_panic. Double panic during unwind
// always terminates via die_panic.
void unwind_try_raise(const uint8_t* msg, int64_t len, GocError wrapped, uintptr_t fp);
// A thread the runtime runs goc code on: its alternate signal stack.
void trace_thread_started();

// Go's float formatting: verb e/f/g/v, prec < 0 for the shortest digits
// that read back as v at `bits` (32 or 64) precision.
std::string format_float(double v, char verb, int prec, int bits);

// Heap profile sampling rate (bytes; <= 0 is off).
extern std::atomic<int64_t> g_heap_rate;

}  // namespace goc_rt

// The execution trace: the enclosing scope is a system call NAME (9.8).
#define GOC_TRACE_SYSCALL(NAME) \
  static const goc_caller_loc goc_sc_loc{"", NAME, 0, 0}; \
  goc_rt::TraceSyscall goc_sc_trace { &goc_sc_loc }

#endif  // GOC_CABI_RT_INTERNAL_H
