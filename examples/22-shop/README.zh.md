# shop：一个微型 Web 服务的全流程验证

日期：2026-12-08。验证的问题：用 goc（`async`/`await`，规范 34）能不能写出一个"正常的"后端服务——
HTTP API、关系数据库、缓存、事务、输入校验、并发——而且性能和内存都站得住。

## 做了什么

电商的两个核心资源，各有完整的 CRUD：

| 方法 | 路径 | 说明 |
|---|---|---|
| `GET` | `/products?limit=&offset=` | 分页列出（MySQL） |
| `POST` | `/products` | 新建：`{"name","price_cents","stock"}`，金额用整数分 |
| `GET` | `/products/{id}` | 点查：先 Redis 后 MySQL（cache-aside，60 秒），响应头 `X-Cache: HIT/MISS` |
| `PUT` | `/products/{id}` | 整体更新，删缓存 |
| `DELETE` | `/products/{id}` | 有订单引用时 409，删缓存 |
| `GET` | `/orders?limit=&offset=` | 分页列出 |
| `POST` | `/orders` | 下单：一个事务里 `SELECT … FOR UPDATE` 锁商品行、扣库存、写订单；库存不够 409 |
| `GET` | `/orders/{id}` | 点查，同样走缓存 |
| `PUT` | `/orders/{id}` | 状态机 `pending → paid → shipped`，`pending`/`paid` 可取消（退库存）；不合法的迁移 409 |
| `DELETE` | `/orders/{id}` | 只能删 `pending`/`cancelled` 的，`pending` 的退库存 |

文件：

| 文件 | 内容 | 行数（不含空行、注释） |
|---|---|---|
| `main.goc` | 路由、校验、启动（每核一个事件循环） | 445 |
| `store.goc` | SQL（`database/sql`）、缓存、事务 | 330 |
| `std/database/sql` | `sql.DB[C]`：Go 的 `database/sql` 改成异步、按驱动的连接类型泛型（连接池、`Stmt`、`Tx`、`Conn`、`Rows`、`Scan`） | 1606 |
| `std/database/mysql` | MySQL 驱动（`driver.Conn`）：协议 4.1、`caching_sha2_password`（含经服务器 RSA 公钥的完整认证）、服务端预处理语句按 SQL 缓存、二进制结果、DSN | 1019 |
| `std/database/redis` | Redis 客户端：`Do` 任意命令（嵌套数组的回复）、`Get`/`Set`/`Del`/`Incr`/`MGet` 等，`Client` 是每线程的连接池 | 541 |
| `std/exec/web` | HTTP/1.1 服务端（keep-alive、Content-Length 请求体、限额、路由辅助） | 380 |
| `e2e.py` | 端到端测试，57 项检查 | 116 |
| `run.sh` | 起私有的 MySQL、Redis，构建、跑 e2e，`LOAD=1` 再压测 | |

安全方面：所有 SQL 都是预处理语句，参数单独发送（e2e 里用 `'; DROP TABLE products; --` 当商品名，原样存取）；
Redis 的键和值都作为 bulk string 发送，不拼进命令；数据库和 Redis 的密码只从环境变量来，`run.sh` 每次随机生成、不打印；请求的每个字段在使用前校验（长度、范围、控制字符、id 格式、分页上限），
头部 16 KiB、请求体 1 MiB 的上限，不支持的 chunked 请求体直接 400；500 的细节只进日志。

## 结果

`LOAD=1 examples/22-shop/run.sh`（MySQL 9.7.1、Redis 8.10、2 个循环，wrk 2 线程，本机回环）：

| 负载 | 吞吐 | p99 | 第二版（`database/sql`，同日） | 第一版（手写的客户端） |
|---|---|---|---|---|
| `GET /products/{id}`（命中 Redis） | 25 700 req/s | 2.2 ms | 24 900 | 25 800 |
| `GET /products?limit=20`（MySQL，20 行） | 17 300 req/s | 3.3 ms | 12 400 | 17 000 |
| `POST /orders`（事务：锁行、扣库存、插入） | 5 700 req/s | 12.9 ms | 5 100 | 5 500 |

第二版把 MySQL 和 Redis 沉淀成 std 的库：数据库经 `database/sql`（`sql.DB[mysql.Conn]`），缓存经 `redis.Client`。
当时列表慢了约四分之一：`sql` 层每读一行都把连接从池里取出、放回，`Scan` 把整数格式化成文本再解析（Go 也这样），参数换算建三个 `Vec`。
第三版（同日，有了析构 22 之后）：`Rows` 打开期间拿着连接（被丢下或取消时由它的 `drop` 还回或关掉），`Scan` 直接读数值，参数换算一次，
`string`、`error` 计数加减前内联跳过静态值，列表和手写客户端持平。事务的每条出错路径不再显式回滚：没提交的 `sql.Tx` 被销毁时回滚。
服务进程的 RSS 约 6.8 MB，反复压测不增长；`leaks` 在压测后检查为 0（除了一个包级变量的错误值，和异步无关）。
e2e 的并发检查：40 个客户端同时对库存 25 的商品下单，恰好 25 个成功、15 个 409，库存最后是 0。

结论：**可行**。业务代码（`main.goc`、`store.goc`）的写法和 Go 的阻塞写法几乎一样：从上往下读，`await` 标出会等的地方，
出错就 `return`；没有回调、没有手写状态机。被直接等待的调用在 `-O2` 下不分配：每个连接只有一个任务帧。

## 验证过程中发现的问题

已修（都在编译器或 std 里，修完 `goc_check` 全绿）：

1. **借用检查不收敛**（原有）：`if a && b { s = s[:n] }` 之后跟一个条件里有 `&&` 的循环，报"borrow analysis did not settle"。
   原因：视图再切片的转移函数不单调（来源没有借用时登记一个替身借用），按块编号迭代时用到了还没算过的前驱，替身借用进了循环就转个不停。
   改成按逆后序迭代。
2. **值开关泄漏字符串**（原有）：`switch r.Method { … }`（经指针读的字符串）每执行一次多一个引用，从不释放。
   这个服务每个请求漏 32 字节，压测几分钟 RSS 涨到几十 MB。改成按视图读标签。
3. **类型开关泄漏载荷**（原有）：`switch v := args[i].(type)` 对带字符串载荷的 enum 同上。`(move e).(type)` 照旧拿走载荷。
4. **`return await f()` 取错返回值**（本次 async 的实现）：函数有多个返回点时，返回值来自另一个分支，LLVM 校验报"does not dominate"。MIR 修正。
5. **约束里的 `async` 方法**（AO12）原来不能用，`web.Serve[H Handler]` 需要它；补上了，并禁止有 `async` 方法的接口作动态接口。

第二版（沉淀成 `database/sql`、`database/mysql`、`database/redis`）又发现并修了：

6. **任务从借用里拿走实参**（编译器的漏洞）：`future.New(serveConn(h, move c))`，`h` 是借来的参数，借用检查把它当成普通调用的借用，
   代码生成却按位拷贝进任务，任务结束时把调用者的值也销毁了。`App` 里放进只能移动的 `sql.DB` 之后，第二个事件循环的第一次建连接就跳到空指针。
   现在借用检查按赋值处理任务的实参（AO8），从借用里移出、只能移动的值不写 `move` 都报错；`web.Serve` 改成拿走处理器、放进 `rc.Rc` 给各连接的任务共享。
7. **`async` 函数的参数是拷贝**：见规范 34 的实现记录（内部可变的参数在所有调用方式下都借用调用者的对象）。

第三版解决了第二版记下的摩擦：

8. **析构（规范 22）**：`sql.Rows`、`Tx`、`Conn` 被丢下或任务被取消时把连接还回池；没提交的 `Tx` 回滚，所以 Go 的 `defer tx.Rollback()` 不需要。
   做的时候 e2e 的并发下单测试抓到一个问题：回滚最初只排到连接的下一条命令之前，被丢下的事务一直占着 `FOR UPDATE` 的行锁，
   其他下单请求等到超时。现在驱动的 `AbortTx` 立即发出 ROLLBACK（不等回复），锁马上释放。
9. **`rc.Rc` 的解引用**（规范 14 的 W3b）：`h := &*hr` 借用 `hr`，可以跨 `await`，`web.Serve` 去掉了 `unsafe`。
10. **`cell.NewRefCell[T](v)`**：`T` 没有零值时也能造；**`@noreturn`**：`os.Exit` 之后不用再写 `return`；**`exec.Spawn[R]`** 返回 `JoinHandle[R]`。

还在的摩擦：

- 闭包不能从按引用捕获的变量里移出：把连接还回池子（放进 `rc.Rc[cell.RefCell[…]]`）要先放进 `?T` 再在闭包里 `mem.Take`（有意的规则）。
- `defer` 不能 `await`（规范 34 的裁决），需要等服务器回复的收尾要显式调用（`await tx.Rollback()` 想看回滚的错误时）。
- MySQL 不能预处理 `START TRANSACTION`：驱动对这几条固定语句用文本协议（`Begin`、`Commit`、`Rollback`、隔离级别），不开放任意文本查询。

## 怎么跑

```bash
examples/22-shop/run.sh
```

需要 `mysqld`、`mysql`、`redis-server`、`python3`，`LOAD=1` 时还要 `wrk`。本机 Homebrew 的 `mysqld` 依赖的 protobuf、abseil 被升级过、
启动不了时，用 `MYSQLD_DYLD` 指向旧版本的库目录（只对 `mysqld` 生效），例如
`MYSQLD_DYLD=/opt/homebrew/Cellar/protobuf/35.1/lib:/opt/homebrew/Cellar/abseil/20260107.1/lib`。
