---
title: 在 TSX 中使用 Go
description: 注册 Go 组件、同步或异步函数与类供 TSX 导入，并自动生成 TypeScript 类型。
group: 编写应用
order: 25
---

TSX 应用可以导入在 `nsgo.Run` 启动之前注册的 Go 组件、函数与类。应用启动后再注册会触发 panic，且 `nsgo` 与 `nsgo/...` 模块名由 NSGo 保留。

## 注册 Go 组件

使用 `tsx.Register` 将 Go 的 `core.Node` 结构体暴露到指定模块名，随后在 TSX 中导入：

```go
func init() {
	tsx.Register("app/native", map[string]core.Node{
		"Badge": Badge{},
	})
}
```

```tsx
import { Badge } from "app/native";

<Badge text="New" count={3} />;
```

导出的结构体字段会按约定自动映射为 JSX 属性：

| Go 字段 | TSX 属性 |
| --- | --- |
| 导出字段（`Title`） | 小驼峰名称（`title`） |
| 成对出现的 `X` 与 `XFunc func() T` | 响应式属性 `x`，变化时原地更新而不重建组件 |
| `core.Node` | 插槽属性 |
| `Children []core.Node` | JSX 子节点 |
| `Class`、`Style`（`XClass`、`XStyle`） | Tailwind 类名字符串与样式对象 |
| `Ref`（`*core.Ref` 或组件 ref） | `ref` 属性，其方法返回 Promise |
| `Label`、`Hint` | `accessibilityLabel`、`accessibilityHint` |
| `NoX bool` | 取反的布尔属性 `x`（未设置时默认为 `true`） |
| `func(...)`（无返回值） | 事件回调，接收单个负载对象 |
| `func(...) core.Node` | 渲染属性（render prop） |

### 自定义属性映射

当 Go 类型需要显式默认值、多参数事件字段名或类型前缀时，向 `tsx.Register` 传入选项：

| 选项 | 用途 |
| --- | --- |
| `tsx.Default("Max", float64(100))` | 当可选属性或响应式 getter 返回 `undefined` 时使用的默认值 |
| `tsx.Event("OnOpenChange", "open", "reason")` | 为多参数事件回调的负载对象命名字段（2 个及以上参数必填） |
| `tsx.TypePrefix("Chip")` | 为该包生成的 TypeScript 类型加前缀（如 `chips.Size` -> `ChipSize`） |
| `tsx.Rename`、`tsx.Omit`、`tsx.Preset`、`tsx.Flag` | 重命名、隐藏、预设或按标志位编码特定字段 |
| `tsx.Enum`、`tsx.Union`、`tsx.Fields`、`tsx.Shape` | 自定义枚举、联合类型与嵌套数据对象的编码形态 |

## 注册 Go 函数与静态方法

使用 `tsx.RegisterFunctions` 暴露模块级函数，使用 `tsx.RegisterStatics` 将静态函数挂载到已注册的组件上：

```go
tsx.RegisterFunctions("app/native", map[string]any{
	"greet": func(name string) string { return "Hello, " + name },
	"fetchItem": func(ctx context.Context, id string) (Item, error) {
		return loadItem(ctx, id)
	},
})
```

```tsx
import { fetchItem, greet } from "app/native";

const message = greet("World");
const item = await fetchItem("42");
```

- 首个参数为 `context.Context` 的函数会异步执行：在独立 goroutine 中运行，向 TSX 返回 `Promise`，并在应用退出时取消。
- 不带前置 `context.Context` 的函数在 JS 调用期间同步执行。
- 前置 `*core.Scope` 参数会自动接收当前包的作用域。
- 末尾返回非 nil `error`（或发生 panic）时，同步函数直接抛出 `Error`，异步函数拒绝返回的 `Promise`。

## 注册 Go 类

使用 `tsx.RegisterClass[T]` 将 Go 结构体指针 `*T` 暴露为可用 `new` 构造的类：

```go
tsx.RegisterClass[Counter]("app/native", "Counter", tsx.Class[Counter]{
	New:     NewCounter,
	Getters: []string{"Value"},
	Statics: map[string]any{"zero": ZeroCounter},
})
```

```tsx
import { Counter } from "app/native";

const counter = new Counter();
console.log(counter.value);
counter.dispose();
```

- `*T` 的导出方法映射为小驼峰实例方法。
- `Getters` 中列出的方法映射为只读属性；若存在对应的 `SetX` 方法，则自动配对为 setter。
- 调用 `dispose()`（或借助 `[Symbol.dispose]` 使用 `using`）释放实例，若 `T` 实现了 `Close()` 也会一并调用；释放后再调用方法会抛出异常。

## 生成的类型与二进制体积

- **自动补全类型。** `go tool nsgo dev` 与 `go tool nsgo check` 会检查已注册的模块，并将 TypeScript 声明输出到 `.nsgo/types`（异步函数与类方法自动标注 `Promise<T>`）。
- **二进制体积。** 注册 Go 组件和类依赖运行时反射查找导出字段与方法，这会阻止 Go 链接器裁剪整个程序里未使用的导出方法，使裁剪后的桌面二进制增加约 20 MB（随链接包增多而增大）。
