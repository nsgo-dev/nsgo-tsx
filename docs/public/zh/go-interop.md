---
title: 在 TSX 中使用 Go
description: 注册 Go 组件、函数和类供 TSX 导入，并自动生成 TypeScript 类型。
group: 编写应用
order: 25
---

TSX 应用可以导入在 `nsgo.Run` 启动前由 Go 宿主注册的组件、函数和类。应用启动后再注册会 panic；向 `nsgo` 或 `nsgo/...` 模块注册仅保留给 NSGo 与本模块使用。

## 注册 Go 组件

使用 `tsx.Register` 将 Go 的 `core.Node` 结构体暴露到指定模块：

```go
func init() {
	tsx.Register("app/native", map[string]core.Node{
		"Badge": Badge{},
	})
}
```

在 TSX 中像普通组件一样导入使用：

```tsx
import { Badge } from "app/native";

<Badge text="New" count={3} />;
```

导出的结构体字段按约定映射为 JSX 属性：

| Go 字段 | TSX 属性 |
| --- | --- |
| 导出字段（`Title`） | 小驼峰名称（`title`） |
| `X` 搭配 `XFunc func() T` | 单个响应式属性 `x`，变化时不重建组件 |
| `core.Node` | 插槽属性 |
| `Children []core.Node` | JSX 子节点 |
| `Class`、`Style`（`XClass`、`XStyle`） | Tailwind 类名字符串与样式对象 |
| `Ref`（`*core.Ref` 或组件 ref） | `ref` 属性，其方法在 JS 中返回 Promise |
| `Label`、`Hint` | `accessibilityLabel`、`accessibilityHint` |
| `NoX bool` | 取反布尔属性 `x`（未设置时为 `true`） |
| `func(...)`（无返回值） | 接收单个载荷对象的事件回调 |
| `func(...) core.Node` | 渲染属性（render prop） |

### 组件注册选项

当 Go 类型需要自定义命名、默认值或事件结构时，向 `tsx.Register` 传入选项：

- `tsx.Default("Max", float64(100))` 为可选属性传入 `undefined` 或响应式 getter 返回 `undefined` 时指定默认值，且不替换组件。
- `tsx.TypePrefix("Chip")` 为所注册组件所在包生成的 TypeScript 类型加上前缀（例如 `chips.Size` 变成 `ChipSize`）。
- `tsx.Event("OnOpenChange", "open", "reason")` 为多参数事件回调指定载荷对象的字段名（Go 回调有多个参数时必须提供）。
- `tsx.Rename`、`tsx.Omit`、`tsx.Preset`、`tsx.Flag`、`tsx.Enum`、`tsx.Union`、`tsx.Fields` 和 `tsx.Shape` 用于自定义属性名、忽略或预设字段、枚举/联合类型编码以及数据形状。

有文档说明的 Go 默认数据字段也可以在 TSX 中省略：`Flow` 节点的 `width` 和 `height` 缺省时按 JSX 内容测量，边的 `width` 缺省时使用默认线宽，配额行的 `pace` 缺省时不显示进度标记。

## 注册 Go 函数与静态方法

使用 `tsx.RegisterFunctions` 向 TSX 暴露 Go 函数，使用 `tsx.RegisterStatics` 向已注册组件挂载静态函数：

```go
tsx.RegisterFunctions("app/native", map[string]any{
	"greet": func(name string) string { return "Hello, " + name },
	"fetchItem": func(ctx context.Context, id string) (Item, error) {
		return loadItem(ctx, id)
	},
})
```

```tsx
import { greet, fetchItem } from "app/native";

const message = greet("World");
const item = await fetchItem("42");
```

- 第一个参数为 `context.Context` 的函数会在独立 goroutine 上异步执行，并在 TSX 中返回 `Promise`；应用退出时 context 自动取消。
- 不带前置 `context.Context` 的函数在 JS 调用期间同步执行。
- 前置 `*core.Scope` 参数会自动接收该 bundle 的作用域。
- 末尾返回非 nil `error`（或发生 panic）会同步抛出 `Error` 或拒绝返回的 Promise。

## 注册 Go 类

使用 `tsx.RegisterClass[T]` 将 Go 结构体指针 `*T` 暴露为可在 TSX 中用 `new` 实例化的类：

```go
tsx.RegisterClass[Counter]("app/native", "Counter", tsx.Class[Counter]{
	New:     NewCounter,
	Getters: []string{"Value"},
	Statics: map[string]any{"zero": ZeroCounter},
})
```

- `*T` 的导出方法映射为小驼峰实例方法。
- `Getters` 中列出的方法映射为只读属性，若存在对应的 `SetX` 则作为 setter。
- 调用 `dispose()`（或配合 `using` 使用 `[Symbol.dispose]`）释放实例，若 `T` 实现了 `Close()` 则一并调用；释放后再调用方法会抛错。

## 类型生成与二进制体积

- **自动生成类型。** `go tool nsgo dev` 和 `go tool nsgo check` 会扫描应用注册的模块，把 TypeScript 声明输出到 `.nsgo/types`（异步函数和类方法自动标注 `Promise<T>`）。
- **二进制体积。** 注册 Go 组件和类需要在运行时通过反射查找导出的字段和方法，这会阻止 Go 链接器裁剪整个二进制中未调用的导出方法。因此链接 `tsx` 会让去除调试信息的桌面二进制增加约 20 MB，应用链接的包越多，增加得越多。
