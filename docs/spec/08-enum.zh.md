# Spec8. enum

`enum` 是封闭的和类型：一个值恰好是声明里的某一个变体，变体可以带一个载荷。它没有整数身份，不能做算术，只能用变体名构造、用开关拆开。要整数就用 `const` 加 `iota`。

## 1. 语法

```
TypeSpec    = identifier [ TypeParameters ] ( Type | EnumType ) .
EnumType    = "enum" "{" { VariantDecl ";" } "}" .
VariantDecl = [ "default" ] identifier [ Type ] [ string_lit ] .
```

`enum` 是上下文关键字，只在类型声明的这个位置有特殊含义。没有匿名的 enum 类型。

## 2. 规则

### 2.1 声明

- 至少一个变体。个数没有语言上的限制。
- 变体名在这个 enum 里唯一，也不能和这个类型的方法同名（两者都写成 `E.名字`）。
- 变体名的可见性同结构体字段：大写开头的才能被别的包使用。
- 载荷至多一个，可以是任何能作字段的类型，包括匿名结构体。按 `Spec23.2.2`，不能是裸接口类型。
- 载荷直接或间接包含这个 enum 自己时，必须隔着 `Box`、`Vec`、`map` 这样的间接层。
- 变体后的字符串是 tag，给库用（`Spec25.2.5`），同结构体字段的 tag。
- enum 可以有类型参数，规则同泛型结构体：`type Opt[T any] enum { None; Some T }`。
- enum 是具名类型，可以有方法，可以满足接口。

所有变体都不带载荷的 enum 下面叫**纯枚举**。

### 2.2 零值

零值由声明指定：变体前写 `default`，这个变体就是零值，载荷取零值。

```go
type Status enum { default Pending; Paid; Shipped }   // 零值是 Status.Pending
type Level enum { Low; High }                         // 没有零值
```

- 至多一个变体标 `default`。它带载荷时，载荷类型必须有零值（`Spec7.1.2`），否则是编译错误。
- 没有变体标 `default` 时，这个 enum 没有零值：不满足 `Zero`；`var s Level`、在结构体字面量里省略这个类型的字段、`make(Vec[Level], n)`、map 的直接读（`Spec7.1.2`、`Spec7.1.4`）都是编译错误。
- 标 `default` 的可以是未导出的变体：零值表示"未知"时这样写（`2.8`）。
- 标 `default` 的变体在布局上标签为 0（以全零字节表示零值，见 `2.11`）；`meta.Variants` 的 `Index` 按标签顺序编号，不承诺等于源码声明顺序。
- 改动哪个变体标 `default`、去掉这个标记，是破坏性变更。调整变体的顺序不改变任何语义（`2.5`）。

### 2.3 构造

| 变体 | 写法 |
|---|---|
| 不带载荷 | `E.V`。写 `E.V()` 是编译错误 |
| 带载荷 | `E.V(x)`，`x` 按 `move` 参数的方式交给载荷：可拷贝的拷贝，只能移动的变量写 `E.V(move x)` |
| 载荷是结构体（具名或匿名） | 还可以写 `E.V{…}`，等同于 `E.V(S{…})`，`S` 是载荷类型 |

- 必须写全名：`E.V`、别的包里是 `pkg.E.V`、泛型是 `Opt[int].Some(3)`。类型实参不推断。
- 不带载荷的 `E.V` 是这个类型的常量，可以用在 `const` 声明里。
- 带载荷的 `E.V` 不是函数值，`f := Shape.Circle` 是编译错误。

### 2.4 运算

- 算术、`++`、`--`、位运算、取负、排序比较（`<` 等）都不能用于 enum。
- enum 不能作数组、切片的下标。
- `==`、`!=`：所有载荷类型都可比较时，这个 enum 可比较（同结构体：所有字段可比较则可比较）。先比较变体，变体相同再比较载荷。可比较的 enum 满足 `comparable`，可以作 map 的键。纯枚举总是可比较的。

### 2.5 和整数的关系

enum 和整数之间没有转换：`int(e)`、`E(i)` 都是编译错误。

- 变体的序号由库经编译期反射给出（`meta.Variants[E]()` 的 `Index`，按标签顺序编号，见 `2.2`、`2.11`），不是语言的一部分。
- 要落库、上线路的稳定数值，自己写映射，或者改用 `const` 加 `iota` 的整数类型。按名字编码（JSON 的默认做法）不受变体顺序影响。

### 2.6 开关的两种形式

| 要做什么 | 用哪种开关 | 适用于 |
|---|---|---|
| 只看是哪个变体 | 值开关 `switch e { … }` | 任何 enum |
| 还要用载荷 | 类型开关 `switch v := e.(type) { … }` | 有带载荷的变体的 enum |

两种开关的 `case` 里都写变体名，可以一个 `case` 写多个。

- 类型开关必须写绑定 `v :=`：不要载荷就写值开关。对纯枚举写类型开关是编译错误。一件事只有一种写法。
- 值开关不碰载荷：操作数只被读取变体，带载荷的 enum 不需要可拷贝。给一个变体加上载荷，不影响已有的值开关。
- 值开关的操作数类型必须是 enum 本身；手里是指针就写 `switch *p`。
- 值开关里可以用 `fallthrough`，类型开关里不行（同 Go）。

### 2.7 `case` 里的名字

- `case` 里只能写这个 enum 的变体名，不带前缀：`case Paid:`。别的包的 enum 也一样，不写包名。
- 这个位置的标识符**只按变体名解析**，不查作用域。作用域里有同名的变量、常量、类型都不影响，也不会被用到。名字不是这个 enum 的变体时是编译错误。
- 写全名 `case E.V:`、写任意表达式（`case x:`）是编译错误；要和一个变量比较就用 `if e == x`。

### 2.8 穷尽

- 没有 `default` 时必须覆盖全部变体，漏掉的变体逐个报出。全部覆盖时这个开关之后的代码不可达，函数可以以它结尾。
- 有 `default` 时不检查。
- 同一个变体出现两次是编译错误。
- 给导出的 enum 增加变体是破坏性变更：下游没有 `default` 的开关会编译失败。这是有意的。
- **未导出的变体。** 在声明 enum 的包之外，对有未导出变体的 enum 的开关必须有 `default`：那些变体在包外写不出 `case`（`2.1`），`meta.Variants` 也不列出（`Spec25.2.5`）。没有 `default` 时报"这个 enum 有包外看不到的变体，要写 `default`"，不逐个列出漏掉的变体。声明它的包里所有变体都可见，照常要求穷尽。
- 由此，一个导出的 enum 只要已经有一个未导出的变体，以后再加导出的变体就不破坏下游；加上第一个未导出的变体是破坏性变更；去掉最后一个不是（多余的 `default` 不报错）。
- 库作者想让 enum 以后能加变体，就预先放一个未导出的变体。它是一个真的值：本包自己的开关要处理它；想让零值表示"未知"时，给它标 `default`（`2.2`）。

### 2.9 类型开关的绑定

`switch v := e.(type)`，在只写了一个变体、且该变体带载荷的 `case` 里，`v` 是载荷：

| 操作数 `e` | `v` |
|---|---|
| 类型是 `E` 的表达式 | 类型是载荷类型 `T` 的只读位置：不能赋值、修改、移出；可拷贝的可以拷走 |
| 类型是 `*const E` | `*const T`，借自 `e` |
| 类型是 `*E`（含 `&x`） | `*T`，独占借用 `e`，直到 `v` 最后一次使用 |

- 多个变体的 `case`、不带载荷的变体的 `case`、`default` 里没有 `v`，用到它是编译错误。
- `v` 活着的时候不能给 `e` 整体赋值（换变体）：载荷正被借用。
- **拿走载荷的开关**：操作数写成 `move e`（`e` 是可以移出的位置，`Spec14.1.1`），`switch v := (move e).(type)`。整个 enum 值被开关消耗：
  - 只写了一个带载荷的变体的 `case` 里，`v` 是载荷本身（类型 `T`，归这个分支所有，可以移走、修改）。
  - 只写了一个不带载荷的变体的 `case` 里没有 `v`。
  - 多个变体的 `case` 和 `default` 里，`v` 是整个 enum 值（类型 `E`，归这个分支所有）。
  - 操作数是临时值时不写 `move`：`switch v := parse(s).(type)`。
  - 这个 enum 类型自己有 `drop` 声明时不能用拿走的开关（`Spec16.2.5`：有 `drop` 的值不能拆开）。
  写法和 `Spec23.2.8` 里拿走 `Box[I]` 的类型开关相同。
- 载荷在借用后面（`*E`）、拿不走整个 enum 时，仍然用 `mem.Take(v)`、`mem.Replace(v, 新值)`（`Spec14.1.5`）。

### 2.10 推导

- 拷贝类别取所有载荷里最严格的（`Spec13.1.1`）。
- 任何载荷含借用时，这个 enum 是含借用的类型（`Spec12.2.9`）。
- `Owned`、`Sendable`、`Shareable` 当且仅当所有载荷都满足（`Spec11.1.2`）。

### 2.11 布局

标签加最大的载荷，载荷内联，不分配。存在标 `default` 的变体时，该变体的标签为 0（零值为全零字节），`meta.Variants` 的 `Index` 按标签顺序编号。布局不是 C 布局，enum 不能出现在 `@extern`、`@contract` 的签名里（`Spec30.3.2`）。

## 3. 示例

```go
type Status enum {
	Pending
	Paid
	Refunded
}

type Payment enum {
	Card   CardInfo
	Bank   struct{ IBAN, Name string }
	Wallet string
	Cash
}

func label(s Status) string {
	switch s {
	case Pending:
		return "待付"
	case Paid, Refunded:
		return "已结"
	}
}

func describe(p Payment) string {
	switch v := p.(type) {
	case Card:
		return "卡 " + v.Number
	case Bank:
		return "银行 " + v.Name
	case Wallet:
		return "钱包 " + v
	case Cash:
		return "现金"
	}
}

func (r Result[T]) isOk() bool {      // 值开关：只看变体，不碰载荷
	switch r {
	case Ok:
		return true
	case Err:
		return false
	}
}

func Unwrap[T any](move r Result[T]) T {      // type Result[T any] enum { Ok T; Err error }
	switch v := (move r).(type) {
	case Ok:
		return v                      // v 是 T，拿走了
	case Err:
		panic(v.Error())
	}
}

func rename(p *Payment, name string) {
	switch v := p.(type) {
	case Bank:
		v.Name = name          // v 是 *struct{…}
	default:
	}
}

a := Payment.Bank{IBAN: "DE00", Name: "x"}
b := Payment.Cash
if a == b { … }                // 载荷都可比较，所以可以比较
```

## 4. 被否决的方案

| 方案 | 否决理由 |
|---|---|
| 零值固定取第一个变体 | 调整变体顺序会悄悄改变 `var s E`、省略字段、`make` 和 map 读的结果，与 `2.5` "变体顺序不是对外承诺"矛盾 |
| `int(e)` 得到序号，`<` 按声明顺序比较 | 调整变体顺序会悄悄改变落库的数值和比较结果；序号可以由库给，语言不必承诺 |
| 允许 enum 做算术（如 `x++`、`x + 1`、`-x`） | 能造出声明里没有的值，封闭性和穷尽检查都失效 |
| 显式判别值 `Paid = 2` | 这是整数常量的用途，`const` 加 `iota` 已经覆盖；两处都能写会重复 |
| 禁止匿名结构体载荷，一律写 `E.V(S{…})` | 只用一次的载荷单独建具名结构体过于繁琐 |
| v0.1 不支持泛型 enum | `Opt[T]`、`Tree[T]` 等常见和类型写不出来 |
| 只有纯枚举能比较，带载荷的 enum 不支持 `==` | 判断"是不是某个不带载荷的变体"只能写完整的开关 |
| `case` 里的名字按普通作用域解析 | 变体名不在包作用域里，那就得写全名 `case Status.Paid:`，过于啰嗦 |
| 一种开关通用于所有 enum | 带载荷时值开关和类型开关含义相同，同一件事两种写法 |
| 带载荷的 enum 只能用类型开关 | 给一个变体加上载荷，所有只看变体的开关都要从值开关改成类型开关。按"要不要载荷"分，类型开关必须绑定，仍然是一件事一种写法 |
| v0.1 没有拿走载荷的开关 | 载荷既不可拷贝又没有零值时（`Result[T]` 的 `T`、`Box`、有 `drop` 的类型），`mem.Take`、`mem.Replace` 都用不上，连 `Unwrap` 都写不出来；写法在 `Spec23.2.8` 里已经有了 |
| v0.1 就加专门的"非穷尽"标记 | 未导出的变体已经能做到，不需要新语法 |
| 变体个数上限 64 写进规范 | 那是实现的限制；记号、指令这类枚举很容易超过 |
| `match`、嵌套模式、`case` 守卫、`Result[T, E]` | 引入过多与 Go 风格冲突的新语法，且错误处理沿用 `(T, error)` |

## 5. 前向兼容

v0.1 禁止、以后放开不破坏已有代码：

- 单变体的测试和取载荷（如 `e.(?V)`，和 `Spec23.2.8` 同形）
- 不绑定的类型开关；有 `drop` 的 enum 上拿走的开关
- 排序比较、和整数的转换、显式判别值
- 标出"以后可能加变体"的专门记号，不占一个真的变体（现在用未导出的变体做到，`2.8`）
- 类型实参的推断（`Opt.Some(3)`）

发布即固定：

- 零值是标了 `default` 的变体；没标就没有零值
- 构造写全名，`case` 里写不带前缀的变体名
- 没有 `default` 就必须穷尽
- enum 没有整数身份

## 6. 实现差距

目前无已知的实现差距。本篇规则均已实现，跨包的泛型 enum 构造（`pkg.E[T].V(x)`，含多个类型实参）由 `tests/modules/genenum` 核实。
