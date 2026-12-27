# 模块：`goc.mod` 与 `goc.work`

[English](modules.md)

模块是根目录放有 `goc.mod` 的一棵目录树。版本、版本选择和工作区都按 Go 的规则，
差异见第 8 节。概述见 `Spec0.5.3`，实现在 `compiler/modfile.goc`（版本）、
`modvcs.goc`（仓库）、`modcache.goc`（缓存与 `goc.sum`）和 `mod_cmd.goc`（命令）。

```bash
goc mod init example.com/app     # 建一个 goc.mod
goc get github.com/owner/repo    # 依赖它的最新版本
goc mod tidy                     # 按实际导入整理 require
```

## 1. 语法

每行一条指令，`//` 开始注释；含空白或括号的词写在双引号里。`require`、
`replace`、`use` 可以成组：`require (`，每行一项，`)`。这里没有列出的指令或写法
一律报错，并给出文件和行号；依赖的文件也一样。

## 2. `goc.mod`

```
module example.com/app

goc 0.1.4

require (
	example.com/geom v1.2.0
	example.com/text/v2 v2.0.1-rc.1
)

replace example.com/geom => ../geom
```

| 指令 | 含义 |
|---|---|
| `module 路径` | 模块路径，也就是模块内各包导入路径的前缀。必须有，且只有一条 |
| `goc 主.次[.修订]` | 能编译本模块的最低 goc 版本，`0.1` 等于 `0.1.0`。可省略，最多一条（见[下文](#the-goc-line)） |
| `require 路径 版本` | 用到的模块，取这个版本或更高的版本 |
| `replace 路径 => 目录` | 不论要求哪个版本，该模块都用这个目录。目录以 `./` 或 `../` 开头（相对本文件），或是绝对路径。只有这一种写法：不能带版本，也不能换成另一个模块路径 |

<a id="the-goc-line"></a>**`goc` 行。**模块自己或它的任何依赖要求的版本比正在运行的 goc
（`goc version`）新时，凡是读取这个文件的命令都会停下来说明，并给出更新命令。
命令按 goc 的安装方式而定：Homebrew、发布包或源码目录。

```
goc.mod:3: module example.com/app needs goc 0.2.0 or later, this is goc 0.1.4
	to update: brew update && brew upgrade goc
```

- 这个文件里的其他问题不再报告，因为那可能正是新版 goc 才认识的写法；也不会开始编译。
- `goc mod init` 写入当前 goc 的版本。`goc mod tidy` 在缺少这一行时补上，已有的不改。
  开始使用新版本才有的功能时，自己把它调高。
- 两个发布版之间的编译器（如 `0.1.4-dev`）按它将要发布的版本算。
- goc 0.1.2 及更早的版本只认识 `主.次`，会说带修订号的写法无效。所以请写 `0.1.4` 或更高。
- 这一行是下限。1.0 之前，新版 goc 可能不再接受旧代码。

**版本**是语义化版本：`v主.次.修订`，后面可以有 `-预发布` 和 `+构建信息`。
预发布版本按 semver 2.0.0 排序：`v1.0.0-rc.2` < `v1.0.0-rc.10` < `v1.0.0`。
Go 的伪版本（`v0.0.0-20261225120000-abcdef123456`）是预发布版本，按时间排序。
构建信息不影响优先级，只用来在相等时分出先后。

**主版本。** 从 v2 起，模块路径以主版本结尾：`example.com/text/v2` 的版本是
`v2.x.y`，`example.com/text` 的版本是 v0 和 v1。不同主版本是不同的模块，
同一次构建可以同时使用。

## 3. 选用哪个版本

最小版本选择：从主模块出发，读取沿途每条 `require` 指向的 `goc.mod`，
每个模块取其中出现过的最高版本。被 `replace` 的模块读替换目录里的 `goc.mod`。

只有主模块的 `replace` 生效。依赖自己的 `replace`（无论该依赖是否被替换）
都不起作用，那是单独开发该模块时用的。

一个导入路径属于路径前缀最长的那个模块。路径相同时，主模块先于 `replace`，
`replace` 先于缓存。

## 4. 模块缓存

依次取 `$GOCMODCACHE`、`$GOCCACHE/mod`、`~/.cache/goc/mod`（与构建缓存 `build`
并列）。

| 缓存里的内容 | 说明 |
|---|---|
| `<模块>@<版本>/` | 该版本的文件，只读 |
| `cache/download/<模块>/@v/<版本>.mod` | 它的 `goc.mod`，版本选择只需要这个文件 |
| `….zip`、`….ziphash` | 它的全部文件和哈希（第 6 节） |
| `….info` | 版本、时间、仓库和提交，JSON 格式 |
| `cache/vcs/<URL 的 sha256>/` | git 裸克隆，用 `git fetch` 增量更新 |
| `cache/goc-modcache` | 标明这个目录是 goc 的模块缓存 |

解压先在旁边完成再改名，并持有该版本自己的锁（`flock`），所以多个 goc 进程可以
共用缓存。没有选中的版本只有 `.mod`；选中的版本在第一次导入它的包时才解压。

版本目录是 `<模块>@<版本>/`。大写字母写成 `!` 加小写字母，
与 Go 相同，这样在不区分大小写的文件系统上也不会重名：`example.com/Acme/kit`
v1.0.0 在 `example.com/!acme/kit@v1.0.0/`。

自己放进去的 `<模块>@<版本>/` 目录（`cache/download` 里没有对应文件）会照原样使用。
`goc.sum` 里有它的哈希时，构建会比对；没有时，构建不会补写。

要求的版本不在缓存里又取不到、它的 `goc.mod` 缺失或有错、或者其中声明的路径不同，
都会报错。

## 5. 获取模块

### 5.1 模块从哪里来

仓库由模块路径决定，没有代理、没有校验和数据库，也不做 `?go-get=1` 查询。
goc 运行 `$PATH` 里的 `git`。

| 路径 | 仓库 |
|---|---|
| `github.com/owner/repo[/目录]`，`gitlab.com`、`bitbucket.org` 相同 | `https://<主机>/owner/repo` |
| `host.name/any/repo.git[/目录]`：某一段以 `.git` 结尾 | `https://host.name/any/repo.git` |

GitLab 的多级群组要用第二种写法。位于子目录 `dir` 的模块，版本标签是
`dir/v1.2.3`。模块 `…/v2` 在去掉 `/v2` 的位置，或在名为 `v2` 的目录里，标签是
`v2.x.y`。它的 `goc.mod` 声明的路径必须与请求的一致。

**私有主机。** goc 不处理凭据，由 git 自己的配置负责（credential helper、
`~/.netrc`、SSH 密钥）。让某个主机走 SSH：
`git config --global url.ssh://git@host.name/.insteadOf https://host.name/`。
不管 `insteadOf` 怎么写，git 只能使用 `https` 和 `ssh`，也不会弹出交互提示。

**测试用**：`GOCVCSMAP=example.com/=/abs/dir/` 让 `example.com/` 下的模块取自本地
目录里的裸仓库，`example.com/a/b/sub` 对应 `/abs/dir/a/b.git` 或 `/abs/dir/a/b`。
多项用逗号分隔。

### 5.2 版本

`goc get` 和 `goc mod download` 的 `path@` 后面可以写：

| 写法 | 版本 |
|---|---|
| `latest` | 最高的正式版标签；没有则取最高的预发布版；没有标签则取默认分支的最新提交 |
| `v1.2.3` | 这个标签 |
| `v1`、`v1.2` | 以它开头的最高标签 |
| 分支、其他标签、提交（至少 7 位十六进制） | 该提交上的版本标签，没有则为伪版本 |
| `none`（仅 `goc get`） | 去掉这条 `require` |

伪版本与 Go 相同：之前没有版本标签时是 `v0.0.0-<UTC 时间>-<12 位十六进制>`；
在标签 `v1.2.3` 之后是 `v1.2.4-0.<时间>-<提交>`；在 `v1.3.0-rc.1` 之后是
`v1.3.0-rc.1.0.<时间>-<提交>`。获取伪版本时会核对时间、提交和之前的标签。
只能找到分支或标签上的提交。

### 5.3 命令

| 命令 | 作用 |
|---|---|
| `goc get path[@版本]…` | 依赖包 `path` 所在的模块并获取。不写版本时保持正在使用的版本，没有则取 `latest` |
| `goc get -u [path…]` | 把 `goc.mod` 要求的模块（或指定的模块）升到 `latest`，从不降级 |
| `goc get` | 获取 `goc.mod` 要求的模块 |
| `goc mod init [path]` | 建 `goc.mod`。不写路径时，从 `…/src/host.name/…` 这样的目录推出 |
| `goc mod tidy` | 按模块内的包和测试的导入补上 `require`，去掉没用到的，重写 `goc.sum` |
| `goc mod download [-json] [path@版本…]` | 获取选中的全部模块并把哈希加入 `goc.sum`；指定版本时只放进缓存 |
| `goc mod verify` | 重新计算缓存里 zip 和目录的哈希，与 `ziphash`、`goc.sum` 比对；不获取任何东西 |
| `goc mod why path…` | 到某个包（或某模块的任一包）的最短导入链 |
| `goc mod graph` | 每行一条依赖关系 |
| `goc clean -modcache` | 删除模块缓存；目录里没有标记文件或有别的东西时拒绝执行 |

`tidy` 读取所有 `.goc` 文件，不看构建标签（`//goc:build ignore` 的除外），跳过
`testdata`、`vendor`、嵌套模块以及以 `.` 或 `_` 开头的目录。只被间接用到的模块，
仅当少了这一行选中的版本就会变化时才写入（带 `// indirect`）。被替换的模块如果用到，
原有的行保留；原来没有的不添加。

`goc get` 和 `goc mod tidy` 保留 `goc.mod` 的注释和分组，一次写入，失败时什么都不改。
它们不看 `goc.work`。

### 5.4 构建

`goc build`、`run`、`test`、`bench`、`vet`、`audit`、`debug` 和 `-check` 会获取
`goc.mod` 所需而缓存里没有的版本，并把新的哈希加入 `goc.sum`，但从不修改 `goc.mod`。

设了 `GOCMOD=readonly` 时，它们只用缓存里已有的内容，不写 `goc.sum`，缺少哈希就报错。
适合在 CI 里先 `goc mod download` 再使用。这时 `goc get` 和 `goc mod tidy` 拒绝执行。

`goc lsp` 从不获取也不写入，只报告缺少什么。

### 5.5 一个版本包含什么

该提交中模块目录下的文件，但不包括：

- 自带 `goc.mod` 的目录，以及 `vendor` 目录；
- 符号链接和子模块。指向模块之外的链接会报错。

子目录里的模块如果没有 `LICENSE`，会带上仓库根目录的那份。以下情况报错：文件名含有
Go 不允许的字符、文件名只有大小写不同、总量超过 500 MB、文件多于 100000 个、
`goc.mod` 或 `LICENSE` 超过 16 MB。

## 6. `goc.sum`

每个模块版本两行，一行对应全部文件，一行对应 `goc.mod`：

```
example.com/geom v1.2.0 h1:YQYU6RbMJwmC78BQz7SAtbRidJ96GwUA0NDgf/wI86M=
example.com/geom v1.2.0/goc.mod h1:365DkDEeB6d9ogTzzK1d9LW4n7dPkaAYqm456QN9cGs=
```

哈希就是 Go 的 `h1:`：每个文件一行 `<十六进制 SHA-256>  <模块>@<版本>/<文件>`，
排序后取 SHA-256，再用 base64 表示。第二行只含 `goc.mod` 一个文件。没有选中的版本，
或没有导入其中任何包的版本，只有第二行。`goc.sum` 应当提交到仓库。

第一次见到的哈希会被信任并记录，构建时也一样。此后内容不同就报错，错误信息列出两个
哈希，不覆盖任何东西。`.mod` 的哈希和 zip 的已存哈希每次构建都比对；zip 在解压时重新计算；
已解压的文件只有 `goc mod verify` 会重新计算。

在工作区里，会读取各模块的 `goc.sum`，新的哈希写到 `goc.work` 旁边的 `goc.work.sum`。

## 7. 工作区：`goc.work`

工作区把几个模块按各自的目录一起构建，不必在每个模块里写 `replace`：

```
goc 0.1.4

use (
	.
	./open-pkg/snappy
	./open-pkg/parquet
)

replace example.com/geom => ../geom
```

| 指令 | 含义 |
|---|---|
| `goc 主.次[.修订]` | 同 `goc.mod` |
| `use 目录` | 该目录里的模块，相对本文件。目录里必须有 `goc.mod`；目录或模块路径重复则报错 |
| `replace 路径 => 目录` | 同 `goc.mod` |

**用哪个文件。** 从包所属的 `goc.mod` 所在目录开始向上，最近的一个 `goc.work`。
`GOCWORK=off` 表示不用；`GOCWORK=/path/goc.work`（绝对路径）指定一个。

**含义。**

- `use` 的每个模块都是主模块：导入它的包一律取自它的目录，不管要求的是哪个版本，
  也不管有没有 `require`。
- 所有这些模块的 `require` 都参与版本选择。
- `goc.work` 的 `replace` 优先，其次是各模块自己的。两个模块把同一路径换成不同的
  目录时报错，除非 `goc.work` 也替换了它。模块的 `goc.mod` 里对工作区内其他模块的
  `replace` 不起作用；写在 `goc.work` 里则报错。
- 不能构建没有列入的模块里的包。加一条 `use`，或设 `GOCWORK=off`。

`goc build`、`run`、`test`、`vet`、`audit`、`debug`、`-check` 和 `lsp`
解析模块的方式相同。

模块发布后，离开工作区也应当能构建，所以要保留 `require`；
可以用 `GOCWORK=off goc build` 检查。

## 8. 与 Go 的差异

| Go | goc |
|---|---|
| 忽略依赖的 `go.mod` 里不认识的指令 | 报错 |
| `exclude`、`retract`、`toolchain`、`tool`、`godebug` | 不支持，报错 |
| `replace` 带版本，或换成另一个模块 | 不支持，报错 |
| 只有 `replace` 而没有 `require` 时不能导入该模块 | 可以导入，目录里的 `require` 也计入 |
| 模块版本里可以没有 `go.mod` | 报错 |
| `+incompatible` 版本、`gopkg.in/x.v2` 路径 | 没有特例：v2 及以上必须有 `/vN` |
| 对工作区内模块的 `replace` 互相冲突时报错 | 它们不起作用，也就没有冲突 |
| 工作区里不能构建不属于任何模块的目录 | 可以，它的导入取自工作区 |
| 模块代理、校验和数据库、`?go-get=1`、`GOPRIVATE`、`GOINSECURE`；Mercurial 等 | 不支持：只用 git，直接访问路径对应的仓库 |
| 默认 `-mod=readonly`，构建不往 `go.sum` 里加内容 | 会加，除非 `GOCMOD=readonly`。没有 `-mod` 选项，也没有 vendor |
| `go get path@v` 会降级或去掉要求更高版本的其他模块 | 报错，并指出是哪个模块要求的 |
| `go get -u` 也升级依赖所要求的模块 | 只升级 `goc.mod` 要求的 |
| 列出所有用到的模块，间接的带 `// indirect` | 只有少了这一行版本就会变化时才列出：所有依赖的 `goc.mod` 总会被读取 |
| 工作区里的 `go get`、`go mod download` 按工作区处理 | `goc get` 不看工作区；`download`、`verify`、`why`、`graph` 看 |
| `@upgrade`、`@patch`、`@<v1.2.3` | 不支持 |
| 模块里的符号链接被略去 | 同样略去，但指向模块之外的链接会报错 |
| `go mod edit`、`vendor` | 不支持 |
| 自带 `go.mod` 的子目录不属于外层模块 | 不检查：嵌套模块没有 `use`、`replace` 或 `require` 时，导入会落在外层模块的目录里 |
