# Spec9. 结构体嵌入

嵌入是语法糖：一个没有名字的字段，加上"经它能选到的字段和方法，可以直接在外层选到"。
它不是继承，没有子类型关系，不引入动态派发。规则照搬 Go；Go 支持而这里不支持的形式是编译错误。

## 1. 语法

```
FieldDecl     = ( IdentifierList Type | EmbeddedField ) [ Tag ] .
EmbeddedField = TypeName [ TypeArgs ] .
```

## 2. 规则

### 2.1 能嵌入什么

- 嵌入的类型必须是用 `type` 声明的具名类型（本包的或导入的），可以是泛型类型的实例（`Base[int]`）。
- 不能嵌入：接口类型（`Spec23.2.2`：裸接口不能作字段）、类型参数、预声明类型（`int`、`string`、`Vec[T]`、`Box[T]`、`map[K]V` 等）、
  指针（`*T`、`*const T`）、`Box[T]`、`?T`。
- 嵌入字段的名字是类型名去掉包名和类型实参：`pkg.Base[int]` 的字段名是 `Base`。
- 字段名（含嵌入字段的名字）在一个结构体里唯一：同时嵌入 `a.Config` 和 `b.Config` 是编译错误。
- 嵌入字段是否导出，看它的名字是不是大写开头。
- 嵌入字段可以带 tag。

### 2.2 它就是一个字段

除了 2.3 的提升，嵌入字段和普通字段没有区别：

- 布局：按声明位置内联存放。
- 拷贝类别、零值、含借用、`Owned`/`Sendable`/`Shareable` 的推导照常把它算作一个字段。
- 用字段名访问：`u.Base`、`u.Base.ID`。
- 复合字面量里必须用字段名给它赋值：`User{Base: Base{ID: 1}, Name: "n"}`。提升上来的字段名不能出现在字面量里（同 Go）。
- 没有从外层到嵌入类型的转换：参数要 `Base` 就写 `f(u.Base)`，`f(u)` 是类型错误。

### 2.3 提升

选择器 `x.f` 的解析同 Go：

- 在 `x` 的类型里找 `f`，先看自己声明的字段和方法（深度 0），再看嵌入字段的字段和方法（深度 1），依此类推。
- 取最浅的那一层。那一层恰好有一个 `f` 时，`x.f` 就是它；有多个时 `x.f` 是编译错误（有歧义），要写出完整路径。
- 外层自己声明的字段或方法遮住嵌入类型里同名的，这是合法的，也是"覆盖"的唯一含义：经嵌入类型自己的方法调用时，
  调到的仍是嵌入类型的方法，不会回到外层。
- 歧义只在用到这个名字时报错，声明时不报（同 Go）。

`x.f` 经提升解析成 `x.E1.E2.f` 之后，一切规则按展开后的写法执行：

- 借用检查只借用路径上的那个字段：调用 `u.Touch()`（来自 `Base`）只借用 `u.Base`，不影响同时借用 `u.Name`。
- 接收者的处理按 `Spec13.1.8` 作用在 `u.Base` 上：`*Base` 接收者的方法要求 `u` 是可写位置。
- 方法表达式 `User.Touch` 可以写。方法值 `u.Touch` 在 v0.1 不存在（`Spec19.2.6`），提升来的方法也一样。

### 2.4 接口满足

提升上来的方法算作外层类型的方法，参与 `Spec23.2.4`：
外层类型 `S` 满足接口 `I` 的方法 `m`，当 `S` 自己声明或经提升有唯一的同名方法，签名相同、只读性相容。

- 只读性看那个方法在嵌入类型上的接收者，和它是不是提升来的无关。
- 有歧义的名字不算有这个方法。

### 2.5 编译期反射

`meta.Fields[S]()` 把嵌入字段列为一个字段，带标记 `Embedded`；提升上来的字段不单独列出。
JSON 把嵌入结构体的字段摊平到外层（Go 的 `encoding/json` 的做法）是库用这个标记实现的，不是语言规则。

## 3. 示例

```go
type Base struct {
	ID      int
	Created time.Time
}

func (b Base) Age() time.Duration { return time.Since(b.Created) }
func (b *Base) Touch()            { b.Created = time.Now() }

type User struct {
	Base
	Name string
}

func (u User) String() string { return u.Name }

u := User{Base: Base{ID: 1}, Name: "n"}
u.ID = 2            // u.Base.ID
u.Touch()           // (&u.Base).Touch()
_ = u.Age()         // u.Base.Age()
show(u.Base)        // 要 Base 就写出来
```

## 4. 和 Go 的差别

含义没有差别。下面这些 Go 能写、这里是编译错误：

| Go 的写法 | 这里怎么写 |
|---|---|
| 嵌入指针 `struct{ *Base }` | 具名字段 `base *Base`（或 `Box[Base]`），需要的方法手写转发 |
| 嵌入接口 `struct{ io.Reader }` | 具名字段 `r Box[io.Reader]` 或 `r *io.Reader`，手写转发 |
| 嵌入预声明类型 `struct{ int }` | 具名字段 |

## 5. 被否决的方案

| 方案 | 否决理由 |
|---|---|
| v0.1 不支持嵌入 | 规则完全由 Go 给定，没有设计风险；移植 Go 代码时它无处不在。std 里曾有多处因为没有嵌入而偏离 Go 的 API（`bufio.ReadWriter`、`ecdsa.PrivateKey`、`gzip` 的 `Header`、`textproto.Conn`） |
| v0.1 同时支持嵌入 `*T`、`Box[T]` 和动态接口的指针 | 需求真实（`bufio.ReadWriter`、`struct{ io.Reader }`），但要多定几条自动解引用和动态转发规则，以后再加不破坏已有代码 |
| 嵌入表示继承：外层可以隐式转成嵌入类型 | 引入子类型关系，和借用、所有权、布局的推导都要重新对一遍；Go 也没有 |
| 名字冲突在声明处一律报错，不做深度规则 | 外层方法遮住嵌入类型的同名方法是 Go 里常见的有意写法（给外层重新定义 `String()`） |

## 6. 前向兼容

v0.1 禁止、以后放开不破坏已有代码：

- 嵌入 `*T`、`*const T`、`Box[T]`（字段名取 `T`，经指针自动解引用提升）
- 嵌入动态接口的指针或 `Box`（提升出来的方法是动态派发的转发）
- 嵌入预声明类型
- 用嵌入表达 C++ 的基类子对象（和 `@implements` 的关系）

发布即固定：

- 嵌入字段的名字规则
- 提升按最浅深度，同层多个则有歧义
- 没有外层到嵌入类型的转换

## 7. 实现差距

目前无已知的实现差距。嵌入字段声明（2.1）、按深度提升与歧义检查（2.3）、方法表达式 `T.M`（含提升来的方法，2.3）、经转发方法满足接口（含泛型结构体的实例，在它第一次转成接口时生成转发方法，2.4）、`meta.Fields` 的 `Embedded` 标记以及 `encoding/json` 按它把嵌入结构体的字段摊平到外层（较浅的同名字段优先，同 Go，2.5）均已实现；标准库的 `gzip.Reader`、`gzip.Writer` 嵌入 `Header`，`ecdsa.PrivateKey` 嵌入 `PublicKey`。`bufio.ReadWriter`（Go 嵌入 `*Reader`、`*Writer`，2.1 不能嵌入指针）与 `textproto.Conn`（读写状态不能和连接放在同一个结构体里拥有）保留具名字段并转发方法，原因写在各自的文档注释里。
