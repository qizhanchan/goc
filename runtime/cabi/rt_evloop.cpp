// Event loop primitives for std/eventloop (step 1): an
// edge-triggered readiness poller (kqueue on macOS, epoll on Linux), user
// wakers that another thread can trigger, and nonblocking TCP sockets.
//
// Conventions: a call that can fail returns a non-negative result or
// -(code | errno << 8), where code is one of the GOC_EV_E* classes below
// (portable) and errno the platform's value (for the message).

#include "goc_rt.h"
#include "rt_internal.h"

#include <arpa/inet.h>
#include <atomic>
#include <cerrno>
#include <cstdint>
#include <cstring>
#include <ctime>
#include <fcntl.h>
#include <netinet/in.h>
#include <netinet/tcp.h>
#include <poll.h>
#include <sys/socket.h>
#include <unistd.h>

#if defined(__APPLE__)
#include <sys/event.h>
#elif defined(__linux__)
#include <sys/epoll.h>
#include <sys/eventfd.h>
#endif

namespace {

enum : int64_t {
  kOther = 1,
  kWouldBlock = 2,
  kInProgress = 3,
  kConnRefused = 4,
  kConnReset = 5,
  kBrokenPipe = 6,
  kAddrInUse = 7,
  kTimedOut = 8,
  kAddrNotAvail = 9,
  kNotConnected = 10,
};

int64_t fail(int e) {
  int64_t code = kOther;
  switch (e) {
    case EAGAIN:
#if EWOULDBLOCK != EAGAIN
    case EWOULDBLOCK:
#endif
      code = kWouldBlock;
      break;
    case EINPROGRESS: code = kInProgress; break;
    case ECONNREFUSED: code = kConnRefused; break;
    case ECONNRESET: code = kConnReset; break;
    case EPIPE: code = kBrokenPipe; break;
    case EADDRINUSE: code = kAddrInUse; break;
    case ETIMEDOUT: code = kTimedOut; break;
    case EADDRNOTAVAIL: code = kAddrNotAvail; break;
    case ENOTCONN: code = kNotConnected; break;
    default: break;
  }
  return -(code | (static_cast<int64_t>(e) << 8));
}

[[maybe_unused]] bool set_nonblock_cloexec(int fd) {
  int fl = ::fcntl(fd, F_GETFL);
  if (fl < 0 || ::fcntl(fd, F_SETFL, fl | O_NONBLOCK) < 0) return false;
  return ::fcntl(fd, F_SETFD, FD_CLOEXEC) == 0;
}

void set_int(int fd, int level, int name, int v) {
#if defined(GOC_RT_NO_SOCKETS)
  (void)fd, (void)level, (void)name, (void)v;
#else
  ::setsockopt(fd, level, name, &v, sizeof v);
#endif
}

[[maybe_unused]] void tune_conn(int fd) {
  set_int(fd, IPPROTO_TCP, TCP_NODELAY, 1);
#if defined(__APPLE__)
  set_int(fd, SOL_SOCKET, SO_NOSIGPIPE, 1);
#endif
}

// Fills ss from a 4- or 16-byte address and a port; returns its length or 0.
[[maybe_unused]] socklen_t make_addr(const uint8_t* ip, int64_t iplen, int64_t port,
                    sockaddr_storage* ss) {
  std::memset(ss, 0, sizeof *ss);
  if (iplen == 4) {
    auto* sa = reinterpret_cast<sockaddr_in*>(ss);
    sa->sin_family = AF_INET;
    sa->sin_port = htons(static_cast<uint16_t>(port));
    std::memcpy(&sa->sin_addr, ip, 4);
#if defined(__APPLE__)
    sa->sin_len = sizeof *sa;
#endif
    return sizeof *sa;
  }
  if (iplen == 16) {
    auto* sa = reinterpret_cast<sockaddr_in6*>(ss);
    sa->sin6_family = AF_INET6;
    sa->sin6_port = htons(static_cast<uint16_t>(port));
    std::memcpy(&sa->sin6_addr, ip, 16);
#if defined(__APPLE__)
    sa->sin6_len = sizeof *sa;
#endif
    return sizeof *sa;
  }
  return 0;
}

#if defined(__APPLE__)
std::atomic<uint64_t> next_waker{1};
#endif

// Tokens are below 2^63 (std/eventloop checks); on Linux the top bit marks
// a waker's registration.
[[maybe_unused]] constexpr uint64_t kWakerBit = uint64_t{1} << 63;

}  // namespace

#if defined(__wasi__)
// WASI has neither kqueue nor epoll (docs/spec 33 2.3): a loop is a table of
// registrations that poll(2) waits on. Edge triggering is kept: a direction
// that was reported is not reported again until a read, write or accept on
// the descriptor meets EAGAIN (wasi_rearm). A module has one thread, so a
// waker only marks itself pending and the next wait reports it.
namespace {

struct WasiReg {
  int fd;
  uint64_t token;
  int64_t interest;  // bit 0 readable, bit 1 writable
  bool rd_armed;
  bool wr_armed;
};

struct WasiWaker {
  int64_t id;
  uint64_t token;
  bool pending;
};

struct WasiLoop {
  std::vector<WasiReg> regs;
  std::vector<WasiWaker> wakers;
};

std::vector<WasiLoop*>& wasi_loops() {
  static auto* loops = new std::vector<WasiLoop*>();  // never freed
  return *loops;
}

int64_t g_wasi_next_waker = 1;

WasiLoop* wasi_loop(int64_t p) {
  auto& loops = wasi_loops();
  if (p < 0 || static_cast<size_t>(p) >= loops.size()) return nullptr;
  return loops[static_cast<size_t>(p)];
}

// An operation on fd met EAGAIN: report its readiness in that direction
// (bit 0 read, bit 1 write) again.
void wasi_rearm(int64_t fd, int64_t dir) {
  for (WasiLoop* l : wasi_loops()) {
    if (l == nullptr) continue;
    for (WasiReg& r : l->regs) {
      if (r.fd != fd) continue;
      if (dir & 1) r.rd_armed = true;
      if (dir & 2) r.wr_armed = true;
    }
  }
}

}  // namespace

extern "C" {

int64_t goc_ev_new(void) {
  auto& loops = wasi_loops();
  loops.push_back(new WasiLoop());
  return static_cast<int64_t>(loops.size() - 1);
}

void goc_ev_close(int64_t p) {
  WasiLoop* l = wasi_loop(p);
  if (l == nullptr) return;
  delete l;
  wasi_loops()[static_cast<size_t>(p)] = nullptr;
}

int64_t goc_ev_ctl(int64_t p, int64_t fd, int64_t op, int64_t interest,
                  uint64_t token) {
  WasiLoop* l = wasi_loop(p);
  if (l == nullptr) return fail(EBADF);
  for (size_t i = 0; i < l->regs.size(); i++) {
    if (l->regs[i].fd != fd) continue;
    if (op == 2) {
      l->regs.erase(l->regs.begin() + static_cast<std::ptrdiff_t>(i));
      return 0;
    }
    // op 0 on a known fd: epoll and kqueue forget an fd when it is closed,
    // this list does not, so the entry is a closed fd's whose number was
    // reused. Replace it, as a fresh registration.
    l->regs[i].token = token;
    l->regs[i].interest = interest;
    l->regs[i].rd_armed = (interest & 1) != 0;
    l->regs[i].wr_armed = (interest & 2) != 0;
    return 0;
  }
  if (op != 0) return fail(ENOENT);
  l->regs.push_back(WasiReg{static_cast<int>(fd), token, interest, (interest & 1) != 0,
                            (interest & 2) != 0});
  return 0;
}

int64_t goc_ev_wait(int64_t p, uint64_t* out, goc_int n, int64_t timeout_ns) {
  n /= 2;
  if (n <= 0) return 0;
  WasiLoop* l = wasi_loop(p);
  if (l == nullptr) return fail(EBADF);
  int64_t got = 0;
  for (WasiWaker& w : l->wakers) {
    if (got < n && w.pending) {
      w.pending = false;
      out[2 * got] = w.token;
      out[2 * got + 1] = 16;
      got++;
    }
  }
  std::vector<struct pollfd> pfds;
  std::vector<size_t> which;
  for (size_t i = 0; i < l->regs.size(); i++) {
    const WasiReg& r = l->regs[i];
    short ev = 0;
    if ((r.interest & 1) && r.rd_armed) ev |= POLLIN;
    if ((r.interest & 2) && r.wr_armed) ev |= POLLOUT;
    if (ev == 0) continue;
    struct pollfd pf;
    pf.fd = r.fd;
    pf.events = ev;
    pf.revents = 0;
    pfds.push_back(pf);
    which.push_back(i);
  }
  int to = -1;
  if (got > 0) {
    to = 0;
  } else if (timeout_ns >= 0) {
    int64_t ms = (timeout_ns + 999999) / 1000000;
    to = ms > INT32_MAX ? INT32_MAX : static_cast<int>(ms);
  } else if (pfds.empty()) {
    static const char kMsg[] =
        "all threads are asleep - deadlock! (an event loop waits with nothing to wait for, docs/spec 33 2.5)";
    goc_panic(reinterpret_cast<const uint8_t*>(kMsg), sizeof kMsg - 1);
  }
  if (pfds.empty()) {
    if (to > 0) {
      struct timespec ts;
      ts.tv_sec = to / 1000;
      ts.tv_nsec = static_cast<long>(to % 1000) * 1000000;
      ::nanosleep(&ts, nullptr);
    }
    return got;
  }
  int r = ::poll(pfds.data(), static_cast<nfds_t>(pfds.size()), to);
  if (r < 0) return errno == EINTR ? got : fail(errno);
  for (size_t k = 0; k < pfds.size() && got < n; k++) {
    short re = pfds[k].revents;
    if (re == 0) continue;
    WasiReg& reg = l->regs[which[k]];
    uint64_t f = 0;
    if (re & POLLIN) f |= 1;
    if (re & POLLOUT) f |= 2;
    if (re & POLLHUP) f |= 4;
    if (re & (POLLERR | POLLNVAL)) f |= 8;
    if (f & 1) reg.rd_armed = false;
    if (f & 2) reg.wr_armed = false;
    if (f & 12) {
      // Hung up or failed: the next operation says how; nothing more to
      // wait for until it has.
      reg.rd_armed = false;
      reg.wr_armed = false;
    }
    out[2 * got] = reg.token;
    out[2 * got + 1] = f;
    got++;
  }
  return got;
}

int64_t goc_ev_waker_new(int64_t p, uint64_t token) {
  WasiLoop* l = wasi_loop(p);
  if (l == nullptr) return fail(EBADF);
  int64_t id = g_wasi_next_waker++;
  l->wakers.push_back(WasiWaker{id, token, false});
  return id;
}

int64_t goc_ev_wake(int64_t p, int64_t w, uint64_t token) {
  WasiLoop* l = wasi_loop(p);
  if (l == nullptr) return fail(EBADF);
  for (WasiWaker& wk : l->wakers) {
    if (wk.id == w) {
      wk.token = token;
      wk.pending = true;
      return 0;
    }
  }
  return fail(ENOENT);
}

void goc_ev_waker_close(int64_t p, int64_t w) {
  WasiLoop* l = wasi_loop(p);
  if (l == nullptr) return;
  for (size_t i = 0; i < l->wakers.size(); i++) {
    if (l->wakers[i].id == w) {
      l->wakers.erase(l->wakers.begin() + static_cast<std::ptrdiff_t>(i));
      return;
    }
  }
}

#else  // !__wasi__
extern "C" {

int64_t goc_ev_new(void) {
#if defined(__APPLE__)
  int p = ::kqueue();
  if (p < 0) return fail(errno);
  ::fcntl(p, F_SETFD, FD_CLOEXEC);
  return p;
#elif defined(__linux__)
  int p = ::epoll_create1(EPOLL_CLOEXEC);
  return p < 0 ? fail(errno) : p;
#else
  return fail(ENOSYS);
#endif
}

void goc_ev_close(int64_t p) {
  if (p >= 0) ::close(static_cast<int>(p));
}

// op: 0 add, 1 modify, 2 delete. interest: bit 0 readable, bit 1 writable.
// Registrations are edge-triggered: a descriptor is reported when it becomes
// ready, and again only after an operation on it has met EAGAIN.
int64_t goc_ev_ctl(int64_t p, int64_t fd, int64_t op, int64_t interest,
                  uint64_t token) {
#if defined(__APPLE__)
  struct kevent ch[2];
  void* ud = reinterpret_cast<void*>(static_cast<uintptr_t>(token));
  uint16_t rd = (op != 2 && (interest & 1)) ? (EV_ADD | EV_CLEAR) : EV_DELETE;
  uint16_t wr = (op != 2 && (interest & 2)) ? (EV_ADD | EV_CLEAR) : EV_DELETE;
  EV_SET(&ch[0], static_cast<uintptr_t>(fd), EVFILT_READ, rd | EV_RECEIPT, 0, 0, ud);
  EV_SET(&ch[1], static_cast<uintptr_t>(fd), EVFILT_WRITE, wr | EV_RECEIPT, 0, 0, ud);
  struct kevent res[2];
  int n = ::kevent(static_cast<int>(p), ch, 2, res, 2, nullptr);
  if (n < 0) return fail(errno);
  for (int i = 0; i < n; i++) {
    if ((res[i].flags & EV_ERROR) && res[i].data != 0 && res[i].data != ENOENT) {
      return fail(static_cast<int>(res[i].data));
    }
  }
  return 0;
#elif defined(__linux__)
  struct epoll_event ev{};
  ev.events = EPOLLET | EPOLLRDHUP;
  if (interest & 1) ev.events |= EPOLLIN;
  if (interest & 2) ev.events |= EPOLLOUT;
  ev.data.u64 = token;
  int eop = op == 0 ? EPOLL_CTL_ADD : op == 1 ? EPOLL_CTL_MOD : EPOLL_CTL_DEL;
  if (::epoll_ctl(static_cast<int>(p), eop, static_cast<int>(fd), &ev) < 0) {
    return fail(errno);
  }
  return 0;
#else
  (void)p, (void)fd, (void)op, (void)interest, (void)token;
  return fail(ENOSYS);
#endif
}

// The execution trace (Spec34.9.8): an executor's wait for I/O events.
static int64_t trace_io_begin() {
  if (!goc_rt::exectrace_on()) return 0;
  struct timespec ts;
  ::clock_gettime(CLOCK_MONOTONIC, &ts);
  return static_cast<int64_t>(ts.tv_sec) * 1000000000 + ts.tv_nsec;
}
static void trace_io_end(int64_t t0, int got) {
  if (t0 == 0) return;
  struct timespec ts;
  ::clock_gettime(CLOCK_MONOTONIC, &ts);
  goc_rt::exectrace_event(7, t0, static_cast<int64_t>(ts.tv_sec) * 1000000000 + ts.tv_nsec, got, 0, nullptr, nullptr);
}

// Waits up to timeout_ns (< 0: no limit) and stores up to n events in out as
// pairs (token, flags): flag 1 readable, 2 writable, 4 hung up, 8 error,
// 16 woken (a waker). Returns how many; 0 when the time is up or a signal
// interrupted the wait.
int64_t goc_ev_wait(int64_t p, uint64_t* out, int64_t n, int64_t timeout_ns) {
  n /= 2;
  if (n <= 0) return 0;
  if (n > 1024) n = 1024;
#if defined(__APPLE__)
  struct kevent evs[1024];
  struct timespec ts;
  struct timespec* tp = nullptr;
  if (timeout_ns >= 0) {
    ts.tv_sec = static_cast<time_t>(timeout_ns / 1000000000);
    ts.tv_nsec = static_cast<long>(timeout_ns % 1000000000);
    tp = &ts;
  }
  int64_t tr0 = trace_io_begin();
  int got = ::kevent(static_cast<int>(p), nullptr, 0, evs, static_cast<int>(n), tp);
  trace_io_end(tr0, got);
  if (got < 0) return errno == EINTR ? 0 : fail(errno);
  for (int i = 0; i < got; i++) {
    uint64_t f = 0;
    switch (evs[i].filter) {
      case EVFILT_READ: f = 1; break;
      case EVFILT_WRITE: f = 2; break;
      case EVFILT_USER: f = 16; break;
      default: break;
    }
    if (evs[i].flags & EV_EOF) f |= 4;
    if ((evs[i].flags & EV_ERROR) || ((evs[i].flags & EV_EOF) && evs[i].fflags != 0)) f |= 8;
    out[2 * i] = static_cast<uint64_t>(reinterpret_cast<uintptr_t>(evs[i].udata));
    out[2 * i + 1] = f;
  }
  return got;
#elif defined(__linux__)
  struct epoll_event evs[1024];
  int to = -1;
  if (timeout_ns >= 0) {
    int64_t ms = (timeout_ns + 999999) / 1000000;
    to = ms > INT32_MAX ? INT32_MAX : static_cast<int>(ms);
  }
  int64_t tr0 = trace_io_begin();
  int got = ::epoll_wait(static_cast<int>(p), evs, static_cast<int>(n), to);
  trace_io_end(tr0, got);
  if (got < 0) return errno == EINTR ? 0 : fail(errno);
  for (int i = 0; i < got; i++) {
    uint32_t e = evs[i].events;
    uint64_t f = 0;
    uint64_t tok = evs[i].data.u64;
    if (tok & kWakerBit) {  // a waker's eventfd
      f = 16;
      tok &= ~kWakerBit;
    } else {
      if (e & EPOLLIN) f |= 1;
      if (e & EPOLLOUT) f |= 2;
      if (e & (EPOLLHUP | EPOLLRDHUP)) f |= 4;
      if (e & EPOLLERR) f |= 8;
    }
    out[2 * i] = tok;
    out[2 * i + 1] = f;
  }
  return got;
#else
  (void)out, (void)timeout_ns;
  return 0;
#endif
}

// A waker: an event source on loop p that any thread can trigger with
// goc_ev_wake, reported once per trigger (or once for several triggers that
// arrive before the loop looks) with the given token and flag 16.
int64_t goc_ev_waker_new(int64_t p, uint64_t token) {
#if defined(__APPLE__)
  uint64_t id = next_waker.fetch_add(1);
  struct kevent ch;
  EV_SET(&ch, static_cast<uintptr_t>(id), EVFILT_USER, EV_ADD | EV_CLEAR, 0, 0,
         reinterpret_cast<void*>(static_cast<uintptr_t>(token)));
  if (::kevent(static_cast<int>(p), &ch, 1, nullptr, 0, nullptr) < 0) return fail(errno);
  return static_cast<int64_t>(id);
#elif defined(__linux__)
  int fd = ::eventfd(0, EFD_NONBLOCK | EFD_CLOEXEC);
  if (fd < 0) return fail(errno);
  struct epoll_event ev{};
  ev.events = EPOLLIN | EPOLLET;
  ev.data.u64 = token | kWakerBit;  // goc_ev_wait tells wakers apart by it
  if (::epoll_ctl(static_cast<int>(p), EPOLL_CTL_ADD, fd, &ev) < 0) {
    int e = errno;
    ::close(fd);
    return fail(e);
  }
  return fd;
#else
  (void)p, (void)token;
  return fail(ENOSYS);
#endif
}

// token must be the waker's: on macOS every change to a kevent, the
// trigger included, sets its udata.
int64_t goc_ev_wake(int64_t p, int64_t w, uint64_t token) {
#if defined(__APPLE__)
  struct kevent ch;
  EV_SET(&ch, static_cast<uintptr_t>(w), EVFILT_USER, 0, NOTE_TRIGGER, 0,
         reinterpret_cast<void*>(static_cast<uintptr_t>(token)));
  if (::kevent(static_cast<int>(p), &ch, 1, nullptr, 0, nullptr) < 0) return fail(errno);
  return 0;
#elif defined(__linux__)
  (void)p, (void)token;
  uint64_t one = 1;
  if (::write(static_cast<int>(w), &one, sizeof one) < 0 && errno != EAGAIN) return fail(errno);
  return 0;
#else
  (void)p, (void)w, (void)token;
  return fail(ENOSYS);
#endif
}

void goc_ev_waker_close(int64_t p, int64_t w) {
#if defined(__APPLE__)
  struct kevent ch;
  EV_SET(&ch, static_cast<uintptr_t>(w), EVFILT_USER, EV_DELETE, 0, 0, nullptr);
  ::kevent(static_cast<int>(p), &ch, 1, nullptr, 0, nullptr);
#elif defined(__linux__)
  (void)p;
  ::close(static_cast<int>(w));
#else
  (void)p, (void)w;
#endif
}

#endif  // __wasi__

int64_t goc_ev_now_ns(void) {
  struct timespec ts;
  ::clock_gettime(CLOCK_MONOTONIC, &ts);
  return static_cast<int64_t>(ts.tv_sec) * 1000000000 + ts.tv_nsec;
}

// 1 where SO_REUSEPORT spreads the connections of one port over the
// sockets bound to it (Linux), 0 where it does not (macOS gives them all
// to one socket).
int64_t goc_ev_reuseport_balances(void) {
#if defined(__linux__) && !defined(__wasi__)
  return 1;
#else
  return 0;
#endif
}

#if defined(GOC_RT_NO_SOCKETS)
// WASI 0.1 has no sockets (docs/spec 33 2.3).
int64_t goc_ev_listen_tcp(const uint8_t* ip, goc_int iplen, int64_t port,
                         int64_t reuseport, int64_t backlog) {
  (void)ip, (void)iplen, (void)port, (void)reuseport, (void)backlog;
  return fail(ENOTSUP);
}

int64_t goc_ev_accept(int64_t lfd) {
  (void)lfd;
  return fail(ENOTSUP);
}

int64_t goc_ev_connect_tcp(const uint8_t* ip, goc_int iplen, int64_t port) {
  (void)ip, (void)iplen, (void)port;
  return fail(ENOTSUP);
}

int64_t goc_ev_sock_error(int64_t fd) {
  (void)fd;
  return fail(ENOTSUP);
}
#else
int64_t goc_ev_listen_tcp(const uint8_t* ip, goc_int iplen, int64_t port,
                         int64_t reuseport, int64_t backlog) {
  sockaddr_storage ss;
  socklen_t sl = make_addr(ip, iplen, port, &ss);
  if (sl == 0) return fail(EINVAL);
  int fd = ::socket(ss.ss_family, SOCK_STREAM, 0);
  if (fd < 0) return fail(errno);
  set_int(fd, SOL_SOCKET, SO_REUSEADDR, 1);
#if defined(SO_REUSEPORT)
  if (reuseport) set_int(fd, SOL_SOCKET, SO_REUSEPORT, 1);
#else
  (void)reuseport;
#endif
  if (!set_nonblock_cloexec(fd) ||
      ::bind(fd, reinterpret_cast<sockaddr*>(&ss), sl) < 0 ||
      ::listen(fd, backlog > 0 ? static_cast<int>(backlog) : SOMAXCONN) < 0) {
    int e = errno;
    ::close(fd);
    return fail(e);
  }
  return fd;
}

// Accepts one pending connection: nonblocking, close-on-exec, TCP_NODELAY.
int64_t goc_ev_accept(int64_t lfd) {
  for (;;) {
    int fd = ::accept(static_cast<int>(lfd), nullptr, nullptr);
    if (fd < 0) {
      if (errno == EINTR || errno == ECONNABORTED) continue;
#if defined(__wasi__)
      if (errno == EAGAIN) wasi_rearm(lfd, 1);
#endif
      return fail(errno);
    }
    if (!set_nonblock_cloexec(fd)) {
      int e = errno;
      ::close(fd);
      return fail(e);
    }
    tune_conn(fd);
    return fd;
  }
}

// Starts a connection; the socket reports writable when it is done and
// goc_ev_sock_error then says how it went.
int64_t goc_ev_connect_tcp(const uint8_t* ip, goc_int iplen, int64_t port) {
  sockaddr_storage ss;
  socklen_t sl = make_addr(ip, iplen, port, &ss);
  if (sl == 0) return fail(EINVAL);
  int fd = ::socket(ss.ss_family, SOCK_STREAM, 0);
  if (fd < 0) return fail(errno);
  if (!set_nonblock_cloexec(fd)) {
    int e = errno;
    ::close(fd);
    return fail(e);
  }
  tune_conn(fd);
  if (::connect(fd, reinterpret_cast<sockaddr*>(&ss), sl) < 0 && errno != EINPROGRESS &&
      errno != EINTR) {
    int e = errno;
    ::close(fd);
    return fail(e);
  }
  return fd;
}

// The pending error of a socket (SO_ERROR): 0, or the failure encoded as
// above.
int64_t goc_ev_sock_error(int64_t fd) {
  int e = 0;
  socklen_t l = sizeof e;
  if (::getsockopt(static_cast<int>(fd), SOL_SOCKET, SO_ERROR, &e, &l) < 0) return fail(errno);
  return e == 0 ? 0 : fail(e);
}

#endif  // GOC_RT_NO_SOCKETS

int64_t goc_ev_read(int64_t fd, uint8_t* buf, goc_int len) {
  for (;;) {
    ssize_t n = ::read(static_cast<int>(fd), buf, static_cast<size_t>(len));
    if (n >= 0) return n;
#if defined(__wasi__)
    if (errno == EAGAIN) wasi_rearm(fd, 1);
#endif
    if (errno != EINTR) return fail(errno);
  }
}

int64_t goc_ev_write(int64_t fd, const uint8_t* buf, goc_int len) {
  for (;;) {
#if defined(__linux__)
#if defined(__wasi__)
    // No signals on WASI; wasi-libc refuses a datagram send with flags.
    ssize_t n = ::send(static_cast<int>(fd), buf, static_cast<size_t>(len), 0);
#else
    ssize_t n = ::send(static_cast<int>(fd), buf, static_cast<size_t>(len), MSG_NOSIGNAL);
#endif
#else
    ssize_t n = ::write(static_cast<int>(fd), buf, static_cast<size_t>(len));
#endif
    if (n >= 0) return n;
#if defined(__wasi__)
    if (errno == EAGAIN) wasi_rearm(fd, 2);
#endif
    if (errno != EINTR) return fail(errno);
  }
}

int64_t goc_ev_shutdown(int64_t fd, int64_t how) {
  return ::shutdown(static_cast<int>(fd), how == 0 ? SHUT_RD : how == 1 ? SHUT_WR : SHUT_RDWR) < 0
             ? fail(errno)
             : 0;
}

#if defined(GOC_RT_NO_SOCKETS)
int64_t goc_ev_sock_addr(int64_t fd, int64_t which, uint8_t* ip, goc_int iplen) {
  (void)fd, (void)which, (void)ip, (void)iplen;
  return fail(ENOTSUP);
}
#else
// The local (which == 0) or peer address of a socket: stores 4 or 16 bytes
// of address in ip (at least 16 bytes) and returns len | port << 8.
int64_t goc_ev_sock_addr(int64_t fd, int64_t which, uint8_t* ip, goc_int iplen) {
  if (iplen < 16) return fail(EINVAL);
  sockaddr_storage ss;
  socklen_t sl = sizeof ss;
  int r = which == 0 ? ::getsockname(static_cast<int>(fd), reinterpret_cast<sockaddr*>(&ss), &sl)
                     : ::getpeername(static_cast<int>(fd), reinterpret_cast<sockaddr*>(&ss), &sl);
  if (r < 0) return fail(errno);
  if (ss.ss_family == AF_INET) {
    auto* sa = reinterpret_cast<sockaddr_in*>(&ss);
    std::memcpy(ip, &sa->sin_addr, 4);
    return 4 | (static_cast<int64_t>(ntohs(sa->sin_port)) << 8);
  }
  if (ss.ss_family == AF_INET6) {
    auto* sa = reinterpret_cast<sockaddr_in6*>(&ss);
    std::memcpy(ip, &sa->sin6_addr, 16);
    return 16 | (static_cast<int64_t>(ntohs(sa->sin6_port)) << 8);
  }
  return fail(EAFNOSUPPORT);
}

#endif  // GOC_RT_NO_SOCKETS

void goc_ev_close_fd(int64_t fd) {
  if (fd >= 0) ::close(static_cast<int>(fd));
}

}  // extern "C"
