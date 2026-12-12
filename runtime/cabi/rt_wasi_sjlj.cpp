// Stopping a test function on WebAssembly (std/testing, docs/spec 33 2.5):
// a module has one thread, so FailNow cannot park the test's thread as it
// does on a host; it returns to the runner with longjmp, which wasm
// implements with exception handling. A file of its own, compiled with
// -mllvm -wasm-enable-sjlj, so that only test binaries use exceptions.
#include "goc_rt.h"

#include <csetjmp>
#include <cstdlib>

#if defined(__wasi__)
namespace {
std::jmp_buf* g_test_stop = nullptr;
}  // namespace

extern "C" {

bool goc_test_isolate(void (*fn)(void*), void* arg) {
  std::jmp_buf jb;
  std::jmp_buf* prev = g_test_stop;
  g_test_stop = &jb;
  if (setjmp(jb) == 0) {
    fn(arg);
    g_test_stop = prev;
    return false;
  }
  g_test_stop = prev;
  return true;
}

void goc_test_stop(void) {
  if (g_test_stop != nullptr) std::longjmp(*g_test_stop, 1);
}

}  // extern "C"
#else
// On a host std/testing runs a test on a thread of its own and does not
// call these; unoptimized builds still reference them.
extern "C" {
bool goc_test_isolate(void (*fn)(void*), void* arg) {
  fn(arg);
  return false;
}
void goc_test_stop(void) { std::abort(); }
}  // extern "C"
#endif
