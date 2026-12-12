// Bare-metal C ABI for the self-hosted frontend.
//
// The stage-0 runtime's core layer (runtime/goc_core.h) already has the
// Cortex-M vector table, reset handler and semihosting exit; this file adds
// the small C surface the self-hosted compiler emits calls to.  It is built
// for thumbv7m-none-eabi and for wasm32-unknown-unknown (docs/spec 33 2.2)
// and contains no heap, no threads and no libc.
#include "goc_core.h"

#include <stdint.h>

// goc's int: 64 bits on wasm32 (docs/spec 33 1.1), as wide as a
// pointer on the 32-bit bare-metal targets (04 1.1). Lengths and indices
// cross the ABI as goc_bare_int.
#if defined(__wasm__)
typedef int64_t goc_bare_int;
#else
typedef intptr_t goc_bare_int;
#endif

#if defined(__wasm__)
// wasm32-unknown-unknown (docs/spec 33 2.2): the module has no start
// function and imports nothing. The host calls the exported `_start` once
// (package initialization, then main) before any other export. A failure
// traps (`unreachable`); the host reads why from goc_panic_message and
// goc_panic_message_len.
namespace {
char g_panic_msg[512];
int32_t g_panic_len = 0;

void note(const char* p, int64_t n) {
  for (int64_t i = 0; i < n && g_panic_len < static_cast<int32_t>(sizeof g_panic_msg); i++) {
    g_panic_msg[g_panic_len++] = p[i];
  }
}

void note_str(const char* s) {
  int64_t n = 0;
  while (s[n] != 0) n++;
  note(s, n);
}

void note_int(int64_t v) {
  char buf[24];
  int i = sizeof buf;
  uint64_t u = v < 0 ? static_cast<uint64_t>(0) - static_cast<uint64_t>(v) : static_cast<uint64_t>(v);
  do {
    buf[--i] = static_cast<char>('0' + u % 10);
    u /= 10;
  } while (u != 0);
  if (v < 0) buf[--i] = '-';
  note(buf + i, static_cast<int64_t>(sizeof buf) - i);
}
}  // namespace

extern "C" {
// goc names the program's main `__main_argc_argv` on WebAssembly, as clang
// does C's main(argc, argv).
int goc_main(int, char**) __asm__("__main_argc_argv");

[[clang::export_name("_start")]] void goc_wasm_start() {
  static char* argv[] = {nullptr};
  goc_main(0, argv);
}

[[clang::export_name("goc_panic_message")]] const char* goc_panic_message() { return g_panic_msg; }
[[clang::export_name("goc_panic_message_len")]] int32_t goc_panic_message_len() { return g_panic_len; }
}  // extern "C"
#define GOC_NOTE(stmts) do { g_panic_len = 0; stmts; } while (0)
#else
#define GOC_NOTE(stmts) do { } while (0)
#endif

extern "C" {

// MMIO: volatile loads/stores are the only accesses the hardware sees.
uint32_t goc_mmio_read32(uintptr_t addr) {
  return *reinterpret_cast<volatile uint32_t*>(addr);
}
void goc_mmio_write32(uintptr_t addr, uint32_t v) {
  *reinterpret_cast<volatile uint32_t*>(addr) = v;
}
void goc_cpu_wfi() { goc::cpu::WaitForInterrupt(); }
void goc_cpu_cpsid() { goc::cpu::DisableInterrupts(); }
void goc_cpu_cpsie() { goc::cpu::EnableInterrupts(); }
#if defined(__wasm__)
void goc_bare_exit(int32_t code) {
  GOC_NOTE(note_str("exit status "); note_int(code));
  __builtin_trap();
}
#else
void goc_bare_exit(int32_t code) { goc::semihost::Exit(code); }
#endif

// sync/atomic.Uint32.
uint32_t goc_atomic_u32_load(const uint32_t* p) {
  return __atomic_load_n(p, __ATOMIC_SEQ_CST);
}
void goc_atomic_u32_store(uint32_t* p, uint32_t v) {
  __atomic_store_n(p, v, __ATOMIC_SEQ_CST);
}
uint32_t goc_atomic_u32_add(uint32_t* p, uint32_t v) {
  return __atomic_add_fetch(p, v, __ATOMIC_SEQ_CST);
}
uint32_t goc_atomic_u32_swap(uint32_t* p, uint32_t v) {
  return __atomic_exchange_n(p, v, __ATOMIC_SEQ_CST);
}
bool goc_atomic_u32_cas(uint32_t* p, uint32_t old_v, uint32_t new_v) {
  return __atomic_compare_exchange_n(p, &old_v, new_v, false,
                                     __ATOMIC_SEQ_CST, __ATOMIC_SEQ_CST);
}

// No OS: `main` still receives the command line in the hosted runtime, but a
// bare-metal image has none.
void goc_os_init_args(int, const char**) {}

// `main` returning calls the hosted runtime's ending (32 AL7); a bare-metal
// image has no process to end: `main` returns to the startup code as before.
void goc_os_exit(goc_bare_int) {}


// Strings on bare metal are static views: there is no heap to retain or free.
void goc_str_retain(void*) {}
void goc_str_release(void*) {}
void goc_str_from_bytes(const void*, goc_bare_int, void*) { __builtin_trap(); }

// Failures stop the program; there is nowhere to unwind or print.
// On WebAssembly the message is kept for the host first.
void goc_panic(const void* msg, goc_bare_int len) {
  GOC_NOTE(note_str("panic: "); note(static_cast<const char*>(msg), len));
  (void)msg, (void)len;
  __builtin_trap();
}
void goc_bounds_fail(goc_bare_int idx, goc_bare_int len) {
  GOC_NOTE(note_str("panic: runtime error: index out of range ["); note_int(idx);
          note_str("] with length "); note_int(len));
  (void)idx, (void)len;
  __builtin_trap();
}
void goc_slice_fail(goc_bare_int lo, goc_bare_int hi, goc_bare_int cap) {
  GOC_NOTE(note_str("panic: runtime error: slice bounds out of range ["); note_int(lo);
          note_str(":"); note_int(hi); note_str("] with capacity "); note_int(cap));
  (void)lo, (void)hi, (void)cap;
  __builtin_trap();
}
void goc_divzero_fail() {
  GOC_NOTE(note_str("panic: runtime error: integer divide by zero"));
  __builtin_trap();
}
void goc_shift_fail() {
  GOC_NOTE(note_str("panic: runtime error: negative shift amount"));
  __builtin_trap();
}
// With the values the check saw (Spec34.4.5): the core layer has no
// formatting, so the message is the plain one.
void goc_bounds_fail_v(goc_bare_int idx, goc_bare_int len, const void*, const int64_t*) {
  goc_bounds_fail(idx, len);
}
void goc_slice_fail_v(goc_bare_int lo, goc_bare_int hi, goc_bare_int cap, const void*, const int64_t*) {
  goc_slice_fail(lo, hi, cap);
}
void goc_divzero_fail_v(const void*, const int64_t*) { goc_divzero_fail(); }
void goc_shift_fail_v(const void*, const int64_t*) { goc_shift_fail(); }
// @track_caller (Spec34.7.1): the core layer prints no call site.
void goc_set_caller(const void*) {}

// A RefCell conflict (Spec34.4.6): the cell's name is all the core layer
// prints.
struct goc_bare_borrow_site {
  const char* func;
  const char* file;
  const char* path;
  int32_t line, col, kind;
};
void goc_refcell_fail(const goc_bare_borrow_site* here, const void* cell) {
  int64_t state;
  __builtin_memcpy(&state, cell, sizeof state);
  GOC_NOTE(note_str(state < 0 ? "panic: RefCell: already mutably borrowed: " : "panic: RefCell: already borrowed: ");
          note_str(here->path));
  (void)here, (void)state;
  __builtin_trap();
}
void goc_nil_unwrap_fail() {
  GOC_NOTE(note_str("panic: runtime error: unwrap of nil value"));
  __builtin_trap();
}
void goc_nil_deref_fail() {
  GOC_NOTE(note_str("panic: runtime error: invalid memory address or nil pointer dereference"));
  __builtin_trap();
}

}  // extern "C"
