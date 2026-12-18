# goc lsp 与 gopls 的差距清单（2026-12-18）

参照对象：go-code 内嵌的 gopls fork（`q-code-editor/third_party/golang.org/x/tools`，基于 gopls v0.23.0，改动见其 `ORIGIN.md`），以及 go-code 实际发出的 LSP 请求（`q-code-editor/cmd/go-code/lsp*.go`、`internal/lspclient`）。
goc 侧代码：`compiler/lsp.goc`（分发）、`lsp_sched.goc`（线程与调度）、`lsp_index.goc`（索引）、`lsp_features.goc`（各请求）、`lsp_text.goc`。

## 0. 实测数据

测试二进制是 `bin/goc`（含当前未提交的 sched / importers 改动）。脚本在会话 scratchpad 里，用 Python 直接通过管道驱动 `goc lsp`。

| 场景 | 结果 |
|---|---|
| 小包（goc-leap `internal/olap/vec`，依赖少）的整次检查 | 40–65 ms，RSS 45 MB |
| 依赖多的包（`internal/olap/exec`），或 goc 编译器本身（单包 5.6 万行） | 每次检查 0.75–0.9 s，RSS 160–220 MB |
| 编辑后的 hover / highlight / completion / codeAction | 要等整次重新检查完，即上面的 0.04–0.9 s |
| 模拟 Code Vision：打开 `vec/dict.goc` 后，documentSymbol + 每个声明发 references / implementation，4 个并发 | 18 个请求共 3.1 s，RSS 涨到 **600 MB** |
| 编辑一行后再来一轮 Code Vision | 第一个 references 等了 **4.5 s**；两轮结果分别是 65 和 134 个位置，**不确定** |
| 在声明处对 `vec.NewDictStrings` 求 references | **漏掉** `storage/part/fill.goc` 里的使用；包内和外包的 `_test.goc` 引用也全部漏掉 |
| workspace/symbol，根为 `/opt/go_work/src/github.com` | 后台遍历约 5 s 后可用；含 .goc 的目录现有 378 个，上限是 400 |

## 1. go-code 侧会发什么（决定优先级）

- **每次编辑后的高频请求**：
  - Code Vision：编辑后 1.5 s 先发一次 documentSymbol，再给每个声明发 `references`（最多 200 个声明），类型和方法再加一个 `implementation`；4 个并发，**不取消**。
  - `semanticTokens/full`：停止输入 300 ms 后发。
  - `inlayHint`：编辑后 500 ms 发，范围是整个文件。
  - 拉取式诊断：仅当服务器声明了 `diagnosticProvider` 才会用，goc 没声明，所以走 push。
- **随光标或鼠标触发**：
  - `documentHighlight`：光标每移到一个新词就发，没有防抖，会取消前一个请求。
  - `codeAction`：光标停 400 ms 后发（灯泡）。
  - `hover`：鼠标停 250 ms 预取，500 ms 弹出卡片。
- **补全**：
  - 输入 `.` 或标识符字符就自动请求。
  - go-code 在客户端过滤；只有 `isIncomplete` 为 true 才会重新请求。
  - 支持 snippet。
  - 总会发 `completionItem/resolve`，失败也不影响。
- **会用到、但 goc 没实现的**：
  - `textDocument/selectionRange`（Extend Selection）。
  - `$/progress`：标题含 loading 或 indexing 时，go-code 会在状态栏显示"indexing"，并且导航请求 1.5 s 就截断。
- **go-code 不会对 goc 用的**：
  - `formatting`：goc 不在 `extFormatters` 名单里（`formatters.go:83-95`），所以 Reformat 和保存时格式化都**不会走 goc fmt**。这要在 go-code 侧改。
  - foldingRange / documentLink / codeLens：go-code 不发。
- `prepareRename` 总是发，不看 `prepareProvider`；goc 已经实现了。

## 2. 差距清单

优先级：**P0** 是正确性问题，或者在 go-code 里体感明显；**P1** 是主要的体验差距；**P2** 有了更好，或者是潜在问题。

### A. 正确性

| # | 项 | go-code 用到 | goc 现状 | gopls 的做法 | 建议 | 优先级 |
|---|---|---|---|---|---|---|
| A1 | references 漏掉外包引用，且结果不确定 | Find Usages、Code Vision、Safe Delete | `needs()` 把要检查的 importer 一列出来就记进 `asked`。下一次 retry 时，还没检查完的 importer 被当成"已问过"跳过，于是请求只等到前 1–2 个包就回答了 | 等所有反向依赖都检查完 | `asked` 只记录已经 settled 的包；没 settled 的继续等。加 sched 回归测试：三个以上 importer，从声明处查 | **P0** |
| A2 | references / rename / implementation 不含 `_test.goc` | 同上；⇧F6 rename | 只查 `dir\|n`。同目录的 `\|t` 和 importer 的测试包从不检查，**rename 会把测试改坏** | 测试变体都算在内（包内测试和 x_test） | importers 也收集 `\|t`（同目录，以及 import 了它的测试文件）；rename 一定要带上。Code Vision 的计数要不要算测试，跟 gopls 保持一致（算） | **P0** |
| A3 | workspace/symbol 的目录上限 400（`lspGuDirs`） | Go to Symbol | 用户的根目录下现有 378 个，快到上限了；超过后排在后面的项目会悄悄缺失 | 按 workspace folder 和模块加载 | 去掉总数上限，改为按深度、跳过 vendor 和隐藏目录，或者按模块分批；已打开文件所在模块优先 | P2 |

### B. 调度与性能

| # | 项 | go-code 用到 | goc 现状 | gopls 的做法 | 建议 | 优先级 |
|---|---|---|---|---|---|---|
| B1 | references 要等**所有**脏的索引 | Code Vision 每次编辑后一轮 | `needs()` 的 wide 分支要求"所有已检查过的包都 settled"。最多 48 个索引，它们都包含被编辑的文件，所以每次编辑后第一个 references 要把它们全部重新检查一遍（实测 4.5 s） | 只对含有该符号的反向依赖包重新检查，而且依赖的检查结果是缓存的 | 只等"可能引用这个符号的包"：本包、`\|t`、importers，以及 `Dirs` 里含声明目录的那些索引，而不是全部；对其余索引用旧结果做行映射 | **P0** |
| B2 | 内存：每个索引都是整个程序 | Code Vision 之后会留下几十个索引 | `lspBuildIndex` 给程序里**所有文件**（std 和全部依赖）都建 Syms、Occs、Texts；48 个槽各存一份。打开一个枢纽包跑一轮 Code Vision 就到 600 MB，推算可到数 GB | 每个包一份，依赖只用 export data，并且共享；fork 还加了内容 LRU 和空闲时释放内存 | ① 依赖包的 Texts 改为按路径和哈希共享（或者只存哈希，用时再读）；② 依赖包只保留被本包引用的符号和声明位置，不存它们内部的 Occs；③ 没打开文件的索引按 LRU 限内存（比如总共 300 MB）而不是限个数；④ 加 `goc lsp` 内存统计（类似 `View.Stats`） | **P0**（①②③），P2（④） |
| B3 | 编辑后的请求要等整次检查 | hover、highlight（每次光标移动）、completion、codeAction、semanticTokens、inlayHint | 每次检查都重新解析和检查整个程序（含 std 和依赖），还要做 MIR 和借用检查。依赖多的包每次 0.8 s；在此期间 hover 和 highlight 等着，completion 也等着 | 只重新检查编辑过的包，依赖的结果有缓存，通常几十 ms | ① 先测各阶段耗时（加载、解析、检查、MIR、借用检查、建索引），看依赖包的 MIR 和借用检查能不能跳过（只对主包做）——这是最便宜的赢面；② 补全、highlight、codeAction、inlayHint、semanticTokens 改成"旧索引先答"：光标所在行和相关声明没被改过时，就用行映射过的旧索引立刻回答（definition 已经这样做了），否则再等；③ 长期：编译器支持缓存已检查的依赖包（按包的内容哈希），这是大改动，单独立项 | **P1**（①②），P2（③，单独立项） |
| B4 | 打开的文件优先 | 所有交互请求 | 两个检查线程在跑 importer（Code Vision 触发的）时，打开文件的检查和 hover 要排队；检查一旦开始就不能抢占 | fork 的第 9 项：打开文件的包先加载、先检查，工作区加载延后 | 保留一个检查线程给"有打开文件的包"和交互请求，importer 和 references 这类宽请求最多占一个线程 | **P1** |
| B5 | 进度上报 | 状态栏任务列表；导航保护 | 不发 `$/progress` | 加载时发"Loading packages" | 后台遍历工作区，以及 references 等多个 importer 时，发 `window/workDoneProgress/create` + `$/progress`（标题不要带 loading 或 indexing，以免触发导航截断；也可以就叫"Checking importers"） | P2 |
| B6 | 取消 | go-code 取消 hover、highlight、completion、definition；不取消 references | 只能取消还在等的请求；检查中的包不会因此停 | ctx 取消 | 现在这样够用。B1 之后，被取消的宽请求不应再拉起新的 importer 检查（目前就是这样，不用改） | — |
| B7 | 增量同步、合并 | 有 | `change: 2`，已实现 | 同 | — | — |

### C. 能力覆盖

| # | 项 | go-code 用到 | goc 现状 | gopls 的做法 | 建议 | 优先级 |
|---|---|---|---|---|---|---|
| C1 | 补全质量 | 高频 | 只按前缀匹配（不区分大小写）；没有 textEdit 和替换范围；没有 snippet；不按期望类型排序；没有未导入包的补全；结构体字面量里不补字段；import 字符串里不补路径 | 模糊匹配加打分；`textEdit` 带替换范围；函数调用 snippet（`f(${1:x})`）；期望类型优先；未导入包的补全会自动加 import（`additionalTextEdits`）；字段、关键字按上下文出 | 按收益排：① `textEdit` 带替换范围，函数和方法给 snippet；② 未导入的 std 包，以及模块内的包（`pkg.` 补全时自动加 import）；③ 期望类型排序（赋值、实参、return 位置）；④ 结构体字面量的字段；⑤ import 路径；⑥ 模糊匹配（go-code 只在客户端过滤，服务器按前缀过滤会把子串匹配的候选丢掉） | **P1** |
| C2 | Code action / 重构 | 灯泡、⌥⏎、Generate（`source`）、重构快捷键（`only`） | 只有 3 个 quickfix：加 std import、改成拼写相近的名字、补 `move` | organizeImports、fillstruct、stubmethods（实现接口）、fillswitch、extract 变量和函数、inline、删除未使用的变量和参数、invert if | ① `source.organizeImports`：删未用的、补缺的、排序；② 缺失 import 也查模块内的包，不只 std；③ fill switch：goc 的 enum 填全所有 case，这对 goc 特别有用；④ 实现接口的方法桩；⑤ fill struct；⑥ extract variable | **P1**（①②③），P2（④⑤⑥） |
| C3 | selectionRange | Extend Selection（⌥↑） | 未实现，返回 method not found | 按 AST 逐层扩大 | 用解析器的节点 span 实现 | P2 |
| C4 | hover 内容 | 有 | 签名、文档、借用信息 | 加上常量值、方法集、文档链接、结构体字段的文档 | 加常量值；类型加上"实现了哪些接口"和方法数 | P2 |
| C5 | semantic tokens | 有（只发 full） | 只给标识符；只有 full 和 range | full、range、delta | 现状够用（go-code 自己的 lexer 管关键字和字面量）。B3 之后编辑期间仍然可以用旧索引答 | — |
| C6 | inlay hints | 有 | 变量类型、参数名 | 再加上常量值、结构体字面量字段、range 变量 | 现状够用 | — |
| C7 | signature help | 有 | 有；多重载和多签名不支持（goc 也没有重载） | 同 | — | — |
| C8 | rename | ⇧F6 | 有 prepare，能检查冲突 | 同，另外会改测试、改接口方法 | 见 A2；改方法名时提示或连带改接口和实现方 | P1（随 A2） |
| C9 | call / type hierarchy、implementation | 有 | 有 | 同 | incoming calls 同样受 A1、A2 影响 | 随 A1/A2 |
| C10 | formatting | **go-code 不对 goc 发** | 已实现 | — | go-code 侧：把 goc 加进 `extFormatters`，或者走 LSP formatting，并且保存时格式化 | P1（go-code 侧） |
| C11 | completionItem/resolve | 总是发 | method not found | 有 | 可以返回原 item（省掉一条错误日志），文档已经随 item 一起给了 | P2 |

## 3. 建议的实施顺序

1. **A1 + A2 + B1**：references、rename 的正确性，以及 Code Vision 编辑后的延迟。一起改 `needs()` 和 `importers()`，补 `tests/lsp/sched.py` 的用例：多个 importer、测试文件，以及编辑后只等相关的包。
2. **B2**：索引内存（依赖的 Texts 共享或只存哈希，依赖符号裁剪，按内存做 LRU），用 Code Vision 场景测 RSS。
3. **B3①②**：先拆各阶段耗时，看依赖包的 MIR 和借用检查能否跳过；再让 completion、highlight 等请求在编辑期间先用旧索引回答。**B4** 是检查线程的分工。
4. **C1** 补全（textEdit + snippet、未导入包、期望类型、字段）。
5. **C2** 的 organizeImports、模块内的缺失 import、enum fill switch。
6. P2 项：A3、B5、C3、C4、C11；go-code 侧的 C10。

每项都在 `tests/lsp/` 下加回归测试（probe / session / features / sched 四套，由 `scripts/goc_check.sh` 运行），并在 go-code 里实测（日志代理 + 无头的 go-code + qui-agent）。

## 4. 实施结果（2026-12-18）

| # | 状态 | 做法 | 回归测试 |
|---|---|---|---|
| A1 | ✅ | `needs()` 只把已经 settled 的包记进 `asked`，没检查完的继续等 | sched：多个 importer 时 references 结果完整 |
| A2 | ✅ | `importers()` 收集声明包的 `\|t`，以及只在测试文件里 import 它的包（`dir\|t`）；未导出的名字也算本包测试；声明包自身的 `\|n` 也会检查 | sched：references 和 rename 覆盖 lib_test、t_test |
| A3 | ✅ | `lspGuDirs` 的上限从 400 提到 4000 | — |
| B1 | ✅ | references（Code Vision）只等从没检查过的包和打开着的包；其余旧索引按"声明位置行映射"直接读，再在后台逐个更新（`sched.stale`）；rename 仍然全部等新的 | sched：编辑后 references 正确，行号已平移 |
| B2 | ✅ | 依赖文件只留声明（不存 Occs、Hints、局部变量）；文本和依赖符号的字符串在各索引间共享（`lspShare`）；空闲时 `malloc_zone_pressure_relief` / `malloc_trim`；`goc/stats` 请求可看各索引大小 | — |
| B2+ | ✅ | **codegen 泄漏**：`else if` 分支里的实参临时值，所在帧槽在先生成的 `return` 处没有 drop。现在 `return` 处先放标记，整个函数生成完再填入全部帧槽的 drop（`withFrameDrops`）。影响所有 goc 程序 | tests/goc/refcounts：temporary argument in an else-if branch（旧编译器 333，新编译器 0） |
| B3 | ✅（部分） | `GOC_LSP_TRACE=1` 输出每次检查的各阶段耗时；检查器不检查依赖的函数体（`Program.OwnBodies`，goc-leap 59 个包诊断完全一致）；建索引时跳过依赖文件；completion、hover、highlight、signatureHelp、codeAction、definition 最多等 150ms，之后用旧索引回答 | sched：长时间检查期间的 hover、completion、definition |
| B4 | ✅ | 检查线程增到 3 个，没有打开文件的包最多占 2 个 | — |
| B5 | ✅ | 后台遍历工作区时发 `$/progress`（"Reading workspace symbols"） | sched：progress |
| — | ✅ | 不再给"没打开、也从没报过诊断"的文件发空的 publishDiagnostics（go-code 实测：818 条降到 5 条） | sched：diagnostics sent for |
| — | ✅ | 行映射从"公共前缀 + 后缀"改为 patience diff：两处编辑之间的行也能映射 | features：多处编辑后补全仍然认得局部变量 |
| C1 | ✅ | `lsp_complete.goc`：textEdit；函数 snippet；子序列匹配；按期望类型排序（实参、return、`x =`）；结构体字面量字段；import 路径；未导入的包（std 和模块内），选中后自动加 import | features：completion 六条 |
| C2 | ✅（部分） | 按 `only` 过滤；缺失 import 也查模块内的包；enum switch 的"补全 case"/"加 default"；`source.organizeImports`（删未用的 import、补缺的）；refactor：extract variable、fill struct | features 和 sched：code actions |
| C3 | ✅ | `textDocument/selectionRange`（按文本里的括号对，跳过字符串和注释） | features：selectionRange |
| C4 | ✅ | hover 类型时显示 Implements / Implemented by | features：hover Rect |
| C11 | ✅ | `completionItem/resolve` 原样返回 | features |
| C2④ | ❌ | 实现接口方法桩：类型不满足接口时，诊断里没有缺哪些方法，无从触发 | — |
| C10 | ❌ | go-code 侧：goc 不在 `extFormatters` 里。q-code-editor 里有别人进行中的 gulang→goc 改名，这次没去动 | — |
| B3③ | ❌ | 依赖包检查结果的缓存（按包的内容哈希）：编译器的大改动，单独立项 | — |

go-code 实测（无头 go-code + 日志代理，根目录为 `/opt/go_work/src/github.com`，打开 goc-leap `olap/vec/dict.goc`）：

| | 改动前 | 改动后 |
|---|---|---|
| Code Vision 首轮 references 最长等待 | 原版约 3 s，但结果不全（`NewDictStrings` 0 处）；修好 A1/A2 后、加第 3 个线程前 9.0 s | 5.4 s（7 处，正确） |
| 编辑后 references p50 | — | 4 ms |
| completion | — | 60 ms |
| publishDiagnostics 条数（30 s） | 818（加过滤前） | 5 |
| 同一个包反复检查 15 次后的 RSS | 158 → 251 MB | 159 → 173 MB（持平） |
| 一轮 Code Vision 后的 RSS（vec） | 713 MB | 409 MB |
