// Pure C-ABI runtime library for self-hosted goc.
// Compiled once into libgoc_rt.a; compiled goc programs link against it
// directly with zero C++ template headers or Clang invocation.
#ifndef GOC_CABI_RT_H
#define GOC_CABI_RT_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

// ---- Core ABI value structs -------------------------------------------------

// goc's int and uint: 64 bits wherever this runtime runs, the hosts and
// wasm32 (docs/spec 04 1.1, 33 1.1). Lengths, capacities, sizes and indices
// cross the ABI as these. On wasm32 they are wider than size_t: a size
// past SIZE_MAX is out of range (goc_alloc).
typedef int64_t goc_int;
typedef uint64_t goc_uint;

// 3-word immutable refcounted string (24 bytes on 64-bit).
// `owner == NULL` for static string literals (retain/release are no-ops).
typedef struct GocString {
  void* owner;
  const uint8_t* data;
  goc_int len;
} GocString;

// 2-word slice / view (16 bytes on 64-bit).
typedef struct GocSlice {
  void* data;
  goc_int len;
} GocSlice;

// 3-word Vec header (24 bytes on 64-bit).
typedef struct GocVec {
  void* data;
  goc_int len;
  goc_int cap;
} GocVec;

// single-word tagged error (0 = nil, bit0 == 1 static, bit0 == 0 heap RC).
// An error handle: a pointer to the error object, with the low bit set for
// a static error; int-wide (64 bits on wasm32 too, docs/spec 33 1.1).
typedef goc_uint GocError;

// Static error descriptor (aligned to >= 2 bytes, tagged with | 1).
typedef struct GocStaticError {
  const char* msg;
  goc_int msg_len;
} GocStaticError;

// ---- Allocation & panic -----------------------------------------------------

void* goc_alloc(goc_int size, goc_int align);
void* goc_zalloc(goc_int size, goc_int align);
void* goc_realloc(void* ptr, int64_t old_size, int64_t new_size, int64_t align);
void goc_free(void* ptr);

void goc_vec_append_n(GocVec* v, goc_int elem_size, goc_int elem_align, const void* src, goc_int n);
int32_t goc_utf8_decode(const uint8_t* s, goc_int n, goc_int i, goc_int* width);
void goc_stdout_capture_begin(void);
void goc_stdout_capture_end(GocString* out);
void* goc_vec_insert_gap(GocVec* v, goc_int elem_size, goc_int elem_align, goc_int i);
void goc_vec_remove_at(GocVec* v, goc_int elem_size, goc_int i, void* out);
int8_t goc_vec_pop(GocVec* v, goc_int elem_size, void* out);
void goc_vec_truncate(GocVec* v, goc_int elem_size, goc_int n, void (*drop)(void*));
void goc_vec_grow(GocVec* v, goc_int elem_size, goc_int elem_align,
                 goc_int min_cap);
void goc_vec_make(GocVec* out, goc_int elem_size, goc_int elem_align,
                 goc_int len, goc_int cap);

__attribute__((noreturn)) void goc_panic(const uint8_t* msg, goc_int len);
__attribute__((noreturn)) void goc_cxx_panic(const char* what);
GocError goc_catch(const void* closure_ptr);
int64_t goc_c_boundary_enter(void);
void goc_c_boundary_leave(int64_t prev);
// The drops running on this thread (goc_drop_enter): a caught panic leaves
// some without their goc_drop_leave. Restore goes back to depth d, taken
// before, and at 0 runs the drops those had put off.
int goc_drop_depth(void);
void goc_drop_depth_restore(int d);
// A call site passed to a @track_caller function (Spec34.7): static data
// the compiler emits, never freed.
typedef struct goc_caller_loc {
  const char* file;
  const char* func;
  int32_t line, col;
} goc_caller_loc;
// The failure path of a @track_caller function names its call site before
// it panics: the report shows it (Spec34.7.1).
void goc_set_caller(const goc_caller_loc* loc);
void goc_test_event(int64_t kind, const GocString* name);
void goc_debug_write_threads(GocString* out);
const void* goc_task_enter(const goc_caller_loc* site, goc_int id, goc_int loop, const void* labels, void* reg);
const void* goc_task_leave(const void* thread_labels, void* reg, bool done);
void* goc_task_start(void* h, const goc_caller_loc* site, const void* labels);
void goc_task_end(void* reg);
const void* goc_prof_labels(const void* base, const GocString* kv, goc_int n);
const void* goc_prof_labels_swap(const void* ls);
const void* goc_prof_labels_now(void);
void goc_prof_set_mutex(bool on);
void goc_prof_set_block(bool on);
void goc_prof_write_mutex(GocString* out);
void goc_prof_write_block(GocString* out);
void goc_prof_write_threads(GocString* out);
bool goc_prof_start_wall(void);
void goc_prof_stop_wall(GocString* out);
void goc_prof_set_await(bool on);
void goc_prof_write_await(GocString* out);
void goc_prof_write_tasks(GocString* out);
bool goc_prof_start_trace(void);
void goc_prof_stop_trace(GocString* out);
// Errors that remember where they were made (Spec34.7.4).
GocError goc_err_new_basic_at(const GocString* msg, const goc_caller_loc* loc);
GocError goc_err_new_wrapped_at(const GocString* msg, GocError wrapped, const goc_caller_loc* loc);
void goc_err_set_loc(GocError e, const goc_caller_loc* loc);
void goc_err_set_wrapped(GocError e, GocError w);
// The chain's locations, one line each, innermost first: "  created at …".
void goc_err_locations(GocError e, GocString* out);
__attribute__((noreturn)) void goc_panic_err(GocError e);
// A RefCell borrow conflict (Spec34.4.6): here is the conflicting call's
// site record, cell the RefCell { i64 state, ptr holder, T value }.
typedef struct goc_borrow_site {
  const char* func;
  const char* file;
  const char* path;  // the cell: Cache.keys, a variable's name, or ""
  int32_t line, col;
  int32_t kind;      // 0 Get, 1 Set, 2 With, 3 Borrow, 4 BorrowMut
} goc_borrow_site;
__attribute__((noreturn, cold)) void goc_refcell_fail(const goc_borrow_site* here, const void* cell);
__attribute__((noreturn)) void goc_bounds_fail(goc_int idx, goc_int len);
// With the values the check saw (Spec34.4.5; rt_core.cpp).
__attribute__((noreturn)) void goc_bounds_fail_v(goc_int idx, goc_int len, const void* rec, const int64_t* vals);
__attribute__((noreturn)) void goc_slice_fail_v(goc_int lo, goc_int hi, goc_int cap, const void* rec,
                                               const int64_t* vals);
__attribute__((noreturn)) void goc_divzero_fail_v(const void* rec, const int64_t* vals);
__attribute__((noreturn)) void goc_shift_fail_v(const void* rec, const int64_t* vals);
__attribute__((noreturn)) void goc_slice_fail(goc_int lo, goc_int hi,
                                             goc_int cap);
__attribute__((noreturn)) void goc_divzero_fail(void);
__attribute__((noreturn)) void goc_shift_fail(void);
__attribute__((noreturn)) void goc_nil_unwrap_fail(void);

// ---- Strings ----------------------------------------------------------
// All C-ABI entry points pass/return GocString (24 bytes) via pointer so the
// ABI is identical across arm64, x86-64, and 32-bit targets.

void goc_str_from_bytes(const uint8_t* data, goc_int len, GocString* out);
void goc_str_from_runes(const int32_t* rs, goc_int n, GocString* out);
void goc_runes_from_str(const uint8_t* s, goc_int n, GocVec* out);
void goc_str_retain(const GocString* s);
void goc_str_release(const GocString* s);
void goc_str_concat(const GocString* a, const GocString* b, GocString* out);
bool goc_str_eq(const GocString* a, const GocString* b);
int64_t goc_str_cmp(const GocString* a, const GocString* b);
void goc_str_from_rune(int64_t r, GocString* out);
void goc_str_slice(const GocString* s, goc_int lo, goc_int hi, GocString* out);

// C interop: NUL-terminated copies for `const char*` parameters/results.
char* goc_cstr_from_str(const GocString* s);
void goc_cstr_check(const uint8_t* data, goc_int n);
void goc_cctype_check(int64_t v);
// `Cpp.goc.cstrs(names)`: one block holding a NUL-terminated
// `const char*` array (n + 1 entries, the last null) and the copies.
const char* const* goc_cstrs(const GocString* names, goc_int n);
void goc_cstrs_free(const char* const* a);
void goc_cstr_free(char* p);
void goc_str_from_cstr(const char* p, GocString* out);

// ---- Errors -----------------------------------------------------------

GocError goc_err_new_static(const GocStaticError* st);
GocError goc_err_new_basic(const GocString* msg);
GocError goc_err_new_wrapped(const GocString* msg, GocError wrapped);
GocError goc_err_new_custom(int64_t type_id, const GocString* msg, void* payload,
                          int64_t payload_size, void (*drop_fn)(void*));
// As goc_err_new_custom, with the payload type's alignment (an @align(64)
// error type); goc_err_new_custom aligns to 16.
GocError goc_err_new_custom_aligned(int64_t type_id, const GocString* msg, void* payload,
                                  int64_t payload_size, int64_t payload_align,
                                  void (*drop_fn)(void*));
void goc_err_retain(GocError e);
void goc_err_release(GocError e);
void goc_err_message(GocError e, GocString* out);
GocError goc_err_unwrap(GocError e);
bool goc_err_is(GocError e, GocError target);
const void* goc_err_as(GocError e, int64_t type_id);
// The same for an interface: find gives a type's method table for it, or null
// if the type does not implement it. *vtable is the one of the error found.
const void* goc_err_as_iface(GocError e, const void* (*find)(int64_t type_id),
                             const void** vtable);
void goc_err_add_also(GocError e, GocError w);
GocError goc_err_also(GocError e);

// ---- Generic Map -------------------------------------------------------

typedef struct GocMap GocMap;

typedef struct GocMapDesc {
  int64_t key_size;
  int64_t key_align;
  int64_t val_size;
  int64_t val_align;
  uint64_t (*hash_key)(const void* key);
  bool (*eq_key)(const void* a, const void* b);
  void (*copy_key)(void* dst, const void* src);
  void (*drop_key)(void* key);
  void (*drop_val)(void* val);
} GocMapDesc;

void* goc_map_get(GocMap* m, const GocMapDesc* desc, const void* key);
void* goc_map_get_or_insert(GocMap** m, const GocMapDesc* desc, const void* key);
void goc_map_delete(GocMap* m, const GocMapDesc* desc, const void* key);
goc_int goc_map_len(GocMap* m);
int8_t goc_map_take(GocMap* m, const GocMapDesc* desc, const void* key, void* out);
void goc_map_clear(GocMap* m, const GocMapDesc* desc);
void goc_map_drop(GocMap* m, const GocMapDesc* desc);
bool goc_map_iter_next(GocMap* m, int64_t* cursor, void** out_key,
                      void** out_val);

uint64_t goc_hash_bytes(const uint8_t* data, goc_int len);
uint64_t goc_hash_i8(const void* p);
bool goc_eq_i8(const void* a, const void* b);
uint64_t goc_hash_i16(const void* p);
bool goc_eq_i16(const void* a, const void* b);
uint64_t goc_hash_i32(const void* p);
bool goc_eq_i32(const void* a, const void* b);
uint64_t goc_hash_i64(const void* p);
bool goc_eq_i64(const void* a, const void* b);
uint64_t goc_hash_str(const void* p);
bool goc_eq_str(const void* a, const void* b);
void goc_copy_str(void* dst, const void* src);
void goc_drop_str(void* p);

// ---- Formatting & parsing primitives ----------------------------------------

void goc_write_stdout(const uint8_t* data, goc_int len);
void goc_write_stderr(const uint8_t* data, goc_int len);
// POSIX extended regular expression search, for `testing -run`/`-bench`.
bool goc_regex_match(const GocString* pattern, const GocString* text);
void goc_fmt_int(int64_t v, int32_t base, bool upper, GocString* out);
void goc_fmt_uint(uint64_t v, int32_t base, bool upper, GocString* out);
// verb: 'f', 'e', 'E', 'g', 'G'; prec < 0 means default.
void goc_fmt_float(double v, int32_t verb, int32_t prec, GocString* out);
void goc_fmt_float32(double v, int32_t verb, int32_t prec, GocString* out);
bool goc_parse_float(const uint8_t* data, int64_t len, double* out);
bool goc_parse_int(const uint8_t* data, int64_t len, int32_t base,
                  int64_t* out);

// ---- Math primitives --------------------------------------------------------

double goc_math_sqrt(double x);
double goc_math_abs(double x);
double goc_math_floor(double x);
double goc_math_ceil(double x);
double goc_math_sin(double x);
double goc_math_cos(double x);
double goc_math_exp(double x);
double goc_math_log(double x);
double goc_math_pow(double x, double y);
double goc_math_trunc(double x);
double goc_math_round(double x);
double goc_math_fma(double a, double b, double c);
uint64_t goc_bits_clz64(uint64_t x);
uint32_t goc_bits_clz32(uint32_t x);
uint64_t goc_bits_ones64(uint64_t x);
uint32_t goc_bits_ones32(uint32_t x);
bool goc_math_isnan(double x);
bool goc_math_isinf(double x, int64_t sign);

// ---- Time and sync.Mutex (docs/spec 23, 14 W3) -----------------------------
//
// Every wait blocks the calling thread.

typedef struct GocMutex GocMutex;

// Sleeps the calling thread for at least ns nanoseconds; returns 0.
GocError goc_time_sleep(int64_t ns);
int64_t goc_time_now_ns(void);
int64_t goc_time_unix_ns(void);

// sync.Mutex: a platform lock around a value. Locking it again on the
// thread that holds it panics (14 W3).
GocMutex* goc_mutex_new(const void* init_val, goc_int val_size,
                      void (*drop_val)(void*));
void goc_mutex_set_site(GocMutex* m, const goc_caller_loc* site);
void goc_mutex_retain(GocMutex* m);
void goc_mutex_release(GocMutex* m);
void* goc_mutex_lock(GocMutex* m);
void goc_mutex_unlock(GocMutex* m);
// The value the Mutex guards; the caller holds the lock (a guard, 10 1.4).
void* goc_mutex_data(GocMutex* m);

// ---- OS threads and waiting on an address (docs/spec 23) -------------------
//
// The language knows threads only; these are what std's `thread`, `sync`
// and `queue` are written on.

// Starts an OS thread that runs start(arg) on its own stack of at least
// stack_bytes (0: 8 MiB). Panics if the thread cannot be created. The
// handle goes to exactly one of goc_os_thread_join and goc_os_thread_detach.
uintptr_t goc_os_thread_spawn(void (*start)(void* arg), void* arg,
                             int64_t stack_bytes);
// Blocks the calling thread until the thread has returned from start.
void goc_os_thread_join(uintptr_t h);
void goc_os_thread_detach(uintptr_t h);
// Runs start(arg) on a thread of its own: an idle one the runtime kept, or
// a new one with the default stack. The handle goes to goc_os_pool_join,
// which blocks until start has returned. goc_os_pool_go is the same with
// nobody to join (the _at form remembers the caller, as thread.Go's).
uintptr_t goc_os_pool_run(void (*start)(void* arg), void* arg);
void goc_os_pool_join(uintptr_t h);
void goc_os_pool_go(void (*start)(void* arg), void* arg);
void goc_os_pool_go_at(void (*start)(void* arg), void* arg, const goc_caller_loc* site);
// Processors available to this process (at least 1).
int64_t goc_os_num_cpu(void);

// Blocks the calling thread while *addr == expected, until goc_futex_wake(addr)
// or until timeout_ns has passed (timeout_ns < 0: no timeout). Returns false
// on timeout. It may also return true spuriously, and a wake for another
// address can end the wait: callers re-check their condition in a loop.
// A waker changes *addr first and then calls goc_futex_wake, which is what
// makes a wake between the caller's check and its wait impossible to lose.
bool goc_futex_wait(const int32_t* addr, int32_t expected, int64_t timeout_ns);
// Wakes every thread waiting on addr.
void goc_futex_wake(const int32_t* addr);

// ---- Networking --------------------------------------------------------------
//
// Non-blocking sockets; an operation that would block waits in poll(2),
// blocking the calling thread.

int64_t goc_net_listen(const GocString* addr, GocError* out_err);
void goc_net_listener_addr(int64_t fd, GocString* out);
int64_t goc_net_listener_accept(int64_t fd, GocError* out_err);
// As goc_net_listener_accept, but -1 with no error when no connection is
// pending, without waiting.
int64_t goc_net_listener_try_accept(int64_t fd, GocError* out_err);
int64_t goc_net_dial(const GocString* addr, GocError* out_err);
goc_int goc_net_read(int64_t fd, uint8_t* buf, goc_int len, GocError* out_err);
goc_int goc_net_write(int64_t fd, const uint8_t* buf, goc_int len,
                     GocError* out_err);
void goc_net_close(int64_t fd);

// A readiness poller for std (kqueue or epoll), not a public interface:
// one-shot read readiness, see rt_thread.cpp.
int64_t goc_poller_new(void);
int64_t goc_poller_arm(int64_t p, int64_t fd);
void goc_poller_disarm(int64_t p, int64_t fd);
int64_t goc_poller_wait(int64_t p, int64_t* fds, int64_t n, int64_t timeout_ms);
void goc_poller_close(int64_t p);

// Event loop primitives for std/eventloop, see rt_evloop.cpp. Failures are
// -(class | errno << 8).
int64_t goc_ev_new(void);
void goc_ev_close(int64_t p);
int64_t goc_ev_ctl(int64_t p, int64_t fd, int64_t op, int64_t interest, uint64_t token);
int64_t goc_ev_wait(int64_t p, uint64_t* out, goc_int n, int64_t timeout_ns);
int64_t goc_ev_waker_new(int64_t p, uint64_t token);
int64_t goc_ev_wake(int64_t p, int64_t w, uint64_t token);
void goc_ev_waker_close(int64_t p, int64_t w);
int64_t goc_ev_now_ns(void);
int64_t goc_ev_reuseport_balances(void);
int64_t goc_ev_listen_tcp(const uint8_t* ip, goc_int iplen, int64_t port, int64_t reuseport,
                         int64_t backlog);
int64_t goc_ev_accept(int64_t lfd);
int64_t goc_ev_connect_tcp(const uint8_t* ip, goc_int iplen, int64_t port);
int64_t goc_ev_sock_error(int64_t fd);
int64_t goc_ev_read(int64_t fd, uint8_t* buf, goc_int len);
int64_t goc_ev_write(int64_t fd, const uint8_t* buf, goc_int len);
int64_t goc_ev_shutdown(int64_t fd, int64_t how);
int64_t goc_ev_sock_addr(int64_t fd, int64_t which, uint8_t* ip, goc_int iplen);
void goc_ev_close_fd(int64_t fd);

// Async functions (Spec27), see rt_async.cpp.
void* goc_coro_alloc(int64_t size);
void goc_coro_free(void* p);
void goc_coro_resume(void* h);
void goc_coro_destroy(void* h);
bool goc_coro_done(void* h);
void* goc_future_cx_get(void);
void* goc_future_cx_swap(void* cx);
void* goc_coro_slot_alloc(int64_t size);
void goc_coro_slot_free(void* p);

// ---- OS & Exec --------------------------------------------------------------

void goc_os_init_args(int argc, char** argv);
int64_t goc_os_argc(void);
int32_t goc_sys_open(const uint8_t* path, int32_t flags, int64_t mode);
int32_t goc_sys_openat(int32_t dirfd, const uint8_t* path, int32_t flags, int64_t mode);
goc_int goc_sys_read(int32_t fd, uint8_t* data, goc_int len);
goc_int goc_sys_pread(int32_t fd, uint8_t* data, goc_int len, int64_t off);
goc_int goc_sys_pwrite(int32_t fd, const uint8_t* data, goc_int len, int64_t off);
int32_t goc_sys_fsync(int32_t fd);
int32_t goc_sys_fcntl(int32_t fd, int32_t cmd, int64_t arg);
void goc_os_argv(int64_t index, GocString* out);
void goc_os_getenv(const GocString* key, GocString* out);
void goc_os_exit(goc_int code);
void goc_os_read_file(const GocString* path, GocString* out, GocError* out_err);
void goc_os_map_file(const GocString* path, GocString* out, GocError* out_err);
GocError goc_os_write_file(const GocString* path, const uint8_t* data, goc_int len,
                         int64_t perm);
int64_t goc_os_create(const GocString* path, GocError* out_err);
int64_t goc_os_open(const GocString* path, GocError* out_err);
goc_int goc_os_file_read(int64_t fd, uint8_t* buf, goc_int len,
                        GocError* out_err);
goc_int goc_os_file_write(int64_t fd, const uint8_t* buf, goc_int len,
                         GocError* out_err);
void goc_os_file_close(int64_t fd);
int64_t goc_os_stdout_fd(void);
int64_t goc_os_stderr_fd(void);
bool goc_os_stat(const GocString* path, bool* out_is_dir, int64_t* out_size,
                GocError* out_err);
GocError goc_os_mkdir_all(const GocString* path, int64_t perm);
GocError goc_os_remove(const GocString* path);
GocError goc_os_remove_all(const GocString* path);
GocError goc_os_rename(const GocString* old_path, const GocString* new_path);
void goc_os_getwd(GocString* out, GocError* out_err);
GocError goc_os_setenv(const GocString* key, const GocString* value);
void goc_os_mkdir_temp(const GocString* dir, const GocString* pattern,
                      GocString* out, GocError* out_err);
void goc_os_read_dir(const GocString* path, GocString* out, GocError* out_err);
void goc_os_realpath(const GocString* path, GocString* out, GocError* out_err);
void goc_exec_look_path(const GocString* file, GocString* out, GocError* out_err);
// os/exec: runs argv[0] with argv, the environment plus `env` ("K=V"
// overrides), in `dir` ("" for the current one). mode 0 inherits stdout and
// stderr; 1 captures stdout into *out; 2 captures stdout and stderr. The
// calling thread waits for the program to end. *exit_code is the status,
// or -1 if the program could not start (then the error says why).
GocError goc_exec_run(const GocString* argv, goc_int argc, const GocString* env,
                    goc_int envc, const GocString* dir, goc_int mode,
                    GocString* out, int64_t* exit_code);
void goc_os_executable(GocString* out, GocError* out_err);

// ---- Profiler (pprof) -------------------------------------------------------

void* goc_prof_start_cpu(GocError* out_err);
GocError goc_prof_stop_cpu(void* handle, GocString* out_bytes);
void goc_prof_set_heap_rate(goc_int bytes);
void goc_prof_write_heap(GocString* out);
void goc_alloc_stats_reset(void);
int64_t goc_alloc_stats_count(void);
int64_t goc_alloc_stats_bytes(void);
int64_t goc_alloc_stats_live(void);
int64_t goc_release_memory(void);
void* goc_closure_new(goc_int size, goc_int align, void (*drop)(void* env));
void goc_closure_retain(void* env);
void goc_closure_release(void* env);

#ifdef __cplusplus
}
#endif

#endif  // GOC_CABI_RT_H
