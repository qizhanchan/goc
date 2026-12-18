# Spec34. 诊断：panic 报告、致命信号与性能剖析

程序出错时，报告要直接指到出事的那一行、那个表达式；程序变慢时，要能用标准工具找到热点。本篇规定运行时给出的诊断信息：

- 位置表 `goc.pcln`：编译期生成、嵌在可执行文件里，panic 报告和 profile 共用（2）；
- 函数名、路径、位置的写法（3）；
- panic 报告的内容（4），是 `Spec22.1.2` 第 2 步"写报告"的展开；
- 致命信号的报告（5）和报告的详细程度（6）；
- 把位置报在调用者一侧的 `@track_caller`（7）；
- 线程、任务和锁的诊断（8）；
- 性能剖析（9）。

报告除第一行以外的版式属于实现约定，不发布即固定（`Spec22.1.2`）；本篇固定的内容列在 12。

## 1. 原则

### 1.1 准确优先

诊断信息准确、尽量送达。与本篇其他规则冲突时以这一条为准。

- 不确定就说不确定，不猜：符号找不到就给镜像和偏移，不拿最近的符号顶替；调用栈走不下去就写明停在哪里；省略了帧就写明省略了多少。
- 丢了就说丢了，以及为什么：标准输出、报告本身、样本。
- 能送达就送达：程序已经写出的输出不因为崩溃而丢（`Spec22.1.2`）；任何一次写都有期限，进程不因为没人读而挂住。
- 观测不改变被观测的东西：采样的开销有预算（9.10），剖析不改变程序的语义。

### 1.2 默认开启

报告的位置信息在发布构建里也有：不要求 `-debug`、不要求 dSYM，`strip` 之后仍然有。

### 1.3 报告时不分配、不取锁

`Spec22.1.2` 的约束不变：生成报告只读只读数据、按帧指针走栈、用直接的系统调用写出。所以位置信息是编译期生成的只读表（2），不在运行时解析 DWARF。

### 1.4 一张表，两处用

panic 报告的调用栈和 profile 的符号化用同一张位置表，不维护两套。

### 1.5 兼容 pprof

profile 一律输出标准 pprof protobuf，`go tool pprof` 及读这个格式的工具都能直接读。

## 2. 位置表 `goc.pcln`

### 2.1 内容

- 每个函数一条：函数名（3.1）、入口地址、长度。
- 每个源文件一条：显示路径（3.2）。
- 每个代码地址：所在的函数、文件、行、列，以及内联链（这个地址处于哪些被内联的调用之中，每层的函数名和调用位置）。

### 2.2 独立于调试信息

位置表是可执行文件里的只读数据，不是符号表，也不是 DWARF：

- 不依赖 DWARF、dSYM、调试符号，`strip` 不删除它；
- 有位置表的构建，可执行文件里不留 DWARF（`-debug` 构建除外）。

### 2.3 编码

- 函数按地址排序。
- 每个函数一棵内联树：只有被内联的调用才有节点，节点记函数名、调用点的文件、行、列和父节点。
- 每个函数一串按地址排序的行记录，都是变长整数：地址增量（除以指令的固定长度，arm64 是 4，其余是 1）；行号增量和"内联节点变了"的标记；变了时的内联节点；列。
- 只有调用指令所在的行记录列：调用帧的返回地址、检查失败的调用都落在调用上（3.3）。不含调用的行记录列为 0，表示不知道，内容相同的相邻行合并。

### 2.4 查找

按地址对函数二分查找，在函数内顺序解码行记录。查找不分配、不取锁，可以在信号处理函数里使用。

### 2.5 生成

- 位置表由编译器从优化之后的代码生成，与最终的机器码一一对应。
- 函数内的偏移不因链接改变，函数地址由链接器重定位给出，不需要第二次链接。
- 宿主目标默认生成；`goc build -pcln=false` 不生成。

### 2.6 没有位置表时

没有位置表的构建，报告和 profile 退回到符号表：函数名按 3.1 从链接名还原，位置写成 `函数 +偏移`。仍然遵守 1.1：还原不出的写镜像和偏移。

### 2.7 WebAssembly

WebAssembly 的调用栈不在线性内存里，程序自己走不了栈，所以 WebAssembly 目标不生成位置表：panic 报告只有消息（`Spec33.2.2`、`Spec33.2.3`），完整调用栈交给引擎（按模块的 name 段）。

## 3. 名字与位置的写法

### 3.1 函数名

| 种类 | 写法 |
|---|---|
| 函数 | `strings.Fields`、`example.com/app/geom.Area` |
| 方法 | `main.(*const Point).at`、`main.(*Point).Move`、`main.Point.String`（值接收者） |
| 泛型实例 | `slices.Sort[int]`、`main.Cache[string, *User].Get` |
| 闭包 | `main.main.func1`：所在函数的名字加 `.funcN`，N 从 1 起按源码顺序 |
| `async` 函数 | `shop.loadOrder [async]` |
| `drop` | `main.(*Conn).drop` |
| C/C++ 帧 | `[C] sqlite3_step  libsqlite3.dylib+0x1f2c4`：名字取自系统符号表，C++ 名字还原（demangle） |
| 调用桩 | `<stub>`（Mach-O 的 `__stubs`、ELF 的 PLT） |

- 名字存在位置表里，不要求链接名可逆：链接名的修饰规则可以自由改。
- 不在位置表里的地址按符号表命名时，只在这个地址所在的镜像、所在的节里找，符号必须覆盖这个地址（ELF 上要有大小，大小为 0 的符号不覆盖任何地址）；找不到就写 `镜像+偏移`（1.1）。

### 3.2 路径

源文件写成显示路径：

- 标准库：`std/<导入路径>/<文件>`，如 `std/strings/strings.goc`；
- 模块里的包：`<导入路径>/<文件>`，如 `example.com/app/geom/geom.goc`；
- 其余：相对于构建时工作目录的路径。

不出现构建机的绝对路径，构建可复现。

### 3.3 列

- 出错的那一帧，位置是出错的子表达式（4.5）。
- 其余各帧，位置是这一帧里的调用：被调函数的名字（方法调用是方法名），不是语句的开头。
- 列从 1 起，按字节计。不在调用上的地址（比如致命信号出在一条普通指令上）只有行，不写列（2.3）。

## 4. panic 报告

### 4.1 结构

```
panic: runtime error: index out of range [2] with length 2
  item = 2, wh = 2

thread 1 "main" panicked:
  main.(*Inventory).stockAt     main.goc:16:31   [inlined]
  main.(*Inventory).total       main.goc:22:3    [inlined]
  main.main                     main.goc:55:2
```

- 第一行是 `panic: ` 加消息（`Spec22.1.2`），格式固定。
- 之后是相关的值（4.5），然后是发生 panic 的线程或任务的调用栈。
- 按 `Spec22.1.2`，报告写在程序已经写出的标准输出之后；标准输出的缓冲被丢弃时，报告里写明原因。

### 4.2 调用栈的帧

- 每帧是函数名和 `文件:行:列`（3），名字和位置之间至少两个空格；被内联的帧照样逐层列出，标 `[inlined]`。
- 运行时自己的帧（检查失败的函数、`main` 之前的启动帧、线程入口）和编译器生成、位置表不覆盖的包装函数（`@runtime` 函数的包装、把具名函数变成函数值的转接）不列出；`GOCTRACEBACK=system` 时列出，并给出每帧的地址（6.1）。
- 不丢帧：编译器不做尾调用（尾调用会让调用者的帧消失，被调函数看起来是从上一层调用的）；具名函数不内联进它的函数值转接（转接没有位置，内联进去的帧会丢）；同一函数的两处调用不合并（合并后的调用点只能写"行未知"）。
- 栈底是 `main.main` 或运行时启动的线程的入口函数。
- 不列出参数的值（见 11）。

### 4.3 线程

- 标题是 `thread N "名字"`。`main` 线程是 1；运行时启动的线程按启动顺序从 2 起编号；名字是线程名，与进程名相同时省略。
- 不是运行时启动的线程（C 库启动的）写操作系统的线程号：`thread (os 12345)`。
- 由 `thread.Spawn`、`thread.SpawnStack` 启动的线程，以及正在执行 `thread.Go` 函数的保留线程，调用栈之后加一行创建点：`created by main.main at main.goc:45:5`（它们是 `@track_caller`，7.1）。

### 4.4 折叠与省略

- 同一函数连续出现的帧折叠成一行，在这一段的最后一帧上标出现的次数：`main.rec  main.goc:11:12   [x 130912]`。
- 周期为 k（2 ≤ k ≤ 8）的环同样折叠：一行写出环的长度和重复的次数，下面缩进列出一个周期内的帧：

  ```
    main.(*const Plan).cost       main.goc:25:29   [x 2]
    [cycle of 2 frames, 47 504 times]
    | main.(*const Plan).depsCost   main.goc:19:10
    | main.(*const Plan).cost       main.goc:25:29
    main.(*const Plan).report     main.goc:30:34
  ```
- 折叠之后超过 48 行时，只列头 48 行和尾 16 行，中间写明省略了多少帧。
- 栈溢出时出错的地址在函数序言里，函数还没存下自己的帧记录：帧指针仍是调用者的，记录里是调用者的调用者。调用者从链接寄存器（arm64）或栈顶（x86-64，在第一条指令或 `push rbp` 之后时）补上，不丢这一层。出错的这一帧写成函数的声明行；直接递归时它与下一行同属一个函数，合并成递归的那次调用的位置。

### 4.5 运行时检查

| 检查 | 消息 | 位置 | 值 |
|---|---|---|---|
| 下标 | `runtime error: index out of range [i] with length n` | 下标表达式 | 这个表达式里各层下标的值（`inv.items[item].Stock[wh]`：`item = 1, wh = 2`） |
| 切片 | `runtime error: slice bounds out of range [a:b]`，同 Go | 切片表达式 | 各个界的值（`from = 3, from+n = 7`） |
| 除零 | `runtime error: integer divide by zero` | 除数表达式 | 被除数和除数（`total = 6, count = 0`）：除数说明是哪个为零 |
| 移位 | `runtime error: negative shift amount` | 移位量表达式 | 移位量（`by = -2`） |

值写在消息下面一行，每个值写成它的源码文本（连续的空白算一个空格，括号写全，长于 40 字节的不写）和值，按源码中的顺序，最多 8 个：

- 只写整数值，字面量和常量不写。
- 写的是这一次计算实际用到的值，不重新求值。只在某些路径上才计算的值（`&&`、`||` 的右边，`??` 的右边）只对同一路径上的检查可见。

- 位置由检查失败调用的返回地址在位置表里查到；检查的调用约定不因位置改变，没有失败时没有额外开销。
- 值作为检查失败调用的参数传给运行时，只在失败的路径上；不依赖 DWARF 的变量位置。
- 每一处检查的失败调用是独立的：编译器不把几处检查的失败调用合并成一处（合并后的位置会退化成它们的公共作用域）。
- 在 `@track_caller` 函数里，位置报在调用点（7.1）。

### 4.6 `RefCell` 冲突

借用冲突的报告给出这个 cell，以及冲突的两次调用：

```
panic: RefCell: already mutably borrowed: Cache.keys
  this:  With       main.goc:20:9   in main.(*Cache).has
  held:  With       main.goc:32:9   in main.(*Cache).put
```

- 第一行是 `RefCell: already mutably borrowed`（cell 被独占借出）或 `RefCell: already borrowed`（cell 被借出，这一次要独占），后面是 cell 的名字：
  从持有它的结构体起的字段路径（`Cache.keys`、`Cache.inner.keys`）；不是字段时是变量名；都不是时省略。
- `this` 行是这一次调用：方法（`Get`、`Set`、`With`、`Borrow`、`BorrowMut`）、位置（方法名所在的位置）和所在的函数。
- `held` 行是仍持有这个 cell 的那次借用，写法同 `this` 行。
- cell 记录持有它的借用：`With`、`BorrowMut` 记下自己；`Borrow` 在 cell 没有被借出时记下自己。cell 已有共享借用时再 `Borrow`，记录改为"不止一个"，
  这时 `held` 行只写共享借用的个数，并写明位置没有记录（1.1：记录不能指向一个已经结束的借用）。
- 记录是指向静态只读数据的指针：每个 `RefCell` 多一个指针的大小，每次 `With`、`Borrow`、`BorrowMut` 多一次存储。`Get`、`Set` 不持有 cell，不记录。

### 4.7 几个线程同时 panic

只输出最先进入的那一个的报告，其余停在原处，报告不交错（`Spec22.1.3`）。

### 4.8 `goc test` 里的 panic

- 测试二进制作为子进程运行。测试里的 panic 照样结束这个进程（`Spec22`），报告照常写出。
- 测试或示例运行中 panic 时，报告在消息（和 4.5、7.1 的行）之后多一行 `  in test 名字`。
- `goc test` 认出是哪个测试 panic，写出：

  ```
  --- FAIL: TestParse (panicked)
  not run (2): TestLoad ExampleSum
  run each test in a process of its own with goc test -isolate
  FAIL	./pkg
  ```

  `not run` 列出匹配 `-run`、因为这次 panic 没有运行的测试和示例，没有就不写这两行。
- `goc test` 和测试二进制之间：环境变量 `GOC_TEST_STATE` 指向一个文件，测试二进制在每个测试和示例开始、结束时各追加一行 `start 名字`、`end 名字`；`-test.list=模式` 列出匹配的名字，一行一个，不运行。二者是 `goc test` 的内部约定，不是给用户的接口。
- WebAssembly（WASI）上测试二进制在 `wasmtime` 里运行，它只把命令行写明的环境变量交给程序：`goc test` 把 `GOC_TEST_STATE`（写成程序看到的路径：包目录是它的 `.`）、`GOC_TEST_PKG`、`GOC_TEST_QUIET` 写成 `--env 名字=值` 放在二进制前面。WASI 上的 panic 报告同样有 `  in test 名字`（没有调用栈）。用 `//goc:runner` 指定的其他运行器不在此列。
- `goc test -isolate` 每个测试和示例一个子进程，一个 panic 只让它自己失败，最后一行是 `ok` 或 `FAIL`，带失败和 panic 的个数。

## 5. 致命信号

### 5.1 接管的信号

- 运行时为 `SIGSEGV`、`SIGBUS`、`SIGFPE`、`SIGILL` 安装处理函数，为每个运行时启动的线程设备用信号栈（栈溢出时也能运行处理函数）。
- 进程启动时已经有处理函数的信号（C 库装的），运行时不接管。

### 5.2 报告

```
fatal: stack overflow (stack size 8192 KiB)

thread 1 "main" overflowed its stack:
  main.depth                    main.goc:26:13   [x 130912]
  main.main                     main.goc:48:3

fatal: SIGSEGV (invalid memory access at 0x0) in C code (libsqlite3.dylib)

thread 1 "main" crashed:
  [C] sqlite3_step  libsqlite3.dylib+0x1f2c4
  db/sqlite.(*Stmt).Step        std/database/sqlite/stmt.goc:120:9
  main.main                     main.goc:30:5
```

- 第一行以 `fatal: ` 开头，后面是信号的说明，出错的帧是 C 代码时加上 `in C code (<镜像>)`。
- 出错地址落在当前线程栈的保护页里时报为栈溢出，给出栈的大小。
- 不写 `unsafe` 的代码不产生这些信号（`Spec0.2.1`）。出错的帧是 goc 代码时，第一行之后注明这是 `unsafe` 代码、它调用的 C 代码或编译器的 bug。

### 5.3 结束

- 按 `Spec22.1.2` 的序列结束，退出码 2。例外：出错的帧是 C 代码时，先写报告，再刷新标准输出（出错的可能就是 C 的 `stdio` 本身）。
- `GOCTRACEBACK=crash` 时，写完报告后恢复默认的处理并重新发出信号，由系统产生 core dump。

## 6. 报告的详细程度

### 6.1 `GOCTRACEBACK`

| 值 | 内容 |
|---|---|
| `none` | 只有第一行 |
| `single`（默认） | 4、5 的报告 |
| `all` | 加上其余线程和挂起中的任务（8.2 的格式），在 `the other threads:` 一行之后 |
| `system` | 加上运行时的帧和每帧的地址 |
| `crash` | 同 `all`，然后产生 core dump（5.3） |

不认识的值按默认处理。

### 6.2 结构化的崩溃报告：`GOCCRASH`

- `GOCCRASH=<目录>` 时，除标准错误外再写一份 JSON 报告到 `<目录>/goccrash-<进程号>-<Unix 秒>.json`，标准错误的报告末尾写一行 `(crash report written to <路径>)`。
- 写文件同样只用直接的系统调用、不分配；写不了时跳过，标准错误的报告里写一行 `(GOCCRASH: cannot write <路径>: <原因>)`。
- 顶层字段：`goccrash`（格式版本，现为 1）、`build_id`（macOS 的 `LC_UUID`、Linux 的 GNU build-id，十六进制）、`compiler`、`os`、`arch`、`pid`、`kind`（`panic` 或 `signal`）；panic 有 `message`，信号有 `signal`、`addr`、`stack_overflow`；有 7.1 的调用点时有 `at`，在测试里时有 `test`（4.8）。
- `threads` 是线程的数组，每个有 `thread`（编号）、`state`、`created_by`（4.3）和 `frames`。`frames` 不折叠、最多 4096 个返回地址；每帧有 `pc`，在主程序里的帧有 `text_offset`（相对代码段开头），在共享库里的有 `image`；有位置时有 `func`、`file`、`line`、`col`，内联帧（最内层在前）带 `inlined: true`。在任务里出错时有 `task`（8.1）。
- `GOCTRACEBACK=all`、`crash` 时，`threads` 在出错的线程之后是文本报告的那次快照（8.2）里的其余线程：`state`（`running` 或 `blocked`，等锁时加 `held_by`）、正在轮询的 `task`、`created_by`、`frames`；顶层另有 `tasks`：挂起的任务，每个有 `task`、`loop`、`thread`、`state`（`waiting`、`not yet polled`）、`spawned_at` 和 `awaits`（逻辑栈，最内层在前，每层是 `file`、`line`、`col`、`func`）。
- `goc symbolize <报告> <可执行文件>` 用报告的 `text_offset` 和这个可执行文件自己的位置表重写每一帧，格式同 4.2。可执行文件的构建 ID 和报告不同时拒绝。其余线程各自写成一段 `thread N:`。它通过以 `GOC_SYMBOLIZE=<报告>` 启动这个可执行文件完成（程序本身不运行），所以要在能运行它的机器上做。
- 链接时在 Linux 上加 `--build-id`；macOS 的链接器总是写 `LC_UUID`。

## 7. 调用点位置：`@track_caller`

### 7.1 语义

```go
@track_caller
func Must[T any](v T, err error) T {
	if err != nil {
		panic(err)          // 报告里的调用点是调用 Must 的那一处
	}
	return v
}
```

- `@track_caller` 修饰有函数体的函数和方法，包括泛型的；标准库里也可以修饰 `@runtime` 函数（7.4）。不带 `unsafe`（`Spec3.1.2`）。
- 不能带它的：`async` 函数；编译器或 C++ 直接调用、没有调用点的方法：`drop`、`Error`、`Poll`，以及 `@implements` 类型的方法。
- 直接调用（`f(x)`、`pkg.F(x)`、`x.M(y)`、`defer f(x)`）带 `@track_caller` 的函数时，传给它这次调用的调用点：被调函数名所在的位置（3.3）和调用者的函数名（3.1）。
- 带 `@track_caller` 的函数里直接调用另一个带它的函数，传下去的是自己收到的调用点：调用点一直指到第一个不带 `@track_caller` 的调用者。
- 带 `@track_caller` 的函数自己的函数体里发生的 panic 和运行时检查失败（不包括它调用的、不带 `@track_caller` 的函数里的），报告在消息（和 4.5 的值）下面加一行调用点：

```
panic: parse "x": invalid syntax
  at main.goc:12:14 in main.load
```

- 调用栈不变，仍列出这个函数的帧。
- 编译器给这类函数多传一个隐藏参数：指向调用点记录（静态只读数据）的指针，没有别的运行时开销。

### 7.2 不能作为值使用

带 `@track_caller` 的函数不能作为值使用：取它的函数值（`h := Must[int]`）、方法值（`x.M`）、把它当作参数传出去，带 `@track_caller` 的方法用来满足接口，都是编译错误。经函数值和接口的调用不知道被调函数要调用点；要让它知道，每一次间接调用都得多付一次开销（见 12）。

### 7.3 `debug.Caller`

```go
package debug

type Location struct {
	File string // 显示路径（3.2）
	Line int
	Col  int
	Func string // 调用者的函数名（3.1）
}

func Caller() Location
```

`debug.Caller` 本身是 `@track_caller`，按 7.1 的规则取得调用点：直接写在带 `@track_caller` 的函数里，返回这个函数收到的调用点；写在别处（包括带 `@track_caller` 的函数里的函数字面量），返回这次 `debug.Caller()` 调用自己的位置。它读的是编译期生成的记录，没有运行时查找。

### 7.4 `error` 的位置

- `errors.New`、`fmt.Errorf` 是 `@track_caller`。它们构造的错误记录调用点：运行时错误对象里多一个指针，错误值本身的大小不变。`new(E{…})` 构造的错误记录这个表达式的位置。
- `%v` 的输出不变。`%+v` 在消息下面逐层写出错误链上每一层的位置，从最里面的一层（产生）到最外面的一层（最后一次包装）：

```
load config: open config.json: no such file or directory
  created at  std/os/file.goc:88:10  in os.Open
  wrapped at  app/config.goc:42:14   in app.loadConfig
  wrapped at  main.goc:10:9          in main.main
```

- `panic(err)` 的报告在第一行下面写出同样的链。
- 没有位置的一层（运行时、C 互操作构造的错误）写 `(location unknown)`。
- 位置不参与错误的比较：`errors.Is`、`==` 只看值和链。
- 标准库里 `@track_caller` 的 `@runtime` 函数，调用点记录的指针跟在声明的参数之后传给运行时的入口（结果经指针返回的，结果的指针在它之后）。

### 7.5 标准库

- 下列函数是 `@track_caller`：`errors.New`、`fmt.Errorf`、`thread.Spawn`、`thread.SpawnStack`、`thread.Go`。
- 编译器内建的方法（`Vec.Remove`、`Vec.Insert`、`Vec.Truncate`、`cell.RefCell` 的方法等）失败时，调用栈最上面的帧就是调用它的那一处，不需要这个属性。

## 8. 线程、任务与锁

### 8.1 `async` 的逻辑调用栈

- 任务记录创建它的位置：`future.New(f(…))` 调用处被调用名的位置（3.3），在 `@track_caller` 函数里时是这个函数收到的调用点（7.1）。
- 执行器在轮询任务前后告诉运行时（`(*future.Frame).Enter(编号, 执行器编号)`、`future.Leave()`）；`std/exec` 的任务编号从 1 起，执行器按创建顺序从 1 起编号。
- 任务正在运行时被 `await` 的异步函数都在调用栈上（`Spec27.3.5`），所以 panic 时走栈就得到任务的逻辑调用栈；`await` 那一帧的位置是被等待的调用（3.3）。
- 在任务里发生 panic 或致命信号时，标题行换成 `task 编号 on loop 执行器编号 panicked (spawned at 位置):`；从任务帧的轮询（`future.(*Frame[…]).Poll`）起是执行器的帧，前面加一行 `  -- executor --`。`GOCCRASH` 的报告多一个 `task` 字段（6.2）。
- 挂起中、不在栈上的任务从协程帧里逐层还原：
  - 每个 `async` 函数的协程帧有一个两字的 promise（LLVM 的 switch 降级里紧跟恢复和销毁两个函数指针，在帧首地址 +16 处）：挂起在哪个 `await`（一条静态的位置记录，同 7.1 的调用点记录，函数名是 `await` 所在的函数）和正在等的协程（等的是叶子 future 时为空）。
  - 每次挂起之前写这两个字；协程开始时清零，所以还没轮询过的任务读出来是空的。没有挂起时不做任何事。
  - 从任务的协程起顺着"正在等的协程"读到叶子，反过来就是最内层在前的逻辑栈，最多 16 层（更深时保留最内层的 16 层）。经函数值 `await` 的异步函数（`prof.DoAsync` 的 `f`）同样在链上。`future.Join`、`Race` 的子任务不在链上：组合器自己轮询它们，链停在组合器等待的地方（`future.Join`）。
- 执行器启动的任务（`(move future.Task).Start()`）登记在启动它的线程的任务表里，结束或取消时去掉；表只由这个线程修改。快照（8.2）由每个线程在自己的 `SIGURG` 处理函数里读自己的表，所以读到的协程帧不会同时被释放；正在被轮询的任务不读协程帧（它在线程的栈上）。表正在修改时这个线程的任务写成 `(the tasks of thread N were changing: not listed)`。

```
panic: order 42 not found

task 1093 on loop 2 panicked (spawned at shop/server.goc:33:5):
  shop.loadOrder                  shop/orders.goc:88:3
  shop.handleOrders               shop/orders.goc:40:21
  web.(*Router).serve             std/exec/web/router.goc:120:9
  -- executor --
  future.(*Frame[struct{}]).Poll  std/future/future.goc:162:2   [inlined]
  exec.(*const Rt).run            std/exec/exec.goc:380:20
```

### 8.2 快照

- 收到 `SIGQUIT` 时在标准错误上打印所有线程和任务的快照，进程**继续运行**。`GOCQUIT=exit` 时打印后以退出码 2 结束。程序或它用的 C 库自己处理 `SIGQUIT` 时，运行时不接管。
- 同样的快照由 `debug.WriteThreads(w)` 和 HTTP 端点（9.7）给出；`GOCTRACEBACK=all` 时 panic 和致命信号的报告在出错线程之后加上其余线程的快照（6.1）。
- 线程：运行时启动的线程和主线程登记在一张预先分配的表里。快照向每个登记的线程发 `SIGURG`，它在处理函数里按帧指针走栈，写进自己的表项。整个过程不分配，同一时间只有一个快照。500 ms 内没有应答的线程写成 `thread N did not answer: its stack is unknown`。
- 任务：每个线程在同一个处理函数里按 8.1 读出自己的任务，写进自己表项的任务缓冲区（线程启动第一个任务时分配，最多 512 个，多出的写成 `(N more tasks of thread T not listed)`），不停下任务。
- 正在轮询任务的线程在状态后写 `(polling task 4 on loop 1)`。
- WebAssembly 上只有一个线程、没有信号，也不走栈：`debug.WriteThreads` 写 `1 thread; N tasks`，然后逐个列出任务（按启动顺序，不合并），挂起的任务带 8.1 的逻辑栈，正在轮询的写 `(its stack is not shown on WebAssembly)`。
- 线程之后是挂起的任务。逻辑栈相同、状态相同的任务合并成一组，不论创建位置；创建位置最多列 3 个：

```
task 3 on loop 1 waiting for 51ms (spawned at main.goc:77:18):
  exec.(*const Rt).Sleep        std/exec/exec.goc:802:7
  main.idle                     main.goc:33:11

[2 tasks: 1, 2] on loop 1 waiting for up to 51ms (spawned at main.goc:75:18, main.goc:76:18):
  exec.(*const Rt).Sleep        std/exec/exec.goc:802:7
  main.fetch                    main.goc:20:11
  main.worker                   main.goc:25:13
```

  等待时长是距上一次轮询结束的时间，一组里取最长的；不到 1 秒时写毫秒。还没轮询过的任务写成 `a task not yet polled (spawned at …)`。
- 每个线程的状态：等锁时是 `blocked in sync.Mutex.Lock for 3.2s (the Mutex made at db/pool.goc:21:9, held by thread 12)`（锁以 `sync.NewMutex` 的调用点称呼）；停在 C 代码里时是 `in C (函数 in 库)`，栈顶的 C 帧不再逐个列出（`GOCTRACEBACK=system` 时列出）；否则是 `running`。
- 栈和状态都相同的线程合并成一组，标出数量和前几个线程号：

```
48 threads, 3 distinct stacks; 1217 tasks, 5 distinct await points

[45 threads] blocked in sync.(*Mutex).Lock for 3.2s (held by thread 12)
  db.(*Pool).Get          db/pool.goc:77:9
[1180 tasks: 3, 4, 7, ...] on loop 1 waiting for up to 41.0s (spawned at web.goc:401:14):
  exec.(*const Conn).Read        std/exec/exec.goc:960:7
  web.serveConn                  std/exec/web/web.goc:395:17

possible deadlock: thread 12 waits for Mutex at cache.goc:40 held by thread 7;
                   thread 7 waits for Mutex at db/pool.goc:77 held by thread 12
```

### 8.3 锁的持有者

- `sync.Mutex` 加锁时把当前线程的编号写进锁里，解锁时清掉。加锁先试一次，拿不到才进慢路径：等待的线程在自己的表项（8.2）里记下等的是哪把锁和开始等待的时间，拿到后清掉。快路径不多做任何事。
- 快照（8.2）据此给出持有者、等待时长，并从每个等待的线程沿"等的锁 → 持有者 → 它等的锁"找环。找到环时写：

```
possible deadlock: thread 12 waits at cache.goc:40 for the Mutex made at db/pool.goc:21:9, held by thread 7;
                   thread 7 waits at db/pool.goc:77 for the Mutex made at cache.goc:12:8, held by thread 12
```

  等待的位置是等待者栈上第一个有位置的帧。线程按编号排列，主线程写作 `1 "main"`。

## 9. 性能剖析

### 9.1 输出与符号化

- profile 是 pprof protobuf。
- 每个 `Location` 带它的内联帧（最内层在前）和行号；`Function` 带名字（3.1）和文件（3.2）。
- 写出 `Mapping`：主程序在前，带路径、地址范围和构建 ID。

### 9.2 准确性

按 1.1，profile 宁可少给，也不给错的归属：

- arm64 上叶函数不保存自己的帧：采样时同时记下链接寄存器，它落在与采到的地址不同的函数里、又不是下一帧时，补成一帧。
- 有位置表时，C 的 `main` 只是运行时的入口，写作 `main`；没有位置表时它内联了 `main.main`，写作 `main.main`。
- 系统库去掉了私有符号时，最近的导出符号可能是错的：拿不准时只写库名和偏移。
- 主程序里调用共享库的跳板（Linux 的 `.plt`、macOS 的 `__stubs`）没有自己的符号，前一个符号是不相干的函数：写作 `(stub into a shared library)`。
- 地址按"减 1 再查"符号化（返回地址指向调用之后）；被打断的那个地址是精确的，所以写进 profile 时加 1。否则落在函数第一条指令上的样本会被算到它前面的函数或空隙里。

### 9.3 种类

| 种类 | 内容 |
|---|---|
| `cpu` | CPU 时间采样，默认 100 Hz，可调 |
| `heap` | 在用的内存，按分配点；没有 GC，是写出时的当前值 |
| `allocs` | 累计的分配 |
| `threads` | 线程栈的快照（8.2），相同的栈计数 |
| `tasks` | 任务逻辑栈的快照（8.1），相同的逻辑栈计数，带任务的标签；正在轮询的任务记在 `(task being polled)` 下，还没轮询过的在 `(task not yet polled)` 下 |
| `mutex` | `sync.Mutex` 的等待时间和次数（`contentions`、`delay`），算在释放锁的调用栈上 |
| `block` | 在等待字（`sync.Cond`、队列、`WaitGroup`、`RWMutex`）和 `thread.Join` 上阻塞的时间和次数，算在等待者的栈上 |
| `wall` | 墙钟采样：所有登记的线程不论是否在 CPU 上，每秒 100 次（8.2 的快照） |
| `await` | 任务每次挂起的时长和次数（`suspensions`、`delay`），算在挂起时的逻辑栈上：执行器下一次轮询它时记账。按挂起时间采样：不短于 1 ms 的都记，更短的按 时长/1 ms 的概率记、记一次算 1 ms，总量无偏 |

- `mutex`、`block` 只在打开时记录：`prof.SetMutexProfile(true)`、`prof.SetBlockProfile(true)`，或 `GOCPROF` 里有这一项。`prof.WriteMutex(w)`、`prof.WriteBlock(w)` 写出到此为止的累计值。
- `prof.WriteThreads(w)` 写出 `threads`；`prof.StartWall()` 返回的 `WallProfile` 的 `Stop(w)` 停止 `wall` 并写出。同一时间只有一个 `wall` profile。
- `prof.WriteTasks(w)` 写出 `tasks`。`await` 只在打开时记录：`prof.SetAwaitProfile(true)` 或 `GOCPROF` 里有这一项；`prof.WriteAwait(w)` 写出累计值。
- `tasks`、`await` 的位置是 `await` 的位置记录，不是代码地址：`Location` 不带 `Mapping`，每个 `Location` 一行。
- WebAssembly 上（`Spec33.2.5`：没有信号、不能走栈）只有 `tasks`、`await` 和执行轨迹（9.8）：它们由执行器和运行时的显式调用驱动。协程帧的 promise 在 `wasm32` 上位于帧首地址 +8（两个 4 字节的函数指针之后）。

### 9.4 堆采样

- `heap`、`allocs` 默认开启，按字节采样：平均每 512 KiB 分配一个样本，样本间隔随机。
- `prof.SetHeapProfileRate(n)` 改平均间隔：0 关闭，1 记录每一次分配。改动在调用的线程上立即生效，其他线程在下一个样本时生效。
- 写出的值按采样率还原成估计值；采样率为 1 时是精确值。
- 释放被采样的对象时，它从 `heap` 里减去，包括在别的线程上释放的。

### 9.5 不改代码的剖析：`GOCPROF`

```bash
GOCPROF=cpu=cpu.pb,heap=heap.pb ./server     # 进程正常结束时写出
GOCPROF=cpu=cpu.pb,duration=30s ./server     # 30 秒后写出并停止采样
goc run -cpuprofile cpu.pb main.goc
goc test -cpuprofile cpu.pb -memprofile mem.pb ./std/strings
```

- `GOCPROF` 是逗号分开的 `键=值`：`cpu`、`heap`、`allocs`、`mutex`、`block`、`threads`、`wall`、`tasks`、`await`、`trace` 的值是文件路径，`duration` 的值是时长（`30s`、`1500ms`、`2m`）。`threads`、`tasks` 是写出那一刻的快照。`heap` 和 `allocs` 写同一份数据（9.3 的四个值），pprof 用 `-sample_index` 选看哪个。
- 正常结束（`main` 返回、`os.Exit`）时写出；panic 时不写（`Spec22.1.2`：panic 之后不运行库代码）。有 `duration` 时到时写出，之后不再写。
- 不认识的键、缺值、写不了的文件，都在标准错误上写一行 `GOCPROF: …`，不影响程序运行。
- `goc run`、`goc test` 的 `-cpuprofile`、`-memprofile` 换成子进程的 `GOCPROF`，相对路径按 `goc` 的当前目录解析。
- `GOCPROF` 的 `cpu` 在运行时，程序自己的 `prof.StartCPU` 返回错误 `cpu profile already active`（同一时间只有一个 CPU profile）。
- WebAssembly 上不支持，设置了就在标准错误上说明。

### 9.6 标签

```go
prof.Do(&prof.Labels("route", "/orders", "tenant", t), func() { ... })
```

- `prof.Labels(k, v, k, v…)` 做一个标签集；`prof.Do(ls, f)` 在 `f` 运行期间把它加到当前的标签上（同一个键取新值），之后恢复。
- 标签挂在当前线程上：`cpu`、`wall`、`threads` profile 的样本带上采样时线程的标签。
- 在任务里时标签属于任务：执行器轮询前把任务的标签换成线程的，轮询后取回（8.1 的 `Enter`、`Leave`），所以跨 `await`、换线程都跟着任务走。`future.New` 做出的任务带着创建者当时的标签。
- `await prof.DoAsync(ls, f)` 是异步的 `f` 的 `Do`：标签在 `f` 的所有 `await` 之间都在（它们是任务的标签）。任务在 `f` 里被取消时不恢复：任务的标签随任务结束，执行器的线程从没拿到过它们。
- `std/exec/web` 没有路由表，不替处理函数打标签：处理函数按自己的路由用 `prof.DoAsync` 打 `route` 标签。
- 标签集在运行时里去重、不释放：样本只记一个指针，信号处理函数里读它不分配。

### 9.7 HTTP 端点

`std/exec/web/pprof` 的 `pprof.Serve(ex, req, w)` 是一个异步函数，处理 `/debug/pprof/` 下的请求并返回 `true`，其他请求不动、返回 `false`；处理函数在开头调用它：

```go
async func (a *const App) Serve(req *web.Request, w *web.Response) {
	if await pprof.Serve(a.ex, req, w) {
		return
	}
	…
}
```

- 路径：`/debug/pprof/{profile,wall,heap,allocs,threads,mutex,block,tasks,await,trace}`，`/debug/pprof/` 列出它们。
- `await?seconds=N` 打开 `await` profile（之后保持打开），过 N 秒（默认 30）写出累计值。`trace?seconds=N` 记录 N 秒（默认 1）的执行轨迹（9.8）；已有轨迹在记录时回 409。
- `profile`、`wall` 采样 `?seconds=N` 秒（默认 30，最多 300），期间不占住执行器（`await` 计时器）；已有同种 profile 在运行时回 409。
- `threads?debug=1` 是 8.2 的文本快照（线程和任务），`trace` 是 JSON，其余是 pprof protobuf，`go tool pprof http://…/debug/pprof/profile?seconds=30` 可以直接用。
- 这些端点暴露程序内部：只应在运维能访问的地址上提供。

### 9.8 执行轨迹

- `prof.StartTrace()` 返回的 `Trace` 的 `Stop(w)` 停止记录并写出；`GOCPROF=trace=out.json`；HTTP 端点 `trace?seconds=N`（9.7）。同一时间只有一个轨迹。
- 记录的事件：
  - 任务的每次轮询：线程上的一段，名字 `task 编号`，参数是执行器编号、创建位置、轮询后挂起在哪（`suspended at 函数  文件:行:列`）或 `finished`；
  - 任务的每次挂起：任务自己的一条异步轨道上的一段，从挂起到下一次轮询，名字 `await 函数`，参数是 `await` 的位置；
  - 任务的创建和结束：线程上的瞬时事件，带创建位置；
  - 等 `sync.Mutex` 的时间（带锁的创建位置）和在等待字、`thread.Join` 上阻塞的时间：线程上的一段；
  - 执行器等 I/O 事件（`kqueue`、`epoll`）的时间：线程上的一段，带收到的事件数；
  - 可能阻塞的系统调用：线程上的一段，名字是调用（`open`、`read`、`write`、`pread`、`pwrite`、`fsync`、`connect`、`accept`、`recv`、`send`、`poll`、`sleep`，读写整个文件的 `read (whole file)`、`write (whole file)`，`os/exec` 的 `run a child process`）。运行时和 `std/os` 的这些调用都经运行时的入口，在那里打点；执行器的非阻塞读写不记录（它们不等待，等待记在 I/O 事件里）。经 `@extern` 直接调用的 C 函数不记录。
- 打点在执行器的 `Enter`、`Leave` 里（8.1）、锁和等待的慢路径上和系统调用的入口里，读 8.1 的协程帧得到挂起位置；不记录时只多读一个标志。
- 每个线程写自己的缓冲区（第一次打点时 `mmap`，65536 个事件），不取锁；满了之后的事件丢弃并计数，写在输出的 `otherData` 里。
- 输出是 Chrome trace event 格式的 JSON，时间是从开始记录起的微秒：Perfetto（ui.perfetto.dev）和 `chrome://tracing` 都能打开。线程名是 `thread 编号 "名字"`，主线程是 `thread 1 "main"`。

### 9.9 内存问题

- `GOCDEBUG` 是逗号分开的设置，不认识的在标准错误上写一行 `GOCDEBUG: …`。
- `GOCDEBUG=rccycles`：记下每个 `rc.Rc` 的内容和创建它的调用栈，并把堆采样率设为 1（9.4），让 `heap` 的在用表里有每一个堆块和它的大小。进程正常结束时，从每个仍然存活的值的内容出发按字寻找（保守）：等于另一个存活值的地址的字是一条引用；等于一个堆块起始地址的字（`Vec` 的缓冲区、`map` 的槽、`Box`）就接着找这个堆块的字，直到遇到另一个值（每个值最多找 16 MiB）。找出互相可达的组，在标准错误上按值的创建顺序逐组写出值的个数、字节数和创建位置（前两个有位置的帧：`函数  文件:行:列, called from 函数  文件:行:列`，相同的合并计数）。没有环时也写一行。
  - `rc.Weak` 和 `rc.Rc` 存的是同一个地址，按字分不出强弱：指向还有 `rc.Weak` 引用的值的字不算引用（否则会把弱引用的父指针报成环，违反 1.1）。遇到过这样的字时，报告末尾写一行说明经它们的环不报。
  - 只在设置时记录，不设置没有开销；设置时每次分配都记一个样本，分配密集的程序明显变慢。
- `GOCDEBUG=peakheap=<文件>`（不写文件名时是 `heap-peak.pb`）：按 9.4 的采样估计在用的字节数，每超过上一个峰值的 1/16 就记下各分配点此刻的在用值；进程正常结束时把最后一次记下的写成 heap profile（`inuse_objects`、`inuse_space`），并在标准错误上写一行峰值大小、时刻和文件名。峰值是采样估计，最多低估 1/16。
- `GOC_SMALLALLOC=0`（启动时读一次）：堆块改由 C 库 `malloc` 分配，不用运行时的小对象分配器（4 KiB 以内、对齐不超过 16 的块：每线程按尺寸档分页，其他线程的释放交还所属线程，空闲页超过 32 MiB 的部分还给系统）。用于两者对比，以及观察 `malloc` 的工具（`malloc_size`、堆检查器）。AddressSanitizer 构建（`-sanitize=address`）总是用 `malloc`。

### 9.10 开销预算

| 项 | 预算 |
|---|---|
| 不开任何 profile | 0（8.3 的一次存储除外） |
| `cpu` 100 Hz | < 1% |
| `heap` 默认采样率 | 分配密集的程序 < 1%，多线程分配同样 |
| `wall`、`await` | < 2% |
| 任务的逻辑栈（8.1） | 每个 `async` 函数的协程帧多 16 字节，每次挂起两次存储，每个任务启动时登记一次。挂起密集的循环没有可测的差别；只启动、挂起一次的空任务（6 层 `await`，帧从 488 字节变成 600 字节）慢约 6% |
| 位置表 | 约为代码段的 15% |

按 `bench/` 的基准验证（堆采样：`bench/heapsample/run.sh`）；超出预算的项改为默认关闭。

## 10. 和 Go 的差别

| | Go | goc |
|---|---|---|
| 位置 | 行，调用帧给返回地址的偏移 | 行和列；出错的那一帧精确到子表达式（4.5） |
| 内联的帧 | 列出 | 列出，标 `[inlined]` |
| 检查失败时的值 | 只有下标和长度 | 加上表达式里的操作数（4.5） |
| 参数 | 十六进制的参数字 | 不列（11） |
| 标准输出与报告的顺序 | 不保证 | 先输出，后报告；丢弃时写明（`Spec22.1.2`） |
| 递归 | 前 100 帧和后 50 帧 | 折叠成一行并计数（4.4） |
| `SIGQUIT` | 打印后退出 | 打印后继续运行（8.2） |
| 死锁 | 所有 goroutine 都睡着时才报 | 快照时按锁的持有者找环（8.3） |
| `heap` profile | 上次 GC 时的值 | 当前值（9.3） |
| 不改代码的剖析 | 要改代码或接 `net/http/pprof` | `GOCPROF`（9.5） |
| `error` 的位置 | 没有 | 产生和包装的位置（7.4） |
| 调用点位置 | `runtime.Caller(skip)`，运行时开销，随内联变化 | `@track_caller`，编译期常量（7） |
| 挂起的协程 | goroutine 有自己的栈，快照照常走栈 | 无栈协程：从协程帧逐层还原 `await` 链（8.1） |
| 执行轨迹 | `go tool trace` 专用格式 | Chrome trace JSON，Perfetto 直接打开（9.8） |

## 11. 被否决的方案

| 方案 | 否决理由 |
|---|---|
| panic 时展开栈来打印调用栈（`libunwind`、`_Unwind_Backtrace`） | 展开器要分配、要取锁（`dl_iterate_phdr`），违反 `Spec22.1.2`；帧指针已全部保留，走帧指针就够 |
| panic 时在进程里解析 DWARF | 要分配内存，违反 1.3；macOS 上 DWARF 不在可执行文件里，部署时通常没有 dSYM |
| 崩溃时调外部的 `llvm-symbolizer` | 用户的机器上没有；panic 中途 `fork`、`exec` 不安全 |
| 只用符号表 | 没有行号和内联的帧，`strip` 之后全没了；只作为没有位置表时的退路（2.6） |
| 每个检查点把位置作为参数传给运行时 | 只能定位出错的那一帧，调用链上其他帧仍没有位置；只用来传值（4.5） |
| 列出 Go 那样的十六进制参数 | 优化后的代码里参数早已不在原位，列出的值常常是错的（违反 1.1）；需要的值由 4.5 在检查点显式传出 |
| 默认只报出事的函数，调用栈要设环境变量才有（Rust 的 `RUST_BACKTRACE`） | 线上第一次崩溃时通常没设，最需要的信息丢了，只能等复现 |
| 先写报告，再不阻塞地尝试刷新标准输出 | 程序自己的输出出现在报告之后，读起来像是 panic 之后程序还在运行；别的线程只是正在写一行时也整段丢弃，而且不说（`Spec22.2`） |
| 报告里打源码片段，从磁盘读源文件 | 部署的机器上通常没有源码，有也可能已经改过；位置表只有显示路径，找不到构建时的文件。见 12 |
| `RefCell` 只在 `-debug` 构建里记录借出点 | 冲突多出现在线上才走到的路径上（重入、同一线程上任务的交错），发布构建里没有"仍持有的那次借用"，报告就只剩一半（4.6） |
| `RefCell` 记录所有仍持有它的共享借用的位置 | 要按借用分配记录、释放时找到并删掉自己，每次 `Borrow` 和释放都变贵；冲突时最常见的是一个独占借用或一个共享借用，这两种情形已经精确（4.6） |
| 经函数值、接口调用 `@track_caller` 函数时，经线程局部变量传这次调用的位置 | 每一次间接调用都要多写一次线程局部变量，macOS 上这是一次函数调用；只为少数函数，让所有间接调用变慢 |
| 自带 profile 查看器 | pprof 的工具已经完整；格式兼容更有用（1.5） |
| 挂起位置用"状态号 → 位置"表还原：位置表为每个挂起点记一条，读协程帧里 LLVM 存的挂起点编号 | 编号在帧里的偏移、编号和挂起点的对应都是 LLVM 协程降级的内部细节，随 LLVM 版本和优化变化，读错就给出错的位置（违反 1.1）；`await` 下一层的协程是哪个，表里也没有。每次挂起两次存储的代价可以忽略 |
| 快照时由打快照的线程直接读别的线程的任务表 | 那个线程可能正在释放刚结束的任务的协程帧；在它自己的信号处理函数里读，就不会和它自己的修改同时发生 |
| 执行轨迹写成 Perfetto 的 protobuf | 要自带 TrackEvent 的编码，换来的只是文件小一些；JSON 两种查看器都能打开，也能直接读。以后可以加（12） |

## 12. 前向兼容

以后可以加，不破坏已有代码：

- **源码片段**：报告里给出出错那一行的源码并标出子表达式。条件是能确认源文件就是构建时的那个（位置表记录内容哈希，不符就不打）。
- `sync.Mutex` 在 `-debug` 构建里记录加锁的位置。
- 带 `@track_caller` 的函数作为值使用（7.2）：经函数值或接口调用时传这次间接调用的位置，或者不传。
- 新的 `GOCTRACEBACK` 值、新的 profile 种类、JSON 报告里新的字段。
- 执行轨迹的新事件、Perfetto protobuf 输出（`GOCPROF=trace=x.pftrace` 按扩展名选）。
- `future.Join`、`Race` 的子任务在逻辑栈上展开。
- 位置表的压缩编码（读表的只有运行时，编码不对外）。

发布即固定：

- panic 报告第一行 `panic: <消息>`、致命信号报告第一行 `fatal: <说明>`，退出码 2（`Spec22.1.2`）；
- 报告写在标准错误，写在已经刷新的标准输出之后；
- `GOCTRACEBACK` 的五个值和它们的含义（6.1），`GOCCRASH`、`GOCPROF`、`GOCQUIT` 的含义；
- `@track_caller` 的语义（7.1、7.3），`errors.Is` 不看位置（7.4）；
- profile 是 pprof protobuf（1.5），`SetHeapProfileRate` 的含义（9.4）；
- 3.1 的函数名写法（工具和日志规则按它匹配）。

## 13. 实现差距

目前没有。
