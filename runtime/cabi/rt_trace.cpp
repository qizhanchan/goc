// Tracebacks for panics and fatal signals (Spec34.4, 34.5).
//
// Everything here may run inside goc_panic or a signal handler (Spec22.1.2):
// no allocation, no locks, output by write(2). Frames come from the saved
// frame pointers (every goc and runtime function keeps one); file:line:col
// and inlined frames come from the location table goc.pcln (Spec34.2), and
// code it does not cover is named from the loaded images' symbol tables.
#include "rt_internal.h"

#if defined(__wasi__)

#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <ctime>
#include <fcntl.h>
#include <string>
#include <unistd.h>
#include <vector>

namespace goc_rt {
bool trace_begin_dying() { return true; }
// WASI: one thread, no signals; output first, then the message.
const goc_caller_loc* g_caller = nullptr;  // one thread: no thread_local
// The test running now (Spec34.4.8), as on the other targets.
char g_test_name[200];
int g_test_len = 0;
int g_test_fd = -2;

[[noreturn]] void die_panic(const uint8_t* msg, int64_t len) {
  std::fflush(stdout);
  static const char kPrefix[] = "panic: ";
  ::write(2, kPrefix, sizeof(kPrefix) - 1);
  if (msg && len > 0) ::write(2, msg, static_cast<size_t>(len));
  ::write(2, "\n", 1);
  if (g_caller != nullptr) {
    char buf[512];
    int n = std::snprintf(buf, sizeof buf, "  at %s:%d:%d%s%s\n", g_caller->file, g_caller->line, g_caller->col,
                          g_caller->func[0] ? " in " : "", g_caller->func);
    if (n > 0) ::write(2, buf, static_cast<size_t>(n < 512 ? n : 511));
  }
  if (g_test_len > 0) {
    ::write(2, "  in test ", 10);
    ::write(2, g_test_name, static_cast<size_t>(g_test_len));
    ::write(2, "\n", 1);
  }
  std::_Exit(2);
}
void trace_thread_started() {}
void trace_thread_exiting() {}
uint64_t trace_thread_num() { return 1; }
void trace_wait_begin(const void*) {}
void trace_wait_end() {}
void trace_write_threads(std::string*) {}
void trace_each_stack(void (*)(void*, const uintptr_t*, int, const void*), void*) {}
void trace_set_spawn_site(const goc_caller_loc*) {}
bool sym_lookup(uintptr_t, SymInfo*) { return false; }
int pcln_frames(uintptr_t, PclnFrame*, int, uintptr_t*) { return 0; }
bool pcln_present() { return false; }
size_t sym_display_name(const char*, char* out, size_t cap) {
  if (cap > 0) out[0] = 0;
  return 0;
}
}  // namespace goc_rt

extern "C" void goc_set_caller(const goc_caller_loc* loc) { goc_rt::g_caller = loc; }
// testing.M around each test: kind 0 starts NAME, 1 ends it; the events
// go to $GOC_TEST_STATE (goc test passes a path the guest can open).
extern "C" void goc_test_event(int64_t kind, const GocString* name) {
  using goc_rt::g_test_fd;
  using goc_rt::g_test_len;
  using goc_rt::g_test_name;
  size_t n = name && name->len > 0 ? static_cast<size_t>(name->len) : 0;
  if (n > sizeof(g_test_name)) n = sizeof(g_test_name);
  if (kind == 0) {
    if (n) std::memcpy(g_test_name, name->data, n);
    g_test_len = static_cast<int>(n);
  } else {
    g_test_len = 0;
  }
  if (g_test_fd == -2) {
    const char* path = std::getenv("GOC_TEST_STATE");
    g_test_fd = path && *path ? ::open(path, O_WRONLY | O_APPEND | O_CREAT, 0644) : -1;
  }
  if (g_test_fd < 0) return;
  char line[sizeof(g_test_name) + 8];
  size_t k = 0;
  const char* tag = kind == 0 ? "start " : "end ";
  for (const char* c = tag; *c; ++c) line[k++] = *c;
  std::memcpy(line + k, name->data, n);
  k += n;
  line[k++] = '\n';
  ::write(g_test_fd, line, k);
}
// ---- Tasks (Spec34.8.1) on WASI: one thread, no signals, so the list is
// read directly; the coroutine promise is the same (handle+16).
namespace {
constexpr int kTaskDepth = 16;
struct TaskReg {
  void* h;
  const goc_caller_loc* site;
  int64_t id, loop;
  int state;  // 0 not yet polled, 1 being polled, 2 waiting
  int64_t since;
  const void* labels;
  int nchain;
  const goc_caller_loc* chain[kTaskDepth];
  TaskReg* next;
  TaskReg* prev;
};
TaskReg* g_tasks = nullptr;
int64_t g_poll_start = 0;
struct TaskNow {
  int64_t id, loop;
  const goc_caller_loc* site;
  bool active;
} g_task{0, 0, nullptr, false};

int64_t now_ns() {
  struct timespec ts;
  ::clock_gettime(CLOCK_MONOTONIC, &ts);
  return static_cast<int64_t>(ts.tv_sec) * 1000000000 + ts.tv_nsec;
}

int await_chain(void* h, const goc_caller_loc** out) {
  const goc_caller_loc* tmp[64];
  int n = 0;
  while (h != nullptr && n < 64 && (reinterpret_cast<uintptr_t>(h) & 3) == 0) {
    void* const* prom = reinterpret_cast<void* const*>(static_cast<char*>(h) + 2 * sizeof(void*));
    const auto* site = static_cast<const goc_caller_loc*>(prom[0]);
    if (site == nullptr) break;
    tmp[n++] = site;
    h = prom[1];
  }
  int k = n < kTaskDepth ? n : kTaskDepth;
  for (int i = 0; i < k; ++i) out[i] = tmp[n - 1 - i];
  return k;
}

const goc_caller_loc k_task_running{"", "(task being polled)", 0, 0};
const goc_caller_loc k_task_new{"", "(task not yet polled)", 0, 0};
const goc_caller_loc k_task_unknown{"", "(where it waits is unknown)", 0, 0};
}  // namespace

namespace goc_rt {
void trace_each_task(void (*f)(void*, const goc_caller_loc* const*, int, const void*), void* arg) {
  for (TaskReg* r = g_tasks; r != nullptr; r = r->next) {
    const goc_caller_loc* one[1];
    if (r->state == 1) {
      one[0] = &k_task_running;
      f(arg, one, 1, r->labels);
    } else if (r->state == 0) {
      one[0] = &k_task_new;
      f(arg, one, 1, r->labels);
    } else {
      const goc_caller_loc* chain[kTaskDepth];
      int n = await_chain(r->h, chain);
      if (n == 0) {
        one[0] = &k_task_unknown;
        f(arg, one, 1, r->labels);
      } else {
        f(arg, chain, n, r->labels);
      }
    }
  }
}
}  // namespace goc_rt

extern "C" void* goc_task_start(void* h, const goc_caller_loc* site, const void* labels) {
  auto* r = static_cast<TaskReg*>(std::calloc(1, sizeof(TaskReg)));
  if (r == nullptr) return nullptr;
  r->h = h;
  r->site = site;
  r->labels = labels;
  r->next = g_tasks;
  if (g_tasks) g_tasks->prev = r;
  g_tasks = r;
  if (goc_rt::exectrace_on()) {
    int64_t now = now_ns();
    goc_rt::exectrace_event(3, now, now, 0, 0, site, nullptr);
  }
  return r;
}

extern "C" void goc_task_end(void* regp) {
  auto* r = static_cast<TaskReg*>(regp);
  if (r == nullptr) return;
  if (goc_rt::exectrace_on()) {
    int64_t now = now_ns();
    goc_rt::exectrace_event(6, now, now, r->id, r->loop, r->site, nullptr);
  }
  if (r->prev) r->prev->next = r->next;
  else g_tasks = r->next;
  if (r->next) r->next->prev = r->prev;
  std::free(r);
}

extern "C" const void* goc_task_enter(const goc_caller_loc* site, goc_int id, goc_int loop, const void* labels, void* regp) {
  g_task = TaskNow{id, loop, site, true};
  auto* r = static_cast<TaskReg*>(regp);
  bool tr = goc_rt::exectrace_on();
  if (r != nullptr) {
    if (r->state == 2 && r->nchain > 0 && (tr || goc_rt::prof_await_on())) {
      int64_t now = now_ns();
      if (goc_rt::prof_await_on()) goc_rt::prof_await_record(r->chain, r->nchain, now - r->since);
      if (tr) goc_rt::exectrace_event(2, r->since, now, id, loop, r->chain[0], r->site);
    }
    r->id = id;
    r->loop = loop;
    r->state = 1;
  }
  if (tr) g_poll_start = now_ns();
  (void)labels;
  return nullptr;
}

extern "C" const void* goc_task_leave(const void*, void* regp, bool done) {
  g_task.active = false;
  auto* r = static_cast<TaskReg*>(regp);
  bool tr = goc_rt::exectrace_on();
  if (r != nullptr) {
    if (!done) {
      r->nchain = tr || goc_rt::prof_await_on() ? await_chain(r->h, r->chain) : 0;
      r->since = now_ns();
      r->state = 2;
    }
    if (tr && g_poll_start != 0)
      goc_rt::exectrace_event(1, g_poll_start, now_ns(), r->id, r->loop, r->site,
                             done ? nullptr : (r->nchain > 0 ? r->chain[0] : nullptr));
    if (done) goc_task_end(r);
  }
  g_poll_start = 0;
  return nullptr;
}

// std/debug's WriteThreads (Spec34.8.2): on WASI the one thread has no
// stack to show (no frame walk), so the tasks: each waiting one with the
// awaits it is suspended at, innermost first.
extern "C" void goc_debug_write_threads(GocString* out) {
  std::string s;
  int n = 0;
  for (TaskReg* r = g_tasks; r != nullptr; r = r->next) ++n;
  char b[600];
  std::snprintf(b, sizeof b, "\n1 thread; %d task%s\n", n, n == 1 ? "" : "s");
  s += b;
  // Oldest first: the list has the newest first.
  std::vector<TaskReg*> v;
  for (TaskReg* r = g_tasks; r != nullptr; r = r->next) v.push_back(r);
  int64_t now = now_ns();
  for (size_t i = v.size(); i-- > 0;) {
    TaskReg* r = v[i];
    if (r->state == 1) {
      std::snprintf(b, sizeof b, "\ntask %lld on loop %lld being polled", static_cast<long long>(r->id),
                    static_cast<long long>(r->loop));
    } else if (r->state == 0) {
      std::snprintf(b, sizeof b, "\na task not yet polled");
    } else {
      int64_t ms = (now - r->since) / 1000000;
      std::snprintf(b, sizeof b, "\ntask %lld on loop %lld waiting for %lldms", static_cast<long long>(r->id),
                    static_cast<long long>(r->loop), static_cast<long long>(ms));
    }
    s += b;
    if (r->site != nullptr) {
      std::snprintf(b, sizeof b, " (spawned at %s:%d:%d)", r->site->file, r->site->line, r->site->col);
      s += b;
    }
    s += ":\n";
    if (r->state == 1) s += "  (its stack is not shown on WebAssembly)\n";
    if (r->state == 2) {
      const goc_caller_loc* chain[kTaskDepth];
      int k = await_chain(r->h, chain);
      for (int j = 0; j < k; ++j) {
        size_t nl = std::strlen(chain[j]->func);
        std::snprintf(b, sizeof b, "  %s%*s%s:%d:%d\n", chain[j]->func, nl < 28 ? static_cast<int>(30 - nl) : 2, "",
                      chain[j]->file, chain[j]->line, chain[j]->col);
        s += b;
      }
      if (k == 0) s += "  (where it waits is unknown)\n";
    }
  }
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(s.data()), static_cast<int64_t>(s.size()), out);
}

#else  // !__wasi__

#include <atomic>
#include <cerrno>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <ctime>
#include <fcntl.h>
#include <pthread.h>
#include <signal.h>
#include <sys/mman.h>
#include <sys/stat.h>
#include <unistd.h>

#if defined(__APPLE__)
#include <mach-o/dyld.h>
#include <mach-o/loader.h>
#include <mach-o/nlist.h>
#include <mach/mach_time.h>
#include <sys/ucontext.h>
#elif defined(__linux__)
#include <elf.h>
#include <link.h>
#include <sys/auxv.h>
#include <sys/syscall.h>
#include <ucontext.h>
#endif

namespace {

// ---- Output without allocation ------------------------------------------

// Set by SIGALRM while the dying path writes: a write that blocks (a full
// pipe nobody reads) is abandoned instead of hanging the process.
volatile sig_atomic_t g_deadline_hit = 0;
bool deadline_hit() { return g_deadline_hit != 0; }

struct Out {
  int fd;
  char buf[1024];
  size_t n = 0;
  std::string* sink = nullptr;  // instead of fd: an ordinary call's buffer
  explicit Out(int f) : fd(f) {}
  explicit Out(std::string* s) : fd(-1), sink(s) {}
  ~Out() { flush(); }
  void flush() {
    if (sink) {
      sink->append(buf, n);
      n = 0;
      return;
    }
    const char* p = buf;
    size_t left = n;
    while (left > 0) {
      ssize_t w = ::write(fd, p, left);
      if (w < 0 && errno == EINTR && !deadline_hit()) continue;
      if (w <= 0) break;
      p += w;
      left -= static_cast<size_t>(w);
    }
    n = 0;
  }
  void put(const char* s, size_t len) {
    while (len > 0) {
      if (n == sizeof(buf)) flush();
      size_t k = sizeof(buf) - n < len ? sizeof(buf) - n : len;
      std::memcpy(buf + n, s, k);
      n += k;
      s += k;
      len -= k;
    }
  }
  void str(const char* s) { put(s, std::strlen(s)); }
  void ch(char c) { put(&c, 1); }
  void pad(size_t k) {
    while (k-- > 0) ch(' ');
  }
  void dec(uint64_t v) {
    char t[24];
    int i = 0;
    do {
      t[i++] = static_cast<char>('0' + v % 10);
      v /= 10;
    } while (v != 0);
    while (i > 0) ch(t[--i]);
  }
  // 130912 -> "130 912", the way the spec's examples group digits.
  void dec_grouped(uint64_t v) {
    char t[32];
    int i = 0, digits = 0;
    do {
      if (digits > 0 && digits % 3 == 0) t[i++] = ' ';
      t[i++] = static_cast<char>('0' + v % 10);
      v /= 10;
      ++digits;
    } while (v != 0);
    while (i > 0) ch(t[--i]);
  }
  void hex(uint64_t v) {
    char t[20];
    int i = 0;
    do {
      t[i++] = "0123456789abcdef"[v & 15];
      v >>= 4;
    } while (v != 0);
    str("0x");
    while (i > 0) ch(t[--i]);
  }
};

const char* base_name(const char* path) {
  if (!path) return "?";
  const char* b = path;
  for (const char* p = path; *p; ++p) {
    if (*p == '/') b = p + 1;
  }
  return b;
}

// ---- Symbol lookup ------------------------------------------------------

// Assembler-local labels the linker sometimes keeps; never a function.
[[maybe_unused]] bool is_local_label(const char* s) {
  return s[0] == 'L' || (s[0] == 'l' && (s[1] == '_' || std::strncmp(s, "ltmp", 4) == 0));
}

#if defined(__APPLE__)

// Mach-O section numbers count sections across segments from 1, in load
// command order; a symbol names its section by that number.
bool macho_lookup(uintptr_t pc, goc_rt::SymInfo* r) {
  uint32_t images = _dyld_image_count();
  for (uint32_t i = 0; i < images; ++i) {
    const auto* hdr = reinterpret_cast<const struct mach_header_64*>(_dyld_get_image_header(i));
    if (!hdr || hdr->magic != MH_MAGIC_64) continue;
    uintptr_t slide = static_cast<uintptr_t>(_dyld_get_image_vmaddr_slide(i));
    const uint8_t* p = reinterpret_cast<const uint8_t*>(hdr + 1);
    const struct symtab_command* symtab = nullptr;
    const struct segment_command_64* linkedit = nullptr;
    uintptr_t text_lo = 0, text_hi = 0;
    // The section pc lies in (1-based number, start, whether it is stubs).
    int pc_sect = 0;
    uint32_t nsect = 0;
    uintptr_t sect_lo = 0;
    bool pc_in_stubs = false;
    for (uint32_t c = 0; c < hdr->ncmds; ++c) {
      const auto* cmd = reinterpret_cast<const struct load_command*>(p);
      if (cmd->cmd == LC_SYMTAB) {
        symtab = reinterpret_cast<const struct symtab_command*>(p);
      } else if (cmd->cmd == LC_SEGMENT_64) {
        const auto* seg = reinterpret_cast<const struct segment_command_64*>(p);
        const auto* sects = reinterpret_cast<const struct section_64*>(seg + 1);
        for (uint32_t k = 0; k < seg->nsects; ++k) {
          ++nsect;
          uintptr_t lo = static_cast<uintptr_t>(sects[k].addr) + slide;
          if (pc >= lo && pc < lo + static_cast<uintptr_t>(sects[k].size)) {
            pc_sect = static_cast<int>(nsect);
            sect_lo = lo;
            uint32_t type = sects[k].flags & SECTION_TYPE;
            pc_in_stubs = type == S_SYMBOL_STUBS || std::strncmp(sects[k].sectname, "__auth_stubs", 16) == 0 ||
                          std::strncmp(sects[k].sectname, "__stubs", 16) == 0;
          }
        }
        if (std::strcmp(seg->segname, "__LINKEDIT") == 0) linkedit = seg;
        if (std::strcmp(seg->segname, "__TEXT") == 0) {
          text_lo = static_cast<uintptr_t>(seg->vmaddr) + slide;
          text_hi = text_lo + static_cast<uintptr_t>(seg->vmsize);
        }
      }
      p += cmd->cmdsize;
    }
    if (pc < text_lo || pc >= text_hi) continue;
    r->image = _dyld_get_image_name(i);
    r->image_base = text_lo;
    r->image_end = text_hi;
    r->main_image = hdr->filetype == MH_EXECUTE;
    r->name = nullptr;
    r->start = 0;
    // A call stub (a call into another image) has no symbol of its own: the
    // symbol before it is an unrelated function.
    if (pc_in_stubs) {
      r->name = "<stub>";
      r->start = sect_lo;
      return true;
    }
    if (!symtab || !linkedit || pc_sect == 0) return true;
    uintptr_t base = slide + static_cast<uintptr_t>(linkedit->vmaddr) -
                     static_cast<uintptr_t>(linkedit->fileoff);
    const auto* nl = reinterpret_cast<const struct nlist_64*>(base + symtab->symoff);
    const char* strs = reinterpret_cast<const char*>(base + symtab->stroff);
    for (uint32_t s = 0; s < symtab->nsyms; ++s) {
      if ((nl[s].n_type & N_STAB) != 0 || (nl[s].n_type & N_TYPE) != N_SECT) continue;
      if (nl[s].n_sect != pc_sect) continue;  // never a symbol of another section
      // ...nor one before the section's start (`strip` keeps
      // _mh_execute_header, which names the image's header).
      if (static_cast<uintptr_t>(nl[s].n_value) + slide < sect_lo) continue;
      uintptr_t a = static_cast<uintptr_t>(nl[s].n_value) + slide;
      if (a > pc || a < r->start || nl[s].n_value == 0) continue;
      if (nl[s].n_un.n_strx == 0 || nl[s].n_un.n_strx >= symtab->strsize) continue;
      const char* nm = strs + nl[s].n_un.n_strx;
      if (nm[0] == '_') ++nm;
      if (is_local_label(nm)) continue;
      r->start = a;
      r->name = nm;
    }
    return true;
  }
  return false;
}

#elif defined(__linux__)

// The executable's own .symtab is not loaded into memory: map the file once
// (mmap, no allocation) and keep it for the rest of the process.
struct ElfImage {
  const Elf64_Sym* syms = nullptr;
  size_t nsyms = 0;
  const char* strs = nullptr;
  size_t strsize = 0;
  uintptr_t bias = 0;
  uintptr_t text_lo = 0, text_hi = 0;
  // The PLT: call stubs into shared libraries, with no symbols of their own.
  uintptr_t plt_lo[4] = {0, 0, 0, 0}, plt_hi[4] = {0, 0, 0, 0};
};
std::atomic<int> g_elf_state{0};  // 0 unloaded, 1 loading, 2 ready, 3 failed
ElfImage g_elf;
char g_exe_path[256];

void elf_load() {
  int expected = 0;
  if (!g_elf_state.compare_exchange_strong(expected, 1)) {
    // Another thread loads it; a panic is not worth a wait. Use what is there.
    return;
  }
  int fd = ::open("/proc/self/exe", O_RDONLY | O_CLOEXEC);
  ssize_t pl = ::readlink("/proc/self/exe", g_exe_path, sizeof(g_exe_path) - 1);
  g_exe_path[pl > 0 ? pl : 0] = 0;
  struct stat st;
  if (fd < 0 || ::fstat(fd, &st) != 0 || st.st_size < static_cast<off_t>(sizeof(Elf64_Ehdr))) {
    if (fd >= 0) ::close(fd);
    g_elf_state.store(3);
    return;
  }
  void* m = ::mmap(nullptr, static_cast<size_t>(st.st_size), PROT_READ, MAP_PRIVATE, fd, 0);
  ::close(fd);
  if (m == MAP_FAILED) {
    g_elf_state.store(3);
    return;
  }
  const auto* base = static_cast<const uint8_t*>(m);
  size_t size = static_cast<size_t>(st.st_size);
  const auto* eh = reinterpret_cast<const Elf64_Ehdr*>(base);
  if (std::memcmp(eh->e_ident, ELFMAG, SELFMAG) != 0 || eh->e_ident[EI_CLASS] != ELFCLASS64 ||
      eh->e_shoff == 0 || eh->e_shoff + eh->e_shnum * sizeof(Elf64_Shdr) > size) {
    g_elf_state.store(3);
    return;
  }
  // Load bias: where the program headers are now minus where the file says.
  uintptr_t at_phdr = static_cast<uintptr_t>(::getauxval(AT_PHDR));
  const auto* ph = reinterpret_cast<const Elf64_Phdr*>(base + eh->e_phoff);
  for (int i = 0; i < eh->e_phnum; ++i) {
    if (ph[i].p_type == PT_PHDR) g_elf.bias = at_phdr - ph[i].p_vaddr;
  }
  if (g_elf.bias == 0 && eh->e_type == ET_DYN) {
    for (int i = 0; i < eh->e_phnum; ++i) {
      if (ph[i].p_type == PT_LOAD && ph[i].p_offset == 0) {
        g_elf.bias = at_phdr - eh->e_phoff - ph[i].p_vaddr;
        break;
      }
    }
  }
  for (int i = 0; i < eh->e_phnum; ++i) {
    if (ph[i].p_type == PT_LOAD && (ph[i].p_flags & PF_X) != 0) {
      g_elf.text_lo = ph[i].p_vaddr + g_elf.bias;
      g_elf.text_hi = g_elf.text_lo + ph[i].p_memsz;
    }
  }
  const auto* sh = reinterpret_cast<const Elf64_Shdr*>(base + eh->e_shoff);
  if (eh->e_shstrndx < eh->e_shnum && sh[eh->e_shstrndx].sh_offset < size) {
    const char* names = reinterpret_cast<const char*>(base + sh[eh->e_shstrndx].sh_offset);
    int np = 0;
    for (int i = 0; i < eh->e_shnum && np < 4; ++i) {
      if (sh[i].sh_name < sh[eh->e_shstrndx].sh_size && std::strncmp(names + sh[i].sh_name, ".plt", 4) == 0) {
        g_elf.plt_lo[np] = sh[i].sh_addr + g_elf.bias;
        g_elf.plt_hi[np] = g_elf.plt_lo[np] + sh[i].sh_size;
        ++np;
      }
    }
  }
  const Elf64_Shdr* sym = nullptr;
  for (int i = 0; i < eh->e_shnum; ++i) {
    if (sh[i].sh_type == SHT_SYMTAB) sym = &sh[i];
  }
  if (!sym) {
    for (int i = 0; i < eh->e_shnum; ++i) {
      if (sh[i].sh_type == SHT_DYNSYM) sym = &sh[i];
    }
  }
  if (sym && sym->sh_link < eh->e_shnum && sym->sh_offset + sym->sh_size <= size &&
      sh[sym->sh_link].sh_offset + sh[sym->sh_link].sh_size <= size) {
    g_elf.syms = reinterpret_cast<const Elf64_Sym*>(base + sym->sh_offset);
    g_elf.nsyms = sym->sh_size / sizeof(Elf64_Sym);
    g_elf.strs = reinterpret_cast<const char*>(base + sh[sym->sh_link].sh_offset);
    g_elf.strsize = sh[sym->sh_link].sh_size;
  }
  g_elf_state.store(2);
}

bool elf_lookup(uintptr_t pc, goc_rt::SymInfo* r) {
  if (g_elf_state.load() == 0) elf_load();
  if (g_elf_state.load() != 2) return false;
  if (pc < g_elf.text_lo || pc >= g_elf.text_hi) return false;
  r->image = g_exe_path;
  r->image_base = g_elf.text_lo;
  r->image_end = g_elf.text_hi;
  r->main_image = true;
  r->name = nullptr;
  r->start = 0;
  for (int i = 0; i < 4; ++i) {
    if (pc >= g_elf.plt_lo[i] && pc < g_elf.plt_hi[i]) {
      r->name = "<stub>";
      r->start = g_elf.plt_lo[i];
      return true;
    }
  }
  for (size_t s = 0; s < g_elf.nsyms; ++s) {
    const Elf64_Sym& y = g_elf.syms[s];
    if (ELF64_ST_TYPE(y.st_info) != STT_FUNC || y.st_value == 0) continue;
    uintptr_t a = y.st_value + g_elf.bias;
    if (a > pc || a < r->start) continue;
    // ELF symbols have sizes: one names pc only if pc is inside it (a
    // size-0 symbol such as crt's frame_dummy covers nothing).
    if (pc >= a + y.st_size) continue;
    if (y.st_name == 0 || y.st_name >= g_elf.strsize) continue;
    r->start = a;
    r->name = g_elf.strs + y.st_name;
  }
  return true;
}

#endif

// ---- The location table (Spec34.2) -------------------------------

}  // namespace

// The compiler's pcln.o defines goc_pcln (bridge/llvm/pcln.cpp has the
// layout); a program built without it (-pcln=false, a sanitizer build)
// gets this empty one.
extern "C" {
struct GocPclnRoot {
  const void* const* funcs;
  const uint8_t* data;
};
__attribute__((weak)) GocPclnRoot goc_pcln = {nullptr, nullptr};
// The compiler that built the program (codegen writes it; Spec34.6.2).
extern __attribute__((weak)) const char goc_compiler_version[] = "";
}

namespace {

struct Pcln {
  const void* const* funcs = nullptr;
  const uint8_t* data = nullptr;
  uint32_t nfuncs = 0, funcs_off = 0, nfiles = 0, files_off = 0, sidx_off = 0, blobs_off = 0,
           strs_off = 0, len = 0, quantum = 1;
  bool ok = false;
};

uint32_t rd32(const uint8_t* p) {
  uint32_t v;
  std::memcpy(&v, p, 4);
  return v;
}

// Read once; every offset is checked against the table's length, so a
// damaged table reads as no table rather than as wrong frames.
const Pcln& pcln() {
  static Pcln t;
  static std::atomic<int> state{0};  // 0 unread, 2 read
  if (state.load(std::memory_order_acquire) == 2) return t;
  Pcln p;
  // Through volatile: goc_pcln is weak, so the initializer in this file is
  // not necessarily the one that was linked.
  volatile GocPclnRoot* vr = &goc_pcln;
  GocPclnRoot root{vr->funcs, vr->data};
  if (root.data && root.funcs && std::memcmp(root.data, "GOCPCL3", 8) == 0) {
    p.funcs = root.funcs;
    p.data = root.data;
    p.nfuncs = rd32(root.data + 8);
    p.funcs_off = rd32(root.data + 12);
    p.nfiles = rd32(root.data + 16);
    p.files_off = rd32(root.data + 20);
    p.sidx_off = rd32(root.data + 24);
    p.blobs_off = rd32(root.data + 28);
    p.strs_off = rd32(root.data + 32);
    p.len = rd32(root.data + 36);
    p.quantum = rd32(root.data + 40);
    p.ok = p.quantum != 0 && p.funcs_off + uint64_t(p.nfuncs) * 20 <= p.files_off &&
           p.files_off + uint64_t(p.nfiles) * 4 <= p.sidx_off && p.sidx_off <= p.blobs_off &&
           p.blobs_off <= p.strs_off && p.strs_off <= p.len;
  }
  // Two threads may both get here: they write the same values.
  t = p;
  state.store(2, std::memory_order_release);
  return t;
}

struct PclnFunc {
  uintptr_t start;
  uint32_t size, blob, blob_len, name, file;
};

PclnFunc pcln_func(const Pcln& t, uint32_t i) {
  const uint8_t* f = t.data + t.funcs_off + uint64_t(i) * 20;
  return PclnFunc{reinterpret_cast<uintptr_t>(t.funcs[i]), rd32(f), rd32(f + 4), rd32(f + 8),
                  rd32(f + 12), rd32(f + 16)};
}

// The linker keeps one object's functions in order, so the table is
// sorted by address; checked once, and searched linearly if not.
bool pcln_sorted(const Pcln& t) {
  static std::atomic<int> sorted{-1};
  int v = sorted.load(std::memory_order_relaxed);
  if (v >= 0) return v == 1;
  bool ok = true;
  for (uint32_t i = 1; i < t.nfuncs && ok; ++i) {
    ok = reinterpret_cast<uintptr_t>(t.funcs[i - 1]) < reinterpret_cast<uintptr_t>(t.funcs[i]);
  }
  sorted.store(ok ? 1 : 0, std::memory_order_relaxed);
  return ok;
}

bool pcln_find(const Pcln& t, uintptr_t pc, PclnFunc* out) {
  if (!t.ok || t.nfuncs == 0) return false;
  if (pcln_sorted(t)) {
    uint32_t lo = 0, hi = t.nfuncs;  // first function starting after pc
    while (lo < hi) {
      uint32_t mid = lo + (hi - lo) / 2;
      if (reinterpret_cast<uintptr_t>(t.funcs[mid]) <= pc) lo = mid + 1;
      else hi = mid;
    }
    if (lo == 0) return false;
    PclnFunc f = pcln_func(t, lo - 1);
    if (pc >= f.start + f.size) return false;
    *out = f;
    return true;
  }
  for (uint32_t i = 0; i < t.nfuncs; ++i) {
    PclnFunc f = pcln_func(t, i);
    if (pc >= f.start && pc < f.start + f.size) {
      *out = f;
      return true;
    }
  }
  return false;
}

const char* pcln_str_at(const Pcln& t, uint32_t off) {
  if (uint64_t(t.strs_off) + off >= t.len) return "";
  return reinterpret_cast<const char*>(t.data + t.strs_off + off);
}

// String number k (blobs name strings by number).
const char* pcln_str_num(const Pcln& t, uint64_t k) {
  if (t.sidx_off + (k + 1) * 4 > t.blobs_off) return "";
  return pcln_str_at(t, rd32(t.data + t.sidx_off + k * 4));
}

const char* pcln_file(const Pcln& t, uint64_t k) {
  if (k >= t.nfiles) return "";
  return pcln_str_at(t, rd32(t.data + t.files_off + k * 4));
}

struct Varints {
  const uint8_t* p;
  const uint8_t* end;
  bool ok = true;
  uint64_t next() {
    uint64_t v = 0;
    for (int shift = 0; shift < 64; shift += 7) {
      if (p >= end) {
        ok = false;
        return 0;
      }
      uint8_t b = *p++;
      v |= uint64_t(b & 0x7f) << shift;
      if ((b & 0x80) == 0) return v;
    }
    ok = false;
    return 0;
  }
};

struct PclnInl {
  uint64_t name, file, line, col, parent;
};

// Inline node k (1-based) of a function, by scanning its node list.
bool pcln_inl(Varints nodes, uint64_t ninl, uint64_t k, PclnInl* out) {
  if (k == 0 || k > ninl) return false;
  for (uint64_t i = 1; i <= k; ++i) {
    PclnInl n{nodes.next(), nodes.next(), nodes.next(), nodes.next(), nodes.next()};
    if (!nodes.ok) return false;
    if (i == k) {
      *out = n;
      return true;
    }
  }
  return false;
}

// ---- Names --------------------------------------------------------------

bool starts_with(const char* s, const char* p) { return std::strncmp(s, p, std::strlen(p)) == 0; }

// goc_closure_<n> / goc_defclosure_<n>; goc_closure_release is the runtime.
bool is_closure(const char* link) {
  const char* d = nullptr;
  if (starts_with(link, "goc_closure_")) d = link + 12;
  else if (starts_with(link, "goc_defclosure_")) d = link + 15;
  if (!d || *d == 0) return false;
  for (; *d; ++d) {
    if (*d < '0' || *d > '9') return false;
  }
  return true;
}

// Runtime frames: hidden unless GOCTRACEBACK=system (Spec34.4.2).
bool is_runtime_frame(const char* link) {
  if (!link) return false;
  if (starts_with(link, "goc_rt") || starts_with(link, "_ZN6goc_rt") ||
      starts_with(link, "_ZN12_GLOBAL__N_1"))
    return true;
  // goc_<pkg>__<name> and closures are goc code; any other goc_ symbol is
  // the runtime.
  if (is_closure(link)) return false;
  // The C wrappers goc generates around C++ calls (gocw_*): not the user's.
  if (starts_with(link, "gocw_")) return true;
  if (starts_with(link, "goc_") && std::strstr(link + 4, "__") == nullptr) return true;
  return false;
}

// ---- Report state -------------------------------------------------------

std::atomic<int> g_dying{0};
// Thread numbers as the user counts them: main is 1, then the runtime's
// threads in the order they started (an OS tid means nothing to a reader).
std::atomic<uint64_t> g_next_thread{2};
// The main thread's name at start (on Linux, what every new thread
// inherits until it is named).
char g_process_thread_name[64];
thread_local uint64_t t_thread_num = 0;
// The call site a @track_caller function was passed, set on its failure
// path (Spec34.7.1); where thread.Spawn started this thread (4.3).
thread_local const goc_caller_loc* t_caller = nullptr;
thread_local const goc_caller_loc* t_spawn_site = nullptr;

// The task this thread is polling now (Spec34.8.1): its number, its
// executor's, and where future.New made it.
struct TaskCtx {
  int64_t id, loop;
  const goc_caller_loc* site;
  bool active;
};
thread_local TaskCtx t_task{0, 0, nullptr, false};

// The test running now (Spec34.4.8): the report names it. Its events also
// go to $GOC_TEST_STATE, one line each, for goc test.
char g_test_name[200];
std::atomic<int> g_test_len{0};
int g_test_fd = -2;

void write_loc(Out& o, const goc_caller_loc* l) {
  o.str(l->file);
  o.ch(':');
  o.dec(static_cast<uint64_t>(l->line));
  o.ch(':');
  o.dec(static_cast<uint64_t>(l->col));
}
int g_traceback = 1;  // 0 none, 1 single, 2 system
bool g_crash = false;

struct Frame {
  uintptr_t pc;
};

constexpr int kHead = 48;   // distinct lines printed from the top
constexpr int kTail = 16;   // distinct lines kept from the bottom

constexpr int kMaxCycle = 8;  // longest cycle folded (Spec34.4.4)

// One printed line: a pc and how many times in a row it repeated; or the
// header of a folded cycle (its k member lines follow it).
struct Line {
  uintptr_t pc;     // the first pc of the run
  uintptr_t start;  // its function's address: a run is one function
  uint64_t count;   // a cycle header: how many times the cycle repeated
  bool fault;       // the faulting pc itself, not a return address
  uint8_t kind = 0;   // 0 a frame, 1 a cycle's header, 2 a frame in a cycle
  uint8_t cycle = 0;  // a header: the cycle's length in lines
  uint64_t frames = 0;  // a header: the frames the cycle stands for
};

// How many frames a printed line stands for (for "... N frames ...").
uint64_t line_frames(const Line& l) {
  return l.kind == 1 ? l.frames : l.kind == 2 ? 0 : l.count;
}

// The C main the linker made. Without goc.pcln, goc_main is inlined into
// it at -O1 and up, so its pcs are main.main's; with the table they are the
// runtime's entry and keep their own name.
bool is_c_main(const goc_rt::SymInfo& si) {
  return si.main_image && si.name && std::strcmp(si.name, "main") == 0;
}
bool c_main_is_user_main(const goc_rt::SymInfo& si) { return is_c_main(si) && !pcln().ok; }

void write_frame(Out& o, const Line& l) {
  if (l.kind == 1) {
    o.str("  [cycle of ");
    o.dec(l.cycle);
    o.str(" frames, ");
    o.dec_grouped(l.count);
    o.str(" times]\n");
    return;
  }
  const char* ind = l.kind == 2 ? "  | " : "  ";
  // A return address points after the call; look up the call itself.
  uintptr_t q = !l.fault && l.pc > 0 ? l.pc - 1 : l.pc;
  goc_rt::PclnFrame pf[32];
  int np = goc_rt::pcln_frames(q, pf, 32, nullptr);
  if (np > 0) {
    // Innermost first; every frame but the last was inlined into the next.
    for (int i = 0; i < np; ++i) {
      o.str(ind);
      o.str(pf[i].name);
      size_t nl = std::strlen(pf[i].name);
      o.pad(nl < 28 ? 30 - nl : 2);  // at least two spaces before the location
      if (pf[i].file[0]) {
        o.str(pf[i].file);
        if (pf[i].line) {
          o.ch(':');
          o.dec(pf[i].line);
          if (pf[i].col) {
            o.ch(':');
            o.dec(pf[i].col);
          }
        }
      } else {
        o.str("?");
      }
      if (i + 1 < np) o.str("   [inlined]");
      if (i + 1 == np && l.count > 1) {
        o.str("   [x ");
        o.dec(l.count);
        o.str("]");
      }
      if (i + 1 == np && g_traceback >= 2) {
        o.str("   pc=");
        o.hex(l.pc);
      }
      o.ch('\n');
    }
    return;
  }
  goc_rt::SymInfo si{};
  char name[512];
  bool found = goc_rt::sym_lookup(q, &si);
  o.str(ind);
  if (!found) {
    o.str("?? ");
    o.hex(l.pc);
  } else if (!si.main_image) {
    o.str("[C] ");
    o.str(si.name ? si.name : "??");
    o.str("  ");
    o.str(base_name(si.image));
    o.str("+");
    o.hex(l.pc - si.image_base);
  } else if (si.name) {
    size_t n = c_main_is_user_main(si) ? goc_rt::sym_display_name("goc_main", name, sizeof(name))
                             : goc_rt::sym_display_name(si.name, name, sizeof(name));
    o.str(name);
    o.pad(n < 30 ? 32 - n : 2);
    o.str("+");
    o.hex(l.pc - si.start);
  } else {
    o.str("?? ");
    o.str(base_name(si.image));
    o.str("+");
    o.hex(l.pc - si.image_base);
  }
  if (l.count > 1) {
    o.str("   [x ");
    o.dec(l.count);
    o.str("]");
  }
  o.ch('\n');
}

bool frame_hidden(uintptr_t q, bool* is_main, uintptr_t* start) {
  goc_rt::SymInfo si{};
  *is_main = false;
  *start = 0;
  goc_rt::PclnFrame pf[8];
  int np = goc_rt::pcln_frames(q, pf, 8, start);
  if (np > 0) {
    // The compiler's own code: never hidden. main.main is the bottom.
    if (std::strcmp(pf[np - 1].name, "main.main") == 0) *is_main = true;
    return false;
  }
  if (!goc_rt::sym_lookup(q, &si)) return false;
  if (!si.name) {
    // No symbol (a stripped executable): code of the executable that the
    // location table does not cover is the runtime's.
    return si.main_image && pcln().ok && g_traceback < 2;
  }
  *start = si.start;
  // goc code the location table does not cover: the compiler's
  // wrappers around @runtime functions and function values.
  if (pcln().ok && si.main_image && g_traceback < 2 && starts_with(si.name, "goc_") &&
      std::strstr(si.name + 4, "__") != nullptr)
    return true;
  // The bottom of the user's stack: main, or the runtime's thread entry.
  if (std::strcmp(si.name, "goc_main") == 0 || is_c_main(si) ||
      std::strstr(si.name, "os_thread_main") != nullptr)
    *is_main = true;
  return g_traceback < 2 && is_runtime_frame(si.name);
}

// Walks from (pc, fp), collapsing consecutive repeats; prints the first
// kHead distinct lines and the last kTail, eliding the middle.
// The start of the function code address q lies in, 0 if unknown.
uintptr_t func_start_of(uintptr_t q) {
  uintptr_t st = 0;
  goc_rt::PclnFrame pf[4];
  if (goc_rt::pcln_frames(q, pf, 4, &st) > 0 && st != 0) return st;
  goc_rt::SymInfo si{};
  if (goc_rt::sym_lookup(q, &si) && si.name) return si.start;
  return 0;
}

// A fault in a function's prologue (a stack overflow, typically) comes
// before the function saved its frame record: the frame pointer is still
// its caller's, whose record names the caller's caller. The caller itself
// is in the link register (arm64) or at the stack pointer (x86-64, at the
// first instruction or after `push rbp`). 0 when it cannot be told.
uintptr_t prologue_caller(void* uctx, uintptr_t pc, uintptr_t sp) {
  auto* uc = static_cast<ucontext_t*>(uctx);
#if defined(__aarch64__)
#if defined(__APPLE__)
  uintptr_t lr = uc->uc_mcontext->__ss.__lr;
#else
  uintptr_t lr = uc->uc_mcontext.regs[30];
#endif
  (void)sp;
  (void)pc;
  return lr;
#elif defined(__x86_64__)
  (void)uc;
  uintptr_t st = func_start_of(pc);
  const char* lo = nullptr;
  const char* hi = nullptr;
  if (st == 0 || !goc_rt::thread_known() || !goc_rt::thread_stack_bounds(&lo, &hi)) return 0;
  uintptr_t at = pc == st ? sp : pc == st + 1 ? sp + 8 : 0;
  if (at < reinterpret_cast<uintptr_t>(lo) || at + 8 > reinterpret_cast<uintptr_t>(hi)) return 0;
  return *reinterpret_cast<const uintptr_t*>(at);
#else
  (void)uc;
  (void)pc;
  (void)sp;
  return 0;
#endif
}

void write_stack(Out& o, uintptr_t pc, uintptr_t fp, bool first_is_fault, uintptr_t caller = 0) {
  const char* lo = nullptr;
  const char* hi = nullptr;
  bool bounded = goc_rt::thread_known() && goc_rt::thread_stack_bounds(&lo, &hi);
  uintptr_t ulo = reinterpret_cast<uintptr_t>(lo), uhi = reinterpret_cast<uintptr_t>(hi);

  Line head[kHead];
  int nhead = 0;
  Line ring[kTail];
  uint64_t ntail = 0;  // lines that went past the head
  Line cur{0, 0, 0, false};
  uint64_t elided_frames = 0;
  bool leading = true;  // still inside the runtime frames on top
  bool stop = false;

  auto store = [&](const Line& l) {
    if (nhead < kHead) {
      head[nhead++] = l;
    } else {
      if (ntail >= kTail) elided_frames += line_frames(ring[ntail % kTail]);
      ring[ntail % kTail] = l;
      ++ntail;
    }
  };
  // Cycles (Spec34.4.4): lines wait in a window until they cannot start
  // a cycle; when the last 2k lines are one sequence of k twice, those k
  // become the cycle and later lines are matched against it.
  Line win[2 * kMaxCycle];
  int nwin = 0;
  Line cyc[kMaxCycle];
  int k = 0, pos = 0;  // k > 0: inside a cycle, pos lines into its next turn
  uint64_t reps = 0;
  auto same = [](const Line& a, const Line& b) {
    return a.pc == b.pc && a.count == b.count && !a.fault && !b.fault;
  };
  auto flush_cycle = [&]() {
    Line h{cyc[0].pc, 0, reps, false};
    h.kind = 1;
    h.cycle = static_cast<uint8_t>(k);
    uint64_t per = 0;
    for (int i = 0; i < k; ++i) per += cyc[i].count;
    h.frames = per * reps;
    store(h);
    for (int i = 0; i < k; ++i) {
      Line m = cyc[i];
      m.kind = 2;
      store(m);
    }
  };
  // Lines to feed, in order: a cycle that ends hands back what matched of
  // its next turn. A fixed array: nothing here may allocate.
  Line queue[4 * kMaxCycle];
  auto emit = [&](const Line& first) {
    int qn = 0, qi = 0;
    queue[qn++] = first;
    while (qi < qn) {
      Line l = queue[qi++];
      if (k > 0) {
        if (same(l, cyc[pos])) {
          if (++pos == k) {
            ++reps;
            pos = 0;
          }
          continue;
        }
        // The cycle ended: what matched of its next turn goes on as lines.
        flush_cycle();
        int matched = pos;
        k = 0;
        pos = 0;
        Line rest[4 * kMaxCycle];
        int nr = 0;
        for (int i = qi; i < qn; ++i) rest[nr++] = queue[i];
        qn = 0;
        qi = 0;
        if (matched + 1 + nr > 4 * kMaxCycle) {
          // Cannot happen (a window holds at most 2k lines); never lose one.
          for (int i = 0; i < matched; ++i) store(cyc[i]);
          store(l);
          for (int i = 0; i < nr; ++i) store(rest[i]);
          continue;
        }
        for (int i = 0; i < matched; ++i) queue[qn++] = cyc[i];
        queue[qn++] = l;
        for (int i = 0; i < nr; ++i) queue[qn++] = rest[i];
        continue;
      }
      if (nwin == 2 * kMaxCycle) {
        store(win[0]);
        for (int i = 1; i < nwin; ++i) win[i - 1] = win[i];
        --nwin;
      }
      win[nwin++] = l;
      for (int c = 2; c <= kMaxCycle && 2 * c <= nwin; ++c) {
        bool rep = true;
        for (int i = 0; i < c && rep; ++i) rep = same(win[nwin - 2 * c + i], win[nwin - c + i]);
        if (!rep) continue;
        for (int i = 0; i < nwin - 2 * c; ++i) store(win[i]);
        for (int i = 0; i < c; ++i) cyc[i] = win[nwin - c + i];
        k = c;
        pos = 0;
        reps = 2;
        nwin = 0;
        break;
      }
    }
  };
  auto finish = [&]() {
    if (k > 0) {
      flush_cycle();
      int matched = pos;
      k = 0;
      for (int i = 0; i < matched; ++i) store(cyc[i]);
    }
    for (int i = 0; i < nwin; ++i) store(win[i]);
    nwin = 0;
  };
  auto push = [&](uintptr_t p, bool fault) {
    if (stop) return;
    // Recursion: the same return address again needs no symbol lookup.
    if (cur.count > 0 && cur.pc == p && !fault) {
      ++cur.count;
      return;
    }
    bool is_main = false;
    uintptr_t start = 0;
    bool hidden = frame_hidden(fault ? p : p - 1, &is_main, &start);
    if (is_main && hidden) {
      stop = true;  // a thread entry: nothing of the user's lies below
      return;
    }
    if (hidden && leading) return;
    leading = false;
    if (hidden) return;
    // Mutual call sites in one recursive function stay one line.
    if (cur.count > 0 && start != 0 && cur.start == start) {
      // A run that began at the faulting pc (often the prologue of the
      // recursive function) is shown by its recursive call instead: that
      // is where the cycle is, inlined frames included.
      if (cur.fault) {
        cur.pc = p;
        cur.fault = false;
      }
      ++cur.count;
      return;
    }
    if (cur.count > 0) emit(cur);
    cur = Line{p, start, 1, fault};
    // Nothing of the user's lies below main (Spec34.4.2).
    if (is_main && g_traceback < 2) stop = true;
  };

  if (first_is_fault && pc != 0) {
    leading = false;
    push(pc, true);
    // The caller the frame records skip (a fault in the prologue): it is
    // in another function than pc and is not the first recorded return.
    if (caller != 0) {
      uintptr_t first_ret = 0;
      if (fp != 0 && (fp & 7) == 0 && (!bounded || (fp >= ulo && fp + 16 <= uhi)))
        first_ret = reinterpret_cast<uintptr_t*>(fp)[1];
      uintptr_t s1 = func_start_of(pc), s2 = func_start_of(caller - 1);
      if (caller != first_ret && s1 != 0 && s2 != 0 && s1 != s2) push(caller, false);
    }
  }
  uint64_t walked = 0;
  while (fp != 0 && !stop && walked < 10000000) {
    if ((fp & 7) != 0) break;
    if (bounded && (fp < ulo || fp + 16 > uhi)) break;
    if (!bounded && walked > 0) break;  // unknown stack: the first frame only
    auto* f = reinterpret_cast<uintptr_t*>(fp);
    uintptr_t next = f[0];
    uintptr_t ret = f[1];
    if (ret == 0) break;
    push(ret, false);
    ++walked;
    if (next <= fp) break;
    fp = next;
  }
  if (cur.count > 0) emit(cur);
  finish();

  // In a task, the executor's frames follow a separator (8.1): they start
  // at the poll of the task's frame.
  bool sep = !t_task.active;
  auto print = [&](const Line& l) {
    if (!sep && l.kind != 2) {
      uintptr_t q = !l.fault && l.pc > 0 ? l.pc - 1 : l.pc;
      goc_rt::PclnFrame pf[32];
      int np = goc_rt::pcln_frames(q, pf, 32, nullptr);
      for (int i = 0; i < np && !sep; ++i)
        if (starts_with(pf[i].name, "future.(*Frame")) sep = true;
      if (sep) o.str("  -- executor --\n");
    }
    write_frame(o, l);
  };
  for (int i = 0; i < nhead; ++i) print(head[i]);
  if (ntail > kTail) {
    o.str("  ... ");
    o.dec_grouped(ntail - kTail);
    o.str(" more lines (");
    o.dec_grouped(elided_frames);
    o.str(" frames) ...\n");
  }
  uint64_t start = ntail > kTail ? ntail - kTail : 0;
  for (uint64_t i = start; i < ntail; ++i) print(ring[i % kTail]);
}

void write_thread_header(Out& o, const char* what) {
  // The main thread by name; any other by its OS thread id, which is what
  // a debugger, `ps -T` and a profile's thread label show.
  o.str("\nthread ");
  char nm[64] = {0};
#if defined(__APPLE__)
  bool is_main = pthread_main_np() != 0;
  uint64_t tid = 0;
  pthread_threadid_np(nullptr, &tid);
#elif defined(__linux__)
  uint64_t tid = static_cast<uint64_t>(::syscall(SYS_gettid));
  bool is_main = static_cast<pid_t>(tid) == ::getpid();
#else
  bool is_main = false;
  uint64_t tid = 0;
#endif
  if (is_main) {
    o.str("1 ");
    std::strcpy(nm, "main");
  } else if (goc_rt::thread_known() && t_thread_num != 0) {
    o.dec(t_thread_num);
    pthread_getname_np(pthread_self(), nm, sizeof(nm));
    // Linux threads start with the process's name: not a name of their own.
    if (std::strcmp(nm, g_process_thread_name) == 0) nm[0] = 0;
  } else {
    // A thread the runtime did not start (a C library's).
    o.str("(os ");
    o.dec(tid);
    o.str(")");
    pthread_getname_np(pthread_self(), nm, sizeof(nm));
  }
  if (nm[0]) {
    if (!is_main) o.ch(' ');
    o.str("\"");
    o.str(nm);
    o.str("\"");
  }
  o.str(" ");
  o.str(what);
  o.str(":\n");
}

// "task 12 on loop 1 panicked (spawned at main.goc:28:22):" (8.1).
void write_task_header(Out& o, const char* what) {
  o.str("\ntask ");
  o.dec(static_cast<uint64_t>(t_task.id));
  o.str(" on loop ");
  o.dec(static_cast<uint64_t>(t_task.loop));
  o.ch(' ');
  o.str(what);
  if (t_task.site != nullptr) {
    o.str(" (spawned at ");
    write_loc(o, t_task.site);
    o.str(")");
  }
  o.str(":\n");
}

// ---- Threads: the registry, snapshots, lock waits (Spec34.8.2, 8.3) --
//
// Every thread the runtime knows has a slot. A snapshot sends each one
// SIGURG; its handler walks its own frame pointers into the slot. Nothing
// here allocates: snapshots run in signal handlers (SIGQUIT, a dying
// process).

constexpr int kMaxSlots = 1024;
constexpr int kSnapPcs = 64;
constexpr int kSnapSig = SIGURG;

// No initializers: the table is zero-initialized static storage. With
// them it would get a dynamic initializer, which may run after trace_init
// (a constructor) and undo the main thread's registration.
// ---- Tasks (Spec34.8.1) ----
// Every started task (future.Task.Start) is in its thread's list; only
// that thread changes the list. A suspended coroutine's promise (at
// handle+16, after the resume and destroy pointers) holds where it is
// suspended and the coroutine it awaits, so its logical stack is read
// without stopping it.
constexpr int kTaskDepth = 16;
constexpr int kTaskSnap = 512;  // tasks a thread lists in one snapshot

struct TaskReg {
  void* h;
  const goc_caller_loc* site;  // where future.New was called
  int64_t id, loop;
  int state;        // 0 not yet polled, 1 being polled, 2 waiting
  bool since_mono;  // since is mono_ns(), not task_clock()
  int64_t since;    // when its last poll ended
  const void* labels;
  int nchain;  // the await sites at its last suspension, innermost first
  const goc_caller_loc** chain;  // kTaskDepth of them, only while the await profile or a trace records
  void* owner;  // the owning thread's list head
  bool dead;    // ended on another thread: the owner unlinks it
  TaskReg* next;
  TaskReg* prev;
};

struct TaskSnap {
  int64_t id, loop;
  int state;
  int64_t since;  // how long it has waited, in ns
  const goc_caller_loc* site;
  const void* labels;
  int depth;
  bool shown;
  const goc_caller_loc* chain[kTaskDepth];  // innermost first
};

// The clock a task's last poll is stamped with: read twice per poll, so the
// cheapest one there is (mach_absolute_time ~5 ns; CLOCK_MONOTONIC_COARSE).
#if defined(__APPLE__)
uint32_t g_tb_numer = 1, g_tb_denom = 1;
inline int64_t task_clock() { return static_cast<int64_t>(mach_absolute_time()); }
inline int64_t task_clock_ns(int64_t ticks) { return ticks * g_tb_numer / g_tb_denom; }
#else
inline int64_t task_clock() {
  struct timespec ts;
  ::clock_gettime(CLOCK_MONOTONIC_COARSE, &ts);
  return static_cast<int64_t>(ts.tv_sec) * 1000000000 + ts.tv_nsec;
}
inline int64_t task_clock_ns(int64_t t) { return t; }
#endif

thread_local TaskReg* t_tasks = nullptr;
std::atomic<int64_t> g_tasks_dead{0};  // ended on another thread, not yet unlinked
// Entries of ended tasks, kept for the next ones (a task's start is hot).
thread_local TaskReg* t_tasks_free = nullptr;
thread_local int t_tasks_nfree = 0;
thread_local volatile sig_atomic_t t_tasks_busy = 0;

// The await sites of a suspended coroutine h and the ones it awaits,
// innermost first; the innermost kTaskDepth when deeper.
int await_chain(void* h, const goc_caller_loc** out) {
  const goc_caller_loc* tmp[64];
  int n = 0;
  while (h != nullptr && n < 64 && (reinterpret_cast<uintptr_t>(h) & 7) == 0) {
    void* const* prom = reinterpret_cast<void* const*>(static_cast<char*>(h) + 16);
    const auto* site = static_cast<const goc_caller_loc*>(prom[0]);
    if (site == nullptr) break;
    tmp[n++] = site;
    h = prom[1];
  }
  int k = n < kTaskDepth ? n : kTaskDepth;
  for (int i = 0; i < k; ++i) out[i] = tmp[n - 1 - i];
  return k;
}

struct Slot {
  std::atomic<int> state;  // 0 free, 1 claimed, 2 live
  pthread_t th;
  uint64_t num;
  std::atomic<const void*> wait_mu;  // the Mutex it waits for
  std::atomic<int64_t> wait_since;   // monotonic ns
  std::atomic<uint64_t> snap_gen;
  std::atomic<const goc_caller_loc*> site;  // where thread.Spawn was called
  const void* labels;                      // its label set at the snapshot
  TaskSnap* tasks;  // its tasks at the snapshot (allocated with its first task)
  int ntasks;       // listed in tasks
  int ntasks_all;   // all of them; -1 when its list was changing
  int64_t task_id, task_loop;  // the task it was polling, if any
  int npcs;
  uintptr_t pcs[kSnapPcs];
};
Slot g_slots[kMaxSlots];
std::atomic<int> g_slot_hi{0};  // slots in use lie below
thread_local int t_slot = -1;
std::atomic<uint64_t> g_snap_gen{0};
uint64_t g_report_gen = 0;  // the snapshot the report's text used (GOCCRASH)
bool g_all_threads = false;  // GOCTRACEBACK=all or crash

int64_t mono_ns() {
  struct timespec ts;
  ::clock_gettime(CLOCK_MONOTONIC, &ts);
  return static_cast<int64_t>(ts.tv_sec) * 1000000000 + ts.tv_nsec;
}

void slot_register() {
  if (t_slot >= 0) return;
  for (int i = 0; i < kMaxSlots; ++i) {
    int expected = 0;
    if (!g_slots[i].state.compare_exchange_strong(expected, 1)) continue;
    g_slots[i].th = pthread_self();
    g_slots[i].num = t_thread_num;
    g_slots[i].wait_mu.store(nullptr);
    g_slots[i].site.store(t_spawn_site);
    g_slots[i].npcs = 0;
    g_slots[i].state.store(2, std::memory_order_release);
    int hi = g_slot_hi.load();
    while (hi < i + 1 && !g_slot_hi.compare_exchange_weak(hi, i + 1)) {
    }
    t_slot = i;
    return;
  }
}

void slot_unregister() {
  if (t_slot < 0) return;
  g_slots[t_slot].state.store(0, std::memory_order_release);
  t_slot = -1;
}

void capture_into(Slot& sl, uintptr_t pc, uintptr_t fp) {
  const char* lo = nullptr;
  const char* hi = nullptr;
  bool bounded = goc_rt::thread_known() && goc_rt::thread_stack_bounds(&lo, &hi);
  uintptr_t ulo = reinterpret_cast<uintptr_t>(lo), uhi = reinterpret_cast<uintptr_t>(hi);
  int n = 0;
  if (pc != 0) sl.pcs[n++] = pc;
  for (int walked = 0; fp != 0 && n < kSnapPcs; ++walked) {
    if ((fp & 7) != 0) break;
    if (bounded && (fp < ulo || fp + 16 > uhi)) break;
    if (!bounded && walked > 0) break;
    auto* f = reinterpret_cast<uintptr_t*>(fp);
    uintptr_t next = f[0], ret = f[1];
    if (ret == 0) break;
    sl.pcs[n++] = ret;
    if (next <= fp) break;
    fp = next;
  }
  sl.npcs = n;
}

void uc_pc_fp(void* uctx, uintptr_t* pc, uintptr_t* fp) {
  auto* uc = static_cast<ucontext_t*>(uctx);
#if defined(__APPLE__) && defined(__aarch64__)
  *pc = uc->uc_mcontext->__ss.__pc;
  *fp = uc->uc_mcontext->__ss.__fp;
#elif defined(__APPLE__) && defined(__x86_64__)
  *pc = uc->uc_mcontext->__ss.__rip;
  *fp = uc->uc_mcontext->__ss.__rbp;
#elif defined(__linux__) && defined(__x86_64__)
  *pc = static_cast<uintptr_t>(uc->uc_mcontext.gregs[REG_RIP]);
  *fp = static_cast<uintptr_t>(uc->uc_mcontext.gregs[REG_RBP]);
#elif defined(__linux__) && defined(__aarch64__)
  *pc = uc->uc_mcontext.pc;
  *fp = uc->uc_mcontext.regs[29];
#else
  (void)uc;
  *pc = 0;
  *fp = 0;
#endif
}

void capture_tasks(Slot& sl) {
  sl.ntasks = 0;
  sl.ntasks_all = 0;
  sl.task_id = t_task.active ? t_task.id : 0;
  sl.task_loop = t_task.active ? t_task.loop : 0;
  if (t_tasks_busy) {
    sl.ntasks_all = -1;
    return;
  }
  for (TaskReg* r = t_tasks; r != nullptr; r = r->next) {
    if (r->dead) continue;
    ++sl.ntasks_all;
    if (sl.tasks == nullptr || sl.ntasks >= kTaskSnap) continue;
    TaskSnap& ts = sl.tasks[sl.ntasks++];
    ts.id = r->id;
    ts.loop = r->loop;
    ts.state = r->state;
    ts.since = r->state != 2 ? 0 : r->since_mono ? mono_ns() - r->since : task_clock_ns(task_clock() - r->since);
    ts.site = r->site;
    ts.labels = r->labels;
    ts.shown = false;
    ts.depth = r->state == 2 ? await_chain(r->h, ts.chain) : 0;
  }
  // The list has the newest first: list them in the order they started.
  for (int i = 0, j = sl.ntasks - 1; i < j; ++i, --j) {
    TaskSnap tmp = sl.tasks[i];
    sl.tasks[i] = sl.tasks[j];
    sl.tasks[j] = tmp;
  }
}

void on_snap(int, siginfo_t*, void* uctx) {
  int saved = errno;
  if (t_slot >= 0) {
    uintptr_t pc = 0, fp = 0;
    uc_pc_fp(uctx, &pc, &fp);
    Slot& sl = g_slots[t_slot];
    capture_into(sl, pc, fp);
    sl.labels = goc_rt::prof_labels_now();
    capture_tasks(sl);
    sl.snap_gen.store(g_snap_gen.load(std::memory_order_acquire), std::memory_order_release);
  }
  errno = saved;
}

// One snapshot at a time: the slots' stacks are read after it returns.
std::atomic<bool> g_snap_busy{false};
bool snap_lock(int64_t wait_ms) {
  int64_t deadline = mono_ns() + wait_ms * 1000000;
  while (g_snap_busy.exchange(true, std::memory_order_acquire)) {
    if (mono_ns() > deadline) return false;
    struct timespec ts{0, 1000000};
    ::nanosleep(&ts, nullptr);
  }
  return true;
}
void snap_unlock() { g_snap_busy.store(false, std::memory_order_release); }

// Asks every live thread but `self` for its stack; `self` is captured from
// (pc, fp). Returns once all answered or after 500 ms.
uint64_t snapshot_all(int self, uintptr_t pc, uintptr_t fp) {
  uint64_t gen = g_snap_gen.fetch_add(1) + 1;
  int hi = g_slot_hi.load();
  if (self >= 0) {
    capture_into(g_slots[self], pc, fp);
    g_slots[self].labels = goc_rt::prof_labels_now();
    capture_tasks(g_slots[self]);
    g_slots[self].snap_gen.store(gen);
  }
  for (int i = 0; i < hi; ++i) {
    if (i == self || g_slots[i].state.load(std::memory_order_acquire) != 2) continue;
    ::pthread_kill(g_slots[i].th, kSnapSig);
  }
  int64_t deadline = mono_ns() + 500000000;
  for (;;) {
    bool all = true;
    for (int i = 0; i < hi && all; ++i)
      if (g_slots[i].state.load() == 2 && g_slots[i].snap_gen.load(std::memory_order_acquire) != gen) all = false;
    if (all || mono_ns() > deadline) break;
    struct timespec ts{0, 1000000};
    ::nanosleep(&ts, nullptr);
  }
  return gen;
}

// Whether pc lies outside the executable's code: in C (a shared library).
// On Linux the symbolizer reads only the executable, so a pc it cannot
// name is told by the executable's text range.
// The executable's text range, found once at start (trace_init): a static
// with a dynamic initializer would take a lock in a signal handler.
uintptr_t g_exe_lo = 0, g_exe_hi = 0;

bool outside_executable(uintptr_t pc) {
  goc_rt::SymInfo si{};
  if (goc_rt::sym_lookup(pc, &si)) return !si.main_image;
  return g_exe_hi > g_exe_lo && (pc < g_exe_lo || pc >= g_exe_hi);
}

// The frames of a captured stack, as a report prints them: the runtime's
// and, at the top, C's frames hidden (the state line says where it is).
void write_pcs(Out& o, const uintptr_t* pcs, int n) {
  bool leading = true;
  for (int i = 0; i < n; ++i) {
    bool fault = i == 0;
    uintptr_t q = fault ? pcs[i] : pcs[i] - 1;
    bool is_main = false;
    uintptr_t st = 0;
    bool hidden = frame_hidden(q, &is_main, &st);
    if (is_main && hidden) break;
    if (hidden) continue;
    if (leading && g_traceback < 2 && outside_executable(q)) continue;
    leading = false;
    Line l{pcs[i], st, 1, fault};
    write_frame(o, l);
    if (is_main && g_traceback < 2) break;
  }
}

// Where a thread stands, for its header: waiting for a Mutex (how long, and
// who holds it), else in C code, else running.
void write_state(Out& o, const Slot& sl, int64_t now) {
  const void* mu = sl.wait_mu.load();
  if (mu != nullptr) {
    int64_t ms = (now - sl.wait_since.load()) / 1000000;
    o.str("blocked in sync.Mutex.Lock for ");
    o.dec(static_cast<uint64_t>(ms / 1000));
    o.ch('.');
    o.dec(static_cast<uint64_t>((ms % 1000) / 100));
    o.str("s");
    uint64_t h = goc_rt::mutex_holder_num(mu);
    const goc_caller_loc* made = goc_rt::mutex_site(mu);
    if (h != 0 || made != nullptr) {
      o.str(" (");
      if (made != nullptr) {
        o.str("the Mutex made at ");
        write_loc(o, made);
      }
      if (h != 0) {
        o.str(made != nullptr ? ", held by thread " : "held by thread ");
        o.dec(h);
      }
      o.str(")");
    }
    return;
  }
  goc_rt::SymInfo si{};
  if (sl.npcs > 0 && goc_rt::sym_lookup(sl.pcs[0], &si) && !si.main_image) {
    o.str("in C (");
    o.str(si.name ? si.name : "??");
    o.str(" in ");
    o.str(base_name(si.image));
    o.str(")");
    return;
  }
  if (sl.npcs > 0 && outside_executable(sl.pcs[0])) {
    o.str("in C");
    return;
  }
  o.str("running");
}

void thread_label(Out& o, const Slot& sl) {
  o.dec(sl.num);
  if (sl.num == 1) {
    o.str(" \"main\"");
    return;
  }
  char nm[64] = {0};
  pthread_getname_np(sl.th, nm, sizeof(nm));
  if (nm[0] && std::strcmp(nm, g_process_thread_name) != 0) {
    o.str(" \"");
    o.str(nm);
    o.str("\"");
  }
}

// The first frame of the user's in a captured stack, as file:line.
void write_user_site(Out& o, const Slot& sl) {
  for (int i = 0; i < sl.npcs; ++i) {
    uintptr_t q = i == 0 ? sl.pcs[i] : sl.pcs[i] - 1;
    goc_rt::PclnFrame pf[8];
    int np = goc_rt::pcln_frames(q, pf, 8, nullptr);
    if (np > 0 && pf[0].file[0]) {
      o.str(pf[0].file);
      o.ch(':');
      o.dec(pf[0].line);
      return;
    }
  }
  o.str("?");
}

int slot_of_num(uint64_t num, int hi) {
  for (int i = 0; i < hi; ++i)
    if (g_slots[i].state.load() == 2 && g_slots[i].num == num) return i;
  return -1;
}

// The snapshot (8.2): every thread but `skip`, identical stacks grouped,
// then the lock cycles.
bool task_same(const TaskSnap& a, const TaskSnap& b) {
  if (a.state != b.state || a.depth != b.depth) return false;
  if (a.state == 0 && a.site != b.site) return false;
  for (int k = 0; k < a.depth; ++k)
    if (a.chain[k] != b.chain[k]) return false;
  return true;
}

void write_secs(Out& o, int64_t ns) {
  int64_t ms = ns / 1000000;
  if (ms < 1000) {
    o.dec(static_cast<uint64_t>(ms));
    o.str("ms");
    return;
  }
  o.dec(static_cast<uint64_t>(ms / 1000));
  o.ch('.');
  o.dec(static_cast<uint64_t>((ms % 1000) / 100));
  o.str("s");
}

// Groups the suspended tasks of the answered slots by state, spawn site
// and await chain: with print, writes them; returns the number of groups.
int write_task_groups(Out& o, uint64_t gen, int hi, const int* order, bool print) {
  int ngroups = 0;
  for (int oi = 0; oi < hi; ++oi) {
    Slot& sl = g_slots[order[oi]];
    if (sl.state.load() != 2 || sl.snap_gen.load() != gen) continue;
    for (int t = 0; t < sl.ntasks; ++t) {
      TaskSnap& ts = sl.tasks[t];
      if (ts.shown || ts.state == 1) continue;
      ts.shown = true;
      ++ngroups;
      int count = 1;
      int64_t ids[8] = {ts.id};
      const goc_caller_loc* sites[3] = {ts.site, nullptr, nullptr};
      int nsites = ts.site != nullptr ? 1 : 0;
      bool more_sites = false;
      int64_t longest = ts.since;
      bool one_loop = true;
      for (int oj = oi; oj < hi; ++oj) {
        Slot& s2 = g_slots[order[oj]];
        if (s2.state.load() != 2 || s2.snap_gen.load() != gen) continue;
        for (int u = oj == oi ? t + 1 : 0; u < s2.ntasks; ++u) {
          TaskSnap& t2 = s2.tasks[u];
          if (t2.shown || !task_same(ts, t2)) continue;
          t2.shown = true;
          if (count < 8) ids[count] = t2.id;
          ++count;
          if (t2.since > longest) longest = t2.since;
          bool seen = false;
          for (int k = 0; k < nsites; ++k) seen = seen || sites[k] == t2.site;
          if (!seen && t2.site != nullptr) {
            if (nsites < 3) sites[nsites++] = t2.site;
            else more_sites = true;
          }
          if (t2.loop != ts.loop) one_loop = false;
        }
      }
      if (!print) continue;
      o.ch('\n');
      if (ts.state == 0) {
        o.str(count == 1 ? "a task not yet polled" : "[");
        if (count > 1) {
          o.dec(static_cast<uint64_t>(count));
          o.str(" tasks not yet polled]");
        }
      } else {
        if (count == 1) {
          o.str("task ");
          o.dec(static_cast<uint64_t>(ts.id));
        } else {
          o.str("[");
          o.dec(static_cast<uint64_t>(count));
          o.str(" tasks: ");
          for (int k = 0; k < count && k < 8; ++k) {
            if (k) o.str(", ");
            o.dec(static_cast<uint64_t>(ids[k]));
          }
          if (count > 8) o.str(", ...");
          o.str("]");
        }
        if (one_loop) {
          o.str(" on loop ");
          o.dec(static_cast<uint64_t>(ts.loop));
        }
        o.str(count == 1 ? " waiting for " : " waiting for up to ");
        write_secs(o, longest);
      }
      if (nsites > 0) {
        o.str(" (spawned at ");
        for (int k = 0; k < nsites; ++k) {
          if (k) o.str(", ");
          write_loc(o, sites[k]);
        }
        if (more_sites) o.str(", ...");
        o.str(")");
      }
      o.str(":\n");
      for (int k = 0; k < ts.depth; ++k) {
        o.str("  ");
        o.str(ts.chain[k]->func);
        size_t nl = std::strlen(ts.chain[k]->func);
        o.pad(nl < 28 ? 30 - nl : 2);
        write_loc(o, ts.chain[k]);
        o.ch('\n');
      }
      if (ts.state == 2 && ts.depth == 0) o.str("  (where it waits is unknown)\n");
    }
    if (print && sl.ntasks_all > sl.ntasks) {
      o.str("\n(");
      o.dec(static_cast<uint64_t>(sl.ntasks_all - sl.ntasks));
      o.str(" more tasks of thread ");
      o.dec(sl.num);
      o.str(" not listed)\n");
    } else if (print && sl.ntasks_all < 0) {
      o.str("\n(the tasks of thread ");
      o.dec(sl.num);
      o.str(" were changing: not listed)\n");
    }
  }
  if (!print) {
    for (int oi = 0; oi < hi; ++oi) {
      Slot& sl = g_slots[order[oi]];
      for (int t = 0; sl.tasks != nullptr && t < sl.ntasks; ++t) sl.tasks[t].shown = false;
    }
  }
  return ngroups;
}

void write_threads(Out& o, int self, uintptr_t pc, uintptr_t fp, int skip) {
  if (!snap_lock(1000)) {
    o.str("\n(another snapshot of the threads is in progress)\n");
    return;
  }
  uint64_t gen = snapshot_all(self, pc, fp);
  g_report_gen = gen;
  int hi = g_slot_hi.load();
  int64_t now = mono_ns();
  bool done[kMaxSlots] = {};
  int nthreads = 0, ngroups = 0;
  for (int i = 0; i < hi; ++i) {
    if (i == skip || g_slots[i].state.load() != 2) continue;
    ++nthreads;
  }
  // Count the groups first, for the header.
  for (int i = 0; i < hi; ++i) {
    if (i == skip || done[i] || g_slots[i].state.load() != 2) continue;
    done[i] = true;
    ++ngroups;
    if (g_slots[i].snap_gen.load() != gen) continue;
    for (int j = i + 1; j < hi; ++j) {
      if (j == skip || done[j] || g_slots[j].state.load() != 2 || g_slots[j].snap_gen.load() != gen) continue;
      if (g_slots[j].npcs == g_slots[i].npcs &&
          std::memcmp(g_slots[j].pcs, g_slots[i].pcs, sizeof(uintptr_t) * g_slots[i].npcs) == 0 &&
          (g_slots[j].wait_mu.load() != nullptr) == (g_slots[i].wait_mu.load() != nullptr))
        done[j] = true;
    }
  }
  // Threads in the order of their numbers.
  int order[kMaxSlots];
  for (int i = 0; i < hi; ++i) {
    int k = i;
    while (k > 0 && g_slots[order[k - 1]].num > g_slots[i].num) {
      order[k] = order[k - 1];
      --k;
    }
    order[k] = i;
  }
  int64_t ntasks = 0;
  for (int i = 0; i < hi; ++i)
    if (g_slots[i].state.load() == 2 && g_slots[i].snap_gen.load() == gen && g_slots[i].ntasks_all > 0)
      ntasks += g_slots[i].ntasks_all;
  o.ch('\n');
  if (nthreads == 0) {
    o.str("no other threads");
  } else {
    o.dec(static_cast<uint64_t>(nthreads));
    o.str(nthreads == 1 ? " thread, " : " threads, ");
    o.dec(static_cast<uint64_t>(ngroups));
    o.str(ngroups == 1 ? " distinct stack" : " distinct stacks");
  }
  if (ntasks > 0) {
    int tg = write_task_groups(o, gen, hi, order, false);
    o.str("; ");
    o.dec(static_cast<uint64_t>(ntasks));
    o.str(ntasks == 1 ? " task, " : " tasks, ");
    o.dec(static_cast<uint64_t>(tg));
    o.str(tg == 1 ? " distinct await point" : " distinct await points");
  }
  o.ch('\n');
  for (int i = 0; i < hi; ++i) done[i] = false;
  for (int oi = 0; oi < hi; ++oi) {
    int i = order[oi];
    if (i == skip || done[i] || g_slots[i].state.load() != 2) continue;
    done[i] = true;
    const Slot& sl = g_slots[i];
    o.ch('\n');
    if (sl.snap_gen.load() != gen) {
      o.str("thread ");
      thread_label(o, sl);
      o.str(" did not answer: its stack is unknown\n");
      continue;
    }
    int members[kMaxSlots];
    int nm = 0;
    members[nm++] = i;
    for (int oj = oi + 1; oj < hi; ++oj) {
      int j = order[oj];
      if (j == skip || done[j] || g_slots[j].state.load() != 2 || g_slots[j].snap_gen.load() != gen) continue;
      if (g_slots[j].npcs == sl.npcs && std::memcmp(g_slots[j].pcs, sl.pcs, sizeof(uintptr_t) * sl.npcs) == 0 &&
          (g_slots[j].wait_mu.load() != nullptr) == (sl.wait_mu.load() != nullptr)) {
        done[j] = true;
        members[nm++] = j;
      }
    }
    if (nm == 1) {
      o.str("thread ");
      thread_label(o, sl);
      o.str(" ");
    } else {
      o.str("[");
      o.dec(static_cast<uint64_t>(nm));
      o.str(" threads: ");
      for (int k = 0; k < nm && k < 8; ++k) {
        if (k) o.str(", ");
        o.dec(g_slots[members[k]].num);
      }
      if (nm > 8) o.str(", ...");
      o.str("] ");
    }
    write_state(o, sl, now);
    if (nm == 1 && sl.task_id != 0) {
      o.str(" (polling task ");
      o.dec(static_cast<uint64_t>(sl.task_id));
      o.str(" on loop ");
      o.dec(static_cast<uint64_t>(sl.task_loop));
      o.str(")");
    }
    o.str(":\n");
    write_pcs(o, sl.pcs, sl.npcs);
    if (const goc_caller_loc* site = sl.site.load(); site != nullptr && nm == 1) {
      o.str("created by ");
      o.str(site->func);
      o.str(" at ");
      write_loc(o, site);
      o.ch('\n');
    }
  }
  if (ntasks > 0) write_task_groups(o, gen, hi, order, true);
  // Lock cycles (8.3): follow "waits for a Mutex held by" from each waiter.
  bool reported[kMaxSlots] = {};
  for (int i = 0; i < hi; ++i) {
    if (g_slots[i].state.load() != 2 || g_slots[i].wait_mu.load() == nullptr || reported[i]) continue;
    int chain[16];
    int nc = 0, cur = i, cycle_at = -1;
    while (cur >= 0 && nc < 16) {
      for (int k = 0; k < nc; ++k)
        if (chain[k] == cur) cycle_at = k;
      if (cycle_at >= 0) break;
      chain[nc++] = cur;
      const void* mu = g_slots[cur].wait_mu.load();
      if (mu == nullptr) break;
      cur = slot_of_num(goc_rt::mutex_holder_num(mu), hi);
    }
    if (cycle_at < 0) continue;
    o.str("\npossible deadlock:");
    for (int k = cycle_at; k < nc; ++k) {
      int a = chain[k], b = chain[k + 1 < nc ? k + 1 : cycle_at];
      reported[a] = true;
      o.str(k == cycle_at ? " thread " : ";\n                  thread ");
      o.dec(g_slots[a].num);
      o.str(" waits at ");
      write_user_site(o, g_slots[a]);
      const goc_caller_loc* ms = goc_rt::mutex_site(g_slots[a].wait_mu.load());
      if (ms != nullptr) {
        o.str(" for the Mutex made at ");
        write_loc(o, ms);
      } else {
        o.str(" for a Mutex");
      }
      o.str(", held by thread ");
      o.dec(g_slots[b].num);
    }
    o.ch('\n');
  }
  snap_unlock();
}

// ---- The dying path (Spec22.1.2) ---------------------------
//
// Accuracy first: the program's own output comes out before the report and
// is not lost when it can be helped; when it is lost, the report says so
// and why; a write that cannot finish is abandoned, never hangs the process.

enum { kPanic = 0, kSignal = 1 };
enum { kStageNone = 0, kStageFlushing = 1, kStageReporting = 2 };

struct Report {
  int kind;
  const uint8_t* msg;  // panic: the message (never freed: nothing runs after)
  int64_t len;
  int sig;             // signal: which, where, and in what
  uintptr_t addr, pc, fp;
  uintptr_t caller;  // the faulting function's return address if its frame record is not yet made
  bool overflow;
  uint64_t stack_kb;
  bool in_c;
  const char* c_image;
  bool runtime_pc;
};

Report g_rep;
std::atomic<int> g_stage{kStageNone};
pthread_t g_dying_thread;
const char* g_stdout_note = nullptr;  // why buffered output was dropped

const char* sig_name(int sig);
void write_thread_header(Out& o, const char* what);

void on_alarm(int) { g_deadline_hit = 1; }

// A deadline for the writes that follow: SIGALRM without SA_RESTART turns
// a blocked write(2) into EINTR, which Out::flush and fflush give up on.
void arm_deadline(unsigned seconds) {
  struct sigaction sa{};
  sa.sa_handler = &on_alarm;
  sigemptyset(&sa.sa_mask);
  sa.sa_flags = 0;
  ::sigaction(SIGALRM, &sa, nullptr);
  g_deadline_hit = 0;
  ::alarm(seconds);
}

// Spec 22 1.2 step 2: standard output's buffer, unless another thread is in
// the middle of it for longer than a short wait.
void flush_stdout() {
  g_stage.store(kStageFlushing);
  // A reader that went away must not kill the process with SIGPIPE before
  // the report is out.
  ::signal(SIGPIPE, SIG_IGN);
  bool locked = false;
  for (int i = 0; i < 100; ++i) {
    if (ftrylockfile(stdout) == 0) {
      locked = true;
      break;
    }
    struct timespec ts{0, 1000000};  // another thread mid-write: 1 ms
    ::nanosleep(&ts, nullptr);
  }
  if (!locked) {
    g_stdout_note = "another thread was writing it";
  } else {
    arm_deadline(1);
    int r = std::fflush(stdout);
    ::alarm(0);
    funlockfile(stdout);
    if (r != 0) {
      if (deadline_hit()) g_stdout_note = "writing it did not finish within 1s";
      else if (errno != EPIPE) g_stdout_note = "writing it failed";
    }
  }
  g_stage.store(kStageReporting);
}

// ---- GOCCRASH (Spec34.6.2) ---------------------------------
//
// A JSON copy of the report, written with the same rules: direct writes
// into a fixed buffer, nothing allocated.

char g_crash_dir[512];

// The executable's build ID, as hex: LC_UUID on macOS, the GNU build-id
// note on Linux. Empty if there is none.
void build_id(char* out, size_t cap) {
  out[0] = 0;
  const uint8_t* id = nullptr;
  size_t n = 0;
#if defined(__APPLE__)
  const auto* h = reinterpret_cast<const mach_header_64*>(_dyld_get_image_header(0));
  if (h && h->magic == MH_MAGIC_64) {
    const auto* lc = reinterpret_cast<const load_command*>(h + 1);
    for (uint32_t i = 0; i < h->ncmds; ++i) {
      if (lc->cmd == LC_UUID) {
        id = reinterpret_cast<const uuid_command*>(lc)->uuid;
        n = 16;
        break;
      }
      lc = reinterpret_cast<const load_command*>(reinterpret_cast<const char*>(lc) + lc->cmdsize);
    }
  }
#elif defined(__linux__)
  const auto* ph = reinterpret_cast<const ElfW(Phdr)*>(getauxval(AT_PHDR));
  size_t phn = getauxval(AT_PHNUM);
  uintptr_t bias = 0;
  for (size_t i = 0; ph && i < phn; ++i)
    if (ph[i].p_type == PT_PHDR) bias = reinterpret_cast<uintptr_t>(ph) - ph[i].p_vaddr;
  for (size_t i = 0; ph && i < phn && !id; ++i) {
    if (ph[i].p_type != PT_NOTE) continue;
    const uint8_t* p = reinterpret_cast<const uint8_t*>(bias + ph[i].p_vaddr);
    const uint8_t* end = p + ph[i].p_memsz;
    while (p + 12 <= end) {
      uint32_t nsz, dsz, type;
      std::memcpy(&nsz, p, 4);
      std::memcpy(&dsz, p + 4, 4);
      std::memcpy(&type, p + 8, 4);
      const uint8_t* name = p + 12;
      const uint8_t* desc = name + ((nsz + 3) & ~3u);
      if (desc + dsz > end) break;
      if (type == 3 && nsz == 4 && std::memcmp(name, "GNU", 4) == 0) {
        id = desc;
        n = dsz;
        break;
      }
      p = desc + ((dsz + 3) & ~3u);
    }
  }
#endif
  static const char hx[] = "0123456789abcdef";
  size_t k = 0;
  for (size_t i = 0; id && i < n && k + 2 < cap; ++i) {
    out[k++] = hx[id[i] >> 4];
    out[k++] = hx[id[i] & 15];
  }
  out[k] = 0;
}

void json_str(Out& o, const char* s, size_t n) {
  static const char hx[] = "0123456789abcdef";
  o.ch('"');
  for (size_t i = 0; i < n; ++i) {
    unsigned char c = static_cast<unsigned char>(s[i]);
    if (c == '"' || c == '\\') {
      o.ch('\\');
      o.ch(static_cast<char>(c));
    } else if (c < 0x20) {
      o.str("\\u00");
      o.ch(hx[c >> 4]);
      o.ch(hx[c & 15]);
    } else {
      o.ch(static_cast<char>(c));
    }
  }
  o.ch('"');
}
void json_str(Out& o, const char* s) { json_str(o, s ? s : "", s ? std::strlen(s) : 0); }

// One frame object per pcln frame of the pc (inlined ones first).
void json_frames_at(Out& o, uintptr_t pc, bool fault, bool* first) {
  uintptr_t q = !fault && pc > 0 ? pc - 1 : pc;
  goc_rt::SymInfo si{};
  bool have = goc_rt::sym_lookup(q, &si);
  goc_rt::PclnFrame pf[32];
  int np = goc_rt::pcln_frames(q, pf, 32, nullptr);
  char dn[256];
  for (int i = 0; i < (np > 0 ? np : 1); ++i) {
    if (!*first) o.ch(',');
    *first = false;
    o.str("\n    {\"pc\":\"");
    o.hex(pc);
    o.str("\"");
    if (have && si.main_image && si.image_base <= q) {
      o.str(",\"text_offset\":\"");
      o.hex(q - si.image_base);
      o.str("\"");
    } else if (have) {
      o.str(",\"image\":");
      json_str(o, si.image);
    }
    if (np > 0) {
      o.str(",\"func\":");
      json_str(o, pf[i].name);
      o.str(",\"file\":");
      json_str(o, pf[i].file);
      o.str(",\"line\":");
      o.dec(pf[i].line);
      o.str(",\"col\":");
      o.dec(pf[i].col);
      if (i + 1 < np) o.str(",\"inlined\":true");
    } else if (have && si.name) {
      size_t dl = goc_rt::sym_display_name(si.name, dn, sizeof(dn));
      o.str(",\"func\":");
      json_str(o, dn, dl);
    }
    o.ch('}');
  }
}

// Writes $GOCCRASH/goccrash-<pid>-<time>.json; on failure says so on fd 2.
void json_loc(Out& o, const goc_caller_loc* l) {
  o.str("{\"file\":");
  json_str(o, l->file);
  o.str(",\"line\":");
  o.dec(static_cast<uint64_t>(l->line));
  o.str(",\"col\":");
  o.dec(static_cast<uint64_t>(l->col));
  o.str(",\"func\":");
  json_str(o, l->func);
  o.ch('}');
}

void write_crash_json(Out& err, uintptr_t fault_pc, uintptr_t fp) {
  if (!g_crash_dir[0]) return;
  char path[700];
  size_t k = 0;
  auto add = [&](const char* s) {
    while (*s && k + 1 < sizeof(path)) path[k++] = *s++;
  };
  auto addn = [&](uint64_t v) {
    char t[24];
    int i = 0;
    do {
      t[i++] = static_cast<char>('0' + v % 10);
      v /= 10;
    } while (v);
    while (i > 0 && k + 1 < sizeof(path)) path[k++] = t[--i];
  };
  add(g_crash_dir);
  add("/goccrash-");
  addn(static_cast<uint64_t>(::getpid()));
  add("-");
  addn(static_cast<uint64_t>(::time(nullptr)));
  add(".json");
  path[k] = 0;
  int fd = ::open(path, O_WRONLY | O_CREAT | O_EXCL | O_CLOEXEC, 0644);
  if (fd < 0) {
    int e = errno;
    err.str("(GOCCRASH: cannot write ");
    err.str(path);
    err.str(": ");
    err.str(std::strerror(e));
    err.str(")\n");
    return;
  }
  {
    Out o(fd);
    char id[80];
    build_id(id, sizeof(id));
    o.str("{\"goccrash\":1,\"build_id\":");
    json_str(o, id);
    o.str(",\"compiler\":");
    // Through volatile, as goc_pcln: the definition linked may not be this one.
    const char* volatile cv = goc_compiler_version;
    json_str(o, cv);
#if defined(__APPLE__)
    o.str(",\"os\":\"darwin\"");
#elif defined(__linux__)
    o.str(",\"os\":\"linux\"");
#endif
#if defined(__aarch64__)
    o.str(",\"arch\":\"arm64\"");
#elif defined(__x86_64__)
    o.str(",\"arch\":\"amd64\"");
#endif
    o.str(",\"pid\":");
    o.dec(static_cast<uint64_t>(::getpid()));
    if (g_rep.kind == kPanic) {
      o.str(",\"kind\":\"panic\",\"message\":");
      json_str(o, reinterpret_cast<const char*>(g_rep.msg), g_rep.msg && g_rep.len > 0 ? static_cast<size_t>(g_rep.len) : 0);
    } else {
      o.str(",\"kind\":\"signal\",\"signal\":");
      json_str(o, sig_name(g_rep.sig));
      if (g_rep.sig == SIGSEGV || g_rep.sig == SIGBUS) {
        o.str(",\"addr\":\"");
        o.hex(g_rep.addr);
        o.str("\"");
      }
      if (g_rep.overflow) o.str(",\"stack_overflow\":true");
    }
    if (g_rep.kind == kPanic && t_caller != nullptr) {
      o.str(",\"at\":{\"file\":");
      json_str(o, t_caller->file);
      o.str(",\"line\":");
      o.dec(static_cast<uint64_t>(t_caller->line));
      o.str(",\"col\":");
      o.dec(static_cast<uint64_t>(t_caller->col));
      o.str(",\"func\":");
      json_str(o, t_caller->func);
      o.ch('}');
    }
    if (int n = g_test_len.load(std::memory_order_acquire); n > 0) {
      o.str(",\"test\":");
      json_str(o, g_test_name, static_cast<size_t>(n));
    }
    if (t_task.active) {
      o.str(",\"task\":{\"id\":");
      o.dec(static_cast<uint64_t>(t_task.id));
      o.str(",\"loop\":");
      o.dec(static_cast<uint64_t>(t_task.loop));
      if (t_task.site != nullptr) {
        o.str(",\"spawned_at\":{\"file\":");
        json_str(o, t_task.site->file);
        o.str(",\"line\":");
        o.dec(static_cast<uint64_t>(t_task.site->line));
        o.str(",\"col\":");
        o.dec(static_cast<uint64_t>(t_task.site->col));
        o.ch('}');
      }
      o.ch('}');
    }
    o.str(",\"threads\":[{\"thread\":");
    o.dec(t_thread_num != 0 ? t_thread_num : 1);
    o.str(",\"state\":");
    json_str(o, g_rep.kind == kPanic ? "panicked" : "crashed");
    if (t_spawn_site != nullptr) {
      o.str(",\"created_by\":{\"file\":");
      json_str(o, t_spawn_site->file);
      o.str(",\"line\":");
      o.dec(static_cast<uint64_t>(t_spawn_site->line));
      o.str(",\"col\":");
      o.dec(static_cast<uint64_t>(t_spawn_site->col));
      o.str(",\"func\":");
      json_str(o, t_spawn_site->func);
      o.ch('}');
    }
    o.str(",\"frames\":[");
    // Every frame, raw: no folding, at most 4096 (the text report folds).
    const char* lo = nullptr;
    const char* hi = nullptr;
    bool bounded = goc_rt::thread_known() && goc_rt::thread_stack_bounds(&lo, &hi);
    uintptr_t ulo = reinterpret_cast<uintptr_t>(lo), uhi = reinterpret_cast<uintptr_t>(hi);
    bool first = true;
    if (fault_pc != 0) json_frames_at(o, fault_pc, true, &first);
    for (int walked = 0; fp != 0 && walked < 4096; ++walked) {
      if ((fp & 7) != 0) break;
      if (bounded && (fp < ulo || fp + 16 > uhi)) break;
      if (!bounded && walked > 0) break;
      auto* f = reinterpret_cast<uintptr_t*>(fp);
      uintptr_t next = f[0], ret = f[1];
      if (ret == 0) break;
      json_frames_at(o, ret, false, &first);
      if (next <= fp) break;
      fp = next;
    }
    o.str("\n  ]}");
    // GOCTRACEBACK=all: the other threads and the tasks, from the snapshot
    // the text report took (8.2).
    if (g_all_threads && g_report_gen != 0) {
      int shi = g_slot_hi.load();
      for (int i = 0; i < shi; ++i) {
        const Slot& sl = g_slots[i];
        if (i == t_slot || sl.state.load() != 2 || sl.snap_gen.load() != g_report_gen) continue;
        o.str(",\n  {\"thread\":");
        o.dec(sl.num);
        o.str(",\"state\":");
        json_str(o, sl.wait_mu.load() != nullptr ? "blocked" : "running");
        if (const void* mu = sl.wait_mu.load(); mu != nullptr) {
          o.str(",\"held_by\":");
          o.dec(goc_rt::mutex_holder_num(mu));
        }
        if (sl.task_id != 0) {
          o.str(",\"task\":");
          o.dec(static_cast<uint64_t>(sl.task_id));
        }
        if (const goc_caller_loc* cs = sl.site.load(); cs != nullptr) {
          o.str(",\"created_by\":");
          json_loc(o, cs);
        }
        o.str(",\"frames\":[");
        bool f1 = true;
        for (int k = 0; k < sl.npcs; ++k) json_frames_at(o, sl.pcs[k], k == 0, &f1);
        o.str("\n  ]}");
      }
      o.str("],\"tasks\":[");
      bool firstt = true;
      for (int i = 0; i < shi; ++i) {
        const Slot& sl = g_slots[i];
        if (sl.state.load() != 2 || sl.snap_gen.load() != g_report_gen) continue;
        for (int t = 0; t < sl.ntasks; ++t) {
          const TaskSnap& ts = sl.tasks[t];
          if (ts.state == 1) continue;  // on its thread's stack
          o.str(firstt ? "\n  {\"task\":" : ",\n  {\"task\":");
          firstt = false;
          o.dec(static_cast<uint64_t>(ts.id));
          o.str(",\"loop\":");
          o.dec(static_cast<uint64_t>(ts.loop));
          o.str(",\"thread\":");
          o.dec(sl.num);
          o.str(",\"state\":");
          json_str(o, ts.state == 0 ? "not yet polled" : "waiting");
          if (ts.site != nullptr) {
            o.str(",\"spawned_at\":");
            json_loc(o, ts.site);
          }
          o.str(",\"awaits\":[");
          for (int k = 0; k < ts.depth; ++k) {
            if (k) o.ch(',');
            json_loc(o, ts.chain[k]);
          }
          o.str("]}");
        }
      }
      o.str("]}\n");
    } else {
      o.str("]}\n");
    }
  }
  ::close(fd);
  err.str("(crash report written to ");
  err.str(path);
  err.str(")\n");
}

void write_report() {
  g_stage.store(kStageReporting);
  arm_deadline(2);
  Out o(2);
  if (g_rep.kind == kPanic) {
    o.str("panic: ");
    if (g_rep.msg && g_rep.len > 0) o.put(reinterpret_cast<const char*>(g_rep.msg), static_cast<size_t>(g_rep.len));
    o.ch('\n');
  } else if (g_rep.overflow) {
    o.str("fatal: stack overflow (stack size ");
    o.dec(g_rep.stack_kb);
    o.str(" KiB)\n");
  } else {
    o.str("fatal: ");
    o.str(sig_name(g_rep.sig));
    if (g_rep.sig == SIGSEGV || g_rep.sig == SIGBUS) {
      o.str(" (invalid memory access at ");
      o.hex(g_rep.addr);
      o.str(")");
    }
    if (g_rep.in_c) {
      o.str(" in C code (");
      o.str(base_name(g_rep.c_image));
      o.str(")");
    } else if (!g_rep.runtime_pc) {
      o.str("\n  goc code does not fault by itself: this is a bug in unsafe code, C code it "
            "called, or the compiler");
    }
    o.ch('\n');
  }
  if (g_stdout_note && g_stage.load() == kStageReporting) {
    o.str("(buffered standard output was dropped: ");
    o.str(g_stdout_note);
    o.str(")\n");
  }
  if (g_rep.kind == kPanic && t_caller != nullptr) {
    o.str("  at ");
    write_loc(o, t_caller);
    if (t_caller->func[0]) {
      o.str(" in ");
      o.str(t_caller->func);
    }
    o.ch('\n');
  }
  if (int n = g_test_len.load(std::memory_order_acquire); n > 0) {
    o.str("  in test ");
    o.put(g_test_name, static_cast<size_t>(n));
    o.ch('\n');
  }
  if (g_traceback > 0) {
    if (g_rep.kind == kPanic) {
      if (t_task.active) write_task_header(o, "panicked");
      else write_thread_header(o, "panicked");
      write_stack(o, 0, g_rep.fp, false);
      if (t_spawn_site != nullptr) {
        o.str("created by ");
        o.str(t_spawn_site->func);
        o.str(" at ");
        write_loc(o, t_spawn_site);
        o.ch('\n');
      }
    } else {
      const char* what = g_rep.overflow ? "overflowed its stack" : "crashed";
      if (t_task.active) write_task_header(o, what);
      else write_thread_header(o, what);
      write_stack(o, g_rep.pc, g_rep.fp, true, g_rep.caller);
    }
    if (g_all_threads) {
      o.str("\nthe other threads:");
      write_threads(o, -1, 0, 0, t_slot);
    }
  }
  write_crash_json(o, g_rep.kind == kPanic ? 0 : g_rep.pc, g_rep.fp);
}

// goc symbolize (Spec34.6.2): the binary that crashed, started with
// GOC_SYMBOLIZE=<report>, prints the report's frames from its own goc.pcln
// and exits instead of running.
[[noreturn]] void symbolize_report(const char* path) {
  Out o(1);
  int fd = ::open(path, O_RDONLY | O_CLOEXEC);
  struct stat st{};
  if (fd < 0 || ::fstat(fd, &st) != 0 || st.st_size <= 0) {
    o.str("goc symbolize: cannot read ");
    o.str(path);
    o.ch('\n');
    o.flush();
    ::_exit(1);
  }
  size_t len = static_cast<size_t>(st.st_size);
  void* m = ::mmap(nullptr, len, PROT_READ, MAP_PRIVATE, fd, 0);
  ::close(fd);
  if (m == MAP_FAILED) ::_exit(1);
  const char* b = static_cast<const char*>(m);
  const char* e = b + len;
  auto find = [&](const char* from, const char* key) -> const char* {
    size_t kl = std::strlen(key);
    for (const char* p = from; p + kl <= e; ++p)
      if (std::memcmp(p, key, kl) == 0) return p + kl;
    return nullptr;
  };
  char id[80];
  build_id(id, sizeof(id));
  const char* rid = find(b, "\"build_id\":\"");
  size_t rl = 0;
  while (rid && rid + rl < e && rid[rl] != '"') ++rl;
  if (!rid || rl != std::strlen(id) || std::memcmp(rid, id, rl) != 0) {
    o.str("goc symbolize: the report is from build ");
    if (rid) o.put(rid, rl);
    o.str(", this binary is build ");
    o.str(id[0] ? id : "(none)");
    o.ch('\n');
    o.flush();
    ::_exit(1);
  }
  goc_rt::SymInfo self{};
  goc_rt::sym_lookup(reinterpret_cast<uintptr_t>(&symbolize_report), &self);
  // Header: the report's kind and message as written there.
  if (const char* k = find(b, "\"kind\":")) {
    const char* q = k;
    while (q < e && *q != ',' && *q != '}') ++q;
    o.str("kind ");
    o.put(k, static_cast<size_t>(q - k));
    if (const char* msg = find(b, "\"message\":")) {
      const char* r = msg + 1;
      while (r < e && !(*r == '"' && r[-1] != '\\')) ++r;
      o.str(", message ");
      o.put(msg, static_cast<size_t>(r + 1 - msg));
    }
    o.ch('\n');
  }
  uint64_t last = ~0ull;
  for (const char* p = find(b, "\"frames\":["); p != nullptr;) {
    const char* fr = find(p, "{\"pc\":");
    if (!fr) break;
    // GOCTRACEBACK=all: the other threads follow the failing one.
    if (const char* th = find(p, "{\"thread\":"); th != nullptr && th < fr) {
      o.str("\nthread ");
      const char* d = th;
      while (d < e && *d >= '0' && *d <= '9') ++d;
      o.put(th, static_cast<size_t>(d - th));
      o.str(":\n");
      last = ~0ull;
    }
    const char* close = fr;
    while (close < e && *close != '}') ++close;
    const char* to = find(fr, "\"text_offset\":\"0x");
    if (to && to < close) {
      uint64_t off = 0;
      for (const char* h = to; h < e && *h != '"'; ++h) {
        char c = *h;
        off = off * 16 + static_cast<uint64_t>(c <= '9' ? c - '0' : (c | 32) - 'a' + 10);
      }
      bool is_main = false;
      uintptr_t fstart = 0;
      // The runtime's frames stay hidden, as in the report (4.2).
      bool hidden = g_traceback < 2 && frame_hidden(self.image_base + off, &is_main, &fstart);
      if (off != last && !hidden) {
        Line l{self.image_base + off, 0, 1, true};
        write_frame(o, l);
      }
      last = off;
    } else if (g_traceback >= 2) {
      // Not in the executable (a shared library's frame): as reported.
      const char* obj = fr - std::strlen("{\"pc\":");
      o.str("  ");
      o.put(obj, static_cast<size_t>(close + 1 - obj));
      o.ch('\n');
      last = ~0ull;
    }
    p = close;
  }
  o.flush();
  ::_exit(0);
}

// ---- Fatal signals (Spec34.5) -----------------------------------------

const char* sig_name(int sig) {
  switch (sig) {
    case SIGSEGV: return "SIGSEGV";
    case SIGBUS: return "SIGBUS";
    case SIGFPE: return "SIGFPE";
    case SIGILL: return "SIGILL";
    default: return "signal";
  }
}

const int kFatal[] = {SIGSEGV, SIGBUS, SIGFPE, SIGILL};

bool g_quit_exit = false;
std::atomic<bool> g_quitting{false};

void on_quit(int, siginfo_t*, void* uctx) {
  int saved = errno;
  if (g_quitting.exchange(true)) return;  // one snapshot at a time
  uintptr_t pc = 0, fp = 0;
  uc_pc_fp(uctx, &pc, &fp);
  {
    Out o(2);
    o.str("SIGQUIT: the threads at this moment");
    if (!g_quit_exit) o.str(" (the program goes on; GOCQUIT=exit ends it)");
    write_threads(o, t_slot, pc, fp, -1);
    o.ch('\n');
  }
  if (g_quit_exit) {
    flush_stdout();
    ::_exit(2);
  }
  g_quitting.store(false);
  errno = saved;
}

void on_fatal(int sig, siginfo_t* info, void* uctx) {
  int expected = 0;
  if (!g_dying.compare_exchange_strong(expected, 1)) {
    // Flushing standard output crashed (a corrupt buffer): the report is
    // still owed, with what happened to the output.
    if (g_stage.load() == kStageFlushing && pthread_equal(pthread_self(), g_dying_thread)) {
      g_stage.store(kStageReporting);
      g_stdout_note = "writing it crashed";
      write_report();
    }
    // Otherwise another thread is reporting, or the report itself crashed:
    // end now, with spec 22's exit code.
    ::_exit(2);
  }
  g_dying_thread = pthread_self();
  uintptr_t pc = 0, fp = 0, sp = 0;
  auto* uc = static_cast<ucontext_t*>(uctx);
#if defined(__APPLE__) && defined(__aarch64__)
  pc = uc->uc_mcontext->__ss.__pc;
  fp = uc->uc_mcontext->__ss.__fp;
  sp = uc->uc_mcontext->__ss.__sp;
#elif defined(__APPLE__) && defined(__x86_64__)
  pc = uc->uc_mcontext->__ss.__rip;
  fp = uc->uc_mcontext->__ss.__rbp;
  sp = uc->uc_mcontext->__ss.__rsp;
#elif defined(__linux__) && defined(__x86_64__)
  pc = static_cast<uintptr_t>(uc->uc_mcontext.gregs[REG_RIP]);
  fp = static_cast<uintptr_t>(uc->uc_mcontext.gregs[REG_RBP]);
  sp = static_cast<uintptr_t>(uc->uc_mcontext.gregs[REG_RSP]);
#elif defined(__linux__) && defined(__aarch64__)
  pc = uc->uc_mcontext.pc;
  fp = uc->uc_mcontext.regs[29];
  sp = uc->uc_mcontext.sp;
#else
  (void)uc;
#endif
  uintptr_t addr = reinterpret_cast<uintptr_t>(info ? info->si_addr : nullptr);
  const char* lo = nullptr;
  const char* hi = nullptr;
  bool overflow = false;
  if ((sig == SIGSEGV || sig == SIGBUS) && goc_rt::thread_known() &&
      goc_rt::thread_stack_bounds(&lo, &hi)) {
    uintptr_t ulo = reinterpret_cast<uintptr_t>(lo);
    // The guard page lies just below the stack; the faulting store or the
    // stack pointer lands there.
    overflow = (addr < ulo + 64 * 1024 && addr + 1024 * 1024 >= ulo) ||
               (sp != 0 && sp < ulo + 16 * 1024);
  }
  goc_rt::SymInfo si{};
  bool in_c = goc_rt::sym_lookup(pc, &si) && !si.main_image;
  g_rep.kind = kSignal;
  g_rep.sig = sig;
  g_rep.addr = addr;
  g_rep.pc = pc;
  g_rep.fp = fp;
  g_rep.caller = prologue_caller(uctx, pc, sp);
  g_rep.overflow = overflow;
  g_rep.stack_kb = overflow ? (reinterpret_cast<uintptr_t>(hi) - reinterpret_cast<uintptr_t>(lo)) >> 10 : 0;
  g_rep.in_c = in_c;
  g_rep.c_image = in_c ? si.image : nullptr;
  g_rep.runtime_pc = !in_c && si.name && is_runtime_frame(si.name);
  if (in_c && !overflow) {
    // A fault inside C code may be inside stdio itself, with standard
    // output's buffer half updated: report first, then try the output.
    write_report();
    flush_stdout();
    if (g_stdout_note) {
      Out o(2);
      o.str("(buffered standard output was dropped: ");
      o.str(g_stdout_note);
      o.str(")\n");
    }
  } else {
    flush_stdout();
    write_report();
  }
  if (g_crash) {
    // GOCTRACEBACK=crash: let the default action make a core dump.
    struct sigaction sa{};
    sa.sa_handler = SIG_DFL;
    sigemptyset(&sa.sa_mask);
    ::sigaction(sig, &sa, nullptr);
    return;
  }
  ::_exit(2);
}

constexpr size_t kAltStack = 64 * 1024;

void install_altstack() {
  stack_t cur{};
  if (::sigaltstack(nullptr, &cur) == 0 && (cur.ss_flags & SS_DISABLE) == 0) return;
  void* m = ::mmap(nullptr, kAltStack, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANON, -1, 0);
  if (m == MAP_FAILED) return;
  stack_t ss{};
  ss.ss_sp = m;
  ss.ss_size = kAltStack;
  ss.ss_flags = 0;
  if (::sigaltstack(&ss, nullptr) != 0) ::munmap(m, kAltStack);
  // A thread's alternate stack is never freed: the runtime's threads are
  // few, and freeing it at thread exit would race a late signal.
}

__attribute__((constructor)) void trace_init() {
  if (const char* cd = std::getenv("GOCCRASH"); cd && *cd && std::strlen(cd) < sizeof(g_crash_dir))
    std::strcpy(g_crash_dir, cd);
  pthread_getname_np(pthread_self(), g_process_thread_name, sizeof(g_process_thread_name));
  const char* tb = std::getenv("GOCTRACEBACK");
  if (tb) {
    if (std::strcmp(tb, "none") == 0 || std::strcmp(tb, "0") == 0) g_traceback = 0;
    else if (std::strcmp(tb, "system") == 0 || std::strcmp(tb, "2") == 0) g_traceback = 2;
    else if (std::strcmp(tb, "crash") == 0) g_crash = g_all_threads = true;
    else if (std::strcmp(tb, "all") == 0) g_all_threads = true;
  }
  if (const char* sym = std::getenv("GOC_SYMBOLIZE"); sym && *sym) symbolize_report(sym);
  install_altstack();
  for (int sig : kFatal) {
    struct sigaction old{};
    if (::sigaction(sig, nullptr, &old) != 0) continue;
    // A handler installed before us (a C library's constructor) stays.
    if ((old.sa_flags & SA_SIGINFO) != 0 ? old.sa_sigaction != nullptr
                                          : old.sa_handler != SIG_DFL) {
      continue;
    }
    struct sigaction sa{};
    sa.sa_sigaction = &on_fatal;
    sigemptyset(&sa.sa_mask);
    sa.sa_flags = SA_SIGINFO | SA_ONSTACK;
    ::sigaction(sig, &sa, nullptr);
  }
  // Snapshots (8.2): SIGURG asks a thread for its stack; SIGQUIT prints
  // every thread's and goes on (GOCQUIT=exit: then exits with 2).
  if (t_thread_num == 0) t_thread_num = 1;
#if defined(__APPLE__)
  {
    mach_timebase_info_data_t tb{};
    if (mach_timebase_info(&tb) == 0 && tb.denom != 0) {
      g_tb_numer = tb.numer;
      g_tb_denom = tb.denom;
    }
  }
#endif
  slot_register();
  {
    goc_rt::SymInfo self{};
    if (goc_rt::sym_lookup(reinterpret_cast<uintptr_t>(&outside_executable), &self)) {
      g_exe_lo = self.image_base;
      g_exe_hi = self.image_end;
    }
  }
  {
    struct sigaction sa{};
    sa.sa_sigaction = &on_snap;
    sigemptyset(&sa.sa_mask);
    sa.sa_flags = SA_SIGINFO | SA_ONSTACK | SA_RESTART;
    ::sigaction(kSnapSig, &sa, nullptr);
  }
  {
    struct sigaction old{};
    if (::sigaction(SIGQUIT, nullptr, &old) == 0 && (old.sa_flags & SA_SIGINFO) == 0 &&
        old.sa_handler == SIG_DFL) {
      const char* q = std::getenv("GOCQUIT");
      g_quit_exit = q && std::strcmp(q, "exit") == 0;
      struct sigaction sa{};
      sa.sa_sigaction = &on_quit;
      sigemptyset(&sa.sa_mask);
      sa.sa_flags = SA_SIGINFO | SA_ONSTACK | SA_RESTART;
      ::sigaction(SIGQUIT, &sa, nullptr);
    }
  }
}

}  // namespace

namespace goc_rt {

bool sym_lookup(uintptr_t pc, SymInfo* r) {
#if defined(__APPLE__)
  return macho_lookup(pc, r);
#elif defined(__linux__)
  return elf_lookup(pc, r);
#else
  (void)pc;
  (void)r;
  return false;
#endif
}

bool pcln_present() { return pcln().ok; }

int pcln_frames(uintptr_t pc, PclnFrame* out, int max, uintptr_t* func_start) {
  const Pcln& t = pcln();
  PclnFunc f{};
  if (!pcln_find(t, pc, &f) || max <= 0) return 0;
  if (func_start) *func_start = f.start;
  if (uint64_t(t.blobs_off) + f.blob + f.blob_len > t.strs_off) return 0;
  const char* fname = pcln_str_at(t, f.name);
  const char* ffile = pcln_file(t, f.file);
  Varints v{t.data + t.blobs_off + f.blob, t.data + t.blobs_off + f.blob + f.blob_len};
  uint64_t ninl = v.next();
  Varints nodes = v;
  for (uint64_t i = 0; i < ninl * 5 && v.ok; ++i) v.next();
  // The row covering pc: the last whose offset is at most pc's.
  uint64_t target = pc - f.start, off = 0, node = 0, line = 0, col = 0;
  int64_t cur_line = 0;
  bool found = false;
  while (v.ok && v.p < v.end) {
    uint64_t d = v.next() * t.quantum, lz = v.next();
    uint64_t nd = (lz & 1) ? v.next() : node, c = v.next();
    uint64_t zl = lz >> 1;
    if (!v.ok || off + d > target) break;
    off += d;
    cur_line += static_cast<int64_t>((zl >> 1) ^ (~(zl & 1) + 1));
    node = nd;
    line = static_cast<uint64_t>(cur_line);
    col = c;
    found = true;
  }
  int n = 0;
  if (!found) {
    out[n++] = PclnFrame{fname, ffile, 0, 0};
    return n;
  }
  // Innermost frame first, then each frame it was inlined into.
  PclnInl in{};
  bool inl = node != 0 && pcln_inl(nodes, ninl, node, &in);
  out[n++] = PclnFrame{inl ? pcln_str_num(t, in.name) : fname, inl ? pcln_file(t, in.file) : ffile,
                       static_cast<uint32_t>(line), static_cast<uint32_t>(col)};
  for (int guard = 0; inl && n < max && guard < 256; ++guard) {
    PclnInl parent{};
    bool pinl = in.parent != 0 && pcln_inl(nodes, ninl, in.parent, &parent);
    out[n++] = PclnFrame{pinl ? pcln_str_num(t, parent.name) : fname,
                         pinl ? pcln_file(t, parent.file) : ffile,
                         static_cast<uint32_t>(in.line), static_cast<uint32_t>(in.col)};
    if (!pinl) break;
    in = parent;
  }
  return n;
}

// goc_main__Point_at -> main.Point.at, goc_main -> main.main,
// goc_example_com_app_geom__Area -> example_com_app_geom.Area (the import
// path's punctuation is lost in the link name; goc.pcln will carry the real
// name, Spec34.3.1). Generic instances (__T<id>) print as [...].
size_t sym_display_name(const char* link, char* out, size_t cap) {
  size_t n = 0;
  auto put = [&](const char* s, size_t len) {
    for (size_t i = 0; i < len && n + 1 < cap; ++i) out[n++] = s[i];
  };
  if (cap == 0) return 0;
  if (std::strcmp(link, "goc_main") == 0) {
    put("main.main", 9);
  } else if (is_closure(link)) {
    put("func#", 5);
    const char* d = std::strrchr(link, '_') + 1;
    put(d, std::strlen(d));
  } else if (starts_with(link, "goc_") && !is_runtime_frame(link)) {
    const char* pkg = link + 4;
    const char* sep = std::strstr(pkg, "__");
    put(pkg, static_cast<size_t>(sep - pkg));
    put(".", 1);
    const char* rest = sep + 2;
    // Instances and wrappers: <name>__T<id>... / __P...
    const char* tail = std::strstr(rest, "__");
    size_t rlen = tail ? static_cast<size_t>(tail - rest) : std::strlen(rest);
    // Type_method: goc names are camelCase, so one '_' splits them.
    const char* us = static_cast<const char*>(std::memchr(rest, '_', rlen));
    if (us && us != rest && us + 1 < rest + rlen &&
        std::memchr(us + 1, '_', static_cast<size_t>(rest + rlen - us - 1)) == nullptr) {
      put(rest, static_cast<size_t>(us - rest));
      put(".", 1);
      put(us + 1, static_cast<size_t>(rest + rlen - us - 1));
    } else {
      put(rest, rlen);
    }
    if (tail && tail[2] == 'T') put("[...]", 5);
  } else {
    put(link, std::strlen(link));
  }
  out[n] = 0;
  return n;
}

// Called by goc_panic after its message: the traceback of this thread, or
// nothing when another thread is already reporting (spec 22 1.3).
bool trace_begin_dying() {
  int expected = 0;
  return g_dying.compare_exchange_strong(expected, 1);
}

// goc_panic (spec 22 1.2): standard output first, then the report, then
// _exit(2). Only one thread reports; any other stops here (22 1.3).
[[noreturn]] void die_panic(const uint8_t* msg, int64_t len) {
  if (!trace_begin_dying()) {
    for (;;) ::pause();
  }
  g_dying_thread = pthread_self();
  g_rep.kind = kPanic;
  g_rep.msg = msg;
  g_rep.len = len;
  g_rep.fp = reinterpret_cast<uintptr_t>(__builtin_frame_address(0));
  flush_stdout();
  write_report();
  ::_exit(2);
}

void trace_set_spawn_site(const goc_caller_loc* site) {
  t_spawn_site = site;
  if (t_slot >= 0) g_slots[t_slot].site.store(site);
}

void trace_thread_started() {
  if (t_thread_num == 0) t_thread_num = g_next_thread.fetch_add(1);
  install_altstack();
  slot_register();
}

void trace_thread_exiting() { slot_unregister(); }

uint64_t trace_thread_num() { return t_thread_num; }

void trace_wait_begin(const void* mu) {
  if (t_slot < 0) return;
  g_slots[t_slot].wait_since.store(mono_ns());
  g_slots[t_slot].wait_mu.store(mu, std::memory_order_release);
}

void trace_wait_end() {
  if (t_slot >= 0) g_slots[t_slot].wait_mu.store(nullptr, std::memory_order_release);
}

// The text snapshot for debug.WriteThreads (8.2): an ordinary call, so it
// goes to a memory buffer.
void trace_write_threads(std::string* out) {
  Out o(out);
  write_threads(o, t_slot, 0, reinterpret_cast<uintptr_t>(__builtin_frame_address(0)), -1);
}

// Formats the current thread's stack trace starting from fp into out,
// used by runtime.Catch to attach a traceback to the recovered error.
void trace_write_stack(std::string* out, uintptr_t fp) {
  Out o(out);
  write_stack(o, 0, fp, false);
}

// A task being polled: its stack is its thread's (the threads profile).
const goc_caller_loc k_task_running{"", "(task being polled)", 0, 0};
const goc_caller_loc* const k_running_chain[1] = {&k_task_running};
const goc_caller_loc k_task_new{"", "(task not yet polled)", 0, 0};
const goc_caller_loc* const k_new_chain[1] = {&k_task_new};
const goc_caller_loc k_task_unknown{"", "(where it waits is unknown)", 0, 0};
const goc_caller_loc* const k_unknown_chain[1] = {&k_task_unknown};

// Every task's await chain, for the tasks profile (9.3).
void trace_each_task(void (*f)(void*, const goc_caller_loc* const*, int, const void*), void* arg) {
  if (!snap_lock(100)) return;
  uint64_t gen = snapshot_all(t_slot, 0, reinterpret_cast<uintptr_t>(__builtin_frame_address(0)));
  int hi = g_slot_hi.load();
  for (int i = 0; i < hi; ++i) {
    const Slot& sl = g_slots[i];
    if (sl.state.load() != 2 || sl.snap_gen.load() != gen) continue;
    for (int t = 0; t < sl.ntasks; ++t) {
      const TaskSnap& ts = sl.tasks[t];
      if (ts.state == 1) f(arg, k_running_chain, 1, ts.labels);
      else if (ts.state == 0) f(arg, k_new_chain, 1, ts.labels);
      else if (ts.depth == 0) f(arg, k_unknown_chain, 1, ts.labels);
      else f(arg, ts.chain, ts.depth, ts.labels);
    }
  }
  snap_unlock();
}

// Every thread's stack, for the threads profile (9.3): calls f once per
// thread with its pcs.
void trace_each_stack(void (*f)(void*, const uintptr_t*, int, const void*), void* arg) {
  if (!snap_lock(100)) return;
  uint64_t gen = snapshot_all(t_slot, 0, reinterpret_cast<uintptr_t>(__builtin_frame_address(0)));
  int hi = g_slot_hi.load();
  for (int i = 0; i < hi; ++i)
    if (g_slots[i].state.load() == 2 && g_slots[i].snap_gen.load() == gen)
      f(arg, g_slots[i].pcs, g_slots[i].npcs, g_slots[i].labels);
  snap_unlock();
}

}  // namespace goc_rt

extern "C" void goc_set_caller(const goc_caller_loc* loc) { t_caller = loc; }

// std/debug's WriteThreads (Spec34.8.2): the SIGQUIT snapshot as a string.
extern "C" void goc_debug_write_threads(GocString* out) {
  std::string s;
  goc_rt::trace_write_threads(&s);
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(s.data()), static_cast<int64_t>(s.size()), out);
}

// An executor around each poll (Spec34.8.1): the report names the task.
// The task's labels (Spec34.9.6) are the thread's while it runs; Leave
// gives back the set the task ends its poll with, for the next Enter.
//
// reg is the task's entry in its thread's list (goc_task_start): Enter
// charges the time it waited to its await sites (the await profile, the
// execution trace); Leave records where it is suspended now.
thread_local int64_t t_poll_start = 0;

extern "C" const void* goc_task_enter(const goc_caller_loc* site, goc_int id, goc_int loop, const void* labels, void* regp) {
  t_task = TaskCtx{id, loop, site, true};
  auto* r = static_cast<TaskReg*>(regp);
  bool tr = goc_rt::exectrace_on();
  if (r != nullptr) {
    if (r->state == 2 && r->nchain > 0 && r->since_mono && (tr || goc_rt::prof_await_on())) {
      int64_t now = mono_ns();
      if (goc_rt::prof_await_on()) goc_rt::prof_await_record(r->chain, r->nchain, now - r->since);
      if (tr) goc_rt::exectrace_event(2, r->since, now, id, loop, r->chain[0], r->site);
    }
    r->id = id;
    r->loop = loop;
    r->state = 1;
  }
  if (tr) t_poll_start = mono_ns();
  return goc_rt::prof_labels_swap(labels);
}

void task_unlink(TaskReg* r) {
  t_tasks_busy = 1;
  std::atomic_signal_fence(std::memory_order_seq_cst);
  if (r->prev) r->prev->next = r->next;
  else t_tasks = r->next;
  if (r->next) r->next->prev = r->prev;
  std::atomic_signal_fence(std::memory_order_seq_cst);
  t_tasks_busy = 0;
  if (t_tasks_nfree < 256) {
    r->next = t_tasks_free;
    t_tasks_free = r;
    ++t_tasks_nfree;
  } else {
    std::free(r->chain);
    std::free(r);
  }
}

extern "C" void goc_task_end(void* regp) {
  auto* r = static_cast<TaskReg*>(regp);
  if (r == nullptr) return;
  if (goc_rt::exectrace_on()) {
    int64_t now = mono_ns();
    goc_rt::exectrace_event(6, now, now, r->id, r->loop, r->site, nullptr);
  }
  if (r->owner == &t_tasks) {
    task_unlink(r);
  } else {
    r->h = nullptr;
    r->dead = true;  // its thread unlinks it
    g_tasks_dead.fetch_add(1, std::memory_order_relaxed);
  }
}

extern "C" const void* goc_task_leave(const void* thread_labels, void* regp, bool done) {
  t_task.active = false;
  const void* mine = goc_rt::prof_labels_swap(thread_labels);
  auto* r = static_cast<TaskReg*>(regp);
  bool tr = goc_rt::exectrace_on();
  if (r != nullptr) {
    if (!done) {
      r->labels = mine;
      r->nchain = 0;
      if (tr || goc_rt::prof_await_on()) {
        if (r->chain == nullptr)
          r->chain = static_cast<const goc_caller_loc**>(std::malloc(sizeof(goc_caller_loc*) * kTaskDepth));
        if (r->chain != nullptr) r->nchain = await_chain(r->h, r->chain);
        r->since = mono_ns();
        r->since_mono = true;
      } else {
        r->since = task_clock();
        r->since_mono = false;
      }
      r->state = 2;
    }
    if (tr && t_poll_start != 0)
      goc_rt::exectrace_event(1, t_poll_start, mono_ns(), r->id, r->loop, r->site, done ? nullptr : (r->nchain > 0 ? r->chain[0] : nullptr));
    if (done) goc_task_end(r);
  }
  t_poll_start = 0;
  return mine;
}

// future.Task.Start: the task is in this thread's list until it ends.
extern "C" void* goc_task_start(void* h, const goc_caller_loc* site, const void* labels) {
  // Tasks that ended on another thread (rare: a frame dropped elsewhere).
  if (g_tasks_dead.load(std::memory_order_relaxed) > 0) {
    for (TaskReg* r = t_tasks; r != nullptr;) {
      TaskReg* nx = r->next;
      if (r->dead) {
        task_unlink(r);
        g_tasks_dead.fetch_sub(1, std::memory_order_relaxed);
      }
      r = nx;
    }
  }
  if (t_slot >= 0 && g_slots[t_slot].tasks == nullptr)
    g_slots[t_slot].tasks = static_cast<TaskSnap*>(std::calloc(kTaskSnap, sizeof(TaskSnap)));
  TaskReg* r = t_tasks_free;
  if (r != nullptr) {
    t_tasks_free = r->next;
    --t_tasks_nfree;
  } else {
    r = static_cast<TaskReg*>(std::malloc(sizeof(TaskReg)));
    if (r == nullptr) return nullptr;
    r->chain = nullptr;
  }
  r->id = r->loop = 0;
  r->state = 0;
  r->since = 0;
  r->since_mono = false;
  r->nchain = 0;
  r->dead = false;
  r->prev = nullptr;
  r->h = h;
  r->site = site;
  r->labels = labels;
  r->owner = &t_tasks;
  t_tasks_busy = 1;
  std::atomic_signal_fence(std::memory_order_seq_cst);
  r->next = t_tasks;
  if (t_tasks) t_tasks->prev = r;
  t_tasks = r;
  std::atomic_signal_fence(std::memory_order_seq_cst);
  t_tasks_busy = 0;
  if (goc_rt::exectrace_on()) {
    int64_t now = mono_ns();
    goc_rt::exectrace_event(3, now, now, 0, 0, site, nullptr);
  }
  return r;
}

// testing.M around each test and example: kind 0 starts NAME, 1 ends it.
extern "C" void goc_test_event(int64_t kind, const GocString* name) {
  size_t n = name && name->len > 0 ? static_cast<size_t>(name->len) : 0;
  if (n > sizeof(g_test_name)) n = sizeof(g_test_name);
  if (kind == 0) {
    g_test_len.store(0, std::memory_order_release);
    if (n) std::memcpy(g_test_name, name->data, n);
    g_test_len.store(static_cast<int>(n), std::memory_order_release);
  } else {
    g_test_len.store(0, std::memory_order_release);
  }
  if (g_test_fd == -2) {
    const char* path = std::getenv("GOC_TEST_STATE");
    g_test_fd = path && *path ? ::open(path, O_WRONLY | O_APPEND | O_CREAT | O_CLOEXEC, 0644) : -1;
  }
  if (g_test_fd < 0) return;
  char line[sizeof(g_test_name) + 8];
  size_t k = 0;
  const char* tag = kind == 0 ? "start " : "end ";
  for (const char* c = tag; *c; ++c) line[k++] = *c;
  std::memcpy(line + k, name->data, n);
  k += n;
  line[k++] = '\n';
  (void)!::write(g_test_fd, line, k);
}

#endif  // __wasi__
