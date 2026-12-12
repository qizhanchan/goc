// The tasks and await profiles and the execution trace (Spec34.9.3, 9.8),
// included by rt_prof.cpp on every target, after rt_pprof.inc: they are
// fed by explicit calls (the executor's Enter and Leave, the runtime's
// waits and system calls), not by signals, so they work on WebAssembly too.

namespace {
// ---- await (Spec34.9.3) ----
// Sampled by the time suspended: a suspension of ns >= 1 ms is always
// kept; a shorter one with probability ns / 1 ms, and then stands for
// 1 ms (so the totals are unbiased).
constexpr int64_t kAwaitRate = 1000000;
ContProf& await_prof() {
  static auto* p = new ContProf();
  return *p;
}

uint64_t await_rand() {
  thread_local uint64_t x = 0;
  if (x == 0) x = static_cast<uint64_t>(realtime_ns()) | 1;
  x ^= x << 13;
  x ^= x >> 7;
  x ^= x << 17;
  return x;
}

struct TaskCount {
  std::map<std::pair<std::vector<uintptr_t>, const void*>, int64_t>* m;
};
void count_task(void* a, const goc_caller_loc* const* chain, int n, const void* labels) {
  auto* tc = static_cast<TaskCount*>(a);
  std::vector<uintptr_t> key;
  for (int i = 0; i < n; ++i) key.push_back(reinterpret_cast<uintptr_t>(chain[i]));
  (*tc->m)[{key, labels}] += 1;
}

// ---- The execution trace (Spec34.9.8) ----
// Each thread appends to a buffer of its own (no lock); a trace reads
// every buffer of its generation once it has stopped.
struct TrEv {
  int64_t t0, t1, a, b;
  const goc_caller_loc* l1;
  const goc_caller_loc* l2;
  int kind;
};
constexpr int kTrCap = 1 << 16;
struct TrBuf {
  uint64_t gen;
  uint64_t tnum;
  char name[32];
  std::atomic<int> n;
  int64_t dropped;
  TrBuf* next;
  TrEv ev[kTrCap];
};
std::atomic<TrBuf*> g_trbufs{nullptr};
std::atomic<uint64_t> g_trgen{0};
std::atomic<bool> g_tr_active{false};
int64_t g_tr_t0 = 0;
thread_local TrBuf* t_trbuf = nullptr;

int64_t tr_mono_ns() {
  struct timespec ts;
  ::clock_gettime(CLOCK_MONOTONIC, &ts);
  return static_cast<int64_t>(ts.tv_sec) * 1000000000 + ts.tv_nsec;
}

void json_esc(std::string& o, const char* s) {
  o += '"';
  for (; s && *s; ++s) {
    unsigned char c = static_cast<unsigned char>(*s);
    if (c == '"' || c == '\\') {
      o += '\\';
      o += static_cast<char>(c);
    } else if (c < 0x20) {
      char b[8];
      std::snprintf(b, sizeof(b), "\\u%04x", c);
      o += b;
    } else {
      o += static_cast<char>(c);
    }
  }
  o += '"';
}

std::string loc_text(const goc_caller_loc* l) {
  if (l == nullptr) return "";
  char b[32];
  std::snprintf(b, sizeof(b), ":%d:%d", l->line, l->col);
  return std::string(l->func ? l->func : "") + "  " + (l->file ? l->file : "") + b;
}

void tr_ts(std::string& o, const char* key, int64_t ns) {
  char b[64];
  std::snprintf(b, sizeof(b), ",\"%s\":%.3f", key, static_cast<double>(ns) / 1000.0);
  o += b;
}
}  // namespace

namespace goc_rt {
std::atomic<bool> g_exectrace_on{false};

void exectrace_event(int kind, int64_t t0, int64_t t1, int64_t a, int64_t b, const goc_caller_loc* l1, const goc_caller_loc* l2) {
  if (!g_exectrace_on.load(std::memory_order_acquire)) return;
  uint64_t gen = g_trgen.load(std::memory_order_acquire);
  TrBuf* tb = t_trbuf;
  if (tb == nullptr) {
#if defined(__wasi__)
    tb = static_cast<TrBuf*>(std::calloc(1, sizeof(TrBuf)));
    if (tb == nullptr) return;
    tb->tnum = 1;
#else
    void* m = ::mmap(nullptr, sizeof(TrBuf), PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANON, -1, 0);
    if (m == MAP_FAILED) return;
    tb = static_cast<TrBuf*>(m);
    tb->tnum = trace_thread_num();
    ::pthread_getname_np(::pthread_self(), tb->name, sizeof(tb->name));
#endif
    tb->gen = gen;
    TrBuf* head = g_trbufs.load();
    do {
      tb->next = head;
    } while (!g_trbufs.compare_exchange_weak(head, tb));
    t_trbuf = tb;
  }
  if (tb->gen != gen) {
    tb->gen = gen;
    tb->dropped = 0;
    tb->n.store(0, std::memory_order_release);
  }
  int n = tb->n.load(std::memory_order_relaxed);
  if (n >= kTrCap) {
    ++tb->dropped;
    return;
  }
  tb->ev[n] = TrEv{t0, t1, a, b, l1, l2, kind};
  tb->n.store(n + 1, std::memory_order_release);
}

bool prof_await_on() { return await_prof().on.load(std::memory_order_relaxed); }

void prof_await_record(const goc_caller_loc* const* chain, int n, int64_t ns) {
  if (n <= 0 || ns < 0) return;
  int64_t count = 1;
  if (ns < kAwaitRate) {
    if (static_cast<int64_t>(await_rand() % static_cast<uint64_t>(kAwaitRate)) >= ns) return;
    count = ns > 0 ? kAwaitRate / ns : kAwaitRate;
    ns = kAwaitRate;
  }
  goc_rt::AllocTls& t = goc_rt::tls_alloc;
  bool was = t.in_prof;
  t.in_prof = true;
  {
    std::vector<uintptr_t> key;
    for (int i = 0; i < n; ++i) key.push_back(reinterpret_cast<uintptr_t>(chain[i]));
    ContProf& p = await_prof();
    std::lock_guard<std::mutex> lk(p.mu);
    auto& v = p.sites[key];
    v.first += count;
    v.second += ns;
  }
  t.in_prof = was;
}
}  // namespace goc_rt

extern "C" {
void goc_prof_set_await(bool on) { await_prof().on.store(on); }

void goc_prof_write_await(GocString* out) {
  std::string d = cont_encode(await_prof(), true, "suspensions");
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(d.data()), static_cast<int64_t>(d.size()), out);
}

void goc_prof_write_tasks(GocString* out) {
  std::map<std::pair<std::vector<uintptr_t>, const void*>, int64_t> m;
  TaskCount tc{&m};
  goc_rt::trace_each_task(&count_task, &tc);
  std::vector<PprofSample> samples;
  for (const auto& kv : m) {
    PprofSample ps;
    ps.pcs = kv.first.first;
    ps.locs = true;
    goc_rt::prof_labels_append(kv.first.second, &ps.labels);
    ps.values = {kv.second};
    samples.push_back(std::move(ps));
  }
  std::string d = encode_pprof({{"tasks", "count"}}, samples);
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(d.data()), static_cast<int64_t>(d.size()), out);
}

bool goc_prof_start_trace() {
  if (g_tr_active.exchange(true)) return false;
  g_tr_t0 = tr_mono_ns();
  g_trgen.fetch_add(1, std::memory_order_acq_rel);
  goc_rt::g_exectrace_on.store(true, std::memory_order_release);
  return true;
}

// The trace as Chrome trace-event JSON: Perfetto (ui.perfetto.dev) and
// chrome://tracing open it. Times are microseconds from the start.
void goc_prof_stop_trace(GocString* out) {
  goc_rt::g_exectrace_on.store(false, std::memory_order_release);
  uint64_t gen = g_trgen.load();
  std::string o = "{\"displayTimeUnit\":\"ns\",\"traceEvents\":[\n";
  o += "{\"name\":\"process_name\",\"ph\":\"M\",\"pid\":1,\"args\":{\"name\":\"goc\"}}";
  int64_t dropped = 0;
  for (TrBuf* tb = g_trbufs.load(); tb != nullptr; tb = tb->next) {
    if (tb->gen != gen) continue;
    int n = tb->n.load(std::memory_order_acquire);
    dropped += tb->dropped;
    char hdr[160];
    std::snprintf(hdr, sizeof(hdr), ",\n{\"name\":\"thread_name\",\"ph\":\"M\",\"pid\":1,\"tid\":%llu,\"args\":{\"name\":",
                  static_cast<unsigned long long>(tb->tnum));
    o += hdr;
    std::string tn = "thread " + std::to_string(tb->tnum);
    if (tb->tnum == 1) tn += " \"main\"";
    else if (tb->name[0]) tn += std::string(" \"") + tb->name + "\"";
    json_esc(o, tn.c_str());
    o += "}}";
    for (int i = 0; i < n; ++i) {
      const TrEv& e = tb->ev[i];
      std::string tid = std::to_string(tb->tnum);
      std::string task = "task " + std::to_string(e.a);
      std::string head;
      switch (e.kind) {
        case 1:  // a poll: a slice on the thread
          o += ",\n{\"name\":";
          json_esc(o, task.c_str());
          o += ",\"cat\":\"poll\",\"ph\":\"X\",\"pid\":1,\"tid\":" + tid;
          tr_ts(o, "ts", e.t0 - g_tr_t0);
          tr_ts(o, "dur", e.t1 - e.t0);
          o += ",\"args\":{\"loop\":" + std::to_string(e.b) + ",\"spawned at\":";
          json_esc(o, loc_text(e.l1).c_str());
          o += ",\"then\":";
          json_esc(o, e.l2 ? ("suspended at " + loc_text(e.l2)).c_str() : "finished");
          o += "}}";
          break;
        case 2: {  // a suspension: an async slice on the task's track
          std::string nm = "await " + std::string(e.l1 && e.l1->func ? e.l1->func : "");
          std::string id = "\"" + std::to_string(e.b) + "." + std::to_string(e.a) + "\"";
          for (int be = 0; be < 2; ++be) {
            o += ",\n{\"name\":";
            json_esc(o, nm.c_str());
            o += ",\"cat\":";
            json_esc(o, task.c_str());
            o += std::string(",\"ph\":\"") + (be == 0 ? "b" : "e") + "\",\"id\":" + id + ",\"pid\":1,\"tid\":" + tid;
            tr_ts(o, "ts", (be == 0 ? e.t0 : e.t1) - g_tr_t0);
            if (be == 0) {
              o += ",\"args\":{\"at\":";
              json_esc(o, loc_text(e.l1).c_str());
              o += "}";
            }
            o += "}";
          }
          break;
        }
        case 3:  // a task made
        case 6:  // a task ended
          o += ",\n{\"name\":";
          json_esc(o, e.kind == 3 ? "task made" : (task + " ends").c_str());
          o += ",\"cat\":\"task\",\"ph\":\"i\",\"s\":\"t\",\"pid\":1,\"tid\":" + tid;
          tr_ts(o, "ts", e.t0 - g_tr_t0);
          o += ",\"args\":{\"spawned at\":";
          json_esc(o, loc_text(e.l1).c_str());
          o += "}}";
          break;
        case 4:  // waiting for a Mutex
        case 5:  // blocked (Cond, WaitGroup, queues, Join)
          o += ",\n{\"name\":";
          json_esc(o, e.kind == 4 ? "blocked in sync.Mutex.Lock" : "blocked");
          o += ",\"cat\":\"block\",\"ph\":\"X\",\"pid\":1,\"tid\":" + tid;
          tr_ts(o, "ts", e.t0 - g_tr_t0);
          tr_ts(o, "dur", e.t1 - e.t0);
          if (e.l1 != nullptr) {
            o += ",\"args\":{\"the Mutex made at\":";
            json_esc(o, loc_text(e.l1).c_str());
            o += "}";
          }
          o += "}";
          break;
        case 8:  // a system call that may block
          o += ",\n{\"name\":";
          json_esc(o, e.l1 && e.l1->func ? e.l1->func : "syscall");
          o += ",\"cat\":\"syscall\",\"ph\":\"X\",\"pid\":1,\"tid\":" + tid;
          tr_ts(o, "ts", e.t0 - g_tr_t0);
          tr_ts(o, "dur", e.t1 - e.t0);
          o += "}";
          break;
        case 7:  // an executor waiting for I/O events (kqueue, epoll)
          o += ",\n{\"name\":\"waiting for I/O events\",\"cat\":\"io\",\"ph\":\"X\",\"pid\":1,\"tid\":" + tid;
          tr_ts(o, "ts", e.t0 - g_tr_t0);
          tr_ts(o, "dur", e.t1 - e.t0);
          o += ",\"args\":{\"events\":" + std::to_string(e.a) + "}}";
          break;
        default:
          break;
      }
    }
  }
  o += "\n],\"otherData\":{\"dropped events\":" + std::to_string(dropped) + "}}\n";
  g_tr_active.store(false);
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(o.data()), static_cast<int64_t>(o.size()), out);
}
}  // extern "C"
