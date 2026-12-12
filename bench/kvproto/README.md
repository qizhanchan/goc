# kvproto: Prototyping and Comparing Concurrency Models

Comparing several ways of writing a server across two representative workloads, looking at **per-core efficiency** and **the resulting code**, to inform `async`/`await` and std's event loop
(decided on 2026-12-08: `async`/`await` goes into spec v0.1, servers use one event loop per core).

- **Workload A: Redis-like KV server.** RESP protocol `GET`, `SET`, 100k keys, 64-byte values, random reads via `redis-benchmark`.
- **Workload B: Typical business request.** HTTP `GET /u/<id>`: sequentially fetches `user:<id>` and `stats:<id>` from the KV server (`redis-server`), formats JSON, and returns it.
  Each request waits on three I/O operations on the server (reading the request, plus two KV round trips). wrk with random IDs.

## Approaches Compared

| | Approach | Files |
|---|---|---|
| P1 | One thread per connection, blocking I/O (writable today with v0.1 std) | `p1/`, `p1web/` |
| P2 | One thread, one event loop (kqueue), callbacks + hand-written state machine (Redis style) | `p2/` (`loop.goc` is the event loop library), `p2web/` |
| P3 | One event loop + `async`/`await`: `serve.async` is what the user would write (syntax didn't exist yet), `main.goc` is the manually lowered result following compiler lowering | `p3web/` |
| P4 | P2 rewritten on top of std's event loop (`std/eventloop`), with connections distributed via `eventloop.Group` when running multiple loops | `p4/` |
| P5 | P3's `serve.async` written with real `async`/`await` (Spec27), running on `std/exec` | `p5web/` |
| go | One goroutine per connection, `GOMAXPROCS=1` | `go/`, `goweb/` |
| redis | `redis-server` itself (single-threaded event loop) | — |

The three goc variants share the same protocol code (`common/`, symlinked into each directory), differing only in I/O and concurrency model. In Workload B, each HTTP connection owns its own KV connection (best case for P1, no connection pool needed).

## Running

```bash
bench/kvproto/run.sh      # Workload A, ~70s
bench/kvproto/runweb.sh   # Workload B, ~80s
bench/kvproto/runscale.sh # Multi-core scaling for Workload A, ~2 min
```

Requires `redis-server`, `redis-benchmark`, `wrk`, and Go.

**The primary metric is server CPU per request** (`user+sys` from `ps` before/after, summed across all threads; per-core rps = 1e6 / µs per req).
Because the load generator and server run on the same machine, a single `redis-benchmark` process saturates itself around ~50k rps, so total rps cannot distinguish servers;
and since macOS does not allow pinning processes to cores, converting via CPU time provides a pinning-independent comparison.

## Results (2026-12-08, Apple M-series 10-core, macOS)

**Note:** Sophos endpoint security runs persistently on this machine, consuming 100%+ CPU and intercepting process and network events. As a result:
- Syscalls are unusually expensive: even Redis takes 16–25 µs per request (typically a few microseconds on Linux).
- Absolute numbers vary by 30–50% between rounds.

**Compare only ratios within the same round.** Absolute numbers must be re-measured on Linux with `perf`.

### Workload A: Server CPU per Request (µs), Two Rounds

| | c=50 | c=50, pipeline 16 | c=500 |
|---|---|---|---|
| redis | 16.4 / 24.8 | 1.20 / 1.83 | 16.9 / 24.4 |
| go | 20.1 / 29.3 | 1.20 / 1.77 | 19.8 / 29.4 |
| **P1** thread per conn | 22.4 / 41.7 | 1.57 / 3.13 | 23.9 / 45.2 |
| **P2** event loop | 17.8 / 29.2 | 1.23 / 1.57 | 18.4 / 23.6 |

- **P2 is essentially on par with Redis** (8% difference in round 1, slightly faster at c=500 in round 2). At 18–29 µs per request, that translates to 34k–56k rps per core; on Linux where syscalls are much cheaper, it will only be higher.
- **P1 uses 26%–92% more CPU per request than P2.** The gap widens with more connections; with pipelining it reaches 2×, because every batch of commands triggers a context switch.
- Without pipelining, P1 achieves 22k–45k rps per core, barely and inconsistently meeting the "30k–50k rps per core" target.

### Workload B: Frontend Server CPU per Request (µs), Two Rounds

| | c=50 | c=500 |
|---|---|---|
| go | 54.7 / 67.5 | 56.1 / 67.5 |
| **P1** thread per conn | 73.6 / 76.4 | 100.9 / 84.9 |
| **P2** event loop, callbacks | 55.2 / 70.3 | 54.7 / 69.3 |
| **P3** event loop, lowered async | 58.5 / 76.4 | 59.2 / 77.0 |

- Each request waits on three I/O operations. **P1 uses 9%–85% more CPU than P2**, worst at c=500: 500 threads, switching threads on every wait.
- **P3 costs 6%–11% more than hand-written callbacks**, due to general executor overhead: extra wakeups from edge triggering, task lookup by fd, and state dispatch in frames. All of these can be optimized, e.g., only registering write events when needed and inlining child frames.
- Go's goroutines match P2.
- RSS is small across all: P1 uses 9–11 MB at 500 connections (thread stacks committed on demand).

### Cache Misses

`xctrace`'s CPU Counters template only samples user space by default, and selecting L1D misses requires building a custom template in Instruments; meanwhile the overhead here is dominated by kernel syscalls and thread switching.
Thus this machine did not produce reliable cache miss numbers; `perf stat -e cache-misses,context-switches` on Linux is needed to fill this in,
as well as separating how much of the thread model's extra CPU comes from switching itself versus post-switch cache/TLB misses.

### Multi-Core: One Loop per Core (`runscale.sh`)

P2 adds `LOOPS=n`: `n` threads each run an event loop, all listening on the same socket, accepting independently, each with its own store (pre-populated with 100k keys at startup).
P4 is the same server written on `std/eventloop`, with connections distributed across loops via `eventloop.Group` (loop 0 accepts and round-robins on macOS; one `SO_REUSEPORT` socket per loop on Linux).
This measures whether the I/O path scales with cores; key-sharding and forwarding commands to the owning core were not implemented. The baseline is Go with `GOMAXPROCS=n` (one store with one lock).
Workload: one `redis-benchmark --threads 4`, 200 connections, random GET, no pipelining. Two rounds:

| | rps | CPU per req (µs) | p99 | Per-thread share of server CPU |
|---|---|---|---|---|
| P2 ×1 | 47044 / 52133 | 18.2 / 15.5 | 6.1 / 4.2 ms | 100% |
| P4 ×1 | — / 51055 | — / 17.3 | — / 4.4 ms | 100% |
| go ×1 | 46140 / 47992 | 20.2 / 19.3 | 6.5 / 4.6 ms | |
| P2 ×2 | 42851 / 47051 | 24.1 / 18.7 | 5.8 / 4.6 ms | 48% 50% / 37% 60% |
| P4 ×2 | — / 44435 | — / 23.6 | — / 5.0 ms | 50% 47% |
| go ×2 | 42842 / 41374 | 25.4 / 30.2 | 6.3 / 5.3 ms | |
| P2 ×4 | 44428 / 38687 | 19.9 / 24.3 | 5.4 / **11.2 ms** | **36% 56% / 79% 12%** (only 2 of 4 loops got connections) |
| P4 ×4 | — / 41365 | — / 25.9 | — / 5.8 ms | 25% 24% 24% 24% |
| go ×4 | 38073 / 36894 | 35.7 / 35.2 | 6.5 / 6.3 ms | 7–8 threads at 5%–16% each |

(Round 2's P4 was before the two optimizations below, using 12% more CPU than P2 on a single loop; after optimizing, across three alternating rounds, P4 is 19.2–20.7 µs vs. P2's 18.9–20.1 µs, a 2%–3% difference.)

- **Throughput scaling cannot be measured on this machine:** running two independent single-loop servers each with its own load generator simultaneously yields 39.5k rps total, the same as one server alone (39.0k).
  Total localhost loopback TCP throughput is capped around ~40k–50k rps by the OS (likely Sophos network filtering), regardless of the server. Throughput scaling must be measured on Linux.
  When throughput is flat and loop count increases, fewer events are handled per wakeup, so CPU per request rises slightly with loop count across all three approaches.
- **Shared-lock approaches get more expensive with more cores:** Go's CPU per request rises 77%–82% from 1 P to 4 Ps (lock contention plus scheduler spinning looking for work); one-loop-per-core rises 9%–67%, attributable to the previous point.
- **Sharing a single listening socket skews connection distribution:** when all loops wait on the same socket, whichever wakes first accepts; at P2 ×4, connections landed on only 2 loops and p99 doubled.
  With `eventloop.Group` actively distributing connections, all four loops take 24%–25% each and p99 matches a single loop.
- **P5 (2026-12-08, compiler-lowered) matches manual lowering and callbacks** (`runweb.sh 4`, single loop): CPU per request 55.9 µs (50 connections) and 61.1 µs (500 connections),
  vs. P3 62.3 / 57.9, P2 58.3 / 59.3, Go 55.5 / 58.3; RSS is ~1 MB higher (3 / 9 MB vs. 2 / 8 MB). Under `-O2`, awaited frames for `KVConn.Get`, `Read`, and `WriteAll`
  are placed inside `serve`'s frame, so each connection allocates only one `serve` frame.
- **Edge triggering needs two habits to avoid extra cost** (bringing P4 from 12% slower than P2 down to 2%–3%, documented in `std/eventloop`'s package docs):
  treat a short read (less than buffer size) as drained to save an extra read returning `ErrWouldBlock`; only register `Writable` when a write blocks and unregister when done, otherwise every send-buffer drain triggers a notification.

## Code Complexity

Non-blank, non-comment lines:

| | Workload A server | Workload B business logic |
|---|---|---|
| P1 threads | 89 (`p1/main.goc`) | 114 (`p1web/main.goc`, `serve` 44 lines, KV call 28 lines) |
| P2 callbacks | 143 (plus 202 lines reusable event loop lib) | 234 (`p2web/main.goc`) |
| P3 async (user-written) | — | 67 (`p3web/serve.async`, `serve` 33 lines) |
| P3 lowered (compiler-generated) | — | 234 (`p3web/main.goc`) |
| P5 async (real syntax) | — | 127 (`p5web/main.goc`, `serve` 42 lines; plus `main` and accept loop) |

- **P1 and P3 have the same source structure:** top-to-bottom control flow, local variables stay local, errors just `return`.
- **P2 splits a single request across three callbacks (`startRequest`, `httpReadable`, `kvReadable`):**
  - Local variables that live across I/O (`id`, first value, read offset) all move into the connection struct.
  - KV connections need a reverse lookup table to find their owning HTTP connection.
  - Full writes, errors, and closes must be handled in every callback.
  - Every additional downstream call adds another state and another callback.
- **P3's lowered code is as long as P2, but that's the compiler's job:** the user writes `serve.async`.
- When lowered, frames live in a `Box` inside a slab and never move, so `id` (borrowed from `buf` in the same frame) remains valid across `await` without `Pin`.
  Arguments to `pollGet` are re-passed from the parent frame on each poll, and borrow checking passes as usual (borrowing disjoint fields of the parent frame).

## Conclusions

1. **"One thread per request" carries a clear cost on high-concurrency I/O servers:** 1.1–1.9× more CPU than an event loop; the more connections and waits per request, the wider the gap.
   It suits tools and background jobs with few connections, but is not enough as the primary server model.
2. **Event loops match Redis and Go efficiency, easily hitting "30k–50k rps per core".** However, hand-written callbacks roughly double code size and grow with every downstream call.
3. **`async`/`await` lowered to "immovable frames + state machines" keeps user code as short as blocking style, within ~10% of hand-written callbacks with room to optimize.**
   This supports the direction of "compiler-transformed stackless coroutines, one event loop per core" (decided 2026-12-08, going into spec v0.1).
4. **One loop per core is no more expensive than a shared lock, whereas the latter scales poorly with cores** (Go costs ~80% more per request at 4 Ps); connections must be actively distributed by the event loop rather than sharing a listening socket.
5. **`std/eventloop` (step 1) has overhead comparable to a hand-written loop** (P4 is 2%–3% above P2) and an API sufficient to write servers like P2.

## Compiler Bug Found Along the Way

When calling a method on a handle type through a pointer, the receiver was treated as the handle itself instead of dereferencing the pointer to get the handle first.
Affected: `st *const sync.Mutex[T]; st.With(…)` and `r *const rc.Rc[T]; r.Get()`:
- `Mutex` locked the address of the pointer itself, and the callback received a garbage data pointer. The first version of P1 wrote data to the wrong location because of this, and a standalone test segfaulted immediately.
- `Rc` methods read garbage values.

Fixed (`handleRecv` and `emitBorrowPtr` in `compiler/codegen_expr.goc`), with regression test `tests/goc/handle_via_ptr.goc`.

## Prototype Limitations

- kqueue only, IPv4 only.
- P2 and P3 use blocking `connect` for downstream connections (instant on localhost; a real loop should connect non-blockingly).
- Multi-core only measured CPU per request locally, as throughput scaling was capped by localhost loopback; each loop has its own copy of the store rather than sharded state.
- Connection pooling was not tested: Workload B dedicates one KV connection per HTTP connection.
