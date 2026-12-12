// Runtime support for async functions (Spec27): compiler-lowered
// coroutines (LLVM's switched-resume lowering), driven by std/future.
//
//   - goc_coro_alloc / goc_coro_free: where frames live. A frame is
//     allocated once per task (and once per await of a callee whose frame
//     is not elided); a per-thread free list by size class makes the
//     common sizes cheap. A frame is freed on the thread that allocated it
//     (34 AO10: a started task never changes threads); a block freed on
//     another thread just goes to that thread's list.
//   - goc_coro_resume / destroy / done: the coroutine operations on a
//     handle, as clang's builtins do them (the frame's layout stays
//     LLVM's business).
//   - goc_future_cx_swap: the Context of the task being polled, which the
//     generated code passes to leaves (34 AO9).

#include "goc_rt.h"

#include <cstdint>
#include <cstdlib>
#include <cstring>

namespace {

constexpr int64_t kHeader = 16;       // size class, then padding
constexpr int64_t kStep = 64;         // classes 64, 128, ..., kMaxPooled
constexpr int64_t kMaxPooled = 4096;
constexpr int kClasses = kMaxPooled / kStep;
constexpr int kMaxCached = 256;       // blocks kept per class

struct FreeList {
  void* head[kClasses] = {};
  int count[kClasses] = {};
};

thread_local FreeList tl_free;
thread_local void* tl_cx = nullptr;

}  // namespace

extern "C" {

void* goc_coro_alloc(int64_t size) {
  int64_t total = size + kHeader;
  if (total <= kMaxPooled) {
    int cls = static_cast<int>((total + kStep - 1) / kStep) - 1;
    void* b = tl_free.head[cls];
    if (b != nullptr) {
      tl_free.head[cls] = *static_cast<void**>(b);
      tl_free.count[cls]--;
    } else {
      b = std::malloc(static_cast<size_t>((cls + 1) * kStep));
      if (b == nullptr) std::abort();
    }
    *static_cast<int64_t*>(b) = cls;
    return static_cast<char*>(b) + kHeader;
  }
  void* b = std::malloc(static_cast<size_t>(total));
  if (b == nullptr) std::abort();
  *static_cast<int64_t*>(b) = -1;
  return static_cast<char*>(b) + kHeader;
}

void goc_coro_free(void* p) {
  if (p == nullptr) return;
  void* b = static_cast<char*>(p) - kHeader;
  int64_t cls = *static_cast<int64_t*>(b);
  if (cls >= 0 && cls < kClasses && tl_free.count[cls] < kMaxCached) {
    *static_cast<void**>(b) = tl_free.head[cls];
    tl_free.head[cls] = b;
    tl_free.count[cls]++;
    return;
  }
  std::free(b);
}

void goc_coro_resume(void* h) { __builtin_coro_resume(h); }

void goc_coro_destroy(void* h) { __builtin_coro_destroy(h); }

bool goc_coro_done(void* h) { return __builtin_coro_done(h); }

void* goc_future_cx_get(void) { return tl_cx; }

void* goc_future_cx_swap(void* cx) {
  void* prev = tl_cx;
  tl_cx = cx;
  return prev;
}

// The result slot of a task (future.New): plain memory, the size of the
// task's result type (at least one byte).
void* goc_coro_slot_alloc(int64_t size) {
  void* p = std::calloc(1, static_cast<size_t>(size > 0 ? size : 1));
  if (p == nullptr) std::abort();
  return p;
}

void goc_coro_slot_free(void* p) { std::free(p); }

}  // extern "C"
