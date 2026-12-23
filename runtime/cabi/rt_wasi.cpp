// The WASI parts of the runtime that are not a branch of another file
// (docs/spec 33 2.3):
//
//   - goc_sys_errno_linux and goc_os_environ, which package os calls on every
//     system (the identity, and C's environ, elsewhere);
//   - the libc functions package os binds with @extern that wasi-libc does
//     not have (a module has no users, processes or signals): they fail
//     with ENOSYS, as Go's wasip1 port does. readdir_r is readdir;
//   - __error and _NSGetEnviron, on Linux too.
#include "goc_rt.h"
#include "rt_internal.h"

#include <cerrno>
#include <cstddef>
#include <cstdint>
#include <cstring>

#if defined(__wasi__)
#include <dirent.h>
#include <sys/types.h>
#endif

extern "C" {

extern char** environ;

uintptr_t goc_os_environ(void) { return reinterpret_cast<uintptr_t>(environ); }

#if defined(__linux__)
// Darwin's errno and environ accessors, which package os and net name on
// every system (WASI's are below).
int* __error(void) { return &errno; }
char*** _NSGetEnviron(void) { return &environ; }
#endif

// errno as Linux numbers it: std/os's constants are Linux's (and Darwin's
// below 35). wasi-libc numbers errno as WASI does.
int32_t goc_sys_errno_linux(int32_t e) {
#if defined(__wasi__)
  switch (e) {
    case 0: return 0;
    case EPERM: return 1;
    case ENOENT: return 2;
    case ESRCH: return 3;
    case EINTR: return 4;
    case EIO: return 5;
    case ENXIO: return 6;
    case E2BIG: return 7;
    case ENOEXEC: return 8;
    case EBADF: return 9;
    case ECHILD: return 10;
    case EAGAIN: return 11;
    case ENOMEM: return 12;
    case EACCES: return 13;
    case EFAULT: return 14;
    case EBUSY: return 16;
    case EEXIST: return 17;
    case EXDEV: return 18;
    case ENODEV: return 19;
    case ENOTDIR: return 20;
    case EISDIR: return 21;
    case EINVAL: return 22;
    case ENFILE: return 23;
    case EMFILE: return 24;
    case ENOTTY: return 25;
    case ETXTBSY: return 26;
    case EFBIG: return 27;
    case ENOSPC: return 28;
    case ESPIPE: return 29;
    case EROFS: return 30;
    case EMLINK: return 31;
    case EPIPE: return 32;
    case EDOM: return 33;
    case ERANGE: return 34;
    case EDEADLK: return 35;
    case ENAMETOOLONG: return 36;
    case ENOLCK: return 37;
    case ENOSYS: return 38;
    case ENOTEMPTY: return 39;
    case ELOOP: return 40;
    case ENOMSG: return 42;
    case EIDRM: return 43;
    case ENOLINK: return 67;
    case EPROTO: return 71;
    case EMULTIHOP: return 72;
    case EBADMSG: return 74;
    case EOVERFLOW: return 75;
    case EILSEQ: return 84;
    case ENOTSOCK: return 88;
    case EDESTADDRREQ: return 89;
    case EMSGSIZE: return 90;
    case EPROTOTYPE: return 91;
    case ENOPROTOOPT: return 92;
    case EPROTONOSUPPORT: return 93;
    case ENOTSUP: return 95;  // EOPNOTSUPP too
    case EAFNOSUPPORT: return 97;
    case EADDRINUSE: return 98;
    case EADDRNOTAVAIL: return 99;
    case ENETDOWN: return 100;
    case ENETUNREACH: return 101;
    case ENETRESET: return 102;
    case ECONNABORTED: return 103;
    case ECONNRESET: return 104;
    case ENOBUFS: return 105;
    case EISCONN: return 106;
    case ENOTCONN: return 107;
    case ETIMEDOUT: return 110;
    case ECONNREFUSED: return 111;
    case EHOSTUNREACH: return 113;
    case EALREADY: return 114;
    case EINPROGRESS: return 115;
    case ESTALE: return 116;
    case EDQUOT: return 122;
    case ECANCELED: return 125;
    case EOWNERDEAD: return 130;
    case ENOTRECOVERABLE: return 131;
    case ENOTCAPABLE: return 13;  // a path outside the preopened directories: EACCES
    default: return 5;  // EIO
  }
#else
  return e;
#endif
}

#if defined(__wasi__)
namespace {
int nosys() {
  errno = ENOSYS;
  return -1;
}
}  // namespace

int chown(const char*, unsigned, unsigned) { return nosys(); }
int lchown(const char*, unsigned, unsigned) { return nosys(); }
int fchown(int, unsigned, unsigned) { return nosys(); }
int fchownat(int, const char*, unsigned, unsigned, int) { return nosys(); }
int fchdir(int) { return nosys(); }
int getppid(void) { return nosys(); }
// No users: the ids of a process Go's wasip1 port reports.
unsigned getuid(void) { return 1; }
unsigned geteuid(void) { return 1; }
unsigned getgid(void) { return 1; }
unsigned getegid(void) { return 1; }
int getgroups(int, unsigned*) { return nosys(); }
int kill(int, int) { return nosys(); }
int wait4(int, int*, int, void*) { return nosys(); }
// Darwin's errno accessor, which package os names: wasi-libc's errno.
int* __error(void) { return &errno; }
// Darwin's environ accessor, which package os names: C's environ.
char*** _NSGetEnviron(void) { return &environ; }

int readdir_r(DIR* d, struct dirent* entry, struct dirent** result) {
  int saved = errno;
  errno = 0;
  struct dirent* e = readdir(d);
  if (e == nullptr) {
    *result = nullptr;
    int err = errno;
    errno = saved;
    return err;
  }
  std::memcpy(entry, e, offsetof(struct dirent, d_name) + std::strlen(e->d_name) + 1);
  *result = entry;
  return 0;
}

// No signals and no other processes (wasi-libc declares neither).
int pause(void) { return nosys(); }
int sigemptyset(void* set) {
  std::memset(set, 0, 8);
  return 0;
}
int sigfillset(void* set) {
  std::memset(set, 0xff, 8);
  return 0;
}
int waitid(int, int, void*, int) {
  errno = ECHILD;
  return -1;
}
int socketpair(int, int, int, int*) { return nosys(); }

// No user or group database: every lookup fails with ENOSYS. The slice
// parameters of package os's declarations arrive as pointer and length.
int getpwnam_r(const char*, void*, char*, size_t, uintptr_t* result) {
  *result = 0;
  return ENOSYS;
}
int getpwuid_r(unsigned, void*, char*, size_t, uintptr_t* result) {
  *result = 0;
  return ENOSYS;
}
int getgrnam_r(const char*, void*, char*, size_t, uintptr_t* result) {
  *result = 0;
  return ENOSYS;
}
int getgrgid_r(unsigned, void*, char*, size_t, uintptr_t* result) {
  *result = 0;
  return ENOSYS;
}
int getgrouplist(const char*, int, int*, int* n) {
  *n = 0;
  return 0;
}

// No network interfaces to list.
int getifaddrs(uintptr_t*) { return nosys(); }
void freeifaddrs(uintptr_t) {}
char* if_indextoname(unsigned, char*) {
  errno = ENXIO;
  return nullptr;
}
unsigned if_nametoindex(const char*) { return 0; }

#if defined(GOC_RT_NO_SOCKETS)
// WASI 0.1 has no sockets (wasip2's wasi-libc has them): package net's
// calls fail with ENOSYS (docs/spec 33 2.3).
int socket(int, int, int) { return nosys(); }
int bind(int, const void*, size_t) { return nosys(); }
int connect(int, const void*, size_t) { return nosys(); }
int listen(int, int) { return nosys(); }
int getsockname(int, void*, unsigned*) { return nosys(); }
int getpeername(int, void*, unsigned*) { return nosys(); }
int setsockopt(int, int, int, const void*, size_t) { return nosys(); }
long recvfrom(int, void*, size_t, int, void*, unsigned*) { return nosys(); }
long sendto(int, const void*, size_t, int, const void*, size_t) { return nosys(); }
int getaddrinfo(const char*, uintptr_t, const void*, uintptr_t* res) {
  *res = 0;
  return -4;  // EAI_FAIL
}
void freeaddrinfo(uintptr_t) {}
const char* gai_strerror(int) { return "name resolution is not supported on WASI 0.1"; }
int getnameinfo(const void*, size_t, char*, size_t, uintptr_t, unsigned, int) { return -4; }
#endif

// posix_spawn and its helpers: no processes. The helpers succeed, so the
// caller learns why from posix_spawn.
int posix_spawn(int*, const char*, const void*, const void*, char* const*, char* const*) { return ENOSYS; }
int posix_spawn_file_actions_init(void*) { return 0; }
int posix_spawn_file_actions_destroy(void*) { return 0; }
int posix_spawn_file_actions_adddup2(void*, int, int) { return 0; }
int posix_spawn_file_actions_addchdir_np(void*, const char*) { return 0; }
int posix_spawn_file_actions_addclose(void*, int) { return 0; }
int posix_spawnattr_init(void*) { return 0; }
int posix_spawnattr_destroy(void*) { return 0; }
int posix_spawnattr_setflags(void*, short) { return 0; }
int posix_spawnattr_setsigdefault(void*, const void*) { return 0; }
int posix_spawnattr_setsigmask(void*, const void*) { return 0; }
int posix_spawnattr_setpgroup(void*, int) { return 0; }
#endif  // __wasi__

}  // extern "C"
