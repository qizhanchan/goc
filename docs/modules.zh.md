# 模块：`goc.mod` 与 `goc.work`

[English](modules.md)

模块是根目录放有 `goc.mod` 的一棵目录树。版本、版本选择和工作区都按 Go 的规则，
差异见第 6 节。概述见 `Spec0.5.3`，实现在 `compiler/modfile.goc`。

目前还没有下载模块的命令：依赖的模块来自模块缓存、`replace` 或工作区。

## 1. 语法

每行一条指令，`//` 开始注释；含空白或括号的词写在双引号里。`require`、
`replace`、`use` 可以成组：`require (`，每行一项，`)`。这里没有列出的指令或写法
一律报错，并给出文件和行号；依赖的文件也一样。

## 2. `goc.mod`

```
module example.com/app

goc 0.1

require (
	example.com/geom v1.2.0
	example.com/text/v2 v2.0.1-rc.1
)

replace example.com/geom => ../geom
```

| 指令 | 含义 |
|---|---|
| `module 路径` | 模块路径，也就是模块内各包导入路径的前缀。必须有，且只有一条 |
| `goc 主.次` | 模块需要的语言版本。可省略，最多一条；比编译器（`goc version`）新则报错 |
| `require 路径 版本` | 用到的模块，取这个版本或更高的版本 |
| `replace 路径 => 目录` | 不论要求哪个版本，该模块都用这个目录。目录以 `./` 或 `../` 开头（相对本文件），或是绝对路径。只有这一种写法：不能带版本，也不能换成另一个模块路径 |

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
并列）。每个版本是一个目录 `<模块>@<版本>/`。大写字母写成 `!` 加小写字母，
与 Go 相同，这样在不区分大小写的文件系统上也不会重名：`example.com/Acme/kit`
v1.0.0 在 `example.com/!acme/kit@v1.0.0/`。

要求的版本不在缓存里、它的 `goc.mod` 缺失或有错、或者其中声明的路径不同，
都会报错。

## 5. 工作区：`goc.work`

工作区把几个模块按各自的目录一起构建，不必在每个模块里写 `replace`：

```
goc 0.1

use (
	.
	./open-pkg/snappy
	./open-pkg/parquet
)

replace example.com/geom => ../geom
```

| 指令 | 含义 |
|---|---|
| `goc 主.次` | 同 `goc.mod` |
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

## 6. 与 Go 的差异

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
| 自带 `go.mod` 的子目录不属于外层模块 | 不检查：嵌套模块没有 `use`、`replace` 或 `require` 时，导入会落在外层模块的目录里 |
