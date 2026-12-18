# Spec25. 编译期求值与反射

goc 用编译期求值和编译期反射（`const if`、`const switch`、`const for`、`meta`）代替运行时反射，供序列化、格式化和条件编译等场景在编译期按类型展开代码。v0.1 不支持在编译期调用普通函数；`meta.Kind` 返回具名常量；enum 变体的反射构造提供 `Set` 和 `Make` 两种操作。

## 1. 语法

```
ConstIfStmt     = "const" "if" Expression Block [ "else" ( ConstIfStmt | Block ) ] .
ConstSwitchStmt = "const" "switch" Expression "{" { ExprCaseClause } "}" .
ConstForStmt    = "const" "for" [ IdentifierList ":=" ] "range" Expression Block .
```

- `const if`、`const switch` 没有 Go 的简单语句前缀（`const if x := f(); x { }` 不成立）；要中间值，先写一条 `const x = …`。
- `const switch` 只有表达式开关，`case` 里是编译期表达式，没有 `fallthrough`。
- 这三种语句只能出现在函数体里。常量声明 `const x = e` 沿用 Go 的语法，函数体里和包级都可以。

## 2. 规则

### 2.1 三种 `const` 语句

- `const if c { A } else { B }`：`c` 是编译期的 `bool`（见 2.3）。为真时这条语句就是块 `A`，为假时是块 `B`（没有 `else` 时是空）。
- `const switch e { case v1: Block1 … default: BlockD }`：`e` 和各个 `case` 的值是编译期的、可以比较相等的值。选中第一个相等的分支，都不相等时选 `default`，没有 `default` 就是空。
- `const for i, x := range L { B }`：`L` 是编译期的列表（2.5 的 `meta.Fields[T]()`、`meta.Variants[T]()`，或者类型包的包名，见 `Spec18.3.7`）。这条语句等于把 `B` 按 `L` 的每个元素依次展开一份；每一份里 `i` 是序号（从 0 起的整数常量），`x` 是那个元素，都是编译期的值。各份里 `x` 的类型可以不同。
  - 循环变量的个数和含义同 Go 对序列的 `range`（`Spec21.2.2`）：写一个变量时它是**序号**，`const for i := range L`；取元素写 `const for _, x := range L`；两个都要写 `const for i, x := range L`；都不要写 `const for range L`。至多两个变量。
  - 只写序号时不引入元素：展开出来的代码里没有这个元素的位置，类型包的元素不会因此被借用或读取。
- 选中的分支、展开出来的每一份，是所在函数里的普通语句：它们的块就是普通的块（有自己的作用域），里面的 `return`、`break`、`continue`、`goto` 作用于外面的函数和循环。
- `const for` 的循环体里，不带标签的 `continue` 跳到下一份展开的开头，`break` 跳到整条语句之后——不管它们是在 `const if` 里（编译期就定了）还是在普通的 `if` 里（运行时才定）。
- **没选中的分支只做语法分析，不做名字解析和类型检查。** 所以 `const if meta.OS == "linux" { epollWait(fd) }` 在别的平台上可以编译，哪怕 `epollWait` 在那里不存在（`Spec3.2.3`）。
- 选中的分支什么时候检查：所在的函数不是泛型时，在定义处，借用检查、移动检查、收窄在展开之后的代码上照常做；是泛型时，条件或列表依赖类型参数的，在实例化时（`Spec24.2.6`），并且按 2.2 对外不透。

### 2.2 依赖类型参数的区域对外不透

泛型函数里，条件或列表依赖类型参数的 `const` 语句（下面叫**依赖 `T` 的区域**）在定义处不做类型检查（`Spec24.2.6`），区域外的代码却在定义处做借用检查（`Spec24.2.5`）。所以区域外只按一个保守的抽象看待它，区域对外面能做的事受限制，限制在实例化时检查。这样实例化只会在区域**里面**报错，不会在区域外的代码上报错。

**定义处：外面怎么看它。** 整条 `const` 语句当作一条不透明的语句，它可能读写（但不会移动）它**提到**的外层变量，不留下活过它的借用：

- **收窄**：它提到的外层位置（以它们为前缀的位置），在它之后收窄都失效，要用就重新测试（`Spec6.2.4`）。没提到的照旧。
- **确定赋值**：它里面的赋值不算数。之前没有赋值的变量，之后仍然没有赋值。
- **移动状态**：不变（下面的规则 1）。
- **借用**：跨过它、之后还用到的外层借用，照常活着；它们和区域里的使用冲不冲突，由规则 3 检查。
- **控制流**：区域里的 `return`、`break`、`continue`、`goto` 按语法连进控制流图（区域做过语法分析）。

"提到"按词法作用域判定：区域里出现的、在那个位置指向外层局部变量或参数的标识符（没有被区域里的声明遮蔽）。判定只需要局部作用域，不需要对区域做名字解析，所以 2.1 的"没选中的分支不做名字解析"不受影响。

**实例化时：区域里不能做的事。** 在展开之后的代码上检查：

1. 不能移走外层变量，也不能部分移出（`move x`、`move x.f`、按值交给 `move` 参数）。
2. 不能把含借用的值存进外层位置（`out = x`，`x` 的类型含借用；`*p = x` 同样）。只存不含借用的值可以。
3. 区域里对外层位置的使用，不能和定义处算出的、跨过区域还活着的借用冲突。
4. 区域里的 `return` 点上，结果的来源（`Spec12.2.7`）、延迟调用（`Spec20.2.5`）都在这里检查。

在区域里产生、在区域里用完的借用不受限制：转借外层的 `w` 去调用、`f.Of(v)` 取字段的借用、`x.Set(dst)` 都可以。区域的块有自己的作用域，里面声明的变量本来就带不出去。下面示例里的 `encodeStruct`、`encode`、`decodeVariant` 都满足本条。

```go
func f[T any](a Vec[int], p ?*X) {
	if p == nil {
		return
	}
	const if meta.Kind[T]() == meta.Struct {
		consume(move a)       // 错误（实例化时）：移走外层变量（规则 1）
		p = nil
	}
	use(*p)                   // 错误（定义处）：区域提到了 p，收窄在它之后失效
}
```

不依赖类型参数的 `const` 区域（`meta.OS`、`meta.Arch` 的条件）在定义处就完整检查，不受本条约束。

### 2.3 编译期的表达式

编译期的表达式只有这些：

1. Go 的常量表达式（`Spec4.1.7`）：字面量、已声明的常量、它们之间的运算、对常量的内建调用（`len("abc")`）。
2. `meta` 的常量和查询（2.5），以及查询结果的编译期成员（`f.Name`、`f.Index`、`f.Tag("json")`、`v.HasPayload`）。
3. `const for` 的循环变量及其编译期成员；类型包上的 `len(args)`（`Spec18.3.6`）。
4. 以上各项之间的比较、逻辑运算、算术、字符串拼接、下标和切片。

**v0.1 不能在编译期调用函数。** `const x = f(…)`（`f` 是函数）是编译错误，和 Go 一样；`const if`、`const switch` 的条件里也不能有函数调用。要对 tag 之类的字符串做解析，在运行时调用普通函数：实参是常量时，优化器通常会把调用折叠掉，但语言不保证。

- 编译期的值的类型：`bool`、整数、浮点数、`string`（和 Go 的常量一样，可以是无类型的），以及 `meta` 给出的三种只存在于编译期的东西：类型的种类（`meta.KindOf`）、类型的标识（`meta.TypeID`）、字段描述和变体描述。后三种不能存进变量带到运行时。
- tag 的格式由 `goc vet` 检查（`Spec3.3.1`），库在运行时遇到写错的 tag 按自己的约定处理。

### 2.4 `const` 声明的范围

- 函数体里的 `const x = e`，`e` 可以用到外层的编译期的值（`const for` 的循环变量），所以它在每一份展开里各算一次。
- `const` 声明的名字不能被赋值，不能取地址。

### 2.5 `meta`

`meta` 是预声明的包（`Spec2.1.3`），不需要导入。它的成员都是编译期的。v0.1 的全部成员：

**常量**

| 名字 | 类型 | 值 |
|---|---|---|
| `meta.OS` | `string` | 目标操作系统：`"darwin"`、`"linux"`、`"windows"`、`"none"`（`Spec3.2.3`） |
| `meta.Arch` | `string` | 目标架构：`"arm64"`、`"amd64"`、`"arm"`、`"riscv64"` 等 |
| `meta.Bool`、`meta.Int`、`meta.Uint`、`meta.Float`、`meta.String`、`meta.Struct`、`meta.Enum`、`meta.Array`、`meta.Slice`、`meta.Vec`、`meta.Map`、`meta.Pointer`、`meta.Box`、`meta.Optional`、`meta.Func`、`meta.Error`、`meta.Interface`、`meta.Foreign` | `meta.KindOf` | 类型的种类，见下表 |

**类型的种类**

| 常量 | 哪些类型 |
|---|---|
| `meta.Bool` | `bool` 和底层是它的具名类型（下同） |
| `meta.Int` | `int`、`int8`…`int64`、`rune` |
| `meta.Uint` | `uint`、`uint8`…`uint64`、`uintptr`、`byte`，以及 `unsafe.CUInt` 等无符号的 C 整数；有符号的 C 整数是 `meta.Int` |
| `meta.Float` | `float32`、`float64` |
| `meta.String` | `string` |
| `meta.Struct`、`meta.Enum` | 结构体；enum（纯枚举和带载荷的都是） |
| `meta.Array`、`meta.Slice`、`meta.Vec`、`meta.Map` | `[N]T`；`[]T`、`[]const T`；`Vec[T]`；`map[K]V` |
| `meta.Pointer`、`meta.Box` | `*T`、`*const T`（含指向接口的）；`Box[T]`（含 `Box[I]`） |
| `meta.Optional` | `?T` |
| `meta.Func`、`meta.Error`、`meta.Interface` | 函数类型（只会经 `Box[func…]` 的元素类型见到）；`error`；只能作约束或动态类型的接口本身 |
| `meta.Foreign` | 导入的 C/C++ 类型、`unsafe.Ptr[T]`、`unsafe.Cell[T]` 等 `unsafe` 下的类型；由编译器内建实现的库类型（`rc.Rc`、`rc.Weak`、`sync.Mutex`、`cell.Cell`、`cell.RefCell`、`list.List`、`arena.Arena` 等，见 `Spec10.1.5`、`Spec10.1.8`）：它们对 `meta` 不透明，没有字段描述 |

每个类型恰好属于一种。以后加新的种类是可能的，所以对 `meta.Kind[T]()` 的 `const switch` 应当写 `default`。尚未迁移成普通库结构体的编译器内建库类型暂定报告 `meta.Foreign`；它们改成普通结构体（`Spec10.1.8`）之后可能放宽成 `meta.Struct`，这只会让更多代码能用。

**类型查询**（类型实参写在方括号里）

| 查询 | 结果 |
|---|---|
| `meta.Kind[T]()` | `T` 的种类，`meta.KindOf` 类型的常量，可以用 `==`、`!=` 比较，可以作 `const switch` 的操作数和 `case` |
| `meta.TypeID[T]()` | `T` 的标识：一个只存在于编译期、只能比较相等的值。`meta.TypeID[T]() == meta.TypeID[U]()` 当且仅当 `T` 和 `U` 是同一个类型（具名类型按声明，别名看穿，其余按结构）。可以作 `const switch` 的操作数和 `case`。它不是运行时的类型标识 |
| `meta.TypeName[T]()` | `string` 常量。具名类型是"包名.类型名"（预声明的类型没有包名；泛型的实例带上类型实参：`geom.Pair[int, bool]`）；其余类型是它在源码里的写法，其中的具名类型同样带包名（`Vec[?order.State]`） |
| `meta.IsOptional[T]()` | `T` 是不是 `?U`，等于 `meta.Kind[T]() == meta.Optional` |
| `meta.Implements[T, I]()` | `T` 是否满足接口 `I`（`Spec23.2.4`；`I` 可以是只能作约束的接口） |
| `meta.HasHidden[T]()` | 在使用处，`meta.Fields[T]()` 或 `meta.Variants[T]()` 是否漏掉了成员（见下文可见性）；其他种类为 `false` |
| `meta.Fields[T]()` | `T` 是结构体：字段描述的列表，按声明顺序 |
| `meta.Variants[T]()` | `T` 是 enum：变体描述的列表，按声明顺序 |

对不适用的类型做查询（`meta.Fields[int]()`）是编译错误。包名取包声明里的名字，不是导入路径；两个包同名时 `meta.TypeName` 的结果相同，不能用它当唯一标识。

**字段描述** `f`

| 成员 | 含义 |
|---|---|
| `f.Name` | 字段名，`string` 常量 |
| `f.Index` | 序号，从 0 起 |
| `f.Type` | 字段的类型，用在类型位置：`meta.Kind[f.Type]()`、`var x f.Type` |
| `f.Kind`、`f.IsOptional` | `meta.Kind[f.Type]()`、`meta.IsOptional[f.Type]()` 的简写 |
| `f.Embedded` | 是不是嵌入字段（`Spec9.2.5`） |
| `f.Tag(key)` | tag 里 `key` 对应的值，没有时是 `""`（`Spec3.3.1`）；`key` 是编译期的 `string` |
| `f.Of(p)` | `p` 是 `*S` 或 `*const S`：得到指向这个字段的 `*F` 或 `*const F`，等于写 `&p.字段名`。这是运行时的表达式 |

**变体描述** `v`

| 成员 | 含义 |
|---|---|
| `v.Name`、`v.Index`、`v.Tag(key)` | 同字段 |
| `v.HasPayload` | 有没有载荷 |
| `v.IsDefault` | 是不是标了 `default` 的变体（`Spec8.2.2`） |
| `v.Type` | 载荷的类型，用在类型位置；没有载荷时用到它是编译错误 |
| `v.Kind` | 有载荷时为 `meta.Kind[v.Type]()`（`meta.KindOf`）；没有载荷的变体 `v.Kind == 0`（没有种类） |
| `v.Is(p)` | `p` 是 `*const E`：运行时判断 `*p` 是不是这个变体，`bool` |
| `v.Payload(p)` | `p` 是 `*E`：`?*T`；`p` 是 `*const E`：`?*const T`。`*p` 是这个变体时指向载荷，否则是 `nil`。没有载荷的变体上用它是编译错误 |
| `v.Set(p)` | `p` 是 `*E`：把 `*p` 换成这个变体（旧值销毁），载荷取零值；有载荷时结果是指向新载荷的 `*T`，没有载荷时没有结果。载荷类型没有零值时是编译错误 |
| `v.Make(x)` | 构造这个变体的值，等于写 `E.变体名(x)`，`x` 按 `move` 实参交给载荷；没有载荷时写 `v.Make()`。对任何载荷类型都能用 |

- **可见性**：在声明 `T` 的包之外，`meta.Fields[T]()` 只列出导出的字段，`meta.Variants[T]()` 只列出导出的变体。所以包外的库对一个正处在未导出变体的值，没有一份展开能匹配上（`v.Is`、`v.Payload` 都落空），要自己决定怎么处理。必须看到全部字段的库（比如按字节布局编码）用 `meta.HasHidden[T]()` 检查并拒绝这类类型，而不是静默跳过字段。
- 导入的 C/C++ 类型只对"所有成员都公开的聚合类型"开放 `meta.Fields`。
- `f.Of(p)`、`v.Payload(p)`、`v.Set(p)` 得到的借用照常受借用检查：它们就是字段选择、类型开关、赋值的另一种写法，结果借自 `p`。

### 2.6 没有运行时反射

语言不提供运行时的类型描述、按名字取字段、动态调用。需要在运行时遍历类型结构的库，用本规范在编译期生成一张静态的描述表。`any` 没有运行时表示（`Spec18.3.2`）。`meta.TypeID` 和 `meta.TypeName` 都是编译期的；`meta.TypeName` 的结果是普通的字符串常量，可以带到运行时。

### 2.7 和泛型检查的关系

泛型函数体在定义处检查（`Spec24.2.5`）；依赖类型参数的 `const` 区域是例外，在实例化时检查，诊断带上实例化的调用点。写库的人应当让带 `const` 区域的函数对不支持的类型给出明确的错误，而不是让它在某个展开的深处报类型不匹配。

## 3. 示例

```go
func encodeStruct[T any](w *Writer, v *const T) {
	w.BeginObject()
	const for _, f := range meta.Fields[T]() {
		tag := parseTag(f.Name, f.Tag("json"))        // 运行时调用；实参是常量
		if tag.skip {
			continue                                  // 跳到下一个字段
		}
		x := f.Of(v)                                  // *const 字段类型
		const if f.IsOptional {
			if tag.omitEmpty && *x == nil {
				continue
			}
		}
		w.Key(tag.name)
		encode(w, x)
	}
	w.EndObject()
}

func encode[T any](w *Writer, v *const T) {
	const if meta.TypeID[T]() == meta.TypeID[json.Raw]() {
		w.Raw(*v)
		return
	}
	const switch meta.Kind[T]() {
	case meta.Int:
		w.Int(int64(*v))
	case meta.Struct:
		encodeStruct(w, v)
	case meta.Enum:
		const for _, x := range meta.Variants[T]() {
			const if x.HasPayload {
				if pl := x.Payload(v); pl != nil {
					w.Variant(x.Name)
					encode(w, pl)
					return
				}
			} else {
				if x.Is(v) {
					w.String(x.Name)
					return
				}
			}
		}
	default:
		w.Unsupported(meta.TypeName[T]())
	}
}

func decodeVariant[T any](dec *Decoder, dst *T, name string) error {
	const for _, x := range meta.Variants[T]() {
		const if x.HasPayload {
			if x.Name == name {
				return decode(dec, x.Set(dst))        // 切到这个变体，往零值的载荷里填
			}
		}
	}
	return errUnknownVariant
}
```

## 4. 被否决的方案

| 方案 | 否决理由 |
|---|---|
| 运行时反射（Go 的 `reflect`） | 需要运行时的类型描述表，裸机不可用；经反射写字段绕过移动、销毁、借用检查 |
| v0.1 支持在编译期调用普通函数（无论是否加 `const func` 标记） | 哪些函数能调、编译期的分配、步数上限、浮点结果和运行时一致，都要另定一整套规则；先不做，以后加不破坏已有代码 |
| 含依赖 `T` 的区域的泛型函数，整个函数体在每次实例化时重做借用检查 | 区域**外**的代码也会在实例化时报错，`Spec24.2.5` 的目标（库的函数体通过检查，下游换类型实参不在库里报错）就落空了；以后要放宽不破坏已有代码，反过来不行 |
| 区域里不能可写借用外层变量 | 太严：`encode` 里的 `w.Int(…)`、`decodeVariant` 里的 `x.Set(dst)` 都写不了。要挡的是活过区域的效果，不是借用本身 |
| `const for` 的单变量是元素，或者强制写两个变量 | 单变量作元素与 Go 和 `Spec21.2.2` 同形不同义；强制写两个变量在只要序号时多余地引入元素 |
| 没选中的分支也做类型检查 | 平台分支里用到的函数在别的平台上不存在；按类型展开的分支对别的类型本来就不成立 |
| `meta.Kind` 用代表类型比较（`meta.Kind[int]()`） | 有哪些种类没有一处列得出来；`meta.Kind[struct{}]()`、`meta.Kind[*int]()` 要靠记 |
| 用 `meta.Same[T, U]()` 代替 `meta.TypeID` 的比较 | `const switch` 的写法用不上；写明 `meta.TypeID` 不是运行时的类型标识即可 |
| v0.1 不加 `meta.TypeName`，由用户登记名字 | `fmt` 的 `%T` 和调试诊断需要静态类型名，编译器本来就掌握这些信息 |
| 只留 `Set` 或只留 `Make` | 只留 `Set`：载荷没有零值的变体不能经反射构造。只留 `Make`：解码"先切换再往里填"的写法要多一个局部变量，载荷没有零值时这个变量也声明不了 |
| `v.Payload(p)` 在变体不符时 panic | 多一个运行时的失败；结果可空之后一次调用同时回答"是不是"和"载荷在哪" |
| 包外也能看到未导出的变体 | 未导出的名字经反射漏到包外，还能被包外构造 |
| 宏、代码生成工具 | 生成的代码不在类型检查之内，工具链之外还要一套构建步骤 |

## 5. 前向兼容

v0.1 没有、以后可以加而不破坏已有代码：

- 在编译期调用函数（`const x = f(…)`），以及随之而来的"tag 写错是编译错误"
- `meta` 的更多查询：元素类型和键类型、方法列表、大小和对齐
- 新的类型种类（所以 `const switch meta.Kind[T]()` 要写 `default`）
- `const` 区域出现在函数体之外（按条件声明函数、字段）
- 依赖 `T` 的区域里移走外层变量、往外层存含借用的值（2.2 的规则 1、2），以及在它之后保留收窄

发布即固定：三种 `const` 语句的含义；没选中的分支不检查；2.5 表里各成员的名字和含义。

## 6. 实现差距

目前无已知的实现差距。`v.Payload(p)` 的结果是 `?*T`（`*p` 不是这个变体时为 `nil`），`v.Set(p)` 在有载荷时得到指向新零值载荷的 `*T`，载荷类型没有零值时报错（2.5）；包外的 `meta.Fields[T]()`、`meta.Variants[T]()` 只列出导出的字段和变体，没选中的 `const if`、`const switch` 分支不做名字解析和类型检查（2.1、2.5），均已核实。
