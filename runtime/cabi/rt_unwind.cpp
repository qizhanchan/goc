// Controlled panic unwinding for runtime.Catch / future.Catch.
//
// When no Catch boundary is active on the current thread (tl_catch_depth == 0),
// unwind_try_raise returns without throwing so goc_panic immediately takes the
// fast path (die_panic -> report + _exit(2)) with zero behavioral change.
//
// If a panic happens while already unwinding (double panic inside a drop or
// defer), unwind_try_raise aborts via die_panic rather than nesting unwinds.
//
// C callback boundaries call goc_c_boundary_enter / goc_c_boundary_leave to
// temporarily hide outer Catch frames so exceptions never unwind across C/C++
// stack frames.
#include "rt_internal.h"

#include <cstdio>
#include <cstring>
#include <string>

namespace goc_rt {

#if !defined(__wasi__)

namespace {

struct GocPanicException {
  GocError err;
};

thread_local int tl_catch_depth = 0;
thread_local bool tl_unwinding = false;
thread_local char tl_first_panic[256] = {};

void save_first_panic(const uint8_t* msg, int64_t len) {
  if (!msg || len <= 0) {
    tl_first_panic[0] = '\0';
    return;
  }
  size_t n = static_cast<size_t>(len);
  if (n >= sizeof(tl_first_panic)) n = sizeof(tl_first_panic) - 1;
  std::memcpy(tl_first_panic, msg, n);
  tl_first_panic[n] = '\0';
}

}  // namespace

void unwind_try_raise(const uint8_t* msg, int64_t len, GocError wrapped, uintptr_t fp) {
  if (tl_unwinding) {
    char buf[768];
    int mlen = (msg && len > 0) ? static_cast<int>(len > 300 ? 300 : len) : 0;
    int n = std::snprintf(buf, sizeof(buf),
                          "panic while unwinding: %.*s\n  original panic: %s",
                          mlen, msg ? reinterpret_cast<const char*>(msg) : "",
                          tl_first_panic[0] ? tl_first_panic : "(unknown)");
    if (n < 0) n = 0;
    if (n >= static_cast<int>(sizeof(buf))) n = static_cast<int>(sizeof(buf)) - 1;
    die_panic(reinterpret_cast<const uint8_t*>(buf), n);
  }
  if (tl_catch_depth <= 0) {
    return;
  }

  save_first_panic(msg, len);

  std::string text;
  text.reserve(256 + (len > 0 ? static_cast<size_t>(len) : 0));
  text.append("panic: ");
  if (msg && len > 0) {
    text.append(reinterpret_cast<const char*>(msg), static_cast<size_t>(len));
  }
  std::string stack;
  trace_write_stack(&stack, fp);
  if (!stack.empty()) {
    text.push_back('\n');
    text.append(stack);
  }
  while (!text.empty() && text.back() == '\n') {
    text.pop_back();
  }

  GocString gs{};
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(text.data()),
                     static_cast<goc_int>(text.size()), &gs);
  GocError err = goc_err_new_wrapped(&gs, wrapped);
  goc_str_release(&gs);

  tl_unwinding = true;
  throw GocPanicException{err};
}

#else

void unwind_try_raise(const uint8_t*, int64_t, GocError, uintptr_t) {}

#endif

}  // namespace goc_rt

namespace {
struct GocClosure {
  void* env;
  void (*fn)(void*);
};
}  // namespace

extern "C" {

GocError goc_catch(const void* closure_ptr) {
  const auto* c = static_cast<const GocClosure*>(closure_ptr);
#if !defined(__wasi__)
  bool prev_unwinding = goc_rt::tl_unwinding;
  int drops = goc_drop_depth();
  goc_rt::tl_unwinding = false;
  goc_rt::tl_catch_depth++;
  GocError caught = 0;
  try {
    if (!c || !c->fn) {
      goc_panic(reinterpret_cast<const uint8_t*>("runtime error: call of nil func"), 31);
    }
    c->fn(c->env);
  } catch (const goc_rt::GocPanicException& ex) {
    caught = ex.err;
  }
  goc_rt::tl_catch_depth--;
  goc_rt::tl_unwinding = prev_unwinding;
  if (caught) goc_drop_depth_restore(drops);
  return caught;
#else
  if (!c || !c->fn) {
    goc_panic(reinterpret_cast<const uint8_t*>("runtime error: call of nil func"), 31);
  }
  c->fn(c->env);
  return 0;
#endif
}

int64_t goc_c_boundary_enter(void) {
#if !defined(__wasi__)
  int prev = goc_rt::tl_catch_depth;
  goc_rt::tl_catch_depth = 0;
  return prev;
#else
  return 0;
#endif
}

void goc_c_boundary_leave(int64_t prev) {
#if !defined(__wasi__)
  goc_rt::tl_catch_depth = static_cast<int>(prev);
#else
  (void)prev;
#endif
}

}  // extern "C"
