// The small-object allocator behind goc_alloc and goc_free (included by
// rt_core.cpp, so its fast paths inline into them).
//
// libc malloc and free cost 15-20 ns a pair on macOS; a goc program frees
// every object it allocates (no GC), so a string built from bytes paid
// that on every conversion. Objects up to kSmallMax bytes with alignment up
// to 16 come from here instead:
//
//   - One reserved address range (PROT_NONE until used), split into pages
//     of kPage bytes. A page holds objects of one size class; its header
//     (Page) sits at its start, so goc_free finds it by masking the address,
//     and tells a small object from any other by the range alone.
//   - Each thread allocates from its own Heap: per class a current page and
//     a list of pages with room. Allocating and freeing on the owning
//     thread touch only that thread's data: no locks, no atomics.
//   - A free from another thread pushes the object onto its page's atomic
//     list (thread_free). The push that makes that list non-empty also
//     pushes the page onto its heap's atomic list (remote_pages), and the
//     owner takes those objects back when it runs out of room. A page is
//     on that list at most once: it gets there only by that first push,
//     and its owner reads its link before emptying thread_free.
//   - A page's used count includes objects freed remotely and not yet
//     taken back, so a page with used == 0 has no frees on their way: it
//     goes back to the global pool, which keeps kRetain bytes resident and
//     gives the rest of the pages back to the system.
//   - A heap outlives its thread: at exit it gives up its empty pages and
//     goes to a pool with the others (frees from other threads keep arriving
//     on its lists), and the next new thread takes it over.
//   - A thread keeps a page for every size class it has used, most of them
//     empty once its work is done. One that goes to sleep gives them back to
//     the system itself (idle, from goc_futex_wait and the thread pool), so
//     that what a program holds follows its live objects and not its number
//     of threads; only its owner may touch a heap.
//   - What sleeps gives back more than empty pages: of a page with a few
//     live objects, the system pages (spans) that hold none of them
//     (page_punch). Their objects leave the free list, and come back, a span
//     at a time, when the rest of the page is used up (page_fill).
//   - release() gives back what is only kept to be quick: the calling
//     thread's empty pages and spans, those of exited threads, and the
//     kRetain bytes.
//
// AddressSanitizer builds check the objects malloc returns, so they keep
// malloc (ThreadSanitizer builds use this allocator: it checks its atomics
// and owner-only data); so do 32-bit and WebAssembly targets, and runs with GOC_SMALLALLOC=0 in
// the environment (for comparisons).

#if defined(__wasi__) || UINTPTR_MAX <= 0xffffffffu
#define GOC_NO_SMALL_ALLOC 1
#elif defined(__SANITIZE_ADDRESS__)
#define GOC_NO_SMALL_ALLOC 1
#elif defined(__has_feature)
#if __has_feature(address_sanitizer) || __has_feature(memory_sanitizer)
#define GOC_NO_SMALL_ALLOC 1
#endif
#endif

#if !defined(GOC_NO_SMALL_ALLOC)
#include <sys/mman.h>
#endif

namespace goc_rt {
namespace small {

constexpr uintptr_t kPage = 64 * 1024;
constexpr size_t kHeader = 128;  // Page fits; a multiple of 16 keeps objects 16-aligned
constexpr size_t kSmallMax = 4096;
// 16-byte steps up to 256, then 8 classes per doubling up to kSmallMax.
constexpr int kClasses = 16 + 8 * 4;
constexpr size_t kRetain = 32u << 20;  // free pages kept resident

inline int size_class(size_t n) {
  if (n <= 16) return 0;
  if (n <= 256) return static_cast<int>((n + 15) >> 4) - 1;
  size_t m = n - 1;
  int e = 63 - __builtin_clzll(static_cast<unsigned long long>(m));
  return 16 + (e - 8) * 8 + static_cast<int>((m - (size_t{1} << e)) >> (e - 3));
}
inline size_t class_size(int c) {
  if (c < 16) return static_cast<size_t>(c + 1) * 16;
  int e = 8 + (c - 16) / 8;
  int k = (c - 16) % 8;
  return (size_t{1} << e) + static_cast<size_t>(k + 1) * (size_t{1} << (e - 3));
}

struct Heap;

enum : uint8_t { kPageCur = 0, kPageAvail = 1, kPageFull = 2, kPageFree = 3 };

struct Page {
  void* free;                       // owner: objects to hand out
  char* bump;                       // owner: not yet handed out, up to end
  char* end;
  uint32_t used;                    // owner: handed out, not taken back
  uint32_t size;                    // object size
  std::atomic<Heap*> heap;          // owner; set when the page is assigned
  std::atomic<void*> thread_free;   // frees from other threads
  std::atomic<Page*> remote_next;   // on the heap's remote_pages list
  Page* prev;                       // owner: the class's avail list
  Page* next;                       // owner: avail list, or the global pool
  uint8_t cls;
  uint8_t state;
  uint16_t holes;                   // owner: bit s: span s was given back (page_punch)
  uint32_t seen_used;               // owner: used, free and bump when page_punch
  void* seen_free;                  //   last looked at the page
  char* seen_bump;
};
static_assert(sizeof(Page) <= kHeader, "page header");
static_assert(kPage / 4096 <= 16, "a bit of holes for each span");

struct Heap {
  Page* cur[kClasses];
  Page* avail[kClasses];
  std::atomic<Page*> remote_pages;
  Heap* pool_next;
};

// A page with no room: the fast paths fall through to the slow ones.
// Never written (bump == end, free null).
alignas(64) inline Page g_empty_page{nullptr, nullptr, nullptr, 0, 0, {nullptr}, {nullptr},
                                     {nullptr}, nullptr, nullptr, 0, kPageFull, 0, 0, nullptr, nullptr};

struct Global {
  std::mutex mu;
  uintptr_t lo = 0, hi = 0;   // the reserved range
  uintptr_t bump = 0;         // [lo, bump) handed out as pages
  uintptr_t committed = 0;    // [lo, committed) readable and writable
  std::vector<uintptr_t> resident;  // free pages still resident (at most kRetain bytes)
  std::vector<uintptr_t> released;  // free pages given back to the system
  Heap* heaps = nullptr;      // heaps of exited threads
  bool tried = false;
  bool off = false;
};
inline Global& global() {
  static auto* g = new Global();
  return *g;
}
// goc_free's range check reads these without the lock; they are set once.
alignas(64) inline std::atomic<uintptr_t> g_lo{0};
inline std::atomic<uintptr_t> g_len{0};

inline bool contains(const void* p) {
  return reinterpret_cast<uintptr_t>(p) - g_lo.load(std::memory_order_relaxed) <
         g_len.load(std::memory_order_relaxed);
}
inline Page* page_of(const void* p) {
  return reinterpret_cast<Page*>(reinterpret_cast<uintptr_t>(p) & ~(kPage - 1));
}

#if defined(GOC_NO_SMALL_ALLOC)

inline Heap* heap_acquire() { return nullptr; }
inline void heap_release(Heap*) {}
inline void* alloc_slow(Heap*, int) { return nullptr; }
inline void free_slow(Heap*, Page*) {}
inline void free_remote(Page*, void*) {}
inline size_t release(Heap*) { return 0; }
inline void idle(Heap*) {}

#else

// Under g.mu.
inline bool reserve(Global& g) {
  g.tried = true;
  if (getenv_copy("GOC_SMALLALLOC") == "0") {
    g.off = true;
    return false;
  }
  for (size_t want = size_t{64} << 30; want >= (size_t{256} << 20); want /= 4) {
    void* p = ::mmap(nullptr, want + kPage, PROT_NONE, MAP_PRIVATE | MAP_ANON | MAP_NORESERVE, -1, 0);
    if (p == MAP_FAILED) continue;
    uintptr_t a = (reinterpret_cast<uintptr_t>(p) + kPage - 1) & ~(kPage - 1);
    g.lo = g.bump = g.committed = a;
    g.hi = a + want;
    g_lo.store(a, std::memory_order_release);
    g_len.store(want, std::memory_order_release);
    return true;
  }
  g.off = true;
  return false;
}

// Gives a free page's memory back to the system; it comes back zeroed and
// still readable and writable.
inline void release_pages(uintptr_t a, size_t len) {
#if defined(__APPLE__)
  ::mmap(reinterpret_cast<void*>(a), len, PROT_READ | PROT_WRITE,
         MAP_PRIVATE | MAP_ANON | MAP_FIXED, -1, 0);
#else
  ::madvise(reinterpret_cast<void*>(a), len, MADV_DONTNEED);
#endif
}

// A page for class c owned by h: from the pool, else new address space.
// nullptr when the range is full (the caller uses malloc).
inline Page* page_new(Heap* h, int c) {
  Global& g = global();
  Page* pg = nullptr;
  {
    std::lock_guard<std::mutex> lk(g.mu);
    if (!g.resident.empty()) {
      pg = reinterpret_cast<Page*>(g.resident.back());
      g.resident.pop_back();
    } else if (!g.released.empty()) {
      pg = reinterpret_cast<Page*>(g.released.back());
      g.released.pop_back();
    } else {
      if (g.hi - g.bump < kPage) return nullptr;
      if (g.bump + kPage > g.committed) {
        uintptr_t c2 = g.committed + (uintptr_t{4} << 20);
        if (c2 > g.hi) c2 = g.hi;
        if (::mprotect(reinterpret_cast<void*>(g.committed), c2 - g.committed, PROT_READ | PROT_WRITE) != 0) {
          return nullptr;
        }
        g.committed = c2;
      }
      pg = reinterpret_cast<Page*>(g.bump);
      g.bump += kPage;
    }
  }
  size_t sz = class_size(c);
  char* base = reinterpret_cast<char*>(pg) + kHeader;
  pg->free = nullptr;
  pg->bump = base;
  pg->end = base + ((kPage - kHeader) / sz) * sz;
  pg->used = 0;
  pg->size = static_cast<uint32_t>(sz);
  pg->thread_free.store(nullptr, std::memory_order_relaxed);
  pg->remote_next.store(nullptr, std::memory_order_relaxed);
  pg->prev = pg->next = nullptr;
  pg->cls = static_cast<uint8_t>(c);
  pg->state = kPageCur;
  pg->holes = 0;
  pg->seen_used = 0;
  pg->seen_free = nullptr;
  pg->seen_bump = nullptr;
  pg->heap.store(h, std::memory_order_release);
  return pg;
}

// Returns an empty page (used == 0, on no list) to the pool.
inline void page_retire(Page* pg) {
  Global& g = global();
  pg->state = kPageFree;
  pg->heap.store(nullptr, std::memory_order_relaxed);
  uintptr_t a = reinterpret_cast<uintptr_t>(pg);
  std::lock_guard<std::mutex> lk(g.mu);
  if ((g.resident.size() + 1) * kPage <= kRetain) {
    g.resident.push_back(a);
    return;
  }
  // The header is rewritten when the page is used again.
  release_pages(a, kPage);
  g.released.push_back(a);
}

inline void avail_push(Heap* h, Page* pg) {
  pg->state = kPageAvail;
  pg->prev = nullptr;
  pg->next = h->avail[pg->cls];
  if (pg->next) pg->next->prev = pg;
  h->avail[pg->cls] = pg;
}
inline void avail_unlink(Heap* h, Page* pg) {
  if (pg->prev) {
    pg->prev->next = pg->next;
  } else {
    h->avail[pg->cls] = pg->next;
  }
  if (pg->next) pg->next->prev = pg->prev;
  pg->prev = pg->next = nullptr;
}

// After objects came back to pg (its free list is not empty): a full page
// has room again, an empty one that is not current goes to the pool.
inline void page_returned(Heap* h, Page* pg) {
  if (pg->state == kPageFull) {
    avail_push(h, pg);
  }
  if (pg->used == 0 && pg->state == kPageAvail) {
    avail_unlink(h, pg);
    page_retire(pg);
  }
}

// Takes back the objects other threads freed into h's pages.
inline void drain_remote(Heap* h) {
  Page* pg = h->remote_pages.exchange(nullptr, std::memory_order_acquire);
  while (pg) {
    // The link first: once thread_free is emptied, the page can be pushed
    // onto the list again.
    Page* next = pg->remote_next.load(std::memory_order_relaxed);
    void* list = pg->thread_free.exchange(nullptr, std::memory_order_acquire);
    uint32_t n = 0;
    void* last = nullptr;
    for (void* b = list; b; b = *static_cast<void**>(b)) {
      last = b;
      n++;
    }
    if (last) {
      *static_cast<void**>(last) = pg->free;
      pg->free = list;
      pg->used -= n;
      page_returned(h, pg);
    }
    pg = next;
  }
}

// The size of a system page, which is what can be given back.
inline uintptr_t span_size() {
  static const uintptr_t n = [] {
    long v = ::sysconf(_SC_PAGESIZE);
    return v >= 4096 ? static_cast<uintptr_t>(v) : uintptr_t{4096};
  }();
  return n;
}

// Gives back the spans of pg that hold no live object, and returns how many
// bytes that is. By pg's owner, on a slow path: it walks the free list.
//
// Free objects are of three kinds: on the free list, not handed out yet (from
// bump on), and in a hole (they touch a span given back, so their links
// cannot be kept in them). No object touches two holes with a live span
// between them: none is larger than a span.
inline size_t page_punch(Page* pg) {
  if (pg->used == pg->seen_used && pg->free == pg->seen_free && pg->bump == pg->seen_bump) return 0;
  const uintptr_t span = span_size();
  const uintptr_t a = reinterpret_cast<uintptr_t>(pg);
  const uintptr_t base = a + kHeader;
  const size_t sz = pg->size;
  size_t n = (reinterpret_cast<uintptr_t>(pg->bump) - base) / sz;  // handed out once
  size_t given = 0;
  if (span < kPage && kPage - pg->used * sz >= span) {
    uint64_t avail[(kPage - kHeader) / 16 / 64 + 1] = {};
    auto is_free = [&](size_t i) { return (avail[i / 64] >> (i % 64) & 1) != 0; };
    auto set_free = [&](size_t i) { avail[i / 64] |= uint64_t{1} << (i % 64); };
    // The spans object i touches, as bits.
    auto spans = [&](size_t i) {
      unsigned lo = static_cast<unsigned>((kHeader + i * sz) / span);
      unsigned hi = static_cast<unsigned>((kHeader + i * sz + sz - 1) / span);
      return (1u << lo) | (1u << hi);
    };
    for (void* b = pg->free; b; b = *static_cast<void**>(b)) {
      set_free((reinterpret_cast<uintptr_t>(b) - base) / sz);
    }
    if (pg->holes) {
      for (size_t i = 0; i < n; i++) {
        if (spans(i) & pg->holes) set_free(i);
      }
    }
    // Free objects at the end count as not handed out.
    while (n > 0 && is_free(n - 1)) n--;
    unsigned live = 1;  // the header's span
    for (size_t i = 0; i < n; i++) {
      if (!is_free(i)) live |= spans(i);
    }
    const unsigned last = static_cast<unsigned>((kHeader + n * sz - 1) / span);
    const unsigned holes = ~live & ((2u << last) - 1);
    // The free list anew, in the order of the addresses.
    void* list = nullptr;
    for (size_t i = n; i-- > 0;) {
      if (is_free(i) && (spans(i) & holes) == 0) {
        void* b = reinterpret_cast<void*>(base + i * sz);
        *static_cast<void**>(b) = list;
        list = b;
      }
    }
    pg->free = list;
    pg->bump = reinterpret_cast<char*>(base + n * sz);
    unsigned give = holes & ~unsigned{pg->holes};
    pg->holes = static_cast<uint16_t>(holes);
    for (unsigned s = 0; give >> s;) {
      if ((give >> s & 1) == 0) {
        s++;
        continue;
      }
      unsigned e = s + 1;
      while (give >> e & 1) e++;
      release_pages(a + s * span, (e - s) * span);
      given += (e - s) * span;
      s = e;
    }
    // What was not handed out lies after the last live object.
    if (uintptr_t tail = a + (last + 1) * span; tail < a + kPage) {
      release_pages(tail, a + kPage - tail);
      given += a + kPage - tail;
    }
  }
  pg->seen_used = pg->used;
  pg->seen_free = pg->free;
  pg->seen_bump = pg->bump;
  return given;
}

// Puts the objects of a hole of pg back on its (empty) free list; false if
// there is no hole. An object that reaches into the next span is that
// span's while it is a hole too.
inline bool page_fill(Page* pg) {
  const uintptr_t span = span_size();
  while (pg->holes != 0 && pg->free == nullptr) {
    const unsigned s = static_cast<unsigned>(__builtin_ctz(pg->holes));
    pg->holes = static_cast<uint16_t>(pg->holes & (pg->holes - 1));
    const size_t sz = pg->size;
    const uintptr_t base = reinterpret_cast<uintptr_t>(pg) + kHeader;
    const uintptr_t from = reinterpret_cast<uintptr_t>(pg) + s * span, to = from + span;
    const uintptr_t end = reinterpret_cast<uintptr_t>(pg->bump);
    const bool next = (pg->holes >> (s + 1) & 1) != 0;
    void** tail = &pg->free;
    for (uintptr_t b = base + (from - base) / sz * sz; b < to && b < end; b += sz) {
      if (next && b + sz > to) break;
      *tail = reinterpret_cast<void*>(b);
      tail = reinterpret_cast<void**>(b);
    }
    *tail = nullptr;
  }
  return pg->free != nullptr;
}

// page_punch for every page of h that has room.
inline size_t heap_punch(Heap* h) {
  size_t given = 0;
  for (int c = 0; c < kClasses; c++) {
    if (h->cur[c] != &g_empty_page) given += page_punch(h->cur[c]);
    for (Page* pg = h->avail[c]; pg; pg = pg->next) given += page_punch(pg);
  }
  return given;
}

// h's current page for class c has no room.
inline void* alloc_slow(Heap* h, int c) {
  drain_remote(h);
  Page* pg = h->cur[c];
  if (pg->free == nullptr && pg->bump == pg->end && !page_fill(pg)) {
    if (pg != &g_empty_page) pg->state = kPageFull;
    Page* next = h->avail[c];
    if (next) {
      avail_unlink(h, next);
    } else {
      next = page_new(h, c);
      if (next == nullptr) {
        h->cur[c] = &g_empty_page;
        return nullptr;
      }
    }
    next->state = kPageCur;
    h->cur[c] = next;
    pg = next;
    if (pg->free == nullptr && pg->bump == pg->end) page_fill(pg);
  }
  void* b = pg->free;
  if (b) {
    pg->free = *static_cast<void**>(b);
  } else {
    b = pg->bump;
    pg->bump += pg->size;
  }
  pg->used++;
  return b;
}

// After a local free made pg's free list non-empty.
inline void free_slow(Heap* h, Page* pg) { page_returned(h, pg); }

// A free from a thread that does not own pg.
inline void free_remote(Page* pg, void* b) {
  void* head = pg->thread_free.load(std::memory_order_relaxed);
  do {
    *static_cast<void**>(b) = head;
  } while (!pg->thread_free.compare_exchange_weak(head, b, std::memory_order_release,
                                                  std::memory_order_relaxed));
  if (head != nullptr) return;
  // The first: the owner learns of the page through its heap's list. The
  // heap outlives every thread (pooled), so it is safe to push to.
  Heap* h = pg->heap.load(std::memory_order_acquire);
  Page* top = h->remote_pages.load(std::memory_order_relaxed);
  do {
    pg->remote_next.store(top, std::memory_order_relaxed);
  } while (!h->remote_pages.compare_exchange_weak(top, pg, std::memory_order_release,
                                                  std::memory_order_relaxed));
}

// Gives n free pages, which are on no list, back to the system.
inline void release_all(uintptr_t* pages, size_t n) {
  if (n == 0) return;
  // Neighbours in one call; outside the lock, as no one else has them.
  std::sort(pages, pages + n);
  for (size_t i = 0; i < n;) {
    size_t j = i + 1;
    while (j < n && pages[j] == pages[j - 1] + kPage) j++;
    release_pages(pages[i], (j - i) * kPage);
    i = j;
  }
  Global& g = global();
  std::lock_guard<std::mutex> lk(g.mu);
  g.released.insert(g.released.end(), pages, pages + n);
}

// Takes back what other threads freed and takes h's empty current pages off
// it (page_returned retires the others). By h's owner. Returns how many are
// in pages, which has room for kClasses.
inline size_t heap_trim(Heap* h, uintptr_t* pages) {
  drain_remote(h);
  size_t n = 0;
  for (int c = 0; c < kClasses; c++) {
    Page* pg = h->cur[c];
    if (pg != &g_empty_page && pg->used == 0) {
      h->cur[c] = &g_empty_page;
      pg->state = kPageFree;
      pg->heap.store(nullptr, std::memory_order_relaxed);
      pages[n++] = reinterpret_cast<uintptr_t>(pg);
    }
  }
  return n;
}

// h's thread sleeps.
inline void idle(Heap* h) {
  uintptr_t pages[kClasses];
  release_all(pages, heap_trim(h, pages));
  heap_punch(h);
}

// Gives back to the system the empty pages of h (the calling thread's heap,
// or null) and of the heaps of exited threads, the spans of their other pages
// that hold nothing, and every free page kept resident. Returns the bytes given back.
inline size_t release(Heap* h) {
  std::vector<uintptr_t> pages;
  uintptr_t empty[kClasses];
  size_t given = 0;
  if (h) {
    pages.insert(pages.end(), empty, empty + heap_trim(h, empty));
    given += heap_punch(h);
  }
  Global& g = global();
  // The pooled heaps are this thread's while they are off the list; a thread
  // that starts meanwhile makes a heap of its own.
  Heap* pooled;
  {
    std::lock_guard<std::mutex> lk(g.mu);
    pooled = g.heaps;
    g.heaps = nullptr;
  }
  Heap* last = nullptr;
  for (Heap* p = pooled; p; p = p->pool_next) {
    pages.insert(pages.end(), empty, empty + heap_trim(p, empty));
    given += heap_punch(p);
    last = p;
  }
  {
    std::lock_guard<std::mutex> lk(g.mu);
    if (last) {
      last->pool_next = g.heaps;
      g.heaps = pooled;
    }
    pages.insert(pages.end(), g.resident.begin(), g.resident.end());
    g.resident.clear();
  }
  release_all(pages.data(), pages.size());
  return pages.size() * kPage + given;
}

// A heap for a new thread: an exited thread's, else a new one. nullptr when
// the allocator is off.
inline Heap* heap_acquire() {
  Global& g = global();
  std::lock_guard<std::mutex> lk(g.mu);
  if (!g.tried) reserve(g);
  if (g.off) return nullptr;
  if (g.heaps) {
    Heap* h = g.heaps;
    g.heaps = h->pool_next;
    return h;
  }
  auto* h = static_cast<Heap*>(std::calloc(1, sizeof(Heap)));
  if (!h) return nullptr;
  for (int c = 0; c < kClasses; c++) {
    h->cur[c] = &g_empty_page;
    h->avail[c] = nullptr;
  }
  return h;
}

// The thread is exiting: its heap (and the pages still in use) wait for the
// next thread; the empty ones are any thread's.
inline void heap_release(Heap* h) {
  if (!h) return;
  uintptr_t pages[kClasses];
  size_t n = heap_trim(h, pages), keep = 0;
  Global& g = global();
  {
    std::lock_guard<std::mutex> lk(g.mu);
    while (keep < n && (g.resident.size() + 1) * kPage <= kRetain) g.resident.push_back(pages[keep++]);
  }
  release_all(pages + keep, n - keep);
  std::lock_guard<std::mutex> lk(g.mu);
  h->pool_next = g.heaps;
  g.heaps = h;
}

#endif

}  // namespace small
}  // namespace goc_rt
