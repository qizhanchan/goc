// Stress tests for the CPU profiler, built against the ASan
// runtime by scripts/rt_stress.sh.
//
//   start_stop   CPU profiles started and stopped back to back while
//                threads burn CPU, including threads the runtime did not
//                start (a library's threads: on macOS setitimer's SIGPROF
//                can land on them). A SIGPROF still pending when a profile
//                stops must not kill the process (it used to restore
//                SIG_DFL first), and the handler must not create
//                thread_locals on a foreign thread.
//   exit         detached runtime threads outlive main() (they sleep for
//                30s) after a profile ran: exit must not tear down
//                profiler state they still use.
#include "goc_rt.h"

#include <atomic>
#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <csignal>
#include <thread>
#include <vector>

namespace {

std::atomic<bool> g_stop{false};
std::atomic<uint64_t> g_sink{0};

void burn() {
  double x = 1.0;
  while (!g_stop.load(std::memory_order_relaxed)) {
    for (int i = 0; i < 1000; i++) x = std::sin(x) + 1.0;
    g_sink.fetch_add(static_cast<uint64_t>(x), std::memory_order_relaxed);
  }
}

void burn_thread(void*) { burn(); }

bool test_start_stop() {
  std::vector<std::thread> foreign;
  for (int i = 0; i < 3; i++) foreign.emplace_back(burn);
  std::vector<uintptr_t> rt;
  for (int i = 0; i < 2; i++) rt.push_back(goc_os_thread_spawn(&burn_thread, nullptr, 0));
  int iters = std::getenv("RT_STRESS_ITERS") ? std::atoi(std::getenv("RT_STRESS_ITERS")) / 5 : 200;
  for (int i = 0; i < iters; i++) {
    GocError err = 0;
    void* h = goc_prof_start_cpu(&err);
    if (!h) {
      std::fprintf(stderr, "start_stop: start failed\n");
      return false;
    }
    // Long enough for the 100 Hz timer to fire now and then.
    auto until = std::chrono::steady_clock::now() + std::chrono::microseconds(500 + (i % 20) * 500);
    while (std::chrono::steady_clock::now() < until) {
    }
    GocString out;
    goc_prof_stop_cpu(h, &out);
    goc_str_release(&out);
  }
  // Pending SIGPROFs, if any, are delivered now.
  std::this_thread::sleep_for(std::chrono::milliseconds(50));
  // The default action (terminate) must not be back: a SIGPROF generated
  // just before the stop would kill the process.
  bool ok = true;
  struct sigaction cur;
  ::sigaction(SIGPROF, nullptr, &cur);
  if (!(cur.sa_flags & SA_SIGINFO) && cur.sa_handler == SIG_DFL) {
    std::fprintf(stderr, "start_stop: SIGPROF is back to SIG_DFL after stop\n");
    ok = false;
  }
  g_stop.store(true);
  for (auto& t : foreign) t.join();
  for (uintptr_t t : rt) goc_os_thread_join(t);
  return ok;
}

void sleeper(void*) { goc_time_sleep(int64_t{30} * 1000000000); }

bool test_exit() {
  GocError err = 0;
  void* h = goc_prof_start_cpu(&err);
  for (int i = 0; i < 8; i++) goc_os_thread_detach(goc_os_thread_spawn(&sleeper, nullptr, 0));
  GocString out;
  goc_prof_stop_cpu(h, &out);
  goc_str_release(&out);
  // main returns with sleeping detached threads alive.
  return true;
}

}  // namespace

int main(int argc, char** argv) {
  const char* only = argc > 1 ? argv[1] : nullptr;
  struct {
    const char* name;
    bool (*fn)();
  } tests[] = {
      {"start_stop", &test_start_stop},
      {"exit", &test_exit},
  };
  int failed = 0;
  for (auto& t : tests) {
    if (only && std::strcmp(only, t.name) != 0) continue;
    bool ok = t.fn();
    std::printf("rt_stress prof %s: %s\n", t.name, ok ? "ok" : "FAILED");
    std::fflush(stdout);
    if (!ok) failed++;
  }
  return failed ? 1 : 0;
}
