# httpload: Web Server Tail Latency, goc vs. Go

Testing goc's core premise with a realistic program: without a GC, tail latency (P99 and above) should beat Go.

- `main.goc`: HTTP/1.1 keep-alive server. The main thread accepts connections and spawns one thread per connection (`thread.Scope`; the language has no tasks, docs/spec 23).
  During the 2026-12-05 measurement, it still used "tasks distributed round-robin across 3 threads via a cross-thread channel".
- `main.go`: identical protocol handling, endpoints, and cache using raw `net.Conn` (without `net/http`, so both sides do the same work).
- Endpoints: `/plaintext` returns a fixed 13 bytes; `/json` parses request headers into a map, looks up a key in a resident cache of `CACHE_N` entries, and formats JSON.
  The cache gives Go a resident heap that must be repeatedly marked (~300 MB at 2 million entries).

## Running

```bash
scripts/build_goc.sh            # requires the latest bin/goc
bench/httpload/run.sh           # ~4 min: 3 scenarios × goc/Go × 2 rounds, 3s warmup + 15s measure each
bench/httpload/run.sh 3 30      # steadier: 3 rounds, 30s each (~15 min)
```

Requires `wrk` (`brew install wrk`) and Go. Go runs with `GOMAXPROCS=3`; the goc version spawns one thread per connection (the language has no tasks, see docs/spec 23), scheduled by the OS across all cores—macOS does not support core pinning, so in the 2026-12-08 numbers below goc could use more cores than Go; wrk runs with 4 threads on the same machine.
Latency percentiles are printed by `latency.lua` at the end of each wrk run.

## Results (2026-12-08, thread version, same machine)

After removing the task scheduler (`sync.Mutex` is a platform lock, sockets block threads and wait in `poll(2)`), default `run.sh` parameters, median of two rounds, latency in microseconds:

| Scenario | | rps | p50 | p90 | p99 | p99.9 | p99.99 | max | RSS MB | GC count |
|---|---|---|---|---|---|---|---|---|---|---|
| `/json` c=10, 2M cache | Go | 38715 | 206 | 224 | 245 | 414 | 1002 | 1595 | 528 | 14 |
| | goc | 41718 | 191 | 205 | 220 | 317 | 610 | 753 | 586 | 0 |
| `/json` c=100, 2M cache | Go | 39876 | 2482 | 2665 | 2745 | 3989 | 6611 | 7261 | 531 | 14 |
| | goc | 42248 | 2363 | 2541 | 2643 | 4560 | 9061 | 9726 | 586 | 0 |
| `/plaintext` c=100, 200k cache | Go | 41990 | 2396 | 2511 | 2597 | 3785 | 6468 | 6696 | 54 | 13 |
| | goc | 43149 | 2326 | 2450 | 2600 | 4864 | 8322 | 8800 | 69 | 0 |

- Throughput is 3–8% higher on goc, and at c=10 goc is better at P99 and above (39% better at P99.99).
- At c=100, goc is 15–40% worse than Go above P99.9: with one thread per connection, 100 threads time-share across 10 cores (including efficiency cores), so the tail is dominated by thread scheduling;
  Go multiplexes goroutines onto 3 Ps. A fair comparison requires pinning both to the same cores, or changing goc to a fixed pool of worker threads (as the `net/http` server does).
  The recommendation below to "re-test on Linux with core pinning" still applies.
- RPS varies by ~10% between rounds (round 2 is slower overall), so only directional conclusions apply.

## Results (2026-12-05, task scheduler version, Apple M5, 4 P-cores + 6 E-cores, macOS 26)

Median of two rounds, latency in microseconds:

| Scenario | | rps | p50 | p90 | p99 | p99.9 | p99.99 | max | RSS MB | GC count |
|---|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| `/json` c=10, 2M cache | Go | 31212 | 254 | 278 | 322 | 563 | 2501 | 4016 | 528 | 14 |
| | goc | 34239 | 234 | 252 | **278** | **381** | **887** | **2170** | 586 | 0 |
| `/json` c=100, 2M cache | Go | 32401 | 3010 | 3379 | 3706 | 5850 | 9152 | 12647 | 534 | 13 |
| | goc | 35538 | 2829 | 3112 | **3276** | 5267 | 9243 | **9418** | 586 | 0 |
| `/plaintext` c=100, 200k cache | Go | 34727 | 2881 | 3175 | 3708 | 4803 | 9569 | 12457 | 54 | 12 |
| | goc | 36537 | 2807 | 2882 | **3202** | 5779 | 9613 | 10642 | 69 | 0 |

Conclusions:

- **P99 improves, though modestly**: at low concurrency (c=10), P99 is 14% better, P99.9 is 32% better, and P99.99 is 65% better; at c=100, P99 is 12–14% better.
  Throughput is 5–10% higher on goc.
- **Improvements are concentrated in the far tail and most visible at low load**. At c=10 requests barely queue, so runtime pauses show up directly in latency:
  Go's GC STW pauses are only ~0.02 ms, but concurrent marking of a 300 MB heap takes 45–56 ms, stealing CPU and adding mark-assist to allocating goroutines,
  which explains Go's 2–3 ms P99.99; goc has no such pauses.
- **At c=100, P99.9 and above are similar on both, around 5–10 ms** (with goc slightly worse at P99.9 on `/plaintext`). This region is dominated by the macOS kernel: ~90% of CPU time for both servers is in kernel space
  (loopback TCP, kqueue wakeups) and only ~10% in user space, leaving little room for GC to matter; furthermore, without core pinning, threads scheduled onto efficiency cores run noticeably slower,
  causing p50 to vary by up to 20% between rounds.
- **goc has no memory advantage**: with 2M cache entries, goc uses 586 MB vs. Go's 528 MB. Each string is separately `malloc`ed with a refcount header, and maps are not optimized for small values.

To make these conclusions rigorous, the next step is to re-run on Linux with `taskset` core pinning and a constant-rate load generator (such as wrk2, to avoid coordinated omission in closed-loop benchmarks).

## Bugs Uncovered by This Demo

On the first run, the goc server leaked ~370 bytes per request (~740 bytes for `/json`); after fixing, RSS stayed flat across 1.4 million requests.
Fixed, with regression tests in `tests/goc/refcounts.goc` (using the newly added `goc_alloc_stats_live` to count live allocations):

- Moving a move-only value out of a narrowed `?T` (`var conn net.Conn = got`) did not clear the `?T`, causing it to be destructed a second time at scope exit:
  the connection handed to a task was closed prematurely, and for `Vec` this was a double free.
- Read-only uses took an extra reference and never returned it: `len(s)`, operands of `a + b` and `a == b`, `s += x`, `s[i]`, `s[lo:hi]`,
  `[]const byte(s)`, map keys (reads, writes, `delete`, comma-ok, map literals), and temporaries passed to non-`var` by-value parameters.
  Every string used in these ways was never freed, and `s[i]` incurred an extra atomic operation per byte in hot loops.
- Borrow checker hole: tasks inside `task.Scope` could borrow local variables of the Scope body itself (such as loop-body variables);
  after the body returned, the task kept running and read dangling stack slots. An earlier version of `main.goc` did this, causing one of the three threads to never receive connections.
  Borrowing local variables of the spawning function in `sc.Go`/`sc.GoOn` is now a compile error (`tests/goc/fail_scope_borrow.goc`);
  pointers and numeric parameters never modified by the outer function (typically `sc` itself) are copied by value when captured read-only by closures, so patterns like `<-sc.Done()` continue to work.

Unfixed, left for later:

- **Closure environments are not freed**: function values are `{env, fn}` without destructor metadata, so captured closure environments are never freed; `sc.Go`, `GoOn`, and `SpawnOn`
  all pass `null` as `drop_env` to the runtime. Every task leaks a few dozen bytes of environment, causing short-lived-connection servers to grow steadily.
- Stage-0 compiler crashes when parsing `} else if x, ok := m[k]; ok {` (`GoScope node left unconsumed`).
- The runtime's `io_waits` is a linearly scanned array that scans every waiter on each kqueue event, which will bottleneck at high connection counts (not reached at c≤100 here).
