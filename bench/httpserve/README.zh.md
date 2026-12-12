# httpserve：`net/http` 服务端，async 对线程版、对 Go

`main.goc` 是 `net/http` 在 `std/exec` 上的服务端（`http.ServePerCore`，每核一个事件循环）；
`main.go` 是同样的处理器用 Go 的 `net/http`。两个接口：`/plaintext` 回 13 字节，`/json` 拼一小段 JSON。

```bash
bench/httpserve/run.sh                 # 约 3 分钟：每个服务器 4 组负载，各预热 1s、测 10s
OLD=path/to/old-server bench/httpserve/run.sh   # 另测一个旧的服务器（参数同 main.goc 的第一个）
```

`LOOPS`（默认 2）是 goc 服务器的循环数，Go 的 `GOMAXPROCS` 默认同它。`wrk -t2` 和服务器在同一台机器上。
"CPU µs/req" 是服务器进程（所有线程）在测量期间的 CPU 时间除以请求数。

## 结果（2026-12-09，Apple M5，macOS，LOOPS=2）

`old` 是改动之前的 `net/http`（d5ac6c1ef：一个轮询线程加 `max(16, 4×核数)` 个工作线程，处理器阻塞），程序同 `main.goc` 但用
`srv.ListenAndServe()`；`goc` 是 `main.goc`；`go` 是 `main.go`。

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

- 吞吐三者都卡在约 2.4 万 req/s：本机回环加同机的 wrk 是瓶颈（量不出多核扩展），比不出高下。
- **每请求 CPU：async 版是线程版的一半**（57–61 µs 对 108–127 µs），和 Go 持平。线程版每个请求在轮询线程和工作线程之间交接两次（队列、唤醒、再挂回 kqueue）。
- c=100 的 p99 从 14.8 ms 降到 6.1 ms（和 Go 相同）；c=10 的 p99 从 2.0 ms 到 1.1 ms，Go 是 0.8 ms。
- RSS：c=500 时 14 MB（每个连接一个 16 KiB 的读缓冲，加帧），线程版 5 MB（空闲连接只占一个表项），Go 28 MB。
- 一次测量，几个百分点的差别不算数。
