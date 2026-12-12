// rt_core / rt_json / rt_thread regression checks,
// through the C ABI, built against the ASan runtime by scripts/rt_stress.sh.
// Each case prints "ok" or what went wrong; the program exits non-zero on
// any failure (or ASan aborts it).
#include "goc_rt.h"

#include <atomic>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <fcntl.h>
#include <string>
#include <sys/stat.h>
#include <thread>
#include <unistd.h>
#include <vector>

// Declared by codegen, not in goc_rt.h; same layout as rt_json.cpp.
typedef struct GocJsonReader {
  const uint8_t* data;
  int64_t len;
  int64_t pos;
  GocError err;
} GocJsonReader;
extern "C" {
void goc_json_read_str(GocJsonReader* r, GocString* out);
int64_t goc_json_read_int(GocJsonReader* r);
double goc_json_read_float(GocJsonReader* r);
void goc_json_skip_value(GocJsonReader* r);
void goc_fmt_quote(const GocString* s, GocString* out);
uint32_t goc_atomic_u32_load(const uint32_t* p);
void goc_atomic_u32_store(uint32_t* p, uint32_t v);
uint32_t goc_atomic_u32_add(uint32_t* p, uint32_t delta);
uint32_t goc_atomic_u32_swap(uint32_t* p, uint32_t v);
bool goc_atomic_u32_cas(uint32_t* p, uint32_t expected, uint32_t desired);
}

namespace {

int g_failed = 0;

void check(bool ok, const char* what) {
  if (!ok) {
    std::printf("core_test: FAILED: %s\n", what);
    g_failed++;
  }
}

std::string str(const GocString& s) {
  return std::string(reinterpret_cast<const char*>(s.data), static_cast<size_t>(s.len));
}

GocString gs(const char* s) {
  GocString out;
  goc_str_from_bytes(reinterpret_cast<const uint8_t*>(s), static_cast<int64_t>(std::strlen(s)), &out);
  return out;
}

bool json_rejects(const char* in, int what) {
  GocJsonReader r{reinterpret_cast<const uint8_t*>(in), static_cast<int64_t>(std::strlen(in)), 0, 0};
  GocString s;
  switch (what) {
    case 0:
      goc_json_read_str(&r, &s);
      if (r.err == 0) goc_str_release(&s);
      break;
    case 1: goc_json_read_int(&r); break;
    case 2: goc_json_read_float(&r); break;
    default: goc_json_skip_value(&r); break;
  }
  bool rejected = r.err != 0;
  goc_err_release(r.err);
  return rejected;
}

void test_json() {
  check(!json_rejects("\"a\\nb\"", 0), "json: valid string");
  check(json_rejects("\"a\\qb\"", 0), "json: \\q escape accepted");
  check(json_rejects("\"a\tb\"", 0), "json: raw tab in string accepted");
  check(!json_rejects("10", 1), "json: valid int");
  check(json_rejects("01", 1), "json: leading zero int accepted");
  check(!json_rejects("-2.5e+3", 2), "json: valid float");
  check(json_rejects("1.", 2), "json: '1.' accepted");
  check(json_rejects("+1", 2), "json: '+1' accepted");
  check(json_rejects(".5", 2), "json: '.5' accepted");
  check(!json_rejects("[1,{\"a\":[true,null]},\"x\"]", 3), "json: valid skip");
  check(json_rejects("[1}", 3), "json: [1} skipped");
  check(json_rejects("[nope]", 3), "json: bare word skipped");
}

void test_quote() {
  GocString in = gs("a\x01" "b\x7f" "\a\t");
  GocString out;
  goc_fmt_quote(&in, &out);
  check(str(out) == "\"a\\x01b\\x7f\\a\\t\"", "%q of control characters");
  goc_str_release(&out);
  goc_str_release(&in);
}

void test_fmt_float() {
  // A non-float verb must not reach snprintf (%s/%n read or write through
  // a pointer that is not there).
  const int32_t verbs[] = {'s', 'n', 'p', 'd', 0x173, -1};
  for (int32_t v : verbs) {
    GocString out;
    goc_fmt_float(1.5, v, 2, &out);
    check(str(out) == "1.5", "goc_fmt_float with a non-float verb");
    goc_str_release(&out);
  }
  GocString out;
  goc_fmt_float(1e308, 'f', 250, &out);
  check(out.len == 309 + 1 + 250, "%.250f of 1e308 not truncated");
  goc_str_release(&out);
}

void test_vec() {
  // Zero-size elements: src may be null.
  GocVec v{nullptr, 0, 0};
  goc_vec_append_n(&v, 0, 1, nullptr, 100);
  goc_vec_append_n(&v, 0, 1, nullptr, 100);
  check(v.len == 200, "zero-size append length");
  goc_free(v.data);
}

void test_file_read() {
  GocString path = gs("/dev/zero");
  GocError err = 0;
  int64_t fd = goc_os_open(&path, &err);
  goc_str_release(&path);
  check(fd >= 0, "open /dev/zero");
  uint8_t buf[16];
  int64_t n = goc_os_file_read(fd, buf, -1, &err);
  check(n == 0 && err == 0, "read with a negative length reads nothing");
  n = goc_os_file_read(fd, buf, 16, &err);
  check(n == 16 && err == 0, "read 16");
  goc_os_file_close(fd);
  // O_CLOEXEC on files the runtime opens.
  path = gs("/dev/null");
  fd = goc_os_open(&path, &err);
  goc_str_release(&path);
  check((::fcntl(static_cast<int>(fd), F_GETFD) & FD_CLOEXEC) != 0, "os.Open sets FD_CLOEXEC");
  goc_os_file_close(fd);
}

void test_parse() {
  int64_t iv = 0;
  double dv = 0;
  check(!goc_parse_int(reinterpret_cast<const uint8_t*>("\v1"), 2, 10, &iv), "ParseInt accepts \\v");
  check(!goc_parse_float(reinterpret_cast<const uint8_t*>("\f1"), 2, &dv), "ParseFloat accepts \\f");
}

void test_look_path_and_dirs() {
  char tmpl[] = "/tmp/goc_core_test.XXXXXX";
  char* dir = ::mkdtemp(tmpl);
  check(dir != nullptr, "mkdtemp");
  std::string d = dir;
  std::string sub = d + "/sub";
  ::mkdir(sub.c_str(), 0755);  // a directory with x bits
  GocString f = gs(sub.c_str()), out;
  GocError err = 0;
  goc_exec_look_path(&f, &out, &err);
  check(err != 0, "LookPath accepts a directory");
  goc_err_release(err);
  goc_str_release(&f);
  // ReadDir: a symlink to a directory is not a directory entry.
  std::string link = d + "/link";
  ::symlink(sub.c_str(), link.c_str());
  GocString p = gs(d.c_str());
  err = 0;
  goc_os_read_dir(&p, &out, &err);
  check(str(out) == "f link\nd sub\n", "ReadDir lstat");
  goc_str_release(&out);
  // MkdirTemp with a suffix never reuses an existing directory.
  GocString pat = gs("x*y");
  goc_os_mkdir_temp(&p, &pat, &out, &err);
  std::string made = str(out);
  check(err == 0 && made.size() > d.size() + 3 && made.substr(made.size() - 1) == "y", "MkdirTemp with suffix");
  ::rmdir(made.c_str());
  goc_str_release(&out);
  goc_str_release(&pat);
  goc_str_release(&p);
  ::unlink(link.c_str());
  ::rmdir(sub.c_str());
  ::rmdir(d.c_str());
}

void test_env_race() {
  // os.Setenv on one thread while others read: every read under the lock.
  std::atomic<bool> stop{false};
  std::thread w([&]() {
    for (int i = 0; i < 2000; i++) {
      GocString k = gs("GOC_CORE_TEST_VAR");
      std::string v(static_cast<size_t>(1 + i % 64), 'x');
      GocString val = gs(v.c_str());
      goc_os_setenv(&k, &val);
      goc_str_release(&k);
      goc_str_release(&val);
    }
    stop = true;
  });
  std::vector<std::thread> rs;
  for (int t = 0; t < 3; t++) {
    rs.emplace_back([&]() {
      while (!stop) {
        GocString k = gs("GOC_CORE_TEST_VAR"), out;
        goc_os_getenv(&k, &out);
        goc_str_release(&out);
        goc_str_release(&k);
      }
    });
  }
  w.join();
  for (auto& t : rs) t.join();
}

void test_atomic_u32() {
  uint32_t x = 0;
  goc_atomic_u32_store(&x, 5);
  check(goc_atomic_u32_add(&x, 3) == 8, "u32 add");
  check(goc_atomic_u32_swap(&x, 1) == 8, "u32 swap");
  check(goc_atomic_u32_cas(&x, 1, 9) && goc_atomic_u32_load(&x) == 9, "u32 cas");
}

void test_capture() {
  // A nested begin is ignored; end restores stdout once.
  goc_stdout_capture_begin();
  std::printf("one\n");
  goc_stdout_capture_begin();
  std::printf("two\n");
  GocString out;
  goc_stdout_capture_end(&out);
  std::string got = str(out);
  goc_str_release(&out);
  goc_stdout_capture_end(&out);  // nothing active: empty
  goc_str_release(&out);
  check(got == "one\ntwo\n", "nested stdout capture");
}

// os/exec capturing stdout while the parent has fds 0 and 1 closed: the
// output pipe's write end is then fd 1 itself and kept FD_CLOEXEC, so the
// child's stdout was closed by its exec.
void test_exec_fd1() {
  GocString argv[3] = {gs("/bin/sh"), gs("-c"), gs("echo hi")};
  GocString dir = gs("");
  GocString out;
  int64_t code = -1;
  // A first run creates the scheduler's poller and wake pipe, so the run
  // below gets fds 0 and 1 for its output pipe.
  GocError err = goc_exec_run(argv, 3, nullptr, 0, &dir, 1, &out, &code);
  goc_err_release(err);
  goc_str_release(&out);
  int save0 = ::fcntl(0, F_DUPFD_CLOEXEC, 10), save1 = ::fcntl(1, F_DUPFD_CLOEXEC, 10);
  ::close(0);
  ::close(1);
  err = goc_exec_run(argv, 3, nullptr, 0, &dir, 1, &out, &code);
  ::dup2(save0, 0);
  ::dup2(save1, 1);
  ::close(save0);
  ::close(save1);
  check(err == 0 && str(out) == "hi\n", "exec output with the parent's fd 1 closed");
  goc_err_release(err);
  goc_str_release(&out);
  for (auto& a : argv) goc_str_release(&a);
  goc_str_release(&dir);
}

}  // namespace

int main() {
  test_exec_fd1();
  test_json();
  test_quote();
  test_fmt_float();
  test_vec();
  test_file_read();
  test_parse();
  test_look_path_and_dirs();
  test_env_race();
  test_atomic_u32();
  test_capture();
  std::printf("rt_stress core: %s\n", g_failed ? "FAILED" : "ok");
  return g_failed ? 1 : 0;
}
