# shop: End-to-End Validation of a Micro Web Service

Date: 2026-12-08. Question to validate: can goc (`async`/`await`, spec 34) be used to write a "normal" backend service—HTTP API, relational database, cache, transactions, input validation, concurrency—with solid performance and memory behavior?

## What Was Built

Full CRUD for two core e-commerce resources:

| Method | Path | Description |
|---|---|---|
| `GET` | `/products?limit=&offset=` | Paginated listing (MySQL) |
| `POST` | `/products` | Create: `{"name","price_cents","stock"}`, price in integer cents |
| `GET` | `/products/{id}` | Point lookup: Redis first, then MySQL (cache-aside, 60s TTL), response header `X-Cache: HIT/MISS` |
| `PUT` | `/products/{id}` | Full update, invalidates cache |
| `DELETE` | `/products/{id}` | Returns 409 if referenced by an order, invalidates cache |
| `GET` | `/orders?limit=&offset=` | Paginated listing |
| `POST` | `/orders` | Place order: in a single transaction, `SELECT … FOR UPDATE` locks product row, deducts stock, inserts order; 409 if insufficient stock |
| `GET` | `/orders/{id}` | Point lookup, also cached |
| `PUT` | `/orders/{id}` | State machine `pending → paid → shipped`, `pending`/`paid` can be cancelled (restores stock); invalid transitions return 409 |
| `DELETE` | `/orders/{id}` | Only `pending`/`cancelled` orders can be deleted; deleting `pending` restores stock |

Files:

| File | Contents | Lines (excluding blanks & comments) |
|---|---|---|
| `main.goc` | Routing, validation, startup (one event loop per core) | 445 |
| `store.goc` | SQL (`database/sql`), caching, transactions | 330 |
| `std/database/sql` | `sql.DB[C]`: Go's `database/sql` adapted to async, generic over the driver's connection type (connection pool, `Stmt`, `Tx`, `Conn`, `Rows`, `Scan`) | 1606 |
| `std/database/mysql` | MySQL driver (`driver.Conn`): protocol 4.1, `caching_sha2_password` (including full auth via server RSA public key), server-side prepared statements cached by SQL, binary result sets, DSN | 1019 |
| `std/database/redis` | Redis client: `Do` for arbitrary commands (nested array replies), `Get`/`Set`/`Del`/`Incr`/`MGet`, etc., `Client` with per-thread connection pool | 541 |
| `std/exec/web` | HTTP/1.1 server (keep-alive, `Content-Length` request bodies, limits, routing helpers) | 380 |
| `e2e.py` | End-to-end test suite, 57 checks | 116 |
| `run.sh` | Starts private MySQL and Redis instances, builds, runs e2e, and runs load tests if `LOAD=1` | |

Security: all SQL uses prepared statements with parameters sent separately (e2e uses `'; DROP TABLE products; --` as a product name and stores/retrieves it verbatim);
Redis keys and values are sent as bulk strings rather than concatenated into commands; database and Redis passwords come only from environment variables, generated randomly by `run.sh` on each run and never printed; every request field is validated before use (length, range, control characters, ID format, pagination limits),
headers are capped at 16 KiB, request bodies at 1 MiB, unsupported chunked request bodies immediately return 400; 500 error details are logged only.

## Results

`LOAD=1 examples/22-shop/run.sh` (MySQL 9.7.1, Redis 8.10, 2 loops, wrk 2 threads, localhost loopback):

| Workload | Throughput | p99 | v2 (`database/sql`, same day) | v1 (hand-written client) |
|---|---|---|---|---|
| `GET /products/{id}` (Redis hit) | 25 700 req/s | 2.2 ms | 24 900 | 25 800 |
| `GET /products?limit=20` (MySQL, 20 rows) | 17 300 req/s | 3.3 ms | 12 400 | 17 000 |
| `POST /orders` (tx: lock row, deduct stock, insert) | 5 700 req/s | 12.9 ms | 5 100 | 5 500 |

v2 extracted MySQL and Redis into std libraries: database via `database/sql` (`sql.DB[mysql.Conn]`), cache via `redis.Client`.
At that point, listing was about 25% slower: the `sql` layer checked out and returned a connection from the pool on every row read, `Scan` formatted integers as text and parsed them back (same as Go), and parameter conversion allocated three `Vec`s.
In v3 (same day, after adding destructors, spec 22): `Rows` holds the connection while open (its `drop` returns or closes it when dropped or cancelled), `Scan` reads numeric values directly, parameter conversion happens once,
and `string`/`error` refcount increments/decrements inline-skip static values—bringing listing throughput on par with the hand-written client. Error paths in transactions no longer need explicit rollbacks: uncommitted `sql.Tx` values roll back when destroyed.
The server process RSS is ~6.8 MB and does not grow under repeated load testing; `leaks` reports 0 after load testing (except one package-level error value, unrelated to async).
e2e concurrency check: 40 clients simultaneously place orders for a product with stock 25—exactly 25 succeed, 15 get 409, and final stock is 0.

Conclusion: **viable**. Business logic (`main.goc`, `store.goc`) reads almost identically to blocking Go code: top-to-bottom control flow, `await` marks suspension points,
and errors simply `return`; no callbacks, no hand-written state machines. Directly awaited calls do not allocate under `-O2`: each connection has only a single task frame.

## Issues Found During Validation

Fixed (all in the compiler or std; `goc_check` is all green after the fixes):

1. **Borrow checker non-convergence** (pre-existing): `if a && b { s = s[:n] }` followed by a loop with `&&` in its condition triggered "borrow analysis did not settle".
   Cause: the transfer function for view re-slicing was non-monotonic (registering a proxy borrow when the source had no borrows), and iterating in block-number order read uncomputed predecessors, causing the proxy borrow to cycle indefinitely in the loop.
   Changed to reverse postorder iteration.
2. **Value switch leaking strings** (pre-existing): `switch r.Method { … }` (a string read through a pointer) gained a reference on every execution and never released it.
   This service leaked 32 bytes per request, growing RSS to tens of MB within minutes of load testing. Fixed to read the tag by view.
3. **Type switch leaking payloads** (pre-existing): `switch v := args[i].(type)` had the same issue for enums with string payloads. `(move e).(type)` continues to take ownership of the payload as before.
4. **`return await f()` picking the wrong return value** (new async implementation): when a function had multiple return points, the return value came from another branch, failing LLVM verification with "does not dominate". Fixed in MIR.
5. **`async` methods in constraints** (AO12) previously didn't work, which `web.Serve[H Handler]` needed; added support and disallowed interfaces with `async` methods from being used as dynamic interfaces.

v2 (extracting `database/sql`, `database/mysql`, `database/redis`) uncovered and fixed two more issues:

6. **Task taking arguments out of a borrow** (compiler bug): in `future.New(serveConn(h, move c))`, `h` was a borrowed parameter; the borrow checker treated it like a normal call borrow,
   while codegen bitwise-copied it into the task, causing the caller's value to also be destroyed when the task finished. Once `App` held a move-only `sql.DB`, the first connection creation on the second event loop jumped to a null pointer.
   The borrow checker now treats task arguments as assignments (AO8), reporting errors for moving out of a borrow or passing a move-only value without `move`; `web.Serve` was changed to take ownership of the handler and wrap it in `rc.Rc` for sharing across connection tasks.
7. **Parameters of `async` functions are copies**: see the implementation notes in spec 34 (interior-mutable parameters borrow the caller's object across all call forms).

v3 resolved the friction noted in v2:

8. **Destructors (spec 22)**: `sql.Rows`, `Tx`, and `Conn` return the connection to the pool when dropped or when the task is cancelled; uncommitted `Tx` rolls back automatically, eliminating Go's `defer tx.Rollback()`.
   During implementation, the e2e concurrent ordering test caught a bug: rollback was initially queued only before the next command on the connection, so a dropped transaction held the `FOR UPDATE` row lock until other order requests timed out. The driver's `AbortTx` now sends `ROLLBACK` immediately (without waiting for a reply), releasing the lock right away.
9. **Dereferencing `rc.Rc`** (W3b of spec 14): `h := &*hr` borrows `hr` and can cross `await` points, removing `unsafe` from `web.Serve`.
10. **`cell.NewRefCell[T](v)`**: allows constructing a `RefCell` even when `T` has no zero value; **`@noreturn`**: no need to write `return` after `os.Exit`; **`exec.Spawn[R]`** returns `JoinHandle[R]`.

Remaining friction:

- Closures cannot move out of variables captured by reference: returning a connection to the pool (held in `rc.Rc[cell.RefCell[…]]`) requires wrapping it in `?T` first and using `mem.Take` inside the closure (intentional rule).
- `defer` cannot `await` (decision in spec 34), so cleanup that needs to wait for a server reply must be called explicitly (e.g., `await tx.Rollback()` when you want to inspect the rollback error).
- MySQL cannot prepare `START TRANSACTION`: the driver uses the text protocol for these fixed statements (`Begin`, `Commit`, `Rollback`, isolation level) without exposing arbitrary text queries.

## How to Run

```bash
examples/22-shop/run.sh
```

Requires `mysqld`, `mysql`, `redis-server`, and `python3`, plus `wrk` when `LOAD=1`. If local Homebrew `mysqld` fails to start due to upgraded protobuf or abseil dependencies,
use `MYSQLD_DYLD` to point to the older library directories (applies only to `mysqld`), for example:
`MYSQLD_DYLD=/opt/homebrew/Cellar/protobuf/35.1/lib:/opt/homebrew/Cellar/abseil/20260107.1/lib`.
