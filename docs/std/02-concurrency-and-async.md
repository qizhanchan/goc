# Concurrency and Asynchronous Standard Library Design

Per `Spec26` and `Spec27`, the goc language itself has no built-in goroutines, channels, `select`, or runtime scheduler: the only execution unit recognized by the language is the OS thread (`Spec26.1.2`), and async capability consists solely of the compiler transforming `async`/`await` into stackless state-machine frames and providing a minimal protocol (`Spec27.3.8`). Thread management, blocking queues, event loops, executors, and the async networking/database ecosystem are all designed and evolved as part of the standard library.

## 1. OS Threads and Synchronization Primitives

### 1.1 `std/thread`: Pure-Library Thread Entry Points

`std/thread` is written entirely in goc and operates solely through runtime-wrapped platform thread primitives (`goc_os_thread_spawn`/`join`/`detach`/`num_cpu`), with no special compiler treatment whatsoever; all cross-thread safety boundaries are expressed via `Owned`, `Sendable`, and `Shareable` constraints on function signatures (`Spec26.1.3`).

| API | Signature Highlights | Semantics and Engineering Considerations |
|---|---|---|
| `Spawn` / `SpawnStack` | `move f Box[func() & Sendable]`, returns `Handle` | Internally wraps the closure and passes it to the OS thread via `unsafe.Leak` and `unsafe.FuncOf`; the new thread retrieves, executes, and destroys it via `unsafe.Adopt`. `SpawnStack` allows explicitly specifying stack size for deep recursion or C stack overhead. `Handle` holds an `atomic.Uintptr` (move-only), and `Join`/`Detach` guarantee idempotency via `Swap(0)`. |
| `SpawnWith` | `SpawnWith[S Owned & Sendable](move state S, move f func(move s S) & Owned & Sendable)`, returns `Handle` | `Spawn` for a thread that owns mutable state: `thread.SpawnWith(move lp, func(move l loop) { l.run() })`. A `move func` only reads its captures (`Spec19.2.4`), because a boxed function can be called again; here `state` is moved into `f`'s parameter, which `f` owns, changes and drops on the new thread. `f` is a named function, a literal without captures, or a `move func` whose captures move too. Written in safe code on `Spawn`: the state travels in a `cell.Var[?S]`, taken out once. No capacity-1 queue is needed for the hand-off. |
| `Parallel` | `Parallel(n int, body func(i int) & Shareable)` | Fork-join entry point: runs indexes 1..n-1 on exactly `n-1` other threads (not capped by CPU core count, making role-based partitioning convenient), index 0 on the calling thread, and waits for all of them to finish before returning. The other threads come from the runtime's kept idle threads (`goc_os_pool_run`), new ones when none is idle: there is no bound, so bodies that wait for each other cannot deadlock, and handing work to an idle thread costs a few microseconds instead of tens (`Parallel(8)` 57 → 33 µs on an M-series Mac). A kept thread that stays idle 10 s ends; at most 64 wait. Because the callback does not outlive the call, it can safely borrow the caller's local variables. |
| `ParallelChunks` | `ParallelChunks[T Sendable](s []T, chunk int, body func(i int, part []T) & Shareable)` | `Parallel` over the consecutive parts of one slice: call `i` gets a writable view of part `i` only (`chunk` elements, the last may be shorter). It is how a band-by-band image fill or any per-row output runs on several threads, which `Parallel` alone cannot express: a `& Shareable` body may not capture a writable slice. |
| `Both` | `Both(side func() & Sendable, body func())` | Two-way fork-join: `side` runs on another thread (a kept idle one, as `Parallel`'s) while `body` stays on the current thread, joining before return. Conflicting writes to the same variable by the two callbacks are rejected at compile time by the same-call aliasing rule (`Spec12.2.6`). |
| `Go` | `Go(move f Box[func() & Sendable])` | `Spawn` + `Detach` on a kept idle thread (a new one when none is idle), which goes back to waiting when `f` returns: for short work started often, such as `exec.Offload`'s blocking calls. Long-lived threads stay `Spawn`'s. |
| `Scope` | `Scope(body func(g *const Group))`, `g.Spawn(move f Box[func() & Sendable])` | Designed for dynamic dispatch scenarios such as accept loops: no need to store each `Handle` individually; `Scope` returns only after `body` returns and all threads in the group finish (with the counter living on `Scope`'s stack frame). **Key difference from Rust's `std::thread::scope`**: threads in the group do not borrow external local variables and require `Owned`; use `Parallel` or `Both` when borrowing local variables is needed. |
| `OnStack` | `OnStack(stackBytes int, f func() & Sendable)` | Synchronously runs `f` on a new thread with the specified stack size and waits for it to return, used for deep-recursion isolation or small-stack depth limit testing. Under ASan (4x) and `-O0` (2x) builds, the runtime automatically scales up the requested stack size to prevent false-positive overflows from instrumentation or unoptimized frames. |
| `NumCPU` | `NumCPU() int` | Returns the number of logical CPU cores on the host. |

### 1.2 `std/queue`: Cross-Thread Blocking Queues

`std/queue` provides the `Queue[T Sendable & Owned]` handle type (copyable, satisfying `Sendable` and `Shareable`) to replace Go's cross-thread channels:

- **Data structure**: Backed by `sync.Mutex[state[T]]` (containing a `Vec[?T]` ring buffer where elements enter and leave via `mem.Swap`) plus two raw pointers to wait words inside `state`. The struct is annotated with `unsafe @assume(Sendable, Shareable)` (the `Mutex`'s inner data lives on the heap until the last handle is destroyed, so its address is stable).
- **Lost-wakeup-free wait protocol**: The runtime provides `goc_futex_wait(addr, expected, timeout_ns)` and `goc_futex_wake(addr)` backed by a 256-bucket address hash table (parking lot), avoiding per-wait-word OS object allocation. The queue maintains `recvSeq`/`sendSeq` sequence numbers and `recvWaiters`/`sendWaiters` counts: a waiter reads the sequence number first, acquires the lock to confirm the queue is empty/full, and then calls `goc_futex_wait` with the original sequence number; a waker updates the sequence number first and then checks the waiter count, skipping the syscall when no one is waiting.
- **Semantic conventions**: `Send` on a closed queue panics; `Close` is idempotent; `TrySend` returns the value intact when full or closed; `RecvTimeout` returns `(item ?T, ok bool)` (`ok == false` indicates timeout); `Iter()` returns an iterator satisfying `Next() ?T` (`Spec21.2.6`), because `Queue`'s own methods take `*const` whereas `range` iterators require a pointer receiver on `Next`.

### 1.3 `sync`, `io.Pipe`, `time`, and `context`

- **`sync` primitives**: `sync.Mutex[T]` directly wraps the platform mutex and tracks the owning thread; same-thread re-entrant locking deterministically panics (`Spec10.1.5`). `m.Lock()` gives a guard used like a pointer to the value, which unlocks when it ends (`Spec10.1.4`): `closed := t.mu.Lock().closed`. Go's `RWMutex` guards no value, so its `Lock` and `RLock` return nothing and pair with `Unlock` and `RUnlock`. `RWMutex`, `Once`, `WaitGroup.Wait`, `Cond.Wait`, internal locks in `Map`/`Pool`, and the lock words in `sync/atomic.Value`/`Pointer` uniformly use a "short spin for 64 rounds, then block thread via `goc_futex_wait`" mechanism (`WaitGroup` also pairs a 32-bit generation word and `Cond` a sequence word, with `seq_cst` reads/writes on counts and sequences to prevent lost wakeups). `WaitGroup.Go` remains an `unsafe func` per `Spec26.1.3` because the new thread borrows the `WaitGroup` address.
- **`io.Pipe`**: Redesigned as cross-thread-safe handles (`PipeReader`/`PipeWriter` satisfy `Sendable` and `Shareable`), also backed by `sync.Mutex[pipeState]` plus wait words. Semantics match Go (`Write` blocks until the reader consumes the data or the pipe closes; multiple writers queue up), with the sole difference that `Write` copies data into the shared state to avoid passing borrowed slices across threads.
- **`time`**: Removes channel-based `Timer.C`, `Ticker.C`, `After`, and `Tick`, replacing them with `Timer.Wait() bool` (returns `true` on firing, `false` if stopped or already consumed) and `Ticker.Next() ?Time` (returns `nil` after `Stop`, usable directly in `for t := range &ticker`). Driven in the background by two separate OS threads (a timer service thread and a callback thread), with `AfterFunc` callbacks executing sequentially on the callback thread.
- **`context`**: Removes `Done()`, no longer providing a channel substitute for cancellation. Polling code checks `Err()`; blocking calls take timeouts from `Deadline()`; interrupting blocking operations uniformly uses `context.AfterFunc` (e.g., triggering `Stopper.Stop()` or setting an expired deadline); when blocking to wait for cancellation is needed, `AfterFunc` sends a signal to a `queue.Queue`. `AfterFunc` callbacks share `time`'s callback thread with timer cancellations, and documentation explicitly requires callbacks not to block for long periods.

## 2. Cross-Thread Cancellation Pattern (`Stopper`)

### 2.1 Unified Contract

Under the exclusive borrowing model, a listening socket (`*net.Listener`) or a running server (`*http.Server`) can only be exclusively held by a single thread at any given time; an external control thread cannot directly call `Close()` on it while it is blocked. To address this, the standard library establishes a unified **`Stopper` cross-thread cancellation pattern**:

1. Before entering the service loop, the resource owner calls `Stopper()` to obtain a copyable control handle that satisfies `Sendable` and `Shareable`.
2. Calling `Stop()` from any thread is idempotent and returns immediately, safely waking and terminating the party blocked in accept or an event loop.
3. The underlying resources (sockets, listeners, server state) remain the responsibility of the original owner for closing and destruction; `Stopper` does not seize ownership.

### 2.2 Two Implementation Paths

- **`net.Listener.Stopper()`** (including `TCPListener` and `UnixListener`): Lazily creates a wakeup pipe pair. A listener with a `Stopper` uses `poll` in `Accept` to wait on both the listening socket and the pipe read end simultaneously; once `Stop()` writes to the pipe, any in-flight and subsequent `Accept` calls immediately return `ErrClosed`. This mechanism avoids cross-platform differences in whether closing or `shutdown`-ing a listening socket wakes `accept` (for example, `shutdown` does not wake a listening `accept` on macOS), and listeners that never call `Stopper()` consume no extra file descriptors. `Listener.SetDeadline` is also provided for non-blocking probing.
- **`http.Server.Stopper()`**: Under the hood, uses `exec.Signal` to notify the watchdog task on the server's executor to initiate a graceful stop (matching the stop-triggering part of `Shutdown`), causing `ServeOn` to return `ErrServerClosed`. In multi-core `ServePerCore` scenarios, callers can collect each core's `Stopper` handle inside the per-core constructor callback `mk` for unified server shutdown.

### 2.3 Boundaries of `net.Conn`

Synchronous `net.Conn` methods take `*Conn`, so a connection is held by only one thread at a time, and timeout cancellation relies on pre-configured deadlines. `net.Conn.Stopper()` gives a handle whose `Stop()`, from any thread, shuts the connection down and so ends a `Read` or `Write` in progress; `tls.Conn.HandshakeContext` uses it. Full-duplex cross-thread usage (one thread reading while another writes to the same connection) is not yet provided and will be designed together with connection read/write splitting when concrete requirements arise (see [03-spec-feedback.md](03-spec-feedback.md), Section 6.1).

## 3. Per-Core Event Loops and Async Runtime

For high-concurrency network and database services, goc's primary model is **one independent event loop per core (shared-nothing / per-core)** running stackless coroutines based on `Spec27`.

### 3.1 `std/future`: Protocol Layer Between Compiler and Executor

`std/future` defines the minimal async protocol recognized by the language (`Spec27.3.8`):
- `future.New(f(args)) Task[R]`: Evaluates all `Owned` arguments and allocates a frame, producing an unstarted `Task[R]`; `Start()` binds it to the current thread and converts it into a `Frame[R]` (non-transferable, satisfying neither `Sendable` nor `Shareable`).
- `Poll[R]` (`Ready(R)` / `Pending`), `Context`, and `Waker`: The executor drives `Frame.Poll(cx)` to advance the state machine; leaf futures save a copy of `Waker` before returning `Pending` and wake it when ready.
- `future.Catch(f)` and `future.CatchValue(f)`: take a panic in `f` (and the tasks it awaits) as an `error`; other tasks on the executor are not affected (`Spec22.1.5`). Synchronous code uses `runtime.Catch`. The servers of `net/http` and `exec/web` wrap each request: when a handler panics they log it, answer 500, close the connection and go on.
- Combinators `future.Join` and `future.Race` (`Spec27.3.13`): Internally, the standard library uses `unsafe(future.New(…))` to construct two `async` callbacks as sub-frames embedded inside the combinator's own frame, exposing a completely safe external signature. Concurrent write conflicts to the same variable between the two branches are caught at compile time by `Spec12.2.6`, and `Race` immediately destroys (cancels) the other branch as soon as either completes.

### 3.2 `std/eventloop`: Platform Event Loop Layer

`std/eventloop` wraps platform `kqueue` (macOS/BSD) and `epoll` (Linux), providing non-blocking TCP listening and connecting, timer management, `Group` (multi-core port-sharing listener group), `Single`, `ListenerFromFd`, `ShutdownFd`, `Listener.Addr`, and cross-thread wakers for executors and upper-layer networking libraries to build async leaves.

### 3.3 `std/exec`: Per-Core Executor and Blocking Offload

`std/exec` builds atop `std/future` and `std/eventloop`, handling single-threaded task scheduling, I/O and timer leaves, cancellation cleanup, and cross-thread bridging:

- **Executor and task lifecycle**: `Rt` encapsulates a per-core event loop and ready queue; `Rt.Run` includes a re-entrancy check; `Rt.Block(f async func())` provides a thin wrapper for synchronous code to block until a single async entry point finishes. `exec.Spawn[R](rt, task)` returns a `JoinHandle[R]`; leveraging `drop` (`Spec16.2.4`), dropping the handle automatically cancels the corresponding task, while explicitly calling `Detach()` allows the task to continue running.
- **Multi-core startup**: `exec.PerCore(n, start)` launches independent threads and per-core `Rt` instances for the specified core count. Currently, executor 0 (the calling thread) returns its error verbatim, while errors from other executors preserve only the error message (see [03-spec-feedback.md](03-spec-feedback.md), Section 5 for details).
- **Executor context and cross-thread coordination**:
  - `await exec.Current()`: Retrieves the `Rt` of the current task via the executor handle carried in `future.Context`, allowing zero-value-initialized upper-layer components (such as a zero-value `http.Client`) to work without passing `Rt` explicitly.
  - `exec.Signal`: Allows any OS thread to call `Fire()`, waking a task awaiting `await sig.Wait()` inside the target executor.
  - `exec.Offload[R](rt, f)`: A general-purpose blocking offload facility built on `exec.Signal`, moving blocking syscalls that cannot be made async (such as `getaddrinfo` DNS resolution) onto worker threads (`thread.Go`: kept idle threads) so they do not stall other tasks on the current event loop (working with `Spec27.3.11`'s `@blocking` checks).
- **Strict leaf readiness and `drop` cancellation**: `exec.Listener`, `exec.Conn`, and timer leaves all implement `drop` (`Spec27.3.9`), automatically withdrawing registered wakers from the event loop upon task cancellation or completion to eliminate dangling wakeups. All I/O leaves explicitly verify during `Poll` whether their own waker was consumed by the event loop, preventing premature false-readiness in `future.Join`/`future.Race` caused by another branch waking up (e.g., `Dial` returning before the connection is established).

## 4. Async `net/http` Architecture Design

`net/http` initially explored a synchronous multi-threaded design ("one kqueue/epoll polling thread + multiple worker threads"), but after `Spec27` landed, it was completely rebuilt atop `std/exec`'s per-core event loop to avoid maintaining separate sync and async HTTP ecosystems. The architecture centers on four core decisions:

### 4.1 Handler Abstraction: Constraints with `async` Methods + `Box[HandlerFunc]`

- Both `Handler.ServeHTTP` and `RoundTripper.RoundTrip` are `async` methods. Per `Spec27.3.1`, interfaces with `async` methods can only serve as generic constraints, not dynamic interfaces.
- Locations requiring dynamic storage (`Server.Handler`, `ServeMux` routing table, middleware chains, `Client.Transport`) uniformly store `Box[HandlerFunc]` and `Box[RoundTripFunc]` (`HandlerFunc` is `async func(w *ResponseWriter, r *Request) & Owned`), with `HandlerOf[H Handler](move h H)` and `RoundTripperOf` provided for boxing (calling through a boxed function allocates the callee frame on the heap; see `Spec27.3.4`).
- **Handlers no longer require `Sendable`/`Shareable`**: Each `Server` belongs to the single executor thread on which it runs (`ServeOn`). Handlers interleave concurrently on the same thread and can directly hold per-core `sql.DB`, `http.Client`, or `shared.Ptr`/`cell.Var` state without locking.

### 4.2 Synchronous `ResponseWriter` and Async `Flush`

- `ResponseWriter` remains an ordinary dynamic interface with synchronous `Header()`, `Write([]const byte)`, and `WriteHeader(int)`, preserving direct compatibility with `fmt.Fprintf`, `io.Copy`, `ServeContent`, `httptest.ResponseRecorder`, and synchronous middleware wrappers.
- The server buffers written data in memory, attempting a non-blocking direct socket write once the buffer exceeds 64 KiB; after the handler returns, the connection task asynchronously flushes any remaining bytes. When explicit backpressure or streaming push is needed, callers invoke `await http.NewResponseController(w).Flush()` (which internally identifies the server writer via `Spec23.2.8`'s `rw.(?*response)` and suspends until the write completes).

### 4.3 Bounded Pre-Buffered Request and Response Bodies

- **Server request body**: Before invoking the handler, the connection task finishes reading the request headers (bounded by `MaxHeaderBytes`) and the framed request body (`Content-Length` or chunked decoding with trailers). If it exceeds `Server.MaxBodyBytes` (defaulting to `DefaultMaxBodyBytes` = 10 MiB), the server immediately responds with `413` and closes the connection without invoking the handler; requests with `Expect: 100-continue` receive `100 Continue` before reading the body. `Server.BeforeBody`, if set, runs between the two, once the headers are in and before any of the body is read: it can refuse a request (a missing token, say) by writing a response, so that a stranger's body takes no memory. This keeps `r.Body` a synchronous `io.Reader`, allowing ecosystem code such as `io.ReadAll` and `json.NewDecoder(r.Body)` to work unchanged.
- **Client response body**: `Transport.RoundTrip` reads the entire response body before returning (up to `Transport.MaxResponseBodyBytes`, defaulting to 64 MiB) and immediately returns the idle connection to the per-core lock-free connection pool (`cell.Var`), eliminating the common Go pitfall of exhausting the connection pool by forgetting to `Close` the response body.
- **Streamed response bodies**: with `Request.Stream`, `RoundTrip` and `Client.Do` return once the headers are in, and the body is read from the connection with `Response.Stream`, a `BodyStream` whose `Read` is `async`. The connection goes back to the pool at the end of the body; closing or dropping the stream earlier closes the connection. After `101 Switching Protocols` the stream is the connection itself: one task may read it while another writes. Streamed request bodies are still an extension (see [03-spec-feedback.md](03-spec-feedback.md), Section 6.2).

### 4.4 Async Client, Zero-Value Resolution, and Thin Blocking Wrappers

- `http.NewClient(rt)` / `http.NewTransport(rt)` create async clients bound to an executor, with `Do`/`Get`/`Post`/`PostForm`/`Head` all being `async` methods; zero-value `Client`/`Transport`/`NewClientConn` without an explicitly bound executor automatically fetch the current executor via `await exec.Current()` when called.
- Package-level blocking functions (`http.Get`/`Post`/`PostForm`/`Head`) and blocking server entry points (`Server.Serve`/`ListenAndServe`) no longer maintain a second implementation; all are thin wrappers over `exec.Rt.Block` (package-level client functions run each single request on a temporary executor without connection reuse).
- The multi-core HTTP server entry point is `http.ServePerCore(addr, n, mk)`: built on `exec.PerCore` and `eventloop.Group`, it invokes `mk(rt, i)` on each core's thread to independently construct that core's `Server`.
- Global `DefaultServeMux` and package-level route registration are completely removed (see [00-overview.md](00-overview.md), Section 3.1).

### 4.5 Connection Tasks, Timeouts, DNS Resolution, and Shutdown Semantics

- **Subtask sets and borrowing**: Connection tasks run as a subtask set inside `ServeOn`'s frame and can therefore safely borrow `Server`; when `ServeOn` is canceled, subtasks are destroyed first in LIFO order.
- **Timeouts and true cancellation**: Server `ReadTimeout`, `ReadHeaderTimeout`, `WriteTimeout`, and `IdleTimeout` are enforced by a subtask polling at one-quarter of the timeout interval and triggering `eventloop.ShutdownFd`. Client `Client.Timeout`, request context deadlines, `ResponseHeaderTimeout`, `ExpectContinueTimeout` (waiting for `100 Continue` or timing out before sending the request body), and server `TimeoutHandler` are all implemented via `future.Race` with timers, immediately canceling the handler or request at timeout suspension points (`Spec27.3.7`) and fully restoring Go semantics.
- **Cancellation from other threads**: a request whose context can be canceled is raced against `rt.Done(ctx)`, which an `exec.Signal` wakes from any thread; it ends the wait for a free connection (`MaxConnsPerHost`), the name lookup, connecting, the TLS handshake, the headers, and the reads of a streamed body.
- **Async DNS resolution**: `Transport.DialContext`/`Dial` is `async`; the default dialer connects directly for IP addresses and looks hostnames up on a worker thread via `exec.Offload`, without blocking the event loop. It tries every address, and the other address family after 300 ms (RFC 8305).
- **Difference between `Close` and `Shutdown`**: `Shutdown` closes the listener, calls `shutdown(2)` on idle connections, and waits for each `ServeOn` to return, guaranteeing that the port is released upon return; `Close` immediately calls `shutdown(2)` on all connections without waiting for the accept loop to exit—if immediate port rebinding is required, wait on `Shutdown`.

### 4.6 HTTPS and `crypto/tls`

- **One protocol, two connections**: `crypto/tls` is one engine without I/O (records in, records out; the handshake is an `async` function that waits for input). `tls.Conn` runs it over a `net.Conn` for threads, `tls.AsyncConn` over an `exec.Conn` for async functions. An `AsyncConn` may be read by one task and written by another.
- **Algorithms** follow NIST's [transition timelines](https://csrc.nist.gov/projects/crypto-transitions/timelines): the ML-KEM hybrids and ML-DSA first (ML-DSA-65 before -87 and -44), then P-384 and P-521, and last X25519, P-256 and Ed25519 (Go prefers those). The small curves stay on, since most public certificates still use P-256; NIST disallows them after 2027 except as a part of a hybrid. A TLS 1.2 server follows its own order, not the client's. `MLKEM768` and `MLKEM1024` alone need `Config.CurvePreferences`. There is no setting that refuses a peer's P-256 or RSA certificate; use `VerifyConnection`.
- **Shared configurations**: Go shares a `*tls.Config` and says not to change it; here it is a `sync.Ref[tls.Config]`, which cannot be changed. `tls.CloneConfig` makes a variant; the callbacks it does not replace are those of the original.
- **Verification** is on by default, against the system's roots (`crypto/x509`; on macOS the Security framework). It may block, so an `AsyncConn` runs it on a worker thread. The errors are Go's: `tls.CertificateVerificationError` with the chain, around `x509.UnknownAuthorityError`, `x509.HostnameError` or `x509.CertificateInvalidError` (`errors.As`).
- **Servers**: `Server.ServeTLS` and `ListenAndServeTLS` block, as `Serve` does; `Server.ServeTLSOn(rt, ln, config)` is the async form. `Request.TLS` and `Response.TLS` hold the connection's state.
- **Not there yet**: Encrypted Client Hello, QUIC, and an `https://` proxy for an `https://` URL.

### 4.7 `http.SharedClient`: One Client for Many Threads

- **What it is for**: a `Client` belongs to one executor, and the package-level `http.Get` opens a connection per call. A program whose threads all make requests uses one `http.SharedClient`: a copyable, `Sendable` handle whose `Do`, `Get`, `Post` and `RoundTrip` block, over one pool of connections. Requests and responses are the types of `Client`.
- **How it works**: the client has one thread of its own with an executor and an ordinary `Client` on it. The thread starts with the first request, and ends on `Close` or when the last handle is gone and the responses still being read have ended. After `Close`, everything in progress fails with `http.ErrClientClosed`.
- **Settings**: `NewSharedClient(mk)` runs `mk` on that thread to make the `Client`, so `Transport` hooks, a `Jar` or `CheckRedirect` need not be `Sendable`; `NewTransportClient(rt, transport)` makes one from a `Transport`. The hooks must not use the `SharedClient` itself.
- **Bodies**: a response is returned with its header. Reading blocks; at most `http.SharedBodyBuffer` (256 KiB) is held per response, then the sender waits. `Response.SharedBody()` is a handle for reading it on another thread, also after the client's handles are gone, and for writing after a `101`. Dropping a response half-read closes its connection; canceling the request's context does too, whether or not anybody reads.

### 4.8 HTTP/2

- **Three layers.** `net/http2/hpack` compresses headers. `http2.Session` is one end of a connection without I/O, as `tls.Session` is for TLS: it is given the bytes that arrive (`Feed`) and gives those to send (`Take`), so any event loop can run it, a proxy's too. `http2.Conn` runs a session on an executor, with `async` methods to open, accept, read and write a `Stream`; protocols of their own on HTTP/2, such as gRPC, use it directly. `net/http` maps requests and responses onto it, with the same `Handler`, `Request` and `Response`.
- **When it is used.** Servers offer it by ALPN with every `ServeTLS`, and clients ask for it with `https://`, unless a custom dialer or `TLSClientConfig` is set without `ForceAttemptHTTP2`: Go's rules. `Protocols` changes that; `SetUnencryptedHTTP2` adds HTTP/2 without TLS, on the same port as HTTP/1.1 for a server that has both.
- **Flow control.** The connection's window is given back as data arrives and a stream's as it is read, so a stream that nobody reads costs at most its own window (`MaxReceiveBufferPerStream`) and does not stop the others. A server that wants less memory per connection lowers that and `MaxConcurrentStreams`.
- **Bodies** follow 4.3: a server reads a request's body whole, up to `MaxBodyBytes`, for each stream. A client reads a response as it arrives with `Request.Stream`.
- **Cancellation.** A client that gives a request up resets its stream; the handler's context is canceled, and the handler goes on until it looks, as in Go. Dropping a `Stream` tells the peer that the rest is not wanted.
- **Limits on hostile peers**: streams that are reset too often ("rapid reset", 1000 at once and 33 per second), header blocks that do not end or that grow when they are decoded, frames that only want an answer, and peers that do not take what they asked for (`Server.WriteTimeout`, per request).
- **The task behind a client's connection** is a background task (`exec.Rt.SpawnBackground`): it does not keep `Run` or `Block` from returning, which ends it; the next request on the connection starts another.
- **Left out**: server push (optional in RFC 9113, and given up by browsers), priorities (streams with data take turns), and extended CONNECT (WebSocket over HTTP/2).
- **Checked with** h2spec (all 146 tests; in strict mode all but the one that sends a wrong preface to a port that also speaks HTTP/1.1, which gets an HTTP/1.1 answer), and against Go's client and server, curl, and public servers.

## 5. Async Generic `database/sql` and Driver Ecosystem

`database/sql` was likewise redesigned for the per-core async executor model, serving as a flagship proving ground for generic `async` constraints (`Spec27.3.1`), type packs (`Spec18.3`), and `drop` cleanup (`Spec16.2.4`).

### 5.1 Single-Core Single-Threaded `sql.DB[C driver.Conn]`

- `sql.DB[C driver.Conn]` is parameterized by the driver connection type `C`, with its connection pool stored in the current core's `cell.Var`—completely lock-free and never shared across threads. **This is an intentional design aligned with per-core event loops**, not a missing feature: multi-core services open one `DB` per core inside each core's startup callback, sizing total capacity as `per-core MaxOpenConns × cores`.
- While the driver performs async I/O, the connection object is moved out of the `Var` pool and owned by the active task, strictly satisfying `Spec27.3.6` (`Var` borrow guards never live across suspension points); when active connections reach `SetMaxOpenConns`, tasks suspend waiting for a connection to be returned.

### 5.2 Removing the Global Driver Registry

- `driver.Conn` is a generic constraint declaring `async` methods (connection-centric: prepare, execute by handle, read rows), replacing dynamic interface composition.
- Go's global driver registry (`sql.Register` and string-lookup `sql.Open(name, dsn)`) is removed. Instead, each driver package directly provides a strongly typed `Open` function returning `sql.DB[C]`, eliminating package-level mutable state and implicit `init` side effects while enabling full static monomorphization and zero-allocation inline frames on hot paths (`Spec27.3.5`).
- `CloseStmt` and `CloseRows` remain synchronous methods; drivers can queue cleanup commands to execute before the next operation, keeping common business-code idioms like `defer rows.Close()` valid (`Spec27.3.3` forbids `await` inside `defer`).

### 5.3 `Scan`, `ScanDests`, and Hot-Path Optimizations

- `Exec*`, `Query*`, and `QueryRow*` (across `DB`, `Tx`, `Conn`, and `Stmt`) restore Go-style `args ...any` variadics (`Spec18.3`), with public methods acting as thin shells that collapse heterogeneous arguments at compile time into a homogeneous parameter slice for the internal core; `QueryRow` reads the first row before returning so `Row.Scan` remains synchronous.
- `Rows.Scan` and `Row.Scan` likewise use `dest ...any` to provide the same call experience as Go. Because `Spec18.3.9` forbids expanding slices into type packs and `Spec18.3.5` forbids helper functions from returning views borrowed from type packs, the standard library additionally exposes `Rows.ScanDests` and `Row.ScanDests` specifically for dynamic scan scenarios where column counts are only known at runtime.
- Hot-path optimizations: `Rows` holds the connection directly while open to avoid per-row return/reacquire cycles; parameter conversion is consolidated into a single `Vec` allocation; `Scan` reads directly into integer and floating-point destinations numerically without intermediate destination containers or text conversion, cutting a 20-row × 6-column I/O-free benchmark from 5.0 µs to 1.3 µs and matching hand-written dedicated clients in throughput under real e-commerce load tests.

### 5.4 `drop`-Driven Auto-Return and Immediate Rollback

`Rows`, `Tx`, `Conn`, and `DB` all implement `drop` (`Spec16.2.4`):
- When a task is canceled mid-query or mid-transaction (`Spec27.3.7`) or a function returns early, object destruction automatically returns the connection to the pool, preventing connection leaks and eliminating boilerplate `defer tx.Rollback()` in Go.
- To prevent uncommitted transactions from merely queuing `ROLLBACK` until the next connection reuse—which would hold database row locks for prolonged periods (causing concurrent checkout requests to block on locks until timeout)—`driver.Conn` specifically defines a synchronous `AbortTx` method: an uncommitted `Tx` immediately sends a `ROLLBACK` command over the non-blocking socket during `drop`, leaving its reply to be drained before the next command on that connection, thereby releasing server-side row locks immediately within synchronous destructor constraints.

### 5.5 Drivers and Clients in Practice: `mysql` and `redis`

- **`std/database/mysql`**: Fully implements the `driver.Conn` constraint, supporting DSN parsing, TLS (`tls=true|skip-verify|preferred`), host names, timeouts, `parseTime`, `driver.Value` binary protocol encoding/decoding, an LRU cache of up to 256 server-side prepared statements keyed by SQL, and the `AbortTx` immediate rollback mechanism described above. A `Conn` from `Connect` also runs statements in the text protocol (`ExecText`, `QueryText`), reads the first result set of a `CALL`, and tells its connection ID (for `KILL QUERY`) and column types.
- **`std/database/redis`**: Provides a per-core single-threaded connection pool, generic `Do`, and typed commands. Because `Spec27.3.5` forbids direct or indirect recursion in `async` functions (to prevent unbounded inline coroutine frames), arbitrarily nested array replies in the RESP protocol are parsed using an explicit stack and iterative loop instead of recursion.
