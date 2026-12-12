# httpserve: `net/http` Server, Async vs. Thread-Based vs. Go

`main.goc` is `net/http` running on `std/exec` (`http.ServePerCore`, one event loop per core);
`main.go` is the same handlers using Go's `net/http`. Two endpoints: `/plaintext` returns 13 bytes, `/json` formats a small JSON object.

```bash
bench/httpserve/run.sh                 # ~3 min: 4 workloads per server, 1s warmup + 10s measure each
OLD=path/to/old-server bench/httpserve/run.sh   # also benchmark an older server (same first arg as main.goc)
```

`LOOPS` (default 2) is the number of event loops for the goc server, and Go's `GOMAXPROCS` defaults to match it. `wrk -t2` runs on the same machine as the server.
"CPU µs/req" is the server process's total CPU time (across all threads) during measurement divided by the request count.

## Results (2026-12-09, Apple M5, macOS, LOOPS=2)

`old` is `net/http` before the change (d5ac6c1ef: one poll thread plus `max(16, 4×cores)` worker threads with blocking handlers), same program as `main.goc` using
`srv.ListenAndServe()`; `goc` is `main.goc`; `go` is `main.go`.

| server | path | conn | req/s | p50 | p99 | CPU µs/req | RSS MB |
|---|---|---|---|---|---|---|---|
| old | /plaintext | 10 | 20584 | 413µs | 1.98ms | 126.9 | 4 |
| old | /plaintext | 100 | 24531 | 3.97ms | 14.76ms | 109.0 | 4 |
| old | /plaintext | 500 | 24024 | 20.00ms | 32.20ms | 108.0 | 5 |
| old | /json | 100 | 24574 | 3.98ms | 6.96ms | 110.5 | 5 |
| goc | /plaintext | 10 | 21878 | 412µs | 1.07ms | 60.6 | 3 |
| goc | /plaintext | 100 | 24418 | 3.98ms | 6.09ms | 58.2 | 5 |
| goc | /plaintext | 500 | 23148 | 20.84ms | 31.84ms | 56.7 | 14 |
| goc | /json | 100 | 24464 | 4.01ms | 5.88ms | 58.6 | 14 |
| go | /plaintext | 10 | 23009 | 417µs | 818µs | 62.2 | 16 |
| go | /plaintext | 100 | 24030 | 4.09ms | 6.16ms | 59.6 | 17 |
| go | /plaintext | 500 | 22534 | 21.46ms | 30.98ms | 61.2 | 28 |
| go | /json | 100 | 22422 | 4.26ms | 6.28ms | 62.5 | 28 |

- Throughput for all three caps around ~24k req/s: localhost loopback plus wrk on the same machine is the bottleneck (multi-core scaling cannot be measured here), so they cannot be separated by throughput.
- **CPU per request: the async version uses half the CPU of the thread version** (57–61 µs vs. 108–127 µs), matching Go. The thread version hands off each request twice between the poll thread and worker threads (queue, wakeup, and re-arming kqueue).
- At c=100, p99 drops from 14.8 ms to 6.1 ms (same as Go); at c=10, p99 drops from 2.0 ms to 1.1 ms, vs. Go's 0.8 ms.
- RSS: 14 MB at c=500 (one 16 KiB read buffer plus frame per connection), vs. 5 MB for the thread version (idle connections only occupy a table entry) and 28 MB for Go.
- Single measurement; differences of a few percent are within noise.
